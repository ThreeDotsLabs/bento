package release

import (
	"archive/tar"
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/said"
)

func Get(ctx context.Context, client *http.Client, u string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "bento")
	resp, err := client.Do(req)
	if err != nil {
		return nil, Unreached{Host: hostOf(u), Err: err}
	}
	if resp.StatusCode != http.StatusOK {
		defer resp.Body.Close()
		return nil, Read(resp)
	}
	return resp, nil
}

type Refused struct {
	Host    string
	Status  string
	Message string
	Reset   time.Time
}

func Read(resp *http.Response) Refused {
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
	r := Refused{Status: resp.Status, Message: message(body)}
	if resp.Request != nil && resp.Request.URL != nil {
		r.Host = resp.Request.URL.Hostname()
	}
	if s := resp.Header.Get("X-RateLimit-Reset"); s != "" && resp.Header.Get("X-RateLimit-Remaining") == "0" {
		if sec, err := strconv.ParseInt(s, 10, 64); err == nil {
			r.Reset = time.Unix(sec, 0)
		}
	}
	return r
}

func (r Refused) Error() string { return r.Said() }

func (r Refused) Said() string {
	s := hostName(r.Host) + " said: "
	if r.Message != "" {
		s += r.Message + " (" + r.Status + ")"
	} else {
		s += r.Status
	}
	if !r.Reset.IsZero() {
		s += ". The limit resets at " + r.Reset.Local().Format("15:04") + "."
	}
	return s
}

type Unreached struct {
	Host string
	Err  error
}

func (u Unreached) Error() string { return u.Said() }

func (u Unreached) Unwrap() error { return u.Err }

func (u Unreached) Said() string {
	return u.Host + " couldn't be reached: " + said.Of(u.Err) + "."
}

func message(body []byte) string {
	var m struct {
		Message string `json:"message"`
		Error   any    `json:"error"`
	}
	if json.Unmarshal(body, &m) == nil {
		if m.Message != "" {
			return strings.TrimSpace(m.Message)
		}
		if e, ok := m.Error.(string); ok && e != "" {
			return strings.TrimSpace(e)
		}
	}
	if strings.HasPrefix(strings.TrimSpace(string(body)), "<") {
		return ""
	}
	line := said.Why(string(body))
	if len(line) > 300 {
		line = line[:300] + "…"
	}
	return line
}

func hostOf(u string) string {
	p, err := url.Parse(u)
	if err != nil {
		return u
	}
	return p.Hostname()
}

func hostName(host string) string {
	switch {
	case host == "github.com" || strings.HasSuffix(host, ".github.com") || strings.HasSuffix(host, ".githubusercontent.com"):
		return "GitHub"
	case host == "":
		return "The server"
	}
	return host
}

func NotKept(what string, err error) error {
	if err == nil {
		return nil
	}
	why := err
	for next := errors.Unwrap(why); next != nil; next = errors.Unwrap(why) {
		why = next
	}
	return notKept{text: "bento couldn't keep " + what + " in its cache (" + strings.TrimSuffix(said.Of(why), ".") + ").", err: err}
}

func NotDownloaded(what string, err error) error {
	if err == nil {
		return nil
	}
	return notKept{text: "bento couldn't download " + what + " (" + strings.TrimSuffix(said.Of(err), ".") + ").", err: err}
}

func NotUnpacked(what string, err error) error {
	if err == nil {
		return nil
	}
	return notKept{text: "bento couldn't unpack " + what + " (" + unpackWords(err) + ").", err: err}
}

func NotRead(what string, err error) error {
	if err == nil {
		return nil
	}
	return notKept{text: "bento couldn't read " + what + " (" + strings.TrimSuffix(said.Of(err), ".") + ").", err: err}
}

func NoChecksum(what, platform string) error {
	return notKept{text: what + "'s release has no checksummed build for " + platform + ", so bento didn't download it."}
}

var ErrTooBig = errors.New("its archive is over 512 MB")

func unpackWords(err error) string {
	switch {
	case errors.Is(err, gzip.ErrHeader):
		return "it isn't a gzip archive"
	case errors.Is(err, gzip.ErrChecksum):
		return "its gzip checksum doesn't match"
	case errors.Is(err, tar.ErrHeader):
		return "its tar archive doesn't read"
	case errors.Is(err, io.ErrUnexpectedEOF), errors.Is(err, io.EOF):
		return "the archive ends early"
	}
	return strings.TrimSuffix(said.Of(err), ".")
}

func Downloaded(what string, err error) error {
	var file *fs.PathError
	if errors.As(err, &file) {
		return NotKept(what, err)
	}
	return NotDownloaded(what, err)
}

func Unpacked(what string, err error) error {
	var file *fs.PathError
	if errors.As(err, &file) {
		return NotKept(what, err)
	}
	return NotUnpacked(what, err)
}

type notKept struct {
	text string
	err  error
}

func (e notKept) Error() string { return e.text }

func (e notKept) Unwrap() error { return e.err }
