package github

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/files"
)

const (
	AttachmentImageLimit     = 10 << 20
	AttachmentVideoPaidLimit = 100 << 20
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

func CheckAttachment(path string, size int64) error {
	_, video, ok := AttachmentType(path)
	switch {
	case !ok:
		return fmt.Errorf("%s: GitHub takes PNG, JPEG, GIF, WebP, SVG, MP4, MOV and WebM", filepath.Base(path))
	case video && size > AttachmentVideoPaidLimit:
		return fmt.Errorf("%s is %s: GitHub takes videos up to 100 MB", filepath.Base(path), megabytes(size))
	case !video && size > AttachmentImageLimit:
		return fmt.Errorf("%s is %s: GitHub takes images up to 10 MB", filepath.Base(path), megabytes(size))
	}
	return nil
}

func megabytes(n int64) string { return strconv.FormatInt((n+(1<<20)/2)>>20, 10) + " MB" }

func (c *Client) uploads() string {
	if c.Uploads != "" {
		return strings.TrimSuffix(c.Uploads, "/")
	}
	return "https://uploads.github.com"
}

func (c *Client) RepoID(ctx context.Context, repo Repo) (int64, error) {
	var out struct {
		ID int64 `json:"id"`
	}
	if _, err := c.REST(ctx, http.MethodGet, fmt.Sprintf("/repos/%s/%s", repo.Owner, repo.Name), nil, &out); err != nil {
		return 0, err
	}
	if out.ID == 0 {
		return 0, &Error{Message: "no id for " + repo.String()}
	}
	return out.ID, nil
}

func (c *Client) UploadAttachment(fsys files.FS, ctx context.Context, repoID int64, path string) (string, error) {
	if c.Token == "" {
		return "", ErrUnauthorized
	}
	contentType, _, ok := AttachmentType(path)
	if !ok {
		return "", CheckAttachment(path, 0)
	}
	f, err := fsys.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return "", err
	}
	q := url.Values{"name": {filepath.Base(path)}, "content_type": {contentType}, "repository_id": {strconv.FormatInt(repoID, 10)}}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.uploads()+"/user-attachments/assets?"+q.Encode(), f)
	if err != nil {
		return "", err
	}
	req.ContentLength = info.Size()
	req.Header.Set("Authorization", "Bearer "+c.Token)
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("Content-Type", "application/octet-stream")
	hc := *c.http()
	hc.Timeout = 0
	resp, err := hc.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	var out struct {
		URL     string `json:"url"`
		Message string `json:"message"`
	}
	_ = json.Unmarshal(raw, &out)
	switch {
	case resp.StatusCode == http.StatusUnauthorized:
		return "", ErrUnauthorized
	case resp.StatusCode == http.StatusNotFound:
		return "", &Error{Status: resp.StatusCode, Message: "attaching files needs write access to the repository"}
	case resp.StatusCode == http.StatusTooManyRequests:
		msg := "rate limited"
		if after := resp.Header.Get("Retry-After"); after != "" {
			msg += ", retry after " + after + " s"
		}
		return "", &Error{Status: resp.StatusCode, Message: msg}
	case resp.StatusCode >= 400:
		if out.Message == "" {
			out.Message = strings.TrimSpace(string(raw))
		}
		return "", &Error{Status: resp.StatusCode, Message: out.Message}
	case out.URL == "":
		return "", &Error{Message: "GitHub returned no address for " + filepath.Base(path)}
	}
	return out.URL, nil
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

func (c *Client) UpdatePRBody(ctx context.Context, repo Repo, number int, body string) error {
	_, err := c.REST(ctx, http.MethodPatch, fmt.Sprintf("/repos/%s/%s/pulls/%d", repo.Owner, repo.Name, number), map[string]any{"body": body}, nil)
	return err
}

func (c *Client) PRBody(ctx context.Context, repo Repo, number int) (string, error) {
	var out struct {
		Body string `json:"body"`
	}
	_, err := c.REST(ctx, http.MethodGet, fmt.Sprintf("/repos/%s/%s/pulls/%d", repo.Owner, repo.Name, number), nil, &out)
	return out.Body, err
}

type AttachmentFile struct {
	Path  string
	Size  int64
	Video bool
	Err   string
}
