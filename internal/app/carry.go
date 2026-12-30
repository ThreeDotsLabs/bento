package app

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"golang.org/x/sys/unix"

	"github.com/ThreeDotsLabs/bento/internal/agent"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/files"
	"github.com/ThreeDotsLabs/bento/internal/sandbox"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/inspect"
	"github.com/ThreeDotsLabs/bento/internal/spaceconfig"
)

func (a *App) carryThenStart(now time.Time, paneID core.ID, c core.ConversationCarry, resume bool) {
	if c.Kind == core.AgentOpencode {
		a.carryOpencodeThenStart(now, paneID, c, resume)
		return
	}
	gone := a.stopAgentProcess(paneID)
	plan, err := a.planCarry(paneID, c)
	if err != nil {
		a.apply(now, carryFailed(paneID, c, err))
		return
	}
	if a.carrying == nil {
		a.carrying = map[core.ID]int{}
	}
	a.carries++
	n := a.carries
	a.carrying[paneID] = n
	held, hold := a.carryHeld(paneID, c.Move)
	a.background(func() {
		defer held.panics()
		held.join(hold)
		gone()
		err := plan.run(a.Files)
		a.post(func() {
			if a.carrying[paneID] != n {
				held.leaveNow("")
				return
			}
			held.leaveErr(err)
			delete(a.carrying, paneID)
			now := a.now()
			if _, _, _, ok := a.State.Pane(paneID); !ok {
				return
			}
			if err != nil {
				a.apply(now, carryFailed(paneID, c, err))
				return
			}
			a.startAgent(now, paneID, resume)
		})
	})
}

func (a *App) carryOpencodeThenStart(now time.Time, paneID core.ID, c core.ConversationCarry, resume bool) {
	var exp agent.ConversationExporter
	if s, ok := a.sessions.lookup(paneID); ok {
		exp, _ = s.codex.(agent.ConversationExporter)
	}
	if exp == nil {
		a.apply(now, carryFailed(paneID, c, errors.New("its OpenCode server isn't running, so bento couldn't export the conversation")))
		return
	}
	if a.carrying == nil {
		a.carrying = map[core.ID]int{}
	}
	a.carries++
	n := a.carries
	a.carrying[paneID] = n
	held, hold := a.carryHeld(paneID, c.Move)
	a.background(func() {
		defer held.panics()
		held.join(hold)
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		data, err := exp.ExportConversation(ctx)
		cancel()
		a.post(func() {
			if a.carrying[paneID] != n {
				held.leaveNow("")
				return
			}
			now := a.now()
			if _, _, _, ok := a.State.Pane(paneID); !ok {
				held.leaveNow("")
				delete(a.carrying, paneID)
				return
			}
			if err != nil {
				held.leaveErr(err)
				delete(a.carrying, paneID)
				a.apply(now, carryFailed(paneID, c, err))
				return
			}
			gone := a.stopAgentProcess(paneID)
			a.background(func() {
				defer held.panics()
				gone()
				a.post(func() {
					held.leaveNow("")
					if a.carrying[paneID] != n {
						return
					}
					delete(a.carrying, paneID)
					if _, _, _, ok := a.State.Pane(paneID); !ok {
						return
					}
					if a.carriedIn == nil {
						a.carriedIn = map[core.ID]json.RawMessage{}
					}
					a.carriedIn[paneID] = data
					a.startAgent(a.now(), paneID, resume)
				})
			})
		})
	})
}

func (a *App) carryHeld(paneID core.ID, move core.RestartSandbox) (*quitHeld, core.QuitHold) {
	ag, _ := a.State.AgentForPane(paneID)
	who := a.State.PaneAgentName(paneID)
	return a.quitHold(core.ID("carry:" + string(paneID))), carryHold(ag.ID, who, move)
}

func carryHold(agent core.ID, who string, move core.RestartSandbox) core.QuitHold {
	to, stays := "for its restart", "the conversation it had stays as it was"
	switch move {
	case core.RestartWithoutSandbox:
		to, stays = "out of its sandbox, for its restart without one", "the conversation in its sandbox stays as it was"
	case core.RestartInItsSandbox:
		to, stays = "into its sandbox, for its restart in it", "the conversation outside its sandbox stays as it was"
	}
	return core.QuitHold{
		Agent: agent, Name: who, What: "copying its conversation",
		Sentence: possessive(who) + " conversation is being copied " + to,
		Of:       "the copy of " + possessive(who) + " conversation",
		NowLine:  "the copy can be missing: " + possessive(who) + " tab then says so and offers New Conversation; " + stays,
		Cut:      "Can lose the copy",
		Tier:     core.TierQuiet,
	}
}

