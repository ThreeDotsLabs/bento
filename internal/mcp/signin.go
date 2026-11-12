package mcp

import (
	"context"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/crash"
)

type SignInRun struct {
	Step                   SignInStep
	Name, Host, Link       string
	Browser                string
	Started, Opened, Ended time.Time
	OpenErr                string
	Err                    string
	Wait                   time.Duration
}

type SignInStep uint8

const (
	SignInNone SignInStep = iota
	SignInFinding
	SignInWaiting
	SignInFailed
	SignInTimedOut
	SignInCancelled
	SignInDone
)

func (r SignInRun) Active() bool { return r.Step == SignInFinding || r.Step == SignInWaiting }

type Pending struct {
	Link, Host string

	o         *OAuth
	name      string
	md        Metadata
	ln        net.Listener
	srv       *http.Server
	codes     chan callback
	ended     chan struct{}
	endOnce   sync.Once
	redirect  string
	clientID  string
	secret    string
	verifier  string
	state     string
	mu        sync.Mutex
	afterWait string
}

type callback struct {
	code, state, err, desc string
	reply                  chan string
}

func (o *OAuth) Begin(ctx context.Context, serverURL, name string) (*Pending, error) {
	ask, cancel := context.WithTimeout(ctx, o.askWithin())
	defer cancel()
	md, err := o.Discover(ask, serverURL)
	if err != nil {
		return nil, o.failure(FailNoAnswer, err, serverURL)
	}
	listen := o.Listen
	if listen == nil {
		listen = func() (net.Listener, error) { return net.Listen("tcp", "127.0.0.1:0") }
	}
	ln, err := listen()
	if err != nil {
		return nil, &SignInFailure{Kind: FailLocal, Detail: "bento couldn't listen for the browser's way back: " + err.Error()}
	}
	redirect := "http://" + ln.Addr().String() + "/callback"
	clientID, secret, err := o.register(ask, md, redirect)
	if err != nil {
		ln.Close()
		return nil, o.failure(FailNoAnswer, err, cmpOr(md.Register, serverURL))
	}
	p := &Pending{o: o, name: cmpOr(name, hostOfURL(serverURL)), md: md, ln: ln, codes: make(chan callback), ended: make(chan struct{}),
		redirect: redirect, clientID: clientID, secret: secret, verifier: randomText(32), state: randomText(16)}
	challenge := sha256.Sum256([]byte(p.verifier))
	q := url.Values{
		"response_type":         {"code"},
		"client_id":             {clientID},
		"redirect_uri":          {redirect},
		"code_challenge":        {base64.RawURLEncoding.EncodeToString(challenge[:])},
		"code_challenge_method": {"S256"},
		"state":                 {p.state},
		"resource":              {md.Resource},
	}
	if len(md.ScopesOffered) > 0 {
		q.Set("scope", strings.Join(md.ScopesOffered, " "))
	}
	p.Link = md.Authorize
	if strings.Contains(p.Link, "?") {
		p.Link += "&" + q.Encode()
	} else {
		p.Link += "?" + q.Encode()
	}
	p.Host = hostOfURL(md.Authorize)
	p.srv = &http.Server{ReadHeaderTimeout: 5 * time.Second, Handler: http.HandlerFunc(p.serve)}
	crash.Go("an MCP sign-in's callback", func() { _ = p.srv.Serve(ln) })
	return p, nil
}

func (p *Pending) serve(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/callback" {
		http.NotFound(w, r)
		return
	}
	q := r.URL.Query()
	cb := callback{code: q.Get("code"), state: q.Get("state"), err: q.Get("error"), desc: q.Get("error_description"), reply: make(chan string, 1)}
	var words string
	select {
	case p.codes <- cb:
		select {
		case words = <-cb.reply:
		case <-r.Context().Done():
			return
		}
	case <-p.ended:
		words = p.after()
	case <-r.Context().Done():
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	fmt.Fprintf(w, "<!doctype html><meta charset=utf-8><title>bento</title><body style=\"font: 15px -apple-system, sans-serif; margin: 3em\"><p>%s</p>", html.EscapeString(words))
}

func (p *Pending) after() string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return cmpOr(p.afterWait, "bento no longer waits for this sign-in. Sign In… in bento starts again.")
}

