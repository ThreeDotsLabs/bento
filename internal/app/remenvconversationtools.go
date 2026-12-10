package app

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/concierge"
	"github.com/ThreeDotsLabs/bento/internal/core"
)

const remEnvConvParamWorktree = "conversation_worktree"

const convToolLimit = 100

type convListed struct {
	Conversation  string    `json:"conversation"`
	Agent         string    `json:"agent"`
	Title         string    `json:"title"`
	Worktree      string    `json:"worktree,omitempty"`
	SizeBytes     int64     `json:"size_bytes"`
	LastWritten   time.Time `json:"last_written"`
	CantBeCopied  string    `json:"cant_be_copied,omitempty"`
	OnThisMac     bool      `json:"on_this_mac,omitempty"`
	CopyOnThisMac string    `json:"copy_on_this_mac,omitempty"`
	CantOpen      string    `json:"cant_open,omitempty"`
	InQuestion    bool      `json:"in_question,omitempty"`
}

type convsListed struct {
	Environment    string       `json:"environment"`
	Total          int          `json:"total"`
	Conversations  []convListed `json:"conversations"`
	OlderServer    string       `json:"older_server,omitempty"`
	DoesntAnswer   string       `json:"doesnt_answer,omitempty"`
	RemovalDeletes string       `json:"removal_deletes,omitempty"`
	AgentsAgain    int          `json:"agents_running_again,omitempty"`
}

type listRemEnvsArgs struct {
	Conversations string `json:"conversations"`
	Limit         int    `json:"limit"`
}

func (a *App) listRemEnvConversations(ctx context.Context, caller concierge.Caller, args listRemEnvsArgs) (any, error) {
	var h core.RemEnv
	var err error
	if e := a.onLoop(ctx, func() {
		h, err = a.remEnvOfArg(args.Conversations)
		if err != nil {
			return
		}
		if !slices.ContainsFunc(a.remEnvsListed(caller), func(l remEnvListed) bool { return l.ID == h.ID }) {
			err = fmt.Errorf("you run in another remote environment: you list the conversations of your own alone")
			return
		}
		a.RefreshRemEnvConversations(h.ID)
	}); e != nil {
		return nil, e
	}
	if err != nil {
		return nil, err
	}
	var l core.RemEnvConversations
	for {
		read := false
		if e := a.onLoop(ctx, func() {
			var ok bool
			l, ok = a.RemEnvConversations(h.ID)
			read = ok && !l.Reading
		}); e != nil {
			return nil, e
		}
		if read {
			break
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(100 * time.Millisecond):
		}
	}
	out := convsListed{Environment: h.Name, Total: len(l.Rows), Conversations: []convListed{}, AgentsAgain: l.Again}
	if l.Err != "" {
		out.DoesntAnswer = h.Name + " doesn't answer: bento can't list its conversations (" + l.Err + ")"
	}
	if l.Older {
		update := ""
		if c := a.RemEnvCarried(h.Facts.Arch); c.Revision > h.Revision && c.Missing == "" {
			update = fmt.Sprintf("Update to %d…", c.Revision)
		}
		out.OlderServer = core.OlderListWords(h.Name, update)
	}
	limit := cmp.Or(args.Limit, convToolLimit)
	for i, r := range l.Rows {
		if i == limit {
			break
		}
		title := r.Title
		if r.Prompt != "" && title == r.Prompt {
			title = r.Kind.Name()
		}
		c := convListed{Conversation: r.Session, Agent: r.Kind.Name(), Title: title, Worktree: r.Worktree, SizeBytes: r.Size,
			LastWritten: r.Written, OnThisMac: r.OnMac, CantOpen: r.NoOpen, InQuestion: r.Asked}
		switch {
		case r.Copy != nil:
			c.OnThisMac = !r.Copy.Differs()
			c.CopyOnThisMac = strings.TrimSpace(core.WhySentence(r.Copy.Fact()) + " " + r.Copy.Keep())
		case r.Uncopyable != "":
			c.CantBeCopied = core.WhySentence(r.Uncopyable) + " " + core.KeepItWords(h.Name, r.Uncopyable, h.Facts.Home, r.Files)
		}
		if !c.OnThisMac {
			out.RemovalDeletes = "Remove bento's Server deletes every conversation listed here with on_this_mac false."
		}
		out.Conversations = append(out.Conversations, c)
	}
	return out, nil
}

