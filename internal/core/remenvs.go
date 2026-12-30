package core

import (
	"cmp"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/remenv"
	"github.com/ThreeDotsLabs/bento/internal/semver"
)

type RemEnv struct {
	ID                 ID                   `json:"id"`
	Name               string               `json:"name"`
	Target             remenv.Target        `json:"target"`
	Added              time.Time            `json:"added"`
	InstallID          string               `json:"installId,omitempty"`
	Facts              remenv.Facts         `json:"facts"`
	Looked             time.Time            `json:"looked,omitzero"`
	Sent               []remenv.SentServer  `json:"sent,omitempty"`
	Choice             remenv.Choice        `json:"choice"`
	Setup              RemEnvSetup          `json:"setup"`
	Revision           uint64               `json:"revision,omitempty"`
	Version            semver.Version       `json:"version,omitzero"`
	Docker             remenv.DockerAnswer  `json:"docker,omitempty"`
	Tools              bool                 `json:"tools,omitempty"`
	MCP                bool                 `json:"mcp,omitempty"`
	UsageLost          uint64               `json:"usageLost,omitempty"`
	Keys               []ID                 `json:"keys,omitempty"`
	OpencodeSignIn     string               `json:"opencodeSignIn,omitempty"`
	UpdateOffered      uint64               `json:"updateOffered,omitempty"`
	UpdateWhenIdle     bool                 `json:"updateWhenIdle,omitempty"`
	UpdateOfferedBuild string               `json:"updateOfferedBuild,omitempty"`
	Device             string               `json:"device,omitempty"`
	Unverified         *RemEnvUnverified    `json:"isolationNotVerified,omitempty"`
	ServerRemoval      *RemEnvServerRemoval `json:"serverRemoval,omitempty"`
	NoKeys             bool                 `json:"noKeys,omitempty"`
}

type RemEnvServerRemoval struct {
	Began time.Time `json:"began"`
	Done  []string  `json:"done,omitempty"`
	Asked int       `json:"asked,omitempty"`
	Ended int       `json:"ended,omitempty"`
	Said  bool      `json:"said,omitempty"`
}

func (r RemEnvServerRemoval) Words() string {
	if len(r.Done) == 0 {
		return "nothing was done yet"
	}
	return strings.Join(r.Done, ", ")
}

func CutServerRemovalLine(name string, r RemEnvServerRemoval) string {
	if r.Asked > 0 {
		return "bento quit while Remove bento's Server waited for your answer about " + pluralWord(r.Asked, "conversation", "conversations") +
			" only on " + name + ": nothing was removed"
	}
	return "bento quit while it removed its server from " + name + ": " + r.Words()
}

func ServerAskCutNotice(id ID, place string, r RemEnvServerRemoval) Notice {
	body := "It stopped while waiting for your answer about " + pluralWord(r.Asked, "conversation", "conversations") + " bento couldn't copy to This Mac. Nothing was removed, so bento's server and " +
		map[bool]string{true: "that conversation", false: "those conversations"}[r.Asked == 1] + " are still on " + place + "."
	switch {
	case r.Ended == 1:
		body += " The agent there was stopped first; use Restart on its tab."
	case r.Ended > 1:
		body += " The " + fmt.Sprint(r.Ended) + " agents there were stopped first; use Restart on their tabs."
	}
	body += " Run Remove bento's Server… again to retry."
	return Notice{Title: "bento quit while Remove bento's Server waited for your answer on " + place, Body: body,
		Kind: ServerAskCutKind, RemEnvID: id, Open: AskRemoveRemEnvServer{ID: id}, OpenLabel: "Remove bento's Server…"}
}

const ServerAskCutKind = "server-ask-cut"

type AskRemoveRemEnvServer struct{ ID ID }

func (AskRemoveRemEnvServer) isCommand() {}

type RemEnvUnverified struct {
	At    time.Time `json:"at"`
	Space ID        `json:"space,omitempty"`
}

type SetRemEnvUnverified struct {
	ID         ID
	Unverified *RemEnvUnverified
}

func (SetRemEnvUnverified) isCommand() {}

func (s *State) RemEnvUnverifiedWords(h RemEnv) string {
	u := h.Unverified
	if u == nil {
		return ""
	}
	who := "Its isolation isn't verified"
	if sp, ok := s.Space(u.Space); ok && u.Space != "" {
		who = "The isolation of " + sp.Name + " there isn't verified"
	}
	return who + ": the checks didn't run on " + DayOf(u.At) + ", " + ClockOf(u.At) + "."
}

var NewDeviceID = func() string {
	var b [8]byte
	if _, err := rand.Read(b[:]); err != nil {
		panic(err)
	}
	return hex.EncodeToString(b[:])
}

func RemEnvAgentFolder(device string, wt ID) string {
	return "bento-claude-" + device + "-" + string(wt)
}

func (w Worktree) AgentFolder() string {
	if w.RemEnvFolder != "" {
		return w.RemEnvFolder
	}
	return "bento-claude-" + string(w.ID)
}

const (
	KindAddRemEnv          ApprovalKind = "add_remote_environment"
	KindRemoveRemEnv       ApprovalKind = "remove_remote_environment"
	KindUpdateRemEnv       ApprovalKind = "update_remote_environment"
	KindSetRemEnvFolder    ApprovalKind = "set_remote_environment_folder"
	KindRemoveRemEnvServer ApprovalKind = "remove_remote_environment_server"
)

const (
	RemEnvParamDest       = "destination"
	RemEnvParamPort       = "port"
	RemEnvParamKey        = "key"
	RemEnvParamJump       = "jump"
	RemEnvParamRef        = "environment"
	RemEnvParamID         = "environment_id"
	RemEnvParamFolder     = "folder"
	RemEnvParamName       = "environment_name"
	RemEnvParamAskerThere = "asker_there"
)

