package ui

import (
	"strings"

	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/github"
)

type prForm struct {
	title, body  widget.Editor
	base         combo
	reviewers    combo
	picked       []string
	dropReviewer map[string]*widget.Clickable
	draft        widget.Bool
	info         github.CreatePRInfo
	suggest      map[string]*widget.Clickable
	loaded       bool
	preview      writePreview
	stack        widget.Bool
	stackFor     int
	baseOnTop    widget.Clickable
	by           string
	filled       map[string]bool
	writer       prWriter
	reviewFiles  widget.Clickable
	commit       widget.Clickable
	win          prWindow
	typing       bool
	ship         *prShip
	stackOK      bool
}

func newPRForm() *prForm {
	f := &prForm{}
	f.init()
	return f
}

func (f *prForm) init() {
	f.title.SingleLine, f.title.Submit = true, true
	f.base.ed.SingleLine, f.base.ed.Submit = true, true
	f.reviewers.ed.SingleLine, f.reviewers.ed.Submit = true, true
}

func (f *prForm) baseTyped() bool {
	t := strings.TrimSpace(f.base.ed.Text())
	return t != "" && t != f.base.set
}

func (f *prForm) showAgentsText() {
	if !f.typing && strings.TrimSpace(f.body.Text()) != "" {
		f.preview.preview = true
	}
}

func (f *prForm) createLabel() string {
	switch draft, push := f.draft.Value, f.loaded && !f.info.Pushed; {
	case push && draft:
		return "Push and Create Draft"
	case push:
		return "Push and Create"
	case draft:
		return "Create Draft"
	}
	return "Create Pull Request"
}

func (f *prForm) blocked() string {
	switch {
	case !f.loaded && !f.baseTyped():
		return "Reading the branch…"
	case strings.TrimSpace(f.base.ed.Text()) == "":
		return "Pick the branch to merge into."
	case strings.TrimSpace(f.title.Text()) == "":
		return "A pull request needs a title."
	}
	return ""
}

func (f *prForm) fieldTags() []any {
	tags := []any{&f.base.ed, &f.title}
	if !f.preview.preview {
		tags = append(tags, &f.body)
	}
	return append(tags, &f.reviewers.ed, &f.draft)
}

type prShip struct {
	wt, card, item      core.ID
	agent               core.ID
	inTab               bool
	ctx                 *shipCtx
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
