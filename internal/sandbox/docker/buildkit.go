package docker

import (
	"strings"

	"google.golang.org/protobuf/encoding/protowire"
)

const buildkitTrace = "moby.buildkit.trace"

const (
	statusVertexes = 1
	statusLogs     = 3
	vertexDigest   = 1
	vertexName     = 3
	vertexError    = 7
	logVertex      = 1
	logMsg         = 4
)

const keepLines = 5

type buildkitLog struct {
	named  map[string]bool
	tail   map[string][]string
	failed string
	last   string
}

func newBuildkitLog() *buildkitLog {
	return &buildkitLog{named: map[string]bool{}, tail: map[string][]string{}}
}

func (b *buildkitLog) read(msg []byte) []string {
	var out []string
	fields(msg, func(num protowire.Number, v []byte) {
		switch num {
		case statusVertexes:
			var digest, name string
			fields(v, func(num protowire.Number, v []byte) {
				switch num {
				case vertexDigest:
					digest = string(v)
				case vertexName:
					name = string(v)
				case vertexError:
					b.failed = digest
				}
			})
			if name != "" && !b.named[digest] {
				b.named[digest] = true
				out = append(out, name)
			}
		case statusLogs:
			var digest string
			var data []byte
			fields(v, func(num protowire.Number, v []byte) {
				switch num {
				case logVertex:
					digest = string(v)
				case logMsg:
					data = v
				}
			})
			for _, l := range strings.Split(string(data), "\n") {
				if l = strings.TrimRight(l, "\r"); l == "" {
					continue
				}
				out = append(out, l)
				t := append(b.tail[digest], l)
				if len(t) > keepLines {
					t = t[len(t)-keepLines:]
				}
				b.tail[digest] = t
			}
			b.last = digest
		}
	})
	return out
}

func (b *buildkitLog) explain(msg string) string {
	d := b.failed
	if d == "" {
		d = b.last
	}
	if lines := b.tail[d]; len(lines) > 0 {
		return msg + "\n" + strings.Join(lines, "\n")
	}
	return msg
}

func fields(b []byte, f func(protowire.Number, []byte)) {
	for len(b) > 0 {
		num, typ, n := protowire.ConsumeTag(b)
		if n < 0 {
			return
		}
		b = b[n:]
		if typ == protowire.BytesType {
			v, m := protowire.ConsumeBytes(b)
			if m < 0 {
				return
			}
			f(num, v)
			b = b[m:]
			continue
		}
		m := protowire.ConsumeFieldValue(num, typ, b)
		if m < 0 {
			return
		}
		b = b[m:]
	}
}
