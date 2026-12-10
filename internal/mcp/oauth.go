package mcp

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"
)

type OAuth struct {
	HTTP       *http.Client
	Listen     func() (net.Listener, error)
	Now        func() time.Time
	GoogleHost string
	AskWithin  time.Duration
}

func (o *OAuth) client() *http.Client {
	if o.HTTP != nil {
		return o.HTTP
	}
	return &http.Client{Timeout: 30 * time.Second}
}

func (o *OAuth) askWithin() time.Duration {
	if o.AskWithin > 0 {
		return o.AskWithin
	}
	return 30 * time.Second
}

func (o *OAuth) silent(err error, at string, ctx context.Context) error {
	if err == nil || ctx.Err() != nil {
		return err
	}
	var ne net.Error
	if !errors.Is(err, context.DeadlineExceeded) && !(errors.As(err, &ne) && ne.Timeout()) {
		return err
	}
	host := at
	if u, perr := url.Parse(at); perr == nil && u.Host != "" {
		host = u.Host
	}
	return fmt.Errorf("%s didn't answer within %s: try the sign-in again later", host, o.askWithin())
}

func (o *OAuth) now() time.Time {
	if o.Now != nil {
		return o.Now()
	}
	return time.Now()
}

type Metadata struct {
	Resource      string
	Issuer        string
	Authorize     string
	TokenURL      string
	Register      string
	ScopesOffered []string
}

func (o *OAuth) Discover(ctx context.Context, serverURL string) (Metadata, error) {
	u, err := url.Parse(serverURL)
	if err != nil {
		return Metadata{}, err
	}
	origin := u.Scheme + "://" + u.Host
	md := Metadata{Resource: serverURL}
	var prm struct {
		Resource             string   `json:"resource"`
		AuthorizationServers []string `json:"authorization_servers"`
		Scopes               []string `json:"scopes_supported"`
	}
	issuer := origin
	path := strings.TrimSuffix(u.Path, "/")
	for _, at := range []string{origin + "/.well-known/oauth-protected-resource" + path, origin + "/.well-known/oauth-protected-resource"} {
		if o.getJSON(ctx, at, &prm) == nil && len(prm.AuthorizationServers) > 0 {
			issuer = strings.TrimSuffix(prm.AuthorizationServers[0], "/")
			if prm.Resource != "" {
				md.Resource = prm.Resource
			}
			md.ScopesOffered = prm.Scopes
			break
		}
	}
	md.Issuer = issuer
	iu, err := url.Parse(issuer)
	if err != nil {
		return md, err
	}
	ipath := strings.TrimSuffix(iu.Path, "/")
	iorigin := iu.Scheme + "://" + iu.Host
	var as struct {
		Authorize string   `json:"authorization_endpoint"`
		Token     string   `json:"token_endpoint"`
		Register  string   `json:"registration_endpoint"`
		Scopes    []string `json:"scopes_supported"`
	}
	found := false
	for _, at := range []string{
		iorigin + "/.well-known/oauth-authorization-server" + ipath,
		iorigin + "/.well-known/openid-configuration" + ipath,
		issuer + "/.well-known/openid-configuration",
	} {
		if o.getJSON(ctx, at, &as) == nil && as.Authorize != "" && as.Token != "" {
			found = true
			break
		}
	}
	if !found {
		as.Authorize, as.Token, as.Register = iorigin+"/authorize", iorigin+"/token", iorigin+"/register"
	}
	md.Authorize, md.TokenURL, md.Register = as.Authorize, as.Token, as.Register
	if len(md.ScopesOffered) == 0 {
		md.ScopesOffered = as.Scopes
	}
	return md, nil
}

func (o *OAuth) getJSON(ctx context.Context, at string, v any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, at, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("MCP-Protocol-Version", "2025-06-18")
	resp, err := o.client().Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("%s answered %s", hostOfURL(at), resp.Status)
	}
	return json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(v)
}

