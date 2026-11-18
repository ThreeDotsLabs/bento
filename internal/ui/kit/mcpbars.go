package kit

func CmpOr(a, b string) string {
	if a != "" {
		return a
	}
	return b
}
