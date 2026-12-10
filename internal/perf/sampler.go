package perf

import (
	"context"
	"os"
	"sort"
	"sync"
	"sync/atomic"
	"time"
)

type Sources interface {
	Process(pid int) (ProcStat, error)
	Threads(pid int) ([]ThreadStat, error)
	Tree(pid int) ([]ProcStat, error)
	GPU(pid int) (GPUStat, error)
	MachineCPU() (time.Duration, error)
}

type ProcStat struct {
	Pid       int
	Parent    int
	Name      string
	CPU       time.Duration
	Footprint uint64
	Threads   int
	Unknown   bool
}

type MemStat struct {
	Faults, PageIns, Decompressed uint32
}

type MemSource interface {
	Memory() (MemStat, error)
}

type ThreadStat struct {
	ID   uint64
	Name string
	CPU  time.Duration
}

type GPUStat struct {
	Process        time.Duration
	MachinePercent float64
	Known          bool
}

type GoStats struct {
	Heap, Runtime uint64
	GCCPU         time.Duration
	Goroutines    int
}

type Terminal struct {
	ID                    string
	Space                 string
	Worktree              string
	Program               string
	Pid                   int
	SpaceID, WorktreeID   string
	EmuCPU                time.Duration
	OutBytes              uint64
	ScrollbackLines, Cols int
	Container             *ContainerCounters
}

type ContainerCounters struct {
	Read                time.Time
	CPU                 time.Duration
	Memory, MemoryLimit uint64
	Pids, PidsLimit     uint64
	Periods, Throttled  uint64
	NetRx, NetTx        uint64
	DiskRead, DiskWrite uint64
}

type Terminals interface {
	Terminals() []Terminal
}

type TerminalsFunc func() []Terminal

func (f TerminalsFunc) Terminals() []Terminal { return f() }

type Config struct {
	Pid       int
	Sources   Sources
	Store     *Store
	Meters    *Meters
	Terminals Terminals
	Go        func() GoStats
	Now       func() time.Time
	Interval  time.Duration
	Args      func(pid int) ([]string, error)
	Changed   func()
}

type Sampler struct {
	pid    int
	src    Sources
	store  *Store
	meters *Meters
	goStat func() GoStats
	now    func() time.Time
	every  time.Duration

	prev  snapshot
	peg   pegDetector
	first bool

	treesMu sync.RWMutex
	trees   map[string][]Process
	outside map[string][]Process
	wanted  map[string]time.Time

	termsMu sync.RWMutex
	terms   Terminals

	engine engineState

	args     func(pid int) ([]string, error)
	changed  atomic.Pointer[func()]
	commands map[int][]string
}

type snapshot struct {
	at        time.Time
	footprint uint64
	procCPU   time.Duration
	gcCPU     time.Duration
	drawCPU   time.Duration
	machine   time.Duration
	gpu       time.Duration
	vmPid     int
	vmCPU     time.Duration
	threads   map[uint64]time.Duration
	terminals map[string]terminalCounters
}

type terminalCounters struct {
	emu       time.Duration
	bytes     uint64
	cpu       time.Duration
	container *ContainerCounters
	rates     *TerminalSample
	procs     map[int]time.Duration
}

type Process struct {
	Pid     int
	Name    string
	CPU     float64
	CPUTime time.Duration
	Memory  uint64
}

func New(cfg Config) *Sampler {
	if cfg.Pid == 0 {
		cfg.Pid = os.Getpid()
	}
	if cfg.Now == nil {
		cfg.Now = time.Now
	}
	if cfg.Go == nil {
		cfg.Go = ReadGoStats
	}
	if cfg.Interval <= 0 {
		cfg.Interval = time.Second
	}
	if cfg.Meters == nil {
		cfg.Meters = &Meters{}
	}
	if cfg.Store == nil {
		cfg.Store = NewStore(time.Hour)
	}
	s := &Sampler{
		pid: cfg.Pid, src: cfg.Sources, store: cfg.Store, meters: cfg.Meters,
		terms: cfg.Terminals, goStat: cfg.Go, now: cfg.Now, every: cfg.Interval,
		first: true, args: cfg.Args,
	}
	s.SetChanged(cfg.Changed)
	return s
}

func (s *Sampler) SetChanged(f func()) {
	if f == nil {
		s.changed.Store(nil)
		return
	}
	s.changed.Store(&f)
}

