package main

import (
	"context"
	"fmt"
	"os"
	"strings"

	"github.com/h0rv/agonts"
)

type AgentDeps struct {
}

type SearchTool[TDeps any] struct {
	Type  string `json:"type" jsonschema:"const=search"`
	Query string `json:"query" jsonschema:"description=Search query to execute"`
}

func (s SearchTool[TDeps]) Run(ctx context.Context, deps *TDeps) (string, error) {
	return fmt.Sprintf("Search results for: %s\n- Result 1: Go is a programming language\n- Result 2: Go has excellent concurrency support", s.Query), nil
}

var _ agonts.Tool[AgentDeps] = SearchTool[AgentDeps]{}

type LookupTool[TDeps any] struct {
	Type    string `json:"type" jsonschema:"const=lookup"`
	Keyword string `json:"keyword" jsonschema:"description=Keyword to look up details for"`
}

func (l LookupTool[TDeps]) Run(ctx context.Context, deps *TDeps) (string, error) {
	return fmt.Sprintf("Details for '%s':\nGo's interface system allows for flexible and composable designs. Interfaces define behavior contracts that types can implement.", l.Keyword), nil
}

var _ agonts.Tool[AgentDeps] = LookupTool[AgentDeps]{}

// Create tool instances that implement the agonts.Tool interface
var ()

func main() {
	ctx := context.Background()

	systemPrompt := `You are a helpful research agent that can use tools to answer questions.

IMPORTANT INSTRUCTIONS:
1. Use the available tools to gather information systematically
2. After receiving a tool result, move on to the next step - do not call the same tool again
3. Once you have gathered sufficient information, provide your final answer

Available tools:
- search: Search for general information
- lookup: Look up detailed information about a specific keyword

Work through the tools step by step, then return your final result.
`

	// Create the agent with tools and system prompt
	agent := agonts.New(
		// "anthropic:claude-sonnet-4-5",
		"openai:gpt-5",
		agonts.WithName[AgentDeps, string]("CodingAgent"),
		agonts.WithSystemPrompt[AgentDeps, string](systemPrompt),
		agonts.WithTools[AgentDeps, string](
			SearchTool[AgentDeps]{},
			LookupTool[AgentDeps]{},
		),
	)

	// Run the agent with a goal
	goal := "Search for information about Go programming language, then lookup details about interfaces, and provide a summary."

	fmt.Printf("Goal: %s\n", goal)
	fmt.Println(strings.Repeat("=", 80))

	// Create a simple dependency struct (empty in this case)
	deps := &AgentDeps{}

	// Run the agent
	result, err := agent.Run(ctx, deps, goal)
	if err != nil {
		fmt.Printf("Error: %v\n", err)
		os.Exit(1)
	}

	fmt.Println(strings.Repeat("=", 80))
	fmt.Printf("\nFinal Answer:\n%s\n", *result)
}
