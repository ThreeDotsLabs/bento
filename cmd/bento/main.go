package main

import (
	"cmp"
	"context"
	"errors"
	"flag"
	"fmt"
	"image"
	"io"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"runtime/pprof"
	"strconv"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/adapters/computerawake"
	"github.com/ThreeDotsLabs/bento/internal/adapters/machelper"
	"github.com/ThreeDotsLabs/bento/internal/adapters/macports"
	"github.com/ThreeDotsLabs/bento/internal/adapters/selfupdate"
	"github.com/ThreeDotsLabs/bento/internal/adapters/sshremenv"
	"github.com/ThreeDotsLabs/bento/internal/helper"
	"github.com/ThreeDotsLabs/bento/internal/httppool"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/remenvapi/serverbin"

	gioapp "gioui.org/app"
	"gioui.org/io/system"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"

	"github.com/ThreeDotsLabs/bento/internal/adapters/agentrun"
	"github.com/ThreeDotsLabs/bento/internal/adapters/gitcmd"
	"github.com/ThreeDotsLabs/bento/internal/agent"
	"github.com/ThreeDotsLabs/bento/internal/analytics/reportpb"
	"github.com/ThreeDotsLabs/bento/internal/app"
	"github.com/ThreeDotsLabs/bento/internal/appearance"
	"github.com/ThreeDotsLabs/bento/internal/appicon"
	"github.com/ThreeDotsLabs/bento/internal/appmenu"
	"github.com/ThreeDotsLabs/bento/internal/appview"
	"github.com/ThreeDotsLabs/bento/internal/closeguard"
	awake "github.com/ThreeDotsLabs/bento/internal/computerawake"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/crash"
	"github.com/ThreeDotsLabs/bento/internal/ctrltab"
	"github.com/ThreeDotsLabs/bento/internal/cursorkeep"
	"github.com/ThreeDotsLabs/bento/internal/demo/live"
	"github.com/ThreeDotsLabs/bento/internal/display"
	"github.com/ThreeDotsLabs/bento/internal/filepick"
	"github.com/ThreeDotsLabs/bento/internal/notify"
	"github.com/ThreeDotsLabs/bento/internal/osdirs"
	"github.com/ThreeDotsLabs/bento/internal/perf"
	"github.com/ThreeDotsLabs/bento/internal/pinch"
	"github.com/ThreeDotsLabs/bento/internal/scrollpace"
	"github.com/ThreeDotsLabs/bento/internal/secureinput"
	"github.com/ThreeDotsLabs/bento/internal/soundout"
	"github.com/ThreeDotsLabs/bento/internal/store"
	"github.com/ThreeDotsLabs/bento/internal/telemetry"
	"github.com/ThreeDotsLabs/bento/internal/term"
	"github.com/ThreeDotsLabs/bento/internal/titlebar"
	"github.com/ThreeDotsLabs/bento/internal/typepace"
	"github.com/ThreeDotsLabs/bento/internal/ui"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/winframe"
)

func init() { core.MacCores = runtime.NumCPU() }

func main() {
	httppool.CheckHealth()
	if err := leaveAppImage(); err != nil {
		log.Print(err)
	}
	if os.Getenv(sshremenv.AskpassSocketEnv) != "" && os.Getenv(sshremenv.AskpassTokenEnv) != "" {
		os.Exit(sshremenv.AskpassMain(os.Args[1:], os.Getenv, os.Stdout))
	}
	if len(os.Args) > 1 {
		switch os.Args[1] {
		case gitcmd.LendCommand:
			os.Exit(gitcmd.LendMain(os.Args[2:], os.Getenv, os.Stdin, os.Stdout, os.Stderr))
		case "codex-controlled":
			if err := agent.RunControlledCodexFromEnv(macFiles, os.Args[2:], macFiles.Environ(), os.Stdin, os.Stdout, os.Stderr); err != nil {
				fmt.Fprintln(os.Stderr, err)
				os.Exit(1)
			}
			return
		case "opencode-controlled":
			os.Exit(keptServer())
		case "hook":
			agent.RunHook(os.Stdin, os.Getenv)
			return
		case "typed-agent":
			os.Exit(typedAgent(os.Args[2:]))
		case "channel":
			if err := agent.RunChannel(os.Stdin, os.Stdout, macFiles.Getenv("BENTO_CHANNEL_URL")); err != nil {
				log.Fatal(err)
			}
			return
		case "config":
			os.Exit(configCommand(os.Args[2:], os.Stdout, os.Stderr))
		case "restart":
			os.Exit(restartCommand(os.Args[2:], os.Stdout, os.Stderr))
		case "demo-play":
			p, err := parseDemoPlay(os.Args[2:], os.Stderr)
			if err != nil {
				os.Exit(2)
			}
			play = p
			os.Args = os.Args[:1]
		case machelper.Command, machelper.OldCommand:
			os.Exit(helperCommand(os.Args[2:]))
		case computerawake.Command:
			if err := computerawake.Serve(os.Stdin, os.Stdout, os.Getenv, awake.Lease); err != nil {
				log.Fatal(err)
			}
			return
		case "sandbox-attach":
			os.Exit(sandboxAttach(os.Args[2:]))
		case "verify-run":
			os.Exit(verifyRun(os.Args[2:]))
		case "verify-hold":
			time.Sleep(2 * time.Minute)
			return
		case "--mac-version":
			fmt.Print(core.SayMacVersion(appVersion))
			return
		case "server-build":
			os.Exit(serverBuildCommand(os.Stdout, serverbin.Carried))
		case "measure-step":
			os.Exit(measureStep(os.Args[2:]))
		case "send-reports":
			os.Exit(sendReports(os.Args[2:], reportsSender(), os.Getenv))
		case "sandbox-image":
			if err := sandboxImage(); err != nil {
				log.Fatal(err)
			}
			return
		}
	}
	statePath := flag.String("state", "", "path of the JSON state file (default: ~/.config/bento/state.json)")
	flag.BoolVar(&printStartup, "print-startup", false, "print the startup timeline to stdout once the window is ready")
	flag.BoolVar(&profiling, "profile", false, "record a CPU profile every 10 minutes, each followed by a heap snapshot, into "+osdirs.LogShown("profiles")+" (a build from source records both without it); on macOS Go's CPU profiler can end bento, go.dev/issue/52672")
	flag.BoolVar(&forceUpdate, "force-update", false, "offer the latest release even when this build is that version, to try the update itself (a release build)")
	flag.Parse()
	if flag.NArg() > 0 {
		if flag.NArg() > 1 {
			fmt.Fprintln(os.Stderr, "usage: bento [folder]")
			os.Exit(2)
		}
		os.Exit(openFolderCommand(flag.Arg(0), *statePath, os.Stdout, os.Stderr, realOpenWorld()))
	}
	if exe, err := os.Executable(); err == nil {
		gitcmd.SetLendProgram(exe)
	}
	if play != nil && play.cpuProfile != "" {
		f, err := macFiles.Create(play.cpuProfile)
		if err != nil {
			log.Fatal(err)
		}
		if err := pprof.StartCPUProfile(f); err != nil {
			log.Fatal(err)
		}
	}
	if play != nil {
		p, err := demoPlayState()
		if err != nil {
			log.Fatal(err)
		}
		*statePath = p
	}
	restartExit, err := takeRestartExit()
	if err != nil {
		log.Fatal(err)
	}
	leaving.restartExit = restartExit
	if instanceHandover, err = takeInstanceHandover(); err != nil {
		log.Fatal(err)
	}
	if err := dropInheritedFromAgent(); err != nil {
		log.Fatal(err)
	}
	if runtime.GOOS == "darwin" {
		if err := setStartDir(); err != nil {
			log.Print(err)
		}
		if err := setStartPath(); err != nil {
			log.Print(err)
		}
	}
	if path := fatalLog(); path != "" {
		if err := recordFatalErrors(path, version()); err != nil {
			fmt.Fprintf(os.Stderr, "bento: the fatal log: %v\n", err)
		}
	}

	go func() {
		if err := perf.Interactive(); err != nil {
			log.Print(err)
		}
		leaving.end(run(*statePath))
	}()
	gioapp.Main()
}

