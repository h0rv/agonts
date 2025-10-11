# agonts: minimal agent framework for Go

Built on [`instructor-go`](https://github.com/567-labs/instructor-go), inspired by [`pydantic-ai`](https://github.com/pydantic/pydantic-ai).

## Getting Started

```go
agent := agonts.New(
    "anthropic:claude-sonnet-4-5", // anthropic:, openai:, google: prefixes are recognised
    agonts.WithTools[Deps, Result](myTool),
)

// Run with per-request configuration
result, err := agent.Run(ctx, agonts.RunRequest[Deps]{
    Prompt: "my prompt",
})
```

Set the appropriate API key environment variables (`ANTHROPIC_API_KEY`, `OPENAI_API_KEY`, or `GOOGLE_GENAI_API_KEY`) and the agent will automatically create the correct `instructor-go` client. If you need custom behaviour, supply your own wrapper with `agonts.WithProvider`.
