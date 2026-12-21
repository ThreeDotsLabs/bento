package main

import (
	"bufio"
	"cmp"
	"context"
	"errors"
	"fmt"
	"net"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"

	"github.com/ThreeDotsLabs/bento/internal/adapters/clipboard"
	"github.com/ThreeDotsLabs/bento/internal/app"
	"github.com/ThreeDotsLabs/bento/internal/appicon"
	"github.com/ThreeDotsLabs/bento/internal/filepick"
)

var desktop desktopOS = linuxDesktop{}

type linuxDesktop struct{}

func (linuxDesktop) version() string {
	f, err := os.Open("/etc/os-release")
	if err != nil {
		return "Linux"
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		if v, ok := strings.CutPrefix(sc.Text(), "PRETTY_NAME="); ok {
			return strings.Trim(v, `"`)
		}
	}
	return "Linux"
}

func (linuxDesktop) open(target string) *exec.Cmd { return exec.Command("xdg-open", target) }

func (linuxDesktop) openInEditor(path string) *exec.Cmd { return exec.Command("xdg-open", path) }

func (linuxDesktop) reveal(paths ...string) *exec.Cmd {
	us := make([]string, len(paths))
	for i, p := range paths {
		us[i] = (&url.URL{Scheme: "file", Path: p}).String()
	}
	script := `dbus-send --session --print-reply --dest=org.freedesktop.FileManager1 --type=method_call /org/freedesktop/FileManager1 org.freedesktop.FileManager1.ShowItems "array:string:$1" string:"" >/dev/null 2>&1 || exec xdg-open "$2"`
	return exec.Command("/bin/sh", "-c", script, "reveal", strings.Join(us, ","), filepath.Dir(paths[0]))
}

func (linuxDesktop) notificationSettings() (*exec.Cmd, error) {
	d := strings.ToUpper(os.Getenv("XDG_CURRENT_DESKTOP"))
	switch {
	case strings.Contains(d, "GNOME"), strings.Contains(d, "UNITY"), strings.Contains(d, "CINNAMON"):
		return exec.Command("gnome-control-center", "notifications"), nil
	case strings.Contains(d, "KDE"):
		return exec.Command("systemsettings", "kcm_notifications"), nil
	}
	return nil, fmt.Errorf("%s keeps its notification settings in its own config", cmp.Or(os.Getenv("XDG_CURRENT_DESKTOP"), "this desktop"))
}

func (linuxDesktop) localNetworkSettings() (*exec.Cmd, error) {
	return nil, errors.New("Local Network permissions are only on macOS")
}

func (linuxDesktop) containerGateways() []string {
	ifaces, err := net.Interfaces()
	if err != nil {
		return nil
	}
	var out []string
	for _, i := range ifaces {
		n := i.Name
		if n != "docker0" && !strings.HasPrefix(n, "br-") && !strings.HasPrefix(n, "podman") && !strings.HasPrefix(n, "cni-podman") {
			continue
		}
		addrs, _ := i.Addrs()
		for _, a := range addrs {
			if ipn, ok := a.(*net.IPNet); ok && ipn.IP.To4() != nil {
				out = append(out, ipn.IP.String())
			}
		}
	}
	return out
}

func (linuxDesktop) receiverSocket() (net.Listener, error) {
	dir := os.Getenv("XDG_RUNTIME_DIR")
	if dir == "" {
		cache, err := os.UserCacheDir()
		if err != nil {
			return nil, err
		}
		dir = filepath.Join(cache, "bento")
	}
	dir = filepath.Join(dir, "bento-receiver")
	if err := os.MkdirAll(dir, 0o711); err != nil {
		return nil, err
	}
	if err := os.Chmod(dir, 0o711); err != nil {
		return nil, err
	}
	sweepReceiverSockets(dir)
	path := filepath.Join(dir, fmt.Sprintf("receiver-%d.sock", os.Getpid()))
	_ = os.Remove(path)
	ln, err := net.Listen("unix", path)
	if err != nil {
		return nil, err
	}
	if err := os.Chmod(path, 0o666); err != nil {
		_ = ln.Close()
		return nil, err
	}
	return ln, nil
}

func sweepReceiverSockets(dir string) {
	entries, _ := os.ReadDir(dir)
	for _, e := range entries {
		var pid int
		if _, err := fmt.Sscanf(e.Name(), "receiver-%d.sock", &pid); err != nil || pid == os.Getpid() {
			continue
		}
		if syscall.Kill(pid, 0) == syscall.ESRCH {
			_ = os.Remove(filepath.Join(dir, e.Name()))
		}
	}
}

func (linuxDesktop) pasteboard() app.Pasteboard { return clipboard.System{} }

func (linuxDesktop) picker() filepick.Picker {
	return filepick.Linux{Look: exec.LookPath, Run: runPickTool}
}

func runPickTool(ctx context.Context, path string, args []string) (string, int, error) {
	out, err := exec.CommandContext(ctx, path, args...).Output()
	var ee *exec.ExitError
	if errors.As(err, &ee) {
		return string(out), ee.ExitCode(), err
	}
	return string(out), 0, err
}

func (linuxDesktop) register(exe string) error {
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	data := cmp.Or(os.Getenv("XDG_DATA_HOME"), filepath.Join(home, ".local", "share"))
	entry := filepath.Join(data, "applications", "bento.desktop")
	if bentoPackage(exe, os.ReadFile) != "" {
		return removeOldEntry(entry, exe)
	}
	body := desktopEntry(exe)
	if b, err := os.ReadFile(entry); err == nil && string(b) == body {
		return nil
	}
	icon := filepath.Join(data, "icons", "hicolor", "512x512", "apps", "bento.png")
	for _, d := range []string{filepath.Dir(entry), filepath.Dir(icon)} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			return err
		}
	}
	if err := os.WriteFile(icon, appicon.PNG(), 0o644); err != nil {
		return err
	}
	return os.WriteFile(entry, []byte(body), 0o644)
}

func (linuxDesktop) fileManager() string { return "File Manager" }

func desktopEntry(exe string) string {
	return "[Desktop Entry]\nType=Application\nName=bento\nComment=Runs many coding agents for you\nExec=" + desktopExec(exe) + "\nIcon=bento\nTerminal=false\nCategories=Development;\nStartupWMClass=bento\n"
}

func desktopExec(path string) string {
	path = strings.ReplaceAll(path, "%", "%%")
	if !strings.ContainsAny(path, " \t\"'\\><~|&;$*?#()`") {
		return path
	}
	return `"` + strings.NewReplacer(`\`, `\\\\`, `"`, `\\"`, "`", "\\\\`", `$`, `\\$`).Replace(path) + `"`
}

func removeOldEntry(entry, exe string) error {
	b, err := os.ReadFile(entry)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	for line := range strings.Lines(string(b)) {
		old, ok := strings.CutPrefix(strings.TrimSpace(line), "Exec=")
		if !ok {
			continue
		}
		if _, err := os.Stat(old); old == exe || errors.Is(err, os.ErrNotExist) {
			return os.Remove(entry)
		}
	}
	return nil
}