func cmpOr(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

func (o *OAuth) register(ctx context.Context, md Metadata, redirect string) (id, secret string, err error) {
	if md.Register == "" {
		return "", "", &SignInFailure{Kind: FailNeedsApp}
	}
	body, _ := json.Marshal(map[string]any{
		"client_name":                "bento",
		"redirect_uris":              []string{redirect},
		"grant_types":                []string{"authorization_code", "refresh_token"},
		"response_types":             []string{"code"},
		"token_endpoint_auth_method": "none",
	})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, md.Register, strings.NewReader(string(body)))
	if err != nil {
		return "", "", err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := o.client().Do(req)
	if err != nil {
		return "", "", err
	}
	defer resp.Body.Close()
	switch {
	case resp.StatusCode == http.StatusNotFound || resp.StatusCode == http.StatusMethodNotAllowed || resp.StatusCode == http.StatusNotImplemented:
		return "", "", &SignInFailure{Kind: FailNeedsApp, Host: hostOfURL(md.Register)}
	case resp.StatusCode/100 == 5:
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
		return "", "", &SignInFailure{Kind: FailServer, Host: hostOfURL(md.Register), Code: resp.StatusCode, Detail: bodyLine(body)}
	case resp.StatusCode/100 != 2:
		return "", "", &SignInFailure{Kind: FailRefused, Host: hostOfURL(md.Register), Detail: resp.Status + " to bento's registration"}
	}
	var r struct {
		ID     string `json:"client_id"`
		Secret string `json:"client_secret"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&r); err != nil || r.ID == "" {
		return "", "", &SignInFailure{Kind: FailRefused, Host: hostOfURL(md.Register), Detail: "no client id in its answer to bento's registration"}
	}
	return r.ID, r.Secret, nil
}

func (o *OAuth) Refresh(ctx context.Context, t Token) (Token, error) {
	if t.Refresh == "" {
		return Token{}, errors.New("the sign-in can't be refreshed")
	}
	form := url.Values{"grant_type": {"refresh_token"}, "refresh_token": {t.Refresh}, "client_id": {t.ClientID}}
	if t.Resource != "" {
		form.Set("resource", t.Resource)
	}
	ask, cancel := context.WithTimeout(ctx, o.askWithin())
	defer cancel()
	next, err := o.token(ask, t.TokenURL, form, t.ClientID, t.ClientSecret)
	if err != nil {
		return Token{}, o.silent(err, t.TokenURL, ctx)
	}
	if next.Refresh == "" {
		next.Refresh = t.Refresh
	}
	next.ClientID, next.ClientSecret, next.TokenURL, next.Resource, next.Account = t.ClientID, t.ClientSecret, t.TokenURL, t.Resource, t.Account
	return next, nil
}

func (o *OAuth) token(ctx context.Context, at string, form url.Values, id, secret string) (Token, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, at, strings.NewReader(form.Encode()))
	if err != nil {
		return Token{}, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")
	if secret != "" {
		req.SetBasicAuth(url.QueryEscape(id), url.QueryEscape(secret))
	}
	resp, err := o.client().Do(req)
	if err != nil {
		return Token{}, err
	}
	defer resp.Body.Close()
	var r struct {
		Access  string `json:"access_token"`
		Refresh string `json:"refresh_token"`
		Expires int    `json:"expires_in"`
		Error   string `json:"error"`
		Desc    string `json:"error_description"`
		IDToken string `json:"id_token"`
		Email   string `json:"email"`
	}
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	_ = json.Unmarshal(raw, &r)
	if resp.StatusCode/100 == 5 && r.Desc == "" && r.Error == "" {
		return Token{}, &SignInFailure{Kind: FailServer, Host: hostOfURL(at), Code: resp.StatusCode, Detail: bodyLine(raw)}
	}
	if resp.StatusCode != http.StatusOK || r.Access == "" {
		return Token{}, &tokenError{Code: r.Error, Desc: r.Desc, Status: resp.Status}
	}
	t := Token{Access: r.Access, Refresh: r.Refresh, At: o.now(), Account: accountOf(r.IDToken, r.Email)}
	if r.Expires > 0 {
		t.Expiry = o.now().Add(time.Duration(r.Expires) * time.Second)
	}
	return t, nil
}

func randomText(n int) string {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return base64.RawURLEncoding.EncodeToString(b)
}
