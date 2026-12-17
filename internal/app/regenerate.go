package app

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/crash"
	"github.com/ThreeDotsLabs/bento/internal/files"
	"github.com/ThreeDotsLabs/bento/internal/git"
	"github.com/ThreeDotsLabs/bento/internal/oswords"
	"github.com/ThreeDotsLabs/bento/internal/remenv"
	"github.com/ThreeDotsLabs/bento/internal/review"
	"github.com/ThreeDotsLabs/bento/internal/said"
	"github.com/ThreeDotsLabs/bento/internal/sandbox"
	"github.com/ThreeDotsLabs/bento/internal/spacesettings"
)

const maxRegenerateFile = 512 << 20

const regenFor = 10 * time.Minute

func regenKey(card core.ID, label int) string { return fmt.Sprintf("%s\x00%d", card, label) }

func (a *App) regenerate(now time.Time, ev core.RegenerateRequested) {
	card, ok := a.State.Card(ev.CardID)
	if !ok {
		return
	}
	labels := card.ShipGenerated()
	if ev.Label < 0 || ev.Label >= len(labels) {
		return
	}
	label := labels[ev.Label]
	sp, wt, ok := a.worktreeOf(card.ShipFor())
	if !ok {
		a.apply(now, core.RegenDone{CardID: card.ID, Label: ev.Label, Result: core.RegenResult{Proposal: card.Proposal, Err: "the worktree is gone"}})
		return
	}
	run := regenRun{sp: sp, dir: expandHome(a.Files, wt.Path), label: label, pins: regenPins(card), proposal: card.Proposal}
	if sp.Sandbox.Type == core.SandboxMac {
		run.mac = a.macStart(sp, sandbox.KindVerify)
	}
	if sp.Sandbox.Type.Containers() {
		run.container = a.regenStart(sp, wt)
	}
	if !label.Team || run.sandboxed() && spacesettings.Allowed(sp, a.State.Sandboxing, "review.patterns", label.Command) == nil {
		a.startRegen(card.ID, ev.Label, run)
		return
	}
	cardID, labelIdx := card.ID, ev.Label
	sc := label.Script()
	ask := a.withScript(now, sp, sc, "Regenerate in "+wt.DisplayName(), wt.ID, func(now time.Time, ok bool) {
		card, found := a.State.Card(cardID)
		if r, waits := a.State.RegenOf(card, labelIdx); !found || !waits || !r.Running || card.Proposal != run.proposal {
			return
		}
		if !ok {
			a.apply(now, core.RegenDone{CardID: cardID, Label: labelIdx, Result: core.RegenResult{Proposal: run.proposal,
				Err: "you answered Don't Allow for " + sp.Name + "'s " + sc.Words()}})
			return
		}
		a.startRegen(cardID, labelIdx, run)
	})
	if ask != "" {
		a.apply(now, core.RegenDone{CardID: cardID, Label: labelIdx, Result: core.RegenResult{Running: true, Asking: true, Proposal: run.proposal}})
	}
}

func (a *App) startRegen(cardID core.ID, label int, run regenRun) {
	ctx, cancel := context.WithTimeout(context.Background(), regenFor)
	if a.regenRuns == nil {
		a.regenRuns = map[string]context.CancelFunc{}
	}
	key := regenKey(cardID, label)
	a.regenRuns[key] = cancel
	a.background(func() {
		var res core.RegenResult
		if !crash.Guard("regenerating", func() { res = a.runRegen(ctx, run) }) {
			res = core.RegenResult{Err: "it stopped on a bug in bento: it is in bento's crash log"}
		}
		res.Proposal = run.proposal
		if ctx.Err() == context.Canceled {
			res = core.RegenResult{Proposal: run.proposal, Err: "you stopped it"}
		}
		cancel()
		a.post(func() {
			delete(a.regenRuns, key)
			a.apply(a.now(), core.RegenDone{CardID: cardID, Label: label, Result: res})
		})
	})
}

func (a *App) cancelRegen(ev core.RegenerateCancelled) {
	if cancel, ok := a.regenRuns[regenKey(ev.CardID, ev.Label)]; ok {
		cancel()
	}
}

type regenRun struct {
	sp        core.Space
	dir       string
	label     core.GeneratedLabel
	pins      []core.PinnedFile
	proposal  int
	mac       *sandboxStart
	container *sandboxStart
}

func (r regenRun) sandboxed() bool {
	t := r.sp.Sandbox.Type
	return t == core.SandboxMac && r.mac != nil || t.Containers() && r.container != nil
}

