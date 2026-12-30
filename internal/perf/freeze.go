package perf

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync/atomic"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/files"
	"github.com/ThreeDotsLabs/bento/internal/osdirs"
)

const (
	FreezeAfter   = 250 * time.Millisecond
	watchdogEvery = 50 * time.Millisecond
	firstStacks   = FreezeAfter
	secondStacks  = 2 * time.Second
	duringEvery   = 100 * time.Millisecond
	MainHangAfter = time.Second
	pingEvery     = 500 * time.Millisecond
)

type MainThread interface {
	Ping(seq uint64)
	Answered() uint64
}

type Freeze struct {
	Start        time.Time     `json:"start"`
	Length       time.Duration `json:"length"`
	Verdict      string        `json:"verdict"`
	Where        string        `json:"where"`
	Detail       string        `json:"detail,omitempty"`
	BentoCPU     float64       `json:"bentoCPU"`
	MachineCPU   float64       `json:"machineCPU"`
	Pressure     string        `json:"pressure,omitempty"`
	WatchdogLate time.Duration `json:"watchdogLate"`
	Faults       uint64        `json:"faults,omitempty"`
	PageIns      uint64        `json:"pageIns,omitempty"`
	Decompressed uint64        `json:"decompressed,omitempty"`
	GCCycles     uint64        `json:"gcCycles,omitempty"`
	GCCPU        time.Duration `json:"gcCPU,omitempty"`
	Moved        bool          `json:"moved"`
	Stacks       string        `json:"stacks,omitempty"`
	Stacks2      string        `json:"stacks2,omitempty"`
	File         string        `json:"-"`
	BeforeQuit   bool          `json:"beforeQuit,omitempty"`
	Screen       string        `json:"screen,omitempty"`
	Before       []string      `json:"before,omitempty"`
	Shown        []float64     `json:"shown,omitempty"`
}

type Pressure interface {
	MemoryPressure() string
}

type Watchdog struct {
	fsys     files.FS
	froze    func(Freeze)
	meters   *Meters
	store    *Store
	src      Sources
	dir      string
	pid      int
	now      func() time.Time
	stacks   func() string
	pressure func() string
	gc       func() GCStat
	every    time.Duration
	trace    func(io.Writer) error
	shown    func() []time.Duration
	cur      *freezing
	main     MainThread
	pingSeq  uint64
	pingAt   time.Time
	recent   []reading
	ration   dumpRation
}

const (
	dumpGapMin = 10 * time.Second
	dumpGapMax = 2 * time.Minute
	dumpQuiet  = 2 * time.Minute
)

type dumpRation struct {
	seen, last time.Time
	gap        time.Duration
}

func (r *dumpRation) take(now time.Time) bool {
	if r.seen.IsZero() || now.Sub(r.seen) >= dumpQuiet {
		r.gap = 0
	}
	r.seen = now
	if !r.last.IsZero() && now.Sub(r.last) < r.gap {
		return false
	}
	r.last = now
	r.gap = min(max(2*r.gap, dumpGapMin), dumpGapMax)
	return true
}

type reading struct {
	at                      time.Time
	cpu                     time.Duration
	mem                     MemStat
	gc                      GCStat
	mach                    time.Duration
	hasCPU, hasMem, hasMach bool
}

const keepReadings = 8

type WatchdogConfig struct {
	Files    files.FS
	Meters   *Meters
	Store    *Store
	Sources  Sources
	Pid      int
	Dir      string
	Main     MainThread
	Now      func() time.Time
	Stacks   func() string
	Pressure func() string
	GC       func() GCStat
	Every    time.Duration
	Froze    func(Freeze)
	Trace    func(io.Writer) error
	Shown    func() []time.Duration
}

const ShownNever time.Duration = -1

