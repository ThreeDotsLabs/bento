package vm

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/netip"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/files"
	"github.com/ThreeDotsLabs/bento/internal/said"
)

type Runner interface {
	Run(ctx context.Context, args ...string) ([]byte, error)
}

type Limactl struct {
	Path  string
	Files files.FS
}

func (l Limactl) Run(ctx context.Context, args ...string) ([]byte, error) {
	path := l.Path
	if path == "" {
		path = "limactl"
	}
	cmd := exec.CommandContext(ctx, path, args...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		e := Failed(args, stderr.String(), l.readEnd, err)
		e.Path = path
		return out, e
	}
	return out, nil
}

type Error struct {
	Args    []string
	Output  string
	Why     string
	Stopped bool
	Path    string
	Err     error
}

func (e *Error) Error() string { return e.Said() }

func (e *Error) Unwrap() error { return e.Err }

func (e *Error) KeptOutput() string { return e.Output }

func (e *Error) Said() string {
	switch {
	case e.Stopped:
		return "The VM isn't running."
	case e.Why != "":
		return "lima said: " + e.Why
	case e.Path != "" && (errors.Is(e.Err, exec.ErrNotFound) || errors.Is(e.Err, fs.ErrNotExist)):
		return "limactl isn't at " + e.Path + ": install Lima again (brew install lima)."
	}
	if how := said.Of(e.Err); strings.HasPrefix(how, "it ") {
		return "lima" + strings.TrimPrefix(how, "it") + " and said nothing."
	} else if how != "" {
		return how
	}
	return "lima said nothing."
}

const maxOutput = 16 << 10

var stoppedLine = regexp.MustCompile(`^instance "[^"]+" is stopped`)

var haLog = regexp.MustCompile("[\"`]([^\"`]*/ha\\.stderr\\.log)[\"`]")

func Failed(args []string, stderr string, read func(path string) string, err error) *Error {
	e := &Error{Args: args, Output: keepEnd(stderr), Why: said.Why(stderr), Err: err}
	if stoppedLine.MatchString(e.Why) {
		e.Stopped = true
		return e
	}
	if m := haLog.FindStringSubmatch(strings.ReplaceAll(stderr, `\"`, `"`)); m != nil && read != nil {
		if ha := haText(read(m[1])); ha != "" {
			e.Output = keepEnd(stderr + "\n" + m[1] + ":\n" + ha)
			if why := said.Why(haErrors(ha)); why != "" {
				e.Why = vzWhy(why)
			}
		}
	}
	return e
}

func vzWhy(why string) string {
	why, _, _ = strings.Cut(why, "\n")
	why, _, _ = strings.Cut(why, " UserInfo={")
	return strings.TrimSpace(why)
}

const (
	haWait  = 2 * time.Second
	haEvery = 100 * time.Millisecond
)

func (l Limactl) readEnd(path string) string {
	if l.Files == nil {
		return ""
	}
	deadline := time.Now().Add(haWait)
	for {
		b, err := l.Files.ReadFile(path)
		if err != nil {
			return ""
		}
		end := keepEnd(string(b))
		if haErrors(haText(end)) != "" || time.Now().After(deadline) {
			return end
		}
		time.Sleep(haEvery)
	}
}

func keepEnd(s string) string {
	if len(s) > maxOutput {
		return s[len(s)-maxOutput:]
	}
	return s
}

func haText(log string) string {
	var b strings.Builder
	for _, l := range strings.Split(log, "\n") {
		var line struct {
			Level string `json:"level"`
			Msg   string `json:"msg"`
			Error string `json:"error"`
		}
		if json.Unmarshal([]byte(l), &line) != nil || line.Msg == "" {
			if strings.TrimSpace(l) != "" {
				b.WriteString(l + "\n")
			}
			continue
		}
		b.WriteString("level=" + line.Level + " msg=" + strconv.Quote(line.Msg))
		if line.Error != "" {
			b.WriteString(" error=" + strconv.Quote(line.Error))
		}
		b.WriteString("\n")
	}
	return b.String()
}

