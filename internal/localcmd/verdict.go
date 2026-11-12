package localcmd

import (
	"errors"
	"math"
	"regexp"
	"strings"
)

const (
	VerdictAsks    = "asks"
	VerdictFailed  = "failed"
	VerdictPartial = "partial"
	VerdictDone    = "done"
	VerdictAnswer  = "answer"
)

const (
	verdictLead, verdictTail, verdictWhole = 40, 80, 120
	verdictMaxWords                        = 200
)

type VerdictReader struct{ t *tagger }

var (
	verdictWordRe = regexp.MustCompile("[^\\s:,;!?.()`*]+|[:,;!?.…]")
	codeBlockRe   = regexp.MustCompile("(?s)```.*?```")
	insightRe     = regexp.MustCompile("(?s)`?★ Insight[^\\n]*\\n.*?\\n`?─{10,}`?")
)

func NewVerdictReader() (*VerdictReader, error) {
	t, err := builtIn()
	if err != nil {
		return nil, err
	}
	if len(t.verdicts) == 0 {
		return nil, errors.New("localcmd: the built-in model reads no last messages")
	}
	return &VerdictReader{t: t}, nil
}

func (v *VerdictReader) Sure(kind string) float32 {
	if kind == VerdictAsks || kind == VerdictFailed {
		return v.t.sureRed
	}
	return v.t.sure
}

func (v *VerdictReader) Read(message string) (string, float32) {
	words := verdictWordRe.FindAllString(focus(message), verdictMaxWords)
	if len(words) == 0 {
		return VerdictDone, 1
	}
	ps := v.probs(words)
	at := 0
	for i := range ps {
		if ps[i] > ps[at] {
			at = i
		}
	}
	return v.t.verdicts[at], float32(ps[at])
}

func focus(message string) string {
	message = codeBlockRe.ReplaceAllString(message, " ")
	message = insightRe.ReplaceAllString(message, " ")
	var kept []string
	for _, l := range strings.Split(message, "\n") {
		if !strings.HasPrefix(strings.TrimSpace(l), "|") {
			kept = append(kept, l)
		}
	}
	words := strings.Fields(strings.Join(kept, " "))
	if len(words) <= verdictWhole {
		return strings.Join(words, " ")
	}
	return strings.Join(words[:verdictLead], " ") + " … " + strings.Join(words[len(words)-verdictTail:], " ")
}

func (v *VerdictReader) probs(words []string) []float64 {
	t, hid := v.t, v.t.vhid
	xs := make([][]float32, len(words))
	for i, w := range words {
		ids, x, at := t.pieces(w), make([]float32, t.vfwd.in), 0
		if t.vshared {
			meanRows(t.emb, t.dim, ids, uint32(t.buckets), x[:t.dim])
			at = t.dim
		}
		if t.vownB > 0 {
			meanRows(t.vown, t.vownD, ids, uint32(t.vownB), x[at:])
		}
		xs[i] = x
	}
	pooled := make([]float32, 4*hid)
	for j := 2 * hid; j < 4*hid; j++ {
		pooled[j] = float32(math.Inf(-1))
	}
	h, next, gi, gh := make([]float32, hid), make([]float32, hid), make([]float32, 3*hid), make([]float32, 3*hid)
	run := func(g gru, at int, order func(int) int) {
		clear(h)
		for k := range words {
			g.stepInto(xs[order(k)], h, next, gi, gh)
			h, next = next, h
			for j, x := range h {
				pooled[at+j] += x / float32(len(words))
				pooled[2*hid+at+j] = max(pooled[2*hid+at+j], x)
			}
		}
	}
	run(t.vfwd, 0, func(k int) int { return k })
	run(t.vbwd, hid, func(k int) int { return len(words) - 1 - k })

	logits := make([]float64, len(t.verdicts))
	top := math.Inf(-1)
	for r := range logits {
		s := t.verdictB[r]
		row := t.verdictW[r*len(pooled) : (r+1)*len(pooled)]
		for i, x := range pooled {
			s += row[i] * x
		}
		logits[r] = float64(s)
		top = math.Max(top, logits[r])
	}
	sum := 0.0
	for r := range logits {
		logits[r] = math.Exp(logits[r] - top)
		sum += logits[r]
	}
	for r := range logits {
		logits[r] /= sum
	}
	return logits
}

func (g gru) stepInto(x, h, out, gi, gh []float32) {
	for r := 0; r < 3*g.hid; r++ {
		a, b := g.bih[r], g.bhh[r]
		row := g.wih[r*g.in : (r+1)*g.in]
		for i, v := range x {
			a += row[i] * v
		}
		rowh := g.whh[r*g.hid : (r+1)*g.hid]
		for i, v := range h {
			b += rowh[i] * v
		}
		gi[r], gh[r] = a, b
	}
	for i := 0; i < g.hid; i++ {
		r := sigmoid(gi[i] + gh[i])
		z := sigmoid(gi[g.hid+i] + gh[g.hid+i])
		n := float32(math.Tanh(float64(gi[2*g.hid+i] + r*gh[2*g.hid+i])))
		out[i] = (1-z)*n + z*h[i]
	}
}
