package agonts

import (
	"context"
	"fmt"
	"strings"

	"github.com/567-labs/instructor-go/pkg/instructor"
	instructor_core "github.com/567-labs/instructor-go/pkg/instructor/core"
)

type ResultWrapper[TOutput any] struct {
	Type   string  `json:"type" jsonschema:"const=result"`
	Result TOutput `json:"result"`
}

func (a *Agent[TDeps, TOutput]) Run(ctx context.Context, deps TDeps, prompt string) (*TOutput, error) {
	provider, model, err := a.resolveProvider()
	if err != nil {
		return nil, err
	}

	a.Provider = provider

	if a.Conversation == nil {
		a.Conversation = instructor_core.NewConversation()
	}

	if a.Conversation.GetProvider() == "" {
		a.Conversation.SetProvider(a.Provider.Provider())
	}

	if a.SystemPrompt != nil && a.Conversation.Length() == 0 {
		a.Conversation.AddSystemMessage(a.SystemPrompt(deps))
	}
	a.Conversation.AddUserMessage(prompt)

	iteration := 0
	for iteration < a.MaxIterations {
		result, err := a.handleIteration(ctx, deps, model, iteration)
		if err != nil {
			return nil, fmt.Errorf("iteration error: %w", err)
		}

		if result != nil {
			return result, nil
		}

		iteration++
	}

	return nil, fmt.Errorf("max iterations (%d) reached without result", a.MaxIterations)
}

func (a *Agent[TDeps, TOutput]) handleIteration(
	ctx context.Context,
	deps TDeps,
	model string,
	iteration int,
) (*TOutput, error) {
	a.logger.Debug("handleIteration", "iteration", iteration)

	if iteration >= a.MaxIterations {
		return nil, fmt.Errorf("max iterations (%d) reached", a.MaxIterations)
	}

	// Create union variants
	variants := []any{}
	for _, tool := range a.Tools {
		variants = append(variants, tool)
	}

	var output TOutput
	variants = append(variants, ResultWrapper[TOutput]{
		Type:   "result",
		Result: output,
	})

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
		return nil, fmt.Errorf("chat completion error (iteration %d): %w", iteration, err)
	}

	if resp != nil {
		if err := a.Conversation.AddResponse(resp); err != nil {
			return nil, fmt.Errorf("failed to update conversation with response: %w", err)
		}
	}

	hasToolAction := false
	for _, action := range actions {
		if _, ok := action.(Tool[TDeps]); ok {
			hasToolAction = true
			break
		}
	}

	var toolUseIDs []string
	if hasToolAction {
		if resp == nil {
			return nil, fmt.Errorf("tool actions require a provider response payload")
		}
		toolUseIDs = a.Conversation.GetAllToolUseIDs()
	}
	toolIndex := 0

	results := []any{}
	for _, action := range actions {
		var toolUseID string
		if _, ok := action.(Tool[TDeps]); ok {
			if toolIndex < len(toolUseIDs) {
				toolUseID = toolUseIDs[toolIndex]
			} else {
				a.logger.Debug("handleIteration", "action", action, "message", "no tool_use id found for action; falling back to automatic linking")
				toolUseID = ""
			}
			toolIndex++
		}

		result, finalOutput, err := a.handleAction(ctx, deps, action, toolUseID)
		if err != nil {
			return nil, fmt.Errorf("action error: %w", err)
		}

		if finalOutput {
			output, ok := result.(TOutput)
			if !ok {
				return nil, fmt.Errorf("final result type mismatch")
			}
			return &output, nil
		}

		results = append(results, result)
	}

	a.logger.Debug("handleIteration", "results", results)

	return nil, nil
}

func (a *Agent[TDeps, TOutput]) handleAction(
	ctx context.Context,
	deps TDeps,
	action any,
	toolUseID string,
) (any, bool, error) {
	switch v := action.(type) {

	case ResultWrapper[TOutput]:
		finalResult := v.Result
		a.logger.Debug("handleAction", "message", "final result received")
		return finalResult, true, nil

	case Tool[TDeps]:
		a.logger.Debug("handleAction", "executing tool", v)
		a.logger.Debug("handleAction", "tool arguments", v)

		toolResult, err := v.Run(ctx, deps)
		if err != nil {
			return nil, false, fmt.Errorf("tool execution error: %w", err)
		}

		a.logger.Debug("handleAction", "tool result", toolResult)

		if toolUseID != "" {
			a.Conversation.AddToolResultMessage(toolUseID, toolResult, false)
		} else {
			a.Conversation.AddToolResult(toolResult, false)
		}

		return toolResult, false, nil

	default:
		return nil, false, fmt.Errorf("unexpected action type: %T", v)
	}
}

func (a *Agent[TDeps, TOutput]) resolveProvider() (LLMProvider, string, error) {
	model := strings.TrimSpace(a.Model)
	if model == "" {
		return nil, "", fmt.Errorf("model name is empty")
	}

	provider := a.Provider
	prefixRaw, base := splitModelPrefix(model)
	prefix := strings.ToLower(strings.TrimSpace(prefixRaw))

	if prefix != "" {
		model = strings.TrimSpace(base)
		if model == "" {
			return nil, "", fmt.Errorf("model %q is missing an identifier after prefix %q", a.Model, prefix)
		}
		if provider == nil {
			var err error
			provider, err = defaultProviderForPrefix(prefix)
			if err != nil {
				return nil, "", err
			}
		} else {
			expected := providerPrefix(provider.Provider())
			if expected != "" && prefix != expected {
				return nil, "", fmt.Errorf("model prefix %q does not match configured provider (%s)", prefix, expected)
			}
		}
	} else if provider == nil {
		return nil, "", fmt.Errorf("no provider configured; prefix the model with anthropic:, openai:, google: or supply WithProvider")
	}

	if provider == nil {
		return nil, "", fmt.Errorf("provider configuration missing for model %q", a.Model)
	}

	return provider, model, nil
}

func splitModelPrefix(model string) (string, string) {
	idx := strings.Index(model, ":")
	if idx <= 0 {
		return "", model
	}
	prefix := model[:idx]
	base := model[idx+1:]
	return prefix, base
}

func providerPrefix(provider instructor.Provider) string {
	switch provider {
	case instructor.ProviderAnthropic:
		return "anthropic"
	case instructor.ProviderOpenAI:
		return "openai"
	case instructor.ProviderGoogle:
		return "google"
	default:
		return ""
	}
}

func (a *Agent[TDeps, TOutput]) RunStream(ctx context.Context, deps TDeps, prompt string) (*TOutput, error) {
	return nil, fmt.Errorf("not implemented")
}
