package agent

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
)

func MirrorConversation(ctx context.Context, l Launch, exported json.RawMessage, dir string) (bool, error) {
	id, theirs, err := exportedMessages(exported)
	if err != nil {
		return false, err
	}
	s, err := startOpencodeProcess(ctx, l, nil)
	if err != nil {
		return false, err
	}
	defer s.Close()
	var mine json.RawMessage
	err = s.call(ctx, http.MethodGet, "/api/experimental/session/"+url.PathEscape(id)+"/export", nil, &opencodeData{Data: &mine})
	var oe *opencodeError
	switch {
	case errors.As(err, &oe) && oe.Status == http.StatusNotFound:
	case err != nil:
		return false, fmt.Errorf("reading this Mac's copy of OpenCode's conversation %s: %w", id, err)
	default:
		_, here, err := exportedMessages(mine)
		if err != nil {
			return false, err
		}
		if !mirrorReplaces(here, theirs) {
			return false, nil
		}
	}
	return true, s.takeIn(ctx, exported, id, dir)
}

func mirrorReplaces(here, theirs []string) bool {
	for _, m := range here {
		if !slices.Contains(theirs, m) {
			return false
		}
	}
	return len(theirs) > len(here)
}

func exportedMessages(exported json.RawMessage) (string, []string, error) {
	var body struct {
		Info struct {
			ID string `json:"id"`
		} `json:"info"`
		Messages []struct {
			ID   string `json:"id"`
			Info struct {
				ID string `json:"id"`
			} `json:"info"`
		} `json:"messages"`
	}
	if err := json.Unmarshal(exported, &body); err != nil || body.Info.ID == "" {
		return "", nil, errors.New("not a conversation OpenCode exported")
	}
	var ids []string
	for _, m := range body.Messages {
		id := m.ID
		if id == "" {
			id = m.Info.ID
		}
		if id != "" {
			ids = append(ids, id)
		}
	}
	return body.Info.ID, ids, nil
}

func ServerConversationLength(ctx context.Context, l Launch, session string) (n int, found bool, err error) {
	exported, found, err := ServerConversationExport(ctx, l, session)
	if err != nil || !found {
		return 0, false, err
	}
	_, msgs, err := exportedMessages(exported)
	return len(msgs), err == nil, err
}

func ServerConversationExport(ctx context.Context, l Launch, session string) (exported json.RawMessage, found bool, err error) {
	s, err := startOpencodeProcess(ctx, l, nil)
	if err != nil {
		return nil, false, err
	}
	defer s.Close()
	err = s.call(ctx, http.MethodGet, "/api/experimental/session/"+url.PathEscape(session)+"/export", nil, &opencodeData{Data: &exported})
	var oe *opencodeError
	switch {
	case errors.As(err, &oe) && oe.Status == http.StatusNotFound:
		return nil, false, nil
	case err != nil:
		return nil, false, fmt.Errorf("reading OpenCode's conversation %s: %w", session, err)
	case len(exported) == 0 || string(exported) == "null":
		return nil, false, nil
	}
	return exported, true, nil
}
