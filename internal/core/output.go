package core

import (
	"fmt"
	"strings"
)

const MaxKeptOutput = 256 << 10

func KeepOutput(out string) string {
	if len(out) <= MaxKeptOutput {
		return out
	}
	cut := len(out) - MaxKeptOutput
	if i := strings.IndexByte(out[cut:], '\n'); i >= 0 {
		cut += i + 1
	}
	return OutputCutLine(cut) + "\n" + out[cut:]
}

func OutputCutLine(n int) string {
	return "… the first " + bytesInWords(n) + " aren't kept"
}

func bytesInWords(n int) string {
	switch {
	case n < 1<<10:
		return fmt.Sprintf("%d bytes", n)
	case n < 1<<20:
		return fmt.Sprintf("%d KB", n>>10)
	}
	return strings.TrimSuffix(fmt.Sprintf("%.1f", float64(n)/(1<<20)), ".0") + " MB"
}

func keepNoticeOutput(n Notice) Notice {
	if n.Progress == nil || len(n.Progress.Output) <= MaxKeptOutput {
		return n
	}
	p := *n.Progress
	p.Output = KeepOutput(p.Output)
	n.Progress = &p
	return n
}