func (s *State) RemEnvSetupUse(carried uint64) remenv.UseAccount {
	acc, ok := s.DefaultAccount(AgentClaude)
	switch {
	case ok && acc.SignsInItself() && carried >= RemEnvPlanSignInSince:
		return remenv.UseAccount{Name: acc.Name, SignIn: true}
	case ok:
		return remenv.UseAccount{Name: acc.Name, Keys: true}
	}
	return remenv.UseAccount{Name: "Claude Code's own sign-in", Keys: true}
}

func (h RemEnv) Account() string { return remenv.Name(h.Facts.Account, h.Name) }

type SetupState string

const (
	SetupLooked  SetupState = ""
	SetupRunning SetupState = "running"
	SetupWaits   SetupState = "waits"
	SetupFailed  SetupState = "failed"
	SetupNotNow  SetupState = "not-now"
	SetupDone    SetupState = "done"
)

type RemEnvSetup struct {
	State SetupState   `json:"state,omitempty"`
	Began time.Time    `json:"began,omitzero"`
	Ended time.Time    `json:"ended,omitzero"`
	Steps []RemEnvStep `json:"steps,omitempty"`
}

const (
	RemEnvStepServer  = "server"
	RemEnvStepDocker  = "docker"
	RemEnvStepSandbox = "sandbox"
	RemEnvStepSignIn  = "signin"
	RemEnvStepImage   = "image"
)

type RemEnvStep struct {
	ID          string        `json:"id"`
	Name        string        `json:"name"`
	State       StepState     `json:"state"`
	Detail      string        `json:"detail,omitempty"`
	Done        int64         `json:"done,omitempty"`
	Total       int64         `json:"total,omitempty"`
	Began       time.Time     `json:"began,omitzero"`
	Took        time.Duration `json:"took,omitempty"`
	Typical     time.Duration `json:"typical,omitempty"`
	Forecast    time.Duration `json:"forecast,omitempty"`
	Output      string        `json:"output,omitempty"`
	ServerOlder string        `json:"serverOlder,omitempty"`
}

const StepWaits StepState = "waits"

const RemEnvAgentsSince = 5

const RemEnvWorktreeFromSince = 11

func (h RemEnv) StartWhy(from string) string {
	if h.Revision >= RemEnvWorktreeFromSince {
		return ""
	}
	return h.NeedsNewerServer("a worktree from " + from)
}

func (h RemEnv) NeedsNewerServer(what string) string {
	return needsNewerServer(what, h.Name)
}

func needsNewerServer(what, name string) string {
	return what + " needs a newer server on " + name + ": " + UpdateRemEnvWay(name)
}

func (h RemEnv) updateWay() string { return UpdateRemEnvWay(h.Name) }

func UpdateRemEnvWay(name string) string {
	return "Settings › Remote Environments › " + name + " › " + UpdateRemEnvLabel(name)
}

const RemEnvNetworkSince = 12

const RemEnvNetPartsSince = 93

const RemEnvShellSince = 52

const RemEnvKeysSince = 16

const RemEnvSpaceToolsSince = 29

const RemEnvOpencodeSince = 22

const RemEnvCodexSince = 25

const RemEnvOpencodeSignInSince = 97

const RemEnvPlanSignInSince = 67

const RemEnvSetAsideSince = 69

const RemEnvUsageSince = 32

func (s *State) RemEnvPlaceWhy(h RemEnv, space ID, now time.Time) string {
	if why := h.NotYet(); why != "" {
		return why
	}
	if h.Setup.State != SetupDone || h.Revision == 0 {
		return "isn't set up yet (open its tab to run Set Up)"
	}
	if h.Revision < RemEnvAgentsSince {
		return "needs a newer server: " + h.updateWay()
	}
	acc, ok := Account{}, false
	if space != "" {
		acc, _, ok = s.SpaceAccount(space, AgentClaude)
	}
	if !ok {
		acc, ok = s.DefaultAccount(AgentClaude)
	}
	if ok && acc.SignsInItself() && !s.PlaceIn(h.ID).PlansSignInHere() {
		return "needs a newer server for a Claude plan: " + h.updateWay()
	}
	return ""
}

func (h RemEnv) NotYet() string {
	if h.Setup.State == SetupDone {
		return ""
	}
	done := map[string]bool{}
	image := StepState("none")
	for _, st := range h.Setup.Steps {
		done[st.ID] = st.State == StepDone
		if st.ID == RemEnvStepImage {
			image = st.State
		}
	}
	switch image {
	case StepNow:
		return "setting up: building the sandbox's image"
	case StepTodo, StepFailed:
		if done[RemEnvStepServer] && done[RemEnvStepDocker] && done[RemEnvStepSandbox] && done[RemEnvStepSignIn] {
			return "agents can't start here yet: the sandbox's image isn't built"
		}
	}
	if !done[RemEnvStepServer] && h.Revision == 0 && h.Facts.Server.Newest() == 0 {
		return "agents can't start here yet: bento's server isn't installed"
	}
	if !done[RemEnvStepDocker] && !h.dockerThere() {
		return "agents can't start here yet: no Docker"
	}
	if !done[RemEnvStepSandbox] {
		return "agents can't start here yet: sandbox hasn't been tested"
	}
	return "agents can't start here yet: not set up"
}

func (h RemEnv) dockerThere() bool {
	d := h.Facts.Docker
	if d.Account.Installed && d.Account.Running {
		return true
	}
	m := d.Machine
	return m.Path != "" && m.Answers && !m.Snap && !m.IsPodman
}

func (st *RemEnvSetup) Stop() {
	for i := range st.Steps {
		if st.Steps[i].State == StepNow || st.Steps[i].State == StepWaits {
			st.Steps[i].State, st.Steps[i].Detail = StepTodo, ""
		}
	}
	st.State = SetupNotNow
}

