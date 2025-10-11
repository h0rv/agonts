package tools

import (
	"context"
	"fmt"
	"os"

	"github.com/h0rv/agonts"
)

type GrepToolDeps any

type GrepFileTool[GrepToolDeps any] struct {
	Type     string `json:"type" jsonschema:"const=grep_file"`
	FilePath string `json:"file_path"`
}

func (g GrepFileTool[GrepToolDeps]) Run(ctx context.Context, deps *GrepToolDeps) (string, error) {
	fmt.Printf("Running GrepFileTool with args: %v", g)

	fileInfo, err := os.Stat(g.FilePath)
	if err != nil {
		return "", fmt.Errorf("failed to stat file %s: %w", g.FilePath, err)
	}
	if fileInfo.IsDir() {
		return "", fmt.Errorf("file %s is a directory", g.FilePath)
	}

	// TODO: clean and check path
	content, err := os.ReadFile(g.FilePath)
	if err != nil {
		return "", err
	}
	return string(content), nil
}

var _ agonts.Tool[GrepToolDeps] = &GrepFileTool[GrepToolDeps]{}