func (s *Sampler) Tree(terminalID string) []Process {
	s.treesMu.Lock()
	defer s.treesMu.Unlock()
	if s.wanted == nil {
		s.wanted = map[string]time.Time{}
	}
	s.wanted[terminalID] = s.now()
	if t, ok := s.trees[terminalID]; ok {
		return t
	}
	return s.outside[terminalID]
}

const treeWantedFor = 3 * time.Second

func (s *Sampler) TreeWanted(terminalID string) bool {
	s.treesMu.RLock()
	defer s.treesMu.RUnlock()
	at, ok := s.wanted[terminalID]
	return ok && s.now().Sub(at) < treeWantedFor
}

func (s *Sampler) SetTree(terminalID string, procs []Process) {
	s.treesMu.Lock()
	defer s.treesMu.Unlock()
	if s.outside == nil {
		s.outside = map[string][]Process{}
	}
	s.outside[terminalID] = procs
}

func (s *Sampler) Store() *Store { return s.store }

func (s *Sampler) SetTerminals(t Terminals) {
	s.termsMu.Lock()
	defer s.termsMu.Unlock()
	s.terms = t
}

func (s *Sampler) terminals() []Terminal {
	s.termsMu.RLock()
	t := s.terms
	s.termsMu.RUnlock()
	if t == nil {
		return nil
	}
	return t.Terminals()
}

func (s *Sampler) Run(ctx context.Context) {
	t := time.NewTicker(s.every)
	defer t.Stop()
	s.Sample()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			s.Sample()
		}
	}
}

func (s *Sampler) Sample() (Sample, bool) {
	now := s.now()
	cur := snapshot{at: now, threads: map[uint64]time.Duration{}, terminals: map[string]terminalCounters{}}

	proc, procErr := s.src.Process(s.pid)
	cur.procCPU, cur.footprint = s.prev.procCPU, s.prev.footprint
	if procErr == nil {
		cur.procCPU, cur.footprint = proc.CPU, proc.Footprint
	}
	gs := s.goStat()
	cur.gcCPU = gs.GCCPU
	draw, frames := s.meters.drain()
	cur.drawCPU = s.prev.drawCPU + draw
	cur.machine = s.prev.machine
	if mach, err := s.src.MachineCPU(); err == nil {
		cur.machine = mach
	}
	gpu, gpuErr := s.src.GPU(s.pid)
	cur.gpu = s.prev.gpu
	if gpuErr == nil {
		cur.gpu = gpu.Process
	}

	threads, _ := s.src.Threads(s.pid)
	for _, t := range threads {
		cur.threads[t.ID] = t.CPU
	}
	terms := s.terminals()
	gathered := s.gatherTerminals(terms, cur)

	elapsed := now.Sub(s.prev.at)
	if s.first || elapsed <= 0 {
		s.prev, s.first = cur, false
		return Sample{}, false
	}

	sm := Sample{
		At:         now,
		Goroutines: gs.Goroutines,
		FrameP95:   p95(frames),
		MachineCPU: percent(cur.machine-s.prev.machine, elapsed),
	}
	sm.CPU.Total = percent(cur.procCPU-s.prev.procCPU, elapsed)
	sm.CPU.Draw = percent(draw, elapsed)
	sm.CPU.GC = percent(cur.gcCPU-s.prev.gcCPU, elapsed)
	sm.Mem = memSplit(cur.footprint, gs)
	if gpuErr == nil && gpu.Known {
		sm.GPUKnown = true
		sm.GPU = percent(cur.gpu-s.prev.gpu, elapsed)
		sm.GPUMachine = gpu.MachinePercent
	}
	sm.Busiest, sm.Main = s.threadShares(threads, cur, elapsed)

	sm.Terminals = terminalRates(gathered, s.prev.terminals, cur.terminals, elapsed)
	for _, t := range sm.Terminals {
		sm.CPU.Emulation += t.EmuCPU
	}
	sm.CPU.Other = max(sm.CPU.Total-sm.CPU.Draw-sm.CPU.Emulation-sm.CPU.GC, 0)

	sm.Engine = s.engineSample(&cur, elapsed, sm.Terminals)
	s.keepTrees(gathered, elapsed)
	if p, ok := s.peg.feed(sm); ok {
		s.store.addPegged(p)
	}
	if s.store.Add(sm) {
		if f := s.changed.Load(); f != nil {
			(*f)()
		}
	}
	s.prev = cur
	return sm, true
}

