package measure

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/adapters/gitcmd"
	"github.com/ThreeDotsLabs/bento/internal/files"
	"github.com/ThreeDotsLabs/bento/internal/said"
)

type Args struct {
	Step       Step              `json:"step"`
	Round      int               `json:"round"`
	Work       string            `json:"work"`
	Scratch    string            `json:"scratch"`
	GoCache    string            `json:"goCache"`
	GoMod      string            `json:"goMod"`
	Repo       string            `json:"repo"`
	Needle     string            `json:"needle"`
	DockerHost string            `json:"dockerHost,omitempty"`
	DinD       string            `json:"dind,omitempty"`
	Labels     map[string]string `json:"labels,omitempty"`
}

const Prefix = "BENTO-MEASURE "

func (a Args) Encode() string { b, _ := json.Marshal(a); return string(b) }

func DecodeArgs(s string) (Args, error) {
	var a Args
	err := json.Unmarshal([]byte(s), &a)
	return a, err
}

func ResultLine(r Result) string { b, _ := json.Marshal(r); return Prefix + string(b) }

func ReadResult(out string) (Result, error) {
	for _, line := range strings.Split(out, "\n") {
		if rest, ok := strings.CutPrefix(strings.TrimSpace(line), Prefix); ok {
			var r Result
			return r, json.Unmarshal([]byte(rest), &r)
		}
	}
	return Result{}, errors.New(noReport(out, nil))
}

func StepFailed(out string, ended error) Result {
	return Result{Failed: noReport(out, ended), Output: keepEnd(out)}
}

func Failed(err error) Result {
	var ran ranFailed
	if errors.As(err, &ran) {
		return Result{Failed: ran.Error(), Output: keepEnd(ran.out)}
	}
	return Result{Failed: sentence(said.Of(err))}
}

func ProgramFailed(program, out string, err error) Result {
	return Failed(ranFailed{program: program, out: out, err: err})
}

func sentence(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return s
	}
	if !strings.HasSuffix(s, ".") {
		s += "."
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

func noReport(out string, ended error) string {
	why := said.Why(out)
	switch {
	case strings.HasPrefix(why, "panic: ") || strings.HasPrefix(why, "fatal error: "):
		return "The step crashed. It said: " + why
	case why != "":
		return "The step didn't report. It said: " + why
	case ended != nil:
		return "The step didn't report. " + ended1(said.Of(ended))
	}
	return "The step didn't report and said nothing."
}

func ended1(how string) string {
	if rest, ok := strings.CutPrefix(how, "it "); ok {
		return "It " + rest + " and said nothing."
	}
	return strings.ToUpper(how[:1]) + how[1:] + "."
}

const MaxOutput = 16 << 10

func keepEnd(s string) string {
	if len(s) > MaxOutput {
		return s[len(s)-MaxOutput:]
	}
	return s
}

type ranFailed struct {
	program string
	out     string
	err     error
}

func (e ranFailed) Error() string {
	if why := said.Why(e.out); why != "" {
		return e.program + " said: " + why
	}
	if how := said.Of(e.err); strings.HasPrefix(how, "it ") {
		return e.program + strings.TrimPrefix(how, "it") + " and said nothing."
	} else if how != "" {
		return sentence(how)
	}
	return e.program + " said nothing."
}

func (e ranFailed) Unwrap() error { return e.err }

func RunStep(ctx context.Context, a Args) Result {
	var d time.Duration
	var err error
	var check checked
	switch a.Step {
	case NewPrograms:
		d, check, err = newPrograms(ctx, a)
	case SmallFiles, SmallFilesCache:
		d, err = smallFiles(filepath.Join(a.Scratch, "churn-"+strconv.Itoa(a.Round)))
	case Build:
		d, err = goRun(ctx, a, a.Work, "build", "./...")
	case Tests:
		if _, err = goRun(ctx, a, a.Work, "test", "-count=1", "-run", "^$", "./..."); err == nil {
			d, err = goRun(ctx, a, a.Work, "test", "-count=1", "-run", "^$", "-ldflags=-X=main.bentoMeasure="+strconv.Itoa(a.Round)+randomSuffix(), "./...")
		}
		if err == nil {
			check, _ = testsCheck(ctx, a)
		}
	case Git:
		d, err = gitStatus(ctx, a)
	case Search:
		d, err = search(ctx, a)
	case DinDRun:
		d, err = dindRun(ctx, a)
	case DinDBuild:
		d, err = dindBuild(ctx, a)
	default:
		err = fmt.Errorf("unknown step %q", a.Step)
	}
	var skip skipped
	if errors.As(err, &skip) {
		return Result{Skipped: string(skip)}
	}
	if err != nil {
		return Failed(err)
	}
	return Result{Value: d.Seconds(), Check: min(check.time, d).Seconds(), Programs: check.programs}
}

type checked struct {
	time     time.Duration
	programs int
}

func TimeTwice(bins []string, run func(bin string) (time.Duration, error)) (first, check time.Duration, err error) {
	var second time.Duration
	for _, b := range bins {
		d, err := run(b)
		if err != nil {
			return 0, 0, err
		}
		first += d
	}
	for _, b := range bins {
		d, err := run(b)
		if err != nil {
			return 0, 0, err
		}
		second += d
	}
	return first, max(first-second, 0), nil
}

func runProgram(ctx context.Context, dir string, args ...string) func(bin string) (time.Duration, error) {
	return func(bin string) (time.Duration, error) {
		cmd := exec.CommandContext(ctx, bin, args...)
		cmd.Dir = dir
		t := time.Now()
		if out, err := cmd.CombinedOutput(); err != nil {
			return 0, ranFailed{program: filepath.Base(bin), out: string(out), err: err}
		}
		return time.Since(t), nil
	}
}

func testsCheck(ctx context.Context, a Args) (checked, error) {
	dir := filepath.Join(a.Scratch, "tests-"+strconv.Itoa(a.Round))
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return checked{}, err
	}
	defer os.RemoveAll(dir)
	list := exec.CommandContext(ctx, "go", "list", "-f", "{{if or .TestGoFiles .XTestGoFiles}}{{.ImportPath}}{{end}}", "./...")
	var stderr bytes.Buffer
	list.Dir, list.Env, list.Stderr = a.Work, goEnv(a), &stderr
	out, err := list.Output()
	if err != nil {
		return checked{}, ranFailed{program: "go", out: stderr.String(), err: err}
	}
	var bins []string
	for i, pkg := range strings.Fields(string(out)) {
		bin := filepath.Join(dir, strconv.Itoa(i)+".test")
		cmd := exec.CommandContext(ctx, "go", "test", "-c", "-o", bin, "-ldflags=-X=main.bentoMeasure="+randomSuffix(), pkg)
		cmd.Dir, cmd.Env = a.Work, goEnv(a)
		if out, err := cmd.CombinedOutput(); err != nil {
			return checked{}, ranFailed{program: "go", out: string(out), err: err}
		}
		bins = append(bins, bin)
	}
	_, check, err := TimeTwice(bins, runProgram(ctx, a.Work, "-test.run=^$"))
	return checked{time: check, programs: len(bins)}, err
}

