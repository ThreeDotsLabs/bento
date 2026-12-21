package changelog

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/semver"
)

const FeedFile = "changelog.json"

const FeedURL = "https://bento.threedots.tech/dl/latest/" + FeedFile

func PictureURL(version string, s Shot, theme string) string {
	return "https://bento.threedots.tech/dl/v" + version + "/" + s.File(theme)
}

type Feed struct {
	Releases []Release `json:"releases"`
	Before   string    `json:"before,omitempty"`
}

func (f *Feed) Sort() {
	sort.SliceStable(f.Releases, func(i, j int) bool {
		return compare(f.Releases[i].Version, f.Releases[j].Version) > 0
	})
}

func (f Feed) Encode() ([]byte, error) {
	f.Sort()
	b, err := json.MarshalIndent(f, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(b, '\n'), nil
}

func Decode(b []byte) (Feed, error) {
	var f Feed
	if err := json.Unmarshal(b, &f); err != nil {
		return Feed{}, fmt.Errorf("reading the changelog: %w", err)
	}
	for _, r := range f.Releases {
		if _, err := semver.Parse(r.Version); err != nil {
			return Feed{}, fmt.Errorf("reading the changelog: %w", err)
		}
	}
	f.Sort()
	return f, nil
}

func compare(a, b string) int {
	va, errA := semver.Parse(a)
	vb, errB := semver.Parse(b)
	switch {
	case errA != nil && errB != nil:
		return 0
	case errA != nil:
		return -1
	case errB != nil:
		return 1
	}
	return va.Compare(vb)
}

func Compare(a, b string) int { return compare(a, b) }

func DocsURL(version string) string {
	const page = "https://bento.threedots.tech/docs/changelog/"
	if version == "" {
		return page
	}
	return page + "#" + Anchor(version)
}

func Anchor(version string) string { return "v" + strings.ReplaceAll(version, ".", "-") }
