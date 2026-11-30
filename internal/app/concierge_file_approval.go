package app

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"

	"github.com/ThreeDotsLabs/bento/internal/agent"
	"github.com/ThreeDotsLabs/bento/internal/core"
)

func conciergeFilePermitKey(session, tool string, raw json.RawMessage) string {
	var value any
	if json.Unmarshal(raw, &value) == nil {
		raw, _ = json.Marshal(value)
	}
	sum := sha256.Sum256(append([]byte(session+"\x00"+tool+"\x00"), raw...))
	return hex.EncodeToString(sum[:])
}

func (a *App) askConciergeProjectRead(ctx context.Context, call agent.MCPCall) []byte {
	var immediate []byte
	var askID core.ID
	var space core.ID
	key := conciergeFilePermitKey(call.SessionID, call.Tool, call.Input)
	wait := make(chan core.MCPAskAnswered, 1)
	if err := a.onLoop(ctx, func() {
		st, _ := a.State.ConciergeRuns()
		if st.AgentKind() != core.AgentCodex || st.Files == core.FilesOff || call.SessionID == "" || call.SessionID != a.State.Concierge.SessionID {
			immediate = agent.AskDeny("the Concierge cannot read these files in this session")
			return
		}
		var args struct {
			Space string `json:"space"`
		}
		if json.Unmarshal(call.Input, &args) != nil {
			immediate = agent.AskDeny("invalid project-read arguments")
			return
		}
		sp, err := a.findSpace(a.scopeOf(core.CallerConcierge), args.Space)
		if err != nil {
			immediate = agent.AskDeny(err.Error())
			return
		}
		space = sp.ID
		perm := a.State.PermBook().Resolve(core.PermissionCall{Caller: core.CallerConcierge, SpaceID: space, Server: "bento", Tool: call.Tool, Mark: core.MarkUnknown})
		if perm.Off() {
			immediate = agent.AskDeny(projectReadsOff(perm, sp.Name))
			return
		}
		if st.Files == core.FilesAllow || perm.Runs() {
			immediate = agent.AskAllow()
			return
		}
		text, fields := argsInFull(call.Input)
		a.apply(a.now(), core.AskMCPCall{Ask: core.MCPAsk{Caller: core.CallerConcierge, SpaceID: space, Server: "bento", Tool: call.Tool, Args: text, Fields: fields,
			Description: "Read project files in " + expandPath(a.Files, sp.Path), Asks: "Project files is Ask in Settings › Concierge", Why: "bento holds this read before opening any file", Mark: core.MarkReadOnly, At: a.now()}})
		asks := a.State.MCPAsksOf(core.CallerConcierge)
		if len(asks) == 0 {
			immediate = agent.AskDeny("bento could not present the read permission")
			return
		}
		askID = asks[len(asks)-1].ID
		if a.mcpx.asks == nil {
			a.mcpx.asks = map[core.ID]chan core.MCPAskAnswered{}
		}
		a.mcpx.asks[askID] = wait
	}); err != nil {
		return agent.AskDeny("bento stopped waiting for this read")
	}
	if immediate != nil {
		return immediate
	}
	if askID == "" {
		return agent.AskDeny("this read has no permission")
	}
	select {
	case answer := <-wait:
		if answer.Ended || !answer.Allow {
			return agent.AskDeny("the project read was not approved")
		}
		allowed := false
		_ = a.onLoop(ctx, func() {
			if ctx.Err() != nil || a.State.Concierge.SessionID != call.SessionID || a.State.Settings.Concierge.Files == core.FilesOff {
				return
			}
			permission := a.State.PermBook().Resolve(core.PermissionCall{Caller: core.CallerConcierge, SpaceID: space, Server: "bento", Tool: call.Tool, Mark: core.MarkUnknown})
			if permission.Off() {
				return
			}
			if permission.Runs() {
				allowed = true
				return
			}
			if a.conc.filePermits == nil {
				a.conc.filePermits = map[string]int{}
			}
			a.conc.filePermits[key]++
			allowed = true
		})
		if allowed {
			return agent.AskAllow()
		}
		return agent.AskDeny("the Concierge changed before the read was approved")
	case <-ctx.Done():
		a.post(func() {
			delete(a.mcpx.asks, askID)
			a.apply(a.now(), core.EndMCPAsks{Caller: core.CallerConcierge, ID: askID})
		})
		return agent.AskDeny("the read permission request ended")
	}
}
