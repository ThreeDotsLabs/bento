package app

import (
	"context"
	"fmt"
	"io/fs"
	"path"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/agent"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/crash"
	"github.com/ThreeDotsLabs/bento/internal/remenv"
	"github.com/ThreeDotsLabs/bento/internal/sandbox"
)

type convPlace struct {
	Mac       []string
	Container sandboxContainer
	Projects  string
	RemEnv    core.RemEnv
	Cfg       string
}

func (a *App) convPlaceOf(pane core.ID) (convPlace, bool) {
	sp, wt, p, ok := a.State.Pane(pane)
	if !ok {
		return convPlace{}, false
	}
	if h, there := a.State.RemEnv(wt.RemEnv); there {
		cfg := a.remEnvsState().agentCfg[pane]
		if s := a.sessions.get(pane); cfg == "" && s != nil {
			cfg = s.joined.cfg
		}
		if cfg == "" {
			return convPlace{}, false
		}
		return convPlace{RemEnv: h, Cfg: cfg}, true
	}
	var c convPlace
	switch sb := a.paneSandbox(sp, p); {
	case a.State.RunsUnsandboxed(pane) || sb.Type == core.SandboxNone:
	case sb.Type == core.SandboxMac:
		c.Mac = append(c.Mac, a.macDirs(sp.ID).claude)
	default:
		if ct, ok := a.sbx.containers[pane]; ok && ct.engine != nil && ct.id != "" {
			c.Container = ct
			home := "$HOME"
			if plan, ok := a.sbx.plans[wt.ID]; ok && plan.Home != "" {
				home = plan.Home
			}
			c.Projects = sandbox.ClaudeConfigIn(home) + "/projects"
		}
	}
	if home, err := a.macClaudeHome(); err == nil {
		c.Mac = append(c.Mac, home)
	}
	return c, true
}

func (a *App) convTailOf(pane core.ID) convTail {
	_, _, p, ok := a.State.Pane(pane)
	if !ok || !core.PlainSessionID(p.SessionID) {
		return nil
	}
	c, ok := a.convPlaceOf(pane)
	if !ok {
		return nil
	}
	return a.convTailAt(c, p.SessionID+".jsonl")
}

func (a *App) convTailAt(c convPlace, name string) convTail {
	if c.Cfg != "" {
		h := c.RemEnv
		return func(ctx context.Context, offset int64) ([]byte, int64, error) {
			api, release, err := a.remEnvAPIWithin(ctx, h, a.remEnvAPI)
			if err != nil {
				return nil, 0, err
			}
			defer release()
			return remEnvConvTail(ctx, api, c.Cfg, name, offset)
		}
	}
	fsys := a.Files
	var mu sync.Mutex
	picked := ""
	return func(ctx context.Context, offset int64) ([]byte, int64, error) {
		mu.Lock()
		file := picked
		mu.Unlock()
		if file != "" {
			return readFrom(fsys, file, offset)
		}
		for _, dir := range c.Mac {
			m := agent.TranscriptFiles(fsys, dir, name)
			if len(m) == 0 {
				continue
			}
			file = newestOf(fsys, m)
			mu.Lock()
			picked = file
			mu.Unlock()
			return readFrom(fsys, file, offset)
		}
		if c.Container.engine != nil {
			return containerConvTail(ctx, c.Container, c.Projects, name, offset)
		}
		return nil, 0, fs.ErrNotExist
	}
}

func newestOf(fsys interface {
	Stat(string) (fs.FileInfo, error)
}, files []string) string {
	best, at := files[0], time.Time{}
	for _, f := range files {
		if st, err := fsys.Stat(f); err == nil && st.ModTime().After(at) {
			best, at = f, st.ModTime()
		}
	}
	return best
}

func (a *App) remEnvAPIWithin(ctx context.Context, h core.RemEnv, use func(core.RemEnv) (remenv.API, func(), error)) (remenv.API, func(), error) {
	type got struct {
		api     remenv.API
		release func()
		err     error
	}
	ch := make(chan got, 1)
	crash.Go("app: reaching a remote environment for a move's read", func() {
		api, release, err := use(h)
		ch <- got{api, release, err}
	})
	select {
	case g := <-ch:
		return g.api, g.release, g.err
	case <-ctx.Done():
		crash.Go("app: releasing a late remote environment's link", func() {
			if g := <-ch; g.err == nil {
				g.release()
			}
		})
		return nil, nil, ctx.Err()
	}
}

func remEnvConvTail(ctx context.Context, api remenv.API, cfg, name string, offset int64) ([]byte, int64, error) {
	projects := path.Join(cfg, "projects")
	list, err := api.ListDir(ctx, projects)
	if err != nil {
		return nil, 0, err
	}
	var file string
	var st remenv.FileInfo
	for _, fi := range list {
		if !fi.Mode.IsDir() {
			continue
		}
		f := path.Join(projects, fi.Name, name)
		s, err := api.StatFile(ctx, f, true)
		if err != nil || !s.Mode.IsRegular() || file != "" && !s.ModTime.After(st.ModTime) {
			continue
		}
		file, st = f, s
	}
	if file == "" {
		return nil, 0, fs.ErrNotExist
	}
	if offset < 0 || offset >= st.Size {
		return nil, st.Size, nil
	}
	data, _, err := api.ReadFilePiece(ctx, file, offset, moveEscTailMost)
	if err != nil {
		return nil, 0, err
	}
	return data, offset + int64(len(data)), nil
}

func containerConvTail(ctx context.Context, ct sandboxContainer, projects, name string, offset int64) ([]byte, int64, error) {
	script := `f=$(ls -1t "` + projects + `"/*/` + shellQuote(name) + ` 2>/dev/null | head -n 1); [ -n "$f" ] || exit 3; ` +
		`s=$(($(wc -c < "$f"))); o=` + strconv.FormatInt(offset, 10) + `; ` +
		`if [ "$o" -lt 0 ]; then o=$s; fi; ` +
		`echo "$s $o"; tail -c +$((o+1)) "$f" | head -c ` + strconv.Itoa(moveEscTailMost)
	code, out, err := ct.engine.Exec(ctx, ct.id, "", []string{"/bin/sh", "-c", script})
	switch {
	case err != nil:
		return nil, 0, err
	case code == 3:
		return nil, 0, fs.ErrNotExist
	case code != 0:
		return nil, 0, fmt.Errorf("reading its conversation in the container: exit %d", code)
	}
	head, data, _ := strings.Cut(out, "\n")
	sz, at, _ := strings.Cut(head, " ")
	size, err1 := strconv.ParseInt(strings.TrimSpace(sz), 10, 64)
	from, err2 := strconv.ParseInt(strings.TrimSpace(at), 10, 64)
	if err1 != nil || err2 != nil {
		return nil, 0, fmt.Errorf("reading its conversation in the container: %q", head)
	}
	if from >= size {
		return nil, size, nil
	}
	return []byte(data), from + int64(len(data)), nil
}
