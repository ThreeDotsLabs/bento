package usage

import (
	"encoding/json"
	"fmt"
	"runtime"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/adapters/spawn"
	"github.com/ThreeDotsLabs/bento/internal/claudestore"
	"github.com/ThreeDotsLabs/bento/internal/files"
)

type Credentials struct {
	AccessToken  string
	ExpiresAt    time.Time
	Subscription string
	Tier         string
}

func (c Credentials) Plan() string {
	sub := strings.TrimSpace(c.Subscription)
	if sub == "" {
		return ""
	}
	name := strings.ToUpper(sub[:1]) + sub[1:]
	if i := strings.LastIndex(c.Tier, "_"+sub+"_"); i >= 0 {
		if mult := c.Tier[i+len(sub)+2:]; strings.HasSuffix(mult, "x") {
			return name + " " + mult
		}
	}
	return name
}

func ReadCredentials(fsys files.FS) (Credentials, error) {
	var kc claudestore.Keychain
	if runtime.GOOS == "darwin" {
		kc = claudestore.Security{Run: func(c spawn.Cmd) ([]byte, []byte, error) {
			c.Env = fsys.Environ()
			return c.Output()
		}}
	}
	si, err := claudestore.Store{Files: fsys, Keychain: kc}.Read()
	if err != nil {
		if claudestore.KindOf(err) == claudestore.NoItem {
			return Credentials{}, ErrNoCredentials
		}
		return Credentials{}, fmt.Errorf("claude usage: %w", err)
	}
	return parseCredentials(si.JSON)
}

func parseCredentials(b []byte) (Credentials, error) {
	var raw struct {
		OAuth *struct {
			AccessToken      string  `json:"accessToken"`
			ExpiresAt        float64 `json:"expiresAt"`
			SubscriptionType string  `json:"subscriptionType"`
			RateLimitTier    string  `json:"rateLimitTier"`
		} `json:"claudeAiOauth"`
	}
	if err := json.Unmarshal(b, &raw); err != nil {
		return Credentials{}, fmt.Errorf("claude usage: credentials: %w", err)
	}
	if raw.OAuth == nil || strings.TrimSpace(raw.OAuth.AccessToken) == "" {
		return Credentials{}, ErrNoCredentials
	}
	c := Credentials{
		AccessToken:  strings.TrimSpace(raw.OAuth.AccessToken),
		Subscription: raw.OAuth.SubscriptionType,
		Tier:         raw.OAuth.RateLimitTier,
	}
	if raw.OAuth.ExpiresAt > 0 {
		c.ExpiresAt = time.UnixMilli(int64(raw.OAuth.ExpiresAt))
	}
	return c, nil
}
