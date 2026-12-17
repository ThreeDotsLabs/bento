package gitlab

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"path/filepath"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/files"
	"github.com/ThreeDotsLabs/bento/internal/forge"
)

func CheckAttachment(path string, _ int64) error {
	if _, _, ok := forge.AttachmentType(path); !ok {
		return fmt.Errorf("%s: bento attaches PNG, JPEG, GIF, WebP, SVG, MP4, MOV and WebM", filepath.Base(path))
	}
	return nil
}

func (c *Client) UploadAttachment(fsys files.FS, ctx context.Context, repoID int64, path string) (string, error) {
	if c.token() == "" {
		return "", notSignedIn(false)
	}
	contentType, _, ok := forge.AttachmentType(path)
	if !ok {
		return "", fmt.Errorf("%s: bento attaches PNG, JPEG, GIF, WebP, SVG, MP4, MOV and WebM", filepath.Base(path))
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
	var head, tail bytes.Buffer
	form := multipart.NewWriter(&head)
	h := textproto.MIMEHeader{}
	h.Set("Content-Disposition", fmt.Sprintf(`form-data; name="file"; filename=%q`, filepath.Base(path)))
	h.Set("Content-Type", contentType)
	if _, err := form.CreatePart(h); err != nil {
		return "", err
	}
	end := multipart.NewWriter(&tail)
	if err := end.SetBoundary(form.Boundary()); err != nil {
		return "", err
	}
	if err := end.Close(); err != nil {
		return "", err
	}
	body := io.MultiReader(bytes.NewReader(head.Bytes()), f, bytes.NewReader(tail.Bytes()))
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, fmt.Sprintf("%s/api/v4/projects/%d/uploads", c.base(), repoID), body)
	if err != nil {
		return "", err
	}
	req.ContentLength = int64(head.Len()) + info.Size() + int64(tail.Len())
	req.Header.Set("Content-Type", form.FormDataContentType())
	c.authorize(req)
	req.Header.Set("Accept", "application/json")
	hc := *c.http()
	hc.Timeout = 0
	resp, err := hc.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	switch {
	case resp.StatusCode == http.StatusUnauthorized:
		return "", notSignedIn(true)
	case resp.StatusCode == http.StatusRequestEntityTooLarge:
		return "", &forge.Error{Host: "GitLab", Status: resp.StatusCode, Message: filepath.Base(path) + " is larger than GitLab takes"}
	case resp.StatusCode >= 400:
		return "", &forge.Error{Host: "GitLab", Status: resp.StatusCode, Message: messageOf(raw, resp.StatusCode)}
	}
	var out struct {
		URL      string `json:"url"`
		FullPath string `json:"full_path"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return "", fmt.Errorf("GitLab's answer to the upload: %w", err)
	}
	switch {
	case strings.HasPrefix(out.FullPath, "/"):
		return c.origin() + out.FullPath, nil
	case strings.HasPrefix(out.URL, "/"):
		p, err := c.projectByID(ctx, repoID)
		if err != nil {
			return "", err
		}
		return strings.TrimSuffix(p.WebURL, "/") + out.URL, nil
	}
	return "", &forge.Error{Host: "GitLab", Message: "GitLab returned no address for " + filepath.Base(path)}
}
