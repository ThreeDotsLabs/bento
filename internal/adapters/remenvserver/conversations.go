package remenvserver

import (
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func (s *Server) letAccountRead(ctx context.Context, p string) bool {
	c, ok := s.containerOfConfig(p)
	if !ok {
		return false
	}
	err := s.dockerCmd(ctx, c.docker, "exec", c.name, AgentInitPath, "probe-op", "readable", AgentConfigDir+"/projects").Run()
	return err == nil
}

func (s *Server) containerOfConfig(p string) (agentContainer, bool) {
	p = filepath.Clean(p)
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, c := range s.containers {
		if c.cfg != "" && (p == c.cfg || strings.HasPrefix(p, c.cfg+string(filepath.Separator))) {
			return c, true
		}
	}
	return agentContainer{}, false
}

func denied(err error) bool { return status.Code(err) == codes.PermissionDenied }

func groupReadable(dir string) error {
	me := os.Getuid()
	return filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.Type()&fs.ModeSymlink != 0 {
			return nil
		}
		info, err := d.Info()
		if err != nil || ownerUID(info) != me {
			return nil
		}
		add := fs.FileMode(0o040)
		if d.IsDir() {
			add = 0o050
		}
		if info.Mode().Perm()&add != add {
			_ = os.Chmod(p, info.Mode().Perm()|add)
		}
		return nil
	})
}
