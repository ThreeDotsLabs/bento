package machelper

import (
	"fmt"
	"io"
	"os"
	"sync"
)

const maxLog = 2 << 20

func BoundedLog(f *os.File, path string) io.Writer { return &boundedLog{f: f, path: path, max: maxLog} }

type boundedLog struct {
	mu      sync.Mutex
	f       *os.File
	path    string
	max     int64
	last    string
	repeats int
}

const foldEvery = 1000

func (b *boundedLog) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	stamp, words := logParts(string(p))
	if words != "" && words == b.last {
		b.repeats++
		if b.repeats%foldEvery == 0 {
			_, err := b.write([]byte(fmt.Sprintf("%s… said %d times so far\n", stamp, b.repeats+1)))
			return len(p), err
		}
		return len(p), nil
	}
	if b.repeats%foldEvery != 0 {
		if _, err := b.write([]byte(fmt.Sprintf("%s… said %d times\n", stamp, b.repeats+1))); err != nil {
			return 0, err
		}
	}
	b.last, b.repeats = words, 0
	return b.write(p)
}

const logStamp = len("2006/01/02 15:04:05 ")

func logParts(line string) (stamp, words string) {
	if len(line) > logStamp && line[4] == '/' && line[7] == '/' && line[13] == ':' {
		return line[:logStamp], line[logStamp:]
	}
	return "", line
}

func (b *boundedLog) write(p []byte) (int, error) {
	if st, err := b.f.Stat(); err == nil && st.Mode().IsRegular() && st.Size()+int64(len(p)) > b.max {
		if old, err := os.ReadFile(b.path); err == nil {
			_ = os.WriteFile(b.path+".1", old, 0o600)
		}
		_ = b.f.Truncate(0)
	}
	return b.f.Write(p)
}
