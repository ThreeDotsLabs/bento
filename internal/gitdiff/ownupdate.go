package gitdiff

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"path/filepath"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/files"
	"github.com/ThreeDotsLabs/bento/internal/git"
)

const OwnUpdateFile = "bento-update"

type OwnUpdate struct {
	Op    string    `json:"op"`
	From  string    `json:"from"`
	Onto  string    `json:"onto,omitempty"`
	Began time.Time `json:"began"`
	Main  *MainAct  `json:"main,omitempty"`
	Nonce string    `json:"nonce,omitempty"`
	Seal  string    `json:"seal,omitempty"`
}

const (
	MainBring = "bring"
	MainUse   = "use"
)

type MainAct struct {
	Act        string   `json:"act"`
	Branch     string   `json:"branch"`
	RemEnv     string   `json:"remEnv"`
	Worktree   string   `json:"worktree"`
	Dirty      []string `json:"dirty,omitempty"`
	DirtyCount int      `json:"dirtyCount,omitempty"`
	DirtyMore  bool     `json:"dirtyMore,omitempty"`
}

const dirtyCap = 200

func mainWithDirty(ctx context.Context, r git.Real, main *MainAct) *MainAct {
	if main == nil {
		return nil
	}
	m := *main
	m.Dirty, m.DirtyCount, m.DirtyMore = nil, 0, false
	st, err := r.Status(ctx, git.StatusOptions{Untracked: true})
	if err != nil {
		return &m
	}
	m.DirtyCount = len(st.Files)
	for i, f := range st.Files {
		if i == dirtyCap {
			m.DirtyMore = true
			break
		}
		m.Dirty = append(m.Dirty, f.Path)
	}
	return &m
}

func (o OwnUpdate) ownOf(h git.Head) bool {
	if o.Main != nil {
		return false
	}
	open := openOperation(h.Open)
	if open == "" || open != o.Op || string(beganFrom(h)) != o.From {
		return false
	}
	with := string(openWith(h))
	return o.Onto == "" || with == "" || with == o.Onto
}

func ownUpdateRoot(fsys files.FS, ctx context.Context, r git.Real) (root files.Root, place string, err error) {
	p, err := r.Paths(ctx)
	if err != nil {
		return nil, "", err
	}
	if p.GitDir == "" {
		return nil, "", errors.New("git said no folder of its own for the checkout")
	}
	root, err = gitRoot(fsys, p.GitDir)
	if err != nil {
		return nil, "", err
	}
	return root, recordPlace(root, p.GitDir), nil
}

func nonceIn(root files.Root) string {
	data, err := files.ReadIn(root, OwnUpdateFile, maxRecord)
	if err != nil {
		return ""
	}
	var o OwnUpdate
	if json.Unmarshal(data, &o) != nil {
		return ""
	}
	return o.Nonce
}

func keepOwnUpdate(fsys files.FS, ctx context.Context, r git.Real, o OwnUpdate) error {
	root, place, err := ownUpdateRoot(fsys, ctx, r)
	if err != nil {
		return err
	}
	defer root.Close()
	l := ledger()
	o.Seal, o.Nonce = "", ""
	if l != nil {
		o.Nonce = newNonce()
		if err := l.Keep(o.Nonce); err != nil {
			return err
		}
	}
	data, err := json.Marshal(o)
	if err != nil {
		return err
	}
	if o.Seal = sealOf(place, data); o.Seal != "" {
		if data, err = json.Marshal(o); err != nil {
			return err
		}
	}
	was := nonceIn(root)
	if err := files.Replace(root, OwnUpdateFile, data, 0o644); err != nil {
		return err
	}
	if l != nil && was != "" && was != o.Nonce {
		l.Drop(was)
	}
	return nil
}

func forgetOwnUpdate(fsys files.FS, ctx context.Context, r git.Real) error {
	root, _, err := ownUpdateRoot(fsys, ctx, r)
	if err != nil {
		return err
	}
	defer root.Close()
	was := nonceIn(root)
	if err := root.Remove(OwnUpdateFile); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	if l := ledger(); l != nil && was != "" {
		l.Drop(was)
	}
	return nil
}

