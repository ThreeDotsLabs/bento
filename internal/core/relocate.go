package core

const ContextLines = 3

type NumberedLine struct {
	No   int
	Text string
}

func RelocateThread(lines []string, t Thread) (start int, found bool) {
	if len(t.Quote) == 0 {
		if t.Start >= 1 && t.Start <= len(lines) {
			return t.Start, true
		}
		return 0, false
	}
	at := t.Start - 1
	if at >= 0 && at+len(t.Quote) <= len(lines) {
		same := true
		for i, q := range t.Quote {
			if lines[at+i] != q {
				same = false
				break
			}
		}
		if same {
			return t.Start, true
		}
	}
	numbered := make([]NumberedLine, len(lines))
	for i, l := range lines {
		numbered[i] = NumberedLine{No: i + 1, Text: l}
	}
	return PlaceThread(numbered, t)
}

func PlaceThread(lines []NumberedLine, t Thread) (start int, found bool) {
	if len(t.Quote) == 0 {
		for _, l := range lines {
			if l.No == t.Start {
				return t.Start, true
			}
		}
		return 0, false
	}
	bestScore, bestDist := -1, 0
	for i := 0; i+len(t.Quote) <= len(lines); i++ {
		if lines[i].Text != t.Quote[0] || !quoteAt(lines, i, t.Quote) {
			continue
		}
		score := neighbours(lines, i, len(t.Quote), t)
		dist := lines[i].No - t.Start
		if dist < 0 {
			dist = -dist
		}
		if score > bestScore || score == bestScore && dist < bestDist {
			bestScore, bestDist, start, found = score, dist, lines[i].No, true
		}
	}
	return start, found
}

func quoteAt(lines []NumberedLine, i int, quote []string) bool {
	for j, q := range quote {
		if lines[i+j].Text != q || lines[i+j].No != lines[i].No+j {
			return false
		}
	}
	return true
}

func neighbours(lines []NumberedLine, i, n int, t Thread) int {
	score := 0
	for k := 1; k <= len(t.Before); k++ {
		j := i - k
		if j < 0 || lines[j].No != lines[i].No-k || lines[j].Text != t.Before[len(t.Before)-k] {
			break
		}
		score++
	}
	last := i + n - 1
	for k := 1; k <= len(t.After); k++ {
		j := last + k
		if j >= len(lines) || lines[j].No != lines[last].No+k || lines[j].Text != t.After[k-1] {
			break
		}
		score++
	}
	return score
}
