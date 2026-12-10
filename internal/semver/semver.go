package semver

import (
	"fmt"
	"strconv"
	"strings"
)

type Version struct {
	Major uint32 `json:"major"`
	Minor uint32 `json:"minor"`
	Patch uint32 `json:"patch"`
}

func Revision(rev uint64) Version {
	return Version{Minor: uint32(rev)}
}

func (v Version) IsZero() bool { return v == Version{} }

func (v Version) Less(w Version) bool {
	if v.Major != w.Major {
		return v.Major < w.Major
	}
	if v.Minor != w.Minor {
		return v.Minor < w.Minor
	}
	return v.Patch < w.Patch
}

func (v Version) MajorBelow(w Version) bool {
	return max(v.Major, 1) < w.Major
}

func (v Version) Compare(w Version) int {
	switch {
	case v.Less(w):
		return -1
	case w.Less(v):
		return 1
	}
	return 0
}

func (v Version) String() string {
	return fmt.Sprintf("%d.%d.%d", v.Major, v.Minor, v.Patch)
}

func (v Version) Words() string {
	if v.Major == 0 && v.Patch == 0 && v.Minor > 0 {
		return fmt.Sprintf("revision %d", v.Minor)
	}
	return v.String()
}

func Parse(s string) (Version, error) {
	parts := strings.Split(strings.TrimPrefix(s, "v"), ".")
	if len(parts) != 3 {
		return Version{}, fmt.Errorf("version %q isn't major.minor.patch", s)
	}
	var n [3]uint32
	for i, p := range parts {
		u, err := strconv.ParseUint(p, 10, 32)
		if err != nil {
			return Version{}, fmt.Errorf("version %q: %q isn't a number", s, p)
		}
		n[i] = uint32(u)
	}
	return Version{Major: n[0], Minor: n[1], Patch: n[2]}, nil
}
