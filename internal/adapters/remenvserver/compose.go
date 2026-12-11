package remenvserver

import (
	"context"
	"io/fs"
	"maps"
	"path/filepath"
	"slices"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/ThreeDotsLabs/bento/internal/compose"
	"github.com/ThreeDotsLabs/bento/internal/remenvapi/remenvv1"
)

func (x remEnvService) Compose(ctx context.Context, r *remenvv1.ComposeRequest) (*remenvv1.ComposeReply, error) {
	return x.s.composeIn(ctx, r, false)
}

func (x remEnvService) ComposeStop(ctx context.Context, r *remenvv1.ComposeRequest) (*remenvv1.ComposeReply, error) {
	return x.s.composeIn(ctx, r, true)
}

func (s *Server) composeIn(ctx context.Context, r *remenvv1.ComposeRequest, stop bool) (*remenvv1.ComposeReply, error) {
	which := r.GetDocker()
	if which != "account" && which != "machine" {
		return nil, status.Error(codes.InvalidArgument, "which Docker: account or machine")
	}
	if s.Helper {
		return nil, status.Error(codes.FailedPrecondition, "Bento's daemon on this Mac runs no docker")
	}
	root, rel, err := s.inRoot(r.GetDir())
	if err != nil {
		return nil, status.Error(codes.PermissionDenied, err.Error())
	}
	defer root.Close()
	rfs := root.FS()
	if !compose.HasFileIn(func(dir string) ([]fs.DirEntry, error) { return fs.ReadDir(rfs, dir) }, rel) {
		return &remenvv1.ComposeReply{}, nil
	}
	prog, env := s.dockerOf(which)
	d := compose.Docker{Path: prog, Environ: env}
	cs, err := d.List(ctx)
	if err != nil {
		return &remenvv1.ComposeReply{}, nil
	}
	up := compose.UpIn(cs, filepath.Join(root.Name(), rel))
	out := &remenvv1.ComposeReply{}
	for _, p := range slices.Sorted(maps.Keys(up)) {
		out.Projects = append(out.Projects, p)
		out.Services = append(out.Services, up[p]...)
		if vs, err := d.Volumes(ctx, p); err == nil {
			out.Volumes = append(out.Volumes, vs...)
		}
		if stop {
			if err := d.Run(ctx, "", []string{"compose", "--project-name", p, "stop"}, nil); err != nil {
				s.Log.Printf("docker compose couldn't stop %s in %s: %v", p, r.GetDir(), err)
			}
		}
	}
	return out, nil
}

func (x remEnvService) ComposeList(ctx context.Context, r *remenvv1.ComposeListRequest) (*remenvv1.ComposeListReply, error) {
	d, err := x.s.userDocker(r.GetDocker())
	if err != nil {
		return nil, err
	}
	cs, err := d.List(ctx)
	if err != nil {
		return nil, status.Error(codes.Unavailable, err.Error())
	}
	out := &remenvv1.ComposeListReply{}
	for _, c := range cs {
		out.Containers = append(out.Containers, &remenvv1.ComposeContainer{Id: c.ID, Name: c.Name, Service: c.Service, Project: c.Project,
			State: string(c.State), Health: string(c.Health), ExitCode: int32(c.ExitCode), Status: c.Status, Ports: c.Ports, Image: c.Image, ConfigFiles: c.ConfigFiles})
	}
	return out, nil
}

func (x remEnvService) ComposeRun(r *remenvv1.ComposeRunRequest, out remenvv1.RemEnv_ComposeRunServer) error {
	d, err := x.s.userDocker(r.GetDocker())
	if err != nil {
		return err
	}
	if args := r.GetArgs(); len(args) == 0 || args[0] != "compose" {
		return status.Error(codes.InvalidArgument, "docker compose's arguments: compose first")
	}
	root, _, err := x.s.inRoot(r.GetDir())
	if err != nil {
		return status.Error(codes.PermissionDenied, err.Error())
	}
	_ = root.Close()
	err = d.Run(out.Context(), filepath.Clean(r.GetDir()), r.GetArgs(), func(line string) {
		_ = out.Send(&remenvv1.ComposeRunLine{Line: line})
	})
	end := &remenvv1.ComposeRunLine{Done: true}
	if err != nil {
		end.Error = err.Error()
	}
	return out.Send(end)
}

func (s *Server) userDocker(which string) (compose.Docker, error) {
	if which != "account" && which != "machine" {
		return compose.Docker{}, status.Error(codes.InvalidArgument, "which Docker: account or machine")
	}
	if s.Helper {
		return compose.Docker{}, status.Error(codes.FailedPrecondition, "Bento's daemon on this Mac runs no docker")
	}
	prog, env := s.dockerOf(which)
	own := "DOCKER_CONFIG=" + filepath.Join(StateDir(s.Home), "docker-config")
	env = slices.DeleteFunc(env, func(kv string) bool { return kv == own })
	return compose.Docker{Path: prog, Environ: env}, nil
}
