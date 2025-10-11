package agonts

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sync"

	"github.com/567-labs/instructor-go/pkg/instructor"
	instructor_core "github.com/567-labs/instructor-go/pkg/instructor/core"
)

type ResultWrapper[TOutput any] struct {
	Type   string  `json:"type" jsonschema:"const=result"`
	Result TOutput `json:"result"`
}

type toolResultEntry struct {
	toolUseID string
	content   string
	isError   bool
}

type actionOutcome[TOutput any] struct {
	finalResult *TOutput
	toolResult  *toolResultEntry
}

type actionProcessingResult[TOutput any] struct {
	index   int
	outcome *actionOutcome[TOutput]
	err     error
}

func (a *Agent[TDeps, TOutput]) Run(ctx context.Context, req RunRequest[TDeps]) (*TOutput, error) {
	deps := req.Deps

	if err := a.initialize(&deps); err != nil {
		return nil, err
	}

	model, err := a.setupProvider()
	if err != nil {
		return nil, err
	}

	a.Conversation.AddUserMessage(req.Prompt)

	return a.runIterationLoop(ctx, &deps, model)
}

func (a *Agent[TDeps, TOutput]) initialize(deps *TDeps) error {
	if a.Conversation == nil {
		a.Conversation = instructor_core.NewConversation()
	}

	if a.SystemPrompt != nil && a.Conversation.Length() == 0 {
		var depValue TDeps
		if deps != nil {
			depValue = *deps
		}
		a.Conversation.AddSystemMessage(a.SystemPrompt(depValue))
	}

	return nil
}

func (a *Agent[TDeps, TOutput]) setupProvider() (string, error) {
	provider, model, err := a.resolveProvider()
	if err != nil {
		return "", err
	}

	a.Provider = provider

	if a.Conversation.GetProvider() == "" {
		a.Conversation.SetProvider(a.Provider.Provider())
	}

	return model, nil
}

func (a *Agent[TDeps, TOutput]) runIterationLoop(ctx context.Context, deps *TDeps, model string) (*TOutput, error) {
	for iteration := 0; iteration < a.MaxIterations; iteration++ {
		result, err := a.runIterationWithRetries(ctx, deps, model, iteration)
		if err != nil {
			return nil, fmt.Errorf("iteration error: %w", err)
		}

		if result != nil {
			return result, nil
		}
	}

	return nil, fmt.Errorf("max iterations (%d) reached without result", a.MaxIterations)
}

func (a *Agent[TDeps, TOutput]) runIterationWithRetries(
	ctx context.Context,
	deps *TDeps,
	model string,
	iteration int,
) (*TOutput, error) {
	attempts := a.Retries + 1
	if attempts <= 0 {
		attempts = 1
	}

	var lastErr error

	for attempt := 1; attempt <= attempts; attempt++ {
		result, err := a.handleIteration(ctx, deps, model, iteration)
		if err == nil {
			return result, nil
		}

		if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
			return nil, err
		}

		lastErr = err
		a.logger.Warn(
			"iteration attempt failed",
			"iteration", iteration,
			"attempt", attempt,
			"error", err,
		)

		if attempt == attempts {
			break
		}

		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		default:
		}
	}

	if lastErr == nil {
		lastErr = fmt.Errorf("iteration %d failed without specific error", iteration)
	}

	return nil, fmt.Errorf("iteration %d failed after %d attempt(s): %w", iteration, attempts, lastErr)
}

func (a *Agent[TDeps, TOutput]) handleIteration(
	ctx context.Context,
	deps *TDeps,
	model string,
	iteration int,
) (*TOutput, error) {
	a.logger.Debug("handleIteration", "iteration", iteration)

	if iteration >= a.MaxIterations {
		return nil, fmt.Errorf("max iterations (%d) reached", a.MaxIterations)
	}

	variants := a.buildUnionVariants()
	actions, resp, err := a.callProvider(ctx, model, variants, iteration)
	if err != nil {
		return nil, err
	}

	if err := a.updateConversation(resp); err != nil {
		return nil, err
	}

	toolUseIDs := a.extractToolUseIDs(actions, resp)
	finalResult, toolResults, err := a.processActions(ctx, deps, actions, toolUseIDs)
	if len(toolResults) > 0 {
		a.addToolResults(toolResults)
	}

	if err != nil {
		return nil, err
	}

	return finalResult, nil
}

func (a *Agent[TDeps, TOutput]) buildUnionVariants() []any {
	variants := make([]any, 0, len(a.Tools)+1)
	for _, tool := range a.Tools {
		variants = append(variants, tool)
	}

	var output TOutput
	variants = append(variants, ResultWrapper[TOutput]{
		Type:   "result",
		Result: output,
	})

	return variants
}