func (st *RemEnvSetup) redoFor(was, now remenv.Choice, used remenv.DockerAnswer) {
	docker := now.Docker != "" && (used != "" && now.Docker != used || used == "" && was.Docker != now.Docker)
	folder := !remenv.SameDir(was.SandboxDir, now.SandboxDir)
	for i := range st.Steps {
		switch id := st.Steps[i].ID; {
		case docker && (id == RemEnvStepDocker || id == RemEnvStepSandbox),
			folder && id == RemEnvStepSandbox:
			st.Steps[i].State, st.Steps[i].Detail, st.Steps[i].Output = StepTodo, "", ""
		}
	}
}

func (s *State) settleRemEnvSetups() {
	for i := range s.Settings.RemEnvs {
		if st := &s.Settings.RemEnvs[i].Setup; st.State == SetupRunning || st.State == SetupWaits {
			st.Stop()
		}
	}
}

type AddRemEnv struct {
	Name      string
	Target    remenv.Target
	Facts     remenv.Facts
	InstallID string
	At        time.Time
	Open      bool
}

type GiveRemEnvDevice struct{ ID ID }

type RemoveRemEnv struct {
	ID            ID
	WithWorktrees bool
}

type SetRemEnvFacts struct {
	ID    ID
	Facts remenv.Facts
}

type SetRemEnvServerRemoval struct {
	ID         ID
	Begin, End bool
	At         time.Time
	Step       string
	Asked      int
	Ended      int
	Answered   bool
}

type SetRemEnvChoice struct {
	ID          ID
	Choice      remenv.Choice
	FolderTried bool
}

type SetRemEnvSetup struct {
	ID         ID
	Setup      RemEnvSetup
	Revision   uint64
	Version    semver.Version
	Docker     remenv.DockerAnswer
	InstallID  string
	NoServer   bool
	Sent       remenv.SentServer
	AgentsKept bool
}

type SetRemEnvTools struct {
	ID      ID
	Allowed bool
}

type SetRemEnvMCP struct {
	ID      ID
	Allowed bool
}

type NoteRemEnvUsageLost struct {
	ID   ID
	Lost uint64
}

type SetRemEnvKey struct {
	ID      ID
	Account ID
	Held    bool
}

type SetUpRemEnv struct {
	ID     ID
	Choice remenv.Choice
}

type NotNowRemEnv struct{ ID ID }

type OpenRemEnv struct{ ID ID }

type SetPaneRemEnvLink struct {
	PaneID         ID
	Down           bool
	Since, NextTry time.Time
	Gone           bool
}

type SetPaneRemEnvTerm struct {
	PaneID ID
	Term   string
}

type SetPaneHelperTerm struct {
	PaneID ID
	Term   string
}

func (SetPaneHelperTerm) isCommand() {}

func (AddRemEnv) isCommand()        {}
func (RemoveRemEnv) isCommand()     {}
func (GiveRemEnvDevice) isCommand() {}

type StopRemEnvUpdateWait struct{ ID ID }

func (StopRemEnvUpdateWait) isCommand() {}

type RemEnvUpdateWaitStopped struct{ ID ID }

func (RemEnvUpdateWaitStopped) isEvent() {}

type UpdateRemEnv struct {
	ID       ID
	WhenIdle bool
}

type OfferRemEnvUpdate struct {
	ID       ID
	Revision uint64
	SHA256   string
}

type RetryRemEnvChore struct{ ID ID }

type RemEnvChoreRetried struct{ ID ID }

func (RetryRemEnvChore) isCommand() {}
func (RemEnvChoreRetried) isEvent() {}

type RemoveServerAnyway struct{ ID ID }

type RemoveServerAnywayAsked struct{ ID ID }

func (RemoveServerAnyway) isCommand()    {}
func (RemoveServerAnywayAsked) isEvent() {}

type SignInRemEnvChatGPTAgain struct{ ID, Account ID }

type RemEnvChatGPTSignInAsked struct{ ID, Account ID }

func (SignInRemEnvChatGPTAgain) isCommand() {}
func (RemEnvChatGPTSignInAsked) isEvent()   {}

type SignInRemEnvOpencode struct{ ID ID }

type SignOutRemEnvOpencode struct{ ID ID }

type RemEnvOpencodeSignOutAsked struct{ ID ID }

type SetRemEnvOpencodeSignIn struct {
	ID   ID
	Name string
}

func (SignInRemEnvOpencode) isCommand()     {}
func (SignOutRemEnvOpencode) isCommand()    {}
func (RemEnvOpencodeSignOutAsked) isEvent() {}
func (SetRemEnvOpencodeSignIn) isCommand()  {}

func (UpdateRemEnv) isCommand()      {}
func (OfferRemEnvUpdate) isCommand() {}

type RemEnvUpdateAsked struct {
	ID       ID
	WhenIdle bool
}

func (RemEnvUpdateAsked) isEvent() {}

type TryRemEnvStartNow struct{ PaneID ID }

type CancelRemEnvStart struct{ PaneID ID }

type RemEnvStartAsked struct {
	PaneID ID
	Cancel bool
}

func (TryRemEnvStartNow) isCommand() {}
func (CancelRemEnvStart) isCommand() {}
func (RemEnvStartAsked) isEvent()    {}

func (SetRemEnvFacts) isCommand()         {}
func (SetRemEnvChoice) isCommand()        {}
func (SetRemEnvServerRemoval) isCommand() {}
func (SetRemEnvMCP) isCommand()           {}
func (NoteRemEnvUsageLost) isCommand()    {}
func (SetRemEnvTools) isCommand()         {}
func (SetRemEnvKey) isCommand()           {}
func (SetRemEnvSetup) isCommand()         {}
func (SetUpRemEnv) isCommand()            {}
func (NotNowRemEnv) isCommand()           {}
func (OpenRemEnv) isCommand()             {}
func (SetPaneRemEnvTerm) isCommand()      {}
func (SetPaneRemEnvLink) isCommand()      {}

type RemEnvAdded struct{ ID ID }
type RemEnvRemoved struct {
	ID            ID
	RemEnv        RemEnv
	WithWorktrees bool
}
type RemEnvSetUpAsked struct{ ID ID }
type RemEnvNotNow struct{ ID ID }

