package app

import (
	"io/fs"
	"sync"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/files"
)

const pathFactFor = 2 * time.Second

const pathFactWait = 2 * time.Millisecond

const pathFactsKept = 4096

type pathFact struct {
	exists, dir bool
	mode        fs.FileMode
	real        string
}

func readPathFact(fsys files.FS, p string) pathFact {
	f := pathFact{real: p}
	if st, err := fsys.Stat(p); err == nil {
		f.exists, f.dir, f.mode = true, st.IsDir(), st.Mode()
	}
	if real, err := fsys.EvalSymlinks(p); err == nil {
		f.real = real
	}
	return f
}

type pathFactEntry struct {
	fact pathFact
	at   time.Time
	have bool
	read chan struct{}
}

type pathFacts struct {
	mu sync.Mutex
	m  map[string]*pathFactEntry
}

type pathLook struct {
	a        *App
	until    time.Time
	pending  bool
	waitedUp bool
	click    bool
	reads    []chan struct{}
	last     bool
}

func (a *App) frameLook() *pathLook {
	return &pathLook{a: a, until: time.Now().Add(pathFactWait)}
}

const clickTries = 5

func (a *App) afterReads(do func(l *pathLook)) {
	a.afterReadsTry(do, 1)
}

func (a *App) afterReadsTry(do func(l *pathLook), try int) {
	l := &pathLook{a: a, click: true, last: try >= clickTries}
	do(l)
	if !l.reading() {
		return
	}
	reads := l.reads
	a.background(func() {
		for _, read := range reads {
			<-read
		}
		a.post(func() { a.afterReadsTry(do, try+1) })
	})
}

func (l *pathLook) reading() bool {
	return l.click && l.pending && !l.last
}

func (l *pathLook) fact(p string) pathFact {
	f, fresh := l.a.pathFact(p, l)
	if !fresh {
		l.pending = true
	}
	if f.real == "" {
		f.real = p
	}
	return f
}

func (a *App) pathFact(p string, l *pathLook) (pathFact, bool) {
	c := &a.pathFacts
	c.mu.Lock()
	if c.m == nil || len(c.m) > pathFactsKept {
		c.m = map[string]*pathFactEntry{}
	}
	e := c.m[p]
	if e == nil {
		e = &pathFactEntry{}
		c.m[p] = e
	}
	if e.have && time.Since(e.at) < pathFactFor {
		f := e.fact
		c.mu.Unlock()
		return f, true
	}
	started := false
	if e.read == nil {
		e.read = make(chan struct{})
		started = true
	}
	read, f, have := e.read, e.fact, e.have
	c.mu.Unlock()

	if started {
		a.readPath(func() {
			fact := readPathFact(a.Files, p)
			c.mu.Lock()
			e.fact, e.at, e.have, e.read = fact, time.Now(), true, nil
			c.mu.Unlock()
			close(read)
			if a.OnOutput != nil {
				a.OnOutput()
			}
		})
	}
	if !have && !l.click && !l.waitedUp {
		if wait := time.Until(l.until); wait > 0 {
			select {
			case <-read:
				c.mu.Lock()
				f = e.fact
				c.mu.Unlock()
				return f, true
			case <-time.After(wait):
			}
		}
		l.waitedUp = true
	}
	select {
	case <-read:
		c.mu.Lock()
		f = e.fact
		c.mu.Unlock()
		return f, true
	default:
	}
	if l.click {
		l.reads = append(l.reads, read)
	}
	return f, false
}

func (a *App) readPath(read func()) {
	if a.PathReads != nil {
		a.PathReads(read)
		return
	}
	read()
}