func (p *Pending) setAfter(words string) {
	p.mu.Lock()
	p.afterWait = words
	p.mu.Unlock()
}

func (p *Pending) Wait(ctx context.Context) (Token, error) {
	select {
	case cb := <-p.codes:
		tok, err := p.finish(ctx, cb)
		if err != nil {
			f := failureOf(err)
			cb.reply <- sentence(f.Words(p.name)) + " Sign In… in bento starts again."
			p.setAfter("This sign-in didn't finish: " + sentence(lowerFirst(f.Words(p.name))) + " Sign In… in bento starts again.")
			return Token{}, f
		}
		cb.reply <- "Signed in to " + p.name + ". You can close this tab: bento has it."
		p.setAfter("bento has this sign-in already. You can close this tab.")
		return tok, nil
	case <-ctx.Done():
		var f *SignInFailure
		switch {
		case errors.As(context.Cause(ctx), &f):
		case errors.Is(ctx.Err(), context.DeadlineExceeded):
			f = &SignInFailure{Kind: FailTimedOut}
		default:
			return Token{}, ctx.Err()
		}
		p.setAfter("bento stopped waiting for this sign-in: " + sentence(lowerFirst(f.Words(p.name))) + " Sign In… in bento starts again.")
		return Token{}, f
	}
}

func (p *Pending) Linger(ctx context.Context) bool {
	words := (&SignInFailure{Kind: FailCancelled}).Words(p.name) + " Sign In… in bento starts again."
	p.setAfter(words)
	select {
	case cb := <-p.codes:
		cb.reply <- words
		return true
	case <-ctx.Done():
		return false
	}
}

func (p *Pending) Close() {
	p.endOnce.Do(func() {
		close(p.ended)
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		_ = p.srv.Shutdown(ctx)
		_ = p.ln.Close()
	})
}

func (p *Pending) finish(ctx context.Context, cb callback) (Token, error) {
	switch {
	case cb.err == "access_denied":
		return Token{}, &SignInFailure{Kind: FailDenied}
	case cb.err != "":
		return Token{}, &SignInFailure{Kind: FailRefused, Detail: cmpOr(cb.desc, cb.err)}
	case cb.state != p.state:
		return Token{}, &SignInFailure{Kind: FailStale}
	case cb.code == "":
		return Token{}, &SignInFailure{Kind: FailRefused, Detail: "no code in its answer"}
	}
	o, md := p.o, p.md
	form := url.Values{
		"grant_type":    {"authorization_code"},
		"code":          {cb.code},
		"redirect_uri":  {p.redirect},
		"client_id":     {p.clientID},
		"code_verifier": {p.verifier},
		"resource":      {md.Resource},
	}
	exchange, cancel := context.WithTimeout(context.WithoutCancel(ctx), o.askWithin())
	defer cancel()
	tok, err := o.token(exchange, md.TokenURL, form, p.clientID, p.secret)
	if err != nil {
		return Token{}, o.failure(FailNoToken, err, md.TokenURL)
	}
	tok.ClientID, tok.ClientSecret, tok.TokenURL, tok.Resource = p.clientID, p.secret, md.TokenURL, md.Resource
	return tok, nil
}

type FailKind uint8

const (
	FailDenied FailKind = iota + 1
	FailRefused
	FailStale
	FailNoRegistration
	FailNoAnswer
	FailNoToken
	FailTimedOut
	FailCancelled
	FailLocal
)

type SignInFailure struct {
	Kind         FailKind
	Host, Detail string
	Wait         time.Duration
}

func (f *SignInFailure) Error() string { return f.Words("the server") }