var restarting atomic.Bool

const restartExitEnv = "BENTO_RESTART_EXIT"

func takeRestartExit() (int, error) {
	v := macFiles.Getenv(restartExitEnv)
	if err := os.Unsetenv(restartExitEnv); err != nil {
		return 0, fmt.Errorf("unsetting %s: %w", restartExitEnv, err)
	}
	if v == "" {
		return 0, nil
	}
	code, err := strconv.Atoi(v)
	if err != nil || code < 1 || code > 255 {
		return 0, fmt.Errorf("%s=%q: want an exit code from 1 to 255", restartExitEnv, v)
	}
	return code, nil
}

func relaunch() error {
	exe, err := os.Executable()
	if updatedExecutable != "" {
		exe, err = updatedExecutable, nil
	}
	if err != nil {
		return fmt.Errorf("finding the executable: %w", err)
	}
	if runtime.GOOS == "darwin" {
		if cmd := bundleRelaunch(exe, os.Args[1:], os.Getpid()); cmd != nil {
			if err := cmd.Start(); err != nil {
				return fmt.Errorf("reopening app bundle: %w", err)
			}
			return nil
		}
	}
	return syscall.Exec(exe, append([]string{exe}, os.Args[1:]...), handInstanceOver(restartEnv(macFiles.Environ(), exe), claimLine))
}

var printStartup bool

var profiling bool

func profileByDefault(sourceDir string) bool {
	return sourceDir != ""
}

func fullCommandLog(sourceDir string) bool {
	return sourceDir != ""
}

const (
	phaseFonts      = "Fonts"
	phaseState      = "State"
	phaseView       = "View"
	phaseFirstFrame = "First frame"
)

type boot struct {
	done          chan struct{}
	app           *app.App
	view          *ui.UI
	err           error
	fonts         chan *theme.Theme
	windowMayOpen chan struct{}
}

const windowHold = 250 * time.Millisecond

var launched = time.Now()

