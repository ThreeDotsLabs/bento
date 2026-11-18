package shipview

import (
	"gioui.org/widget"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/sandbox"
	"github.com/ThreeDotsLabs/bento/internal/ui/asksheet"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

type StartSheetState struct {
	Tag                             struct{}
	Focused                         bool
	Start, Cancel, Concierge, Close widget.Clickable
	SignIn, HowGitHub               widget.Clickable
	OpenIt, StartAnother            widget.Clickable
	Others                          widget.Clickable
	Its, Plain                      widget.Clickable
	ChooseFolder, UseFolder         widget.Clickable
	Mode                            [2]widget.Clickable
	Files                           []widget.Clickable
	Folder                          widget.Editor
	Another, Many                   bool
	Choosing                        bool
	List                            widget.List
	Facts                           uiview.FactsFold
	Needs                           *uiview.PrSend
	NeedsSent                       string
	Rows                            []asksheet.Row
	Col                             asksheet.Column
	Sheet                           asksheet.Sheet
	Dots                            []asksheet.Item
}

func StartRef(row core.ApprovalItem) string {
	if ref, ok := core.IssueRefOf(row.Param(core.ParamLink)); ok {
		return ref
	}
	if n := row.Param("pull_request"); n != "" {
		return row.Param("repo") + "#" + n
	}
	return row.Param("issue")
}

func RunsInWords(sb core.Sandbox, skips bool) (words string, amber bool) {
	if !sb.On() {
		if skips {
			return "No sandbox · skips permissions: runs as you", true
		}
		return "No sandbox: runs as you", true
	}
	if l := sandbox.Loosenings(sb, ""); len(l) > 0 {
		return sb.Type.Name() + " · " + l[0].Short, true
	}
	return sb.Type.Name() + " · Balanced", false
}
