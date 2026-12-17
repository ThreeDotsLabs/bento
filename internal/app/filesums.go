package app

import (
	"crypto/sha256"
	"encoding/hex"
	"sync"
)

type fileSums struct {
	mu  sync.Mutex
	sum map[fileSumKey]string
}

type fileSumKey struct {
	path      string
	size, mod int64
}

func (a *App) fileSHA256(path string) (string, error) {
	st, err := a.Files.Stat(path)
	if err != nil {
		return "", err
	}
	key := fileSumKey{path: path, size: st.Size(), mod: st.ModTime().UnixNano()}
	s := &a.sums
	s.mu.Lock()
	sum, ok := s.sum[key]
	s.mu.Unlock()
	if ok {
		return sum, nil
	}
	data, err := a.Files.ReadFile(path)
	if err != nil {
		return "", err
	}
	h := sha256.Sum256(data)
	sum = hex.EncodeToString(h[:])
	s.mu.Lock()
	if s.sum == nil {
		s.sum = map[fileSumKey]string{}
	}
	s.sum[key] = sum
	s.mu.Unlock()
	return sum, nil
}
