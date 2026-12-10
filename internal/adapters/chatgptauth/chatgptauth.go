package chatgptauth

import (
	"bytes"
	"cmp"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/secretdest"
)

var (
	TokenURL  = "https://auth.openai.com/oauth/token"
	RevokeURL = "https://auth.openai.com/oauth/revoke"
)

const ClientID = "app_EMoamEEZ73f0CkXaXp7hrann"

const (
	RenewWindow   = 5 * time.Minute
	RenewInterval = 8 * 24 * time.Hour
)

var ErrGone = errors.New("this remote environment's ChatGPT sign-in can't be renewed: sign in again for it on its page")

func Exp(token string) time.Time {
	parts := strings.Split(token, ".")
	if len(parts) < 2 {
		return time.Time{}
	}
	b, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return time.Time{}
	}
	var c struct {
		Exp int64 `json:"exp"`
	}
	if json.Unmarshal(b, &c) != nil || c.Exp == 0 {
		return time.Time{}
	}
	return time.Unix(c.Exp, 0)
}

func Due(access string, lastRefresh, now time.Time) string {
	if exp := Exp(access); !exp.IsZero() {
		if !exp.After(now.Add(RenewWindow)) {
			return "proactive_expiry"
		}
		return ""
	}
	if !lastRefresh.IsZero() && now.Sub(lastRefresh) > RenewInterval {
		return "scheduled"
	}
	return ""
}

type Tokens struct {
	Access  string `json:"access_token"`
	Refresh string `json:"refresh_token"`
	ID      string `json:"id_token"`
}

var client = &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

func Renew(ctx context.Context, refresh, reason string) (Tokens, error) {
	return RenewAt(ctx, TokenURL, refresh, reason)
}

func RenewAt(ctx context.Context, tokenURL, refresh, reason string) (Tokens, error) {
	if err := secretdest.Check(tokenURL); err != nil {
		return Tokens{}, fmt.Errorf("the sign-in's address can't be sent a refresh token: %w", err)
	}
	body, _ := json.Marshal(map[string]string{"grant_type": "refresh_token", "client_id": ClientID, "refresh_token": refresh, "refresh_reason": reason})
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, tokenURL, bytes.NewReader(body))
	if err != nil {
		return Tokens{}, err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		return Tokens{}, err
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode != http.StatusOK {
		code := errorCode(b)
		if resp.StatusCode == http.StatusUnauthorized || strings.HasPrefix(code, "refresh_token_") || resp.StatusCode == http.StatusBadRequest && strings.EqualFold(code, "invalid_grant") {
			return Tokens{}, ErrGone
		}
		return Tokens{}, refused("OpenAI", resp.StatusCode, b)
	}
	var out Tokens
	if json.Unmarshal(b, &out) != nil || out.Access == "" {
		return Tokens{}, errors.New("renewing the sign-in: an answer without an access token")
	}
	return out, nil
}

func errorCode(b []byte) string {
	var e struct {
		Error json.RawMessage `json:"error"`
		Code  string          `json:"code"`
	}
	_ = json.Unmarshal(b, &e)
	var inner struct {
		Code string `json:"code"`
	}
	if json.Unmarshal(e.Error, &inner) == nil && inner.Code != "" {
		return inner.Code
	}
	var s string
	if json.Unmarshal(e.Error, &s) == nil && s != "" {
		return s
	}
	return e.Code
}

func Revoke(ctx context.Context, refresh string) error {
	body, _ := json.Marshal(map[string]string{"token": refresh, "token_type_hint": "refresh_token", "client_id": ClientID})
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, RevokeURL, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	_ = resp.Body.Close()
	if resp.StatusCode/100 != 2 {
		return fmt.Errorf("OpenAI answered %s", resp.Status)
	}
	return nil
}

func answerMessage(b []byte) string {
	var e struct {
		Description string          `json:"error_description"`
		Message     string          `json:"message"`
		Error       json.RawMessage `json:"error"`
	}
	if json.Unmarshal(b, &e) != nil {
		return ""
	}
	var inner struct {
		Message string `json:"message"`
	}
	_ = json.Unmarshal(e.Error, &inner)
	return strings.TrimSpace(cmp.Or(e.Description, inner.Message, e.Message))
}

func refused(who string, code int, answer []byte) error {
	why := fmt.Sprintf("%s didn't renew the sign-in (HTTP %d).", who, code)
	if msg := answerMessage(answer); msg != "" {
		why += " " + who + " said: " + msg
	}
	return errors.New(why)
}
