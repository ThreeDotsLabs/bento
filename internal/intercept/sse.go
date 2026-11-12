package intercept

import "bytes"

const MaxEvent = 1 << 20

type SSE struct {
	OnEvent func(name string, data []byte)
	Skipped int

	line  []byte
	name  string
	data  []byte
	has   bool
	long  bool
	lines int
	seen  int
	cr    bool
	limit int
}

func (s *SSE) Write(p []byte) {
	for len(p) > 0 {
		if s.cr {
			s.cr = false
			if p[0] == '\n' {
				p = p[1:]
				continue
			}
		}
		i := bytes.IndexAny(p, "\r\n")
		if i < 0 {
			s.add(p)
			return
		}
		s.add(p[:i])
		s.cr = p[i] == '\r'
		p = p[i+1:]
		s.endLine()
	}
}

func (s *SSE) Flush() {
	if s.seen > 0 {
		s.endLine()
	}
	s.dispatch()
}

func (s *SSE) max() int {
	if s.limit > 0 {
		return s.limit
	}
	return MaxEvent
}

func (s *SSE) add(p []byte) {
	s.seen += len(p)
	if s.long {
		return
	}
	if len(s.line)+len(s.data)+len(p) > s.max() {
		s.long, s.line = true, s.line[:0]
		return
	}
	s.line = append(s.line, p...)
}

func (s *SSE) endLine() {
	line, empty := s.line, s.seen == 0
	s.line, s.seen = s.line[:0], 0
	if s.long {
		s.has = true
		if empty {
			s.dispatch()
		}
		return
	}
	if len(line) == 0 {
		s.dispatch()
		return
	}
	if line[0] == ':' {
		return
	}
	field, value, _ := bytes.Cut(line, []byte(":"))
	value = bytes.TrimPrefix(value, []byte(" "))
	switch string(field) {
	case "event":
		s.name, s.has = string(value), true
	case "data":
		if s.lines > 0 {
			s.data = append(s.data, '\n')
		}
		s.data = append(s.data, value...)
		s.lines++
		s.has = true
	}
}

func (s *SSE) dispatch() {
	defer func() { s.name, s.data, s.has, s.long, s.lines = "", s.data[:0], false, false, 0 }()
	if s.long {
		s.Skipped++
		return
	}
	if !s.has || s.OnEvent == nil {
		return
	}
	name := s.name
	if name == "" {
		name = "message"
	}
	s.OnEvent(name, s.data)
}
