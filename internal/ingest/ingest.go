package ingest

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// Tool identifies the document-to-Markdown converter.
type Tool string

const (
	ToolMarkItDown Tool = "markitdown"
	ToolMinerU     Tool = "mineru"
)

// ConvertToMarkdown converts an external course file (PDF/PPTX/DOCX/MD) into
// clean Markdown inside workspaces/course_{id}/docs/.
func ConvertToMarkdown(ctx context.Context, tool Tool, srcPath, courseWorkDir string) (string, error) {
	docsDir := filepath.Join(courseWorkDir, "docs")
	if err := os.MkdirAll(docsDir, 0o755); err != nil {
		return "", fmt.Errorf("create course docs dir %s: %w", docsDir, err)
	}

	base := strings.TrimSuffix(filepath.Base(srcPath), filepath.Ext(srcPath))
	dstPath := filepath.Join(docsDir, base+".md")

	if strings.EqualFold(filepath.Ext(srcPath), ".md") || strings.EqualFold(filepath.Ext(srcPath), ".markdown") {
		data, err := os.ReadFile(srcPath)
		if err != nil {
			return "", fmt.Errorf("read markdown %s: %w", srcPath, err)
		}
		if err := os.WriteFile(dstPath, data, 0o644); err != nil {
			return "", fmt.Errorf("write markdown %s: %w", dstPath, err)
		}
		return dstPath, nil
	}

	var cmd *exec.Cmd
	switch tool {
	case ToolMinerU:
		cmd = exec.CommandContext(ctx, "mineru", "-p", srcPath, "-o", docsDir)
	case ToolMarkItDown, "":
		cmd = exec.CommandContext(ctx, "markitdown", srcPath, "-o", dstPath)
	default:
		return "", fmt.Errorf("unsupported ingest tool: %s", tool)
	}

	output, err := cmd.CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("run %s on %s: %w (%s)", tool, srcPath, err, strings.TrimSpace(string(output)))
	}
	return dstPath, nil
}
