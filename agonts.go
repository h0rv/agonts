package agonts

import (
	instructor_core "github.com/567-labs/instructor-go/pkg/instructor/core"
)

type Agent[TDeps, TOuput any] struct {
	Deps TDeps

	Model string

	// State
	Conversation *instructor_core.Conversation

	// Options
	Name          string
	SystemPrompt  func(TDeps) string
	Retries       int
	Tools         []Tool[TDeps]
	MaxIterations int
	Debug         bool
}

type Option[TDeps, TOutput any] func(*Agent[TDeps, TOutput])

func New[TDeps, TOutput any](
	model string,
	opts ...Option[TDeps, TOutput],
) *Agent[TDeps, TOutput] {

	const (
		defaultName    = "Agent"
		defaultRetries = 2
	)
	var (
		defaultTools         []Tool[TDeps]      = nil
		defaultSystemPrompt  func(TDeps) string = nil
		defaultMaxIterations                    = 10
		defaultDebug                            = false
	)
	agent := &Agent[TDeps, TOutput]{
		Model:         model,
		Name:          defaultName,
		SystemPrompt:  defaultSystemPrompt,
		Retries:       defaultRetries,
		Tools:         defaultTools,
		MaxIterations: defaultMaxIterations,
		Conversation:  instructor_core.NewConversation(),
		Debug:         defaultDebug,
	}

	for _, opt := range opts {
		opt(agent)
	}

	return agent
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

func WithMaxIterations[TDeps, TOutput any](maxIterations int) Option[TDeps, TOutput] {
	return func(a *Agent[TDeps, TOutput]) {
		a.MaxIterations = maxIterations
	}
}

func WithDebug[TDeps, TOutput any]() Option[TDeps, TOutput] {
	return func(a *Agent[TDeps, TOutput]) {
		a.Debug = true
	}
}
