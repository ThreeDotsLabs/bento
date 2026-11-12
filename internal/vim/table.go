package vim

type Kind int

const (
	KindMotion Kind = iota
	KindOperator
	KindObject
	KindCommand
	KindPrefix
	KindLine
	KindRegister
	KindEx
)

type modeSet uint8

const (
	inNormal modeSet = 1 << iota
	inVisual
	inOpPending
	inInsert
	inCmdLine

	nv  = inNormal | inVisual
	nvo = inNormal | inVisual | inOpPending
	vo  = inVisual | inOpPending
)

const (
	gMove    = "Move"
	gSearch  = "Search"
	gChange  = "Change"
	gOps     = "Operators"
	gObjects = "Text objects"
	gModes   = "Modes"
	gCmdLine = "Command line"
)

var groupOrder = []string{gMove, gSearch, gChange, gOps, gObjects, gModes, gCmdLine}

type row struct {
	Modes modeSet
	Keys  string
	Kind  Kind
	Group string
	Desc  string

	motion motionFn
	object objectFn
	op     opKind
	cmd    func(*cmdCtx)
	ex     func(e *Engine, bang bool) error
	names  []string
	reg    rune
	arg    bool
	prompt rune

	tokens []string
}

var table []row

func init() {
	table = append(table, motionRows()...)
	table = append(table, operatorRows()...)
	table = append(table, objectRows()...)
	table = append(table, commandRows()...)
	table = append(table, visualRows()...)
	table = append(table, exRows()...)
	for i := range table {
		table[i].tokens = splitTokens(table[i].Keys)
	}
}

func motionRows() []row {
	m := func(keys, desc string, f motionFn) row {
		return row{Modes: nvo, Keys: keys, Kind: KindMotion, Group: gMove, Desc: desc, motion: f}
	}
	s := func(keys, desc string, f motionFn) row {
		return row{Modes: nvo, Keys: keys, Kind: KindMotion, Group: gSearch, Desc: desc, motion: f}
	}
	return []row{
		m("h", "left", mLeft),
		m("l", "right", mRight),
		m("j", "down", mDown),
		m("k", "up", mUp),
		m("<Left>", "left", mLeft),
		m("<Right>", "right", mRight),
		m("<Down>", "down", mDown),
		m("<Up>", "up", mUp),
		m("w", "next word", mWord(false)),
		m("b", "previous word", mBack(false)),
		m("e", "end of word", mEnd(false)),
		m("ge", "end of previous word", mBackEnd(false)),
		m("W", "next WORD (blank-separated)", mWord(true)),
		m("B", "previous WORD", mBack(true)),
		m("E", "end of WORD", mEnd(true)),
		m("gE", "end of previous WORD", mBackEnd(true)),
		m("0", "line start", mLineStart),
		m("<Home>", "line start", mLineStart),
		m("^", "first non-blank", mFirstNonBlank),
		m("$", "line end", mLineEnd),
		m("<End>", "line end", mLineEnd),
		m("g_", "last non-blank", mLastNonBlank),
		m("gg", "first line (or line N)", mFirstLine),
		m("gj", "down a screen row (wrapped lines)", mRows(1)),
		m("gk", "up a screen row (wrapped lines)", mRows(-1)),
		m("G", "last line (or line N)", mLastLine),
		m("{", "previous paragraph", mParagraph(false)),
		m("}", "next paragraph", mParagraph(true)),
		m("%", "matching bracket (N% goes N percent down)", mMatch),
		{Modes: nvo, Keys: "f", Kind: KindMotion, Group: gMove, Desc: "to next character", motion: mFind(true, false), arg: true},
		{Modes: nvo, Keys: "t", Kind: KindMotion, Group: gMove, Desc: "till next character", motion: mFind(true, true), arg: true},
		{Modes: nvo, Keys: "F", Kind: KindMotion, Group: gMove, Desc: "to previous character", motion: mFind(false, false), arg: true},
		{Modes: nvo, Keys: "T", Kind: KindMotion, Group: gMove, Desc: "till previous character", motion: mFind(false, true), arg: true},
		m(";", "repeat f/t", mRepeatFind(false)),
		m(",", "repeat f/t backwards", mRepeatFind(true)),
		m("H", "top of screen", mScreen('H')),
		m("M", "middle of screen", mScreen('M')),
		m("L", "bottom of screen", mScreen('L')),
		{Modes: nvo, Keys: "/", Kind: KindMotion, Group: gSearch, Desc: "search forward", prompt: '/'},
		{Modes: nvo, Keys: "?", Kind: KindMotion, Group: gSearch, Desc: "search backward", prompt: '?'},
		s("n", "next match", mSearchNext(false)),
		s("N", "previous match", mSearchNext(true)),
		s("*", "next match of the word under the caret", mStar(true)),
		s("#", "previous match of the word under the caret", mStar(false)),
	}
}

