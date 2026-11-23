package forge

import (
	"path/filepath"
	"strings"
)

var attachmentTypes = map[string]string{
	".png": "image/png", ".jpg": "image/jpeg", ".jpeg": "image/jpeg", ".gif": "image/gif",
	".webp": "image/webp", ".svg": "image/svg+xml",
	".mp4": "video/mp4", ".mov": "video/quicktime", ".webm": "video/webm",
}

func AttachmentType(path string) (contentType string, video, ok bool) {
	contentType, ok = attachmentTypes[strings.ToLower(filepath.Ext(path))]
	return contentType, strings.HasPrefix(contentType, "video/"), ok
}

func PlaceAttachments(body string, paths []string, urls map[string]string) string {
	for _, p := range paths {
		u, ok := urls[p]
		if !ok {
			continue
		}
		placed := false
		for _, name := range []string{"./" + p, p} {
			if strings.Contains(body, "]("+name+")") {
				body = strings.ReplaceAll(body, "]("+name+")", "]("+u+")")
				placed = true
			}
			lines := strings.Split(body, "\n")
			for i, l := range lines {
				if strings.TrimSpace(l) == name {
					lines[i] = u
					placed = true
				}
			}
			body = strings.Join(lines, "\n")
		}
		if placed {
			continue
		}
		if body = strings.TrimRight(body, "\n"); body != "" {
			body += "\n\n"
		}
		if _, video, _ := AttachmentType(p); video {
			body += u
		} else {
			body += "![" + filepath.Base(p) + "](" + u + ")"
		}
	}
	return body
}

func UnplaceAttachment(body, path string) string {
	for _, name := range []string{"./" + path, path} {
		from := 0
		for {
			at := strings.Index(body[from:], "]("+name+")")
			if at < 0 {
				break
			}
			end := from + at
			start := strings.LastIndex(body[:end], "![")
			if start < 0 || strings.ContainsAny(body[start+2:end], "[]") {
				from = end + 1
				continue
			}
			body = body[:start] + body[end+len("]("+name+")"):]
			from = start
		}
	}
	lines := strings.Split(body, "\n")
	out := lines[:0]
	for _, l := range lines {
		if t := strings.TrimSpace(l); t == path || t == "./"+path {
			continue
		}
		out = append(out, l)
	}
	body = strings.Join(out, "\n")
	for strings.Contains(body, "\n\n\n") {
		body = strings.ReplaceAll(body, "\n\n\n", "\n\n")
	}
	return strings.TrimRight(body, "\n ")
}

type AttachmentFile struct {
	Path  string
	Size  int64
	Video bool
	Err   string
}
