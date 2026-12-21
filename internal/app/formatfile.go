package app

import (
	stdcmp "cmp"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/files"
	"github.com/ThreeDotsLabs/bento/internal/lang"
)

const formatFileWait = 90 * time.Second

func (a *App) formatFileRow(sc toolScope, row core.ApprovalItem, p map[string]string) (core.ApprovalItem, error) {
	file := filepath.ToSlash(path.Clean(strings.TrimSpace(p["path"])))
	if file == "" || file == "." || strings.HasPrefix(file, "../") || path.IsAbs(file) {
		return row, errors.New("path is required: a file of the worktree, as get_changes lists it")
	}
	sp, wt, err := a.findWorktree(sc, p["worktree"])
	if err != nil {
		return row, err
	}
	if a.outsideItsSpace(sc, sp.ID) {
		if err := a.canWrite(sc, wt); err != nil {
			return row, err
		}
	}
	p["worktree"], p["path"] = string(wt.ID), file
	l := lang.ForPath(file)
	if l.Server == nil {
		return row, fmt.Errorf("no language server formats %s files (%s)", l.Name, file)
	}
	formatter, said := lang.FormatterOf(l.Server)
	if said && formatter == "" {
		return row, fmt.Errorf("%s doesn't format %s files", lang.TitleOf(l.Server), lang.GroupName(l))
	}
	row.Title = "Format " + file
	row.Detail = "through " + lang.TitleOf(l.Server) + ", in the worktree " + wt.DisplayName()
	if formatter != "" {
		row.Detail = "with " + formatter + ", " + row.Detail
	}
	if sp.Name != "" && sc.space != "" && sp.ID != sc.space {
		row.Detail += " of " + sp.Name
	}
	if a.fileUnsaved(wt.ID, file) {
		row.Detail += " · " + path.Base(file) + " has unsaved changes in an editor tab: it won't be formatted until they're saved"
	}
	return row, nil
}

func (a *App) fileUnsaved(wt core.ID, file string) bool {
	return a.Unsaved != nil && slices.Contains(a.Unsaved(wt), file)
}

func (a *App) executeFormatFile(p map[string]string, done rowDone) {
	wtID, file := core.ID(p["worktree"]), p["path"]
	if a.fileUnsaved(wtID, file) {
		done(rowResult{Err: fmt.Errorf("%s has unsaved changes in an editor tab: not formatted, so what the user typed stays theirs", path.Base(file)),
			RetryWhy: "the user saves or drops the changes first", StageAgain: "format_file again once the user saved the file"})
		return
	}
	root, ok := a.worktreeRoot(wtID)
	if !ok {
		done.onErr(errors.New("the worktree is gone"))
		return
	}
	a.background(func() {
		text, err := readInRoot(a.Files, root, file)
		a.post(func() {
			if err != nil {
				done.onErr(err)
				return
			}
			a.formatText(wtID, root, file, text, done)
		})
	})
}

