package detect

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/crash"
	"github.com/ThreeDotsLabs/bento/internal/files"
	"github.com/ThreeDotsLabs/bento/internal/oswords"
	"github.com/ThreeDotsLabs/bento/internal/sandbox"
)

type Detection struct {
	At             time.Time
	Mac            Mac
	Engines        []Engine
	Lima           Tool
	AppleContainer Tool
}

type Mac struct {
	Available bool
	Detail    string
}

type Tool struct {
	Installed bool
	Path      string
}

type Engine struct {
	Name          string
	Endpoint      string
	Running       bool
	Denied        bool
	Silent        bool
	Err           string
	Version       string
	APIVersion    string
	Desktop       string
	TooOld        bool
	OS            string
	Arch          string
	Memory        int64
	CPUs          int
	NVIDIAToolkit bool
	NativeLinux   bool
	Product       Product
}

type Product int

const (
	ProductOther Product = iota
	ProductDockerEngine
	ProductPodman
)

const MinDesktop = "4.44.3"

func (e Engine) Usable() bool { return e.Running && !e.TooOld }

func (e Engine) DownWords() string {
	if e.Silent {
		return e.Name + " doesn't answer"
	}
	return e.Name + " isn't running"
}

type Options struct {
	Files       files.FS
	Home        string
	Getenv      func(string) string
	LookPath    func(string) (string, error)
	SandboxExec string
	System      []string
	Timeout     time.Duration
}

func (o Options) withDefaults() Options {
	if o.Home == "" {
		o.Home, _ = o.Files.UserHomeDir()
	}
	if o.Getenv == nil {
		o.Getenv = o.Files.Getenv
	}
	if o.LookPath == nil {
		o.LookPath = exec.LookPath
	}
	if o.SandboxExec == "" {
		o.SandboxExec = "/usr/bin/sandbox-exec"
	}
	if o.Timeout == 0 {
		o.Timeout = 1500 * time.Millisecond
	}
	if o.System == nil {
		o.System = []string{"/var/run/docker.sock"}
	}
	return o
}

func Detect(ctx context.Context, o Options) Detection {
	o = o.withDefaults()
	d := Detection{At: time.Now()}
	var wg sync.WaitGroup
	wg.Add(2)
	crash.Go("detecting the Mac sandbox", func() {
		defer wg.Done()
		d.Mac = macSandbox(ctx, o)
	})
	crash.Go("detecting Docker", func() {
		defer wg.Done()
		d.Engines = engines(ctx, o)
	})
	if p, err := o.LookPath("limactl"); err == nil {
		d.Lima = Tool{Installed: true, Path: p}
	}
	if p, err := o.LookPath("container"); err == nil {
		d.AppleContainer = Tool{Installed: true, Path: p}
	}
	wg.Wait()
	return d
}

func Engines(ctx context.Context, o Options) []Engine {
	return engines(ctx, o.withDefaults())
}

func (d Detection) Engine(chosen string) (Engine, bool) {
	for _, e := range d.Engines {
		if chosen != "" && e.Endpoint == chosen && e.Usable() {
			return e, true
		}
	}
	for _, e := range d.Engines {
		if e.Usable() {
			return e, true
		}
	}
	return Engine{}, false
}

func (d Detection) Unheard() bool {
	if _, ok := d.Engine(""); ok {
		return false
	}
	return slices.ContainsFunc(d.Engines, func(e Engine) bool { return e.Silent })
}

const Patient = 15 * time.Second

func KeepHeard(now, before []Engine) []Engine {
	out := slices.Clone(now)
	for i, e := range out {
		if !e.Silent {
			continue
		}
		for _, b := range before {
			if b.Endpoint == e.Endpoint && b.Running {
				out[i] = b
			}
		}
	}
	return out
}

func (d Detection) Down() (Engine, bool) {
	for _, e := range d.Engines {
		if !e.Running && !e.Denied {
			return e, true
		}
	}
	return Engine{}, false
}

var Names = []string{"OrbStack", "Docker Desktop", "Colima", "Rancher Desktop", "Lima", "Docker"}

func App(engine string) string {
	switch engine {
	case "OrbStack":
		return "OrbStack"
	case "Docker Desktop":
		return "Docker"
	case "Rancher Desktop":
		return "Rancher Desktop"
	}
	return ""
}

func (d Detection) Problem() string {
	for _, e := range d.Engines {
		if e.TooOld {
			return e.Name + " is too old for sandboxes: it needs " + MinDesktop + " or newer"
		}
	}
	for _, e := range d.Engines {
		if e.Denied {
			return e.Name + " is running, but " + e.Err
		}
	}
	for _, e := range d.Engines {
		if !e.Running {
			return e.DownWords()
		}
	}
	if len(d.Engines) == 0 {
		return oswords.Say("No Docker was found on this Mac: install OrbStack or Docker Desktop")
	}
	return "Docker doesn't answer"
}

