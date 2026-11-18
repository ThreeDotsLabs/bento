package app

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"gioui.org/io/key"

	"github.com/ThreeDotsLabs/bento/internal/agent"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/files"
	"github.com/ThreeDotsLabs/bento/internal/sandbox"
)

const MaxPaste = 32 << 20

const keepPasted = 10

func (a *App) pasteDir(typ core.SandboxType, spaceID, paneID core.ID) string {
	return filepath.Join(a.paneCache(typ, spaceID, "paste"), string(paneID))
}

func (a *App) pasteTargets(s *sandboxStart) (mac, inside string) {
	mac = a.pasteDir(s.sb.Type, s.sp.ID, s.paneID)
	if s.sb.Type == core.SandboxMac {
		return mac, mac
	}
	return mac, sandbox.PasteDir
}

func (a *App) PasteImage(paneID core.ID) {
	s, ok := a.sessions[paneID]
	if !ok {
		return
	}
	dir, inside := s.pasteMac, s.pasteInside
	pb := a.Sandbox.Pasteboard
	if dir == "" || !s.agent || pb == nil {
		_ = s.terminal().Write([]byte{0x16})
		return
	}
	a.background(func() {
		name := ""
		if img := pb.Image(); len(img) > 0 && len(img) <= MaxPaste {
			name, _ = savePasted(a.Files, dir, img, a.now())
		}
		a.post(func() {
			if cur, ok := a.sessions[paneID]; !ok || cur != s {
				return
			}
			if name == "" {
				_ = s.terminal().Write([]byte{0x16})
				return
			}
			_ = s.terminal().Paste(filepath.Join(inside, name))
		})
	})
}

const pasteSaidFor = refusedFor

func (a *App) PasteWithoutText(paneID core.ID) {
	s, ok := a.sessions[paneID]
	pb := a.Sandbox.Pasteboard
	if !ok || pb == nil {
		return
	}
	dir, inside := s.pasteMac, s.pasteInside
	a.background(func() {
		img := pb.Image()
		name, saveErr := "", error(nil)
		if s.agent && dir != "" && len(img) > 0 && len(img) <= MaxPaste {
			name, saveErr = savePasted(a.Files, dir, img, a.now())
		}
		a.post(func() {
			if cur, ok := a.sessions[paneID]; !ok || cur != s || len(img) == 0 {
				return
			}
			now := a.now()
			switch {
			case !s.agent:
				a.saidOnPaste(now, "Nothing to paste in a shell: the clipboard holds an image.",
					"Images paste into agents: claude, codex. A shell takes text.")
			case dir == "":
				_, _ = s.terminal().SendKey(key.Event{Name: "V", Modifiers: key.ModCtrl, State: key.Press}, "")
			case len(img) > MaxPaste:
				a.saidOnPaste(now, fmt.Sprintf("The image is too large to paste: %d MB.", (len(img)+1<<20-1)>>20),
					fmt.Sprintf("Up to %d MB pastes into an agent.", MaxPaste>>20))
			case saveErr != nil:
				a.saidOnPaste(now, "The image couldn't be pasted.",
					fmt.Sprintf("Saving it where the sandbox reads it failed: %v.", saveErr))
			default:
				_ = s.terminal().Paste(filepath.Join(inside, name))
			}
		})
	})
}

func (a *App) saidOnPaste(now time.Time, title, body string) {
	a.apply(now, core.AddNotice{Notice: core.Notice{Title: title, Body: body, Until: now.Add(pasteSaidFor)}})
}

func savePasted(fsys files.FS, dir string, img []byte, now time.Time) (string, error) {
	name := "image-" + strings.Replace(now.Format("20060102-150405.000"), ".", "-", 1) + ".png"
	if err := writeAtomic(fsys, filepath.Join(dir, name), img, 0o644); err != nil {
		return "", err
	}
	if err := writeAtomic(fsys, filepath.Join(dir, "latest.png"), img, 0o644); err != nil {
		return "", err
	}
	old, _ := fsys.Glob(filepath.Join(dir, "image-*.png"))
	sort.Strings(old)
	for len(old) > keepPasted {
		_ = fsys.Remove(old[0])
		old = old[1:]
	}
	return name, nil
}

func writeAtomic(fsys files.FS, name string, b []byte, mode os.FileMode) error {
	if err := fsys.MkdirAll(filepath.Dir(name), 0o755); err != nil {
		return err
	}
	tmp := name + ".bento"
	if err := fsys.WriteFile(tmp, b, mode); err != nil {
		return err
	}
	if err := fsys.Chmod(tmp, mode); err != nil {
		return err
	}
	return fsys.Rename(tmp, name)
}

func (a *App) copyFromSandbox(ev agent.Event) {
	if !a.inSandbox(ev.PaneID) || a.Sandbox.Pasteboard == nil {
		return
	}
	if ev.Prompt == "" || len(ev.Prompt) > MaxPaste {
		return
	}
	a.Sandbox.Pasteboard.SetText(ev.Prompt)
}

func (a *App) inSandbox(paneID core.ID) bool {
	if _, ok := a.sbx.containers[paneID]; ok {
		return true
	}
	_, _, p, ok := a.State.Pane(paneID)
	_, running := a.sessions[paneID]
	return ok && running && p.Sandbox.Type == core.SandboxMac && p.Sandbox.Phase == core.PhaseRunning
}

const pbcopyStandIn = `#!/bin/sh
# bento's pbcopy in the Mac sandbox, which can't reach your clipboard:
# the text goes to bento, which puts it there.
if [ -z "$BENTO_HOOK_URL" ]; then
	echo "pbcopy: bento isn't reachable from here" >&2
	exit 1
fi
exec /usr/bin/curl -sf -o /dev/null --data-binary @- "$BENTO_HOOK_URL/clipboard"
`

func (a *App) macStandIns() (string, error) {
	dir := filepath.Join(a.sandboxCache(), "mac-bin")
	path := filepath.Join(dir, "pbcopy")
	if cur, err := a.Files.ReadFile(path); err == nil && string(cur) == pbcopyStandIn {
		return dir, nil
	}
	if err := a.Files.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	f, err := a.Files.CreateTemp(dir, "pbcopy-*")
	if err != nil {
		return "", err
	}
	_, err = f.WriteString(pbcopyStandIn)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = a.Files.Chmod(f.Name(), 0o755)
	}
	if err == nil {
		err = a.Files.Rename(f.Name(), path)
	}
	if err != nil {
		_ = a.Files.Remove(f.Name())
		return "", fmt.Errorf("writing bento's pbcopy for the Mac sandbox: %w", err)
	}
	return dir, nil
}
