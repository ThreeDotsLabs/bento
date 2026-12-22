package agent

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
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
	ForgetCopies(context.Context, []string) (int, error)
	ForgetKeyCopies(context.Context, []string) (int, error)
	GiveStandIns(context.Context, []OpencodeCredential) (int, error)
	ForgetStandInsBut(context.Context, []string) (int, error)
}

var _ OpencodeSignIns = (*OpencodeServer)(nil)

func ReadThisMacsSignIns(ctx context.Context, l Launch) ([]OpencodeCredential, error) {
	home, _ := l.Files.UserHomeDir()
	return ExportOpencodeCredentials(ctx, Launch{Files: l.Files, AgentKind: core.AgentOpencode, Command: "opencode", Dir: home, Shell: l.Files.Getenv("SHELL"),
		HookURL: "http://127.0.0.1:1/hook/sign-ins"})
}

func ExportOpencodeCredentials(ctx context.Context, l Launch) ([]OpencodeCredential, error) {
	s, err := startOpencodeProcess(ctx, l, nil)
	if err != nil {
		return nil, err
	}
	defer s.Close()
	creds, err := s.credentials(ctx)
	if err != nil || !renewsSoon(creds, time.Now()) {
		return creds, err
	}
	deadline := time.Now().Add(opencodeRenewWait)
	for time.Now().Before(deadline) && ctx.Err() == nil {
		var models []json.RawMessage
		if s.call(ctx, http.MethodGet, "/api/model", nil, &opencodeData{Data: &models}) == nil && len(models) > 0 {
			break
		}
		time.Sleep(200 * time.Millisecond)
	}
	return s.credentials(ctx)
}

const (
	opencodeRenewSoon = 5 * time.Minute
	opencodeRenewWait = 15 * time.Second
)

func renewsSoon(creds []OpencodeCredential, now time.Time) bool {
	for _, c := range creds {
		if _, ends, ok := AccessOf(c); ok && !ends.IsZero() && ends.Sub(now) < opencodeRenewSoon {
			return true
		}
	}
	return false
}

func RenewsSoon(c OpencodeCredential, now time.Time) bool {
	return renewsSoon([]OpencodeCredential{c}, now)
}

func (s *OpencodeServer) credentials(ctx context.Context) ([]OpencodeCredential, error) {
	var out []OpencodeCredential
	if err := s.call(ctx, http.MethodGet, "/api/credential", nil, &opencodeData{Data: &out}); err != nil {
		return nil, err
	}
	return out, nil
}

func (s *OpencodeServer) ImportCredentials(ctx context.Context, creds []OpencodeCredential) (int, error) {
	creds = Copyable(creds)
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
		if errors.As(err, &refused) && refused.Status >= 400 && refused.Status < 500 {
			continue
		}
		if err != nil {
			return took, err
		}
		took++
	}
	return took, nil
}

func Copyable(creds []OpencodeCredential) []OpencodeCredential {
	var out []OpencodeCredential
	for _, c := range creds {
		var v struct {
			Type string `json:"type"`
		}
		if json.Unmarshal(c.Value, &v) == nil && v.Type == "key" {
			out = append(out, c)
		}
	}
	return out
}

func (s *OpencodeServer) ForgetCopies(ctx context.Context, ids []string) (int, error) {
	if len(ids) == 0 {
		return 0, nil
	}
	have, err := s.credentials(ctx)
	if err != nil {
		return 0, err
	}
	gone := 0
	for _, c := range have {
		if !slices.Contains(ids, c.ID) || len(Copyable([]OpencodeCredential{c})) == 1 || isStandIn(c) {
			continue
		}
		if err := s.call(ctx, http.MethodDelete, "/api/credential/"+url.PathEscape(c.ID), nil, nil); err != nil {
			return gone, err
		}
		gone++
	}
	return gone, nil
}

func NotCopyable(creds []OpencodeCredential) []string {
	var out []string
	for _, c := range creds {
		if len(Copyable([]OpencodeCredential{c})) == 0 {
			out = append(out, c.ID)
		}
	}
	return out
}

