package spacesettings

import (
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/files"
	"github.com/ThreeDotsLabs/bento/internal/spaceconfig"
)

func WriteReview(fsys files.FS, dir string, e core.EditSpaceReview) error {
	layer := spaceconfig.LayerLocal
	if e.Project {
		layer = spaceconfig.LayerShared
	}
	switch e.Op {
	case core.ReviewAddPattern:
		if e.Command != "" {
			return spaceconfig.AddGeneratedPattern(fsys, dir, layer, e.Glob, e.Command)
		}
		return spaceconfig.AddReviewPattern(fsys, dir, layer, e.Glob, e.Is)
	case core.ReviewRemovePattern:
		return spaceconfig.RemoveReviewPattern(fsys, dir, layer, e.Glob)
	case core.ReviewDisablePattern:
		return spaceconfig.SetReviewDisabled(fsys, dir, layer, e.Glob, true)
	case core.ReviewEnablePattern:
		if err := spaceconfig.SetReviewDisabled(fsys, dir, spaceconfig.LayerLocal, e.Glob, false); err != nil {
			return err
		}
		return spaceconfig.SetReviewDisabled(fsys, dir, spaceconfig.LayerShared, e.Glob, false)
	case core.ReviewSetRule:
		return spaceconfig.SetReviewRule(fsys, dir, layer, e.Rule, e.Effect, e.Points)
	}
	return nil
}
