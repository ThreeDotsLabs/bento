package machelper

import (
	"bufio"
	"context"
	"io"
	"net/http"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/agent"
	"github.com/ThreeDotsLabs/bento/internal/helper"
)

func (l Link) AskRelay(ctx context.Context, relay string, r helper.RelayAsk) (helper.RelayAnswer, error) {
	var body io.Reader
	if r.Body != "" {
		body = strings.NewReader(r.Body)
	}
	req, err := http.NewRequestWithContext(ctx, r.Method, "http://"+relay+r.Path, body)
	if err != nil {
		return helper.RelayAnswer{}, err
	}
	if r.Body != "" {
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Accept", "application/json, text/event-stream")
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return helper.RelayAnswer{}, err
	}
	defer resp.Body.Close()
	return answerOf(resp), nil
}

func answerOf(resp *http.Response) helper.RelayAnswer {
	line, _ := bufio.NewReader(io.LimitReader(resp.Body, 4096)).ReadString('\n')
	return helper.RelayAnswer{Status: resp.StatusCode, Refused: resp.Header.Get(agent.HeaderRefused), Line: strings.TrimSpace(line)}
}
