package uiview

import (
	"maps"
	"slices"
	"strings"
	"time"

	"gioui.org/layout"
	"gioui.org/unit"
	"gioui.org/widget"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/mcp"
	"github.com/ThreeDotsLabs/bento/internal/spacesettings"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/menus"
)

type PermChip int

const (
	ChipAll PermChip = iota
	ChipRuns
	ChipAsks
	ChipOff
	ChipOwn
	PermChips
)

var PermSegIDs = [3]string{"off", "asks", "runs"}

type PermsPage struct {
	Chosen             string
	Picked             bool
	View               PermsView
	List, Pane         widget.List
	Servers            map[string]*widget.Clickable
	Widgets            map[string]*PermRowW
	Filter             widget.Editor
	Chip               PermChip
	Chips              [PermChips]widget.Clickable
	AllTools           map[string]bool
	Who                widget.Enum
	WhoW               int
	Touched            string
	Land               PermLanding
	ListKeys, PaneKeys int
	Cursor             int
	PaneFocused        bool
	Task               core.ID
}

func (p *PermsPage) Reset() {
	*p = PermsPage{Cursor: -1}
	p.List.Axis, p.Pane.Axis = layout.Vertical, layout.Vertical
	p.Filter.SingleLine = true
}

type PermRowW struct {
	Seg       [3]widget.Clickable
	Tip       [3]kit.Tooltip
	Row       widget.Clickable
	Act       widget.Clickable
	SegIDs    [3]string
	StateIDs  [4]string
	Word      menus.Menu
	WordLabel string
	WordFor   int
}

func (p *PermsPage) Widget(id string) *PermRowW {
	if p.Widgets == nil {
		p.Widgets = map[string]*PermRowW{}
	}
	w := p.Widgets[id]
	if w == nil {
		w = &PermRowW{}
		for i, s := range PermSegIDs {
			w.SegIDs[i] = "perms-rule:" + id + ":" + s
			w.StateIDs[i] = "perms-state:" + id + ":" + s
		}
		w.StateIDs[3] = "perms-state:" + id + ":mixed"
		p.Widgets[id] = w
	}
	return w
}

func (p *PermsPage) ServerClick(key string) *widget.Clickable {
	if p.Servers == nil {
		p.Servers = map[string]*widget.Clickable{}
	}
	c := p.Servers[key]
	if c == nil {
		c = &widget.Clickable{}
		p.Servers[key] = c
	}
	return c
}

type PermLanding struct {
	Pending bool
	Server  string
	Tool    string
	Read    *core.GitHubGrant
	Row     string
	Mark    LiveRow
}

type PermServer struct {
	Key, Name, Id    string
	Use              mcp.Use
	Connector        bool
	Tools            []PermTool
	Groups           [3]PermState
	All              PermState
	Runs, Asks, Offs int
	Counted          string
	ChipLabels       [PermChips]string
	ChipTips         [PermChips]string
	Own              int
	Started          core.MCPServerUse
	Host             string
	Local            bool
	Worktree         core.ID
	Hash             string
	Waits            []WaitingUse
}

type PermTool struct {
	Row   mcp.ToolRow
	P     core.Permission
	Group int
	Id    string
	Notes []PermNote
}

type PermState struct {
	On     int
	N      int
	P      core.Permission
	Notes  []PermNote
	Tag    spacesettings.Source
	Tagged bool
}

type PermNote struct {
	Text  string
	Amber bool
	Act   PermAct
}

type PermAct uint8

type PermElemKind uint8

type PermElem struct {
	Kind     PermElemKind
	Id       string
	Text     string
	Sub      string
	Group    int
	Tool     int
	Server   string
	SubWords bool
	Grant    core.Standing
	State    PermState
	Top      unit.Dp
	Amber    bool
	Head     bool
	Kinds    []core.ApprovalKind
}

type PermsSeen struct {
	Space                     core.ID
	Rules, Before, Everywhere []core.MCPToolRule
	Notes                     []core.RuleNote
	Asked                     []core.MCPAskedTool
	Consents                  []core.MCPConsent
	Through                   core.MCPThrough
	NoHold                    bool
	Servers                   map[string]core.MCPServerSetting
	PlanRead                  time.Time
	PlanN                     int
	ToolsGen                  uint64
	Edited                    int
	Project                   bool
	Chosen, Filter            string
	Chip                      PermChip
	Grants                    uint64
	Waiting                   uint64
}

type PermsView struct {
	Built                           bool
	Seen                            PermsSeen
	Gen                             int
	Servers                         []PermServer
	Github                          bool
	Elems                           []PermElem
	TotalRuns, TotalAsks, TotalOffs int
	TotalWords                      string
	Waiting                         int
	Statuses                        []McpStatus
	Left                            []PermLeft
}

func (s PermsSeen) Same(now PermsSeen) bool {
	return s.Space == now.Space && slices.Equal(s.Rules, now.Rules) && slices.Equal(s.Before, now.Before) && slices.Equal(s.Everywhere, now.Everywhere) &&
		slices.Equal(s.Notes, now.Notes) && slices.Equal(s.Asked, now.Asked) && slices.Equal(s.Consents, now.Consents) && s.Through == now.Through && s.NoHold == now.NoHold &&
		maps.Equal(s.Servers, now.Servers) && s.PlanRead.Equal(now.PlanRead) && s.PlanN == now.PlanN && s.ToolsGen == now.ToolsGen &&
		s.Edited == now.Edited && s.Project == now.Project && s.Chosen == now.Chosen && s.Filter == now.Filter && s.Chip == now.Chip && s.Grants == now.Grants &&
		s.Waiting == now.Waiting
}

func (s PermsSeen) Keep() PermsSeen {
	s.Rules, s.Before, s.Everywhere = slices.Clone(s.Rules), slices.Clone(s.Before), slices.Clone(s.Everywhere)
	s.Notes, s.Asked, s.Servers, s.Consents = slices.Clone(s.Notes), slices.Clone(s.Asked), maps.Clone(s.Servers), slices.Clone(s.Consents)
	return s
}

func (v *PermsView) Server(key string) (*PermServer, bool) {
	for i := range v.Servers {
		if v.Servers[i].Key == key {
			return &v.Servers[i], true
		}
	}
	return nil, false
}

func (p *PermsPage) Matches(t PermTool) bool {
	if q := strings.TrimSpace(strings.ToLower(p.Filter.Text())); q != "" && !strings.Contains(strings.ToLower(t.Row.Tool.Name), q) {
		return false
	}
	switch p.Chip {
	case ChipRuns:
		return t.P.Rule == core.MCPRuleRuns
	case ChipAsks:
		return t.P.Rule == core.MCPRuleAsks
	case ChipOff:
		return t.P.Off()
	case ChipOwn:
		return t.P.Level == core.LevelTool
	}
	return true
}

func (p *PermsPage) Filtering() bool {
	return strings.TrimSpace(p.Filter.Text()) != "" || p.Chip != ChipAll
}

func (p *PermsPage) Choose(key string) {
	if p.Chosen == key && p.Picked {
		return
	}
	p.Chosen, p.Picked, p.Cursor = key, true, -1
	p.Pane.Position = layout.Position{}
	p.Filter.SetText("")
	p.Chip = ChipAll
}

type PermLeft struct {
	Title  string
	Server int
}
