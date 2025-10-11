package agonts

import (
	"log/slog"
	"sync"

	instructor_core "github.com/567-labs/instructor-go/pkg/instructor/core"
)

type Agent[TDeps, TOutput any] struct {
	logger *slog.Logger
	Deps   TDeps

	Model string

	// State
	Conversation   *instructor_core.Conversation
	Provider       LLMProvider
	conversationMu sync.Mutex

	// Options
	Name                  string
	SystemPrompt          func(TDeps) string
	Retries               int
	Tools                 []Tool[TDeps]
	MaxIterations         int // -1 disables max iterations
	UnionDiscriminator    string
	ParallelToolExecution bool
}

type Option[TDeps, TOutput any] func(*Agent[TDeps, TOutput])

type RunRequest[TDeps any] struct {
	Prompt string
	Deps   TDeps
}

func New[TDeps, TOutput any](
	model string,
	opts ...Option[TDeps, TOutput],
) *Agent[TDeps, TOutput] {

	const (
		defaultName                  = "Agent"
		defaultRetries               = 1
		defaultUnionDiscriminator    = "type"
		defaultParallelToolExecution = true
		defaultMaxIterations         = 50
	)
	var (
		defaultLogger       *slog.Logger       = slog.Default()
		defaultTools        []Tool[TDeps]      = nil
		defaultSystemPrompt func(TDeps) string = nil
	)

	agent := &Agent[TDeps, TOutput]{
		logger:                defaultLogger,
		Model:                 model,
		Name:                  defaultName,
		SystemPrompt:          defaultSystemPrompt,
		Retries:               defaultRetries,
		Tools:                 defaultTools,
		MaxIterations:         defaultMaxIterations,
		Conversation:          instructor_core.NewConversation(),
		UnionDiscriminator:    defaultUnionDiscriminator,
		ParallelToolExecution: defaultParallelToolExecution,
	}

	for _, opt := range opts {
		opt(agent)
	}

	return agent
}

func WithLogger[TDeps, TOutput any](logger *slog.Logger) Option[TDeps, TOutput] {
	return func(agent *Agent[TDeps, TOutput]) {
		agent.logger = logger
	}
}

func WithName[TDeps, TOutput any](name string) Option[TDeps, TOutput] {
	return func(agent *Agent[TDeps, TOutput]) {
		agent.Name = name
	}
}

func WithSystemPrompt[TDeps, TOutput any](prompt string) Option[TDeps, TOutput] {
	return func(a *Agent[TDeps, TOutput]) {
		a.SystemPrompt = func(deps TDeps) string {
			return prompt
		}
	}
}

func WithSystemPromptFunc[TDeps, TOutput any](fn func(TDeps) string) Option[TDeps, TOutput] {
	return func(a *Agent[TDeps, TOutput]) {
		a.SystemPrompt = fn
	}
}

func WithTools[TDeps any, TOutput any](tools ...Tool[TDeps]) Option[TDeps, TOutput] {
	return func(a *Agent[TDeps, TOutput]) {
		a.Tools = append(a.Tools, tools...)
	}
}

func WithRetries[TDeps, TOutput any](retries int) Option[TDeps, TOutput] {
	return func(a *Agent[TDeps, TOutput]) {
		if retries >= 0 {
			a.Retries = retries
		}
	}
}

func WithMaxIterations[TDeps, TOutput any](maxIterations int) Option[TDeps, TOutput] {
	return func(a *Agent[TDeps, TOutput]) {
		a.MaxIterations = maxIterations
	}
}

func WithoutMaxIterations[TDeps, TOutput any]() Option[TDeps, TOutput] {
	return func(a *Agent[TDeps, TOutput]) {
		a.MaxIterations = -1
	}
}

func WithProvider[TDeps, TOutput any](provider LLMProvider) Option[TDeps, TOutput] {
	return func(a *Agent[TDeps, TOutput]) {
		a.Provider = provider
		if a.Conversation != nil && provider != nil {
			a.Conversation.SetProvider(provider.Provider())
		}
	}
}

func WithUnionDiscriminator[TDeps, TOutput any](discriminator string) Option[TDeps, TOutput] {
	return func(a *Agent[TDeps, TOutput]) {
		if discriminator != "" {
			a.UnionDiscriminator = discriminator
		}
	}
}

func WithParallelToolExecution[TDeps, TOutput any]() Option[TDeps, TOutput] {
	return func(a *Agent[TDeps, TOutput]) {
		a.ParallelToolExecution = true
	}
}

func WithSequentialToolExecution[TDeps, TOutput any]() Option[TDeps, TOutput] {
	return func(a *Agent[TDeps, TOutput]) {
		a.ParallelToolExecution = false
	}
}
