package tools

import (
	"context"
	"fmt"
	"os"

	"github.com/h0rv/agonts"
)

type ListDirectoryToolDeps any

type ListDirectoryTool[ListDirectoryToolDeps any] struct {
	Type          string `json:"type" jsonschema:"const=list_directory"`
	DirectoryPath string `json:"directory_path"`
}

func (l ListDirectoryTool[ListDirectoryToolDeps]) Run(ctx context.Context, deps *ListDirectoryToolDeps) (string, error) {
	fmt.Printf("Running ListDirectoryTool with args: %v\n", l)

	entries, err := os.ReadDir(l.DirectoryPath)
	if err != nil {
		return "", fmt.Errorf("failed to read directory %s: %w", l.DirectoryPath, err)
	}

	if len(entries) == 0 {
		return fmt.Sprintf("Directory %s is empty", l.DirectoryPath), nil
	}

	var result string
	result = fmt.Sprintf("Contents of %s:\n", l.DirectoryPath)
	for _, entry := range entries {
		entryType := "file"
		if entry.IsDir() {
			entryType = "dir"
		}
		result += fmt.Sprintf("  [%s] %s\n", entryType, entry.Name())
	}

	return result, nil
}

var _ agonts.Tool[GrepToolDeps] = &GrepFileTool[GrepToolDeps]{}
