package remenvserver

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strconv"
	"strings"
	"syscall"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/ThreeDotsLabs/bento/internal/remenv"
	"github.com/ThreeDotsLabs/bento/internal/remenvapi/remenvv1"
)

func (x remEnvService) DiskUse(ctx context.Context, r *remenvv1.DiskUseRequest) (*remenvv1.DiskUseReply, error) {
	return x.s.diskUse(ctx, r.GetDocker())
}

func (x remEnvService) FreeUpSpace(ctx context.Context, r *remenvv1.DiskUseRequest) (*remenvv1.DiskUseReply, error) {
	which := r.GetDocker()
	if which != "account" && which != "machine" {
		return nil, status.Error(codes.InvalidArgument, "which Docker: account or machine")
	}
	if x.s.installID == "" {
		return nil, status.Error(codes.FailedPrecondition, "this server has no install id to tell its images by")
	}
	old := "bento-" + strings.ToLower(x.s.installID) + "-tools"
	for _, args := range append(freeUpArgs(which, x.s.installLabel()), freeUpToolsArgs(x.s.installLabel(), old)...) {
		out, err := x.s.dockerCmd(ctx, which, args...).CombinedOutput()
		if err == nil || slices.Equal(args, []string{"volume", "rm", old}) {
			continue
		}
		return nil, status.Error(codes.FailedPrecondition, remenv.FailedBy(freeUpWords(args), "docker", string(out), err).Error())
	}
	return x.s.diskUse(ctx, which)
}

func freeUpWords(args []string) string {
	switch args[0] {
	case "builder":
		return "Docker there didn't remove its build cache."
	case "volume":
		return "Docker there didn't remove the tools' volumes no container uses."
	}
	return "Docker there didn't remove bento's images."
}

func freeUpArgs(which, label string) [][]string {
	out := [][]string{{"image", "prune", "-a", "-f", "--filter", "label=" + label}}
	if which == "account" {
		out = append(out, []string{"builder", "prune", "-a", "-f"})
	}
	return out
}

func freeUpToolsArgs(label, oldVolume string) [][]string {
	return [][]string{
		{"volume", "prune", "-a", "-f", "--filter", "label=" + toolsLabel, "--filter", "label=" + label},
		{"volume", "rm", oldVolume},
	}
}

func (s *Server) diskUse(ctx context.Context, which string) (*remenvv1.DiskUseReply, error) {
	if which != "account" && which != "machine" {
		return nil, status.Error(codes.InvalidArgument, "which Docker: account or machine")
	}
	out := &remenvv1.DiskUseReply{}
	var st syscall.Statfs_t
	if err := syscall.Statfs(s.Home, &st); err == nil {
		out.Free = int64(st.Bavail) * int64(st.Bsize)
	}
	b, err := s.dockerCmd(ctx, which, "system", "df", "--format", "{{json .}}").Output()
	if err != nil {
		return out, nil
	}
	images, cache, reclaim, err := parseSystemDF(string(b))
	if err != nil {
		return nil, status.Error(codes.Internal, err.Error())
	}
	out.Images, out.BuildCache, out.Reclaimable = images, cache, reclaim
	return out, nil
}

func parseSystemDF(text string) (images, cache, reclaim int64, err error) {
	sc := bufio.NewScanner(strings.NewReader(text))
	seen := false
	for sc.Scan() {
		var row struct{ Type, Size, Reclaimable string }
		if json.Unmarshal(sc.Bytes(), &row) != nil {
			continue
		}
		size := humanBytes(row.Size)
		can := humanBytes(strings.TrimSpace(strings.SplitN(row.Reclaimable, "(", 2)[0]))
		switch row.Type {
		case "Images":
			images, reclaim, seen = size, reclaim+can, true
		case "Build Cache":
			cache, reclaim, seen = size, reclaim+can, true
		}
	}
	if !seen {
		return 0, 0, 0, errors.New("docker system df said nothing of images")
	}
	return images, cache, reclaim, nil
}

func humanBytes(s string) int64 {
	s = strings.TrimSpace(s)
	units := []struct {
		suffix string
		mul    float64
	}{{"TB", 1e12}, {"GB", 1e9}, {"MB", 1e6}, {"kB", 1e3}, {"KB", 1e3}, {"B", 1}}
	for _, u := range units {
		if n, ok := strings.CutSuffix(s, u.suffix); ok {
			f, err := strconv.ParseFloat(strings.TrimSpace(n), 64)
			if err != nil {
				return 0
			}
			return int64(f * u.mul)
		}
	}
	return 0
}
