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

func (a *Agent[TDeps, TOutput]) resolveProvider() (LLMProvider, string, error) {
	model := strings.TrimSpace(a.Model)
	if model == "" {
		return nil, "", fmt.Errorf("model name is empty")
	}

	prefix, modelName := a.parseModelString(model)
	provider, err := a.resolveProviderFromPrefix(prefix, modelName)
	if err != nil {
		return nil, "", err
	}

	return provider, modelName, nil
}

func (a *Agent[TDeps, TOutput]) parseModelString(model string) (string, string) {
	prefixRaw, base := splitModelPrefix(model)
	prefix := strings.ToLower(strings.TrimSpace(prefixRaw))
	modelName := strings.TrimSpace(base)
	return prefix, modelName
}

func (a *Agent[TDeps, TOutput]) resolveProviderFromPrefix(prefix, modelName string) (LLMProvider, error) {
	if prefix == "" {
		return a.validateProviderWithoutPrefix()
	}

	if modelName == "" {
		return nil, fmt.Errorf("model %q is missing an identifier after prefix %q", a.Model, prefix)
	}

	if a.Provider == nil {
		return defaultProviderForPrefix(prefix)
	}

	return a.validateProviderWithPrefix(prefix)
}

func (a *Agent[TDeps, TOutput]) validateProviderWithoutPrefix() (LLMProvider, error) {
	if a.Provider == nil {
		return nil, fmt.Errorf("no provider configured; prefix the model with anthropic:, openai:, google: or supply WithProvider")
	}
	return a.Provider, nil
}

func (a *Agent[TDeps, TOutput]) validateProviderWithPrefix(prefix string) (LLMProvider, error) {
	expected := providerPrefix(a.Provider.Provider())
	if expected != "" && prefix != expected {
		return nil, fmt.Errorf("model prefix %q does not match configured provider (%s)", prefix, expected)
	}
	return a.Provider, nil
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