func run(statePath string) error {
	crash.Go("parsing the fonts", func() { _, _ = theme.Faces() })
	rec := telemetry.New()
	ctx, startup := rec.Start(context.Background(), "Startup", "")
	_, recording := rec.Start(ctx, "Performance recorder", "")
	meters := &perf.Meters{}
	sources := perf.NewSources()
	sampler := perf.New(perf.Config{Sources: sources, Meters: meters, Store: perf.NewStore(perf.DefaultKeep), Args: term.ProcessArgs})
	freezeDir := perf.DefaultFreezeDir(macFiles)
	reports := perf.FreezeNames(macFiles, freezeDir)
	crash.Go("reading the freeze reports", func() {
		sampler.Store().SetFreezes(perf.ReadFreezeHeads(macFiles, freezeDir, reports))
	})
	sampler.Store().SetStartLog(macFiles, perf.DefaultStartLog(macFiles))
	sampler.Store().SetEngineCallLog(macFiles, perf.DefaultEngineCallLog(macFiles))
	if file := perf.DefaultUsualFile(macFiles); file != "" {
		sampler.Store().Usual().SetFile(macFiles, file)
	}
	mainProbe := perf.NewMainThread()
	var traceFreezes func(io.Writer) error
	if macFiles.Getenv("BENTO_NO_FLIGHT_RECORDER") == "" {
		write, stopRecording := perf.StartFlightRecorder()
		defer stopRecording()
		traceFreezes = write
	}
	watchdog := perf.NewWatchdog(perf.WatchdogConfig{
		Files:  macFiles,
		Meters: meters, Store: sampler.Store(), Sources: sources, Dir: freezeDir, Main: mainProbe, GC: perf.ReadGC, Froze: froze,
		Trace: traceFreezes, Shown: shownLately,
	})
	recording.End()
	perfCtx, stopPerf := context.WithCancel(context.Background())
	defer stopPerf()
	defer sampler.Store().Usual().Wait()
	if perf.Supported {
		crash.Go("sampling performance", func() { sampler.Run(perfCtx) })
	}
	crash.Go("watching for freezes", func() { watchdog.Run(perfCtx) })
	if macFiles.Getenv("BENTO_THREADS_DEFAULT") == "" {
		var raiser perf.Raiser
		crash.Go("running bento's threads ahead of other programs'", func() { raiser.Keep(perfCtx, 0) })
	}
	launchProfiled := make(chan struct{})
	endLaunchProfile := sync.OnceFunc(func() { time.AfterFunc(time.Second, func() { close(launchProfiled) }) })
	profiler := perf.Profiler{Files: macFiles, Dir: perf.DefaultProfileDir(macFiles), Every: 10 * time.Minute, Keep: 36, CPU: profiling || profileByDefault(sourceDir), Launch: launchProfiled}
	if profiler.CPU {
		crash.Go("recording profiles", func() {
			if err := profiler.Run(perfCtx); err != nil {
				log.Printf("recording profiles: %v", err)
			}
		})
	}
	if statePath == "" {
		p, err := store.DefaultPath(macFiles)
		if err != nil {
			return err
		}
		statePath = p
	}
	if freezeDir != "" {
		helperDir := filepath.Join(filepath.Dir(statePath), helper.DirName)
		crash.Go("keeping the helper's log", func() { keepHelperLog(ctx, macFiles, helperDir, filepath.Dir(freezeDir)) })
	}
	_, statErr := macFiles.Stat(statePath)
	stateExisted := statErr == nil
	st := store.NewBehind(store.NewJSON(macFiles, statePath))
	type stateRead struct {
		state *core.State
		err   error
	}
	readState := make(chan stateRead, 1)
	crash.Go("reading the state", func() {
		r := stateRead{err: errors.New("bento couldn't read its state")}
		defer func() { readState <- r }()
		r.state, r.err = timed(ctx, rec, phaseState, st.Load)
	})
	w := new(gioapp.Window)
	sampler.SetChanged(w.Invalidate)
	crash.Default.Configure(macFiles, crashLog(), w.Invalidate)
	drops := newDroppedFrames(crash.Default)
	w.FramePanic = drops.dropped
	w.EventPanic = func(v any, stack []byte) {
		crash.Default.Notify(crash.Default.Record("handling an event of the window", v, stack))
	}
	hooks, err := timed(ctx, rec, "Hook listener", func() (*agent.Receiver, error) { return agent.Listen(w.Invalidate) })
	if err != nil {
		return err
	}
	answerContainers(hooks)
	if appVersion != "" {
		crash.Go("registering with the desktop", func() {
			if exe, err := os.Executable(); err == nil {
				_ = desktop.register(cmp.Or(appImage, exe))
			}
		})
	}
	_, claim := rec.Start(ctx, "Single instance", "")
	me := app.ThisProcess(hooks.Addr())
	running, release, err := app.ClaimInstance(macFiles, statePath, me, instanceHandover)
	claim.End()
	if silent := (app.InstanceSilent{}); errors.As(err, &silent) {
		refuseStart(silent)
		return err
	}
	if err != nil {
		return err
	}
	if running {
		fmt.Println("bento is already running; brought its window to the front")
		return nil
	}
	claimLine = me.Line()
	defer func() {
		if !restarting.Load() {
			release()
		}
	}()
	hooks.OnActivate = func() {
		w.Perform(system.ActionRaise)
		w.Invalidate()
	}
	var restartCommanded atomic.Bool
	hooks.OnRestart = func(claim string) bool {
		if claim != claimLine {
			return false
		}
		restartCommanded.Store(true)
		w.Invalidate()
		return true
	}
	opens := make(chan *openHanded, 4)
	hooks.OnOpen = func(claim, folder string) (string, int, bool) {
		if claim != claimLine {
			return "", 0, false
		}
		a, ok := handOver(opens, folder, w.Invalidate)
		if ok {
			w.Perform(system.ActionRaise)
		}
		return a.Line, a.Code, true
	}
	clicks := make(chan string, 16)

	var systemDark atomic.Bool
	_, looked := rec.Start(ctx, "Appearance", "")
	systemDark.Store(appearance.SystemDark())
	appearance.Watch(func() {
		systemDark.Store(appearance.SystemDark())
		w.Invalidate()
	})
	appearance.WatchAccessibility(w.Invalidate)
	looked.End()
	read := <-readState
	state, err := read.state, read.err
	if err != nil {
		return fmt.Errorf("loading state: %w", err)
	}
	theme.Set(theme.Resolve(state.Settings.Appearance, systemDark.Load()))
	termMode.Store(uint32(theme.Current()))
	if state.Settings.TerminalColours == core.TerminalColoursDark {
		termMode.Store(uint32(theme.Dark))
	}
	winSize := image.Pt(1600, 1000)
	if play != nil && play.size != (image.Point{}) {
		winSize = play.size
	} else if saved, ok := winframe.SavedSize(); ok {
		winSize = saved
	}
	opts := []gioapp.Option{gioapp.Title("bento"), gioapp.Size(unit.Dp(winSize.X), unit.Dp(winSize.Y)), gioapp.MinSize(unit.Dp(900), unit.Dp(600))}
	if titlebar.Supported {
		opts = append(opts, gioapp.Decorated(false))
	}
	w.Option(opts...)

	sink := &ui.Sink{}
	b := &boot{done: make(chan struct{}), fonts: make(chan *theme.Theme, 1), windowMayOpen: make(chan struct{})}
	windowMayOpen := sync.OnceFunc(func() { close(b.windowMayOpen) })
	crash.Go("starting bento", func() {
		defer close(b.done)
		if !crash.Guard("starting bento", func() {
			b.app, b.view, b.err = load(ctx, rec, w, hooks, sink, statePath, st, state, clicks, b.fonts, windowMayOpen)
		}) {
			b.err = fmt.Errorf("bento couldn't start; the details are in %s", crash.Default.Path())
		}
		if b.err == nil && perf.Supported {
			_, perfSpan := rec.Start(ctx, "Performance sampler", "")
			defer perfSpan.End()
			b.app.Perf = sampler
			sampler.SetTerminals(b.app)
			b.view.SetPerf(sampler)
			if profiler.CPU {
				b.view.SetProfileDir(profiler.Dir)
			}
			if mins := b.app.State.Settings.Perf.Keep; mins > 0 {
				sampler.Store().SetKeep(time.Duration(mins) * time.Minute)
			}
		}
	})
	_, window := rec.Start(ctx, "Window", "")

	var (
		ops        op.Ops
		wake       *time.Timer
		a          *app.App
		view       *ui.UI
		ready      bool
		nativeView uintptr
		mode       = theme.Current()
		zoom       = 100
		ticked     = core.AppearanceAuto
		picked     atomic.Pointer[string]
		undoMenu   struct {
			title     string
			shown, on bool
		}
		undoChosen                     atomic.Bool
		settingsChosen, settingsByKey  atomic.Bool
		newSpaceChosen                 atomic.Bool
		secureToggled, secureOffChosen atomic.Bool
		secureMenu                     struct{ ticked, held, set bool }
		awakeToggled                   atomic.Bool
		awakeMenu                      struct{ ticked, set bool }
		win                            *live.Window
		watchAsked                     atomic.Bool
		setUpChosen                    atomic.Bool
		setUpWhy                       = "-"
		commandOffered                 bool
		fullscreen                     bool
		focused                        = true
		scrollAtOnce                   bool
		keysChosen                     atomic.Bool
		feedbackChosen                 atomic.Bool
		whatsNewChosen                 atomic.Bool
		docsChosen                     atomic.Bool
		commandChosen                  atomic.Bool
		starChosen                     atomic.Bool
	)
	var (
		gate     leaveGate
		leaveNow bool
	)
	var (
		quitHolds, quitAsked, quitDone, quitClosing atomic.Bool
		quitting                                    *app.Quitting
		quitErr                                     error
		quitEnded                                   = make(chan struct{})
		quitFrozen                                  op.Ops
		quitMacro                                   op.MacroOp
		quitCall                                    op.CallOp
	)
	mayClose := func() bool {
		if quitDone.Load() || quitClosing.Load() {
			return true
		}
		if quitAsked.Load() {
			return false
		}
		if gate.mayClose(&restarting) {
			if !quitHolds.Load() {
				return true
			}
			quitAsked.Store(true)
			crash.Go("quitting", w.Invalidate)
			return false
		}
		crash.Go("showing the window", func() {
			w.Perform(system.ActionRaise)
			w.Invalidate()
		})
		return false
	}
	closeguard.Guard(0, mayClose)
	quit := func() {
		if mayClose() {
			w.Perform(system.ActionClose)
		}
	}
	restart := func() {
		restarting.Store(true)
		quit()
	}
	restartNow := func() {
		gate.allowed.Store(true)
		restart()
	}
	updates, stopUpdates := startUpdates(w.Invalidate)
	defer stopUpdates()
	var restartAsked atomic.Bool
	var updateAsked atomic.Bool
	var quitAndStopAsked atomic.Bool
	updateStep := func(start func()) func() {
		return func() {
			if updates.source.Snapshot().Ready {
				restartAsked.Store(true)
				w.Invalidate()
				return
			}
			start()
		}
	}
	_, held := rec.Start(ctx, "Holding the window", "")
	select {
	case <-b.done:
	case <-b.windowMayOpen:
	case <-time.After(time.Until(launched.Add(windowHold))):
	}
	held.End()
	launchLog := newLaunch()
	traceDir := macFiles.Getenv("BENTO_TRACE")
	if play != nil && play.trace != "" {
		traceDir = play.trace
	}
	var tracer *frameTracer
	if traceDir != "" {
		t, err := newFrameTracer(traceDir)
		if err != nil {
			return fmt.Errorf("the frame trace: %w", err)
		}
		tracer = t
		if play != nil {
			tracer.every, tracer.only = play.every, play.picturesOf
		}
		defer tracer.close()
	}
	var playUntil, firstUntil time.Time
	var dropsSeen uint64
	var soundOut *soundout.Watcher
	defer func() { soundOut.Stop() }()
	var (
		firstFrame, framePart trace.Span
		frameCtx              context.Context
	)
	part := func(name string) {
		if framePart != nil {
			framePart.End()
			framePart = nil
		}
		if firstFrame != nil && name != "" {
			_, framePart = rec.Start(frameCtx, name, "")
		}
	}
	for {
		mainProbe.Waiting()
		ev := w.Event()
		mainProbe.Busy()
		if v, ok := titlebar.ViewOf(ev); ok {
			_, viewSpan := rec.Start(ctx, "Window's view", "")
			nativeView = v
			ctrltab.Install(v)
			pinch.Watch(v, w.Invalidate)
			if play == nil || play.size == (image.Point{}) {
				winframe.Remember(v)
			}
			cursorkeep.Keep(macFiles, w, v)
			scrollpace.SetBuild(version())
			scrollpace.SetProbe(scrollProbe(sources))
			scrollpace.Focus(time.Now(), focused)
			scrollpace.Watch(macFiles, v)
			typepace.Watch(macFiles, v)
			typepace.SetAtOnce(macFiles.Getenv("BENTO_TYPE_ON_TICK") == "")
			display.Watch(v, w.Invalidate)
			if soundOut == nil {
				soundOut = soundout.Watch(w.Invalidate)
				if view != nil {
					view.SetSoundOutput(soundOut.Now)
				}
			}
			appicon.Set()
			appmenu.AddRestart(restart)
			if updates.source != nil {
				var build func()
				if updates.build != nil {
					build = updateStep(updates.build)
				}
				appmenu.AddRebuild(build, func() {
					updateAsked.Store(true)
					w.Invalidate()
				})
			}
			appmenu.AddQuit(quit)
			appmenu.AddQuitAndStop(func() {
				quitAndStopAsked.Store(true)
				w.Invalidate()
			})
			closeguard.Guard(v, mayClose)
			filepick.Watch(v)
			appmenu.AddAppearance([]appmenu.Appearance{
				{Key: core.AppearanceAuto, Title: "Auto"},
				{Key: core.AppearanceLight, Title: "Light"},
				{Key: core.AppearanceDark, Title: "Dark"},
			}, func(key string) {
				picked.Store(&key)
				w.Invalidate()
			})
			appmenu.TickAppearance(ticked)
			appmenu.AddSettings(func(byKey bool) {
				settingsByKey.Store(byKey)
				settingsChosen.Store(true)
				w.Invalidate()
			})
			appmenu.AddNewSpace(func() {
				newSpaceChosen.Store(true)
				w.Invalidate()
			})
			appmenu.AddSecureInput(func() {
				secureToggled.Store(true)
				w.Invalidate()
			}, func() {
				secureOffChosen.Store(true)
				w.Invalidate()
			})
			appmenu.AddKeepAwake(core.ComputerAwakeTitle, func() {
				awakeToggled.Store(true)
				w.Invalidate()
			})
			appmenu.AddUndo(func() {
				undoChosen.Store(true)
				w.Invalidate()
			})
			appmenu.AddInstallCommand(func() {
				commandChosen.Store(true)
				w.Invalidate()
			})
			appmenu.AddHelp(func() {
				watchAsked.Store(true)
				w.Invalidate()
			})
			appmenu.AddSetUp(func() {
				setUpChosen.Store(true)
				w.Invalidate()
			})
			appmenu.AddKeyboardShortcuts(func() {
				keysChosen.Store(true)
				w.Invalidate()
			})
			appmenu.AddWhatsNew(func() {
				whatsNewChosen.Store(true)
				w.Invalidate()
			})
			appmenu.AddDocs(func() {
				docsChosen.Store(true)
				w.Invalidate()
			})
			appmenu.AddShareFeedback(func() {
				feedbackChosen.Store(true)
				w.Invalidate()
			})
			appmenu.AddStar(func() {
				starChosen.Store(true)
				w.Invalidate()
			})
			titlebar.Unify(nativeView, theme.Surface, mode == theme.Dark, zoomedTitleBar(zoom))
			viewSpan.End()
		}
		switch e := ev.(type) {
		case gioapp.DestroyEvent:
			stopUpdates()
			if wake != nil {
				wake.Stop()
			}
			if !ready {
				<-b.done
				a = b.app
			}
			if quitting != nil {
				leaving.windowClosed()
				<-quitEnded
				return closedWith(quitErr, e.Err, restarting.Load())
			}
			if a != nil {
				if view != nil {
					for _, line := range writeUnsaved(a, view.LeaveSaves()) {
						log.Printf("not saved on quit: %s", line)
					}
					keepSheetAtQuit(a, view.SheetAtQuit(), time.Now())
				}
				if win != nil {
					win.Close()
				}
				if quitAnalytics(a, quitLoopFacts(a)) {
					startReportSender(analyticsDir)
				}
				quitKeyTally()
				a.Close()
				if err := a.FlushAndWait(); err != nil {
					return err
				}
			}
			return closedWith(nil, e.Err, restarting.Load())
		case gioapp.ConfigEvent:
			titlebar.Unify(nativeView, theme.Surface, mode == theme.Dark, zoomedTitleBar(zoom))
			fullscreen = e.Config.Mode == gioapp.Fullscreen
			if a != nil && quitting == nil {
				a.SetWindowFocused(time.Now(), e.Config.Focused)
			}
			if e.Config.Focused != focused {
				scrollpace.Focus(time.Now(), e.Config.Focused)
			}
			focused = e.Config.Focused
			launchLog.focused(time.Now(), focused)
			if view != nil {
				view.SetWindowFocused(focused)
			}
			w.Invalidate()
		case gioapp.FrameEvent:
			frameBegan := time.Now()
			if window != nil {
				window.End()
				window = nil
				launchLog.Window = launchLog.ms(time.Now())
			}
			firstFrame = nil
			if !ready {
				select {
				case <-b.done:
					if b.err != nil {
						return b.err
					}
					_, setUp := rec.Start(ctx, "Setting up the window", "")
					ready, a, view = true, b.app, b.view
					a.Quit = func() { crash.Go("quitting", quit) }
					fonts := newDemoFonts()
					win = live.New(view, live.UserApp{State: a.State, Dispatch: a.Dispatch}, demoPlayer(fonts))
					win.Prepare = fonts.start
					win.Icon = appIconOp()
					view.SetIcon(win.Icon)
					if soundOut != nil {
						view.SetSoundOutput(soundOut.Now)
					}
					win.First = live.FirstLaunch(stateExisted, a.State)
					win.Analytics, win.Again = a.Analytics, stateExisted && a.State.DemoUnfinished
					view.SetWatchDemo(func() { watchAsked.Store(true) })
					view.SetAppVersion(appVersion)
					a.AppVersion = appVersion
					if updates.source != nil {
						view.SetUpdates(updates.source)
						home, _ := macFiles.UserHomeDir()
						view.SetUpdateHeld(updates.held, home)
						a.UpdateHeld = updates.held
						restartUpdated := func() {
							updatedExecutable = filepath.Join(updates.bundle, "Contents", "MacOS", "bento")
							if updates.executable != "" {
								updatedExecutable = updates.executable
							}
							restart()
						}
						view.SetUpdateRestart(restartUpdated)
						readyBinary := filepath.Join(updates.bundle, "Contents", "MacOS", "bento")
						if updates.executable != "" {
							readyBinary = updates.executable
						}
						ready := readyMacVersionOf(readyBinary, a.Files.Stat, readyMacVersion)
						view.SetUpdateReadyVersion(ready)
						a.Updates, a.RestartUpdated, a.ReadyMacVersion = updates.source, restartUpdated, ready
						switch u := updates.source.(type) {
						case *selfupdate.Brew:
							u.HoldQuit(a.HoldQuitWhileBrewInstalls)
						case *selfupdate.AppZip:
							u.HoldQuit(a.HoldQuitWhileAppSwaps)
						case *selfupdate.Package:
							u.TypeWith(a.TypeUpdate)
						}
					}
					a.RestartBento = restart
					if a.DirWritable != nil {
						view.SetBentoCommand(a.BentoCommand)
					}
					a.SecureInput = secureinput.Mac(w.Invalidate)
					a.ComputerAwake = computerawake.New(macFiles, filepath.Dir(statePath))
					quitHolds.Store(true)
					view.SetWindowFocused(focused)
					a.Unsaved = view.UnsavedIn
					view.SetCrashInfo(ui.CrashInfo{
						Version: version() + " · " + systemVersion(),
						Release: appVersion, Commit: shortCommit(), System: systemVersion(), Arch: runtime.GOARCH,
						ShowLog: func() { showInFinder(crash.Default.Path()) },
						Restart: restartNow,
						OpenURL: func(url string) { _ = openURL(url) },
					})
					if !focused {
						a.SetWindowFocused(time.Now(), false)
					}
					setUp.End()
					frameCtx, firstFrame = rec.Start(ctx, phaseFirstFrame, "")
					if play != nil {
						win.First = true
						firstUntil = time.Now()
						if play.first {
							firstUntil = firstUntil.Add(firstFor)
							time.AfterFunc(firstFor, w.Invalidate)
						}
					}
				default:
					gtx := gioapp.NewContext(&ops, e)
					paint.Fill(gtx.Ops, theme.Bg)
					gtx.Execute(op.InvalidateCmd{})
					e.Frame(gtx.Ops)
					launchLog.bootFrame(frameBegan, time.Now())
					if tracer != nil {
						tracer.frame(frameInfo{at: time.Now(), size: e.Size, scale: e.Metric.PxPerDp, booting: true}, gtx.Ops)
					}
					continue
				}
			}
			if quitting != nil {
				gtx := gioapp.NewContext(&ops, e)
				quitCall.Add(gtx.Ops)
				e.Frame(gtx.Ops)
				continue
			}
			beginQuit := quitAsked.Load()
			now := time.Now()
			meters.FrameStart(now)
			scrollpace.FrameStart(now)
			keysPane, keysOut := a.KeysOutput()
			typepace.FrameStart(now, typepace.Target{Pane: string(keysPane), Out: keysOut})
			if restartAsked.Swap(false) {
				crash.Guard("restarting to update", view.RestartToUpdate)
			}
			if restartCommanded.Swap(false) {
				crash.Guard("restarting", func() { view.AskRestart(restart) })
			}
			if updateAsked.Swap(false) {
				crash.Guard("updating the app", view.PressUpdate)
			}
			if quitAndStopAsked.Swap(false) {
				view.AskQuitAndStop(func(everywhere, afterMoves bool) {
					a.QuitAndStop(everywhere, func() {
						gate.answer(afterMoves)
						a.Quit()
					})
				})
			}
			if again, held := gate.take(); held {
				leave := func() {
					gate.allow(again, &restarting)
					leaveNow = true
				}
				if afterMoves, answered := gate.takeAnswer(); answered && !again {
					view.LeaveAnswered(again, afterMoves, leave)
				} else {
					view.AskToLeave(again, leave)
				}
			}
			crash.Guard("opening a notification", func() { openClicked(now, a, view, clicks) })
			crash.Guard("opening a folder from a terminal", func() { openHandedFolders(now, a, win, opens) })
			screen := view.Screen()
			if !focused {
				screen += " · " + perf.ScreenUnfocused
			}
			meters.SetScreen(now, screen)
			tickStart := time.Now()
			part("Tick")
			crash.Guard("updating agents and worktrees", func() {
				if err := a.Tick(now); err != nil {
					log.Printf("tick: %v", err)
				}
				logKeyTally(view)
			})
			tickTook := time.Since(tickStart)
			panics := 0
			if !firstUntil.IsZero() && !now.Before(firstUntil) {
				firstUntil = time.Time{}
				win.GoOn(now)
			}
			for _, r := range crash.Default.Drain() {
				panics++
				crash.Guard("showing an error", func() {
					report := r.Text(version()+" · "+systemVersion(), view.Screen())
					_ = a.Dispatch(now, crashNotice(r, crash.Default.Path(), report))
				})
			}
			if titlebar.Supported {
				inset := titlebar.ButtonsInset
				if fullscreen {
					inset = 0
				}
				view.SetTitleBarInset(inset)
			}
			view.SetSystemDark(systemDark.Load())
			view.FollowKeyWords()
			sys := appearance.Accessibility()
			view.SetReduceMotion(sys.ReduceMotion)
			view.SetIncreaseContrast(sys.IncreaseContrast)
			view.SetDoubleClickInterval(sys.DoubleClick)
			view.SetPinch(pinch.Take)
			view.SetDisplay(display.Current())
			if m := picked.Swap(nil); m != nil {
				view.PickAppearance(*m)
			}
			if undoChosen.Swap(false) {
				view.EditUndo()
			}
			if settingsChosen.Swap(false) {
				view.CountMenuBar(keymap.Settings, settingsByKey.Load())
				view.OpenSettings()
			}
			if newSpaceChosen.Swap(false) {
				view.CountMenuBar(keymap.NewSpace, false)
				view.OpenNewSpace()
			}
			if secureToggled.Swap(false) && secureinput.Supported {
				_ = a.Dispatch(now, core.SetSecureKeyboardEntry{On: !a.State.Settings.SecureKeyboardEntry})
			}
			if awakeToggled.Swap(false) {
				view.CountMenuBar(keymap.KeepComputerAwake, false)
				on := !a.State.Settings.ComputerAwake.On
				_ = a.Dispatch(now, core.SetComputerAwake{On: &on})
			}
			if secureOffChosen.Swap(false) && a.State.SecureInput.Held {
				_ = a.Dispatch(now, core.TurnOffSecureInput{})
			}
			if setUpChosen.Swap(false) {
				view.CountMenuBar(keymap.SetUpWithConcierge, false)
				view.SetUpWithConcierge()
			}
			if keysChosen.Swap(false) {
				view.OpenKeyboardShortcuts()
			}
			if feedbackChosen.Swap(false) {
				view.OpenShareFeedbackFromHelp()
			}
			if whatsNewChosen.Swap(false) {
				view.OpenWhatsNewFromHelp()
			}
			if commandChosen.Swap(false) {
				view.InstallBentoCommandFromMenu()
			}
			if missing := a.BentoCommandMissing(); missing != commandOffered {
				commandOffered = missing
				appmenu.ShowInstallCommand(missing)
			}
			if docsChosen.Swap(false) {
				view.OpenDocsFromHelp()
			}
			appmenu.SetShareFeedbackDraft(a.State.FeedbackWaits())
			if starChosen.Swap(false) {
				view.CountMenuBar(keymap.StarBento, false)
				view.StarBento()
			}
			fontsNow := false
			select {
			case full := <-b.fonts:
				view.SetShaper(full.Shaper)
				launchLog.Fonts = launchLog.ms(now)
				fontsNow = true
			default:
			}
			if watchAsked.Swap(false) {
				win.Watch(now)
			}
			layStart := time.Now()
			part("Layout")
			gtx := drops.draw(win, func() layout.Context {
				if beginQuit {
					g := gioapp.NewContext(&quitFrozen, e)
					quitMacro = op.Record(g.Ops)
					return g
				}
				return gioapp.NewContext(&ops, e)
			})
			layTook := time.Since(layStart)
			if m, z := theme.Current(), view.InterfaceZoom(); m != mode || z != zoom {
				mode, zoom = m, z
				titlebar.Unify(nativeView, theme.Surface, mode == theme.Dark, zoomedTitleBar(zoom))
			}
			if tm := view.TerminalMode(); uint32(tm) != termMode.Load() {
				termMode.Store(uint32(tm))
				a.SetTerminalColours(terminalColours(tm))
			}
			if t, h := a.State.Settings.SecureKeyboardEntry, a.State.SecureInput.Held; !secureMenu.set || t != secureMenu.ticked || h != secureMenu.held {
				secureMenu.ticked, secureMenu.held, secureMenu.set = t, h, true
				why := ""
				if !secureinput.Supported {
					why = secureinput.Why
				}
				appmenu.SetSecureInput(t, h, why)
			}
			if on := a.State.Settings.ComputerAwake.On; !awakeMenu.set || on != awakeMenu.ticked {
				awakeMenu.ticked, awakeMenu.set = on, true
				appmenu.SetKeepAwake(on)
			}
			typepace.SetQuiet(a.State.PaneAtPrompt(a.State.SecureInput.KeysIn))
			if key := cmp.Or(a.State.Settings.Appearance, core.AppearanceAuto); key != ticked {
				ticked = key
				appmenu.TickAppearance(key)
			}
			if title, shown, on := view.EditUndoMenu(); title != undoMenu.title || shown != undoMenu.shown || on != undoMenu.on {
				undoMenu.title, undoMenu.shown, undoMenu.on = title, shown, on
				appmenu.SetUndo(title, shown, on)
			}
			if why := view.SetUpWhy(); why != setUpWhy {
				setUpWhy = why
				appmenu.SetSetUp(why)
			}
			gate.needs.Store(view.LeaveNeedsAnswer())
			a.SetQuitWaiting(view.QuitWaiting())
			titlebar.SetDragRegions(view.TitleDragRegions())
			afterStart := time.Now()
			part("After the layout")
			commanded := appview.AfterFrame(a, view, sink, now)
			afterTook := time.Since(afterStart)
			if commanded {
				w.Invalidate()
			}
			if next, ok := a.NextWake(); ok {
				if wake != nil {
					wake.Stop()
				}
				wake = time.AfterFunc(time.Until(next), w.Invalidate)
			}
			if beginQuit {
				quitCall = quitMacro.Stop()
				gtx = gioapp.NewContext(&ops, e)
				quitCall.Add(gtx.Ops)
			}
			submitStart := time.Now()
			part("Drawing on the GPU")
			e.Frame(gtx.Ops)
			submitTook := time.Since(submitStart)
			if view.TakeFeedbackWindow() {
				part("Picturing the window")
				a.KeepFeedbackWindow(windowPicture(gtx.Ops, e.Size))
			}
			part("")
			gioapp.SetPaced(win.Playing())
			if tracer != nil || play != nil {
				tr := win.Trace()
				if tracer != nil {
					n := drops.count()
					tracer.frame(frameInfo{at: now, size: e.Size, scale: e.Metric.PxPerDp, dropped: n != dropsSeen, panics: panics, trace: tr, work: time.Since(now), layout: layTook, after: afterTook, submit: submitTook, times: w.FrameTimes()}, gtx.Ops)
					dropsSeen = n
				}
				if play != nil && play.nextAfter > 0 {
					play.press(win, now, tr)
				}
				if play != nil && play.quitAfter && playUntil.IsZero() && (tr.Err != nil || play.over(tr)) {
					if tr.Err != nil {
						fmt.Fprintf(os.Stderr, "demo-play: the run failed at step %d: %v\n", tr.Step, tr.Err)
					}
					playUntil = now.Add(quitHold)
					time.AfterFunc(quitHold, w.Invalidate)
				}
				if !playUntil.IsZero() && !now.Before(playUntil) {
					win.Close()
					a.Close()
					return a.FlushAndWait()
				}
			}
			if drops.shown() {
				w.Invalidate()
			}
			end := time.Now()
			meters.FrameEnd(end)
			ft := w.FrameTimes()
			scrollpace.FrameEnd(end, scrollpace.Frame{
				Tick: tickTook, Layout: layTook, After: afterTook, Submit: submitTook,
				Drawable: ft.Target, Collect: ft.Collect, GPUWait: ft.Wait, Encode: ft.Encode,
				Router: ft.Router, Present: ft.Present, GPU: ft.GPU,
				Where: view.PointerPlace(), Screen: screen,
				Display: fmt.Sprintf("%s %d×%d", display.Current(), e.Size.X, e.Size.Y),
			})
			typepace.FrameEnd(end)
			if !launchLog.written {
				launchLog.frame(now, end, fontsNow)
			}
			if atOnce := !a.State.Settings.Perf.ScrollOnTick; atOnce != scrollAtOnce {
				scrollAtOnce = atOnce
				scrollpace.SetAtOnce(atOnce)
			}
			if leaveNow {
				leaveNow = false
				quit()
			}
			if beginQuit {
				if win != nil {
					win.Close()
				}
				restart := restarting.Load()
				atQuit := windowOnQuit(closeguard.HidesApp)
				switch atQuit {
				case quitHides:
					closeguard.HideApp()
				case quitCloses:
					quitClosing.Store(true)
					w.Perform(system.ActionClose)
				}
				quitting = beginQuitting(a, view, restart, func(err error) {
					quitErr = err
					close(quitEnded)
					quitDone.Store(true)
					if atQuit == quitCloses {
						leaving.bound(err, release)
						return
					}
					if endsWithoutClose(restart, closeguard.ClosesLate) {
						leaving.end(err)
						return
					}
					leaving.bound(err, release)
					w.Perform(system.ActionClose)
					leaving.wakeClose()
				})
				leaving.quitBound(quitting.Ended, func() {
					held := a.KeepHeldQuit(quitting)
					log.Printf("the quit's work didn't end within %v (held by %s); bento ends without it", app.QuitBound, held)
				}, release)
				if wake != nil {
					wake.Stop()
				}
			}
			if firstFrame != nil {
				firstFrame.End()
				startup.End()
				view.SetStartupTrace(rec)
				if printStartup {
					fmt.Print(rec.Snapshot().Text())
				}
				launchLog.FirstFrame = launchLog.ms(end)
				launchLog.Screen = view.Screen()
				endLaunchProfile()
				a.Analytics.Took(end.Sub(launchLog.start), func(t *reportpb.Timings) *reportpb.Spread { return t.AppStart })
				a.Analytics.FirstFrame()
				launchLog.Queued = a.QueuedAgents()
				a.FirstFrameDrawn()
				w.Invalidate()
			}
			if at, ok := a.AgentsStarted(); ok && !launchLog.agentsIn {
				launchLog.Agents, launchLog.agentsIn = launchLog.ms(at), true
				a.Analytics.Took(at.Sub(launchLog.start), func(t *reportpb.Timings) *reportpb.Spread { return t.AppReady })
				launchLog.Steps = launchSteps(rec.Snapshot(), launchLog)
			}
			if !launchLog.written {
				if at, drew, ok := a.ShownShell(); ok {
					launchLog.Shell = launchLog.ms(at)
					if drew && launchLog.Prompt == 0 {
						launchLog.Prompt = launchLog.ms(end)
					}
				}
				if t, ok := typepace.First(); ok {
					launchLog.typed(t)
				}
				if launchLog.done(end) {
					launchLog.written = true
					crash.Go("writing the launch log", (*launchLog).save)
				}
			}
		}
	}
}