func haErrors(text string) string {
	var b strings.Builder
	crashed := false
	for _, l := range strings.Split(text, "\n") {
		logged := strings.HasPrefix(l, "level=")
		if !logged && (strings.HasPrefix(l, "panic: ") || strings.HasPrefix(l, "fatal error: ")) {
			crashed = true
		}
		if crashed && !logged || strings.Contains(l, "level=error ") || strings.Contains(l, "level=fatal ") {
			b.WriteString(l + "\n")
		}
	}
	return b.String()
}

type Lima struct {
	Run       Runner
	Home      string
	WorkDir   string
	Files     files.FS
	MaxMounts int
}

type Instance struct {
	Name   string `json:"name"`
	Status string `json:"status"`
	Dir    string `json:"dir"`
	Disk   int64  `json:"disk"`
}

func (i Instance) Running() bool { return i.Status == "Running" }

const specFile = "bento-spec.json"

func (l Lima) List(ctx context.Context) ([]Instance, error) {
	out, err := l.Run.Run(ctx, "list", "--format", "{{json .}}")
	if err != nil {
		return nil, err
	}
	var all []Instance
	dec := json.NewDecoder(bytes.NewReader(out))
	for dec.More() {
		var i Instance
		if err := dec.Decode(&i); err != nil {
			return nil, fmt.Errorf("reading limactl list: %w", err)
		}
		if Owned(i.Name) {
			all = append(all, i)
		}
	}
	return all, nil
}

func (l Lima) find(ctx context.Context, name string) (Instance, bool, error) {
	all, err := l.List(ctx)
	if err != nil {
		return Instance{}, false, err
	}
	for _, i := range all {
		if i.Name == name {
			return i, true, nil
		}
	}
	return Instance{}, false, nil
}

func (l Lima) Socket(name string) string { return filepath.Join(l.Home, name, "sock", "docker.sock") }

const (
	createTimeout = 20 * time.Minute
	startTimeout  = 5 * time.Minute
	editTimeout   = 2 * time.Minute
	stopTimeout   = 2 * time.Minute
)

func (l Lima) step(ctx context.Context, limit time.Duration, args ...string) error {
	sctx, cancel := context.WithTimeout(ctx, limit)
	defer cancel()
	_, err := l.Run.Run(sctx, args...)
	if err != nil && ctx.Err() == nil && errors.Is(sctx.Err(), context.DeadlineExceeded) {
		return fmt.Errorf("limactl %s didn't finish in %s: %w", args[0], limit, context.DeadlineExceeded)
	}
	return err
}

func (l Lima) Ensure(ctx context.Context, s Spec, say func(string)) (string, error) {
	if say == nil {
		say = func(string) {}
	}
	if !Owned(s.Name) {
		return "", fmt.Errorf("%q isn't a name bento gives its VMs", s.Name)
	}
	s = s.withDefaults()
	if l.MaxMounts > 0 && len(s.Mounts) > l.MaxMounts {
		return "", &TooManyFolders{Need: len(s.Mounts), Max: l.MaxMounts}
	}
	tmpl, err := Template(s)
	if err != nil {
		return "", err
	}
	inst, ok, err := l.find(ctx, s.Name)
	if err != nil {
		return "", err
	}
	if !ok {
		say("Creating the VM")
		if err := l.Files.MkdirAll(l.WorkDir, 0o700); err != nil {
			return "", err
		}
		file := filepath.Join(l.WorkDir, s.Name+".yaml")
		if err := l.Files.WriteFile(file, tmpl, 0o600); err != nil {
			return "", err
		}
		if err := l.step(ctx, createTimeout, "create", "--tty=false", "--name="+s.Name, file); err != nil {
			dctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), stopTimeout)
			_, _ = l.Run.Run(dctx, "delete", "--force", s.Name)
			cancel()
			return "", err
		}
		if err := l.remember(s); err != nil {
			return "", err
		}
		if err := l.step(ctx, startTimeout, "start", "--tty=false", s.Name); err != nil {
			return "", err
		}
		return l.Socket(s.Name), nil
	}
	if !l.same(s) {
		if inst.Running() {
			say("Restarting the VM for its new settings")
			if err := l.Stop(ctx, s.Name); err != nil {
				return "", err
			}
		}
		if err := l.step(ctx, editTimeout, "edit", "--tty=false", "--set", editExpr(s), s.Name); err != nil {
			return "", err
		}
		if err := l.remember(s); err != nil {
			return "", err
		}
		inst.Status = "Stopped"
	}
	if want := int64(s.DiskGiB) << 30; !inst.Running() && inst.Disk > 0 && want > inst.Disk {
		say(fmt.Sprintf("Growing the VM's disk from %d to %d GB", inst.Disk>>30, s.DiskGiB))
		if err := l.step(ctx, editTimeout, "edit", "--tty=false", "--disk", strconv.Itoa(s.DiskGiB), s.Name); err != nil {
			return "", fmt.Errorf("growing the VM's disk: %w", err)
		}
	}
	if !inst.Running() {
		say("Starting the VM")
		if err := l.step(ctx, startTimeout, "start", "--tty=false", s.Name); err != nil {
			return "", err
		}
	}
	return l.Socket(s.Name), nil
}

