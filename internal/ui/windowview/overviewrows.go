package windowview

import "github.com/ThreeDotsLabs/bento/internal/term"

const (
	ovBoxFoot = 6
	ovBoxRows = 12
	ovRuleMin = 10
)

func TileRows(snap term.Snapshot, agent bool, fit int) (from, n int) {
	if fit <= 0 || snap.Rows == 0 || snap.Cols == 0 {
		return 0, 0
	}
	end := lastWrittenRow(snap)
	if agent {
		end = aboveInputBox(snap, end)
	}
	from = max(0, end+1-fit)
	return from, end + 1 - from
}

func lastWrittenRow(snap term.Snapshot) int {
	end := 0
	if snap.CursorVisible {
		end = min(snap.CursorRow, snap.Rows-1)
	}
	for row := snap.Rows - 1; row > end; row-- {
		if !blankRow(snap, row) {
			return row
		}
	}
	return end
}

func aboveInputBox(snap term.Snapshot, end int) int {
	bottom := ruleAbove(snap, end, ovBoxFoot)
	if bottom < 0 {
		return end
	}
	top := ruleAbove(snap, bottom-1, ovBoxRows-1)
	if top < 0 || top+1 == bottom || !promptRow(snap, top+1) {
		return end
	}
	for row := top - 1; row >= 0; row-- {
		if !blankRow(snap, row) {
			return row
		}
	}
	return end
}

func ruleAbove(snap term.Snapshot, from, reach int) int {
	for row := from; row >= max(0, from-reach); row-- {
		if ruleRow(snap, row) {
			return row
		}
	}
	return -1
}

func ruleRow(snap term.Snapshot, row int) bool {
	cells := snap.Cells[row*snap.Cols : (row+1)*snap.Cols]
	switch cells[0].Text {
	case "─", "╭", "╰":
	default:
		return false
	}
	n := 0
	for i := range cells {
		switch cells[i].Text {
		case "─":
			n++
		case "", " ", "╭", "╮", "╰", "╯":
		default:
			return false
		}
	}
	return n >= ovRuleMin
}

func promptRow(snap term.Snapshot, row int) bool {
	for _, c := range snap.Cells[row*snap.Cols : (row+1)*snap.Cols] {
		switch c.Text {
		case "", " ", "│":
			continue
		case "❯", ">":
			return true
		}
		return false
	}
	return false
}

func blankRow(snap term.Snapshot, row int) bool {
	for _, c := range snap.Cells[row*snap.Cols : (row+1)*snap.Cols] {
		if c.Text != "" && c.Text != " " {
			return false
		}
	}
	return true
}
