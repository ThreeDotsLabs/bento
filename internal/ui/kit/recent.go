package kit

func ScrollToShow(first, selected, rows, n int) int {
	if selected < first {
		first = selected
	}
	if selected >= first+rows {
		first = selected - rows + 1
	}
	return max(0, min(first, n-rows))
}
