package codeview

import "gioui.org/layout"

func listViewport(lp layout.Position, n, size int) (start, end float32) {
	if n == 0 || lp.Length <= 0 {
		return 0, 1
	}
	total := float32(lp.Length)
	row := total / float32(n)
	start = (float32(lp.First)*row + float32(lp.Offset)) / total
	end = start + float32(size)/total
	if lp.First == 0 && lp.Offset <= 0 {
		start = 0
	}
	if lp.First+lp.Count >= n && lp.OffsetLast >= 0 {
		end = 1
	}
	return min(max(start, 0), 1), min(max(end, 0), 1)
}
