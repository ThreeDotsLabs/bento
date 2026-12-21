package changelog

import (
	"strings"
)

const (
	TrailerKey     = "Changelog"
	TrailerShotKey = "Changelog-shot"
)

func Trailers(message string) []Line {
	var out []Line
	var cur *Line
	flush := func() {
		if cur != nil && cur.Headline != "" {
			out = append(out, *cur)
		}
		cur = nil
	}
	for _, raw := range strings.Split(strings.ReplaceAll(message, "\r\n", "\n"), "\n") {
		if cur != nil && raw != "" && (raw[0] == ' ' || raw[0] == '\t') {
			cur.Detail = strings.TrimSpace(cur.Detail + " " + strings.TrimSpace(raw))
			continue
		}
		key, value, ok := strings.Cut(raw, ":")
		if !ok {
			flush()
			continue
		}
		value = strings.TrimSpace(value)
		switch strings.TrimSpace(key) {
		case TrailerKey:
			flush()
			kind, headline, ok := strings.Cut(value, ":")
			kind = strings.TrimSpace(kind)
			if !ok || !isKind(kind) {
				continue
			}
			cur = &Line{Kind: kind, Headline: strings.TrimSpace(headline)}
		case TrailerShotKey:
			if cur == nil {
				continue
			}
			if s, err := parseShot(value); err == nil {
				cur.Shot = &s
			}
			flush()
		default:
			flush()
		}
	}
	flush()
	return out
}

func Pending(messages []string) Release {
	var r Release
	for _, m := range messages {
		for _, l := range Trailers(m) {
			r.add(l.Kind, l)
		}
	}
	return r
}

func TrailerProblems(message string) []string {
	var out []string
	open := false
	for _, raw := range strings.Split(strings.ReplaceAll(message, "\r\n", "\n"), "\n") {
		if open && raw != "" && (raw[0] == ' ' || raw[0] == '\t') {
			continue
		}
		key, value, ok := strings.Cut(raw, ":")
		value = strings.TrimSpace(value)
		switch {
		case ok && strings.TrimSpace(key) == TrailerKey:
			kind, headline, ok := strings.Cut(value, ":")
			switch {
			case !ok || !isKind(strings.TrimSpace(kind)):
				out = append(out, "the kind must be New, Changed or Fixed: "+strings.TrimSpace(raw))
				open = false
			case strings.TrimSpace(headline) == "":
				out = append(out, "an empty headline: "+strings.TrimSpace(raw))
				open = false
			default:
				open = true
			}
		case ok && strings.TrimSpace(key) == TrailerShotKey:
			if !open {
				out = append(out, "a shot under no Changelog line: "+strings.TrimSpace(raw))
			} else if _, err := parseShot(value); err != nil {
				out = append(out, err.Error())
			}
			open = false
		default:
			open = false
		}
	}
	return out
}