func NewWatchdog(cfg WatchdogConfig) *Watchdog {
	if cfg.Now == nil {
		cfg.Now = time.Now
	}
	if cfg.Stacks == nil {
		cfg.Stacks = goroutineStacks
	}
	if cfg.Pressure == nil {
		cfg.Pressure = MemoryPressure
	}
	if cfg.Every <= 0 {
		cfg.Every = watchdogEvery
	}
	if cfg.Pid == 0 {
		cfg.Pid = os.Getpid()
	}
	if cfg.Dir == "" {
		cfg.Dir = DefaultFreezeDir(cfg.Files)
	}
	return &Watchdog{
		fsys:   cfg.Files,
		meters: cfg.Meters, store: cfg.Store, src: cfg.Sources, dir: cfg.Dir, pid: cfg.Pid, main: cfg.Main,
		now: cfg.Now, stacks: cfg.Stacks, pressure: cfg.Pressure, gc: cfg.GC, every: cfg.Every,
		froze: cfg.Froze, trace: cfg.Trace, shown: cfg.Shown,
	}
}

func (w *Watchdog) Run(ctx context.Context) {
	t := time.NewTicker(w.every)
	defer t.Stop()
	last := w.now()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
		now := w.now()
		late := max(now.Sub(last)-w.every, 0)
		w.Check(now, late)
		last = w.now()
	}
}

func (w *Watchdog) Check(now time.Time, late time.Duration) {
	age, drawing := w.meters.FrameAge(now)
	frozen, hung := drawing && age >= FreezeAfter, false
	if !frozen {
		if silent := w.mainSilent(now, late); silent >= MainHangAfter {
			age, frozen, hung = silent, true, true
		}
	}
	if !frozen {
		w.finish(now)
		w.remember(now)
		return
	}
	if w.cur == nil {
		w.cur = &freezing{start: now.Add(-age), main: hung}
		base, ok := w.baseline(w.cur.start)
		if !ok {
			base = w.read(now)
		}
		w.cur.base = base
		w.cur.cpuAt = now
		w.cur.machineCPU, _ = w.machineCPU()
		w.cur.machineAt = now
		w.cur.screen, w.cur.before = w.lookBack(w.cur.start)
	}
	f := w.cur
	f.late = max(f.late, late)
	if now.Sub(f.cpuAt) >= duringEvery {
		w.sampleDuring(now)
	}
	if !f.looked && age >= firstStacks {
		f.looked = true
		if !w.tracedFullMac(now) && w.ration.take(now) {
			f.stacks = w.stacks()
		}
		f.pressure = w.pressure()
	}
	if !f.saved && age >= secondStacks {
		f.saved = true
		switch {
		case w.tracedFullMac(now):
		case f.stacks != "":
			f.stacks2 = w.stacks()
		default:
			f.stacks = w.stacks()
		}
		fz := f.freeze(now, false)
		fz.Shown = w.shownMs()
		w.write(fz)
		w.writeTrace(fz)
	}
}

func (w *Watchdog) tracedFullMac(now time.Time) bool {
	base := w.cur.base
	if w.trace == nil || !base.hasMach || !base.hasCPU {
		return false
	}
	r := w.read(now)
	elapsed := now.Sub(base.at)
	if !r.hasMach || !r.hasCPU || elapsed <= 0 {
		return false
	}
	others := percent(r.mach-base.mach, elapsed) - percent(r.cpu-base.cpu, elapsed)
	return others >= 85*float64(runtime.NumCPU())
}

func (w *Watchdog) mainSilent(now time.Time, late time.Duration) time.Duration {
	if w.main == nil {
		return 0
	}
	if w.pingSeq != 0 && w.main.Answered() != w.pingSeq {
		if late >= pingEvery {
			w.pingAt = now
		}
		return now.Sub(w.pingAt)
	}
	if w.pingSeq == 0 || now.Sub(w.pingAt) >= pingEvery {
		w.pingSeq++
		w.pingAt = now
		w.main.Ping(w.pingSeq)
	}
	return 0
}

