package ui

import "time"

type repoFacts struct {
	def       string
	local     []string
	all       []string
	noCommits bool
}

type cachedRepo struct {
	facts repoFacts
	known bool
	read  chan repoFacts
}

const repoFirstWait = 60 * time.Millisecond

func (u *UI) askRepo(dir string) (facts repoFacts, known, landed bool) {
	c := u.repoOf(dir)
	if c.read == nil {
		c.read = u.readRepo(dir)
		if !c.known {
			takeRepo(c, time.After(repoFirstWait))
		}
	}
	takeRepo(c, nil)
	return c.facts, c.known, c.read == nil
}

func (u *UI) repoLanded(dir string) (repoFacts, bool) {
	c := u.repoOf(dir)
	takeRepo(c, nil)
	if c.read != nil {
		u.WakeAt(u.now.Add(40 * time.Millisecond))
		return repoFacts{}, false
	}
	return c.facts, true
}

func (u *UI) repoOf(dir string) *cachedRepo {
	if u.repoCache == nil {
		u.repoCache = map[string]*cachedRepo{}
	}
	c := u.repoCache[dir]
	if c == nil {
		c = &cachedRepo{}
		u.repoCache[dir] = c
	}
	return c
}

func (u *UI) readRepo(dir string) chan repoFacts {
	ch := make(chan repoFacts, 1)
	repos := u.repos
	read := func() {
		ch <- repoFacts{def: repos.DefaultBranch(dir), local: repos.LocalBranches(dir), all: repos.Branches(dir), noCommits: repos.NoCommits(dir)}
	}
	if u.repoReads == nil {
		read()
	} else {
		u.repoReads(read)
	}
	return ch
}

func takeRepo(c *cachedRepo, wait <-chan time.Time) {
	if c.read == nil {
		return
	}
	if wait == nil {
		select {
		case f := <-c.read:
			c.facts, c.known, c.read = f, true, nil
		default:
		}
		return
	}
	select {
	case f := <-c.read:
		c.facts, c.known, c.read = f, true, nil
	case <-wait:
	}
}

func (u *UI) SetRepoReads(run func(read func())) { u.repoReads = run }