func (a *App) formatText(wtID core.ID, root, file, text string, done rowDone) {
	a.OpenDocument(wtID, file, text)
	until := a.now().Add(formatFileWait)
	finish := func(r rowResult) {
		a.CloseDocument(wtID, file)
		done(r)
	}
	var try func()
	try = func() {
		st := a.LangStatus(wtID, file)
		switch st.State {
		case "ready", "loading":
		case "starting", "locating", "installing", "stopped":
			if a.now().After(until) {
				finish(rowResult{Err: fmt.Errorf("%s didn't start within %d s", st.Who(), int(formatFileWait/time.Second))})
				return
			}
			if st.State == "stopped" {
				a.RestartServer(wtID, file)
			}
			a.background(func() {
				time.Sleep(200 * time.Millisecond)
				a.post(try)
			})
			return
		default:
			finish(rowResult{Err: fmt.Errorf("%s isn't running here: %s", stdcmp.Or(st.Who(), st.Language+"'s language server"), st.State)})
			return
		}
		if st.Can.Known && !st.Can.Format {
			finish(rowResult{Err: fmt.Errorf("%s doesn't format %s files", st.Who(), st.Language), NoRetry: true})
			return
		}
		id := a.Format(wtID, file, nil)
		var answered func()
		answered = func() {
			if _, ok, _ := a.peekFormat(id); !ok {
				a.background(func() {
					time.Sleep(20 * time.Millisecond)
					a.post(answered)
				})
				return
			}
			edits, _, msg := a.FormatResult(id)
			if msg != "" {
				finish(rowResult{Err: fmt.Errorf("%s couldn't format %s: %s", st.Who(), file, msg)})
				return
			}
			if len(edits) == 0 {
				finish(rowResult{Note: file + " was already formatted"})
				return
			}
			out, changed, err := applyFileEdits(text, edits)
			if err != nil {
				finish(rowResult{Err: err})
				return
			}
			a.background(func() {
				err := writeInRoot(a.Files, root, file, out)
				a.post(func() {
					if err != nil {
						finish(rowResult{Err: err})
						return
					}
					finish(rowResult{Note: fmt.Sprintf("formatted %s: %s changed", file, plural(changed, "line", "lines"))})
				})
			})
		}
		answered()
	}
	try()
}

func (a *App) peekFormat(id int) ([]lang.Edit, bool, string) {
	a.lang.mu.Lock()
	defer a.lang.mu.Unlock()
	r, ok := a.lang.formats[id]
	if !ok {
		return nil, true, ""
	}
	return r.edits, r.done, r.err
}

func applyFileEdits(text string, edits []lang.Edit) (string, int, error) {
	lines := strings.SplitAfter(text, "\n")
	offset := func(line, col int) (int, bool) {
		if line > len(lines) || line < 0 {
			return 0, false
		}
		at := 0
		for i := 0; i < line; i++ {
			at += len(lines[i])
		}
		if line == len(lines) {
			return at, col == 0
		}
		r := []rune(strings.TrimRight(lines[line], "\n"))
		if col > len(r) {
			return 0, false
		}
		return at + len(string(r[:col])), true
	}
	type span struct {
		from, to int
		text     string
	}
	var spans []span
	touched := map[int]bool{}
	for _, e := range edits {
		from, ok1 := offset(e.Line, e.Col)
		to, ok2 := offset(e.EndLine, e.EndCol)
		if !ok1 || !ok2 || to < from {
			return "", 0, fmt.Errorf("the server's edits fall outside the file (line %d)", e.Line+1)
		}
		spans = append(spans, span{from, to, e.Text})
		for l := e.Line; l <= e.EndLine; l++ {
			touched[l] = true
		}
	}
	slices.SortFunc(spans, func(a, b span) int { return b.from - a.from })
	out := text
	for i, s := range spans {
		if i > 0 && s.to > spans[i-1].from {
			return "", 0, errors.New("the server's edits overlap")
		}
		out = out[:s.from] + s.text + out[s.to:]
	}
	return out, len(touched), nil
}

func (a *App) worktreeRoot(wt core.ID) (string, bool) {
	_, w, ok := a.worktreeOf(wt)
	if !ok {
		return "", false
	}
	return expandPath(a.Files, w.Path), true
}

func readInRoot(fsys files.FS, root, file string) (string, error) {
	r, err := fsys.OpenRoot(root)
	if err != nil {
		return "", err
	}
	defer r.Close()
	b, err := files.ReadIn(r, filepath.FromSlash(file), 16<<20)
	if err != nil {
		return "", fmt.Errorf("can't read %s: %w", file, err)
	}
	return string(b), nil
}

func writeInRoot(fsys files.FS, root, file, text string) error {
	r, err := fsys.OpenRoot(root)
	if err != nil {
		return err
	}
	defer r.Close()
	mode := fs.FileMode(0o644)
	if info, err := r.Lstat(filepath.FromSlash(file)); err == nil {
		mode = info.Mode().Perm()
	}
	if err := files.Replace(r, filepath.FromSlash(file), []byte(text), mode); err != nil {
		return fmt.Errorf("can't write %s: %w", file, err)
	}
	return nil
}
