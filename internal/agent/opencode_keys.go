package agent

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"slices"
)

func OpencodeKeyOf(c OpencodeCredential) (key string, ok bool) {
	var v struct {
		Type string `json:"type"`
		Key  string `json:"key"`
	}
	if json.Unmarshal(c.Value, &v) != nil || v.Key == "" || (v.Type != "key" && v.Type != "api") {
		return "", false
	}
	return v.Key, true
}

func OpencodeKeyFor(creds []OpencodeCredential, integration string) (key string, ok bool) {
	var found string
	for _, c := range creds {
		k, isKey := OpencodeKeyOf(c)
		if !isKey || c.IntegrationID != integration {
			continue
		}
		if c.Active {
			return k, true
		}
		if found == "" {
			found = k
		}
	}
	return found, found != ""
}

func (s *OpencodeServer) ForgetKeyCopies(ctx context.Context, ids []string) (int, error) {
	if len(ids) == 0 {
		return 0, nil
	}
	have, err := s.credentials(ctx)
	if err != nil {
		return 0, err
	}
	gone := 0
	for _, c := range have {
		if _, isKey := OpencodeKeyOf(c); !isKey || !slices.Contains(ids, c.ID) {
			continue
		}
		if err := s.call(ctx, http.MethodDelete, "/api/credential/"+url.PathEscape(c.ID), nil, nil); err != nil {
			return gone, err
		}
		gone++
	}
	return gone, nil
}

func KeyIDs(creds []OpencodeCredential) []string {
	var out []string
	for _, c := range creds {
		if _, ok := OpencodeKeyOf(c); ok {
			out = append(out, c.ID)
		}
	}
	return out
}
