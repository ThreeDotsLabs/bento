package app

import (
	"fmt"
	"net/http"
	"path/filepath"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/files"
)

func instanceFile(statePath string) string { return statePath + ".instance" }

func ClaimInstance(fsys files.FS, statePath, addr string) (running bool, release func(), err error) {
	path := instanceFile(statePath)
	if b, err := fsys.ReadFile(path); err == nil {
		other := strings.TrimSpace(string(b))
		if other != "" && activate(other) {
			return true, func() {}, nil
		}
	}
	if err := fsys.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return false, nil, fmt.Errorf("claiming instance: %w", err)
	}
	if err := fsys.WriteFile(path, []byte(addr+"\n"), 0o644); err != nil {
		return false, nil, fmt.Errorf("claiming instance: %w", err)
	}
	return false, func() { _ = fsys.Remove(path) }, nil
}

func activate(addr string) bool {
	client := &http.Client{Timeout: 2 * time.Second}
	resp, err := client.Post("http://"+addr+"/activate", "text/plain", nil)
	if err != nil {
		return false
	}
	resp.Body.Close()
	return resp.StatusCode == http.StatusOK
}
