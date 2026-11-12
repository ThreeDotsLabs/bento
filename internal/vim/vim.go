package vim

import (
	"github.com/ThreeDotsLabs/bento/internal/editor/buffer"
)

type Target interface {
	LineCount() int
	Line(i int) string
	Selections() []buffer.Selection
	SetSelections([]buffer.Selection)
	Edit(edits []buffer.Edit)
	Undo() bool
	Redo() bool
	BreakUndo()
	Viewport() (top, height int)
	ScrollTo(top int)
	Clipboard() string
	SetClipboard(string)
	Find(pattern string, from buffer.Pos, forward, wrap bool) (buffer.Range, bool)
	SetSearchHighlight(pattern string)
	Command(name string, arg string) error
	Notify(msg string)
}

type RowTarget interface {
	RowStep(p Pos, dir, goal int) (Pos, int, bool)
}

type Mode int

const (
	Normal Mode = iota
	Insert
	Visual
	VisualLine
	VisualBlock
	OperatorPending
	CharPending
	CmdLine
)

func (m Mode) String() string {
	return [...]string{"NORMAL", "INSERT", "VISUAL", "V-LINE", "V-BLOCK", "O-PENDING", "CHAR", "COMMAND"}[m]
}

type Options struct {
	SystemClipboard bool
	StartInInsert   bool
}

type Engine struct {
	t    Target
	o    Options
	mode Mode

	shown   []string
	recKeys []Key
	reg     rune
	regWait bool
	count1  int
	count2  int
	op      *row
	seq     []string
	argRow  *row
	begun   bool

	vis       []visSel
	visPushed []buffer.Selection
	lastVis   *lastVisual

	unnamed, yank0, lastClip *register

	last      *change
	rec       *change
	insOps    []insertOp
	replaying bool
	ins       insertSession

	find   findState
	search searchState
	cmd    cmdLine
}

func New(t Target, o Options) *Engine {
	e := &Engine{t: t, o: o}
	if o.StartInInsert {
		e.mode = Insert
	}
	return e
}

func (e *Engine) Mode() Mode {
	switch {
	case e.mode == CmdLine:
		return CmdLine
	case e.argRow != nil:
		return CharPending
	case e.op != nil:
		return OperatorPending
	}
	return e.mode
}

func (e *Engine) Visual() bool { return isVisual(e.mode) }

func isVisual(m Mode) bool { return m == Visual || m == VisualLine || m == VisualBlock }

func (e *Engine) Pending() string { return displayTokens(e.shown) }

func (e *Engine) Count() int { return e.rawCount() }

func (e *Engine) rawCount() int {
	if e.count1 == 0 && e.count2 == 0 {
		return 0
	}
	return maxInt(e.count1, 1) * maxInt(e.count2, 1)
}

func (e *Engine) HandleKey(k Key) bool {
	switch e.mode {
	case Insert:
		if k.isEscape() {
			e.leaveInsert()
			return true
		}
		return false
	case CmdLine:
		return e.cmdKey(k)
	}
	if k.Alt {
		return false
	}
	e.syncVisual()
	if e.argRow != nil {
		return e.takeArg(k)
	}
	tok := k.token()
	if tok == "<Esc>" {
		e.escape()
		return true
	}
	if e.regWait {
		return e.takeRegister(k)
	}
	if len(e.seq) == 0 && e.takeCount(k) {
		return true
	}
	if len(e.seq) == 0 && e.op == nil && tok == `"` {
		e.regWait = true
		e.shown = append(e.shown, tok)
		return true
	}
	e.seq = append(e.seq, tok)
	r, wait := e.match()
	if r == nil && !wait {
		e.clearPending()
		return false
	}
	e.shown = append(e.shown, tok)
	e.recKeys = append(e.recKeys, k)
	if r == nil {
		return true
	}
	e.seq = nil
	e.run(r)
	return true
}

func (e *Engine) takeCount(k Key) bool {
	if k.Ctrl || k.Rune < '0' || k.Rune > '9' {
		return false
	}
	n := &e.count1
	if e.op != nil {
		n = &e.count2
	}
	if k.Rune == '0' && *n == 0 {
		return false
	}
	if *n < 99999 {
		*n = *n*10 + int(k.Rune-'0')
	}
	e.shown = append(e.shown, string(k.Rune))
	return true
}

func (e *Engine) takeRegister(k Key) bool {
	e.regWait = false
	tok := `"` + k.token()
	for i := range table {
		r := &table[i]
		if r.Kind == KindRegister && r.Keys == tok {
			e.reg = r.reg
			e.shown = append(e.shown, k.token())
			return true
		}
	}
	e.clearPending()
	return false
}

func (e *Engine) takeArg(k Key) bool {
	r := e.argRow
	e.argRow = nil
	c := k.char()
	if c == 0 {
		e.clearPending()
		return true
	}
	e.recKeys = append(e.recKeys, k)
	if r.Kind == KindMotion {
		e.runMotion(r.motion, c)
		return true
	}
	r.cmd(e.ctx(c))
	return true
}

func (e *Engine) context() modeSet {
	switch {
	case e.op != nil:
		return inOpPending
	case isVisual(e.mode):
		return inVisual
	}
	return inNormal
}