func (a *Agent[TDeps, TOutput]) callProvider(
	ctx context.Context,
	model string,
	variants []any,
	iteration int,
) ([]any, any, error) {
	actions, resp, err := a.Provider.Call(
		ctx,
		a.Conversation,
		model,
		instructor.UnionOptions{
			Discriminator:   a.UnionDiscriminator,
			Variants:        variants,
			RequireToolCall: true,
		})
	if err != nil {
		return nil, nil, fmt.Errorf("chat completion error (iteration %d): %w", iteration, err)
	}

	return actions, resp, nil
}

func (a *Agent[TDeps, TOutput]) updateConversation(resp any) error {
	if resp == nil {
		return nil
	}

	if err := a.Conversation.AddResponse(resp); err != nil {
		return fmt.Errorf("failed to update conversation with response: %w", err)
	}

	return nil
}

func (a *Agent[TDeps, TOutput]) extractToolUseIDs(actions []any, resp any) []string {
	hasToolAction := a.hasToolAction(actions)
	if !hasToolAction {
		return nil
	}

	if resp == nil {
		return nil
	}

	return a.Conversation.GetAllToolUseIDs()
}

func (a *Agent[TDeps, TOutput]) hasToolAction(actions []any) bool {
	for _, action := range actions {
		if _, ok := action.(Tool[TDeps]); ok {
			return true
		}
	}
	return false
}

func (a *Agent[TDeps, TOutput]) processActions(
	ctx context.Context,
	deps *TDeps,
	actions []any,
	toolUseIDs []string,
) (*TOutput, []toolResultEntry, error) {
	if len(actions) == 1 {
		return a.processSingleAction(ctx, deps, actions[0])
	}

	if a.ParallelToolExecution {
		return a.processMultipleActionsParallel(ctx, deps, actions, toolUseIDs)
	}

	return a.processMultipleActionsSequential(ctx, deps, actions, toolUseIDs)
}

func (a *Agent[TDeps, TOutput]) processSingleAction(
	ctx context.Context,
	deps *TDeps,
	action any,
) (*TOutput, []toolResultEntry, error) {
	toolUseID := ""
	if _, isTool := action.(Tool[TDeps]); isTool {
		toolUseID = a.Conversation.GetLastToolUseID()
	}

	outcome, err := a.handleAction(ctx, deps, action, toolUseID)
	var toolResults []toolResultEntry
	if err != nil {
		if outcome != nil && outcome.toolResult != nil {
			toolResults = append(toolResults, *outcome.toolResult)
		}
		return nil, toolResults, fmt.Errorf("action error: %w", err)
	}

	if outcome.toolResult != nil {
		toolResults = append(toolResults, *outcome.toolResult)
	}

	return outcome.finalResult, toolResults, nil
}

func (a *Agent[TDeps, TOutput]) processMultipleActionsParallel(
	ctx context.Context,
	deps *TDeps,
	actions []any,
	toolUseIDs []string,
) (*TOutput, []toolResultEntry, error) {
	results := make(chan actionProcessingResult[TOutput], len(actions))
	var wg sync.WaitGroup
	toolIndex := 0

	for i, action := range actions {
		toolUseID := a.getToolUseID(action, toolUseIDs, &toolIndex)

		wg.Add(1)
		go func(idx int, act any, tID string) {
			defer wg.Done()
			outcome, err := a.handleAction(ctx, deps, act, tID)
			results <- actionProcessingResult[TOutput]{
				index:   idx,
				outcome: outcome,
				err:     err,
			}
		}(i, action, toolUseID)
	}

	wg.Wait()
	close(results)

	var (
		firstErr    error
		toolResults []toolResultEntry
		finalResult *TOutput
	)

	for res := range results {
		if res.outcome != nil {
			if res.outcome.toolResult != nil {
				toolResults = append(toolResults, *res.outcome.toolResult)
			}
			if res.err == nil && res.outcome.finalResult != nil {
				finalResult = res.outcome.finalResult
			}
		}

		if res.err != nil && firstErr == nil {
			firstErr = fmt.Errorf("action error: %w", res.err)
		}
	}

	if firstErr != nil {
		return nil, toolResults, firstErr
	}

	return finalResult, toolResults, nil
}

func (a *Agent[TDeps, TOutput]) processMultipleActionsSequential(
	ctx context.Context,
	deps *TDeps,
	actions []any,
	toolUseIDs []string,
) (*TOutput, []toolResultEntry, error) {
	toolIndex := 0
	var (
		finalResult *TOutput
		toolResults []toolResultEntry
		firstErr    error
	)

	for _, action := range actions {
		toolUseID := a.getToolUseID(action, toolUseIDs, &toolIndex)
		outcome, err := a.handleAction(ctx, deps, action, toolUseID)
		if outcome != nil && outcome.toolResult != nil {
			toolResults = append(toolResults, *outcome.toolResult)
		}

		if err != nil && firstErr == nil {
			firstErr = fmt.Errorf("action error: %w", err)
		}

		if err == nil && outcome != nil && outcome.finalResult != nil {
			finalResult = outcome.finalResult
		}
	}

	if firstErr != nil {
		return nil, toolResults, firstErr
	}

	return finalResult, toolResults, nil
}