func carryFailed(paneID core.ID, c core.ConversationCarry, err error) core.CarryFailed {
	return core.CarryFailed{PaneID: paneID, Move: c.Move, Why: sentenceCase(err.Error()), Back: c.Back}
}

type carryPlan struct {
	kind          core.AgentKind
	from, to, mac string
	id            string
	saved         bool
	into          bool
	worktree      string
	pane          core.Pane
	cfg           spaceconfig.Agent
}

func (a *App) planCarry(paneID core.ID, c core.ConversationCarry) (carryPlan, error) {
	sp, wt, p, ok := a.State.Pane(paneID)
	if !ok {
		return carryPlan{}, errors.New("its tab is gone")
	}
	if !core.PlainSessionID(p.SessionID) {
		return carryPlan{}, fmt.Errorf("its session id %q is no plain id, so bento makes no file name of it", firstRunes(p.SessionID, 80))
	}
	mac, box, err := a.conversationFolders(sp, c)
	if err != nil {
		return carryPlan{}, err
	}
	pl := carryPlan{kind: c.Kind, from: box, to: mac, mac: mac, id: p.SessionID, saved: a.State.ConversationSaved(paneID), worktree: wt.Path, pane: p}
	if c.Move == core.RestartInItsSandbox {
		pl.from, pl.to, pl.into = mac, box, true
	}
	if c.Kind != core.AgentCodex {
		if pl.cfg, err = a.paneAgentConfig(sp, p, true); err != nil {
			return carryPlan{}, err
		}
	}
	return pl, nil
}

func (pl carryPlan) run(fsys files.FS) error {
	if pl.kind == core.AgentCodex {
		return carryCodex(fsys, pl.from, pl.to, pl.id, pl.saved)
	}
	_, dir, err := startDir(fsys, dirOrHome(fsys, pl.worktree), pl.pane, pl.cfg, true)
	if err != nil {
		return err
	}
	project := sandbox.ProjectDirName(dir)
	if pl.into {
		if err := unlinkConversations(fsys, pl.to); err != nil {
			return err
		}
	}
	return carryClaude(fsys, pl.from, pl.to, project, filepath.Join(pl.mac, "projects", project), pl.id, pl.saved)
}

func (a *App) conversationFolders(sp core.Space, c core.ConversationCarry) (mac, box string, err error) {
	if c.Kind == core.AgentCodex {
		mac = a.terminalCodexHome()
		if mac == "" {
			return "", "", errors.New("there is no Codex home on this Mac to copy it to")
		}
		return mac, a.codexStateOf(sp.ID, c.Sandbox.Home), nil
	}
	mac, err = a.macClaudeHome()
	if err != nil {
		return "", "", err
	}
	if c.Sandbox.Type == core.SandboxMac {
		return mac, a.macDirs(sp.ID).claude, nil
	}
	return "", "", fmt.Errorf("%s's sandbox keeps its conversations in a volume bento can't read", sp.Name)
}

func firstRunes(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return string(r[:n]) + "…"
	}
	return s
}

func (a *App) macClaudeHome() (string, error) {
	if a.Sandbox.ClaudeHome != "" {
		return a.Sandbox.ClaudeHome, nil
	}
	return inspect.ClaudeDir(a.Files)
}

