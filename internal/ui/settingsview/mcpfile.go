package settingsview

import (
	"path/filepath"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

func mcpFileShown(home, file, wtPath string) (shown string, above bool) {
	if file == "" || wtPath == "" {
		return ".mcp.json", false
	}
	root := uiview.ExpandHomeUI(home, wtPath)
	rel, err := filepath.Rel(root, file)
	if err != nil || rel == ".." || strings.HasPrefix(rel, "../") {
		return uiview.TildeUI(home, file) + ", above the worktree", true
	}
	return filepath.ToSlash(rel), false
}
