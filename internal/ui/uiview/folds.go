package uiview

import (
	"fmt"
	"image"
	"path"
	"slices"
	"sort"
	"strings"

	"gioui.org/layout"
	"gioui.org/op"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/review"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
)

type FoldPlan struct {
	Copies map[string][]string
	Folded map[review.Rule][]string
	Out    map[string]bool
}

func PlanFolds(paths []string, scores map[string]review.Score) FoldPlan {
	p := FoldPlan{Copies: map[string][]string{}, Folded: map[review.Rule][]string{}, Out: map[string]bool{}}
	for _, f := range paths {
		sc, ok := scores[f]
		switch {
		case !ok:
		case sc.Fold == review.RuleIdentical && sc.CopyOf != "":
			p.Copies[sc.CopyOf] = append(p.Copies[sc.CopyOf], f)
			p.Out[f] = true
		case sc.Fold != "":
			p.Folded[sc.Fold] = append(p.Folded[sc.Fold], f)
			p.Out[f] = true
		}
	}
	return p
}

func (p FoldPlan) FoldedPaths() []string {
	var out []string
	for _, r := range review.Rules {
		out = append(out, p.Folded[r]...)
	}
	return out
}

func AutoReviewed(sc review.Score, s core.ReviewSettings) bool {
	return sc.Fold != "" && !s.FoldedNotReviewed
}

func FileTag(sc review.Score, inPlace bool) (string, bool) {
	switch {
	case sc.Copies > 0 && sc.Fold == "" && !inPlace && len(sc.Lowered) == 0:
		return "+" + kit.Plural(sc.Copies, "copy", "copies"), true
	case sc.Fold == review.RuleIdentical && inPlace:
		return "= " + ShortPath(sc.CopyOf, 40), false
	case sc.Fold != "" && inPlace:
		return sc.Fold.Tag(), false
	}
	var tags []string
	for _, r := range sc.Lowered {
		if r == review.RuleIdentical {
			tags = append(tags, "= "+ShortPath(sc.CopyOf, 30))
			continue
		}
		tags = append(tags, r.Tag())
	}
	return strings.Join(tags, " · "), false
}

func ShortPath(p string, max int) string {
	if len(p) <= max {
		return p
	}
	parts := strings.Split(p, "/")
	if len(parts) < 3 {
		return "…" + p[len(p)-max+1:]
	}
	tail := parts[len(parts)-1]
	for i := len(parts) - 2; i > 0 && len(parts[i])+len(tail)+len(parts[0])+5 <= max; i-- {
		tail = parts[i] + "/" + tail
	}
	return parts[0] + "/…/" + tail
}

func MadeOf(rule review.Rule, paths []string, scores map[string]review.Score) string {
	counts := map[string]int{}
	for _, p := range paths {
		k := ""
		switch rule {
		case review.RuleGenerated:
			why := scores[p].Why
			if h, ok := strings.CutPrefix(why, "header "); ok {
				k = review.Generator(h)
			}
			if g, ok := strings.CutPrefix(why, "pattern "); ok && k == "" {
				k, _, _ = strings.Cut(g, " (")
			}
		case review.RuleLock:
			k = path.Base(p)
		case review.RuleVendored:
			if g, ok := strings.CutPrefix(scores[p].Why, "pattern "); ok {
				k, _, _ = strings.Cut(g, " (")
			}
		case review.RuleBinary:
			k = path.Ext(p)
		case review.RuleSymlink:
			k = path.Base(path.Dir(p))
		}
		if k != "" {
			counts[k]++
		}
	}
	keys := make([]string, 0, len(counts))
	for k := range counts {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool {
		if counts[keys[i]] != counts[keys[j]] {
			return counts[keys[i]] > counts[keys[j]]
		}
		return keys[i] < keys[j]
	})
	switch len(keys) {
	case 0:
		return ""
	case 1:
		return keys[0]
	}
	var parts []string
	for _, k := range keys[:min(2, len(keys))] {
		parts = append(parts, k+": "+kit.Plural(counts[k], "file", "files"))
	}
	return strings.Join(parts, " · ")
}

