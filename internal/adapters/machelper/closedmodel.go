package machelper

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/adapters/httpsroute"
	"github.com/ThreeDotsLabs/bento/internal/agent"
	"github.com/ThreeDotsLabs/bento/internal/helper"
	"github.com/ThreeDotsLabs/bento/internal/modelroute"
	"github.com/ThreeDotsLabs/bento/internal/remenvapi/remenvv1"
	"github.com/ThreeDotsLabs/bento/internal/said"
	"github.com/ThreeDotsLabs/bento/internal/secretdest"
)

func (r *relay) setKeys(ks *remenvv1.KeptKeys) {
	kk := helper.KeptKeys{CACert: ks.GetCaCert(), CAKey: ks.GetCaKey()}
	for _, k := range ks.GetKeys() {
		kk.Keys = append(kk.Keys, keptKeyIn(k))
	}
	for _, s := range ks.GetSignIns() {
		kk.SignIns = append(kk.SignIns, signInOf(s))
	}
	kk.MCP = mcpOfKeys(ks)
	for _, c := range ks.GetCarried() {
		kk.Carried = append(kk.Carried, helper.CarriedSignIn{ID: c.GetId(), Access: c.GetAccess(), ExpiresAt: timeOrZero(c.GetExpiresAt())})
	}
	n := r.holdKeys(kk)
	if r.log != nil {
		r.log("the helper holds the keys of %d agents' accounts", n)
		if len(kk.MCP) > 0 {
			r.log("the helper holds %d agents' MCP servers", len(kk.MCP))
		}
		if len(kk.SignIns) > 0 {
			r.log("the helper holds and renews %d sign-ins", len(kk.SignIns))
		}
	}
}

func (r *relay) holdKeys(kk helper.KeptKeys) int {
	keys := map[string][]helper.KeptKey{}
	for _, k := range kk.Keys {
		switch k.Kind {
		case helper.KeyGateway, helper.KeyAPI, helper.KeyResponses:
		case helper.KeyPassive:
			k.Key, k.Account = "", ""
			if secretdest.Check(k.Base) != nil {
				continue
			}
			k.Base = strings.TrimRight(k.Base, "/")
			keys[k.Term] = append(keys[k.Term], k)
			continue
		case helper.KeyTunnel:
			tk := helper.KeptKey{Term: k.Term, Kind: k.Kind, Net: k.Net, Carries: k.Carries}
			if len(k.Carries) > 0 && k.Base != "" && secretdest.Check(k.Base) == nil {
				tk.Base = strings.TrimRight(k.Base, "/")
			}
			keys[k.Term] = append(keys[k.Term], tk)
			continue
		default:
			continue
		}
		if k.Key == "" && k.Account == "" || secretdest.Check(k.Base) != nil {
			continue
		}
		k.Base = strings.TrimRight(k.Base, "/")
		keys[k.Term] = append(keys[k.Term], k)
	}
	var ca *httpsroute.CA
	if len(kk.CACert) > 0 {
		ca, _ = httpsroute.ParseCA(kk.CACert, kk.CAKey)
	}
	signIns := map[string]helper.SignIn{}
	for _, s := range kk.SignIns {
		if s.Account == "" || s.Access == "" || s.Kind != helper.SignInChatGPT {
			continue
		}
		if s.TokenURL != "" && secretdest.Check(s.TokenURL) != nil {
			s.TokenURL = ""
		}
		signIns[s.Account] = s
	}
	mcps := map[string]helper.KeptMCP{}
	for _, m := range kk.MCP {
		if m.Term == "" || m.Name == "" || secretdest.Check(m.URL) != nil {
			continue
		}
		mcps[m.Term+"\x00"+m.Name] = m
	}
	r.mu.Lock()
	for acc, s := range signIns {
		if cur, ok := r.signIns[acc]; ok && newerSignIn(cur, s) {
			signIns[acc] = cur
		}
	}
	r.keys = keys
	if r.keysChange != nil {
		close(r.keysChange)
		r.keysChange = nil
	}
	r.signIns = signIns
	r.mcp = mcps
	r.carried = map[string]helper.CarriedSignIn{}
	for _, c := range kk.Carried {
		if c.ID != "" && c.Access != "" {
			r.carried[c.ID] = c
		}
	}
	r.ca = ca
	if ca == nil {
		r.caPEM = [2][]byte{}
	} else {
		r.caPEM = [2][]byte{kk.CACert, kk.CAKey}
	}
	r.mu.Unlock()
	n := 0
	for _, ks := range keys {
		n += len(ks)
	}
	return n
}

