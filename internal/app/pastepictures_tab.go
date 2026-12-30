package app

import (
	"cmp"
	"context"
	"path/filepath"
	"strings"
	"time"

	"gioui.org/io/key"

	"github.com/ThreeDotsLabs/bento/internal/agents"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
)

const keepTabPictures = 50

type PictureHands struct {
	Ask     func(ask core.PictureAsk, choose func(row int))
	Text    func()
	Nothing func()
}

func (h PictureHands) nothing() {
	if h.Nothing != nil {
		h.Nothing()
	}
}

func (a *App) PasteInTab(paneID core.ID, text string, ctrlV bool, ask func(core.PictureAsk, func(int)), typeText, nothing func()) {
	a.PasteInAgent(paneID, text, ctrlV, PictureHands{Ask: ask, Text: typeText, Nothing: nothing})
}

func (a *App) PasteInAgent(paneID core.ID, text string, ctrlV bool, hands PictureHands) {
	s, ok := a.pasteSession(paneID)
	pb := a.Sandbox.Pasteboard
	if !ok || pb == nil {
		if text != "" {
			hands.Text()
		} else {
			hands.nothing()
		}
		return
	}
	if ctrlV && s.pasteMac == "" {
		_ = s.terminal().Write([]byte{0x16})
		return
	}
	kind := a.pasteAgentKind(paneID)
	agent := s.agent || a.remEnvAgentPane(paneID)
	if !agent && s.frontAgent != "" {
		agent, kind = true, s.frontAgent
	}
	a.background(func() {
		c := readCopied(a.Files, pb, kind.TakesPicture, text)
		a.post(func() {
			if cur, ok := a.pasteSession(paneID); !ok || cur != s {
				return
			}
			a.pasteCopied(paneID, s, agent, kind, c, ctrlV, hands)
		})
	})
}

func (a *App) pasteCopied(paneID core.ID, s *session, agent bool, kind core.AgentKind, c copied, ctrlV bool, hands PictureHands) {
	now := a.now()
	switch {
	case !agent || !c.visual():
		switch {
		case c.text != "":
			hands.Text()
		case ctrlV:
			_ = s.terminal().Write([]byte{0x16})
		case agent || len(c.images) == 0:
			hands.nothing()
		default:
			a.saidOnPaste(now, "Nothing to paste in a shell: the clipboard holds an image.",
				"Images paste into agents: "+strings.Join(pictureAgents(), ", ")+". A shell takes text.")
		}
	case !c.files && len(c.images) == 1 && s.pasteMac == "":
		_, _ = s.terminal().SendKey(key.Event{Name: "V", Modifiers: key.ModCtrl, State: key.Press}, "")
		a.tipAfterOne(now)
	case c.asks():
		ask, rows := c.pictureAsk(kind.Name())
		hands.Ask(ask, func(row int) {
			if cur, ok := a.pasteSession(paneID); !ok || cur != s || row < 0 || row >= len(rows) {
				return
			}
			if rows[row] == choiceNames {
				hands.Text()
				return
			}
			a.attachCopied(paneID, s, kind, c, rows[row])
		})
	default:
		a.attachCopied(paneID, s, kind, c, choiceAttach)
	}
}