func (s *Sampler) engineSample(cur *snapshot, elapsed time.Duration, terms []TerminalSample) EngineSample {
	s.engine.mu.Lock()
	name, names, latency, silent := s.engine.name, s.engine.names, s.engine.latency, s.engine.silent
	s.engine.mu.Unlock()
	if name == "" {
		return EngineSample{}
	}
	e := EngineSample{Known: true, Name: name, Latency: latency, Silent: silent}
	for _, t := range terms {
		if t.Sandboxed {
			e.Bento += t.CPU
		}
	}
	finder, ok := s.src.(ProcessFinder)
	if !ok || len(names) == 0 {
		return e
	}
	pid, ok := finder.FindProcess(names)
	if !ok {
		return e
	}
	st, err := s.src.Process(pid)
	if err != nil {
		return e
	}
	cur.vmPid, cur.vmCPU = pid, st.CPU
	e.Mem = st.Footprint
	if s.prev.vmPid == pid && st.CPU >= s.prev.vmCPU {
		e.CPU = percent(st.CPU-s.prev.vmCPU, elapsed)
	}
	return e
}

func (s *Sampler) threadShares(threads []ThreadStat, cur snapshot, elapsed time.Duration) (busiest, main Thread) {
	for i, t := range threads {
		was, seen := s.prev.threads[t.ID]
		if !seen {
			was = t.CPU
		}
		share := Thread{ID: t.ID, Name: t.Name, CPU: percent(t.CPU-was, elapsed)}
		if share.CPU > busiest.CPU {
			busiest = share
		}
		if i == 0 {
			main = share
			if main.Name == "" {
				main.Name = "main"
			}
		}
	}
	return busiest, main
}

func (s *Sampler) gatherTerminals(terms []Terminal, cur snapshot) []gatheredTerminal {
	if len(terms) == 0 {
		return nil
	}
	out := make([]gatheredTerminal, 0, len(terms))
	for _, t := range terms {
		g := gatheredTerminal{
			sample: TerminalSample{ID: t.ID, Space: t.Space, Worktree: t.Worktree, Program: t.Program,
				SpaceID: t.SpaceID, WorktreeID: t.WorktreeID,
				Buffer: BufferBytes(t.ScrollbackLines, t.Cols)},
			counters: terminalCounters{emu: t.EmuCPU, bytes: t.OutBytes},
		}
		if c := t.Container; c != nil {
			g.sample.Sandboxed = true
			g.sample.Mem, g.sample.MemLimit = c.Memory, c.MemoryLimit
			g.sample.Procs, g.sample.PidsLimit = int(c.Pids), c.PidsLimit
			g.counters.container = c
		} else if t.Pid > 0 {
			if tree, err := s.src.Tree(t.Pid); err == nil {
				g.sample.Procs = len(tree)
				g.counters.procs = make(map[int]time.Duration, len(tree))
				for _, p := range tree {
					if p.Unknown {
						continue
					}
					g.counters.cpu += p.CPU
					g.sample.Mem += p.Footprint
					g.counters.procs[p.Pid] = p.CPU
				}
				g.tree = tree
			}
		}
		cur.terminals[t.ID] = g.counters
		out = append(out, g)
	}
	return out
}

type gatheredTerminal struct {
	sample   TerminalSample
	counters terminalCounters
	tree     []ProcStat
}

func terminalRates(gathered []gatheredTerminal, prev, cur map[string]terminalCounters, elapsed time.Duration) []TerminalSample {
	if len(gathered) == 0 {
		return nil
	}
	out := make([]TerminalSample, 0, len(gathered))
	for _, g := range gathered {
		ts := g.sample
		if was, ok := prev[ts.ID]; ok && g.counters.container != nil && was.container != nil {
			containerRates(&ts, g, was)
			ts.EmuCPU = percent(g.counters.emu-was.emu, elapsed)
			if g.counters.bytes >= was.bytes {
				ts.Output = float64(g.counters.bytes-was.bytes) / elapsed.Seconds()
			}
			c := cur[ts.ID]
			rates := ts
			c.rates = &rates
			cur[ts.ID] = c
		} else if ok {
			ts.CPU = percent(treeCPU(g.counters.procs, was.procs), elapsed)
			ts.EmuCPU = percent(g.counters.emu-was.emu, elapsed)
			if g.counters.bytes >= was.bytes {
				ts.Output = float64(g.counters.bytes-was.bytes) / elapsed.Seconds()
			}
		}
		out = append(out, ts)
	}
	return out
}