func carryClaude(fsys files.FS, from, to, project, macProject, id string, saved bool) error {
	if !core.PlainSessionID(id) {
		return fmt.Errorf("its session id %q is no plain id, so bento makes no file name of it", firstRunes(id, 80))
	}
	none := func() error {
		if saved {
			return fmt.Errorf("its conversation has no transcript in %s to copy", filepath.Join(from, "projects", project))
		}
		return nil
	}
	src, err := openTree(fsys, from, false)
	if errors.Is(err, fs.ErrNotExist) {
		return none()
	}
	if err != nil {
		return err
	}
	defer src.close()
	if linked, err := src.linksTo(filepath.Join("projects", project), macProject); err != nil || linked {
		return err
	}
	srcProj, err := src.walk(false, "projects", project)
	if errors.Is(err, fs.ErrNotExist) {
		return none()
	}
	if err != nil {
		return err
	}
	defer srcProj.close()
	if _, err := srcProj.stat(id + ".jsonl"); errors.Is(err, fs.ErrNotExist) {
		return none()
	} else if err != nil {
		return err
	}
	dst, err := openTree(fsys, to, true)
	if err != nil {
		return err
	}
	defer dst.close()
	if linked, err := dst.linksTo(filepath.Join("projects", project), macProject); err != nil || linked {
		return err
	}
	if other, err := dst.elsewhere(project, id+".jsonl"); err != nil {
		return err
	} else if other != "" {
		return fmt.Errorf("%s holds this conversation in a second folder, projects/%s: Claude Code would find neither", to, other)
	}
	if there, err := dst.walk(false, "projects", project); err == nil {
		err = carryFiles(srcProj, there, id, false)
		there.close()
		if err != nil {
			return err
		}
	} else if !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	dstProj, err := dst.walk(true, "projects", project)
	if err != nil {
		return err
	}
	defer dstProj.close()
	return carryFiles(srcProj, dstProj, id, true)
}

func carryFiles(src, dst tree, id string, write bool) error {
	if err := carryFile(src, dst, id+".jsonl", write); err != nil {
		return err
	}
	return copyFolder(src, dst, id, 0, write)
}

func carryCodex(fsys files.FS, from, to, id string, saved bool) error {
	if !core.PlainSessionID(id) {
		return fmt.Errorf("its thread id %q is no plain id, so bento makes no file name of it", firstRunes(id, 80))
	}
	none := func() error {
		if saved {
			return fmt.Errorf("its conversation has no rollout in %s to copy", filepath.Join(from, "sessions"))
		}
		return nil
	}
	src, err := openTree(fsys, from, false)
	if errors.Is(err, fs.ErrNotExist) {
		return none()
	}
	if err != nil {
		return err
	}
	defer src.close()
	have, err := rollouts(src, id)
	if err != nil {
		return err
	}
	if len(have) == 0 {
		return none()
	}
	dst, err := openTree(fsys, to, true)
	if err != nil {
		return err
	}
	defer dst.close()
	there, err := rollouts(dst, id)
	if err != nil {
		return err
	}
	for _, r := range there {
		if !containsRollout(have, r) {
			return fmt.Errorf("%s holds this conversation in a second file, sessions/%s: Codex would resume either", to, r.path())
		}
	}
	for _, write := range []bool{false, true} {
		for _, r := range have {
			day, err := dst.walk(write, "sessions", r.year, r.month, r.day)
			if errors.Is(err, fs.ErrNotExist) && !write {
				continue
			}
			if err != nil {
				return err
			}
			from, err := src.walk(false, "sessions", r.year, r.month, r.day)
			if err != nil {
				day.close()
				return err
			}
			err = carryFile(from, day, r.name, write)
			from.close()
			day.close()
			if err != nil {
				return err
			}
		}
	}
	return nil
}

type rollout struct{ year, month, day, name string }

func (r rollout) path() string { return strings.Join([]string{r.year, r.month, r.day, r.name}, "/") }

func containsRollout(rs []rollout, r rollout) bool {
	for _, o := range rs {
		if o == r {
			return true
		}
	}
	return false
}

func rollouts(t tree, id string) ([]rollout, error) {
	sessions, err := t.walk(false, "sessions")
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer sessions.close()
	var out []rollout
	err = eachFolder(sessions, func(year tree, y string) error {
		return eachFolder(year, func(month tree, m string) error {
			return eachFolder(month, func(day tree, d string) error {
				names, err := day.files()
				for _, n := range names {
					if strings.HasPrefix(n, "rollout-") && strings.HasSuffix(n, ".jsonl") &&
						(strings.HasSuffix(n, "-"+id+".jsonl") || strings.Contains(n, "-"+id+"_")) {
						out = append(out, rollout{y, m, d, n})
					}
				}
				return err
			})
		})
	})
	return out, err
}

func eachFolder(t tree, do func(tree, string) error) error {
	names, err := t.folders()
	if err != nil {
		return err
	}
	for _, n := range names {
		sub, err := t.walk(false, n)
		if err != nil {
			return err
		}
		err = do(sub, n)
		sub.close()
		if err != nil {
			return err
		}
	}
	return nil
}

