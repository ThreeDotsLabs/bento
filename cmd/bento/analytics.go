package main

import (
	"context"
	"flag"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/adapters/reportsend"
	"github.com/ThreeDotsLabs/bento/internal/analytics"
	"github.com/ThreeDotsLabs/bento/internal/analytics/reportpb"
	"github.com/ThreeDotsLabs/bento/internal/app"
	"github.com/ThreeDotsLabs/bento/internal/crash"
	"github.com/ThreeDotsLabs/bento/internal/perf"
	"github.com/ThreeDotsLabs/bento/internal/ui"
)

const reportsURL = "https://bento.threedots.tech/a"

func reportsTo() string {
	if testing.Testing() {
		return ""
	}
	return reportsURL
}

func buildVersion(version string) *reportpb.Version {
	if v := releaseVersion(version); v != nil {
		return v
	}
	return &reportpb.Version{Local: true}
}

const quitAnalyticsWithin = time.Second

const factsAfter = 10 * time.Second

const sendReportsWithin = 10 * time.Second

type launchFacts struct {
	measure  func() uint32
	find     func() (env *reportpb.Environment, known bool)
	once     sync.Once
	speed    atomic.Uint32
	programs atomic.Pointer[reportpb.Environment]
	found    atomic.Pointer[reportpb.Environment]
}

var facts = &launchFacts{measure: analytics.CPUSpeed}

func (f *launchFacts) cpuSpeed() uint32 {
	f.once.Do(func() { f.speed.Store(f.measure()) })
	return f.speed.Load()
}

func (f *launchFacts) read(ctx context.Context, a *app.App) {
	f.cpuSpeed()
	f.programs.Store(a.AnalyticsPrograms(ctx))
}

func (f *launchFacts) quitEnvironment(loop *reportpb.Environment) *reportpb.Environment {
	env := app.JoinAnalyticsSetup(loop, f.programsNow())
	f.addMachine(env)
	return env
}

func (f *launchFacts) environmentNow() *reportpb.Environment {
	env := app.JoinAnalyticsSetup(nil, f.programsNow())
	env.Setup = nil
	f.addMachine(env)
	return env
}

func (f *launchFacts) addMachine(env *reportpb.Environment) {
	env.Machine = machine()
	env.Machine.CpuSpeedMs = f.speed.Load()
	env.Linux = linux(macFiles)
	env.LaunchFactsRead = f.programs.Load() != nil
}

func (f *launchFacts) programsNow() *reportpb.Environment {
	if p := f.programs.Load(); p != nil {
		return p
	}
	if p := f.found.Load(); p != nil {
		return p
	}
	if f.find == nil {
		return nil
	}
	p, known := f.find()
	if known {
		f.found.Store(p)
	}
	return p
}

var analyticsDir string

var analyticsRec atomic.Pointer[analytics.Recorder]

func froze(fz perf.Freeze) {
	countFreeze(analyticsRec.Load(), fz)
}

func countFreeze(rec *analytics.Recorder, fz perf.Freeze) {
	rec.Took(fz.Length, func(t *reportpb.Timings) *reportpb.Spread { return t.WindowFroze })
	count, ok := freezeKinds[fz.Verdict]
	if !ok {
		rec.Bug()
		return
	}
	rec.CountBy(analytics.Bento, count)
	if fz.Unseen() {
		rec.CountBy(analytics.Bento, func(u *reportpb.Usage) { u.App.WindowFroze.WindowNotInUse++ })
	}
	if fz.Pressure == "critical" {
		rec.CountBy(analytics.Bento, func(u *reportpb.Usage) { u.App.WindowFroze.MemoryPressureCritical++ })
	}
}

var freezeKinds = map[string]func(*reportpb.Usage){
	perf.VerdictLock:       func(u *reportpb.Usage) { u.App.WindowFroze.WaitingForALock++ },
	perf.VerdictGhostty:    func(u *reportpb.Usage) { u.App.WindowFroze.InsideLibghostty++ },
	perf.VerdictBusy:       func(u *reportpb.Usage) { u.App.WindowFroze.BusyComputing++ },
	perf.VerdictWaiting:    func(u *reportpb.Usage) { u.App.WindowFroze.WaitingForAProgramOrTheDisk++ },
	perf.VerdictStopped:    func(u *reportpb.Usage) { u.App.WindowFroze.BentoStoppedAsAWhole++ },
	perf.VerdictMacBusy:    func(u *reportpb.Usage) { u.App.WindowFroze.ComputerBusy++ },
	perf.VerdictGPU:        func(u *reportpb.Usage) { u.App.WindowFroze.DrawingOnTheGpu++ },
	perf.VerdictUnclear:    func(u *reportpb.Usage) { u.App.WindowFroze.Unclear++ },
	perf.VerdictNoCore:     func(u *reportpb.Usage) { u.App.WindowFroze.NotGivenACore++ },
	perf.VerdictMemory:     func(u *reportpb.Usage) { u.App.WindowFroze.WaitingForMemory++ },
	perf.VerdictDocker:     func(u *reportpb.Usage) { u.App.WindowFroze.WaitingForDocker++ },
	perf.VerdictMainThread: func(u *reportpb.Usage) { u.App.WindowFroze.MainThreadStoppedAnswering++ },
	perf.VerdictDrawable:   func(u *reportpb.Usage) { u.App.WindowFroze.WaitingForMacosToTakeTheFrame++ },
	perf.VerdictCompositor: func(u *reportpb.Usage) { u.App.WindowFroze.WaitingForTheCompositorToTakeTheFrame++ },
}

