package app

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"strings"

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
	var args struct {
		Space  string `json:"space"`
		Folder string `json:"folder"`
	}
	if json.Unmarshal(call.Input, &args) != nil {
		return agent.AskDeny("invalid project-read arguments")
	}
	if strings.TrimSpace(args.Folder) != "" {
		var allowed bool
		var why string
		if err := a.onLoop(ctx, func() { args.Space, allowed, why = a.folderReadHook(call, args.Folder) }); err != nil {
			return agent.AskDeny("bento stopped waiting for this read")
		}
		switch {
		case why != "":
			return agent.AskDeny(why)
		case allowed:
			return agent.AskAllow()
		}
	}
	if ok, why := a.askProjectRead(ctx, call, args.Space); !ok {
		return agent.AskDeny(why)
	}
	return agent.AskAllow()
}

func (a *App) folderReadHook(call agent.MCPCall, folder string) (space string, allowed bool, why string) {
	st, _ := a.State.ConciergeRuns()
	if st.Files == core.FilesOff || call.SessionID == "" || call.SessionID != a.State.Concierge.SessionID {
		return "", false, "the Concierge cannot read these files in this session"
	}
	_, sp, err := a.folderReadRoot(folder)
	switch {
	case err != nil:
		return "", false, err.Error()
	case sp.ID != "":
		return string(sp.ID), false, ""
	}
	return "", true, ""
}

func (a *App) askProjectRead(ctx context.Context, call agent.MCPCall, spaceArg string) (allowed bool, why string) {
	var decided bool
	var askID core.ID
	var space core.ID
	key := conciergeFilePermitKey(call.SessionID, call.Tool, call.Input)
	wait := make(chan core.MCPAskAnswered, 1)
	if err := a.onLoop(ctx, func() {
		st, _ := a.State.ConciergeRuns()
		if st.Files == core.FilesOff || call.SessionID == "" || call.SessionID != a.State.Concierge.SessionID {
			decided, why = true, "the Concierge cannot read these files in this session"
			return
		}
		sp, err := a.findSpace(a.scopeOf(core.CallerConcierge), spaceArg)
		if err != nil {
			decided, why = true, err.Error()
			return
		}
		if !st.AgentKind().ConciergeReadsThroughBento() && a.conciergeReachesSpace(sp) {
			decided, why = true, "the Concierge cannot read these files in this session"
			return
		}
		space = sp.ID
		perm := a.State.PermBook().Resolve(core.PermissionCall{Caller: core.CallerConcierge, SpaceID: space, Server: "bento", Tool: call.Tool, Mark: core.MarkUnknown})
		if perm.Off() {
			decided, why = true, projectReadsOff(perm, sp.Name)
			return
		}
		if st.Files == core.FilesAllow || perm.Runs() {
			decided, allowed = true, true
			return
		}
		text, fields := argsInFull(call.Input)
		a.apply(a.now(), core.AskMCPCall{Ask: core.MCPAsk{Caller: core.CallerConcierge, SpaceID: space, Server: "bento", Tool: call.Tool, Args: text, Fields: fields,
			Description: "Read project files in " + expandPath(a.Files, sp.Path), Asks: "Project files is Ask in Settings › Concierge", Why: "bento holds this read before opening any file", Mark: core.MarkReadOnly, At: a.now()}})
		asks := a.State.MCPAsksOf(core.CallerConcierge)
		if len(asks) == 0 {
			decided, why = true, "bento could not present the read permission"
			return
		}
		askID = asks[len(asks)-1].ID
		if a.mcpx.asks == nil {
			a.mcpx.asks = map[core.ID]chan core.MCPAskAnswered{}
		}
		a.mcpx.asks[askID] = wait
	}); err != nil {
		return false, "bento stopped waiting for this read"
	}
	if decided {
		return allowed, why
	}
	if askID == "" {
		return false, "this read has no permission"
	}
	select {
	case answer := <-wait:
		if answer.Ended || !answer.Allow {
			return false, "the project read was not approved"
		}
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
			return true, ""
		}
		return false, "the Concierge changed before the read was approved"
	case <-ctx.Done():
		a.post(func() {
			delete(a.mcpx.asks, askID)
			a.apply(a.now(), core.EndMCPAsks{Caller: core.CallerConcierge, ID: askID})
		})
		return false, "the read permission request ended"
	}
}
