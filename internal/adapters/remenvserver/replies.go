package remenvserver

import "bytes"

func onlyReplies(b []byte) bool {
	if len(b) == 0 {
		return false
	}
	for len(b) > 0 {
		n := replyLen(b)
		if n == 0 {
			return false
		}
		b = b[n:]
	}
	return true
}

func replyLen(b []byte) int {
	if len(b) < 2 || b[0] != 0x1b {
		return 0
	}
	switch b[1] {
	case '[':
		return csiReplyLen(b)
	case ']', 'P', '_':
		for i := 2; i < len(b); i++ {
			if b[1] == ']' && b[i] == 0x07 {
				return i + 1
			}
			if b[i] == 0x1b && i+1 < len(b) && b[i+1] == '\\' {
				return i + 2
			}
		}
	}
	return 0
}

func csiReplyLen(b []byte) int {
	i := 2
	for i < len(b) && b[i] >= 0x30 && b[i] <= 0x3f {
		i++
	}
	params := b[2:i]
	for i < len(b) && b[i] >= 0x20 && b[i] <= 0x2f {
		i++
	}
	inter := b[2+len(params) : i]
	if i >= len(b) || b[i] < 0x40 || b[i] > 0x7e {
		return 0
	}
	private := len(params) > 0 && (params[0] == '?' || params[0] == '>')
	ok := false
	switch b[i] {
	case 'c':
		ok = private
	case 'R':
		ok = len(inter) == 0
	case 'n':
		ok = len(inter) == 0 && !bytes.ContainsAny(params, "<=")
	case 'y':
		ok = bytes.Equal(inter, []byte("$"))
	case 'u':
		ok = len(params) > 0 && params[0] == '?'
	case 't':
		ok = len(inter) == 0 && len(params) > 0
	case 'I', 'O':
		ok = len(params) == 0 && len(inter) == 0
	}
	if !ok {
		return 0
	}
	return i + 1
}
