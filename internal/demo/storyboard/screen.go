package storyboard

import (
	"strings"
	"unicode/utf8"

	"github.com/ThreeDotsLabs/bento/internal/term"
)

const (
	Green  = "\x1b[32m"
	Amber  = "\x1b[33m"
	Red    = "\x1b[31m"
	Blue   = "\x1b[34m"
	Orange = "\x1b[38;5;173m"
	Faint  = "\x1b[90m"
	Bold   = "\x1b[1m"
	Off    = "\x1b[0m"
)

func Did(what string) string { return Green + "⏺" + Off + " " + what }

func Said(what string) string { return "⏺ " + what }

func Then(what string) string { return Faint + "  ⎿  " + what + Off }

func More(what string) string { return Faint + "     " + what + Off }

func Asked(what string) string { return Faint + "> " + what + Off }

func Thinking(what string) string { return Orange + "✻ " + what + Off }

type screen struct {
	t            Term
	sess         *term.Session
	tty          chan term.TTY
	held         term.TTY
	lines, typed int
	wrote        string
}

const (
	screenCols = 154
	screenRows = 47
)

func startScreen(t Term) (*screen, error) {
	emu, err := term.NewEmulator(screenCols, screenRows)
	if err != nil {
		return nil, err
	}
	s := &screen{t: t, tty: make(chan term.TTY, 1), lines: -1, typed: -1}
	s.sess, err = term.StartPipe(emu, term.Options{Cols: screenCols, Rows: screenRows}, func(tty term.TTY) error {
		s.tty <- tty
		buf := make([]byte, 256)
		for {
			if _, err := tty.Read(buf); err != nil {
				return nil
			}
		}
	})
	return s, err
}

func (s *screen) write() error {
	if s.held == nil {
		s.held = <-s.tty
	}
	cols, _ := s.held.Size()
	lines := s.t.Lines
	if s.lines >= 0 && s.lines < len(lines) {
		lines = lines[:s.lines]
	}
	input := []rune(s.t.Input)
	if s.typed >= 0 && s.typed < len(input) {
		input = input[:s.typed]
	}
	var b strings.Builder
	b.WriteString("\x1b[H\x1b[2J\x1b[3J")
	if !s.t.Box || len(input) == 0 {
		b.WriteString("\x1b[?25l")
	} else {
		b.WriteString("\x1b[?25h")
	}
	var rows []string
	for _, l := range lines {
		rows = append(rows, wrap(l, cols)...)
	}
	last := 0
	if s.t.Box {
		rule := Faint + strings.Repeat("─", max(cols, 10)) + Off
		typed := wrap("> "+string(input), cols)
		last = len([]rune(typed[len(typed)-1]))
		rows = append(append(append(rows, "", rule), typed...), rule, Faint+"  ? for shortcuts"+Off)
	}
	b.WriteString(strings.Join(rows, "\r\n"))
	if s.t.Box {
		b.WriteString("\x1b[2A\r\x1b[" + itoa(1+last) + "G")
	}
	out := b.String()
	if out == s.wrote {
		return nil
	}
	s.wrote = out
	_, err := s.held.Write([]byte(out))
	return err
}

func (s *screen) close() { _ = s.sess.Close() }

func Welcome(cwd string) []string {
	inner := []string{Orange + "✻" + Off + " Welcome to " + Bold + "Claude Code" + Off + "!", "", Faint + "  /help for help, /status for your current setup" + Off, "", Faint + "  cwd: " + cwd + Off}
	width := 0
	for _, l := range []string{"✻ Welcome to Claude Code!", "  /help for help, /status for your current setup", "  cwd: " + cwd} {
		width = max(width, len([]rune(l)))
	}
	out := []string{Orange + "╭" + strings.Repeat("─", width+2) + "╮" + Off}
	plain := []string{"✻ Welcome to Claude Code!", "", "  /help for help, /status for your current setup", "", "  cwd: " + cwd}
	for i, l := range inner {
		pad := strings.Repeat(" ", width-len([]rune(plain[i])))
		out = append(out, Orange+"│"+Off+" "+l+pad+" "+Orange+"│"+Off)
	}
	return append(out, Orange+"╰"+strings.Repeat("─", width+2)+"╯"+Off, "",
		" Tips for getting started:", "",
		" 1. Run /init to create a CLAUDE.md file with instructions for Claude",
		" 2. Use Claude to help with file analysis, editing, bash commands and git",
		" 3. Be as specific as you would with another engineer for the best results")
}

func wrap(line string, cols int) []string {
	width := cols - 1
	type cell struct {
		r   rune
		sgr string
	}
	var cells []cell
	sgr := ""
	for i := 0; i < len(line); {
		if line[i] == 0x1b {
			j := strings.IndexByte(line[i:], 'm')
			if j < 0 {
				break
			}
			code := line[i : i+j+1]
			if code == Off {
				sgr = ""
			} else {
				sgr += code
			}
			i += j + 1
			continue
		}
		r, n := utf8.DecodeRuneInString(line[i:])
		cells = append(cells, cell{r, sgr})
		i += n
	}
	if width < 20 || len(cells) <= width {
		return []string{line}
	}
	text := make([]rune, len(cells))
	for i, c := range cells {
		text[i] = c.r
	}
	indent := 0
	switch plain := string(text); {
	case strings.HasPrefix(plain, "⏺ "), strings.HasPrefix(plain, "> "), strings.HasPrefix(plain, "✻ "):
		indent = 2
	case strings.HasPrefix(plain, "  ⎿  "):
		indent = 5
	default:
		for indent < len(text) && text[indent] == ' ' {
			indent++
		}
	}
	draw := func(from, to, pad int) string {
		var b strings.Builder
		b.WriteString(strings.Repeat(" ", pad))
		on := ""
		for _, c := range cells[from:to] {
			if c.sgr != on {
				b.WriteString(Off + c.sgr)
				on = c.sgr
			}
			b.WriteRune(c.r)
		}
		if on != "" {
			b.WriteString(Off)
		}
		return b.String()
	}
	var out []string
	from, pad := 0, 0
	for len(cells)-from+pad > width {
		end := from + width - pad
		cut := end
		for cut > from && text[cut] != ' ' {
			cut--
		}
		if cut == from {
			cut = end
		}
		out = append(out, draw(from, cut, pad))
		from = cut
		for from < len(cells) && text[from] == ' ' {
			from++
		}
		pad = indent
	}
	return append(out, draw(from, len(cells), pad))
}
