package app

import (
	"context"
	"encoding/json"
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
	Hidden   []string      `json:"hidden,omitempty"`
}

func (a *App) getChanges(ctx context.Context, caller concierge.Caller, raw json.RawMessage) (any, error) {
	var args changesArgs
	if err := json.Unmarshal(raw, &args); err != nil {
		return nil, err
	}
	var wt core.Worktree
	var dir string
	var side gitdiff.Side
	var refused error
	hint := ""
	var hides []terminalHide
	if err := a.onLoop(ctx, func() {
		sc := a.scopeOf(caller.ID)
		var sp core.Space
		var err error
		if sp, wt, err = a.findSeenWorktree(sc, args.Worktree); err != nil {
			refused = err
			return
		}
		if args.Diff && caller.Agent() {
			if refused = a.readsCode(sc, sp); refused != nil {
				return
			}
			hint = a.ownDiff(sc, wt)
		}
		if args.Diff {
			hides = a.terminalHides(sc)
		}
		dir, _ = a.worktreeDir(wt.ID)
		side = gitdiff.AgainstHead
		if a.State.Settings.ChangesStaged {
			side = gitdiff.Unstaged
		}
	}); err != nil {
		return nil, err
	}
	if refused != nil {
		return nil, refused
	}
	ch, err := a.awaitChanges(ctx, wt)
	if err != nil {
		return nil, err
	}
	if !args.Diff {
		return ch.Counts(), nil
	}
	name, files := wt.DisplayName(), ch.Files
	out := changesDiffOut{Worktree: name, Files: []fileDiffOut{}}
	size, left := 0, 0
	var hidden []string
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
		fo.Diff, hidden = hideTerminal(hunksText(d), hides, hidden)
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
	out.Hidden = hiddenWords(hidden)
	if hint != "" {
		out.Note = strings.TrimSpace(out.Note + " " + strings.ToUpper(hint[:1]) + hint[1:] + ".")
	}
	return out, nil
}

func otherPlace(own, wt core.Worktree) bool { return own.RemEnv != wt.RemEnv }

func (a *App) readsCode(sc toolScope, sp core.Space) error {
	if sc.allows(sp.ID) || sc.reach[sp.ID].Read {
		return nil
	}
	return fmt.Errorf("you see what is in progress in %s, not its code: the user lets this space's agents read it with Read its files (Space Settings › Sandbox › Your other spaces)", sp.Name)
}

func (a *App) ownDiff(sc toolScope, wt core.Worktree) string {
	_, own, _, _ := a.State.Pane(sc.pane)
	if otherPlace(own, wt) {
		return ""
	}
	if access := sc.access(wt.ID == own.ID); access == "" || access == "read" || access == "write" {
		return "git diff in " + wt.Path + " reads the same, in your own shell"
	}
	return ""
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
