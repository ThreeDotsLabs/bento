package gitdiff

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/files"
	"github.com/ThreeDotsLabs/bento/internal/git"
)

type Pin struct {
	Path string
	Blob string
	Mode string
	Gone bool
}

func PinFiles(fsys files.FS, ctx context.Context, r git.Staging, dir string, paths []string) ([]Pin, error) {
	root, err := fencedRoot(fsys, dir)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	var pins []Pin
	var links, targets []string
	for _, p := range paths {
		st, err := root.Lstat(p)
		switch {
		case errors.Is(err, os.ErrNotExist):
			pins = append(pins, Pin{Path: p, Gone: true})
		case err != nil:
			return nil, err
		case st.Mode()&os.ModeSymlink != 0:
			target, err := files.ReadlinkIn(root, p)
			if err != nil {
				return nil, err
			}
			links, targets = append(links, p), append(targets, target)
		case st.IsDir():
			head, ok, err := r.GitlinkHead(ctx, filepath.ToSlash(p))
			if err != nil {
				return nil, err
			}
			if !ok {
				return nil, fmt.Errorf("%s is a folder, not a submodule: name the files in it, or add it with git submodule add", p)
			}
			pins = append(pins, Pin{Path: p, Blob: string(head), Mode: ModeGitlink})
		default:
			pin, err := pinFile(ctx, r, root, p)
			if err != nil {
				return nil, err
			}
			pins = append(pins, pin)
		}
	}
	if len(links) > 0 {
		data := make([][]byte, len(targets))
		for i, t := range targets {
			data[i] = []byte(t)
		}
		blobs, err := r.Write(ctx, data...)
		if err != nil {
			return nil, err
		}
		for i, p := range links {
			pins = append(pins, Pin{Path: p, Blob: string(blobs[i]), Mode: ModeSymlink})
		}
	}
	sort.Slice(pins, func(i, j int) bool { return pins[i].Path < pins[j].Path })
	return pins, nil
}

func pinFile(ctx context.Context, r git.Staging, root files.Root, p string) (Pin, error) {
	f, err := root.Open(p)
	if err != nil {
		return Pin{}, err
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return Pin{}, err
	}
	blob, err := r.WriteFrom(ctx, filepath.ToSlash(p), f)
	if err != nil {
		return Pin{}, err
	}
	mode := "100644"
	if st.Mode()&0o111 != 0 {
		mode = ModeExecutable
	}
	return Pin{Path: p, Blob: string(blob), Mode: mode}, nil
}

func PinHunks(ctx context.Context, r git.Repo, path string, hunks map[string]bool) (Pin, error) {
	d, err := Diff(ctx, r, path, AgainstHead)
	if err != nil {
		return Pin{}, err
	}
	for id := range hunks {
		if !hasHunk(d, id) {
			return Pin{}, HunkGoneError{Path: path, Hunk: id}
		}
	}
	if !slices.ContainsFunc(d.Hunks, func(h Hunk) bool { return hunks[h.ID] }) {
		return Pin{}, fmt.Errorf("%s: no hunk chosen", path)
	}
	head, err := r.Blobs(ctx, git.AtHead, path)
	if err != nil && !errors.Is(err, git.ErrNoCommits) {
		return Pin{}, err
	}
	var old []byte
	mode := head[path].Mode
	if oid := head[path].Oid; oid != "" {
		got, err := r.Read(ctx, 0, oid)
		if err != nil {
			return Pin{}, err
		}
		old = got[oid]
	} else {
		disk, err := r.Blobs(ctx, git.Worktree, path)
		if err != nil {
			return Pin{}, err
		}
		mode = disk[path].Mode
	}
	blobs, err := r.Write(ctx, withHunks(old, d, hunks))
	if err != nil {
		return Pin{}, err
	}
	return Pin{Path: path, Blob: string(blobs[0]), Mode: modeString(cmp.Or(mode, 0o100644))}, nil
}

func hasHunk(d FileDiff, id string) bool {
	for _, h := range d.Hunks {
		if h.ID == id {
			return true
		}
	}
	return false
}

func DiskBlobs(fsys files.FS, ctx context.Context, r git.Changes, dir string, paths []string) (map[string]string, error) {
	out := map[string]string{}
	var regular []string
	root, err := fencedRoot(fsys, dir)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	for _, p := range paths {
		st, err := root.Lstat(p)
		switch {
		case errors.Is(err, os.ErrNotExist):
			out[p] = "gone"
		case errors.Is(err, files.ErrFenced):
		case err != nil:
			return nil, err
		case st.Mode().IsRegular():
			regular = append(regular, p)
		}
	}
	if len(regular) == 0 {
		return out, nil
	}
	blobs, err := r.Blobs(ctx, git.Worktree, regular...)
	if err != nil {
		return nil, err
	}
	for _, p := range regular {
		if b := blobs[p]; b.Oid != "" {
			out[p] = string(b.Oid)
		}
	}
	return out, nil
}

func HeadBlobs(ctx context.Context, r git.Changes, paths []string) (map[string]string, error) {
	out := map[string]string{}
	if len(paths) == 0 {
		return out, nil
	}
	blobs, err := r.Blobs(ctx, git.AtHead, paths...)
	if err != nil {
		if errors.Is(err, git.ErrNoCommits) {
			return out, nil
		}
		return nil, err
	}
	for p, b := range blobs {
		if b.Oid != "" {
			out[p] = string(b.Oid)
		}
	}
	return out, nil
}

type AgentCommit struct {
	OID, Short string
	Subject    string
	Message    string
	Author     string
	Parents    []string
	Pushed     bool
}

