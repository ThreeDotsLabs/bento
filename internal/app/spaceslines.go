package app

import (
	"errors"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/remenv"
	"github.com/ThreeDotsLabs/bento/internal/said"
)

const lineDot = " · "

func gitRowLine(didnt string, err error) string {
	why := knownWhy("", err)
	if why == "" {
		if line, by := gitLine("", err); line != "" {
			why = by + " said: " + line
		}
	}
	if why == "" && errors.Is(err, remenv.ErrLinkLost) {
		why = remenv.ErrLinkLost.Error()
	}
	if why == "" {
		run := gitRun(err)
		of := said.Of(run)
		if strings.HasPrefix(of, "it ended") || strings.HasPrefix(of, "it was stopped") || strings.HasPrefix(of, "git ") {
			of = said.Nothing("git", run)
		}
		why = strings.TrimSuffix(of, ".")
	}
	if didnt == "" {
		return why
	}
	return why + lineDot + didnt
}

func fetchLine(err error) string { return gitRowLine("not fetched", err) }

func countLine(err error) string { return gitRowLine("", err) }

func (a *App) fetchFailedIn(space core.ID) string {
	a.fresh.mu.Lock()
	defer a.fresh.mu.Unlock()
	s, ok := a.fresh.bySpace[space]
	if !ok || s.fetchLine == "" {
		return ""
	}
	return s.fetchErr
}

func (a *App) countFailedIn(wt core.ID) string {
	if _, w, ok := a.worktreeOf(wt); ok {
		if f, down := a.State.RowNotReached(w); down {
			h, _ := a.State.RemEnv(w.RemEnv)
			out := core.ReachRowWords(h.Name, f) + "."
			if line := remenv.SSHLine(f.Error); line != "" {
				out += " ssh said: " + line
			}
			return out
		}
	}
	d, ok := a.DirtyKnown(wt)
	if !ok {
		return ""
	}
	return d.Said()
}
