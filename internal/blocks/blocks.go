package blocks

import (
	"bytes"
	"net"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/ThreeDotsLabs/bento/internal/core"
)

type Hit struct {
	Kind   core.BlockKind
	Detail string
	Denied bool
	Line   string
}

const maxLine = 1024

type Scanner struct {
	tail []byte
	seen []string
	mu   sync.Mutex
	hits []Hit
}

const maxSeen = 256

func Lines(out string) []Hit {
	var hits []Hit
	seen := map[string]bool{}
	for _, raw := range strings.FieldsFunc(out, func(r rune) bool { return r == '\n' || r == '\r' }) {
		line := stripEscapes([]byte(raw))
		if seen[line] {
			continue
		}
		if h, ok := match(line); ok {
			seen[line] = true
			h.Line = strings.TrimSpace(line)
			hits = append(hits, h)
		}
	}
	return hits
}

var needles = [][]byte{[]byte("fused"), []byte("FUSED"), []byte("found"), []byte("permitted"), []byte("such file"), []byte("to connect")}

func (s *Scanner) Feed(b []byte) {
	if !s.worthALook(b) {
		s.keepTail(b)
		return
	}
	buf := append(s.tail, b...)
	start := 0
	for i, c := range buf {
		if c == '\n' || c == '\r' {
			if i > start {
				s.line(buf[start:i])
			}
			start = i + 1
		}
	}
	s.tail = append(s.tail[:0:0], buf[start:]...)
	if len(s.tail) > maxLine {
		s.tail = s.tail[len(s.tail)-maxLine:]
	}
}

func (s *Scanner) worthALook(b []byte) bool {
	for _, n := range needles {
		if bytes.Contains(b, n) {
			return true
		}
	}
	if len(s.tail) == 0 {
		return false
	}
	edge := append(s.tail[max(len(s.tail)-32, 0):len(s.tail):len(s.tail)], b[:min(len(b), 32)]...)
	for _, n := range needles {
		if bytes.Contains(edge, n) {
			return true
		}
	}
	return false
}

func (s *Scanner) keepTail(b []byte) {
	if i := bytes.LastIndexAny(b, "\r\n"); i >= 0 {
		s.tail = append(s.tail[:0], b[i+1:]...)
	} else {
		s.tail = append(s.tail, b...)
	}
	if len(s.tail) > maxLine {
		s.tail = append(s.tail[:0:0], s.tail[len(s.tail)-maxLine:]...)
	}
}

func (s *Scanner) Pending() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.hits) > 0
}

func (s *Scanner) Take() []Hit {
	s.mu.Lock()
	defer s.mu.Unlock()
	h := s.hits
	s.hits = nil
	return h
}

func (s *Scanner) line(raw []byte) {
	hasNeedle := false
	for _, n := range needles {
		if bytes.Contains(raw, n) {
			hasNeedle = true
			break
		}
	}
	if !hasNeedle && !bytes.Contains(raw, []byte("\x1b")) {
		return
	}
	line := stripEscapes(raw)
	if h, ok := match(line); ok {
		key := strings.TrimSpace(line)
		if slices.Contains(s.seen, key) {
			return
		}
		if len(s.seen) == maxSeen {
			s.seen = s.seen[1:]
		}
		s.seen = append(s.seen, key)
		h.Line = key
		s.mu.Lock()
		s.hits = append(s.hits, h)
		s.mu.Unlock()
	}
}

var escape = regexp.MustCompile(`\x1b(\[[0-?]*[ -/]*[@-~]|\][^\x07\x1b]*(\x07|\x1b\\)?|.)`)

func stripEscapes(b []byte) string {
	if bytes.IndexByte(b, 0x1b) < 0 {
		return string(b)
	}
	return string(escape.ReplaceAll(b, nil))
}

const hostRE = `(\[[0-9a-fA-F:]+\]|[0-9a-fA-F]*:[0-9a-fA-F:]*:[0-9a-fA-F]*|[A-Za-z0-9.\-]+)`

