package uiview

import (
	"path/filepath"
	"slices"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/ui/asksheet"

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
	DialogSandboxCompare
)

type ConfirmSpec struct {
	Title            string
	Message          string
	Action           string
	Cmd              core.Command
	After            core.Command
	Closes           core.Command
	Branch           bool
	BranchName       string
	BranchUnder      string
	Also             []core.Command
	Do               func()
	List             []ConfirmRow
	Rows             []ConfirmRow
	Cols             []asksheet.Col
	Live             func() []ConfirmRow
	Sentences        func(string) string
	Details          []ConfirmRow
	Count            func(n int) string
	None             string
	Off              bool
	NoneWaitsForRows bool
	Widens           bool
	Native           bool
	Safe             bool
	Plain            bool
	Restores         bool
	Other            string
	OtherLine        string
	OtherDo          func()
	OtherBeside      bool
	OtherApart       bool
	Wide             bool
	Quote, Quoted    string
	AfterClose       func()
	Choices          []ConfirmChoice
	Choice           int
	ChoicesAfter     string
	Link             string
	LinkDo           func()
	CmdOf            func(on []bool, pick string) core.Command
	CmdsOf           func(on []bool, pick string) []core.Command
	OtherCmdOf       func(on []bool, pick string) core.Command
	Times            []ConfirmChoice
	Time             int
	CmdAt            func(on []bool, pick, time string) core.Command
	OnSegment        func(row, segment string)
	FootLine         string
	Reword           func(on []bool) map[string]RowWords
}

type ConfirmChoice struct {
	Id, Name, What string
	Warn           bool
	Action         string
	Cmd            core.Command
	Quoted         string
	Leaves         []string
	Rewords        map[string]RowWords
}

const ConfirmMessageRow = "message"

type RowWords struct {
	Name, What, Kind, Greyed string
	Cells                    []asksheet.Cell
}

func (c ConfirmSpec) Picked(i int) ConfirmSpec {
	if i < 0 || i >= len(c.Choices) {
		return c
	}
	ch := c.Choices[i]
	c.Action, c.Cmd = ch.Action, ch.Cmd
	if ch.Quoted != "" {
		c.Quoted = ch.Quoted
	}
	if len(ch.Leaves) > 0 || len(ch.Rewords) > 0 {
		c.Rows = slices.Clone(c.Rows)
		for j := range c.Rows {
			c.Rows[j].Left = slices.Contains(ch.Leaves, c.Rows[j].Id)
			if w, ok := ch.Rewords[c.Rows[j].Id]; ok {
				c.Rows[j].Name, c.Rows[j].What = w.Name, w.What
				if w.Kind != "" {
					c.Rows[j].Kind = w.Kind
				}
				if w.Greyed != "" {
					c.Rows[j].On, c.Rows[j].Greyed = false, w.Greyed
				}
			}
		}
	}
	return c
}

func (c ConfirmSpec) Warns() bool { return !c.Safe && !c.Plain && !c.Widens && !c.Restores }

func ExpandHomeUI(home, p string) string {
	if home != "" && (p == "~" || strings.HasPrefix(p, "~/")) {
		return filepath.Join(home, strings.TrimPrefix(p, "~"))
	}
	return p
}