func (e *Engine) match() (*row, bool) {
	ctx := e.context()
	var exact *row
	wait := false
	for i := range table {
		r := &table[i]
		if r.Modes&ctx == 0 || r.Kind == KindPrefix || r.Kind == KindRegister || r.Kind == KindEx {
			continue
		}
		toks := r.tokens
		if r.Kind == KindLine {
			if e.op == nil || r.op != e.op.op {
				continue
			}
			toks = toks[len(e.op.tokens):]
		}
		if !hasPrefix(toks, e.seq) {
			continue
		}
		if len(toks) == len(e.seq) {
			exact = r
		} else {
			wait = true
		}
	}
	if exact != nil {
		return exact, false
	}
	return nil, wait
}

func hasPrefix(toks, seq []string) bool {
	if len(seq) > len(toks) {
		return false
	}
	for i := range seq {
		if toks[i] != seq[i] {
			return false
		}
	}
	return true
}

func (e *Engine) run(r *row) {
	switch r.Kind {
	case KindOperator:
		if isVisual(e.mode) {
			e.visualOperator(r.op, e.count())
			return
		}
		e.op = r
	case KindMotion:
		switch {
		case r.arg:
			e.argRow = r
		case r.prompt != 0:
			e.startCmd(r.prompt)
		default:
			e.runMotion(r.motion, 0)
		}
	case KindObject:
		e.runObject(r.object)
	case KindLine:
		e.runLine()
	case KindCommand:
		if r.arg {
			e.argRow = r
			return
		}
		r.cmd(e.ctx(0))
	}
}

type cmdCtx struct {
	e        *Engine
	count    int
	hasCount bool
	arg      rune
}

func (e *Engine) ctx(arg rune) *cmdCtx {
	return &cmdCtx{e: e, count: e.count(), hasCount: e.rawCount() > 0, arg: arg}
}

func (e *Engine) count() int { return maxInt(e.rawCount(), 1) }

func (e *Engine) escape() {
	pending := len(e.shown) > 0 || e.op != nil
	e.clearPending()
	switch {
	case isVisual(e.mode):
		e.exitVisual()
	case pending:
	default:
		sels := e.t.Selections()
		if len(sels) > 1 {
			d := e.doc()
			p := d.clampNormal(sels[0].Head)
			e.t.SetSelections([]buffer.Selection{{Anchor: p, Head: p, Goal: sels[0].Goal}})
		}
	}
}

func (e *Engine) clearPending() {
	e.shown, e.recKeys, e.seq = nil, nil, nil
	e.reg, e.regWait = 0, false
	e.count1, e.count2 = 0, 0
	e.op, e.argRow = nil, nil
	e.begun = false
}

func (e *Engine) beginChange() {
	if !e.begun {
		e.t.BreakUndo()
		e.begun = true
	}
}

func (e *Engine) complete(changed bool) {
	if changed && !e.replaying {
		ch := &change{reg: e.reg, count: e.rawCount(), keys: append([]Key(nil), e.recKeys...)}
		e.remember(ch)
	}
	e.clearPending()
}

func (e *Engine) remember(ch *change) {
	if e.mode == Insert {
		e.rec, e.insOps = ch, nil
		return
	}
	e.last = ch
}

func (e *Engine) doc() *doc { return newDoc(e.t) }

func (e *Engine) SetMode(m Mode) {
	e.clearPending()
	if e.mode == CmdLine {
		e.mode = e.cmd.from
	}
	switch m {
	case Normal:
		if e.mode == Normal {
			return
		}
		e.mode = Normal
		d := e.doc()
		sels := e.t.Selections()
		out := make([]buffer.Selection, len(sels))
		for i, s := range sels {
			p := d.clampNormal(s.Head)
			out[i] = buffer.Selection{Anchor: p, Head: p, Goal: -1}
		}
		e.setCarets(out)
	case Insert:
		e.mode = Insert
	case Visual, VisualLine, VisualBlock:
		e.deriveVisual(e.t.Selections())
		e.mode = m
		if m == VisualBlock {
			e.vis = e.vis[:1]
		}
		e.pushVisual(e.doc())
	}
}

func (e *Engine) Reset() {
	if e.mode == CmdLine {
		e.mode = e.cmd.from
	}
	e.clearPending()
	if isVisual(e.mode) {
		e.exitVisual()
	}
}

func (e *Engine) setCarets(sels []buffer.Selection) {
	if len(sels) == 0 {
		return
	}
	out := sels[:0:0]
	seen := map[Pos]bool{}
	for _, s := range sels {
		if seen[s.Head] {
			continue
		}
		seen[s.Head] = true
		out = append(out, s)
	}
	e.t.SetSelections(out)
}

func (e *Engine) carets(d *doc) []buffer.Selection {
	sels := e.t.Selections()
	if len(sels) == 0 {
		sels = []buffer.Selection{buffer.Caret(Pos{})}
	}
	out := make([]buffer.Selection, len(sels))
	for i, s := range sels {
		p := d.clampNormal(s.Head)
		out[i] = buffer.Selection{Anchor: p, Head: p, Goal: s.Goal}
	}
	return out
}
