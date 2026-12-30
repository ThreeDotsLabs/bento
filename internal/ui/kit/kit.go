package kit

import (
	"gioui.org/gesture"
	"github.com/ThreeDotsLabs/bento/internal/core"

	"image"
	"time"

	"gioui.org/f32"
	"gioui.org/io/event"
	"gioui.org/layout"
	"gioui.org/unit"
	"gioui.org/widget"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

type SheetPad struct {
	Open, FootLine int
}

type Kit struct {
	markOver                          bool
	ringsAsked                        int
	ringLive                          []ringArrival
	RingStill                         bool
	ringRow                           map[*layout.List]int
	ringAt                            int
	ringSeen                          map[*layout.List]*ringSeen
	listFade                          map[*layout.List]unit.Dp
	pageEdges                         map[*layout.List]*pageEdge
	edgeRested                        bool
	Quiet                             bool
	SheetPad                          SheetPad
	Th                                *theme.Theme
	spaceNames                        spaceNames
	Strokes                           Strokes
	HintOf                            func(keymap.Action) string
	ModalOf                           func() string
	KeyHereOf                         func(keymap.Action) string
	FootOf                            func(place string) []FootKey
	FootPress                         func(place, id string)
	footBtns                          map[string]*gesture.Click
	DigitOf                           func(keymap.Action) string
	CountClickOf                      func(keymap.Action)
	keyLabels                         map[string]map[keyMark]string
	KeysHeld                          bool
	KeysMissed                        bool
	KeycapOf                          func(id string, a keymap.Action) keymap.Keycap
	heldKeys                          []heldKey
	Tags                              map[string]*int
	TipWarmUntil                      time.Time
	StickyTip                         *Tooltip
	PinnedTip                         *Tooltip
	ptrUp, ringUp                     boxUp
	hoverTip                          *Tooltip
	keysSeen, keyFrame                uint64
	keyEver                           bool
	Away                              bool
	ringTipNow                        *Tooltip
	ringTipRow                        bool
	fillsFocused                      int
	RingsLast                         int
	tipFocus                          image.Rectangle
	tipFocused                        bool
	tipFocusFrame                     uint64
	tipOrder                          []event.Tag
	RingTipLive                       bool
	PressedIDs                        []string
	PrimaryIDs                        []string
	Tinted                            []TintedButton
	Wake, WakeGiven                   time.Time
	Usual                             UsualTimes
	loads                             map[string]*seenLoad
	loadFrame                         int
	endedLoads                        map[string]core.StepWait
	Tips                              map[string]*Tooltip
	WinSize                           image.Point
	PointerAt                         f32.Point
	TipProbe                          TipProbe
	hovered                           []*Tooltip
	tipsBack                          bool
	tipsBackKnown                     bool
	tipsBackAt                        f32.Point
	box                               pointerBox
	TipsOff                           []image.Rectangle
	scopes, DrawnScopes               []string
	tabOrder                          []event.Tag
	rung                              []event.Tag
	catching                          int
	inRegion                          int
	toolRegions, drawnToolRegions     []string
	regionChosen, drawnRegionChosen   []event.Tag
	stopTag                           event.Tag
	stopRegion                        string
	rowSet                            map[event.Tag]bool
	rows, drawnRows                   []event.Tag
	inPart                            int
	nowhereBuf                        []event.Tag
	passed, drawnPassed               []event.Tag
	marks                             map[event.Tag]bool
	stopsBuf                          []event.Tag
	scopeMarkTags, regionMarkTags     map[string][2]event.Tag
	notChosen, DrawnNotChosen         []event.Tag
	tabTyped, drawnTabTyped           []event.Tag
	follow, drawnFollow               tabFollow
	came                              map[string]*keyboardCame
	comesLater                        event.Tag
	keyRows                           int
	grouped, drawnGrouped             []event.Tag
	greyedMembers, drawnGreyedMembers []event.Tag
	ringIn, ringInDrawn               RingGroup
	arrowed                           event.Tag
	focusLater                        event.Tag
	clickLater                        *widget.Clickable
	notChosenSet                      map[event.Tag]bool
	listMarkTags                      map[string][2]event.Tag
	lists                             map[event.Tag]tabListInfo
	listRowsOf                        map[string][]event.Tag
	inList                            int
	listRows, drawnListRows           []event.Tag
	listChosen, drawnListChosen       []event.Tag
	lastListStops, tailBuf            []event.Tag
	lastFocus                         event.Tag
	tabFrom                           event.Tag
	tabBack                           bool
	focusWeak                         bool
	choiceBuf                         []*widget.Clickable
	rowBtns                           map[string]*rowButtons
}