var (
	goDial   = regexp.MustCompile(`dial (?:tcp|tcp4|tcp6) ` + hostRE + `:(\d{1,5}): connect: (connection refused|operation not permitted)`)
	nodeConn = regexp.MustCompile(`connect (ECONNREFUSED|EPERM) ` + hostRE + `:(\d{1,5})`)
	psqlConn = regexp.MustCompile(`connection to server at "([^"]+)" \([^)]*\), port (\d{1,5}) failed: (Connection refused|Operation not permitted)`)
	curlConn = regexp.MustCompile(`Failed to connect to ([^\s]+) port (\d{1,5})`)
	pyConn   = regexp.MustCompile(`host='([^']+)', port=(\d{1,5})\).*(Connection refused|Operation not permitted)`)

	bashMissing = regexp.MustCompile(`(?:^|: )([A-Za-z0-9._+\-]+): command not found`)
	zshMissing  = regexp.MustCompile(`command not found: ([A-Za-z0-9._+\-]+)`)
	shMissing   = regexp.MustCompile(`\bsh: \d+: ([A-Za-z0-9._+\-]+): not found`)
	envMissing  = regexp.MustCompile(`env: '?([A-Za-z0-9._+\-]+)'?: No such file or directory`)
	execMissing = regexp.MustCompile(`exec: "([A-Za-z0-9._+\-]+)": executable file not found`)
)

func match(line string) (Hit, bool) {
	addr := func(host, port, why string) (Hit, bool) {
		host = strings.Trim(host, "[]")
		if _, err := strconv.Atoi(port); err != nil || host == "" {
			return Hit{}, false
		}
		why = strings.ToLower(why)
		return Hit{Kind: core.BlockAddress, Detail: net.JoinHostPort(host, port), Denied: strings.Contains(why, "permitted") || why == "eperm"}, true
	}
	switch {
	case strings.Contains(line, "dial tcp"):
		if m := goDial.FindStringSubmatch(line); m != nil {
			return addr(m[1], m[2], m[3])
		}
	case strings.Contains(line, "ECONNREFUSED"), strings.Contains(line, "EPERM"):
		if m := nodeConn.FindStringSubmatch(line); m != nil {
			return addr(m[2], m[3], m[1])
		}
	case strings.Contains(line, "connection to server at"):
		if m := psqlConn.FindStringSubmatch(line); m != nil {
			return addr(m[1], m[2], m[3])
		}
	case strings.Contains(line, "Failed to connect to"):
		if m := curlConn.FindStringSubmatch(line); m != nil {
			return addr(m[1], m[2], "refused")
		}
	case strings.Contains(line, "host='"):
		if m := pyConn.FindStringSubmatch(line); m != nil {
			return addr(m[1], m[2], m[3])
		}
	}
	for _, re := range []*regexp.Regexp{zshMissing, bashMissing, shMissing, envMissing, execMissing} {
		if m := re.FindStringSubmatch(line); m != nil {
			return Hit{Kind: core.BlockCommand, Detail: m[1]}, true
		}
	}
	return Hit{}, false
}

func Judge(h Hit, sb core.Sandbox) (core.NoteBlock, bool) {
	n := core.NoteBlock{Kind: h.Kind, Detail: h.Detail, Count: 1}
	switch h.Kind {
	case core.BlockAddress:
		host, port, err := net.SplitHostPort(h.Detail)
		if err != nil || !local(host) {
			return n, false
		}
		n.Detail = net.JoinHostPort("localhost", port)
		switch {
		case sb.Type.Containers() && sb.Network != core.NetHost && !h.Denied:
			n.Local = true
			return n, true
		case sb.Type == core.SandboxMac && closesMacPorts(sb) && h.Denied:
			return n, true
		}
		return n, false
	case core.BlockCommand:
		return n, sb.Type.Containers()
	}
	return n, false
}

func closesMacPorts(sb core.Sandbox) bool {
	p, ok := sb.NetParts()
	return ok && !p.Normal().MacPorts
}

func local(host string) bool {
	switch strings.ToLower(host) {
	case "localhost", "127.0.0.1", "::1", "0.0.0.0":
		return true
	}
	return strings.HasPrefix(host, "127.")
}
