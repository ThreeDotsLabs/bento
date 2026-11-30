package analytics

import (
	"hash/maphash"
	"path/filepath"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/analytics/reportpb"
)

func languageOf(path string) reportpb.Language {
	base := filepath.Base(path)
	if l, ok := languageByFilename[base]; ok {
		return l
	}
	if l, ok := languageByExtension[strings.ToLower(filepath.Ext(base))]; ok {
		return l
	}
	return reportpb.Language_LANGUAGE_OTHER
}

type Where int

const (
	InEditor Where = iota + 1
	InDiffTab
	InShipCard
)

var pathSeed = maphash.MakeSeed()

func pathKey(path string) uint64 { return maphash.String(pathSeed, path) }

func (r *Recorder) Edited(path string, where Where) {
	if r == nil {
		return
	}
	lang := languageOf(path)
	r.withCounts(func(c *counts) {
		if !r.firstTime(listEdited, path) {
			return
		}
		c.languages[listEdited][lang]++
		f := c.by[You-1].Editor.FilesEdited
		switch where {
		case InEditor:
			f.In.Editor++
		case InDiffTab:
			f.In.DiffTab++
		case InShipCard:
			f.In.ShipCard++
		}
		switch {
		case lang == reportpb.Language_LANGUAGE_MARKDOWN:
			f.Kind.Markdown++
		case programming[lang]:
			f.Kind.Code++
		default:
			f.Kind.Other++
		}
	})
}

func (r *Recorder) Committed(paths []string) {
	r.countFiles(listCommitted, paths)
}

func (r *Recorder) Reviewed(path string) {
	r.countFiles(listReviewed, []string{path})
}

func (r *Recorder) countFiles(list int, paths []string) {
	if r == nil {
		return
	}
	r.withCounts(func(c *counts) {
		for _, p := range paths {
			if r.firstTime(list, p) {
				c.languages[list][languageOf(p)]++
			}
		}
	})
}

func (r *Recorder) firstTime(list int, path string) bool {
	if r.seen[list] == nil {
		r.seen[list] = map[uint64]bool{}
	}
	key := pathKey(path)
	if r.seen[list][key] {
		return false
	}
	r.seen[list][key] = true
	return true
}
