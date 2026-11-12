package compose

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/files"
)

type Docker struct {
	Files   files.FS
	Path    string
	Environ []string
	Env     []string
}

var ErrNotInstalled = errors.New("docker isn't installed (or not on PATH)")

func Locate(fsys files.FS) (string, error) {
	if p, err := exec.LookPath("docker"); err == nil {
		return p, nil
	}
	dirs := []string{"/usr/local/bin", "/opt/homebrew/bin", "/Applications/Docker.app/Contents/Resources/bin"}
	if home, err := fsys.UserHomeDir(); err == nil {
		dirs = append(dirs, filepath.Join(home, ".docker", "bin"), filepath.Join(home, ".orbstack", "bin"))
	}
	for _, d := range dirs {
		p := filepath.Join(d, "docker")
		if st, err := fsys.Stat(p); err == nil && !st.IsDir() {
			return p, nil
		}
	}
	return "", ErrNotInstalled
}

func (d Docker) bin() (string, error) {
	if d.Path != "" {
		return d.Path, nil
	}
	return Locate(d.Files)
}

func (d Docker) command(ctx context.Context, dir string, args []string) (*exec.Cmd, error) {
	bin, err := d.bin()
	if err != nil {
		return nil, err
	}
	cmd := exec.CommandContext(ctx, bin, args...)
	cmd.Dir = dir
	env := slices.Clone(d.Environ)
	if env == nil {
		env = d.Files.Environ()
	}
	path := ""
	for _, kv := range env {
		if v, ok := strings.CutPrefix(kv, "PATH="); ok {
			path = v
		}
	}
	if dir := filepath.Dir(bin); filepath.IsAbs(dir) && !slices.Contains(filepath.SplitList(path), dir) {
		env = append(env, "PATH="+strings.TrimPrefix(path+string(os.PathListSeparator)+dir, string(os.PathListSeparator)))
	}
	cmd.Env = append(env, d.Env...)
	return cmd, nil
}

const psFormat = `{{.ID}}	{{.Names}}	{{.State}}	{{.Status}}	{{.Label "com.docker.compose.project"}}	{{.Label "com.docker.compose.service"}}	{{.Label "com.docker.compose.project.config_files"}}	{{.Ports}}	{{.Image}}`

func (d Docker) List(ctx context.Context) ([]Container, error) {
	cmd, err := d.command(ctx, "", []string{"ps", "--all", "--filter", "label=com.docker.compose.project", "--format", psFormat})
	if err != nil {
		return nil, err
	}
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return nil, commandError(err, stderr.String())
	}
	return parsePS(out), nil
}

var exitedCode = regexp.MustCompile(`^Exited \((-?\d+)\)`)

func parsePS(out []byte) []Container {
	var cs []Container
	for line := range strings.SplitSeq(string(out), "\n") {
		f := strings.Split(strings.TrimRight(line, "\r"), "\t")
		if len(f) < 9 || f[0] == "" {
			continue
		}
		c := Container{
			ID: f[0], Name: f[1], State: State(strings.ToLower(f[2])), Status: f[3],
			Project: f[4], Service: f[5], Ports: f[7], Image: f[8],
		}
		for file := range strings.SplitSeq(f[6], ",") {
			if file = strings.TrimSpace(file); file != "" {
				c.ConfigFiles = append(c.ConfigFiles, filepath.Clean(file))
			}
		}
		switch {
		case strings.Contains(c.Status, "(healthy)"):
			c.Health = HealthHealthy
		case strings.Contains(c.Status, "(unhealthy)"):
			c.Health = HealthUnhealthy
		case strings.Contains(c.Status, "(health: starting)"):
			c.Health = HealthStarting
		}
		if m := exitedCode.FindStringSubmatch(c.Status); m != nil {
			c.ExitCode, _ = strconv.Atoi(m[1])
		}
		cs = append(cs, c)
	}
	slices.SortFunc(cs, func(a, b Container) int {
		if c := strings.Compare(a.Service, b.Service); c != 0 {
			return c
		}
		return strings.Compare(a.Name, b.Name)
	})
	return cs
}

