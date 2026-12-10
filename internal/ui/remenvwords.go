package ui

import (
	"strings"

	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/unit"

	"github.com/ThreeDotsLabs/bento/internal/oswords"
	"github.com/ThreeDotsLabs/bento/internal/ui/codeview"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

type words []codeview.ProseSpan

func say(t string) codeview.ProseSpan {
	return codeview.ProseSpan{Font: theme.FontUI, Size: theme.TextSize, Color: theme.Text, Text: oswords.Say(t)}
}

func sayBold(t string) codeview.ProseSpan {
	s := say(t)
	s.Font = theme.FontUIBold
	return s
}

func sayGreen(t string) codeview.ProseSpan {
	s := sayBold(t)
	s.Color = uiview.SbGreen()
	return s
}

func sayPath(t string) codeview.ProseSpan {
	return codeview.ProseSpan{Font: theme.FontMono, Size: theme.TextSizeMono, Color: theme.Text, Text: t, Whole: true}
}

func noted(ws ...codeview.ProseSpan) words {
	out := make(words, len(ws))
	for i, s := range ws {
		s.Color = theme.TextDim
		s.Size = theme.TextSizeNote
		if s.Font == theme.FontMono {
			s.Size = theme.TextSizeSmall
		}
		out[i] = s
	}
	return out
}

func brightNames(text string, names []string) words {
	set := map[string]bool{}
	for _, n := range names {
		if n != "" {
			set[n] = true
		}
	}
	var out words
	cur := ""
	flush := func() {
		if cur != "" {
			out = append(out, noted(say(cur))...)
			cur = ""
		}
	}
	for i, w := range strings.Split(text, " ") {
		if i > 0 {
			cur += " "
		}
		name := strings.TrimRight(strings.TrimLeft(w, "("), ".,;:)")
		if name == "" || !set[name] {
			cur += w
			continue
		}
		at := strings.Index(w, name)
		cur += w[:at]
		flush()
		n := noted(say(name))[0]
		n.Color = theme.Text
		out = append(out, n)
		cur = w[at+len(name):]
	}
	flush()
	return out
}

func brightAfter(text string, names []string) words {
	var out words
	sentences := strings.SplitAfter(text, ". ")
	for _, sn := range sentences {
		lead, rest, ok := strings.Cut(sn, ": ")
		if !ok {
			out = append(out, noted(say(sn))...)
			continue
		}
		out = append(out, noted(say(lead+": "))...)
		out = append(out, brightNames(rest, names)...)
	}
	return out
}

func (u *UI) flow(ws ...codeview.ProseSpan) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		l := codeview.LayoutProse(gtx, u.Th.Shaper, ws, gtx.Constraints.Max.X, codeview.ProseLeading{})
		d := codeview.PaintProse(gtx, u.Th.Shaper, l)
		d.Size.X = max(d.Size.X, gtx.Constraints.Min.X)
		return d
	}
}

func (u *UI) named(name string, f font.Font, size unit.Sp, ink kit.Colour) layout.Widget {
	lead, dir, ok := strings.Cut(name, " ~/")
	t := say(lead)
	t.Font, t.Size, t.Color = f, size, ink
	if !ok {
		return u.flow(t)
	}
	t.Text += " "
	p := sayPath("~/" + dir)
	p.Size, p.Color = size, ink
	if f == theme.FontUIBold {
		p.Font = theme.FontMonoBold
	}
	return u.flow(t, p)
}