func carryFile(src, dst tree, name string, write bool) error {
	sst, err := src.stat(name)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if kindOf(sst) != unix.S_IFREG {
		return fmt.Errorf("%s is not a file", filepath.Join(src.path, name))
	}
	dsT, err := dst.stat(name)
	switch {
	case errors.Is(err, fs.ErrNotExist), err == nil && kindOf(dsT) == unix.S_IFLNK:
		return copyTo(src, dst, name, sst, write)
	case err != nil:
		return err
	case kindOf(dsT) != unix.S_IFREG:
		return fmt.Errorf("%s is not a file", filepath.Join(dst.path, name))
	}
	a, err := src.open(name)
	if err != nil {
		return err
	}
	defer a.Close()
	b, err := dst.open(name)
	if err != nil {
		return err
	}
	defer b.Close()
	short := min(sst.Size, dsT.Size)
	same, err := samePrefix(a, b, short)
	if err != nil {
		return err
	}
	switch {
	case strings.HasSuffix(name, ".meta.json"):
		if same && sst.Size == dsT.Size {
			return nil
		}
		return copyTo(src, dst, name, sst, write)
	case !same:
		return fmt.Errorf("%s and %s diverged: each holds what the other doesn't, so bento replaces neither", filepath.Join(src.path, name), filepath.Join(dst.path, name))
	case sst.Size > dsT.Size:
		return copyTo(src, dst, name, sst, write)
	}
	return nil
}

func copyTo(src, dst tree, name string, sst unix.Stat_t, write bool) error {
	if !write {
		return nil
	}
	f, err := src.open(name)
	if err != nil {
		return err
	}
	defer f.Close()
	return dst.replace(name, f, mtime(sst))
}

func samePrefix(a, b *os.File, n int64) (bool, error) {
	ab, bb := make([]byte, 64<<10), make([]byte, 64<<10)
	for n > 0 {
		k := int(min(n, int64(len(ab))))
		if _, err := io.ReadFull(a, ab[:k]); err != nil {
			return false, err
		}
		if _, err := io.ReadFull(b, bb[:k]); err != nil {
			return false, err
		}
		if !bytes.Equal(ab[:k], bb[:k]) {
			return false, nil
		}
		n -= int64(k)
	}
	return true, nil
}

func copyFolder(src, dst tree, name string, depth int, write bool) error {
	sst, err := src.stat(name)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if kindOf(sst) != unix.S_IFDIR || depth > 4 {
		return nil
	}
	from, err := src.walk(false, name)
	if err != nil {
		return err
	}
	defer from.close()
	into, err := dst.walk(write, name)
	if errors.Is(err, fs.ErrNotExist) && !write {
		return nil
	}
	if err != nil {
		return err
	}
	defer into.close()
	files, err := from.files()
	if err != nil {
		return err
	}
	for _, f := range files {
		if err := carryFile(from, into, f, write); err != nil {
			return err
		}
	}
	folders, err := from.folders()
	if err != nil {
		return err
	}
	for _, d := range folders {
		if err := copyFolder(from, into, d, depth+1, write); err != nil {
			return err
		}
	}
	return nil
}

func mtime(st unix.Stat_t) time.Time { return time.Unix(st.Mtim.Unix()) }

func kindOf(st unix.Stat_t) uint32 { return uint32(st.Mode) & unix.S_IFMT }

type tree struct {
	fd   int
	path string
}

func openTree(fsys files.FS, dir string, create bool) (tree, error) {
	if create {
		if err := fsys.MkdirAll(dir, 0o700); err != nil {
			return tree{}, err
		}
	}
	fd, err := unix.Open(dir, unix.O_RDONLY|unix.O_DIRECTORY|unix.O_CLOEXEC, 0)
	if err != nil {
		return tree{}, &fs.PathError{Op: "open", Path: dir, Err: err}
	}
	return tree{fd: fd, path: dir}, nil
}

func (t tree) close() { _ = unix.Close(t.fd) }

func ownFolder(fsys files.FS, dir string) (tree, error) {
	parent, err := openTree(fsys, filepath.Dir(dir), true)
	if err != nil {
		return tree{}, err
	}
	defer parent.close()
	return parent.own(filepath.Base(dir))
}