type skipped string

func (s skipped) Error() string { return string(s) }

func goEnv(a Args) []string {
	return append(os.Environ(),
		"GOMODCACHE="+a.GoMod, "GOCACHE="+filepath.Join(a.GoCache, "round-"+strconv.Itoa(a.Round)),
		"GOPROXY=off", "GOFLAGS=-mod=mod", "GOTOOLCHAIN=local", "GOWORK=off", "CGO_ENABLED=0", "GONOSUMDB=*", "GONOSUMCHECK=1", "GOSUMDB=off",
	)
}

func goRun(ctx context.Context, a Args, dir string, args ...string) (time.Duration, error) {
	if _, err := exec.LookPath("go"); err != nil {
		return 0, skipped("no Go here")
	}
	cmd := exec.CommandContext(ctx, "go", args...)
	cmd.Dir, cmd.Env = dir, goEnv(a)
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &out
	t := time.Now()
	err := cmd.Run()
	d := time.Since(t)
	if err != nil {
		return d, ranFailed{program: "go", out: out.String(), err: err}
	}
	return d, nil
}

func newPrograms(ctx context.Context, a Args) (time.Duration, checked, error) {
	if _, err := exec.LookPath("go"); err != nil {
		return 0, checked{}, skipped("no Go here")
	}
	dir := filepath.Join(a.Scratch, "programs-"+strconv.Itoa(a.Round))
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return 0, checked{}, err
	}
	src := "package main\n\nvar v string\n\nfunc main() { _ = v }\n"
	if err := os.WriteFile(filepath.Join(dir, "main.go"), []byte(src), 0o644); err != nil {
		return 0, checked{}, err
	}
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module bentomeasure\n\ngo 1.21\n"), 0o644); err != nil {
		return 0, checked{}, err
	}
	var bins []string
	for i := 0; i < 6; i++ {
		bin := filepath.Join(dir, "p"+strconv.Itoa(i))
		cmd := exec.CommandContext(ctx, "go", "build", "-o", bin, "-ldflags=-X=main.v="+randomSuffix(), ".")
		cmd.Dir, cmd.Env = dir, goEnv(a)
		if out, err := cmd.CombinedOutput(); err != nil {
			return 0, checked{}, ranFailed{program: "go", out: string(out), err: err}
		}
		bins = append(bins, bin)
	}
	first, check, err := TimeTwice(bins, runProgram(ctx, dir))
	return first, checked{time: check, programs: len(bins)}, err
}

