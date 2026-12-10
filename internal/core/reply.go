package core

import (
	"fmt"
	"strings"
	"time"
	"unicode/utf8"
)

const ReplyKeep = 16 << 10

type AgentReply struct {
	Text     string    `json:"text,omitempty"`
	Whole    int       `json:"whole,omitempty"`
	At       time.Time `json:"at,omitzero"`
	Prompt   string    `json:"prompt,omitempty"`
	PromptAt time.Time `json:"promptAt,omitzero"`
	Read     bool      `json:"read,omitempty"`
}

func (r AgentReply) Has() bool { return strings.TrimSpace(r.Text) != "" }

type TurnPrompt struct {
	Text string    `json:"text,omitempty"`
	At   time.Time `json:"at,omitzero"`
}

func (a Agent) Reply() AgentReply {
	if a.Said == nil {
		return AgentReply{}
	}
	return *a.Said
}

func keptReply(text string) (string, int) {
	if len(text) <= ReplyKeep {
		return text, 0
	}
	end := ReplyKeep
	for end > 0 && !utf8.RuneStart(text[end]) {
		end--
	}
	cut := text[:end]
	if i := strings.LastIndexByte(cut, '\n'); i > 0 {
		cut = cut[:i+1]
	}
	return strings.Clone(cut), len(text)
}

type ReplyOpened struct{ AgentID ID }

func (ReplyOpened) isCommand() {}

const promptKeep = 4 << 10

func cutPrompt(p string) string {
	if len(p) <= promptKeep {
		return p
	}
	end := promptKeep
	for end > 0 && !utf8.RuneStart(p[end]) {
		end--
	}
	return strings.Clone(p[:end]) + "…"
}

func (a Agent) WaitedWords() string {
	w := a.waitedFor()
	if a.ResumedInBento != "" {
		said := "started again: " + a.ResumedInBento
		if a.InBentoNew {
			said = "runs inside bento: " + a.ResumedInBento
		}
		if w == "" {
			return said
		}
		return w + " · " + said
	}
	return w
}

func (a Agent) waitedFor() string {
	d := a.WaitedForBento.Round(time.Minute)
	if d <= 0 {
		return ""
	}
	h, m := int(d/time.Hour), int(d%time.Hour/time.Minute)
	switch {
	case h == 0:
		return fmt.Sprintf("waited %d min for bento", m)
	case m == 0:
		return fmt.Sprintf("waited %d h for bento", h)
	}
	return fmt.Sprintf("waited %d h %d min for bento", h, m)
}
