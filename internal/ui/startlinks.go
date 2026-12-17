package ui

import (
	"io"
	"strings"

	"gioui.org/io/clipboard"
	"gioui.org/io/key"
	"gioui.org/io/transfer"
	"gioui.org/layout"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/ui/search"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
	"github.com/ThreeDotsLabs/bento/internal/ui/windowview"
)

func linkKind(link string) string {
	switch {
	case strings.Contains(link, "/pull/"):
		return "pull request"
	case strings.Contains(link, "/-/merge_requests/"):
		return "merge request"
	}
	return "issue"
}

func (u *UI) linkRows(query string) []search.SearchItem {
	link := strings.TrimSpace(query)
	ref, ok := core.IssueRefOf(link)
	if !ok {
		return nil
	}
	w := uiview.HostOfLink(u.Pulls(), link).Words
	return []search.SearchItem{
		{Kind: search.SearchLink, Id: "link:start", Title: "Start Work on " + ref, Detail: linkKind(link), Runs: []func(){func() { u.StartWorkFrom(link) }}},
		{Kind: search.SearchLink, Id: "link:bento", Title: "Open in bento", Detail: u.Hint(keymap.OpenLink), Runs: []func(){func() { u.OpenLinkInBento(link) }}},
		{Kind: search.SearchLink, Id: "link:open", Title: uiview.OpenOn(w), Runs: []func(){func() { u.OpenPage(link) }}},
	}
}

func (u *UI) newTabPaste(gtx layout.Context, p *popupState) {
	for {
		ev, ok := gtx.Event(
			key.Filter{Focus: &p.Tag, Name: "V", Required: keymap.Shortcut()},
			transfer.TargetFilter{Target: &p.Tag, Type: "application/text"},
		)
		if !ok {
			return
		}
		switch ev := ev.(type) {
		case key.Event:
			if ev.State == key.Press {
				gtx.Execute(clipboard.ReadCmd{Tag: &p.Tag})
			}
		case transfer.DataEvent:
			r := ev.Open()
			b, _ := io.ReadAll(io.LimitReader(r, 4096))
			r.Close()
			u.pastedLink(p, string(b))
		}
	}
}

func (u *UI) pastedLink(p *popupState, text string) {
	e, ok := windowview.LinkEntry(text)
	if !ok {
		p.pasteNote = "Not an issue or pull request link"
		return
	}
	p.pasteNote = ""
	p.Entries = append([]uiview.SwitcherEntry{e}, slicesDeleteLinks(p.Entries)...)
	p.Selected = 0
}

func slicesDeleteLinks(entries []uiview.SwitcherEntry) []uiview.SwitcherEntry {
	out := entries[:0:0]
	for _, e := range entries {
		if !strings.HasPrefix(e.Id, "link:") {
			out = append(out, e)
		}
	}
	return out
}
