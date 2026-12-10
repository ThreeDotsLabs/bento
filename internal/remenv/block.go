package remenv

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

type BlockState int

const (
	BlockWaits BlockState = iota
	BlockRuns
	BlockRan
	BlockFailed
)

type BlockLine struct {
	Title    string
	State    BlockState
	Said     string
	Restarts bool
}

type LinesBlock struct {
	Running  bool
	Since    time.Time
	Lines    []BlockLine
	Stopped  bool
	N, Of    int
	Terminal bool
	Password bool
	said     string
	silent   bool
}

func (b *LinesBlock) Begin(typed RootLines, now time.Time) {
	b.Running, b.Since, b.Stopped, b.N, b.Of, b.said, b.silent = true, now, false, 0, len(typed.Lines), "", false
	var lines []BlockLine
	for _, l := range typed.Lines {
		lines = append(lines, BlockLine{Title: blockTitle(l.Title), State: BlockWaits, Restarts: restarts(l)})
	}
	for _, l := range b.Lines {
		if l.State == BlockRan && !slices.ContainsFunc(lines, func(x BlockLine) bool { return x.Title == l.Title }) {
			lines = append(lines, l)
		}
	}
	b.Lines = lines
}

var (
	blockStepWords   = regexp.MustCompile(`bento (\d+)/(\d+): (.*)$`)
	blockFailedWords = regexp.MustCompile(`bento: line (\d+) of (\d+) failed`)
	blockRanWords    = regexp.MustCompile(`bento: (all \d+ lines|the line) ran`)
)

func (b *LinesBlock) Read(line string, now time.Time) {
	switch m := blockStepWords.FindStringSubmatch(line); {
	case m != nil:
		n, _ := strconv.Atoi(m[1])
		of, _ := strconv.Atoi(m[2])
		b.step(n, of, strings.TrimSpace(m[3]), now)
		return
	case blockFailedWords.MatchString(line):
		b.failed()
		return
	case blockRanWords.MatchString(line):
		b.ran()
		return
	}
	if l := strings.TrimSpace(line); l != "" && b.Running && b.N > 0 {
		b.said = l
	}
}

func (b *LinesBlock) step(n, of int, title string, now time.Time) {
	if !b.Running {
		b.Running, b.Since, b.Stopped, b.silent = true, now, false, false
		b.Lines = slices.DeleteFunc(b.Lines, func(l BlockLine) bool { return l.State != BlockRan })
	}
	b.N, b.Of, b.said = n, of, ""
	i := slices.IndexFunc(b.Lines, func(l BlockLine) bool { return l.Title == title })
	if i < 0 {
		b.Lines = append(b.Lines, BlockLine{Title: title})
		i = len(b.Lines) - 1
	}
	for j := range b.Lines {
		switch {
		case j == i:
			b.Lines[j].State, b.Lines[j].Said = BlockRuns, ""
		case b.Lines[j].State == BlockRuns, j < i && b.Lines[j].State == BlockWaits:
			b.Lines[j].State = BlockRan
		}
	}
}

func (b *LinesBlock) failed() {
	for j := range b.Lines {
		if b.Lines[j].State == BlockRuns {
			b.Lines[j].State, b.Lines[j].Said = BlockFailed, b.said
		}
	}
	b.end(true)
}

func (b *LinesBlock) ran() {
	for j := range b.Lines {
		if s := b.Lines[j].State; s == BlockRuns || s == BlockWaits || s == BlockFailed && b.silent {
			b.Lines[j].State, b.Lines[j].Said = BlockRan, ""
		}
	}
	b.end(false)
}

func (b *LinesBlock) end(stopped bool) {
	b.Running, b.Stopped, b.N, b.Of, b.said = false, stopped, 0, 0, ""
}

func (b *LinesBlock) Ended(terminal bool) {
	if !b.Running {
		return
	}
	i := slices.IndexFunc(b.Lines, func(l BlockLine) bool { return l.State == BlockRuns })
	if i < 0 {
		b.Lines = slices.DeleteFunc(b.Lines, func(l BlockLine) bool { return l.State != BlockRan })
		b.end(false)
		return
	}
	last := !slices.ContainsFunc(b.Lines[i+1:], func(l BlockLine) bool { return l.State == BlockWaits })
	if terminal && b.Lines[i].Restarts && last {
		b.ran()
		return
	}
	said := b.said
	if said == "" && terminal {
		said = "the terminal ended while it ran"
	}
	b.Lines[i].State, b.Lines[i].Said = BlockFailed, said
	b.end(true)
	b.silent = true
}

