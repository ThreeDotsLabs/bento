package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"maps"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

const KeychainService = "bento MCP"

type Credential struct {
	Key    string `json:"key,omitempty"`
	Header string `json:"header,omitempty"`
	OAuth  *Token `json:"oauth,omitempty"`
	App    *App   `json:"app,omitempty"`
}

func (c Credential) Zero() bool { return c.Key == "" && c.OAuth == nil && c.App == nil }

func (c Credential) SignedOut() Credential { return Credential{App: c.App} }

func (c Credential) Info() CredentialInfo {
	var info CredentialInfo
	switch {
	case c.OAuth != nil:
		info = CredentialInfo{Kind: KeptSignIn, Account: c.OAuth.Account, At: c.OAuth.At}
	case c.Key != "":
		info = CredentialInfo{Kind: KeptKey}
	}
	if c.App.Usable() {
		info.AppID, info.AppFrom, info.AppPort, info.AppSecret = c.App.ClientID, c.App.From, c.App.Port, c.App.Secret != ""
	}
	return info
}

type Kept string

const (
	KeptNothing Kept = ""
	KeptSignIn  Kept = "sign-in"
	KeptKey     Kept = "key"
)

type CredentialInfo struct {
	Kind      Kept
	Account   string
	At        time.Time
	Unread    string
	Again     bool
	AppID     string
	AppFrom   AppFrom
	AppPort   int
	AppSecret bool
}

type Token struct {
	Access       string    `json:"access"`
	Refresh      string    `json:"refresh,omitempty"`
	Expiry       time.Time `json:"expiry,omitzero"`
	ClientID     string    `json:"clientId"`
	ClientSecret string    `json:"clientSecret,omitempty"`
	TokenURL     string    `json:"tokenUrl"`
	Resource     string    `json:"resource,omitempty"`
	Account      string    `json:"account,omitempty"`
	At           time.Time `json:"at,omitzero"`
}

type Store interface {
	Get(url string) (Credential, bool, error)
	Set(url string, c Credential) error
}

type MemoryStore struct {
	mu sync.Mutex
	m  map[string]Credential
}

func (s *MemoryStore) Get(url string) (Credential, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	c, ok := s.m[url]
	return c, ok, nil
}

func (s *MemoryStore) Set(url string, c Credential) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.m == nil {
		s.m = map[string]Credential{}
	}
	if c.Zero() {
		delete(s.m, url)
	} else {
		s.m[url] = c
	}
	return nil
}

var ErrSignIn = errors.New("needs you to sign in to it in bento")

type KeyRefused struct {
	Server, Host string
	Status       int
	At           time.Time
}

func (k *KeyRefused) Error() string {
	return k.Host + " refused the key (" + strconv.Itoa(k.Status) + ")"
}

func (k *KeyRefused) Told() string {
	return k.Host + " refused the key bento keeps for " + k.Server + " (" + strconv.Itoa(k.Status) + "): the call did not run. The user was told and can change the key in bento; go on without " + k.Server + ", or ask them."
}

type Credentials struct {
	Store   Store
	Expand  func(ctx context.Context, t Target, name string) (string, error)
	Command func(ctx context.Context, url string) (string, error)
	OAuth   *OAuth
	Now     func() time.Time

	mu        sync.Mutex
	printed   map[string]string
	stale     map[string]bool
	refused   map[string]KeyRefused
	OnRefused func(url string, r KeyRefused)
	commanded map[string]int
}

func (c *Credentials) Refusal(url string) (KeyRefused, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	r, ok := c.refused[url]
	return r, ok
}

func (c *Credentials) Stale(url string) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.stale[url]
}

func (c *Credentials) Kept(url string) {
	c.mu.Lock()
	delete(c.stale, url)
	delete(c.refused, url)
	delete(c.commanded, url)
	c.mu.Unlock()
}

func (c *Credentials) unusable(url string) {
	c.mu.Lock()
	if c.stale == nil {
		c.stale = map[string]bool{}
	}
	c.stale[url] = true
	c.mu.Unlock()
}

func (c *Credentials) Unusable(url string) {
	if cred, ok, err := c.get(url); err == nil && ok && cred.OAuth != nil {
		c.unusable(url)
	}
}

func (c *Credentials) now() time.Time {
	if c.Now != nil {
		return c.Now()
	}
	return time.Now()
}

var variable = regexp.MustCompile(`\$\{([A-Za-z_][A-Za-z0-9_]*)(:-([^}]*))?\}`)

func (c *Credentials) ExpandText(ctx context.Context, t Target, s string) (string, error) {
	if t.Server.Source == FromSandbox {
		return Shown(s), nil
	}
	var failed error
	out := variable.ReplaceAllStringFunc(s, func(m string) string {
		parts := variable.FindStringSubmatch(m)
		v := ""
		if c.Expand != nil {
			var err error
			if v, err = c.Expand(ctx, t, parts[1]); err != nil && parts[2] == "" && failed == nil {
				failed = err
			}
		}
		if v == "" {
			v = parts[3]
		}
		return v
	})
	return out, failed
}

func (c *Credentials) URL(ctx context.Context, t Target) (string, error) {
	return c.ExpandText(ctx, t, t.Server.URL)
}

