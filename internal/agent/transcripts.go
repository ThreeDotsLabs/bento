package agent

import (
	"path/filepath"

	"github.com/ThreeDotsLabs/bento/internal/files"
)

func TranscriptFiles(fsys files.FS, claudeDir, name string) []string {
	projects := filepath.Join(claudeDir, "projects")
	entries, err := fsys.ReadDir(projects)
	if err != nil {
		return nil
	}
	var found []string
	for _, e := range entries {
		f := filepath.Join(projects, e.Name(), name)
		if info, err := fsys.Lstat(f); err == nil && info.Mode().IsRegular() {
			found = append(found, f)
		}
	}
	return found
}
