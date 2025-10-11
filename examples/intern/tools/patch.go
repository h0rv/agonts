package tools

import (
	"context"
	"fmt"
	"os"
	"path"
	"strings"

	"github.com/h0rv/agonts"
)

type PatchToolDeps any

type PatchFileTool[PatchToolDeps any] struct {
	Type           string `json:"type" jsonschema:"const=edit_file"`
	FilePath       string `json:"file_path"`
	OriginalString string `json:"original_string"`
	NewString      string `json:"new_string"`
}

func (e *PatchFileTool[PatchToolDeps]) Run(ctx context.Context, deps *PatchToolDeps) (string, error) {
	fmt.Printf("Running PatchFileTool with args: %v", e)

	if e.FilePath == "" || e.OriginalString == e.NewString {
		return "", fmt.Errorf("invalid input parameters")
	}

	content, err := os.ReadFile(e.FilePath)
	if err != nil {
		if os.IsNotExist(err) && e.OriginalString == "" {
			return createNewFile(e.FilePath, e.NewString)
		}
		return "", err
	}

	oldContent := string(content)
	newContent := strings.ReplaceAll(oldContent, e.OriginalString, e.NewString)

	if oldContent == newContent && e.OriginalString != "" {
		return "", fmt.Errorf("old_str not found in file")
	}

	err = os.WriteFile(e.FilePath, []byte(newContent), 0644)
	if err != nil {
		return "", err
	}

	return "OK", nil
}

var _ agonts.Tool[PatchToolDeps] = &PatchFileTool[PatchToolDeps]{}

func createNewFile(filePath, content string) (string, error) {
	dir := path.Dir(filePath)
	if dir != "." {
		err := os.MkdirAll(dir, 0755)
		if err != nil {
			return "", fmt.Errorf("failed to create directory: %w", err)
		}
	}

	err := os.WriteFile(filePath, []byte(content), 0644)
	if err != nil {
		return "", fmt.Errorf("failed to create file: %w", err)
	}

	return fmt.Sprintf("Successfully created file %s", filePath), nil
}
