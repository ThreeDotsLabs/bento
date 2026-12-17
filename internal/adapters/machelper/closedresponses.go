package machelper

import (
	"bufio"
	"bytes"
	"cmp"
	"fmt"
	"io"
	"net"
	"net/http"
	"strconv"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/helper"
	"github.com/ThreeDotsLabs/bento/internal/modelroute"
	"github.com/ThreeDotsLabs/bento/internal/said"
)

var responsesClient = &http.Client{
	Transport:     &http.Transport{Proxy: nil, ForceAttemptHTTP2: true, ResponseHeaderTimeout: 10 * time.Minute},
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
}

func (r *relay) serveResponses(c net.Conn, br *bufio.Reader, path string, k helper.KeptKey) {
	ctx, done := r.answering(c)
	defer done()
	defer c.Close()
	refuse := func(code int, ctype string, b []byte) {
		_, _ = fmt.Fprintf(c, "HTTP/1.1 %d %s\r\nContent-Type: %s\r\nContent-Length: %d\r\nConnection: close\r\n\r\n%s", code, http.StatusText(code), ctype, len(b), b)
	}
	refuseJSON := func(code int, kind, msg string) {
		refuse(code, "application/json", modelroute.ResponsesRefusal(kind, msg))
	}
	req, err := http.ReadRequest(br)
	if err != nil {
		refuseJSON(http.StatusBadRequest, "invalid_request_error", "Bento's daemon couldn't read this request")
		return
	}
	if !modelroute.ResponsesCall(req.Method, path) {
		refuseJSON(http.StatusForbidden, "permission_error", "bento passes only model requests, not "+req.Method+" "+path)
		return
	}
	body, err := io.ReadAll(io.LimitReader(req.Body, maxModelBody+1))
	if err != nil || len(body) > maxModelBody {
		refuseJSON(http.StatusRequestEntityTooLarge, "invalid_request_error", "the model request exceeds bento's request limit")
		return
	}
	if req.Method == http.MethodPost {
		if body, err = modelroute.ResponsesBody(k.Model, nil, body); err != nil {
			refuseJSON(http.StatusBadRequest, "invalid_request_error", err.Error())
			return
		}
	}
	send := http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		out, err := modelroute.ResponsesOutgoing(req.Context(), req, k.Base, path, body, k.Key, k.AccountID)
		if err != nil {
			refuseIn(w, http.StatusBadGateway, "application/json", modelroute.ResponsesRefusal("server_error", "Bento's daemon couldn't send the request on"))
			return
		}
		resp, err := againOn401{r: r, k: k, base: responsesClient.Transport, put: putGatewayKey}.RoundTrip(out)
		if err != nil {
			refuseIn(w, http.StatusBadGateway, "application/json", modelroute.ResponsesRefusal("server_error", "Bento's daemon couldn't reach "+cmp.Or(k.Service, hostOf(k.Base))+": "+said.Of(err)))
			return
		}
		defer resp.Body.Close()
		if resp.StatusCode == http.StatusUnauthorized {
			said, _ := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
			refuseIn(w, http.StatusUnauthorized, "text/plain; charset=utf-8", []byte(modelroute.KeyRefused(k.Name, k.Service, modelroute.Theirs(said))))
			return
		}
		answerWith(w, resp)
	})
	req.Body = io.NopCloser(bytes.NewReader(body))
	req.URL.Path, req.URL.RawPath = path, ""
	r.counted(k, true, send).ServeHTTP(&connWriter{c: c}, req.WithContext(ctx))
}

func refuseIn(w http.ResponseWriter, code int, ctype string, b []byte) {
	w.Header().Set("Content-Type", ctype)
	w.Header().Set("Content-Length", strconv.Itoa(len(b)))
	w.WriteHeader(code)
	_, _ = w.Write(b)
}
