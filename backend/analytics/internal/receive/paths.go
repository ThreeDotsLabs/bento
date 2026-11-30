package receive

import "sync"

type pathsOnce struct {
	mu   sync.Mutex
	done map[string]bool
	busy map[string]bool
}

func (p *pathsOnce) start(version string) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.done[version] || p.busy[version] {
		return false
	}
	p.busy[version] = true
	return true
}

func (p *pathsOnce) finish(version string, ok bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	delete(p.busy, version)
	if ok {
		p.done[version] = true
	}
}
