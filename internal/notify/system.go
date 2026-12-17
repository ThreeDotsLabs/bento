package notify

import (
	"embed"
	"fmt"
	"log"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"sync"

	"github.com/ThreeDotsLabs/bento/internal/adapters/spawn"
	"github.com/ThreeDotsLabs/bento/internal/crash"
	"github.com/ThreeDotsLabs/bento/internal/files"
)

//go:embed sounds/*.wav
var sounds embed.FS

var nativePlay func(path string) error

type SystemPlayer struct {
	fsys    files.FS
	program string
	args    []string
	lookErr error
	native  func(path string) error
	run     func(spawn.Cmd) error
	once    sync.Once
	dir     string
	err     error
}

func NewSystemPlayer(fsys files.FS) *SystemPlayer {
	p := &SystemPlayer{fsys: fsys, run: runToEnd, native: nativePlay}
	switch {
	case p.native != nil:
	case runtime.GOOS == "darwin":
		p.program, p.lookErr = exec.LookPath("afplay")
	default:
		if path, err := exec.LookPath("paplay"); err == nil {
			p.program = path
		} else {
			p.program, p.lookErr = exec.LookPath("aplay")
			p.args = []string{"-q"}
		}
	}
	return p
}

func (p *SystemPlayer) Play(kind Kind, custom string) error {
	if p.lookErr != nil {
		return fmt.Errorf("playing a sound: %w", p.lookErr)
	}
	crash.Go("playing a sound", func() {
		path := custom
		if path == "" {
			p.once.Do(func() { p.dir, p.err = extract(p.fsys) })
			if p.err != nil {
				log.Printf("notify: the built-in sounds: %v", p.err)
				return
			}
			path = filepath.Join(p.dir, kind.String()+".wav")
		}
		if p.native != nil {
			if err := p.native(path); err != nil {
				log.Printf("notify: playing %s: %v", path, err)
			}
			return
		}
		args := append(slices.Clone(p.args), path)
		if err := p.run(spawn.Cmd{Path: p.program, Args: args, Env: p.fsys.Environ()}); err != nil {
			log.Printf("notify: playing %s: %v", path, err)
		}
	})
	return nil
}

func runToEnd(c spawn.Cmd) error {
	_, _, err := c.Output()
	return err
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

type SystemToaster struct {
	fsys    files.FS
	program string
	lookErr error
	run     func(spawn.Cmd) error
}

func NewSystemToaster(fsys files.FS) *SystemToaster {
	t := &SystemToaster{fsys: fsys, run: runToEnd}
	name := "notify-send"
	if runtime.GOOS == "darwin" {
		name = "osascript"
	}
	t.program, t.lookErr = exec.LookPath(name)
	return t
}

func (s *SystemToaster) Toast(t Toast) error {
	if s.lookErr != nil {
		return fmt.Errorf("notification: %w", s.lookErr)
	}
	crash.Go("posting a notification", func() {
		if err := s.run(s.cmd(t)); err != nil {
			log.Printf("notify: notification %q: %v", t.Title, err)
		}
	})
	return nil
}

func (s *SystemToaster) ToastNow(t Toast) error {
	if s.lookErr != nil {
		return fmt.Errorf("notification: %w", s.lookErr)
	}
	if err := s.run(s.cmd(t)); err != nil {
		return fmt.Errorf("notification %q: %w", t.Title, err)
	}
	return nil
}

func (s *SystemToaster) cmd(t Toast) spawn.Cmd {
	var args []string
	switch runtime.GOOS {
	case "darwin":
		script := fmt.Sprintf("display notification %q with title %q subtitle %q", t.Body, t.Title, t.Subtitle)
		args = []string{"-e", script}
	default:
		body := t.Body
		if t.Subtitle != "" {
			body = t.Subtitle + "\n" + body
		}
		args = []string{t.Title, body}
	}
	return spawn.Cmd{Path: s.program, Args: args, Env: s.fsys.Environ()}
}
