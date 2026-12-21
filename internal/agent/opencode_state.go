package agent

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"time"
)

func FollowOpencodeState(ctx context.Context, base, password, session string, say func(hook string)) {
	tr := newOpencodeEvents("")
	tr.follow(session)
	snap := SessionSnapshot{ThreadID: session, ContextUsed: -1}
	client := &http.Client{}
	backoff := 200 * time.Millisecond
	for ctx.Err() == nil {
		if followOpencodeOnce(ctx, client, base, password, func(raw opencodeRawEvent) {
			evs, _ := tr.feed(raw, &snap)
			tr.takeAsks()
			tr.takeReplied()
			for _, ev := range evs {
				if ev.SessionID == "" || ev.SessionID == session {
					say(ev.Hook)
				}
			}
		}) {
			backoff = 200 * time.Millisecond
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(backoff):
		}
		backoff = min(backoff*2, 5*time.Second)
	}
}

func followOpencodeOnce(ctx context.Context, client *http.Client, base, password string, feed func(opencodeRawEvent)) (ok bool) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+"/api/event", nil)
	if err != nil {
		return false
	}
	req.SetBasicAuth(opencodeUser, password)
	req.Header.Set("Accept", "text/event-stream")
	res, err := client.Do(req)
	if err != nil {
		return false
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return false
	}
	r := bufio.NewReaderSize(res.Body, 64<<10)
	var data []byte
	over := false
	handle := func() {
		var raw opencodeRawEvent
		if len(data) > 0 && !over && json.Unmarshal(data, &raw) == nil && raw.Type != "" {
			feed(raw)
		}
		data, over = data[:0], false
	}
	for {
		line, err := r.ReadBytes('\n')
		line = bytes.TrimRight(line, "\r\n")
		switch {
		case len(line) == 0 && err == nil:
			handle()
		case over:
		case bytes.HasPrefix(line, []byte("data:")):
			if len(data) > 0 {
				data = append(data, '\n')
			}
			data = append(data, bytes.TrimPrefix(bytes.TrimPrefix(line, []byte("data:")), []byte(" "))...)
			if len(data) > 4<<20 {
				data, over = data[:0], true
			}
		}
		if err != nil {
			handle()
			return true
		}
	}
}
