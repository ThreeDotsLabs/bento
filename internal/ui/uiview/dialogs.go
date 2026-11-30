package uiview

import (
	"path/filepath"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/core"
)

type DialogKind int

const (
	DialogNone DialogKind = iota
	DialogNewSpace
	DialogSpaceSettings
	DialogConfirm
	DialogSettings
	DialogCreatePR
	DialogGitHubLogin
	DialogMark
	DialogSandboxPlan
	DialogSandboxMove
	DialogPush
	DialogMoveChanges
	DialogMCPCalls
	DialogAddRemote
	DialogRunWorkflow
	DialogNewIssue
	DialogPicker
)

type ConfirmSpec struct {
	Title         string
	Message       string
	Action        string
	Cmd           core.Command
	After         core.Command
	Branch        bool
	BranchName    string
	Also          []core.Command
	Do            func()
	List          []ConfirmRow
	Rows          []ConfirmRow
	Count         func(n int) string
	None          string
	Widens        bool
	Native        bool
	Safe          bool
	Plain         bool
	Other         string
	OtherLine     string
	OtherDo       func()
	OtherApart    bool
	Wide          bool
	Quote, Quoted string
	AfterClose    func()
}

func (c ConfirmSpec) Warns() bool { return !c.Safe && !c.Plain && !c.Widens }

func ExpandHomeUI(home, p string) string {
	if home != "" && (p == "~" || strings.HasPrefix(p, "~/")) {
		return filepath.Join(home, strings.TrimPrefix(p, "~"))
	}
	return p
}