func load(ctx context.Context, rec *telemetry.Recorder, w *gioapp.Window, hooks *agent.Receiver, sink *ui.Sink, statePath string, st store.Store, state *core.State, clicks chan<- string, fonts chan<- *theme.Theme, windowMayOpen func()) (*app.App, *ui.UI, error) {
	world := realWorld(statePath, w, clicks)
	remEnvsCfg, ssh := remEnvsWorld()
	world.RemEnvs = remEnvsCfg
	world.Forwards = app.ForwardsConfig{Mac: macports.Mac{}}
	a := app.NewFrom(st, state, hooks, world)
	a.FullCommandLog = fullCommandLog(sourceDir)
	ssh.Asker = a
	a.WindowMayOpen = windowMayOpen
	a.Agents = agentrun.New(func() agentrun.Config {
		return agentrun.Config{Start: a.StartTerminal, OnOutput: a.OnOutput, ExtraEnv: a.ExtraEnv}
	})
	set := a.State.Settings
	size := unit.Sp(max(set.TerminalFontSize, set.DiffFontSize))
	crash.Go("loading the system fonts", func() {
		full, err := theme.New(theme.WithSystemFonts(), theme.WithEmoji(size))
		if err != nil {
			log.Printf("system fonts: %v", err)
			return
		}
		if full.EmojiErr != nil {
			log.Printf("emoji font: %v", full.EmojiErr)
		}
		fonts <- full
		w.Invalidate()
	})
	th, err := timed(ctx, rec, phaseFonts, func() (*theme.Theme, error) { return theme.New() })
	if err != nil {
		return nil, nil, err
	}
	a.OnOutput = func() {
		w.Invalidate()
		typepace.Output()
	}
	a.SetupConcierge()
	a.StartDeferred(ctx, time.Now())
	a.CheckRemEnvUpdates()
	a.GitHubAuth()
	view, err := timed(ctx, rec, phaseView, func() (*ui.UI, error) {
		view := appview.New(th, a, sink)
		view.SetNotifyState(func() (ui.NotifyState, string) { return notifyState(a.Toaster) })
		view.SetPicker(desktop.picker())
		view.SetFinderInvalidate(w.Invalidate)
		gioapp.FileDrag = func(e gioapp.FileDragEvent) gioapp.FileDragAnswer {
			return gioapp.FileDragAnswer(view.FinderDrag(int(e.Kind), e.Paths, e.Modifiers))
		}
		return view, nil
	})
	if err != nil {
		return nil, nil, err
	}
	_, counts := rec.Start(ctx, "Analytics", "")
	startAnalytics(ctx, statePath, a, view)
	counts.End()
	_, tally := rec.Start(ctx, "Key tally", "")
	startKeyTally(statePath, a, view)
	tally.End()
	return a, view, nil
}