const standInPrefix = "bento-stand-in:"

func StandInOf(c OpencodeCredential) (OpencodeCredential, bool) {
	var v map[string]any
	if json.Unmarshal(c.Value, &v) != nil || v["type"] != "oauth" {
		return OpencodeCredential{}, false
	}
	if len(ThroughBentoHosts(core.AgentOpencode)[c.IntegrationID]) == 0 {
		return OpencodeCredential{}, false
	}
	stand := map[string]any{"type": "oauth", "methodID": v["methodID"], "access": standInPrefix + c.ID, "refresh": "", "expires": 0}
	if m, ok := v["metadata"]; ok {
		stand["metadata"] = m
	}
	b, err := json.Marshal(stand)
	if err != nil {
		return OpencodeCredential{}, false
	}
	return OpencodeCredential{ID: c.ID, IntegrationID: c.IntegrationID, Label: c.Label, Active: c.Active, Value: b}, true
}

func StandInIDs(stands []OpencodeCredential) []string {
	ids := make([]string, 0, len(stands))
	for _, s := range stands {
		ids = append(ids, s.ID)
	}
	return ids
}

func StandInsOf(creds []OpencodeCredential) []OpencodeCredential {
	var out []OpencodeCredential
	for _, c := range creds {
		if s, ok := StandInOf(c); ok {
			out = append(out, s)
		}
	}
	return out
}

func isStandIn(c OpencodeCredential) bool {
	return strings.HasPrefix(accessOf(c), standInPrefix)
}

func accessOf(c OpencodeCredential) string {
	a, _, _ := AccessOf(c)
	return a
}

func AccessOf(c OpencodeCredential) (access string, expires time.Time, ok bool) {
	var v struct {
		Type    string `json:"type"`
		Access  string `json:"access"`
		Expires int64  `json:"expires"`
	}
	if json.Unmarshal(c.Value, &v) != nil || v.Type != "oauth" || v.Access == "" {
		return "", time.Time{}, false
	}
	if v.Expires > 0 {
		expires = time.UnixMilli(v.Expires)
	}
	return v.Access, expires, true
}

func StandInID(authorization string) (string, bool) {
	tok, ok := strings.CutPrefix(authorization, "Bearer ")
	if !ok {
		return "", false
	}
	id, ok := strings.CutPrefix(tok, standInPrefix)
	return id, ok && id != ""
}

func ThroughBentoConfig(body []byte) []byte {
	return bytes.ReplaceAll(body, []byte(`"transport":"websocket"`), []byte(`"transport":"http"`))
}

func (s *OpencodeServer) giveStandInsAgain(ctx context.Context) (int, error) {
	have, err := s.credentials(ctx)
	if err != nil {
		return 0, err
	}
	given := 0
	for _, c := range have {
		if !isStandIn(c) {
			continue
		}
		if err := s.call(ctx, http.MethodDelete, "/api/credential/"+url.PathEscape(c.ID), nil, nil); err != nil {
			return given, err
		}
		body := map[string]any{"id": c.ID, "integrationID": c.IntegrationID, "label": c.Label, "value": c.Value, "activate": c.Active}
		if err := s.call(ctx, http.MethodPost, "/api/credential", body, nil); err != nil {
			return given, err
		}
		given++
	}
	return given, nil
}

func (s *OpencodeServer) ForgetStandInsBut(ctx context.Context, keep []string) (int, error) {
	have, err := s.credentials(ctx)
	if err != nil {
		return 0, err
	}
	gone := 0
	for _, c := range have {
		if !isStandIn(c) || slices.Contains(keep, c.ID) {
			continue
		}
		if err := s.call(ctx, http.MethodDelete, "/api/credential/"+url.PathEscape(c.ID), nil, nil); err != nil {
			return gone, err
		}
		gone++
	}
	return gone, nil
}

