package gitlab

import (
	"context"
	"crypto/sha1"
	"encoding/hex"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/forge"
)

type fileDiff struct {
	OldPath     string `json:"old_path"`
	NewPath     string `json:"new_path"`
	Diff        string `json:"diff"`
	NewFile     bool   `json:"new_file"`
	RenamedFile bool   `json:"renamed_file"`
	DeletedFile bool   `json:"deleted_file"`
	TooLarge    bool   `json:"too_large"`
}

const diffPages = 30

func (c *Client) diffs(ctx context.Context, project string, iid int) ([]fileDiff, error) {
	var out []fileDiff
	for page := 1; page <= diffPages; page++ {
		var got []fileDiff
		if _, err := c.rest(ctx, http.MethodGet, fmt.Sprintf("%s/diffs?per_page=100&page=%d", mrPath(project, iid), page), nil, &got); err != nil {
			return nil, err
		}
		out = append(out, got...)
		if len(got) < 100 {
			break
		}
	}
	return out, nil
}

type diffView struct {
	refs  diffRefs
	files []fileDiff
}

func (c *Client) diffView(ctx context.Context, project string, iid int) (diffView, error) {
	m, err := c.mergeRequest(ctx, project, iid, false)
	if err != nil {
		return diffView{}, err
	}
	return c.diffViewOf(ctx, project, m)
}

func (c *Client) diffViewOf(ctx context.Context, project string, m mrREST) (diffView, error) {
	if m.DiffRefs == nil || m.DiffRefs.HeadSHA == "" {
		return diffView{}, &forge.Error{Host: "GitLab", Message: fmt.Sprintf("GitLab has no diff of !%d to comment on yet", m.IID)}
	}
	files, err := c.diffs(ctx, project, m.IID)
	if err != nil {
		return diffView{}, err
	}
	return diffView{refs: *m.DiffRefs, files: files}, nil
}

type linePos struct {
	old, new int
	kind     byte
}

func lineOf(diff, side string, line int) linePos {
	right := side != forge.SideLeft
	old, cur := 1, 1
	for _, l := range strings.Split(diff, "\n") {
		if strings.HasPrefix(l, "@@") {
			a, c, ok := hunkStarts(l)
			if !ok {
				continue
			}
			if right && line < c {
				return linePos{old: line - (cur - old), new: line, kind: ' '}
			}
			if !right && line < a {
				return linePos{old: line, new: line + (cur - old), kind: ' '}
			}
			old, cur = a, c
			continue
		}
		if l == "" || strings.HasPrefix(l, `\`) {
			continue
		}
		switch l[0] {
		case '+':
			if right && cur == line {
				return linePos{old: old, new: cur, kind: '+'}
			}
			cur++
		case '-':
			if !right && old == line {
				return linePos{old: old, new: cur, kind: '-'}
			}
			old++
		default:
			if (right && cur == line) || (!right && old == line) {
				return linePos{old: old, new: cur, kind: ' '}
			}
			old++
			cur++
		}
	}
	if right {
		return linePos{old: line - (cur - old), new: line, kind: ' '}
	}
	return linePos{old: line, new: line + (cur - old), kind: ' '}
}

func hunkStarts(head string) (old, cur int, ok bool) {
	f := strings.Fields(head)
	if len(f) < 3 || !strings.HasPrefix(f[1], "-") || !strings.HasPrefix(f[2], "+") {
		return 0, 0, false
	}
	a, _, _ := strings.Cut(f[1][1:], ",")
	c, _, _ := strings.Cut(f[2][1:], ",")
	o, err1 := strconv.Atoi(a)
	n, err2 := strconv.Atoi(c)
	if err1 != nil || err2 != nil {
		return 0, 0, false
	}
	return max(o, 1), max(n, 1), true
}

func lineCode(path string, p linePos) string {
	sum := sha1.Sum([]byte(path))
	return fmt.Sprintf("%s_%d_%d", hex.EncodeToString(sum[:]), p.old, p.new)
}

func (v diffView) position(path string, line, startLine int, side string) (*positionREST, error) {
	if side == "" {
		side = forge.SideRight
	}
	if side != forge.SideRight && side != forge.SideLeft {
		return nil, fmt.Errorf("a side is LEFT or RIGHT, not %q", side)
	}
	var f *fileDiff
	for i := range v.files {
		if v.files[i].NewPath == path || v.files[i].OldPath == path {
			f = &v.files[i]
			break
		}
	}
	if f == nil {
		return nil, fmt.Errorf("%s is not among the files the merge request changes", path)
	}
	at := lineOf(f.Diff, side, line)
	p := &positionREST{PositionType: "text", BaseSHA: v.refs.BaseSHA, StartSHA: v.refs.StartSHA, HeadSHA: v.refs.HeadSHA,
		OldPath: f.OldPath, NewPath: f.NewPath}
	p.OldLine, p.NewLine = sides(at)
	if startLine > 0 && startLine < line {
		from := lineOf(f.Diff, side, startLine)
		p.LineRange = &lineRange{Start: rangeEndOf(f.NewPath, from), End: rangeEndOf(f.NewPath, at)}
	}
	return p, nil
}

func sides(p linePos) (old, cur *int) {
	o, n := p.old, p.new
	switch p.kind {
	case '+':
		return nil, &n
	case '-':
		return &o, nil
	}
	return &o, &n
}

func rangeEndOf(path string, p linePos) rangeEnd {
	e := rangeEnd{LineCode: lineCode(path, p), Type: "old"}
	if p.kind == '+' {
		e.Type = "new"
	}
	e.OldLine, e.NewLine = sides(p)
	return e
}
