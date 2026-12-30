package uiview

import (
	"image"
	"image/color"
	"time"

	"gioui.org/widget"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/asksheet"
	"github.com/ThreeDotsLabs/bento/internal/ui/menus"
)

type SlotKind uint8

const (
	SlotApproval SlotKind = iota
	SlotNetwork
	SlotMemory
	SlotCommand
	SlotInterrupted
	SlotOutbox
	SlotBatch
	SlotManagedMCP
	SlotSandbox
	SlotApplying
	SlotPR
	SlotSignIn
	SlotPrompt
	SlotMCPNew
	SlotMCPAsk
	SlotRestart
	SlotContinue
	SlotAccountMove
	SlotHold
	SlotHoldAsk
	SlotScript
	SlotRolling
	SlotTurnBar
	SlotKinds
)

const (
	SlotQuiet int8 = iota + 1
	SlotNote
	SlotWaits
	SlotBlocks
)

func (k SlotKind) Key() string {
	switch k {
	case SlotApproval:
		return "approval"
	case SlotNetwork:
		return "network"
	case SlotMemory:
		return "memory"
	case SlotCommand:
		return "command"
	case SlotInterrupted:
		return "interrupted"
	case SlotOutbox:
		return "outbox"
	case SlotBatch:
		return "batch"
	case SlotManagedMCP:
		return "managed-mcp"
	case SlotApplying:
		return "applying"
	case SlotPR:
		return "pr"
	case SlotSignIn:
		return "sign-in"
	case SlotPrompt:
		return "prompt"
	case SlotMCPNew:
		return "mcp-new"
	case SlotMCPAsk:
		return "mcp-ask"
	case SlotRestart:
		return "restart"
	case SlotContinue:
		return "continue"
	case SlotAccountMove:
		return "account-move"
	case SlotHold:
		return "hold"
	case SlotHoldAsk:
		return "hold-ask"
	case SlotScript:
		return "script"
	case SlotRolling:
		return "rolling"
	case SlotTurnBar:
		return "turn-bar"
	}
	return "sandbox"
}

type PaneSlot struct {
	Over                   int
	Side                   int
	Cut                    string
	KeyedFolded            bool
	TurnBar                bool
	Open                   SlotKind
	Opened                 bool
	Names                  [SlotKinds]widget.Clickable
	More                   widget.Clickable
	MoreMenu               menus.Menu
	BarMore                widget.Clickable
	BarMenu                menus.Menu
	Since                  map[SlotKind]time.Time
	PanelFrame, DrawnFrame uint64
	PaneH                  int
	RestingID, ChipID      string
	OpenAt                 image.Rectangle
	Details                core.ID
	Ready                  bool
	Run                    PaneRun
	Front                  SlotKind
}

type SlotView struct {
	Strip          string
	Accent         color.NRGBA
	Icon           *widget.Icon
	IconInk        color.NRGBA
	IconTip        string
	Loading        bool
	After, AfterID string
	TextID         string
	Text           string
	Ink            color.NRGBA
	Bold           bool
	Press          *widget.Clickable
	Opened         bool
	Wraps          bool
	Fixed          string
	Note           string
	NoteInk        color.NRGBA
	Tag            string
	TagID          string
	Body, Foot     string
	Rows           []asksheet.Row
	Caution        bool
	Reason         string
	Title          string
	Due            string
	Unfold         *widget.Clickable
	UnfoldID       string
	Actions        []StripAction
	Later          []StripAction
	Shut           *widget.Clickable
	ShutID         string
	Menu           func() []menus.MenuItem
	MenuID         string
	Keeps          bool
	FoldsActions   bool
}

const InSheetWords = "Shown larger above"

const InFieldWords = "In the New Worktree field above"

const FieldComingWords = "Opens in New Worktree when you pause"

const ManagedMCPWords = "Your organisation manages MCP on this Mac: bento's tools aren't available here"