func (a *App) attachCopied(paneID core.ID, s *session, kind core.AgentKind, c copied, ch pasteChoice) {
	dir, inside, keep := s.pasteMac, s.pasteInside, keepTabPictures
	copyIn := dir != ""
	if !copyIn {
		dir, keep = a.promptImagesDir(), keepPromptImages
	}
	now := a.now()
	pb, run := a.Sandbox.Pasteboard, s.run
	a.background(func() {
		t := takeCopied(a.Files, pb, c, ch, dir, copyIn, MaxPaste, now)
		prunePictures(a.Files, dir, keep)
		seen := func(p string) string {
			if copyIn {
				return filepath.Join(inside, strings.TrimPrefix(p, dir+string(filepath.Separator)))
			}
			return p
		}
		paths := make([]string, len(t.pictures))
		for i, p := range t.pictures {
			paths[i] = seen(p)
		}
		if copyIn && len(t.pictures) > 0 {
			if b, rerr := a.Files.ReadFile(t.pictures[len(t.pictures)-1]); rerr == nil {
				_ = writeAtomic(a.Files, filepath.Join(dir, "latest.png"), b, 0o644)
			}
		}
		var missed []int
		var err error
		switch {
		case run != nil && len(paths) > 0:
			missed, err = run.PastePictures(context.Background(), paths)
		case len(paths) > 0:
			missed, err = pasteIntoTerminal(s.terminal(), paths, cmp.Or(a.PictureWait, remEnvPictureWait))
		}
		if err == nil && len(t.words) > 0 {
			words := make([]string, len(t.words))
			for i, w := range t.words {
				words[i] = seen(w)
			}
			lead := ""
			if len(paths) > 0 {
				lead = " "
			}
			if run != nil {
				err = run.Draft(lead + pathWords(words) + " ")
			} else {
				err = s.terminal().Paste(lead + pathWords(words) + " ")
			}
		}
		var screen string
		if kind == core.AgentClaude && len(t.pictures) > 0 {
			screen = s.terminal().Text(false)
		}
		a.post(func() {
			if _, _, p, ok := a.State.Pane(paneID); ok && screen != "" && a.sessions.get(paneID) == s {
				a.notePasted(paneID, p.SessionID, t.pictures, missed, screen)
			}
			a.saidAfterPaste(now, s, kind, c, t, missed, err)
		})
	})
}

func (a *App) saidAfterPaste(now time.Time, s *session, kind core.AgentKind, c copied, t taken, missed []int, err error) {
	var lines []string
	lines = append(lines, t.problems...)
	for _, i := range missed {
		lines = append(lines, filepath.Base(t.pictures[i])+" didn't attach in "+kind.Name()+": paste it again.")
	}
	if err != nil {
		lines = append(lines, "The paste stopped: "+err.Error()+".")
	}
	switch {
	case len(lines) == 1:
		a.saidOnPaste(now, lines[0], "")
	case len(lines) > 1:
		a.saidOnPaste(now, "Not everything copied was pasted", strings.Join(lines, "\n"))
	case len(t.pictures) == 1:
		a.tipAfterOne(now)
	}
}

func (a *App) tipAfterOne(now time.Time) {
	if a.State.Settings.PasteTipSeen {
		return
	}
	a.apply(now, core.PasteTipSeen{})
	a.apply(now, core.AddNotice{Notice: core.Notice{
		Title: "Copy several pictures and " + a.State.KeyOf(core.KeyTerminalPaste) + " pastes them all",
		Body:  keymap.Spell("In Finder, select them and press ⌘C."),
		Info:  true,
		Until: now.Add(pasteSaidFor),
	}})
}

func (a *App) pasteSession(paneID core.ID) (*session, bool) {
	if paneID == core.CallerConcierge {
		return a.conc.session, a.conc.session != nil
	}
	return a.sessions.lookup(paneID)
}

func (a *App) pasteAgentKind(paneID core.ID) core.AgentKind {
	if paneID != core.CallerConcierge {
		return a.paneAgentKind(paneID)
	}
	return a.conc.kind
}

func pictureAgents() []string {
	var out []string
	for _, k := range core.BuiltInAgents {
		if len(k.PictureTypes()) > 0 {
			out = append(out, k.Name())
		}
	}
	return out
}

func (a *App) paneAgentKind(paneID core.ID) core.AgentKind {
	_, _, p, ok := a.State.Pane(paneID)
	if !ok {
		return core.AgentClaude
	}
	return cmp.Or(p.AgentRan, core.AgentKindOfName(p.Name))
}

const (
	remEnvPictureWait = 10 * time.Second
	remEnvPicturePoll = 15 * time.Millisecond
)

func pasteIntoTerminal(t agents.Terminal, paths []string, wait time.Duration) (missed []int, err error) {
	for i, p := range paths {
		before := strings.Count(t.Text(false), "[Image #")
		if err := t.Paste(p); err != nil {
			return missed, err
		}
		deadline := time.Now().Add(wait)
		for strings.Count(t.Text(false), "[Image #") <= before {
			if !time.Now().Before(deadline) {
				missed = append(missed, i)
				break
			}
			time.Sleep(remEnvPicturePoll)
		}
	}
	return missed, nil
}
