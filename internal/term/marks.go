package term

import (
	"bytes"
	"net/url"
	"strconv"
	"sync"
)

type CommandEventKind uint8

const (
	CommandStarted CommandEventKind = iota + 1
	CommandEnded
	PromptShown
)

type CommandEvent struct {
	Kind    CommandEventKind
	Line    string
	Code    int
	HasCode bool
	Output  []byte
	Dropped int
}

const OutputKeep = 2 << 20

const markMax = 64 << 10

var markIntro = []byte("\x1b]133;")

type markScanner struct {
	partial []byte
	intro   []byte
}

func (m *markScanner) introOf() []byte {
	if m.intro == nil {
		return markIntro
	}
	return m.intro
}

func (m *markScanner) each(chunk []byte, out func([]byte), mark func([]byte)) {
	buf := chunk
	if len(m.partial) > 0 {
		buf = append(m.partial, chunk...)
		m.partial = nil
	}
	intro := m.introOf()
	for len(buf) > 0 {
		i := bytes.Index(buf, intro)
		if i < 0 {
			keep := partialIntro(buf, intro)
			if len(buf)-keep > 0 {
				out(buf[:len(buf)-keep])
			}
			m.partial = append(m.partial, buf[len(buf)-keep:]...)
			return
		}
		if i > 0 {
			out(buf[:i])
		}
		body := buf[i+len(intro):]
		end, next := oscEnd(body)
		if end < 0 {
			if len(body) > markMax {
				out(buf[i:])
				return
			}
			m.partial = append(m.partial, buf[i:]...)
			return
		}
		mark(body[:end])
		buf = body[next:]
	}
}

func partialIntro(b, intro []byte) int {
	for n := min(len(intro)-1, len(b)); n > 0; n-- {
		if bytes.Equal(b[len(b)-n:], intro[:n]) {
			return n
		}
	}
	return 0
}

func oscEnd(b []byte) (end, next int) {
	for i, c := range b {
		switch c {
		case 0x07:
			return i, i + 1
		case 0x1b:
			if i+1 == len(b) {
				return -1, 0
			}
			if b[i+1] == '\\' {
				return i, i + 2
			}
		}
	}
	return -1, 0
}

type commandTracker struct {
	mu                      sync.Mutex
	scan                    markScanner
	open, nested, innerOpen bool
	line                    string
	out                     outputTail
	integrated              bool
	atPrompt, typed         bool
	events                  []CommandEvent
}

func (c *commandTracker) feed(chunk []byte) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(c.scan.partial) == 0 && !c.open && bytes.IndexByte(chunk, 0x1b) < 0 {
		return
	}
	c.scan.each(chunk, func(b []byte) {
		if c.open {
			c.out.write(b)
		}
	}, c.mark)
}

func (c *commandTracker) forget() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.open, c.line, c.nested, c.innerOpen = false, "", false, false
	c.out.reset()
}

func (c *commandTracker) mark(body []byte) {
	if len(body) == 0 {
		return
	}
	c.integrated = true
	kind, params := body[0], ""
	if len(body) > 1 {
		if body[1] != ';' {
			return
		}
		params = string(body[2:])
	}
	switch kind {
	case 'A':
		if c.open {
			c.nested = true
			return
		}
		c.atPrompt, c.typed = true, false
		c.events = append(c.events, CommandEvent{Kind: PromptShown})
	case 'B', 'C':
		line, said := commandLine(params)
		if c.open && c.nested {
			if kind == 'C' || said {
				c.innerOpen = true
			}
			return
		}
		if c.open {
			if c.line == "" && said {
				c.line = line
			}
			return
		}
		if kind == 'B' && !said {
			return
		}
		c.open, c.line, c.atPrompt = true, line, false
		c.out.reset()
		c.events = append(c.events, CommandEvent{Kind: CommandStarted, Line: line})
	case 'D':
		if !c.open {
			return
		}
		if c.innerOpen {
			c.innerOpen = false
			return
		}
		ev := CommandEvent{Kind: CommandEnded, Line: c.line}
		first, _, _ := cutParam(params)
		if code, err := strconv.Atoi(first); err == nil && first != "" {
			ev.Code, ev.HasCode = code, true
		}
		ev.Output, ev.Dropped = c.out.take()
		c.open, c.line, c.nested = false, "", false
		c.events = append(c.events, ev)
	}
}

func commandLine(params string) (string, bool) {
	for params != "" {
		var p string
		p, params, _ = cutParam(params)
		if v, ok := cutKey(p, "cmdline_url="); ok {
			if line, err := url.PathUnescape(v); err == nil {
				return line, true
			}
			return v, true
		}
		if v, ok := cutKey(p, "cmdline="); ok {
			return v, true
		}
	}
	return "", false
}

func cutParam(s string) (first, rest string, ok bool) {
	if i := bytes.IndexByte([]byte(s), ';'); i >= 0 {
		return s[:i], s[i+1:], true
	}
	return s, "", false
}

func cutKey(p, key string) (string, bool) {
	if len(p) >= len(key) && p[:len(key)] == key {
		return p[len(key):], true
	}
	return "", false
}

func (c *commandTracker) typedInto() {
	c.mu.Lock()
	if c.atPrompt {
		c.typed = true
	}
	c.mu.Unlock()
}

func (c *commandTracker) take() []CommandEvent {
	c.mu.Lock()
	defer c.mu.Unlock()
	ev := c.events
	c.events = nil
	return ev
}

type outputTail struct {
	b       []byte
	dropped int
}

func (o *outputTail) reset() { o.b, o.dropped = nil, 0 }

func (o *outputTail) write(p []byte) {
	o.b = append(o.b, p...)
	if len(o.b) <= OutputKeep {
		return
	}
	cut := len(o.b) - OutputKeep
	if i := bytes.IndexByte(o.b[cut:], '\n'); i >= 0 {
		cut += i + 1
	}
	o.dropped += bytes.Count(o.b[:cut], []byte{'\n'})
	o.b = append([]byte(nil), o.b[cut:]...)
}

func (o *outputTail) take() ([]byte, int) {
	b, n := o.b, o.dropped
	o.reset()
	return b, n
}
