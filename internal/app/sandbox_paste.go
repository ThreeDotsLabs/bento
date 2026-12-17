package app

import (
	"os"
	"path/filepath"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/agent"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/files"
	"github.com/ThreeDotsLabs/bento/internal/sandbox"
)

const MaxPaste = 32 << 20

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

const pasteSaidFor = refusedFor

func (a *App) saidOnPaste(now time.Time, title, body string) {
	a.apply(now, core.AddNotice{Notice: core.Notice{Title: title, Body: body, Until: now.Add(pasteSaidFor)}})
}

func writeAtomic(fsys files.FS, name string, b []byte, mode os.FileMode) error {
	dir := filepath.Dir(name)
	if err := fsys.MkdirAll(filepath.Dir(dir), 0o755); err != nil {
		return err
	}
	r, rel, err := inOwn(fsys, dir)
	if err != nil {
		return err
	}
	defer r.Close()
	if err := r.MkdirAll(rel, 0o755); err != nil {
		return err
	}
	return files.Replace(r, filepath.Join(rel, filepath.Base(name)), b, mode)
}

func (a *App) copyFromSandbox(ev agent.Event) {
	if !a.inSandbox(ev.PaneID) || a.Sandbox.Pasteboard == nil {
		return
	}
	if ev.Prompt == "" || len(ev.Prompt) > MaxPaste {
		return
	}
	if _, wt, _, ok := a.State.Pane(ev.PaneID); ok && wt.RemEnv != "" {
		a.waitRemEnvCopy(ev.PaneID, ev.Prompt)
		return
	}
	if a.copyMissing(a.Sandbox.Pasteboard) {
		return
	}
	a.Sandbox.Pasteboard.SetText(ev.Prompt)
	a.copyFailed(a.Sandbox.Pasteboard)
}

func (a *App) inSandbox(paneID core.ID) bool {
	if _, ok := a.sbx.containers[paneID]; ok {
		return true
	}
	_, wt, p, ok := a.State.Pane(paneID)
	_, running := a.sessions.lookup(paneID)
	if ok && running && wt.RemEnv != "" && p.RemEnvTerm != "" {
		return true
	}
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

const noStandIn = "bento couldn't write its pbcopy for the Mac sandbox"

func (a *App) macStandIns() (string, error) {
	dir := filepath.Join(a.sandboxCache(), "mac-bin")
	path := filepath.Join(dir, "pbcopy")
	if cur, err := a.Files.ReadFile(path); err == nil && string(cur) == pbcopyStandIn {
		return dir, nil
	}
	if err := a.Files.MkdirAll(dir, 0o755); err != nil {
		return "", fileFailed(noStandIn, err)
	}
	f, err := a.Files.CreateTemp(dir, "pbcopy-*")
	if err != nil {
		return "", fileFailed(noStandIn, err)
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
		return "", fileFailed(noStandIn, err)
	}
	return dir, nil
}

func (a *App) remEnvAgentPane(paneID core.ID) bool {
	_, wt, p, ok := a.State.Pane(paneID)
	return ok && wt.RemEnv != "" && p.Kind == core.PaneAgent
}