func (a *App) remEnvOfArg(arg string) (core.RemEnv, error) {
	arg = strings.TrimSpace(arg)
	if h, ok := a.State.RemEnvByName(arg); ok {
		return h, nil
	}
	if h, ok := a.State.RemEnv(core.ID(arg)); ok {
		return h, nil
	}
	return core.RemEnv{}, fmt.Errorf("no remote environment named %q: list_remote_environments lists them", arg)
}

func (a *App) remEnvConversationRow(sc toolScope, row core.ApprovalItem, p map[string]string) (core.ApprovalItem, error) {
	for _, k := range []string{core.TabParamWorktree, core.TabParamDir, core.TabParamCommand, core.TabParamAgent, core.TabParamSandbox, core.TabParamInSandbox, core.TabParamFork, core.TabParamTerminal} {
		if p[k] != "" {
			return row, fmt.Errorf("%s is not for a conversation: name it by environment and conversation, as list_remote_environments' conversations do", k)
		}
	}
	h, err := a.remEnvOfArg(p[core.TabParamRemEnv])
	if err != nil {
		return row, err
	}
	session := strings.TrimSpace(p[core.TabParamConversation])
	l, _ := a.RemEnvConversations(h.ID)
	var c core.RemEnvConversation
	for _, r := range l.Rows {
		if r.Session == session {
			c = r
		}
	}
	switch {
	case c.Session == "":
		return row, fmt.Errorf("no conversation %q on %s as bento last read them: list_remote_environments' conversations lists them", session, h.Name)
	case c.NoOpen != "":
		return row, errors.New(c.NoOpen)
	}
	sp, _, ok := a.worktreeOf(c.WorktreeID)
	if !ok {
		return row, fmt.Errorf("its worktree %s is no longer on %s", c.Worktree, h.Name)
	}
	if !sc.allows(sp.ID) {
		return row, fmt.Errorf("%s is not a space you may open tabs in", sp.Name)
	}
	p[core.TabParamRemEnv], p[core.TabParamConversation] = string(h.ID), session
	p[remEnvConvParamWorktree] = string(c.WorktreeID)
	where := sp.Name + " / " + c.Worktree
	p[core.HandParamWhere] = where + " · on " + h.Name
	row.Title, row.Verb = "Open "+c.Title+" in "+where+", resumed", "Open"
	if _, open := a.State.TabOfConversation(session); open {
		row.Facts = append(row.Facts, core.RowFact{Kind: core.FactWaits, Text: "A tab runs it already: it comes to the front, nothing more starts"})
	} else {
		row.Facts = append(row.Facts, core.RowFact{Kind: core.FactWaits, Text: c.Kind.Name() + " starts on " + h.Name + " and resumes it"})
	}
	return row, nil
}

func (a *App) executeRemEnvConversationTab(it core.ApprovalItem, done rowDone) {
	p := it.Params
	remEnv, session := core.ID(p[core.TabParamRemEnv]), p[core.TabParamConversation]
	if err := a.OpenRemEnvConversation(remEnv, session, false); err != nil {
		done.onErr(err)
		return
	}
	out := map[string]string{}
	if t, ok := a.State.TabOfConversation(session); ok {
		out["tab"] = string(t.ID)
		for _, pn := range t.Panes {
			if pn.SessionID == session {
				if ag, ok := a.State.AgentForPane(pn.ID); ok {
					out["agent"] = string(ag.ID)
				}
			}
		}
	}
	done(rowResult{Out: out, Note: "opened conversation " + session + ", resumed"})
}

func decodeListRemEnvs(raw json.RawMessage) (listRemEnvsArgs, error) {
	var args listRemEnvsArgs
	if len(raw) == 0 {
		return args, nil
	}
	err := decode(raw, &args)
	return args, err
}
