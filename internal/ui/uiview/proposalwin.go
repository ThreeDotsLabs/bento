package uiview

import (
	"time"

	"gioui.org/widget"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/spacesettings"
)

type ProposalWin struct {
	Card                        core.ID
	Answered                    core.ID
	Seen                        map[string]bool
	Compare, Only               bool
	ReadAgain, Discard, Approve widget.Clickable
	PageBtns                    []widget.Clickable
	links                       map[string]*widget.Clickable
	Changes                     widget.List
	Loaded                      string
	Refused, RefusedAsk         string
	AskRefused                  widget.Clickable
	Ov                          *ProposalOverlay
	LandApp                     string
	Gets                        map[core.ID]spacesettings.Tldr
	names                       map[core.ID]*widget.Editor
	Commit                      core.ID
	CommitMsg                   *widget.Editor
	CommitOf                    core.ID
	CommitSeen, CommitSent      string
	CommitYours, CommitUseIt    widget.Clickable
	Number                      int
	Landed                      time.Time
	ShowNewer                   widget.Clickable
}

const ProposalGroup = "In the proposal"

func (p *ProposalWin) Link(id string) *widget.Clickable {
	if p.links == nil {
		p.links = map[string]*widget.Clickable{}
	}
	c := p.links[id]
	if c == nil {
		c = &widget.Clickable{}
		p.links[id] = c
	}
	return c
}

type ProposalOverlay struct {
	Key    string
	State  *core.State
	Spaces map[core.ID]*spacesettings.Space
	Live   map[core.ID]*spacesettings.Space
	Texts  map[core.ID][2][]byte
	Fresh  map[core.ID]bool
	Base   map[core.ID]map[string]string
}

type ProposalPage struct {
	Space            core.ID
	Name             string
	SpaceName, Short string
	Tab              SpaceTab
	Page             SettingsPage
	N                int
	Fresh            bool
	Commit           core.ID
}

func (p ProposalPage) Key() string {
	if p.Commit != "" {
		return "commit:" + string(p.Commit)
	}
	if p.Space == "" {
		return "mac:" + PageName(p.Page)
	}
	return string(p.Space) + ":" + SpaceTabID(p.Tab)
}

func (p ProposalPage) Under() bool { return p.SpaceName != "" }

func ValueYours(it core.ApprovalItem) (proposed string, yours bool) {
	if it.ByUser {
		return it.Param(core.ChangeParamOld), true
	}
	proposed, yours = it.Proposed[core.ChangeParamValue]
	return proposed, yours
}
