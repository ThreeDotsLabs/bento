package core

import (
	"fmt"
	"slices"
	"strings"
)

type FeedbackRun struct {
	Posting bool
	Presses int
	Secret  *FeedbackSecret
	Allowed []string
	Failed  *FeedbackFailed
	Posted  *FeedbackIssueMade
}

type FeedbackSecret struct {
	Where, Shown, Fingerprint string
}

func (f FeedbackSecret) Words() (bold, rest string) {
	return f.Where + " looks like a key:", " " + f.Shown + ". It would be public."
}

type FeedbackWhy string

const (
	FeedbackUnanswered    FeedbackWhy = "unanswered"
	FeedbackSignInRefused FeedbackWhy = "sign-in"
	FeedbackCantOpen      FeedbackWhy = "cant-open"
	FeedbackNoAccess      FeedbackWhy = "no-access"
	FeedbackLimit         FeedbackWhy = "limit"
)

type FeedbackFailed struct {
	Why        FeedbackWhy
	Bold, Rest string
	Said       string
}

type FeedbackIssueMade struct {
	Number int
	URL    string
	Title  string
}

type PostFeedback struct{ Release string }

type FeedbackPostAsked struct {
	Title, Body string
	Parts       []FeedbackPart
	Allowed     []string
	Files       []PostedFile
}

type FeedbackPart struct {
	Where string
	Text  string
	Lines bool
}

type FeedbackSecretFound struct{ Secret FeedbackSecret }

type FeedbackNotASecret struct{ Fingerprint string }

type FeedbackPostFailed struct{ Failed FeedbackFailed }

type FeedbackDone struct{}

func (PostFeedback) isCommand()        {}
func (FeedbackSecretFound) isCommand() {}
func (FeedbackNotASecret) isCommand()  {}
func (FeedbackPostFailed) isCommand()  {}
func (FeedbackDone) isCommand()        {}
func (FeedbackPostAsked) isEvent()     {}

func (a *applier) applyFeedbackPost(cmd Command) error {
	run := &a.s.FeedbackRun
	switch c := cmd.(type) {
	case PostFeedback:
		d := a.s.Feedback
		switch {
		case run.Posting:
			run.Presses++
			return nil
		case d == nil || strings.TrimSpace(d.Title) == "":
			return ValidationError{"write a title first"}
		case run.Secret != nil:
			return ValidationError{"a key waits: edit it out or press Not a Secret"}
		}
		title, body := FeedbackIssue(d.withFiles(), c.Release)
		if bold, _ := FeedbackTooLong(title, body); bold != "" {
			return ValidationError{"the report is longer than GitHub takes"}
		}
		run.Posting, run.Presses, run.Failed, run.Posted = true, 0, nil, nil
		a.emit(FeedbackPostAsked{Title: title, Body: body, Parts: feedbackParts(d, c.Release), Allowed: slices.Clone(run.Allowed), Files: d.Files()})
	case FeedbackSecretFound:
		run.Posting, run.Secret = false, &c.Secret
	case FeedbackNotASecret:
		if !slices.Contains(run.Allowed, c.Fingerprint) {
			run.Allowed = append(run.Allowed, c.Fingerprint)
		}
		run.Secret = nil
	case FeedbackPostFailed:
		run.Posting, run.Failed = false, &c.Failed
	case FeedbackPosted:
		title := ""
		if d := a.s.Feedback; d != nil {
			title = strings.TrimSpace(d.Title)
		}
		*run = FeedbackRun{Posted: &FeedbackIssueMade{Number: c.Number, URL: c.URL, Title: title}}
		a.s.Feedback, a.s.FeedbackUndo = nil, nil
		if err := a.apply(RecordHistory{Entries: []HistoryEntry{{Stack: "feedback", Kind: PingMessage, At: a.now,
			Title: fmt.Sprintf("Posted #%d to %s", c.Number, FeedbackRepo), What: title, URL: c.URL, Seen: true}}}); err != nil {
			return err
		}
		a.emit(FeedbackChanged{})
	case FeedbackDone:
		*run = FeedbackRun{Allowed: run.Allowed}
		return a.closeFeedbackTab()
	default:
		return ErrUnknownCommand
	}
	return nil
}

func feedbackParts(d *FeedbackDraft, release string) []FeedbackPart {
	parts := []FeedbackPart{{Where: "the title", Text: d.Title}, {Where: "the description", Text: d.Text, Lines: true}}
	for _, r := range FeedbackRowsNow(d.Ticked(), d.Version, release) {
		if r.Long() {
			parts = append(parts, FeedbackPart{Where: r.Name, Text: r.Lines, Lines: true})
		} else {
			parts = append(parts, FeedbackPart{Where: r.Name, Text: r.Words})
		}
	}
	return parts
}

func FeedbackSecretWhere(p FeedbackPart, line int) string {
	if p.Lines && line > 0 {
		return fmt.Sprintf("Line %d of %s", line, p.Where)
	}
	return upperFirst(p.Where)
}

func FeedbackPublicWords(login string) (bold, rest string) {
	if login == "" {
		return "This will be public.", " Anyone can read it on GitHub, under your name there."
	}
	return "This will be public.", " Anyone can read it on GitHub, under your name there: " + login + "."
}