func (b LinesBlock) Line(l RootLine) (BlockLine, bool) {
	t := blockTitle(l.Title)
	i := slices.IndexFunc(b.Lines, func(x BlockLine) bool { return x.Title == t })
	if i < 0 {
		return BlockLine{}, false
	}
	return b.Lines[i], true
}

func (b LinesBlock) Marks(l RootLines, look []LineMark) (marks []LineMark, runs int) {
	runs = -1
	if len(look) != len(l.Lines) {
		look = nil
	}
	held := false
	marks = make([]LineMark, len(l.Lines))
	for i, line := range l.Lines {
		if look != nil {
			marks[i] = look[i]
		}
		if look != nil && look[i].State == LineDone {
			continue
		}
		x, ok := b.Line(line)
		if !ok {
			continue
		}
		held = true
		switch x.State {
		case BlockRan:
			marks[i] = LineMark{State: LineDone}
		case BlockFailed:
			found := x.Said
			if found == "" {
				found = "the block stopped at this line"
			}
			marks[i] = LineMark{State: LineFailed, Found: found}
		case BlockRuns:
			marks[i] = LineMark{State: LineOpen}
			if b.Running {
				runs = i
			}
		case BlockWaits:
			marks[i] = LineMark{State: LineOpen, Found: marks[i].Found}
		}
	}
	if look == nil && !held {
		return nil, -1
	}
	return marks, runs
}

func (b LinesBlock) Again(marks []LineMark) int {
	if b.Running {
		return 0
	}
	failed := b.Stopped || slices.ContainsFunc(marks, func(m LineMark) bool { return m.State == LineFailed })
	if !failed {
		return 0
	}
	for i, m := range marks {
		if m.State != LineDone {
			return i + 1
		}
	}
	return 0
}

func blockTitle(title string) string { return strings.TrimSpace(echoable(title)) }

func restarts(l RootLine) bool {
	return l.Kind == LineRestart || strings.HasPrefix(l.Command, "systemctl restart user@")
}

type BlockReader struct {
	tail []byte
}

const blockTailKept = 4 << 10

func (r *BlockReader) Lines(p []byte) []string {
	buf := append(r.tail, p...)
	var out []string
	for {
		i := slices.Index(buf, '\n')
		if i < 0 {
			break
		}
		out = append(out, plainLine(buf[:i]))
		buf = buf[i+1:]
	}
	if len(buf) > blockTailKept {
		buf = buf[len(buf)-blockTailKept:]
	}
	r.tail = append([]byte(nil), buf...)
	return out
}

func plainLine(b []byte) string {
	var s strings.Builder
	for i := 0; i < len(b); i++ {
		c := b[i]
		switch {
		case c == 0x1b && i+1 < len(b) && b[i+1] == '[':
			i += 2
			for i < len(b) && (b[i] < 0x40 || b[i] > 0x7e) {
				i++
			}
		case c == 0x1b && i+1 < len(b) && b[i+1] == ']':
			i += 2
			for i < len(b) && b[i] != 0x07 && !(b[i] == 0x1b && i+1 < len(b) && b[i+1] == '\\') {
				i++
			}
			if i < len(b) && b[i] == 0x1b {
				i++
			}
		case c == 0x1b:
			i++
		case c == '\r':
			if i+1 < len(b) {
				s.Reset()
			}
		case c == '\t' || c >= 0x20 && c != 0x7f:
			s.WriteByte(c)
		}
	}
	return s.String()
}

func RootBlock(w LinesWait) LinesBlock {
	var b LinesBlock
	if w.Lines == nil || !w.RootRunning && w.RootOut == "" {
		return b
	}
	var at time.Time
	b.Begin(w.Lines.Left(w.Marks), at)
	var r BlockReader
	for _, line := range r.Lines([]byte(w.RootOut + "\n")) {
		b.Read(line, at)
	}
	if !w.RootRunning {
		b.Ended(false)
	}
	return b
}
