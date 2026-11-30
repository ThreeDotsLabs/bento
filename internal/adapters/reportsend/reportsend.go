package reportsend

import (
	"bytes"
	"compress/gzip"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"sync"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ThreeDotsLabs/bento/internal/analytics"
	"github.com/ThreeDotsLabs/bento/internal/analytics/reportpb"
	"github.com/ThreeDotsLabs/bento/internal/noio"
)

const Method = "/bento.reports.v1.ReportService/SendReport"

const (
	timeout = 10 * time.Second
	stall   = 5 * time.Second
)

type Sender struct {
	URL string

	h2, h1 *http.Client
	mu     sync.Mutex
	h1only bool
}

func New(url string) *Sender {
	return &Sender{URL: url, h2: client(true), h1: client(false)}
}

func client(h2 bool) *http.Client {
	t := http.DefaultTransport.(*http.Transport).Clone()
	t.Proxy = http.ProxyFromEnvironment
	t.Protocols = new(http.Protocols)
	t.Protocols.SetHTTP1(true)
	if h2 {
		t.Protocols.SetHTTP2(true)
		t.ResponseHeaderTimeout = stall
	}
	return &http.Client{Transport: t, Timeout: timeout}
}

func (s *Sender) Send(ctx context.Context, rep *reportpb.Report) error {
	noio.Check("http reports")
	body, err := proto.Marshal(&reportpb.SendReportRequest{Report: rep})
	if err != nil {
		return err
	}
	body, gzipped := smaller(body)
	s.mu.Lock()
	h1only := s.h1only
	s.mu.Unlock()
	if !h1only {
		err := s.post(ctx, s.h2, body, gzipped)
		if !stalled(err) {
			return err
		}
		s.mu.Lock()
		s.h1only = true
		s.mu.Unlock()
	}
	return s.post(ctx, s.h1, body, gzipped)
}

func (s *Sender) post(ctx context.Context, c *http.Client, body []byte, gzipped bool) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.URL+Method, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/proto")
	req.Header.Set("Connect-Protocol-Version", "1")
	req.Header.Set("User-Agent", "bento")
	if gzipped {
		req.Header.Set("Content-Encoding", "gzip")
	}
	resp, err := c.Do(req)
	if err != nil {
		return fmt.Errorf("%w: %w", analytics.ErrTryLater, err)
	}
	defer resp.Body.Close()
	io.Copy(io.Discard, io.LimitReader(resp.Body, 64<<10))
	switch resp.StatusCode {
	case http.StatusOK:
		return nil
	case http.StatusRequestTimeout, http.StatusTooEarly, http.StatusTooManyRequests,
		http.StatusInternalServerError, http.StatusBadGateway, http.StatusServiceUnavailable, http.StatusGatewayTimeout:
		return fmt.Errorf("%w: the server answered %s", analytics.ErrTryLater, resp.Status)
	}
	return fmt.Errorf("the server refused the report: %s", resp.Status)
}

func stalled(err error) bool {
	var timeout interface{ Timeout() bool }
	return errors.As(err, &timeout) && timeout.Timeout()
}

func smaller(body []byte) ([]byte, bool) {
	var b bytes.Buffer
	w := gzip.NewWriter(&b)
	w.Write(body)
	w.Close()
	if b.Len() >= len(body) {
		return body, false
	}
	return b.Bytes(), true
}