func (a *App) regenStart(sp core.Space, wt core.Worktree) *sandboxStart {
	sb := sp.Sandbox
	sb.Image.OwnClaude, sb.Secrets, sb.Services, sb.Setup = true, nil, nil, nil
	dir := expandHome(a.Files, wt.Path)
	return &sandboxStart{kind: sandbox.KindMeasure, paneID: core.ID("regen-" + string(sp.ID)), sp: startSpace(sp), wt: wt, sb: sb,
		worktree: dir, startDir: dir, settings: settingsSnapshot(a.State.Sandboxing), det: a.sbx.detection, detected: a.sbx.detected}
}

func (a *App) runRegen(ctx context.Context, r regenRun) core.RegenResult {
	var res core.RegenResult
	parent := filepath.Dir(r.dir)
	if r.sp.Sandbox.Type == core.SandboxVM {
		parent = a.vmShare(r.sp.ID)
	}
	scratch := filepath.Join(parent, ".bento-regen-"+newProbeToken()+".noindex")
	defer a.Files.RemoveAll(scratch)
	if err := copyKnownFiles(a.Files, a.gitAt(r.dir), r.dir, scratch); err != nil {
		res.Err = regenNoCopy(err)
		return res
	}
	if sr, err := files.OpenFenced(a.Files, scratch); err == nil {
		for _, f := range r.label.Files {
			if p := filepath.FromSlash(f.Path); filepath.IsLocal(p) {
				_ = sr.Remove(p)
			}
		}
		sr.Close()
	}
	var out string
	var err error
	res.Where, out, err = a.regenRunCommand(ctx, r, scratch)
	res.Output = endOf(out, remenv.MaxOutput)
	if err != nil {
		res.Err = regenFailed(err, out, r.noSocket())
		return res
	}
	return compareRegen(a.Files, a.gitAt(r.dir), r, scratch, res)
}

func regenNoCopy(err error) string {
	return "bento's copy of the worktree couldn't be made. " + errWords(pathless(err))
}

func regenSaid(err error, out string) string {
	var ex regenExit
	if !errors.As(err, &ex) {
		return errWords(err)
	}
	if line := said.Why(out); line != "" {
		return ex.program + " said: " + line
	}
	return fmt.Sprintf("%s ended with exit code %d and said nothing.", ex.program, ex.code)
}

func regenFailed(err error, out, noSocket string) string {
	if noSocket == "" {
		return regenSaid(err, out)
	}
	return fullStop(regenSaid(err, out)) + " " + noSocket
}

func (r regenRun) noSocket() string {
	if r.container == nil {
		return ""
	}
	return r.container.noSocket
}

type regenExit struct {
	program string
	code    int
}

func (e regenExit) Error() string {
	return fmt.Sprintf("%s ended with exit code %d", e.program, e.code)
}

func (a *App) regenRunCommand(ctx context.Context, r regenRun, scratch string) (string, string, error) {
	command := r.label.Command
	switch t := r.sp.Sandbox.Type; {
	case t == core.SandboxMac && r.mac != nil:
		where := "in " + r.sp.Name + "'s Mac sandbox"
		mb, err := a.macBase(ctx, r.mac, false)
		if err != nil {
			return where, "", err
		}
		mb.writes = append(mb.writes, scratch)
		profile, err := a.macProfile(ctx, r.mac, mb, 0, "regenerate")
		if err != nil {
			return where, "", err
		}
		cmd := a.programs().Command(ctx, SandboxExec, "-f", profile, "/bin/sh", "-c", command)
		cmd.Dir, cmd.Env = scratch, mb.env
		out, err := cmd.CombinedOutput()
		return where, string(out), commandErr(command, err)
	case t.Containers() && r.container != nil:
		where := "in " + r.sp.Name + "'s " + map[bool]string{true: "Private VM", false: "Docker sandbox"}[t == core.SandboxVM]
		eng, _, id, _, cleanup, err := a.scratchContainer(ctx, r.container, scratch, "", "regen", true)
		if cleanup != nil {
			defer cleanup()
		}
		if err != nil {
			return where, "", err
		}
		code, out, err := eng.Exec(ctx, id, "", []string{"/bin/sh", "-c", "cd " + shellQuote(scratch) + " && " + command})
		if err == nil && code != 0 {
			err = regenExit{program: firstWord(command), code: code}
		}
		return where, out, err
	}
	where := oswords.Say("on your Mac") + " (" + r.sp.Name + " has no sandbox)"
	cmd := a.programs().Command(ctx, "/bin/sh", "-c", command)
	cmd.Dir, cmd.Env = scratch, a.commitEnv()
	out, err := cmd.CombinedOutput()
	return where, string(out), commandErr(command, err)
}