func startAnalytics(ctx context.Context, statePath string, a *app.App, view *ui.UI) {
	dir := filepath.Join(filepath.Dir(statePath), "analytics")
	analyticsDir = dir
	offBy := analytics.Off(os.Getenv)
	send := reportsSender()
	facts.find = a.AnalyticsProgramsFound
	rec := analytics.New(analytics.Config{
		Files:   macFiles,
		Dir:     dir,
		Send:    send,
		Version: buildVersion(appVersion),
		OS:      operatingSystem(),
		Environment: func(ctx context.Context) *reportpb.Environment {
			env := a.AnalyticsSetup(ctx)
			env.Machine = machine()
			env.Machine.CpuSpeedMs = facts.cpuSpeed()
			env.Linux = linux(macFiles)
			env.LaunchFactsRead = true
			return env
		},
		EnvironmentNow: facts.environmentNow,
		Settings:       a.AnalyticsSettings,
		SetUpAlready:   func() bool { return len(a.State.Spaces) > 0 },
	})
	a.Analytics, a.AnalyticsOffBy = rec, offBy
	analyticsRec.Store(rec)
	view.SetAnalytics(rec, offBy, dir)
	if a.AnalyticsAllowed(!a.State.Settings.AnalyticsOff) {
		if err := rec.SetSharing(true); err != nil {
			log.Printf("analytics: %v", err)
		}
	}
	rec.Start(context.WithoutCancel(ctx))
	crash.Go("counting the last run's crash", func() { countPreviousCrash(rec) })
	bg := context.WithoutCancel(ctx)
	time.AfterFunc(factsAfter, func() {
		crash.Guard("reading the launch's facts", func() {
			if rec.Sharing() {
				facts.read(bg, a)
			}
		})
	})
}

func countPreviousCrash(rec *analytics.Recorder) {
	path := fatalLog()
	if path == "" {
		return
	}
	if log, err := macFiles.ReadFile(path); err == nil {
		if c, ok := analytics.CrashOf(analytics.PreviousRun(string(log))); ok {
			rec.Crashed(c)
		}
	}
}

func quitAnalytics(a *app.App, loop *reportpb.Environment) (sends bool) {
	rec := a.Analytics
	if rec == nil {
		return false
	}
	a.CountKeptAtQuit()
	a.CountUnpromptedAtQuit(time.Now())
	ctx, cancel := context.WithTimeout(context.Background(), quitAnalyticsWithin)
	defer cancel()
	rec.Close(ctx, facts.quitEnvironment(loop))
	return rec.Sends()
}

func quitLoopFacts(a *app.App) *reportpb.Environment {
	if a.Analytics == nil {
		return nil
	}
	return a.AnalyticsOnLoop()
}

func reportSender(exe, dir string) *exec.Cmd {
	c := exec.Command(exe, "send-reports", "--dir", dir)
	c.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	return c
}

func startReportSender(dir string) {
	exe, err := os.Executable()
	if err != nil {
		log.Printf("analytics: no sender at quit: %v", err)
		return
	}
	c := reportSender(exe, dir)
	if err := c.Start(); err != nil {
		log.Printf("analytics: no sender at quit: %v", err)
		return
	}
	_ = c.Process.Release()
}

func sendReports(args []string, send analytics.Sender, getenv func(string) string) int {
	fs := flag.NewFlagSet("send-reports", flag.ContinueOnError)
	dir := fs.String("dir", "", "the analytics folder")
	if err := fs.Parse(args); err != nil || *dir == "" {
		return 2
	}
	if send == nil || analytics.Off(getenv) != "" {
		return 0
	}
	ctx, cancel := context.WithTimeout(context.Background(), sendReportsWithin)
	defer cancel()
	analytics.SendQueued(ctx, analytics.Config{Files: macFiles, Dir: *dir, Send: send})
	return 0
}