func timed[T any](ctx context.Context, rec *telemetry.Recorder, name string, f func() (T, error)) (T, error) {
	_, span := rec.Start(ctx, name, "")
	defer span.End()
	v, err := f()
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, err.Error())
	}
	return v, err
}

func scrollProbe(src perf.Sources) func() scrollpace.Counters {
	pid := os.Getpid()
	mem, _ := src.(perf.MemSource)
	return func() scrollpace.Counters {
		p, err := src.Process(pid)
		if err != nil {
			return scrollpace.Counters{}
		}
		mac, err := src.MachineCPU()
		if err != nil {
			return scrollpace.Counters{}
		}
		c := scrollpace.Counters{BentoCPU: p.CPU, MachineCPU: mac, Known: true}
		if mem != nil {
			if m, err := mem.Memory(); err == nil {
				c.Faults = m.Faults
			}
		}
		return c
	}
}

func version() string {
	var settings []debug.BuildSetting
	if info, ok := debug.ReadBuildInfo(); ok {
		settings = info.Settings
	}
	return versionLabel(appVersion, appCommit, settings)
}

func shortCommit() string {
	rev := appCommit
	if info, ok := debug.ReadBuildInfo(); ok {
		for _, s := range info.Settings {
			if s.Key == "vcs.revision" && s.Value != "" {
				rev = s.Value
			}
		}
	}
	return rev[:min(len(rev), 7)]
}

