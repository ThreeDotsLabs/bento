package main

import (
	"cmp"
	"context"
	"flag"
	"fmt"
	"image"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"runtime/pprof"
	"strconv"
	"strings"
	"sync/atomic"
	"syscall"
	"time"

	gioapp "gioui.org/app"
	"gioui.org/io/system"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"

	"github.com/ThreeDotsLabs/bento/internal/adapters/agentrun"
	"github.com/ThreeDotsLabs/bento/internal/agent"
	"github.com/ThreeDotsLabs/bento/internal/app"
	"github.com/ThreeDotsLabs/bento/internal/appearance"
	"github.com/ThreeDotsLabs/bento/internal/appicon"
	"github.com/ThreeDotsLabs/bento/internal/appmenu"
	"github.com/ThreeDotsLabs/bento/internal/appview"
	"github.com/ThreeDotsLabs/bento/internal/closeguard"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/crash"
	"github.com/ThreeDotsLabs/bento/internal/ctrltab"
	"github.com/ThreeDotsLabs/bento/internal/cursorkeep"
	"github.com/ThreeDotsLabs/bento/internal/demo/live"
	"github.com/ThreeDotsLabs/bento/internal/display"
	"github.com/ThreeDotsLabs/bento/internal/notify"
	"github.com/ThreeDotsLabs/bento/internal/perf"
	"github.com/ThreeDotsLabs/bento/internal/pinch"
	"github.com/ThreeDotsLabs/bento/internal/scrollpace"
	"github.com/ThreeDotsLabs/bento/internal/store"
	"github.com/ThreeDotsLabs/bento/internal/telemetry"
	"github.com/ThreeDotsLabs/bento/internal/term"
	"github.com/ThreeDotsLabs/bento/internal/titlebar"
	"github.com/ThreeDotsLabs/bento/internal/ui"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/winframe"
)