func (w *Watchdog) read(now time.Time) reading {
	r := reading{at: now}
	if w.gc != nil {
		r.gc = w.gc()
	}
	if w.src == nil {
		return r
	}
	if st, err := w.src.Process(w.pid); err == nil {
		r.cpu, r.hasCPU = st.CPU, true
	}
	if m, ok := w.src.(MemSource); ok {
		if mem, err := m.Memory(); err == nil {
			r.mem, r.hasMem = mem, true
		}
	}
	if w.trace != nil {
		if mach, err := w.src.MachineCPU(); err == nil {
			r.mach, r.hasMach = mach, true
		}
	}
	return r
}

func (w *Watchdog) remember(now time.Time) {
	if w.src == nil && w.gc == nil {
		return
	}
	if len(w.recent) == keepReadings {
		w.recent = append(w.recent[:0], w.recent[1:]...)
	}
	w.recent = append(w.recent, w.read(now))
}

func (w *Watchdog) baseline(start time.Time) (reading, bool) {
	if len(w.recent) == 0 {
		return reading{}, false
	}
	base := w.recent[0]
	for _, r := range w.recent[1:] {
		if r.at.After(start) {
			break
		}
		base = r
	}
	return base, true
}

func (w *Watchdog) lookBack(start time.Time) (string, []string) {
	screen, changes := w.meters.Screen(start)
	type mark struct {
		at   time.Time
		text string
	}
	var marks []mark
	for _, c := range changes {
		marks = append(marks, mark{c.At, "screen: " + c.Screen})
	}
	if w.store != nil {
		for _, e := range w.store.EventsBetween(start.Add(-screenKeep), start) {
			text := e.Name
			if e.Detail != "" {
				text += " (" + e.Detail + ")"
			}
			marks = append(marks, mark{e.At, text})
		}
	}
	sort.SliceStable(marks, func(i, j int) bool { return marks[i].at.Before(marks[j].at) })
	var before []string
	for _, m := range marks {
		before = append(before, fmt.Sprintf("-%.1fs %s", start.Sub(m.at).Seconds(), m.text))
	}
	return screen, before
}

type freezing struct {
	start                         time.Time
	main                          bool
	screen                        string
	before                        []string
	stacks                        string
	stacks2                       string
	pressure                      string
	looked, saved                 bool
	late                          time.Duration
	base                          reading
	measured                      bool
	cpuAt                         time.Time
	machineCPU                    time.Duration
	machineAt                     time.Time
	bento, mach                   float64
	machRead                      bool
	faults, pageIns, decompressed uint64
	gc                            GCStat
}

func (w *Watchdog) sampleDuring(now time.Time) {
	w.measureBento(now)
	w.measureMac(now)
}

func (w *Watchdog) measureMac(now time.Time) {
	f := w.cur
	if mach, err := w.machineCPU(); err == nil && f.machineCPU > 0 {
		if elapsed := now.Sub(f.machineAt); elapsed > 0 {
			f.mach, f.machRead = percent(mach-f.machineCPU, elapsed), true
		}
	}
}

func (w *Watchdog) measureBento(now time.Time) {
	f := w.cur
	r := w.read(now)
	f.measured = false
	if elapsed := now.Sub(f.base.at); elapsed > 0 && r.hasCPU && f.base.hasCPU {
		f.bento = percent(r.cpu-f.base.cpu, elapsed)
		f.measured = true
	}
	if r.hasMem && f.base.hasMem {
		f.faults = uint64(r.mem.Faults - f.base.mem.Faults)
		f.pageIns = uint64(r.mem.PageIns - f.base.mem.PageIns)
		f.decompressed = uint64(r.mem.Decompressed - f.base.mem.Decompressed)
	}
	f.gc = GCStat{Cycles: r.gc.Cycles - f.base.gc.Cycles, CPU: r.gc.CPU - f.base.gc.CPU}
	f.cpuAt = now
}

func (w *Watchdog) machineCPU() (time.Duration, error) {
	if w.src == nil {
		return 0, nil
	}
	return w.src.MachineCPU()
}

