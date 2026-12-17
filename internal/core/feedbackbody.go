package core

import (
	"fmt"
	"net/url"
	"path"
	"strings"
	"time"
	"unicode/utf8"
)

func FeedbackIssue(d *FeedbackDraft, release string) (title, body string) {
	title = strings.TrimSpace(d.Title)
	var b strings.Builder
	b.WriteString(strings.TrimRight(d.Text, " \n"))
	rows := FeedbackRowsNow(d.Ticked(), d.Version, release)
	if len(rows) == 0 {
		return title, strings.TrimLeft(b.String(), "\n")
	}
	if b.Len() > 0 {
		b.WriteString("\n\n")
	}
	b.WriteString("---\n")
	var short, long []FeedbackRow
	for _, r := range rows {
		if r.Long() {
			long = append(long, r)
		} else {
			short = append(short, r)
		}
	}
	if len(short) > 0 {
		b.WriteString("\n<table>\n")
		for _, r := range short {
			fmt.Fprintf(&b, "<tr><td>%s</td><td>%s</td></tr>\n", htmlText(issueRowName(r)), htmlText(r.Words))
		}
		b.WriteString("</table>\n")
	}
	for _, r := range long {
		summary := r.Name
		if r.Words != "" {
			summary += ": " + r.Words
		}
		fence := codeFence(r.Lines)
		fmt.Fprintf(&b, "\n<details>\n<summary>%s</summary>\n\n%s\n%s\n%s\n\n</details>\n", htmlText(summary), fence, strings.TrimRight(r.Lines, "\n"), fence)
	}
	fmt.Fprintf(&b, "\n<sub>Shared from bento › Share Feedback, %s</sub>\n", d.Place.words())
	return title, b.String()
}

func issueRowName(r FeedbackRow) string {
	if r.Kind == FeedbackRowSystem {
		return "bento"
	}
	return r.Name
}

func (p FeedbackPlace) words() string {
	switch p.From {
	case FeedbackFromHelp:
		return "opened from Help"
	case FeedbackFromIcon:
		return "opened from the title bar"
	case FeedbackFromSearch:
		return "opened from Search"
	case FeedbackFromFailure:
		if w := p.Failure.Words(); w != "" {
			return "opened on a failure: " + w
		}
		return "opened on a failure"
	case FeedbackFromAgent:
		if p.Agent != "" {
			return "drafted by an agent (" + p.Agent.Display() + ")"
		}
		return "drafted by an agent"
	case FeedbackFromBeta:
		return "opened from a Beta mark"
	case FeedbackFromWindow:
		return "opened when the window couldn't be drawn"
	case FeedbackFromKey:
		return "opened by its key"
	}
	return "opened by hand"
}

func htmlText(s string) string {
	return strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;").Replace(joined(s))
}

func codeFence(s string) string {
	most, run := 0, 0
	for _, r := range s {
		if r == '`' {
			run++
			most = max(most, run)
		} else {
			run = 0
		}
	}
	return strings.Repeat("`", max(3, most+1))
}

func FeedbackTooLong(title, body string) (bold, rest string) {
	if n := utf8.RuneCountInString(title); n > FeedbackTitleMax {
		return fmt.Sprintf("The title has %s of %s characters:", thousands(n), thousands(FeedbackTitleMax)), fmt.Sprintf(" GitHub takes no longer one. Cut %s.", thousands(n-FeedbackTitleMax))
	}
	n := utf8.RuneCountInString(body)
	if n <= FeedbackBodyMax {
		return "", ""
	}
	return fmt.Sprintf("%s of %s characters:", thousands(n), thousands(FeedbackBodyMax)),
		fmt.Sprintf(" GitHub takes no more in one issue. Cut %s, or add the long part as a file on GitHub after posting.", thousands(n-FeedbackBodyMax))
}

func FeedbackTextWith(text string, files []PostedFile) string {
	var b strings.Builder
	b.WriteString(strings.TrimRight(text, " \n"))
	for _, f := range files {
		if b.Len() > 0 {
			b.WriteString("\n\n")
		}
		fmt.Fprintf(&b, "![%s](%s)", strings.TrimSuffix(f.Name, path.Ext(f.Name)), f.Name)
	}
	return b.String()
}

type FeedbackLink struct {
	URL       string
	Clipboard string
}

const FeedbackNewIssueURL = "https://github.com/" + FeedbackRepo + "/issues/new"

func FeedbackLinkOf(title, body string) FeedbackLink {
	link := func(body string) string {
		var q []string
		if title != "" {
			q = append(q, "title="+url.QueryEscape(title))
		}
		if body != "" {
			q = append(q, "body="+url.QueryEscape(body))
		}
		if len(q) == 0 {
			return FeedbackNewIssueURL
		}
		return FeedbackNewIssueURL + "?" + strings.Join(q, "&")
	}
	if full := link(body); len(feedbackLoginURL(full)) <= FeedbackLoginMax {
		return FeedbackLink{URL: full}
	}
	return FeedbackLink{URL: link(""), Clipboard: body}
}

func feedbackLoginURL(link string) string {
	return "https://github.com/login?return_to=" + url.QueryEscape(link)
}

func FeedbackIssuesURL(login string) string {
	return "https://github.com/" + FeedbackRepo + "/issues?q=" + url.QueryEscape("is:issue author:"+login)
}

func FeedbackIssuesLabel(login string) string {
	if login == "" {
		return "Issues on GitHub ↗"
	}
	return "Issues by " + login + " on GitHub ↗"
}

const (
	FeedbackSearchFrom   = 4
	FeedbackSearchPause  = 700 * time.Millisecond
	FeedbackSearchChange = 3
	FeedbackSearchFloor  = 4 * time.Second
)

type FeedbackSearched struct {
	Title string
	At    time.Time
}

func FeedbackSearchDue(now, typed time.Time, title string, last FeedbackSearched) (due bool, wake time.Time) {
	t := strings.TrimSpace(title)
	if utf8.RuneCountInString(t) < FeedbackSearchFrom {
		return false, time.Time{}
	}
	if last.Title != "" && EditDistance(t, last.Title) < FeedbackSearchChange {
		return false, time.Time{}
	}
	at := typed.Add(FeedbackSearchPause)
	if !last.At.IsZero() {
		if floor := last.At.Add(FeedbackSearchFloor); floor.After(at) {
			at = floor
		}
	}
	if now.Before(at) {
		return false, at
	}
	return true, time.Time{}
}

func EditDistance(a, b string) int {
	ra, rb := []rune(a), []rune(b)
	prev := make([]int, len(rb)+1)
	cur := make([]int, len(rb)+1)
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(ra); i++ {
		cur[0] = i
		for j := 1; j <= len(rb); j++ {
			cost := 1
			if ra[i-1] == rb[j-1] {
				cost = 0
			}
			cur[j] = min(prev[j]+1, cur[j-1]+1, prev[j-1]+cost)
		}
		prev, cur = cur, prev
	}
	return prev[len(rb)]
}
