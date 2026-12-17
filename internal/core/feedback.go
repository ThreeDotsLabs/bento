package core

import (
	"slices"
	"strings"
	"time"
)

const FeedbackRepo = "ThreeDotsLabs/bento"

const (
	FeedbackTitleMax = 256
	FeedbackBodyMax  = 65536
	FeedbackLoginMax = 6900
)

const FeedbackSaveAfter = 300 * time.Millisecond

const FeedbackUndoFor = 10 * time.Second

const FeedbackPostLimit = 30 * time.Second

const FeedbackDiscardedKind = "feedback-discarded"

const FeedbackPostedKind = "feedback-posted"

type FeedbackRowKind string

const (
	FeedbackRowSystem  FeedbackRowKind = "system"
	FeedbackRowWhere   FeedbackRowKind = "where"
	FeedbackRowSetup   FeedbackRowKind = "setup"
	FeedbackRowFailure FeedbackRowKind = "failure"
	FeedbackRowCrash   FeedbackRowKind = "crash"
	FeedbackRowFeature FeedbackRowKind = "feature"
)

type FeedbackRow struct {
	Kind   FeedbackRowKind `json:"kind"`
	Name   string          `json:"name"`
	Words  string          `json:"words,omitempty"`
	Lines  string          `json:"lines,omitempty"`
	Ticked bool            `json:"ticked,omitempty"`
	Edited bool            `json:"edited,omitempty"`
}

func (r FeedbackRow) Long() bool { return r.Lines != "" }

func (r FeedbackRow) LineCount() int {
	if r.Lines == "" {
		return 0
	}
	return strings.Count(strings.TrimRight(r.Lines, "\n"), "\n") + 1
}

func (r FeedbackRow) same(o FeedbackRow) bool {
	return r.Kind == o.Kind && r.Words == o.Words && r.Lines == o.Lines
}

type FeedbackFrom string

const (
	FeedbackFromHelp    FeedbackFrom = "help"
	FeedbackFromIcon    FeedbackFrom = "icon"
	FeedbackFromSearch  FeedbackFrom = "search"
	FeedbackFromFailure FeedbackFrom = "failure"
	FeedbackFromAgent   FeedbackFrom = "agent"
	FeedbackFromBeta    FeedbackFrom = "beta"
	FeedbackFromWindow  FeedbackFrom = "window"
	FeedbackFromKey     FeedbackFrom = "key"
)

type FailureKind string

const (
	FailureNotBentos  FailureKind = ""
	FailurePart       FailureKind = "part"
	FailureRecovered  FailureKind = "recovered"
	FailureAgentStart FailureKind = "agent-start"
	FailureSandbox    FailureKind = "sandbox"
	FailureRemEnv     FailureKind = "remote-environment"
	FailureMove       FailureKind = "move"
	FailureUpdate     FailureKind = "update"
	FailureWindow     FailureKind = "window"
)

var FailureKinds = []FailureKind{FailurePart, FailureRecovered, FailureAgentStart, FailureSandbox, FailureRemEnv, FailureMove, FailureUpdate, FailureWindow}

func (k FailureKind) Bentos() bool { return k != FailureNotBentos }

func (k FailureKind) Words() string {
	switch k {
	case FailurePart:
		return "a part that couldn't be drawn"
	case FailureRecovered:
		return "bento recovered from an error"
	case FailureAgentStart:
		return "an agent that didn't start"
	case FailureSandbox:
		return "a sandbox that didn't set up"
	case FailureRemEnv:
		return "a remote environment's setup that failed"
	case FailureMove:
		return "a move that stopped"
	case FailureUpdate:
		return "an update of bento that failed"
	case FailureWindow:
		return "the window couldn't be drawn"
	}
	return ""
}

type FeedbackPlace struct {
	From    FeedbackFrom `json:"from,omitempty"`
	Failure FailureKind  `json:"failure,omitempty"`
	Agent   AgentKind    `json:"agent,omitempty"`
}

type FeedbackCaret struct {
	InText bool `json:"inText,omitempty"`
	At     int  `json:"at,omitempty"`
}