func macSandbox(ctx context.Context, o Options) Mac {
	if !sandbox.OnThisOS(core.SandboxMac) {
		return Mac{Detail: sandbox.MacOnlyWords}
	}
	if _, err := o.Files.Stat(o.SandboxExec); err != nil {
		return Mac{Detail: "sandbox-exec is missing"}
	}
	ctx, cancel := context.WithTimeout(ctx, o.Timeout)
	defer cancel()
	if err := exec.CommandContext(ctx, o.SandboxExec, "-p", "(version 1)(allow default)", "/usr/bin/true").Run(); err != nil {
		return Mac{Detail: "bento is already running inside a sandbox, and sandboxes can't be nested"}
	}
	return Mac{Available: true, Detail: "built into macOS"}
}

type candidate struct{ name, endpoint string }

func candidates(o Options) []candidate {
	known := []candidate{
		{"OrbStack", filepath.Join(o.Home, ".orbstack/run/docker.sock")},
		{"Docker Desktop", filepath.Join(o.Home, ".docker/run/docker.sock")},
		{"Colima", filepath.Join(o.Home, ".colima/default/docker.sock")},
		{"Colima", filepath.Join(o.Home, ".colima/docker.sock")},
		{"Rancher Desktop", filepath.Join(o.Home, ".rd/docker.sock")},
	}
	nameAt := func(endpoint string) string {
		for _, k := range known {
			if endpoint == "unix://"+k.endpoint {
				return k.name
			}
		}
		return ""
	}
	var out []candidate
	if h := o.Getenv("DOCKER_HOST"); h != "" {
		out = append(out, candidate{nameAt(h), h})
	}
	if h := contextHost(o.Files, o.Home); h != "" {
		out = append(out, candidate{nameAt(h), h})
	}
	for _, s := range o.System {
		known = append(known, candidate{"", s})
	}
	if lima, _ := o.Files.Glob(filepath.Join(o.Home, ".lima/*/sock/docker.sock")); len(lima) > 0 {
		for _, s := range lima {
			if strings.HasPrefix(filepath.Base(filepath.Dir(filepath.Dir(s))), "bento-") {
				continue
			}
			known = append(known, candidate{"Lima", s})
		}
	}
	for _, k := range known {
		if _, err := o.Files.Stat(k.endpoint); err == nil {
			out = append(out, candidate{k.name, "unix://" + k.endpoint})
		}
	}
	return out
}

func contextHost(fsys files.FS, home string) string {
	b, err := fsys.ReadFile(filepath.Join(home, ".docker/config.json"))
	if err != nil {
		return ""
	}
	var cfg struct {
		CurrentContext string `json:"currentContext"`
	}
	if json.Unmarshal(b, &cfg) != nil || cfg.CurrentContext == "" || cfg.CurrentContext == "default" {
		return ""
	}
	sum := sha256.Sum256([]byte(cfg.CurrentContext))
	b, err = fsys.ReadFile(filepath.Join(home, ".docker/contexts/meta", hex.EncodeToString(sum[:]), "meta.json"))
	if err != nil {
		return ""
	}
	var meta struct {
		Endpoints map[string]struct {
			Host string `json:"Host"`
		} `json:"Endpoints"`
	}
	if json.Unmarshal(b, &meta) != nil {
		return ""
	}
	return meta.Endpoints["docker"].Host
}

func engines(ctx context.Context, o Options) []Engine {
	cands := candidates(o)
	seen := map[string]int{}
	var uniq []candidate
	for _, c := range cands {
		key := c.endpoint
		if p, ok := strings.CutPrefix(c.endpoint, "unix://"); ok {
			if real, err := o.Files.EvalSymlinks(p); err == nil {
				key = "unix://" + real
			}
		}
		if i, ok := seen[key]; ok {
			if uniq[i].name == "" {
				uniq[i].name = c.name
			}
			continue
		}
		seen[key] = len(uniq)
		uniq = append(uniq, c)
	}
	out := make([]Engine, len(uniq))
	var wg sync.WaitGroup
	for i, c := range uniq {
		wg.Add(1)
		crash.Go("asking a Docker engine", func() {
			defer wg.Done()
			out[i] = probe(ctx, c, o.Timeout)
		})
	}
	wg.Wait()
	sort.SliceStable(out, func(i, j int) bool { return out[i].Usable() && !out[j].Usable() })
	return out
}

