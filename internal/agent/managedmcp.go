package agent

import "github.com/ThreeDotsLabs/bento/internal/files"

const ManagedMCPPath = "/Library/Application Support/ClaudeCode/managed-mcp.json"

func ManagedMCPAt(fsys files.FS, path string) bool {
	if path == "" {
		return false
	}
	_, err := fsys.Stat(path)
	return err == nil
}
