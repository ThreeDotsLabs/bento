package core

import (
	"slices"
	"time"
)

type BrowserPhase string

const (
	BrowserAsked    BrowserPhase = "asked"
	BrowserQueued   BrowserPhase = "queued"
	BrowserOpen     BrowserPhase = "open"
	BrowserTaken    BrowserPhase = "taken"
	BrowserLost     BrowserPhase = "lost"
	BrowserTimedOut BrowserPhase = "timed-out"
)

type BrowserAsk struct {
	ID     ID
	Caller ID
	URL    string
	Host   string
	Port   int
	At     time.Time
	Phase  BrowserPhase
	Holder string
	Opened time.Time
}

type AskBrowserOpen struct {
	Caller ID
	URL    string
	Host   string
	Port   int
	At     time.Time
}

type AnswerBrowserOpen struct {
	ID    ID
	Allow bool
	At    time.Time
}

type BrowserPortTaken struct {
	ID     ID
	Holder string
}

type EndBrowserOpen struct {
	ID ID
	As BrowserPhase
}

type BrowserOpened struct{ Ask BrowserAsk }

type BrowserChanged struct{}

func (AskBrowserOpen) isCommand()    {}
func (AnswerBrowserOpen) isCommand() {}
func (BrowserPortTaken) isCommand()  {}
func (EndBrowserOpen) isCommand()    {}
func (BrowserOpened) isEvent()       {}
func (BrowserChanged) isEvent()      {}

func (s *State) BrowserAskOf(id ID) (BrowserAsk, bool) {
	i := slices.IndexFunc(s.MCP.Browsers, func(b BrowserAsk) bool { return b.ID == id })
	if i < 0 {
		return BrowserAsk{}, false
	}
	return s.MCP.Browsers[i], true
}

func (a *applier) applyBrowser(cmd Command) error {
	switch c := cmd.(type) {
	case AskBrowserOpen:
		if c.Caller == "" || c.URL == "" || c.Port <= 0 {
			return ValidationError{"a page to open needs its tab, its address and its way back's port"}
		}
		if slices.ContainsFunc(a.s.MCP.Browsers, func(b BrowserAsk) bool { return b.Caller == c.Caller && b.URL == c.URL }) {
			return nil
		}
		a.s.MCP.Browsers = append(a.s.MCP.Browsers, BrowserAsk{ID: a.s.newID("br"), Caller: c.Caller, URL: c.URL, Host: c.Host, Port: c.Port, At: c.At, Phase: BrowserAsked})
		a.emit(BrowserChanged{})
		return nil
	case AnswerBrowserOpen:
		i := slices.IndexFunc(a.s.MCP.Browsers, func(b BrowserAsk) bool { return b.ID == c.ID })
		if i < 0 {
			return nil
		}
		if !c.Allow {
			a.s.MCP.Browsers = slices.Delete(a.s.MCP.Browsers, i, i+1)
			a.emit(BrowserChanged{})
			return nil
		}
		b := &a.s.MCP.Browsers[i]
		if b.Phase == BrowserOpen || b.Phase == BrowserQueued || b.Phase == BrowserTimedOut {
			return nil
		}
		b.Holder = ""
		if a.portOpen(b.Port, b.ID) {
			b.Phase = BrowserQueued
		} else {
			b.Phase, b.Opened = BrowserOpen, c.At
			a.emit(BrowserOpened{Ask: *b})
		}
		a.emit(BrowserChanged{})
		return nil
	case BrowserPortTaken:
		i := slices.IndexFunc(a.s.MCP.Browsers, func(b BrowserAsk) bool { return b.ID == c.ID })
		if i < 0 {
			return nil
		}
		b := &a.s.MCP.Browsers[i]
		b.Phase, b.Holder, b.Opened = BrowserTaken, c.Holder, time.Time{}
		a.emit(BrowserChanged{})
		return nil
	case EndBrowserOpen:
		i := slices.IndexFunc(a.s.MCP.Browsers, func(b BrowserAsk) bool { return b.ID == c.ID })
		if i < 0 {
			return nil
		}
		ended := a.s.MCP.Browsers[i]
		if c.As == BrowserLost || c.As == BrowserTimedOut {
			a.s.MCP.Browsers[i].Phase = c.As
		} else {
			a.s.MCP.Browsers = slices.Delete(a.s.MCP.Browsers, i, i+1)
		}
		if ended.Phase == BrowserOpen {
			for j := range a.s.MCP.Browsers {
				if n := &a.s.MCP.Browsers[j]; n.Phase == BrowserQueued && n.Port == ended.Port {
					n.Phase, n.Opened = BrowserOpen, ended.Opened
					a.emit(BrowserOpened{Ask: *n})
					break
				}
			}
		}
		a.emit(BrowserChanged{})
		return nil
	}
	return ErrUnknownCommand
}

func (a *applier) portOpen(port int, but ID) bool {
	return slices.ContainsFunc(a.s.MCP.Browsers, func(b BrowserAsk) bool {
		return b.ID != but && b.Port == port && b.Phase == BrowserOpen
	})
}