func (RemEnvAdded) isEvent()      {}
func (RemEnvRemoved) isEvent()    {}
func (RemEnvSetUpAsked) isEvent() {}
func (RemEnvNotNow) isEvent()     {}

const PaneRemEnv PaneKind = "remote-environment"

func (s *State) OnRemEnvWhy(p string) string {
	id, _, ok, err := remenv.RemEnvPathOf(p)
	if err != nil {
		return "This path leaves its remote environment's folder"
	}
	if !ok {
		return ""
	}
	if h, ok := s.RemEnv(ID(id)); ok {
		return "This file is on " + h.Name
	}
	return "This file is in a remote environment no longer in bento"
}

func RemEnvSandboxWhy(h RemEnv) string {
	return "On " + h.Name + " agents run in Docker"
}

func (s *State) RemEnv(id ID) (RemEnv, bool) {
	for _, h := range s.Settings.RemEnvs {
		if h.ID == id {
			return h, true
		}
	}
	return RemEnv{}, false
}

func capSetup(st RemEnvSetup) RemEnvSetup {
	st.Steps = slices.Clone(st.Steps)
	for i := range st.Steps {
		st.Steps[i].Detail = remenv.Line(st.Steps[i].Detail, remenv.MaxDetail)
		st.Steps[i].Output = remenv.RemEnvWords(st.Steps[i].Output, remenv.MaxOutput, 0)
	}
	return st
}

func (s *State) takeInstall(h *RemEnv, install string) {
	if install == "" || h.InstallID != "" {
		return
	}
	if other, ok := s.RemEnvByInstall(install); ok && other.ID != h.ID {
		return
	}
	h.InstallID = install
}

func (s *State) RemEnvByName(name string) (RemEnv, bool) {
	for _, h := range s.Settings.RemEnvs {
		if h.Name == name {
			return h, true
		}
	}
	return RemEnv{}, false
}

func (s *State) RemEnvByInstall(install string) (RemEnv, bool) {
	if install == "" {
		return RemEnv{}, false
	}
	for _, h := range s.Settings.RemEnvs {
		if h.InstallID == install {
			return h, true
		}
	}
	return RemEnv{}, false
}

func (s *State) remEnv(id ID) *RemEnv {
	for i := range s.Settings.RemEnvs {
		if s.Settings.RemEnvs[i].ID == id {
			return &s.Settings.RemEnvs[i]
		}
	}
	return nil
}

func (h RemEnv) sentLast(sum string) bool {
	return len(h.Sent) > 0 && h.Sent[len(h.Sent)-1].SHA256 == sum
}

func (h RemEnv) ServerVersion() semver.Version {
	if h.Version.IsZero() {
		return semver.Revision(h.Revision)
	}
	return h.Version
}

func remEnvTabOf(wt *Worktree, id ID) *Tab {
	for i := range wt.Tabs {
		t := &wt.Tabs[i]
		if t.Kind() == PaneRemEnv && t.only().ShowsRemEnv == id {
			return t
		}
	}
	return nil
}

