package uiview

import "github.com/ThreeDotsLabs/bento/internal/core"

func ShipDone(it core.ApprovalItem) string {
	if it.Note != "" {
		return it.Note
	}
	switch {
	case it.Out["new_branch"] != "":
		return "Made " + it.Out["new_branch"]
	case it.Out["commit"] != "":
		return "Committed " + Short7(it.Out["commit"])
	case it.Out["pushed"] != "":
		return "Pushed " + Short7(it.Out["pushed"])
	case it.Out["pr"] != "":
		return "Opened #" + it.Out["pr"]
	case it.Out["url"] != "":
		return it.Out["url"]
	case it.Kind == core.KindMergeOn && core.MergeWhen(it.Param("when")) == core.MergeReady:
		return "Auto-merge enabled"
	case it.Kind == core.KindMergeOn && core.MergeWhen(it.Param("when")) == core.MergeNow:
		return "Merged"
	}
	return "Done"
}

func Short7(oid string) string {
	if len(oid) > 7 {
		return oid[:7]
	}
	return oid
}
