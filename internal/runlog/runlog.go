package runlog

import (
	"bytes"
	"log"
	"path/filepath"

	"github.com/ThreeDotsLabs/bento/internal/files"
)

func Write(fsys files.FS, path string, lines <-chan string, perRun, keep int) {
	f := open(fsys, path, keep)
	if f != nil {
		defer f.Close()
	}
	for range perRun {
		l, ok := <-lines
		if !ok {
			return
		}
		if f == nil {
			continue
		}
		if _, err := f.WriteString(l); err != nil {
			log.Printf("runlog: %s: %v", filepath.Base(path), err)
			f.Close()
			f = nil
		}
	}
}

func open(fsys files.FS, path string, keep int) files.File {
	if path == "" {
		return nil
	}
	if err := fsys.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		log.Printf("runlog: %v", err)
		return nil
	}
	if before, err := fsys.ReadFile(path); err == nil && len(before) > 0 {
		kept := lastLines(before, keep)
		if kept[len(kept)-1] != '\n' {
			kept = append(kept, '\n')
		}
		if len(kept) != len(before) {
			if err := fsys.WriteFile(path, kept, 0o644); err != nil {
				log.Printf("runlog: %v", err)
				return nil
			}
		}
	}
	f, err := fsys.OpenFile(path, files.O_APPEND|files.O_CREATE|files.O_WRONLY, 0o644)
	if err != nil {
		log.Printf("runlog: %v", err)
		return nil
	}
	return f
}

func lastLines(b []byte, n int) []byte {
	end := len(b)
	if end > 0 && b[end-1] == '\n' {
		end--
	}
	at := end
	for range n {
		i := bytes.LastIndexByte(b[:at], '\n')
		if i < 0 {
			return b
		}
		at = i
	}
	return b[at+1:]
}