type FeedbackDraft struct {
	Title    string         `json:"title,omitempty"`
	Text     string         `json:"text,omitempty"`
	Caret    FeedbackCaret  `json:"caret,omitzero"`
	Rows     []FeedbackRow  `json:"rows,omitempty"`
	Offered  []FeedbackRow  `json:"offered,omitempty"`
	Pictures []PostedFile   `json:"pictures,omitempty"`
	Window   FeedbackWindow `json:"window,omitzero"`
	Place    FeedbackPlace  `json:"place,omitzero"`
	Began    time.Time      `json:"began,omitzero"`
	Version  string         `json:"version,omitempty"`
	By       string         `json:"by,omitempty"`
	In       string         `json:"in,omitempty"`
}

func (d *FeedbackDraft) Waits() bool {
	return d != nil && (strings.TrimSpace(d.Title) != "" || strings.TrimSpace(d.Text) != "" || len(d.Pictures) > 0)
}

func (s *State) FeedbackWaits() bool { return s.Feedback.Waits() }

func (d *FeedbackDraft) Ticked() []FeedbackRow {
	var out []FeedbackRow
	for _, r := range append(slices.Clone(d.Rows), d.Offered...) {
		if r.Ticked {
			out = append(out, r)
		}
	}
	return out
}

func (d *FeedbackDraft) Quoted() string {
	t := strings.TrimSpace(d.Title)
	if t == "" {
		t, _, _ = strings.Cut(strings.TrimSpace(d.Text), "\n")
	}
	if t == "" && len(d.Pictures) > 0 {
		t = d.Pictures[0].Name
	}
	if r := []rune(t); len(r) > 80 {
		t = string(r[:79]) + "…"
	}
	return "“" + t + "”"
}

func (d *FeedbackDraft) FromWhen(now time.Time) string {
	if d.By != "" {
		if d.In != "" {
			return "Drafted by " + d.By + " in " + d.In
		}
		return "Drafted by " + d.By
	}
	at := d.Began.In(now.Location())
	y, m, day := now.Date()
	today := time.Date(y, m, day, 0, 0, 0, 0, now.Location())
	switch {
	case !at.Before(today):
		return "your draft from " + at.Format("15:04")
	case !at.Before(today.AddDate(0, 0, -1)):
		return "your draft from yesterday, " + at.Format("15:04")
	}
	return "your draft from " + at.Format("Jan 2")
}

type OpenFeedback struct {
	Facts   FeedbackFacts
	Place   FeedbackPlace
	Fresh   bool
	Drafted *FeedbackToReview
}

type SetFeedbackDraft struct {
	Title, Text string
	Caret       FeedbackCaret
	Rows        []FeedbackRow
	Offered     []FeedbackRow
	Pictures    []PostedFile
}

type CloseFeedback struct{}

type DiscardFeedback struct{}

type RestoreFeedback struct{}

type FeedbackPosted struct {
	Number int
	URL    string
}

type SetFeedbackIcon struct {
	Off    bool
	ByHand bool
}

const FeedbackIconKind = "feedback-icon"

func (SetFeedbackIcon) isCommand() {}

func (OpenFeedback) isCommand()     {}
func (SetFeedbackDraft) isCommand() {}
func (CloseFeedback) isCommand()    {}
func (DiscardFeedback) isCommand()  {}
func (RestoreFeedback) isCommand()  {}
func (FeedbackPosted) isCommand()   {}

type FeedbackChanged struct{}

func (FeedbackChanged) isEvent() {}