func (c *Credentials) Headers(ctx context.Context, t Target) (http.Header, error) {
	h := http.Header{}
	for k, v := range t.Server.Headers {
		x, err := c.ExpandText(ctx, t, v)
		if err != nil {
			return nil, err
		}
		h.Set(k, x)
	}
	url := t.Server.URL
	cred, ok, err := c.get(url)
	if err != nil {
		return nil, err
	}
	switch {
	case ok && cred.OAuth != nil:
		tok, err := c.fresh(ctx, url, cred)
		if err != nil {
			return nil, err
		}
		h.Set("Authorization", "Bearer "+tok.Access)
	case ok && cred.Key != "":
		setKey(h, cred.Header, cred.Key)
	case c.Command != nil:
		key, err := c.printedKey(ctx, url)
		if err != nil {
			return nil, err
		}
		if key != "" {
			setKey(h, "", key)
		}
	}
	return h, nil
}

func setKey(h http.Header, header, key string) {
	if header == "" || strings.EqualFold(header, "Authorization") {
		h.Set("Authorization", "Bearer "+key)
		return
	}
	h.Set(header, key)
}

func (c *Credentials) get(url string) (Credential, bool, error) {
	if c.Store == nil {
		return Credential{}, false, nil
	}
	return c.Store.Get(url)
}

func (c *Credentials) printedKey(ctx context.Context, url string) (string, error) {
	c.mu.Lock()
	key, ok := c.printed[url]
	c.mu.Unlock()
	if ok {
		return key, nil
	}
	key, err := c.Command(ctx, url)
	if err != nil {
		return "", err
	}
	key = strings.TrimSpace(key)
	c.mu.Lock()
	if c.printed == nil {
		c.printed = map[string]string{}
	}
	c.printed[url] = key
	if key != "" {
		if c.commanded == nil {
			c.commanded = map[string]int{}
		}
		c.commanded[url]++
	}
	c.mu.Unlock()
	return key, nil
}

func (c *Credentials) fresh(ctx context.Context, url string, cred Credential) (Token, error) {
	tok := *cred.OAuth
	if tok.Expiry.IsZero() || c.now().Add(time.Minute).Before(tok.Expiry) {
		return tok, nil
	}
	return c.refresh(ctx, url, cred)
}

func (c *Credentials) refresh(ctx context.Context, url string, cred Credential) (Token, error) {
	if cred.OAuth.Refresh == "" || c.OAuth == nil {
		c.unusable(url)
		return Token{}, ErrSignIn
	}
	next, err := c.OAuth.Refresh(ctx, *cred.OAuth)
	if err != nil {
		if ctx.Err() != nil {
			return Token{}, ctx.Err()
		}
		c.unusable(url)
		return Token{}, ErrSignIn
	}
	cred.OAuth = &next
	if err := c.Store.Set(url, cred); err != nil {
		return Token{}, err
	}
	return next, nil
}

func (c *Credentials) Refused(ctx context.Context, t Target) (retry bool, err error) {
	url := t.Server.URL
	c.mu.Lock()
	_, printed := c.printed[url]
	delete(c.printed, url)
	c.mu.Unlock()
	if printed {
		return true, nil
	}
	cred, ok, err := c.get(url)
	if err != nil {
		return false, err
	}
	if ok && cred.OAuth != nil {
		if _, err := c.refresh(ctx, url, cred); err != nil {
			return false, err
		}
		return true, nil
	}
	if ok && cred.Key != "" && t.Server.SignsInWithOwnApp() {
		c.unusable(url)
		return false, ErrSignIn
	}
	c.mu.Lock()
	again := c.commanded[url] > 1
	c.mu.Unlock()
	if ok && cred.Key != "" || again {
		r := KeyRefused{Server: t.Server.Name, Host: t.Server.Host(), Status: http.StatusUnauthorized, At: c.now()}
		c.mu.Lock()
		if c.refused == nil {
			c.refused = map[string]KeyRefused{}
		}
		_, told := c.refused[url]
		c.refused[url] = r
		on := c.OnRefused
		c.mu.Unlock()
		if on != nil && !told {
			on(url, r)
		}
		return false, &r
	}
	return false, ErrSignIn
}

func (c *Credentials) SignedIn(url string) bool {
	if c.Stale(url) {
		return false
	}
	cred, ok, _ := c.get(url)
	return ok && (cred.Key != "" || cred.OAuth != nil)
}

type OldSignIn struct {
	Key    string
	Server string
	URL    string
}

func OldSignIns(credentials []byte) []OldSignIn {
	var f struct {
		MCP map[string]struct {
			Server string `json:"serverName"`
			URL    string `json:"serverUrl"`
		} `json:"mcpOAuth"`
	}
	if json.Unmarshal(credentials, &f) != nil {
		return nil
	}
	var out []OldSignIn
	for _, k := range slices.Sorted(maps.Keys(f.MCP)) {
		e := f.MCP[k]
		name := e.Server
		if name == "" {
			name, _, _ = strings.Cut(k, "|")
		}
		out = append(out, OldSignIn{Key: k, Server: name, URL: e.URL})
	}
	return out
}

func WithoutOldSignIn(credentials []byte, key string) ([]byte, error) {
	var f map[string]json.RawMessage
	if err := json.Unmarshal(credentials, &f); err != nil {
		return nil, err
	}
	var m map[string]json.RawMessage
	if err := json.Unmarshal(f["mcpOAuth"], &m); err != nil {
		return nil, err
	}
	if _, ok := m[key]; !ok {
		return credentials, nil
	}
	delete(m, key)
	b, err := json.Marshal(m)
	if err != nil {
		return nil, err
	}
	f["mcpOAuth"] = b
	return json.MarshalIndent(f, "", "  ")
}
