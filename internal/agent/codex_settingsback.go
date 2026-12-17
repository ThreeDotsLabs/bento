package agent

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"sync"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/crash"
	"github.com/ThreeDotsLabs/bento/internal/files"
	"github.com/ThreeDotsLabs/bento/internal/settingsback"
)

func codexSettingsBack(fsys files.FS, private, source string, gave []byte, dir string, seen *settingsback.Seen) error {
	now, agentAt, err := readPrivateConfig(fsys, private)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	keys := settingsback.CodexKeys
	baseV, err := settingsback.ReadTOML(gave, keys)
	if err != nil {
		return fmt.Errorf("what bento gave Codex: %w", err)
	}
	agentV, err := settingsback.ReadTOML(now, keys)
	if err != nil {
		return fmt.Errorf("what Codex wrote: %w", err)
	}
	if real, err := fsys.EvalSymlinks(source); err == nil {
		source = real
	}
	times := ""
	if dir != "" {
		times = settingsback.RecordFile(dir, source)
	}
	mac, err := fsys.ReadFile(source)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	macV, err := settingsback.ReadTOML(mac, keys)
	if err != nil {
		return fmt.Errorf("your %s: %w", source, err)
	}
	var macAt time.Time
	if st, err := fsys.Stat(source); err == nil {
		macAt = st.ModTime()
	}
	macKeyAt := func(string) time.Time { return macAt }
	if b, err := fsys.ReadFile(times); times != "" && err == nil {
		var r settingsback.Record
		if json.Unmarshal(b, &r) == nil {
			macKeyAt = func(key string) time.Time {
				if macAt.After(r.Mtime) && !sameValue(r.Values, macV, key) {
					return macAt
				}
				return r.Of(key)
			}
		}
	}
	agentKeyAt := func(string) time.Time { return agentAt }
	if seen != nil {
		if _, ok := seen.Mtime(private); ok {
			agentKeyAt = func(key string) time.Time { return seen.At(private, key) }
		}
	}
	agentLater := func(key string) bool { return agentKeyAt(key).After(macKeyAt(key)) }
	changes, _ := settingsback.Merge(baseV, agentV, macV, keys, agentLater)
	if len(changes) == 0 || dir == "" {
		return nil
	}
	offer := settingsback.Offer{Target: source}
	for _, c := range changes {
		offer.Changes = append(offer.Changes, settingsback.OfferChange{Change: c, At: agentKeyAt(c.Key)})
	}
	b, err := json.Marshal(offer)
	if err != nil {
		return err
	}
	name := filepath.Join(dir, fmt.Sprintf("%s%d%s", settingsback.OfferPrefix, time.Now().UnixNano(), settingsback.OfferSuffix))
	if err := fsys.WriteFile(name+".tmp", b, 0o600); err != nil {
		return err
	}
	return fsys.Rename(name+".tmp", name)
}

const maxPrivateConfig = 8 << 20

func readPrivateConfig(fsys files.FS, file string) ([]byte, time.Time, error) {
	root, err := files.OpenFenced(fsys, filepath.Dir(file))
	if err != nil {
		return nil, time.Time{}, err
	}
	defer root.Close()
	f, err := files.OpenPlain(root, filepath.Base(file))
	if err != nil {
		return nil, time.Time{}, err
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return nil, time.Time{}, err
	}
	b, err := files.ReadAllMax(f, file, maxPrivateConfig)
	return b, st.ModTime(), err
}

func sameValue(a, b settingsback.Values, key string) bool {
	x, xok := a[key]
	y, yok := b[key]
	return xok == yok && x == y
}

var codexLookEvery = 5 * time.Second

type codexLook struct {
	fsys files.FS
	file string
	seen settingsback.Seen
	done chan struct{}
	once sync.Once
}

func lookAtCodexConfig(fsys files.FS, file string) *codexLook {
	l := &codexLook{fsys: fsys, file: file, done: make(chan struct{})}
	l.note()
	crash.Go("looking at Codex's config", func() {
		t := time.NewTicker(codexLookEvery)
		defer t.Stop()
		for {
			select {
			case <-l.done:
				return
			case <-t.C:
				l.note()
			}
		}
	})
	return l
}

func (l *codexLook) note() {
	b, at, err := readPrivateConfig(l.fsys, l.file)
	if err != nil {
		return
	}
	if was, ok := l.seen.Mtime(l.file); ok && was.Equal(at) {
		return
	}
	v, err := settingsback.ReadTOML(b, settingsback.CodexKeys)
	if err != nil {
		return
	}
	l.seen.Note(l.file, v, at, time.Now())
}

func (l *codexLook) stop() *settingsback.Seen {
	if l == nil {
		return nil
	}
	l.once.Do(func() { close(l.done) })
	l.note()
	return &l.seen
}
