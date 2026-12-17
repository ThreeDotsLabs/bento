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
	"github.com/ThreeDotsLabs/bento/internal/forge"
)

const (
	AttachmentImageLimit     = 10 << 20
	AttachmentVideoPaidLimit = 100 << 20
)

func CheckAttachment(path string, size int64) error {
	_, video, ok := forge.AttachmentType(path)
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

func (c *Client) RepoID(ctx context.Context, repo forge.Repo) (int64, error) {
	if err := c.checkRepo(repo); err != nil {
		return 0, err
	}
	var out struct {
		ID int64 `json:"id"`
	}
	if _, err := c.REST(ctx, http.MethodGet, fmt.Sprintf("/repos/%s/%s", repo.Owner, repo.Name), nil, &out); err != nil {
		return 0, err
	}
	if out.ID == 0 {
		return 0, &forge.Error{Message: "no id for " + repo.String()}
	}
	return out.ID, nil
}

func (c *Client) UploadAttachment(fsys files.FS, ctx context.Context, repoID int64, path string) (string, error) {
	if c.Token == "" {
		return "", forge.ErrUnauthorized
	}
	contentType, _, ok := forge.AttachmentType(path)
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
		return "", forge.ErrUnauthorized
	case resp.StatusCode == http.StatusNotFound:
		return "", &forge.Error{Status: resp.StatusCode, Message: "attaching files needs write access to the repository"}
	case resp.StatusCode == http.StatusTooManyRequests:
		msg := "rate limited"
		if after := resp.Header.Get("Retry-After"); after != "" {
			msg += ", retry after " + after + " s"
		}
		return "", &forge.Error{Status: resp.StatusCode, Message: msg}
	case resp.StatusCode >= 400:
		if out.Message == "" {
			out.Message = strings.TrimSpace(string(raw))
		}
		return "", &forge.Error{Status: resp.StatusCode, Message: out.Message}
	case out.URL == "":
		return "", &forge.Error{Message: "GitHub returned no address for " + filepath.Base(path)}
	}
	return out.URL, nil
}

func (c *Client) UpdatePRBody(ctx context.Context, repo forge.Repo, number int, body string) error {
	if err := c.checkRepo(repo); err != nil {
		return err
	}
	_, err := c.REST(ctx, http.MethodPatch, fmt.Sprintf("/repos/%s/%s/pulls/%d", repo.Owner, repo.Name, number), map[string]any{"body": body}, nil)
	return err
}

func (c *Client) PRBody(ctx context.Context, repo forge.Repo, number int) (string, error) {
	if err := c.checkRepo(repo); err != nil {
		return "", err
	}
	var out struct {
		Body string `json:"body"`
	}
	_, err := c.REST(ctx, http.MethodGet, fmt.Sprintf("/repos/%s/%s/pulls/%d", repo.Owner, repo.Name, number), nil, &out)
	return out.Body, err
}
