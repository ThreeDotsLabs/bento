package agent

import (
	"bytes"
	"encoding/json"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
)

type TranscriptSchedule struct {
	calls map[string]string
	sc    core.AgentSchedule
	rest  []byte
}

func (t *TranscriptSchedule) Write(p []byte) (int, error) {
	t.rest = append(t.rest, p...)
	for {
		i := bytes.IndexByte(t.rest, '\n')
		if i < 0 {
			break
		}
		t.line(t.rest[:i])
		t.rest = t.rest[i+1:]
	}
	if len(t.rest) == 0 {
		t.rest = nil
	}
	return len(p), nil
}

func (t *TranscriptSchedule) Schedule() core.AgentSchedule {
	if len(t.rest) > 0 {
		t.line(t.rest)
		t.rest = nil
	}
	return t.sc
}

type transcriptLine struct {
	Type        string    `json:"type"`
	IsSidechain bool      `json:"isSidechain"`
	Timestamp   time.Time `json:"timestamp"`
	Message     struct {
		Content json.RawMessage `json:"content"`
	} `json:"message"`
	ToolUseResult json.RawMessage `json:"toolUseResult"`
}

type transcriptBlock struct {
	Type      string `json:"type"`
	ID        string `json:"id"`
	Name      string `json:"name"`
	ToolUseID string `json:"tool_use_id"`
}

var (
	toolUseMark    = []byte(`"tool_use"`)
	toolResultMark = []byte(`"toolUseResult"`)
)

func (t *TranscriptSchedule) line(b []byte) {
	call := bytes.Contains(b, toolUseMark) && namesSchedulingTool(b)
	answer := len(t.calls) > 0 && bytes.Contains(b, toolResultMark)
	if !call && !answer {
		return
	}
	var l transcriptLine
	if json.Unmarshal(b, &l) != nil || l.IsSidechain {
		return
	}
	var blocks []transcriptBlock
	if json.Unmarshal(l.Message.Content, &blocks) != nil {
		return
	}
	for _, bl := range blocks {
		switch {
		case l.Type == "assistant" && bl.Type == "tool_use" && Schedules(bl.Name):
			if t.calls == nil {
				t.calls = map[string]string{}
			}
			t.calls[bl.ID] = bl.Name
		case l.Type == "user" && bl.Type == "tool_result":
			name, ok := t.calls[bl.ToolUseID]
			if !ok {
				continue
			}
			delete(t.calls, bl.ToolUseID)
			ev := Event{Hook: HookPostToolUse, At: l.Timestamp, ToolName: name, ToolResponse: l.ToolUseResult}
			if sc, ok := ScheduleAfter(ev, t.sc); ok {
				t.sc = sc
			}
		}
	}
}

func namesSchedulingTool(b []byte) bool {
	for _, name := range []string{toolCronCreate, toolCronDelete, toolCronList, toolScheduleWakeup} {
		if bytes.Contains(b, []byte(`"`+name+`"`)) {
			return true
		}
	}
	return false
}
