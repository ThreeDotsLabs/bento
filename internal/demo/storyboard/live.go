package storyboard

import (
	"fmt"
	"hash/fnv"
	"strings"
	"time"
)

const (
	spinEvery = 120 * time.Millisecond
	lineEvery = 1200 * time.Millisecond
	tailRows  = 5
	restLive  = time.Second
)

var spinGlyphs = []rune("✻✽✶✳✢·")

var (
	bentoTail = [][2]string{
		{"Read(cart/money_test.go)", "Read 29 lines (ctrl+o to expand)"},
		{"Bash(go vet ./...)", "(no output)"},
		{`Search(pattern: "Percent", path: "cart")`, "Found 2 files (ctrl+o to expand)"},
		{"Read(docs/pricing.md)", "Read 64 lines (ctrl+o to expand)"},
		{"Bash(gofmt -l .)", "(no output)"},
		{"Read(cart/discount.go)", "Read 41 lines (ctrl+o to expand)"},
		{`Search(pattern: "applyCoupons", path: "checkout")`, "Found 4 files (ctrl+o to expand)"},
		{"Read(checkout/summary.go)", "Read 77 lines (ctrl+o to expand)"},
		{"Bash(git diff --stat)", "2 files changed, 14 insertions(+), 5 deletions(-)"},
		{"Read(cart/line.go)", "Read 38 lines (ctrl+o to expand)"},
	}
	greyTail = [][2]string{
		{"Read(address/patterns_ie.go)", "Read 18 lines (ctrl+o to expand)"},
		{"Bash(go vet ./...)", "(no output)"},
		{"Read(shipping/zones.go)", "Read 40 lines (ctrl+o to expand)"},
		{"Bash(gofmt -l .)", "(no output)"},
		{`Search(pattern: "Rate\(", path: "shipping")`, "Found 3 files (ctrl+o to expand)"},
		{"Read(shipping/rates_test.go)", "Read 52 lines (ctrl+o to expand)"},
		{"Read(config/rates.yaml)", "Read 11 lines (ctrl+o to expand)"},
		{"Bash(git status --short)", " M shipping/rates.go"},
		{"Read(address/patterns_nl.go)", "Read 16 lines (ctrl+o to expand)"},
	}
)

func spinning(lines []string) (prefix, words string, waits, ok bool) {
	if len(lines) == 0 {
		return "", "", false, false
	}
	last := lines[len(lines)-1]
	plain := unstyled(last)
	if !strings.HasPrefix(plain, "✻ ") {
		return "", "", false, false
	}
	words = strings.TrimPrefix(plain, "✻ ")
	return last[:strings.Index(last, "✻")], words, strings.HasPrefix(words, "Waiting"), true
}

func spinner(prefix, words string, d time.Duration, seed uint32, waits, grey bool) string {
	glyph := spinGlyphs[int(d/spinEvery)%len(spinGlyphs)]
	secs := 6 + int(seed%40) + int(d/time.Second)
	count := fmt.Sprintf(" (%ds · esc to interrupt)", secs)
	if !waits {
		tokens := 1.2 + float64(seed%30)/10 + d.Seconds()*0.04
		count = fmt.Sprintf(" (%ds · ↑ %.1fk tokens · esc to interrupt)", secs, tokens)
	}
	if grey {
		count = Dim + count + Off
	} else {
		count = Faint + count + Off
	}
	return prefix + string(glyph) + " " + words + Off + count
}

func liveBlock(prefix, words string, d time.Duration, seed uint32, grey bool) []string {
	tail, did, then := bentoTail, Did, Then
	if grey {
		tail, did, then = greyTail, gDid, gThen
	}
	line := func(i int) string {
		step := tail[(int(seed%uint32(len(tail)))+i/3)%len(tail)]
		switch i % 3 {
		case 0:
			return ""
		case 1:
			return did(step[0])
		}
		return then(step[1])
	}
	a := int(d / lineEvery)
	end := tailRows + 3*(a/2) + 2 + a%2
	rows := make([]string, 0, tailRows+2)
	for i := end - tailRows; i < end; i++ {
		rows = append(rows, line(i))
	}
	return append(rows, "", spinner(prefix, words, d, seed, false, grey))
}

func seedOf(name string) uint32 {
	h := fnv.New32a()
	_, _ = h.Write([]byte(name))
	return h.Sum32()
}

func (s *screen) shown() []string {
	lines := s.t.Lines
	if s.lines >= 0 && s.lines < len(lines) {
		return lines[:s.lines]
	}
	prefix, words, waits, ok := spinning(lines)
	if !ok {
		return lines
	}
	if s.liveFrom < 0 {
		s.liveFrom = s.clock
	}
	d, seed := s.clock-s.liveFrom, seedOf(s.t.Of)
	head := append([]string{}, lines[:len(lines)-1]...)
	if waits || s.t.Quiet {
		return append(head, spinner(prefix, words, d, seed, waits, s.grey))
	}
	return append(head, liveBlock(prefix, words, d, seed, s.grey)...)
}
