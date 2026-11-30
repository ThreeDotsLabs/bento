package outside

import (
	"slices"
	"sync"

	"github.com/ThreeDotsLabs/bento/internal/core"
)

type Fake struct {
	Kind core.AgentKind
	Dir  string

	mu      sync.Mutex
	reads   []Read
	all     int
	changed [][]string
	saves   int
}

var _ Source = (*Fake)(nil)

func (f *Fake) Queue(reads ...Read) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.reads = append(f.reads, reads...)
}

func (f *Fake) Agent() core.AgentKind { return f.Kind }
func (f *Fake) Folder() string        { return f.Dir }

func (f *Fake) ReadAll() Read {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.all++
	return f.next()
}

func (f *Fake) ReadChanged(paths []string) Read {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.changed = append(f.changed, slices.Clone(paths))
	return f.next()
}

func (f *Fake) Save() error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.saves++
	return nil
}

func (f *Fake) ReadAlls() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.all
}

func (f *Fake) Changed() [][]string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.changed)
}

func (f *Fake) Saves() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.saves
}

func (f *Fake) next() Read {
	if len(f.reads) == 0 {
		return Read{}
	}
	r := f.reads[0]
	f.reads = f.reads[1:]
	return r
}
