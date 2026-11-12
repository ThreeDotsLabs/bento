package lsp

import (
	"net/url"
	"path/filepath"
	"unicode/utf8"
)

func ToUTF16(line string, runeCol int) int {
	n, runes := 0, 0
	for _, r := range line {
		if runes >= runeCol {
			break
		}
		n += utf16Len(r)
		runes++
	}
	return n
}

func FromUTF16(line string, utf16Col int) int {
	n, runes := 0, 0
	for _, r := range line {
		w := utf16Len(r)
		if n+w > utf16Col {
			break
		}
		n += w
		runes++
	}
	return runes
}

func ByteToUTF16(line string, off int) int {
	n := 0
	for i, r := range line {
		if i >= off {
			break
		}
		n += utf16Len(r)
	}
	return n
}

func UTF16ToByte(line string, utf16Col int) int {
	n := 0
	for i, r := range line {
		w := utf16Len(r)
		if n+w > utf16Col {
			return i
		}
		n += w
	}
	return len(line)
}

func utf16Len(r rune) int {
	if r >= 0x10000 && r <= utf8.MaxRune {
		return 2
	}
	return 1
}

func URI(path string) string {
	u := url.URL{Scheme: "file", Path: filepath.ToSlash(path)}
	return u.String()
}

func Path(uri string) string {
	u, err := url.Parse(uri)
	if err != nil || u.Scheme != "file" {
		return ""
	}
	return filepath.FromSlash(u.Path)
}
