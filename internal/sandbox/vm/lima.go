package vm

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/files"
)

type Runner interface {
	Run(ctx context.Context, args ...string) ([]byte, error)
}

type Limactl struct{ Path string }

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
		return out, fmt.Errorf("limactl %s: %w: %s", args[0], err, lastLine(stderr.String()))
	}
	return out, nil
}

type Lima struct {
	Run     Runner
	Home    string
	WorkDir string
	Files   files.FS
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
	out, err := l.Run.Run(ctx, "list", "--json")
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

func (l Lima) Ensure(ctx context.Context, s Spec, say func(string)) (string, error) {
	if say == nil {
		say = func(string) {}
	}
	if !Owned(s.Name) {
		return "", fmt.Errorf("%q isn't a name bento gives its VMs", s.Name)
	}
	s = s.withDefaults()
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
		if _, err := l.Run.Run(ctx, "create", "--tty=false", "--name="+s.Name, file); err != nil {
			return "", err
		}
		if err := l.remember(s); err != nil {
			return "", err
		}
		if _, err := l.Run.Run(ctx, "start", "--tty=false", s.Name); err != nil {
			return "", err
		}
		return l.Socket(s.Name), nil
	}
	if !l.same(s) {
		if inst.Running() {
			say("Restarting the VM for its new settings")
			if _, err := l.Run.Run(ctx, "stop", s.Name); err != nil {
				return "", err
			}
		}
		if _, err := l.Run.Run(ctx, "edit", "--tty=false", "--set", editExpr(s), s.Name); err != nil {
			return "", err
		}
		if err := l.remember(s); err != nil {
			return "", err
		}
		inst.Status = "Stopped"
	}
	if want := int64(s.DiskGiB) << 30; !inst.Running() && inst.Disk > 0 && want > inst.Disk {
		say(fmt.Sprintf("Growing the VM's disk from %d to %d GB", inst.Disk>>30, s.DiskGiB))
		if _, err := l.Run.Run(ctx, "edit", "--tty=false", "--disk", strconv.Itoa(s.DiskGiB), s.Name); err != nil {
			return "", fmt.Errorf("growing the VM's disk: %w", err)
		}
	}
	if !inst.Running() {
		say("Starting the VM")
		if _, err := l.Run.Run(ctx, "start", "--tty=false", s.Name); err != nil {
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
gw=$(ip -4 -o addr show docker0 2>/dev/null | awk '{split($4,a,"/"); print a[1]}')
iptables -t nat -N BENTO 2>/dev/null || true
iptables -t nat -F BENTO
iptables -t nat -C OUTPUT -j BENTO 2>/dev/null || iptables -t nat -I OUTPUT -j BENTO
iptables -t nat -C PREROUTING -j BENTO 2>/dev/null || iptables -t nat -I PREROUTING -j BENTO
iptables -t nat -N BENTO_OUT 2>/dev/null || true
iptables -t nat -F BENTO_OUT
iptables -t nat -C POSTROUTING -j BENTO_OUT 2>/dev/null || iptables -t nat -I POSTROUTING -j BENTO_OUT
iptables -t nat -A BENTO_OUT -d "$mac" -j MASQUERADE
`)
	for _, p := range ports {
		if p <= 0 || p > 65535 {
			return "", fmt.Errorf("port %d is out of range", p)
		}
		fmt.Fprintf(&b, "iptables -t nat -A BENTO -p tcp -d 127.0.0.1 --dport %d -j DNAT --to-destination \"$mac:%d\"\n", p, p)
		fmt.Fprintf(&b, "if [ -n \"$gw\" ]; then iptables -t nat -A BENTO -p tcp -d \"$gw\" --dport %d -j DNAT --to-destination \"$mac:%d\"; fi\n", p, p)
	}
	return b.String(), nil
}

func (l Lima) Forward(ctx context.Context, name string, ports []int) error {
	if !Owned(name) {
		return fmt.Errorf("%q isn't one of bento's VMs", name)
	}
	script, err := ForwardScript(ports)
	if err != nil {
		return err
	}
	_, err = l.Run.Run(ctx, "shell", name, "sudo", "sh", "-c", script)
	return err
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
	_, err := l.Run.Run(ctx, "stop", name)
	return err
}

func (l Lima) Delete(ctx context.Context, name string) error {
	if !Owned(name) {
		return errors.New(name + " isn't one of bento's VMs")
	}
	_, err := l.Run.Run(ctx, "delete", "--force", name)
	return err
}

func lastLine(s string) string {
	lines := strings.Split(strings.TrimSpace(s), "\n")
	return strings.TrimSpace(lines[len(lines)-1])
}