func operatorRows() []row {
	op := func(keys, desc string, k opKind) row {
		return row{Modes: nv, Keys: keys, Kind: KindOperator, Group: gOps, Desc: desc, op: k}
	}
	line := func(keys, desc string, k opKind) row {
		return row{Modes: inOpPending, Keys: keys, Kind: KindLine, Group: gOps, Desc: desc, op: k}
	}
	return []row{
		op("d", "delete", opDelete),
		op("c", "change", opChange),
		op("y", "yank (copy)", opYank),
		op(">", "indent", opShiftRight),
		op("<", "outdent", opShiftLeft),
		op("gu", "lowercase", opLower),
		op("gU", "uppercase", opUpper),
		op("g~", "toggle case", opToggle),
		line("dd", "delete line", opDelete),
		line("cc", "change line", opChange),
		line("yy", "yank line", opYank),
		line(">>", "indent line", opShiftRight),
		line("<<", "outdent line", opShiftLeft),
		line("guu", "lowercase line", opLower),
		line("gugu", "lowercase line", opLower),
		line("gUU", "uppercase line", opUpper),
		line("gUgU", "uppercase line", opUpper),
		line("g~~", "toggle case of line", opToggle),
		line("g~g~", "toggle case of line", opToggle),
	}
}

func objectRows() []row {
	o := func(keys, desc string, f objectFn) row {
		return row{Modes: vo, Keys: keys, Kind: KindObject, Group: gObjects, Desc: desc, object: f}
	}
	return []row{
		o("iw", "inner word", objWord(false, false)),
		o("aw", "a word (with space)", objWord(false, true)),
		o("iW", "inner WORD", objWord(true, false)),
		o("aW", "a WORD (with space)", objWord(true, true)),
		o("i(", "inside ( )", objBlock('(', ')', false)),
		o("a(", "around ( )", objBlock('(', ')', true)),
		o("i)", "inside ( )", objBlock('(', ')', false)),
		o("a)", "around ( )", objBlock('(', ')', true)),
		o("ib", "inside ( )", objBlock('(', ')', false)),
		o("ab", "around ( )", objBlock('(', ')', true)),
		o("i[", "inside [ ]", objBlock('[', ']', false)),
		o("a[", "around [ ]", objBlock('[', ']', true)),
		o("i]", "inside [ ]", objBlock('[', ']', false)),
		o("a]", "around [ ]", objBlock('[', ']', true)),
		o("i{", "inside { }", objBlock('{', '}', false)),
		o("a{", "around { }", objBlock('{', '}', true)),
		o("i}", "inside { }", objBlock('{', '}', false)),
		o("a}", "around { }", objBlock('{', '}', true)),
		o("iB", "inside { }", objBlock('{', '}', false)),
		o("aB", "around { }", objBlock('{', '}', true)),
		o("i<", "inside < >", objBlock('<', '>', false)),
		o("a<", "around < >", objBlock('<', '>', true)),
		o("i>", "inside < >", objBlock('<', '>', false)),
		o("a>", "around < >", objBlock('<', '>', true)),
		o(`i"`, `inside " "`, objQuote('"', false)),
		o(`a"`, `around " "`, objQuote('"', true)),
		o("i'", "inside ' '", objQuote('\'', false)),
		o("a'", "around ' '", objQuote('\'', true)),
		o("i`", "inside ` `", objQuote('`', false)),
		o("a`", "around ` `", objQuote('`', true)),
		o("ip", "inner paragraph", objParagraph(false)),
		o("ap", "a paragraph (with blank lines)", objParagraph(true)),
		{Modes: vo, Keys: "i", Kind: KindPrefix, Group: gObjects, Desc: "inner object"},
		{Modes: vo, Keys: "a", Kind: KindPrefix, Group: gObjects, Desc: "object with surroundings"},
	}
}

