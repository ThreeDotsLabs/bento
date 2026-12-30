package core

import (
	"slices"
	"strconv"
	"strings"
)

var approvalKinds = []ApprovalKind{
	KindUseSpace, KindAddRemote, KindCreateWorktree,
	KindReply, KindComment, KindReview, KindMergePR, KindRequestReview,
	KindSendPrompt, KindRestartAgent, KindMoveAccount, KindMoveAgent, KindSetBudget, KindKillAgent, KindCloseTab, KindRename, KindFormatFile,
	KindRemoveWorktree, KindMoveChanges,
	KindRollback, KindTrackFiles, KindUpdateWorktree, KindRewriteCommits, KindUpdatePR, KindRunCI,
	KindUpdateIssue, KindOpenIssue, KindShareFeedback, KindStarBento,
	KindOpenTab, KindInterrupt, KindCloseSpace, KindMark, KindRunOnMac, KindRestore, KindAddRemEnv, KindRemoveRemEnv, KindUpdateRemEnv, KindSetRemEnvFolder, KindRemoveRemEnvServer,
	KindSpaceFile, KindReviewRule, KindSetSetting, KindChangeSetting, KindPermission, KindTool, KindTakeBack, KindFolderRead,
	KindNewBranch, KindCommit, KindPull, KindPush, KindOpenPR, KindShipReply, KindMergeOn,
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
		KindSendPrompt:     promptLeaving,
		KindCreateWorktree: func(ApprovalItem) []string { return []string{"prompt"} },
		KindMergePR:        mergeLeaving,
		KindMergeOn:        mergeLeaving,
		KindSpaceFile:      func(ApprovalItem) []string { return []string{"content"} },
		KindAddRemote:      func(ApprovalItem) []string { return []string{AddRemoteParamURL} },
		KindOpenPR:         func(ApprovalItem) []string { return []string{"title", "body"} },
		KindUpdateIssue:    issueLeaving,
		KindOpenIssue:      issueLeaving,
		KindShareFeedback:  func(ApprovalItem) []string { return []string{FeedbackParamTitle, FeedbackParamText} },
		KindRewriteCommits: gitMessageLeaving,
		KindOpenTab:        func(ApprovalItem) []string { return []string{TabParamCommand} },
		KindRunOnMac:       func(ApprovalItem) []string { return []string{RunParamCommand} },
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
		KindStarBento:          "a star sends no text: ThreeDotsLabs/bento is starred from the account the row names",
		KindUseSpace:           "a clone's folder and the space's name stay on this Mac; the repository's address is git's to read",
		KindRestartAgent:       "a restart types nothing into the agent",
		KindMoveAccount:        "only who pays changes: nothing is typed or sent",
		KindMoveAgent:          "the agent's conversation, commits and files go to the place the row names over the user's ssh; nothing is typed into it there: bento tells it where it is when it starts",
		KindSetBudget:          "a budget or a rule stays in bento on this Mac: nothing is typed or sent",
		KindKillAgent:          "nothing is typed or sent: the agent stops",
		KindCloseTab:           "nothing is typed or sent: the tab closes",
		KindRename:             "a name stays in bento",
		KindFormatFile:         "a worktree's file is formatted on disk by its language server, as Reformat File does",
		KindRemoveWorktree:     "nothing is sent: the checkout leaves the disk",
		KindMoveChanges:        "the files move between two checkouts on this Mac",
		KindReviewRule:         "a review rule ranks files in bento only",
		KindSetSetting:         "a setting stays in bento",
		KindChangeSetting:      "a setting stays on this Mac: bento's own, or a line of the space's file, which a commit step takes further",
		KindPermission:         "the rule is written to the space's own file on this Mac, in the words the row says",
		KindTool:               "the tool and its hashes are written to the space's file on this Mac; its files are downloaded at a start from the addresses the row shows, and nothing of the card is sent",
		KindTakeBack:           "nothing is sent: a grant is taken back in bento, from its holder's next call",
		KindFolderRead:         "nothing is sent: the Concierge may read a folder on this Mac, as the card says",
		KindNewBranch:          "a branch is made in the worktree's repository: its push is a step of its own",
		KindCommit:             "the commit's message is the worktree's draft (Changes.Message), drawn by the Commit form of the Changes step",
		KindPush:               "a push sends commits, which the commit step and the Changes tree show, and no text of its own",
		KindPull:               "a pull rebases onto commits already on the remote, which its step lists, and writes no text of its own",
		KindRequestReview:      "a review request names its reviewers and sends no text",
		KindRollback:           "nothing is sent: changes go back to HEAD on this Mac, new files to the Trash",
		KindTrackFiles:         "the files the row names go into git's index or an ignore file on this Mac, as it lists them",
		KindUpdateWorktree:     "an update moves the branch on this Mac; a fetch reads the remote and sends nothing",
		KindUpdatePR:           "a pull request's state changes on the code host as the user; no text is posted",
		KindRunCI:              "a re-run or a cancel sends no text; a workflow run sends its inputs, each shown on the row as the code host gets it",
		KindInterrupt:          "nothing is typed: the agent gets Esc, as from the user's keyboard",
		KindCloseSpace:         "nothing is sent: the space leaves bento, its files stay on disk",
		KindMark:               "a mark stays in bento: what the user has read, muted or dealt with",
		KindRestore:            "nothing is sent: what an Undo would bring back comes back on this Mac",
		KindAddRemEnv:          "bento connects over the user's ssh and only looks: nothing is installed or sent there",
		KindRemoveRemEnv:       "nothing is sent: the remote environment leaves bento, what bento put there stays, the sign-ins of Claude plans included",
		KindUpdateRemEnv:       "bento's server this Mac carries goes to the remote environment over the user's ssh, checked there by its SHA-256; nothing else is sent",
		KindSetRemEnvFolder:    "the folder's name goes to the remote environment over the user's ssh: bento looks at it and tries a sandbox in it; nothing there is moved or removed",
		KindRemoveRemEnvServer: "nothing of the user's is sent: the conversations there come to this Mac first, then bento's server and what it put there leave the remote environment over the user's ssh",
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
