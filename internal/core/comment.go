package core

import (
	"fmt"
	"strings"
)

const (
	CommentParamRepo        = "repo"
	CommentParamReplyTo     = "reply_to"
	CommentParamQuote       = "quote"
	CommentParamQuoteAuthor = "quote_author"
	CommentParamOn          = "on"
	ReviewParamEvent        = "event"
	ReviewParamComments     = "comments"
)

func OpenedPR(w PRWords) string { return "the " + w.PR() + " above" }

var ReviewEvents = []struct{ Event, Words string }{
	{"COMMENT", "Comment"}, {"REQUEST_CHANGES", "Request changes"}, {"APPROVE", "Approve"},
}

func ReviewEventWords(event string) string {
	for _, e := range ReviewEvents {
		if e.Event == event {
			return e.Words
		}
	}
	return ""
}

func ReviewCommentKey(i int, field string) string { return fmt.Sprintf("comment.%d.%s", i, field) }

func ReviewCommentCode(it ApprovalItem, i int) []CodeLine {
	return codeLines(it.Param(ReviewCommentKey(i, "code")))
}

func PutReviewCommentCode(p map[string]string, i int, lines []CodeLine) {
	if len(lines) > 0 {
		p[ReviewCommentKey(i, "code")] = codeText(lines)
	}
}

func ReviewOfOwn(it ApprovalItem, login string) bool {
	author := PostContextOf(it.Param).OnAuthor
	return login != "" && strings.EqualFold(author, login)
}

func QuotedReply(quote, body string) string {
	lines := strings.Split(strings.TrimSpace(strings.ReplaceAll(quote, "\r\n", "\n")), "\n")
	for i, l := range lines {
		lines[i] = strings.TrimRight("> "+l, " ")
	}
	return strings.Join(lines, "\n") + "\n\n" + strings.TrimSpace(body)
}

const ShaHolder = "<sha>"

func FillSha(body, sha string) string {
	if len(sha) > 7 {
		sha = sha[:7]
	}
	return strings.ReplaceAll(body, ShaHolder, sha)
}