func (a *applier) applyFeedback(cmd Command) error {
	switch c := cmd.(type) {
	case ReviewAgentFeedback:
		return a.reviewAgentFeedback(c)
	case SetFeedbackIcon:
		if a.s.Settings.FeedbackIconOff == c.Off {
			return nil
		}
		a.s.Settings.FeedbackIconOff = c.Off
		a.emit(SettingsChanged{})
		if c.Off && c.ByHand {
			return a.apply(AddNotice{Notice: Notice{Kind: FeedbackIconKind, Info: true, Title: "Share Feedback hidden from the title bar",
				Body: a.s.feedbackStillWords() + " Re-enable it in Settings › General.", Until: a.now.Add(FeedbackUndoFor),
				Actions: []NoticeAction{{Label: "Undo", Cmd: SetFeedbackIcon{Off: false}}}}})
		}
		return nil
	case OpenFeedback:
		a.openFeedback(c)
		a.showFeedbackTab()
	case FeedbackWindowTaken:
		d := a.s.Feedback
		if d == nil || d.Window.Ticked {
			return nil
		}
		d.Window = FeedbackWindow{Path: c.Path, At: c.At}
	case TickFeedbackWindow:
		d := a.s.Feedback
		if d == nil || d.Window.Path == "" {
			return nil
		}
		d.Window.Ticked = c.On
	case SetFeedbackDraft:
		d := a.s.Feedback
		if d == nil {
			d = &FeedbackDraft{Began: a.now}
			a.s.Feedback = d
		}
		if d.Title != c.Title || d.Text != c.Text || !slices.Equal(d.Rows, c.Rows) || !slices.Equal(d.Offered, c.Offered) || !slices.Equal(d.Pictures, c.Pictures) {
			a.s.FeedbackRun.Secret = nil
		}
		d.Title, d.Text, d.Caret = c.Title, c.Text, c.Caret
		d.Rows, d.Offered, d.Pictures = slices.Clone(c.Rows), slices.Clone(c.Offered), slices.Clone(c.Pictures)
	case CloseFeedback:
		if a.s.Feedback == nil || a.s.Feedback.Waits() {
			return nil
		}
		a.s.Feedback = nil
	case DiscardFeedback:
		d := a.s.Feedback
		if d == nil {
			return nil
		}
		a.s.Feedback, a.s.FeedbackUndo = nil, nil
		if err := a.closeFeedbackTab(); err != nil {
			return err
		}
		if !d.Waits() {
			break
		}
		a.s.FeedbackUndo = d
		a.dropFeedbackBalloon()
		return a.apply(AddNotice{Notice: Notice{Kind: FeedbackDiscardedKind, Info: true, Title: "Draft discarded", Body: d.Quoted(),
			Until: a.now.Add(FeedbackUndoFor), Actions: []NoticeAction{{Label: "Undo", Cmd: RestoreFeedback{}}}}})
	case RestoreFeedback:
		d := a.s.FeedbackUndo
		if d == nil {
			return nil
		}
		if a.s.Feedback.Waits() {
			return ValidationError{"a newer draft exists; post or discard it first"}
		}
		a.s.FeedbackUndo = nil
		a.dropFeedbackBalloon()
		a.s.Feedback = d
	default:
		return ErrUnknownCommand
	}
	a.emit(FeedbackChanged{})
	return nil
}

func (a *applier) dropFeedbackBalloon() {
	n := len(a.s.Notices)
	a.s.Notices = slices.DeleteFunc(a.s.Notices, func(o Notice) bool { return o.Kind == FeedbackDiscardedKind })
	if len(a.s.Notices) != n {
		a.emit(NoticesChanged{})
	}
}

func (a *applier) openFeedback(c OpenFeedback) {
	rows := FeedbackRows(c.Facts)
	if !a.s.FeedbackRun.Posting {
		a.s.FeedbackRun = FeedbackRun{}
	}
	d := a.s.Feedback
	if r := c.Drafted; r != nil {
		a.s.FeedbackReview = nil
		if !d.Waits() {
			a.s.Feedback = &FeedbackDraft{Title: r.Title, Text: r.Text, Caret: FeedbackCaret{InText: true, At: len([]rune(r.Text))}, Rows: rows, Pictures: slices.Clone(r.Pictures), Place: c.Place,
				Began: a.now, Version: c.Facts.Release, By: r.By, In: r.In}
			return
		}
	}
	if d == nil || c.Fresh || !d.Waits() {
		a.s.Feedback = &FeedbackDraft{Rows: rows, Place: c.Place, Began: a.now, Version: c.Facts.Release}
		return
	}
	offered := slices.DeleteFunc(slices.Clone(d.Offered), func(r FeedbackRow) bool { return !r.Ticked })
	for _, r := range rows {
		switch r.Kind {
		case FeedbackRowFailure, FeedbackRowCrash, FeedbackRowFeature:
		default:
			continue
		}
		has := func(o FeedbackRow) bool { return o.same(r) }
		if slices.ContainsFunc(d.Rows, has) || slices.ContainsFunc(offered, has) {
			continue
		}
		r.Ticked = false
		offered = append(offered, r)
	}
	d.Offered = offered
}

func (s *State) upgradeFeedback() {
	if s.Feedback != nil && !s.Feedback.Waits() {
		s.Feedback = nil
	}
}

func (s *State) feedbackStillWords() string {
	if s.LocalOS == "darwin" || s.LocalOS == "" {
		return "Help › Share Feedback… and Search still open it."
	}
	return "Search still opens it."
}

func (s *State) FeedbackIconLine() string {
	return "The Feedback button beside the bell. Off: " + s.feedbackStillWords()
}
