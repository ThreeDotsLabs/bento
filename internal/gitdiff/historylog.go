package gitdiff

import (
	"context"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/git"
)

const HistoryPage = 200

const UnpushedMost = 1000

type LogPart uint8

const (
	LogOwn LogPart = iota
	LogDefault
	LogAll
)

type LogFacts struct {
	Name                string
	Tip                 string
	Detached            bool
	Missing, Empty      bool
	Default, DefaultTip string
	IsDefault           bool
	Upstream            string
	Unpushed            map[string]bool
	Shallow             bool
	Branches            []string
	Local               int
}

func (f LogFacts) Folds() bool { return !f.IsDefault && f.DefaultTip != "" && !f.Empty }

func (f LogFacts) PartRange(part LogPart) (include, exclude string) {
	switch {
	case part == LogDefault:
		return f.DefaultTip, ""
	case part == LogAll:
		return f.Tip, ""
	case f.Folds():
		return f.Tip, f.DefaultTip
	}
	return f.Tip, ""
}

func ReadLogFacts(ctx context.Context, r git.Repo, ref string) (LogFacts, error) {
	head, err := r.Head(ctx)
	if err != nil {
		return LogFacts{}, err
	}
	refs, err := r.Refs(ctx, "refs/heads/", "refs/remotes/")
	if err != nil {
		return LogFacts{}, err
	}
	byName := map[git.Ref]git.RefInfo{}
	var f LogFacts
	var remote []string
	for _, ri := range refs {
		byName[ri.Name] = ri
		if name, ok := strings.CutPrefix(string(ri.Name), "refs/heads/"); ok {
			f.Branches = append(f.Branches, name)
		} else if name, ok := strings.CutPrefix(string(ri.Name), "refs/remotes/"); ok && !strings.HasSuffix(name, "/HEAD") {
			remote = append(remote, name)
		}
	}
	f.Local = len(f.Branches)
	f.Branches = append(f.Branches, remote...)
	f.Default = defaultBranchOf(byName)
	if f.Default != "" {
		if ri, ok := byName[git.Ref("refs/heads/"+f.Default)]; ok {
			f.DefaultTip = string(ri.Oid)
		} else if ri, ok := byName[git.Ref("refs/remotes/origin/"+f.Default)]; ok {
			f.DefaultTip = string(ri.Oid)
		}
	}
	var local git.RefInfo
	switch {
	case ref == "" && head.Oid == "":
		f.Name, f.Empty = head.Branch, true
		return f, nil
	case ref == "" && head.Branch == "":
		f.Name, f.Tip, f.Detached = shortOid(string(head.Oid)), string(head.Oid), true
	case ref == "":
		f.Name, f.Tip = head.Branch, string(head.Oid)
		local = byName[git.Ref("refs/heads/"+head.Branch)]
	default:
		f.Name = ref
		if ri, ok := byName[git.Ref("refs/heads/"+ref)]; ok {
			f.Tip, local = string(ri.Oid), ri
		} else if ri, ok := byName[git.Ref("refs/remotes/"+ref)]; ok {
			f.Tip = string(ri.Oid)
		} else {
			f.Missing = true
			return f, nil
		}
	}
	f.IsDefault = f.Default != "" && (f.Name == f.Default || f.Name == "origin/"+f.Default)
	if local.Upstream != "" {
		if up, ok := byName[local.Upstream]; ok {
			f.Upstream = string(up.Oid)
		}
	}
	if f.Upstream != "" && f.Upstream != f.Tip {
		log, err := r.Log(ctx, git.LogQuery{Include: []git.Oid{git.Oid(f.Tip)}, Exclude: []git.Oid{git.Oid(f.Upstream)}, Limit: UnpushedMost})
		if err != nil {
			return LogFacts{}, err
		}
		f.Unpushed = make(map[string]bool, len(log))
		for _, c := range log {
			f.Unpushed[string(c.Oid)] = true
		}
	}
	f.Shallow, err = r.Shallow(ctx)
	if err != nil {
		return LogFacts{}, err
	}
	return f, nil
}

func defaultBranchOf(refs map[git.Ref]git.RefInfo) string {
	if ri, ok := refs["refs/remotes/origin/HEAD"]; ok && ri.Symref != "" {
		return strings.TrimPrefix(string(ri.Symref), "refs/remotes/origin/")
	}
	for _, name := range []string{"main", "master"} {
		if _, ok := refs[git.Ref("refs/heads/"+name)]; ok {
			return name
		}
		if _, ok := refs[git.Ref("refs/remotes/origin/"+name)]; ok {
			return name
		}
	}
	return ""
}

func ReadLogPage(ctx context.Context, r git.History, include, exclude string, page int) ([]Commit, error) {
	q := git.LogQuery{Include: []git.Oid{git.Oid(include)}, Limit: HistoryPage, Skip: page * HistoryPage}
	if exclude != "" {
		q.Exclude = []git.Oid{git.Oid(exclude)}
	}
	return readLog(ctx, r, q)
}

func ReadWholeLog(ctx context.Context, r git.History, tip string) ([]Commit, error) {
	return readLog(ctx, r, git.LogQuery{Include: []git.Oid{git.Oid(tip)}})
}

func readLog(ctx context.Context, r git.History, q git.LogQuery) ([]Commit, error) {
	log, err := r.Log(ctx, q)
	if err != nil {
		return nil, err
	}
	out := make([]Commit, len(log))
	for i, c := range log {
		out[i] = Commit{OID: string(c.Oid), Short: c.Short, Author: c.Author.Name, When: c.Committer.When, Subject: c.Subject, Merge: len(c.Parents) > 1}
	}
	return out, nil
}

func CountLog(ctx context.Context, r git.History, include, exclude string) (int, error) {
	q := git.LogQuery{Include: []git.Oid{git.Oid(include)}}
	if exclude != "" {
		q.Exclude = []git.Oid{git.Oid(exclude)}
	}
	return r.Count(ctx, q)
}

func FilterLog(log []Commit, query string) []Commit {
	q := strings.ToLower(strings.TrimSpace(query))
	if q == "" {
		return log
	}
	var out []Commit
	for _, c := range log {
		if strings.HasPrefix(c.OID, q) || strings.Contains(strings.ToLower(c.Subject), q) || strings.Contains(strings.ToLower(c.Author), q) {
			out = append(out, c)
		}
	}
	return out
}
