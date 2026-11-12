package core

import (
	"slices"
	"strconv"
	"strings"
)

var approvalKinds = []ApprovalKind{
	KindUseSpace, KindAddRemote, KindCreateWorktree,
	KindReply, KindComment, KindReview, KindMergePR, KindRequestReview,
	KindSendPrompt, KindRestartAgent, KindMoveAccount, KindKillAgent, KindCloseTab, KindRename,
	KindRemoveWorktree, KindMoveChanges,
	KindSpaceFile, KindReviewRule, KindSetSetting, KindChangeSetting, KindPermission, KindTool, KindTakeBack,
	KindCommit, KindPull, KindPush, KindOpenPR, KindShipReply, KindMergeOn,
	KindMCPCall,
}

func ApprovalKinds() []ApprovalKind { return slices.Clone(approvalKinds) }

type LeavingText struct {
	Key, Text string
}

var (
	leaving = map[ApprovalKind]func(ApprovalItem) []string{
		KindReply:          func(ApprovalItem) []string { return []string{"body"} },
		KindComment:        func(ApprovalItem) []string { return []string{"body"} },
		KindReview:         reviewLeaving,
		KindSendPrompt:     func(ApprovalItem) []string { return []string{"text"} },
		KindCreateWorktree: func(ApprovalItem) []string { return []string{"prompt"} },
		KindMergePR:        mergeLeaving,
		KindMergeOn:        mergeLeaving,
		KindSpaceFile:      func(ApprovalItem) []string { return []string{"content"} },
		KindAddRemote:      func(ApprovalItem) []string { return []string{AddRemoteParamURL} },
		KindOpenPR:         func(ApprovalItem) []string { return []string{"title", "body"} },
		KindShipReply: func(it ApprovalItem) []string {
			n, _ := strconv.Atoi(it.Param("count"))
			out := make([]string, 0, n)
			for i := range n {
				out = append(out, ShipReplyKey(i, "body"))
			}
			return out
		},
		KindMCPCall: func(it ApprovalItem) []string {
			var out []string
			for k := range it.Params {
				if strings.HasPrefix(k, "arg.") {
					out = append(out, k)
				}
			}
			slices.Sort(out)
			return out
		},
	}
	stays = map[ApprovalKind]string{
		KindUseSpace:       "a clone's folder and the space's name stay on this Mac; the repository's address is git's to read",
		KindRestartAgent:   "a restart types nothing into the agent",
		KindMoveAccount:    "only who pays changes: nothing is typed or sent",
		KindKillAgent:      "nothing is typed or sent: the agent stops",
		KindCloseTab:       "nothing is typed or sent: the tab closes",
		KindRename:         "a name stays in bento",
		KindRemoveWorktree: "nothing is sent: the checkout leaves the disk",
		KindMoveChanges:    "the files move between two checkouts on this Mac",
		KindReviewRule:     "a review rule ranks files in bento only",
		KindSetSetting:     "a setting stays in bento",
		KindChangeSetting:  "a setting stays on this Mac: bento's own, or a line of the space's file, which a commit step takes further",
		KindPermission:     "the rule is written to the space's own file on this Mac, in the words the row says",
		KindTool:           "the tool and its hashes are written to the space's file on this Mac; its files are downloaded at a start from the addresses the row shows, and nothing of the card is sent",
		KindTakeBack:       "nothing is sent: a grant is taken back in bento, from its holder's next call",
		KindCommit:         "the commit's message is the worktree's draft (Changes.Message), drawn by the Commit form of the Changes step",
		KindPush:           "a push sends commits, which the commit step and the Changes tree show, and no text of its own",
		KindPull:           "a pull rebases onto commits already on the remote, which its step lists, and writes no text of its own",
		KindRequestReview:  "a review request names its reviewers and sends no text",
	}
)

func mergeLeaving(it ApprovalItem) []string {
	if !it.MergeTextEdited() {
		return nil
	}
	return []string{"title", "body"}
}

func reviewLeaving(it ApprovalItem) []string {
	n, _ := strconv.Atoi(it.Param(ReviewParamComments))
	out := []string{"body"}
	for i := range n {
		out = append(out, ReviewCommentKey(i, "body"))
	}
	return out
}

func TextThatLeaves(it ApprovalItem) []LeavingText {
	f, ok := leaving[it.Kind]
	if !ok {
		return nil
	}
	var out []LeavingText
	for _, k := range f(it) {
		if v := it.Param(k); strings.TrimSpace(v) != "" {
			out = append(out, LeavingText{Key: k, Text: v})
		}
	}
	return out
}

func LeavesNothing(k ApprovalKind) (string, bool) {
	why, ok := stays[k]
	return why, ok
}

func SaysWhatLeaves(k ApprovalKind) bool {
	_, texts := leaving[k]
	_, none := stays[k]
	return texts != none
}

const AddRemoteParamURL = "url"

const AddRemoteParamHave = "remotes"

const (
	SettingParamWhat = "what"
	SettingParamOld  = "old"
)

const SpaceFileParamOld = "old_content"
