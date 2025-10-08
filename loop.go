package agonts

import (
	"context"
	"fmt"
	"sync"

	"github.com/567-labs/instructor-go/pkg/instructor"
	instructor_core "github.com/567-labs/instructor-go/pkg/instructor/core"
)

type ResultWrapper[TOutput any] struct {
	Type   string  `json:"type" jsonschema:"const=result"`
	Result TOutput `json:"result"`
}

func (a *Agent[TDeps, TOutput]) Run(ctx context.Context, deps *TDeps, prompt string) (*TOutput, error) {
	if err := a.initialize(deps); err != nil {
		return nil, err
	}

	model, err := a.setupProvider()
	if err != nil {
		return nil, err
	}

	a.Conversation.AddUserMessage(prompt)

	return a.runIterationLoop(ctx, deps, model)
}

func (a *Agent[TDeps, TOutput]) initialize(deps *TDeps) error {
	if a.Conversation == nil {
		a.Conversation = instructor_core.NewConversation()
	}

	if a.SystemPrompt != nil && a.Conversation.Length() == 0 {
		a.Conversation.AddSystemMessage(a.SystemPrompt(*deps))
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
		result, err := a.handleIteration(ctx, deps, model, iteration)
		if err != nil {
			return nil, fmt.Errorf("iteration error: %w", err)
		}

		if result != nil {
			return result, nil
		}
	}

	return nil, fmt.Errorf("max iterations (%d) reached without result", a.MaxIterations)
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
	return a.processActions(ctx, deps, actions, toolUseIDs)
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
) (*TOutput, error) {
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
) (*TOutput, error) {
	toolUseID := ""
	if _, isTool := action.(Tool[TDeps]); isTool {
		toolUseID = a.Conversation.GetLastToolUseID()
	}

	result, isFinal, err := a.handleAction(ctx, deps, action, toolUseID)
	if err != nil {
		return nil, fmt.Errorf("action error: %w", err)
	}

	if isFinal {
		return a.extractFinalResult(result)
	}

	return nil, nil
}

func (a *Agent[TDeps, TOutput]) processMultipleActionsParallel(
	ctx context.Context,
	deps *TDeps,
	actions []any,
	toolUseIDs []string,
) (*TOutput, error) {
	type actionResult struct {
		index   int
		result  any
		isFinal bool
		err     error
	}

	results := make(chan actionResult, len(actions))
	var wg sync.WaitGroup
	toolIndex := 0

	for i, action := range actions {
		toolUseID := a.getToolUseID(action, toolUseIDs, &toolIndex)

		wg.Add(1)
		go func(idx int, act any, tID string) {
			defer wg.Done()
			result, isFinal, err := a.handleAction(ctx, deps, act, tID)
			results <- actionResult{
				index:   idx,
				result:  result,
				isFinal: isFinal,
				err:     err,
			}
		}(i, action, toolUseID)
	}

	wg.Wait()
	close(results)

	// Check for final result or errors
	for res := range results {
		if res.err != nil {
			return nil, fmt.Errorf("action error: %w", res.err)
		}

		if res.isFinal {
			return a.extractFinalResult(res.result)
		}
	}

	return nil, nil
}

func (a *Agent[TDeps, TOutput]) processMultipleActionsSequential(
	ctx context.Context,
	deps *TDeps,
	actions []any,
	toolUseIDs []string,
) (*TOutput, error) {
	toolIndex := 0

	for _, action := range actions {
		toolUseID := a.getToolUseID(action, toolUseIDs, &toolIndex)
		result, isFinal, err := a.handleAction(ctx, deps, action, toolUseID)
		if err != nil {
			return nil, fmt.Errorf("action error: %w", err)
		}

		if isFinal {
			return a.extractFinalResult(result)
		}
	}

	return nil, nil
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

func (a *Agent[TDeps, TOutput]) extractFinalResult(result any) (*TOutput, error) {
	output, ok := result.(TOutput)
	if !ok {
		return nil, fmt.Errorf("final result type mismatch")
	}
	return &output, nil
}

func (a *Agent[TDeps, TOutput]) handleAction(
	ctx context.Context,
	deps *TDeps,
	action any,
	toolUseID string,
) (any, bool, error) {
	switch v := action.(type) {
	case ResultWrapper[TOutput]:
		return a.handleFinalResult(v)

	case Tool[TDeps]:
		return a.executeTool(ctx, deps, v, toolUseID)

	default:
		return nil, false, fmt.Errorf("unexpected action type: %T", v)
	}
}

func (a *Agent[TDeps, TOutput]) handleFinalResult(wrapper ResultWrapper[TOutput]) (any, bool, error) {
	a.logger.Debug("handleAction", "message", "final result received")
	return wrapper.Result, true, nil
}

func (a *Agent[TDeps, TOutput]) executeTool(
	ctx context.Context,
	deps *TDeps,
	tool Tool[TDeps],
	toolUseID string,
) (any, bool, error) {
	a.logger.Debug("handleAction", "executing tool", tool)

	result, err := tool.Run(ctx, deps)
	if err != nil {
		return nil, false, fmt.Errorf("tool execution error: %w", err)
	}

	a.logger.Debug("handleAction", "tool result", result)
	a.addToolResult(toolUseID, result)

	return result, false, nil
}

func (a *Agent[TDeps, TOutput]) addToolResult(toolUseID string, result string) {
	if toolUseID != "" {
		a.Conversation.AddToolResultMessage(toolUseID, result, false)
	} else {
		a.Conversation.AddToolResult(result, false)
	}
}