func reportsSender() analytics.Sender {
	if url := reportsTo(); url != "" {
		return reportsend.New(url)
	}
	return nil
}

func releaseVersion(v string) *reportpb.Version {
	n := numbers(strings.TrimPrefix(v, "v"))
	if len(n) < 3 {
		return nil
	}
	return &reportpb.Version{Major: n[0], Minor: n[1], Patch: n[2]}
}

func numbers(v string) []uint32 {
	var out []uint32
	for part := range strings.SplitSeq(v, ".") {
		end := strings.IndexFunc(part, func(r rune) bool { return r < '0' || r > '9' })
		if end == 0 {
			break
		}
		if end > 0 {
			part = part[:end]
		}
		n, err := strconv.ParseUint(part, 10, 32)
		if err != nil {
			break
		}
		out = append(out, uint32(n))
		if end > 0 {
			break
		}
	}
	return out
}

func operatingSystem() reportpb.OperatingSystem {
	switch runtime.GOOS {
	case "darwin":
		return reportpb.OperatingSystem_OPERATING_SYSTEM_MACOS
	case "linux":
		return reportpb.OperatingSystem_OPERATING_SYSTEM_LINUX
	case "windows":
		return reportpb.OperatingSystem_OPERATING_SYSTEM_WINDOWS
	}
	return reportpb.OperatingSystem_OPERATING_SYSTEM_UNSPECIFIED
}

func cpuArchitecture() reportpb.CpuArchitecture {
	switch runtime.GOARCH {
	case "arm64":
		return reportpb.CpuArchitecture_CPU_ARCHITECTURE_ARM64
	case "amd64":
		return reportpb.CpuArchitecture_CPU_ARCHITECTURE_X86_64
	}
	return reportpb.CpuArchitecture_CPU_ARCHITECTURE_OTHER
}

func memoryGB(bytes uint64) uint32 {
	return analytics.RoundedDown((bytes + 1<<30 - 1) >> 30)
}

func cores(n int) uint32 {
	return analytics.RoundedDown(uint64(max(n, 0)))
}

func majorMinor(v string) *reportpb.MajorMinor {
	n := numbers(v)
	if len(n) == 0 {
		return nil
	}
	n = append(n, 0)
	return &reportpb.MajorMinor{Major: n[0], Minor: n[1]}
}

func distribution(osRelease string) reportpb.Distribution {
	var ids []string
	for line := range strings.SplitSeq(osRelease, "\n") {
		for _, key := range []string{"ID=", "ID_LIKE="} {
			if v, ok := strings.CutPrefix(line, key); ok {
				ids = append(ids, strings.Fields(strings.Trim(v, `"'`))...)
			}
		}
	}
	for _, id := range ids {
		switch id {
		case "ubuntu":
			return reportpb.Distribution_DISTRIBUTION_UBUNTU
		case "debian":
			return reportpb.Distribution_DISTRIBUTION_DEBIAN
		case "fedora":
			return reportpb.Distribution_DISTRIBUTION_FEDORA
		case "arch":
			return reportpb.Distribution_DISTRIBUTION_ARCH
		case "nixos":
			return reportpb.Distribution_DISTRIBUTION_NIXOS
		case "opensuse", "suse", "opensuse-leap", "opensuse-tumbleweed", "sles":
			return reportpb.Distribution_DISTRIBUTION_OPENSUSE
		}
	}
	if len(ids) == 0 {
		return reportpb.Distribution_DISTRIBUTION_UNSPECIFIED
	}
	return reportpb.Distribution_DISTRIBUTION_OTHER
}

func desktopOf(xdg string) reportpb.Desktop {
	d := strings.ToUpper(xdg)
	switch {
	case d == "":
		return reportpb.Desktop_DESKTOP_UNSPECIFIED
	case strings.Contains(d, "GNOME"):
		return reportpb.Desktop_DESKTOP_GNOME
	case strings.Contains(d, "KDE"):
		return reportpb.Desktop_DESKTOP_KDE
	case strings.Contains(d, "HYPRLAND"):
		return reportpb.Desktop_DESKTOP_HYPRLAND
	case strings.Contains(d, "SWAY"):
		return reportpb.Desktop_DESKTOP_SWAY
	case strings.Contains(d, "COSMIC"):
		return reportpb.Desktop_DESKTOP_COSMIC
	case strings.Contains(d, "XFCE"):
		return reportpb.Desktop_DESKTOP_XFCE
	case strings.Contains(d, "CINNAMON"):
		return reportpb.Desktop_DESKTOP_CINNAMON
	}
	return reportpb.Desktop_DESKTOP_OTHER
}
