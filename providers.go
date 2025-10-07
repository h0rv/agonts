package agonts

import (
	"context"
	"fmt"
	"os"
	"strconv"
	"strings"

	"github.com/567-labs/instructor-go/pkg/instructor"
	instructor_core "github.com/567-labs/instructor-go/pkg/instructor/core"
	instructor_anthropic "github.com/567-labs/instructor-go/pkg/instructor/providers/anthropic"
	instructor_google "github.com/567-labs/instructor-go/pkg/instructor/providers/google"
	instructor_openai "github.com/567-labs/instructor-go/pkg/instructor/providers/openai"
	anthropic "github.com/liushuangls/go-anthropic/v2"
	openai "github.com/sashabaranov/go-openai"
	genai "google.golang.org/genai"
)

const INSTRUCTOR_LOGGING_LEVEL = "warning"

// LLMProvider defines the minimal contract required by the agent loop.
type LLMProvider interface {
	Provider() instructor.Provider
	Call(ctx context.Context, conv *instructor_core.Conversation, model string, unionOpts instructor.UnionOptions) ([]any, any, error)
}

type basicProvider struct {
	id   instructor.Provider
	call func(ctx context.Context, conv *instructor_core.Conversation, model string, unionOpts instructor.UnionOptions) ([]any, any, error)
}

func (p *basicProvider) Provider() instructor.Provider {
	return p.id
}

func (p *basicProvider) Call(
	ctx context.Context,
	conv *instructor_core.Conversation,
	model string,
	unionOpts instructor.UnionOptions,
) ([]any, any, error) {
	return p.call(ctx, conv, model, unionOpts)
}

func defaultProviderForPrefix(prefix string) (LLMProvider, error) {
	switch prefix {
	case "anthropic":
		return newAnthropicProvider()
	case "openai":
		return newOpenAIProvider()
	case "google":
		return newGoogleProvider()
	default:
		return nil, fmt.Errorf("unknown provider prefix %q", prefix)
	}
}

func newAnthropicProvider() (LLMProvider, error) {
	apiKey := os.Getenv("ANTHROPIC_API_KEY")
	if apiKey == "" {
		return nil, fmt.Errorf("ANTHROPIC_API_KEY environment variable is not set")
	}
	maxTokens := resolveAnthropicMaxTokens()

	client := instructor.FromAnthropic(
		anthropic.NewClient(apiKey),
		instructor.WithMode(instructor.ModeToolCall),
		instructor.WithLogging(INSTRUCTOR_LOGGING_LEVEL),
	)

	return &basicProvider{
		id: instructor.ProviderAnthropic,
		call: func(ctx context.Context, conv *instructor_core.Conversation, model string, unionOpts instructor.UnionOptions) ([]any, any, error) {
			system, messages := instructor_anthropic.ConversationToMessages(conv)
			request := anthropic.MessagesRequest{
				Model:    anthropic.Model(model),
				System:   system,
				Messages: messages,
			}
			if maxTokens > 0 {
				request.MaxTokens = maxTokens
			}
			return client.CreateMessagesUnion(ctx, request, unionOpts)
		},
	}, nil
}

func newOpenAIProvider() (LLMProvider, error) {
	apiKey := os.Getenv("OPENAI_API_KEY")
	if apiKey == "" {
		return nil, fmt.Errorf("OPENAI_API_KEY environment variable is not set")
	}

	client := instructor.FromOpenAI(
		openai.NewClient(apiKey),
		instructor.WithMode(instructor.ModeToolCall),
		instructor.WithLogging(INSTRUCTOR_LOGGING_LEVEL),
	)

	return &basicProvider{
		id: instructor.ProviderOpenAI,
		call: func(ctx context.Context, conv *instructor_core.Conversation, model string, unionOpts instructor.UnionOptions) ([]any, any, error) {
			messages := instructor_openai.ConversationToMessages(conv)
			request := openai.ChatCompletionRequest{
				Model:    model,
				Messages: messages,
			}
			return client.CreateChatCompletionUnion(ctx, request, unionOpts)
		},
	}, nil
}

func newGoogleProvider() (LLMProvider, error) {
	apiKey := os.Getenv("GOOGLE_GENAI_API_KEY")
	if apiKey == "" {
		apiKey = os.Getenv("GOOGLE_API_KEY")
	}
	if apiKey == "" {
		return nil, fmt.Errorf("GOOGLE_GENAI_API_KEY (or GOOGLE_API_KEY) environment variable is not set")
	}

	client, err := genai.NewClient(context.Background(), &genai.ClientConfig{
		APIKey: apiKey,
	})
	if err != nil {
		return nil, fmt.Errorf("failed to create Google client: %w", err)
	}

	instructorClient := instructor.FromGoogle(
		client,
		instructor.WithMode(instructor.ModeToolCall),
		instructor.WithLogging(INSTRUCTOR_LOGGING_LEVEL),
	)

	return &basicProvider{
		id: instructor.ProviderGoogle,
		call: func(ctx context.Context, conv *instructor_core.Conversation, model string, unionOpts instructor.UnionOptions) ([]any, any, error) {
			contents := instructor_google.ConversationToContents(conv)
			request := instructor_google.GoogleRequest{
				Model:    model,
				Contents: contents,
			}

			actions, resp, err := instructorClient.CreateChatCompletionUnion(ctx, request, unionOpts)
			if err != nil {
				return nil, nil, err
			}

			full := &genai.GenerateContentResponse{
				Candidates:    resp.Candidates,
				UsageMetadata: resp.UsageMetadata,
			}
			return actions, full, nil
		},
	}, nil
}

func resolveAnthropicMaxTokens() int {
	const fallback = 1024

	raw := strings.TrimSpace(os.Getenv("ANTHROPIC_MAX_TOKENS"))
	if raw == "" {
		return fallback
	}

	value, err := strconv.Atoi(raw)
	if err != nil || value <= 0 {
		return fallback
	}

	return value
}
