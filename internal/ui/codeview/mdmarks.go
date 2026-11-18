package codeview

import (
	"gioui.org/layout"
	"github.com/ThreeDotsLabs/bento/internal/gitdiff"
	"github.com/ThreeDotsLabs/bento/internal/markdown"
)

type inlineMark uint8

const (
	markNone inlineMark = iota
	MarkDel
	MarkAdd
	MarkStrike
)

type MarkedInline struct {
	markdown.Inline
	Mark inlineMark
}

func SplitMarks(in []markdown.Inline, spans []gitdiff.Span, mark inlineMark) []MarkedInline {
	out := make([]MarkedInline, 0, len(in)+2*len(spans))
	at := 0
	for _, x := range in {
		end := at + len(x.Text)
		cut := at
		for _, sp := range spans {
			if sp.End <= cut || sp.Start >= end {
				continue
			}
			if s := max(sp.Start, cut); s > cut {
				out = appendRun(out, x, x.Text[cut-at:s-at], markNone)
				cut = s
			}
			e := min(sp.End, end)
			out = appendRun(out, x, x.Text[cut-at:e-at], mark)
			cut = e
		}
		if cut < end {
			out = appendRun(out, x, x.Text[cut-at:], markNone)
		}
		at = end
	}
	return out
}

func appendRun(out []MarkedInline, style markdown.Inline, text string, mark inlineMark) []MarkedInline {
	if text == "" {
		return out
	}
	style.Text = text
	return append(out, MarkedInline{Inline: style, Mark: mark})
}

func TrackChanges(old []markdown.Inline, oldSpans []gitdiff.Span, neu []markdown.Inline, newSpans []gitdiff.Span) []MarkedInline {
	op, np := SplitMarks(old, oldSpans, MarkStrike), SplitMarks(neu, newSpans, MarkAdd)
	out := make([]MarkedInline, 0, len(op)+len(np))
	i, j, oi, nj := 0, 0, 0, 0
	for i < len(op) || j < len(np) {
		switch {
		case i < len(op) && op[i].Mark != markNone:
			out = appendRun(out, op[i].Inline, op[i].Text[oi:], MarkStrike)
			i, oi = i+1, 0
		case j < len(np) && np[j].Mark != markNone:
			out = appendRun(out, np[j].Inline, np[j].Text[nj:], MarkAdd)
			j, nj = j+1, 0
		case j >= len(np):
			out = appendRun(out, op[i].Inline, op[i].Text[oi:], markNone)
			i, oi = i+1, 0
		case i >= len(op):
			out = appendRun(out, np[j].Inline, np[j].Text[nj:], markNone)
			j, nj = j+1, 0
		default:
			n := min(len(op[i].Text)-oi, len(np[j].Text)-nj)
			out = appendRun(out, np[j].Inline, np[j].Text[nj:nj+n], markNone)
			oi, nj = oi+n, nj+n
			if oi == len(op[i].Text) {
				i, oi = i+1, 0
			}
			if nj == len(np[j].Text) {
				j, nj = j+1, 0
			}
		}
	}
	return out
}

func unmarked(in []markdown.Inline) []MarkedInline {
	out := make([]MarkedInline, len(in))
	for i, x := range in {
		out[i] = MarkedInline{Inline: x}
	}
	return out
}

func inlinesOf(parts []MarkedInline) []markdown.Inline {
	out := make([]markdown.Inline, len(parts))
	for i, p := range parts {
		out[i] = p.Inline
	}
	return out
}

func (u *CodeView) mdMarkedText(gtx layout.Context, id string, parts []MarkedInline, run MdSetting, open func(string)) layout.Dimensions {
	return u.mdProse(gtx, id, parts, run, open)
}
