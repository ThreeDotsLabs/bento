package grep

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"io/fs"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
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
	MaxFileSize      = 256 << 20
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
	Dirs                            []string
}

func (q Query) Equal(o Query) bool {
	return q.Text == o.Text && q.Regex == o.Regex && q.CaseSensitive == o.CaseSensitive && q.WholeWord == o.WholeWord && q.Mask == o.Mask && slices.Equal(q.Dirs, o.Dirs)
}

func InDirs(p string, dirs []string) bool {
	if len(dirs) == 0 {
		return true
	}
	for _, d := range dirs {
		d = strings.Trim(d, "/")
		if d == "" || d == "." || p == d || strings.HasPrefix(p, d+"/") {
			return true
		}
	}
	return false
}

type Match struct {
	Worktree string
	Path     string
	Line     int
	Col      int
	Text     string
	Spans    [][2]int
}

type Stats struct {
	Files, Matches int
	Scanned        int
	TooLarge       int
	LinksOut       int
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

	dir, err := fsys.OpenRoot(root)
	if err != nil {
		return Stats{}, err
	}
	defer dir.Close()

	work, stop := context.WithCancel(ctx)
	defer stop()
	var scanned, tooLarge, linksOut atomic.Int64
	jobs := make(chan job, 64)
	results := make(chan found, 64)

	crash.Go("listing files to search", func() {
		defer close(jobs)
		send := func(j job) bool {
			select {
			case jobs <- j:
				return true
			case <-work.Done():
				return false
			}
		}
		many, batching := fsys.(files.ManyReader)
		var batch []string
		var reading sync.WaitGroup
		defer reading.Wait()
		slots := make(chan struct{}, batchesAtOnce)
		var refusedOnce sync.Once
		refused := make(chan struct{})
		readBatch := func(batch []string) {
			defer reading.Done()
			defer func() { <-slots }()
			names := make([]string, len(batch))
			for i, p := range batch {
				names[i] = filepath.Join(root, filepath.FromSlash(p))
			}
			reads, ok := many.ReadMany(names, manyMost(m))
			if !ok {
				refusedOnce.Do(func() { close(refused) })
			}
			for i, p := range batch {
				j := job{p: p}
				if ok {
					j.pre = &reads[i]
				}
				if !send(j) {
					return
				}
			}
		}
		flush := func() bool {
			if len(batch) == 0 {
				return true
			}
			select {
			case <-refused:
				batching = false
			default:
			}
			if !batching {
				for _, p := range batch {
					if !send(job{p: p}) {
						return false
					}
				}
				batch = batch[:0]
				return true
			}
			select {
			case slots <- struct{}{}:
			case <-work.Done():
				return false
			}
			reading.Add(1)
			b := slices.Clone(batch)
			crash.Go("grep", func() { readBatch(b) })
			batch = batch[:0]
			return true
		}
		for _, p := range paths {
			if !InDirs(p, q.Dirs) || !mk.allows(p) {
				continue
			}
			if _, over := overlay[p]; over || !batching {
				if !send(job{p: p}) {
					return
				}
				continue
			}
			if batch = append(batch, p); len(batch) == batchOf && !flush() {
				return
			}
		}
		flush()
	})
	var wg sync.WaitGroup
	for range workers() {
		wg.Add(1)
		crash.Go("searching files", func() {
			defer wg.Done()
			w := worker{dir: dir, ctx: work, m: m, overlay: overlay, scanned: &scanned, tooLarge: &tooLarge, linksOut: &linksOut}
			for j := range jobs {
				if work.Err() != nil {
					return
				}
				if ms := w.search(j); len(ms) > 0 {
					select {
					case results <- found{j.p, ms}:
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
		s.Scanned, s.TooLarge, s.LinksOut = int(scanned.Load()), int(tooLarge.Load()), int(linksOut.Load())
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
	dir                         files.Root
	ctx                         context.Context
	m                           *matcher
	overlay                     Overlay
	scanned, tooLarge, linksOut *atomic.Int64
	buf, low                    []byte
}

func (w *worker) search(j job) []Match {
	p := j.p
	data, ok := w.readJob(j)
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
	name := filepath.Clean(filepath.FromSlash(p))
	if !filepath.IsLocal(name) {
		return nil, false
	}
	f, err := files.OpenPlain(w.dir, name)
	if err != nil {
		if files.LeadsOut(err) {
			w.linksOut.Add(1)
		}
		return nil, false
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return nil, false
	}
	if w.m.re != nil && info.Size() > MaxRegexFileSize || info.Size() > MaxFileSize {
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
		rest, err := io.ReadAll(io.LimitReader(f, MaxFileSize-int64(n)+1))
		if err != nil {
			return nil, false
		}
		if int64(n+len(rest)) > MaxFileSize {
			w.tooLarge.Add(1)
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

type job struct {
	p   string
	pre *files.Read
}

const (
	batchOf       = 64
	batchesAtOnce = 4
)

func manyMost(m *matcher) int64 {
	if m.re != nil {
		return MaxRegexFileSize
	}
	return 8 << 20
}

func (w *worker) readJob(j job) ([]byte, bool) {
	if j.pre == nil {
		return w.read(j.p)
	}
	r := j.pre
	switch {
	case r.Info != nil && r.Info.Mode()&fs.ModeSymlink != 0:
		return w.read(j.p)
	case r.TooLarge && w.m.re != nil:
		w.tooLarge.Add(1)
		return nil, false
	case r.TooLarge:
		return w.read(j.p)
	case r.Err != nil || r.Info == nil || !r.Info.Mode().IsRegular():
		return nil, false
	}
	return r.Data, true
}
