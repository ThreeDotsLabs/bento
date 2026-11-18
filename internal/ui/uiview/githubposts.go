package uiview

import "strconv"

func PostNumber(n int) string {
	if n <= 0 {
		return ""
	}
	return "#" + strconv.Itoa(n)
}
