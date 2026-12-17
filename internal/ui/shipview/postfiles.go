package shipview

import (
	"fmt"
	"path"
	"slices"
	"strconv"
	"strings"

	"gioui.org/layout"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/forge"
	"github.com/ThreeDotsLabs/bento/internal/ui/codeview"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

type postRowFiles struct {
	card     core.ApprovalCard
	it       core.ApprovalItem
	textKey  string
	filesKey string
	wt       core.ID
	editable bool
}

func filesKeyOf(textKey string) string {
	if rest, ok := strings.CutPrefix(textKey, "comment."); ok {
		if n, field, ok := strings.Cut(rest, "."); ok && field == "body" {
			if i, err := strconv.Atoi(n); err == nil {
				return core.ReviewCommentKey(i, core.ParamAttachments)
			}
		}
	}
	return core.ParamAttachments
}

func postRowFilesOf(card core.ApprovalCard, it core.ApprovalItem, textKey string, editable bool) (postRowFiles, bool) {
	rf := postRowFiles{card: card, it: it, textKey: textKey, filesKey: filesKeyOf(textKey), editable: editable}
	if len(core.SplitAttachments(it.Param(rf.filesKey))) == 0 {
		return rf, false
	}
	rf.wt = core.ID(it.Param(core.ParamAttachmentsIn))
	if rf.wt == "" && it.Step != nil {
		rf.wt = it.Step.Worktree
	}
	return rf, rf.wt != ""
}

func (u *ShipView) withRowFiles(id string, rf postRowFiles, ok bool) func() {
	if !ok {
		return func() {}
	}
	return u.WithPostFiles(id+":preview", codeview.PostFiles{
		Paths: core.SplitAttachments(rf.it.Param(rf.filesKey)),
		Draw: func(gtx layout.Context, p string) layout.Dimensions {
			return u.postFile(gtx, rf, p)
		},
	})
}

func (u *ShipView) WithRowFiles(id string, card core.ApprovalCard, it core.ApprovalItem, textKey string, editable bool) func() {
	rf, ok := postRowFilesOf(card, it, textKey, editable)
	return u.withRowFiles(id, rf, ok)
}

func (u *ShipView) postFile(gtx layout.Context, rf postRowFiles, p string) layout.Dimensions {
	dims, remove := u.PostFile(gtx, codeview.PostFileView{ID: postFileID(rf, p), WT: rf.wt, Path: p, Name: path.Base(p), Removable: rf.editable})
	if remove {
		u.leaveFileOut(rf, p)
	}
	return dims
}

func (u *ShipView) filesTookClick(gtx layout.Context, rf postRowFiles) bool {
	took := false
	for _, p := range core.SplitAttachments(rf.it.Param(rf.filesKey)) {
		took = u.PostFileTook(gtx, postFileID(rf, p)) || took
	}
	return took
}

func postFileID(rf postRowFiles, p string) string {
	return "post-file:" + string(rf.it.ID) + ":" + rf.filesKey + ":" + p
}

func (u *ShipView) leaveFileOut(rf postRowFiles, p string) {
	files := slices.DeleteFunc(core.SplitAttachments(rf.it.Param(rf.filesKey)), func(f string) bool { return f == p })
	u.Sink().Push(core.EditApprovalItem{CardID: rf.card.ID, ItemID: rf.it.ID, Key: rf.filesKey, Value: core.JoinAttachments(files)})
	if text := rf.it.Param(rf.textKey); text != "" {
		if left := forge.UnplaceAttachment(text, p); left != text && slices.Contains(rf.it.Editable, rf.textKey) {
			u.Sink().Push(core.EditApprovalItem{CardID: rf.card.ID, ItemID: rf.it.ID, Key: rf.textKey, Value: left})
		}
	}
}

func (u *ShipView) filesLine(gtx layout.Context, id string, rf postRowFiles, repo string) layout.Dimensions {
	n := len(core.SplitAttachments(rf.it.Param(rf.filesKey)))
	who := "everyone who can read the repository there sees them"
	if repo != "" {
		who = "everyone who can read " + repo + " there sees them"
	}
	when := "when you approve"
	if !rf.card.Open() {
		when = "with it"
	}
	words := fmt.Sprintf("%s %s to %s %s: %s", countWord(n, "file", "files"), goWord(n), u.hostOfItem(rf.it).Words.Site, when, who)
	return layout.Inset{Top: theme.PadSmall}.Layout(gtx, u.Area(id+":files-line", u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, words).Layout))
}

func goWord(n int) string {
	if n == 1 {
		return "goes"
	}
	return "go"
}

func countWord(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return strconv.Itoa(n) + " " + many
}
