package term

import (
	"strconv"
	"unicode"
)

type repaintScan int

const (
	repaintNone repaintScan = iota
	repaintStart
	repaintOther
)

const minDuplicate = 24

func scanRepaint(p []byte, rows int) repaintScan {
	home, row, col := false, 0, 0
	erased := make([]bool, rows)
	left := rows
	erase := func() {
		if home && col == 0 && row >= 0 && row < rows && !erased[row] {
			erased[row] = true
			left--
		}
	}
	for i := 0; i < len(p); i++ {
		b := p[i]
		switch {
		case b == 0x1b:
			if i+1 >= len(p) {
				return repaintNone
			}
			switch p[i+1] {
			case '[':
				j := i + 2
				for j < len(p) && (p[j] < 0x40 || p[j] > 0x7e) {
					j++
				}
				if j >= len(p) {
					return repaintNone
				}
				params, final := string(p[i+2:j]), p[j]
				i = j
				private := len(params) > 0 && (params[0] == '?' || params[0] == '>' || params[0] == '<' || params[0] == '=')
				if private {
					continue
				}
				n := csiArg(params, 0, 1)
				switch final {
				case 'H', 'f':
					r, c := csiArg(params, 0, 1), csiArg(params, 1, 1)
					if r == 1 && c == 1 {
						home = true
					}
					row, col = r-1, c-1
				case 'A':
					row -= n
				case 'B', 'e':
					row += n
				case 'E':
					row, col = row+n, 0
				case 'F':
					row, col = row-n, 0
				case 'd':
					row = n - 1
				case 'G', '`':
					col = n - 1
				case 'C', 'a':
					col += n
				case 'D':
					col = max(col-n, 0)
				case 'K':
					mode := csiArg(params, 0, 0)
					if !home || mode == 1 || (mode == 0 && col != 0) {
						return repaintOther
					}
					saved := col
					col = 0
					erase()
					col = saved
				case 'J':
					if csiArg(params, 0, 0) == 0 && home && row == 0 && col == 0 {
						return repaintStart
					}
					return repaintOther
				case 'm', 'r', 's', 'u', 't', 'n', 'c', 'q', 'p', 'h', 'l', 'g', 'x':
				default:
					return repaintOther
				}
				if home && left == 0 {
					return repaintStart
				}
			case ']', 'P', '_', '^', 'X':
				j := i + 2
				for j < len(p) && p[j] != 0x07 && !(p[j] == 0x1b && j+1 < len(p) && p[j+1] == '\\') {
					j++
				}
				if j >= len(p) {
					return repaintNone
				}
				if p[j] == 0x1b {
					j++
				}
				i = j
			case '(', ')', '*', '+', '#', '%', ' ':
				i += 2
			case '7', '8', '=', '>', '\\':
				i++
			default:
				return repaintOther
			}
		case b == '\r':
			col = 0
		case b == '\n' || b == '\v' || b == '\f':
			if !home || row >= rows-1 {
				return repaintOther
			}
			row++
		case b == '\b':
			col = max(col-1, 0)
		case b < 0x20 || b == 0x7f:
		default:
			return repaintOther
		}
	}
	return repaintNone
}

func csiArg(params string, i, def int) int {
	start, k := 0, 0
	for j := 0; j <= len(params); j++ {
		if j < len(params) && params[j] != ';' && params[j] != ':' {
			continue
		}
		if k == i {
			n, err := strconv.Atoi(params[start:j])
			if err != nil || n == 0 {
				return def
			}
			return n
		}
		k++
		start = j + 1
	}
	return def
}

type letter struct {
	r        rune
	row, idx int
}

func letters(rows []string) []letter {
	var out []letter
	for y, line := range rows {
		idx := 0
		for _, r := range line {
			if unicode.IsSpace(r) {
				continue
			}
			out = append(out, letter{r: r, row: y, idx: idx})
			idx++
		}
	}
	return out
}

func duplicateTail(hist, drawn []string, least int) (row, keep int, ok bool) {
	h := letters(hist)
	pat := letters(drawn)
	if len(h) == 0 || len(pat) == 0 {
		return 0, 0, false
	}
	if j := overlap(h, pat); j >= least {
		first := h[len(h)-j]
		return first.row, first.idx, true
	}
	if len(pat) < anchorHead {
		return 0, 0, false
	}
	q := lastIndex(h, pat[:anchorHead])
	if q < 0 {
		return 0, 0, false
	}
	if tail := h[max(q+anchorHead, len(h)-anchorTail):]; len(tail) > 0 && lastIndex(pat, tail) < 0 {
		return 0, 0, false
	}
	return h[q].row, h[q].idx, true
}

const (
	anchorHead = 160
	anchorTail = 48
)

func overlap(h, pat []letter) int {
	fail := failure(pat)
	j := 0
	for _, l := range h {
		if j == len(pat) {
			j = fail[j-1]
		}
		for j > 0 && l.r != pat[j].r {
			j = fail[j-1]
		}
		if l.r == pat[j].r {
			j++
		}
	}
	return j
}

func lastIndex(h, pat []letter) int {
	if len(pat) == 0 || len(pat) > len(h) {
		return -1
	}
	fail := failure(pat)
	last := -1
	j := 0
	for i, l := range h {
		for j > 0 && l.r != pat[j].r {
			j = fail[j-1]
		}
		if l.r == pat[j].r {
			j++
		}
		if j == len(pat) {
			last = i - len(pat) + 1
			j = fail[j-1]
		}
	}
	return last
}

func failure(pat []letter) []int {
	fail := make([]int, len(pat))
	for i, k := 1, 0; i < len(pat); i++ {
		for k > 0 && pat[i].r != pat[k].r {
			k = fail[k-1]
		}
		if pat[i].r == pat[k].r {
			k++
		}
		fail[i] = k
	}
	return fail
}