func compareRegen(fsys files.FS, g git.Repo, r regenRun, scratch string, res core.RegenResult) core.RegenResult {
	sr, err := files.OpenFenced(fsys, scratch)
	if err != nil {
		for _, f := range r.label.Files {
			res.Missing = append(res.Missing, f.Path)
		}
		return res
	}
	defer sr.Close()
	pins := map[string]core.PinnedFile{}
	for _, p := range r.pins {
		pins[p.Path] = p
	}
	labelled := map[string]bool{}
	for _, f := range r.label.Files {
		labelled[f.Path] = true
		made, err := readMade(sr, f.Path)
		if err != nil {
			res.Missing = append(res.Missing, f.Path)
			continue
		}
		carried, ok := shipBytes(g, f.Path, pins)
		if !ok || !bytes.Equal(made, carried) {
			res.Differ = append(res.Differ, f.Path)
			continue
		}
		res.Same++
	}
	var globs []review.Glob
	for _, p := range r.label.Paths {
		if g, err := review.ParseGlob(p); err == nil {
			globs = append(globs, g)
		}
	}
	walkMade(sr, ".", func(rel string) {
		rel = filepath.ToSlash(rel)
		if labelled[rel] || !slices.ContainsFunc(globs, func(g review.Glob) bool { return g.Match(rel) }) {
			return
		}
		made, err := readMade(sr, rel)
		if err != nil {
			return
		}
		if head, ok := headBytes(g, rel); !ok || !bytes.Equal(made, head) {
			res.Extra = append(res.Extra, rel)
		}
	})
	slices.Sort(res.Differ)
	slices.Sort(res.Missing)
	slices.Sort(res.Extra)
	return res
}

func shipBytes(r git.Repo, path string, pins map[string]core.PinnedFile) ([]byte, bool) {
	if pin, ok := pins[path]; ok && pin.Blob != "" {
		got, err := r.Read(context.Background(), 0, git.Oid(pin.Blob))
		if err != nil {
			return nil, false
		}
		return got[git.Oid(pin.Blob)], true
	}
	return headBytes(r, path)
}

func headBytes(r git.Repo, path string) ([]byte, bool) {
	got, err := r.Contents(context.Background(), git.AtHead, path)
	if err != nil {
		return nil, false
	}
	b, ok := got[path]
	return b, ok
}

func readMade(sr files.Root, path string) ([]byte, error) {
	p := filepath.FromSlash(path)
	if !filepath.IsLocal(p) {
		return nil, &fs.PathError{Op: "read", Path: path, Err: fs.ErrInvalid}
	}
	return files.ReadIn(sr, p, maxRegenerateFile)
}

func walkMade(sr files.Root, dir string, each func(rel string)) {
	entries, err := files.ReadDirIn(sr, dir)
	if err != nil {
		return
	}
	for _, e := range entries {
		p := filepath.Join(dir, e.Name())
		switch {
		case e.IsDir():
			walkMade(sr, p, each)
		case e.Type().IsRegular():
			each(p)
		}
	}
}

func copyKnownFiles(fsys files.FS, r git.Repo, from, to string) error {
	ctx := context.Background()
	known, err := r.Tracked(ctx)
	if err != nil {
		return err
	}
	st, err := r.Status(ctx, git.StatusOptions{Untracked: true})
	if err != nil {
		return err
	}
	for _, f := range st.Files {
		if f.Kind == git.Untracked {
			known = append(known, f.Path)
		}
	}
	or, err := fsys.OpenRoot(from)
	if err != nil {
		return err
	}
	src, err := files.Fence(or)
	if err != nil {
		or.Close()
		return err
	}
	defer src.Close()
	if err := fsys.MkdirAll(to, 0o755); err != nil {
		return err
	}
	dst, err := files.OpenFenced(fsys, to)
	if err != nil {
		return err
	}
	defer dst.Close()
	for _, p := range known {
		if p == "" || p == ".git" || strings.HasPrefix(p, ".git/") {
			continue
		}
		rel := filepath.FromSlash(p)
		if !filepath.IsLocal(rel) {
			continue
		}
		info, err := src.Lstat(rel)
		if err != nil || !info.Mode().IsRegular() {
			continue
		}
		b, err := files.ReadIn(src, rel, maxRegenerateFile)
		if err != nil {
			return err
		}
		if err := dst.MkdirAll(filepath.Dir(rel), 0o755); err != nil {
			return err
		}
		if err := files.Replace(dst, rel, b, info.Mode().Perm()); err != nil {
			return err
		}
	}
	return nil
}

func commandErr(command string, err error) error {
	if exited(err) {
		return regenExit{program: firstWord(command), code: exitCode(err)}
	}
	return err
}

func firstWord(s string) string {
	if f := strings.Fields(s); len(f) > 0 {
		return f[0]
	}
	return s
}

func shellQuote(s string) string { return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'" }

func endOf(s string, max int) string {
	if len(s) <= max {
		return s
	}
	s = s[len(s)-max:]
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		s = s[i+1:]
	}
	return s
}

func regenPins(card core.ApprovalCard) []core.PinnedFile {
	var pins []core.PinnedFile
	for _, it := range card.CommitSteps() {
		pins = append(pins, it.Step.Pins...)
	}
	return pins
}