const CopyRows = 2

func CopiesLabel(n int, first string) string {
	return fmt.Sprintf("%s, reviewed with %s", kit.Plural(n, "identical change", "identical changes"), path.Base(first))
}

func (p FoldPlan) WithCopies(paths []string) []string {
	out := slices.Clone(paths)
	for _, f := range paths {
		out = append(out, p.Copies[f]...)
	}
	return out
}

func LabelThen(gtx layout.Context, label layout.Widget, after ...layout.Widget) layout.Dimensions {
	return labelThen(gtx, false, label, after...)
}

func LabelThenOnBaseline(gtx layout.Context, label layout.Widget, after ...layout.Widget) layout.Dimensions {
	return labelThen(gtx, true, label, after...)
}

func labelThen(gtx layout.Context, onBaseline bool, label layout.Widget, after ...layout.Widget) layout.Dimensions {
	width := gtx.Constraints.Max.X
	cgtx := gtx
	cgtx.Constraints.Min = image.Point{}
	total := 0
	for _, w := range after {
		m := op.Record(gtx.Ops)
		total += w(cgtx).Size.X
		m.Stop()
	}
	lgtx := cgtx
	lgtx.Constraints.Max.X = max(width-total, width*30/100)
	m := op.Record(gtx.Ops)
	ld := label(lgtx)
	lcall := m.Stop()
	type placed struct {
		call     op.CallOp
		size     image.Point
		x        int
		baseline int
	}
	var items []placed
	x := ld.Size.X
	for _, w := range after {
		room := width - x
		if room < gtx.Dp(16) {
			break
		}
		agtx := cgtx
		agtx.Constraints.Max.X = room
		m := op.Record(gtx.Ops)
		d := w(agtx)
		call := m.Stop()
		if d.Size.X > room {
			break
		}
		items = append(items, placed{call, d.Size, x, d.Baseline})
		x += d.Size.X
	}
	h := ld.Size.Y
	for _, it := range items {
		h = max(h, it.size.Y)
	}
	put := func(call op.CallOp, x int, size image.Point) {
		st := op.Offset(image.Pt(x, (h-size.Y)/2)).Push(gtx.Ops)
		call.Add(gtx.Ops)
		st.Pop()
	}
	put(lcall, 0, ld.Size)
	line := (h-ld.Size.Y)/2 + ld.Size.Y - ld.Baseline
	for _, it := range items {
		if !onBaseline || it.baseline == 0 {
			put(it.call, it.x, it.size)
			continue
		}
		st := op.Offset(image.Pt(it.x, line-(it.size.Y-it.baseline))).Push(gtx.Ops)
		it.call.Add(gtx.Ops)
		st.Pop()
	}
	return layout.Dimensions{Size: image.Pt(x, h), Baseline: ld.Baseline}
}

func DistinctPath(p, first string) string {
	a, b := strings.Split(p, "/"), strings.Split(first, "/")
	lead := 0
	for lead < len(a)-1 && lead < len(b)-1 && a[lead] == b[lead] {
		lead++
	}
	trail := 0
	for trail < len(a)-lead-1 && trail < len(b)-lead-1 && a[len(a)-1-trail] == b[len(b)-1-trail] {
		trail++
	}
	middle := strings.Join(a[lead:len(a)-trail], "/")
	if lead > 0 {
		middle = "…/" + middle
	}
	if trail > 0 {
		middle += "/…/" + a[len(a)-1]
		if trail == 1 {
			middle = strings.TrimSuffix(middle, "/…/"+a[len(a)-1]) + "/" + a[len(a)-1]
		}
	}
	return middle
}

func ShortTag(tag string, narrow bool) string {
	if narrow {
		if n, ok := strings.CutSuffix(tag, " identical"); ok && strings.HasPrefix(n, "+") {
			return n
		}
	}
	return tag
}

func EffectiveMark(m core.MarkState, sc review.Score, s core.ReviewSettings) core.MarkState {
	if m == core.NotReviewed && AutoReviewed(sc, s) {
		return core.Reviewed
	}
	return m
}