func (t tree) own(name string) (tree, error) {
	if st, err := t.stat(name); err == nil && kindOf(st) == unix.S_IFLNK {
		if err := unix.Unlinkat(t.fd, name, 0); err != nil && !errors.Is(err, unix.ENOENT) {
			return tree{}, &fs.PathError{Op: "remove", Path: filepath.Join(t.path, name), Err: err}
		}
	}
	return t.walk(true, name)
}

func ownWritable(fsys files.FS, dir string) error {
	t, err := ownFolder(fsys, dir)
	if err != nil {
		return err
	}
	defer t.close()
	var st unix.Stat_t
	if err := unix.Fstat(t.fd, &st); err != nil {
		return &fs.PathError{Op: "stat", Path: dir, Err: err}
	}
	if int(st.Uid) != os.Getuid() {
		return fmt.Errorf("%s isn't yours: bento doesn't give it to a sandbox", dir)
	}
	return nil
}

func (t tree) relink(name, source string) error {
	if err := plainName(t.path, name); err != nil {
		return err
	}
	if unix.Unlinkat(t.fd, name, 0) != nil {
		_ = unix.Unlinkat(t.fd, name, unix.AT_REMOVEDIR)
	}
	if err := unix.Symlinkat(source, t.fd, name); err != nil {
		return &fs.PathError{Op: "link", Path: filepath.Join(t.path, name), Err: err}
	}
	return nil
}

func (t tree) walk(create bool, names ...string) (tree, error) {
	cur := tree{fd: -1, path: t.path}
	fd := t.fd
	for _, name := range names {
		if err := plainName(cur.path, name); err != nil {
			if cur.fd >= 0 {
				cur.close()
			}
			return tree{}, err
		}
		next, err := unix.Openat(fd, name, unix.O_RDONLY|unix.O_DIRECTORY|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0)
		if errors.Is(err, unix.ENOENT) && create {
			if err = unix.Mkdirat(fd, name, 0o700); err == nil || errors.Is(err, unix.EEXIST) {
				next, err = unix.Openat(fd, name, unix.O_RDONLY|unix.O_DIRECTORY|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0)
			}
		}
		if cur.fd >= 0 {
			cur.close()
		}
		path := filepath.Join(cur.path, name)
		switch {
		case errors.Is(err, unix.ELOOP), errors.Is(err, unix.ENOTDIR):
			return tree{}, fmt.Errorf("%s is a link or a file, not a folder: bento doesn't follow it", path)
		case err != nil:
			return tree{}, &fs.PathError{Op: "open", Path: path, Err: err}
		}
		cur, fd = tree{fd: next, path: path}, next
	}
	if cur.fd < 0 {
		return tree{}, errors.New("no folder to walk to")
	}
	return cur, nil
}

func (t tree) linksTo(rel, want string) (bool, error) {
	dir, name := filepath.Split(rel)
	parent := t
	if dir = strings.Trim(dir, "/"); dir != "" {
		p, err := t.walk(false, strings.Split(dir, "/")...)
		if errors.Is(err, fs.ErrNotExist) {
			return false, nil
		}
		if err != nil {
			return false, err
		}
		defer p.close()
		parent = p
	}
	st, err := parent.stat(name)
	if err != nil || kindOf(st) != unix.S_IFLNK {
		return false, nil
	}
	to, err := parent.readlink(name)
	if err != nil {
		return false, err
	}
	if filepath.Clean(to) != filepath.Clean(want) {
		return false, fmt.Errorf("%s is a link bento didn't make: bento doesn't follow it", filepath.Join(parent.path, name))
	}
	return true, nil
}

func (t tree) readlink(name string) (string, error) {
	if err := plainName(t.path, name); err != nil {
		return "", err
	}
	buf := make([]byte, 4096)
	n, err := unix.Readlinkat(t.fd, name, buf)
	if err != nil {
		return "", &fs.PathError{Op: "readlink", Path: filepath.Join(t.path, name), Err: err}
	}
	return string(buf[:n]), nil
}

func plainName(dir, name string) error {
	if name == "" || name == "." || strings.Contains(name, "/") || strings.Contains(name, "..") || strings.ContainsRune(name, 0) {
		return fmt.Errorf("%q is no plain name in %s: bento doesn't look it up", firstRunes(name, 80), dir)
	}
	return nil
}