func newerSignIn(a, b helper.SignIn) bool {
	return a.Refresh != b.Refresh && a.LastRefresh.After(b.LastRefresh)
}

func (r *relay) heldKeys() helper.KeptKeys {
	kk := helper.KeptKeys{CACert: r.caPEM[0], CAKey: r.caPEM[1]}
	for _, ks := range r.keys {
		kk.Keys = append(kk.Keys, ks...)
	}
	for _, s := range r.signIns {
		kk.SignIns = append(kk.SignIns, s)
	}
	for _, m := range r.mcp {
		kk.MCP = append(kk.MCP, m)
	}
	for _, c := range r.carried {
		kk.Carried = append(kk.Carried, c)
	}
	return kk
}

const modelPrefix = "/anthropic"

func modelOf(c net.Conn, br *bufio.Reader) (token, path string, ok bool) {
	return routeOf(c, br, modelPrefix)
}

func responsesOf(c net.Conn, br *bufio.Reader) (token, path string, ok bool) {
	return routeOf(c, br, agent.ResponsesPath)
}

func routeOf(c net.Conn, br *bufio.Reader, prefix string) (token, path string, ok bool) {
	_ = c.SetReadDeadline(time.Now().Add(5 * time.Second))
	defer func() { _ = c.SetReadDeadline(time.Time{}) }()
	line, ok := peekUntil(br, "\r\n", 4096)
	if !ok {
		return "", "", false
	}
	line = line[:len(line)-2]
	_, rest, _ := strings.Cut(string(line), " ")
	target, _, _ := strings.Cut(rest, " ")
	target, _, _ = strings.Cut(target, "?")
	rest, ok = strings.CutPrefix(target, "/hook/")
	if !ok {
		return "", "", false
	}
	token, path, ok = strings.Cut(rest, "/")
	if !ok {
		return "", "", false
	}
	path, ok = strings.CutPrefix("/"+path, prefix)
	return token, path, ok && path != ""
}

func (r *relay) keyFor(token string, kinds ...string) (helper.KeptKey, bool) {
	term, _ := r.keptOf(token)
	if term == "" {
		return helper.KeptKey{}, false
	}
	return r.keyOfTerm(term, kinds...)
}

func (r *relay) keyOfTerm(term string, kinds ...string) (helper.KeptKey, bool) {
	r.mu.Lock()
	var k helper.KeptKey
	found := false
	for _, c := range r.keys[term] {
		if slices.Contains(kinds, c.Kind) {
			k, found = c, true
			break
		}
	}
	r.mu.Unlock()
	if found && r.pastEnd(k) {
		nk, ok := r.readAgain(context.Background(), k)
		if !ok || r.pastEnd(nk) {
			return helper.KeptKey{}, false
		}
		k = nk
	}
	if found && !r.allowedNow(k) {
		return helper.KeptKey{}, false
	}
	if !found || k.Account == "" {
		return k, found
	}
	key, ok := r.signInKey(context.Background(), k.Account)
	if !ok || key == "" {
		return helper.KeptKey{}, false
	}
	k.Key = key
	return k, true
}

func (r *relay) pastEnd(k helper.KeptKey) bool {
	return !k.ExpiresAt.IsZero() && !r.now().Before(k.ExpiresAt.Add(-keyExpiryMargin))
}

const keyExpiryMargin = time.Minute

func timeOrZero(sec int64) time.Time {
	if sec == 0 {
		return time.Time{}
	}
	return time.Unix(sec, 0)
}

func unixOrZero(t time.Time) int64 {
	if t.IsZero() {
		return 0
	}
	return t.Unix()
}

var modelClient = &http.Client{Transport: &http.Transport{Proxy: nil, ForceAttemptHTTP2: true, ResponseHeaderTimeout: 10 * time.Minute}}

