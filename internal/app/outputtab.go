package app

import (
	"path/filepath"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/files"
	"github.com/ThreeDotsLabs/bento/internal/osdirs"
	"github.com/ThreeDotsLabs/bento/internal/said"
)

const OutputKept = 7 * 24 * time.Hour

func DefaultOutputDir(fsys files.FS) string {
	home, err := fsys.UserHomeDir()
	if err != nil {
		return ""
	}
	return osdirs.Log(home, "output")
}

func (a *App) openOutputTab(now time.Time, ev core.OutputTabRequested) {
	text := said.Scrub(ev.Text)
	if ev.Terminal {
		a.openOutputInTerminal(now, ev.WorktreeID, ev.Name, text)
		return
	}
	dir := a.OutputDir
	if dir == "" {
		dir = filepath.Join(a.Files.TempDir(), "bento-output")
	}
	name := strings.Map(func(r rune) rune {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '.', r == '_':
			return r
		}
		return '-'
	}, ev.Name)
	if name == "" {
		name = "output"
	}
	pattern := name + now.Format("-20060102-150405") + "-*.log"
	body, line := outputAsRead(text)
	a.background(func() {
		path, err := writeOutput(a.Files, dir, pattern, body)
		sweepOutput(a.Files, dir)
		a.post(func() {
			now := a.now()
			if err != nil {
				a.apply(now, core.AddNotice{Notice: core.Notice{Title: "Could not open the output in a tab", Body: "bento couldn't write it to " + dir + ": " + said.Of(err) + "."}})
				return
			}
			a.apply(now, core.OpenFile{WorktreeID: ev.WorktreeID, Path: path, Scratch: true, Pin: true, Line: line,
				Title: core.OutputTabTitle(cmpOr(ev.Name, "output")), ReadOnly: true})
		})
	})
}

func outputAsRead(out string) (string, int) {
	_, at := said.WhyAt(out)
	return strings.Join(said.Lines(out), "\n") + "\n", at + 1
}

func (a *App) openOutputInTerminal(now time.Time, wtID core.ID, title, text string) {
	a.background(func() {
		f, err := a.Files.CreateTemp("", "bento-output-*.txt")
		if err == nil {
			_, err = f.WriteString(text)
			if cerr := f.Close(); err == nil {
				err = cerr
			}
		}
		a.post(func() {
			now := a.now()
			if err != nil {
				a.apply(now, core.AddNotice{Notice: core.Notice{Title: "Could not open the output in a tab", Body: "bento couldn't write it to a file of its own: " + said.Of(err) + "."}})
				return
			}
			name := f.Name()
			a.openTaskTab(now, core.NewTab{WorktreeID: wtID, Kind: core.PaneTask, Title: title, Command: "cat " + shellQuoteApp(name) + "; rm -f " + shellQuoteApp(name)},
				func(time.Time, func()) {}, nil)
		})
	})
}

func writeOutput(fsys files.FS, dir, pattern, body string) (string, error) {
	if err := fsys.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	f, err := fsys.CreateTemp(dir, pattern)
	if err != nil {
		return "", err
	}
	_, err = f.Write([]byte(body))
	if err == nil {
		err = f.Chmod(0o444)
	}
	if err1 := f.Close(); err == nil {
		err = err1
	}
	return f.Name(), err
}

func sweepOutput(fsys files.FS, dir string) {
	entries, err := fsys.ReadDir(dir)
	if err != nil {
		return
	}
	for _, e := range entries {
		if info, err := e.Info(); err == nil && time.Since(info.ModTime()) > OutputKept {
			_ = fsys.Remove(filepath.Join(dir, e.Name()))
		}
	}
}
