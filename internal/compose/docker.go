package compose

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"os/user"
	"path"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/files"
	"github.com/ThreeDotsLabs/bento/internal/said"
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

func (d Docker) Volumes(ctx context.Context, project string) ([]string, error) {
	cmd, err := d.command(ctx, "", []string{"volume", "ls", "--filter", "label=com.docker.compose.project=" + project, "--format", "{{.Name}}"})
	if err != nil {
		return nil, err
	}
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return nil, commandError(err, stderr.String())
	}
	var names []string
	for line := range strings.SplitSeq(string(out), "\n") {
		if line = strings.TrimSpace(line); line != "" {
			names = append(names, line)
		}
	}
	slices.Sort(names)
	return names, nil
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

const MaxOutput = 16 << 10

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
	kept := 0
	sc := bufio.NewScanner(pr)
	sc.Buffer(make([]byte, 0, 64<<10), 1<<20)
	sc.Split(scanLines)
	for sc.Scan() {
		l := strings.TrimSpace(stripANSI(sc.Text()))
		if l == "" {
			continue
		}
		tail, kept = append(tail, l), kept+len(l)+1
		for kept > MaxOutput && len(tail) > 1 {
			kept -= len(tail[0]) + 1
			tail = tail[1:]
		}
		if onLine != nil {
			onLine(l)
		}
	}
	if err := cmd.Wait(); err != nil {
		return Failed{Output: strings.Join(tail, "\n"), Err: err}
	}
	return nil
}

type Failed struct {
	Output string
	Err    error
}

func (f Failed) Error() string {
	if why := said.Why(f.Output); why != "" {
		return why
	}
	return f.Err.Error()
}

func (f Failed) Unwrap() error { return f.Err }

func (f Failed) Step() []string {
	var block []string
	in := false
	for _, l := range said.Lines(f.Output) {
		t := strings.TrimSpace(l)
		switch {
		case failedStep.MatchString(t):
			block, in = []string{t}, true
		case in && strings.HasPrefix(t, "---"):
			in = false
		case in:
			block = append(block, t)
		}
	}
	return block
}

var failedStep = regexp.MustCompile(`^> \[[^\]]+\] .*:$`)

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
	for _, l := range said.Lines(err.Error()) {
		l = strings.TrimSpace(l)
		switch {
		case deniedSocket.MatchString(l):
			return deniedWords() + " docker said: " + said.WithoutSocket(l), true
		case strings.HasPrefix(l, "Cannot connect to the Docker daemon"), strings.HasPrefix(l, "error during connect:"):
			return "Docker isn't running", true
		}
	}
	return "", false
}

func deniedWords() string {
	u, err := user.Current()
	if runtime.GOOS != "linux" || err != nil {
		return "This account can't use Docker's socket."
	}
	return u.Username + " isn't in the docker group of this machine's Docker: sudo usermod -aG docker " + u.Username + ", then log out and in again."
}

var deniedSocket = regexp.MustCompile(`^(Got )?permission denied while trying to connect to the Docker daemon socket`)

func UpIn(cs []Container, root string) map[string][]string {
	root = filepath.Clean(root) + string(filepath.Separator)
	out := map[string][]string{}
	for _, c := range cs {
		if !c.Up() || len(c.ConfigFiles) == 0 || !strings.HasPrefix(filepath.Clean(c.ConfigFiles[0]), root) {
			continue
		}
		if !slices.Contains(out[c.Project], c.Service) {
			out[c.Project] = append(out[c.Project], c.Service)
		}
	}
	for p := range out {
		slices.Sort(out[p])
	}
	return out
}

func HasFileIn(readDir func(dir string) ([]fs.DirEntry, error), root string) bool {
	es, err := readDir(root)
	if err != nil {
		return false
	}
	for _, e := range es {
		switch {
		case !e.IsDir() && IsFileName(e.Name()):
			return true
		case e.IsDir() && !strings.HasPrefix(e.Name(), ".") && e.Name() != "node_modules":
			sub, err := readDir(path.Join(root, e.Name()))
			if err != nil {
				continue
			}
			for _, s := range sub {
				if !s.IsDir() && IsFileName(s.Name()) {
					return true
				}
			}
		}
	}
	return false
}