func Of(fsys files.FS, cs []Container, root string, f File) []Container {
	want := filepath.Join(root, filepath.FromSlash(f.Path))
	var wantInfo os.FileInfo
	same := map[string]bool{want: true}
	var out []Container
	for _, c := range cs {
		if len(c.ConfigFiles) == 0 {
			continue
		}
		first := c.ConfigFiles[0]
		is, known := same[first]
		if !known {
			if filepath.Base(first) == filepath.Base(want) {
				if wantInfo == nil {
					wantInfo, _ = fsys.Stat(want)
				}
				if st, err := fsys.Stat(first); err == nil && wantInfo != nil {
					is = os.SameFile(st, wantInfo)
				}
			}
			same[first] = is
		}
		if is {
			out = append(out, c)
		}
	}
	return out
}

func base(root string, f File) []string {
	args := []string{"compose", "-f", filepath.Join(root, filepath.FromSlash(f.Path))}
	if f.Override != "" {
		args = append(args, "-f", filepath.Join(root, filepath.FromSlash(f.Override)))
	}
	return args
}

var allProfiles = []string{"--profile", "*"}

func Args(root string, f File, op Op, service string, profiles []string) []string {
	args := base(root, f)
	if op == OpUp {
		for _, p := range profiles {
			args = append(args, "--profile", p)
		}
		args = append(args, "up", "--detach")
	} else {
		args = append(args, allProfiles...)
		args = append(args, string(op))
	}
	if service != "" {
		args = append(args, service)
	}
	return args
}

const LogsTail = 1000

func LogsArgs(root string, f File, service string) []string {
	args := append(base(root, f), allProfiles...)
	args = append(args, "logs", "--follow", "--tail", strconv.Itoa(LogsTail))
	if service != "" {
		args = append(args, service)
	}
	return args
}

func (d Docker) ShellLine(args []string) string {
	bin := d.Path
	if bin == "" {
		bin = "docker"
	}
	parts := []string{shellQuote(bin)}
	for _, a := range args {
		parts = append(parts, shellQuote(a))
	}
	return strings.Join(parts, " ")
}

var shellSafe = regexp.MustCompile(`^[A-Za-z0-9_@%+=:,./-]+$`)

func shellQuote(s string) string {
	if shellSafe.MatchString(s) {
		return s
	}
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

var profileName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.-]*$`)

func ValidProfile(name string) bool { return profileName.MatchString(name) }

const tailLines = 12

func (d Docker) Run(ctx context.Context, dir string, args []string, onLine func(string)) error {
	cmd, err := d.command(ctx, dir, args)
	if err != nil {
		return err
	}
	pr, pw, err := os.Pipe()
	if err != nil {
		return err
	}
	defer pr.Close()
	cmd.Stdout, cmd.Stderr = pw, pw
	err = cmd.Start()
	_ = pw.Close()
	if err != nil {
		return err
	}
	var tail []string
	sc := bufio.NewScanner(pr)
	sc.Buffer(make([]byte, 0, 64<<10), 1<<20)
	sc.Split(scanLines)
	for sc.Scan() {
		l := strings.TrimSpace(stripANSI(sc.Text()))
		if l == "" {
			continue
		}
		if tail = append(tail, l); len(tail) > tailLines {
			tail = tail[1:]
		}
		if onLine != nil {
			onLine(l)
		}
	}
	if err := cmd.Wait(); err != nil {
		return commandError(err, strings.Join(tail, "\n"))
	}
	return nil
}

func scanLines(data []byte, atEOF bool) (advance int, token []byte, err error) {
	if atEOF && len(data) == 0 {
		return 0, nil, nil
	}
	if i := bytes.IndexAny(data, "\r\n"); i >= 0 {
		return i + 1, data[:i], nil
	}
	if atEOF {
		return len(data), data, nil
	}
	return 0, nil, nil
}

var ansi = regexp.MustCompile(`\x1b\[[0-9;?]*[ -/]*[@-~]`)

func stripANSI(s string) string { return ansi.ReplaceAllString(s, "") }

func commandError(err error, output string) error {
	output = strings.TrimSpace(output)
	if output == "" {
		return err
	}
	return fmt.Errorf("%s", output)
}

func NotRunning(err error) (string, bool) {
	if err == nil {
		return "", false
	}
	if errors.Is(err, ErrNotInstalled) {
		return ErrNotInstalled.Error(), true
	}
	msg := err.Error()
	for _, s := range []string{"Cannot connect to the Docker daemon", "Is the docker daemon running", "error during connect", "docker.sock", "dial unix"} {
		if strings.Contains(msg, s) {
			return "Docker isn't running", true
		}
	}
	return "", false
}