func commandRows() []row {
	c := func(keys, group, desc string, f func(*cmdCtx)) row {
		return row{Modes: inNormal, Keys: keys, Kind: KindCommand, Group: group, Desc: desc, cmd: f}
	}
	return []row{
		c("x", gChange, "delete character", cmdOpMotion("d", "l")),
		c("<Del>", gChange, "delete character", cmdOpMotion("d", "l")),
		c("X", gChange, "delete character before", cmdOpMotion("d", "h")),
		{Modes: inNormal, Keys: "r", Kind: KindCommand, Group: gChange, Desc: "replace character", cmd: cmdReplace, arg: true},
		c("s", gChange, "substitute character", cmdSubst),
		c("S", gChange, "substitute line", cmdOpLine("c")),
		c("C", gChange, "change to line end", cmdOpMotion("c", "$")),
		c("D", gChange, "delete to line end", cmdOpMotion("d", "$")),
		c("Y", gChange, "yank line", cmdOpLine("y")),
		c("p", gChange, "put after", cmdPut(false)),
		c("P", gChange, "put before", cmdPut(true)),
		c("J", gChange, "join lines", cmdJoin),
		c("~", gChange, "toggle case", cmdTilde),
		c("u", gChange, "undo", cmdUndo),
		c("<C-r>", gChange, "redo", cmdRedo),
		c(".", gChange, "repeat last change", cmdRepeat),
		{Modes: nv, Keys: `"_`, Kind: KindRegister, Group: gChange, Desc: "black hole register (next delete keeps the clipboard)", reg: '_'},
		{Modes: nv, Keys: `"0`, Kind: KindRegister, Group: gChange, Desc: "last yank register", reg: '0'},
		{Modes: nv, Keys: `"+`, Kind: KindRegister, Group: gChange, Desc: "clipboard register", reg: '+'},
		{Modes: nv, Keys: `"*`, Kind: KindRegister, Group: gChange, Desc: "clipboard register", reg: '*'},
		{Modes: nv, Keys: `"`, Kind: KindPrefix, Group: gChange, Desc: "register"},
		c("i", gModes, "insert before caret", cmdInsert('i')),
		c("a", gModes, "append after caret", cmdInsert('a')),
		c("I", gModes, "insert at line start", cmdInsert('I')),
		c("A", gModes, "append at line end", cmdInsert('A')),
		c("o", gModes, "open line below", cmdOpen(false)),
		c("O", gModes, "open line above", cmdOpen(true)),
		{Modes: nv, Keys: "v", Kind: KindCommand, Group: gModes, Desc: "visual", cmd: cmdVisual(Visual)},
		{Modes: nv, Keys: "V", Kind: KindCommand, Group: gModes, Desc: "visual line", cmd: cmdVisual(VisualLine)},
		{Modes: nv, Keys: "<C-v>", Kind: KindCommand, Group: gModes, Desc: "visual block (a caret per line)", cmd: cmdVisual(VisualBlock)},
		c("gv", gModes, "reselect last visual", cmdReselect),
		{Modes: inInsert, Keys: "<Esc>", Kind: KindCommand, Group: gModes, Desc: "back to Normal"},
		{Modes: nv, Keys: "<C-d>", Kind: KindCommand, Group: gMove, Desc: "half page down", cmd: cmdScroll("<C-d>")},
		{Modes: nv, Keys: "<C-u>", Kind: KindCommand, Group: gMove, Desc: "half page up", cmd: cmdScroll("<C-u>")},
		{Modes: nv, Keys: "<C-f>", Kind: KindCommand, Group: gMove, Desc: "page down", cmd: cmdScroll("<C-f>")},
		{Modes: nv, Keys: "<C-b>", Kind: KindCommand, Group: gMove, Desc: "page up", cmd: cmdScroll("<C-b>")},
		{Modes: nv, Keys: "<C-e>", Kind: KindCommand, Group: gMove, Desc: "scroll a line down", cmd: cmdScroll("<C-e>")},
		{Modes: nv, Keys: "<C-y>", Kind: KindCommand, Group: gMove, Desc: "scroll a line up", cmd: cmdScroll("<C-y>")},
		{Modes: nv, Keys: "zz", Kind: KindCommand, Group: gMove, Desc: "scroll caret to middle", cmd: cmdScroll("zz")},
		{Modes: nv, Keys: "zt", Kind: KindCommand, Group: gMove, Desc: "scroll caret to top", cmd: cmdScroll("zt")},
		{Modes: nv, Keys: "zb", Kind: KindCommand, Group: gMove, Desc: "scroll caret to bottom", cmd: cmdScroll("zb")},
		{Modes: nv, Keys: "z", Kind: KindPrefix, Group: gMove, Desc: "scroll"},
		{Modes: nvo, Keys: "g", Kind: KindPrefix, Group: gMove, Desc: "more motions and operators"},
		{Modes: nv, Keys: ":", Kind: KindCommand, Group: gCmdLine, Desc: "command line", cmd: cmdColon},
	}
}