func (a *Agent[TDeps, TOutput]) getToolUseID(action any, toolUseIDs []string, toolIndex *int) string {
	_, isTool := action.(Tool[TDeps])
	if !isTool {
		return ""
	}

	if *toolIndex >= len(toolUseIDs) {
		a.logger.Debug("getToolUseID", "action", action, "message", "no tool_use id found for action; falling back to automatic linking")
		*toolIndex++
		return ""
	}

	toolUseID := toolUseIDs[*toolIndex]
	*toolIndex++
	return toolUseID
}

func (a *Agent[TDeps, TOutput]) handleAction(
	ctx context.Context,
	deps *TDeps,
	action any,
	toolUseID string,
) (*actionOutcome[TOutput], error) {
	switch v := action.(type) {
	case ResultWrapper[TOutput]:
		return a.handleFinalResult(v)

	case Tool[TDeps]:
		return a.executeTool(ctx, deps, v, toolUseID)

	default:
		return nil, fmt.Errorf("unexpected action type: %T", v)
	}
}

func (a *Agent[TDeps, TOutput]) handleFinalResult(wrapper ResultWrapper[TOutput]) (*actionOutcome[TOutput], error) {
	a.logger.Debug("handleAction", "message", "final result received")
	result := wrapper.Result
	content := formatResultContent(result)
	entry := &toolResultEntry{
		toolUseID: a.Conversation.GetLastToolUseID(),
		content:   content,
		isError:   false,
	}
	return &actionOutcome[TOutput]{
		finalResult: &result,
		toolResult:  entry,
	}, nil
}

func (a *Agent[TDeps, TOutput]) executeTool(
	ctx context.Context,
	deps *TDeps,
	tool Tool[TDeps],
	toolUseID string,
) (*actionOutcome[TOutput], error) {
	a.logger.Debug("handleAction", "executing tool", tool)

	result, err := tool.Run(ctx, deps)
	if err != nil {
		entry := &toolResultEntry{
			toolUseID: toolUseID,
			content:   err.Error(),
			isError:   true,
		}
		return &actionOutcome[TOutput]{toolResult: entry}, fmt.Errorf("tool execution error: %w", err)
	}

	a.logger.Debug("handleAction", "tool result", result)

	return &actionOutcome[TOutput]{
		toolResult: &toolResultEntry{
			toolUseID: toolUseID,
			content:   result,
			isError:   false,
		},
	}, nil
}

func (a *Agent[TDeps, TOutput]) addToolResults(results []toolResultEntry) {
	if len(results) == 0 {
		return
	}

	a.normalizeToolResultIDs(results)

	a.conversationMu.Lock()
	defer a.conversationMu.Unlock()

	blocks := make([]instructor_core.ToolResultBlock, 0, len(results))
	for _, res := range results {
		if res.toolUseID == "" {
			a.Conversation.AddToolResult(res.content, res.isError)
			continue
		}

		blocks = append(blocks, instructor_core.ToolResultBlock{
			ToolUseID: res.toolUseID,
			Content:   res.content,
			IsError:   res.isError,
		})
	}

	if len(blocks) > 0 {
		a.Conversation.AddToolResultMessages(blocks...)
	}
}

func (a *Agent[TDeps, TOutput]) normalizeToolResultIDs(results []toolResultEntry) {
	if len(results) == 0 {
		return
	}

	ids := a.Conversation.GetAllToolUseIDs()
	if len(ids) == 0 {
		return
	}

	used := make(map[string]bool, len(results))
	for _, res := range results {
		if res.toolUseID != "" {
			used[res.toolUseID] = true
		}
	}

	unused := make([]string, 0, len(ids))
	for _, id := range ids {
		if !used[id] {
			unused = append(unused, id)
		}
	}

	assignIdx := 0
	lastID := ""
	if len(ids) > 0 {
		lastID = ids[len(ids)-1]
	}

	for i := range results {
		if results[i].toolUseID != "" {
			continue
		}
		if assignIdx >= len(unused) {
			if lastID != "" {
				results[i].toolUseID = lastID
			} else {
				a.logger.Warn("normalizeToolResultIDs", "message", "no tool_use id available for result; conversation may be inconsistent")
			}
			continue
		}
		results[i].toolUseID = unused[assignIdx]
		assignIdx++
	}
}

func formatResultContent[T any](value T) string {
	if str, ok := any(value).(string); ok {
		return str
	}

	if bytes, err := json.Marshal(value); err == nil {
		return string(bytes)
	}

	return fmt.Sprintf("%v", value)
}