func (a *applier) applyRemEnvs(cmd Command) error {
	switch c := cmd.(type) {
	case OpenLocalNetworkSettings:
		a.emit(LocalNetworkSettingsRequested{})
		return nil
	case AddRemEnv:
		name := strings.TrimSpace(c.Name)
		if name == "" {
			return ValidationError{"a remote environment needs a name"}
		}
		if err := c.Target.Validate(); err != nil {
			return ValidationError{err.Error()}
		}
		if h, ok := a.s.RemEnvByInstall(c.InstallID); ok {
			return ValidationError{"This is " + h.Name + ", already added"}
		}
		for _, h := range a.s.Settings.RemEnvs {
			if h.Name == name {
				return ValidationError{name + " is already added"}
			}
		}
		h := RemEnv{ID: a.s.newID("remenv"), Name: name, Target: c.Target, Added: c.At, InstallID: c.InstallID, Facts: c.Facts, Looked: c.At, Device: NewDeviceID()}
		a.s.Settings.RemEnvs = append(slices.Clone(a.s.Settings.RemEnvs), h)
		a.emit(RemEnvAdded{ID: h.ID})
		a.emit(SettingsChanged{})
		if c.Open {
			return a.openRemEnv(h.ID)
		}
		return nil
	case GiveRemEnvDevice:
		a.remEnvDevice(c.ID)
		return nil
	case RemoveRemEnv:
		i := slices.IndexFunc(a.s.Settings.RemEnvs, func(h RemEnv) bool { return h.ID == c.ID })
		if i < 0 {
			return NotFoundError{"remote environment", c.ID}
		}
		was := a.s.Settings.RemEnvs[i]
		a.s.Settings.RemEnvs = slices.Delete(slices.Clone(a.s.Settings.RemEnvs), i, i+1)
		a.s.RemEnvMainSaid = slices.DeleteFunc(a.s.RemEnvMainSaid, func(o RemEnvMainSaid) bool { return o.RemEnv == c.ID })
		for si := range a.s.Spaces {
			if sp := &a.s.Spaces[si]; sp.NewWorktreesOn == c.ID {
				a.made(macChange(*sp, NewWorktreesOnKey, NewWorktreesOnLabel, was.Name, ThisMac))
				sp.NewWorktreesOn = ""
			}
			if sp := &a.s.Spaces[si]; sp.TaskPlaceKept && sp.TaskPlace == c.ID {
				sp.TaskPlace, sp.TaskPlaceKept = "", false
			}
		}
		for si := range a.s.Spaces {
			for wi := range a.s.Spaces[si].Worktrees {
				wt := &a.s.Spaces[si].Worktrees[wi]
				if remEnvTabOf(wt, c.ID) != nil {
					if err := a.closeTabsOf(a.s.homeOf(wt), func(t Tab) bool { return t.Kind() == PaneRemEnv && t.only().ShowsRemEnv == c.ID }, true); err != nil {
						return err
					}
				}
			}
		}
		var leaving []ID
		for si := range a.s.Spaces {
			for wi := range a.s.Spaces[si].Worktrees {
				if wt := &a.s.Spaces[si].Worktrees[wi]; wt.RemEnv == c.ID {
					wt.LeftRemEnv = was.Name
					if c.WithWorktrees && !wt.Removing {
						leaving = append(leaving, wt.ID)
					}
				}
			}
		}
		for _, id := range leaving {
			if sp, wt := a.s.worktree(id); wt != nil {
				_ = a.dropFromBento(sp, wt, "", false)
			}
		}
		a.emit(RemEnvRemoved{ID: c.ID, RemEnv: was, WithWorktrees: c.WithWorktrees})
		a.emit(SettingsChanged{})
		return nil
	case SetRemEnvFacts:
		h := a.s.remEnv(c.ID)
		if h == nil {
			return NotFoundError{"remote environment", c.ID}
		}
		way := h.Facts.Way
		h.Facts, h.Looked = c.Facts, a.now
		if h.Facts.Way == "" {
			h.Facts.Way = way
		}
		a.s.takeInstall(h, c.Facts.Server.InstallID)
		a.emit(SettingsChanged{})
		return nil
	case RetryRemEnvChore:
		if a.s.remEnv(c.ID) == nil {
			return NotFoundError{"remote environment", c.ID}
		}
		a.emit(RemEnvChoreRetried(c))
		return nil
	case RemoveServerAnyway:
		if a.s.remEnv(c.ID) == nil {
			return NotFoundError{"remote environment", c.ID}
		}
		a.emit(RemoveServerAnywayAsked(c))
		return nil
	case CancelRemEnvChore:
		if a.s.remEnv(c.ID) == nil {
			return NotFoundError{"remote environment", c.ID}
		}
		a.emit(RemEnvChoreCancelled(c))
		return nil
	case SignInRemEnvOpencode:
		if a.s.remEnv(c.ID) == nil {
			return NotFoundError{"remote environment", c.ID}
		}
		a.openSignInSheet(SignInOpened{AccountID: OpencodeOwnSignIn, RemEnv: c.ID})
		return nil
	case SignOutRemEnvOpencode:
		if a.s.remEnv(c.ID) == nil {
			return NotFoundError{"remote environment", c.ID}
		}
		a.emit(RemEnvOpencodeSignOutAsked(c))
		return nil
	case SetRemEnvOpencodeSignIn:
		h := a.s.remEnv(c.ID)
		if h == nil {
			return NotFoundError{"remote environment", c.ID}
		}
		h.OpencodeSignIn = c.Name
		return nil
	case SignInRemEnvChatGPTAgain:
		if a.s.remEnv(c.ID) == nil {
			return NotFoundError{"remote environment", c.ID}
		}
		a.emit(RemEnvChatGPTSignInAsked{ID: c.ID, Account: c.Account})
		return nil
	case StopRemEnvUpdateWait:
		if a.s.remEnv(c.ID) == nil {
			return NotFoundError{"remote environment", c.ID}
		}
		a.emit(RemEnvUpdateWaitStopped(c))
		return nil
	case UpdateRemEnv:
		h := a.s.remEnv(c.ID)
		if h == nil {
			return NotFoundError{"remote environment", c.ID}
		}
		h.UpdateWhenIdle = c.WhenIdle
		a.emit(RemEnvUpdateAsked{ID: c.ID, WhenIdle: c.WhenIdle})
		a.emit(SettingsChanged{})
		return nil
	case SetRemEnvUnverified:
		h := a.s.remEnv(c.ID)
		if h == nil {
			return NotFoundError{"remote environment", c.ID}
		}
		h.Unverified = c.Unverified
		a.emit(SettingsChanged{})
		return nil
	case OfferRemEnvUpdate:
		h := a.s.remEnv(c.ID)
		if h == nil {
			return NotFoundError{"remote environment", c.ID}
		}
		h.UpdateOffered = max(h.UpdateOffered, c.Revision)
		if c.SHA256 != "" {
			h.UpdateOfferedBuild = c.SHA256
		}
		a.emit(SettingsChanged{})
		return nil
	case SetRemEnvMCP:
		h := a.s.remEnv(c.ID)
		if h == nil {
			return NotFoundError{"remote environment", c.ID}
		}
		h.MCP = c.Allowed
		a.emit(SettingsChanged{})
		return nil
	case NoteRemEnvUsageLost:
		h := a.s.remEnv(c.ID)
		if h == nil {
			return NotFoundError{"remote environment", c.ID}
		}
		h.UsageLost += c.Lost
		return nil
	case SetRemEnvNoKeys:
		h := a.s.remEnv(c.ID)
		if h == nil {
			return NotFoundError{"remote environment", c.ID}
		}
		h.NoKeys = c.On
		a.emit(SettingsChanged{})
		return nil
	case SetRemEnvTools:
		h := a.s.remEnv(c.ID)
		if h == nil {
			return NotFoundError{"remote environment", c.ID}
		}
		h.Tools = c.Allowed
		a.emit(SettingsChanged{})
		return nil
	case SetRemEnvKey:
		h := a.s.remEnv(c.ID)
		if h == nil {
			return NotFoundError{"remote environment", c.ID}
		}
		keys := slices.DeleteFunc(slices.Clone(h.Keys), func(k ID) bool { return k == c.Account })
		if c.Held {
			keys = append(keys, c.Account)
		}
		h.Keys = keys
		a.emit(SettingsChanged{})
		return nil
	case SetRemEnvServerRemoval:
		h := a.s.remEnv(c.ID)
		if h == nil {
			return NotFoundError{"remote environment", c.ID}
		}
		switch {
		case c.End:
			if h.ServerRemoval == nil {
				return nil
			}
			h.ServerRemoval = nil
		case c.Begin:
			h.ServerRemoval = &RemEnvServerRemoval{Began: c.At}
		case c.Asked > 0:
			if h.ServerRemoval == nil {
				h.ServerRemoval = &RemEnvServerRemoval{Began: c.At}
			}
			h.ServerRemoval.Asked, h.ServerRemoval.Ended, h.ServerRemoval.Said = c.Asked, c.Ended, false
		case c.Answered:
			if h.ServerRemoval == nil || h.ServerRemoval.Asked == 0 {
				return nil
			}
			h.ServerRemoval.Asked, h.ServerRemoval.Ended, h.ServerRemoval.Said = 0, 0, false
		case h.ServerRemoval != nil && c.Step != "":
			h.ServerRemoval.Done = append(h.ServerRemoval.Done, c.Step)
		default:
			return nil
		}
		a.emit(SettingsChanged{})
		return nil
	case SetRemEnvChoice:
		h := a.s.remEnv(c.ID)
		if h == nil {
			return NotFoundError{"remote environment", c.ID}
		}
		if c.Choice.SandboxDir != "" {
			if why := remenv.SandboxDirProblem(c.Choice.SandboxDir); why != "" {
				return ValidationError{Msg: why}
			}
		}
		h.Choice = c.Choice
		if c.FolderTried {
			for i := range h.Setup.Steps {
				if st := &h.Setup.Steps[i]; st.ID == RemEnvStepSandbox && st.State == StepDone {
					st.Name = remenv.SandboxStep{Dir: c.Choice.DirOf()}.RunName()
				}
			}
		}
		a.emit(SettingsChanged{})
		return nil
	case SetRemEnvSetup:
		h := a.s.remEnv(c.ID)
		if h == nil {
			return NotFoundError{"remote environment", c.ID}
		}
		next := c.Version
		if next.IsZero() {
			next = semver.Revision(c.Revision)
		}
		if c.AgentsKept && c.Revision != 0 {
			defer a.startedBeforeUpdate(c.ID, h.ServerVersion(), next)
		}
		h.Setup = capSetup(c.Setup)
		if c.Sent.SHA256 != "" {
			h.Sent = append(slices.DeleteFunc(slices.Clone(h.Sent), func(s remenv.SentServer) bool { return s == c.Sent }), c.Sent)
			if len(h.Sent) > 8 {
				h.Sent = h.Sent[len(h.Sent)-8:]
			}
		}
		if c.Revision != 0 {
			h.Revision, h.Version = c.Revision, c.Version
		}
		if c.Docker != "" {
			h.Docker = c.Docker
		}
		a.s.takeInstall(h, c.InstallID)
		if c.NoServer {
			h.Revision, h.Version, h.InstallID = 0, semver.Version{}, ""
			a.s.Rolling = slices.DeleteFunc(a.s.Rolling, func(r RollingRestart) bool { return r.Place == h.ID })
		}
		if c.Revision != 0 && c.Revision >= h.UpdateOffered {
			h.UpdateWhenIdle = false
		}
		a.emit(SettingsChanged{})
		return nil
	case SetUpRemEnv:
		h := a.s.remEnv(c.ID)
		if h == nil {
			return NotFoundError{"remote environment", c.ID}
		}
		if h.Setup.State == SetupRunning {
			return nil
		}
		if c.Choice.SandboxDir != "" {
			if why := remenv.SandboxDirProblem(c.Choice.SandboxDir); why != "" {
				return ValidationError{Msg: why}
			}
		}
		h.Setup.redoFor(h.Choice, c.Choice, h.Docker)
		h.Choice = c.Choice
		a.emit(RemEnvSetUpAsked{ID: c.ID})
		a.emit(SettingsChanged{})
		return nil
	case NotNowRemEnv:
		h := a.s.remEnv(c.ID)
		if h == nil {
			return NotFoundError{"remote environment", c.ID}
		}
		if h.Setup.State != SetupDone {
			h.Setup.State = SetupNotNow
		}
		a.emit(RemEnvNotNow{ID: c.ID})
		a.emit(SettingsChanged{})
		return nil
	case OpenRemEnv:
		return a.openRemEnv(c.ID)
	case OpenRemEnvAgent:
		return a.openRemEnvAgent(c)
	case SetPaneRemEnvAnswered:
		p := a.s.pane(c.PaneID)
		if p == nil {
			return NotFoundError{"pane", c.PaneID}
		}
		p.RemEnvAnswered = c.Words
		return nil
	case SetPaneRemEnvLink:
		p := a.s.pane(c.PaneID)
		if p == nil {
			return NotFoundError{"pane", c.PaneID}
		}
		wasDown := p.RemEnvLinkDown
		p.RemEnvLinkDown = c.Down && !c.Gone
		p.RemEnvLinkSince, p.RemEnvLinkNextTry = time.Time{}, time.Time{}
		if p.RemEnvLinkDown {
			p.RemEnvLinkSince, p.RemEnvLinkNextTry = c.Since, c.NextTry
		}
		if c.Gone {
			p.RemEnvEnded = true
			if pc := p.ContinueNext; pc != nil && pc.Moves && !pc.Starting {
				if ag := a.s.agentByPane(p.ID); ag != nil && ag.InTurn() {
					a.stopsForRestart(ag)
				}
				if p.ContinueNext != nil && !p.ContinueNext.Starting {
					a.startContinue(p)
				}
				return nil
			}
		}
		if wasDown && !p.RemEnvLinkDown {
			a.moveLinkBack(p)
		}
		return nil
	case TryRemEnvStartNow, CancelRemEnvStart:
		id := ID("")
		cancel := false
		switch c := c.(type) {
		case TryRemEnvStartNow:
			id = c.PaneID
		case CancelRemEnvStart:
			id, cancel = c.PaneID, true
		}
		p := a.s.pane(id)
		if p == nil {
			return NotFoundError{"pane", id}
		}
		copyWaits := p.ContinueNext != nil && p.ContinueNext.Starting && p.ContinueNext.Waits != ""
		switch {
		case cancel && !p.Starting.Active() && !copyWaits:
			return ValidationError{"nothing is starting there"}
		case !cancel && p.Starting.Waits == "" && !copyWaits:
			return ValidationError{"this start isn't waiting on a remote environment"}
		}
		a.emit(RemEnvStartAsked{PaneID: id, Cancel: cancel})
		return nil
	case SetPaneHelperTerm:
		p := a.s.pane(c.PaneID)
		if p == nil {
			return NotFoundError{"pane", c.PaneID}
		}
		had := p.HelperTerm
		p.HelperTerm = c.Term
		if had != "" && had != c.Term && p.Kind == PaneShell && a.shellIsNew(p) {
			a.emit(PaneChanged{p.ID})
		}
		return nil
	case SetPaneRemEnvTerm:
		p := a.s.pane(c.PaneID)
		if p == nil {
			return NotFoundError{"pane", c.PaneID}
		}
		if ag := a.s.agentByPane(p.ID); ag != nil && c.Term != "" && c.Term != p.RemEnvTerm {
			a.shipAskLost(ag)
		}
		p.RemEnvTerm = c.Term
		if c.Term != "" {
			p.RemEnvEnded = false
		}
		return nil
	}
	return ErrUnknownCommand
}