func (w *Watchdog) finish(now time.Time) {
	f := w.cur
	if f == nil {
		return
	}
	if now.After(f.cpuAt) {
		w.measureBento(now)
		if !f.machRead {
			w.measureMac(now)
		}
	}
	w.cur = nil
	fz := f.freeze(now, true)
	if fz.Length < FreezeAfter || heldBackUnseen(fz) {
		return
	}
	fz.Shown = w.shownMs()
	w.store.addFreeze(fz)
	w.write(fz)
	w.writeTrace(fz)
	if w.froze != nil {
		w.froze(fz)
	}
}

func (w *Watchdog) shownMs() []float64 {
	if w.shown == nil {
		return nil
	}
	ago := w.shown()
	out := make([]float64, 0, len(ago))
	for _, d := range ago {
		if d == ShownNever {
			out = append(out, -1)
			continue
		}
		out = append(out, math.Round(float64(d)/float64(time.Millisecond)*10)/10)
	}
	return out
}

func (fz Freeze) Unseen() bool { return strings.Contains(fz.Screen, ScreenUnfocused) }

func heldBackUnseen(fz Freeze) bool {
	return fz.Verdict == VerdictDrawable && fz.Length < secondStacks && fz.Unseen()
}

func (f *freezing) freeze(now time.Time, ended bool) Freeze {
	fz := Freeze{
		Start:        f.start,
		Length:       now.Sub(f.start),
		BentoCPU:     f.bento,
		MachineCPU:   f.mach,
		Pressure:     f.pressure,
		WatchdogLate: f.late,
		Faults:       f.faults,
		PageIns:      f.pageIns,
		Decompressed: f.decompressed,
		GCCycles:     f.gc.Cycles,
		GCCPU:        f.gc.CPU,
		Stacks:       f.stacks,
		BeforeQuit:   !ended,
		Screen:       f.screen,
		Before:       f.before,
	}
	if f.stacks2 != "" && f.stacks2 != f.stacks {
		fz.Stacks2 = f.stacks2
	}
	v := Verdict(Evidence{
		Stacks:       f.stacks,
		Stacks2:      f.stacks2,
		BentoCPU:     f.bento,
		CPUMeasured:  f.measured,
		MachineCPU:   f.mach,
		Pressure:     f.pressure,
		WatchdogLate: f.late,
		PageIns:      f.pageIns,
		Decompressed: f.decompressed,
		GC:           f.gc,
		MainThread:   f.main,
	})
	fz.Verdict, fz.Where, fz.Detail, fz.Moved = v.Verdict, v.Where, v.Detail, v.Moved
	return fz
}

const maxFreezeFiles = 50

func (w *Watchdog) write(fz Freeze) {
	if w.dir == "" {
		return
	}
	if err := w.fsys.MkdirAll(w.dir, 0o755); err != nil {
		return
	}
	path := filepath.Join(w.dir, reportName(fz))
	b, err := json.Marshal(fz)
	if err != nil {
		return
	}
	if err := w.fsys.WriteFile(path, b, 0o644); err != nil {
		return
	}
	trimFreezeFiles(w.fsys, w.dir)
}

const unseenSuffix = "-unseen.json"

func reportName(fz Freeze) string {
	name := fmt.Sprintf("freeze-%s.json", fz.Start.Format("2006-01-02-150405.000"))
	if strings.Contains(fz.Screen, ScreenUnfocused) {
		name = strings.TrimSuffix(name, ".json") + unseenSuffix
	}
	return name
}

const MaxTraceFiles = 8

func (w *Watchdog) writeTrace(fz Freeze) {
	if w.trace == nil || w.dir == "" {
		return
	}
	dir := filepath.Join(w.dir, "traces")
	if err := w.fsys.MkdirAll(dir, 0o755); err != nil {
		return
	}
	path := filepath.Join(dir, strings.TrimSuffix(reportName(fz), ".json")+".trace")
	f, err := w.fsys.Create(path)
	if err != nil {
		return
	}
	err = w.trace(f)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		_ = w.fsys.Remove(path)
		return
	}
	trimTraceFiles(w.fsys, dir)
}