func (s *Sampler) keepTrees(gathered []gatheredTerminal, elapsed time.Duration) {
	trees := make(map[string][]Process, len(gathered))
	var commands map[int][]string
	for _, g := range gathered {
		if len(g.tree) == 0 {
			continue
		}
		was := s.prev.terminals[g.sample.ID].procs
		procs := make([]Process, 0, len(g.tree))
		for _, p := range g.tree {
			proc := Process{Pid: p.Pid, Name: p.Name, Memory: p.Footprint}
			if before, ok := was[p.Pid]; ok {
				proc.CPU = percent(p.CPU-before, elapsed)
			}
			procs = append(procs, proc)
		}
		sort.Slice(procs, func(i, j int) bool {
			if procs[i].CPU != procs[j].CPU {
				return procs[i].CPU > procs[j].CPU
			}
			return procs[i].Pid < procs[j].Pid
		})
		if _, marked := s.store.HeatOf(HeatTerminal(g.sample.ID)); marked {
			if commands == nil {
				commands = map[int][]string{}
			}
			s.nameCommands(procs, commands)
		}
		trees[g.sample.ID] = procs
	}
	s.treesMu.Lock()
	s.commands = commands
	s.trees = trees
	for id := range s.outside {
		if _, ok := trees[id]; ok {
			delete(s.outside, id)
		}
	}
	s.treesMu.Unlock()
}

func containerRates(ts *TerminalSample, g gatheredTerminal, was terminalCounters) {
	now, before := g.counters.container, was.container
	elapsed := now.Read.Sub(before.Read)
	if elapsed <= 0 {
		if r := was.rates; r != nil {
			ts.CPU, ts.Throttled = r.CPU, r.Throttled
			ts.NetIn, ts.NetOut, ts.DiskRead, ts.DiskWrite = r.NetIn, r.NetOut, r.DiskRead, r.DiskWrite
		}
		return
	}
	rateOf(ts, now, before, elapsed)
}

func rateOf(ts *TerminalSample, now, was *ContainerCounters, elapsed time.Duration) {
	if now.CPU >= was.CPU {
		ts.CPU = percent(now.CPU-was.CPU, elapsed)
	}
	if periods := now.Periods - was.Periods; now.Periods > was.Periods && now.Throttled >= was.Throttled {
		ts.Throttled = float64(now.Throttled-was.Throttled) / float64(periods)
	}
	rate := func(a, b uint64) float64 {
		if a < b {
			return 0
		}
		return float64(a-b) / elapsed.Seconds()
	}
	ts.NetIn, ts.NetOut = rate(now.NetRx, was.NetRx), rate(now.NetTx, was.NetTx)
	ts.DiskRead, ts.DiskWrite = rate(now.DiskRead, was.DiskRead), rate(now.DiskWrite, was.DiskWrite)
}

func treeCPU(now, was map[int]time.Duration) time.Duration {
	var total time.Duration
	for pid, cpu := range now {
		if before, seen := was[pid]; seen && cpu > before {
			total += cpu - before
		}
	}
	return total
}

const bytesPerCell = 9

func BufferBytes(lines, cols int) uint64 {
	if lines <= 0 || cols <= 0 {
		return 0
	}
	return uint64(lines) * uint64(cols) * bytesPerCell
}

func memSplit(footprint uint64, gs GoStats) MemSplit {
	m := MemSplit{Footprint: footprint, GoHeap: gs.Heap, GoRuntime: gs.Runtime}
	if go_ := gs.Heap + gs.Runtime; footprint > go_ {
		m.Outside = footprint - go_
	}
	return m
}

func percent(cpu, elapsed time.Duration) float64 {
	if elapsed <= 0 || cpu <= 0 {
		return 0
	}
	return float64(cpu) / float64(elapsed) * 100
}

func p95(sorted []time.Duration) time.Duration {
	if len(sorted) == 0 {
		return 0
	}
	i := (len(sorted)*95 + 99) / 100
	return sorted[min(i, len(sorted))-1]
}

const commandsNamed = 12

func (s *Sampler) nameCommands(procs []Process, kept map[int][]string) {
	if s.args == nil {
		return
	}
	for i := range procs[:min(commandsNamed, len(procs))] {
		p := &procs[i]
		if p.CPU < heatRankedFrom {
			break
		}
		argv, ok := s.commands[p.Pid]
		if !ok {
			var err error
			if argv, err = s.args(p.Pid); err != nil || len(argv) == 0 {
				continue
			}
		}
		kept[p.Pid] = argv
	}
}

func (s *Sampler) Command(pid int) []string {
	s.treesMu.RLock()
	defer s.treesMu.RUnlock()
	return s.commands[pid]
}