func (s *OpencodeServer) GiveStandIns(ctx context.Context, stands []OpencodeCredential) (int, error) {
	have, err := s.credentials(ctx)
	if err != nil {
		return 0, err
	}
	given := 0
	for _, st := range stands {
		i := slices.IndexFunc(have, func(c OpencodeCredential) bool { return c.ID == st.ID })
		if i >= 0 && isStandIn(have[i]) && accessOf(have[i]) == accessOf(st) {
			continue
		}
		if i >= 0 {
			if err := s.call(ctx, http.MethodDelete, "/api/credential/"+url.PathEscape(st.ID), nil, nil); err != nil {
				return given, err
			}
		}
		body := map[string]any{"id": st.ID, "integrationID": st.IntegrationID, "label": st.Label, "value": st.Value, "activate": true}
		if err := s.call(ctx, http.MethodPost, "/api/credential", body, nil); err != nil {
			return given, err
		}
		given++
	}
	return given, nil
}

type ReadSignIns func(context.Context, Launch) ([]OpencodeCredential, error)

type CarriedSignIns struct {
	reading sync.Mutex
	mu      sync.Mutex
	creds   []OpencodeCredential
	until   time.Time
	at      time.Time
	gen     int
}

func (c *CarriedSignIns) Keep(creds []OpencodeCredential, now, until time.Time) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.keep(creds, now, until)
}

func (c *CarriedSignIns) keep(creds []OpencodeCredential, now, until time.Time) {
	if !slices.Equal(tokensOf(c.creds), tokensOf(creds)) {
		c.gen++
	}
	c.creds, c.until, c.at = creds, until, now
}

type CarriedToken struct {
	ID, Access string
	Ends       time.Time
}

func tokensOf(creds []OpencodeCredential) []CarriedToken {
	var out []CarriedToken
	for _, c := range creds {
		if _, ok := StandInOf(c); !ok {
			continue
		}
		if access, ends, ok := AccessOf(c); ok {
			out = append(out, CarriedToken{ID: c.ID, Access: access, Ends: ends})
		}
	}
	return out
}

func (c *CarriedSignIns) Tokens() ([]CarriedToken, int) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return tokensOf(c.creds), c.gen
}

func (c *CarriedSignIns) Due(now time.Time, every time.Duration) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.at.IsZero() {
		return true
	}
	if now.Sub(c.at) < time.Minute {
		return false
	}
	return now.Sub(c.at) >= every || renewsSoon(c.creds, now.Add(time.Minute))
}

func (c *CarriedSignIns) Read(ctx context.Context, now, until time.Time, read ReadSignIns, l Launch) error {
	if read == nil {
		return errors.New("bento can't read this Mac's sign-ins")
	}
	creds, err := read(ctx, l)
	if err != nil {
		return err
	}
	c.Keep(creds, now, until)
	return nil
}

func (c *CarriedSignIns) Access(ctx context.Context, id string, fresh bool, now, until time.Time, read ReadSignIns, l Launch) (string, error) {
	c.reading.Lock()
	defer c.reading.Unlock()
	c.mu.Lock()
	cred, found := credOf(c.creds, id)
	stale := fresh || !now.Before(c.until) || !found || RenewsSoon(cred, now)
	c.mu.Unlock()
	if stale {
		if read == nil {
			return "", errors.New("bento can't read this Mac's sign-ins")
		}
		creds, err := read(ctx, l)
		if err != nil {
			return "", fmt.Errorf("reading this Mac's sign-ins: %w", err)
		}
		c.Keep(creds, now, until)
		cred, found = credOf(creds, id)
	}
	if !found {
		return "", errors.New("OpenCode on this Mac no longer has this sign-in: sign in again in Settings › Accounts › OpenCode, then restart the tab")
	}
	access, _, ok := AccessOf(cred)
	if !ok {
		return "", errors.New("OpenCode on this Mac keeps this sign-in as something bento can't carry")
	}
	return access, nil
}

func credOf(creds []OpencodeCredential, id string) (OpencodeCredential, bool) {
	i := slices.IndexFunc(creds, func(c OpencodeCredential) bool { return c.ID == id })
	if i < 0 {
		return OpencodeCredential{}, false
	}
	return creds[i], true
}
