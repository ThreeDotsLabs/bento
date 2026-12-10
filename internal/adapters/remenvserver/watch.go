package remenvserver

import (
	"path/filepath"
	"strings"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/ThreeDotsLabs/bento/internal/remenvapi/remenvv1"
)

const maxWatchRoots = 256

func (x filesService) Watch(r *remenvv1.WatchRequest, out remenvv1.Files_WatchServer) error {
	roots := r.GetRoots()
	if len(roots) == 0 || len(roots) > maxWatchRoots {
		return status.Error(codes.InvalidArgument, "roots: 1 to 256")
	}
	given := map[string]string{}
	for _, root := range roots {
		rt, _, err := x.s.inRoot(root)
		if err != nil {
			return status.Error(codes.PermissionDenied, err.Error())
		}
		_ = rt.Close()
		clean := filepath.Clean(root)
		real, err := filepath.EvalSymlinks(clean)
		if err != nil {
			return status.Error(codes.NotFound, err.Error())
		}
		given[real] = clean
	}
	if x.s.NewWatcher == nil {
		return status.Error(codes.Unimplemented, "this server watches no files")
	}
	w, err := x.s.NewWatcher(roots)
	if err != nil {
		return status.Error(codes.FailedPrecondition, err.Error())
	}
	defer w.Close()
	if err := out.Send(&remenvv1.WatchBatch{}); err != nil {
		return err
	}
	ctx := out.Context()
	for {
		select {
		case <-ctx.Done():
			return nil
		case batch, ok := <-w.Events():
			if !ok {
				return status.Error(codes.Unavailable, "the watcher ended")
			}
			b := &remenvv1.WatchBatch{}
			for _, ev := range batch {
				b.Events = append(b.Events, &remenvv1.WatchEvent{Path: asGiven(given, ev.Path), Op: uint32(ev.Op)})
			}
			if err := out.Send(b); err != nil {
				return err
			}
		}
	}
}

func asGiven(given map[string]string, p string) string {
	best := ""
	for real := range given {
		if (p == real || strings.HasPrefix(p, real+string(filepath.Separator))) && len(real) > len(best) {
			best = real
		}
	}
	if best == "" {
		return p
	}
	return given[best] + strings.TrimPrefix(p, best)
}
