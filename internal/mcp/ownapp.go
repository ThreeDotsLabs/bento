package mcp

import (
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/url"
	"strconv"
	"strings"
	"syscall"
)

type App struct {
	ClientID string  `json:"clientId"`
	Secret   string  `json:"secret,omitempty"`
	Port     int     `json:"port,omitempty"`
	From     AppFrom `json:"from,omitempty"`
}

type AppFrom string

const (
	AppFromConfig  AppFrom = "config"
	AppFromSandbox AppFrom = "sandbox"
	AppFromBento   AppFrom = "bento"
)

func (a *App) Usable() bool { return a != nil && strings.TrimSpace(a.ClientID) != "" }

func RedirectURL(port int) string { return fmt.Sprintf("http://localhost:%d/callback", port) }

const GoogleClientSuffix = ".apps.googleusercontent.com"

const GoogleIssuer = "accounts.google.com"

func (o *OAuth) isGoogle(md Metadata) bool {
	host := o.GoogleHost
	if host == "" {
		host = GoogleIssuer
	}
	return hostOfURL(md.Authorize) == host || hostOfURL(md.Issuer) == host
}

func CheckClientID(id string, google bool) string {
	id = strings.TrimSpace(id)
	switch {
	case id == "":
		return "Paste the Client ID first."
	case google && !strings.HasSuffix(id, GoogleClientSuffix):
		return "Not a Google Client ID: it ends in " + GoogleClientSuffix + " (Google Cloud › Clients)."
	case strings.ContainsAny(id, " \t"):
		return "A Client ID has no spaces."
	}
	return ""
}

func listenBack(port int) (net.Listener, net.Listener, error) {
	ln, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", port))
	if err != nil {
		if errors.Is(err, syscall.EADDRINUSE) {
			return nil, nil, &SignInFailure{Kind: FailPortTaken, Port: port}
		}
		return nil, nil, &SignInFailure{Kind: FailLocal, Detail: "bento couldn't listen for the browser's way back: " + err.Error()}
	}
	got := ln.Addr().(*net.TCPAddr).Port
	ln6, err := net.Listen("tcp", fmt.Sprintf("[::1]:%d", got))
	if err != nil {
		ln6 = nil
	}
	return ln, ln6, nil
}

type tokenError struct {
	Code, Desc, Status string
}

func (e *tokenError) Error() string {
	return cmpOr(e.Desc, cmpOr(e.Code, e.Status))
}

func refusedApp(err error) bool {
	var te *tokenError
	return errors.As(err, &te) && (te.Code == "invalid_client" || te.Code == "unauthorized_client")
}

func withGoogleOffline(q url.Values) {
	q.Set("access_type", "offline")
	q.Set("prompt", "consent")
}

type AppAsk struct {
	Needed     bool
	Google     bool
	ClientID   string
	From       AppFrom
	Secret     bool
	SecretFrom AppFrom
	Port       int
	Field, Why string
	Changed    bool
	Direct     []string
}

func (a AppAsk) DirectWords() string {
	switch n := len(a.Direct); {
	case n == 0:
		return ""
	case n == 1:
		return a.Direct[0] + " reaches it itself until it restarts."
	case n <= 3:
		return strings.Join(a.Direct[:n-1], ", ") + " and " + a.Direct[n-1] + " reach it themselves until they restart."
	default:
		return fmt.Sprintf("%s and %d more agents reach it themselves until they restart.", strings.Join(a.Direct[:2], ", "), n-2)
	}
}

func LikelyGoogle(serverURL string) bool {
	h := hostOfURL(serverURL)
	return h == "googleapis.com" || strings.HasSuffix(h, ".googleapis.com") || strings.HasSuffix(h, ".google.com")
}

func ChooseApp(typed, kept, config *App) *App {
	pick := func(a *App) *App {
		c := *a
		if c.Port == 0 {
			c.Port = WayBackPort(kept, config)
		}
		return &c
	}
	switch {
	case typed.Usable():
		return pick(typed)
	case kept.Usable() && kept.From == AppFromBento:
		return pick(kept)
	case config.Usable():
		app := pick(config)
		if kept.Usable() && kept.ClientID == app.ClientID {
			if app.Secret == "" {
				app.Secret = kept.Secret
			}
			if app.Port == 0 {
				app.Port = kept.Port
			}
		}
		return app
	case kept.Usable():
		return pick(kept)
	}
	return nil
}

func WayBackPort(kept, config *App) int {
	if kept.Usable() && kept.Port != 0 {
		return kept.Port
	}
	if config.Usable() {
		return config.Port
	}
	return 0
}

func LinkWayBackPort(link string) int {
	u, err := url.Parse(link)
	if err != nil {
		return 0
	}
	back, err := url.Parse(u.Query().Get("redirect_uri"))
	if err != nil {
		return 0
	}
	port, _ := strconv.Atoi(back.Port())
	return port
}

type Refusal struct {
	Told, Words, Link string
	Scope             bool
}

func ForbiddenWhy(name, authenticate string, body []byte) (Refusal, bool) {
	var g struct {
		Error struct {
			Message string `json:"message"`
			Status  string `json:"status"`
			Details []struct {
				Reason   string            `json:"reason"`
				Metadata map[string]string `json:"metadata"`
			} `json:"details"`
		} `json:"error"`
	}
	_ = json.Unmarshal(body, &g)
	for _, d := range g.Error.Details {
		switch d.Reason {
		case "SERVICE_DISABLED":
			api := cmpOr(d.Metadata["serviceTitle"], cmpOr(d.Metadata["service"], "its API"))
			project := d.Metadata["consumer"]
			project = strings.TrimPrefix(project, "projects/")
			where := ""
			if project != "" {
				where = " in project " + project
			}
			words := "The " + api + " is off" + where + ": turn it on, then try again."
			return Refusal{Words: words, Link: d.Metadata["activationUrl"],
				Told: name + " refused: " + lowerFirst(words) + " The user turns it on in Google Cloud (bento shows them the link); wait, or go on without " + name + "."}, true
		case "ACCESS_TOKEN_SCOPE_INSUFFICIENT":
			return scopeRefusal(name), true
		}
	}
	if strings.Contains(authenticate, "insufficient_scope") {
		return scopeRefusal(name), true
	}
	return Refusal{}, false
}

func scopeRefusal(name string) Refusal {
	return Refusal{Scope: true, Words: name + " didn't let bento do this: it wasn't allowed at sign-in. Sign in again to allow more.",
		Told: name + " didn't let bento do this: it wasn't allowed at sign-in. The user can sign in again to allow more; go on without it, or ask the user."}
}

func (s Server) SignsInWithOwnApp() bool {
	if !s.Remote() || !s.Yours() {
		return false
	}
	return s.OAuth.Usable() || LikelyGoogle(s.URL)
}
