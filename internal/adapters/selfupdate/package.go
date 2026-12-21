package selfupdate

import (
	"context"
	"io/fs"
	"os"
	"os/exec"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/files"
)

const (
	PackageDeb = "deb"
	PackageRPM = "rpm"
	PackageAUR = "aur"
)

const (
	PackageMarker     = "/usr/lib/bento/package"
	PackageExecutable = "/usr/bin/bento"
	aptSource         = "/etc/apt/sources.list.d/bento.sources"
	dnfSource         = "/etc/yum.repos.d/bento.repo"
)

const packageLookEvery = 3 * time.Second

type Package struct {
	runner
	Version, Kind, Target string
	Arch                  string
	Latest                func(ctx context.Context) (string, error)
	Installed             func() (string, error)
	Look                  func(name string) (string, error)
	Read                  func(name string) ([]byte, error)

	stat     func(name string) (fs.FileInfo, error)
	typ      func(command string)
	latest   string
	running  fs.FileInfo
	disabled bool
}

func NewPackage(fsys files.FS, version, kind, target, goarch string, installed func() (string, error), wake func()) *Package {
	p := &Package{
		Version: version, Kind: kind, Target: target, Arch: goarch,
		Latest: latestRelease, Installed: installed,
		Look: exec.LookPath, Read: os.ReadFile, stat: os.Stat,
	}
	p.Wake = wake
	p.disabled = checkDisabled(fsys)
	p.running, _ = p.stat(target)
	return p
}

func (p *Package) TypeWith(typ func(command string)) {
	p.mu.Lock()
	p.typ = typ
	p.mu.Unlock()
}

func (p *Package) Start() {
	command := p.UpdateCommand()
	p.mu.Lock()
	typ := p.typ
	p.mu.Unlock()
	if command != "" && typ != nil {
		typ(command)
	}
}

func (p *Package) StartBuild() { p.Start() }

func (p *Package) Cancel() {}

func (p *Package) UpdateCommand() string {
	p.mu.Lock()
	latest, offered := p.latest, p.status.Available && !p.status.Ready
	p.mu.Unlock()
	if !offered {
		return ""
	}
	return p.command(latest)
}

func (p *Package) command(version string) string {
	has := func(name string) bool { _, err := p.Look(name); return err == nil }
	file := releaseFile(version, "bento-linux-"+p.Arch+"."+p.Kind)
	switch p.Kind {
	case PackageDeb:
		if p.sourceOn(aptSource, "enabled: no") {
			return "sudo apt update && sudo apt install --only-upgrade bento"
		}
		return `f=$(mktemp --suffix=.deb) && curl -fL -o "$f" ` + file + ` && chmod 644 "$f" && sudo apt install "$f"`
	case PackageRPM:
		switch {
		case has("dnf") && p.sourceOn(dnfSource, "enabled=0"):
			return "sudo dnf upgrade --refresh bento"
		case has("dnf"):
			return "sudo dnf install " + file
		default:
			return "sudo zypper install " + file
		}
	case PackageAUR:
		return `cd "$(mktemp -d)" && curl -fLO ` + releaseFile(version, "PKGBUILD") + " && makepkg -si"
	}
	return ""
}

func (p *Package) sourceOn(name, off string) bool {
	data, err := p.Read(name)
	if err != nil {
		return false
	}
	for _, line := range strings.Split(strings.ToLower(string(data)), "\n") {
		line = strings.TrimSpace(line)
		if k, v, ok := strings.Cut(line, "="); ok {
			line = strings.TrimSpace(k) + "=" + strings.TrimSpace(v)
		}
		if line == off {
			return false
		}
	}
	return true
}

func (p *Package) Run(ctx context.Context) {
	tick, look := time.NewTicker(brewCheckEvery), time.NewTicker(packageLookEvery)
	defer tick.Stop()
	defer look.Stop()
	p.check(ctx)
	for {
		select {
		case <-look.C:
			p.lookAtDisk()
		case <-tick.C:
			p.check(ctx)
		case <-ctx.Done():
			return
		}
	}
}

func (p *Package) check(ctx context.Context) {
	if p.disabled || p.Snapshot().Ready {
		return
	}
	c, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	latest, err := p.Latest(c)
	if err != nil || ctx.Err() != nil {
		return
	}
	p.mu.Lock()
	p.latest = latest
	p.mu.Unlock()
	p.set(func(s *Status) {
		s.Available = newerVersion(latest, p.Version) || p.Force
		s.Latest = strings.TrimPrefix(latest, "v")
	})
}

func (p *Package) lookAtDisk() {
	now, err := p.stat(p.Target)
	if err != nil || p.running != nil && os.SameFile(now, p.running) {
		return
	}
	version, err := p.Installed()
	if err != nil {
		return
	}
	p.running = now
	ready := version != p.Version
	if ready == p.Snapshot().Ready {
		return
	}
	p.set(func(s *Status) { s.Ready = ready })
}
