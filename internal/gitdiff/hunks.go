package gitdiff

import "bytes"

func withHunks(old []byte, d FileDiff, chosen map[string]bool) []byte {
	lines := linesOf(old)
	var out []byte
	next := 0
	copyTo := func(n int) {
		for ; next < n && next < len(lines); next++ {
			out = append(out, lines[next]...)
		}
	}
	for _, h := range d.Hunks {
		if !chosen[h.ID] {
			continue
		}
		start := h.OldStart - 1
		if h.OldLines == 0 {
			start = h.OldStart
		}
		copyTo(start)
		for _, l := range h.Lines {
			switch l.Kind {
			case Context:
				copyTo(next + 1)
			case Removed:
				next++
			case AddedLine:
				out = append(out, l.Text...)
				if !l.NoNewline {
					out = append(out, '\n')
				}
			}
		}
	}
	copyTo(len(lines))
	return out
}

func linesOf(text []byte) [][]byte {
	var lines [][]byte
	for len(text) > 0 {
		i := bytes.IndexByte(text, '\n')
		if i < 0 {
			lines = append(lines, text)
			break
		}
		lines = append(lines, text[:i+1])
		text = text[i+1:]
	}
	return lines
}
