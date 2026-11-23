package gitlab

import (
	"regexp"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/forge"
)

type systemNote struct {
	ID        string    `json:"id"`
	Body      string    `json:"body"`
	CreatedAt time.Time `json:"createdAt"`
	Author    *struct {
		Username string `json:"username"`
	} `json:"author"`
	Meta *struct {
		Action string `json:"action"`
	} `json:"systemNoteMetadata"`
}

var (
	titleChange  = regexp.MustCompile(`(?s)^changed title from \*\*(.*)\*\* to \*\*(.*)\*\*$`)
	diffMarks    = strings.NewReplacer("{-", "", "-}", "", "{+", "", "+}", "")
	branchChange = regexp.MustCompile("^changed target branch from `([^`]+)` to `([^`]+)`")
	mention      = regexp.MustCompile(`@([\w.\-]+)`)
)

func eventsOfNote(n systemNote) []forge.Event {
	if n.Meta == nil {
		return nil
	}
	e := forge.Event{At: n.CreatedAt}
	if n.Author != nil {
		e.Actor = n.Author.Username
	}
	body := strings.TrimSpace(n.Body)
	switch n.Meta.Action {
	case "reviewer":
		requested, _, _ := strings.Cut(body, "removed review request")
		_, names, ok := strings.Cut(requested, "requested review from ")
		if !ok {
			return nil
		}
		var out []forge.Event
		for _, m := range mention.FindAllStringSubmatch(names, -1) {
			r := e
			r.Kind, r.Detail = forge.EventReviewRequested, m[1]
			out = append(out, r)
		}
		return out
	case "title":
		switch {
		case strings.Contains(body, "**draft**"), strings.HasPrefix(body, "marked as a **Work In Progress**"):
			e.Kind = forge.EventConvertedToDraft
		case strings.Contains(body, "**ready**"), strings.HasPrefix(body, "unmarked as a **Work In Progress**"):
			e.Kind = forge.EventReadyForReview
		default:
			m := titleChange.FindStringSubmatch(body)
			if m == nil {
				return nil
			}
			e.Kind, e.Detail = forge.EventRenamed, diffMarks.Replace(m[1])+" → "+diffMarks.Replace(m[2])
		}
		return []forge.Event{e}
	case "branch":
		m := branchChange.FindStringSubmatch(body)
		if m == nil {
			return nil
		}
		e.Kind, e.Detail = forge.EventBaseChanged, m[1]+" → "+m[2]
		return []forge.Event{e}
	}
	return nil
}

type stateEvent struct {
	State     string    `json:"state"`
	CreatedAt time.Time `json:"created_at"`
	User      *struct {
		Username string `json:"username"`
	} `json:"user"`
}

func eventOfState(s stateEvent) (forge.Event, bool) {
	e := forge.Event{At: s.CreatedAt}
	if s.User != nil {
		e.Actor = s.User.Username
	}
	switch s.State {
	case "merged":
		e.Kind = forge.EventMerged
	case "closed":
		e.Kind = forge.EventClosed
	case "reopened":
		e.Kind = forge.EventReopened
	default:
		return forge.Event{}, false
	}
	return e, true
}

type labelEvent struct {
	Action    string    `json:"action"`
	CreatedAt time.Time `json:"createdAt"`
	User      *struct {
		Username string `json:"username"`
	} `json:"user"`
	Label *struct {
		Title string `json:"title"`
	} `json:"label"`
}

func eventOfLabel(l labelEvent) (forge.Event, bool) {
	if l.Action != "ADD" || l.Label == nil {
		return forge.Event{}, false
	}
	e := forge.Event{Kind: forge.EventLabeled, At: l.CreatedAt, Detail: l.Label.Title}
	if l.User != nil {
		e.Actor = l.User.Username
	}
	return e, true
}