func versionLabel(release, commit string, settings []debug.BuildSetting) string {
	rev, modified := "", false
	for _, s := range settings {
		switch s.Key {
		case "vcs.revision":
			rev = s.Value
		case "vcs.modified":
			modified = s.Value == "true"
		}
	}
	if rev == "" {
		rev = commit
	}
	if len(rev) > 7 {
		rev = rev[:7]
	}
	build := "dev build"
	switch {
	case rev != "" && modified:
		build = "build " + rev + " (modified)"
	case rev != "":
		build = "build " + rev
	}
	if release != "" {
		return release + " (" + build + ")"
	}
	return build
}

func typedAgent(args []string) int {
	c, ok := agent.ParseTypedCommand(args)
	if !ok {
		fmt.Fprintln(os.Stderr, "usage: bento "+agent.TypedUsage)
		return 2
	}
	dir, _ := os.Getwd()
	err := agent.RunTyped(c.Name, c.Args, agent.TypedRun{Files: macFiles, Environ: os.Environ(), Dir: dir, As: c.As})
	fmt.Fprintln(os.Stderr, agent.TypedFailedLine(c.Name, err))
	return 127
}

func notifyState(t notify.Toaster) (state ui.NotifyState, why string) {
	native, ok := t.(*notify.NativeToaster)
	if !ok {
		if runtime.GOOS == "darwin" {
			return ui.NotifyNoBundle, ""
		}
		return ui.NotifyFallback, ""
	}
	switch native.Permission() {
	case notify.PermissionGranted, notify.PermissionNotNeeded:
		return ui.NotifyAllowed, ""
	case notify.PermissionDenied:
		return ui.NotifyDenied, ""
	case notify.PermissionNotAsked, notify.PermissionPending:
		return ui.NotifyPending, ""
	case notify.PermissionRefused:
		return ui.NotifyRefused, native.PermissionWhy()
	}
	return ui.NotifyFallback, ""
}