func Client(endpoint string, timeout time.Duration) (*http.Client, string, error) {
	switch {
	case strings.HasPrefix(endpoint, "unix://"):
		sock := strings.TrimPrefix(endpoint, "unix://")
		tr := &http.Transport{DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			var d net.Dialer
			return d.DialContext(ctx, "unix", sock)
		}}
		return &http.Client{Transport: tr, Timeout: timeout}, "http://engine", nil
	case strings.HasPrefix(endpoint, "tcp://"):
		return &http.Client{Timeout: timeout}, "http://" + strings.TrimPrefix(endpoint, "tcp://"), nil
	}
	return nil, "", fmt.Errorf("unsupported endpoint %s", endpoint)
}

func Probe(ctx context.Context, name, endpoint string, timeout time.Duration) Engine {
	return probe(ctx, candidate{name, endpoint}, timeout)
}

func probe(ctx context.Context, c candidate, timeout time.Duration) Engine {
	e := Engine{Name: c.name, Endpoint: c.endpoint}
	client, base, err := Client(c.endpoint, timeout)
	if err != nil {
		e.Err = err.Error()
		return e
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	get := func(path string, v any) error {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+path, nil)
		if err != nil {
			return err
		}
		resp, err := client.Do(req)
		if err != nil {
			return err
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			return fmt.Errorf("%s answered %s", path, resp.Status)
		}
		b, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
		if err != nil {
			return err
		}
		if v == nil {
			return nil
		}
		return json.Unmarshal(b, v)
	}
	if err := get("/_ping", nil); err != nil {
		if errors.Is(err, syscall.EACCES) {
			e.Denied = true
			e.Err = deniedFix
			return e
		}
		e.Silent, e.Err = timedOut(err), notRunning(err)
		return e
	}
	var v struct {
		Version    string `json:"Version"`
		APIVersion string `json:"ApiVersion"`
		Os         string `json:"Os"`
		Arch       string `json:"Arch"`
		Platform   struct {
			Name string `json:"Name"`
		} `json:"Platform"`
		Components []struct {
			Name string `json:"Name"`
		} `json:"Components"`
	}
	if err := get("/version", &v); err != nil {
		e.Silent, e.Err = timedOut(err), notRunning(err)
		return e
	}
	var info struct {
		OperatingSystem string                     `json:"OperatingSystem"`
		MemTotal        int64                      `json:"MemTotal"`
		NCPU            int                        `json:"NCPU"`
		Runtimes        map[string]json.RawMessage `json:"Runtimes"`
	}
	_ = get("/info", &info)
	e.Running = true
	e.Version, e.APIVersion, e.OS, e.Arch = v.Version, v.APIVersion, v.Os, v.Arch
	e.Memory, e.CPUs = info.MemTotal, info.NCPU
	_, e.NVIDIAToolkit = info.Runtimes["nvidia"]
	e.NativeLinux = runtime.GOOS == "linux"
	switch {
	case strings.Contains(info.OperatingSystem, "OrbStack"):
		e.Name = "OrbStack"
	case strings.HasPrefix(v.Platform.Name, "Docker Desktop"):
		e.Name = "Docker Desktop"
		e.Desktop = desktopVersion(v.Platform.Name)
		e.TooOld = e.Desktop != "" && older(e.Desktop, MinDesktop)
	case e.Name == "":
		e.Name = "Docker"
	}
	e.Product = productOf(v.Platform.Name, v.Components)
	return e
}

func productOf(platform string, components []struct {
	Name string `json:"Name"`
}) Product {
	engine := false
	for _, c := range components {
		if strings.HasPrefix(c.Name, "Podman") {
			return ProductPodman
		}
		engine = engine || c.Name == "Engine"
	}
	if strings.HasPrefix(platform, "Docker Engine") || platform == "" && engine {
		return ProductDockerEngine
	}
	return ProductOther
}

const deniedFix = "you aren't in the docker group: sudo usermod -aG docker $USER, then log out and back in"

func timedOut(err error) bool {
	var ne net.Error
	return errors.Is(err, context.DeadlineExceeded) || errors.As(err, &ne) && ne.Timeout()
}

func notRunning(err error) string {
	s := err.Error()
	switch {
	case strings.Contains(s, "connection refused"), strings.Contains(s, "no such file"), strings.HasSuffix(s, "EOF"):
		return "not running"
	case strings.Contains(s, "deadline exceeded"), strings.Contains(s, "Timeout"):
		return "doesn't answer"
	}
	return s
}

var versionRe = regexp.MustCompile(`\d+\.\d+\.\d+`)

func desktopVersion(platform string) string { return versionRe.FindString(platform) }

func older(a, b string) bool {
	pa, pb := strings.Split(a, "."), strings.Split(b, ".")
	for i := 0; i < len(pa) || i < len(pb); i++ {
		var x, y int
		if i < len(pa) {
			x, _ = strconv.Atoi(pa[i])
		}
		if i < len(pb) {
			y, _ = strconv.Atoi(pb[i])
		}
		if x != y {
			return x < y
		}
	}
	return false
}
