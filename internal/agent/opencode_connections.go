package agent

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
)

const opencodeListEvery = 250 * time.Millisecond

var errOpencodeNoIntegrations = errors.New("OpenCode didn't load its list of providers")

func (opencodeProvider) ReadOwnSignIns(ctx context.Context, l Launch) ([]core.ProviderConnection, error) {
	s, err := startOpencodeProcess(ctx, l, nil)
	if err != nil {
		return nil, err
	}
	defer s.Close()
	return s.connections(ctx, opencodeListEvery)
}

type opencodeIntegration struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Methods []struct {
		ID    string `json:"id"`
		Type  string `json:"type"`
		Label string `json:"label"`
	} `json:"methods"`
	Connections []struct {
		Type   string `json:"type"`
		ID     string `json:"id"`
		Method string `json:"method"`
		Name   string `json:"name"`
	} `json:"connections"`
}

func (s *OpencodeServer) connections(ctx context.Context, every time.Duration) ([]core.ProviderConnection, error) {
	for {
		var list []opencodeIntegration
		if err := s.call(ctx, http.MethodGet, "/api/integration", nil, &opencodeData{Data: &list}); err != nil {
			return nil, err
		}
		if len(list) > 0 {
			return connectedOf(list), nil
		}
		select {
		case <-ctx.Done():
			return nil, fmt.Errorf("%w: %w", errOpencodeNoIntegrations, ctx.Err())
		case <-time.After(every):
		}
	}
}

func connectedOf(list []opencodeIntegration) []core.ProviderConnection {
	out := []core.ProviderConnection{}
	for _, in := range list {
		for _, c := range in.Connections {
			if c.Type == "env" {
				out = append(out, core.ProviderConnection{ID: "env:" + c.Name, Name: in.Name, How: "$" + c.Name + " in your shell", Env: true, Provider: in.ID})
				continue
			}
			how := "API key"
			for _, m := range in.Methods {
				if m.ID != "" && m.ID == c.Method && m.Label != "" {
					how = m.Label
				}
			}
			if c.Method != "key" && how == "API key" {
				how = "Signed in"
			}
			out = append(out, core.ProviderConnection{ID: c.ID, Name: in.Name, How: how, Provider: in.ID, Key: c.Method == "key"})
		}
	}
	return out
}
