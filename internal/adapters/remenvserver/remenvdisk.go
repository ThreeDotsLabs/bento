package remenvserver

import (
	"context"
	"strings"
	"sync"

	"golang.org/x/sys/unix"
)

type fsUse struct {
	id          [2]int32
	free, total uint64
}

func statFS(path string) (fsUse, bool) {
	var st unix.Statfs_t
	if err := unix.Statfs(path, &st); err != nil {
		return fsUse{}, false
	}
	bs := uint64(st.Bsize)
	return fsUse{id: [2]int32{st.Fsid.Val[0], st.Fsid.Val[1]}, free: st.Bavail * bs, total: st.Blocks * bs}, true
}

func lessFree(home, root fsUse, rootRead bool) fsUse {
	if rootRead && root.id != home.id && root.free < home.free {
		return root
	}
	return home
}

type dockerRoot struct {
	mu   sync.Mutex
	path string
}

func (s *Server) machineDockerRoot(ctx context.Context) string {
	s.dockerRoot.mu.Lock()
	defer s.dockerRoot.mu.Unlock()
	if s.dockerRoot.path == "" {
		if b, err := s.dockerCmd(ctx, "machine", "info", "--format", "{{.DockerRootDir}}").Output(); err == nil {
			s.dockerRoot.path = strings.TrimSpace(string(b))
		}
	}
	return s.dockerRoot.path
}

func (s *Server) diskOf(ctx context.Context, docker string) fsUse {
	home, _ := statFS(s.Home)
	if docker != "machine" {
		return home
	}
	root := s.machineDockerRoot(ctx)
	if root == "" {
		return home
	}
	r, ok := statFS(root)
	return lessFree(home, r, ok)
}
