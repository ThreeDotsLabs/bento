package detect

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"path/filepath"
	"strings"
	"time"
)

func RootDir(ctx context.Context, endpoint string, timeout time.Duration) (string, error) {
	client, base, err := Client(endpoint, timeout)
	if err != nil {
		return "", err
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+"/info", nil)
	if err != nil {
		return "", err
	}
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("/info answered %s", resp.Status)
	}
	var info struct {
		DockerRootDir string `json:"DockerRootDir"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&info); err != nil {
		return "", err
	}
	return info.DockerRootDir, nil
}

func LimaInstance(endpoint string) string {
	p := strings.TrimPrefix(endpoint, "unix://")
	if filepath.Base(p) != "docker.sock" || filepath.Base(filepath.Dir(p)) != "sock" {
		return ""
	}
	inst := filepath.Dir(filepath.Dir(p))
	if filepath.Base(filepath.Dir(inst)) != ".lima" {
		return ""
	}
	return filepath.Base(inst)
}

func ColimaProfile(endpoint string) string {
	p := strings.TrimPrefix(endpoint, "unix://")
	dir := filepath.Dir(p)
	if filepath.Base(p) != "docker.sock" || filepath.Base(filepath.Dir(dir)) != ".colima" {
		return ""
	}
	if name := filepath.Base(dir); name != "default" {
		return name
	}
	return ""
}