func openClicked(now time.Time, a *app.App, view *ui.UI, clicks <-chan string) {
	for {
		select {
		case id := <-clicks:
			view.OpenNotification(a.ToastClicked(now, id))
		default:
			return
		}
	}
}

func openHandedFolders(now time.Time, a *app.App, win *live.Window, opens <-chan *openHanded) {
	for {
		select {
		case o := <-opens:
			if !o.take() {
				continue
			}
			win.GiveWay(now)
			a.OpenFolder(now, o.folder, win.User.Modal() != "", func(ans app.OpenAnswer) { o.answer <- ans })
		default:
			return
		}
	}
}

var termMode atomic.Uint32

func newEmulator(cols, rows int) (term.Emulator, error) {
	emu, err := term.NewEmulator(cols, rows)
	if err != nil {
		return nil, err
	}
	emu.SetColours(terminalColours(theme.Mode(termMode.Load())))
	return emu, nil
}

func terminalColours(m theme.Mode) term.Colours {
	sc := theme.TerminalOf(m)
	return term.Colours{FG: sc.FG, BG: sc.BG, ANSI: sc.ANSI, Dark: sc.Dark}
}

func zoomedTitleBar(z int) unit.Dp {
	return unit.Dp(float32(theme.TitleBarHeight) * float32(z) / 100)
}

const shownFrames = 12

func shownLately() []time.Duration {
	ago := gioapp.ShownLately(shownFrames)
	out := make([]time.Duration, 0, len(ago))
	for _, s := range ago {
		if s < 0 {
			out = append(out, perf.ShownNever)
			continue
		}
		out = append(out, time.Duration(s*float64(time.Second)))
	}
	return out
}
