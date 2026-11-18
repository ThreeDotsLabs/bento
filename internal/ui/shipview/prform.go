package shipview

import (
	"strings"

	"gioui.org/widget"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/github"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

type PrForm struct {
	Title, Body  widget.Editor
	Base         kit.Combo
	Reviewers    kit.Combo
	picked       []string
	dropReviewer map[string]*widget.Clickable
	Draft        widget.Bool
	Info         github.CreatePRInfo
	suggest      map[string]*widget.Clickable
	Loaded       bool
	Preview      uiview.WritePreview
	Stack        widget.Bool
	StackFor     int
	BaseOnTop    widget.Clickable
	by           string
	filled       map[string]bool
	Writer       prWriter
	reviewFiles  widget.Clickable
	commit       widget.Clickable
	win          prWindow
	typing       bool
	Ship         *prShip
	stackOK      bool
}

func newPRForm() *PrForm {
	f := &PrForm{}
	f.Init()
	return f
}

func (f *PrForm) Init() {
	f.Title.SingleLine, f.Title.Submit = true, true
	f.Base.Ed.SingleLine, f.Base.Ed.Submit = true, true
	f.Reviewers.Ed.SingleLine, f.Reviewers.Ed.Submit = true, true
}

func (f *PrForm) BaseTyped() bool {
	t := strings.TrimSpace(f.Base.Ed.Text())
	return t != "" && t != f.Base.Set
}

func (f *PrForm) showAgentsText() {
	if !f.typing && strings.TrimSpace(f.Body.Text()) != "" {
		f.Preview.Preview = true
	}
}

func (f *PrForm) CreateLabel() string {
	switch draft, push := f.Draft.Value, f.Loaded && !f.Info.Pushed; {
	case push && draft:
		return "Push and Create Draft"
	case push:
		return "Push and Create"
	case draft:
		return "Create Draft"
	}
	return "Create Pull Request"
}

func (f *PrForm) Blocked() string {
	switch {
	case !f.Loaded && !f.BaseTyped():
		return "Reading the branch…"
	case strings.TrimSpace(f.Base.Ed.Text()) == "":
		return "Pick the branch to merge into."
	case strings.TrimSpace(f.Title.Text()) == "":
		return "A pull request needs a title."
	}
	return ""
}

func (f *PrForm) FieldTags() []any {
	tags := []any{&f.Base.Ed, &f.Title}
	if !f.Preview.Preview {
		tags = append(tags, &f.Body)
	}
	return append(tags, &f.Reviewers.Ed, &f.Draft)
}

type prShip struct {
	wt, card, item      core.ID
	agent               core.ID
	inTab               bool
	ctx                 *ShipCtx
	row, synced         map[string]string
	comparing           bool
	compare             widget.Clickable
	keepMine, useThis   widget.Clickable
	mineList, theirList widget.List
	measured            struct {
		width, h int
		text     string
	}
}
