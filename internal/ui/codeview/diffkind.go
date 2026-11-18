package codeview

import (
	"strconv"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/gitdiff"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

const (
	diffTooBigBytes = 2 << 20
	diffTooBigLine  = 20000
)

func diffKind(f gitdiff.File, d gitdiff.FileDiff) (why, words string) {
	if d.Binary {
		if sizes := sizesWords(d.OldSize, d.NewSize); sizes != "" {
			return "binary", "binary · " + sizes
		}
		return "binary", "binary, no text diff"
	}
	if f.OldMode == "160000" || f.NewMode == "160000" || isSubmoduleDiff(d) {
		old, new := submoduleCommits(d)
		switch {
		case old != "" && new != "":
			return "submodule", "submodule " + uiview.Short7(old) + " → " + uiview.Short7(new)
		case new != "":
			return "submodule", "submodule → " + uiview.Short7(new)
		}
		return "submodule", "submodule"
	}
	if old, new, ok := lfsSizes(d); ok {
		words := "Git LFS"
		if sizes := sizesWords(old, new); sizes != "" {
			words += " · " + sizes
		}
		return "lfs", words + " · its content is on the LFS server"
	}
	total, longest := 0, 0
	for _, h := range d.Hunks {
		for _, l := range h.Lines {
			total += len(l.Text)
			longest = max(longest, len(l.Text))
		}
	}
	switch {
	case longest > diffTooBigLine:
		return "toobig", "too big to show · " + uiview.ByteCount(int64(longest)) + " on one line"
	case total > diffTooBigBytes:
		return "toobig", "too big to show · " + uiview.ByteCount(int64(total)) + " of changes"
	}
	return "", ""
}

func sizesWords(old, new int64) string {
	switch {
	case old <= 0 && new <= 0 && (old == 0 || new == 0):
		return ""
	case old < 0 && new < 0:
		return ""
	case old < 0:
		return sizeWord(new) + ", new"
	case new < 0:
		return sizeWord(old) + ", deleted"
	}
	return sizeWord(old) + " → " + sizeWord(new)
}

func sizeWord(n int64) string {
	if n < 1024 {
		return uiview.Itoa(int(n)) + " bytes"
	}
	return uiview.ByteCount(n)
}

func isSubmoduleDiff(d gitdiff.FileDiff) bool {
	n := 0
	for _, h := range d.Hunks {
		for _, l := range h.Lines {
			if !strings.HasPrefix(l.Text, "Subproject commit ") {
				return false
			}
			n++
		}
	}
	return n > 0
}

func submoduleCommits(d gitdiff.FileDiff) (old, new string) {
	for _, h := range d.Hunks {
		for _, l := range h.Lines {
			sha, ok := strings.CutPrefix(l.Text, "Subproject commit ")
			if !ok {
				continue
			}
			sha = strings.TrimSuffix(sha, "-dirty")
			if l.Kind == gitdiff.Removed {
				old = sha
			} else if l.Kind == gitdiff.AddedLine {
				new = sha
			}
		}
	}
	return old, new
}

func lfsSizes(d gitdiff.FileDiff) (old, new int64, ok bool) {
	old, new = -1, -1
	for _, h := range d.Hunks {
		for _, l := range h.Lines {
			if strings.HasPrefix(l.Text, "version https://git-lfs.github.com/spec/") {
				ok = true
			}
			n, isSize := strings.CutPrefix(l.Text, "size ")
			if !isSize {
				continue
			}
			v, err := strconv.ParseInt(strings.TrimSpace(n), 10, 64)
			if err != nil {
				continue
			}
			switch l.Kind {
			case gitdiff.Removed:
				old = v
			case gitdiff.AddedLine:
				new = v
			case gitdiff.Context:
				old, new = v, v
			}
		}
	}
	return old, new, ok
}
