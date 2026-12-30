package remenvapi

import (
	"fmt"
	"google.golang.org/grpc/keepalive"
	"slices"
	"strings"
	"time"

	"google.golang.org/grpc"

	"github.com/ThreeDotsLabs/bento/internal/remenvapi/remenvv1"
	"github.com/ThreeDotsLabs/bento/internal/semver"
)

const Major = 1

const Revision = 98

var Version = semver.Version{Major: Major, Minor: 5}

func ServerVersion(b *remenvv1.ServerBuild) semver.Version {
	if v := b.GetVersion(); v != nil {
		return semver.Version{Major: v.GetMajor(), Minor: v.GetMinor(), Patch: v.GetPatch()}
	}
	return semver.Revision(b.GetRevision())
}

func BuildOf(rev uint64, sha256 string) *remenvv1.ServerBuild {
	b := &remenvv1.ServerBuild{Revision: rev, Sha256: sha256}
	if rev == Revision {
		b.Version = &remenvv1.Version{Major: Version.Major, Minor: Version.Minor, Patch: Version.Patch}
	}
	return b
}

const FencedSince uint64 = 91

const ProcessesSince uint64 = 83

const PlanSignInSince uint64 = 67

const FileIDSince uint64 = 73

const ContainerEndSince uint64 = 72

const CloseWaitsSince uint64 = 71

const RemoveNoFollowSince uint64 = 70

const AgentFoldersSince uint64 = 70

func UpdatedBeforeRemoval(running, carried uint64) bool {
	return running != 0 && running < AgentFoldersSince && carried >= AgentFoldersSince
}

func NoNewerForRemoval(running, carried uint64) bool {
	return running != 0 && running < AgentFoldersSince && carried < AgentFoldersSince
}

const SetAsideSince uint64 = 69

const PasswordPromptSince uint64 = 66

const ReadPieceSince uint64 = 61

const ComposeSince uint64 = 57

const NoOriginSince uint64 = 87

const GitMainSince = 56

const PortProgramsSince uint64 = 55

const OtherBuildSince uint64 = 50

const SuccessorSince uint64 = 77

const HandOverSince = 14

func HandsOver(running uint64, caps []string, read bool) bool {
	if read {
		return slices.Contains(caps, remenvv1.RemEnv_HandOver_FullMethodName)
	}
	return running >= HandOverSince
}

const HandSecretsSince = 21

const DeviceSince = 10

const ToolsSince = 13

const ProgramSince = 17

const AsksSince = 19

const OpencodeSince = 22

const StateSince = 23

const TakeBackSince = 24

const SpaceToolsSince = 29

const NpmToolsSince = 30

const GoToolsSince = 65

const DiskSince = 8

const KeepaliveSince = 7

const (
	KeepalivePing    = 20 * time.Second
	KeepaliveWait    = 10 * time.Second
	KeepaliveMinPing = 10 * time.Second
)

const TerminalMovedOnSince = 6

const ModelProxySince = 5