func (a *applier) openRemEnv(id ID) error {
	h := a.s.remEnv(id)
	if h == nil {
		return NotFoundError{"remote environment", id}
	}
	sp, wt := a.s.worktree(a.s.ActiveWorktreeID)
	if wt == nil {
		return ValidationError{"no worktree is open"}
	}
	t := remEnvTabOf(wt, id)
	if t == nil {
		a.addTab(a.s.homeOf(wt), Tab{ID: a.s.newID("tab"), Title: h.Name}, PaneRemEnv, "", "")
		t = &wt.Tabs[len(wt.Tabs)-1]
		t.only().ShowsRemEnv = id
	}
	a.setSelection(sp.ID, wt.ID, t.ID)
	return nil
}

func RowPlace(it ApprovalItem) string {
	p := strings.TrimSpace(it.Param("place"))
	if NamesThisMac(p) {
		return ""
	}
	return p
}

func (s *State) AgentsOnRemEnv(id ID) int {
	n := 0
	for i := range s.Spaces {
		sp := &s.Spaces[i]
		for i := range sp.Worktrees {
			wt := &sp.Worktrees[i]
			if wt.RemEnv != id {
				continue
			}
			for i := range wt.Tabs {
				tab := &wt.Tabs[i]
				for i := range tab.Panes {
					p := &tab.Panes[i]
					if p.Kind == PaneAgent {
						n++
					}
				}
			}
		}
	}
	return n
}

