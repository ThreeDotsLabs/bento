package app

import (
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/perf"
)

const waitsKept = 20

const (
	slowTimes  = 10
	slowInARow = 3
)

type waitBoard struct {
	mu         sync.Mutex
	now        func() time.Time
	publish    func(step string, waits []core.StepWait)
	typical    map[string]time.Duration
	usual      *perf.Usual
	place      string
	slow       string
	slowBefore time.Duration
	pane, top  string
	open       []*boardWait
	ended      []*boardWait
}

type boardWait struct {
	w            core.StepWait
	name, top    string
	pane         string
	isTop        bool
	parent       *boardWait
	kids         int
	began, shown time.Time
	rate         core.CountRate
	marks        []buildMark
}

type buildMark struct {
	op string
	at time.Duration
}

func waitKey(top, name string) string { return top + "/" + name }

func usualOp(key string) string { return "start/" + key }

func newWaitBoard(now func() time.Time, starts []perf.StartTrace, publish func(string, []core.StepWait)) *waitBoard {
	return newPlaceBoard(now, "", starts, nil, publish)
}

func newPlaceBoard(now func() time.Time, place string, starts []perf.StartTrace, usual *perf.Usual, publish func(string, []core.StepWait)) *waitBoard {
	return &waitBoard{now: now, publish: publish, typical: typicalWaits(startsIn(starts, place)), usual: usual, place: usualPlace(place)}
}

func usualPlace(place string) string {
	if place == "" {
		return perf.ThisMac
	}
	return place
}

func startsIn(starts []perf.StartTrace, place string) []perf.StartTrace {
	var out []perf.StartTrace
	for _, t := range starts {
		if t.Place == place {
			out = append(out, t)
		}
	}
	return out
}

func (b *waitBoard) typicalOf(key string) time.Duration {
	if d := b.usual.Typical(b.place, usualOp(key)); d > 0 {
		return d
	}
	return b.typical[key]
}

func (b *waitBoard) setEngine(engine string, starts []perf.StartTrace) {
	b.setEngineSaid(engine, engineWords, starts)
}

func (b *waitBoard) setRemEnvEngine(name string, starts []perf.StartTrace) {
	b.setEngineSaid(name, remEnvEngineWords, starts)
}

func (b *waitBoard) setEngineSaid(engine string, words func(string) (who, way string), starts []perf.StartTrace) {
	if b == nil {
		return
	}
	line, before := slowEngine(starts, engine, words, b.now())
	b.mu.Lock()
	b.slow, b.slowBefore = line, before
	b.mu.Unlock()
}

