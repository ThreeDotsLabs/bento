package uiview

import (
	"image/color"
	"strconv"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/forge"
)

type GitHubPageSource interface {
	GitHubPage(ref string, pull bool) (forge.Page, bool)
	ReadGitHubPage(ref string, pull bool)
}

type PickerSpec struct {
	Field      core.IssueActionKind
	Repo       string
	Number     int
	Has        []string
	SpaceID    core.ID
	WorktreeID core.ID
	Link       string
}

func HexColour(s string) color.NRGBA {
	v, err := strconv.ParseUint(strings.TrimPrefix(s, "#"), 16, 32)
	if err != nil || len(strings.TrimPrefix(s, "#")) != 6 {
		return color.NRGBA{R: 0x88, G: 0x88, B: 0x88, A: 0xff}
	}
	return color.NRGBA{R: uint8(v >> 16), G: uint8(v >> 8), B: uint8(v), A: 0xff}
}
