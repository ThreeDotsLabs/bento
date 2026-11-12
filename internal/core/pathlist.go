package core

import (
	"slices"
	"sync"
)

const indexFrom = 64

type pathIndex struct {
	first *string
	n     int
	last  string
	set   map[string]struct{}
}

var pathIndexes struct {
	mu   sync.Mutex
	next int
	all  [8]pathIndex
}

func hasPath(list []string, p string) bool {
	if len(list) < indexFrom {
		return slices.Contains(list, p)
	}
	_, ok := pathSetOf(list)[p]
	return ok
}

func pathSetOf(list []string) map[string]struct{} {
	first, n, last := &list[0], len(list), list[len(list)-1]
	pathIndexes.mu.Lock()
	defer pathIndexes.mu.Unlock()
	for _, ix := range pathIndexes.all {
		if ix.first == first && ix.n == n && ix.last == last {
			return ix.set
		}
	}
	set := make(map[string]struct{}, n)
	for _, p := range list {
		set[p] = struct{}{}
	}
	pathIndexes.all[pathIndexes.next] = pathIndex{first: first, n: n, last: last, set: set}
	pathIndexes.next = (pathIndexes.next + 1) % len(pathIndexes.all)
	return set
}

func addAll(list, paths []string) []string {
	if len(paths) == 1 {
		return add(list, paths[0])
	}
	have := make(map[string]struct{}, len(list)+len(paths))
	for _, p := range list {
		have[p] = struct{}{}
	}
	for _, p := range paths {
		if _, ok := have[p]; !ok {
			have[p] = struct{}{}
			list = append(list, p)
		}
	}
	return list
}

func removeAll(list, paths []string) []string {
	if len(paths) == 1 {
		return remove(list, paths[0])
	}
	drop := make(map[string]struct{}, len(paths))
	for _, p := range paths {
		drop[p] = struct{}{}
	}
	out := list[:0:0]
	for _, v := range list {
		if _, ok := drop[v]; !ok {
			out = append(out, v)
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}
