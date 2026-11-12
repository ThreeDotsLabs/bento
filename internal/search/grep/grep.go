package grep

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"path/filepath"
	"runtime"
	"sync"
	"sync/atomic"
	"time"
	"unicode/utf8"

	"github.com/ThreeDotsLabs/bento/internal/crash"
	"github.com/ThreeDotsLabs/bento/internal/files"
)

const (
	MaxFiles         = 5_000
	MaxMatches       = 10_000
	MaxRegexFileSize = 8 << 20
	sniff            = 8 << 10
)

var (
	flushEvery = 50 * time.Millisecond
	flushAt    = 100
)

type Query struct {
	Text                            string
	Regex, CaseSensitive, WholeWord bool
	Mask                            string
}

type Match struct {
	Path  string
	Line  int
	Col   int
	Text  string
	Spans [][2]int
}

type Stats struct {
	Files, Matches int
	Scanned        int
	TooLarge       int
	Truncated      bool
}

type Sink func(batch []Match, stats Stats)

type Overlay map[string]string

var workers = func() int { return min(max(runtime.NumCPU(), 2), 8) }

type found struct {
	path    string
	matches []Match
}

func Search(fsys files.FS, ctx context.Context, root string, paths []string, q Query, overlay Overlay, sink Sink) (Stats, error) {
	if q.Text == "" {
		return Stats{}, nil
	}
	m, err := compile(q)
	if err != nil {
		return Stats{}, err
	}
	mk, err := parseMask(q.Mask)
	if err != nil {
		return Stats{}, fmt.Errorf("the file mask %q: %w", q.Mask, err)
	}

	work, stop := context.WithCancel(ctx)
	defer stop()
	var scanned, tooLarge atomic.Int64
	jobs := make(chan string, 64)
	results := make(chan found, 64)

	crash.Go("listing files to search", func() {
		defer close(jobs)
		for _, p := range paths {
			if !mk.allows(p) {
				continue
			}
			select {
			case jobs <- p:
			case <-work.Done():
				return
			}
		}
	})
	var wg sync.WaitGroup
	for range workers() {
		wg.Add(1)
		crash.Go("searching files", func() {
			defer wg.Done()
			w := worker{fsys: fsys, ctx: work, root: root, m: m, overlay: overlay, scanned: &scanned, tooLarge: &tooLarge}
			for p := range jobs {
				if work.Err() != nil {
					return
				}
				if ms := w.search(p); len(ms) > 0 {
					select {
					case results <- found{p, ms}:
					case <-work.Done():
						return
					}
				}
			}
		})
	}
	crash.Go("waiting for the search", func() {
		wg.Wait()
		close(results)
	})

	c := collector{sink: sink, ctx: ctx, stop: stop}
	stats := func() Stats {
		s := c.stats
		s.Scanned, s.TooLarge = int(scanned.Load()), int(tooLarge.Load())
		return s
	}
	tick := time.NewTicker(flushEvery)
	defer tick.Stop()
	for done := false; !done; {
		select {
		case f, ok := <-results:
			if !ok {
				done = true
				break
			}
			c.add(f)
			if len(c.batch) >= flushAt {
				c.flush(stats())
			}
		case <-tick.C:
			c.flush(stats())
		}
	}
	if err := ctx.Err(); err != nil {
		return stats(), err
	}
	c.flush(stats())
	return stats(), nil
}

type collector struct {
	sink  Sink
	ctx   context.Context
	stop  context.CancelFunc
	stats Stats
	batch []Match
}

func (c *collector) add(f found) {
	if c.stats.Truncated {
		return
	}
	if c.stats.Files >= MaxFiles {
		c.truncate()
		return
	}
	c.stats.Files++
	for _, m := range f.matches {
		left := MaxMatches - c.stats.Matches
		over := len(m.Spans) > left
		if over {
			m.Spans = m.Spans[:left]
		}
		if len(m.Spans) > 0 {
			m.Col = m.Spans[0][0]
			c.batch = append(c.batch, m)
			c.stats.Matches += len(m.Spans)
		}
		if over {
			c.truncate()
			return
		}
	}
}

func (c *collector) truncate() {
	c.stats.Truncated = true
	c.stop()
}

func (c *collector) flush(s Stats) {
	if len(c.batch) == 0 || c.ctx.Err() != nil || c.sink == nil {
		return
	}
	c.sink(c.batch, s)
	c.batch = nil
}

type worker struct {
	fsys              files.FS
	ctx               context.Context
	root              string
	m                 *matcher
	overlay           Overlay
	scanned, tooLarge *atomic.Int64
	buf, low          []byte
}

func (w *worker) search(p string) []Match {
	data, ok := w.read(p)
	if !ok || bytes.IndexByte(data[:min(len(data), sniff)], 0) >= 0 {
		return nil
	}
	w.scanned.Add(1)
	return w.lines(p, data)
}

func (w *worker) read(p string) ([]byte, bool) {
	if text, ok := w.overlay[p]; ok {
		if w.m.re != nil && len(text) > MaxRegexFileSize {
			w.tooLarge.Add(1)
			return nil, false
		}
		return []byte(text), true
	}
	f, err := w.fsys.Open(filepath.Join(w.root, filepath.FromSlash(p)))
	if err != nil {
		return nil, false
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() {
		return nil, false
	}
	if w.m.re != nil && info.Size() > MaxRegexFileSize {
		w.tooLarge.Add(1)
		return nil, false
	}
	n := int(info.Size()) + 1
	if cap(w.buf) < n {
		w.buf = make([]byte, n)
	}
	buf := w.buf[:n]
	got, err := io.ReadFull(f, buf)
	if err != nil && err != io.ErrUnexpectedEOF && err != io.EOF {
		return nil, false
	}
	if got == n {
		rest, err := io.ReadAll(f)
		if err != nil {
			return nil, false
		}
		return append(buf, rest...), true
	}
	return buf[:got], true
}

const checkEvery = 256

func (w *worker) lines(p string, data []byte) []Match {
	f := w.m.prepare(data, &w.low)
	s, e := w.m.next(f, 0)
	if s < 0 {
		return nil
	}
	var out []Match
	lineNo, counted, spans := 1, 0, 0
	for s >= 0 && spans <= MaxMatches {
		if len(out)%checkEvery == checkEvery-1 && w.ctx.Err() != nil {
			return nil
		}
		ls := bytes.LastIndexByte(data[:s], '\n') + 1
		lineNo += bytes.Count(data[counted:ls], []byte{'\n'})
		counted = ls
		le := len(data)
		if i := bytes.IndexByte(data[s:], '\n'); i >= 0 {
			le = s + i
		}
		text := bytes.TrimSuffix(data[ls:le], []byte{'\r'})
		m := Match{Path: p, Line: lineNo, Text: string(text)}
		pos, col := ls, 0
		runeAt := func(b int) int {
			b = min(b, ls+len(text))
			col += utf8.RuneCount(data[pos:b])
			pos = b
			return col
		}
		for s >= 0 && s <= le && spans <= MaxMatches {
			start := runeAt(s)
			end := runeAt(e)
			m.Spans = append(m.Spans, [2]int{start, end})
			spans++
			s, e = w.m.next(f, e)
		}
		m.Col = m.Spans[0][0]
		out = append(out, m)
	}
	return out
}
