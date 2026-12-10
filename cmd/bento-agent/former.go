package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/sandbox"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/launchnote"
)

func joinFormers(home, configDir string, a sandbox.BootAgent) {
	if a.FormerProjects == "" || !a.Resume && a.ForkFrom == "" {
		return
	}
	dir := configDir
	if dir == "" {
		dir = filepath.Join(home, ".claude")
	}
	for _, id := range []string{a.SessionID, a.ForkFrom} {
		joined, err := joinFormer(a.FormerProjects, filepath.Join(dir, "projects"), id)
		if err != nil {
			fmt.Fprintf(out, "bento: a part of claude's conversation %s in this space's shared volume couldn't be joined into your Mac's\n", id)
			note(launchnote.Note{Kind: launchnote.KindWarning, Line: err.Error()})
		}
		for _, folder := range joined {
			fmt.Fprintf(out, "bento: claude's conversation %s had a part in this space's shared volume (%s): joined into your Mac's\n", id, folder)
		}
	}
}

func joinFormer(former, projects, id string) ([]string, error) {
	if former == "" || id == "" || filepath.Base(id) != id {
		return nil, nil
	}
	found, err := filepath.Glob(filepath.Join(former, "*", id+".jsonl"))
	if err != nil {
		return nil, err
	}
	var joined []string
	for _, from := range found {
		folder := filepath.Base(filepath.Dir(from))
		dir := filepath.Join(projects, folder)
		if st, err := os.Stat(dir); err != nil || !st.IsDir() {
			continue
		}
		to := filepath.Join(dir, id+".jsonl")
		stamp := time.Now().UTC().Format("20060102T150405Z")
		if newest(to) > newest(from) {
			if err := os.Rename(from, from+".stale-"+stamp); err != nil {
				return joined, err
			}
			continue
		}
		if err := joinFile(from, to); err != nil {
			return joined, fmt.Errorf("joining %s's part from the shared volume: %w", folder, err)
		}
		if err := copyMissing(filepath.Join(filepath.Dir(from), id), filepath.Join(dir, id)); err != nil {
			return joined, fmt.Errorf("joining %s's subagents from the shared volume: %w", folder, err)
		}
		if err := os.Rename(from, from+".joined-"+stamp); err != nil {
			return joined, err
		}
		joined = append(joined, folder)
	}
	return joined, nil
}

func joinFile(src, dst string) error {
	have := map[string]bool{}
	if err := eachLine(dst, func(line []byte) { have[lineKey(line)] = true }); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	var add bytes.Buffer
	if err := eachLine(src, func(line []byte) {
		if k := lineKey(line); !have[k] {
			have[k] = true
			add.Write(line)
			add.WriteByte('\n')
		}
	}); err != nil {
		return err
	}
	if add.Len() == 0 {
		return nil
	}
	f, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_APPEND, 0o600)
	if err != nil {
		return err
	}
	_, err = f.Write(add.Bytes())
	return errors.Join(err, f.Close())
}

func newest(path string) string {
	var last string
	_ = eachLine(path, func(line []byte) {
		var e struct {
			Timestamp string `json:"timestamp"`
		}
		if json.Unmarshal(line, &e) == nil && e.Timestamp > last {
			last = e.Timestamp
		}
	})
	return last
}

func lineKey(line []byte) string {
	var e struct {
		UUID string `json:"uuid"`
	}
	if json.Unmarshal(line, &e) == nil && e.UUID != "" {
		return "uuid:" + e.UUID
	}
	return "line:" + string(line)
}

func eachLine(path string, fn func([]byte)) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	r := bufio.NewReader(f)
	for {
		line, err := r.ReadBytes('\n')
		if line = bytes.TrimRight(line, "\r\n"); len(line) > 0 {
			fn(line)
		}
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
	}
}

func copyMissing(src, dst string) error {
	return filepath.WalkDir(src, func(p string, d fs.DirEntry, err error) error {
		if errors.Is(err, fs.ErrNotExist) && p == src {
			return nil
		}
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(src, p)
		to := filepath.Join(dst, rel)
		if d.IsDir() {
			return os.MkdirAll(to, 0o700)
		}
		if !d.Type().IsRegular() {
			return nil
		}
		if _, err := os.Lstat(to); err == nil {
			return nil
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		return os.WriteFile(to, b, 0o600)
	})
}