func main() {
	if len(os.Args) > 1 {
		switch os.Args[1] {
		case "codex-controlled":
			if err := agent.RunControlledCodexFromEnv(macFiles, os.Args[2:], macFiles.Environ(), os.Stdin, os.Stdout, os.Stderr); err != nil {
				fmt.Fprintln(os.Stderr, err)
				os.Exit(1)
			}
			return
		case "hook":
			agent.RunHook(os.Stdin, os.Getenv)
			return
		case "channel":
			if err := agent.RunChannel(os.Stdin, os.Stdout, macFiles.Getenv("BENTO_CHANNEL_URL")); err != nil {
				log.Fatal(err)
			}
			return
		case "config":
			os.Exit(configCommand(os.Args[2:], os.Stdout, os.Stderr))
		case "install-hooks", "uninstall-hooks":
			if err := manageHooks(os.Args[1] == "install-hooks", os.Args[2:]); err != nil {
				log.Fatal(err)
			}
			return
		case "demo-play":
			p, err := parseDemoPlay(os.Args[2:], os.Stderr)
			if err != nil {
				os.Exit(2)
			}
			play = p
			os.Args = os.Args[:1]
		case "sandbox-attach":
			os.Exit(sandboxAttach(os.Args[2:]))
		case "verify-run":
			os.Exit(verifyRun(os.Args[2:]))
		case "verify-hold":
			time.Sleep(2 * time.Minute)
			return
		case "measure-step":
			os.Exit(measureStep(os.Args[2:]))
		case "sandbox-image":
			if err := sandboxImage(); err != nil {
				log.Fatal(err)
			}
			return
		}
	}
	statePath := flag.String("state", "", "path of the JSON state file (default: ~/.config/bento/state.json)")
	flag.BoolVar(&printStartup, "print-startup", false, "print the startup timeline to stdout once the window is ready")
	flag.BoolVar(&profiling, "profile", profileByDefault(sourceDir), "record a CPU profile every 10 minutes, each followed by a heap snapshot, into ~/Library/Logs/bento/profiles (default on for a build from source)")
	flag.Parse()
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
	if err := dropInheritedFromAgent(); err != nil {
		log.Fatal(err)
	}
	if path := fatalLog(sourceDir); path != "" {
		if err := recordFatalErrors(path, version()); err != nil {
			fmt.Fprintf(os.Stderr, "bento: the fatal log: %v\n", err)
		}
	}

	go func() {
		if err := perf.Interactive(); err != nil {
			log.Print(err)
		}
		if err := run(*statePath); err != nil {
			log.Fatal(err)
		}
		if restarting.Load() {
			if restartExit != 0 && updatedExecutable == "" {
				os.Exit(restartExit)
			}
			if err := relaunch(); err != nil {
				log.Fatalf("restarting: %v", err)
			}
		}
		pprof.StopCPUProfile()
		os.Exit(0)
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
	return syscall.Exec(exe, append([]string{exe}, os.Args[1:]...), macFiles.Environ())
}

var printStartup bool

var profiling bool

func profileByDefault(sourceDir string) bool {
	return sourceDir != ""
}

const (
	phaseFonts      = "Fonts"
	phaseState      = "State"
	phaseView       = "View"
	phaseFirstFrame = "First frame"
)

type boot struct {
	done  chan struct{}
	app   *app.App
	view  *ui.UI
	err   error
	fonts chan *theme.Theme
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
		sampler.Store().SetFreezes(perf.ReadFreezes(macFiles, freezeDir, reports))
	})
	sampler.Store().SetStartLog(macFiles, perf.DefaultStartLog(macFiles))
	watchdog := perf.NewWatchdog(perf.WatchdogConfig{
		Files:  macFiles,
		Meters: meters, Store: sampler.Store(), Sources: sources, Dir: freezeDir, Main: perf.NewMainThread(), GC: perf.ReadGC,
	})
	recording.End()
	perfCtx, stopPerf := context.WithCancel(context.Background())
	defer stopPerf()
	if perf.Supported {
		crash.Go("sampling performance", func() { sampler.Run(perfCtx) })
		crash.Go("watching for freezes", func() { watchdog.Run(perfCtx) })
	}
	profiler := perf.Profiler{Files: macFiles, Dir: perf.DefaultProfileDir(macFiles), Every: 10 * time.Minute, Keep: 36}
	if profiling {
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
	_, claim := rec.Start(ctx, "Single instance", "")
	running, release, err := app.ClaimInstance(macFiles, statePath, hooks.Addr())
	claim.End()
	if err != nil {
		return err
	}
	if running {
		fmt.Println("bento is already running; brought its window to the front")
		return nil
	}
	defer release()
	hooks.OnActivate = func() {
		w.Perform(system.ActionRaise)
		w.Invalidate()
	}
	clicks := make(chan string, 16)

	var systemDark atomic.Bool
	systemDark.Store(appearance.SystemDark())
	appearance.Watch(func() {
		systemDark.Store(appearance.SystemDark())
		w.Invalidate()
	})
	appearance.WatchAccessibility(w.Invalidate)
	_, statErr := macFiles.Stat(statePath)
	stateExisted := statErr == nil
	st := store.NewBehind(store.NewJSON(macFiles, statePath))
	state, err := timed(ctx, rec, phaseState, st.Load)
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
	}
	opts := []gioapp.Option{gioapp.Title("bento"), gioapp.Size(unit.Dp(winSize.X), unit.Dp(winSize.Y)), gioapp.MinSize(unit.Dp(900), unit.Dp(600))}
	if titlebar.Supported {
		opts = append(opts, gioapp.Decorated(false))
	}
	w.Option(opts...)

	sink := &ui.Sink{}
	b := &boot{done: make(chan struct{}), fonts: make(chan *theme.Theme, 1)}
	crash.Go("starting bento", func() {
		defer close(b.done)
		if !crash.Guard("starting bento", func() { b.app, b.view, b.err = load(ctx, rec, w, hooks, sink, statePath, st, state, clicks, b.fonts) }) {
			b.err = fmt.Errorf("bento couldn't start; the details are in %s", crash.Default.Path())
		}
		if b.err == nil && perf.Supported {
			b.app.Perf = sampler
			sampler.SetTerminals(b.app)
			b.view.SetPerf(sampler)
			if profiling {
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
		ticked     = core.AppearanceAuto
		picked     atomic.Pointer[string]
		undoMenu   struct {
			title     string
			shown, on bool
		}
		undoChosen     atomic.Bool
		settingsChosen atomic.Bool
		newSpaceChosen atomic.Bool
		win            *live.Window
		watchAsked     atomic.Bool
		setUpChosen    atomic.Bool
		setUpWhy       = "-"
		fullscreen     bool
		focused        = true
		scrollAtOnce   bool
	)
	var (
		gate     leaveGate
		leaveNow bool
	)
	mayClose := func() bool {
		if gate.mayClose(&restarting) {
			return true
		}
		crash.Go("showing the window", func() {
			w.Perform(system.ActionRaise)
			w.Invalidate()
		})
		return false
	}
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
	for {
		ev := w.Event()
		if v, ok := titlebar.ViewOf(ev); ok {
			nativeView = v
			ctrltab.Install(v)
			pinch.Watch(v, w.Invalidate)
			if play == nil || play.size == (image.Point{}) {
				winframe.Remember(v)
			}
			cursorkeep.Keep(macFiles, w, v)
			scrollpace.Watch(macFiles, v)
			display.Watch(v, w.Invalidate)
			appicon.Set()
			appmenu.AddRestart(restart)
			if updates.source != nil {
				var build func()
				if updates.build != nil {
					build = updateStep(updates.build)
				}
				appmenu.AddRebuild(build, updateStep(updates.source.Start))
			}
			appmenu.AddQuit(quit)
			closeguard.Guard(v, mayClose)
			appmenu.AddAppearance([]appmenu.Appearance{
				{Key: core.AppearanceAuto, Title: "Auto"},
				{Key: core.AppearanceLight, Title: "Light"},
				{Key: core.AppearanceDark, Title: "Dark"},
			}, func(key string) {
				picked.Store(&key)
				w.Invalidate()
			})
			appmenu.TickAppearance(ticked)
			appmenu.AddSettings(func() {
				settingsChosen.Store(true)
				w.Invalidate()
			})
			appmenu.AddNewSpace(func() {
				newSpaceChosen.Store(true)
				w.Invalidate()
			})
			appmenu.AddUndo(func() {
				undoChosen.Store(true)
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
			titlebar.Unify(nativeView, theme.Surface, mode == theme.Dark, theme.TitleBarHeight)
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
			if a != nil {
				if view != nil {
					for _, line := range writeUnsaved(a, view.LeaveSaves()) {
						log.Printf("not saved on quit: %s", line)
					}
				}
				if win != nil {
					win.Close()
				}
				a.Close()
				if err := a.FlushAndWait(); err != nil {
					return err
				}
			}
			return e.Err
		case gioapp.ConfigEvent:
			titlebar.Unify(nativeView, theme.Surface, mode == theme.Dark, theme.TitleBarHeight)
			fullscreen = e.Config.Mode == gioapp.Fullscreen
			if a != nil {
				a.SetWindowFocused(time.Now(), e.Config.Focused)
			}
			focused = e.Config.Focused
			if view != nil {
				view.SetWindowFocused(focused)
			}
			w.Invalidate()
		case gioapp.FrameEvent:
			if window != nil {
				window.End()
				window = nil
				launchLog.Window = launchLog.ms(time.Now())
			}
			var firstFrame trace.Span
			if !ready {
				select {
				case <-b.done:
					if b.err != nil {
						return b.err
					}
					ready, a, view = true, b.app, b.view
					win = live.New(view, live.UserApp{State: a.State, Dispatch: a.Dispatch}, demoPlayer())
					win.Icon = appIconOp()
					view.SetIcon(win.Icon)
					win.First = live.FirstLaunch(stateExisted, a.State)
					view.SetWatchDemo(func() { watchAsked.Store(true) })
					if updates.source != nil {
						view.SetUpdates(updates.source)
						restartUpdated := func() {
							updatedExecutable = filepath.Join(updates.bundle, "Contents", "MacOS", "bento")
							restart()
						}
						view.SetUpdateRestart(restartUpdated)
						a.Updates, a.RestartUpdated = updates.source, restartUpdated
					}
					a.RestartBento = restart
					view.SetWindowFocused(focused)
					a.Unsaved = view.UnsavedIn
					view.SetCrashInfo(ui.CrashInfo{
						Version: version() + " · " + systemVersion(),
						ShowLog: func() { showInFinder(crash.Default.Path()) },
						Restart: restartNow,
					})
					if !focused {
						a.SetWindowFocused(time.Now(), false)
					}
					_, firstFrame = rec.Start(ctx, phaseFirstFrame, "")
					if play != nil {
						if play.first {
							win.First = true
							firstUntil = time.Now().Add(firstFor)
							time.AfterFunc(firstFor, w.Invalidate)
						} else {
							win.First = false
							watchAsked.Store(true)
						}
					}
				default:
					gtx := gioapp.NewContext(&ops, e)
					paint.Fill(gtx.Ops, theme.Bg)
					gtx.Execute(op.InvalidateCmd{})
					e.Frame(gtx.Ops)
					if tracer != nil {
						tracer.frame(frameInfo{at: time.Now(), size: e.Size, scale: e.Metric.PxPerDp, booting: true}, gtx.Ops)
					}
					continue
				}
			}
			now := time.Now()
			meters.FrameStart(now)
			scrollpace.FrameStart(now)
			if restartAsked.Swap(false) {
				crash.Guard("restarting to update", view.RestartToUpdate)
			}
			if again, held := gate.take(); held {
				view.AskToLeave(again, func() {
					gate.allow(again, &restarting)
					leaveNow = true
				})
			}
			crash.Guard("opening a notification", func() { openClicked(view, clicks) })
			screen := view.Screen()
			if !focused {
				screen += " · " + perf.ScreenUnfocused
			}
			meters.SetScreen(now, screen)
			crash.Guard("updating agents and worktrees", func() {
				if err := a.Tick(now); err != nil {
					log.Printf("tick: %v", err)
				}
			})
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
				view.OpenSettings()
			}
			if newSpaceChosen.Swap(false) {
				view.OpenNewSpace()
			}
			if setUpChosen.Swap(false) {
				view.SetUpWithConcierge()
			}
			select {
			case full := <-b.fonts:
				view.SetShaper(full.Shaper)
				launchLog.Fonts = launchLog.ms(now)
			default:
			}
			if watchAsked.Swap(false) {
				win.Watch(now)
			}
			layStart := time.Now()
			gtx := drops.draw(win, func() layout.Context { return gioapp.NewContext(&ops, e) })
			layTook := time.Since(layStart)
			if m := theme.Current(); m != mode {
				mode = m
				titlebar.Unify(nativeView, theme.Surface, mode == theme.Dark, theme.TitleBarHeight)
			}
			if tm := view.TerminalMode(); uint32(tm) != termMode.Load() {
				termMode.Store(uint32(tm))
				a.SetTerminalColours(terminalColours(tm))
			}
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
			titlebar.SetDragRegions(view.TitleDragRegions())
			afterStart := time.Now()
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
			submitStart := time.Now()
			e.Frame(gtx.Ops)
			submitTook := time.Since(submitStart)
			if tracer != nil || play != nil {
				tr := win.Trace()
				if tracer != nil {
					n := drops.count()
					tracer.frame(frameInfo{at: now, size: e.Size, scale: e.Metric.PxPerDp, dropped: n != dropsSeen, panics: panics, trace: tr, work: time.Since(now), layout: layTook, after: afterTook, submit: submitTook}, gtx.Ops)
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
			scrollpace.FrameEnd(end)
			if atOnce := !a.State.Settings.Perf.ScrollOnTick; atOnce != scrollAtOnce {
				scrollAtOnce = atOnce
				scrollpace.SetAtOnce(atOnce)
			}
			if leaveNow {
				leaveNow = false
				w.Perform(system.ActionClose)
			}
			if firstFrame != nil {
				firstFrame.End()
				startup.End()
				view.SetStartupTrace(rec)
				if printStartup {
					fmt.Print(rec.Snapshot().Text())
				}
				launchLog.FirstFrame = launchLog.ms(end)
				launchLog.Queued = a.QueuedAgents()
				a.FirstFrameDrawn()
				w.Invalidate()
			}
			if at, ok := a.AgentsStarted(); ok && !launchLog.written {
				launchLog.Agents, launchLog.written = launchLog.ms(at), true
				launchLog.Steps = launchSteps(rec.Snapshot(), launchLog)
				crash.Go("writing the launch log", (*launchLog).save)
			}
		}
	}
}

func load(ctx context.Context, rec *telemetry.Recorder, w *gioapp.Window, hooks *agent.Receiver, sink *ui.Sink, statePath string, st store.Store, state *core.State, clicks chan<- string, fonts chan<- *theme.Theme) (*app.App, *ui.UI, error) {
	a := app.NewFrom(st, state, hooks, realWorld(statePath, w, clicks))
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
	a.OnOutput = w.Invalidate
	a.SetupConcierge()
	a.StartDeferred(ctx, time.Now())
	a.GitHubAuth()
	view, err := timed(ctx, rec, phaseView, func() (*ui.UI, error) {
		view := appview.New(th, a, sink)
		view.SetNotifyState(func() ui.NotifyState { return notifyState(a.Toaster) })
		return view, nil
	})
	if err != nil {
		return nil, nil, err
	}
	return a, view, nil
}

func openTarget(target string) error {
	cmd := exec.Command("xdg-open", target)
	if runtime.GOOS == "darwin" {
		cmd = exec.Command("open", target)
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	crash.Go("opening a file", func() { _ = cmd.Wait() })
	return nil
}

func openInEditor(path string) error {
	cmd := exec.Command("xdg-open", path)
	if runtime.GOOS == "darwin" {
		cmd = exec.Command("open", "-t", path)
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	crash.Go("opening a file", func() { _ = cmd.Wait() })
	return nil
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

func version() string {
	var settings []debug.BuildSetting
	if info, ok := debug.ReadBuildInfo(); ok {
		settings = info.Settings
	}
	return versionLabel(appVersion, appCommit, settings)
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

func manageHooks(install bool, args []string) error {
	if len(args) > 0 && args[0] == "codex" {
		return manageCodexHooks(install)
	}
	if len(args) > 0 && args[0] != "claude" {
		return fmt.Errorf("install-hooks: unknown agent %q (claude or codex)", args[0])
	}
	path, err := agent.UserSettingsPath(macFiles)
	if err != nil {
		return err
	}
	if !install {
		changed, err := agent.UninstallHooks(macFiles, path)
		if err != nil {
			return err
		}
		if changed {
			fmt.Println("removed bento hooks from", path)
		} else {
			fmt.Println("no bento hooks in", path)
		}
		return nil
	}
	binary, err := os.Executable()
	if err != nil {
		return err
	}
	changed, err := agent.InstallHooks(macFiles, path, binary)
	if err != nil {
		return err
	}
	if changed {
		fmt.Println("installed bento hooks in", path)
	} else {
		fmt.Println("bento hooks already installed in", path)
	}
	return nil
}

func manageCodexHooks(install bool) error {
	home := agent.CodexHome(macFiles)
	if home == "" {
		return fmt.Errorf("no home directory for ~/.codex")
	}
	if !install {
		changed, err := agent.UninstallCodexHooks(macFiles, home)
		if err != nil {
			return err
		}
		if changed {
			fmt.Println("removed bento hooks from", agent.CodexHooksPath(home))
		} else {
			fmt.Println("no bento hooks in", agent.CodexHooksPath(home))
		}
		return nil
	}
	binary, err := os.Executable()
	if err != nil {
		return err
	}
	changed, err := agent.InstallCodexHooks(macFiles, home, binary)
	if err != nil {
		return err
	}
	if changed {
		fmt.Println("installed bento hooks in", agent.CodexHooksPath(home), "and trusted them in", agent.CodexConfigPath(home))
	} else {
		fmt.Println("bento hooks already installed in", agent.CodexHooksPath(home))
	}
	return nil
}

func openURL(url string) error {
	if !strings.HasPrefix(url, "https://") && !strings.HasPrefix(url, "http://") {
		return fmt.Errorf("not a web address: %q", url)
	}
	return exec.Command("open", url).Start()
}

func openNotificationSettings() error {
	if runtime.GOOS != "darwin" {
		return fmt.Errorf("only macOS has a notifications pane to open")
	}
	return exec.Command("open", "x-apple.systempreferences:com.apple.Notifications-Settings.extension").Start()
}

func notifyState(t notify.Toaster) ui.NotifyState {
	native, ok := t.(*notify.NativeToaster)
	if !ok {
		return ui.NotifyFallback
	}
	switch native.Permission() {
	case notify.PermissionGranted:
		return ui.NotifyAllowed
	case notify.PermissionDenied:
		return ui.NotifyDenied
	case notify.PermissionPending:
		return ui.NotifyPending
	}
	return ui.NotifyFallback
}

func openClicked(view *ui.UI, clicks <-chan string) {
	for {
		select {
		case id := <-clicks:
			view.OpenNotification(id)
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
