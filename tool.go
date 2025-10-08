package agonts

import (
	"context"
	"fmt"
	"sync"
)

type Tool[TDeps any] interface {
	Run(ctx context.Context, deps *TDeps) (string, error)
}

// ToolResult represents the result of a tool execution
type ToolResult struct {
	Index  int
	Result string
	Error  error
}

// ExecuteTools runs multiple tools sequentially
func ExecuteTools[TDeps any](ctx context.Context, deps *TDeps, tools *[]Tool[TDeps]) ([]string, error) {
	results := make([]string, len(*tools))

	for i, tool := range *tools {
		result, err := tool.Run(ctx, deps)
		if err != nil {
			return nil, fmt.Errorf("tool %d failed: %w", i, err)
		}
		results[i] = result
	}

	return results, nil
}

// ExecuteToolsParallel runs multiple tools in parallel
func ExecuteToolsParallel[TDeps any](ctx context.Context, deps *TDeps, tools *[]Tool[TDeps]) ([]string, error) {
	if len(*tools) == 0 {
		return []string{}, nil
	}

	if len(*tools) == 1 {
		result, err := (*tools)[0].Run(ctx, deps)
		if err != nil {
			return nil, err
		}
		return []string{result}, nil
	}

	results := make(chan ToolResult, len(*tools))
	var wg sync.WaitGroup

	for i, tool := range *tools {
		wg.Add(1)
		go func(idx int, t Tool[TDeps]) {
			defer wg.Done()
			result, err := t.Run(ctx, deps)
			results <- ToolResult{
				Index:  idx,
				Result: result,
				Error:  err,
			}
		}(i, tool)
	}

	wg.Wait()
	close(results)

	return collectToolResults(results, len(*tools))
}

func collectToolResults(results chan ToolResult, count int) ([]string, error) {
	output := make([]string, count)

	for res := range results {
		if res.Error != nil {
			return nil, fmt.Errorf("tool %d failed: %w", res.Index, res.Error)
		}
		output[res.Index] = res.Result
	}

	return output, nil
}

// ExecuteToolWithTimeout runs a single tool with context timeout handling
func ExecuteToolWithTimeout[TDeps any](ctx context.Context, deps *TDeps, tool Tool[TDeps]) (string, error) {
	resultChan := make(chan ToolResult, 1)

	go func() {
		result, err := tool.Run(ctx, deps)
		resultChan <- ToolResult{Result: result, Error: err}
	}()

	select {
	case <-ctx.Done():
		return "", ctx.Err()
	case res := <-resultChan:
		return res.Result, res.Error
	}
}

// ExecuteToolsParallelWithErrors runs multiple tools in parallel and collects all errors
func ExecuteToolsParallelWithErrors[TDeps any](ctx context.Context, deps *TDeps, tools *[]Tool[TDeps]) ([]string, []error) {
	if len(*tools) == 0 {
		return []string{}, []error{}
	}

	results := make(chan ToolResult, len(*tools))
	var wg sync.WaitGroup

	for i, tool := range *tools {
		wg.Add(1)
		go func(idx int, t Tool[TDeps]) {
			defer wg.Done()
			result, err := t.Run(ctx, deps)
			results <- ToolResult{
				Index:  idx,
				Result: result,
				Error:  err,
			}
		}(i, tool)
	}

	wg.Wait()
	close(results)

	return collectToolResultsWithErrors(results, len(*tools))
}

func collectToolResultsWithErrors(results chan ToolResult, count int) ([]string, []error) {
	output := make([]string, count)
	errors := make([]error, count)

	for res := range results {
		output[res.Index] = res.Result
		errors[res.Index] = res.Error
	}

	return output, errors
}