var Since = map[string]uint64{
	remenvv1.Session_Hello_FullMethodName:               1,
	remenvv1.RemEnv_Stats_FullMethodName:                1,
	remenvv1.RemEnv_Listening_FullMethodName:            1,
	remenvv1.RemEnv_InstallDocker_FullMethodName:        1,
	remenvv1.RemEnv_RemoveDocker_FullMethodName:         1,
	remenvv1.RemEnv_Probe_FullMethodName:                1,
	remenvv1.RemEnv_Stop_FullMethodName:                 1,
	remenvv1.Accounts_PutToken_FullMethodName:           1,
	remenvv1.Accounts_GetTokenState_FullMethodName:      1,
	remenvv1.Accounts_ForgetToken_FullMethodName:        1,
	remenvv1.Terminals_Create_FullMethodName:            2,
	remenvv1.Terminals_Resize_FullMethodName:            2,
	remenvv1.Terminals_Close_FullMethodName:             2,
	StreamTerminals:                                     2,
	StreamTools:                                         ToolsSince,
	StreamProgram:                                       ProgramSince,
	StreamAsks:                                          AsksSince,
	StreamControl:                                       OpencodeSince,
	StreamState:                                         StateSince,
	remenvv1.Files_Read_FullMethodName:                  2,
	remenvv1.Files_Write_FullMethodName:                 2,
	remenvv1.Files_Stat_FullMethodName:                  2,
	remenvv1.Files_List_FullMethodName:                  2,
	remenvv1.Files_MakeDir_FullMethodName:               2,
	remenvv1.Files_Remove_FullMethodName:                2,
	remenvv1.Files_Rename_FullMethodName:                2,
	remenvv1.Files_Roots_FullMethodName:                 2,
	remenvv1.Files_ReadMany_FullMethodName:              5,
	remenvv1.Git_AddWorktree_FullMethodName:             2,
	remenvv1.Git_AddWorktreeFrom_FullMethodName:         11,
	remenvv1.Agents_List_FullMethodName:                 18,
	remenvv1.Agents_InstallTools_FullMethodName:         SpaceToolsSince,
	remenvv1.Agents_PutToolFile_FullMethodName:          SpaceToolsSince,
	remenvv1.Git_Run_FullMethodName:                     5,
	remenvv1.Agents_Ports_FullMethodName:                5,
	remenvv1.Agents_Processes_FullMethodName:            ProcessesSince,
	remenvv1.Agents_Verify_FullMethodName:               5,
	remenvv1.Agents_VerifyStream_FullMethodName:         VerifyStreamSince,
	remenvv1.RemEnv_DiskUse_FullMethodName:              5,
	remenvv1.Files_WriteCompressed_FullMethodName:       5,
	remenvv1.Git_Seed_FullMethodName:                    5,
	remenvv1.Agents_HasClaude_FullMethodName:            5,
	remenvv1.Agents_HasOpencode_FullMethodName:          OpencodeLikeClaudeSince,
	remenvv1.RemEnv_FreeUpSpace_FullMethodName:          5,
	remenvv1.RemEnv_HandOver_FullMethodName:             HandOverSince,
	remenvv1.RemEnv_Compose_FullMethodName:              ComposeSince,
	remenvv1.RemEnv_ComposeStop_FullMethodName:          ComposeSince,
	remenvv1.Agents_PrepareImage_FullMethodName:         3,
	remenvv1.Agents_Start_FullMethodName:                3,
	remenvv1.Agents_ConfigFolder_FullMethodName:         4,
	remenvv1.Agents_ConfigFolders_FullMethodName:        AgentFoldersSince,
	remenvv1.Files_RemoveNoFollow_FullMethodName:        RemoveNoFollowSince,
	remenvv1.Files_Fenced_FullMethodName:                FencedSince,
	AgentsNetworkRule:                                   12,
	remenvv1.Terminals_Type_FullMethodName:              12,
	remenvv1.Accounts_PutKey_FullMethodName:             16,
	remenvv1.Accounts_ForgetKey_FullMethodName:          16,
	remenvv1.Accounts_HeldKeys_FullMethodName:           16,
	remenvv1.Accounts_TakeBack_FullMethodName:           TakeBackSince,
	remenvv1.Accounts_LetBack_FullMethodName:            TakeBackSince,
	remenvv1.Accounts_TakenBackList_FullMethodName:      TakeBackSince,
	remenvv1.Accounts_WatchKeys_FullMethodName:          CodexSince,
	remenvv1.Accounts_WatchUsage_FullMethodName:         UsageSince,
	remenvv1.Accounts_TakeUsage_FullMethodName:          UsageSince,
	remenvv1.Accounts_SetAllowance_FullMethodName:       UsageSince,
	AgentsProviders:                                     CodexSince,
	AgentsCodexProfile:                                  CodexProfileSince,
	AgentsOwnFiles:                                      OwnFilesSince,
	AgentsEnv:                                           EnvSince,
	AgentsShell:                                         ShellSince,
	AgentsSetup:                                         ShellSince,
	TerminalsCommand:                                    CommandSince,
	GitUserHooks:                                        CommandSince,
	remenvv1.RemEnv_ComposeList_FullMethodName:          CommandSince,
	remenvv1.RemEnv_ComposeRun_FullMethodName:           CommandSince,
	remenvv1.Files_Watch_FullMethodName:                 WatchSince,
	AgentsTyped:                                         TypedSince,
	AgentsCommand:                                       OwnTypeSince,
	AgentsTypedOthers:                                   TypedOthersSince,
	AgentsOpencodeSignIn:                                OpencodeSignInSince,
	remenvv1.Accounts_ClaudeSignIn_FullMethodName:       PlanSignInSince,
	remenvv1.Accounts_ClaudeSignInStatus_FullMethodName: PlanSignInSince,
}

