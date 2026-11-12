package ui

import (
	"io"
	"strings"

	"gioui.org/io/clipboard"
	"gioui.org/io/key"
	"gioui.org/io/transfer"
	"gioui.org/layout"

	"github.com/ThreeDotsLabs/bento/internal/core"
)

func linkKind(link string) string {
	if strings.Contains(link, "/pull/") {
		return "pull request"
	}
	return "issue"
}

func (u *UI) linkRows(query string) []searchItem {
	link := strings.TrimSpace(query)
	ref, ok := core.IssueRefOf(link)
	if !ok {
		return nil
	}
	return []searchItem{
		{kind: searchLink, id: "link:start", title: "Start Work on " + ref, detail: linkKind(link), runs: []func(){func() { u.startWorkFrom(link) }}},
		{kind: searchLink, id: "link:open", title: "Open on GitHub", runs: []func(){func() { u.openPage(link) }}},
	}
}

func linkEntry(link string) (switcherEntry, bool) {
	ref, ok := core.IssueRefOf(link)
	if !ok {
		return switcherEntry{}, false
	}
	return switcherEntry{id: "link:" + strings.TrimSpace(link), label: "Start Work on " + ref}, true
}

func (u *UI) newTabPaste(gtx layout.Context, p *popupState) {
	for {
		ev, ok := gtx.Event(
			key.Filter{Focus: &p.tag, Name: "V", Required: key.ModShortcut},
			transfer.TargetFilter{Target: &p.tag, Type: "application/text"},
		)
		if !ok {
			return
		}
		switch ev := ev.(type) {
		case key.Event:
			if ev.State == key.Press {
				gtx.Execute(clipboard.ReadCmd{Tag: &p.tag})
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
	e, ok := linkEntry(text)
	if !ok {
		p.pasteNote = "Not an issue or pull request link"
		return
	}
	p.pasteNote = ""
	p.entries = append([]switcherEntry{e}, slicesDeleteLinks(p.entries)...)
	p.selected = 0
}

func slicesDeleteLinks(entries []switcherEntry) []switcherEntry {
	out := entries[:0:0]
	for _, e := range entries {
		if !strings.HasPrefix(e.id, "link:") {
			out = append(out, e)
		}
	}
	return out
}
