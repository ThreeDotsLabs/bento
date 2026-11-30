package app

import (
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/ThreeDotsLabs/bento/internal/analytics/reportpb"
	"github.com/ThreeDotsLabs/bento/internal/concierge"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/notify"
)

const notifyGap = 5 * time.Second

func (a *App) notifyTool(now time.Time, caller concierge.Caller, title, message string) (any, error) {
	var ag core.Agent
	if caller.Agent() {
		var ok bool
		if ag, ok = a.State.AgentForPane(caller.ID); !ok {
			return nil, errors.New("only the Concierge and agents notify the user")
		}
		if a.State.AgentToolsOff(caller.ID) {
			return nil, errors.New("this space turned agents' notifications off (Space Settings › Agents)")
		}
	}
	title, err := plainLine("title", title, concierge.NotifyTitleMax)
	if err != nil {
		return nil, err
	}
	message, err = plainLine("message", message, concierge.NotifyMessageMax)
	if err != nil {
		return nil, err
	}
	if message == "" {
		return nil, errors.New("message is empty")
	}
	last := a.conc.lastNotify[caller.ID]
	if wait := last.Add(notifyGap).Sub(now); wait > 0 {
		return nil, fmt.Errorf("a notification went out %s ago; the next can go in %s. Combine what you have into one",
			now.Sub(last).Round(time.Second), wait.Round(time.Second))
	}
	if a.conc.lastNotify == nil {
		a.conc.lastNotify = map[core.ID]time.Time{}
	}
	a.conc.lastNotify[caller.ID] = now
	a.count(func(u *reportpb.Usage) { u.Agents.NotifiedYou++ })
	if !caller.Agent() {
		const who = "Concierge"
		a.ring(now, ringing{
			ping:  core.Ping{ID: core.CallerConcierge, Kind: core.PingMessage, Concierge: true, Title: who, Where: title, What: message},
			sound: notify.Message, custom: a.State.Settings.SoundMessage,
			toast: notify.Toast{ID: string(core.CallerConcierge), Title: who, Subtitle: title, Body: message},
		})
		return "Notified the user.", nil
	}
	who, where := a.agentPlace(ag)
	r := ringing{
		ping:  core.Ping{ID: core.ID("notify:" + string(ag.ID)), Kind: core.PingMessage, AgentID: ag.ID, Title: who, Where: joinNonEmpty(" · ", title, where), What: message},
		sound: notify.Message, custom: a.State.Settings.SoundMessage,
		toast: notify.Toast{ID: string(ag.ID), Title: who, Subtitle: title, Body: message},
	}
	a.ring(now, r)
	return "Notified the user.", nil
}

func joinNonEmpty(sep string, parts ...string) string {
	var kept []string
	for _, p := range parts {
		if p != "" {
			kept = append(kept, p)
		}
	}
	return strings.Join(kept, sep)
}

func plainLine(field, text string, max int) (string, error) {
	text = strings.ToValidUTF8(text, "")
	var b strings.Builder
	b.Grow(len(text))
	space := true
	var last rune
	for i := 0; i < len(text); {
		r, size := utf8.DecodeRuneInString(text[i:])
		i += size
		switch {
		case r == 0x1b:
			i += escapeLen(text[i:])
		case unicode.IsSpace(r):
			if !space {
				b.WriteByte(' ')
				space = true
			}
		case unicode.IsPrint(r) || joinsEmoji(r, last, text[i:]):
			b.WriteRune(r)
			space, last = false, r
		}
	}
	out := strings.TrimRight(b.String(), " ")
	if n := utf8.RuneCountInString(out); n > max {
		return "", fmt.Errorf("%s is %d characters; at most %d", field, n, max)
	}
	return out, nil
}

func joinsEmoji(r, last rune, rest string) bool {
	switch {
	case r == 0x200d:
		next, _ := utf8.DecodeRuneInString(rest)
		return emojiPart(last) && unicode.Is(unicode.So, next)
	case r >= 0xe0020 && r <= 0xe007f:
		return last == 0x1f3f4 || (last >= 0xe0020 && last <= 0xe007f)
	}
	return false
}

func emojiPart(r rune) bool {
	return unicode.Is(unicode.So, r) || unicode.Is(unicode.Sk, r) || r == 0xfe0f
}

func escapeLen(text string) int {
	if text == "" {
		return 0
	}
	switch text[0] {
	case '[':
		for i := 1; i < len(text); i++ {
			if text[i] >= 0x40 && text[i] <= 0x7e {
				return i + 1
			}
		}
		return len(text)
	case ']':
		for i := 1; i < len(text); i++ {
			switch {
			case text[i] == 0x07:
				return i + 1
			case text[i] == 0x1b && i+1 < len(text) && text[i+1] == '\\':
				return i + 2
			}
		}
		return len(text)
	}
	return 1
}
