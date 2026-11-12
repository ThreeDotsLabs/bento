package core

import (
	"fmt"
	"strconv"
	"strings"
)

const (
	KindShipReply ApprovalKind = "ship_reply"
	RefReply                   = "reply"
)

type ShipReply struct {
	Index                       int
	Kind                        ApprovalKind
	Number                      int
	Thread                      string
	Resolve                     bool
	ReplyTo, Quote, QuoteAuthor string
	Body                        string
	Title, Detail               string
	Off                         bool
	Context                     PostContext
}

func (r ShipReply) PostedKey() string   { return fmt.Sprintf("reply.%d", r.Index) }
func (r ShipReply) ResolvedKey() string { return r.PostedKey() + ".resolved" }

func ShipReplyKey(i int, field string) string { return fmt.Sprintf("reply.%d.%s", i, field) }

func ShipReplyParams(rows []ApprovalItem) (map[string]string, []string) {
	p := map[string]string{"count": strconv.Itoa(len(rows))}
	var editable []string
	for i, r := range rows {
		kind := "comment"
		if r.Kind == KindReply {
			kind = "thread"
		}
		set := func(field, v string) {
			if v != "" {
				p[ShipReplyKey(i, field)] = v
			}
		}
		set("kind", kind)
		set("number", r.Param("number"))
		set("thread", r.Param("thread"))
		set("resolve", r.Param("resolve"))
		set("reply_to", r.Param(CommentParamReplyTo))
		set("quote", r.Param(CommentParamQuote))
		set("quote_author", r.Param(CommentParamQuoteAuthor))
		set("body", r.Param("body"))
		set("title", r.Title)
		set("detail", r.Detail)
		for _, k := range postParams {
			set(k, r.Param(k))
		}
		if p[CommentParamRepo] == "" {
			p[CommentParamRepo] = r.Param(CommentParamRepo)
		}
		if p["space"] == "" {
			p["space"] = r.Param("space")
		}
		editable = append(editable, ShipReplyKey(i, "body"), ShipReplyKey(i, "off"))
		if kind == "thread" {
			editable = append(editable, ShipReplyKey(i, "resolve"))
		}
	}
	return p, editable
}

func (it ApprovalItem) ShipReplies() []ShipReply {
	n, _ := strconv.Atoi(it.Param("count"))
	out := make([]ShipReply, 0, n)
	for i := range n {
		get := func(field string) string { return it.Param(ShipReplyKey(i, field)) }
		r := ShipReply{Index: i, Kind: KindComment, Thread: get("thread"), Resolve: get("resolve") == "true",
			ReplyTo: get("reply_to"), Quote: get("quote"), QuoteAuthor: get("quote_author"), Body: get("body"),
			Title: get("title"), Detail: get("detail"), Off: get("off") == "true"}
		if get("kind") == "thread" {
			r.Kind = KindReply
		}
		r.Context = PostContextOf(get)
		r.Number, _ = strconv.Atoi(get("number"))
		out = append(out, r)
	}
	return out
}

func (it ApprovalItem) ShipReplyCounts() (posts, resolves int) {
	for _, r := range it.ShipReplies() {
		if r.Off {
			continue
		}
		posts++
		if r.Kind == KindReply && r.Resolve {
			resolves++
		}
	}
	return posts, resolves
}

func (it ApprovalItem) ShipReplyWords() string {
	posts, resolves := it.ShipReplyCounts()
	if posts == 0 {
		return ""
	}
	w := "post " + countOf(posts, "reply", "replies")
	if resolves > 0 {
		w += " and resolve " + countOf(resolves, "thread", "threads")
	}
	return w
}

func countOf(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return strconv.Itoa(n) + " " + many
}

func (it ApprovalItem) ShipReplyNumber() int {
	n := 0
	for _, r := range it.ShipReplies() {
		switch {
		case n == 0:
			n = r.Number
		case r.Number != n:
			return 0
		}
	}
	return n
}

func (r ShipReply) HasShaHolder() bool { return strings.Contains(r.Body, ShaHolder) }
