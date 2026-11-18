package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/concierge"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/gitdiff"
)

const diffCap = 64 << 10

type changesArgs struct {
	Worktree string `json:"worktree"`
	Diff     bool   `json:"diff"`
	Path     string `json:"path"`
}

type fileDiffOut struct {
	Path    string `json:"path"`
	Status  string `json:"status"`
	Added   int    `json:"added"`
	Deleted int    `json:"deleted"`
	Diff    string `json:"diff,omitempty"`
	Binary  bool   `json:"binary,omitempty"`
}

type changesDiffOut struct {
	Worktree string        `json:"worktree"`
	Files    []fileDiffOut `json:"files"`
	Note     string        `json:"note,omitempty"`
}

func (a *App) changesDiff(ctx context.Context, caller concierge.Caller, raw json.RawMessage) (any, error) {
	var args changesArgs
	if err := json.Unmarshal(raw, &args); err != nil {
		return nil, err
	}
	var files []gitdiff.File
	var dir, name string
	var side gitdiff.Side
	var refused error
	reading := false
	if err := a.onLoop(ctx, func() {
		if refused = a.notAnAgentTab(caller); refused != nil {
			return
		}
		sc := a.scopeOf(caller.ID)
		sp, wt, err := a.findSeenWorktree(sc, args.Worktree)
		if err != nil {
			refused = err
			return
		}
		if caller.Agent() {
			if refused = a.agentsDiff(sc, sp, wt); refused != nil {
				return
			}
		}
		ch, loaded := a.Changes(wt.ID)
		if !loaded {
			reading = true
			return
		}
		dir, _ = a.worktreeDir(wt.ID)
		name, files = wt.DisplayName(), ch.Files
		side = gitdiff.AgainstHead
		if a.State.Settings.ChangesStaged {
			side = gitdiff.Unstaged
		}
	}); err != nil {
		return nil, err
	}
	switch {
	case refused != nil:
		return nil, refused
	case reading:
		return "Still reading the worktree's status; call get_changes again in a moment.", nil
	}
	out := changesDiffOut{Worktree: name, Files: []fileDiffOut{}}
	size, left := 0, 0
	for _, f := range files {
		if args.Path != "" && f.Path != args.Path {
			continue
		}
		fo := fileDiffOut{Path: f.Path, Status: string(f.Kind), Added: f.Added, Deleted: f.Deleted}
		if size >= diffCap {
			left++
			out.Files = append(out.Files, fo)
			continue
		}
		d, err := gitdiff.Diff(ctx, a.gitAt(dir), f.Path, side)
		if err != nil {
			return nil, fmt.Errorf("reading %s's diff: %w", f.Path, err)
		}
		fo.Binary = d.Binary
		fo.Diff = hunksText(d)
		if size+len(fo.Diff) > diffCap {
			fo.Diff = cutAtLine(fo.Diff, diffCap-size) + "\n… cut here"
			left++
		}
		size += len(fo.Diff)
		out.Files = append(out.Files, fo)
	}
	if args.Path != "" && len(out.Files) == 0 {
		return nil, fmt.Errorf("%s has no uncommitted change in %s", args.Path, name)
	}
	if left > 0 {
		out.Note = fmt.Sprintf("Cut at %d KB: %d of the files' hunks are not here, or not whole. Read one at a time with path.", diffCap>>10, left)
	}
	return out, nil
}

func (a *App) agentsDiff(sc toolScope, sp core.Space, wt core.Worktree) error {
	if !sc.allows(sp.ID) {
		return fmt.Errorf("%s is another of the user's spaces: you see its changed files, not its code (Space Settings › Sandbox › Your other spaces)", sp.Name)
	}
	_, own, _, _ := a.State.Pane(sc.pane)
	if access := sc.access(wt.ID == own.ID); access == "" || access == "read" || access == "write" {
		return errors.New("your sandbox reads " + wt.DisplayName() + ": run git diff there yourself (" + wt.Path + "); diff is for a worktree your sandbox can't read")
	}
	return nil
}

func hunksText(d gitdiff.FileDiff) string {
	var b strings.Builder
	for _, h := range d.Hunks {
		fmt.Fprintf(&b, "@@ -%d,%d +%d,%d @@", h.OldStart, h.OldLines, h.NewStart, h.NewLines)
		if h.Header != "" {
			b.WriteString(" " + h.Header)
		}
		b.WriteByte('\n')
		for _, l := range h.Lines {
			switch l.Kind {
			case gitdiff.AddedLine:
				b.WriteByte('+')
			case gitdiff.Removed:
				b.WriteByte('-')
			default:
				b.WriteByte(' ')
			}
			b.WriteString(l.Text)
			b.WriteByte('\n')
		}
	}
	return strings.TrimRight(b.String(), "\n")
}

func cutAtLine(text string, n int) string {
	if n <= 0 {
		return ""
	}
	if len(text) <= n {
		return text
	}
	text = text[:n]
	if i := strings.LastIndexByte(text, '\n'); i >= 0 {
		return text[:i]
	}
	return ""
}
