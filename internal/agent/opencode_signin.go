package agent

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
)

type OpencodeCredential struct {
	ID            string          `json:"id"`
	IntegrationID string          `json:"integrationID"`
	Label         string          `json:"label"`
	Active        bool            `json:"active"`
	Value         json.RawMessage `json:"value"`
}

type OpencodeSignIns interface {
	ImportCredentials(context.Context, []OpencodeCredential) (int, error)
}

var _ OpencodeSignIns = (*OpencodeServer)(nil)

func ExportOpencodeCredentials(ctx context.Context, l Launch) ([]OpencodeCredential, error) {
	s, err := startOpencodeProcess(ctx, l, nil)
	if err != nil {
		return nil, err
	}
	defer s.Close()
	return s.credentials(ctx)
}

func (s *OpencodeServer) credentials(ctx context.Context) ([]OpencodeCredential, error) {
	var out []OpencodeCredential
	if err := s.call(ctx, http.MethodGet, "/api/credential", nil, &opencodeData{Data: &out}); err != nil {
		return nil, err
	}
	return out, nil
}

func (s *OpencodeServer) ImportCredentials(ctx context.Context, creds []OpencodeCredential) (int, error) {
	have, err := s.credentials(ctx)
	if err != nil {
		return 0, err
	}
	ids, integrations := map[string]bool{}, map[string]bool{}
	for _, c := range have {
		ids[c.ID], integrations[c.IntegrationID] = true, true
	}
	took := 0
	for _, c := range creds {
		if c.ID == "" || c.IntegrationID == "" || ids[c.ID] {
			continue
		}
		body := map[string]any{"id": c.ID, "integrationID": c.IntegrationID, "label": c.Label, "value": c.Value,
			"activate": c.Active && !integrations[c.IntegrationID]}
		err := s.call(ctx, http.MethodPost, "/api/credential", body, nil)
		var refused *opencodeError
		if errors.As(err, &refused) && refused.Status == http.StatusConflict {
			continue
		}
		if err != nil {
			return took, err
		}
		took++
	}
	return took, nil
}