func editExpr(s Spec) string {
	mounts := make([]map[string]any, 0, len(s.Mounts))
	for _, m := range s.Mounts {
		mounts = append(mounts, map[string]any{"location": m.Path, "mountPoint": m.Path, "writable": m.Writable})
	}
	b, _ := json.Marshal(mounts)
	return fmt.Sprintf(`.cpus = %d | .memory = "%dGiB" | .mounts = %s`, s.CPUs, s.MemoryGiB, b)
}

func (l Lima) remember(s Spec) error {
	b, err := json.Marshal(s)
	if err != nil {
		return err
	}
	return l.Files.WriteFile(filepath.Join(l.Home, s.Name, specFile), b, 0o600)
}

func (l Lima) Remembered(name string) []Mount {
	b, err := l.Files.ReadFile(filepath.Join(l.Home, name, specFile))
	if err != nil {
		return nil
	}
	var had Spec
	if json.Unmarshal(b, &had) != nil {
		return nil
	}
	return had.Mounts
}

type Change struct {
	Folders  []string
	Settings bool
}

func (c Change) Any() bool { return len(c.Folders) > 0 || c.Settings }

func (l Lima) Pending(ctx context.Context, s Spec) (Change, error) {
	s = s.withDefaults()
	inst, ok, err := l.find(ctx, s.Name)
	if err != nil || !ok || !inst.Running() || l.same(s) {
		return Change{}, err
	}
	had := l.Remembered(s.Name)
	var ch Change
	for _, m := range s.Mounts {
		if len(Cover(had, []Mount{m})) > len(had) {
			ch.Folders = append(ch.Folders, m.Path)
		}
	}
	b, err := l.Files.ReadFile(filepath.Join(l.Home, s.Name, specFile))
	var was Spec
	if err != nil || json.Unmarshal(b, &was) != nil {
		ch.Settings = true
		return ch, nil
	}
	ch.Settings = was.CPUs != s.CPUs || was.MemoryGiB != s.MemoryGiB || len(ch.Folders) == 0
	return ch, nil
}

func (l Lima) same(s Spec) bool {
	b, err := l.Files.ReadFile(filepath.Join(l.Home, s.Name, specFile))
	if err != nil {
		return false
	}
	var had Spec
	if json.Unmarshal(b, &had) != nil {
		return false
	}
	had.DiskGiB = s.DiskGiB
	x, _ := json.Marshal(had)
	y, _ := json.Marshal(s)
	return bytes.Equal(x, y)
}

func (l Lima) Trim(ctx context.Context, name string) error {
	if !Owned(name) {
		return fmt.Errorf("%q isn't one of bento's VMs", name)
	}
	_, err := l.Run.Run(ctx, "shell", name, "sudo", "fstrim", "--all")
	return err
}