func readOwnUpdate(fsys files.FS, ctx context.Context, r git.Real) (OwnUpdate, bool, error) {
	root, place, err := ownUpdateRoot(fsys, ctx, r)
	if err != nil {
		return OwnUpdate{}, false, err
	}
	defer root.Close()
	data, err := files.ReadIn(root, OwnUpdateFile, maxRecord)
	if errors.Is(err, fs.ErrNotExist) || errors.Is(err, files.ErrFenced) {
		return OwnUpdate{}, false, nil
	}
	if err != nil {
		return OwnUpdate{}, false, err
	}
	var o OwnUpdate
	if err := json.Unmarshal(data, &o); err != nil {
		return OwnUpdate{}, false, nil
	}
	seal := o.Seal
	o.Seal = ""
	text, err := json.Marshal(o)
	if err != nil || !sealed(place, text, seal) {
		return OwnUpdate{}, false, nil
	}
	if l := ledger(); l != nil && !l.Live(o.Nonce) {
		return OwnUpdate{}, false, nil
	}
	return o, true, nil
}

func ReadOwnOpen(fsys files.FS, ctx context.Context, r git.Real) (OwnUpdate, bool, error) {
	o, ok, err := readOwnUpdate(fsys, ctx, r)
	if err != nil || !ok {
		return OwnUpdate{}, false, err
	}
	if o.Main != nil {
		return OwnUpdate{}, false, nil
	}
	h, err := r.Head(ctx)
	if err != nil {
		return OwnUpdate{}, false, err
	}
	if openOperation(h.Open) == "" {
		return OwnUpdate{}, false, forgetOwnUpdate(fsys, ctx, r)
	}
	if !o.ownOf(h) {
		return OwnUpdate{}, false, nil
	}
	return o, true, nil
}

func AbortOwnUpdate(fsys files.FS, ctx context.Context, r git.Real, op, from, onto string) error {
	err := AbortUpdate(ctx, r, op, from, onto)
	if err == nil || errors.Is(err, ErrNothingOpen) {
		if ferr := forgetOwnUpdate(fsys, ctx, r); ferr != nil && err == nil {
			return ferr
		}
	}
	return err
}

type MainCut struct {
	OwnUpdate
	Head, Open, Lock string
	New              int
	NewUnknown       bool
}

func (c MainCut) Done() bool { return c.clean() && c.Head == c.Onto }

func (c MainCut) Untouched() bool { return c.clean() && c.Head == c.From }

func (c MainCut) clean() bool {
	return c.Open == "" && c.Lock == "" && c.New == 0 && !c.NewUnknown
}

func newSince(main *MainAct, now []git.FileChange) (int, bool) {
	if main.DirtyMore {
		return 0, len(now) != main.DirtyCount
	}
	before := make(map[string]bool, len(main.Dirty))
	for _, p := range main.Dirty {
		before[p] = true
	}
	n := 0
	for _, f := range now {
		if !before[f.Path] {
			n++
		}
	}
	return n, false
}

func ReadMainCut(fsys files.FS, ctx context.Context, r git.Real) (MainCut, bool, error) {
	o, ok, err := readOwnUpdate(fsys, ctx, r)
	if err != nil || !ok || o.Main == nil {
		return MainCut{}, false, err
	}
	c := MainCut{OwnUpdate: o}
	h, err := r.Head(ctx)
	if err != nil {
		return MainCut{}, false, err
	}
	c.Head, c.Open = string(h.Oid), openOperation(h.Open)
	p, err := r.Paths(ctx)
	if err != nil {
		return MainCut{}, false, err
	}
	lock := filepath.Join(p.GitDir, "index.lock")
	switch _, err := fsys.Lstat(lock); {
	case err == nil:
		c.Lock = lock
	case !errors.Is(err, fs.ErrNotExist):
		return MainCut{}, false, err
	}
	st, err := r.Status(ctx, git.StatusOptions{Untracked: true})
	if err != nil {
		return MainCut{}, false, err
	}
	c.New, c.NewUnknown = newSince(o.Main, st.Files)
	return c, true, nil
}

func MainCutWaits(fsys files.FS, ctx context.Context, r git.Real) bool {
	o, ok, _ := readOwnUpdate(fsys, ctx, r)
	return ok && o.Main != nil
}

func ForgetMainCut(fsys files.FS, ctx context.Context, r git.Real, c MainCut) error {
	o, ok, err := readOwnUpdate(fsys, ctx, r)
	if err != nil || !ok || o.Main == nil || !o.Began.Equal(c.Began) {
		return err
	}
	return forgetOwnUpdate(fsys, ctx, r)
}

func UndoMainUpdate(fsys files.FS, ctx context.Context, r git.Real, dir, before, after string, main MainAct) error {
	_ = keepOwnUpdate(fsys, ctx, r, OwnUpdate{Op: "reset", From: after, Onto: before, Began: time.Now(), Main: mainWithDirty(ctx, r, &main)})
	defer func() { _ = forgetOwnUpdate(fsys, ctx, r) }()
	return UndoUpdate(fsys, ctx, r, dir, before, after)
}