func (b *waitBoard) slowLine() string {
	if b == nil {
		return ""
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.slow
}

func (b *waitBoard) enterPane(step string) {
	if b == nil {
		return
	}
	b.mu.Lock()
	b.pane = step
	b.mu.Unlock()
}

func (b *waitBoard) begin(name string, isTop bool) func() {
	if b == nil {
		return func() {}
	}
	_, end := b.openWait(name, waitWho(name, isTop), "", isTop)
	return end
}

func waitWho(name string, isTop bool) string {
	if isTop || name == "run" {
		return ""
	}
	return "Docker"
}

func rareWait(top, name string, isTop bool) bool {
	if isTop {
		return name == "Tools: first use"
	}
	return name == "build" || strings.HasPrefix(name, "image building ") || name == toolsFirstUse
}

type waitLine struct {
	b   *waitBoard
	bw  *boardWait
	end func()
}

func (b *waitBoard) line(key, who, what string) *waitLine {
	if b == nil {
		return nil
	}
	bw, end := b.openWait(key, who, what, false)
	return &waitLine{b: b, bw: bw, end: end}
}

const countMinGap = 200 * time.Millisecond

func (l *waitLine) count(done, total int64, unit core.WaitUnit) {
	if l == nil {
		return
	}
	b := l.b
	b.mu.Lock()
	now := b.now()
	l.bw.rate.Count(&l.bw.w, done, total, unit, now)
	if now.Sub(l.bw.shown) < countMinGap && done != total {
		b.mu.Unlock()
		return
	}
	l.bw.shown = now
	step, waits := b.snapshot(l.bw.pane, now)
	b.mu.Unlock()
	b.publish(step, waits)
}

func (l *waitLine) down(machine string, since, next time.Time) {
	if l == nil {
		return
	}
	b := l.b
	b.mu.Lock()
	l.bw.w.Down, l.bw.w.NextTry, l.bw.w.Machine = since, next, machine
	step, waits := b.snapshot(l.bw.pane, b.now())
	b.mu.Unlock()
	b.publish(step, waits)
}

func (l *waitLine) close() {
	if l != nil {
		l.end()
	}
}

func (b *waitBoard) openWait(name, who, what string, isTop bool) (*boardWait, func()) {
	b.mu.Lock()
	now := b.now()
	bw := &boardWait{name: name, isTop: isTop, pane: b.pane, began: now}
	if isTop {
		b.top = name
	} else if n := len(b.open); n > 0 {
		bw.parent = b.open[n-1]
		bw.parent.kids++
	}
	bw.top = b.top
	if what == "" {
		what = waitWhat(bw.top, name, isTop)
	}
	key := waitKey(bw.top, name)
	bw.w = core.StepWait{What: what, Who: who, Since: now, Typical: b.typicalOf(key), Forecast: b.usual.Forecast(b.place, usualOp(key), now)}
	if rareWait(bw.top, name, isTop) {
		bw.w.Forecast = b.usual.Last(b.place, usualOp(key))
		bw.w.Rare, bw.w.LastTook = bw.w.Forecast > 0, bw.w.Forecast
	}
	if !isTop && name == "start" && b.slow != "" {
		bw.w.Slow, bw.w.Typical, bw.w.Forecast = b.slow, b.slowBefore, 0
	}
	b.open = append(b.open, bw)
	step, waits := b.snapshot(bw.pane, now)
	b.mu.Unlock()
	b.publish(step, waits)
	var once sync.Once
	return bw, func() {
		once.Do(func() {
			b.mu.Lock()
			now := b.now()
			bw.w.Ended = now
			if p := bw.parent; p != nil {
				p.kids--
				if p.kids == 0 {
					p.w.Since, p.w.Typical, p.w.Forecast, p.w.Rare = now, 0, 0, false
				}
			}
			b.open = slices.DeleteFunc(b.open, func(o *boardWait) bool { return o == bw })
			b.ended = append(b.ended, bw)
			step, waits := b.snapshot(bw.pane, now)
			b.mu.Unlock()
			b.usual.Add(b.place, usualOp(key), now.Sub(bw.began), now)
			for _, m := range bw.marks {
				b.usual.Add(b.place, m.op, m.at, now)
			}
			b.publish(step, waits)
		})
	}
}

func (b *waitBoard) buildAt(done, total int) {
	if b == nil || total <= 0 {
		return
	}
	b.mu.Lock()
	now := b.now()
	var bw *boardWait
	for _, o := range slices.Backward(b.open) {
		if !o.isTop && rareWait(o.top, o.name, false) {
			bw = o
			break
		}
	}
	if bw == nil {
		b.mu.Unlock()
		return
	}
	op := fmt.Sprintf("%s@%d/%d", usualOp(waitKey(bw.top, bw.name)), done, total)
	if slices.ContainsFunc(bw.marks, func(m buildMark) bool { return m.op == op }) {
		b.mu.Unlock()
		return
	}
	bw.marks = append(bw.marks, buildMark{op: op, at: now.Sub(bw.began)})
	last := b.usual.Last(b.place, usualOp(waitKey(bw.top, bw.name)))
	reached := b.usual.Last(b.place, op)
	if bw.w.Rare && reached > 0 && reached <= last {
		bw.w.Forecast = max(now.Sub(bw.w.Since), 0) + last - reached
	}
	step, waits := b.snapshot(bw.pane, now)
	b.mu.Unlock()
	b.publish(step, waits)
}

func (b *waitBoard) snapshot(step string, now time.Time) (string, []core.StepWait) {
	b.ended = slices.DeleteFunc(b.ended, func(o *boardWait) bool { return now.Sub(o.w.Ended) > 2*time.Second })
	var out []core.StepWait
	keep := func(o *boardWait) bool {
		return o.pane == step && o.kids == 0 && !(o.isTop && paneNamed[o.name])
	}
	for _, o := range b.open {
		if keep(o) {
			out = append(out, o.w)
		}
	}
	for _, o := range b.ended {
		if keep(o) {
			out = append(out, o.w)
		}
	}
	return step, out
}

var paneNamed = map[string]bool{
	stepImage: true, stepTools: true, stepServices: true, stepClaude: true, stepCodex: true,
	stepVolumes: true, stepContainer: true, stepProfile: true, stepVM: true, stepGit: true,
}

func typicalWaits(starts []perf.StartTrace) map[string]time.Duration {
	took := map[string][]time.Duration{}
	seen := 0
	for _, t := range starts {
		if seen == waitsKept {
			break
		}
		seen++
		for i, st := range t.Steps {
			if st.End.IsZero() {
				continue
			}
			k := waitKey(topOf(t.Steps, i), st.Name)
			took[k] = append(took[k], st.End.Sub(st.Start))
		}
	}
	out := map[string]time.Duration{}
	for k, ds := range took {
		out[k] = middle(ds)
	}
	return out
}

func topOf(steps []perf.TraceStep, i int) string {
	for steps[i].Parent != -1 {
		p := steps[i].Parent
		if p < 0 || p >= len(steps) || p == i {
			return ""
		}
		i = p
	}
	return steps[i].Name
}

func middle(ds []time.Duration) time.Duration {
	if len(ds) == 0 {
		return 0
	}
	ds = slices.Clone(ds)
	slices.Sort(ds)
	return ds[len(ds)/2]
}

func slowEngine(starts []perf.StartTrace, engine string, words func(string) (who, way string), now time.Time) (line string, before time.Duration) {
	if engine == "" {
		return "", 0
	}
	type sample struct {
		at   time.Time
		took time.Duration
	}
	var ss []sample
	for _, t := range starts {
		if t.Engine != engine {
			continue
		}
		for _, st := range t.Steps {
			if st.Parent != -1 && st.Name == "start" && !st.End.IsZero() {
				ss = append(ss, sample{st.Start, st.End.Sub(st.Start)})
			}
		}
	}
	slices.SortFunc(ss, func(x, y sample) int { return y.at.Compare(x.at) })
	best := 0
	var base time.Duration
	for k := slowInARow; k+slowInARow <= len(ss); k++ {
		var rest []time.Duration
		for _, s := range ss[k:min(k+waitsKept, len(ss))] {
			rest = append(rest, s.took)
		}
		b := middle(rest)
		if !slices.ContainsFunc(ss[:k], func(s sample) bool { return s.took < slowTimes*b }) && ss[k].took < slowTimes*b {
			best, base = k, b
		}
	}
	if best == 0 {
		return "", 0
	}
	var slow []time.Duration
	for _, s := range ss[:best] {
		slow = append(slow, s.took)
	}
	who, way := words(engine)
	return fmt.Sprintf("%s takes %s to start each container since %s (before: %s). %s",
		who, roughly(middle(slow)), sinceWords(ss[best-1].at, now), roughly(base), way), base
}

func engineWords(engine string) (who, way string) {
	brand := engine
	if i := strings.LastIndexByte(engine, ' '); i > 0 && strings.ContainsAny(engine[i+1:], "0123456789") {
		brand = engine[:i]
	}
	switch {
	case strings.HasPrefix(brand, "OrbStack"):
		return "OrbStack's Docker", "Restart OrbStack from its menu bar when your agents are idle."
	case strings.HasPrefix(brand, "Docker Desktop"):
		return "Docker Desktop", "Restart Docker Desktop from its menu bar when your agents are idle."
	case brand == "":
		return "Docker", "Restarting Docker when your agents are idle usually helps."
	default:
		return brand + "'s Docker", "Restarting " + brand + " when your agents are idle usually helps."
	}
}

func remEnvEngineWords(name string) (who, way string) {
	return "Docker on " + name, "Restart Docker on " + name + " when your agents are idle."
}

func roughly(d time.Duration) string {
	if d < 10*time.Second {
		return fmt.Sprintf("%.1f s", d.Seconds())
	}
	return fmt.Sprintf("%d s", int(d.Round(time.Second).Seconds()))
}

func sinceWords(at, now time.Time) string {
	at, now = at.Local(), now.Local()
	clock := at.Format("15:04")
	y1, m1, d1 := at.Date()
	y2, m2, d2 := now.Date()
	switch {
	case y1 == y2 && m1 == m2 && d1 == d2:
		return clock
	case now.AddDate(0, 0, -1).Format("2006-01-02") == at.Format("2006-01-02"):
		return "yesterday " + clock
	default:
		return at.Format("2 Jan") + " " + clock
	}
}

func waitWhat(top, name string, isTop bool) string {
	if isTop {
		if w, ok := ownWords[name]; ok {
			return w
		}
		return "bento: " + name
	}
	if name == "run" {
		if w, ok := oneShotWords[top]; ok {
			return w
		}
		return "A container is running"
	}
	verb, ok := engineVerbs[name]
	if !ok {
		verb = "Docker: " + name
	}
	return verb + purposes[top]
}

var engineVerbs = map[string]string{
	"image exists?":      "Docker is checking the image is there",
	"image config":       "Docker is reading the image's settings",
	"build":              "Docker is building the image",
	"pull":               "Docker is downloading the image",
	"tag":                "Docker is naming the image",
	"volume":             "Docker is preparing a volume",
	"one-shot container": "Docker is running a container",
	"create":             "Docker is creating a container",
	"start":              "Docker is starting a container",
	"remove":             "Docker is removing a container",
}

var purposes = map[string]string{
	"Packages":            " for the space's packages",
	"Helper":              " for bento-agent",
	"Image user":          " to find who runs in the image",
	stepTools:             " to install the space's tools",
	"Tools: first use":    " to install the space's tools",
	stepVolumes:           " to set up the volumes",
	stepContainer:         " for this tab",
	"Docker socket group": " to read the Docker socket's group",
	stepServices:          " for the space's services",
	stepClaude:            " to install Claude Code",
	stepCodex:             " to install Codex",
}

var oneShotWords = map[string]string{
	"Image user":          "A container is finding who runs in the image",
	stepTools:             "A container is installing the space's tools",
	"Tools: first use":    "A container is installing the space's tools",
	stepVolumes:           "A container is setting up the volumes",
	"Docker socket group": "A container is reading the Docker socket's group",
	stepClaude:            "A container is installing Claude Code",
	stepCodex:             "A container is installing Codex",
}

var ownWords = map[string]string{
	"Engine":                               "bento is reaching Docker",
	"Image recipe":                         "bento is reading the image's recipe",
	"Packages":                             "bento is checking the space's packages",
	"Helper":                               "Bento is preparing bento-agent",
	"Image user":                           "bento is checking who runs in the image",
	"Tools: first use":                     "bento is installing the space's tools",
	"Claude Code config":                   "bento is preparing Claude Code's settings",
	"Claude config":                        "bento is preparing Claude Code's settings",
	"Conversations into the Mac's folders": "bento is linking the conversations to the Mac's folders",
	"Secrets and boot":                     "bento is reading the secrets",
	"Secrets":                              "bento is reading the secrets",
	"Volumes from your Mac":                "bento is preparing the folders from your Mac",
	"Docker socket group":                  "bento is reading the Docker socket's group",
	"Login shell's PATH":                   "bento is reading your login shell's PATH",
	"Go toolchain":                         "bento is preparing the Go toolchain",
	"GPU":                                  "bento is looking for a GPU",
	"The VM's folders":                     "bento is sharing folders with the VM",
	stepMacFacts:                           "bento is reading this Mac's folders for the sandbox",
	stepGitIdentity:                        "bento is reading your git name and email",
	stepMCPPlan:                            "bento is preparing the MCP servers",
	stepAgentHome:                          "bento is reading the agent's settings and conversations",
	stepSandboxFolders:                     "bento is preparing the sandbox's folders",
	stepCacheFacts:                         "bento is finding the caches to share",
	stepPlantedLinks:                       "bento is checking the conversation folders for links",
}

func putWaits(steps []core.StartStep, step string, waits []core.StepWait) {
	for i := range steps {
		if steps[i].Name == step {
			steps[i].Waits = waits
		}
	}
}

func (a *App) startWaitsOn(pane core.ID) []string {
	_, _, p, ok := a.State.Pane(pane)
	if !ok {
		return nil
	}
	now := a.clock()
	var out []string
	if w, waits := a.State.SignInWaitOf(pane); waits {
		out = append(out, a.State.NotSignedInWords(w))
	}
	for _, steps := range [][]core.StartStep{p.Sandbox.Steps, p.Starting.Steps} {
		for _, st := range steps {
			if st.State != core.StepNow {
				continue
			}
			for _, w := range core.ShownWaits(st.Waits, now) {
				what, clock := core.WaitWords(w, now)
				line := what + " · " + clock
				if w.Slow != "" {
					line += ". " + w.Slow
				}
				out = append(out, line)
			}
		}
	}
	return out
}