func ForwardScript(ports []int) (string, error) {
	var b strings.Builder
	b.WriteString(`set -e
sysctl -qw net.ipv4.conf.all.route_localnet=1
mac=$(getent ahostsv4 host.lima.internal | awk 'NR==1{print $1}')
[ -n "$mac" ] || { echo "host.lima.internal has no address in the VM" >&2; exit 1; }
gw=$(ip -4 -o addr show docker0 2>/dev/null | awk '{split($4,a,"/"); print a[1]}')
iptables -t nat -N BENTO 2>/dev/null || true
iptables -t nat -F BENTO
iptables -t nat -C OUTPUT -j BENTO 2>/dev/null || iptables -t nat -I OUTPUT -j BENTO
iptables -t nat -C PREROUTING -j BENTO 2>/dev/null || iptables -t nat -I PREROUTING -j BENTO
iptables -t nat -N BENTO_OUT 2>/dev/null || true
iptables -t nat -F BENTO_OUT
iptables -t nat -C POSTROUTING -j BENTO_OUT 2>/dev/null || iptables -t nat -I POSTROUTING -j BENTO_OUT
iptables -t nat -A BENTO_OUT -d "$mac" -j MASQUERADE
# Docker's gateway is host.docker.internal: the Mac on every port, as in
# Docker Desktop (sandbox parity W3). No local network keeps it out in
# the container's own firewall, its exceptions let a port through.
if [ -n "$gw" ]; then iptables -t nat -A BENTO -p tcp -d "$gw" -j DNAT --to-destination "$mac"; fi
`)
	for _, p := range ports {
		if p <= 0 || p > 65535 {
			return "", fmt.Errorf("port %d is out of range", p)
		}
		fmt.Fprintf(&b, "iptables -t nat -A BENTO -p tcp -d 127.0.0.1 --dport %d -j DNAT --to-destination \"$mac:%d\"\n", p, p)
	}
	b.WriteString(`echo "` + MacLine + `$mac"` + "\n")
	return b.String(), nil
}

const MacLine = "bento-mac: "

func (l Lima) Forward(ctx context.Context, name string, ports []int) (netip.Addr, error) {
	if !Owned(name) {
		return netip.Addr{}, fmt.Errorf("%q isn't one of bento's VMs", name)
	}
	script, err := ForwardScript(ports)
	if err != nil {
		return netip.Addr{}, err
	}
	out, err := l.Run.Run(ctx, "shell", name, "sudo", "sh", "-c", script)
	if err != nil {
		return netip.Addr{}, err
	}
	for _, line := range strings.Split(string(out), "\n") {
		if v, ok := strings.CutPrefix(strings.TrimSpace(line), MacLine); ok {
			if a, err := netip.ParseAddr(v); err == nil {
				return a, nil
			}
		}
	}
	return netip.Addr{}, fmt.Errorf("the VM didn't say this Mac's address (host.lima.internal): %q", strings.TrimSpace(string(out)))
}

func (l Lima) Fill(ctx context.Context, name string) (used, size int64, err error) {
	if !Owned(name) {
		return 0, 0, fmt.Errorf("%q isn't one of bento's VMs", name)
	}
	out, err := l.Run.Run(ctx, "shell", "--workdir", "/", name, "df", "-B1", "--output=used,size", "/")
	if err != nil {
		return 0, 0, err
	}
	lines := strings.Split(strings.TrimSpace(string(out)), "\n")
	f := strings.Fields(lines[len(lines)-1])
	if len(f) != 2 {
		return 0, 0, fmt.Errorf("reading df: %q", strings.TrimSpace(string(out)))
	}
	if used, err = strconv.ParseInt(f[0], 10, 64); err == nil {
		size, err = strconv.ParseInt(f[1], 10, 64)
	}
	return used, size, err
}

func (l Lima) Stop(ctx context.Context, name string) error {
	if !Owned(name) {
		return fmt.Errorf("%q isn't one of bento's VMs", name)
	}
	err := l.step(ctx, stopTimeout, "stop", name)
	if errors.Is(err, context.DeadlineExceeded) && ctx.Err() == nil {
		_, err = l.Run.Run(ctx, "stop", "--force", name)
	}
	return err
}

func (l Lima) Delete(ctx context.Context, name string) error {
	if !Owned(name) {
		return errors.New(name + " isn't one of bento's VMs")
	}
	_, err := l.Run.Run(ctx, "delete", "--force", name)
	return err
}
