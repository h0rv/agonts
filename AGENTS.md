# CLAUDE.md

## Project Overview

`agonts` is a minimal agent framework for Go, built on [`instructor-go`](https://github.com/567-labs/instructor-go) and inspired by [`pydantic-ai`](https://github.com/pydantic/pydantic-ai). It provides a type-safe way to build LLM agents with tools that can interact with multiple providers (Anthropic, OpenAI, Google).

## Development Commands

### Building and Running
```bash
# Build the project
go build ./...

# Run the example agent
go run examples/coding_agent/main.go

# Run tests
go test ./...

# Run a specific test
go test -run TestName ./...

# Get dependencies
go get ./...

# Update dependencies
go mod tidy
```

### Environment Variables
Set the appropriate API key for your chosen provider:
- `ANTHROPIC_API_KEY` - for Anthropic/Claude models
- `OPENAI_API_KEY` - for OpenAI models
- `GOOGLE_GENAI_API_KEY` or `GOOGLE_API_KEY` - for Google models
- `ANTHROPIC_MAX_TOKENS` - optional, defaults to 1024 for Anthropic

## Architecture

### Core Components

**Agent (`agent.go`)**: The central type `Agent[TDeps, TOutput]` is generic over:
- `TDeps`: Dependency injection type passed to tools
- `TOutput`: The final result type the agent produces

**Execution Loop (`loop.go`)**: Implements the agent's agentic loop:
1. Calls the LLM provider with available tools as a union type
2. Provider returns either a tool call or a final result (`ResultWrapper[TOutput]`)
3. If tool(s) are called, executes them (parallel by default, sequential if configured)
4. Adds tool results to conversation and continues loop
5. Returns when `ResultWrapper[TOutput]` is received or max iterations reached

**Provider Abstraction (`providers.go`)**:
- Model string format: `"<provider>:<model>"` (e.g., `"anthropic:claude-sonnet-4-5"`, `"openai:gpt-5"`)
- Automatically creates the appropriate provider from the prefix
- Uses `instructor-go`'s union types to represent tool calls and results in a single structured response
- `LLMProvider` interface allows custom provider implementations via `WithProvider()`

**Tools (`tool.go`)**:
- Tools implement `Tool[TDeps]` interface with a `Run(ctx, *TDeps) (string, error)` method
- Tools are structs with JSON schema tags for LLM function calling
- Must have a `Type` field with `jsonschema:"const=<tool_name>"` for union discrimination
- Tool execution utilities support both sequential and parallel execution patterns

**Streaming (`loop_stream.go`)**: Currently not implemented (placeholder)

### Key Design Patterns

1. **Union-based Tool Calling**: Uses `instructor-go`'s union types to handle multiple possible actions (tools or final result) in a single LLM response. The discriminator field (default: `"type"`) distinguishes between different tools and the final result wrapper.

2. **Generic Dependency Injection**: The `TDeps` type parameter allows passing arbitrary context/dependencies to tools without the framework needing to know about them.

3. **Conversation State**: `instructor_core.Conversation` maintains the full message history including system prompts, user messages, assistant responses, and tool results. The conversation is preserved across iterations.

4. **Parallel Tool Execution**: By default, when multiple tools are called in a single LLM response, they execute concurrently using goroutines. This can be disabled with `WithSequentialToolExecution()`.

5. **Tool Use ID Tracking**: The framework tracks `tool_use_id`s from the LLM response and associates them with tool results for proper conversation threading (falls back to automatic linking if IDs are unavailable).

### File Structure

- `agent.go` - Agent type definition and configuration options
- `loop.go` - Main execution loop and iteration handling
- `loop_stream.go` - Streaming support (not yet implemented)
- `tool.go` - Tool interface and execution utilities
- `providers.go` - LLM provider abstraction and default implementations
- `examples/coding_agent/main.go` - Example showing agent with multiple tools

## Creating Tools

Tools must:
1. Have a struct type with a `Type` field using `jsonschema:"const=<tool_name>"`
2. Include JSON schema tags on fields to describe parameters to the LLM
3. Implement `Tool[TDeps]` interface: `Run(ctx context.Context, deps *TDeps) (string, error)`

Example:
```go
type SearchTool[TDeps any] struct {
    Type  string `json:"type" jsonschema:"const=search"`
    Query string `json:"query" jsonschema:"description=Search query"`
}

func (s SearchTool[TDeps]) Run(ctx context.Context, deps *TDeps) (string, error) {
    // Implementation
    return "search results", nil
}
```

## Agent Configuration

Key options when creating an agent:
- `WithTools[TDeps, TOutput](...Tool[TDeps])` - Add tools the agent can use
- `WithSystemPrompt[TDeps, TOutput](string)` - Static system prompt
- `WithSystemPromptFunc[TDeps, TOutput](func(TDeps) string)` - Dynamic system prompt based on deps
- `WithMaxIterations[TDeps, TOutput](int)` - Maximum agentic loop iterations (default: 10)
- `WithProvider[TDeps, TOutput](LLMProvider)` - Custom provider implementation
- `WithParallelToolExecution()` / `WithSequentialToolExecution()` - Control tool execution concurrency
- `WithUnionDiscriminator[TDeps, TOutput](string)` - Change the discriminator field (default: "type")