func RemoveRemEnvWords(remEnv string, agents int) (line, action string) {
	switch agents {
	case 0:
		return "No agent runs on " + remEnv + " now; its worktrees stay there.", "Remove from Bento"
	case 1:
		return "1 agent on " + remEnv + " ends; its worktree stays there.", "End 1 Agent and Remove"
	}
	return fmt.Sprintf("%d agents on %s end; their worktrees stay there.", agents, remEnv), fmt.Sprintf("End %d Agents and Remove", agents)
}

func RemoveServerVerb(agents int, askerThere bool) string {
	if askerThere {
		agents = max(agents, 1)
	}
	switch {
	case agents == 1:
		return "End 1 Agent and Remove"
	case agents > 1:
		return fmt.Sprintf("End %d Agents and Remove", agents)
	}
	return "Remove bento's Server"
}

func RemoveServerLine(remEnv string, agents int, askerThere bool) string {
	if askerThere {
		agents = max(agents, 1)
	}
	ends := "ends no agent: none runs there"
	copied := "every conversation there is copied to This Mac first"
	switch others := agents - 1; {
	case askerThere && others == 0:
		ends = "ends this agent: no other runs there"
	case askerThere && others == 1:
		ends = "ends the other agent running there, and this agent too"
	case askerThere:
		ends = fmt.Sprintf("ends the %d other agents running there, and this agent too", others)
	case agents == 1:
		ends = "ends the agent running there"
	case agents > 1:
		ends = fmt.Sprintf("ends the %d agents running there", agents)
	}
	switch {
	case agents == 1:
		copied = "its conversation is copied to This Mac first"
	case agents > 1:
		copied = "their conversations are copied to This Mac first"
	}
	return ends + " · " + copied + " · worktrees stay on " + remEnv
}

func (a *applier) remEnvDevice(id ID) string {
	i := slices.IndexFunc(a.s.Settings.RemEnvs, func(h RemEnv) bool { return h.ID == id })
	if i < 0 {
		return ""
	}
	if a.s.Settings.RemEnvs[i].Device == "" {
		hs := slices.Clone(a.s.Settings.RemEnvs)
		hs[i].Device = NewDeviceID()
		a.s.Settings.RemEnvs = hs
		a.emit(SettingsChanged{})
	}
	return a.s.Settings.RemEnvs[i].Device
}

type RemEnvUpdate struct {
	Revision     uint64
	To           semver.Version
	Signed       bool
	Effect       UpdateEffect
	CantHandOver bool
	Agents       int
	Whose        string
	OtherBuild   string
}

func RemEnvUpdateSaid(h RemEnv, u RemEnvUpdate) (said, ends string) {
	how := "a development build, not signed"
	if u.Signed {
		how = "a signed release checked on this Mac"
	}
	to := u.To
	if to.IsZero() {
		to = semver.Revision(u.Revision)
	}
	said = upperFirst(fmt.Sprintf("%s, %s.", VersionNamed(to), how))
	if u.OtherBuild != "" {
		said = fmt.Sprintf("Another build of %s (%s). The binary differs from what's running there.", VersionNamed(to), how)
	}
	sentence := u.EffectSentence("Update Now", "there")
	if !u.Effect.AtOnce {
		return sentence + " " + said, ""
	}
	agents := max(u.Effect.Agents(), u.Agents)
	if agents+u.Effect.Shells() == 0 {
		return sentence + " " + said, ""
	}
	var amber []string
	if u.CantHandOver {
		amber = append(amber, "The server that runs there ("+h.ServerVersion().String()+") can't hand over.")
	}
	amber = append(amber, RestartAllWords("there", agents, u.Effect.Shells(), u.Effect.Ends()))
	if u.Whose != "" {
		amber = append(amber, "Agents working there: "+u.Whose+".")
	}
	return said, strings.Join(amber, " ")
}

