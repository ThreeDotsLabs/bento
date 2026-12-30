package forge

import (
	"context"
	"io"
	"net/http"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/httppool"
)

func Exchange(c *http.Client, req *http.Request, limit int64) (resp *http.Response, raw []byte, err error) {
	resp, raw, err = exchange(c, req, limit)
	if err == nil || !httppool.Lost(err) || !isRead(req) || req.Context().Err() != nil {
		return resp, raw, err
	}
	again := req.Clone(req.Context())
	if req.GetBody != nil {
		body, berr := req.GetBody()
		if berr != nil {
			return resp, raw, err
		}
		again.Body = body
	}
	return exchange(c, again, limit)
}

func exchange(c *http.Client, req *http.Request, limit int64) (*http.Response, []byte, error) {
	resp, err := c.Do(req)
	if err != nil {
		return nil, nil, err
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, limit))
	return resp, raw, err
}

type readKey struct{}

func ReadsOnly(req *http.Request, query string) *http.Request {
	if !strings.HasPrefix(strings.TrimSpace(query), "query") {
		return req
	}
	return req.WithContext(context.WithValue(req.Context(), readKey{}, true))
}

func isRead(req *http.Request) bool {
	return req.Method == http.MethodGet || req.Context().Value(readKey{}) != nil
}
