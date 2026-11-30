package core

import (
	"encoding/json"
	"strconv"
	"strings"
	"time"
)

const (
	postParamPath          = "path"
	postParamLine          = "line"
	postParamAnswers       = "answers"
	postParamAnswersAuthor = "answers_author"
	postParamAnswersAt     = "answers_at"
	postParamCode          = "code"
	postParamThreadURL     = "thread_url"
	postParamOnTitle       = "on_title"
	postParamOnRefs        = "on_refs"
	postParamOnURL         = "on_url"
	postParamOnIssue       = "on_issue"
	postParamOnState       = "on_state"
	postParamOnAuthor      = "on_author"
	postParamLast          = "last"
)

var postParams = []string{postParamPath, postParamLine, postParamAnswers, postParamAnswersAuthor, postParamAnswersAt,
	postParamCode, postParamThreadURL, postParamOnTitle, postParamOnRefs, postParamOnURL, postParamOnIssue, postParamOnState,
	postParamOnAuthor, postParamLast}

type PostComment struct {
	Author string    `json:"author"`
	At     time.Time `json:"at,omitzero"`
	Body   string    `json:"body"`
}

const postLastComments = 3

type CodeLine struct {
	No   int
	Text string
}

type PostContext struct {
	Path                   string
	Line                   int
	Answers, AnswersAuthor string
	AnswersAt              time.Time
	Code                   []CodeLine
	ThreadURL              string
	OnTitle, OnRefs, OnURL string
	OnIssue                bool
	OnState                string
	OnAuthor               string
	Last                   []PostComment
}

func (c PostContext) Put(p map[string]string) {
	set := func(k, v string) {
		if v != "" {
			p[k] = v
		}
	}
	set(postParamPath, c.Path)
	if c.Line > 0 {
		set(postParamLine, strconv.Itoa(c.Line))
	}
	set(postParamAnswers, c.Answers)
	set(postParamAnswersAuthor, c.AnswersAuthor)
	if !c.AnswersAt.IsZero() {
		set(postParamAnswersAt, c.AnswersAt.UTC().Format(time.RFC3339))
	}
	set(postParamCode, codeText(c.Code))
	set(postParamThreadURL, c.ThreadURL)
	set(postParamOnTitle, c.OnTitle)
	set(postParamOnRefs, c.OnRefs)
	set(postParamOnURL, c.OnURL)
	if c.OnIssue {
		set(postParamOnIssue, "true")
	}
	set(postParamOnState, c.OnState)
	set(postParamOnAuthor, c.OnAuthor)
	if len(c.Last) > 0 {
		last := c.Last[max(len(c.Last)-postLastComments, 0):]
		if b, err := json.Marshal(last); err == nil {
			p[postParamLast] = string(b)
		}
	}
}

func PostContextOf(param func(string) string) PostContext {
	c := PostContext{Path: param(postParamPath), Answers: param(postParamAnswers), AnswersAuthor: param(postParamAnswersAuthor),
		ThreadURL: param(postParamThreadURL), OnTitle: param(postParamOnTitle), OnRefs: param(postParamOnRefs), OnURL: param(postParamOnURL),
		OnIssue: param(postParamOnIssue) == "true", OnState: param(postParamOnState), OnAuthor: param(postParamOnAuthor)}
	if last := param(postParamLast); last != "" {
		_ = json.Unmarshal([]byte(last), &c.Last)
	}
	c.Line, _ = strconv.Atoi(param(postParamLine))
	c.AnswersAt, _ = time.Parse(time.RFC3339, param(postParamAnswersAt))
	c.Code = codeLines(param(postParamCode))
	return c
}

func codeText(lines []CodeLine) string {
	code := make([]string, 0, len(lines))
	for _, l := range lines {
		code = append(code, strconv.Itoa(l.No)+"\t"+l.Text)
	}
	return strings.Join(code, "\n")
}

func codeLines(code string) []CodeLine {
	if code == "" {
		return nil
	}
	var out []CodeLine
	for _, l := range strings.Split(code, "\n") {
		no, text, _ := strings.Cut(l, "\t")
		n, _ := strconv.Atoi(no)
		out = append(out, CodeLine{No: n, Text: text})
	}
	return out
}

func (c PostContext) Where() string {
	if c.Path == "" || c.Line <= 0 {
		return c.Path
	}
	return c.Path + ":" + strconv.Itoa(c.Line)
}

func (c ApprovalCard) Posts() bool {
	if len(c.Items) == 0 {
		return false
	}
	for _, it := range c.Items {
		if it.Kind != KindReply && it.Kind != KindComment {
			return false
		}
	}
	return true
}

func (c ApprovalCard) PostsSummary() string {
	type on struct {
		ref               string
		replies, comments int
	}
	var ons []on
	for _, it := range c.Items {
		n, _ := strconv.Atoi(it.Param("number"))
		r := it.PRWords().Ref(n)
		if PostContextOf(it.Param).OnIssue {
			r = GitHubPRWords.Ref(n)
		}
		i := -1
		for j := range ons {
			if ons[j].ref == r {
				i = j
			}
		}
		if i < 0 {
			ons = append(ons, on{ref: r})
			i = len(ons) - 1
		}
		if it.Kind == KindReply || it.Param(CommentParamReplyTo) != "" {
			ons[i].replies++
		} else {
			ons[i].comments++
		}
	}
	var parts []string
	for _, o := range ons {
		if o.replies > 0 {
			parts = append(parts, countOf(o.replies, "reply", "replies")+" on "+o.ref)
		}
		if o.comments > 0 {
			parts = append(parts, countOf(o.comments, "comment", "comments")+" on "+o.ref)
		}
	}
	return strings.Join(parts, ", ")
}

func (c ApprovalCard) postsActionWords() []string {
	replies, comments := 0, 0
	for _, it := range c.Items {
		switch {
		case it.Off, it.Result == ResultDone:
		case it.Kind == KindReply || it.Param(CommentParamReplyTo) != "":
			replies++
		default:
			comments++
		}
	}
	var words []string
	if replies > 0 {
		words = append(words, KindReply.Verb(replies))
	}
	if comments > 0 {
		words = append(words, KindComment.Verb(comments))
	}
	return words
}