func visualRows() []row {
	v := func(keys, group, desc string, f func(*cmdCtx)) row {
		return row{Modes: inVisual, Keys: keys, Kind: KindCommand, Group: group, Desc: desc, cmd: f}
	}
	return []row{
		v("o", gModes, "go to other end of selection", cmdSwapEnds),
		v("x", gChange, "delete selection", cmdVisualOp(opDelete, false)),
		v("<Del>", gChange, "delete selection", cmdVisualOp(opDelete, false)),
		v("s", gChange, "change selection", cmdVisualOp(opChange, false)),
		v("~", gChange, "toggle case of selection", cmdVisualOp(opToggle, false)),
		v("u", gChange, "lowercase selection", cmdVisualOp(opLower, false)),
		v("U", gChange, "uppercase selection", cmdVisualOp(opUpper, false)),
		v("D", gChange, "delete selected lines", cmdVisualOp(opDelete, true)),
		v("X", gChange, "delete selected lines", cmdVisualOp(opDelete, true)),
		v("Y", gChange, "yank selected lines", cmdVisualOp(opYank, true)),
		v("C", gChange, "change selected lines", cmdVisualOp(opChange, true)),
		v("S", gChange, "change selected lines", cmdVisualOp(opChange, true)),
		v("R", gChange, "change selected lines", cmdVisualOp(opChange, true)),
		v("J", gChange, "join selected lines", cmdVisualJoin),
		v("p", gChange, "replace selection with register", cmdVisualPut(true)),
		v("P", gChange, "replace selection, keep register", cmdVisualPut(false)),
		{Modes: inVisual, Keys: "r", Kind: KindCommand, Group: gChange, Desc: "replace every selected character", cmd: cmdVisualReplace, arg: true},
		v("I", gModes, "insert before selection (every line in block)", cmdVisualInsert(false)),
		v("A", gModes, "append after selection (every line in block)", cmdVisualInsert(true)),
	}
}

func exRows() []row {
	x := func(keys, desc string, names []string, f func(*Engine, bool) error) row {
		return row{Modes: inCmdLine, Keys: keys, Kind: KindEx, Group: gCmdLine, Desc: desc, names: names, ex: f}
	}
	return []row{
		x(":w", "save", []string{"w", "write"}, exSave),
		x(":q", "close the tab (:q! discards)", []string{"q", "quit", "clo", "close"}, exClose),
		x(":wq", "save and close", []string{"wq"}, exSaveClose),
		x(":x", "save and close", []string{"x", "xit", "exi", "exit"}, exSaveClose),
		x(":{N}", "go to line N", nil, nil),
		x(":noh", "clear search highlight", []string{"noh", "nohl", "nohlsearch"}, exNoHighlight),
		x(":help", "this cheat sheet", []string{"h", "help"}, exHelp),
	}
}

func rowByKeys(ctx modeSet, keys string) *row {
	for i := range table {
		r := &table[i]
		if r.Modes&ctx != 0 && r.Keys == keys && r.Kind != KindPrefix {
			return r
		}
	}
	panic("vim: no row " + keys)
}
