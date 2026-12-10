package remenvserver

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/remenv"
	"github.com/ThreeDotsLabs/bento/internal/remenvapi/remenvv1"
)

const startFilesName = "start-files"

func (s *Server) startFiles(r *remenvv1.StartAgentRequest) (mounts []string, dir string, err error) {
	if r.GetSettingsJson() == "" && r.GetMcpConfigJson() == "" {
		return nil, "", nil
	}
	root := filepath.Join(StateDir(s.Home), startFilesName)
	if err := privateDir(root); err != nil {
		return nil, "", err
	}
	if dir, err = os.MkdirTemp(root, "agent-"); err != nil {
		return nil, "", err
	}
	for _, f := range []struct{ data, name, dst string }{
		{r.GetSettingsJson(), "settings.json", remenv.AgentStartSettings},
		{r.GetMcpConfigJson(), "mcp.json", remenv.AgentStartMCP},
	} {
		if f.data == "" {
			continue
		}
		p := filepath.Join(dir, f.name)
		if err := os.WriteFile(p, []byte(f.data), 0o644); err != nil {
			_ = os.RemoveAll(dir)
			return nil, "", err
		}
		mounts = append(mounts, "--mount", "type=bind,src="+p+",dst="+f.dst+",readonly")
	}
	return mounts, dir, nil
}

func sweepStartFiles(home string) {
	_ = os.RemoveAll(filepath.Join(StateDir(home), startFilesName))
}

func (s *Server) ownStartFiles(dir string) string {
	root := filepath.Join(StateDir(s.Home), startFilesName) + string(filepath.Separator)
	if dir == "" || !strings.HasPrefix(filepath.Clean(dir)+string(filepath.Separator), root) || filepath.Clean(dir)+string(filepath.Separator) == root {
		return ""
	}
	return filepath.Clean(dir)
}