const StreamTerminals = "stream:terminal"

const HelperGatewayModel = "helper:model:gateway"

const HelperHTTPS = "helper:https"

const HelperResponses = "helper:model:responses"

const HelperRenewal = "helper:renewal"

const HelperRenewsAlways = "helper:renews-always"

const HelperLid = "helper:lid"

const HelperAwakeHandOver = "helper:awake-hand-over"

const HelperMCP = "helper:mcp"

const HelperUsage = "helper:usage"

const AgentsNetworkRule = "agents:network-rule"

const CodexSince = 25

const FreeUpSaysSince = 63

const ScratchVerifySince = 44

const OpencodeLikeClaudeSince = 95

const PlanTokenSince = 48

const PlanRefusedSince = 53

const VerifyStreamSince = 49

const UsageSince = 32

const AgentsProviders = "agents:providers"

const AgentsCodexProfile = "agents:codex-profile"

const CodexProfileSince = 33

const AgentsOwnFiles = "agents:own-files"

const OwnFilesSince = 38

const AgentsEnv = "agents:env"

const EnvSince = 51

const AgentsShell = "agents:shell"

const ShellSince = 52

const AgentsSetup = "agents:setup"

const TerminalsCommand = "terminals:command"

const GitUserHooks = "git:user-hooks"

const CommandSince = 62

const AgentsTyped = "agents:typed"

const TypedSince = 62

const AgentsTypedOthers = "agents:typed-others"

const TypedOthersSince = 96

const AgentsOpencodeSignIn = "agents:opencode-sign-in"

const OpencodeSignInSince = 97

const AgentsCommand = "agents:command"

const OwnTypeSince = 63

const WatchSince = 62

const (
	KeptHooksSince        = 62
	HookListSince         = 62
	ShellIntegrationSince = 62
)

var olderLacks = []struct {
	since uint64
	words string
}{
	{WatchSince, "watching its worktrees' files"},
	{KeptHooksSince, "an agent's hooks kept while this Mac is away"},
	{HookListSince, "Codex's Interrupt"},
	{ShellIntegrationSince, "bento's shell integration"},
	{CommandSince, "the hooks of a commit or a push"},
	{CommandSince, "tasks there"},
	{CommandSince, "Compose there"},
	{PasswordPromptSince, "secure input at a password prompt"},
	{PlanSignInSince, "a Claude plan's sign-in there"},
	{RemoveNoFollowSince, "emptying bento's trash"},
	{AgentFoldersSince, "copying the conversations of agents this Mac has no record of before its server is removed"},
	{ContainerEndSince, "ending an agent's container with its terminal"},
	{FileIDSince, "telling a kept folder from another spelled alike as its disk does"},
	{AnswersOnlySince, "updating while an idle agent watches a published artifact"},
	{FencedSince, "writing in a worktree without following an agent's link"},
}

const AnswersOnlySince = 82

func OlderLacks(rev uint64) string {
	if rev == 0 {
		return ""
	}
	var words []string
	var since uint64
	for _, l := range olderLacks {
		if rev < l.since {
			words = append(words, l.words)
			since = max(since, l.since)
		}
	}
	if len(words) == 0 {
		return ""
	}
	line, need := words[0], "needs"
	if len(words) > 1 {
		line, need = strings.Join(words[:len(words)-1], ", ")+" and "+words[len(words)-1], "need"
	}
	return strings.ToUpper(line[:1]) + line[1:] + fmt.Sprintf(" %s revision %d.", need, since)
}

const StreamTools = "stream:tools"

const StreamProgram = "stream:program"

const StreamAsks = "stream:asks"

const StreamControl = "stream:control"

const StreamState = "stream:state"

func Lacks(caps []string, method, remEnv string) (string, bool) {
	if slices.Contains(caps, method) {
		return "", false
	}
	return Needs(method, remEnv), true
}

func Needs(method, remEnv string) string {
	n, ok := Since[method]
	if !ok {
		return "needs a newer bento's server on " + remEnv
	}
	return fmt.Sprintf("needs bento's server %d on %s", n, remEnv)
}

func Speaks(majors []uint32) (why string, ok bool) {
	if slices.Contains(majors, Major) {
		return "", true
	}
	for _, m := range majors {
		if m > Major {
			return "Update bento on this Mac: the server there speaks a newer protocol", false
		}
	}
	return "bento's server there is too old for this bento: it is updated by Set Up", false
}

