package mcp

import (
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"time"
)

const (
	GoogleFilePrefix  = "client_secret_"
	GoogleFileSuffix  = ".json"
	GoogleClientsPage = "https://console.cloud.google.com/auth/clients"
	GoogleClientMax   = 64 << 10
)

type GoogleClient struct {
	Path     string
	Name     string
	Mod      time.Time
	ClientID string
	Secret   string
	Err      string
}

type GoogleClients struct {
	Downloads []GoogleClient
	Denied    bool
	Chosen    GoogleClient
}

var ErrNotGoogleClient = errors.New("not a Google client file: Google Cloud › Clients › your client › Download JSON saves one")

func ParseGoogleClient(b []byte) (id, secret string, err error) {
	var f map[string]struct {
		ClientID     string `json:"client_id"`
		ClientSecret string `json:"client_secret"`
	}
	if json.Unmarshal(b, &f) != nil {
		return "", "", ErrNotGoogleClient
	}
	for _, k := range []string{"installed", "web"} {
		c, ok := f[k]
		if ok && strings.HasSuffix(c.ClientID, GoogleClientSuffix) && c.ClientSecret != "" {
			return c.ClientID, c.ClientSecret, nil
		}
	}
	return "", "", ErrNotGoogleClient
}

func IsGoogleClientName(name string) bool {
	return strings.HasPrefix(name, GoogleFilePrefix) && strings.HasSuffix(name, GoogleFileSuffix)
}

func (g GoogleClients) For(clientID string) (GoogleClient, int) {
	var found []GoogleClient
	for _, c := range g.Downloads {
		if c.Err == "" && clientID != "" && c.ClientID == clientID {
			found = append(found, c)
		}
	}
	if len(found) == 0 {
		return GoogleClient{}, 0
	}
	return found[0], len(found)
}

func (g GoogleClients) Other(clientID string) (GoogleClient, bool) {
	for _, c := range g.Downloads {
		if c.Err == "" && c.ClientID != clientID {
			return c, true
		}
	}
	return GoogleClient{}, false
}

func NewestFirst(cs []GoogleClient) {
	slices.SortStableFunc(cs, func(a, b GoogleClient) int { return b.Mod.Compare(a.Mod) })
}