func (t tree) stat(name string) (unix.Stat_t, error) {
	var st unix.Stat_t
	if err := plainName(t.path, name); err != nil {
		return st, err
	}
	err := unix.Fstatat(t.fd, name, &st, unix.AT_SYMLINK_NOFOLLOW)
	if errors.Is(err, unix.ENOENT) {
		return st, fs.ErrNotExist
	}
	if err != nil {
		return st, &fs.PathError{Op: "stat", Path: filepath.Join(t.path, name), Err: err}
	}
	return st, nil
}

func (t tree) open(name string) (*os.File, error) {
	if err := plainName(t.path, name); err != nil {
		return nil, err
	}
	fd, err := unix.Openat(t.fd, name, unix.O_RDONLY|unix.O_NOFOLLOW|unix.O_NONBLOCK|unix.O_CLOEXEC, 0)
	if err != nil {
		return nil, &fs.PathError{Op: "open", Path: filepath.Join(t.path, name), Err: err}
	}
	var st unix.Stat_t
	if err := unix.Fstat(fd, &st); err != nil || kindOf(st) != unix.S_IFREG {
		_ = unix.Close(fd)
		return nil, fmt.Errorf("%s is not a file", filepath.Join(t.path, name))
	}
	if err := unix.SetNonblock(fd, false); err != nil {
		_ = unix.Close(fd)
		return nil, err
	}
	return os.NewFile(uintptr(fd), filepath.Join(t.path, name)), nil
}

func (t tree) replace(name string, r io.Reader, at time.Time) error {
	return t.fresh(name, r, at, func(tmp string) error { return unix.Renameat(t.fd, tmp, t.fd, name) })
}

func (t tree) place(name string, r io.Reader, at time.Time) error {
	return t.fresh(name, r, at, func(tmp string) error { return unix.Linkat(t.fd, tmp, t.fd, name, 0) })
}

func (t tree) fresh(name string, r io.Reader, at time.Time, give func(tmp string) error) error {
	if err := plainName(t.path, name); err != nil {
		return err
	}
	var b [8]byte
	_, _ = rand.Read(b[:])
	tmp := ".bento-carry-" + hex.EncodeToString(b[:])
	fd, err := unix.Openat(t.fd, tmp, unix.O_WRONLY|unix.O_CREAT|unix.O_EXCL|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0o600)
	if err != nil {
		return &fs.PathError{Op: "create", Path: filepath.Join(t.path, tmp), Err: err}
	}
	f := os.NewFile(uintptr(fd), filepath.Join(t.path, tmp))
	_, err = io.Copy(f, r)
	if err == nil {
		tv := []unix.Timeval{unix.NsecToTimeval(at.UnixNano()), unix.NsecToTimeval(at.UnixNano())}
		err = unix.Futimes(fd, tv)
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = give(tmp)
	}
	_ = unix.Unlinkat(t.fd, tmp, 0)
	if err != nil {
		return &fs.PathError{Op: "write", Path: filepath.Join(t.path, name), Err: err}
	}
	return nil
}

func (t tree) entries(want uint32) ([]string, error) {
	dup, err := unix.Dup(t.fd)
	if err != nil {
		return nil, err
	}
	f := os.NewFile(uintptr(dup), t.path)
	defer f.Close()
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		return nil, err
	}
	names, err := f.Readdirnames(-1)
	if err != nil {
		return nil, err
	}
	var out []string
	for _, n := range names {
		if st, err := t.stat(n); err == nil && kindOf(st) == want {
			out = append(out, n)
		}
	}
	return out, nil
}

func (t tree) files() ([]string, error)   { return t.entries(unix.S_IFREG) }
func (t tree) folders() ([]string, error) { return t.entries(unix.S_IFDIR) }

func (t tree) elsewhere(project, name string) (string, error) {
	projects, err := t.walk(false, "projects")
	if errors.Is(err, fs.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	defer projects.close()
	return projects.holding(project, name)
}

func (t tree) holding(project, name string) (string, error) {
	projects := t
	if err := plainName(projects.path, name); err != nil {
		return "", err
	}
	folders, err := projects.folders()
	if err != nil {
		return "", err
	}
	links, err := projects.entries(unix.S_IFLNK)
	if err != nil {
		return "", err
	}
	for _, f := range append(folders, links...) {
		if f == project {
			continue
		}
		var st unix.Stat_t
		if unix.Fstatat(projects.fd, f+"/"+name, &st, unix.AT_SYMLINK_NOFOLLOW) == nil {
			return f, nil
		}
	}
	return "", nil
}