func trimTraceFiles(fsys files.FS, dir string) {
	entries, err := fsys.ReadDir(dir)
	if err != nil {
		return
	}
	var names []string
	for _, e := range entries {
		if !e.IsDir() && strings.HasSuffix(e.Name(), ".trace") {
			names = append(names, e.Name())
		}
	}
	trimOldest(fsys, dir, names, MaxTraceFiles, strings.TrimSuffix(unseenSuffix, ".json")+".trace")
}

func trimFreezeFiles(fsys files.FS, dir string) {
	entries, err := fsys.ReadDir(dir)
	if err != nil {
		return
	}
	names := make([]string, 0, len(entries))
	for _, e := range entries {
		if !e.IsDir() && strings.HasPrefix(e.Name(), "freeze-") {
			names = append(names, e.Name())
		}
	}
	trimOldest(fsys, dir, names, maxFreezeFiles, unseenSuffix)
}

func trimOldest(fsys files.FS, dir string, names []string, keep int, unseen string) {
	if len(names) <= keep {
		return
	}
	sort.Strings(names)
	over := len(names) - keep
	drop := func(wantUnseen bool) {
		for _, n := range names {
			if over == 0 {
				return
			}
			if strings.HasSuffix(n, unseen) == wantUnseen {
				if fsys.Remove(filepath.Join(dir, n)) == nil {
					over--
				}
			}
		}
	}
	drop(true)
	drop(false)
}

func LoadFreezes(fsys files.FS, dir string) []Freeze {
	return ReadFreezes(fsys, dir, FreezeNames(fsys, dir))
}

func FreezeNames(fsys files.FS, dir string) []string {
	entries, err := fsys.ReadDir(dir)
	if err != nil {
		return nil
	}
	names := make([]string, 0, len(entries))
	for _, e := range entries {
		if !e.IsDir() && strings.HasPrefix(e.Name(), "freeze-") {
			names = append(names, e.Name())
		}
	}
	sort.Sort(sort.Reverse(sort.StringSlice(names)))
	return names
}

func ReadFreezes(fsys files.FS, dir string, names []string) []Freeze {
	out := make([]Freeze, 0, len(names))
	for _, n := range names {
		b, err := fsys.ReadFile(filepath.Join(dir, n))
		if err != nil {
			continue
		}
		var fz Freeze
		if err := json.Unmarshal(b, &fz); err != nil {
			continue
		}
		fz.File = filepath.Join(dir, n)
		out = append(out, fz)
	}
	return out
}

func ReadFreezeHeads(fsys files.FS, dir string, names []string) []Freeze {
	out := make([]Freeze, 0, len(names))
	for _, n := range names {
		for _, fz := range ReadFreezes(fsys, dir, []string{n}) {
			out = append(out, fz.light())
		}
	}
	return out
}

var dumpSize atomic.Int64

const maxDump = 64 << 20

func goroutineStacks() string {
	size := max(int(dumpSize.Load())*5/4, 1<<20)
	for {
		buf := make([]byte, size)
		n := runtime.Stack(buf, true)
		if n < len(buf) || size >= maxDump {
			dumpSize.Store(int64(n))
			return string(buf[:n])
		}
		size *= 2
	}
}

const stackHeadLines = 8

func StackHead(stacks string) string {
	end := 0
	for range stackHeadLines {
		i := strings.IndexByte(stacks[end:], '\n')
		if i < 0 {
			return strings.Clone(stacks)
		}
		end += i + 1
	}
	return strings.Clone(stacks[:end-1])
}

func (f Freeze) light() Freeze {
	f.Stacks, f.Stacks2 = StackHead(f.Stacks), ""
	return f
}

func DefaultFreezeDir(fsys files.FS) string {
	home, err := fsys.UserHomeDir()
	if err != nil {
		return ""
	}
	return osdirs.Log(home, "freezes")
}