func smallFiles(dir string) (time.Duration, error) {
	data := bytes.Repeat([]byte("x"), 2048)
	var files []string
	t := time.Now()
	for d := 0; d < 250; d++ {
		sub := filepath.Join(dir, strconv.Itoa(d))
		if err := os.MkdirAll(sub, 0o755); err != nil {
			return 0, err
		}
		for f := 0; f < 20; f++ {
			p := filepath.Join(sub, strconv.Itoa(f))
			if err := os.WriteFile(p, data, 0o644); err != nil {
				return 0, err
			}
			files = append(files, p)
		}
	}
	for _, p := range files {
		if _, err := os.Stat(p); err != nil {
			return 0, err
		}
	}
	for _, p := range files {
		if _, err := os.ReadFile(p); err != nil {
			return 0, err
		}
	}
	if err := os.RemoveAll(dir); err != nil {
		return 0, err
	}
	return time.Since(t), nil
}

func gitStatus(ctx context.Context, a Args) (time.Duration, error) {
	if _, err := exec.LookPath("git"); err != nil {
		return 0, skipped("no git here")
	}
	pathOut, err := gitcmd.Run(files.OS{}, a.Repo, "rev-parse", "--git-path", "index")
	if err != nil {
		return 0, skipped("not a git worktree here")
	}
	index := strings.TrimSpace(pathOut)
	if !filepath.IsAbs(index) {
		index = filepath.Join(a.Repo, index)
	}
	cp := filepath.Join(a.Scratch, "index-"+strconv.Itoa(a.Round))
	if err := copyFile(index, cp); err != nil {
		return 0, err
	}
	cmd := gitcmd.Command(files.OS{}, a.Repo, "status", "--porcelain")
	cmd.Env = append(cmd.Env, "GIT_INDEX_FILE="+cp, "GIT_OPTIONAL_LOCKS=0")
	cmd.Stdout = io.Discard
	t := time.Now()
	if err := cmd.Run(); err != nil {
		return 0, err
	}
	return time.Since(t), nil
}

func search(ctx context.Context, a Args) (time.Duration, error) {
	needle := a.Needle
	if needle == "" {
		needle = "func"
	}
	if _, err := exec.LookPath("rg"); err == nil {
		cmd := exec.CommandContext(ctx, "rg", "-c", "--no-messages", needle, ".")
		cmd.Dir, cmd.Stdout = a.Repo, io.Discard
		t := time.Now()
		err := cmd.Run()
		var exit *exec.ExitError
		if err != nil && !(errors.As(err, &exit) && exit.ExitCode() == 1) {
			return 0, err
		}
		return time.Since(t), nil
	}
	t := time.Now()
	err := filepath.WalkDir(a.Repo, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() && d.Name() == ".git" {
			return filepath.SkipDir
		}
		if d.Type().IsRegular() {
			_, _ = os.ReadFile(p)
		}
		return nil
	})
	return time.Since(t), err
}

func copyFile(from, to string) error {
	b, err := os.ReadFile(from)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(to), 0o755); err != nil {
		return err
	}
	return os.WriteFile(to, b, 0o644)
}

func Versions(ctx context.Context) string {
	var out []string
	if v, err := gitcmd.Run(files.OS{}, "", "--version"); err == nil {
		out = append(out, versionLine(v))
	}
	for _, c := range [][]string{{"go", "version"}, {"rg", "--version"}} {
		b, err := exec.CommandContext(ctx, c[0], c[1:]...).Output()
		if err != nil {
			continue
		}
		out = append(out, versionLine(string(b)))
	}
	return strings.Join(out, "; ")
}

func HasGo(versions string) bool {
	return strings.Contains(versions, "go version ")
}

func randomSuffix() string {
	b := make([]byte, 4)
	_, _ = rand.Read(b)
	return fmt.Sprintf("%x", b)
}

func versionLine(s string) string {
	s = strings.TrimSpace(s)
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		return s[:i]
	}
	return s
}

func answerLine(out string) string {
	lines := said.Lines(out)
	if len(lines) == 0 {
		return ""
	}
	return strings.TrimSpace(lines[len(lines)-1])
}