const maxModelBody = 256 << 20

func (r *relay) serveModel(c net.Conn, br *bufio.Reader, path string, k helper.KeptKey) {
	defer c.Close()
	ctx, done := r.answering(c)
	defer done()
	refuse := func(code int, kind, msg string) {
		b := modelroute.Refusal(kind, msg)
		_, _ = fmt.Fprintf(c, "HTTP/1.1 %d %s\r\nContent-Type: application/json\r\nContent-Length: %d\r\nConnection: close\r\n\r\n%s", code, http.StatusText(code), len(b), b)
	}
	req, err := http.ReadRequest(br)
	if err != nil {
		refuse(http.StatusBadRequest, "invalid_request_error", "Bento's daemon couldn't read this request")
		return
	}
	if !modelroute.ModelCall(req.Method, path) {
		refuse(http.StatusForbidden, "permission_error", "bento passes only the model's requests, not "+req.Method+" "+path)
		return
	}
	body, err := io.ReadAll(io.LimitReader(req.Body, maxModelBody+1))
	if err != nil || len(body) > maxModelBody {
		refuse(http.StatusBadRequest, "invalid_request_error", "bento: could not read the model request within its size limit")
		return
	}
	if body, err = modelroute.GatewayBody(modelroute.Models{Opus: k.Opus, Sonnet: k.Sonnet, Haiku: k.Haiku}, path, body); err != nil {
		refuse(http.StatusBadRequest, "invalid_request_error", err.Error())
		return
	}
	send := http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		out, err := modelroute.Outgoing(req.Context(), req, k.Base, path, body, false, k.Key)
		if err != nil {
			modelroute.Refuse(w, http.StatusBadGateway, "api_error", "Bento's daemon couldn't send the request on")
			return
		}
		resp, err := againOn401{r: r, k: k, base: modelClient.Transport, put: putGatewayKey}.RoundTrip(out)
		if err != nil {
			modelroute.Refuse(w, http.StatusBadGateway, "api_error", "Bento's daemon couldn't reach "+hostOf(k.Base)+": "+said.Of(err))
			return
		}
		defer resp.Body.Close()
		answerWith(w, resp)
	})
	req.Body = io.NopCloser(bytes.NewReader(body))
	req.URL.Path, req.URL.RawPath = path, ""
	r.counted(k, false, send).ServeHTTP(&connWriter{c: c}, req.WithContext(ctx))
}

func (r *relay) answering(c net.Conn) (ctx context.Context, done func()) {
	r.read(c)
	r.mu.Lock()
	if r.serving == nil {
		r.serving = map[net.Conn]context.CancelFunc{}
	}
	ctx, cancel := context.WithCancel(context.Background())
	r.serving[c] = func() { cancel(); _ = c.Close() }
	r.mu.Unlock()
	return ctx, func() {
		cancel()
		r.mu.Lock()
		delete(r.serving, c)
		r.mu.Unlock()
	}
}

func hostOf(base string) string {
	base = strings.TrimPrefix(strings.TrimPrefix(base, "https://"), "http://")
	host, _, _ := strings.Cut(base, "/")
	return host
}

func keptKeyIn(k *remenvv1.KeptKey) helper.KeptKey {
	net := httpsroute.TunnelRule{Mode: k.GetNetMode(), Except: k.GetExcept(), LAN: k.GetLan(), SignIns: k.GetSignIns()}
	for _, p := range k.GetPorts() {
		net.Ports = append(net.Ports, int(p))
	}
	return helper.KeptKey{Term: k.GetTerminalId(), Kind: k.GetKind(), Key: k.GetKey(), Base: k.GetBase(),
		Opus: k.GetOpus(), Sonnet: k.GetSonnet(), Haiku: k.GetHaiku(), Name: k.GetName(), Net: net,
		Model: k.GetModel(), AccountID: k.GetAccountId(), Service: k.GetService(), Account: k.GetAccount(),
		Budgeted: k.GetBudgeted(), UsageAccount: k.GetUsageAccount(), ExpiresAt: timeOrZero(k.GetExpiresAt()), Source: k.GetSource(),
		Carries: k.GetCarries()}
}
