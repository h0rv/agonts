package agonts

import (
	"context"
	"fmt"
	"os"

	"github.com/567-labs/instructor-go/pkg/instructor"
	instructor_anthropic "github.com/567-labs/instructor-go/pkg/instructor/providers/anthropic"
	"github.com/liushuangls/go-anthropic/v2"
)

type ResultWrapper[TOutput any] struct {
	Type   string  `json:"type" jsonschema:"const=result"`
	Result TOutput `json:"result"`
}

func (a *Agent[TDeps, TOutput]) Run(ctx context.Context, deps TDeps, prompt string) (*TOutput, error) {
	client := instructor.FromAnthropic(
		anthropic.NewClient(os.Getenv("ANTHROPIC_API_KEY")),
		instructor.WithMode(instructor.ModeToolCall),
		instructor.WithMaxRetries(1),
		// instructor.WithLogging("debug"),
	)

	if a.SystemPrompt != nil {
		a.Conversation.AddSystemMessage(a.SystemPrompt(deps))
	}
	a.Conversation.AddUserMessage(prompt)

	iteration := 0
	for iteration < a.MaxIterations {
		result, err := a.handleIteration(ctx, deps, client, iteration)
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
	client *instructor.InstructorAnthropic,
	iteration int,
) (*TOutput, error) {
	if a.Debug {
		fmt.Printf("\n=== Iteration %d ===\n", iteration)
	}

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

	system, messages := instructor_anthropic.ConversationToMessages(a.Conversation)

	actions, resp, err := client.CreateMessagesUnion(
		ctx,
		anthropic.MessagesRequest{
			Model:     anthropic.Model(a.Model),
			System:    system,
			Messages:  messages,
			MaxTokens: 25000,
		},
		instructor.UnionOptions{
			Discriminator: "type",
			Variants:      variants,
		},
	)
	if err != nil {
		return nil, fmt.Errorf("chat completion error (iteration %d): %w", iteration, err)
	}

	results := []any{}
	for _, action := range actions {
		result, finalOutput, err := a.handleAction(ctx, deps, action, resp)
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

	if a.Debug {
		fmt.Printf("→ Results: %+v\n", results)
	}

	return nil, nil
}

func (a *Agent[TDeps, TOutput]) handleAction(
	ctx context.Context,
	deps TDeps,
	action any,
	resp any,
) (any, bool, error) {
	switch v := action.(type) {

	case ResultWrapper[TOutput]:
		finalResult := v.Result
		if a.Debug {
			fmt.Printf("✓ Final result received\n")
		}
		return finalResult, true, nil

	case Tool[TDeps]:
		if a.Debug {
			fmt.Printf("→ Executing tool: %T\n", v)
			fmt.Printf("  → Tool arguments: %+v\n", v)
			fmt.Printf("\n")
		}

		toolResult, err := v.Run(ctx, deps)
		if err != nil {
			return nil, false, fmt.Errorf("tool execution error: %w", err)
		}

		if a.Debug {
			fmt.Printf("← Tool result: %s\n", toolResult)
		}

		a.Conversation.AddResponseWithToolResult(resp, toolResult, false)

		return toolResult, false, nil

	default:
		return nil, false, fmt.Errorf("unexpected action type: %T", v)
	}
}

func (a *Agent[TDeps, TOutput]) RunStream(ctx context.Context, deps TDeps, prompt string) (*TOutput, error) {
	return nil, fmt.Errorf("not implemented")
}
