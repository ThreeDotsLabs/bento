package remenv

import (
	"errors"
	"io/fs"
	"path"
	"strings"
)

var ErrOutside = errors.New("outside the folders bento's server may reach")

const OutsideReason = "OUTSIDE_ROOTS"

const FencedReason = "FENCED"

const outsideWords = " is in none of the folders bento's server may reach"

type OutsideError struct{ Path string }

func (e *OutsideError) Error() string { return e.Path + outsideWords }

func (e *OutsideError) Is(target error) bool {
	return target == ErrOutside || target == fs.ErrPermission
}

func OutsideOf(message string) (*OutsideError, bool) {
	p, found := strings.CutSuffix(message, outsideWords)
	if !found || !path.IsAbs(p) {
		return nil, false
	}
	return &OutsideError{Path: p}, true
}

func RootOf(roots []string, p string) string {
	for _, r := range roots {
		if p == r || strings.HasPrefix(p, r+"/") {
			return r
		}
	}
	return ""
}