func (u RemEnvUpdate) EffectSentence(lead, where string) string {
	if u.Effect.KeepsEverything() {
		return RemEnvKeepWorking(1)
	}
	return u.Effect.Sentence(lead, where)
}

func VersionNamed(v semver.Version) string {
	if w := v.Words(); w != v.String() {
		return w
	}
	return "version " + v.String()
}

func RemEnvUpdateNotice(h RemEnv, u RemEnvUpdate) Notice {
	said, ends := RemEnvUpdateSaid(h, u)
	now := NoticeAction{Label: "Update Now", Cmd: UpdateRemEnv{ID: h.ID}}
	if ends != "" {
		now.Cmd = AskUpdateRemEnvNow{ID: h.ID}
	}
	actions := []NoticeAction{now}
	if ends != "" {
		actions = append(actions, NoticeAction{Label: "When Idle", Cmd: UpdateRemEnv{ID: h.ID, WhenIdle: true}, Plain: true, Beside: true})
	}
	to := u.To
	if to.IsZero() {
		to = semver.Revision(u.Revision)
	}
	return Notice{
		Kind: RemEnvUpdateOfferKind, RemEnvID: h.ID,
		RemEnvName: h.Name, RemEnvAgents: max(u.Effect.Agents(), u.Agents), RemEnvLine: RemEnvUpdateLine(h, u),
		Title:   "bento's server on " + h.Name + " has an update",
		Body:    said,
		Ends:    ends,
		Actions: actions,
		Remind:  &Reminder{Kind: RemindRemEnvUpdate, Subject: h.ID, Revision: u.Revision, Build: u.OtherBuild, To: to.Words()},
	}
}

type OpenLocalNetworkSettings struct{}

type LocalNetworkSettingsRequested struct{}

func (OpenLocalNetworkSettings) isCommand()    {}
func (LocalNetworkSettingsRequested) isEvent() {}

func (s *State) ReadWait(wt ID, who, what string) (words string, place ID) {
	if s != nil {
		if w, ok := s.Worktree(wt); ok && w.RemEnv != "" {
			name := "its remote environment"
			if h, ok := s.RemEnv(w.RemEnv); ok {
				name = h.Name
			}
			return "This Mac is reading " + what + " over ssh from " + name, w.RemEnv
		}
	}
	return who + " " + what, ""
}

func (h RemEnv) StartAccountWhy(acc Account) string {
	if acc.SignsInItself() {
		if h.Revision < RemEnvPlanSignInSince {
			return needsNewerServer("A Claude plan's sign-in", h.Name)
		}
		return ""
	}
	if acc.Way == WayTerminal || h.HoldsKey(acc.ID) {
		return ""
	}
	what := "key"
	if acc.Kind == AccountPlan {
		what = "token"
	}
	return h.Name + " holds no " + what + " of " + acc.Name + ": hand it over on its page, Settings › Remote Environments › " + h.Name
}

func (h RemEnv) RemEnvOwnSignIn() string { return h.Name + "'s own Claude sign-in" }

func RemEnvGoneLine(left string) string {
	return cmp.Or(left, "its remote environment") + " is no longer in Bento"
}

func RemEnvDownLine(name string) string { return name + " doesn't answer" }

func (s *State) RemEnvGone(wt Worktree) bool {
	return s.WorktreePlace(wt).gone
}

func (s *State) RemEnvUnreached(wt Worktree) bool {
	p := s.WorktreePlace(wt)
	if !p.remote() || p.gone {
		return p.gone
	}
	f, ok := s.Reached(p.remEnv)
	return ok && f.Down()
}

func (s *State) PlaceLine(wt Worktree, linkLost bool) string {
	p := s.WorktreePlace(wt)
	switch {
	case !p.remote():
		return ""
	case p.gone:
		return RemEnvGoneLine(wt.LeftRemEnv)
	case linkLost || s.RemEnvUnreached(wt):
		return RemEnvDownLine(p.Name)
	}
	return ""
}

func RemoveRemEnvAgentsLine(remEnv string, agents int) string {
	switch agents {
	case 0:
		return "No agent runs on " + remEnv + " now."
	case 1:
		return "1 agent on " + remEnv + " ends."
	}
	return fmt.Sprintf("%d agents on %s end.", agents, remEnv)
}

func RemoveRemEnvTick(remEnv string, names []string) (tick, line string) {
	n := len(names)
	if n == 1 {
		tick = "Also remove its worktree from bento"
	} else {
		tick = fmt.Sprintf("Also remove its %d worktrees from bento", n)
	}
	shown := names
	more := 0
	if n > 5 {
		shown, more = names[:5], n-5
	}
	var list string
	switch {
	case more > 0:
		list = strings.Join(shown, ", ") + fmt.Sprintf(" and %d more", more)
	case n == 1:
		list = shown[0]
	default:
		list = strings.Join(shown[:n-1], ", ") + " and " + shown[n-1]
	}
	folders := "Their folders stay on "
	if n == 1 {
		folders = "Its folder stays on "
	}
	return tick, list + ". " + folders + remEnv + "."
}

func (s *State) WorktreesOnRemEnv(id ID) []string {
	var out []string
	for i := range s.Spaces {
		wts := s.Spaces[i].Worktrees
		for j := range wts {
			if wts[j].RemEnv == id {
				out = append(out, wts[j].DisplayName())
			}
		}
	}
	return out
}

func (s *State) ReadyRemEnvNames() []string {
	var names []string
	for _, h := range s.Settings.RemEnvs {
		if h.NotYet() == "" {
			names = append(names, h.Name)
		}
	}
	return names
}
