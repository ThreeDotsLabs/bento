package notify

import (
	"embed"
	"fmt"
	"os/exec"
	"path/filepath"
	"runtime"
	"sync"

	"github.com/ThreeDotsLabs/bento/internal/crash"
	"github.com/ThreeDotsLabs/bento/internal/files"
)

//go:embed sounds/*.wav
var sounds embed.FS

type SystemPlayer struct {
	fsys files.FS
	once sync.Once
	dir  string
	err  error
}

func NewSystemPlayer(fsys files.FS) *SystemPlayer { return &SystemPlayer{fsys: fsys} }

func (p *SystemPlayer) Play(kind Kind, custom string) error {
	path := custom
	if path == "" {
		p.once.Do(func() { p.dir, p.err = extract(p.fsys) })
		if p.err != nil {
			return p.err
		}
		path = filepath.Join(p.dir, kind.String()+".wav")
	}
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.Command("afplay", path)
	default:
		if _, err := exec.LookPath("paplay"); err == nil {
			cmd = exec.Command("paplay", path)
		} else {
			cmd = exec.Command("aplay", "-q", path)
		}
	}
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("playing %s: %w", path, err)
	}
	crash.Go("waiting for the notifier", func() { _ = cmd.Wait() })
	return nil
}

func extract(fsys files.FS) (string, error) {
	dir, err := fsys.MkdirTemp("", "bento-sounds")
	if err != nil {
		return "", err
	}
	for _, k := range Kinds {
		name := k.String() + ".wav"
		b, err := sounds.ReadFile("sounds/" + name)
		if err != nil {
			return "", err
		}
		if err := fsys.WriteFile(filepath.Join(dir, name), b, 0o644); err != nil {
			return "", err
		}
	}
	return dir, nil
}

type SystemToaster struct{}

func NewSystemToaster() *SystemToaster { return &SystemToaster{} }

func (SystemToaster) Toast(t Toast) error {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		script := fmt.Sprintf("display notification %q with title %q subtitle %q", t.Body, t.Title, t.Subtitle)
		cmd = exec.Command("osascript", "-e", script)
	default:
		body := t.Body
		if t.Subtitle != "" {
			body = t.Subtitle + "\n" + body
		}
		cmd = exec.Command("notify-send", t.Title, body)
	}
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("notification: %w", err)
	}
	crash.Go("waiting for the notifier", func() { _ = cmd.Wait() })
	return nil
}
