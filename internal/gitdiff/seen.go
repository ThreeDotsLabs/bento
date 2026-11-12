package gitdiff

import (
	"crypto/sha1"
	"encoding/hex"
	"io"
	"strconv"
)

func ContentKey(old, new string) string {
	if old == "" && new == "" {
		return ""
	}
	return key16("b", old, new)
}

func DiffKey(hash string) string {
	if hash == "" {
		return ""
	}
	return key16("d", hash)
}

func RangeKey(from, to, path string) string {
	if to == "" {
		return ""
	}
	return key16("r", from, to, path)
}

func ChangeKeys(d FileDiff) []string {
	var keys []string
	var count map[string]int
	sum := sha1.New()
	var buf [sha1.Size]byte
	for _, h := range d.Hunks {
		for i := 0; i < len(h.Lines); {
			if h.Lines[i].Kind == Context {
				i++
				continue
			}
			from := i
			for i < len(h.Lines) && h.Lines[i].Kind == Removed {
				i++
			}
			for i < len(h.Lines) && h.Lines[i].Kind == AddedLine {
				i++
			}
			sum.Reset()
			for _, l := range h.Lines[from:i] {
				mark := byte('0' + l.Kind)
				if l.NoNewline {
					mark += 8
				}
				sum.Write([]byte{mark})
				io.WriteString(sum, l.Text)
				sum.Write([]byte{'\n'})
			}
			k := hex.EncodeToString(sum.Sum(buf[:0]))[:16]
			if count == nil {
				count = map[string]int{}
			}
			n := count[k]
			count[k] = n + 1
			if n > 0 {
				k = key16("n", k, strconv.Itoa(n))
			}
			keys = append(keys, k)
		}
	}
	return keys
}

func key16(parts ...string) string {
	sum := sha1.New()
	for _, p := range parts {
		io.WriteString(sum, p)
		sum.Write([]byte{0})
	}
	var buf [sha1.Size]byte
	return hex.EncodeToString(sum.Sum(buf[:0]))[:16]
}