func (f *SignInFailure) Words(name string) string {
	switch f.Kind {
	case FailDenied:
		return "You said no on " + name + "'s page."
	case FailRefused:
		return name + " said " + strings.TrimRight(f.Detail, ".") + "."
	case FailStale:
		return "The answer was for an older sign-in."
	case FailNoRegistration:
		return name + " doesn't let apps sign in this way: paste a key instead."
	case FailNoAnswer:
		host := cmpOr(f.Host, name)
		if strings.HasPrefix(f.Detail, "within ") {
			return host + " didn't answer " + f.Detail + ": try the sign-in again later."
		}
		if f.Detail == "" {
			return host + " didn't answer: try the sign-in again later."
		}
		return host + " didn't answer: " + strings.TrimRight(f.Detail, ".") + "."
	case FailNoToken:
		return name + " didn't give a token: " + strings.TrimRight(f.Detail, ".") + "."
	case FailTimedOut:
		if f.Wait <= 0 {
			return "The browser didn't come back in time · nothing kept"
		}
		return "The browser didn't come back in " + Minutes(f.Wait) + " · nothing kept"
	case FailCancelled:
		return "That sign-in was cancelled."
	case FailLocal:
		return strings.TrimRight(f.Detail, ".") + "."
	}
	return "The sign-in didn't finish."
}

func (f *SignInFailure) Told(name string) string {
	what := sentence(lowerFirst(f.Words(name)))
	if f.Kind == FailDenied {
		what = "the user said no on " + name + "'s page."
	}
	return name + "'s sign-in didn't finish: " + what + " The user sees it in bento and can sign in again. Go on without " + name + ", or ask the user."
}

func Minutes(d time.Duration) string {
	switch {
	case d >= time.Minute && d%time.Minute == 0:
		return fmt.Sprintf("%d min", int(d/time.Minute))
	case d >= time.Second:
		return fmt.Sprintf("%d s", int(d.Round(time.Second)/time.Second))
	}
	return d.String()
}

func failureOf(err error) *SignInFailure {
	var f *SignInFailure
	if errors.As(err, &f) {
		return f
	}
	return &SignInFailure{Kind: FailLocal, Detail: err.Error()}
}

func (o *OAuth) failure(kind FailKind, err error, at string) *SignInFailure {
	var f *SignInFailure
	if errors.As(err, &f) {
		return f
	}
	host := hostOfURL(at)
	var ne net.Error
	if errors.Is(err, context.DeadlineExceeded) || errors.As(err, &ne) && ne.Timeout() {
		return &SignInFailure{Kind: FailNoAnswer, Host: host, Detail: "within " + o.askWithin().String()}
	}
	var ue *url.Error
	if errors.As(err, &ue) {
		return &SignInFailure{Kind: FailNoAnswer, Host: host, Detail: shortReason(ue.Err)}
	}
	return &SignInFailure{Kind: kind, Host: host, Detail: err.Error()}
}

func shortReason(err error) string {
	var dns *net.DNSError
	var unknown x509.UnknownAuthorityError
	var invalid x509.CertificateInvalidError
	var hostname x509.HostnameError
	switch {
	case errors.As(err, &dns):
		return "its name didn't resolve (no such host, or no network)"
	case errors.Is(err, syscall.ECONNREFUSED):
		return "nothing listens there"
	case errors.Is(err, syscall.ENETUNREACH), errors.Is(err, syscall.EHOSTUNREACH):
		return "the network is down"
	case errors.As(err, &unknown), errors.As(err, &invalid), errors.As(err, &hostname):
		return "its certificate isn't trusted"
	}
	for {
		next := errors.Unwrap(err)
		if next == nil {
			return err.Error()
		}
		err = next
	}
}

func hostOfURL(at string) string {
	if u, err := url.Parse(at); err == nil && u.Host != "" {
		return u.Host
	}
	return at
}

func sentence(s string) string {
	if strings.HasSuffix(s, ".") || strings.HasSuffix(s, "?") || strings.HasSuffix(s, "!") {
		return s
	}
	return s + "."
}

func lowerFirst(s string) string {
	if s == "" {
		return s
	}
	r := []rune(s)
	if len(r) > 1 && r[1] >= 'A' && r[1] <= 'Z' {
		return s
	}
	return strings.ToLower(string(r[0])) + string(r[1:])
}

func accountOf(idToken, email string) string {
	if parts := strings.Split(idToken, "."); len(parts) == 3 {
		if b, err := base64.RawURLEncoding.DecodeString(strings.TrimRight(parts[1], "=")); err == nil {
			var c struct {
				Email    string `json:"email"`
				Username string `json:"preferred_username"`
				Name     string `json:"name"`
			}
			if json.Unmarshal(b, &c) == nil {
				if who := cmpOr(c.Email, cmpOr(c.Username, c.Name)); who != "" {
					return who
				}
			}
		}
	}
	return email
}
