package core

import (
	"slices"
	"time"
)

const StarRepo = "ThreeDotsLabs/bento"

const (
	StarAskDaysUsed      = 7
	StarAskSinceFirst    = 14 * 24 * time.Hour
	StarAskAgainAfter    = 30 * 24 * time.Hour
	StarAskAgainDaysUsed = 5
	StarAskTimes         = 2
	StarAskAfterTrouble  = time.Hour
)

type StarAnswer string

const (
	StarAnswerNone    StarAnswer = ""
	StarAnswerStarred StarAnswer = "starred"
	StarAnswerOpened  StarAnswer = "opened"
	StarAnswerAlready StarAnswer = "already"
	StarAnswerLater   StarAnswer = "later"
	StarAnswerNo      StarAnswer = "no"
)

type StarAsk struct {
	FirstDay      string      `json:"firstDay,omitempty"`
	LastDay       string      `json:"lastDay,omitempty"`
	DaysUsed      int         `json:"daysUsed,omitempty"`
	Asked         []time.Time `json:"asked,omitempty"`
	DaysUsedAtAsk int         `json:"daysUsedAtAsk,omitempty"`
	Answer        StarAnswer  `json:"answer,omitempty"`
	AnsweredAt    time.Time   `json:"answeredAt,omitzero"`
	Off           bool        `json:"off,omitempty"`
	Trouble       time.Time   `json:"trouble,omitzero"`
}

func starDay(t time.Time) string { return t.Format("2006-01-02") }

func (a *StarAsk) Used(t time.Time) {
	d := starDay(t)
	if d == a.LastDay {
		return
	}
	if a.FirstDay == "" {
		a.FirstDay = d
	}
	a.LastDay = d
	a.DaysUsed++
}

func (a StarAsk) Ended() bool {
	if a.Off || len(a.Asked) >= StarAskTimes {
		return true
	}
	switch a.Answer {
	case StarAnswerStarred, StarAnswerOpened, StarAnswerAlready, StarAnswerNo:
		return true
	}
	return false
}

func (a StarAsk) Due(now time.Time) bool {
	if a.Ended() || a.FirstDay == "" {
		return false
	}
	if !a.Trouble.IsZero() && now.Sub(a.Trouble) < StarAskAfterTrouble {
		return false
	}
	if len(a.Asked) == 0 {
		first, err := time.ParseInLocation("2006-01-02", a.FirstDay, now.Location())
		if err != nil {
			return false
		}
		return a.DaysUsed >= StarAskDaysUsed && now.Sub(first) >= StarAskSinceFirst
	}
	last := a.Asked[len(a.Asked)-1]
	return now.Sub(last) >= StarAskAgainAfter && a.DaysUsed-a.DaysUsedAtAsk >= StarAskAgainDaysUsed
}

const (
	StarAskKind  = "star-ask"
	StarDoneKind = "star-done"
)

const KindStarBento ApprovalKind = "star_bento"

const StarParamLogin = "login"

const StarRepoURL = "https://github.com/" + StarRepo

type AskForStar struct{}

type OfferStarAsk struct{ Notice Notice }

type ShowStarAsk struct{}

type (
	StarBento   struct{}
	UnstarBento struct{}
)

type StarAnswered struct{ Answer StarAnswer }

type OpenStarPage struct{}

type SetStarAskOff struct{ Off bool }

type StarTrouble struct{}

func (AskForStar) isCommand()    {}
func (OfferStarAsk) isCommand()  {}
func (ShowStarAsk) isCommand()   {}
func (StarBento) isCommand()     {}
func (UnstarBento) isCommand()   {}
func (StarAnswered) isCommand()  {}
func (OpenStarPage) isCommand()  {}
func (SetStarAskOff) isCommand() {}
func (StarTrouble) isCommand()   {}

type (
	StarAskRequested  struct{}
	StarRequested     struct{}
	UnstarRequested   struct{}
	StarAskShown      struct{}
	StarAnsweredEvent struct{ Answer StarAnswer }
)

func (StarAskRequested) isEvent()  {}
func (StarRequested) isEvent()     {}
func (UnstarRequested) isEvent()   {}
func (StarAskShown) isEvent()      {}
func (StarAnsweredEvent) isEvent() {}

func (a *applier) starAskAnswered() {
	a.s.StarOffer = nil
	if slices.ContainsFunc(a.s.Notices, func(n Notice) bool { return n.Suggestion == SuggestStarAsk }) {
		a.markSuggestion(SuggestStarAsk, func(m *SuggestionMark) { m.Acted = a.now })
		a.dropSuggestionNotice(SuggestStarAsk)
	}
}

func (a *applier) applyStarAsk(cmd Command) error {
	ask := &a.s.Settings.StarAsk
	switch c := cmd.(type) {
	case AskForStar:
		a.emit(StarAskRequested{})
	case OfferStarAsk:
		n := c.Notice
		n.Kind = StarAskKind
		n.Suggestion = SuggestStarAsk
		a.s.StarOffer = &n
		a.s.StarOfferDay = starDay(a.now)
	case ShowStarAsk:
		offer := a.s.StarOffer
		a.s.StarOffer = nil
		if offer == nil || a.s.StarOfferDay != starDay(a.now) || !ask.Due(a.now) || !a.s.SuggestionMayShow(SuggestStarAsk) {
			return nil
		}
		ask.Asked = append(ask.Asked, a.now)
		ask.DaysUsedAtAsk = ask.DaysUsed
		a.emit(SettingsChanged{})
		a.emit(StarAskShown{})
		return a.apply(AddNotice{Notice: *offer})
	case StarBento:
		a.emit(StarRequested{})
	case UnstarBento:
		a.emit(UnstarRequested{})
	case StarAnswered:
		a.starAskAnswered()
		ask.Answer, ask.AnsweredAt = c.Answer, a.now
		a.emit(SettingsChanged{})
		a.emit(StarAnsweredEvent{c.Answer})
	case OpenStarPage:
		a.starAskAnswered()
		ask.Answer, ask.AnsweredAt = StarAnswerOpened, a.now
		a.emit(SettingsChanged{})
		a.emit(StarAnsweredEvent{StarAnswerOpened})
		a.emit(OpenURLRequested{StarRepoURL})
	case SetStarAskOff:
		ask.Off = c.Off
		a.ownSwitchMoved(SuggestStarAsk)
		if !c.Off && ask.Answer == StarAnswerNo {
			ask.Answer = StarAnswerNone
		}
		a.emit(SettingsChanged{})
	case StarTrouble:
		ask.Trouble = a.now
	default:
		return ErrUnknownCommand
	}
	return nil
}
