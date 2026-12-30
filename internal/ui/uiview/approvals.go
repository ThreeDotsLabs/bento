package uiview

import (
	"fmt"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/ui/asksheet"

	"gioui.org/layout"
	"gioui.org/widget"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/menus"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

const ConciergeCardWide = 720

type ApprovalRow struct {
	Tick                    widget.Clickable
	Line                    widget.Clickable
	PlanOpen                bool
	Chevron                 widget.Clickable
	Editing, Described      bool
	View                    RowView
	Label                   string
	Also                    []core.ID
	Look                    asksheet.Row
	Files, Description      widget.Clickable
	Open                    bool
	Editors                 map[string]*widget.Editor
	Sent                    map[string]string
	Seen                    map[string]string
	Mode                    [2]widget.Clickable
	Resolve                 widget.Bool
	Option                  widget.Bool
	Event                   [3]widget.Clickable
	Suggest, Drop           widget.Clickable
	Compare                 map[string]*widget.Clickable
	Use                     map[string]*widget.Clickable
	Showing                 map[string]bool
	previews                map[string]*WritePreview
	Retry                   widget.Clickable
	Bools                   map[string]*widget.Bool
	Settings                widget.Clickable
	secIDs                  map[[2]string]string
	secFor                  string
	Picks                   []widget.Clickable
	SignIn, HowGitHub       widget.Clickable
	Facts                   FactsFold
	Message                 FirstMessageState
	Output                  widget.Clickable
	OutputOpen              *bool
	Out                     OutputState
	trust                   widget.Clickable
	Engine, Again           widget.Clickable
	Setting                 SettingRowWidgets
	Team                    teamCommitWidgets
	OpenTick, OpenIt        widget.Clickable
	RestartCaller           widget.Clickable
	OpenAgent               widget.Clickable
	OpenMade, OpenMadeWeb   widget.Clickable
	Texts                   map[string]*widget.Clickable
	EditKey                 string
	EditFocused             bool
	Verdict                 menus.Menu
	Pick, Guard, ModeMenu   menus.Menu
	EditAsked               bool
	OpenOn                  widget.Bool
	Parts                   []layout.Widget
	Kids                    []layout.FlexChild
	IDs                     map[string]string
	MessagePart, BelowParts layout.Widget
}

func (r *ApprovalRow) ID(id, suffix string) string {
	if r.IDs == nil {
		r.IDs = map[string]string{}
	}
	l, ok := r.IDs[suffix]
	if !ok || !strings.HasPrefix(l, id) || len(l) != len(id)+len(suffix) {
		l = id + suffix
		r.IDs[suffix] = l
	}
	return l
}

type ParamField struct {
	Key, Label   string
	Multi, Words bool
}

func paramFields(k core.ApprovalKind) []ParamField {
	switch k {
	case core.KindCreateWorktree:
		return []ParamField{{Key: "branch", Label: "Branch", Multi: false}, {Key: "base", Label: "Base", Multi: false}, {Key: "prompt", Label: "Prompt", Multi: true}, {Key: core.ParamRead, Label: "Reads", Multi: false}}
	case core.KindAddRemote:
		return []ParamField{{Key: "name", Label: "Name", Multi: false}}
	case core.KindSendPrompt:
		return []ParamField{{Key: "text", Label: "Prompt", Multi: true}}
	case core.KindSetSetting, core.KindChangeSetting:
		return []ParamField{{Key: "value", Label: "Value", Multi: false}}
	case core.KindNewBranch:
		return []ParamField{{Key: core.ParamNewBranch, Label: "Name", Multi: false}}
	case core.KindMoveChanges:
		return []ParamField{{Key: "branch", Label: "Branch", Multi: false}}
	case core.KindRename:
		return []ParamField{{Key: "name", Label: "Name", Multi: false, Words: true}}
	case core.KindRequestReview:
		return []ParamField{{Key: core.ParamReviewers, Label: "Reviewers", Multi: false}}
	case core.KindRewriteCommits:
		return []ParamField{{Key: core.GitParamMessage, Label: "Message", Multi: true}}
	case core.KindUpdatePR:
		return []ParamField{{Key: core.GitParamTitle, Label: "Title", Words: true}, {Key: core.GitParamBody, Label: "Description", Multi: true}}
	}
	return nil
}

func RowFields(it core.ApprovalItem) []ParamField { return paramFields(it.Kind) }

func ReviewWhere(u *kit.Kit, it core.ApprovalItem, i int) layout.Widget {
	at := it.Param(core.ReviewCommentKey(i, "line"))
	if s := it.Param(core.ReviewCommentKey(i, "start_line")); s != "" {
		at = s + "-" + at
	}
	where := it.Param(core.ReviewCommentKey(i, "path")) + ":" + at
	side := ""
	if it.Param(core.ReviewCommentKey(i, "side")) == "LEFT" {
		side = " (old)"
	}
	return kit.OneLine(u.Label(theme.FontMono, theme.TextSizeSmall, theme.TextDim, where), u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, side))
}

func Changes(n int) string {
	if n == 1 {
		return "1 change"
	}
	return fmt.Sprintf("%d changes", n)
}

func SendLabelOf(n int, callee string) string {
	if n == 0 {
		return "Send to " + callee
	}
	if n == 1 {
		return "Send 1 Note to " + callee
	}
	return fmt.Sprintf("Send %d Notes to %s", n, callee)
}

func FirstUndone(card core.ApprovalCard) (core.ApprovalItem, bool) {
	for _, it := range card.Items {
		if !it.Listed() {
			continue
		}
		switch it.Result {
		case core.ResultFailed, core.ResultNotRun, core.ResultInterrupted, core.ResultCancelled:
			return it, true
		}
	}
	return core.ApprovalItem{}, false
}

func FirstLineOf(s string) string {
	line, _, _ := strings.Cut(strings.TrimSpace(s), "\n")
	return line
}

func ShipToWord(card core.ApprovalCard) string {
	if card.CommitsOnly() {
		return "to commit"
	}
	return "to ship"
}