func Capabilities() []string {
	var out []string
	for _, sd := range []struct {
		name    string
		methods []string
	}{
		{remenvv1.Session_ServiceDesc.ServiceName, names(remenvv1.Session_ServiceDesc.Methods, remenvv1.Session_ServiceDesc.Streams)},
		{remenvv1.RemEnv_ServiceDesc.ServiceName, names(remenvv1.RemEnv_ServiceDesc.Methods, remenvv1.RemEnv_ServiceDesc.Streams)},
		{remenvv1.Accounts_ServiceDesc.ServiceName, names(remenvv1.Accounts_ServiceDesc.Methods, remenvv1.Accounts_ServiceDesc.Streams)},
		{remenvv1.Terminals_ServiceDesc.ServiceName, names(remenvv1.Terminals_ServiceDesc.Methods, remenvv1.Terminals_ServiceDesc.Streams)},
		{remenvv1.Files_ServiceDesc.ServiceName, names(remenvv1.Files_ServiceDesc.Methods, remenvv1.Files_ServiceDesc.Streams)},
		{remenvv1.Git_ServiceDesc.ServiceName, names(remenvv1.Git_ServiceDesc.Methods, remenvv1.Git_ServiceDesc.Streams)},
		{remenvv1.Agents_ServiceDesc.ServiceName, names(remenvv1.Agents_ServiceDesc.Methods, remenvv1.Agents_ServiceDesc.Streams)},
	} {
		for _, m := range sd.methods {
			out = append(out, "/"+sd.name+"/"+m)
		}
	}
	out = append(out, StreamTerminals, AgentsNetworkRule, StreamTools, StreamProgram, StreamControl, StreamAsks, StreamState, AgentsProviders, AgentsCodexProfile, AgentsOwnFiles, AgentsEnv, AgentsShell, AgentsSetup, TerminalsCommand, GitUserHooks, AgentsTyped, AgentsCommand, AgentsTypedOthers, AgentsOpencodeSignIn)
	slices.Sort(out)
	return out
}

func names(ms []grpc.MethodDesc, ss []grpc.StreamDesc) []string {
	var out []string
	for _, m := range ms {
		out = append(out, m.MethodName)
	}
	for _, s := range ss {
		out = append(out, s.StreamName)
	}
	return out
}

const MaxMessage = 80 << 20

func ServerOptions() []grpc.ServerOption {
	return []grpc.ServerOption{grpc.MaxRecvMsgSize(MaxMessage), grpc.MaxSendMsgSize(MaxMessage),
		grpc.KeepaliveEnforcementPolicy(keepalive.EnforcementPolicy{MinTime: KeepaliveMinPing, PermitWithoutStream: true})}
}

func ClientOptions() grpc.DialOption {
	return grpc.WithDefaultCallOptions(grpc.MaxCallRecvMsgSize(MaxMessage), grpc.MaxCallSendMsgSize(MaxMessage))
}

var (
	HelperClientFrames = []string{"kept_states", "kept_keys", "kept_allowances", "relay_kept", "usage_took", "kept_services", "quitting", "lid_held", "awake_hand_over"}
	HelperOpens        = []string{"relay"}
	HelperServerFrames = []string{"usage", "key_refused"}
	RemEnvClientFrames = []string{"open", "input", "resize", "close", "hook_reply", "ask_post", "ask_end", "asks_open", "ask_answer", "state"}
	RemEnvOpens        = []string{"terminal", "hooks", "port", "tools", "program", "control"}
	RemEnvServerFrames = []string{"opened", "output", "exited", "error", "hook", "moved_on", "settled", "ask", "ask_answered", "ask_settled", "state", "foreground", "replay_ended", "replay_size", "stderr", "modes"}
)

var (
	HelperFields = map[string][]string{
		"Opened":                {"relay_address", "kept", "open_agent", "ended", "usage", "waited_seconds", "cut", "renewed", "since_unix", "first_quit_said", "no_tray"},
		"CreateTerminalRequest": {"env_exact", "app_kept"},
	}
	RemEnvFields = map[string][]string{
		"Opened":                {"terminal_id", "replay", "start"},
		"CreateTerminalRequest": {"cwd", "argv", "env", "cols", "rows", "command", "shell_integration"},
	}
)

const OwnPortRefused = "no such agent's port"