func (c AgentCommit) Merge() bool { return len(c.Parents) > 1 }

func BranchCommits(ctx context.Context, r git.Repo, head, base string, t Target) ([]AgentCommit, error) {
	got, err := r.Resolve(ctx, git.Ref(head), git.Ref(base), git.Ref(t.Ref()))
	if err != nil {
		return nil, err
	}
	at := func(rev string) git.Oid {
		if isOid(rev) {
			return git.Oid(rev)
		}
		return got[git.Ref(rev)]
	}
	h, b := at(head), at(base)
	if h == "" || b == "" {
		return nil, fmt.Errorf("no commit %s or %s: %w", head, base, git.ErrNotFound)
	}
	log, err := r.Log(ctx, git.LogQuery{Include: []git.Oid{h}, Exclude: []git.Oid{b}, FirstParent: true})
	if err != nil {
		return nil, err
	}
	var notPushed map[git.Oid]bool
	if remote := got[git.Ref(t.Ref())]; remote != "" {
		list, err := r.Log(ctx, git.LogQuery{Include: []git.Oid{h}, Exclude: []git.Oid{remote, b}, FirstParent: true})
		if err != nil {
			return nil, err
		}
		notPushed = map[git.Oid]bool{}
		for _, c := range list {
			notPushed[c.Oid] = true
		}
	}
	return agentCommits(log, notPushed), nil
}

func FirstCommits(ctx context.Context, r git.Repo, head string, limit int) ([]AgentCommit, error) {
	log, err := r.Log(ctx, git.LogQuery{Include: []git.Oid{git.Oid(head)}, FirstParent: true, Limit: limit})
	if err != nil {
		return nil, err
	}
	return agentCommits(log, nil), nil
}

func agentCommits(log []git.CommitInfo, notPushed map[git.Oid]bool) []AgentCommit {
	commits := make([]AgentCommit, 0, len(log))
	for _, c := range log {
		ac := AgentCommit{OID: string(c.Oid), Short: c.Short, Author: c.Author.Name, Subject: c.Subject, Message: strings.TrimSpace(c.Message)}
		for _, p := range c.Parents {
			ac.Parents = append(ac.Parents, string(p))
		}
		ac.Pushed = notPushed != nil && !notPushed[c.Oid]
		commits = append(commits, ac)
	}
	return commits
}

func Signs(ctx context.Context, r git.Facts) bool {
	c, err := r.Config(ctx)
	return err == nil && c.SignsCommits
}

func Apart(ctx context.Context, r git.Repo, branch, head, remote string) (incoming []OutCommit, rewritten bool, err error) {
	if remote == "" || isAncestor(ctx, r, git.Oid(remote), git.Oid(head)) {
		return nil, false, nil
	}
	incoming, err = Incoming(ctx, r, head, remote)
	if err != nil {
		return nil, false, err
	}
	moves, err := r.Reflog(ctx, git.Ref("refs/heads/"+branch), 0)
	if err == nil {
		for _, m := range moves {
			if string(m.Oid) == remote {
				return incoming, true, nil
			}
		}
	}
	return incoming, false, nil
}

func Filters(ctx context.Context, r git.Changes, paths []string) (map[string]string, error) {
	if len(paths) == 0 {
		return nil, nil
	}
	attrs, err := r.Attributes(ctx, []string{"filter"}, paths...)
	if err != nil {
		return nil, err
	}
	filters := map[string]string{}
	for p, a := range attrs {
		if v := a["filter"]; v != "unspecified" && v != "unset" && v != "" {
			filters[p] = v
		}
	}
	return filters, nil
}

const TooBig = 100 << 20

func Reword(ctx context.Context, r git.Repo, head string, messages map[string]string) (string, error) {
	if len(messages) == 0 {
		return head, nil
	}
	if now, err := Head(ctx, r); err != nil || now != head {
		return "", errors.New("the branch moved while the commits were reworded")
	}
	byOid := make(map[git.Oid]string, len(messages))
	for oid, m := range messages {
		byOid[git.Oid(oid)] = m
	}
	to, err := r.Reword(ctx, byOid)
	if errors.Is(err, git.ErrMoved) {
		return "", fmt.Errorf("the branch moved while the commits were reworded: %w", err)
	}
	return string(to), err
}

func short(oid string) string {
	if len(oid) > 7 {
		return oid[:7]
	}
	return oid
}

func UndoCommit(ctx context.Context, r git.Repo, oid string) (string, error) {
	log, err := r.Log(ctx, git.LogQuery{Limit: 1})
	if err != nil {
		return "", err
	}
	if len(log) == 0 || string(log[0].Oid) != oid {
		return "", errors.New("the commit is no longer the last one: something was committed after it")
	}
	if len(log[0].Parents) == 0 {
		return "", errors.New("the commit is the branch's first: there is nothing to go back to")
	}
	if err := r.Reset(ctx, log[0].Parents[0], git.Soft); err != nil {
		return "", err
	}
	return log[0].Message, nil
}

type PushProtection struct {
	Secret string
	Commit string
	Path   string
	Line   int
}

func (p PushProtection) Words() string {
	what := "a secret"
	if p.Secret != "" {
		what = "a secret (" + p.Secret + ")"
	}
	where := ""
	if p.Commit != "" {
		where = " in commit " + short(p.Commit)
	}
	if p.Path != "" {
		where += ", " + p.Path
		if p.Line > 0 {
			where += ":" + strconv.Itoa(p.Line)
		}
	}
	return "GitHub refused the push: it holds " + what + where + ". That commit must be rewritten without it before the branch can be pushed."
}
