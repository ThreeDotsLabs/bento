package reportpb

import (
	protoreflect "google.golang.org/protobuf/reflect/protoreflect"
	protoimpl "google.golang.org/protobuf/runtime/protoimpl"
	reflect "reflect"
	sync "sync"
	unsafe "unsafe"
)

const (
	_ = protoimpl.EnforceVersion(20 - protoimpl.MinVersion)
	_ = protoimpl.EnforceVersion(protoimpl.MaxVersion - 20)
)

type Usage struct {
	state              protoimpl.MessageState   `protogen:"open.v1"`
	App                *AppUsage                `protobuf:"bytes,1,opt,name=app,proto3" json:"app,omitempty"`
	AgentAccounts      *AgentAccountsUsage      `protobuf:"bytes,2,opt,name=agent_accounts,json=agentAccounts,proto3" json:"agent_accounts,omitempty"`
	CodeHostSignIn     *CodeHostSignInUsage     `protobuf:"bytes,3,opt,name=code_host_sign_in,json=codeHostSignIn,proto3" json:"code_host_sign_in,omitempty"`
	NewSpace           *NewSpaceUsage           `protobuf:"bytes,4,opt,name=new_space,json=newSpace,proto3" json:"new_space,omitempty"`
	Spaces             *SpacesUsage             `protobuf:"bytes,5,opt,name=spaces,proto3" json:"spaces,omitempty"`
	Agents             *AgentsUsage             `protobuf:"bytes,6,opt,name=agents,proto3" json:"agents,omitempty"`
	Sandboxes          *SandboxesUsage          `protobuf:"bytes,7,opt,name=sandboxes,proto3" json:"sandboxes,omitempty"`
	Worktrees          *WorktreesUsage          `protobuf:"bytes,8,opt,name=worktrees,proto3" json:"worktrees,omitempty"`
	Shipping           *ShippingUsage           `protobuf:"bytes,9,opt,name=shipping,proto3" json:"shipping,omitempty"`
	Approvals          *ApprovalsUsage          `protobuf:"bytes,10,opt,name=approvals,proto3" json:"approvals,omitempty"`
	Concierge          *ConciergeUsage          `protobuf:"bytes,11,opt,name=concierge,proto3" json:"concierge,omitempty"`
	CodeHost           *CodeHostUsage           `protobuf:"bytes,12,opt,name=code_host,json=codeHost,proto3" json:"code_host,omitempty"`
	Review             *ReviewUsage             `protobuf:"bytes,13,opt,name=review,proto3" json:"review,omitempty"`
	Overview           *OverviewUsage           `protobuf:"bytes,14,opt,name=overview,proto3" json:"overview,omitempty"`
	NavigationOpened   *NavigationUsage         `protobuf:"bytes,15,opt,name=navigation_opened,json=navigationOpened,proto3" json:"navigation_opened,omitempty"`
	Tabs               *TabsUsage               `protobuf:"bytes,16,opt,name=tabs,proto3" json:"tabs,omitempty"`
	Diffs              *DiffsUsage              `protobuf:"bytes,17,opt,name=diffs,proto3" json:"diffs,omitempty"`
	Editor             *EditorUsage             `protobuf:"bytes,18,opt,name=editor,proto3" json:"editor,omitempty"`
	Settings           *SettingsUsage           `protobuf:"bytes,19,opt,name=settings,proto3" json:"settings,omitempty"`
	Notifications      *NotificationsUsage      `protobuf:"bytes,20,opt,name=notifications,proto3" json:"notifications,omitempty"`
	ToolReads          *ToolReadsUsage          `protobuf:"bytes,21,opt,name=tool_reads,json=toolReads,proto3" json:"tool_reads,omitempty"`
	Demo               *DemoUsage               `protobuf:"bytes,22,opt,name=demo,proto3" json:"demo,omitempty"`
	ToolFailures       *ToolFailuresUsage       `protobuf:"bytes,23,opt,name=tool_failures,json=toolFailures,proto3" json:"tool_failures,omitempty"`
	RemoteEnvironments *RemoteEnvironmentsUsage `protobuf:"bytes,24,opt,name=remote_environments,json=remoteEnvironments,proto3" json:"remote_environments,omitempty"`
	KeepRunning        *KeepRunningUsage        `protobuf:"bytes,25,opt,name=keep_running,json=keepRunning,proto3" json:"keep_running,omitempty"`
	StarAsk            *StarAskUsage            `protobuf:"bytes,26,opt,name=star_ask,json=starAsk,proto3" json:"star_ask,omitempty"`
	Suggestions        *SuggestionsUsage        `protobuf:"bytes,27,opt,name=suggestions,proto3" json:"suggestions,omitempty"`
	TypedSentences     *TypedSentencesUsage     `protobuf:"bytes,28,opt,name=typed_sentences,json=typedSentences,proto3" json:"typed_sentences,omitempty"`
	unknownFields      protoimpl.UnknownFields
	sizeCache          protoimpl.SizeCache
}

func (x *Usage) Reset() {
	*x = Usage{}
	mi := &file_bento_reports_v1_usage_proto_msgTypes[0]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *Usage) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*Usage) ProtoMessage() {}

func (x *Usage) ProtoReflect() protoreflect.Message {
	mi := &file_bento_reports_v1_usage_proto_msgTypes[0]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*Usage) Descriptor() ([]byte, []int) {
	return file_bento_reports_v1_usage_proto_rawDescGZIP(), []int{0}
}

func (x *Usage) GetApp() *AppUsage {
	if x != nil {
		return x.App
	}
	return nil
}

func (x *Usage) GetAgentAccounts() *AgentAccountsUsage {
	if x != nil {
		return x.AgentAccounts
	}
	return nil
}

func (x *Usage) GetCodeHostSignIn() *CodeHostSignInUsage {
	if x != nil {
		return x.CodeHostSignIn
	}
	return nil
}

func (x *Usage) GetNewSpace() *NewSpaceUsage {
	if x != nil {
		return x.NewSpace
	}
	return nil
}

func (x *Usage) GetSpaces() *SpacesUsage {
	if x != nil {
		return x.Spaces
	}
	return nil
}

func (x *Usage) GetAgents() *AgentsUsage {
	if x != nil {
		return x.Agents
	}
	return nil
}

func (x *Usage) GetSandboxes() *SandboxesUsage {
	if x != nil {
		return x.Sandboxes
	}
	return nil
}

func (x *Usage) GetWorktrees() *WorktreesUsage {
	if x != nil {
		return x.Worktrees
	}
	return nil
}

func (x *Usage) GetShipping() *ShippingUsage {
	if x != nil {
		return x.Shipping
	}
	return nil
}

func (x *Usage) GetApprovals() *ApprovalsUsage {
	if x != nil {
		return x.Approvals
	}
	return nil
}

func (x *Usage) GetConcierge() *ConciergeUsage {
	if x != nil {
		return x.Concierge
	}
	return nil
}

func (x *Usage) GetCodeHost() *CodeHostUsage {
	if x != nil {
		return x.CodeHost
	}
	return nil
}

func (x *Usage) GetReview() *ReviewUsage {
	if x != nil {
		return x.Review
	}
	return nil
}

func (x *Usage) GetOverview() *OverviewUsage {
	if x != nil {
		return x.Overview
	}
	return nil
}

func (x *Usage) GetNavigationOpened() *NavigationUsage {
	if x != nil {
		return x.NavigationOpened
	}
	return nil
}

func (x *Usage) GetTabs() *TabsUsage {
	if x != nil {
		return x.Tabs
	}
	return nil
}

func (x *Usage) GetDiffs() *DiffsUsage {
	if x != nil {
		return x.Diffs
	}
	return nil
}

func (x *Usage) GetEditor() *EditorUsage {
	if x != nil {
		return x.Editor
	}
	return nil
}

func (x *Usage) GetSettings() *SettingsUsage {
	if x != nil {
		return x.Settings
	}
	return nil
}

func (x *Usage) GetNotifications() *NotificationsUsage {
	if x != nil {
		return x.Notifications
	}
	return nil
}

func (x *Usage) GetToolReads() *ToolReadsUsage {
	if x != nil {
		return x.ToolReads
	}
	return nil
}

func (x *Usage) GetDemo() *DemoUsage {
	if x != nil {
		return x.Demo
	}
	return nil
}

func (x *Usage) GetToolFailures() *ToolFailuresUsage {
	if x != nil {
		return x.ToolFailures
	}
	return nil
}

func (x *Usage) GetRemoteEnvironments() *RemoteEnvironmentsUsage {
	if x != nil {
		return x.RemoteEnvironments
	}
	return nil
}

func (x *Usage) GetKeepRunning() *KeepRunningUsage {
	if x != nil {
		return x.KeepRunning
	}
	return nil
}

func (x *Usage) GetStarAsk() *StarAskUsage {
	if x != nil {
		return x.StarAsk
	}
	return nil
}

func (x *Usage) GetSuggestions() *SuggestionsUsage {
	if x != nil {
		return x.Suggestions
	}
	return nil
}

func (x *Usage) GetTypedSentences() *TypedSentencesUsage {
	if x != nil {
		return x.TypedSentences
	}
	return nil
}

type AppUsage struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	Update        *AppUpdate             `protobuf:"bytes,2,opt,name=update,proto3" json:"update,omitempty"`
	Feedback      *AppFeedback           `protobuf:"bytes,3,opt,name=feedback,proto3" json:"feedback,omitempty"`
	WindowFroze   *AppFreezes            `protobuf:"bytes,4,opt,name=window_froze,json=windowFroze,proto3" json:"window_froze,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *AppUsage) Reset() {
	*x = AppUsage{}
	mi := &file_bento_reports_v1_usage_proto_msgTypes[1]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *AppUsage) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*AppUsage) ProtoMessage() {}

func (x *AppUsage) ProtoReflect() protoreflect.Message {
	mi := &file_bento_reports_v1_usage_proto_msgTypes[1]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*AppUsage) Descriptor() ([]byte, []int) {
	return file_bento_reports_v1_usage_proto_rawDescGZIP(), []int{1}
}

func (x *AppUsage) GetUpdate() *AppUpdate {
	if x != nil {
		return x.Update
	}
	return nil
}

func (x *AppUsage) GetFeedback() *AppFeedback {
	if x != nil {
		return x.Feedback
	}
	return nil
}

func (x *AppUsage) GetWindowFroze() *AppFreezes {
	if x != nil {
		return x.WindowFroze
	}
	return nil
}

type AppFreezes struct {
	state                                 protoimpl.MessageState `protogen:"open.v1"`
	WaitingForALock                       uint32                 `protobuf:"varint,1,opt,name=waiting_for_a_lock,json=waitingForALock,proto3" json:"waiting_for_a_lock,omitempty"`
	InsideLibghostty                      uint32                 `protobuf:"varint,2,opt,name=inside_libghostty,json=insideLibghostty,proto3" json:"inside_libghostty,omitempty"`
	BusyComputing                         uint32                 `protobuf:"varint,3,opt,name=busy_computing,json=busyComputing,proto3" json:"busy_computing,omitempty"`
	WaitingForAProgramOrTheDisk           uint32                 `protobuf:"varint,4,opt,name=waiting_for_a_program_or_the_disk,json=waitingForAProgramOrTheDisk,proto3" json:"waiting_for_a_program_or_the_disk,omitempty"`
	BentoStoppedAsAWhole                  uint32                 `protobuf:"varint,5,opt,name=bento_stopped_as_a_whole,json=bentoStoppedAsAWhole,proto3" json:"bento_stopped_as_a_whole,omitempty"`
	ComputerBusy                          uint32                 `protobuf:"varint,6,opt,name=computer_busy,json=computerBusy,proto3" json:"computer_busy,omitempty"`
	DrawingOnTheGpu                       uint32                 `protobuf:"varint,7,opt,name=drawing_on_the_gpu,json=drawingOnTheGpu,proto3" json:"drawing_on_the_gpu,omitempty"`
	Unclear                               uint32                 `protobuf:"varint,8,opt,name=unclear,proto3" json:"unclear,omitempty"`
	NotGivenACore                         uint32                 `protobuf:"varint,9,opt,name=not_given_a_core,json=notGivenACore,proto3" json:"not_given_a_core,omitempty"`
	WaitingForMemory                      uint32                 `protobuf:"varint,10,opt,name=waiting_for_memory,json=waitingForMemory,proto3" json:"waiting_for_memory,omitempty"`
	WaitingForDocker                      uint32                 `protobuf:"varint,11,opt,name=waiting_for_docker,json=waitingForDocker,proto3" json:"waiting_for_docker,omitempty"`
	MainThreadStoppedAnswering            uint32                 `protobuf:"varint,12,opt,name=main_thread_stopped_answering,json=mainThreadStoppedAnswering,proto3" json:"main_thread_stopped_answering,omitempty"`
	WaitingForMacosToTakeTheFrame         uint32                 `protobuf:"varint,13,opt,name=waiting_for_macos_to_take_the_frame,json=waitingForMacosToTakeTheFrame,proto3" json:"waiting_for_macos_to_take_the_frame,omitempty"`
	WaitingForTheCompositorToTakeTheFrame uint32                 `protobuf:"varint,14,opt,name=waiting_for_the_compositor_to_take_the_frame,json=waitingForTheCompositorToTakeTheFrame,proto3" json:"waiting_for_the_compositor_to_take_the_frame,omitempty"`
	WindowNotInUse                        uint32                 `protobuf:"varint,15,opt,name=window_not_in_use,json=windowNotInUse,proto3" json:"window_not_in_use,omitempty"`
	MemoryPressureCritical                uint32                 `protobuf:"varint,16,opt,name=memory_pressure_critical,json=memoryPressureCritical,proto3" json:"memory_pressure_critical,omitempty"`
	unknownFields                         protoimpl.UnknownFields
	sizeCache                             protoimpl.SizeCache
}

func (x *AppFreezes) Reset() {
	*x = AppFreezes{}
	mi := &file_bento_reports_v1_usage_proto_msgTypes[2]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *AppFreezes) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*AppFreezes) ProtoMessage() {}

func (x *AppFreezes) ProtoReflect() protoreflect.Message {
	mi := &file_bento_reports_v1_usage_proto_msgTypes[2]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*AppFreezes) Descriptor() ([]byte, []int) {
	return file_bento_reports_v1_usage_proto_rawDescGZIP(), []int{2}
}

func (x *AppFreezes) GetWaitingForALock() uint32 {
	if x != nil {
		return x.WaitingForALock
	}
	return 0
}

func (x *AppFreezes) GetInsideLibghostty() uint32 {
	if x != nil {
		return x.InsideLibghostty
	}
	return 0
}

func (x *AppFreezes) GetBusyComputing() uint32 {
	if x != nil {
		return x.BusyComputing
	}
	return 0
}

func (x *AppFreezes) GetWaitingForAProgramOrTheDisk() uint32 {
	if x != nil {
		return x.WaitingForAProgramOrTheDisk
	}
	return 0
}

func (x *AppFreezes) GetBentoStoppedAsAWhole() uint32 {
	if x != nil {
		return x.BentoStoppedAsAWhole
	}
	return 0
}

func (x *AppFreezes) GetComputerBusy() uint32 {
	if x != nil {
		return x.ComputerBusy
	}
	return 0
}

func (x *AppFreezes) GetDrawingOnTheGpu() uint32 {
	if x != nil {
		return x.DrawingOnTheGpu
	}
	return 0
}

func (x *AppFreezes) GetUnclear() uint32 {
	if x != nil {
		return x.Unclear
	}
	return 0
}

func (x *AppFreezes) GetNotGivenACore() uint32 {
	if x != nil {
		return x.NotGivenACore
	}
	return 0
}

func (x *AppFreezes) GetWaitingForMemory() uint32 {
	if x != nil {
		return x.WaitingForMemory
	}
	return 0
}

func (x *AppFreezes) GetWaitingForDocker() uint32 {
	if x != nil {
		return x.WaitingForDocker
	}
	return 0
}

func (x *AppFreezes) GetMainThreadStoppedAnswering() uint32 {
	if x != nil {
		return x.MainThreadStoppedAnswering
	}
	return 0
}

func (x *AppFreezes) GetWaitingForMacosToTakeTheFrame() uint32 {
	if x != nil {
		return x.WaitingForMacosToTakeTheFrame
	}
	return 0
}

func (x *AppFreezes) GetWaitingForTheCompositorToTakeTheFrame() uint32 {
	if x != nil {
		return x.WaitingForTheCompositorToTakeTheFrame
	}
	return 0
}

func (x *AppFreezes) GetWindowNotInUse() uint32 {
	if x != nil {
		return x.WindowNotInUse
	}
	return 0
}

func (x *AppFreezes) GetMemoryPressureCritical() uint32 {
	if x != nil {
		return x.MemoryPressureCritical
	}
	return 0
}

type AppFeedback struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	Opened        uint32                 `protobuf:"varint,1,opt,name=opened,proto3" json:"opened,omitempty"`
	Posted        uint32                 `protobuf:"varint,2,opt,name=posted,proto3" json:"posted,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *AppFeedback) Reset() {
	*x = AppFeedback{}
	mi := &file_bento_reports_v1_usage_proto_msgTypes[3]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *AppFeedback) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*AppFeedback) ProtoMessage() {}

func (x *AppFeedback) ProtoReflect() protoreflect.Message {
	mi := &file_bento_reports_v1_usage_proto_msgTypes[3]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*AppFeedback) Descriptor() ([]byte, []int) {
	return file_bento_reports_v1_usage_proto_rawDescGZIP(), []int{3}
}

func (x *AppFeedback) GetOpened() uint32 {
	if x != nil {
		return x.Opened
	}
	return 0
}

func (x *AppFeedback) GetPosted() uint32 {
	if x != nil {
		return x.Posted
	}
	return 0
}

type AppUpdate struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	Installed     uint32                 `protobuf:"varint,1,opt,name=installed,proto3" json:"installed,omitempty"`
	FailedBecause *AppUpdateFailed       `protobuf:"bytes,3,opt,name=failed_because,json=failedBecause,proto3" json:"failed_because,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *AppUpdate) Reset() {
	*x = AppUpdate{}
	mi := &file_bento_reports_v1_usage_proto_msgTypes[4]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *AppUpdate) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*AppUpdate) ProtoMessage() {}

func (x *AppUpdate) ProtoReflect() protoreflect.Message {
	mi := &file_bento_reports_v1_usage_proto_msgTypes[4]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*AppUpdate) Descriptor() ([]byte, []int) {
	return file_bento_reports_v1_usage_proto_rawDescGZIP(), []int{4}
}

func (x *AppUpdate) GetInstalled() uint32 {
	if x != nil {
		return x.Installed
	}
	return 0
}

func (x *AppUpdate) GetFailedBecause() *AppUpdateFailed {
	if x != nil {
		return x.FailedBecause
	}
	return nil
}

type AppUpdateFailed struct {
	state               protoimpl.MessageState `protogen:"open.v1"`
	NothingNewer        uint32                 `protobuf:"varint,1,opt,name=nothing_newer,json=nothingNewer,proto3" json:"nothing_newer,omitempty"`
	Download            uint32                 `protobuf:"varint,2,opt,name=download,proto3" json:"download,omitempty"`
	ChecksumOrSignature uint32                 `protobuf:"varint,3,opt,name=checksum_or_signature,json=checksumOrSignature,proto3" json:"checksum_or_signature,omitempty"`
	Homebrew            uint32                 `protobuf:"varint,4,opt,name=homebrew,proto3" json:"homebrew,omitempty"`
	Replace             uint32                 `protobuf:"varint,5,opt,name=replace,proto3" json:"replace,omitempty"`
	Other               uint32                 `protobuf:"varint,6,opt,name=other,proto3" json:"other,omitempty"`
	unknownFields       protoimpl.UnknownFields
	sizeCache           protoimpl.SizeCache
}

func (x *AppUpdateFailed) Reset() {
	*x = AppUpdateFailed{}
	mi := &file_bento_reports_v1_usage_proto_msgTypes[5]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *AppUpdateFailed) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*AppUpdateFailed) ProtoMessage() {}

func (x *AppUpdateFailed) ProtoReflect() protoreflect.Message {
	mi := &file_bento_reports_v1_usage_proto_msgTypes[5]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*AppUpdateFailed) Descriptor() ([]byte, []int) {
	return file_bento_reports_v1_usage_proto_rawDescGZIP(), []int{5}
}

func (x *AppUpdateFailed) GetNothingNewer() uint32 {
	if x != nil {
		return x.NothingNewer
	}
	return 0
}

func (x *AppUpdateFailed) GetDownload() uint32 {
	if x != nil {
		return x.Download
	}
	return 0
}

func (x *AppUpdateFailed) GetChecksumOrSignature() uint32 {
	if x != nil {
		return x.ChecksumOrSignature
	}
	return 0
}

func (x *AppUpdateFailed) GetHomebrew() uint32 {
	if x != nil {
		return x.Homebrew
	}
	return 0
}

func (x *AppUpdateFailed) GetReplace() uint32 {
	if x != nil {
		return x.Replace
	}
	return 0
}

func (x *AppUpdateFailed) GetOther() uint32 {
	if x != nil {
		return x.Other
	}
	return 0
}

type AgentAccountsUsage struct {
	state                    protoimpl.MessageState      `protogen:"open.v1"`
	TestButtonPressed        *AccountTestResults         `protobuf:"bytes,1,opt,name=test_button_pressed,json=testButtonPressed,proto3" json:"test_button_pressed,omitempty"`
	SignIn                   *AccountsSignIn             `protobuf:"bytes,2,opt,name=sign_in,json=signIn,proto3" json:"sign_in,omitempty"`
	AgentMovedToOtherAccount *AccountsAgentMoved         `protobuf:"bytes,3,opt,name=agent_moved_to_other_account,json=agentMovedToOtherAccount,proto3" json:"agent_moved_to_other_account,omitempty"`
	AccountsAdded            uint32                      `protobuf:"varint,4,opt,name=accounts_added,json=accountsAdded,proto3" json:"accounts_added,omitempty"`
	AccountsEdited           uint32                      `protobuf:"varint,5,opt,name=accounts_edited,json=accountsEdited,proto3" json:"accounts_edited,omitempty"`
	AccountsRemoved          uint32                      `protobuf:"varint,6,opt,name=accounts_removed,json=accountsRemoved,proto3" json:"accounts_removed,omitempty"`
	Budget                   *AccountsBudget             `protobuf:"bytes,7,opt,name=budget,proto3" json:"budget,omitempty"`
	DefaultAccountChanged    *AccountChosenFrom          `protobuf:"bytes,8,opt,name=default_account_changed,json=defaultAccountChanged,proto3" json:"default_account_changed,omitempty"`
	ConciergeAccountChanged  *ConciergeAccountChosenFrom `protobuf:"bytes,9,opt,name=concierge_account_changed,json=conciergeAccountChanged,proto3" json:"concierge_account_changed,omitempty"`
	unknownFields            protoimpl.UnknownFields
	sizeCache                protoimpl.SizeCache
}

func (x *AgentAccountsUsage) Reset() {
	*x = AgentAccountsUsage{}
	mi := &file_bento_reports_v1_usage_proto_msgTypes[6]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *AgentAccountsUsage) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*AgentAccountsUsage) ProtoMessage() {}

func (x *AgentAccountsUsage) ProtoReflect() protoreflect.Message {
	mi := &file_bento_reports_v1_usage_proto_msgTypes[6]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*AgentAccountsUsage) Descriptor() ([]byte, []int) {
	return file_bento_reports_v1_usage_proto_rawDescGZIP(), []int{6}
}

func (x *AgentAccountsUsage) GetTestButtonPressed() *AccountTestResults {
	if x != nil {
		return x.TestButtonPressed
	}
	return nil
}

func (x *AgentAccountsUsage) GetSignIn() *AccountsSignIn {
	if x != nil {
		return x.SignIn
	}
	return nil
}

func (x *AgentAccountsUsage) GetAgentMovedToOtherAccount() *AccountsAgentMoved {
	if x != nil {
		return x.AgentMovedToOtherAccount
	}
	return nil
}

func (x *AgentAccountsUsage) GetAccountsAdded() uint32 {
	if x != nil {
		return x.AccountsAdded
	}
	return 0
}

func (x *AgentAccountsUsage) GetAccountsEdited() uint32 {
	if x != nil {
		return x.AccountsEdited
	}
	return 0
}

func (x *AgentAccountsUsage) GetAccountsRemoved() uint32 {
	if x != nil {
		return x.AccountsRemoved
	}
	return 0
}

func (x *AgentAccountsUsage) GetBudget() *AccountsBudget {
	if x != nil {
		return x.Budget
	}
	return nil
}

func (x *AgentAccountsUsage) GetDefaultAccountChanged() *AccountChosenFrom {
	if x != nil {
		return x.DefaultAccountChanged
	}
	return nil
}

func (x *AgentAccountsUsage) GetConciergeAccountChanged() *ConciergeAccountChosenFrom {
	if x != nil {
		return x.ConciergeAccountChanged
	}
	return nil
}

type ConciergeAccountChosenFrom struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	UsagePopup    uint32                 `protobuf:"varint,1,opt,name=usage_popup,json=usagePopup,proto3" json:"usage_popup,omitempty"`
	Settings      uint32                 `protobuf:"varint,2,opt,name=settings,proto3" json:"settings,omitempty"`
	Other         uint32                 `protobuf:"varint,3,opt,name=other,proto3" json:"other,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *ConciergeAccountChosenFrom) Reset() {
	*x = ConciergeAccountChosenFrom{}
	mi := &file_bento_reports_v1_usage_proto_msgTypes[7]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *ConciergeAccountChosenFrom) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*ConciergeAccountChosenFrom) ProtoMessage() {}

func (x *ConciergeAccountChosenFrom) ProtoReflect() protoreflect.Message {
	mi := &file_bento_reports_v1_usage_proto_msgTypes[7]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*ConciergeAccountChosenFrom) Descriptor() ([]byte, []int) {
	return file_bento_reports_v1_usage_proto_rawDescGZIP(), []int{7}
}

func (x *ConciergeAccountChosenFrom) GetUsagePopup() uint32 {
	if x != nil {
		return x.UsagePopup
	}
	return 0
}

func (x *ConciergeAccountChosenFrom) GetSettings() uint32 {
	if x != nil {
		return x.Settings
	}
	return 0
}

func (x *ConciergeAccountChosenFrom) GetOther() uint32 {
	if x != nil {
		return x.Other
	}
	return 0
}

type AccountChosenFrom struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	UsagePopup    uint32                 `protobuf:"varint,1,opt,name=usage_popup,json=usagePopup,proto3" json:"usage_popup,omitempty"`
	Search        uint32                 `protobuf:"varint,2,opt,name=search,proto3" json:"search,omitempty"`
	Settings      uint32                 `protobuf:"varint,3,opt,name=settings,proto3" json:"settings,omitempty"`
	Balloon       uint32                 `protobuf:"varint,4,opt,name=balloon,proto3" json:"balloon,omitempty"`
	Other         uint32                 `protobuf:"varint,5,opt,name=other,proto3" json:"other,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *AccountChosenFrom) Reset() {
	*x = AccountChosenFrom{}
	mi := &file_bento_reports_v1_usage_proto_msgTypes[8]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *AccountChosenFrom) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*AccountChosenFrom) ProtoMessage() {}

func (x *AccountChosenFrom) ProtoReflect() protoreflect.Message {
	mi := &file_bento_reports_v1_usage_proto_msgTypes[8]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*AccountChosenFrom) Descriptor() ([]byte, []int) {
	return file_bento_reports_v1_usage_proto_rawDescGZIP(), []int{8}
}

func (x *AccountChosenFrom) GetUsagePopup() uint32 {
	if x != nil {
		return x.UsagePopup
	}
	return 0
}

func (x *AccountChosenFrom) GetSearch() uint32 {
	if x != nil {
		return x.Search
	}
	return 0
}

func (x *AccountChosenFrom) GetSettings() uint32 {
	if x != nil {
		return x.Settings
	}
	return 0
}

func (x *AccountChosenFrom) GetBalloon() uint32 {
	if x != nil {
		return x.Balloon
	}
	return 0
}

func (x *AccountChosenFrom) GetOther() uint32 {
	if x != nil {
		return x.Other
	}
	return 0
}

type AccountTestResults struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	Passed        uint32                 `protobuf:"varint,1,opt,name=passed,proto3" json:"passed,omitempty"`
	Failed        *AccountTestFailed     `protobuf:"bytes,2,opt,name=failed,proto3" json:"failed,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *AccountTestResults) Reset() {
	*x = AccountTestResults{}
	mi := &file_bento_reports_v1_usage_proto_msgTypes[9]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *AccountTestResults) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*AccountTestResults) ProtoMessage() {}

func (x *AccountTestResults) ProtoReflect() protoreflect.Message {
	mi := &file_bento_reports_v1_usage_proto_msgTypes[9]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*AccountTestResults) Descriptor() ([]byte, []int) {
	return file_bento_reports_v1_usage_proto_rawDescGZIP(), []int{9}
}

func (x *AccountTestResults) GetPassed() uint32 {
	if x != nil {
		return x.Passed
	}
	return 0
}

func (x *AccountTestResults) GetFailed() *AccountTestFailed {
	if x != nil {
		return x.Failed
	}
	return nil
}

type AccountTestFailed struct {
	state                protoimpl.MessageState `protogen:"open.v1"`
	SignInExpired        uint32                 `protobuf:"varint,1,opt,name=sign_in_expired,json=signInExpired,proto3" json:"sign_in_expired,omitempty"`
	SignInMissing        uint32                 `protobuf:"varint,2,opt,name=sign_in_missing,json=signInMissing,proto3" json:"sign_in_missing,omitempty"`
	SignInUnreadable     uint32                 `protobuf:"varint,3,opt,name=sign_in_unreadable,json=signInUnreadable,proto3" json:"sign_in_unreadable,omitempty"`
	BentoSignInMissing   uint32                 `protobuf:"varint,4,opt,name=bento_sign_in_missing,json=bentoSignInMissing,proto3" json:"bento_sign_in_missing,omitempty"`
	VariableEmpty        uint32                 `protobuf:"varint,5,opt,name=variable_empty,json=variableEmpty,proto3" json:"variable_empty,omitempty"`
	ScriptWaitsForInput  uint32                 `protobuf:"varint,6,opt,name=script_waits_for_input,json=scriptWaitsForInput,proto3" json:"script_waits_for_input,omitempty"`
	ScriptPrintedNothing uint32                 `protobuf:"varint,7,opt,name=script_printed_nothing,json=scriptPrintedNothing,proto3" json:"script_printed_nothing,omitempty"`
	ProviderRefused      uint32                 `protobuf:"varint,8,opt,name=provider_refused,json=providerRefused,proto3" json:"provider_refused,omitempty"`
	ProviderUnreachable  uint32                 `protobuf:"varint,9,opt,name=provider_unreachable,json=providerUnreachable,proto3" json:"provider_unreachable,omitempty"`
	Other                uint32                 `protobuf:"varint,10,opt,name=other,proto3" json:"other,omitempty"`
	AgentNotInstalled    uint32                 `protobuf:"varint,11,opt,name=agent_not_installed,json=agentNotInstalled,proto3" json:"agent_not_installed,omitempty"`
	unknownFields        protoimpl.UnknownFields
	sizeCache            protoimpl.SizeCache
}

func (x *AccountTestFailed) Reset() {
	*x = AccountTestFailed{}
	mi := &file_bento_reports_v1_usage_proto_msgTypes[10]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *AccountTestFailed) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*AccountTestFailed) ProtoMessage() {}

func (x *AccountTestFailed) ProtoReflect() protoreflect.Message {
	mi := &file_bento_reports_v1_usage_proto_msgTypes[10]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*AccountTestFailed) Descriptor() ([]byte, []int) {
	return file_bento_reports_v1_usage_proto_rawDescGZIP(), []int{10}
}

func (x *AccountTestFailed) GetSignInExpired() uint32 {
	if x != nil {
		return x.SignInExpired
	}
	return 0
}

func (x *AccountTestFailed) GetSignInMissing() uint32 {
	if x != nil {
		return x.SignInMissing
	}
	return 0
}

func (x *AccountTestFailed) GetSignInUnreadable() uint32 {
	if x != nil {
		return x.SignInUnreadable
	}
	return 0
}

func (x *AccountTestFailed) GetBentoSignInMissing() uint32 {
	if x != nil {
		return x.BentoSignInMissing
	}
	return 0
}

func (x *AccountTestFailed) GetVariableEmpty() uint32 {
	if x != nil {
		return x.VariableEmpty
	}
	return 0
}

func (x *AccountTestFailed) GetScriptWaitsForInput() uint32 {
	if x != nil {
		return x.ScriptWaitsForInput
	}
	return 0
}

func (x *AccountTestFailed) GetScriptPrintedNothing() uint32 {
	if x != nil {
		return x.ScriptPrintedNothing
	}
	return 0
}

func (x *AccountTestFailed) GetProviderRefused() uint32 {
	if x != nil {
		return x.ProviderRefused
	}
	return 0
}

func (x *AccountTestFailed) GetProviderUnreachable() uint32 {
	if x != nil {
		return x.ProviderUnreachable
	}
	return 0
}

func (x *AccountTestFailed) GetOther() uint32 {
	if x != nil {
		return x.Other
	}
	return 0
}

func (x *AccountTestFailed) GetAgentNotInstalled() uint32 {
	if x != nil {
		return x.AgentNotInstalled
	}
	return 0
}

type AccountsSignIn struct {
	state         protoimpl.MessageState  `protogen:"open.v1"`
	SignedInFrom  *AccountsSignInSignedIn `protobuf:"bytes,1,opt,name=signed_in_from,json=signedInFrom,proto3" json:"signed_in_from,omitempty"`
	Cancelled     uint32                  `protobuf:"varint,2,opt,name=cancelled,proto3" json:"cancelled,omitempty"`
	Failed        *AccountsSignInFailed   `protobuf:"bytes,3,opt,name=failed,proto3" json:"failed,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *AccountsSignIn) Reset() {
	*x = AccountsSignIn{}
	mi := &file_bento_reports_v1_usage_proto_msgTypes[11]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *AccountsSignIn) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*AccountsSignIn) ProtoMessage() {}

func (x *AccountsSignIn) ProtoReflect() protoreflect.Message {
	mi := &file_bento_reports_v1_usage_proto_msgTypes[11]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*AccountsSignIn) Descriptor() ([]byte, []int) {
	return file_bento_reports_v1_usage_proto_rawDescGZIP(), []int{11}
}

func (x *AccountsSignIn) GetSignedInFrom() *AccountsSignInSignedIn {
	if x != nil {
		return x.SignedInFrom
	}
	return nil
}

func (x *AccountsSignIn) GetCancelled() uint32 {
	if x != nil {
		return x.Cancelled
	}
	return 0
}

func (x *AccountsSignIn) GetFailed() *AccountsSignInFailed {
	if x != nil {
		return x.Failed
	}
	return nil
}

type AccountsSignInSignedIn struct {
	state            protoimpl.MessageState `protogen:"open.v1"`
	SettingsAccounts uint32                 `protobuf:"varint,1,opt,name=settings_accounts,json=settingsAccounts,proto3" json:"settings_accounts,omitempty"`
	FailureBalloon   uint32                 `protobuf:"varint,2,opt,name=failure_balloon,json=failureBalloon,proto3" json:"failure_balloon,omitempty"`
	NewSpaceSheet    uint32                 `protobuf:"varint,3,opt,name=new_space_sheet,json=newSpaceSheet,proto3" json:"new_space_sheet,omitempty"`
	ConciergeError   uint32                 `protobuf:"varint,4,opt,name=concierge_error,json=conciergeError,proto3" json:"concierge_error,omitempty"`
	LoginInConcierge uint32                 `protobuf:"varint,5,opt,name=login_in_concierge,json=loginInConcierge,proto3" json:"login_in_concierge,omitempty"`
	LoginInAgentTab  uint32                 `protobuf:"varint,6,opt,name=login_in_agent_tab,json=loginInAgentTab,proto3" json:"login_in_agent_tab,omitempty"`
	StartScreen      uint32                 `protobuf:"varint,7,opt,name=start_screen,json=startScreen,proto3" json:"start_screen,omitempty"`
	unknownFields    protoimpl.UnknownFields
	sizeCache        protoimpl.SizeCache
}

func (x *AccountsSignInSignedIn) Reset() {
	*x = AccountsSignInSignedIn{}
	mi := &file_bento_reports_v1_usage_proto_msgTypes[12]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *AccountsSignInSignedIn) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*AccountsSignInSignedIn) ProtoMessage() {}

func (x *AccountsSignInSignedIn) ProtoReflect() protoreflect.Message {
	mi := &file_bento_reports_v1_usage_proto_msgTypes[12]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*AccountsSignInSignedIn) Descriptor() ([]byte, []int) {
	return file_bento_reports_v1_usage_proto_rawDescGZIP(), []int{12}
}

func (x *AccountsSignInSignedIn) GetSettingsAccounts() uint32 {
	if x != nil {
		return x.SettingsAccounts
	}
	return 0
}

func (x *AccountsSignInSignedIn) GetFailureBalloon() uint32 {
	if x != nil {
		return x.FailureBalloon
	}
	return 0
}

func (x *AccountsSignInSignedIn) GetNewSpaceSheet() uint32 {
	if x != nil {
		return x.NewSpaceSheet
	}
	return 0
}

func (x *AccountsSignInSignedIn) GetConciergeError() uint32 {
	if x != nil {
		return x.ConciergeError
	}
	return 0
}

func (x *AccountsSignInSignedIn) GetLoginInConcierge() uint32 {
	if x != nil {
		return x.LoginInConcierge
	}
	return 0
}

func (x *AccountsSignInSignedIn) GetLoginInAgentTab() uint32 {
	if x != nil {
		return x.LoginInAgentTab
	}
	return 0
}

func (x *AccountsSignInSignedIn) GetStartScreen() uint32 {
	if x != nil {
		return x.StartScreen
	}
	return 0
}

type AccountsSignInFailed struct {
	state                protoimpl.MessageState `protogen:"open.v1"`
	AgentNotInstalled    uint32                 `protobuf:"varint,1,opt,name=agent_not_installed,json=agentNotInstalled,proto3" json:"agent_not_installed,omitempty"`
	KeychainDenied       uint32                 `protobuf:"varint,2,opt,name=keychain_denied,json=keychainDenied,proto3" json:"keychain_denied,omitempty"`
	OtherAccountSignedIn uint32                 `protobuf:"varint,3,opt,name=other_account_signed_in,json=otherAccountSignedIn,proto3" json:"other_account_signed_in,omitempty"`
	TimedOut             uint32                 `protobuf:"varint,4,opt,name=timed_out,json=timedOut,proto3" json:"timed_out,omitempty"`
	ConciergeCantSignIn  uint32                 `protobuf:"varint,5,opt,name=concierge_cant_sign_in,json=conciergeCantSignIn,proto3" json:"concierge_cant_sign_in,omitempty"`
	Other                uint32                 `protobuf:"varint,6,opt,name=other,proto3" json:"other,omitempty"`
	unknownFields        protoimpl.UnknownFields
	sizeCache            protoimpl.SizeCache
}

func (x *AccountsSignInFailed) Reset() {
	*x = AccountsSignInFailed{}
	mi := &file_bento_reports_v1_usage_proto_msgTypes[13]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *AccountsSignInFailed) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*AccountsSignInFailed) ProtoMessage() {}

func (x *AccountsSignInFailed) ProtoReflect() protoreflect.Message {
	mi := &file_bento_reports_v1_usage_proto_msgTypes[13]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*AccountsSignInFailed) Descriptor() ([]byte, []int) {
	return file_bento_reports_v1_usage_proto_rawDescGZIP(), []int{13}
}

func (x *AccountsSignInFailed) GetAgentNotInstalled() uint32 {
	if x != nil {
		return x.AgentNotInstalled
	}
	return 0
}

func (x *AccountsSignInFailed) GetKeychainDenied() uint32 {
	if x != nil {
		return x.KeychainDenied
	}
	return 0
}

func (x *AccountsSignInFailed) GetOtherAccountSignedIn() uint32 {
	if x != nil {
		return x.OtherAccountSignedIn
	}
	return 0
}

func (x *AccountsSignInFailed) GetTimedOut() uint32 {
	if x != nil {
		return x.TimedOut
	}
	return 0
}

func (x *AccountsSignInFailed) GetConciergeCantSignIn() uint32 {
	if x != nil {
		return x.ConciergeCantSignIn
	}
	return 0
}

func (x *AccountsSignInFailed) GetOther() uint32 {
	if x != nil {
		return x.Other
	}
	return 0
}

type AccountsAgentMoved struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	MovedFrom     *AccountMovedFrom      `protobuf:"bytes,1,opt,name=moved_from,json=movedFrom,proto3" json:"moved_from,omitempty"`
	Failed        uint32                 `protobuf:"varint,2,opt,name=failed,proto3" json:"failed,omitempty"`
	MovedBack     uint32                 `protobuf:"varint,3,opt,name=moved_back,json=movedBack,proto3" json:"moved_back,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *AccountsAgentMoved) Reset() {
	*x = AccountsAgentMoved{}
	mi := &file_bento_reports_v1_usage_proto_msgTypes[14]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *AccountsAgentMoved) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*AccountsAgentMoved) ProtoMessage() {}

func (x *AccountsAgentMoved) ProtoReflect() protoreflect.Message {
	mi := &file_bento_reports_v1_usage_proto_msgTypes[14]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*AccountsAgentMoved) Descriptor() ([]byte, []int) {
	return file_bento_reports_v1_usage_proto_rawDescGZIP(), []int{14}
}

func (x *AccountsAgentMoved) GetMovedFrom() *AccountMovedFrom {
	if x != nil {
		return x.MovedFrom
	}
	return nil
}

func (x *AccountsAgentMoved) GetFailed() uint32 {
	if x != nil {
		return x.Failed
	}
	return 0
}

func (x *AccountsAgentMoved) GetMovedBack() uint32 {
	if x != nil {
		return x.MovedBack
	}
	return 0
}

type AccountMovedFrom struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	UsagePopup    uint32                 `protobuf:"varint,1,opt,name=usage_popup,json=usagePopup,proto3" json:"usage_popup,omitempty"`
	MoveThem      uint32                 `protobuf:"varint,2,opt,name=move_them,json=moveThem,proto3" json:"move_them,omitempty"`
	Search        uint32                 `protobuf:"varint,3,opt,name=search,proto3" json:"search,omitempty"`
	Tool          uint32                 `protobuf:"varint,4,opt,name=tool,proto3" json:"tool,omitempty"`
	Other         uint32                 `protobuf:"varint,5,opt,name=other,proto3" json:"other,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *AccountMovedFrom) Reset() {
	*x = AccountMovedFrom{}
	mi := &file_bento_reports_v1_usage_proto_msgTypes[15]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *AccountMovedFrom) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*AccountMovedFrom) ProtoMessage() {}

func (x *AccountMovedFrom) ProtoReflect() protoreflect.Message {
	mi := &file_bento_reports_v1_usage_proto_msgTypes[15]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*AccountMovedFrom) Descriptor() ([]byte, []int) {
	return file_bento_reports_v1_usage_proto_rawDescGZIP(), []int{15}
}

func (x *AccountMovedFrom) GetUsagePopup() uint32 {
	if x != nil {
		return x.UsagePopup
	}
	return 0
}

func (x *AccountMovedFrom) GetMoveThem() uint32 {
	if x != nil {
		return x.MoveThem
	}
	return 0
}

func (x *AccountMovedFrom) GetSearch() uint32 {
	if x != nil {
		return x.Search
	}
	return 0
}

func (x *AccountMovedFrom) GetTool() uint32 {
	if x != nil {
		return x.Tool
	}
	return 0
}

func (x *AccountMovedFrom) GetOther() uint32 {
	if x != nil {
		return x.Other
	}
	return 0
}

type AccountsBudget struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	Set           uint32                 `protobuf:"varint,1,opt,name=set,proto3" json:"set,omitempty"`
	Ended         uint32                 `protobuf:"varint,2,opt,name=ended,proto3" json:"ended,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *AccountsBudget) Reset() {
	*x = AccountsBudget{}
	mi := &file_bento_reports_v1_usage_proto_msgTypes[16]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *AccountsBudget) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*AccountsBudget) ProtoMessage() {}

func (x *AccountsBudget) ProtoReflect() protoreflect.Message {
	mi := &file_bento_reports_v1_usage_proto_msgTypes[16]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*AccountsBudget) Descriptor() ([]byte, []int) {
	return file_bento_reports_v1_usage_proto_rawDescGZIP(), []int{16}
}

func (x *AccountsBudget) GetSet() uint32 {
	if x != nil {
		return x.Set
	}
	return 0
}

func (x *AccountsBudget) GetEnded() uint32 {
	if x != nil {
		return x.Ended
	}
	return 0
}

type CodeHostSignInUsage struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	SignedIn      *GitHostsSignedIn      `protobuf:"bytes,1,opt,name=signed_in,json=signedIn,proto3" json:"signed_in,omitempty"`
	SignInFailed  *GitHostsSignInFailed  `protobuf:"bytes,2,opt,name=sign_in_failed,json=signInFailed,proto3" json:"sign_in_failed,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *CodeHostSignInUsage) Reset() {
	*x = CodeHostSignInUsage{}
	mi := &file_bento_reports_v1_usage_proto_msgTypes[17]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *CodeHostSignInUsage) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*CodeHostSignInUsage) ProtoMessage() {}

func (x *CodeHostSignInUsage) ProtoReflect() protoreflect.Message {
	mi := &file_bento_reports_v1_usage_proto_msgTypes[17]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*CodeHostSignInUsage) Descriptor() ([]byte, []int) {
	return file_bento_reports_v1_usage_proto_rawDescGZIP(), []int{17}
}

func (x *CodeHostSignInUsage) GetSignedIn() *GitHostsSignedIn {
	if x != nil {
		return x.SignedIn
	}
	return nil
}

func (x *CodeHostSignInUsage) GetSignInFailed() *GitHostsSignInFailed {
	if x != nil {
		return x.SignInFailed
	}
	return nil
}

type GitHostsSignedIn struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	Github        uint32                 `protobuf:"varint,1,opt,name=github,proto3" json:"github,omitempty"`
	Gitlab        uint32                 `protobuf:"varint,2,opt,name=gitlab,proto3" json:"gitlab,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *GitHostsSignedIn) Reset() {
	*x = GitHostsSignedIn{}
	mi := &file_bento_reports_v1_usage_proto_msgTypes[18]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *GitHostsSignedIn) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*GitHostsSignedIn) ProtoMessage() {}

func (x *GitHostsSignedIn) ProtoReflect() protoreflect.Message {
	mi := &file_bento_reports_v1_usage_proto_msgTypes[18]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*GitHostsSignedIn) Descriptor() ([]byte, []int) {
	return file_bento_reports_v1_usage_proto_rawDescGZIP(), []int{18}
}

func (x *GitHostsSignedIn) GetGithub() uint32 {
	if x != nil {
		return x.Github
	}
	return 0
}

func (x *GitHostsSignedIn) GetGitlab() uint32 {
	if x != nil {
		return x.Gitlab
	}
	return 0
}

type GitHostsSignInFailed struct {
	state                   protoimpl.MessageState `protogen:"open.v1"`
	DeniedInBrowser         uint32                 `protobuf:"varint,1,opt,name=denied_in_browser,json=deniedInBrowser,proto3" json:"denied_in_browser,omitempty"`
	CodeExpired             uint32                 `protobuf:"varint,2,opt,name=code_expired,json=codeExpired,proto3" json:"code_expired,omitempty"`
	GlabFailed              uint32                 `protobuf:"varint,3,opt,name=glab_failed,json=glabFailed,proto3" json:"glab_failed,omitempty"`
	TokenRefused            uint32                 `protobuf:"varint,4,opt,name=token_refused,json=tokenRefused,proto3" json:"token_refused,omitempty"`
	TimedOut                uint32                 `protobuf:"varint,5,opt,name=timed_out,json=timedOut,proto3" json:"timed_out,omitempty"`
	Other                   uint32                 `protobuf:"varint,6,opt,name=other,proto3" json:"other,omitempty"`
	CodeExpiredPageUnopened uint32                 `protobuf:"varint,7,opt,name=code_expired_page_unopened,json=codeExpiredPageUnopened,proto3" json:"code_expired_page_unopened,omitempty"`
	CodeExpiredWindowClosed uint32                 `protobuf:"varint,8,opt,name=code_expired_window_closed,json=codeExpiredWindowClosed,proto3" json:"code_expired_window_closed,omitempty"`
	unknownFields           protoimpl.UnknownFields
	sizeCache               protoimpl.SizeCache
}

func (x *GitHostsSignInFailed) Reset() {
	*x = GitHostsSignInFailed{}
	mi := &file_bento_reports_v1_usage_proto_msgTypes[19]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *GitHostsSignInFailed) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*GitHostsSignInFailed) ProtoMessage() {}

func (x *GitHostsSignInFailed) ProtoReflect() protoreflect.Message {
	mi := &file_bento_reports_v1_usage_proto_msgTypes[19]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*GitHostsSignInFailed) Descriptor() ([]byte, []int) {
	return file_bento_reports_v1_usage_proto_rawDescGZIP(), []int{19}
}

func (x *GitHostsSignInFailed) GetDeniedInBrowser() uint32 {
	if x != nil {
		return x.DeniedInBrowser
	}
	return 0
}

func (x *GitHostsSignInFailed) GetCodeExpired() uint32 {
	if x != nil {
		return x.CodeExpired
	}
	return 0
}

func (x *GitHostsSignInFailed) GetGlabFailed() uint32 {
	if x != nil {
		return x.GlabFailed
	}
	return 0
}

func (x *GitHostsSignInFailed) GetTokenRefused() uint32 {
	if x != nil {
		return x.TokenRefused
	}
	return 0
}

func (x *GitHostsSignInFailed) GetTimedOut() uint32 {
	if x != nil {
		return x.TimedOut
	}
	return 0
}

func (x *GitHostsSignInFailed) GetOther() uint32 {
	if x != nil {
		return x.Other
	}
	return 0
}

func (x *GitHostsSignInFailed) GetCodeExpiredPageUnopened() uint32 {
	if x != nil {
		return x.CodeExpiredPageUnopened
	}
	return 0
}

func (x *GitHostsSignInFailed) GetCodeExpiredWindowClosed() uint32 {
	if x != nil {
		return x.CodeExpiredWindowClosed
	}
	return 0
}

type NewSpaceUsage struct {
	state                 protoimpl.MessageState         `protogen:"open.v1"`
	OpenedFrom            *NewSpaceOpened                `protobuf:"bytes,1,opt,name=opened_from,json=openedFrom,proto3" json:"opened_from,omitempty"`
	Added                 *NewSpaceAdded                 `protobuf:"bytes,2,opt,name=added,proto3" json:"added,omitempty"`
	AddFailed             *NewSpaceAddFailed             `protobuf:"bytes,3,opt,name=add_failed,json=addFailed,proto3" json:"add_failed,omitempty"`
	CancelledWhileShowing *NewSpaceCancelledWhileShowing `protobuf:"bytes,4,opt,name=cancelled_while_showing,json=cancelledWhileShowing,proto3" json:"cancelled_while_showing,omitempty"`
	Clone                 *NewSpaceClone                 `protobuf:"bytes,5,opt,name=clone,proto3" json:"clone,omitempty"`
	InsideRepository      *NewSpaceInsideRepository      `protobuf:"bytes,6,opt,name=inside_repository,json=insideRepository,proto3" json:"inside_repository,omitempty"`
	HandedToConcierge     uint32                         `protobuf:"varint,7,opt,name=handed_to_concierge,json=handedToConcierge,proto3" json:"handed_to_concierge,omitempty"`
	SettingsOpenedOver    uint32                         `protobuf:"varint,8,opt,name=settings_opened_over,json=settingsOpenedOver,proto3" json:"settings_opened_over,omitempty"`
	Choose                *NewSpaceChoose                `protobuf:"bytes,9,opt,name=choose,proto3" json:"choose,omitempty"`
	AgentInstall          *AgentInstalls                 `protobuf:"bytes,10,opt,name=agent_install,json=agentInstall,proto3" json:"agent_install,omitempty"`
	UseDockerForAgent     uint32                         `protobuf:"varint,11,opt,name=use_docker_for_agent,json=useDockerForAgent,proto3" json:"use_docker_for_agent,omitempty"`
	ProjectScreen         *NewSpaceProjectScreen         `protobuf:"bytes,12,opt,name=project_screen,json=projectScreen,proto3" json:"project_screen,omitempty"`
	ProjectFrom           *NewSpaceProjectFrom           `protobuf:"bytes,13,opt,name=project_from,json=projectFrom,proto3" json:"project_from,omitempty"`
	FirstTask             *NewSpaceFirstTask             `protobuf:"bytes,14,opt,name=first_task,json=firstTask,proto3" json:"first_task,omitempty"`
	unknownFields         protoimpl.UnknownFields
	sizeCache             protoimpl.SizeCache
}

func (x *NewSpaceUsage) Reset() {
	*x = NewSpaceUsage{}
	mi := &file_bento_reports_v1_usage_proto_msgTypes[20]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *NewSpaceUsage) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*NewSpaceUsage) ProtoMessage() {}

func (x *NewSpaceUsage) ProtoReflect() protoreflect.Message {
	mi := &file_bento_reports_v1_usage_proto_msgTypes[20]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*NewSpaceUsage) Descriptor() ([]byte, []int) {
	return file_bento_reports_v1_usage_proto_rawDescGZIP(), []int{20}
}

func (x *NewSpaceUsage) GetOpenedFrom() *NewSpaceOpened {
	if x != nil {
		return x.OpenedFrom
	}
	return nil
}

func (x *NewSpaceUsage) GetAdded() *NewSpaceAdded {
	if x != nil {
		return x.Added
	}
	return nil
}

func (x *NewSpaceUsage) GetAddFailed() *NewSpaceAddFailed {
	if x != nil {
		return x.AddFailed
	}
	return nil
}

func (x *NewSpaceUsage) GetCancelledWhileShowing() *NewSpaceCancelledWhileShowing {
	if x != nil {
		return x.CancelledWhileShowing
	}
	return nil
}

func (x *NewSpaceUsage) GetClone() *NewSpaceClone {
	if x != nil {
		return x.Clone
	}
	return nil
}

func (x *NewSpaceUsage) GetInsideRepository() *NewSpaceInsideRepository {
	if x != nil {
		return x.InsideRepository
	}
	return nil
}

func (x *NewSpaceUsage) GetHandedToConcierge() uint32 {
	if x != nil {
		return x.HandedToConcierge
	}
	return 0
}

func (x *NewSpaceUsage) GetSettingsOpenedOver() uint32 {
	if x != nil {
		return x.SettingsOpenedOver
	}
	return 0
}

func (x *NewSpaceUsage) GetChoose() *NewSpaceChoose {
	if x != nil {
		return x.Choose
	}
	return nil
}

func (x *NewSpaceUsage) GetAgentInstall() *AgentInstalls {
	if x != nil {
		return x.AgentInstall
	}
	return nil
}

func (x *NewSpaceUsage) GetUseDockerForAgent() uint32 {
	if x != nil {
		return x.UseDockerForAgent
	}
	return 0
}

func (x *NewSpaceUsage) GetProjectScreen() *NewSpaceProjectScreen {
	if x != nil {
		return x.ProjectScreen
	}
	return nil
}

func (x *NewSpaceUsage) GetProjectFrom() *NewSpaceProjectFrom {
	if x != nil {
		return x.ProjectFrom
	}
	return nil
}

func (x *NewSpaceUsage) GetFirstTask() *NewSpaceFirstTask {
	if x != nil {
		return x.FirstTask
	}
	return nil
}

type NewSpaceFirstTask struct {
	state             protoimpl.MessageState `protogen:"open.v1"`
	ClosedWithoutTask uint32                 `protobuf:"varint,2,opt,name=closed_without_task,json=closedWithoutTask,proto3" json:"closed_without_task,omitempty"`
	FromTyped         uint32                 `protobuf:"varint,3,opt,name=from_typed,json=fromTyped,proto3" json:"from_typed,omitempty"`
	FromStarter       uint32                 `protobuf:"varint,4,opt,name=from_starter,json=fromStarter,proto3" json:"from_starter,omitempty"`
	FromEmpty         uint32                 `protobuf:"varint,5,opt,name=from_empty,json=fromEmpty,proto3" json:"from_empty,omitempty"`
	FromLink          uint32                 `protobuf:"varint,6,opt,name=from_link,json=fromLink,proto3" json:"from_link,omitempty"`
	unknownFields     protoimpl.UnknownFields
	sizeCache         protoimpl.SizeCache
}

func (x *NewSpaceFirstTask) Reset() {
	*x = NewSpaceFirstTask{}
	mi := &file_bento_reports_v1_usage_proto_msgTypes[21]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *NewSpaceFirstTask) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*NewSpaceFirstTask) ProtoMessage() {}

func (x *NewSpaceFirstTask) ProtoReflect() protoreflect.Message {
	mi := &file_bento_reports_v1_usage_proto_msgTypes[21]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*NewSpaceFirstTask) Descriptor() ([]byte, []int) {
	return file_bento_reports_v1_usage_proto_rawDescGZIP(), []int{21}
}

func (x *NewSpaceFirstTask) GetClosedWithoutTask() uint32 {
	if x != nil {
		return x.ClosedWithoutTask
	}
	return 0
}

func (x *NewSpaceFirstTask) GetFromTyped() uint32 {
	if x != nil {
		return x.FromTyped
	}
	return 0
}

func (x *NewSpaceFirstTask) GetFromStarter() uint32 {
	if x != nil {
		return x.FromStarter
	}
	return 0
}

func (x *NewSpaceFirstTask) GetFromEmpty() uint32 {
	if x != nil {
		return x.FromEmpty
	}
	return 0
}

func (x *NewSpaceFirstTask) GetFromLink() uint32 {
	if x != nil {
		return x.FromLink
	}
	return 0
}

type NewSpaceProjectScreen struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	NoAgent       uint32                 `protobuf:"varint,1,opt,name=no_agent,json=noAgent,proto3" json:"no_agent,omitempty"`
	OneAgent      uint32                 `protobuf:"varint,2,opt,name=one_agent,json=oneAgent,proto3" json:"one_agent,omitempty"`
	SeveralAgents uint32                 `protobuf:"varint,3,opt,name=several_agents,json=severalAgents,proto3" json:"several_agents,omitempty"`
	NotSignedIn   uint32                 `protobuf:"varint,4,opt,name=not_signed_in,json=notSignedIn,proto3" json:"not_signed_in,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *NewSpaceProjectScreen) Reset() {
	*x = NewSpaceProjectScreen{}
	mi := &file_bento_reports_v1_usage_proto_msgTypes[22]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *NewSpaceProjectScreen) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*NewSpaceProjectScreen) ProtoMessage() {}

func (x *NewSpaceProjectScreen) ProtoReflect() protoreflect.Message {
	mi := &file_bento_reports_v1_usage_proto_msgTypes[22]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*NewSpaceProjectScreen) Descriptor() ([]byte, []int) {
	return file_bento_reports_v1_usage_proto_rawDescGZIP(), []int{22}
}

func (x *NewSpaceProjectScreen) GetNoAgent() uint32 {
	if x != nil {
		return x.NoAgent
	}
	return 0
}

func (x *NewSpaceProjectScreen) GetOneAgent() uint32 {
	if x != nil {
		return x.OneAgent
	}
	return 0
}

func (x *NewSpaceProjectScreen) GetSeveralAgents() uint32 {
	if x != nil {
		return x.SeveralAgents
	}
	return 0
}

func (x *NewSpaceProjectScreen) GetNotSignedIn() uint32 {
	if x != nil {
		return x.NotSignedIn
	}
	return 0
}

type NewSpaceProjectFrom struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	Found         uint32                 `protobuf:"varint,1,opt,name=found,proto3" json:"found,omitempty"`
	Chosen        uint32                 `protobuf:"varint,2,opt,name=chosen,proto3" json:"chosen,omitempty"`
	Pasted        uint32                 `protobuf:"varint,3,opt,name=pasted,proto3" json:"pasted,omitempty"`
	Dropped       uint32                 `protobuf:"varint,4,opt,name=dropped,proto3" json:"dropped,omitempty"`
	Command       uint32                 `protobuf:"varint,5,opt,name=command,proto3" json:"command,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *NewSpaceProjectFrom) Reset() {
	*x = NewSpaceProjectFrom{}
	mi := &file_bento_reports_v1_usage_proto_msgTypes[23]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *NewSpaceProjectFrom) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*NewSpaceProjectFrom) ProtoMessage() {}

func (x *NewSpaceProjectFrom) ProtoReflect() protoreflect.Message {
	mi := &file_bento_reports_v1_usage_proto_msgTypes[23]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*NewSpaceProjectFrom) Descriptor() ([]byte, []int) {
	return file_bento_reports_v1_usage_proto_rawDescGZIP(), []int{23}
}

func (x *NewSpaceProjectFrom) GetFound() uint32 {
	if x != nil {
		return x.Found
	}
	return 0
}

func (x *NewSpaceProjectFrom) GetChosen() uint32 {
	if x != nil {
		return x.Chosen
	}
	return 0
}

func (x *NewSpaceProjectFrom) GetPasted() uint32 {
	if x != nil {
		return x.Pasted
	}
	return 0
}

func (x *NewSpaceProjectFrom) GetDropped() uint32 {
	if x != nil {
		return x.Dropped
	}
	return 0
}

func (x *NewSpaceProjectFrom) GetCommand() uint32 {
	if x != nil {
		return x.Command
	}
	return 0
}

type AgentInstalls struct {
	state                protoimpl.MessageState `protogen:"open.v1"`
	FromNewSpace         uint32                 `protobuf:"varint,1,opt,name=from_new_space,json=fromNewSpace,proto3" json:"from_new_space,omitempty"`
	FromStartScreen      uint32                 `protobuf:"varint,2,opt,name=from_start_screen,json=fromStartScreen,proto3" json:"from_start_screen,omitempty"`
	Installed            uint32                 `protobuf:"varint,3,opt,name=installed,proto3" json:"installed,omitempty"`
	NotFoundAfter        uint32                 `protobuf:"varint,4,opt,name=not_found_after,json=notFoundAfter,proto3" json:"not_found_after,omitempty"`
	FailedProgramMissing uint32                 `protobuf:"varint,5,opt,name=failed_program_missing,json=failedProgramMissing,proto3" json:"failed_program_missing,omitempty"`
	FailedNpmDenied      uint32                 `protobuf:"varint,6,opt,name=failed_npm_denied,json=failedNpmDenied,proto3" json:"failed_npm_denied,omitempty"`
	FailedTimedOut       uint32                 `protobuf:"varint,7,opt,name=failed_timed_out,json=failedTimedOut,proto3" json:"failed_timed_out,omitempty"`
	FailedOther          uint32                 `protobuf:"varint,8,opt,name=failed_other,json=failedOther,proto3" json:"failed_other,omitempty"`
	unknownFields        protoimpl.UnknownFields
	sizeCache            protoimpl.SizeCache
}

func (x *AgentInstalls) Reset() {
	*x = AgentInstalls{}
	mi := &file_bento_reports_v1_usage_proto_msgTypes[24]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *AgentInstalls) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*AgentInstalls) ProtoMessage() {}

func (x *AgentInstalls) ProtoReflect() protoreflect.Message {
	mi := &file_bento_reports_v1_usage_proto_msgTypes[24]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*AgentInstalls) Descriptor() ([]byte, []int) {
	return file_bento_reports_v1_usage_proto_rawDescGZIP(), []int{24}
}

func (x *AgentInstalls) GetFromNewSpace() uint32 {
	if x != nil {
		return x.FromNewSpace
	}
	return 0
}

func (x *AgentInstalls) GetFromStartScreen() uint32 {
	if x != nil {
		return x.FromStartScreen
	}
	return 0
}

func (x *AgentInstalls) GetInstalled() uint32 {
	if x != nil {
		return x.Installed
	}
	return 0
}

func (x *AgentInstalls) GetNotFoundAfter() uint32 {
	if x != nil {
		return x.NotFoundAfter
	}
	return 0
}

func (x *AgentInstalls) GetFailedProgramMissing() uint32 {
	if x != nil {
		return x.FailedProgramMissing
	}
	return 0
}

func (x *AgentInstalls) GetFailedNpmDenied() uint32 {
	if x != nil {
		return x.FailedNpmDenied
	}
	return 0
}

func (x *AgentInstalls) GetFailedTimedOut() uint32 {
	if x != nil {
		return x.FailedTimedOut
	}
	return 0
}

func (x *AgentInstalls) GetFailedOther() uint32 {
	if x != nil {
		return x.FailedOther
	}
	return 0
}

type NewSpaceChoose struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	Opened        uint32                 `protobuf:"varint,1,opt,name=opened,proto3" json:"opened,omitempty"`
	Picked        uint32                 `protobuf:"varint,2,opt,name=picked,proto3" json:"picked,omitempty"`
	Cancelled     uint32                 `protobuf:"varint,3,opt,name=cancelled,proto3" json:"cancelled,omitempty"`
	Failed        uint32                 `protobuf:"varint,4,opt,name=failed,proto3" json:"failed,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *NewSpaceChoose) Reset() {
	*x = NewSpaceChoose{}
	mi := &file_bento_reports_v1_usage_proto_msgTypes[25]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *NewSpaceChoose) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*NewSpaceChoose) ProtoMessage() {}

func (x *NewSpaceChoose) ProtoReflect() protoreflect.Message {
	mi := &file_bento_reports_v1_usage_proto_msgTypes[25]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*NewSpaceChoose) Descriptor() ([]byte, []int) {
	return file_bento_reports_v1_usage_proto_rawDescGZIP(), []int{25}
}

func (x *NewSpaceChoose) GetOpened() uint32 {
	if x != nil {
		return x.Opened
	}
	return 0
}

func (x *NewSpaceChoose) GetPicked() uint32 {
	if x != nil {
		return x.Picked
	}
	return 0
}

func (x *NewSpaceChoose) GetCancelled() uint32 {
	if x != nil {
		return x.Cancelled
	}
	return 0
}

func (x *NewSpaceChoose) GetFailed() uint32 {
	if x != nil {
		return x.Failed
	}
	return 0
}

type NewSpaceInsideRepository struct {
	state              protoimpl.MessageState `protogen:"open.v1"`
	SheetsShown        uint32                 `protobuf:"varint,1,opt,name=sheets_shown,json=sheetsShown,proto3" json:"sheets_shown,omitempty"`
	UsedRoot           uint32                 `protobuf:"varint,2,opt,name=used_root,json=usedRoot,proto3" json:"used_root,omitempty"`
	AddedAsFolderSpace uint32                 `protobuf:"varint,4,opt,name=added_as_folder_space,json=addedAsFolderSpace,proto3" json:"added_as_folder_space,omitempty"`
	unknownFields      protoimpl.UnknownFields
	sizeCache          protoimpl.SizeCache
}

func (x *NewSpaceInsideRepository) Reset() {
	*x = NewSpaceInsideRepository{}
	mi := &file_bento_reports_v1_usage_proto_msgTypes[26]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *NewSpaceInsideRepository) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*NewSpaceInsideRepository) ProtoMessage() {}

func (x *NewSpaceInsideRepository) ProtoReflect() protoreflect.Message {
	mi := &file_bento_reports_v1_usage_proto_msgTypes[26]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*NewSpaceInsideRepository) Descriptor() ([]byte, []int) {
	return file_bento_reports_v1_usage_proto_rawDescGZIP(), []int{26}
}

func (x *NewSpaceInsideRepository) GetSheetsShown() uint32 {
	if x != nil {
		return x.SheetsShown
	}
	return 0
}

func (x *NewSpaceInsideRepository) GetUsedRoot() uint32 {
	if x != nil {
		return x.UsedRoot
	}
	return 0
}

func (x *NewSpaceInsideRepository) GetAddedAsFolderSpace() uint32 {
	if x != nil {
		return x.AddedAsFolderSpace
	}
	return 0
}

type NewSpaceOpened struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	AppMenu       uint32                 `protobuf:"varint,1,opt,name=app_menu,json=appMenu,proto3" json:"app_menu,omitempty"`
	SpacesWindow  uint32                 `protobuf:"varint,2,opt,name=spaces_window,json=spacesWindow,proto3" json:"spaces_window,omitempty"`
	StartScreen   uint32                 `protobuf:"varint,3,opt,name=start_screen,json=startScreen,proto3" json:"start_screen,omitempty"`
	ToolWindow    uint32                 `protobuf:"varint,4,opt,name=tool_window,json=toolWindow,proto3" json:"tool_window,omitempty"`
	Overview      uint32                 `protobuf:"varint,5,opt,name=overview,proto3" json:"overview,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *NewSpaceOpened) Reset() {
	*x = NewSpaceOpened{}
	mi := &file_bento_reports_v1_usage_proto_msgTypes[27]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *NewSpaceOpened) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*NewSpaceOpened) ProtoMessage() {}

func (x *NewSpaceOpened) ProtoReflect() protoreflect.Message {
	mi := &file_bento_reports_v1_usage_proto_msgTypes[27]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*NewSpaceOpened) Descriptor() ([]byte, []int) {
	return file_bento_reports_v1_usage_proto_rawDescGZIP(), []int{27}
}

func (x *NewSpaceOpened) GetAppMenu() uint32 {
	if x != nil {
		return x.AppMenu
	}
	return 0
}

func (x *NewSpaceOpened) GetSpacesWindow() uint32 {
	if x != nil {
		return x.SpacesWindow
	}
	return 0
}

func (x *NewSpaceOpened) GetStartScreen() uint32 {
	if x != nil {
		return x.StartScreen
	}
	return 0
}

func (x *NewSpaceOpened) GetToolWindow() uint32 {
	if x != nil {
		return x.ToolWindow
	}
	return 0
}

func (x *NewSpaceOpened) GetOverview() uint32 {
	if x != nil {
		return x.Overview
	}
	return 0
}

type NewSpaceAdded struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	Source        *NewSpaceAddedSource   `protobuf:"bytes,1,opt,name=source,proto3" json:"source,omitempty"`
	Sandbox       *NewSpaceAddedSandbox  `protobuf:"bytes,2,opt,name=sandbox,proto3" json:"sandbox,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *NewSpaceAdded) Reset() {
	*x = NewSpaceAdded{}
	mi := &file_bento_reports_v1_usage_proto_msgTypes[28]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *NewSpaceAdded) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*NewSpaceAdded) ProtoMessage() {}

func (x *NewSpaceAdded) ProtoReflect() protoreflect.Message {
	mi := &file_bento_reports_v1_usage_proto_msgTypes[28]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*NewSpaceAdded) Descriptor() ([]byte, []int) {
	return file_bento_reports_v1_usage_proto_rawDescGZIP(), []int{28}
}

func (x *NewSpaceAdded) GetSource() *NewSpaceAddedSource {
	if x != nil {
		return x.Source
	}
	return nil
}

func (x *NewSpaceAdded) GetSandbox() *NewSpaceAddedSandbox {
	if x != nil {
		return x.Sandbox
	}
	return nil
}

type NewSpaceAddedSource struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	Folder        uint32                 `protobuf:"varint,1,opt,name=folder,proto3" json:"folder,omitempty"`
	Link          uint32                 `protobuf:"varint,2,opt,name=link,proto3" json:"link,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *NewSpaceAddedSource) Reset() {
	*x = NewSpaceAddedSource{}
	mi := &file_bento_reports_v1_usage_proto_msgTypes[29]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *NewSpaceAddedSource) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*NewSpaceAddedSource) ProtoMessage() {}

func (x *NewSpaceAddedSource) ProtoReflect() protoreflect.Message {
	mi := &file_bento_reports_v1_usage_proto_msgTypes[29]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*NewSpaceAddedSource) Descriptor() ([]byte, []int) {
	return file_bento_reports_v1_usage_proto_rawDescGZIP(), []int{29}
}

func (x *NewSpaceAddedSource) GetFolder() uint32 {
	if x != nil {
		return x.Folder
	}
	return 0
}

func (x *NewSpaceAddedSource) GetLink() uint32 {
	if x != nil {
		return x.Link
	}
	return 0
}

type NewSpaceAddedSandbox struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	None          uint32                 `protobuf:"varint,1,opt,name=none,proto3" json:"none,omitempty"`
	MacSandbox    uint32                 `protobuf:"varint,2,opt,name=mac_sandbox,json=macSandbox,proto3" json:"mac_sandbox,omitempty"`
	Docker        uint32                 `protobuf:"varint,3,opt,name=docker,proto3" json:"docker,omitempty"`
	Vm            uint32                 `protobuf:"varint,4,opt,name=vm,proto3" json:"vm,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *NewSpaceAddedSandbox) Reset() {
	*x = NewSpaceAddedSandbox{}
	mi := &file_bento_reports_v1_usage_proto_msgTypes[30]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *NewSpaceAddedSandbox) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*NewSpaceAddedSandbox) ProtoMessage() {}

func (x *NewSpaceAddedSandbox) ProtoReflect() protoreflect.Message {
	mi := &file_bento_reports_v1_usage_proto_msgTypes[30]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*NewSpaceAddedSandbox) Descriptor() ([]byte, []int) {
	return file_bento_reports_v1_usage_proto_rawDescGZIP(), []int{30}
}

func (x *NewSpaceAddedSandbox) GetNone() uint32 {
	if x != nil {
		return x.None
	}
	return 0
}

func (x *NewSpaceAddedSandbox) GetMacSandbox() uint32 {
	if x != nil {
		return x.MacSandbox
	}
	return 0
}

func (x *NewSpaceAddedSandbox) GetDocker() uint32 {
	if x != nil {
		return x.Docker
	}
	return 0
}

func (x *NewSpaceAddedSandbox) GetVm() uint32 {
	if x != nil {
		return x.Vm
	}
	return 0
}

type NewSpaceAddFailed struct {
	state               protoimpl.MessageState `protogen:"open.v1"`
	FolderMissing       uint32                 `protobuf:"varint,1,opt,name=folder_missing,json=folderMissing,proto3" json:"folder_missing,omitempty"`
	IsAFile             uint32                 `protobuf:"varint,2,opt,name=is_a_file,json=isAFile,proto3" json:"is_a_file,omitempty"`
	SandboxNetworkUnset uint32                 `protobuf:"varint,3,opt,name=sandbox_network_unset,json=sandboxNetworkUnset,proto3" json:"sandbox_network_unset,omitempty"`
	Other               uint32                 `protobuf:"varint,4,opt,name=other,proto3" json:"other,omitempty"`
	unknownFields       protoimpl.UnknownFields
	sizeCache           protoimpl.SizeCache
}

func (x *NewSpaceAddFailed) Reset() {
	*x = NewSpaceAddFailed{}
	mi := &file_bento_reports_v1_usage_proto_msgTypes[31]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *NewSpaceAddFailed) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*NewSpaceAddFailed) ProtoMessage() {}

func (x *NewSpaceAddFailed) ProtoReflect() protoreflect.Message {
	mi := &file_bento_reports_v1_usage_proto_msgTypes[31]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*NewSpaceAddFailed) Descriptor() ([]byte, []int) {
	return file_bento_reports_v1_usage_proto_rawDescGZIP(), []int{31}
}

func (x *NewSpaceAddFailed) GetFolderMissing() uint32 {
	if x != nil {
		return x.FolderMissing
	}
	return 0
}

func (x *NewSpaceAddFailed) GetIsAFile() uint32 {
	if x != nil {
		return x.IsAFile
	}
	return 0
}

func (x *NewSpaceAddFailed) GetSandboxNetworkUnset() uint32 {
	if x != nil {
		return x.SandboxNetworkUnset
	}
	return 0
}

func (x *NewSpaceAddFailed) GetOther() uint32 {
	if x != nil {
		return x.Other
	}
	return 0
}

type NewSpaceCancelledWhileShowing struct {
	state          protoimpl.MessageState `protogen:"open.v1"`
	NoProblem      uint32                 `protobuf:"varint,1,opt,name=no_problem,json=noProblem,proto3" json:"no_problem,omitempty"`
	AccountProblem uint32                 `protobuf:"varint,2,opt,name=account_problem,json=accountProblem,proto3" json:"account_problem,omitempty"`
	SandboxProblem uint32                 `protobuf:"varint,3,opt,name=sandbox_problem,json=sandboxProblem,proto3" json:"sandbox_problem,omitempty"`
	FolderProblem  uint32                 `protobuf:"varint,4,opt,name=folder_problem,json=folderProblem,proto3" json:"folder_problem,omitempty"`
	CloneProblem   uint32                 `protobuf:"varint,5,opt,name=clone_problem,json=cloneProblem,proto3" json:"clone_problem,omitempty"`
	Untouched      uint32                 `protobuf:"varint,6,opt,name=untouched,proto3" json:"untouched,omitempty"`
	unknownFields  protoimpl.UnknownFields
	sizeCache      protoimpl.SizeCache
}

func (x *NewSpaceCancelledWhileShowing) Reset() {
	*x = NewSpaceCancelledWhileShowing{}
	mi := &file_bento_reports_v1_usage_proto_msgTypes[32]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *NewSpaceCancelledWhileShowing) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*NewSpaceCancelledWhileShowing) ProtoMessage() {}

func (x *NewSpaceCancelledWhileShowing) ProtoReflect() protoreflect.Message {
	mi := &file_bento_reports_v1_usage_proto_msgTypes[32]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*NewSpaceCancelledWhileShowing) Descriptor() ([]byte, []int) {
	return file_bento_reports_v1_usage_proto_rawDescGZIP(), []int{32}
}

func (x *NewSpaceCancelledWhileShowing) GetNoProblem() uint32 {
	if x != nil {
		return x.NoProblem
	}
	return 0
}

func (x *NewSpaceCancelledWhileShowing) GetAccountProblem() uint32 {
	if x != nil {
		return x.AccountProblem
	}
	return 0
}

func (x *NewSpaceCancelledWhileShowing) GetSandboxProblem() uint32 {
	if x != nil {
		return x.SandboxProblem
	}
	return 0
}

func (x *NewSpaceCancelledWhileShowing) GetFolderProblem() uint32 {
	if x != nil {
		return x.FolderProblem
	}
	return 0
}

func (x *NewSpaceCancelledWhileShowing) GetCloneProblem() uint32 {
	if x != nil {
		return x.CloneProblem
	}
	return 0
}

func (x *NewSpaceCancelledWhileShowing) GetUntouched() uint32 {
	if x != nil {
		return x.Untouched
	}
	return 0
}

type NewSpaceClone struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	Ok            uint32                 `protobuf:"varint,1,opt,name=ok,proto3" json:"ok,omitempty"`
	Failed        *NewSpaceCloneFailed   `protobuf:"bytes,2,opt,name=failed,proto3" json:"failed,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *NewSpaceClone) Reset() {
	*x = NewSpaceClone{}
	mi := &file_bento_reports_v1_usage_proto_msgTypes[33]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *NewSpaceClone) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*NewSpaceClone) ProtoMessage() {}

func (x *NewSpaceClone) ProtoReflect() protoreflect.Message {
	mi := &file_bento_reports_v1_usage_proto_msgTypes[33]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*NewSpaceClone) Descriptor() ([]byte, []int) {
	return file_bento_reports_v1_usage_proto_rawDescGZIP(), []int{33}
}

func (x *NewSpaceClone) GetOk() uint32 {
	if x != nil {
		return x.Ok
	}
	return 0
}

func (x *NewSpaceClone) GetFailed() *NewSpaceCloneFailed {
	if x != nil {
		return x.Failed
	}
	return nil
}

type NewSpaceCloneFailed struct {
	state              protoimpl.MessageState `protogen:"open.v1"`
	HostNotFound       uint32                 `protobuf:"varint,1,opt,name=host_not_found,json=hostNotFound,proto3" json:"host_not_found,omitempty"`
	RepositoryNotFound uint32                 `protobuf:"varint,2,opt,name=repository_not_found,json=repositoryNotFound,proto3" json:"repository_not_found,omitempty"`
	SignInRefused      uint32                 `protobuf:"varint,3,opt,name=sign_in_refused,json=signInRefused,proto3" json:"sign_in_refused,omitempty"`
	DiskFull           uint32                 `protobuf:"varint,4,opt,name=disk_full,json=diskFull,proto3" json:"disk_full,omitempty"`
	FolderExists       uint32                 `protobuf:"varint,5,opt,name=folder_exists,json=folderExists,proto3" json:"folder_exists,omitempty"`
	Other              uint32                 `protobuf:"varint,6,opt,name=other,proto3" json:"other,omitempty"`
	unknownFields      protoimpl.UnknownFields
	sizeCache          protoimpl.SizeCache
}

func (x *NewSpaceCloneFailed) Reset() {
	*x = NewSpaceCloneFailed{}
	mi := &file_bento_reports_v1_usage_proto_msgTypes[34]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *NewSpaceCloneFailed) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*NewSpaceCloneFailed) ProtoMessage() {}

func (x *NewSpaceCloneFailed) ProtoReflect() protoreflect.Message {
	mi := &file_bento_reports_v1_usage_proto_msgTypes[34]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*NewSpaceCloneFailed) Descriptor() ([]byte, []int) {
	return file_bento_reports_v1_usage_proto_rawDescGZIP(), []int{34}
}

func (x *NewSpaceCloneFailed) GetHostNotFound() uint32 {
	if x != nil {
		return x.HostNotFound
	}
	return 0
}

func (x *NewSpaceCloneFailed) GetRepositoryNotFound() uint32 {
	if x != nil {
		return x.RepositoryNotFound
	}
	return 0
}

func (x *NewSpaceCloneFailed) GetSignInRefused() uint32 {
	if x != nil {
		return x.SignInRefused
	}
	return 0
}

func (x *NewSpaceCloneFailed) GetDiskFull() uint32 {
	if x != nil {
		return x.DiskFull
	}
	return 0
}

func (x *NewSpaceCloneFailed) GetFolderExists() uint32 {
	if x != nil {
		return x.FolderExists
	}
	return 0
}

func (x *NewSpaceCloneFailed) GetOther() uint32 {
	if x != nil {
		return x.Other
	}
	return 0
}

type SpacesUsage struct {
	state               protoimpl.MessageState `protogen:"open.v1"`
	GitRemote           *SpacesGitRemote       `protobuf:"bytes,1,opt,name=git_remote,json=gitRemote,proto3" json:"git_remote,omitempty"`
	Selected            uint32                 `protobuf:"varint,2,opt,name=selected,proto3" json:"selected,omitempty"`
	Renamed             uint32                 `protobuf:"varint,3,opt,name=renamed,proto3" json:"renamed,omitempty"`
	Closed              uint32                 `protobuf:"varint,4,opt,name=closed,proto3" json:"closed,omitempty"`
	SettingsOpened      uint32                 `protobuf:"varint,5,opt,name=settings_opened,json=settingsOpened,proto3" json:"settings_opened,omitempty"`
	SettingsFileChanged uint32                 `protobuf:"varint,6,opt,name=settings_file_changed,json=settingsFileChanged,proto3" json:"settings_file_changed,omitempty"`
	RowsDragged         *SpacesRowsDragged     `protobuf:"bytes,7,opt,name=rows_dragged,json=rowsDragged,proto3" json:"rows_dragged,omitempty"`
	unknownFields       protoimpl.UnknownFields
	sizeCache           protoimpl.SizeCache
}

func (x *SpacesUsage) Reset() {
	*x = SpacesUsage{}
	mi := &file_bento_reports_v1_usage_proto_msgTypes[35]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *SpacesUsage) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*SpacesUsage) ProtoMessage() {}

func (x *SpacesUsage) ProtoReflect() protoreflect.Message {
	mi := &file_bento_reports_v1_usage_proto_msgTypes[35]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*SpacesUsage) Descriptor() ([]byte, []int) {
	return file_bento_reports_v1_usage_proto_rawDescGZIP(), []int{35}
}

func (x *SpacesUsage) GetGitRemote() *SpacesGitRemote {
	if x != nil {
		return x.GitRemote
	}
	return nil
}

func (x *SpacesUsage) GetSelected() uint32 {
	if x != nil {
		return x.Selected
	}
	return 0
}

func (x *SpacesUsage) GetRenamed() uint32 {
	if x != nil {
		return x.Renamed
	}
	return 0
}

func (x *SpacesUsage) GetClosed() uint32 {
	if x != nil {
		return x.Closed
	}
	return 0
}

func (x *SpacesUsage) GetSettingsOpened() uint32 {
	if x != nil {
		return x.SettingsOpened
	}
	return 0
}

func (x *SpacesUsage) GetSettingsFileChanged() uint32 {
	if x != nil {
		return x.SettingsFileChanged
	}
	return 0
}

func (x *SpacesUsage) GetRowsDragged() *SpacesRowsDragged {
	if x != nil {
		return x.RowsDragged
	}
	return nil
}

type SpacesRowsDragged struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	Space         uint32                 `protobuf:"varint,1,opt,name=space,proto3" json:"space,omitempty"`
	Worktree      uint32                 `protobuf:"varint,2,opt,name=worktree,proto3" json:"worktree,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *SpacesRowsDragged) Reset() {
	*x = SpacesRowsDragged{}
	mi := &file_bento_reports_v1_usage_proto_msgTypes[36]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *SpacesRowsDragged) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*SpacesRowsDragged) ProtoMessage() {}

func (x *SpacesRowsDragged) ProtoReflect() protoreflect.Message {
	mi := &file_bento_reports_v1_usage_proto_msgTypes[36]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*SpacesRowsDragged) Descriptor() ([]byte, []int) {
	return file_bento_reports_v1_usage_proto_rawDescGZIP(), []int{36}
}

func (x *SpacesRowsDragged) GetSpace() uint32 {
	if x != nil {
		return x.Space
	}
	return 0
}

func (x *SpacesRowsDragged) GetWorktree() uint32 {
	if x != nil {
		return x.Worktree
	}
	return 0
}

type SpacesGitRemote struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	AddFailed     uint32                 `protobuf:"varint,1,opt,name=add_failed,json=addFailed,proto3" json:"add_failed,omitempty"`
	Added         uint32                 `protobuf:"varint,2,opt,name=added,proto3" json:"added,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *SpacesGitRemote) Reset() {
	*x = SpacesGitRemote{}
	mi := &file_bento_reports_v1_usage_proto_msgTypes[37]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *SpacesGitRemote) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*SpacesGitRemote) ProtoMessage() {}

func (x *SpacesGitRemote) ProtoReflect() protoreflect.Message {
	mi := &file_bento_reports_v1_usage_proto_msgTypes[37]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*SpacesGitRemote) Descriptor() ([]byte, []int) {
	return file_bento_reports_v1_usage_proto_rawDescGZIP(), []int{37}
}

func (x *SpacesGitRemote) GetAddFailed() uint32 {
	if x != nil {
		return x.AddFailed
	}
	return 0
}

func (x *SpacesGitRemote) GetAdded() uint32 {
	if x != nil {
		return x.Added
	}
	return 0
}

type AgentsUsage struct {
	state             protoimpl.MessageState `protogen:"open.v1"`
	Started           *AgentsStarted         `protobuf:"bytes,1,opt,name=started,proto3" json:"started,omitempty"`
	StartFailed       *AgentsStartFailed     `protobuf:"bytes,2,opt,name=start_failed,json=startFailed,proto3" json:"start_failed,omitempty"`
	Restart           *AgentsRestart         `protobuf:"bytes,3,opt,name=restart,proto3" json:"restart,omitempty"`
	PutToSleep        *AgentsPutToSleep      `protobuf:"bytes,4,opt,name=put_to_sleep,json=putToSleep,proto3" json:"put_to_sleep,omitempty"`
	WokeUp            uint32                 `protobuf:"varint,5,opt,name=woke_up,json=wokeUp,proto3" json:"woke_up,omitempty"`
	Closed            uint32                 `protobuf:"varint,6,opt,name=closed,proto3" json:"closed,omitempty"`
	Interrupted       uint32                 `protobuf:"varint,7,opt,name=interrupted,proto3" json:"interrupted,omitempty"`
	Renamed           uint32                 `protobuf:"varint,8,opt,name=renamed,proto3" json:"renamed,omitempty"`
	InfoOpened        uint32                 `protobuf:"varint,9,opt,name=info_opened,json=infoOpened,proto3" json:"info_opened,omitempty"`
	PromptsSent       uint32                 `protobuf:"varint,10,opt,name=prompts_sent,json=promptsSent,proto3" json:"prompts_sent,omitempty"`
	NextThatNeedsYou  uint32                 `protobuf:"varint,11,opt,name=next_that_needs_you,json=nextThatNeedsYou,proto3" json:"next_that_needs_you,omitempty"`
	TurnsFinished     uint32                 `protobuf:"varint,12,opt,name=turns_finished,json=turnsFinished,proto3" json:"turns_finished,omitempty"`
	NotifiedYou       uint32                 `protobuf:"varint,13,opt,name=notified_you,json=notifiedYou,proto3" json:"notified_you,omitempty"`
	Ready             uint32                 `protobuf:"varint,14,opt,name=ready,proto3" json:"ready,omitempty"`
	Silent            uint32                 `protobuf:"varint,15,opt,name=silent,proto3" json:"silent,omitempty"`
	ExitedBeforeReady uint32                 `protobuf:"varint,16,opt,name=exited_before_ready,json=exitedBeforeReady,proto3" json:"exited_before_ready,omitempty"`
	StartAsks         *AgentsStartAsks       `protobuf:"bytes,17,opt,name=start_asks,json=startAsks,proto3" json:"start_asks,omitempty"`
	RestartCause      *AgentsRestartCause    `protobuf:"bytes,18,opt,name=restart_cause,json=restartCause,proto3" json:"restart_cause,omitempty"`
	RestartFrom       *AgentsRestartFrom     `protobuf:"bytes,19,opt,name=restart_from,json=restartFrom,proto3" json:"restart_from,omitempty"`
	TurnsInterrupted  uint32                 `protobuf:"varint,20,opt,name=turns_interrupted,json=turnsInterrupted,proto3" json:"turns_interrupted,omitempty"`
	unknownFields     protoimpl.UnknownFields
	sizeCache         protoimpl.SizeCache
}

func (x *AgentsUsage) Reset() {
	*x = AgentsUsage{}
	mi := &file_bento_reports_v1_usage_proto_msgTypes[38]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *AgentsUsage) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*AgentsUsage) ProtoMessage() {}

func (x *AgentsUsage) ProtoReflect() protoreflect.Message {
	mi := &file_bento_reports_v1_usage_proto_msgTypes[38]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*AgentsUsage) Descriptor() ([]byte, []int) {
	return file_bento_reports_v1_usage_proto_rawDescGZIP(), []int{38}
}

func (x *AgentsUsage) GetStarted() *AgentsStarted {
	if x != nil {
		return x.Started
	}
	return nil
}

func (x *AgentsUsage) GetStartFailed() *AgentsStartFailed {
	if x != nil {
		return x.StartFailed
	}
	return nil
}

func (x *AgentsUsage) GetRestart() *AgentsRestart {
	if x != nil {
		return x.Restart
	}
	return nil
}

func (x *AgentsUsage) GetPutToSleep() *AgentsPutToSleep {
	if x != nil {
		return x.PutToSleep
	}
	return nil
}

func (x *AgentsUsage) GetWokeUp() uint32 {
	if x != nil {
		return x.WokeUp
	}
	return 0
}

func (x *AgentsUsage) GetClosed() uint32 {
	if x != nil {
		return x.Closed
	}
	return 0
}

func (x *AgentsUsage) GetInterrupted() uint32 {
	if x != nil {
		return x.Interrupted
	}
	return 0
}

func (x *AgentsUsage) GetRenamed() uint32 {
	if x != nil {
		return x.Renamed
	}
	return 0
}

func (x *AgentsUsage) GetInfoOpened() uint32 {
	if x != nil {
		return x.InfoOpened
	}
	return 0
}

func (x *AgentsUsage) GetPromptsSent() uint32 {
	if x != nil {
		return x.PromptsSent
	}
	return 0
}

func (x *AgentsUsage) GetNextThatNeedsYou() uint32 {
	if x != nil {
		return x.NextThatNeedsYou
	}
	return 0
}

func (x *AgentsUsage) GetTurnsFinished() uint32 {
	if x != nil {
		return x.TurnsFinished
	}
	return 0
}

func (x *AgentsUsage) GetNotifiedYou() uint32 {
	if x != nil {
		return x.NotifiedYou
	}
	return 0
}

func (x *AgentsUsage) GetReady() uint32 {
	if x != nil {
		return x.Ready
	}
	return 0
}

func (x *AgentsUsage) GetSilent() uint32 {
	if x != nil {
		return x.Silent
	}
	return 0
}

func (x *AgentsUsage) GetExitedBeforeReady() uint32 {
	if x != nil {
		return x.ExitedBeforeReady
	}
	return 0
}

func (x *AgentsUsage) GetStartAsks() *AgentsStartAsks {
	if x != nil {
		return x.StartAsks
	}
	return nil
}

func (x *AgentsUsage) GetRestartCause() *AgentsRestartCause {
	if x != nil {
		return x.RestartCause
	}
	return nil
}

func (x *AgentsUsage) GetRestartFrom() *AgentsRestartFrom {
	if x != nil {
		return x.RestartFrom
	}
	return nil
}

func (x *AgentsUsage) GetTurnsInterrupted() uint32 {
	if x != nil {
		return x.TurnsInterrupted
	}
	return 0
}

type AgentsStarted struct {
	state               protoimpl.MessageState `protogen:"open.v1"`
	Agent               *AgentsStartedAgent    `protobuf:"bytes,1,opt,name=agent,proto3" json:"agent,omitempty"`
	Sandbox             *AgentsStartedSandbox  `protobuf:"bytes,2,opt,name=sandbox,proto3" json:"sandbox,omitempty"`
	OnRemoteEnvironment uint32                 `protobuf:"varint,3,opt,name=on_remote_environment,json=onRemoteEnvironment,proto3" json:"on_remote_environment,omitempty"`
	How                 *AgentsStartedHow      `protobuf:"bytes,4,opt,name=how,proto3" json:"how,omitempty"`
	unknownFields       protoimpl.UnknownFields
	sizeCache           protoimpl.SizeCache
}

func (x *AgentsStarted) Reset() {
	*x = AgentsStarted{}
	mi := &file_bento_reports_v1_usage_proto_msgTypes[39]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *AgentsStarted) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*AgentsStarted) ProtoMessage() {}

func (x *AgentsStarted) ProtoReflect() protoreflect.Message {
	mi := &file_bento_reports_v1_usage_proto_msgTypes[39]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*AgentsStarted) Descriptor() ([]byte, []int) {
	return file_bento_reports_v1_usage_proto_rawDescGZIP(), []int{39}
}

func (x *AgentsStarted) GetAgent() *AgentsStartedAgent {
	if x != nil {
		return x.Agent
	}
	return nil
}

func (x *AgentsStarted) GetSandbox() *AgentsStartedSandbox {
	if x != nil {
		return x.Sandbox
	}
	return nil
}

func (x *AgentsStarted) GetOnRemoteEnvironment() uint32 {
	if x != nil {
		return x.OnRemoteEnvironment
	}
	return 0
}

func (x *AgentsStarted) GetHow() *AgentsStartedHow {
	if x != nil {
		return x.How
	}
	return nil
}

type AgentsStartedHow struct {
	state           protoimpl.MessageState `protogen:"open.v1"`
	NewConversation uint32                 `protobuf:"varint,1,opt,name=new_conversation,json=newConversation,proto3" json:"new_conversation,omitempty"`
	Resumed         uint32                 `protobuf:"varint,2,opt,name=resumed,proto3" json:"resumed,omitempty"`
	Attached        uint32                 `protobuf:"varint,3,opt,name=attached,proto3" json:"attached,omitempty"`
	unknownFields   protoimpl.UnknownFields
	sizeCache       protoimpl.SizeCache
}

func (x *AgentsStartedHow) Reset() {
	*x = AgentsStartedHow{}
	mi := &file_bento_reports_v1_usage_proto_msgTypes[40]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *AgentsStartedHow) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*AgentsStartedHow) ProtoMessage() {}

func (x *AgentsStartedHow) ProtoReflect() protoreflect.Message {
	mi := &file_bento_reports_v1_usage_proto_msgTypes[40]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*AgentsStartedHow) Descriptor() ([]byte, []int) {
	return file_bento_reports_v1_usage_proto_rawDescGZIP(), []int{40}
}

func (x *AgentsStartedHow) GetNewConversation() uint32 {
	if x != nil {
		return x.NewConversation
	}
	return 0
}

func (x *AgentsStartedHow) GetResumed() uint32 {
	if x != nil {
		return x.Resumed
	}
	return 0
}

func (x *AgentsStartedHow) GetAttached() uint32 {
	if x != nil {
		return x.Attached
	}
	return 0
}

type AgentsStartAsks struct {
	state           protoimpl.MessageState `protogen:"open.v1"`
	McpServers      uint32                 `protobuf:"varint,1,opt,name=mcp_servers,json=mcpServers,proto3" json:"mcp_servers,omitempty"`
	TrustFolder     uint32                 `protobuf:"varint,2,opt,name=trust_folder,json=trustFolder,proto3" json:"trust_folder,omitempty"`
	ClaudeMdImports uint32                 `protobuf:"varint,3,opt,name=claude_md_imports,json=claudeMdImports,proto3" json:"claude_md_imports,omitempty"`
	unknownFields   protoimpl.UnknownFields
	sizeCache       protoimpl.SizeCache
}

func (x *AgentsStartAsks) Reset() {
	*x = AgentsStartAsks{}
	mi := &file_bento_reports_v1_usage_proto_msgTypes[41]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *AgentsStartAsks) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*AgentsStartAsks) ProtoMessage() {}

func (x *AgentsStartAsks) ProtoReflect() protoreflect.Message {
	mi := &file_bento_reports_v1_usage_proto_msgTypes[41]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*AgentsStartAsks) Descriptor() ([]byte, []int) {
	return file_bento_reports_v1_usage_proto_rawDescGZIP(), []int{41}
}

func (x *AgentsStartAsks) GetMcpServers() uint32 {
	if x != nil {
		return x.McpServers
	}
	return 0
}

func (x *AgentsStartAsks) GetTrustFolder() uint32 {
	if x != nil {
		return x.TrustFolder
	}
	return 0
}

func (x *AgentsStartAsks) GetClaudeMdImports() uint32 {
	if x != nil {
		return x.ClaudeMdImports
	}
	return 0
}

type AgentsRestartCause struct {
	state              protoimpl.MessageState `protogen:"open.v1"`
	Asked              uint32                 `protobuf:"varint,1,opt,name=asked,proto3" json:"asked,omitempty"`
	AfterAnswer        uint32                 `protobuf:"varint,2,opt,name=after_answer,json=afterAnswer,proto3" json:"after_answer,omitempty"`
	AfterSetting       uint32                 `protobuf:"varint,3,opt,name=after_setting,json=afterSetting,proto3" json:"after_setting,omitempty"`
	AfterAccountChange uint32                 `protobuf:"varint,4,opt,name=after_account_change,json=afterAccountChange,proto3" json:"after_account_change,omitempty"`
	unknownFields      protoimpl.UnknownFields
	sizeCache          protoimpl.SizeCache
}

func (x *AgentsRestartCause) Reset() {
	*x = AgentsRestartCause{}
	mi := &file_bento_reports_v1_usage_proto_msgTypes[42]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *AgentsRestartCause) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*AgentsRestartCause) ProtoMessage() {}

func (x *AgentsRestartCause) ProtoReflect() protoreflect.Message {
	mi := &file_bento_reports_v1_usage_proto_msgTypes[42]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*AgentsRestartCause) Descriptor() ([]byte, []int) {
	return file_bento_reports_v1_usage_proto_rawDescGZIP(), []int{42}
}

func (x *AgentsRestartCause) GetAsked() uint32 {
	if x != nil {
		return x.Asked
	}
	return 0
}

func (x *AgentsRestartCause) GetAfterAnswer() uint32 {
	if x != nil {
		return x.AfterAnswer
	}
	return 0
}

func (x *AgentsRestartCause) GetAfterSetting() uint32 {
	if x != nil {
		return x.AfterSetting
	}
	return 0
}

func (x *AgentsRestartCause) GetAfterAccountChange() uint32 {
	if x != nil {
		return x.AfterAccountChange
	}
	return 0
}

type AgentsRestartFrom struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	Ended         uint32                 `protobuf:"varint,1,opt,name=ended,proto3" json:"ended,omitempty"`
	AgentMenu     uint32                 `protobuf:"varint,2,opt,name=agent_menu,json=agentMenu,proto3" json:"agent_menu,omitempty"`
	AfterChange   uint32                 `protobuf:"varint,3,opt,name=after_change,json=afterChange,proto3" json:"after_change,omitempty"`
	Tool          uint32                 `protobuf:"varint,4,opt,name=tool,proto3" json:"tool,omitempty"`
	Other         uint32                 `protobuf:"varint,5,opt,name=other,proto3" json:"other,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *AgentsRestartFrom) Reset() {
	*x = AgentsRestartFrom{}
	mi := &file_bento_reports_v1_usage_proto_msgTypes[43]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *AgentsRestartFrom) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*AgentsRestartFrom) ProtoMessage() {}

func (x *AgentsRestartFrom) ProtoReflect() protoreflect.Message {
	mi := &file_bento_reports_v1_usage_proto_msgTypes[43]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*AgentsRestartFrom) Descriptor() ([]byte, []int) {
	return file_bento_reports_v1_usage_proto_rawDescGZIP(), []int{43}
}

func (x *AgentsRestartFrom) GetEnded() uint32 {
	if x != nil {
		return x.Ended
	}
	return 0
}

func (x *AgentsRestartFrom) GetAgentMenu() uint32 {
	if x != nil {
		return x.AgentMenu
	}
	return 0
}

func (x *AgentsRestartFrom) GetAfterChange() uint32 {
	if x != nil {
		return x.AfterChange
	}
	return 0
}

func (x *AgentsRestartFrom) GetTool() uint32 {
	if x != nil {
		return x.Tool
	}
	return 0
}

func (x *AgentsRestartFrom) GetOther() uint32 {
	if x != nil {
		return x.Other
	}
	return 0
}

type AgentsStartedAgent struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	ClaudeCode    uint32                 `protobuf:"varint,1,opt,name=claude_code,json=claudeCode,proto3" json:"claude_code,omitempty"`
	Codex         uint32                 `protobuf:"varint,2,opt,name=codex,proto3" json:"codex,omitempty"`
	OtherAgent    uint32                 `protobuf:"varint,3,opt,name=other_agent,json=otherAgent,proto3" json:"other_agent,omitempty"`
	Opencode      uint32                 `protobuf:"varint,4,opt,name=opencode,proto3" json:"opencode,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *AgentsStartedAgent) Reset() {
	*x = AgentsStartedAgent{}
	mi := &file_bento_reports_v1_usage_proto_msgTypes[44]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *AgentsStartedAgent) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*AgentsStartedAgent) ProtoMessage() {}

func (x *AgentsStartedAgent) ProtoReflect() protoreflect.Message {
	mi := &file_bento_reports_v1_usage_proto_msgTypes[44]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*AgentsStartedAgent) Descriptor() ([]byte, []int) {
	return file_bento_reports_v1_usage_proto_rawDescGZIP(), []int{44}
}

func (x *AgentsStartedAgent) GetClaudeCode() uint32 {
	if x != nil {
		return x.ClaudeCode
	}
	return 0
}

func (x *AgentsStartedAgent) GetCodex() uint32 {
	if x != nil {
		return x.Codex
	}
	return 0
}

func (x *AgentsStartedAgent) GetOtherAgent() uint32 {
	if x != nil {
		return x.OtherAgent
	}
	return 0
}

func (x *AgentsStartedAgent) GetOpencode() uint32 {
	if x != nil {
		return x.Opencode
	}
	return 0
}

type AgentsStartedSandbox struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	None          uint32                 `protobuf:"varint,1,opt,name=none,proto3" json:"none,omitempty"`
	MacSandbox    uint32                 `protobuf:"varint,2,opt,name=mac_sandbox,json=macSandbox,proto3" json:"mac_sandbox,omitempty"`
	Docker        uint32                 `protobuf:"varint,3,opt,name=docker,proto3" json:"docker,omitempty"`
	Vm            uint32                 `protobuf:"varint,4,opt,name=vm,proto3" json:"vm,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *AgentsStartedSandbox) Reset() {
	*x = AgentsStartedSandbox{}
	mi := &file_bento_reports_v1_usage_proto_msgTypes[45]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *AgentsStartedSandbox) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*AgentsStartedSandbox) ProtoMessage() {}

func (x *AgentsStartedSandbox) ProtoReflect() protoreflect.Message {
	mi := &file_bento_reports_v1_usage_proto_msgTypes[45]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*AgentsStartedSandbox) Descriptor() ([]byte, []int) {
	return file_bento_reports_v1_usage_proto_rawDescGZIP(), []int{45}
}

func (x *AgentsStartedSandbox) GetNone() uint32 {
	if x != nil {
		return x.None
	}
	return 0
}

func (x *AgentsStartedSandbox) GetMacSandbox() uint32 {
	if x != nil {
		return x.MacSandbox
	}
	return 0
}

func (x *AgentsStartedSandbox) GetDocker() uint32 {
	if x != nil {
		return x.Docker
	}
	return 0
}

func (x *AgentsStartedSandbox) GetVm() uint32 {
	if x != nil {
		return x.Vm
	}
	return 0
}

type AgentsStartFailed struct {
	state                        protoimpl.MessageState `protogen:"open.v1"`
	NotInstalled                 uint32                 `protobuf:"varint,1,opt,name=not_installed,json=notInstalled,proto3" json:"not_installed,omitempty"`
	NotInSandbox                 uint32                 `protobuf:"varint,2,opt,name=not_in_sandbox,json=notInSandbox,proto3" json:"not_in_sandbox,omitempty"`
	AccountCantBeUsed            uint32                 `protobuf:"varint,3,opt,name=account_cant_be_used,json=accountCantBeUsed,proto3" json:"account_cant_be_used,omitempty"`
	SandboxDidntStart            uint32                 `protobuf:"varint,4,opt,name=sandbox_didnt_start,json=sandboxDidntStart,proto3" json:"sandbox_didnt_start,omitempty"`
	Other                        uint32                 `protobuf:"varint,5,opt,name=other,proto3" json:"other,omitempty"`
	RemoteEnvironmentUnreachable uint32                 `protobuf:"varint,6,opt,name=remote_environment_unreachable,json=remoteEnvironmentUnreachable,proto3" json:"remote_environment_unreachable,omitempty"`
	unknownFields                protoimpl.UnknownFields
	sizeCache                    protoimpl.SizeCache
}

func (x *AgentsStartFailed) Reset() {
	*x = AgentsStartFailed{}
	mi := &file_bento_reports_v1_usage_proto_msgTypes[46]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *AgentsStartFailed) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*AgentsStartFailed) ProtoMessage() {}

func (x *AgentsStartFailed) ProtoReflect() protoreflect.Message {
	mi := &file_bento_reports_v1_usage_proto_msgTypes[46]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*AgentsStartFailed) Descriptor() ([]byte, []int) {
	return file_bento_reports_v1_usage_proto_rawDescGZIP(), []int{46}
}

func (x *AgentsStartFailed) GetNotInstalled() uint32 {
	if x != nil {
		return x.NotInstalled
	}
	return 0
}

func (x *AgentsStartFailed) GetNotInSandbox() uint32 {
	if x != nil {
		return x.NotInSandbox
	}
	return 0
}

func (x *AgentsStartFailed) GetAccountCantBeUsed() uint32 {
	if x != nil {
		return x.AccountCantBeUsed
	}
	return 0
}

func (x *AgentsStartFailed) GetSandboxDidntStart() uint32 {
	if x != nil {
		return x.SandboxDidntStart
	}
	return 0
}

func (x *AgentsStartFailed) GetOther() uint32 {
	if x != nil {
		return x.Other
	}
	return 0
}

func (x *AgentsStartFailed) GetRemoteEnvironmentUnreachable() uint32 {
	if x != nil {
		return x.RemoteEnvironmentUnreachable
	}
	return 0
}

type AgentsRestart struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	Ok            uint32                 `protobuf:"varint,1,opt,name=ok,proto3" json:"ok,omitempty"`
	Failed        uint32                 `protobuf:"varint,2,opt,name=failed,proto3" json:"failed,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *AgentsRestart) Reset() {
	*x = AgentsRestart{}
	mi := &file_bento_reports_v1_usage_proto_msgTypes[47]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *AgentsRestart) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*AgentsRestart) ProtoMessage() {}

func (x *AgentsRestart) ProtoReflect() protoreflect.Message {
	mi := &file_bento_reports_v1_usage_proto_msgTypes[47]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*AgentsRestart) Descriptor() ([]byte, []int) {
	return file_bento_reports_v1_usage_proto_rawDescGZIP(), []int{47}
}

func (x *AgentsRestart) GetOk() uint32 {
	if x != nil {
		return x.Ok
	}
	return 0
}

func (x *AgentsRestart) GetFailed() uint32 {
	if x != nil {
		return x.Failed
	}
	return 0
}

type AgentsPutToSleep struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	Asked         uint32                 `protobuf:"varint,1,opt,name=asked,proto3" json:"asked,omitempty"`
	Idle          uint32                 `protobuf:"varint,2,opt,name=idle,proto3" json:"idle,omitempty"`
	ShortOfMemory uint32                 `protobuf:"varint,3,opt,name=short_of_memory,json=shortOfMemory,proto3" json:"short_of_memory,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *AgentsPutToSleep) Reset() {
	*x = AgentsPutToSleep{}
	mi := &file_bento_reports_v1_usage_proto_msgTypes[48]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *AgentsPutToSleep) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*AgentsPutToSleep) ProtoMessage() {}

func (x *AgentsPutToSleep) ProtoReflect() protoreflect.Message {
	mi := &file_bento_reports_v1_usage_proto_msgTypes[48]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*AgentsPutToSleep) Descriptor() ([]byte, []int) {
	return file_bento_reports_v1_usage_proto_rawDescGZIP(), []int{48}
}

func (x *AgentsPutToSleep) GetAsked() uint32 {
	if x != nil {
		return x.Asked
	}
	return 0
}

func (x *AgentsPutToSleep) GetIdle() uint32 {
	if x != nil {
		return x.Idle
	}
	return 0
}

func (x *AgentsPutToSleep) GetShortOfMemory() uint32 {
	if x != nil {
		return x.ShortOfMemory
	}
	return 0
}

type SandboxesUsage struct {
	state                    protoimpl.MessageState `protogen:"open.v1"`
	StartFailed              *SandboxesStartFailed  `protobuf:"bytes,1,opt,name=start_failed,json=startFailed,proto3" json:"start_failed,omitempty"`
	Started                  *SandboxesStarted      `protobuf:"bytes,2,opt,name=started,proto3" json:"started,omitempty"`
	Blocked                  *SandboxesBlocked      `protobuf:"bytes,3,opt,name=blocked,proto3" json:"blocked,omitempty"`
	ContainerEngineAppOpened uint32                 `protobuf:"varint,4,opt,name=container_engine_app_opened,json=containerEngineAppOpened,proto3" json:"container_engine_app_opened,omitempty"`
	StartStopped             *SandboxesStartStopped `protobuf:"bytes,5,opt,name=start_stopped,json=startStopped,proto3" json:"start_stopped,omitempty"`
	Tried                    *SandboxesTried        `protobuf:"bytes,6,opt,name=tried,proto3" json:"tried,omitempty"`
	unknownFields            protoimpl.UnknownFields
	sizeCache                protoimpl.SizeCache
}

func (x *SandboxesUsage) Reset() {
	*x = SandboxesUsage{}
	mi := &file_bento_reports_v1_usage_proto_msgTypes[49]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *SandboxesUsage) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*SandboxesUsage) ProtoMessage() {}

func (x *SandboxesUsage) ProtoReflect() protoreflect.Message {
	mi := &file_bento_reports_v1_usage_proto_msgTypes[49]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*SandboxesUsage) Descriptor() ([]byte, []int) {
	return file_bento_reports_v1_usage_proto_rawDescGZIP(), []int{49}
}

func (x *SandboxesUsage) GetStartFailed() *SandboxesStartFailed {
	if x != nil {
		return x.StartFailed
	}
	return nil
}

func (x *SandboxesUsage) GetStarted() *SandboxesStarted {
	if x != nil {
		return x.Started
	}
	return nil
}

func (x *SandboxesUsage) GetBlocked() *SandboxesBlocked {
	if x != nil {
		return x.Blocked
	}
	return nil
}

func (x *SandboxesUsage) GetContainerEngineAppOpened() uint32 {
	if x != nil {
		return x.ContainerEngineAppOpened
	}
	return 0
}

func (x *SandboxesUsage) GetStartStopped() *SandboxesStartStopped {
	if x != nil {
		return x.StartStopped
	}
	return nil
}

func (x *SandboxesUsage) GetTried() *SandboxesTried {
	if x != nil {
		return x.Tried
	}
	return nil
}

type SandboxesTried struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	Works         *SandboxesTriedIn      `protobuf:"bytes,1,opt,name=works,proto3" json:"works,omitempty"`
	Waits         *SandboxesTriedIn      `protobuf:"bytes,2,opt,name=waits,proto3" json:"waits,omitempty"`
	Failed        *SandboxesTriedIn      `protobuf:"bytes,3,opt,name=failed,proto3" json:"failed,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *SandboxesTried) Reset() {
	*x = SandboxesTried{}
	mi := &file_bento_reports_v1_usage_proto_msgTypes[50]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *SandboxesTried) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*SandboxesTried) ProtoMessage() {}

func (x *SandboxesTried) ProtoReflect() protoreflect.Message {
	mi := &file_bento_reports_v1_usage_proto_msgTypes[50]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*SandboxesTried) Descriptor() ([]byte, []int) {
	return file_bento_reports_v1_usage_proto_rawDescGZIP(), []int{50}
}

func (x *SandboxesTried) GetWorks() *SandboxesTriedIn {
	if x != nil {
		return x.Works
	}
	return nil
}

func (x *SandboxesTried) GetWaits() *SandboxesTriedIn {
	if x != nil {
		return x.Waits
	}
	return nil
}

func (x *SandboxesTried) GetFailed() *SandboxesTriedIn {
	if x != nil {
		return x.Failed
	}
	return nil
}

type SandboxesTriedIn struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	MacSandbox    uint32                 `protobuf:"varint,1,opt,name=mac_sandbox,json=macSandbox,proto3" json:"mac_sandbox,omitempty"`
	Docker        uint32                 `protobuf:"varint,2,opt,name=docker,proto3" json:"docker,omitempty"`
	Vm            uint32                 `protobuf:"varint,3,opt,name=vm,proto3" json:"vm,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *SandboxesTriedIn) Reset() {
	*x = SandboxesTriedIn{}
	mi := &file_bento_reports_v1_usage_proto_msgTypes[51]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *SandboxesTriedIn) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*SandboxesTriedIn) ProtoMessage() {}

func (x *SandboxesTriedIn) ProtoReflect() protoreflect.Message {
	mi := &file_bento_reports_v1_usage_proto_msgTypes[51]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*SandboxesTriedIn) Descriptor() ([]byte, []int) {
	return file_bento_reports_v1_usage_proto_rawDescGZIP(), []int{51}
}

func (x *SandboxesTriedIn) GetMacSandbox() uint32 {
	if x != nil {
		return x.MacSandbox
	}
	return 0
}

func (x *SandboxesTriedIn) GetDocker() uint32 {
	if x != nil {
		return x.Docker
	}
	return 0
}

func (x *SandboxesTriedIn) GetVm() uint32 {
	if x != nil {
		return x.Vm
	}
	return 0
}

type SandboxesStartStopped struct {
	state         protoimpl.MessageState  `protogen:"open.v1"`
	AtStep        *SandboxesStoppedAtStep `protobuf:"bytes,1,opt,name=at_step,json=atStep,proto3" json:"at_step,omitempty"`
	Cause         *SandboxesStoppedCause  `protobuf:"bytes,2,opt,name=cause,proto3" json:"cause,omitempty"`
	Then          *SandboxesStoppedThen   `protobuf:"bytes,3,opt,name=then,proto3" json:"then,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *SandboxesStartStopped) Reset() {
	*x = SandboxesStartStopped{}
	mi := &file_bento_reports_v1_usage_proto_msgTypes[52]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *SandboxesStartStopped) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*SandboxesStartStopped) ProtoMessage() {}

func (x *SandboxesStartStopped) ProtoReflect() protoreflect.Message {
	mi := &file_bento_reports_v1_usage_proto_msgTypes[52]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*SandboxesStartStopped) Descriptor() ([]byte, []int) {
	return file_bento_reports_v1_usage_proto_rawDescGZIP(), []int{52}
}

func (x *SandboxesStartStopped) GetAtStep() *SandboxesStoppedAtStep {
	if x != nil {
		return x.AtStep
	}
	return nil
}

func (x *SandboxesStartStopped) GetCause() *SandboxesStoppedCause {
	if x != nil {
		return x.Cause
	}
	return nil
}

func (x *SandboxesStartStopped) GetThen() *SandboxesStoppedThen {
	if x != nil {
		return x.Then
	}
	return nil
}

type SandboxesStoppedAtStep struct {
	state           protoimpl.MessageState `protogen:"open.v1"`
	Vm              uint32                 `protobuf:"varint,1,opt,name=vm,proto3" json:"vm,omitempty"`
	Worktree        uint32                 `protobuf:"varint,2,opt,name=worktree,proto3" json:"worktree,omitempty"`
	Approvals       uint32                 `protobuf:"varint,3,opt,name=approvals,proto3" json:"approvals,omitempty"`
	Image           uint32                 `protobuf:"varint,4,opt,name=image,proto3" json:"image,omitempty"`
	Packages        uint32                 `protobuf:"varint,5,opt,name=packages,proto3" json:"packages,omitempty"`
	Tools           uint32                 `protobuf:"varint,6,opt,name=tools,proto3" json:"tools,omitempty"`
	Services        uint32                 `protobuf:"varint,7,opt,name=services,proto3" json:"services,omitempty"`
	AgentProgram    uint32                 `protobuf:"varint,8,opt,name=agent_program,json=agentProgram,proto3" json:"agent_program,omitempty"`
	Volumes         uint32                 `protobuf:"varint,9,opt,name=volumes,proto3" json:"volumes,omitempty"`
	Container       uint32                 `protobuf:"varint,10,opt,name=container,proto3" json:"container,omitempty"`
	MacSandboxRules uint32                 `protobuf:"varint,11,opt,name=mac_sandbox_rules,json=macSandboxRules,proto3" json:"mac_sandbox_rules,omitempty"`
	AnotherStep     uint32                 `protobuf:"varint,12,opt,name=another_step,json=anotherStep,proto3" json:"another_step,omitempty"`
	unknownFields   protoimpl.UnknownFields
	sizeCache       protoimpl.SizeCache
}

func (x *SandboxesStoppedAtStep) Reset() {
	*x = SandboxesStoppedAtStep{}
	mi := &file_bento_reports_v1_usage_proto_msgTypes[53]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *SandboxesStoppedAtStep) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*SandboxesStoppedAtStep) ProtoMessage() {}

func (x *SandboxesStoppedAtStep) ProtoReflect() protoreflect.Message {
	mi := &file_bento_reports_v1_usage_proto_msgTypes[53]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*SandboxesStoppedAtStep) Descriptor() ([]byte, []int) {
	return file_bento_reports_v1_usage_proto_rawDescGZIP(), []int{53}
}

func (x *SandboxesStoppedAtStep) GetVm() uint32 {
	if x != nil {
		return x.Vm
	}
	return 0
}

func (x *SandboxesStoppedAtStep) GetWorktree() uint32 {
	if x != nil {
		return x.Worktree
	}
	return 0
}

func (x *SandboxesStoppedAtStep) GetApprovals() uint32 {
	if x != nil {
		return x.Approvals
	}
	return 0
}

func (x *SandboxesStoppedAtStep) GetImage() uint32 {
	if x != nil {
		return x.Image
	}
	return 0
}

func (x *SandboxesStoppedAtStep) GetPackages() uint32 {
	if x != nil {
		return x.Packages
	}
	return 0
}

func (x *SandboxesStoppedAtStep) GetTools() uint32 {
	if x != nil {
		return x.Tools
	}
	return 0
}

func (x *SandboxesStoppedAtStep) GetServices() uint32 {
	if x != nil {
		return x.Services
	}
	return 0
}

func (x *SandboxesStoppedAtStep) GetAgentProgram() uint32 {
	if x != nil {
		return x.AgentProgram
	}
	return 0
}

func (x *SandboxesStoppedAtStep) GetVolumes() uint32 {
	if x != nil {
		return x.Volumes
	}
	return 0
}

func (x *SandboxesStoppedAtStep) GetContainer() uint32 {
	if x != nil {
		return x.Container
	}
	return 0
}

func (x *SandboxesStoppedAtStep) GetMacSandboxRules() uint32 {
	if x != nil {
		return x.MacSandboxRules
	}
	return 0
}

func (x *SandboxesStoppedAtStep) GetAnotherStep() uint32 {
	if x != nil {
		return x.AnotherStep
	}
	return 0
}

type SandboxesStoppedCause struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	SpaceSetting  uint32                 `protobuf:"varint,1,opt,name=space_setting,json=spaceSetting,proto3" json:"space_setting,omitempty"`
	ThisMac       uint32                 `protobuf:"varint,2,opt,name=this_mac,json=thisMac,proto3" json:"this_mac,omitempty"`
	Network       uint32                 `protobuf:"varint,3,opt,name=network,proto3" json:"network,omitempty"`
	NotToldApart  uint32                 `protobuf:"varint,4,opt,name=not_told_apart,json=notToldApart,proto3" json:"not_told_apart,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *SandboxesStoppedCause) Reset() {
	*x = SandboxesStoppedCause{}
	mi := &file_bento_reports_v1_usage_proto_msgTypes[54]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *SandboxesStoppedCause) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*SandboxesStoppedCause) ProtoMessage() {}

func (x *SandboxesStoppedCause) ProtoReflect() protoreflect.Message {
	mi := &file_bento_reports_v1_usage_proto_msgTypes[54]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*SandboxesStoppedCause) Descriptor() ([]byte, []int) {
	return file_bento_reports_v1_usage_proto_rawDescGZIP(), []int{54}
}

func (x *SandboxesStoppedCause) GetSpaceSetting() uint32 {
	if x != nil {
		return x.SpaceSetting
	}
	return 0
}

func (x *SandboxesStoppedCause) GetThisMac() uint32 {
	if x != nil {
		return x.ThisMac
	}
	return 0
}

func (x *SandboxesStoppedCause) GetNetwork() uint32 {
	if x != nil {
		return x.Network
	}
	return 0
}

func (x *SandboxesStoppedCause) GetNotToldApart() uint32 {
	if x != nil {
		return x.NotToldApart
	}
	return 0
}

type SandboxesStoppedThen struct {
	state                       protoimpl.MessageState `protogen:"open.v1"`
	FixedFromItsScreen          uint32                 `protobuf:"varint,1,opt,name=fixed_from_its_screen,json=fixedFromItsScreen,proto3" json:"fixed_from_its_screen,omitempty"`
	FixFailed                   uint32                 `protobuf:"varint,2,opt,name=fix_failed,json=fixFailed,proto3" json:"fix_failed,omitempty"`
	FixUndone                   uint32                 `protobuf:"varint,3,opt,name=fix_undone,json=fixUndone,proto3" json:"fix_undone,omitempty"`
	TriedAgain                  uint32                 `protobuf:"varint,4,opt,name=tried_again,json=triedAgain,proto3" json:"tried_again,omitempty"`
	SettingsOpened              uint32                 `protobuf:"varint,5,opt,name=settings_opened,json=settingsOpened,proto3" json:"settings_opened,omitempty"`
	ConciergeAsked              uint32                 `protobuf:"varint,6,opt,name=concierge_asked,json=conciergeAsked,proto3" json:"concierge_asked,omitempty"`
	StartedWithoutSandbox       uint32                 `protobuf:"varint,7,opt,name=started_without_sandbox,json=startedWithoutSandbox,proto3" json:"started_without_sandbox,omitempty"`
	SettingFixedElsewhere       uint32                 `protobuf:"varint,8,opt,name=setting_fixed_elsewhere,json=settingFixedElsewhere,proto3" json:"setting_fixed_elsewhere,omitempty"`
	TabClosed                   uint32                 `protobuf:"varint,9,opt,name=tab_closed,json=tabClosed,proto3" json:"tab_closed,omitempty"`
	StartedWithoutNetworkLimits uint32                 `protobuf:"varint,10,opt,name=started_without_network_limits,json=startedWithoutNetworkLimits,proto3" json:"started_without_network_limits,omitempty"`
	NetworkLimitsTurnedOff      uint32                 `protobuf:"varint,11,opt,name=network_limits_turned_off,json=networkLimitsTurnedOff,proto3" json:"network_limits_turned_off,omitempty"`
	unknownFields               protoimpl.UnknownFields
	sizeCache                   protoimpl.SizeCache
}

func (x *SandboxesStoppedThen) Reset() {
	*x = SandboxesStoppedThen{}
	mi := &file_bento_reports_v1_usage_proto_msgTypes[55]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *SandboxesStoppedThen) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*SandboxesStoppedThen) ProtoMessage() {}

func (x *SandboxesStoppedThen) ProtoReflect() protoreflect.Message {
	mi := &file_bento_reports_v1_usage_proto_msgTypes[55]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*SandboxesStoppedThen) Descriptor() ([]byte, []int) {
	return file_bento_reports_v1_usage_proto_rawDescGZIP(), []int{55}
}

func (x *SandboxesStoppedThen) GetFixedFromItsScreen() uint32 {
	if x != nil {
		return x.FixedFromItsScreen
	}
	return 0
}

func (x *SandboxesStoppedThen) GetFixFailed() uint32 {
	if x != nil {
		return x.FixFailed
	}
	return 0
}

func (x *SandboxesStoppedThen) GetFixUndone() uint32 {
	if x != nil {
		return x.FixUndone
	}
	return 0
}

func (x *SandboxesStoppedThen) GetTriedAgain() uint32 {
	if x != nil {
		return x.TriedAgain
	}
	return 0
}

func (x *SandboxesStoppedThen) GetSettingsOpened() uint32 {
	if x != nil {
		return x.SettingsOpened
	}
	return 0
}

func (x *SandboxesStoppedThen) GetConciergeAsked() uint32 {
	if x != nil {
		return x.ConciergeAsked
	}
	return 0
}

func (x *SandboxesStoppedThen) GetStartedWithoutSandbox() uint32 {
	if x != nil {
		return x.StartedWithoutSandbox
	}
	return 0
}

func (x *SandboxesStoppedThen) GetSettingFixedElsewhere() uint32 {
	if x != nil {
		return x.SettingFixedElsewhere
	}
	return 0
}

func (x *SandboxesStoppedThen) GetTabClosed() uint32 {
	if x != nil {
		return x.TabClosed
	}
	return 0
}

func (x *SandboxesStoppedThen) GetStartedWithoutNetworkLimits() uint32 {
	if x != nil {
		return x.StartedWithoutNetworkLimits
	}
	return 0
}

func (x *SandboxesStoppedThen) GetNetworkLimitsTurnedOff() uint32 {
	if x != nil {
		return x.NetworkLimitsTurnedOff
	}
	return 0
}

type SandboxesStartFailed struct {
	state                    protoimpl.MessageState `protogen:"open.v1"`
	EngineNotRunning         uint32                 `protobuf:"varint,1,opt,name=engine_not_running,json=engineNotRunning,proto3" json:"engine_not_running,omitempty"`
	EngineTooOld             uint32                 `protobuf:"varint,2,opt,name=engine_too_old,json=engineTooOld,proto3" json:"engine_too_old,omitempty"`
	EngineDenied             uint32                 `protobuf:"varint,3,opt,name=engine_denied,json=engineDenied,proto3" json:"engine_denied,omitempty"`
	NoContainerEngine        uint32                 `protobuf:"varint,4,opt,name=no_container_engine,json=noContainerEngine,proto3" json:"no_container_engine,omitempty"`
	LimaNotInstalled         uint32                 `protobuf:"varint,5,opt,name=lima_not_installed,json=limaNotInstalled,proto3" json:"lima_not_installed,omitempty"`
	VmDiskFull               uint32                 `protobuf:"varint,6,opt,name=vm_disk_full,json=vmDiskFull,proto3" json:"vm_disk_full,omitempty"`
	ClaudeCodeVersionUnknown uint32                 `protobuf:"varint,7,opt,name=claude_code_version_unknown,json=claudeCodeVersionUnknown,proto3" json:"claude_code_version_unknown,omitempty"`
	ImageUserFailed          uint32                 `protobuf:"varint,8,opt,name=image_user_failed,json=imageUserFailed,proto3" json:"image_user_failed,omitempty"`
	ContainerCreateFailed    uint32                 `protobuf:"varint,9,opt,name=container_create_failed,json=containerCreateFailed,proto3" json:"container_create_failed,omitempty"`
	BentoHelperDied          uint32                 `protobuf:"varint,10,opt,name=bento_helper_died,json=bentoHelperDied,proto3" json:"bento_helper_died,omitempty"`
	Other                    uint32                 `protobuf:"varint,11,opt,name=other,proto3" json:"other,omitempty"`
	NetworkFilterMissing     uint32                 `protobuf:"varint,12,opt,name=network_filter_missing,json=networkFilterMissing,proto3" json:"network_filter_missing,omitempty"`
	NetworkFilterSilent      uint32                 `protobuf:"varint,13,opt,name=network_filter_silent,json=networkFilterSilent,proto3" json:"network_filter_silent,omitempty"`
	NetworkLimitsRefused     uint32                 `protobuf:"varint,14,opt,name=network_limits_refused,json=networkLimitsRefused,proto3" json:"network_limits_refused,omitempty"`
	unknownFields            protoimpl.UnknownFields
	sizeCache                protoimpl.SizeCache
}

func (x *SandboxesStartFailed) Reset() {
	*x = SandboxesStartFailed{}
	mi := &file_bento_reports_v1_usage_proto_msgTypes[56]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *SandboxesStartFailed) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*SandboxesStartFailed) ProtoMessage() {}

func (x *SandboxesStartFailed) ProtoReflect() protoreflect.Message {
	mi := &file_bento_reports_v1_usage_proto_msgTypes[56]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*SandboxesStartFailed) Descriptor() ([]byte, []int) {
	return file_bento_reports_v1_usage_proto_rawDescGZIP(), []int{56}
}

func (x *SandboxesStartFailed) GetEngineNotRunning() uint32 {
	if x != nil {
		return x.EngineNotRunning
	}
	return 0
}

func (x *SandboxesStartFailed) GetEngineTooOld() uint32 {
	if x != nil {
		return x.EngineTooOld
	}
	return 0
}

func (x *SandboxesStartFailed) GetEngineDenied() uint32 {
	if x != nil {
		return x.EngineDenied
	}
	return 0
}

func (x *SandboxesStartFailed) GetNoContainerEngine() uint32 {
	if x != nil {
		return x.NoContainerEngine
	}
	return 0
}

func (x *SandboxesStartFailed) GetLimaNotInstalled() uint32 {
	if x != nil {
		return x.LimaNotInstalled
	}
	return 0
}

func (x *SandboxesStartFailed) GetVmDiskFull() uint32 {
	if x != nil {
		return x.VmDiskFull
	}
	return 0
}

func (x *SandboxesStartFailed) GetClaudeCodeVersionUnknown() uint32 {
	if x != nil {
		return x.ClaudeCodeVersionUnknown
	}
	return 0
}

func (x *SandboxesStartFailed) GetImageUserFailed() uint32 {
	if x != nil {
		return x.ImageUserFailed
	}
	return 0
}

func (x *SandboxesStartFailed) GetContainerCreateFailed() uint32 {
	if x != nil {
		return x.ContainerCreateFailed
	}
	return 0
}

func (x *SandboxesStartFailed) GetBentoHelperDied() uint32 {
	if x != nil {
		return x.BentoHelperDied
	}
	return 0
}

func (x *SandboxesStartFailed) GetOther() uint32 {
	if x != nil {
		return x.Other
	}
	return 0
}

func (x *SandboxesStartFailed) GetNetworkFilterMissing() uint32 {
	if x != nil {
		return x.NetworkFilterMissing
	}
	return 0
}

func (x *SandboxesStartFailed) GetNetworkFilterSilent() uint32 {
	if x != nil {
		return x.NetworkFilterSilent
	}
	return 0
}

func (x *SandboxesStartFailed) GetNetworkLimitsRefused() uint32 {
	if x != nil {
		return x.NetworkLimitsRefused
	}
	return 0
}

type SandboxesStarted struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	MacSandbox    uint32                 `protobuf:"varint,1,opt,name=mac_sandbox,json=macSandbox,proto3" json:"mac_sandbox,omitempty"`
	Docker        uint32                 `protobuf:"varint,2,opt,name=docker,proto3" json:"docker,omitempty"`
	Vm            uint32                 `protobuf:"varint,3,opt,name=vm,proto3" json:"vm,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *SandboxesStarted) Reset() {
	*x = SandboxesStarted{}
	mi := &file_bento_reports_v1_usage_proto_msgTypes[57]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *SandboxesStarted) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*SandboxesStarted) ProtoMessage() {}

func (x *SandboxesStarted) ProtoReflect() protoreflect.Message {
	mi := &file_bento_reports_v1_usage_proto_msgTypes[57]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*SandboxesStarted) Descriptor() ([]byte, []int) {
	return file_bento_reports_v1_usage_proto_rawDescGZIP(), []int{57}
}

func (x *SandboxesStarted) GetMacSandbox() uint32 {
	if x != nil {
		return x.MacSandbox
	}
	return 0
}

func (x *SandboxesStarted) GetDocker() uint32 {
	if x != nil {
		return x.Docker
	}
	return 0
}

func (x *SandboxesStarted) GetVm() uint32 {
	if x != nil {
		return x.Vm
	}
	return 0
}

type SandboxesBlocked struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	Address       uint32                 `protobuf:"varint,1,opt,name=address,proto3" json:"address,omitempty"`
	Command       uint32                 `protobuf:"varint,2,opt,name=command,proto3" json:"command,omitempty"`
	MemoryRanOut  uint32                 `protobuf:"varint,3,opt,name=memory_ran_out,json=memoryRanOut,proto3" json:"memory_ran_out,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *SandboxesBlocked) Reset() {
	*x = SandboxesBlocked{}
	mi := &file_bento_reports_v1_usage_proto_msgTypes[58]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *SandboxesBlocked) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*SandboxesBlocked) ProtoMessage() {}

func (x *SandboxesBlocked) ProtoReflect() protoreflect.Message {
	mi := &file_bento_reports_v1_usage_proto_msgTypes[58]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*SandboxesBlocked) Descriptor() ([]byte, []int) {
	return file_bento_reports_v1_usage_proto_rawDescGZIP(), []int{58}
}

func (x *SandboxesBlocked) GetAddress() uint32 {
	if x != nil {
		return x.Address
	}
	return 0
}

func (x *SandboxesBlocked) GetCommand() uint32 {
	if x != nil {
		return x.Command
	}
	return 0
}

func (x *SandboxesBlocked) GetMemoryRanOut() uint32 {
	if x != nil {
		return x.MemoryRanOut
	}
	return 0
}

type WorktreesUsage struct {
	state                protoimpl.MessageState    `protogen:"open.v1"`
	CreateFailed         *WorktreesCreateFailed    `protobuf:"bytes,1,opt,name=create_failed,json=createFailed,proto3" json:"create_failed,omitempty"`
	WorkFromLink         *WorktreesWorkFromLink    `protobuf:"bytes,2,opt,name=work_from_link,json=workFromLink,proto3" json:"work_from_link,omitempty"`
	ChangesMoved         *WorktreesChangesMoved    `protobuf:"bytes,3,opt,name=changes_moved,json=changesMoved,proto3" json:"changes_moved,omitempty"`
	Removed              *WorktreesRemoved         `protobuf:"bytes,4,opt,name=removed,proto3" json:"removed,omitempty"`
	UpdateFromMainFailed *WorktreesUpdateFailed    `protobuf:"bytes,5,opt,name=update_from_main_failed,json=updateFromMainFailed,proto3" json:"update_from_main_failed,omitempty"`
	MainFetchFailed      *WorktreesMainFetchFailed `protobuf:"bytes,6,opt,name=main_fetch_failed,json=mainFetchFailed,proto3" json:"main_fetch_failed,omitempty"`
	BranchPull           *WorktreesBranchPull      `protobuf:"bytes,7,opt,name=branch_pull,json=branchPull,proto3" json:"branch_pull,omitempty"`
	CreatedFrom          *WorktreesCreated         `protobuf:"bytes,8,opt,name=created_from,json=createdFrom,proto3" json:"created_from,omitempty"`
	UpdatedFromMain      *WorktreesUpdatedFromMain `protobuf:"bytes,9,opt,name=updated_from_main,json=updatedFromMain,proto3" json:"updated_from_main,omitempty"`
	LinkOpenedInBento    uint32                    `protobuf:"varint,10,opt,name=link_opened_in_bento,json=linkOpenedInBento,proto3" json:"link_opened_in_bento,omitempty"`
	RunCommand           *WorktreesRun             `protobuf:"bytes,11,opt,name=run_command,json=runCommand,proto3" json:"run_command,omitempty"`
	NewWorktreeSheetLeft uint32                    `protobuf:"varint,12,opt,name=new_worktree_sheet_left,json=newWorktreeSheetLeft,proto3" json:"new_worktree_sheet_left,omitempty"`
	BaseFastForwarded    uint32                    `protobuf:"varint,13,opt,name=base_fast_forwarded,json=baseFastForwarded,proto3" json:"base_fast_forwarded,omitempty"`
	unknownFields        protoimpl.UnknownFields
	sizeCache            protoimpl.SizeCache
}

func (x *WorktreesUsage) Reset() {
	*x = WorktreesUsage{}
	mi := &file_bento_reports_v1_usage_proto_msgTypes[59]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *WorktreesUsage) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*WorktreesUsage) ProtoMessage() {}

func (x *WorktreesUsage) ProtoReflect() protoreflect.Message {
	mi := &file_bento_reports_v1_usage_proto_msgTypes[59]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*WorktreesUsage) Descriptor() ([]byte, []int) {
	return file_bento_reports_v1_usage_proto_rawDescGZIP(), []int{59}
}

func (x *WorktreesUsage) GetCreateFailed() *WorktreesCreateFailed {
	if x != nil {
		return x.CreateFailed
	}
	return nil
}

func (x *WorktreesUsage) GetWorkFromLink() *WorktreesWorkFromLink {
	if x != nil {
		return x.WorkFromLink
	}
	return nil
}

func (x *WorktreesUsage) GetChangesMoved() *WorktreesChangesMoved {
	if x != nil {
		return x.ChangesMoved
	}
	return nil
}

func (x *WorktreesUsage) GetRemoved() *WorktreesRemoved {
	if x != nil {
		return x.Removed
	}
	return nil
}

func (x *WorktreesUsage) GetUpdateFromMainFailed() *WorktreesUpdateFailed {
	if x != nil {
		return x.UpdateFromMainFailed
	}
	return nil
}

func (x *WorktreesUsage) GetMainFetchFailed() *WorktreesMainFetchFailed {
	if x != nil {
		return x.MainFetchFailed
	}
	return nil
}

func (x *WorktreesUsage) GetBranchPull() *WorktreesBranchPull {
	if x != nil {
		return x.BranchPull
	}
	return nil
}

func (x *WorktreesUsage) GetCreatedFrom() *WorktreesCreated {
	if x != nil {
		return x.CreatedFrom
	}
	return nil
}

func (x *WorktreesUsage) GetUpdatedFromMain() *WorktreesUpdatedFromMain {
	if x != nil {
		return x.UpdatedFromMain
	}
	return nil
}

func (x *WorktreesUsage) GetLinkOpenedInBento() uint32 {
	if x != nil {
		return x.LinkOpenedInBento
	}
	return 0
}

func (x *WorktreesUsage) GetRunCommand() *WorktreesRun {
	if x != nil {
		return x.RunCommand
	}
	return nil
}

func (x *WorktreesUsage) GetNewWorktreeSheetLeft() uint32 {
	if x != nil {
		return x.NewWorktreeSheetLeft
	}
	return 0
}

func (x *WorktreesUsage) GetBaseFastForwarded() uint32 {
	if x != nil {
		return x.BaseFastForwarded
	}
	return 0
}

type WorktreesCreateFailed struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	BranchExists  uint32                 `protobuf:"varint,1,opt,name=branch_exists,json=branchExists,proto3" json:"branch_exists,omitempty"`
	BaseMissing   uint32                 `protobuf:"varint,2,opt,name=base_missing,json=baseMissing,proto3" json:"base_missing,omitempty"`
	DiskFull      uint32                 `protobuf:"varint,3,opt,name=disk_full,json=diskFull,proto3" json:"disk_full,omitempty"`
	Other         uint32                 `protobuf:"varint,4,opt,name=other,proto3" json:"other,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *WorktreesCreateFailed) Reset() {
	*x = WorktreesCreateFailed{}
	mi := &file_bento_reports_v1_usage_proto_msgTypes[60]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *WorktreesCreateFailed) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*WorktreesCreateFailed) ProtoMessage() {}

func (x *WorktreesCreateFailed) ProtoReflect() protoreflect.Message {
	mi := &file_bento_reports_v1_usage_proto_msgTypes[60]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*WorktreesCreateFailed) Descriptor() ([]byte, []int) {
	return file_bento_reports_v1_usage_proto_rawDescGZIP(), []int{60}
}

func (x *WorktreesCreateFailed) GetBranchExists() uint32 {
	if x != nil {
		return x.BranchExists
	}
	return 0
}

func (x *WorktreesCreateFailed) GetBaseMissing() uint32 {
	if x != nil {
		return x.BaseMissing
	}
	return 0
}

func (x *WorktreesCreateFailed) GetDiskFull() uint32 {
	if x != nil {
		return x.DiskFull
	}
	return 0
}

func (x *WorktreesCreateFailed) GetOther() uint32 {
	if x != nil {
		return x.Other
	}
	return 0
}

type WorktreesWorkFromLink struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	Started       uint32                 `protobuf:"varint,1,opt,name=started,proto3" json:"started,omitempty"`
	Failed        uint32                 `protobuf:"varint,2,opt,name=failed,proto3" json:"failed,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *WorktreesWorkFromLink) Reset() {
	*x = WorktreesWorkFromLink{}
	mi := &file_bento_reports_v1_usage_proto_msgTypes[61]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *WorktreesWorkFromLink) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*WorktreesWorkFromLink) ProtoMessage() {}

func (x *WorktreesWorkFromLink) ProtoReflect() protoreflect.Message {
	mi := &file_bento_reports_v1_usage_proto_msgTypes[61]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*WorktreesWorkFromLink) Descriptor() ([]byte, []int) {
	return file_bento_reports_v1_usage_proto_rawDescGZIP(), []int{61}
}

func (x *WorktreesWorkFromLink) GetStarted() uint32 {
	if x != nil {
		return x.Started
	}
	return 0
}

func (x *WorktreesWorkFromLink) GetFailed() uint32 {
	if x != nil {
		return x.Failed
	}
	return 0
}

type WorktreesChangesMoved struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	Ok            uint32                 `protobuf:"varint,1,opt,name=ok,proto3" json:"ok,omitempty"`
	Failed        uint32                 `protobuf:"varint,2,opt,name=failed,proto3" json:"failed,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *WorktreesChangesMoved) Reset() {
	*x = WorktreesChangesMoved{}
	mi := &file_bento_reports_v1_usage_proto_msgTypes[62]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *WorktreesChangesMoved) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*WorktreesChangesMoved) ProtoMessage() {}

func (x *WorktreesChangesMoved) ProtoReflect() protoreflect.Message {
	mi := &file_bento_reports_v1_usage_proto_msgTypes[62]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*WorktreesChangesMoved) Descriptor() ([]byte, []int) {
	return file_bento_reports_v1_usage_proto_rawDescGZIP(), []int{62}
}

func (x *WorktreesChangesMoved) GetOk() uint32 {
	if x != nil {
		return x.Ok
	}
	return 0
}

func (x *WorktreesChangesMoved) GetFailed() uint32 {
	if x != nil {
		return x.Failed
	}
	return 0
}

type WorktreesRemoved struct {
	state           protoimpl.MessageState `protogen:"open.v1"`
	Ok              uint32                 `protobuf:"varint,1,opt,name=ok,proto3" json:"ok,omitempty"`
	SetToWhenMerged uint32                 `protobuf:"varint,2,opt,name=set_to_when_merged,json=setToWhenMerged,proto3" json:"set_to_when_merged,omitempty"`
	Failed          uint32                 `protobuf:"varint,3,opt,name=failed,proto3" json:"failed,omitempty"`
	unknownFields   protoimpl.UnknownFields
	sizeCache       protoimpl.SizeCache
}

func (x *WorktreesRemoved) Reset() {
	*x = WorktreesRemoved{}
	mi := &file_bento_reports_v1_usage_proto_msgTypes[63]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *WorktreesRemoved) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*WorktreesRemoved) ProtoMessage() {}

func (x *WorktreesRemoved) ProtoReflect() protoreflect.Message {
	mi := &file_bento_reports_v1_usage_proto_msgTypes[63]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*WorktreesRemoved) Descriptor() ([]byte, []int) {
	return file_bento_reports_v1_usage_proto_rawDescGZIP(), []int{63}
}

func (x *WorktreesRemoved) GetOk() uint32 {
	if x != nil {
		return x.Ok
	}
	return 0
}

func (x *WorktreesRemoved) GetSetToWhenMerged() uint32 {
	if x != nil {
		return x.SetToWhenMerged
	}
	return 0
}

func (x *WorktreesRemoved) GetFailed() uint32 {
	if x != nil {
		return x.Failed
	}
	return 0
}

type WorktreesUpdateFailed struct {
	state              protoimpl.MessageState `protogen:"open.v1"`
	Conflicts          uint32                 `protobuf:"varint,1,opt,name=conflicts,proto3" json:"conflicts,omitempty"`
	NotFastForward     uint32                 `protobuf:"varint,2,opt,name=not_fast_forward,json=notFastForward,proto3" json:"not_fast_forward,omitempty"`
	UncommittedChanges uint32                 `protobuf:"varint,3,opt,name=uncommitted_changes,json=uncommittedChanges,proto3" json:"uncommitted_changes,omitempty"`
	Other              uint32                 `protobuf:"varint,4,opt,name=other,proto3" json:"other,omitempty"`
	unknownFields      protoimpl.UnknownFields
	sizeCache          protoimpl.SizeCache
}

func (x *WorktreesUpdateFailed) Reset() {
	*x = WorktreesUpdateFailed{}
	mi := &file_bento_reports_v1_usage_proto_msgTypes[64]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *WorktreesUpdateFailed) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*WorktreesUpdateFailed) ProtoMessage() {}

func (x *WorktreesUpdateFailed) ProtoReflect() protoreflect.Message {
	mi := &file_bento_reports_v1_usage_proto_msgTypes[64]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*WorktreesUpdateFailed) Descriptor() ([]byte, []int) {
	return file_bento_reports_v1_usage_proto_rawDescGZIP(), []int{64}
}

func (x *WorktreesUpdateFailed) GetConflicts() uint32 {
	if x != nil {
		return x.Conflicts
	}
	return 0
}

func (x *WorktreesUpdateFailed) GetNotFastForward() uint32 {
	if x != nil {
		return x.NotFastForward
	}
	return 0
}

func (x *WorktreesUpdateFailed) GetUncommittedChanges() uint32 {
	if x != nil {
		return x.UncommittedChanges
	}
	return 0
}

func (x *WorktreesUpdateFailed) GetOther() uint32 {
	if x != nil {
		return x.Other
	}
	return 0
}

type WorktreesMainFetchFailed struct {
	state             protoimpl.MessageState `protogen:"open.v1"`
	OriginUnreachable uint32                 `protobuf:"varint,1,opt,name=origin_unreachable,json=originUnreachable,proto3" json:"origin_unreachable,omitempty"`
	SignInRefused     uint32                 `protobuf:"varint,2,opt,name=sign_in_refused,json=signInRefused,proto3" json:"sign_in_refused,omitempty"`
	Other             uint32                 `protobuf:"varint,3,opt,name=other,proto3" json:"other,omitempty"`
	unknownFields     protoimpl.UnknownFields
	sizeCache         protoimpl.SizeCache
}

func (x *WorktreesMainFetchFailed) Reset() {
	*x = WorktreesMainFetchFailed{}
	mi := &file_bento_reports_v1_usage_proto_msgTypes[65]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *WorktreesMainFetchFailed) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*WorktreesMainFetchFailed) ProtoMessage() {}

func (x *WorktreesMainFetchFailed) ProtoReflect() protoreflect.Message {
	mi := &file_bento_reports_v1_usage_proto_msgTypes[65]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*WorktreesMainFetchFailed) Descriptor() ([]byte, []int) {
	return file_bento_reports_v1_usage_proto_rawDescGZIP(), []int{65}
}

func (x *WorktreesMainFetchFailed) GetOriginUnreachable() uint32 {
	if x != nil {
		return x.OriginUnreachable
	}
	return 0
}

func (x *WorktreesMainFetchFailed) GetSignInRefused() uint32 {
	if x != nil {
		return x.SignInRefused
	}
	return 0
}

func (x *WorktreesMainFetchFailed) GetOther() uint32 {
	if x != nil {
		return x.Other
	}
	return 0
}

type WorktreesBranchPull struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	Ok            uint32                 `protobuf:"varint,1,opt,name=ok,proto3" json:"ok,omitempty"`
	Failed        uint32                 `protobuf:"varint,2,opt,name=failed,proto3" json:"failed,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *WorktreesBranchPull) Reset() {
	*x = WorktreesBranchPull{}
	mi := &file_bento_reports_v1_usage_proto_msgTypes[66]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *WorktreesBranchPull) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*WorktreesBranchPull) ProtoMessage() {}

func (x *WorktreesBranchPull) ProtoReflect() protoreflect.Message {
	mi := &file_bento_reports_v1_usage_proto_msgTypes[66]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*WorktreesBranchPull) Descriptor() ([]byte, []int) {
	return file_bento_reports_v1_usage_proto_rawDescGZIP(), []int{66}
}

func (x *WorktreesBranchPull) GetOk() uint32 {
	if x != nil {
		return x.Ok
	}
	return 0
}

func (x *WorktreesBranchPull) GetFailed() uint32 {
	if x != nil {
		return x.Failed
	}
	return 0
}

type WorktreesCreated struct {
	state            protoimpl.MessageState `protogen:"open.v1"`
	NewWorktreeSheet uint32                 `protobuf:"varint,1,opt,name=new_worktree_sheet,json=newWorktreeSheet,proto3" json:"new_worktree_sheet,omitempty"`
	SpacesWindow     uint32                 `protobuf:"varint,2,opt,name=spaces_window,json=spacesWindow,proto3" json:"spaces_window,omitempty"`
	ToolCall         uint32                 `protobuf:"varint,3,opt,name=tool_call,json=toolCall,proto3" json:"tool_call,omitempty"`
	unknownFields    protoimpl.UnknownFields
	sizeCache        protoimpl.SizeCache
}

func (x *WorktreesCreated) Reset() {
	*x = WorktreesCreated{}
	mi := &file_bento_reports_v1_usage_proto_msgTypes[67]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *WorktreesCreated) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*WorktreesCreated) ProtoMessage() {}

func (x *WorktreesCreated) ProtoReflect() protoreflect.Message {
	mi := &file_bento_reports_v1_usage_proto_msgTypes[67]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*WorktreesCreated) Descriptor() ([]byte, []int) {
	return file_bento_reports_v1_usage_proto_rawDescGZIP(), []int{67}
}

func (x *WorktreesCreated) GetNewWorktreeSheet() uint32 {
	if x != nil {
		return x.NewWorktreeSheet
	}
	return 0
}

func (x *WorktreesCreated) GetSpacesWindow() uint32 {
	if x != nil {
		return x.SpacesWindow
	}
	return 0
}

func (x *WorktreesCreated) GetToolCall() uint32 {
	if x != nil {
		return x.ToolCall
	}
	return 0
}

type WorktreesUpdatedFromMain struct {
	state          protoimpl.MessageState `protogen:"open.v1"`
	Merge          uint32                 `protobuf:"varint,1,opt,name=merge,proto3" json:"merge,omitempty"`
	Rebase         uint32                 `protobuf:"varint,2,opt,name=rebase,proto3" json:"rebase,omitempty"`
	FastForward    uint32                 `protobuf:"varint,3,opt,name=fast_forward,json=fastForward,proto3" json:"fast_forward,omitempty"`
	MergeWithAgent uint32                 `protobuf:"varint,4,opt,name=merge_with_agent,json=mergeWithAgent,proto3" json:"merge_with_agent,omitempty"`
	unknownFields  protoimpl.UnknownFields
	sizeCache      protoimpl.SizeCache
}

func (x *WorktreesUpdatedFromMain) Reset() {
	*x = WorktreesUpdatedFromMain{}
	mi := &file_bento_reports_v1_usage_proto_msgTypes[68]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *WorktreesUpdatedFromMain) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*WorktreesUpdatedFromMain) ProtoMessage() {}

func (x *WorktreesUpdatedFromMain) ProtoReflect() protoreflect.Message {
	mi := &file_bento_reports_v1_usage_proto_msgTypes[68]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*WorktreesUpdatedFromMain) Descriptor() ([]byte, []int) {
	return file_bento_reports_v1_usage_proto_rawDescGZIP(), []int{68}
}

func (x *WorktreesUpdatedFromMain) GetMerge() uint32 {
	if x != nil {
		return x.Merge
	}
	return 0
}

func (x *WorktreesUpdatedFromMain) GetRebase() uint32 {
	if x != nil {
		return x.Rebase
	}
	return 0
}

func (x *WorktreesUpdatedFromMain) GetFastForward() uint32 {
	if x != nil {
		return x.FastForward
	}
	return 0
}

func (x *WorktreesUpdatedFromMain) GetMergeWithAgent() uint32 {
	if x != nil {
		return x.MergeWithAgent
	}
	return 0
}

type WorktreesRun struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	Started       uint32                 `protobuf:"varint,1,opt,name=started,proto3" json:"started,omitempty"`
	Stopped       uint32                 `protobuf:"varint,2,opt,name=stopped,proto3" json:"stopped,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *WorktreesRun) Reset() {
	*x = WorktreesRun{}
	mi := &file_bento_reports_v1_usage_proto_msgTypes[69]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *WorktreesRun) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*WorktreesRun) ProtoMessage() {}

func (x *WorktreesRun) ProtoReflect() protoreflect.Message {
	mi := &file_bento_reports_v1_usage_proto_msgTypes[69]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*WorktreesRun) Descriptor() ([]byte, []int) {
	return file_bento_reports_v1_usage_proto_rawDescGZIP(), []int{69}
}

func (x *WorktreesRun) GetStarted() uint32 {
	if x != nil {
		return x.Started
	}
	return 0
}

func (x *WorktreesRun) GetStopped() uint32 {
	if x != nil {
		return x.Stopped
	}
	return 0
}

type ShippingUsage struct {
	state             protoimpl.MessageState    `protogen:"open.v1"`
	CommittedFrom     *ShippingCommitted        `protobuf:"bytes,1,opt,name=committed_from,json=committedFrom,proto3" json:"committed_from,omitempty"`
	CommitFailed      *ShippingCommitFailed     `protobuf:"bytes,2,opt,name=commit_failed,json=commitFailed,proto3" json:"commit_failed,omitempty"`
	Pushed            uint32                    `protobuf:"varint,3,opt,name=pushed,proto3" json:"pushed,omitempty"`
	PushFailed        *ShippingPushFailed       `protobuf:"bytes,4,opt,name=push_failed,json=pushFailed,proto3" json:"push_failed,omitempty"`
	CommitsRewritten  *ShippingCommitsRewritten `protobuf:"bytes,5,opt,name=commits_rewritten,json=commitsRewritten,proto3" json:"commits_rewritten,omitempty"`
	ChangesRolledBack *ShippingRolledBack       `protobuf:"bytes,6,opt,name=changes_rolled_back,json=changesRolledBack,proto3" json:"changes_rolled_back,omitempty"`
	CommitWindowFiles *ShippingFiles            `protobuf:"bytes,7,opt,name=commit_window_files,json=commitWindowFiles,proto3" json:"commit_window_files,omitempty"`
	Ship              *ShippingShip             `protobuf:"bytes,8,opt,name=ship,proto3" json:"ship,omitempty"`
	StepRefused       *ShippingStepRefused      `protobuf:"bytes,9,opt,name=step_refused,json=stepRefused,proto3" json:"step_refused,omitempty"`
	TurnBar           *ShippingTurnBar          `protobuf:"bytes,10,opt,name=turn_bar,json=turnBar,proto3" json:"turn_bar,omitempty"`
	unknownFields     protoimpl.UnknownFields
	sizeCache         protoimpl.SizeCache
}

func (x *ShippingUsage) Reset() {
	*x = ShippingUsage{}
	mi := &file_bento_reports_v1_usage_proto_msgTypes[70]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *ShippingUsage) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*ShippingUsage) ProtoMessage() {}

func (x *ShippingUsage) ProtoReflect() protoreflect.Message {
	mi := &file_bento_reports_v1_usage_proto_msgTypes[70]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*ShippingUsage) Descriptor() ([]byte, []int) {
	return file_bento_reports_v1_usage_proto_rawDescGZIP(), []int{70}
}

func (x *ShippingUsage) GetCommittedFrom() *ShippingCommitted {
	if x != nil {
		return x.CommittedFrom
	}
	return nil
}

func (x *ShippingUsage) GetCommitFailed() *ShippingCommitFailed {
	if x != nil {
		return x.CommitFailed
	}
	return nil
}

func (x *ShippingUsage) GetPushed() uint32 {
	if x != nil {
		return x.Pushed
	}
	return 0
}

func (x *ShippingUsage) GetPushFailed() *ShippingPushFailed {
	if x != nil {
		return x.PushFailed
	}
	return nil
}

func (x *ShippingUsage) GetCommitsRewritten() *ShippingCommitsRewritten {
	if x != nil {
		return x.CommitsRewritten
	}
	return nil
}

func (x *ShippingUsage) GetChangesRolledBack() *ShippingRolledBack {
	if x != nil {
		return x.ChangesRolledBack
	}
	return nil
}

func (x *ShippingUsage) GetCommitWindowFiles() *ShippingFiles {
	if x != nil {
		return x.CommitWindowFiles
	}
	return nil
}

func (x *ShippingUsage) GetShip() *ShippingShip {
	if x != nil {
		return x.Ship
	}
	return nil
}

func (x *ShippingUsage) GetStepRefused() *ShippingStepRefused {
	if x != nil {
		return x.StepRefused
	}
	return nil
}

func (x *ShippingUsage) GetTurnBar() *ShippingTurnBar {
	if x != nil {
		return x.TurnBar
	}
	return nil
}

type ShippingTurnBar struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	Shown         uint32                 `protobuf:"varint,1,opt,name=shown,proto3" json:"shown,omitempty"`
	ShowChanges   uint32                 `protobuf:"varint,2,opt,name=show_changes,json=showChanges,proto3" json:"show_changes,omitempty"`
	Ship          uint32                 `protobuf:"varint,3,opt,name=ship,proto3" json:"ship,omitempty"`
	AskAgent      uint32                 `protobuf:"varint,4,opt,name=ask_agent,json=askAgent,proto3" json:"ask_agent,omitempty"`
	Closed        uint32                 `protobuf:"varint,5,opt,name=closed,proto3" json:"closed,omitempty"`
	HowItWorks    uint32                 `protobuf:"varint,6,opt,name=how_it_works,json=howItWorks,proto3" json:"how_it_works,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *ShippingTurnBar) Reset() {
	*x = ShippingTurnBar{}
	mi := &file_bento_reports_v1_usage_proto_msgTypes[71]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *ShippingTurnBar) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*ShippingTurnBar) ProtoMessage() {}

func (x *ShippingTurnBar) ProtoReflect() protoreflect.Message {
	mi := &file_bento_reports_v1_usage_proto_msgTypes[71]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*ShippingTurnBar) Descriptor() ([]byte, []int) {
	return file_bento_reports_v1_usage_proto_rawDescGZIP(), []int{71}
}

func (x *ShippingTurnBar) GetShown() uint32 {
	if x != nil {
		return x.Shown
	}
	return 0
}

func (x *ShippingTurnBar) GetShowChanges() uint32 {
	if x != nil {
		return x.ShowChanges
	}
	return 0
}

func (x *ShippingTurnBar) GetShip() uint32 {
	if x != nil {
		return x.Ship
	}
	return 0
}

func (x *ShippingTurnBar) GetAskAgent() uint32 {
	if x != nil {
		return x.AskAgent
	}
	return 0
}

func (x *ShippingTurnBar) GetClosed() uint32 {
	if x != nil {
		return x.Closed
	}
	return 0
}

func (x *ShippingTurnBar) GetHowItWorks() uint32 {
	if x != nil {
		return x.HowItWorks
	}
	return 0
}

type ShippingStepRefused struct {
	state                  protoimpl.MessageState `protogen:"open.v1"`
	NoRemote               uint32                 `protobuf:"varint,1,opt,name=no_remote,json=noRemote,proto3" json:"no_remote,omitempty"`
	UnknownRemote          uint32                 `protobuf:"varint,2,opt,name=unknown_remote,json=unknownRemote,proto3" json:"unknown_remote,omitempty"`
	UsersShipOpen          uint32                 `protobuf:"varint,3,opt,name=users_ship_open,json=usersShipOpen,proto3" json:"users_ship_open,omitempty"`
	OtherAgentsCardOpen    uint32                 `protobuf:"varint,4,opt,name=other_agents_card_open,json=otherAgentsCardOpen,proto3" json:"other_agents_card_open,omitempty"`
	CardHoldsOtherWorktree uint32                 `protobuf:"varint,5,opt,name=card_holds_other_worktree,json=cardHoldsOtherWorktree,proto3" json:"card_holds_other_worktree,omitempty"`
	unknownFields          protoimpl.UnknownFields
	sizeCache              protoimpl.SizeCache
}

func (x *ShippingStepRefused) Reset() {
	*x = ShippingStepRefused{}
	mi := &file_bento_reports_v1_usage_proto_msgTypes[72]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *ShippingStepRefused) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*ShippingStepRefused) ProtoMessage() {}

func (x *ShippingStepRefused) ProtoReflect() protoreflect.Message {
	mi := &file_bento_reports_v1_usage_proto_msgTypes[72]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*ShippingStepRefused) Descriptor() ([]byte, []int) {
	return file_bento_reports_v1_usage_proto_rawDescGZIP(), []int{72}
}

func (x *ShippingStepRefused) GetNoRemote() uint32 {
	if x != nil {
		return x.NoRemote
	}
	return 0
}

func (x *ShippingStepRefused) GetUnknownRemote() uint32 {
	if x != nil {
		return x.UnknownRemote
	}
	return 0
}

func (x *ShippingStepRefused) GetUsersShipOpen() uint32 {
	if x != nil {
		return x.UsersShipOpen
	}
	return 0
}

func (x *ShippingStepRefused) GetOtherAgentsCardOpen() uint32 {
	if x != nil {
		return x.OtherAgentsCardOpen
	}
	return 0
}

func (x *ShippingStepRefused) GetCardHoldsOtherWorktree() uint32 {
	if x != nil {
		return x.CardHoldsOtherWorktree
	}
	return 0
}

type ShippingCommitted struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	CommitWindow  uint32                 `protobuf:"varint,1,opt,name=commit_window,json=commitWindow,proto3" json:"commit_window,omitempty"`
	ShipCard      uint32                 `protobuf:"varint,2,opt,name=ship_card,json=shipCard,proto3" json:"ship_card,omitempty"`
	ApprovalCard  uint32                 `protobuf:"varint,3,opt,name=approval_card,json=approvalCard,proto3" json:"approval_card,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *ShippingCommitted) Reset() {
	*x = ShippingCommitted{}
	mi := &file_bento_reports_v1_usage_proto_msgTypes[73]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *ShippingCommitted) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*ShippingCommitted) ProtoMessage() {}

func (x *ShippingCommitted) ProtoReflect() protoreflect.Message {
	mi := &file_bento_reports_v1_usage_proto_msgTypes[73]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*ShippingCommitted) Descriptor() ([]byte, []int) {
	return file_bento_reports_v1_usage_proto_rawDescGZIP(), []int{73}
}

func (x *ShippingCommitted) GetCommitWindow() uint32 {
	if x != nil {
		return x.CommitWindow
	}
	return 0
}

func (x *ShippingCommitted) GetShipCard() uint32 {
	if x != nil {
		return x.ShipCard
	}
	return 0
}

func (x *ShippingCommitted) GetApprovalCard() uint32 {
	if x != nil {
		return x.ApprovalCard
	}
	return 0
}

type ShippingCommitFailed struct {
	state             protoimpl.MessageState `protogen:"open.v1"`
	NoMessage         uint32                 `protobuf:"varint,1,opt,name=no_message,json=noMessage,proto3" json:"no_message,omitempty"`
	FilesChangedSince uint32                 `protobuf:"varint,2,opt,name=files_changed_since,json=filesChangedSince,proto3" json:"files_changed_since,omitempty"`
	HookRefused       uint32                 `protobuf:"varint,3,opt,name=hook_refused,json=hookRefused,proto3" json:"hook_refused,omitempty"`
	SigningFailed     uint32                 `protobuf:"varint,4,opt,name=signing_failed,json=signingFailed,proto3" json:"signing_failed,omitempty"`
	Other             uint32                 `protobuf:"varint,5,opt,name=other,proto3" json:"other,omitempty"`
	unknownFields     protoimpl.UnknownFields
	sizeCache         protoimpl.SizeCache
}

func (x *ShippingCommitFailed) Reset() {
	*x = ShippingCommitFailed{}
	mi := &file_bento_reports_v1_usage_proto_msgTypes[74]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *ShippingCommitFailed) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*ShippingCommitFailed) ProtoMessage() {}

func (x *ShippingCommitFailed) ProtoReflect() protoreflect.Message {
	mi := &file_bento_reports_v1_usage_proto_msgTypes[74]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*ShippingCommitFailed) Descriptor() ([]byte, []int) {
	return file_bento_reports_v1_usage_proto_rawDescGZIP(), []int{74}
}

func (x *ShippingCommitFailed) GetNoMessage() uint32 {
	if x != nil {
		return x.NoMessage
	}
	return 0
}

func (x *ShippingCommitFailed) GetFilesChangedSince() uint32 {
	if x != nil {
		return x.FilesChangedSince
	}
	return 0
}

func (x *ShippingCommitFailed) GetHookRefused() uint32 {
	if x != nil {
		return x.HookRefused
	}
	return 0
}

func (x *ShippingCommitFailed) GetSigningFailed() uint32 {
	if x != nil {
		return x.SigningFailed
	}
	return 0
}

func (x *ShippingCommitFailed) GetOther() uint32 {
	if x != nil {
		return x.Other
	}
	return 0
}

type ShippingPushFailed struct {
	state               protoimpl.MessageState `protogen:"open.v1"`
	BranchMovedOnOrigin uint32                 `protobuf:"varint,1,opt,name=branch_moved_on_origin,json=branchMovedOnOrigin,proto3" json:"branch_moved_on_origin,omitempty"`
	LeaseStale          uint32                 `protobuf:"varint,2,opt,name=lease_stale,json=leaseStale,proto3" json:"lease_stale,omitempty"`
	ProtectedBranch     uint32                 `protobuf:"varint,3,opt,name=protected_branch,json=protectedBranch,proto3" json:"protected_branch,omitempty"`
	SecretFound         uint32                 `protobuf:"varint,4,opt,name=secret_found,json=secretFound,proto3" json:"secret_found,omitempty"`
	PrePushHookRefused  uint32                 `protobuf:"varint,5,opt,name=pre_push_hook_refused,json=prePushHookRefused,proto3" json:"pre_push_hook_refused,omitempty"`
	SignInRefused       uint32                 `protobuf:"varint,6,opt,name=sign_in_refused,json=signInRefused,proto3" json:"sign_in_refused,omitempty"`
	AlreadyPushing      uint32                 `protobuf:"varint,7,opt,name=already_pushing,json=alreadyPushing,proto3" json:"already_pushing,omitempty"`
	Other               uint32                 `protobuf:"varint,8,opt,name=other,proto3" json:"other,omitempty"`
	unknownFields       protoimpl.UnknownFields
	sizeCache           protoimpl.SizeCache
}

func (x *ShippingPushFailed) Reset() {
	*x = ShippingPushFailed{}
	mi := &file_bento_reports_v1_usage_proto_msgTypes[75]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *ShippingPushFailed) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*ShippingPushFailed) ProtoMessage() {}

func (x *ShippingPushFailed) ProtoReflect() protoreflect.Message {
	mi := &file_bento_reports_v1_usage_proto_msgTypes[75]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*ShippingPushFailed) Descriptor() ([]byte, []int) {
	return file_bento_reports_v1_usage_proto_rawDescGZIP(), []int{75}
}

func (x *ShippingPushFailed) GetBranchMovedOnOrigin() uint32 {
	if x != nil {
		return x.BranchMovedOnOrigin
	}
	return 0
}

func (x *ShippingPushFailed) GetLeaseStale() uint32 {
	if x != nil {
		return x.LeaseStale
	}
	return 0
}

func (x *ShippingPushFailed) GetProtectedBranch() uint32 {
	if x != nil {
		return x.ProtectedBranch
	}
	return 0
}

func (x *ShippingPushFailed) GetSecretFound() uint32 {
	if x != nil {
		return x.SecretFound
	}
	return 0
}

func (x *ShippingPushFailed) GetPrePushHookRefused() uint32 {
	if x != nil {
		return x.PrePushHookRefused
	}
	return 0
}

func (x *ShippingPushFailed) GetSignInRefused() uint32 {
	if x != nil {
		return x.SignInRefused
	}
	return 0
}

func (x *ShippingPushFailed) GetAlreadyPushing() uint32 {
	if x != nil {
		return x.AlreadyPushing
	}
	return 0
}

func (x *ShippingPushFailed) GetOther() uint32 {
	if x != nil {
		return x.Other
	}
	return 0
}

type ShippingCommitsRewritten struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	Ok            uint32                 `protobuf:"varint,1,opt,name=ok,proto3" json:"ok,omitempty"`
	Failed        uint32                 `protobuf:"varint,2,opt,name=failed,proto3" json:"failed,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *ShippingCommitsRewritten) Reset() {
	*x = ShippingCommitsRewritten{}
	mi := &file_bento_reports_v1_usage_proto_msgTypes[76]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *ShippingCommitsRewritten) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*ShippingCommitsRewritten) ProtoMessage() {}

func (x *ShippingCommitsRewritten) ProtoReflect() protoreflect.Message {
	mi := &file_bento_reports_v1_usage_proto_msgTypes[76]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*ShippingCommitsRewritten) Descriptor() ([]byte, []int) {
	return file_bento_reports_v1_usage_proto_rawDescGZIP(), []int{76}
}

func (x *ShippingCommitsRewritten) GetOk() uint32 {
	if x != nil {
		return x.Ok
	}
	return 0
}

func (x *ShippingCommitsRewritten) GetFailed() uint32 {
	if x != nil {
		return x.Failed
	}
	return 0
}

type ShippingRolledBack struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	Ok            uint32                 `protobuf:"varint,1,opt,name=ok,proto3" json:"ok,omitempty"`
	Failed        uint32                 `protobuf:"varint,2,opt,name=failed,proto3" json:"failed,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *ShippingRolledBack) Reset() {
	*x = ShippingRolledBack{}
	mi := &file_bento_reports_v1_usage_proto_msgTypes[77]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *ShippingRolledBack) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*ShippingRolledBack) ProtoMessage() {}

func (x *ShippingRolledBack) ProtoReflect() protoreflect.Message {
	mi := &file_bento_reports_v1_usage_proto_msgTypes[77]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*ShippingRolledBack) Descriptor() ([]byte, []int) {
	return file_bento_reports_v1_usage_proto_rawDescGZIP(), []int{77}
}

func (x *ShippingRolledBack) GetOk() uint32 {
	if x != nil {
		return x.Ok
	}
	return 0
}

func (x *ShippingRolledBack) GetFailed() uint32 {
	if x != nil {
		return x.Failed
	}
	return 0
}

type ShippingFiles struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	AddedToGit    uint32                 `protobuf:"varint,1,opt,name=added_to_git,json=addedToGit,proto3" json:"added_to_git,omitempty"`
	Ignored       uint32                 `protobuf:"varint,2,opt,name=ignored,proto3" json:"ignored,omitempty"`
	KeptOnDisk    uint32                 `protobuf:"varint,3,opt,name=kept_on_disk,json=keptOnDisk,proto3" json:"kept_on_disk,omitempty"`
	Deleted       uint32                 `protobuf:"varint,4,opt,name=deleted,proto3" json:"deleted,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *ShippingFiles) Reset() {
	*x = ShippingFiles{}
	mi := &file_bento_reports_v1_usage_proto_msgTypes[78]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *ShippingFiles) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*ShippingFiles) ProtoMessage() {}

func (x *ShippingFiles) ProtoReflect() protoreflect.Message {
	mi := &file_bento_reports_v1_usage_proto_msgTypes[78]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*ShippingFiles) Descriptor() ([]byte, []int) {
	return file_bento_reports_v1_usage_proto_rawDescGZIP(), []int{78}
}

func (x *ShippingFiles) GetAddedToGit() uint32 {
	if x != nil {
		return x.AddedToGit
	}
	return 0
}

func (x *ShippingFiles) GetIgnored() uint32 {
	if x != nil {
		return x.Ignored
	}
	return 0
}

func (x *ShippingFiles) GetKeptOnDisk() uint32 {
	if x != nil {
		return x.KeptOnDisk
	}
	return 0
}

func (x *ShippingFiles) GetDeleted() uint32 {
	if x != nil {
		return x.Deleted
	}
	return 0
}

type ShippingShip struct {
	state            protoimpl.MessageState `protogen:"open.v1"`
	Opened           uint32                 `protobuf:"varint,1,opt,name=opened,proto3" json:"opened,omitempty"`
	AgentAsked       uint32                 `protobuf:"varint,2,opt,name=agent_asked,json=agentAsked,proto3" json:"agent_asked,omitempty"`
	NotesSentToAgent uint32                 `protobuf:"varint,3,opt,name=notes_sent_to_agent,json=notesSentToAgent,proto3" json:"notes_sent_to_agent,omitempty"`
	CommitReworded   uint32                 `protobuf:"varint,4,opt,name=commit_reworded,json=commitReworded,proto3" json:"commit_reworded,omitempty"`
	CommitUndone     uint32                 `protobuf:"varint,5,opt,name=commit_undone,json=commitUndone,proto3" json:"commit_undone,omitempty"`
	unknownFields    protoimpl.UnknownFields
	sizeCache        protoimpl.SizeCache
}

func (x *ShippingShip) Reset() {
	*x = ShippingShip{}
	mi := &file_bento_reports_v1_usage_proto_msgTypes[79]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *ShippingShip) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*ShippingShip) ProtoMessage() {}

func (x *ShippingShip) ProtoReflect() protoreflect.Message {
	mi := &file_bento_reports_v1_usage_proto_msgTypes[79]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*ShippingShip) Descriptor() ([]byte, []int) {
	return file_bento_reports_v1_usage_proto_rawDescGZIP(), []int{79}
}

func (x *ShippingShip) GetOpened() uint32 {
	if x != nil {
		return x.Opened
	}
	return 0
}

func (x *ShippingShip) GetAgentAsked() uint32 {
	if x != nil {
		return x.AgentAsked
	}
	return 0
}

func (x *ShippingShip) GetNotesSentToAgent() uint32 {
	if x != nil {
		return x.NotesSentToAgent
	}
	return 0
}

func (x *ShippingShip) GetCommitReworded() uint32 {
	if x != nil {
		return x.CommitReworded
	}
	return 0
}

func (x *ShippingShip) GetCommitUndone() uint32 {
	if x != nil {
		return x.CommitUndone
	}
	return 0
}

type ApprovalsUsage struct {
	state              protoimpl.MessageState `protogen:"open.v1"`
	Permissions        *ApprovalsPermissions  `protobuf:"bytes,1,opt,name=permissions,proto3" json:"permissions,omitempty"`
	Cards              *ApprovalsCards        `protobuf:"bytes,2,opt,name=cards,proto3" json:"cards,omitempty"`
	CardRowsProposed   *ApprovalsProposed     `protobuf:"bytes,3,opt,name=card_rows_proposed,json=cardRowsProposed,proto3" json:"card_rows_proposed,omitempty"`
	AgentRequested     *ApprovalsRequested    `protobuf:"bytes,4,opt,name=agent_requested,json=agentRequested,proto3" json:"agent_requested,omitempty"`
	ReviewRulesChanged uint32                 `protobuf:"varint,5,opt,name=review_rules_changed,json=reviewRulesChanged,proto3" json:"review_rules_changed,omitempty"`
	unknownFields      protoimpl.UnknownFields
	sizeCache          protoimpl.SizeCache
}

func (x *ApprovalsUsage) Reset() {
	*x = ApprovalsUsage{}
	mi := &file_bento_reports_v1_usage_proto_msgTypes[80]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *ApprovalsUsage) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*ApprovalsUsage) ProtoMessage() {}

func (x *ApprovalsUsage) ProtoReflect() protoreflect.Message {
	mi := &file_bento_reports_v1_usage_proto_msgTypes[80]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*ApprovalsUsage) Descriptor() ([]byte, []int) {
	return file_bento_reports_v1_usage_proto_rawDescGZIP(), []int{80}
}

func (x *ApprovalsUsage) GetPermissions() *ApprovalsPermissions {
	if x != nil {
		return x.Permissions
	}
	return nil
}

func (x *ApprovalsUsage) GetCards() *ApprovalsCards {
	if x != nil {
		return x.Cards
	}
	return nil
}

func (x *ApprovalsUsage) GetCardRowsProposed() *ApprovalsProposed {
	if x != nil {
		return x.CardRowsProposed
	}
	return nil
}

func (x *ApprovalsUsage) GetAgentRequested() *ApprovalsRequested {
	if x != nil {
		return x.AgentRequested
	}
	return nil
}

func (x *ApprovalsUsage) GetReviewRulesChanged() uint32 {
	if x != nil {
		return x.ReviewRulesChanged
	}
	return 0
}

type ApprovalsPermissions struct {
	state         protoimpl.MessageState       `protogen:"open.v1"`
	Allowed       *ApprovalsPermissionsAllowed `protobuf:"bytes,1,opt,name=allowed,proto3" json:"allowed,omitempty"`
	Denied        *ApprovalsPermissionsDenied  `protobuf:"bytes,2,opt,name=denied,proto3" json:"denied,omitempty"`
	TakenBack     uint32                       `protobuf:"varint,3,opt,name=taken_back,json=takenBack,proto3" json:"taken_back,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *ApprovalsPermissions) Reset() {
	*x = ApprovalsPermissions{}
	mi := &file_bento_reports_v1_usage_proto_msgTypes[81]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *ApprovalsPermissions) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*ApprovalsPermissions) ProtoMessage() {}

func (x *ApprovalsPermissions) ProtoReflect() protoreflect.Message {
	mi := &file_bento_reports_v1_usage_proto_msgTypes[81]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*ApprovalsPermissions) Descriptor() ([]byte, []int) {
	return file_bento_reports_v1_usage_proto_rawDescGZIP(), []int{81}
}

func (x *ApprovalsPermissions) GetAllowed() *ApprovalsPermissionsAllowed {
	if x != nil {
		return x.Allowed
	}
	return nil
}

func (x *ApprovalsPermissions) GetDenied() *ApprovalsPermissionsDenied {
	if x != nil {
		return x.Denied
	}
	return nil
}

func (x *ApprovalsPermissions) GetTakenBack() uint32 {
	if x != nil {
		return x.TakenBack
	}
	return 0
}

type ApprovalsPermissionsAllowed struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	BentoTool     uint32                 `protobuf:"varint,1,opt,name=bento_tool,json=bentoTool,proto3" json:"bento_tool,omitempty"`
	OtherMcpTool  uint32                 `protobuf:"varint,2,opt,name=other_mcp_tool,json=otherMcpTool,proto3" json:"other_mcp_tool,omitempty"`
	Folder        uint32                 `protobuf:"varint,3,opt,name=folder,proto3" json:"folder,omitempty"`
	Script        uint32                 `protobuf:"varint,4,opt,name=script,proto3" json:"script,omitempty"`
	NewMcpServer  uint32                 `protobuf:"varint,5,opt,name=new_mcp_server,json=newMcpServer,proto3" json:"new_mcp_server,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *ApprovalsPermissionsAllowed) Reset() {
	*x = ApprovalsPermissionsAllowed{}
	mi := &file_bento_reports_v1_usage_proto_msgTypes[82]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *ApprovalsPermissionsAllowed) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*ApprovalsPermissionsAllowed) ProtoMessage() {}

func (x *ApprovalsPermissionsAllowed) ProtoReflect() protoreflect.Message {
	mi := &file_bento_reports_v1_usage_proto_msgTypes[82]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*ApprovalsPermissionsAllowed) Descriptor() ([]byte, []int) {
	return file_bento_reports_v1_usage_proto_rawDescGZIP(), []int{82}
}

func (x *ApprovalsPermissionsAllowed) GetBentoTool() uint32 {
	if x != nil {
		return x.BentoTool
	}
	return 0
}

func (x *ApprovalsPermissionsAllowed) GetOtherMcpTool() uint32 {
	if x != nil {
		return x.OtherMcpTool
	}
	return 0
}

func (x *ApprovalsPermissionsAllowed) GetFolder() uint32 {
	if x != nil {
		return x.Folder
	}
	return 0
}

func (x *ApprovalsPermissionsAllowed) GetScript() uint32 {
	if x != nil {
		return x.Script
	}
	return 0
}

func (x *ApprovalsPermissionsAllowed) GetNewMcpServer() uint32 {
	if x != nil {
		return x.NewMcpServer
	}
	return 0
}

type ApprovalsPermissionsDenied struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	BentoTool     uint32                 `protobuf:"varint,1,opt,name=bento_tool,json=bentoTool,proto3" json:"bento_tool,omitempty"`
	OtherMcpTool  uint32                 `protobuf:"varint,2,opt,name=other_mcp_tool,json=otherMcpTool,proto3" json:"other_mcp_tool,omitempty"`
	Folder        uint32                 `protobuf:"varint,3,opt,name=folder,proto3" json:"folder,omitempty"`
	Script        uint32                 `protobuf:"varint,4,opt,name=script,proto3" json:"script,omitempty"`
	NewMcpServer  uint32                 `protobuf:"varint,5,opt,name=new_mcp_server,json=newMcpServer,proto3" json:"new_mcp_server,omitempty"`
	NeverAgain    uint32                 `protobuf:"varint,7,opt,name=never_again,json=neverAgain,proto3" json:"never_again,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *ApprovalsPermissionsDenied) Reset() {
	*x = ApprovalsPermissionsDenied{}
	mi := &file_bento_reports_v1_usage_proto_msgTypes[83]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *ApprovalsPermissionsDenied) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*ApprovalsPermissionsDenied) ProtoMessage() {}

func (x *ApprovalsPermissionsDenied) ProtoReflect() protoreflect.Message {
	mi := &file_bento_reports_v1_usage_proto_msgTypes[83]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*ApprovalsPermissionsDenied) Descriptor() ([]byte, []int) {
	return file_bento_reports_v1_usage_proto_rawDescGZIP(), []int{83}
}

func (x *ApprovalsPermissionsDenied) GetBentoTool() uint32 {
	if x != nil {
		return x.BentoTool
	}
	return 0
}

func (x *ApprovalsPermissionsDenied) GetOtherMcpTool() uint32 {
	if x != nil {
		return x.OtherMcpTool
	}
	return 0
}

func (x *ApprovalsPermissionsDenied) GetFolder() uint32 {
	if x != nil {
		return x.Folder
	}
	return 0
}

func (x *ApprovalsPermissionsDenied) GetScript() uint32 {
	if x != nil {
		return x.Script
	}
	return 0
}

func (x *ApprovalsPermissionsDenied) GetNewMcpServer() uint32 {
	if x != nil {
		return x.NewMcpServer
	}
	return 0
}

func (x *ApprovalsPermissionsDenied) GetNeverAgain() uint32 {
	if x != nil {
		return x.NeverAgain
	}
	return 0
}

type ApprovalsCards struct {
	state              protoimpl.MessageState `protogen:"open.v1"`
	Proposed           uint32                 `protobuf:"varint,1,opt,name=proposed,proto3" json:"proposed,omitempty"`
	Approved           uint32                 `protobuf:"varint,2,opt,name=approved,proto3" json:"approved,omitempty"`
	Declined           uint32                 `protobuf:"varint,3,opt,name=declined,proto3" json:"declined,omitempty"`
	Withdrawn          uint32                 `protobuf:"varint,4,opt,name=withdrawn,proto3" json:"withdrawn,omitempty"`
	ReviewedInSettings uint32                 `protobuf:"varint,5,opt,name=reviewed_in_settings,json=reviewedInSettings,proto3" json:"reviewed_in_settings,omitempty"`
	unknownFields      protoimpl.UnknownFields
	sizeCache          protoimpl.SizeCache
}

func (x *ApprovalsCards) Reset() {
	*x = ApprovalsCards{}
	mi := &file_bento_reports_v1_usage_proto_msgTypes[84]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *ApprovalsCards) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*ApprovalsCards) ProtoMessage() {}

func (x *ApprovalsCards) ProtoReflect() protoreflect.Message {
	mi := &file_bento_reports_v1_usage_proto_msgTypes[84]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*ApprovalsCards) Descriptor() ([]byte, []int) {
	return file_bento_reports_v1_usage_proto_rawDescGZIP(), []int{84}
}

func (x *ApprovalsCards) GetProposed() uint32 {
	if x != nil {
		return x.Proposed
	}
	return 0
}

func (x *ApprovalsCards) GetApproved() uint32 {
	if x != nil {
		return x.Approved
	}
	return 0
}

func (x *ApprovalsCards) GetDeclined() uint32 {
	if x != nil {
		return x.Declined
	}
	return 0
}

func (x *ApprovalsCards) GetWithdrawn() uint32 {
	if x != nil {
		return x.Withdrawn
	}
	return 0
}

func (x *ApprovalsCards) GetReviewedInSettings() uint32 {
	if x != nil {
		return x.ReviewedInSettings
	}
	return 0
}

type ApprovalsProposed struct {
	state          protoimpl.MessageState `protogen:"open.v1"`
	PermissionRule uint32                 `protobuf:"varint,1,opt,name=permission_rule,json=permissionRule,proto3" json:"permission_rule,omitempty"`
	SandboxTools   uint32                 `protobuf:"varint,2,opt,name=sandbox_tools,json=sandboxTools,proto3" json:"sandbox_tools,omitempty"`
	SettingsChange uint32                 `protobuf:"varint,3,opt,name=settings_change,json=settingsChange,proto3" json:"settings_change,omitempty"`
	unknownFields  protoimpl.UnknownFields
	sizeCache      protoimpl.SizeCache
}

func (x *ApprovalsProposed) Reset() {
	*x = ApprovalsProposed{}
	mi := &file_bento_reports_v1_usage_proto_msgTypes[85]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *ApprovalsProposed) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*ApprovalsProposed) ProtoMessage() {}

func (x *ApprovalsProposed) ProtoReflect() protoreflect.Message {
	mi := &file_bento_reports_v1_usage_proto_msgTypes[85]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*ApprovalsProposed) Descriptor() ([]byte, []int) {
	return file_bento_reports_v1_usage_proto_rawDescGZIP(), []int{85}
}

func (x *ApprovalsProposed) GetPermissionRule() uint32 {
	if x != nil {
		return x.PermissionRule
	}
	return 0
}

func (x *ApprovalsProposed) GetSandboxTools() uint32 {
	if x != nil {
		return x.SandboxTools
	}
	return 0
}

func (x *ApprovalsProposed) GetSettingsChange() uint32 {
	if x != nil {
		return x.SettingsChange
	}
	return 0
}

type ApprovalsRequested struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	McpServer     uint32                 `protobuf:"varint,1,opt,name=mcp_server,json=mcpServer,proto3" json:"mcp_server,omitempty"`
	FolderRead    uint32                 `protobuf:"varint,2,opt,name=folder_read,json=folderRead,proto3" json:"folder_read,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *ApprovalsRequested) Reset() {
	*x = ApprovalsRequested{}
	mi := &file_bento_reports_v1_usage_proto_msgTypes[86]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *ApprovalsRequested) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*ApprovalsRequested) ProtoMessage() {}

func (x *ApprovalsRequested) ProtoReflect() protoreflect.Message {
	mi := &file_bento_reports_v1_usage_proto_msgTypes[86]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*ApprovalsRequested) Descriptor() ([]byte, []int) {
	return file_bento_reports_v1_usage_proto_rawDescGZIP(), []int{86}
}

func (x *ApprovalsRequested) GetMcpServer() uint32 {
	if x != nil {
		return x.McpServer
	}
	return 0
}

func (x *ApprovalsRequested) GetFolderRead() uint32 {
	if x != nil {
		return x.FolderRead
	}
	return 0
}

type ConciergeUsage struct {
	state          protoimpl.MessageState   `protogen:"open.v1"`
	OpenedFrom     *ConciergeOpened         `protobuf:"bytes,1,opt,name=opened_from,json=openedFrom,proto3" json:"opened_from,omitempty"`
	MessagesSent   uint32                   `protobuf:"varint,2,opt,name=messages_sent,json=messagesSent,proto3" json:"messages_sent,omitempty"`
	MessagesTyped  *ConciergeMessagesTyped  `protobuf:"bytes,3,opt,name=messages_typed,json=messagesTyped,proto3" json:"messages_typed,omitempty"`
	FolderReadFrom *ConciergeFolderReadFrom `protobuf:"bytes,4,opt,name=folder_read_from,json=folderReadFrom,proto3" json:"folder_read_from,omitempty"`
	unknownFields  protoimpl.UnknownFields
	sizeCache      protoimpl.SizeCache
}

func (x *ConciergeUsage) Reset() {
	*x = ConciergeUsage{}
	mi := &file_bento_reports_v1_usage_proto_msgTypes[87]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *ConciergeUsage) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*ConciergeUsage) ProtoMessage() {}

func (x *ConciergeUsage) ProtoReflect() protoreflect.Message {
	mi := &file_bento_reports_v1_usage_proto_msgTypes[87]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*ConciergeUsage) Descriptor() ([]byte, []int) {
	return file_bento_reports_v1_usage_proto_rawDescGZIP(), []int{87}
}

func (x *ConciergeUsage) GetOpenedFrom() *ConciergeOpened {
	if x != nil {
		return x.OpenedFrom
	}
	return nil
}

func (x *ConciergeUsage) GetMessagesSent() uint32 {
	if x != nil {
		return x.MessagesSent
	}
	return 0
}

func (x *ConciergeUsage) GetMessagesTyped() *ConciergeMessagesTyped {
	if x != nil {
		return x.MessagesTyped
	}
	return nil
}

func (x *ConciergeUsage) GetFolderReadFrom() *ConciergeFolderReadFrom {
	if x != nil {
		return x.FolderReadFrom
	}
	return nil
}

type ConciergeFolderReadFrom struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	Guessed       uint32                 `protobuf:"varint,1,opt,name=guessed,proto3" json:"guessed,omitempty"`
	Typed         uint32                 `protobuf:"varint,2,opt,name=typed,proto3" json:"typed,omitempty"`
	Chosen        uint32                 `protobuf:"varint,3,opt,name=chosen,proto3" json:"chosen,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *ConciergeFolderReadFrom) Reset() {
	*x = ConciergeFolderReadFrom{}
	mi := &file_bento_reports_v1_usage_proto_msgTypes[88]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *ConciergeFolderReadFrom) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*ConciergeFolderReadFrom) ProtoMessage() {}

func (x *ConciergeFolderReadFrom) ProtoReflect() protoreflect.Message {
	mi := &file_bento_reports_v1_usage_proto_msgTypes[88]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*ConciergeFolderReadFrom) Descriptor() ([]byte, []int) {
	return file_bento_reports_v1_usage_proto_rawDescGZIP(), []int{88}
}

func (x *ConciergeFolderReadFrom) GetGuessed() uint32 {
	if x != nil {
		return x.Guessed
	}
	return 0
}

func (x *ConciergeFolderReadFrom) GetTyped() uint32 {
	if x != nil {
		return x.Typed
	}
	return 0
}

func (x *ConciergeFolderReadFrom) GetChosen() uint32 {
	if x != nil {
		return x.Chosen
	}
	return 0
}

type ConciergeMessagesTyped struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	SetUp         uint32                 `protobuf:"varint,1,opt,name=set_up,json=setUp,proto3" json:"set_up,omitempty"`
	SpaceSetUp    uint32                 `protobuf:"varint,2,opt,name=space_set_up,json=spaceSetUp,proto3" json:"space_set_up,omitempty"`
	StartWork     uint32                 `protobuf:"varint,3,opt,name=start_work,json=startWork,proto3" json:"start_work,omitempty"`
	CardAnswer    uint32                 `protobuf:"varint,4,opt,name=card_answer,json=cardAnswer,proto3" json:"card_answer,omitempty"`
	NewSpaceSetUp uint32                 `protobuf:"varint,5,opt,name=new_space_set_up,json=newSpaceSetUp,proto3" json:"new_space_set_up,omitempty"`
	SandboxSetUp  uint32                 `protobuf:"varint,6,opt,name=sandbox_set_up,json=sandboxSetUp,proto3" json:"sandbox_set_up,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *ConciergeMessagesTyped) Reset() {
	*x = ConciergeMessagesTyped{}
	mi := &file_bento_reports_v1_usage_proto_msgTypes[89]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *ConciergeMessagesTyped) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*ConciergeMessagesTyped) ProtoMessage() {}

func (x *ConciergeMessagesTyped) ProtoReflect() protoreflect.Message {
	mi := &file_bento_reports_v1_usage_proto_msgTypes[89]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*ConciergeMessagesTyped) Descriptor() ([]byte, []int) {
	return file_bento_reports_v1_usage_proto_rawDescGZIP(), []int{89}
}

func (x *ConciergeMessagesTyped) GetSetUp() uint32 {
	if x != nil {
		return x.SetUp
	}
	return 0
}

func (x *ConciergeMessagesTyped) GetSpaceSetUp() uint32 {
	if x != nil {
		return x.SpaceSetUp
	}
	return 0
}

func (x *ConciergeMessagesTyped) GetStartWork() uint32 {
	if x != nil {
		return x.StartWork
	}
	return 0
}

func (x *ConciergeMessagesTyped) GetCardAnswer() uint32 {
	if x != nil {
		return x.CardAnswer
	}
	return 0
}

func (x *ConciergeMessagesTyped) GetNewSpaceSetUp() uint32 {
	if x != nil {
		return x.NewSpaceSetUp
	}
	return 0
}

func (x *ConciergeMessagesTyped) GetSandboxSetUp() uint32 {
	if x != nil {
		return x.SandboxSetUp
	}
	return 0
}

type ConciergeOpened struct {
	state              protoimpl.MessageState `protogen:"open.v1"`
	ToolWindow         uint32                 `protobuf:"varint,1,opt,name=tool_window,json=toolWindow,proto3" json:"tool_window,omitempty"`
	AskConcierge       uint32                 `protobuf:"varint,2,opt,name=ask_concierge,json=askConcierge,proto3" json:"ask_concierge,omitempty"`
	SetUpWithConcierge uint32                 `protobuf:"varint,3,opt,name=set_up_with_concierge,json=setUpWithConcierge,proto3" json:"set_up_with_concierge,omitempty"`
	StartScreen        uint32                 `protobuf:"varint,4,opt,name=start_screen,json=startScreen,proto3" json:"start_screen,omitempty"`
	unknownFields      protoimpl.UnknownFields
	sizeCache          protoimpl.SizeCache
}

func (x *ConciergeOpened) Reset() {
	*x = ConciergeOpened{}
	mi := &file_bento_reports_v1_usage_proto_msgTypes[90]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *ConciergeOpened) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*ConciergeOpened) ProtoMessage() {}

func (x *ConciergeOpened) ProtoReflect() protoreflect.Message {
	mi := &file_bento_reports_v1_usage_proto_msgTypes[90]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*ConciergeOpened) Descriptor() ([]byte, []int) {
	return file_bento_reports_v1_usage_proto_rawDescGZIP(), []int{90}
}

func (x *ConciergeOpened) GetToolWindow() uint32 {
	if x != nil {
		return x.ToolWindow
	}
	return 0
}

func (x *ConciergeOpened) GetAskConcierge() uint32 {
	if x != nil {
		return x.AskConcierge
	}
	return 0
}

func (x *ConciergeOpened) GetSetUpWithConcierge() uint32 {
	if x != nil {
		return x.SetUpWithConcierge
	}
	return 0
}

func (x *ConciergeOpened) GetStartScreen() uint32 {
	if x != nil {
		return x.StartScreen
	}
	return 0
}

type CodeHostUsage struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	PullRequests  *CodeHostPullRequests  `protobuf:"bytes,1,opt,name=pull_requests,json=pullRequests,proto3" json:"pull_requests,omitempty"`
	Ci            *CodeHostCi            `protobuf:"bytes,2,opt,name=ci,proto3" json:"ci,omitempty"`
	Issues        *CodeHostIssues        `protobuf:"bytes,3,opt,name=issues,proto3" json:"issues,omitempty"`
	Comments      *CodeHostComments      `protobuf:"bytes,4,opt,name=comments,proto3" json:"comments,omitempty"`
	Errors        *CodeHostErrors        `protobuf:"bytes,5,opt,name=errors,proto3" json:"errors,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *CodeHostUsage) Reset() {
	*x = CodeHostUsage{}
	mi := &file_bento_reports_v1_usage_proto_msgTypes[91]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *CodeHostUsage) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*CodeHostUsage) ProtoMessage() {}

func (x *CodeHostUsage) ProtoReflect() protoreflect.Message {
	mi := &file_bento_reports_v1_usage_proto_msgTypes[91]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*CodeHostUsage) Descriptor() ([]byte, []int) {
	return file_bento_reports_v1_usage_proto_rawDescGZIP(), []int{91}
}

func (x *CodeHostUsage) GetPullRequests() *CodeHostPullRequests {
	if x != nil {
		return x.PullRequests
	}
	return nil
}

func (x *CodeHostUsage) GetCi() *CodeHostCi {
	if x != nil {
		return x.Ci
	}
	return nil
}

func (x *CodeHostUsage) GetIssues() *CodeHostIssues {
	if x != nil {
		return x.Issues
	}
	return nil
}

func (x *CodeHostUsage) GetComments() *CodeHostComments {
	if x != nil {
		return x.Comments
	}
	return nil
}

func (x *CodeHostUsage) GetErrors() *CodeHostErrors {
	if x != nil {
		return x.Errors
	}
	return nil
}

type CodeHostPullRequests struct {
	state              protoimpl.MessageState                 `protogen:"open.v1"`
	Created            *CodeHostPullRequestsCreated           `protobuf:"bytes,1,opt,name=created,proto3" json:"created,omitempty"`
	Merged             *CodeHostPullRequestsMerged            `protobuf:"bytes,2,opt,name=merged,proto3" json:"merged,omitempty"`
	Closed             *CodeHostPullRequestsClosed            `protobuf:"bytes,3,opt,name=closed,proto3" json:"closed,omitempty"`
	Reopened           *CodeHostPullRequestsReopened          `protobuf:"bytes,4,opt,name=reopened,proto3" json:"reopened,omitempty"`
	Edited             *CodeHostPullRequestsEdited            `protobuf:"bytes,5,opt,name=edited,proto3" json:"edited,omitempty"`
	MarkedReady        *CodeHostPullRequestsMarkedReady       `protobuf:"bytes,6,opt,name=marked_ready,json=markedReady,proto3" json:"marked_ready,omitempty"`
	ConvertedToDraft   *CodeHostPullRequestsConvertedToDraft  `protobuf:"bytes,7,opt,name=converted_to_draft,json=convertedToDraft,proto3" json:"converted_to_draft,omitempty"`
	ReviewRerequested  *CodeHostPullRequestsReviewRerequested `protobuf:"bytes,8,opt,name=review_rerequested,json=reviewRerequested,proto3" json:"review_rerequested,omitempty"`
	SentToAgent        uint32                                 `protobuf:"varint,9,opt,name=sent_to_agent,json=sentToAgent,proto3" json:"sent_to_agent,omitempty"`
	ConversationOpened uint32                                 `protobuf:"varint,10,opt,name=conversation_opened,json=conversationOpened,proto3" json:"conversation_opened,omitempty"`
	OpenedOnWeb        uint32                                 `protobuf:"varint,11,opt,name=opened_on_web,json=openedOnWeb,proto3" json:"opened_on_web,omitempty"`
	unknownFields      protoimpl.UnknownFields
	sizeCache          protoimpl.SizeCache
}

func (x *CodeHostPullRequests) Reset() {
	*x = CodeHostPullRequests{}
	mi := &file_bento_reports_v1_usage_proto_msgTypes[92]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *CodeHostPullRequests) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*CodeHostPullRequests) ProtoMessage() {}

func (x *CodeHostPullRequests) ProtoReflect() protoreflect.Message {
	mi := &file_bento_reports_v1_usage_proto_msgTypes[92]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*CodeHostPullRequests) Descriptor() ([]byte, []int) {
	return file_bento_reports_v1_usage_proto_rawDescGZIP(), []int{92}
}

func (x *CodeHostPullRequests) GetCreated() *CodeHostPullRequestsCreated {
	if x != nil {
		return x.Created
	}
	return nil
}

func (x *CodeHostPullRequests) GetMerged() *CodeHostPullRequestsMerged {
	if x != nil {
		return x.Merged
	}
	return nil
}

func (x *CodeHostPullRequests) GetClosed() *CodeHostPullRequestsClosed {
	if x != nil {
		return x.Closed
	}
	return nil
}

func (x *CodeHostPullRequests) GetReopened() *CodeHostPullRequestsReopened {
	if x != nil {
		return x.Reopened
	}
	return nil
}

func (x *CodeHostPullRequests) GetEdited() *CodeHostPullRequestsEdited {
	if x != nil {
		return x.Edited
	}
	return nil
}

func (x *CodeHostPullRequests) GetMarkedReady() *CodeHostPullRequestsMarkedReady {
	if x != nil {
		return x.MarkedReady
	}
	return nil
}

func (x *CodeHostPullRequests) GetConvertedToDraft() *CodeHostPullRequestsConvertedToDraft {
	if x != nil {
		return x.ConvertedToDraft
	}
	return nil
}

func (x *CodeHostPullRequests) GetReviewRerequested() *CodeHostPullRequestsReviewRerequested {
	if x != nil {
		return x.ReviewRerequested
	}
	return nil
}

func (x *CodeHostPullRequests) GetSentToAgent() uint32 {
	if x != nil {
		return x.SentToAgent
	}
	return 0
}

func (x *CodeHostPullRequests) GetConversationOpened() uint32 {
	if x != nil {
		return x.ConversationOpened
	}
	return 0
}

func (x *CodeHostPullRequests) GetOpenedOnWeb() uint32 {
	if x != nil {
		return x.OpenedOnWeb
	}
	return 0
}

type CodeHostPullRequestsCreated struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	Ok            uint32                 `protobuf:"varint,1,opt,name=ok,proto3" json:"ok,omitempty"`
	Failed        uint32                 `protobuf:"varint,2,opt,name=failed,proto3" json:"failed,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *CodeHostPullRequestsCreated) Reset() {
	*x = CodeHostPullRequestsCreated{}
	mi := &file_bento_reports_v1_usage_proto_msgTypes[93]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *CodeHostPullRequestsCreated) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*CodeHostPullRequestsCreated) ProtoMessage() {}

func (x *CodeHostPullRequestsCreated) ProtoReflect() protoreflect.Message {
	mi := &file_bento_reports_v1_usage_proto_msgTypes[93]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*CodeHostPullRequestsCreated) Descriptor() ([]byte, []int) {
	return file_bento_reports_v1_usage_proto_rawDescGZIP(), []int{93}
}

func (x *CodeHostPullRequestsCreated) GetOk() uint32 {
	if x != nil {
		return x.Ok
	}
	return 0
}

func (x *CodeHostPullRequestsCreated) GetFailed() uint32 {
	if x != nil {
		return x.Failed
	}
	return 0
}

type CodeHostPullRequestsMerged struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	Ok            uint32                 `protobuf:"varint,1,opt,name=ok,proto3" json:"ok,omitempty"`
	Failed        uint32                 `protobuf:"varint,2,opt,name=failed,proto3" json:"failed,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *CodeHostPullRequestsMerged) Reset() {
	*x = CodeHostPullRequestsMerged{}
	mi := &file_bento_reports_v1_usage_proto_msgTypes[94]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *CodeHostPullRequestsMerged) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*CodeHostPullRequestsMerged) ProtoMessage() {}

func (x *CodeHostPullRequestsMerged) ProtoReflect() protoreflect.Message {
	mi := &file_bento_reports_v1_usage_proto_msgTypes[94]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*CodeHostPullRequestsMerged) Descriptor() ([]byte, []int) {
	return file_bento_reports_v1_usage_proto_rawDescGZIP(), []int{94}
}

func (x *CodeHostPullRequestsMerged) GetOk() uint32 {
	if x != nil {
		return x.Ok
	}
	return 0
}

func (x *CodeHostPullRequestsMerged) GetFailed() uint32 {
	if x != nil {
		return x.Failed
	}
	return 0
}

type CodeHostPullRequestsClosed struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	Ok            uint32                 `protobuf:"varint,1,opt,name=ok,proto3" json:"ok,omitempty"`
	Failed        uint32                 `protobuf:"varint,2,opt,name=failed,proto3" json:"failed,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *CodeHostPullRequestsClosed) Reset() {
	*x = CodeHostPullRequestsClosed{}
	mi := &file_bento_reports_v1_usage_proto_msgTypes[95]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *CodeHostPullRequestsClosed) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*CodeHostPullRequestsClosed) ProtoMessage() {}

func (x *CodeHostPullRequestsClosed) ProtoReflect() protoreflect.Message {
	mi := &file_bento_reports_v1_usage_proto_msgTypes[95]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*CodeHostPullRequestsClosed) Descriptor() ([]byte, []int) {
	return file_bento_reports_v1_usage_proto_rawDescGZIP(), []int{95}
}

func (x *CodeHostPullRequestsClosed) GetOk() uint32 {
	if x != nil {
		return x.Ok
	}
	return 0
}

func (x *CodeHostPullRequestsClosed) GetFailed() uint32 {
	if x != nil {
		return x.Failed
	}
	return 0
}

type CodeHostPullRequestsReopened struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	Ok            uint32                 `protobuf:"varint,1,opt,name=ok,proto3" json:"ok,omitempty"`
	Failed        uint32                 `protobuf:"varint,2,opt,name=failed,proto3" json:"failed,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *CodeHostPullRequestsReopened) Reset() {
	*x = CodeHostPullRequestsReopened{}
	mi := &file_bento_reports_v1_usage_proto_msgTypes[96]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *CodeHostPullRequestsReopened) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*CodeHostPullRequestsReopened) ProtoMessage() {}

func (x *CodeHostPullRequestsReopened) ProtoReflect() protoreflect.Message {
	mi := &file_bento_reports_v1_usage_proto_msgTypes[96]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*CodeHostPullRequestsReopened) Descriptor() ([]byte, []int) {
	return file_bento_reports_v1_usage_proto_rawDescGZIP(), []int{96}
}

func (x *CodeHostPullRequestsReopened) GetOk() uint32 {
	if x != nil {
		return x.Ok
	}
	return 0
}

func (x *CodeHostPullRequestsReopened) GetFailed() uint32 {
	if x != nil {
		return x.Failed
	}
	return 0
}

type CodeHostPullRequestsEdited struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	Ok            uint32                 `protobuf:"varint,1,opt,name=ok,proto3" json:"ok,omitempty"`
	Failed        uint32                 `protobuf:"varint,2,opt,name=failed,proto3" json:"failed,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *CodeHostPullRequestsEdited) Reset() {
	*x = CodeHostPullRequestsEdited{}
	mi := &file_bento_reports_v1_usage_proto_msgTypes[97]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *CodeHostPullRequestsEdited) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*CodeHostPullRequestsEdited) ProtoMessage() {}

func (x *CodeHostPullRequestsEdited) ProtoReflect() protoreflect.Message {
	mi := &file_bento_reports_v1_usage_proto_msgTypes[97]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*CodeHostPullRequestsEdited) Descriptor() ([]byte, []int) {
	return file_bento_reports_v1_usage_proto_rawDescGZIP(), []int{97}
}

func (x *CodeHostPullRequestsEdited) GetOk() uint32 {
	if x != nil {
		return x.Ok
	}
	return 0
}

func (x *CodeHostPullRequestsEdited) GetFailed() uint32 {
	if x != nil {
		return x.Failed
	}
	return 0
}

type CodeHostPullRequestsMarkedReady struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	Ok            uint32                 `protobuf:"varint,1,opt,name=ok,proto3" json:"ok,omitempty"`
	Failed        uint32                 `protobuf:"varint,2,opt,name=failed,proto3" json:"failed,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *CodeHostPullRequestsMarkedReady) Reset() {
	*x = CodeHostPullRequestsMarkedReady{}
	mi := &file_bento_reports_v1_usage_proto_msgTypes[98]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *CodeHostPullRequestsMarkedReady) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*CodeHostPullRequestsMarkedReady) ProtoMessage() {}

func (x *CodeHostPullRequestsMarkedReady) ProtoReflect() protoreflect.Message {
	mi := &file_bento_reports_v1_usage_proto_msgTypes[98]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*CodeHostPullRequestsMarkedReady) Descriptor() ([]byte, []int) {
	return file_bento_reports_v1_usage_proto_rawDescGZIP(), []int{98}
}

func (x *CodeHostPullRequestsMarkedReady) GetOk() uint32 {
	if x != nil {
		return x.Ok
	}
	return 0
}

func (x *CodeHostPullRequestsMarkedReady) GetFailed() uint32 {
	if x != nil {
		return x.Failed
	}
	return 0
}

type CodeHostPullRequestsConvertedToDraft struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	Ok            uint32                 `protobuf:"varint,1,opt,name=ok,proto3" json:"ok,omitempty"`
	Failed        uint32                 `protobuf:"varint,2,opt,name=failed,proto3" json:"failed,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *CodeHostPullRequestsConvertedToDraft) Reset() {
	*x = CodeHostPullRequestsConvertedToDraft{}
	mi := &file_bento_reports_v1_usage_proto_msgTypes[99]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *CodeHostPullRequestsConvertedToDraft) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*CodeHostPullRequestsConvertedToDraft) ProtoMessage() {}

func (x *CodeHostPullRequestsConvertedToDraft) ProtoReflect() protoreflect.Message {
	mi := &file_bento_reports_v1_usage_proto_msgTypes[99]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*CodeHostPullRequestsConvertedToDraft) Descriptor() ([]byte, []int) {
	return file_bento_reports_v1_usage_proto_rawDescGZIP(), []int{99}
}

func (x *CodeHostPullRequestsConvertedToDraft) GetOk() uint32 {
	if x != nil {
		return x.Ok
	}
	return 0
}

func (x *CodeHostPullRequestsConvertedToDraft) GetFailed() uint32 {
	if x != nil {
		return x.Failed
	}
	return 0
}

type CodeHostPullRequestsReviewRerequested struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	Ok            uint32                 `protobuf:"varint,1,opt,name=ok,proto3" json:"ok,omitempty"`
	Failed        uint32                 `protobuf:"varint,2,opt,name=failed,proto3" json:"failed,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *CodeHostPullRequestsReviewRerequested) Reset() {
	*x = CodeHostPullRequestsReviewRerequested{}
	mi := &file_bento_reports_v1_usage_proto_msgTypes[100]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *CodeHostPullRequestsReviewRerequested) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*CodeHostPullRequestsReviewRerequested) ProtoMessage() {}

func (x *CodeHostPullRequestsReviewRerequested) ProtoReflect() protoreflect.Message {
	mi := &file_bento_reports_v1_usage_proto_msgTypes[100]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*CodeHostPullRequestsReviewRerequested) Descriptor() ([]byte, []int) {
	return file_bento_reports_v1_usage_proto_rawDescGZIP(), []int{100}
}

func (x *CodeHostPullRequestsReviewRerequested) GetOk() uint32 {
	if x != nil {
		return x.Ok
	}
	return 0
}

func (x *CodeHostPullRequestsReviewRerequested) GetFailed() uint32 {
	if x != nil {
		return x.Failed
	}
	return 0
}

type CodeHostCi struct {
	state           protoimpl.MessageState     `protogen:"open.v1"`
	FailedJobsRerun *CodeHostCiFailedJobsRerun `protobuf:"bytes,1,opt,name=failed_jobs_rerun,json=failedJobsRerun,proto3" json:"failed_jobs_rerun,omitempty"`
	WorkflowRun     *CodeHostCiWorkflowRun     `protobuf:"bytes,2,opt,name=workflow_run,json=workflowRun,proto3" json:"workflow_run,omitempty"`
	unknownFields   protoimpl.UnknownFields
	sizeCache       protoimpl.SizeCache
}

func (x *CodeHostCi) Reset() {
	*x = CodeHostCi{}
	mi := &file_bento_reports_v1_usage_proto_msgTypes[101]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *CodeHostCi) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*CodeHostCi) ProtoMessage() {}

func (x *CodeHostCi) ProtoReflect() protoreflect.Message {
	mi := &file_bento_reports_v1_usage_proto_msgTypes[101]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*CodeHostCi) Descriptor() ([]byte, []int) {
	return file_bento_reports_v1_usage_proto_rawDescGZIP(), []int{101}
}

func (x *CodeHostCi) GetFailedJobsRerun() *CodeHostCiFailedJobsRerun {
	if x != nil {
		return x.FailedJobsRerun
	}
	return nil
}

func (x *CodeHostCi) GetWorkflowRun() *CodeHostCiWorkflowRun {
	if x != nil {
		return x.WorkflowRun
	}
	return nil
}

type CodeHostCiFailedJobsRerun struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	Ok            uint32                 `protobuf:"varint,1,opt,name=ok,proto3" json:"ok,omitempty"`
	Failed        uint32                 `protobuf:"varint,2,opt,name=failed,proto3" json:"failed,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *CodeHostCiFailedJobsRerun) Reset() {
	*x = CodeHostCiFailedJobsRerun{}
	mi := &file_bento_reports_v1_usage_proto_msgTypes[102]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *CodeHostCiFailedJobsRerun) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*CodeHostCiFailedJobsRerun) ProtoMessage() {}

func (x *CodeHostCiFailedJobsRerun) ProtoReflect() protoreflect.Message {
	mi := &file_bento_reports_v1_usage_proto_msgTypes[102]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*CodeHostCiFailedJobsRerun) Descriptor() ([]byte, []int) {
	return file_bento_reports_v1_usage_proto_rawDescGZIP(), []int{102}
}

func (x *CodeHostCiFailedJobsRerun) GetOk() uint32 {
	if x != nil {
		return x.Ok
	}
	return 0
}

func (x *CodeHostCiFailedJobsRerun) GetFailed() uint32 {
	if x != nil {
		return x.Failed
	}
	return 0
}

type CodeHostCiWorkflowRun struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	Ok            uint32                 `protobuf:"varint,1,opt,name=ok,proto3" json:"ok,omitempty"`
	Failed        uint32                 `protobuf:"varint,2,opt,name=failed,proto3" json:"failed,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *CodeHostCiWorkflowRun) Reset() {
	*x = CodeHostCiWorkflowRun{}
	mi := &file_bento_reports_v1_usage_proto_msgTypes[103]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *CodeHostCiWorkflowRun) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*CodeHostCiWorkflowRun) ProtoMessage() {}

func (x *CodeHostCiWorkflowRun) ProtoReflect() protoreflect.Message {
	mi := &file_bento_reports_v1_usage_proto_msgTypes[103]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*CodeHostCiWorkflowRun) Descriptor() ([]byte, []int) {
	return file_bento_reports_v1_usage_proto_rawDescGZIP(), []int{103}
}

func (x *CodeHostCiWorkflowRun) GetOk() uint32 {
	if x != nil {
		return x.Ok
	}
	return 0
}

func (x *CodeHostCiWorkflowRun) GetFailed() uint32 {
	if x != nil {
		return x.Failed
	}
	return 0
}

type CodeHostIssues struct {
	state         protoimpl.MessageState  `protogen:"open.v1"`
	Created       *CodeHostIssuesCreated  `protobuf:"bytes,1,opt,name=created,proto3" json:"created,omitempty"`
	Closed        *CodeHostIssuesClosed   `protobuf:"bytes,2,opt,name=closed,proto3" json:"closed,omitempty"`
	Reopened      *CodeHostIssuesReopened `protobuf:"bytes,3,opt,name=reopened,proto3" json:"reopened,omitempty"`
	Edited        *CodeHostIssuesEdited   `protobuf:"bytes,4,opt,name=edited,proto3" json:"edited,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *CodeHostIssues) Reset() {
	*x = CodeHostIssues{}
	mi := &file_bento_reports_v1_usage_proto_msgTypes[104]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *CodeHostIssues) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*CodeHostIssues) ProtoMessage() {}

func (x *CodeHostIssues) ProtoReflect() protoreflect.Message {
	mi := &file_bento_reports_v1_usage_proto_msgTypes[104]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*CodeHostIssues) Descriptor() ([]byte, []int) {
	return file_bento_reports_v1_usage_proto_rawDescGZIP(), []int{104}
}

func (x *CodeHostIssues) GetCreated() *CodeHostIssuesCreated {
	if x != nil {
		return x.Created
	}
	return nil
}

func (x *CodeHostIssues) GetClosed() *CodeHostIssuesClosed {
	if x != nil {
		return x.Closed
	}
	return nil
}

func (x *CodeHostIssues) GetReopened() *CodeHostIssuesReopened {
	if x != nil {
		return x.Reopened
	}
	return nil
}

func (x *CodeHostIssues) GetEdited() *CodeHostIssuesEdited {
	if x != nil {
		return x.Edited
	}
	return nil
}

type CodeHostIssuesCreated struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	Ok            uint32                 `protobuf:"varint,1,opt,name=ok,proto3" json:"ok,omitempty"`
	Failed        uint32                 `protobuf:"varint,2,opt,name=failed,proto3" json:"failed,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *CodeHostIssuesCreated) Reset() {
	*x = CodeHostIssuesCreated{}
	mi := &file_bento_reports_v1_usage_proto_msgTypes[105]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *CodeHostIssuesCreated) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*CodeHostIssuesCreated) ProtoMessage() {}

func (x *CodeHostIssuesCreated) ProtoReflect() protoreflect.Message {
	mi := &file_bento_reports_v1_usage_proto_msgTypes[105]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*CodeHostIssuesCreated) Descriptor() ([]byte, []int) {
	return file_bento_reports_v1_usage_proto_rawDescGZIP(), []int{105}
}

func (x *CodeHostIssuesCreated) GetOk() uint32 {
	if x != nil {
		return x.Ok
	}
	return 0
}

func (x *CodeHostIssuesCreated) GetFailed() uint32 {
	if x != nil {
		return x.Failed
	}
	return 0
}

type CodeHostIssuesClosed struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	Ok            uint32                 `protobuf:"varint,1,opt,name=ok,proto3" json:"ok,omitempty"`
	Failed        uint32                 `protobuf:"varint,2,opt,name=failed,proto3" json:"failed,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *CodeHostIssuesClosed) Reset() {
	*x = CodeHostIssuesClosed{}
	mi := &file_bento_reports_v1_usage_proto_msgTypes[106]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *CodeHostIssuesClosed) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*CodeHostIssuesClosed) ProtoMessage() {}

func (x *CodeHostIssuesClosed) ProtoReflect() protoreflect.Message {
	mi := &file_bento_reports_v1_usage_proto_msgTypes[106]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*CodeHostIssuesClosed) Descriptor() ([]byte, []int) {
	return file_bento_reports_v1_usage_proto_rawDescGZIP(), []int{106}
}

func (x *CodeHostIssuesClosed) GetOk() uint32 {
	if x != nil {
		return x.Ok
	}
	return 0
}

func (x *CodeHostIssuesClosed) GetFailed() uint32 {
	if x != nil {
		return x.Failed
	}
	return 0
}

type CodeHostIssuesReopened struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	Ok            uint32                 `protobuf:"varint,1,opt,name=ok,proto3" json:"ok,omitempty"`
	Failed        uint32                 `protobuf:"varint,2,opt,name=failed,proto3" json:"failed,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *CodeHostIssuesReopened) Reset() {
	*x = CodeHostIssuesReopened{}
	mi := &file_bento_reports_v1_usage_proto_msgTypes[107]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *CodeHostIssuesReopened) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*CodeHostIssuesReopened) ProtoMessage() {}

func (x *CodeHostIssuesReopened) ProtoReflect() protoreflect.Message {
	mi := &file_bento_reports_v1_usage_proto_msgTypes[107]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*CodeHostIssuesReopened) Descriptor() ([]byte, []int) {
	return file_bento_reports_v1_usage_proto_rawDescGZIP(), []int{107}
}

func (x *CodeHostIssuesReopened) GetOk() uint32 {
	if x != nil {
		return x.Ok
	}
	return 0
}

func (x *CodeHostIssuesReopened) GetFailed() uint32 {
	if x != nil {
		return x.Failed
	}
	return 0
}

type CodeHostIssuesEdited struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	Ok            uint32                 `protobuf:"varint,1,opt,name=ok,proto3" json:"ok,omitempty"`
	Failed        uint32                 `protobuf:"varint,2,opt,name=failed,proto3" json:"failed,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *CodeHostIssuesEdited) Reset() {
	*x = CodeHostIssuesEdited{}
	mi := &file_bento_reports_v1_usage_proto_msgTypes[108]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *CodeHostIssuesEdited) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*CodeHostIssuesEdited) ProtoMessage() {}

func (x *CodeHostIssuesEdited) ProtoReflect() protoreflect.Message {
	mi := &file_bento_reports_v1_usage_proto_msgTypes[108]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*CodeHostIssuesEdited) Descriptor() ([]byte, []int) {
	return file_bento_reports_v1_usage_proto_rawDescGZIP(), []int{108}
}

func (x *CodeHostIssuesEdited) GetOk() uint32 {
	if x != nil {
		return x.Ok
	}
	return 0
}

func (x *CodeHostIssuesEdited) GetFailed() uint32 {
	if x != nil {
		return x.Failed
	}
	return 0
}

type CodeHostComments struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	CommentsAdded uint32                 `protobuf:"varint,1,opt,name=comments_added,json=commentsAdded,proto3" json:"comments_added,omitempty"`
	Failed        uint32                 `protobuf:"varint,2,opt,name=failed,proto3" json:"failed,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *CodeHostComments) Reset() {
	*x = CodeHostComments{}
	mi := &file_bento_reports_v1_usage_proto_msgTypes[109]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *CodeHostComments) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*CodeHostComments) ProtoMessage() {}

func (x *CodeHostComments) ProtoReflect() protoreflect.Message {
	mi := &file_bento_reports_v1_usage_proto_msgTypes[109]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*CodeHostComments) Descriptor() ([]byte, []int) {
	return file_bento_reports_v1_usage_proto_rawDescGZIP(), []int{109}
}

func (x *CodeHostComments) GetCommentsAdded() uint32 {
	if x != nil {
		return x.CommentsAdded
	}
	return 0
}

func (x *CodeHostComments) GetFailed() uint32 {
	if x != nil {
		return x.Failed
	}
	return 0
}

type CodeHostErrors struct {
	state             protoimpl.MessageState `protogen:"open.v1"`
	SignedOutOfHost   uint32                 `protobuf:"varint,1,opt,name=signed_out_of_host,json=signedOutOfHost,proto3" json:"signed_out_of_host,omitempty"`
	TokenRejected     uint32                 `protobuf:"varint,2,opt,name=token_rejected,json=tokenRejected,proto3" json:"token_rejected,omitempty"`
	SsoBlocked        uint32                 `protobuf:"varint,3,opt,name=sso_blocked,json=ssoBlocked,proto3" json:"sso_blocked,omitempty"`
	NotAllowed        uint32                 `protobuf:"varint,4,opt,name=not_allowed,json=notAllowed,proto3" json:"not_allowed,omitempty"`
	NotFoundOrDeleted uint32                 `protobuf:"varint,5,opt,name=not_found_or_deleted,json=notFoundOrDeleted,proto3" json:"not_found_or_deleted,omitempty"`
	ChangedOnHost     uint32                 `protobuf:"varint,6,opt,name=changed_on_host,json=changedOnHost,proto3" json:"changed_on_host,omitempty"`
	RateLimited       uint32                 `protobuf:"varint,7,opt,name=rate_limited,json=rateLimited,proto3" json:"rate_limited,omitempty"`
	Other             uint32                 `protobuf:"varint,9,opt,name=other,proto3" json:"other,omitempty"`
	HostDidntAnswer   uint32                 `protobuf:"varint,10,opt,name=host_didnt_answer,json=hostDidntAnswer,proto3" json:"host_didnt_answer,omitempty"`
	unknownFields     protoimpl.UnknownFields
	sizeCache         protoimpl.SizeCache
}

func (x *CodeHostErrors) Reset() {
	*x = CodeHostErrors{}
	mi := &file_bento_reports_v1_usage_proto_msgTypes[110]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *CodeHostErrors) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*CodeHostErrors) ProtoMessage() {}

func (x *CodeHostErrors) ProtoReflect() protoreflect.Message {
	mi := &file_bento_reports_v1_usage_proto_msgTypes[110]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*CodeHostErrors) Descriptor() ([]byte, []int) {
	return file_bento_reports_v1_usage_proto_rawDescGZIP(), []int{110}
}

func (x *CodeHostErrors) GetSignedOutOfHost() uint32 {
	if x != nil {
		return x.SignedOutOfHost
	}
	return 0
}

func (x *CodeHostErrors) GetTokenRejected() uint32 {
	if x != nil {
		return x.TokenRejected
	}
	return 0
}

func (x *CodeHostErrors) GetSsoBlocked() uint32 {
	if x != nil {
		return x.SsoBlocked
	}
	return 0
}

func (x *CodeHostErrors) GetNotAllowed() uint32 {
	if x != nil {
		return x.NotAllowed
	}
	return 0
}

func (x *CodeHostErrors) GetNotFoundOrDeleted() uint32 {
	if x != nil {
		return x.NotFoundOrDeleted
	}
	return 0
}

func (x *CodeHostErrors) GetChangedOnHost() uint32 {
	if x != nil {
		return x.ChangedOnHost
	}
	return 0
}

func (x *CodeHostErrors) GetRateLimited() uint32 {
	if x != nil {
		return x.RateLimited
	}
	return 0
}

func (x *CodeHostErrors) GetOther() uint32 {
	if x != nil {
		return x.Other
	}
	return 0
}

func (x *CodeHostErrors) GetHostDidntAnswer() uint32 {
	if x != nil {
		return x.HostDidntAnswer
	}
	return 0
}

type ReviewUsage struct {
	state                 protoimpl.MessageState `protogen:"open.v1"`
	FileMarkedReviewed    uint32                 `protobuf:"varint,1,opt,name=file_marked_reviewed,json=fileMarkedReviewed,proto3" json:"file_marked_reviewed,omitempty"`
	CommentBatchSent      uint32                 `protobuf:"varint,2,opt,name=comment_batch_sent,json=commentBatchSent,proto3" json:"comment_batch_sent,omitempty"`
	CommentBatchDiscarded uint32                 `protobuf:"varint,3,opt,name=comment_batch_discarded,json=commentBatchDiscarded,proto3" json:"comment_batch_discarded,omitempty"`
	unknownFields         protoimpl.UnknownFields
	sizeCache             protoimpl.SizeCache
}

func (x *ReviewUsage) Reset() {
	*x = ReviewUsage{}
	mi := &file_bento_reports_v1_usage_proto_msgTypes[111]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *ReviewUsage) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*ReviewUsage) ProtoMessage() {}

func (x *ReviewUsage) ProtoReflect() protoreflect.Message {
	mi := &file_bento_reports_v1_usage_proto_msgTypes[111]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*ReviewUsage) Descriptor() ([]byte, []int) {
	return file_bento_reports_v1_usage_proto_rawDescGZIP(), []int{111}
}

func (x *ReviewUsage) GetFileMarkedReviewed() uint32 {
	if x != nil {
		return x.FileMarkedReviewed
	}
	return 0
}

func (x *ReviewUsage) GetCommentBatchSent() uint32 {
	if x != nil {
		return x.CommentBatchSent
	}
	return 0
}

func (x *ReviewUsage) GetCommentBatchDiscarded() uint32 {
	if x != nil {
		return x.CommentBatchDiscarded
	}
	return 0
}

type OverviewUsage struct {
	state          protoimpl.MessageState `protogen:"open.v1"`
	Opened         uint32                 `protobuf:"varint,1,opt,name=opened,proto3" json:"opened,omitempty"`
	CardOpened     uint32                 `protobuf:"varint,2,opt,name=card_opened,json=cardOpened,proto3" json:"card_opened,omitempty"`
	CardMarkedDone uint32                 `protobuf:"varint,3,opt,name=card_marked_done,json=cardMarkedDone,proto3" json:"card_marked_done,omitempty"`
	CardTabOpened  uint32                 `protobuf:"varint,4,opt,name=card_tab_opened,json=cardTabOpened,proto3" json:"card_tab_opened,omitempty"`
	unknownFields  protoimpl.UnknownFields
	sizeCache      protoimpl.SizeCache
}

func (x *OverviewUsage) Reset() {
	*x = OverviewUsage{}
	mi := &file_bento_reports_v1_usage_proto_msgTypes[112]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *OverviewUsage) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*OverviewUsage) ProtoMessage() {}

func (x *OverviewUsage) ProtoReflect() protoreflect.Message {
	mi := &file_bento_reports_v1_usage_proto_msgTypes[112]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*OverviewUsage) Descriptor() ([]byte, []int) {
	return file_bento_reports_v1_usage_proto_rawDescGZIP(), []int{112}
}

func (x *OverviewUsage) GetOpened() uint32 {
	if x != nil {
		return x.Opened
	}
	return 0
}

func (x *OverviewUsage) GetCardOpened() uint32 {
	if x != nil {
		return x.CardOpened
	}
	return 0
}

func (x *OverviewUsage) GetCardMarkedDone() uint32 {
	if x != nil {
		return x.CardMarkedDone
	}
	return 0
}

func (x *OverviewUsage) GetCardTabOpened() uint32 {
	if x != nil {
		return x.CardTabOpened
	}
	return 0
}

type NavigationUsage struct {
	state            protoimpl.MessageState `protogen:"open.v1"`
	SearchEverywhere uint32                 `protobuf:"varint,1,opt,name=search_everywhere,json=searchEverywhere,proto3" json:"search_everywhere,omitempty"`
	RecentTabs       uint32                 `protobuf:"varint,2,opt,name=recent_tabs,json=recentTabs,proto3" json:"recent_tabs,omitempty"`
	CpuUse           uint32                 `protobuf:"varint,3,opt,name=cpu_use,json=cpuUse,proto3" json:"cpu_use,omitempty"`
	SandboxesPage    uint32                 `protobuf:"varint,4,opt,name=sandboxes_page,json=sandboxesPage,proto3" json:"sandboxes_page,omitempty"`
	UsageTab         uint32                 `protobuf:"varint,5,opt,name=usage_tab,json=usageTab,proto3" json:"usage_tab,omitempty"`
	NotificationList uint32                 `protobuf:"varint,6,opt,name=notification_list,json=notificationList,proto3" json:"notification_list,omitempty"`
	unknownFields    protoimpl.UnknownFields
	sizeCache        protoimpl.SizeCache
}

func (x *NavigationUsage) Reset() {
	*x = NavigationUsage{}
	mi := &file_bento_reports_v1_usage_proto_msgTypes[113]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *NavigationUsage) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*NavigationUsage) ProtoMessage() {}

func (x *NavigationUsage) ProtoReflect() protoreflect.Message {
	mi := &file_bento_reports_v1_usage_proto_msgTypes[113]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*NavigationUsage) Descriptor() ([]byte, []int) {
	return file_bento_reports_v1_usage_proto_rawDescGZIP(), []int{113}
}

func (x *NavigationUsage) GetSearchEverywhere() uint32 {
	if x != nil {
		return x.SearchEverywhere
	}
	return 0
}

func (x *NavigationUsage) GetRecentTabs() uint32 {
	if x != nil {
		return x.RecentTabs
	}
	return 0
}

func (x *NavigationUsage) GetCpuUse() uint32 {
	if x != nil {
		return x.CpuUse
	}
	return 0
}

func (x *NavigationUsage) GetSandboxesPage() uint32 {
	if x != nil {
		return x.SandboxesPage
	}
	return 0
}

func (x *NavigationUsage) GetUsageTab() uint32 {
	if x != nil {
		return x.UsageTab
	}
	return 0
}

func (x *NavigationUsage) GetNotificationList() uint32 {
	if x != nil {
		return x.NotificationList
	}
	return 0
}

type TabsUsage struct {
	state             protoimpl.MessageState `protogen:"open.v1"`
	Opened            *TabsOpened            `protobuf:"bytes,1,opt,name=opened,proto3" json:"opened,omitempty"`
	Closed            uint32                 `protobuf:"varint,2,opt,name=closed,proto3" json:"closed,omitempty"`
	Reopened          uint32                 `protobuf:"varint,3,opt,name=reopened,proto3" json:"reopened,omitempty"`
	UndoneFromBalloon uint32                 `protobuf:"varint,4,opt,name=undone_from_balloon,json=undoneFromBalloon,proto3" json:"undone_from_balloon,omitempty"`
	PaneSplit         uint32                 `protobuf:"varint,5,opt,name=pane_split,json=paneSplit,proto3" json:"pane_split,omitempty"`
	ToolWindowShown   *TabsToolWindowShown   `protobuf:"bytes,6,opt,name=tool_window_shown,json=toolWindowShown,proto3" json:"tool_window_shown,omitempty"`
	ToolWindowMovedTo *TabsToolWindowMovedTo `protobuf:"bytes,7,opt,name=tool_window_moved_to,json=toolWindowMovedTo,proto3" json:"tool_window_moved_to,omitempty"`
	unknownFields     protoimpl.UnknownFields
	sizeCache         protoimpl.SizeCache
}

func (x *TabsUsage) Reset() {
	*x = TabsUsage{}
	mi := &file_bento_reports_v1_usage_proto_msgTypes[114]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *TabsUsage) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*TabsUsage) ProtoMessage() {}

func (x *TabsUsage) ProtoReflect() protoreflect.Message {
	mi := &file_bento_reports_v1_usage_proto_msgTypes[114]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*TabsUsage) Descriptor() ([]byte, []int) {
	return file_bento_reports_v1_usage_proto_rawDescGZIP(), []int{114}
}

func (x *TabsUsage) GetOpened() *TabsOpened {
	if x != nil {
		return x.Opened
	}
	return nil
}

func (x *TabsUsage) GetClosed() uint32 {
	if x != nil {
		return x.Closed
	}
	return 0
}

func (x *TabsUsage) GetReopened() uint32 {
	if x != nil {
		return x.Reopened
	}
	return 0
}

func (x *TabsUsage) GetUndoneFromBalloon() uint32 {
	if x != nil {
		return x.UndoneFromBalloon
	}
	return 0
}

func (x *TabsUsage) GetPaneSplit() uint32 {
	if x != nil {
		return x.PaneSplit
	}
	return 0
}

func (x *TabsUsage) GetToolWindowShown() *TabsToolWindowShown {
	if x != nil {
		return x.ToolWindowShown
	}
	return nil
}

func (x *TabsUsage) GetToolWindowMovedTo() *TabsToolWindowMovedTo {
	if x != nil {
		return x.ToolWindowMovedTo
	}
	return nil
}

type TabsToolWindowMovedTo struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	LeftTop       uint32                 `protobuf:"varint,1,opt,name=left_top,json=leftTop,proto3" json:"left_top,omitempty"`
	LeftBottom    uint32                 `protobuf:"varint,2,opt,name=left_bottom,json=leftBottom,proto3" json:"left_bottom,omitempty"`
	RightTop      uint32                 `protobuf:"varint,3,opt,name=right_top,json=rightTop,proto3" json:"right_top,omitempty"`
	RightBottom   uint32                 `protobuf:"varint,4,opt,name=right_bottom,json=rightBottom,proto3" json:"right_bottom,omitempty"`
	BottomLeft    uint32                 `protobuf:"varint,5,opt,name=bottom_left,json=bottomLeft,proto3" json:"bottom_left,omitempty"`
	BottomRight   uint32                 `protobuf:"varint,6,opt,name=bottom_right,json=bottomRight,proto3" json:"bottom_right,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *TabsToolWindowMovedTo) Reset() {
	*x = TabsToolWindowMovedTo{}
	mi := &file_bento_reports_v1_usage_proto_msgTypes[115]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *TabsToolWindowMovedTo) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*TabsToolWindowMovedTo) ProtoMessage() {}

func (x *TabsToolWindowMovedTo) ProtoReflect() protoreflect.Message {
	mi := &file_bento_reports_v1_usage_proto_msgTypes[115]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*TabsToolWindowMovedTo) Descriptor() ([]byte, []int) {
	return file_bento_reports_v1_usage_proto_rawDescGZIP(), []int{115}
}

func (x *TabsToolWindowMovedTo) GetLeftTop() uint32 {
	if x != nil {
		return x.LeftTop
	}
	return 0
}

func (x *TabsToolWindowMovedTo) GetLeftBottom() uint32 {
	if x != nil {
		return x.LeftBottom
	}
	return 0
}

func (x *TabsToolWindowMovedTo) GetRightTop() uint32 {
	if x != nil {
		return x.RightTop
	}
	return 0
}

func (x *TabsToolWindowMovedTo) GetRightBottom() uint32 {
	if x != nil {
		return x.RightBottom
	}
	return 0
}

func (x *TabsToolWindowMovedTo) GetBottomLeft() uint32 {
	if x != nil {
		return x.BottomLeft
	}
	return 0
}

func (x *TabsToolWindowMovedTo) GetBottomRight() uint32 {
	if x != nil {
		return x.BottomRight
	}
	return 0
}

type TabsOpened struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	Shell         uint32                 `protobuf:"varint,1,opt,name=shell,proto3" json:"shell,omitempty"`
	Editor        uint32                 `protobuf:"varint,2,opt,name=editor,proto3" json:"editor,omitempty"`
	PullRequest   uint32                 `protobuf:"varint,3,opt,name=pull_request,json=pullRequest,proto3" json:"pull_request,omitempty"`
	Issue         uint32                 `protobuf:"varint,4,opt,name=issue,proto3" json:"issue,omitempty"`
	Sandbox       uint32                 `protobuf:"varint,5,opt,name=sandbox,proto3" json:"sandbox,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *TabsOpened) Reset() {
	*x = TabsOpened{}
	mi := &file_bento_reports_v1_usage_proto_msgTypes[116]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *TabsOpened) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*TabsOpened) ProtoMessage() {}

func (x *TabsOpened) ProtoReflect() protoreflect.Message {
	mi := &file_bento_reports_v1_usage_proto_msgTypes[116]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*TabsOpened) Descriptor() ([]byte, []int) {
	return file_bento_reports_v1_usage_proto_rawDescGZIP(), []int{116}
}

func (x *TabsOpened) GetShell() uint32 {
	if x != nil {
		return x.Shell
	}
	return 0
}

func (x *TabsOpened) GetEditor() uint32 {
	if x != nil {
		return x.Editor
	}
	return 0
}

func (x *TabsOpened) GetPullRequest() uint32 {
	if x != nil {
		return x.PullRequest
	}
	return 0
}

func (x *TabsOpened) GetIssue() uint32 {
	if x != nil {
		return x.Issue
	}
	return 0
}

func (x *TabsOpened) GetSandbox() uint32 {
	if x != nil {
		return x.Sandbox
	}
	return 0
}

type TabsToolWindowShown struct {
	state          protoimpl.MessageState `protogen:"open.v1"`
	Agents         uint32                 `protobuf:"varint,1,opt,name=agents,proto3" json:"agents,omitempty"`
	Commit         uint32                 `protobuf:"varint,2,opt,name=commit,proto3" json:"commit,omitempty"`
	Compose        uint32                 `protobuf:"varint,3,opt,name=compose,proto3" json:"compose,omitempty"`
	Concierge      uint32                 `protobuf:"varint,4,opt,name=concierge,proto3" json:"concierge,omitempty"`
	Worktree       uint32                 `protobuf:"varint,5,opt,name=worktree,proto3" json:"worktree,omitempty"`
	PullRequests   uint32                 `protobuf:"varint,6,opt,name=pull_requests,json=pullRequests,proto3" json:"pull_requests,omitempty"`
	Spaces         uint32                 `protobuf:"varint,7,opt,name=spaces,proto3" json:"spaces,omitempty"`
	Terminal       uint32                 `protobuf:"varint,8,opt,name=terminal,proto3" json:"terminal,omitempty"`
	TerminalWindow uint32                 `protobuf:"varint,9,opt,name=terminal_window,json=terminalWindow,proto3" json:"terminal_window,omitempty"`
	FindWindow     uint32                 `protobuf:"varint,10,opt,name=find_window,json=findWindow,proto3" json:"find_window,omitempty"`
	unknownFields  protoimpl.UnknownFields
	sizeCache      protoimpl.SizeCache
}

func (x *TabsToolWindowShown) Reset() {
	*x = TabsToolWindowShown{}
	mi := &file_bento_reports_v1_usage_proto_msgTypes[117]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *TabsToolWindowShown) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*TabsToolWindowShown) ProtoMessage() {}

func (x *TabsToolWindowShown) ProtoReflect() protoreflect.Message {
	mi := &file_bento_reports_v1_usage_proto_msgTypes[117]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*TabsToolWindowShown) Descriptor() ([]byte, []int) {
	return file_bento_reports_v1_usage_proto_rawDescGZIP(), []int{117}
}

func (x *TabsToolWindowShown) GetAgents() uint32 {
	if x != nil {
		return x.Agents
	}
	return 0
}

func (x *TabsToolWindowShown) GetCommit() uint32 {
	if x != nil {
		return x.Commit
	}
	return 0
}

func (x *TabsToolWindowShown) GetCompose() uint32 {
	if x != nil {
		return x.Compose
	}
	return 0
}

func (x *TabsToolWindowShown) GetConcierge() uint32 {
	if x != nil {
		return x.Concierge
	}
	return 0
}

func (x *TabsToolWindowShown) GetWorktree() uint32 {
	if x != nil {
		return x.Worktree
	}
	return 0
}

func (x *TabsToolWindowShown) GetPullRequests() uint32 {
	if x != nil {
		return x.PullRequests
	}
	return 0
}

func (x *TabsToolWindowShown) GetSpaces() uint32 {
	if x != nil {
		return x.Spaces
	}
	return 0
}

func (x *TabsToolWindowShown) GetTerminal() uint32 {
	if x != nil {
		return x.Terminal
	}
	return 0
}

func (x *TabsToolWindowShown) GetTerminalWindow() uint32 {
	if x != nil {
		return x.TerminalWindow
	}
	return 0
}

func (x *TabsToolWindowShown) GetFindWindow() uint32 {
	if x != nil {
		return x.FindWindow
	}
	return 0
}

type DiffsUsage struct {
	state           protoimpl.MessageState `protogen:"open.v1"`
	Opened          uint32                 `protobuf:"varint,1,opt,name=opened,proto3" json:"opened,omitempty"`
	CommitsCompared uint32                 `protobuf:"varint,2,opt,name=commits_compared,json=commitsCompared,proto3" json:"commits_compared,omitempty"`
	AgentBeside     uint32                 `protobuf:"varint,4,opt,name=agent_beside,json=agentBeside,proto3" json:"agent_beside,omitempty"`
	unknownFields   protoimpl.UnknownFields
	sizeCache       protoimpl.SizeCache
}

func (x *DiffsUsage) Reset() {
	*x = DiffsUsage{}
	mi := &file_bento_reports_v1_usage_proto_msgTypes[118]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *DiffsUsage) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*DiffsUsage) ProtoMessage() {}

func (x *DiffsUsage) ProtoReflect() protoreflect.Message {
	mi := &file_bento_reports_v1_usage_proto_msgTypes[118]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*DiffsUsage) Descriptor() ([]byte, []int) {
	return file_bento_reports_v1_usage_proto_rawDescGZIP(), []int{118}
}

func (x *DiffsUsage) GetOpened() uint32 {
	if x != nil {
		return x.Opened
	}
	return 0
}

func (x *DiffsUsage) GetCommitsCompared() uint32 {
	if x != nil {
		return x.CommitsCompared
	}
	return 0
}

func (x *DiffsUsage) GetAgentBeside() uint32 {
	if x != nil {
		return x.AgentBeside
	}
	return 0
}

type EditorUsage struct {
	state                protoimpl.MessageState `protogen:"open.v1"`
	FileOpenedFrom       *EditorFileOpened      `protobuf:"bytes,1,opt,name=file_opened_from,json=fileOpenedFrom,proto3" json:"file_opened_from,omitempty"`
	ScratchFileCreated   uint32                 `protobuf:"varint,2,opt,name=scratch_file_created,json=scratchFileCreated,proto3" json:"scratch_file_created,omitempty"`
	WentToSymbol         uint32                 `protobuf:"varint,4,opt,name=went_to_symbol,json=wentToSymbol,proto3" json:"went_to_symbol,omitempty"`
	WentToDeclaration    uint32                 `protobuf:"varint,5,opt,name=went_to_declaration,json=wentToDeclaration,proto3" json:"went_to_declaration,omitempty"`
	WentToImplementation uint32                 `protobuf:"varint,6,opt,name=went_to_implementation,json=wentToImplementation,proto3" json:"went_to_implementation,omitempty"`
	UsagesFound          uint32                 `protobuf:"varint,7,opt,name=usages_found,json=usagesFound,proto3" json:"usages_found,omitempty"`
	BlameShown           uint32                 `protobuf:"varint,8,opt,name=blame_shown,json=blameShown,proto3" json:"blame_shown,omitempty"`
	MarkdownViewSwitched uint32                 `protobuf:"varint,10,opt,name=markdown_view_switched,json=markdownViewSwitched,proto3" json:"markdown_view_switched,omitempty"`
	FileCreatedInTree    uint32                 `protobuf:"varint,11,opt,name=file_created_in_tree,json=fileCreatedInTree,proto3" json:"file_created_in_tree,omitempty"`
	FilesEdited          *EditorFilesEdited     `protobuf:"bytes,12,opt,name=files_edited,json=filesEdited,proto3" json:"files_edited,omitempty"`
	LanguageServers      *EditorLanguageServers `protobuf:"bytes,13,opt,name=language_servers,json=languageServers,proto3" json:"language_servers,omitempty"`
	unknownFields        protoimpl.UnknownFields
	sizeCache            protoimpl.SizeCache
}

func (x *EditorUsage) Reset() {
	*x = EditorUsage{}
	mi := &file_bento_reports_v1_usage_proto_msgTypes[119]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *EditorUsage) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*EditorUsage) ProtoMessage() {}

func (x *EditorUsage) ProtoReflect() protoreflect.Message {
	mi := &file_bento_reports_v1_usage_proto_msgTypes[119]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*EditorUsage) Descriptor() ([]byte, []int) {
	return file_bento_reports_v1_usage_proto_rawDescGZIP(), []int{119}
}

func (x *EditorUsage) GetFileOpenedFrom() *EditorFileOpened {
	if x != nil {
		return x.FileOpenedFrom
	}
	return nil
}

func (x *EditorUsage) GetScratchFileCreated() uint32 {
	if x != nil {
		return x.ScratchFileCreated
	}
	return 0
}

func (x *EditorUsage) GetWentToSymbol() uint32 {
	if x != nil {
		return x.WentToSymbol
	}
	return 0
}

func (x *EditorUsage) GetWentToDeclaration() uint32 {
	if x != nil {
		return x.WentToDeclaration
	}
	return 0
}

func (x *EditorUsage) GetWentToImplementation() uint32 {
	if x != nil {
		return x.WentToImplementation
	}
	return 0
}

func (x *EditorUsage) GetUsagesFound() uint32 {
	if x != nil {
		return x.UsagesFound
	}
	return 0
}

func (x *EditorUsage) GetBlameShown() uint32 {
	if x != nil {
		return x.BlameShown
	}
	return 0
}

func (x *EditorUsage) GetMarkdownViewSwitched() uint32 {
	if x != nil {
		return x.MarkdownViewSwitched
	}
	return 0
}

func (x *EditorUsage) GetFileCreatedInTree() uint32 {
	if x != nil {
		return x.FileCreatedInTree
	}
	return 0
}

func (x *EditorUsage) GetFilesEdited() *EditorFilesEdited {
	if x != nil {
		return x.FilesEdited
	}
	return nil
}

func (x *EditorUsage) GetLanguageServers() *EditorLanguageServers {
	if x != nil {
		return x.LanguageServers
	}
	return nil
}

type EditorLanguageServers struct {
	state         protoimpl.MessageState             `protogen:"open.v1"`
	Installed     uint32                             `protobuf:"varint,1,opt,name=installed,proto3" json:"installed,omitempty"`
	Updated       uint32                             `protobuf:"varint,2,opt,name=updated,proto3" json:"updated,omitempty"`
	InstallFailed *EditorLanguageServerInstallFailed `protobuf:"bytes,3,opt,name=install_failed,json=installFailed,proto3" json:"install_failed,omitempty"`
	NotNow        uint32                             `protobuf:"varint,4,opt,name=not_now,json=notNow,proto3" json:"not_now,omitempty"`
	KeptOlder     uint32                             `protobuf:"varint,5,opt,name=kept_older,json=keptOlder,proto3" json:"kept_older,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *EditorLanguageServers) Reset() {
	*x = EditorLanguageServers{}
	mi := &file_bento_reports_v1_usage_proto_msgTypes[120]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *EditorLanguageServers) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*EditorLanguageServers) ProtoMessage() {}

func (x *EditorLanguageServers) ProtoReflect() protoreflect.Message {
	mi := &file_bento_reports_v1_usage_proto_msgTypes[120]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*EditorLanguageServers) Descriptor() ([]byte, []int) {
	return file_bento_reports_v1_usage_proto_rawDescGZIP(), []int{120}
}

func (x *EditorLanguageServers) GetInstalled() uint32 {
	if x != nil {
		return x.Installed
	}
	return 0
}

func (x *EditorLanguageServers) GetUpdated() uint32 {
	if x != nil {
		return x.Updated
	}
	return 0
}

func (x *EditorLanguageServers) GetInstallFailed() *EditorLanguageServerInstallFailed {
	if x != nil {
		return x.InstallFailed
	}
	return nil
}

func (x *EditorLanguageServers) GetNotNow() uint32 {
	if x != nil {
		return x.NotNow
	}
	return 0
}

func (x *EditorLanguageServers) GetKeptOlder() uint32 {
	if x != nil {
		return x.KeptOlder
	}
	return 0
}

type EditorLanguageServerInstallFailed struct {
	state            protoimpl.MessageState `protogen:"open.v1"`
	DownloadFailed   uint32                 `protobuf:"varint,1,opt,name=download_failed,json=downloadFailed,proto3" json:"download_failed,omitempty"`
	NotTheFilePinned uint32                 `protobuf:"varint,2,opt,name=not_the_file_pinned,json=notTheFilePinned,proto3" json:"not_the_file_pinned,omitempty"`
	Other            uint32                 `protobuf:"varint,3,opt,name=other,proto3" json:"other,omitempty"`
	unknownFields    protoimpl.UnknownFields
	sizeCache        protoimpl.SizeCache
}

func (x *EditorLanguageServerInstallFailed) Reset() {
	*x = EditorLanguageServerInstallFailed{}
	mi := &file_bento_reports_v1_usage_proto_msgTypes[121]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *EditorLanguageServerInstallFailed) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*EditorLanguageServerInstallFailed) ProtoMessage() {}

func (x *EditorLanguageServerInstallFailed) ProtoReflect() protoreflect.Message {
	mi := &file_bento_reports_v1_usage_proto_msgTypes[121]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*EditorLanguageServerInstallFailed) Descriptor() ([]byte, []int) {
	return file_bento_reports_v1_usage_proto_rawDescGZIP(), []int{121}
}

func (x *EditorLanguageServerInstallFailed) GetDownloadFailed() uint32 {
	if x != nil {
		return x.DownloadFailed
	}
	return 0
}

func (x *EditorLanguageServerInstallFailed) GetNotTheFilePinned() uint32 {
	if x != nil {
		return x.NotTheFilePinned
	}
	return 0
}

func (x *EditorLanguageServerInstallFailed) GetOther() uint32 {
	if x != nil {
		return x.Other
	}
	return 0
}

type EditorFileOpened struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	GoToFile      uint32                 `protobuf:"varint,1,opt,name=go_to_file,json=goToFile,proto3" json:"go_to_file,omitempty"`
	FileTree      uint32                 `protobuf:"varint,2,opt,name=file_tree,json=fileTree,proto3" json:"file_tree,omitempty"`
	Link          uint32                 `protobuf:"varint,3,opt,name=link,proto3" json:"link,omitempty"`
	SearchResult  uint32                 `protobuf:"varint,4,opt,name=search_result,json=searchResult,proto3" json:"search_result,omitempty"`
	Diff          uint32                 `protobuf:"varint,5,opt,name=diff,proto3" json:"diff,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *EditorFileOpened) Reset() {
	*x = EditorFileOpened{}
	mi := &file_bento_reports_v1_usage_proto_msgTypes[122]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *EditorFileOpened) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*EditorFileOpened) ProtoMessage() {}

func (x *EditorFileOpened) ProtoReflect() protoreflect.Message {
	mi := &file_bento_reports_v1_usage_proto_msgTypes[122]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*EditorFileOpened) Descriptor() ([]byte, []int) {
	return file_bento_reports_v1_usage_proto_rawDescGZIP(), []int{122}
}

func (x *EditorFileOpened) GetGoToFile() uint32 {
	if x != nil {
		return x.GoToFile
	}
	return 0
}

func (x *EditorFileOpened) GetFileTree() uint32 {
	if x != nil {
		return x.FileTree
	}
	return 0
}

func (x *EditorFileOpened) GetLink() uint32 {
	if x != nil {
		return x.Link
	}
	return 0
}

func (x *EditorFileOpened) GetSearchResult() uint32 {
	if x != nil {
		return x.SearchResult
	}
	return 0
}

func (x *EditorFileOpened) GetDiff() uint32 {
	if x != nil {
		return x.Diff
	}
	return 0
}

type EditorFilesEdited struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	In            *EditorFilesEditedIn   `protobuf:"bytes,1,opt,name=in,proto3" json:"in,omitempty"`
	Kind          *EditorFilesEditedKind `protobuf:"bytes,2,opt,name=kind,proto3" json:"kind,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *EditorFilesEdited) Reset() {
	*x = EditorFilesEdited{}
	mi := &file_bento_reports_v1_usage_proto_msgTypes[123]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *EditorFilesEdited) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*EditorFilesEdited) ProtoMessage() {}

func (x *EditorFilesEdited) ProtoReflect() protoreflect.Message {
	mi := &file_bento_reports_v1_usage_proto_msgTypes[123]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*EditorFilesEdited) Descriptor() ([]byte, []int) {
	return file_bento_reports_v1_usage_proto_rawDescGZIP(), []int{123}
}

func (x *EditorFilesEdited) GetIn() *EditorFilesEditedIn {
	if x != nil {
		return x.In
	}
	return nil
}

func (x *EditorFilesEdited) GetKind() *EditorFilesEditedKind {
	if x != nil {
		return x.Kind
	}
	return nil
}

type EditorFilesEditedIn struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	Editor        uint32                 `protobuf:"varint,1,opt,name=editor,proto3" json:"editor,omitempty"`
	DiffTab       uint32                 `protobuf:"varint,2,opt,name=diff_tab,json=diffTab,proto3" json:"diff_tab,omitempty"`
	ShipCard      uint32                 `protobuf:"varint,3,opt,name=ship_card,json=shipCard,proto3" json:"ship_card,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *EditorFilesEditedIn) Reset() {
	*x = EditorFilesEditedIn{}
	mi := &file_bento_reports_v1_usage_proto_msgTypes[124]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *EditorFilesEditedIn) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*EditorFilesEditedIn) ProtoMessage() {}

func (x *EditorFilesEditedIn) ProtoReflect() protoreflect.Message {
	mi := &file_bento_reports_v1_usage_proto_msgTypes[124]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*EditorFilesEditedIn) Descriptor() ([]byte, []int) {
	return file_bento_reports_v1_usage_proto_rawDescGZIP(), []int{124}
}

func (x *EditorFilesEditedIn) GetEditor() uint32 {
	if x != nil {
		return x.Editor
	}
	return 0
}

func (x *EditorFilesEditedIn) GetDiffTab() uint32 {
	if x != nil {
		return x.DiffTab
	}
	return 0
}

func (x *EditorFilesEditedIn) GetShipCard() uint32 {
	if x != nil {
		return x.ShipCard
	}
	return 0
}

type EditorFilesEditedKind struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	Code          uint32                 `protobuf:"varint,1,opt,name=code,proto3" json:"code,omitempty"`
	Markdown      uint32                 `protobuf:"varint,2,opt,name=markdown,proto3" json:"markdown,omitempty"`
	Other         uint32                 `protobuf:"varint,3,opt,name=other,proto3" json:"other,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *EditorFilesEditedKind) Reset() {
	*x = EditorFilesEditedKind{}
	mi := &file_bento_reports_v1_usage_proto_msgTypes[125]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *EditorFilesEditedKind) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*EditorFilesEditedKind) ProtoMessage() {}

func (x *EditorFilesEditedKind) ProtoReflect() protoreflect.Message {
	mi := &file_bento_reports_v1_usage_proto_msgTypes[125]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*EditorFilesEditedKind) Descriptor() ([]byte, []int) {
	return file_bento_reports_v1_usage_proto_rawDescGZIP(), []int{125}
}

func (x *EditorFilesEditedKind) GetCode() uint32 {
	if x != nil {
		return x.Code
	}
	return 0
}

func (x *EditorFilesEditedKind) GetMarkdown() uint32 {
	if x != nil {
		return x.Markdown
	}
	return 0
}

func (x *EditorFilesEditedKind) GetOther() uint32 {
	if x != nil {
		return x.Other
	}
	return 0
}

type SettingsUsage struct {
	state           protoimpl.MessageState `protogen:"open.v1"`
	PageOpened      *SettingsOpened        `protobuf:"bytes,1,opt,name=page_opened,json=pageOpened,proto3" json:"page_opened,omitempty"`
	Changed         uint32                 `protobuf:"varint,2,opt,name=changed,proto3" json:"changed,omitempty"`
	ShortcutChanged uint32                 `protobuf:"varint,3,opt,name=shortcut_changed,json=shortcutChanged,proto3" json:"shortcut_changed,omitempty"`
	unknownFields   protoimpl.UnknownFields
	sizeCache       protoimpl.SizeCache
}

func (x *SettingsUsage) Reset() {
	*x = SettingsUsage{}
	mi := &file_bento_reports_v1_usage_proto_msgTypes[126]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *SettingsUsage) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*SettingsUsage) ProtoMessage() {}

func (x *SettingsUsage) ProtoReflect() protoreflect.Message {
	mi := &file_bento_reports_v1_usage_proto_msgTypes[126]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*SettingsUsage) Descriptor() ([]byte, []int) {
	return file_bento_reports_v1_usage_proto_rawDescGZIP(), []int{126}
}

func (x *SettingsUsage) GetPageOpened() *SettingsOpened {
	if x != nil {
		return x.PageOpened
	}
	return nil
}

func (x *SettingsUsage) GetChanged() uint32 {
	if x != nil {
		return x.Changed
	}
	return 0
}

func (x *SettingsUsage) GetShortcutChanged() uint32 {
	if x != nil {
		return x.ShortcutChanged
	}
	return 0
}

type SettingsOpened struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	General       uint32                 `protobuf:"varint,1,opt,name=general,proto3" json:"general,omitempty"`
	Notifications uint32                 `protobuf:"varint,2,opt,name=notifications,proto3" json:"notifications,omitempty"`
	Keymap        uint32                 `protobuf:"varint,3,opt,name=keymap,proto3" json:"keymap,omitempty"`
	Terminal      uint32                 `protobuf:"varint,4,opt,name=terminal,proto3" json:"terminal,omitempty"`
	Editor        uint32                 `protobuf:"varint,5,opt,name=editor,proto3" json:"editor,omitempty"`
	Diff          uint32                 `protobuf:"varint,6,opt,name=diff,proto3" json:"diff,omitempty"`
	Review        uint32                 `protobuf:"varint,7,opt,name=review,proto3" json:"review,omitempty"`
	PullRequests  uint32                 `protobuf:"varint,8,opt,name=pull_requests,json=pullRequests,proto3" json:"pull_requests,omitempty"`
	Worktrees     uint32                 `protobuf:"varint,9,opt,name=worktrees,proto3" json:"worktrees,omitempty"`
	Accounts      uint32                 `protobuf:"varint,10,opt,name=accounts,proto3" json:"accounts,omitempty"`
	Sandboxing    uint32                 `protobuf:"varint,11,opt,name=sandboxing,proto3" json:"sandboxing,omitempty"`
	Github        uint32                 `protobuf:"varint,12,opt,name=github,proto3" json:"github,omitempty"`
	Search        uint32                 `protobuf:"varint,13,opt,name=search,proto3" json:"search,omitempty"`
	Usage         uint32                 `protobuf:"varint,14,opt,name=usage,proto3" json:"usage,omitempty"`
	Beta          uint32                 `protobuf:"varint,15,opt,name=beta,proto3" json:"beta,omitempty"`
	Debug         uint32                 `protobuf:"varint,16,opt,name=debug,proto3" json:"debug,omitempty"`
	Concierge     uint32                 `protobuf:"varint,17,opt,name=concierge,proto3" json:"concierge,omitempty"`
	Permissions   uint32                 `protobuf:"varint,18,opt,name=permissions,proto3" json:"permissions,omitempty"`
	McpSignIns    uint32                 `protobuf:"varint,19,opt,name=mcp_sign_ins,json=mcpSignIns,proto3" json:"mcp_sign_ins,omitempty"`
	History       uint32                 `protobuf:"varint,20,opt,name=history,proto3" json:"history,omitempty"`
	Analytics     uint32                 `protobuf:"varint,21,opt,name=analytics,proto3" json:"analytics,omitempty"`
	Spaces        uint32                 `protobuf:"varint,22,opt,name=spaces,proto3" json:"spaces,omitempty"`
	Gitlab        uint32                 `protobuf:"varint,23,opt,name=gitlab,proto3" json:"gitlab,omitempty"`
	Agents        uint32                 `protobuf:"varint,24,opt,name=agents,proto3" json:"agents,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *SettingsOpened) Reset() {
	*x = SettingsOpened{}
	mi := &file_bento_reports_v1_usage_proto_msgTypes[127]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *SettingsOpened) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*SettingsOpened) ProtoMessage() {}

func (x *SettingsOpened) ProtoReflect() protoreflect.Message {
	mi := &file_bento_reports_v1_usage_proto_msgTypes[127]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*SettingsOpened) Descriptor() ([]byte, []int) {
	return file_bento_reports_v1_usage_proto_rawDescGZIP(), []int{127}
}

func (x *SettingsOpened) GetGeneral() uint32 {
	if x != nil {
		return x.General
	}
	return 0
}

func (x *SettingsOpened) GetNotifications() uint32 {
	if x != nil {
		return x.Notifications
	}
	return 0
}

func (x *SettingsOpened) GetKeymap() uint32 {
	if x != nil {
		return x.Keymap
	}
	return 0
}

func (x *SettingsOpened) GetTerminal() uint32 {
	if x != nil {
		return x.Terminal
	}
	return 0
}

func (x *SettingsOpened) GetEditor() uint32 {
	if x != nil {
		return x.Editor
	}
	return 0
}

func (x *SettingsOpened) GetDiff() uint32 {
	if x != nil {
		return x.Diff
	}
	return 0
}

func (x *SettingsOpened) GetReview() uint32 {
	if x != nil {
		return x.Review
	}
	return 0
}

func (x *SettingsOpened) GetPullRequests() uint32 {
	if x != nil {
		return x.PullRequests
	}
	return 0
}

func (x *SettingsOpened) GetWorktrees() uint32 {
	if x != nil {
		return x.Worktrees
	}
	return 0
}

func (x *SettingsOpened) GetAccounts() uint32 {
	if x != nil {
		return x.Accounts
	}
	return 0
}

func (x *SettingsOpened) GetSandboxing() uint32 {
	if x != nil {
		return x.Sandboxing
	}
	return 0
}

func (x *SettingsOpened) GetGithub() uint32 {
	if x != nil {
		return x.Github
	}
	return 0
}

func (x *SettingsOpened) GetSearch() uint32 {
	if x != nil {
		return x.Search
	}
	return 0
}

func (x *SettingsOpened) GetUsage() uint32 {
	if x != nil {
		return x.Usage
	}
	return 0
}

func (x *SettingsOpened) GetBeta() uint32 {
	if x != nil {
		return x.Beta
	}
	return 0
}

func (x *SettingsOpened) GetDebug() uint32 {
	if x != nil {
		return x.Debug
	}
	return 0
}

func (x *SettingsOpened) GetConcierge() uint32 {
	if x != nil {
		return x.Concierge
	}
	return 0
}

func (x *SettingsOpened) GetPermissions() uint32 {
	if x != nil {
		return x.Permissions
	}
	return 0
}

func (x *SettingsOpened) GetMcpSignIns() uint32 {
	if x != nil {
		return x.McpSignIns
	}
	return 0
}

func (x *SettingsOpened) GetHistory() uint32 {
	if x != nil {
		return x.History
	}
	return 0
}

func (x *SettingsOpened) GetAnalytics() uint32 {
	if x != nil {
		return x.Analytics
	}
	return 0
}

func (x *SettingsOpened) GetSpaces() uint32 {
	if x != nil {
		return x.Spaces
	}
	return 0
}

func (x *SettingsOpened) GetGitlab() uint32 {
	if x != nil {
		return x.Gitlab
	}
	return 0
}

func (x *SettingsOpened) GetAgents() uint32 {
	if x != nil {
		return x.Agents
	}
	return 0
}

type NotificationsUsage struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	Muted         uint32                 `protobuf:"varint,1,opt,name=muted,proto3" json:"muted,omitempty"`
	AllDismissed  uint32                 `protobuf:"varint,2,opt,name=all_dismissed,json=allDismissed,proto3" json:"all_dismissed,omitempty"`
	CutWordsShown uint32                 `protobuf:"varint,3,opt,name=cut_words_shown,json=cutWordsShown,proto3" json:"cut_words_shown,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *NotificationsUsage) Reset() {
	*x = NotificationsUsage{}
	mi := &file_bento_reports_v1_usage_proto_msgTypes[128]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *NotificationsUsage) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*NotificationsUsage) ProtoMessage() {}

func (x *NotificationsUsage) ProtoReflect() protoreflect.Message {
	mi := &file_bento_reports_v1_usage_proto_msgTypes[128]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*NotificationsUsage) Descriptor() ([]byte, []int) {
	return file_bento_reports_v1_usage_proto_rawDescGZIP(), []int{128}
}

func (x *NotificationsUsage) GetMuted() uint32 {
	if x != nil {
		return x.Muted
	}
	return 0
}

func (x *NotificationsUsage) GetAllDismissed() uint32 {
	if x != nil {
		return x.AllDismissed
	}
	return 0
}

func (x *NotificationsUsage) GetCutWordsShown() uint32 {
	if x != nil {
		return x.CutWordsShown
	}
	return 0
}

type ToolReadsUsage struct {
	state                  protoimpl.MessageState `protogen:"open.v1"`
	AgentList              uint32                 `protobuf:"varint,1,opt,name=agent_list,json=agentList,proto3" json:"agent_list,omitempty"`
	AgentDetails           uint32                 `protobuf:"varint,2,opt,name=agent_details,json=agentDetails,proto3" json:"agent_details,omitempty"`
	ApprovalCard           uint32                 `protobuf:"varint,3,opt,name=approval_card,json=approvalCard,proto3" json:"approval_card,omitempty"`
	WorktreeChanges        uint32                 `protobuf:"varint,4,opt,name=worktree_changes,json=worktreeChanges,proto3" json:"worktree_changes,omitempty"`
	CpuUse                 uint32                 `protobuf:"varint,5,opt,name=cpu_use,json=cpuUse,proto3" json:"cpu_use,omitempty"`
	SettingsHistory        uint32                 `protobuf:"varint,6,opt,name=settings_history,json=settingsHistory,proto3" json:"settings_history,omitempty"`
	Issue                  uint32                 `protobuf:"varint,7,opt,name=issue,proto3" json:"issue,omitempty"`
	PullRequest            uint32                 `protobuf:"varint,8,opt,name=pull_request,json=pullRequest,proto3" json:"pull_request,omitempty"`
	Sandboxes              uint32                 `protobuf:"varint,9,opt,name=sandboxes,proto3" json:"sandboxes,omitempty"`
	Settings               uint32                 `protobuf:"varint,10,opt,name=settings,proto3" json:"settings,omitempty"`
	ReviewRules            uint32                 `protobuf:"varint,11,opt,name=review_rules,json=reviewRules,proto3" json:"review_rules,omitempty"`
	SpaceSettingsFile      uint32                 `protobuf:"varint,12,opt,name=space_settings_file,json=spaceSettingsFile,proto3" json:"space_settings_file,omitempty"`
	SandboxToolSource      uint32                 `protobuf:"varint,13,opt,name=sandbox_tool_source,json=sandboxToolSource,proto3" json:"sandbox_tool_source,omitempty"`
	TokenUsage             uint32                 `protobuf:"varint,14,opt,name=token_usage,json=tokenUsage,proto3" json:"token_usage,omitempty"`
	AccountList            uint32                 `protobuf:"varint,15,opt,name=account_list,json=accountList,proto3" json:"account_list,omitempty"`
	PermissionList         uint32                 `protobuf:"varint,16,opt,name=permission_list,json=permissionList,proto3" json:"permission_list,omitempty"`
	McpServerList          uint32                 `protobuf:"varint,17,opt,name=mcp_server_list,json=mcpServerList,proto3" json:"mcp_server_list,omitempty"`
	PullRequestList        uint32                 `protobuf:"varint,18,opt,name=pull_request_list,json=pullRequestList,proto3" json:"pull_request_list,omitempty"`
	SpaceList              uint32                 `protobuf:"varint,19,opt,name=space_list,json=spaceList,proto3" json:"space_list,omitempty"`
	SandboxToolSuggestions uint32                 `protobuf:"varint,20,opt,name=sandbox_tool_suggestions,json=sandboxToolSuggestions,proto3" json:"sandbox_tool_suggestions,omitempty"`
	WorktreeList           uint32                 `protobuf:"varint,21,opt,name=worktree_list,json=worktreeList,proto3" json:"worktree_list,omitempty"`
	ProjectFile            uint32                 `protobuf:"varint,22,opt,name=project_file,json=projectFile,proto3" json:"project_file,omitempty"`
	ProjectFilesSearched   uint32                 `protobuf:"varint,23,opt,name=project_files_searched,json=projectFilesSearched,proto3" json:"project_files_searched,omitempty"`
	ShellOutput            uint32                 `protobuf:"varint,24,opt,name=shell_output,json=shellOutput,proto3" json:"shell_output,omitempty"`
	TerminalScreen         uint32                 `protobuf:"varint,25,opt,name=terminal_screen,json=terminalScreen,proto3" json:"terminal_screen,omitempty"`
	SandboxToolsSearched   uint32                 `protobuf:"varint,26,opt,name=sandbox_tools_searched,json=sandboxToolsSearched,proto3" json:"sandbox_tools_searched,omitempty"`
	RepositoryLookedUp     uint32                 `protobuf:"varint,27,opt,name=repository_looked_up,json=repositoryLookedUp,proto3" json:"repository_looked_up,omitempty"`
	FolderChecked          uint32                 `protobuf:"varint,28,opt,name=folder_checked,json=folderChecked,proto3" json:"folder_checked,omitempty"`
	MacChecked             uint32                 `protobuf:"varint,29,opt,name=mac_checked,json=macChecked,proto3" json:"mac_checked,omitempty"`
	SpaceSettingsChecked   uint32                 `protobuf:"varint,30,opt,name=space_settings_checked,json=spaceSettingsChecked,proto3" json:"space_settings_checked,omitempty"`
	RemoteEnvironmentList  uint32                 `protobuf:"varint,31,opt,name=remote_environment_list,json=remoteEnvironmentList,proto3" json:"remote_environment_list,omitempty"`
	PortsListed            uint32                 `protobuf:"varint,32,opt,name=ports_listed,json=portsListed,proto3" json:"ports_listed,omitempty"`
	Daemon                 uint32                 `protobuf:"varint,33,opt,name=daemon,proto3" json:"daemon,omitempty"`
	DocsSearched           uint32                 `protobuf:"varint,34,opt,name=docs_searched,json=docsSearched,proto3" json:"docs_searched,omitempty"`
	DocsPage               uint32                 `protobuf:"varint,35,opt,name=docs_page,json=docsPage,proto3" json:"docs_page,omitempty"`
	DocsListed             uint32                 `protobuf:"varint,36,opt,name=docs_listed,json=docsListed,proto3" json:"docs_listed,omitempty"`
	LanguageServerLog      uint32                 `protobuf:"varint,37,opt,name=language_server_log,json=languageServerLog,proto3" json:"language_server_log,omitempty"`
	Problems               uint32                 `protobuf:"varint,38,opt,name=problems,proto3" json:"problems,omitempty"`
	SandboxTried           uint32                 `protobuf:"varint,39,opt,name=sandbox_tried,json=sandboxTried,proto3" json:"sandbox_tried,omitempty"`
	unknownFields          protoimpl.UnknownFields
	sizeCache              protoimpl.SizeCache
}

func (x *ToolReadsUsage) Reset() {
	*x = ToolReadsUsage{}
	mi := &file_bento_reports_v1_usage_proto_msgTypes[129]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *ToolReadsUsage) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*ToolReadsUsage) ProtoMessage() {}

func (x *ToolReadsUsage) ProtoReflect() protoreflect.Message {
	mi := &file_bento_reports_v1_usage_proto_msgTypes[129]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*ToolReadsUsage) Descriptor() ([]byte, []int) {
	return file_bento_reports_v1_usage_proto_rawDescGZIP(), []int{129}
}

func (x *ToolReadsUsage) GetAgentList() uint32 {
	if x != nil {
		return x.AgentList
	}
	return 0
}

func (x *ToolReadsUsage) GetAgentDetails() uint32 {
	if x != nil {
		return x.AgentDetails
	}
	return 0
}

func (x *ToolReadsUsage) GetApprovalCard() uint32 {
	if x != nil {
		return x.ApprovalCard
	}
	return 0
}

func (x *ToolReadsUsage) GetWorktreeChanges() uint32 {
	if x != nil {
		return x.WorktreeChanges
	}
	return 0
}

func (x *ToolReadsUsage) GetCpuUse() uint32 {
	if x != nil {
		return x.CpuUse
	}
	return 0
}

func (x *ToolReadsUsage) GetSettingsHistory() uint32 {
	if x != nil {
		return x.SettingsHistory
	}
	return 0
}

func (x *ToolReadsUsage) GetIssue() uint32 {
	if x != nil {
		return x.Issue
	}
	return 0
}

func (x *ToolReadsUsage) GetPullRequest() uint32 {
	if x != nil {
		return x.PullRequest
	}
	return 0
}

func (x *ToolReadsUsage) GetSandboxes() uint32 {
	if x != nil {
		return x.Sandboxes
	}
	return 0
}

func (x *ToolReadsUsage) GetSettings() uint32 {
	if x != nil {
		return x.Settings
	}
	return 0
}

func (x *ToolReadsUsage) GetReviewRules() uint32 {
	if x != nil {
		return x.ReviewRules
	}
	return 0
}

func (x *ToolReadsUsage) GetSpaceSettingsFile() uint32 {
	if x != nil {
		return x.SpaceSettingsFile
	}
	return 0
}

func (x *ToolReadsUsage) GetSandboxToolSource() uint32 {
	if x != nil {
		return x.SandboxToolSource
	}
	return 0
}

func (x *ToolReadsUsage) GetTokenUsage() uint32 {
	if x != nil {
		return x.TokenUsage
	}
	return 0
}

func (x *ToolReadsUsage) GetAccountList() uint32 {
	if x != nil {
		return x.AccountList
	}
	return 0
}

func (x *ToolReadsUsage) GetPermissionList() uint32 {
	if x != nil {
		return x.PermissionList
	}
	return 0
}

func (x *ToolReadsUsage) GetMcpServerList() uint32 {
	if x != nil {
		return x.McpServerList
	}
	return 0
}

func (x *ToolReadsUsage) GetPullRequestList() uint32 {
	if x != nil {
		return x.PullRequestList
	}
	return 0
}

func (x *ToolReadsUsage) GetSpaceList() uint32 {
	if x != nil {
		return x.SpaceList
	}
	return 0
}

func (x *ToolReadsUsage) GetSandboxToolSuggestions() uint32 {
	if x != nil {
		return x.SandboxToolSuggestions
	}
	return 0
}

func (x *ToolReadsUsage) GetWorktreeList() uint32 {
	if x != nil {
		return x.WorktreeList
	}
	return 0
}

func (x *ToolReadsUsage) GetProjectFile() uint32 {
	if x != nil {
		return x.ProjectFile
	}
	return 0
}

func (x *ToolReadsUsage) GetProjectFilesSearched() uint32 {
	if x != nil {
		return x.ProjectFilesSearched
	}
	return 0
}

func (x *ToolReadsUsage) GetShellOutput() uint32 {
	if x != nil {
		return x.ShellOutput
	}
	return 0
}

func (x *ToolReadsUsage) GetTerminalScreen() uint32 {
	if x != nil {
		return x.TerminalScreen
	}
	return 0
}

func (x *ToolReadsUsage) GetSandboxToolsSearched() uint32 {
	if x != nil {
		return x.SandboxToolsSearched
	}
	return 0
}

func (x *ToolReadsUsage) GetRepositoryLookedUp() uint32 {
	if x != nil {
		return x.RepositoryLookedUp
	}
	return 0
}

func (x *ToolReadsUsage) GetFolderChecked() uint32 {
	if x != nil {
		return x.FolderChecked
	}
	return 0
}

func (x *ToolReadsUsage) GetMacChecked() uint32 {
	if x != nil {
		return x.MacChecked
	}
	return 0
}

func (x *ToolReadsUsage) GetSpaceSettingsChecked() uint32 {
	if x != nil {
		return x.SpaceSettingsChecked
	}
	return 0
}

func (x *ToolReadsUsage) GetRemoteEnvironmentList() uint32 {
	if x != nil {
		return x.RemoteEnvironmentList
	}
	return 0
}

func (x *ToolReadsUsage) GetPortsListed() uint32 {
	if x != nil {
		return x.PortsListed
	}
	return 0
}

func (x *ToolReadsUsage) GetDaemon() uint32 {
	if x != nil {
		return x.Daemon
	}
	return 0
}

func (x *ToolReadsUsage) GetDocsSearched() uint32 {
	if x != nil {
		return x.DocsSearched
	}
	return 0
}

func (x *ToolReadsUsage) GetDocsPage() uint32 {
	if x != nil {
		return x.DocsPage
	}
	return 0
}

func (x *ToolReadsUsage) GetDocsListed() uint32 {
	if x != nil {
		return x.DocsListed
	}
	return 0
}

func (x *ToolReadsUsage) GetLanguageServerLog() uint32 {
	if x != nil {
		return x.LanguageServerLog
	}
	return 0
}

func (x *ToolReadsUsage) GetProblems() uint32 {
	if x != nil {
		return x.Problems
	}
	return 0
}

func (x *ToolReadsUsage) GetSandboxTried() uint32 {
	if x != nil {
		return x.SandboxTried
	}
	return 0
}

type ToolFailuresUsage struct {
	state                         protoimpl.MessageState `protogen:"open.v1"`
	ReadProjectFile               uint32                 `protobuf:"varint,1,opt,name=read_project_file,json=readProjectFile,proto3" json:"read_project_file,omitempty"`
	SearchProjectFiles            uint32                 `protobuf:"varint,2,opt,name=search_project_files,json=searchProjectFiles,proto3" json:"search_project_files,omitempty"`
	ListSpaces                    uint32                 `protobuf:"varint,3,opt,name=list_spaces,json=listSpaces,proto3" json:"list_spaces,omitempty"`
	ListWorktrees                 uint32                 `protobuf:"varint,4,opt,name=list_worktrees,json=listWorktrees,proto3" json:"list_worktrees,omitempty"`
	ListAgents                    uint32                 `protobuf:"varint,5,opt,name=list_agents,json=listAgents,proto3" json:"list_agents,omitempty"`
	GetAgent                      uint32                 `protobuf:"varint,6,opt,name=get_agent,json=getAgent,proto3" json:"get_agent,omitempty"`
	GetChanges                    uint32                 `protobuf:"varint,7,opt,name=get_changes,json=getChanges,proto3" json:"get_changes,omitempty"`
	ListPullRequests              uint32                 `protobuf:"varint,8,opt,name=list_pull_requests,json=listPullRequests,proto3" json:"list_pull_requests,omitempty"`
	GetPullRequest                uint32                 `protobuf:"varint,9,opt,name=get_pull_request,json=getPullRequest,proto3" json:"get_pull_request,omitempty"`
	GetIssue                      uint32                 `protobuf:"varint,10,opt,name=get_issue,json=getIssue,proto3" json:"get_issue,omitempty"`
	FindRepository                uint32                 `protobuf:"varint,11,opt,name=find_repository,json=findRepository,proto3" json:"find_repository,omitempty"`
	ListMcpServers                uint32                 `protobuf:"varint,12,opt,name=list_mcp_servers,json=listMcpServers,proto3" json:"list_mcp_servers,omitempty"`
	ProposePermission             uint32                 `protobuf:"varint,13,opt,name=propose_permission,json=proposePermission,proto3" json:"propose_permission,omitempty"`
	RequestMcpServer              uint32                 `protobuf:"varint,14,opt,name=request_mcp_server,json=requestMcpServer,proto3" json:"request_mcp_server,omitempty"`
	GetSpaceConfig                uint32                 `protobuf:"varint,15,opt,name=get_space_config,json=getSpaceConfig,proto3" json:"get_space_config,omitempty"`
	GetSpaceFile                  uint32                 `protobuf:"varint,16,opt,name=get_space_file,json=getSpaceFile,proto3" json:"get_space_file,omitempty"`
	Focus                         uint32                 `protobuf:"varint,17,opt,name=focus,proto3" json:"focus,omitempty"`
	Arrange                       uint32                 `protobuf:"varint,18,opt,name=arrange,proto3" json:"arrange,omitempty"`
	Notify                        uint32                 `protobuf:"varint,19,opt,name=notify,proto3" json:"notify,omitempty"`
	ReadTerminal                  uint32                 `protobuf:"varint,20,opt,name=read_terminal,json=readTerminal,proto3" json:"read_terminal,omitempty"`
	ReadShellOutput               uint32                 `protobuf:"varint,21,opt,name=read_shell_output,json=readShellOutput,proto3" json:"read_shell_output,omitempty"`
	ChooseSpace                   uint32                 `protobuf:"varint,22,opt,name=choose_space,json=chooseSpace,proto3" json:"choose_space,omitempty"`
	AddSpace                      uint32                 `protobuf:"varint,23,opt,name=add_space,json=addSpace,proto3" json:"add_space,omitempty"`
	StartWork                     uint32                 `protobuf:"varint,24,opt,name=start_work,json=startWork,proto3" json:"start_work,omitempty"`
	AddRemote                     uint32                 `protobuf:"varint,25,opt,name=add_remote,json=addRemote,proto3" json:"add_remote,omitempty"`
	CreateWorktrees               uint32                 `protobuf:"varint,26,opt,name=create_worktrees,json=createWorktrees,proto3" json:"create_worktrees,omitempty"`
	SendPrompts                   uint32                 `protobuf:"varint,27,opt,name=send_prompts,json=sendPrompts,proto3" json:"send_prompts,omitempty"`
	SendPullRequest               uint32                 `protobuf:"varint,28,opt,name=send_pull_request,json=sendPullRequest,proto3" json:"send_pull_request,omitempty"`
	SetReviewRules                uint32                 `protobuf:"varint,29,opt,name=set_review_rules,json=setReviewRules,proto3" json:"set_review_rules,omitempty"`
	SetSpaceFile                  uint32                 `protobuf:"varint,30,opt,name=set_space_file,json=setSpaceFile,proto3" json:"set_space_file,omitempty"`
	Rename                        uint32                 `protobuf:"varint,31,opt,name=rename,proto3" json:"rename,omitempty"`
	CloseTabs                     uint32                 `protobuf:"varint,32,opt,name=close_tabs,json=closeTabs,proto3" json:"close_tabs,omitempty"`
	OpenTabs                      uint32                 `protobuf:"varint,33,opt,name=open_tabs,json=openTabs,proto3" json:"open_tabs,omitempty"`
	InterruptAgents               uint32                 `protobuf:"varint,34,opt,name=interrupt_agents,json=interruptAgents,proto3" json:"interrupt_agents,omitempty"`
	SleepAgents                   uint32                 `protobuf:"varint,35,opt,name=sleep_agents,json=sleepAgents,proto3" json:"sleep_agents,omitempty"`
	CloseSpaces                   uint32                 `protobuf:"varint,36,opt,name=close_spaces,json=closeSpaces,proto3" json:"close_spaces,omitempty"`
	Restore                       uint32                 `protobuf:"varint,37,opt,name=restore,proto3" json:"restore,omitempty"`
	RunOnMac                      uint32                 `protobuf:"varint,38,opt,name=run_on_mac,json=runOnMac,proto3" json:"run_on_mac,omitempty"`
	Mark                          uint32                 `protobuf:"varint,39,opt,name=mark,proto3" json:"mark,omitempty"`
	Comment                       uint32                 `protobuf:"varint,40,opt,name=comment,proto3" json:"comment,omitempty"`
	MoveChanges                   uint32                 `protobuf:"varint,41,opt,name=move_changes,json=moveChanges,proto3" json:"move_changes,omitempty"`
	RemoveWorktrees               uint32                 `protobuf:"varint,42,opt,name=remove_worktrees,json=removeWorktrees,proto3" json:"remove_worktrees,omitempty"`
	KillAgents                    uint32                 `protobuf:"varint,43,opt,name=kill_agents,json=killAgents,proto3" json:"kill_agents,omitempty"`
	RestartAgents                 uint32                 `protobuf:"varint,44,opt,name=restart_agents,json=restartAgents,proto3" json:"restart_agents,omitempty"`
	ListAccounts                  uint32                 `protobuf:"varint,45,opt,name=list_accounts,json=listAccounts,proto3" json:"list_accounts,omitempty"`
	MoveToAccount                 uint32                 `protobuf:"varint,46,opt,name=move_to_account,json=moveToAccount,proto3" json:"move_to_account,omitempty"`
	MergePullRequest              uint32                 `protobuf:"varint,47,opt,name=merge_pull_request,json=mergePullRequest,proto3" json:"merge_pull_request,omitempty"`
	RequestReview                 uint32                 `protobuf:"varint,48,opt,name=request_review,json=requestReview,proto3" json:"request_review,omitempty"`
	Commit                        uint32                 `protobuf:"varint,49,opt,name=commit,proto3" json:"commit,omitempty"`
	Push                          uint32                 `protobuf:"varint,50,opt,name=push,proto3" json:"push,omitempty"`
	OpenPr                        uint32                 `protobuf:"varint,51,opt,name=open_pr,json=openPr,proto3" json:"open_pr,omitempty"`
	Rollback                      uint32                 `protobuf:"varint,52,opt,name=rollback,proto3" json:"rollback,omitempty"`
	TrackFiles                    uint32                 `protobuf:"varint,53,opt,name=track_files,json=trackFiles,proto3" json:"track_files,omitempty"`
	UpdateWorktree                uint32                 `protobuf:"varint,54,opt,name=update_worktree,json=updateWorktree,proto3" json:"update_worktree,omitempty"`
	RewriteCommits                uint32                 `protobuf:"varint,55,opt,name=rewrite_commits,json=rewriteCommits,proto3" json:"rewrite_commits,omitempty"`
	UpdatePullRequest             uint32                 `protobuf:"varint,56,opt,name=update_pull_request,json=updatePullRequest,proto3" json:"update_pull_request,omitempty"`
	UpdateIssue                   uint32                 `protobuf:"varint,57,opt,name=update_issue,json=updateIssue,proto3" json:"update_issue,omitempty"`
	OpenIssue                     uint32                 `protobuf:"varint,58,opt,name=open_issue,json=openIssue,proto3" json:"open_issue,omitempty"`
	RunCi                         uint32                 `protobuf:"varint,59,opt,name=run_ci,json=runCi,proto3" json:"run_ci,omitempty"`
	GetCard                       uint32                 `protobuf:"varint,60,opt,name=get_card,json=getCard,proto3" json:"get_card,omitempty"`
	RequestApproval               uint32                 `protobuf:"varint,61,opt,name=request_approval,json=requestApproval,proto3" json:"request_approval,omitempty"`
	WithdrawCard                  uint32                 `protobuf:"varint,62,opt,name=withdraw_card,json=withdrawCard,proto3" json:"withdraw_card,omitempty"`
	GetSettings                   uint32                 `protobuf:"varint,63,opt,name=get_settings,json=getSettings,proto3" json:"get_settings,omitempty"`
	RequestFolderRead             uint32                 `protobuf:"varint,64,opt,name=request_folder_read,json=requestFolderRead,proto3" json:"request_folder_read,omitempty"`
	CheckMac                      uint32                 `protobuf:"varint,65,opt,name=check_mac,json=checkMac,proto3" json:"check_mac,omitempty"`
	ProposeSettings               uint32                 `protobuf:"varint,66,opt,name=propose_settings,json=proposeSettings,proto3" json:"propose_settings,omitempty"`
	CheckFolder                   uint32                 `protobuf:"varint,67,opt,name=check_folder,json=checkFolder,proto3" json:"check_folder,omitempty"`
	ProposeSpace                  uint32                 `protobuf:"varint,68,opt,name=propose_space,json=proposeSpace,proto3" json:"propose_space,omitempty"`
	GetHistory                    uint32                 `protobuf:"varint,69,opt,name=get_history,json=getHistory,proto3" json:"get_history,omitempty"`
	ListGrants                    uint32                 `protobuf:"varint,70,opt,name=list_grants,json=listGrants,proto3" json:"list_grants,omitempty"`
	RevokeGrant                   uint32                 `protobuf:"varint,71,opt,name=revoke_grant,json=revokeGrant,proto3" json:"revoke_grant,omitempty"`
	GetCpuUse                     uint32                 `protobuf:"varint,72,opt,name=get_cpu_use,json=getCpuUse,proto3" json:"get_cpu_use,omitempty"`
	GetSandboxes                  uint32                 `protobuf:"varint,73,opt,name=get_sandboxes,json=getSandboxes,proto3" json:"get_sandboxes,omitempty"`
	SearchTools                   uint32                 `protobuf:"varint,74,opt,name=search_tools,json=searchTools,proto3" json:"search_tools,omitempty"`
	GetToolSource                 uint32                 `protobuf:"varint,75,opt,name=get_tool_source,json=getToolSource,proto3" json:"get_tool_source,omitempty"`
	ListToolSuggestions           uint32                 `protobuf:"varint,76,opt,name=list_tool_suggestions,json=listToolSuggestions,proto3" json:"list_tool_suggestions,omitempty"`
	ProposeTools                  uint32                 `protobuf:"varint,77,opt,name=propose_tools,json=proposeTools,proto3" json:"propose_tools,omitempty"`
	CheckSpaceSettings            uint32                 `protobuf:"varint,78,opt,name=check_space_settings,json=checkSpaceSettings,proto3" json:"check_space_settings,omitempty"`
	GetUsage                      uint32                 `protobuf:"varint,79,opt,name=get_usage,json=getUsage,proto3" json:"get_usage,omitempty"`
	SetBudget                     uint32                 `protobuf:"varint,80,opt,name=set_budget,json=setBudget,proto3" json:"set_budget,omitempty"`
	CallerRunsNoAgent             uint32                 `protobuf:"varint,81,opt,name=caller_runs_no_agent,json=callerRunsNoAgent,proto3" json:"caller_runs_no_agent,omitempty"`
	SandboxNotOnThisSystem        uint32                 `protobuf:"varint,82,opt,name=sandbox_not_on_this_system,json=sandboxNotOnThisSystem,proto3" json:"sandbox_not_on_this_system,omitempty"`
	SandboxNotRunning             uint32                 `protobuf:"varint,83,opt,name=sandbox_not_running,json=sandboxNotRunning,proto3" json:"sandbox_not_running,omitempty"`
	ListRemoteEnvironments        uint32                 `protobuf:"varint,84,opt,name=list_remote_environments,json=listRemoteEnvironments,proto3" json:"list_remote_environments,omitempty"`
	AddRemoteEnvironment          uint32                 `protobuf:"varint,85,opt,name=add_remote_environment,json=addRemoteEnvironment,proto3" json:"add_remote_environment,omitempty"`
	RemoveRemoteEnvironment       uint32                 `protobuf:"varint,86,opt,name=remove_remote_environment,json=removeRemoteEnvironment,proto3" json:"remove_remote_environment,omitempty"`
	UpdateRemoteEnvironment       uint32                 `protobuf:"varint,87,opt,name=update_remote_environment,json=updateRemoteEnvironment,proto3" json:"update_remote_environment,omitempty"`
	SetRemoteEnvironmentFolder    uint32                 `protobuf:"varint,88,opt,name=set_remote_environment_folder,json=setRemoteEnvironmentFolder,proto3" json:"set_remote_environment_folder,omitempty"`
	ApplyTeamChanges              uint32                 `protobuf:"varint,89,opt,name=apply_team_changes,json=applyTeamChanges,proto3" json:"apply_team_changes,omitempty"`
	MoveAgent                     uint32                 `protobuf:"varint,90,opt,name=move_agent,json=moveAgent,proto3" json:"move_agent,omitempty"`
	ListPorts                     uint32                 `protobuf:"varint,91,opt,name=list_ports,json=listPorts,proto3" json:"list_ports,omitempty"`
	ForwardPort                   uint32                 `protobuf:"varint,92,opt,name=forward_port,json=forwardPort,proto3" json:"forward_port,omitempty"`
	StopForwarding                uint32                 `protobuf:"varint,93,opt,name=stop_forwarding,json=stopForwarding,proto3" json:"stop_forwarding,omitempty"`
	RemoveRemoteEnvironmentServer uint32                 `protobuf:"varint,94,opt,name=remove_remote_environment_server,json=removeRemoteEnvironmentServer,proto3" json:"remove_remote_environment_server,omitempty"`
	StarBento                     uint32                 `protobuf:"varint,95,opt,name=star_bento,json=starBento,proto3" json:"star_bento,omitempty"`
	GetDaemon                     uint32                 `protobuf:"varint,96,opt,name=get_daemon,json=getDaemon,proto3" json:"get_daemon,omitempty"`
	SearchDocs                    uint32                 `protobuf:"varint,97,opt,name=search_docs,json=searchDocs,proto3" json:"search_docs,omitempty"`
	ReadDocs                      uint32                 `protobuf:"varint,98,opt,name=read_docs,json=readDocs,proto3" json:"read_docs,omitempty"`
	ListDocs                      uint32                 `protobuf:"varint,99,opt,name=list_docs,json=listDocs,proto3" json:"list_docs,omitempty"`
	ShareFeedback                 uint32                 `protobuf:"varint,100,opt,name=share_feedback,json=shareFeedback,proto3" json:"share_feedback,omitempty"`
	ReadLanguageServerLog         uint32                 `protobuf:"varint,101,opt,name=read_language_server_log,json=readLanguageServerLog,proto3" json:"read_language_server_log,omitempty"`
	GetProblems                   uint32                 `protobuf:"varint,102,opt,name=get_problems,json=getProblems,proto3" json:"get_problems,omitempty"`
	FormatFile                    uint32                 `protobuf:"varint,105,opt,name=format_file,json=formatFile,proto3" json:"format_file,omitempty"`
	CheckSandbox                  uint32                 `protobuf:"varint,106,opt,name=check_sandbox,json=checkSandbox,proto3" json:"check_sandbox,omitempty"`
	Refused                       *ToolCallsRefused      `protobuf:"bytes,103,opt,name=refused,proto3" json:"refused,omitempty"`
	WrongInput                    *ToolCallsWrongInput   `protobuf:"bytes,104,opt,name=wrong_input,json=wrongInput,proto3" json:"wrong_input,omitempty"`
	unknownFields                 protoimpl.UnknownFields
	sizeCache                     protoimpl.SizeCache
}

func (x *ToolFailuresUsage) Reset() {
	*x = ToolFailuresUsage{}
	mi := &file_bento_reports_v1_usage_proto_msgTypes[130]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *ToolFailuresUsage) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*ToolFailuresUsage) ProtoMessage() {}

func (x *ToolFailuresUsage) ProtoReflect() protoreflect.Message {
	mi := &file_bento_reports_v1_usage_proto_msgTypes[130]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*ToolFailuresUsage) Descriptor() ([]byte, []int) {
	return file_bento_reports_v1_usage_proto_rawDescGZIP(), []int{130}
}

func (x *ToolFailuresUsage) GetReadProjectFile() uint32 {
	if x != nil {
		return x.ReadProjectFile
	}
	return 0
}

func (x *ToolFailuresUsage) GetSearchProjectFiles() uint32 {
	if x != nil {
		return x.SearchProjectFiles
	}
	return 0
}

func (x *ToolFailuresUsage) GetListSpaces() uint32 {
	if x != nil {
		return x.ListSpaces
	}
	return 0
}

func (x *ToolFailuresUsage) GetListWorktrees() uint32 {
	if x != nil {
		return x.ListWorktrees
	}
	return 0
}

func (x *ToolFailuresUsage) GetListAgents() uint32 {
	if x != nil {
		return x.ListAgents
	}
	return 0
}

func (x *ToolFailuresUsage) GetGetAgent() uint32 {
	if x != nil {
		return x.GetAgent
	}
	return 0
}

func (x *ToolFailuresUsage) GetGetChanges() uint32 {
	if x != nil {
		return x.GetChanges
	}
	return 0
}

func (x *ToolFailuresUsage) GetListPullRequests() uint32 {
	if x != nil {
		return x.ListPullRequests
	}
	return 0
}

func (x *ToolFailuresUsage) GetGetPullRequest() uint32 {
	if x != nil {
		return x.GetPullRequest
	}
	return 0
}

func (x *ToolFailuresUsage) GetGetIssue() uint32 {
	if x != nil {
		return x.GetIssue
	}
	return 0
}

func (x *ToolFailuresUsage) GetFindRepository() uint32 {
	if x != nil {
		return x.FindRepository
	}
	return 0
}

func (x *ToolFailuresUsage) GetListMcpServers() uint32 {
	if x != nil {
		return x.ListMcpServers
	}
	return 0
}

func (x *ToolFailuresUsage) GetProposePermission() uint32 {
	if x != nil {
		return x.ProposePermission
	}
	return 0
}

func (x *ToolFailuresUsage) GetRequestMcpServer() uint32 {
	if x != nil {
		return x.RequestMcpServer
	}
	return 0
}

func (x *ToolFailuresUsage) GetGetSpaceConfig() uint32 {
	if x != nil {
		return x.GetSpaceConfig
	}
	return 0
}

func (x *ToolFailuresUsage) GetGetSpaceFile() uint32 {
	if x != nil {
		return x.GetSpaceFile
	}
	return 0
}

func (x *ToolFailuresUsage) GetFocus() uint32 {
	if x != nil {
		return x.Focus
	}
	return 0
}

func (x *ToolFailuresUsage) GetArrange() uint32 {
	if x != nil {
		return x.Arrange
	}
	return 0
}

func (x *ToolFailuresUsage) GetNotify() uint32 {
	if x != nil {
		return x.Notify
	}
	return 0
}

func (x *ToolFailuresUsage) GetReadTerminal() uint32 {
	if x != nil {
		return x.ReadTerminal
	}
	return 0
}

func (x *ToolFailuresUsage) GetReadShellOutput() uint32 {
	if x != nil {
		return x.ReadShellOutput
	}
	return 0
}

func (x *ToolFailuresUsage) GetChooseSpace() uint32 {
	if x != nil {
		return x.ChooseSpace
	}
	return 0
}

func (x *ToolFailuresUsage) GetAddSpace() uint32 {
	if x != nil {
		return x.AddSpace
	}
	return 0
}

func (x *ToolFailuresUsage) GetStartWork() uint32 {
	if x != nil {
		return x.StartWork
	}
	return 0
}

func (x *ToolFailuresUsage) GetAddRemote() uint32 {
	if x != nil {
		return x.AddRemote
	}
	return 0
}

func (x *ToolFailuresUsage) GetCreateWorktrees() uint32 {
	if x != nil {
		return x.CreateWorktrees
	}
	return 0
}

func (x *ToolFailuresUsage) GetSendPrompts() uint32 {
	if x != nil {
		return x.SendPrompts
	}
	return 0
}

func (x *ToolFailuresUsage) GetSendPullRequest() uint32 {
	if x != nil {
		return x.SendPullRequest
	}
	return 0
}

func (x *ToolFailuresUsage) GetSetReviewRules() uint32 {
	if x != nil {
		return x.SetReviewRules
	}
	return 0
}

func (x *ToolFailuresUsage) GetSetSpaceFile() uint32 {
	if x != nil {
		return x.SetSpaceFile
	}
	return 0
}

func (x *ToolFailuresUsage) GetRename() uint32 {
	if x != nil {
		return x.Rename
	}
	return 0
}

func (x *ToolFailuresUsage) GetCloseTabs() uint32 {
	if x != nil {
		return x.CloseTabs
	}
	return 0
}

func (x *ToolFailuresUsage) GetOpenTabs() uint32 {
	if x != nil {
		return x.OpenTabs
	}
	return 0
}

func (x *ToolFailuresUsage) GetInterruptAgents() uint32 {
	if x != nil {
		return x.InterruptAgents
	}
	return 0
}

func (x *ToolFailuresUsage) GetSleepAgents() uint32 {
	if x != nil {
		return x.SleepAgents
	}
	return 0
}

func (x *ToolFailuresUsage) GetCloseSpaces() uint32 {
	if x != nil {
		return x.CloseSpaces
	}
	return 0
}

func (x *ToolFailuresUsage) GetRestore() uint32 {
	if x != nil {
		return x.Restore
	}
	return 0
}

func (x *ToolFailuresUsage) GetRunOnMac() uint32 {
	if x != nil {
		return x.RunOnMac
	}
	return 0
}

func (x *ToolFailuresUsage) GetMark() uint32 {
	if x != nil {
		return x.Mark
	}
	return 0
}

func (x *ToolFailuresUsage) GetComment() uint32 {
	if x != nil {
		return x.Comment
	}
	return 0
}

func (x *ToolFailuresUsage) GetMoveChanges() uint32 {
	if x != nil {
		return x.MoveChanges
	}
	return 0
}

func (x *ToolFailuresUsage) GetRemoveWorktrees() uint32 {
	if x != nil {
		return x.RemoveWorktrees
	}
	return 0
}

func (x *ToolFailuresUsage) GetKillAgents() uint32 {
	if x != nil {
		return x.KillAgents
	}
	return 0
}

func (x *ToolFailuresUsage) GetRestartAgents() uint32 {
	if x != nil {
		return x.RestartAgents
	}
	return 0
}

func (x *ToolFailuresUsage) GetListAccounts() uint32 {
	if x != nil {
		return x.ListAccounts
	}
	return 0
}

func (x *ToolFailuresUsage) GetMoveToAccount() uint32 {
	if x != nil {
		return x.MoveToAccount
	}
	return 0
}

func (x *ToolFailuresUsage) GetMergePullRequest() uint32 {
	if x != nil {
		return x.MergePullRequest
	}
	return 0
}

func (x *ToolFailuresUsage) GetRequestReview() uint32 {
	if x != nil {
		return x.RequestReview
	}
	return 0
}

func (x *ToolFailuresUsage) GetCommit() uint32 {
	if x != nil {
		return x.Commit
	}
	return 0
}

func (x *ToolFailuresUsage) GetPush() uint32 {
	if x != nil {
		return x.Push
	}
	return 0
}

func (x *ToolFailuresUsage) GetOpenPr() uint32 {
	if x != nil {
		return x.OpenPr
	}
	return 0
}

func (x *ToolFailuresUsage) GetRollback() uint32 {
	if x != nil {
		return x.Rollback
	}
	return 0
}

func (x *ToolFailuresUsage) GetTrackFiles() uint32 {
	if x != nil {
		return x.TrackFiles
	}
	return 0
}

func (x *ToolFailuresUsage) GetUpdateWorktree() uint32 {
	if x != nil {
		return x.UpdateWorktree
	}
	return 0
}

func (x *ToolFailuresUsage) GetRewriteCommits() uint32 {
	if x != nil {
		return x.RewriteCommits
	}
	return 0
}

func (x *ToolFailuresUsage) GetUpdatePullRequest() uint32 {
	if x != nil {
		return x.UpdatePullRequest
	}
	return 0
}

func (x *ToolFailuresUsage) GetUpdateIssue() uint32 {
	if x != nil {
		return x.UpdateIssue
	}
	return 0
}

func (x *ToolFailuresUsage) GetOpenIssue() uint32 {
	if x != nil {
		return x.OpenIssue
	}
	return 0
}

func (x *ToolFailuresUsage) GetRunCi() uint32 {
	if x != nil {
		return x.RunCi
	}
	return 0
}

func (x *ToolFailuresUsage) GetGetCard() uint32 {
	if x != nil {
		return x.GetCard
	}
	return 0
}

func (x *ToolFailuresUsage) GetRequestApproval() uint32 {
	if x != nil {
		return x.RequestApproval
	}
	return 0
}

func (x *ToolFailuresUsage) GetWithdrawCard() uint32 {
	if x != nil {
		return x.WithdrawCard
	}
	return 0
}

func (x *ToolFailuresUsage) GetGetSettings() uint32 {
	if x != nil {
		return x.GetSettings
	}
	return 0
}

func (x *ToolFailuresUsage) GetRequestFolderRead() uint32 {
	if x != nil {
		return x.RequestFolderRead
	}
	return 0
}

func (x *ToolFailuresUsage) GetCheckMac() uint32 {
	if x != nil {
		return x.CheckMac
	}
	return 0
}

func (x *ToolFailuresUsage) GetProposeSettings() uint32 {
	if x != nil {
		return x.ProposeSettings
	}
	return 0
}

func (x *ToolFailuresUsage) GetCheckFolder() uint32 {
	if x != nil {
		return x.CheckFolder
	}
	return 0
}

func (x *ToolFailuresUsage) GetProposeSpace() uint32 {
	if x != nil {
		return x.ProposeSpace
	}
	return 0
}

func (x *ToolFailuresUsage) GetGetHistory() uint32 {
	if x != nil {
		return x.GetHistory
	}
	return 0
}

func (x *ToolFailuresUsage) GetListGrants() uint32 {
	if x != nil {
		return x.ListGrants
	}
	return 0
}

func (x *ToolFailuresUsage) GetRevokeGrant() uint32 {
	if x != nil {
		return x.RevokeGrant
	}
	return 0
}

func (x *ToolFailuresUsage) GetGetCpuUse() uint32 {
	if x != nil {
		return x.GetCpuUse
	}
	return 0
}

func (x *ToolFailuresUsage) GetGetSandboxes() uint32 {
	if x != nil {
		return x.GetSandboxes
	}
	return 0
}

func (x *ToolFailuresUsage) GetSearchTools() uint32 {
	if x != nil {
		return x.SearchTools
	}
	return 0
}

func (x *ToolFailuresUsage) GetGetToolSource() uint32 {
	if x != nil {
		return x.GetToolSource
	}
	return 0
}

func (x *ToolFailuresUsage) GetListToolSuggestions() uint32 {
	if x != nil {
		return x.ListToolSuggestions
	}
	return 0
}

func (x *ToolFailuresUsage) GetProposeTools() uint32 {
	if x != nil {
		return x.ProposeTools
	}
	return 0
}

func (x *ToolFailuresUsage) GetCheckSpaceSettings() uint32 {
	if x != nil {
		return x.CheckSpaceSettings
	}
	return 0
}

func (x *ToolFailuresUsage) GetGetUsage() uint32 {
	if x != nil {
		return x.GetUsage
	}
	return 0
}

func (x *ToolFailuresUsage) GetSetBudget() uint32 {
	if x != nil {
		return x.SetBudget
	}
	return 0
}

func (x *ToolFailuresUsage) GetCallerRunsNoAgent() uint32 {
	if x != nil {
		return x.CallerRunsNoAgent
	}
	return 0
}

func (x *ToolFailuresUsage) GetSandboxNotOnThisSystem() uint32 {
	if x != nil {
		return x.SandboxNotOnThisSystem
	}
	return 0
}

func (x *ToolFailuresUsage) GetSandboxNotRunning() uint32 {
	if x != nil {
		return x.SandboxNotRunning
	}
	return 0
}

func (x *ToolFailuresUsage) GetListRemoteEnvironments() uint32 {
	if x != nil {
		return x.ListRemoteEnvironments
	}
	return 0
}

func (x *ToolFailuresUsage) GetAddRemoteEnvironment() uint32 {
	if x != nil {
		return x.AddRemoteEnvironment
	}
	return 0
}

func (x *ToolFailuresUsage) GetRemoveRemoteEnvironment() uint32 {
	if x != nil {
		return x.RemoveRemoteEnvironment
	}
	return 0
}

func (x *ToolFailuresUsage) GetUpdateRemoteEnvironment() uint32 {
	if x != nil {
		return x.UpdateRemoteEnvironment
	}
	return 0
}

func (x *ToolFailuresUsage) GetSetRemoteEnvironmentFolder() uint32 {
	if x != nil {
		return x.SetRemoteEnvironmentFolder
	}
	return 0
}

func (x *ToolFailuresUsage) GetApplyTeamChanges() uint32 {
	if x != nil {
		return x.ApplyTeamChanges
	}
	return 0
}

func (x *ToolFailuresUsage) GetMoveAgent() uint32 {
	if x != nil {
		return x.MoveAgent
	}
	return 0
}

func (x *ToolFailuresUsage) GetListPorts() uint32 {
	if x != nil {
		return x.ListPorts
	}
	return 0
}

func (x *ToolFailuresUsage) GetForwardPort() uint32 {
	if x != nil {
		return x.ForwardPort
	}
	return 0
}

func (x *ToolFailuresUsage) GetStopForwarding() uint32 {
	if x != nil {
		return x.StopForwarding
	}
	return 0
}

func (x *ToolFailuresUsage) GetRemoveRemoteEnvironmentServer() uint32 {
	if x != nil {
		return x.RemoveRemoteEnvironmentServer
	}
	return 0
}

func (x *ToolFailuresUsage) GetStarBento() uint32 {
	if x != nil {
		return x.StarBento
	}
	return 0
}

func (x *ToolFailuresUsage) GetGetDaemon() uint32 {
	if x != nil {
		return x.GetDaemon
	}
	return 0
}

func (x *ToolFailuresUsage) GetSearchDocs() uint32 {
	if x != nil {
		return x.SearchDocs
	}
	return 0
}

func (x *ToolFailuresUsage) GetReadDocs() uint32 {
	if x != nil {
		return x.ReadDocs
	}
	return 0
}

func (x *ToolFailuresUsage) GetListDocs() uint32 {
	if x != nil {
		return x.ListDocs
	}
	return 0
}

func (x *ToolFailuresUsage) GetShareFeedback() uint32 {
	if x != nil {
		return x.ShareFeedback
	}
	return 0
}

func (x *ToolFailuresUsage) GetReadLanguageServerLog() uint32 {
	if x != nil {
		return x.ReadLanguageServerLog
	}
	return 0
}

func (x *ToolFailuresUsage) GetGetProblems() uint32 {
	if x != nil {
		return x.GetProblems
	}
	return 0
}

func (x *ToolFailuresUsage) GetFormatFile() uint32 {
	if x != nil {
		return x.FormatFile
	}
	return 0
}

func (x *ToolFailuresUsage) GetCheckSandbox() uint32 {
	if x != nil {
		return x.CheckSandbox
	}
	return 0
}

func (x *ToolFailuresUsage) GetRefused() *ToolCallsRefused {
	if x != nil {
		return x.Refused
	}
	return nil
}

func (x *ToolFailuresUsage) GetWrongInput() *ToolCallsWrongInput {
	if x != nil {
		return x.WrongInput
	}
	return nil
}

type ToolCallsRefused struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	CardRules     uint32                 `protobuf:"varint,1,opt,name=card_rules,json=cardRules,proto3" json:"card_rules,omitempty"`
	Access        uint32                 `protobuf:"varint,2,opt,name=access,proto3" json:"access,omitempty"`
	TurnedOff     uint32                 `protobuf:"varint,3,opt,name=turned_off,json=turnedOff,proto3" json:"turned_off,omitempty"`
	Busy          uint32                 `protobuf:"varint,4,opt,name=busy,proto3" json:"busy,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *ToolCallsRefused) Reset() {
	*x = ToolCallsRefused{}
	mi := &file_bento_reports_v1_usage_proto_msgTypes[131]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *ToolCallsRefused) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*ToolCallsRefused) ProtoMessage() {}

func (x *ToolCallsRefused) ProtoReflect() protoreflect.Message {
	mi := &file_bento_reports_v1_usage_proto_msgTypes[131]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*ToolCallsRefused) Descriptor() ([]byte, []int) {
	return file_bento_reports_v1_usage_proto_rawDescGZIP(), []int{131}
}

func (x *ToolCallsRefused) GetCardRules() uint32 {
	if x != nil {
		return x.CardRules
	}
	return 0
}

func (x *ToolCallsRefused) GetAccess() uint32 {
	if x != nil {
		return x.Access
	}
	return 0
}

func (x *ToolCallsRefused) GetTurnedOff() uint32 {
	if x != nil {
		return x.TurnedOff
	}
	return 0
}

func (x *ToolCallsRefused) GetBusy() uint32 {
	if x != nil {
		return x.Busy
	}
	return 0
}

type ToolCallsWrongInput struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	Arguments     uint32                 `protobuf:"varint,1,opt,name=arguments,proto3" json:"arguments,omitempty"`
	NotThere      uint32                 `protobuf:"varint,2,opt,name=not_there,json=notThere,proto3" json:"not_there,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *ToolCallsWrongInput) Reset() {
	*x = ToolCallsWrongInput{}
	mi := &file_bento_reports_v1_usage_proto_msgTypes[132]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *ToolCallsWrongInput) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*ToolCallsWrongInput) ProtoMessage() {}

func (x *ToolCallsWrongInput) ProtoReflect() protoreflect.Message {
	mi := &file_bento_reports_v1_usage_proto_msgTypes[132]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*ToolCallsWrongInput) Descriptor() ([]byte, []int) {
	return file_bento_reports_v1_usage_proto_rawDescGZIP(), []int{132}
}

func (x *ToolCallsWrongInput) GetArguments() uint32 {
	if x != nil {
		return x.Arguments
	}
	return 0
}

func (x *ToolCallsWrongInput) GetNotThere() uint32 {
	if x != nil {
		return x.NotThere
	}
	return 0
}

type DemoUsage struct {
	state              protoimpl.MessageState `protogen:"open.v1"`
	FirstWindowSkipped uint32                 `protobuf:"varint,1,opt,name=first_window_skipped,json=firstWindowSkipped,proto3" json:"first_window_skipped,omitempty"`
	Started            *DemoStarted           `protobuf:"bytes,2,opt,name=started,proto3" json:"started,omitempty"`
	Ended              *DemoEnded             `protobuf:"bytes,3,opt,name=ended,proto3" json:"ended,omitempty"`
	Paused             uint32                 `protobuf:"varint,4,opt,name=paused,proto3" json:"paused,omitempty"`
	TakenOver          uint32                 `protobuf:"varint,5,opt,name=taken_over,json=takenOver,proto3" json:"taken_over,omitempty"`
	NextScene          uint32                 `protobuf:"varint,6,opt,name=next_scene,json=nextScene,proto3" json:"next_scene,omitempty"`
	PreviousScene      uint32                 `protobuf:"varint,7,opt,name=previous_scene,json=previousScene,proto3" json:"previous_scene,omitempty"`
	Sound              *DemoSound             `protobuf:"bytes,8,opt,name=sound,proto3" json:"sound,omitempty"`
	FurthestScene      []uint32               `protobuf:"varint,9,rep,packed,name=furthest_scene,json=furthestScene,proto3" json:"furthest_scene,omitempty"`
	StartedMuted       uint32                 `protobuf:"varint,10,opt,name=started_muted,json=startedMuted,proto3" json:"started_muted,omitempty"`
	FirstWindowShown   uint32                 `protobuf:"varint,11,opt,name=first_window_shown,json=firstWindowShown,proto3" json:"first_window_shown,omitempty"`
	QuitOnFirstWindow  uint32                 `protobuf:"varint,12,opt,name=quit_on_first_window,json=quitOnFirstWindow,proto3" json:"quit_on_first_window,omitempty"`
	unknownFields      protoimpl.UnknownFields
	sizeCache          protoimpl.SizeCache
}

func (x *DemoUsage) Reset() {
	*x = DemoUsage{}
	mi := &file_bento_reports_v1_usage_proto_msgTypes[133]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *DemoUsage) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*DemoUsage) ProtoMessage() {}

func (x *DemoUsage) ProtoReflect() protoreflect.Message {
	mi := &file_bento_reports_v1_usage_proto_msgTypes[133]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*DemoUsage) Descriptor() ([]byte, []int) {
	return file_bento_reports_v1_usage_proto_rawDescGZIP(), []int{133}
}

func (x *DemoUsage) GetFirstWindowSkipped() uint32 {
	if x != nil {
		return x.FirstWindowSkipped
	}
	return 0
}

func (x *DemoUsage) GetStarted() *DemoStarted {
	if x != nil {
		return x.Started
	}
	return nil
}

func (x *DemoUsage) GetEnded() *DemoEnded {
	if x != nil {
		return x.Ended
	}
	return nil
}

func (x *DemoUsage) GetPaused() uint32 {
	if x != nil {
		return x.Paused
	}
	return 0
}

func (x *DemoUsage) GetTakenOver() uint32 {
	if x != nil {
		return x.TakenOver
	}
	return 0
}

func (x *DemoUsage) GetNextScene() uint32 {
	if x != nil {
		return x.NextScene
	}
	return 0
}

func (x *DemoUsage) GetPreviousScene() uint32 {
	if x != nil {
		return x.PreviousScene
	}
	return 0
}

func (x *DemoUsage) GetSound() *DemoSound {
	if x != nil {
		return x.Sound
	}
	return nil
}

func (x *DemoUsage) GetFurthestScene() []uint32 {
	if x != nil {
		return x.FurthestScene
	}
	return nil
}

func (x *DemoUsage) GetStartedMuted() uint32 {
	if x != nil {
		return x.StartedMuted
	}
	return 0
}

func (x *DemoUsage) GetFirstWindowShown() uint32 {
	if x != nil {
		return x.FirstWindowShown
	}
	return 0
}

func (x *DemoUsage) GetQuitOnFirstWindow() uint32 {
	if x != nil {
		return x.QuitOnFirstWindow
	}
	return 0
}

type DemoStarted struct {
	state          protoimpl.MessageState `protogen:"open.v1"`
	FirstWindow    uint32                 `protobuf:"varint,1,opt,name=first_window,json=firstWindow,proto3" json:"first_window,omitempty"`
	HelpMenu       uint32                 `protobuf:"varint,2,opt,name=help_menu,json=helpMenu,proto3" json:"help_menu,omitempty"`
	AgainAfterQuit uint32                 `protobuf:"varint,3,opt,name=again_after_quit,json=againAfterQuit,proto3" json:"again_after_quit,omitempty"`
	unknownFields  protoimpl.UnknownFields
	sizeCache      protoimpl.SizeCache
}

func (x *DemoStarted) Reset() {
	*x = DemoStarted{}
	mi := &file_bento_reports_v1_usage_proto_msgTypes[134]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *DemoStarted) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*DemoStarted) ProtoMessage() {}

func (x *DemoStarted) ProtoReflect() protoreflect.Message {
	mi := &file_bento_reports_v1_usage_proto_msgTypes[134]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*DemoStarted) Descriptor() ([]byte, []int) {
	return file_bento_reports_v1_usage_proto_rawDescGZIP(), []int{134}
}

func (x *DemoStarted) GetFirstWindow() uint32 {
	if x != nil {
		return x.FirstWindow
	}
	return 0
}

func (x *DemoStarted) GetHelpMenu() uint32 {
	if x != nil {
		return x.HelpMenu
	}
	return 0
}

func (x *DemoStarted) GetAgainAfterQuit() uint32 {
	if x != nil {
		return x.AgainAfterQuit
	}
	return 0
}

type DemoEnded struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	Finished      uint32                 `protobuf:"varint,1,opt,name=finished,proto3" json:"finished,omitempty"`
	Exited        uint32                 `protobuf:"varint,2,opt,name=exited,proto3" json:"exited,omitempty"`
	Quit          uint32                 `protobuf:"varint,3,opt,name=quit,proto3" json:"quit,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *DemoEnded) Reset() {
	*x = DemoEnded{}
	mi := &file_bento_reports_v1_usage_proto_msgTypes[135]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *DemoEnded) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*DemoEnded) ProtoMessage() {}

func (x *DemoEnded) ProtoReflect() protoreflect.Message {
	mi := &file_bento_reports_v1_usage_proto_msgTypes[135]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*DemoEnded) Descriptor() ([]byte, []int) {
	return file_bento_reports_v1_usage_proto_rawDescGZIP(), []int{135}
}

func (x *DemoEnded) GetFinished() uint32 {
	if x != nil {
		return x.Finished
	}
	return 0
}

func (x *DemoEnded) GetExited() uint32 {
	if x != nil {
		return x.Exited
	}
	return 0
}

func (x *DemoEnded) GetQuit() uint32 {
	if x != nil {
		return x.Quit
	}
	return 0
}

type DemoSound struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	TurnedOff     uint32                 `protobuf:"varint,1,opt,name=turned_off,json=turnedOff,proto3" json:"turned_off,omitempty"`
	TurnedOn      uint32                 `protobuf:"varint,2,opt,name=turned_on,json=turnedOn,proto3" json:"turned_on,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *DemoSound) Reset() {
	*x = DemoSound{}
	mi := &file_bento_reports_v1_usage_proto_msgTypes[136]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *DemoSound) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*DemoSound) ProtoMessage() {}

func (x *DemoSound) ProtoReflect() protoreflect.Message {
	mi := &file_bento_reports_v1_usage_proto_msgTypes[136]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*DemoSound) Descriptor() ([]byte, []int) {
	return file_bento_reports_v1_usage_proto_rawDescGZIP(), []int{136}
}

func (x *DemoSound) GetTurnedOff() uint32 {
	if x != nil {
		return x.TurnedOff
	}
	return 0
}

func (x *DemoSound) GetTurnedOn() uint32 {
	if x != nil {
		return x.TurnedOn
	}
	return 0
}

type RemoteEnvironmentsUsage struct {
	state                     protoimpl.MessageState                 `protogen:"open.v1"`
	RemoteEnvironmentsAdded   *RemoteEnvironmentsAdded               `protobuf:"bytes,1,opt,name=remote_environments_added,json=remoteEnvironmentsAdded,proto3" json:"remote_environments_added,omitempty"`
	SetUp                     *RemoteEnvironmentsSetUp               `protobuf:"bytes,2,opt,name=set_up,json=setUp,proto3" json:"set_up,omitempty"`
	RemoteEnvironmentsRemoved uint32                                 `protobuf:"varint,3,opt,name=remote_environments_removed,json=remoteEnvironmentsRemoved,proto3" json:"remote_environments_removed,omitempty"`
	ServerUpdated             *RemoteEnvironmentsServerUpdated       `protobuf:"bytes,4,opt,name=server_updated,json=serverUpdated,proto3" json:"server_updated,omitempty"`
	LinkDropped               uint32                                 `protobuf:"varint,5,opt,name=link_dropped,json=linkDropped,proto3" json:"link_dropped,omitempty"`
	AgentMoved                *RemoteEnvironmentsAgentMoved          `protobuf:"bytes,6,opt,name=agent_moved,json=agentMoved,proto3" json:"agent_moved,omitempty"`
	WorktreeCreated           *RemoteEnvironmentsWorktreeCreated     `protobuf:"bytes,7,opt,name=worktree_created,json=worktreeCreated,proto3" json:"worktree_created,omitempty"`
	KeyHandedOver             *RemoteEnvironmentsKeyKinds            `protobuf:"bytes,8,opt,name=key_handed_over,json=keyHandedOver,proto3" json:"key_handed_over,omitempty"`
	KeyTakenBack              *RemoteEnvironmentsKeyKinds            `protobuf:"bytes,9,opt,name=key_taken_back,json=keyTakenBack,proto3" json:"key_taken_back,omitempty"`
	MovesBegun                *RemoteEnvironmentsMovesBegun          `protobuf:"bytes,10,opt,name=moves_begun,json=movesBegun,proto3" json:"moves_begun,omitempty"`
	StopAndMovePressed        uint32                                 `protobuf:"varint,11,opt,name=stop_and_move_pressed,json=stopAndMovePressed,proto3" json:"stop_and_move_pressed,omitempty"`
	MovesCancelled            uint32                                 `protobuf:"varint,12,opt,name=moves_cancelled,json=movesCancelled,proto3" json:"moves_cancelled,omitempty"`
	MovesCut                  *RemoteEnvironmentsMovesCut            `protobuf:"bytes,13,opt,name=moves_cut,json=movesCut,proto3" json:"moves_cut,omitempty"`
	TypedAgentsMoved          uint32                                 `protobuf:"varint,14,opt,name=typed_agents_moved,json=typedAgentsMoved,proto3" json:"typed_agents_moved,omitempty"`
	ShellPrograms             *RemoteEnvironmentsMovedShellPrograms  `protobuf:"bytes,15,opt,name=shell_programs,json=shellPrograms,proto3" json:"shell_programs,omitempty"`
	MovesByIgnoredFiles       *RemoteEnvironmentsMovesByIgnoredFiles `protobuf:"bytes,16,opt,name=moves_by_ignored_files,json=movesByIgnoredFiles,proto3" json:"moves_by_ignored_files,omitempty"`
	MovesToldToGoNow          uint32                                 `protobuf:"varint,17,opt,name=moves_told_to_go_now,json=movesToldToGoNow,proto3" json:"moves_told_to_go_now,omitempty"`
	unknownFields             protoimpl.UnknownFields
	sizeCache                 protoimpl.SizeCache
}

func (x *RemoteEnvironmentsUsage) Reset() {
	*x = RemoteEnvironmentsUsage{}
	mi := &file_bento_reports_v1_usage_proto_msgTypes[137]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *RemoteEnvironmentsUsage) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*RemoteEnvironmentsUsage) ProtoMessage() {}

func (x *RemoteEnvironmentsUsage) ProtoReflect() protoreflect.Message {
	mi := &file_bento_reports_v1_usage_proto_msgTypes[137]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*RemoteEnvironmentsUsage) Descriptor() ([]byte, []int) {
	return file_bento_reports_v1_usage_proto_rawDescGZIP(), []int{137}
}

func (x *RemoteEnvironmentsUsage) GetRemoteEnvironmentsAdded() *RemoteEnvironmentsAdded {
	if x != nil {
		return x.RemoteEnvironmentsAdded
	}
	return nil
}

func (x *RemoteEnvironmentsUsage) GetSetUp() *RemoteEnvironmentsSetUp {
	if x != nil {
		return x.SetUp
	}
	return nil
}

func (x *RemoteEnvironmentsUsage) GetRemoteEnvironmentsRemoved() uint32 {
	if x != nil {
		return x.RemoteEnvironmentsRemoved
	}
	return 0
}

func (x *RemoteEnvironmentsUsage) GetServerUpdated() *RemoteEnvironmentsServerUpdated {
	if x != nil {
		return x.ServerUpdated
	}
	return nil
}

func (x *RemoteEnvironmentsUsage) GetLinkDropped() uint32 {
	if x != nil {
		return x.LinkDropped
	}
	return 0
}

func (x *RemoteEnvironmentsUsage) GetAgentMoved() *RemoteEnvironmentsAgentMoved {
	if x != nil {
		return x.AgentMoved
	}
	return nil
}

func (x *RemoteEnvironmentsUsage) GetWorktreeCreated() *RemoteEnvironmentsWorktreeCreated {
	if x != nil {
		return x.WorktreeCreated
	}
	return nil
}

func (x *RemoteEnvironmentsUsage) GetKeyHandedOver() *RemoteEnvironmentsKeyKinds {
	if x != nil {
		return x.KeyHandedOver
	}
	return nil
}

func (x *RemoteEnvironmentsUsage) GetKeyTakenBack() *RemoteEnvironmentsKeyKinds {
	if x != nil {
		return x.KeyTakenBack
	}
	return nil
}

func (x *RemoteEnvironmentsUsage) GetMovesBegun() *RemoteEnvironmentsMovesBegun {
	if x != nil {
		return x.MovesBegun
	}
	return nil
}

func (x *RemoteEnvironmentsUsage) GetStopAndMovePressed() uint32 {
	if x != nil {
		return x.StopAndMovePressed
	}
	return 0
}

func (x *RemoteEnvironmentsUsage) GetMovesCancelled() uint32 {
	if x != nil {
		return x.MovesCancelled
	}
	return 0
}

func (x *RemoteEnvironmentsUsage) GetMovesCut() *RemoteEnvironmentsMovesCut {
	if x != nil {
		return x.MovesCut
	}
	return nil
}

func (x *RemoteEnvironmentsUsage) GetTypedAgentsMoved() uint32 {
	if x != nil {
		return x.TypedAgentsMoved
	}
	return 0
}

func (x *RemoteEnvironmentsUsage) GetShellPrograms() *RemoteEnvironmentsMovedShellPrograms {
	if x != nil {
		return x.ShellPrograms
	}
	return nil
}

func (x *RemoteEnvironmentsUsage) GetMovesByIgnoredFiles() *RemoteEnvironmentsMovesByIgnoredFiles {
	if x != nil {
		return x.MovesByIgnoredFiles
	}
	return nil
}

func (x *RemoteEnvironmentsUsage) GetMovesToldToGoNow() uint32 {
	if x != nil {
		return x.MovesToldToGoNow
	}
	return 0
}

type RemoteEnvironmentsMovesByIgnoredFiles struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	All           uint32                 `protobuf:"varint,1,opt,name=all,proto3" json:"all,omitempty"`
	None          uint32                 `protobuf:"varint,2,opt,name=none,proto3" json:"none,omitempty"`
	Choose        uint32                 `protobuf:"varint,3,opt,name=choose,proto3" json:"choose,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *RemoteEnvironmentsMovesByIgnoredFiles) Reset() {
	*x = RemoteEnvironmentsMovesByIgnoredFiles{}
	mi := &file_bento_reports_v1_usage_proto_msgTypes[138]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *RemoteEnvironmentsMovesByIgnoredFiles) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*RemoteEnvironmentsMovesByIgnoredFiles) ProtoMessage() {}

func (x *RemoteEnvironmentsMovesByIgnoredFiles) ProtoReflect() protoreflect.Message {
	mi := &file_bento_reports_v1_usage_proto_msgTypes[138]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*RemoteEnvironmentsMovesByIgnoredFiles) Descriptor() ([]byte, []int) {
	return file_bento_reports_v1_usage_proto_rawDescGZIP(), []int{138}
}

func (x *RemoteEnvironmentsMovesByIgnoredFiles) GetAll() uint32 {
	if x != nil {
		return x.All
	}
	return 0
}

func (x *RemoteEnvironmentsMovesByIgnoredFiles) GetNone() uint32 {
	if x != nil {
		return x.None
	}
	return 0
}

func (x *RemoteEnvironmentsMovesByIgnoredFiles) GetChoose() uint32 {
	if x != nil {
		return x.Choose
	}
	return 0
}

type RemoteEnvironmentsMovedShellPrograms struct {
	state             protoimpl.MessageState `protogen:"open.v1"`
	Ended             uint32                 `protobuf:"varint,1,opt,name=ended,proto3" json:"ended,omitempty"`
	AskedToStartAgain uint32                 `protobuf:"varint,2,opt,name=asked_to_start_again,json=askedToStartAgain,proto3" json:"asked_to_start_again,omitempty"`
	unknownFields     protoimpl.UnknownFields
	sizeCache         protoimpl.SizeCache
}

func (x *RemoteEnvironmentsMovedShellPrograms) Reset() {
	*x = RemoteEnvironmentsMovedShellPrograms{}
	mi := &file_bento_reports_v1_usage_proto_msgTypes[139]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *RemoteEnvironmentsMovedShellPrograms) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*RemoteEnvironmentsMovedShellPrograms) ProtoMessage() {}

func (x *RemoteEnvironmentsMovedShellPrograms) ProtoReflect() protoreflect.Message {
	mi := &file_bento_reports_v1_usage_proto_msgTypes[139]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*RemoteEnvironmentsMovedShellPrograms) Descriptor() ([]byte, []int) {
	return file_bento_reports_v1_usage_proto_rawDescGZIP(), []int{139}
}

func (x *RemoteEnvironmentsMovedShellPrograms) GetEnded() uint32 {
	if x != nil {
		return x.Ended
	}
	return 0
}

func (x *RemoteEnvironmentsMovedShellPrograms) GetAskedToStartAgain() uint32 {
	if x != nil {
		return x.AskedToStartAgain
	}
	return 0
}

type RemoteEnvironmentsMovesCut struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	Finished      uint32                 `protobuf:"varint,1,opt,name=finished,proto3" json:"finished,omitempty"`
	Undone        uint32                 `protobuf:"varint,2,opt,name=undone,proto3" json:"undone,omitempty"`
	Waits         uint32                 `protobuf:"varint,3,opt,name=waits,proto3" json:"waits,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *RemoteEnvironmentsMovesCut) Reset() {
	*x = RemoteEnvironmentsMovesCut{}
	mi := &file_bento_reports_v1_usage_proto_msgTypes[140]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *RemoteEnvironmentsMovesCut) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*RemoteEnvironmentsMovesCut) ProtoMessage() {}

func (x *RemoteEnvironmentsMovesCut) ProtoReflect() protoreflect.Message {
	mi := &file_bento_reports_v1_usage_proto_msgTypes[140]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*RemoteEnvironmentsMovesCut) Descriptor() ([]byte, []int) {
	return file_bento_reports_v1_usage_proto_rawDescGZIP(), []int{140}
}

func (x *RemoteEnvironmentsMovesCut) GetFinished() uint32 {
	if x != nil {
		return x.Finished
	}
	return 0
}

func (x *RemoteEnvironmentsMovesCut) GetUndone() uint32 {
	if x != nil {
		return x.Undone
	}
	return 0
}

func (x *RemoteEnvironmentsMovesCut) GetWaits() uint32 {
	if x != nil {
		return x.Waits
	}
	return 0
}

type RemoteEnvironmentsMovesBegun struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	MoveNow       uint32                 `protobuf:"varint,1,opt,name=move_now,json=moveNow,proto3" json:"move_now,omitempty"`
	WhenTurnEnds  uint32                 `protobuf:"varint,2,opt,name=when_turn_ends,json=whenTurnEnds,proto3" json:"when_turn_ends,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *RemoteEnvironmentsMovesBegun) Reset() {
	*x = RemoteEnvironmentsMovesBegun{}
	mi := &file_bento_reports_v1_usage_proto_msgTypes[141]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *RemoteEnvironmentsMovesBegun) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*RemoteEnvironmentsMovesBegun) ProtoMessage() {}

func (x *RemoteEnvironmentsMovesBegun) ProtoReflect() protoreflect.Message {
	mi := &file_bento_reports_v1_usage_proto_msgTypes[141]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*RemoteEnvironmentsMovesBegun) Descriptor() ([]byte, []int) {
	return file_bento_reports_v1_usage_proto_rawDescGZIP(), []int{141}
}

func (x *RemoteEnvironmentsMovesBegun) GetMoveNow() uint32 {
	if x != nil {
		return x.MoveNow
	}
	return 0
}

func (x *RemoteEnvironmentsMovesBegun) GetWhenTurnEnds() uint32 {
	if x != nil {
		return x.WhenTurnEnds
	}
	return 0
}

type RemoteEnvironmentsAdded struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	Ok            uint32                 `protobuf:"varint,1,opt,name=ok,proto3" json:"ok,omitempty"`
	Failed        uint32                 `protobuf:"varint,2,opt,name=failed,proto3" json:"failed,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *RemoteEnvironmentsAdded) Reset() {
	*x = RemoteEnvironmentsAdded{}
	mi := &file_bento_reports_v1_usage_proto_msgTypes[142]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *RemoteEnvironmentsAdded) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*RemoteEnvironmentsAdded) ProtoMessage() {}

func (x *RemoteEnvironmentsAdded) ProtoReflect() protoreflect.Message {
	mi := &file_bento_reports_v1_usage_proto_msgTypes[142]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*RemoteEnvironmentsAdded) Descriptor() ([]byte, []int) {
	return file_bento_reports_v1_usage_proto_rawDescGZIP(), []int{142}
}

func (x *RemoteEnvironmentsAdded) GetOk() uint32 {
	if x != nil {
		return x.Ok
	}
	return 0
}

func (x *RemoteEnvironmentsAdded) GetFailed() uint32 {
	if x != nil {
		return x.Failed
	}
	return 0
}

type RemoteEnvironmentsSetUp struct {
	state         protoimpl.MessageState       `protogen:"open.v1"`
	Done          uint32                       `protobuf:"varint,1,opt,name=done,proto3" json:"done,omitempty"`
	FailedAt      *RemoteEnvironmentsSetupStep `protobuf:"bytes,2,opt,name=failed_at,json=failedAt,proto3" json:"failed_at,omitempty"`
	StoppedAt     *RemoteEnvironmentsSetupStep `protobuf:"bytes,3,opt,name=stopped_at,json=stoppedAt,proto3" json:"stopped_at,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *RemoteEnvironmentsSetUp) Reset() {
	*x = RemoteEnvironmentsSetUp{}
	mi := &file_bento_reports_v1_usage_proto_msgTypes[143]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *RemoteEnvironmentsSetUp) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*RemoteEnvironmentsSetUp) ProtoMessage() {}

func (x *RemoteEnvironmentsSetUp) ProtoReflect() protoreflect.Message {
	mi := &file_bento_reports_v1_usage_proto_msgTypes[143]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*RemoteEnvironmentsSetUp) Descriptor() ([]byte, []int) {
	return file_bento_reports_v1_usage_proto_rawDescGZIP(), []int{143}
}

func (x *RemoteEnvironmentsSetUp) GetDone() uint32 {
	if x != nil {
		return x.Done
	}
	return 0
}

func (x *RemoteEnvironmentsSetUp) GetFailedAt() *RemoteEnvironmentsSetupStep {
	if x != nil {
		return x.FailedAt
	}
	return nil
}

func (x *RemoteEnvironmentsSetUp) GetStoppedAt() *RemoteEnvironmentsSetupStep {
	if x != nil {
		return x.StoppedAt
	}
	return nil
}

type RemoteEnvironmentsSetupStep struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	Server        uint32                 `protobuf:"varint,1,opt,name=server,proto3" json:"server,omitempty"`
	Docker        uint32                 `protobuf:"varint,2,opt,name=docker,proto3" json:"docker,omitempty"`
	Sandbox       uint32                 `protobuf:"varint,3,opt,name=sandbox,proto3" json:"sandbox,omitempty"`
	SignIn        uint32                 `protobuf:"varint,4,opt,name=sign_in,json=signIn,proto3" json:"sign_in,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *RemoteEnvironmentsSetupStep) Reset() {
	*x = RemoteEnvironmentsSetupStep{}
	mi := &file_bento_reports_v1_usage_proto_msgTypes[144]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *RemoteEnvironmentsSetupStep) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*RemoteEnvironmentsSetupStep) ProtoMessage() {}

func (x *RemoteEnvironmentsSetupStep) ProtoReflect() protoreflect.Message {
	mi := &file_bento_reports_v1_usage_proto_msgTypes[144]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*RemoteEnvironmentsSetupStep) Descriptor() ([]byte, []int) {
	return file_bento_reports_v1_usage_proto_rawDescGZIP(), []int{144}
}

func (x *RemoteEnvironmentsSetupStep) GetServer() uint32 {
	if x != nil {
		return x.Server
	}
	return 0
}

func (x *RemoteEnvironmentsSetupStep) GetDocker() uint32 {
	if x != nil {
		return x.Docker
	}
	return 0
}

func (x *RemoteEnvironmentsSetupStep) GetSandbox() uint32 {
	if x != nil {
		return x.Sandbox
	}
	return 0
}

func (x *RemoteEnvironmentsSetupStep) GetSignIn() uint32 {
	if x != nil {
		return x.SignIn
	}
	return 0
}

type RemoteEnvironmentsServerUpdated struct {
	state                protoimpl.MessageState `protogen:"open.v1"`
	Ok                   uint32                 `protobuf:"varint,1,opt,name=ok,proto3" json:"ok,omitempty"`
	Failed               uint32                 `protobuf:"varint,2,opt,name=failed,proto3" json:"failed,omitempty"`
	RefusedAgentStarting uint32                 `protobuf:"varint,3,opt,name=refused_agent_starting,json=refusedAgentStarting,proto3" json:"refused_agent_starting,omitempty"`
	unknownFields        protoimpl.UnknownFields
	sizeCache            protoimpl.SizeCache
}

func (x *RemoteEnvironmentsServerUpdated) Reset() {
	*x = RemoteEnvironmentsServerUpdated{}
	mi := &file_bento_reports_v1_usage_proto_msgTypes[145]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *RemoteEnvironmentsServerUpdated) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*RemoteEnvironmentsServerUpdated) ProtoMessage() {}

func (x *RemoteEnvironmentsServerUpdated) ProtoReflect() protoreflect.Message {
	mi := &file_bento_reports_v1_usage_proto_msgTypes[145]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*RemoteEnvironmentsServerUpdated) Descriptor() ([]byte, []int) {
	return file_bento_reports_v1_usage_proto_rawDescGZIP(), []int{145}
}

func (x *RemoteEnvironmentsServerUpdated) GetOk() uint32 {
	if x != nil {
		return x.Ok
	}
	return 0
}

func (x *RemoteEnvironmentsServerUpdated) GetFailed() uint32 {
	if x != nil {
		return x.Failed
	}
	return 0
}

func (x *RemoteEnvironmentsServerUpdated) GetRefusedAgentStarting() uint32 {
	if x != nil {
		return x.RefusedAgentStarting
	}
	return 0
}

type RemoteEnvironmentsAgentMoved struct {
	state                                          protoimpl.MessageState `protogen:"open.v1"`
	MacToRemoteEnvironment                         uint32                 `protobuf:"varint,1,opt,name=mac_to_remote_environment,json=macToRemoteEnvironment,proto3" json:"mac_to_remote_environment,omitempty"`
	RemoteEnvironmentToMac                         uint32                 `protobuf:"varint,2,opt,name=remote_environment_to_mac,json=remoteEnvironmentToMac,proto3" json:"remote_environment_to_mac,omitempty"`
	RemoteEnvironmentToRemoteEnvironmentThroughMac uint32                 `protobuf:"varint,3,opt,name=remote_environment_to_remote_environment_through_mac,json=remoteEnvironmentToRemoteEnvironmentThroughMac,proto3" json:"remote_environment_to_remote_environment_through_mac,omitempty"`
	Failed                                         uint32                 `protobuf:"varint,4,opt,name=failed,proto3" json:"failed,omitempty"`
	unknownFields                                  protoimpl.UnknownFields
	sizeCache                                      protoimpl.SizeCache
}

func (x *RemoteEnvironmentsAgentMoved) Reset() {
	*x = RemoteEnvironmentsAgentMoved{}
	mi := &file_bento_reports_v1_usage_proto_msgTypes[146]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *RemoteEnvironmentsAgentMoved) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*RemoteEnvironmentsAgentMoved) ProtoMessage() {}

func (x *RemoteEnvironmentsAgentMoved) ProtoReflect() protoreflect.Message {
	mi := &file_bento_reports_v1_usage_proto_msgTypes[146]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*RemoteEnvironmentsAgentMoved) Descriptor() ([]byte, []int) {
	return file_bento_reports_v1_usage_proto_rawDescGZIP(), []int{146}
}

func (x *RemoteEnvironmentsAgentMoved) GetMacToRemoteEnvironment() uint32 {
	if x != nil {
		return x.MacToRemoteEnvironment
	}
	return 0
}

func (x *RemoteEnvironmentsAgentMoved) GetRemoteEnvironmentToMac() uint32 {
	if x != nil {
		return x.RemoteEnvironmentToMac
	}
	return 0
}

func (x *RemoteEnvironmentsAgentMoved) GetRemoteEnvironmentToRemoteEnvironmentThroughMac() uint32 {
	if x != nil {
		return x.RemoteEnvironmentToRemoteEnvironmentThroughMac
	}
	return 0
}

func (x *RemoteEnvironmentsAgentMoved) GetFailed() uint32 {
	if x != nil {
		return x.Failed
	}
	return 0
}

type RemoteEnvironmentsWorktreeCreated struct {
	state                 protoimpl.MessageState `protogen:"open.v1"`
	ClonedThere           uint32                 `protobuf:"varint,1,opt,name=cloned_there,json=clonedThere,proto3" json:"cloned_there,omitempty"`
	RepositorySentFromMac uint32                 `protobuf:"varint,2,opt,name=repository_sent_from_mac,json=repositorySentFromMac,proto3" json:"repository_sent_from_mac,omitempty"`
	unknownFields         protoimpl.UnknownFields
	sizeCache             protoimpl.SizeCache
}

func (x *RemoteEnvironmentsWorktreeCreated) Reset() {
	*x = RemoteEnvironmentsWorktreeCreated{}
	mi := &file_bento_reports_v1_usage_proto_msgTypes[147]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *RemoteEnvironmentsWorktreeCreated) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*RemoteEnvironmentsWorktreeCreated) ProtoMessage() {}

func (x *RemoteEnvironmentsWorktreeCreated) ProtoReflect() protoreflect.Message {
	mi := &file_bento_reports_v1_usage_proto_msgTypes[147]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*RemoteEnvironmentsWorktreeCreated) Descriptor() ([]byte, []int) {
	return file_bento_reports_v1_usage_proto_rawDescGZIP(), []int{147}
}

func (x *RemoteEnvironmentsWorktreeCreated) GetClonedThere() uint32 {
	if x != nil {
		return x.ClonedThere
	}
	return 0
}

func (x *RemoteEnvironmentsWorktreeCreated) GetRepositorySentFromMac() uint32 {
	if x != nil {
		return x.RepositorySentFromMac
	}
	return 0
}

type RemoteEnvironmentsKeyKinds struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	ApiKey        uint32                 `protobuf:"varint,1,opt,name=api_key,json=apiKey,proto3" json:"api_key,omitempty"`
	Gateway       uint32                 `protobuf:"varint,2,opt,name=gateway,proto3" json:"gateway,omitempty"`
	ChatgptSignIn uint32                 `protobuf:"varint,3,opt,name=chatgpt_sign_in,json=chatgptSignIn,proto3" json:"chatgpt_sign_in,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *RemoteEnvironmentsKeyKinds) Reset() {
	*x = RemoteEnvironmentsKeyKinds{}
	mi := &file_bento_reports_v1_usage_proto_msgTypes[148]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *RemoteEnvironmentsKeyKinds) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*RemoteEnvironmentsKeyKinds) ProtoMessage() {}

func (x *RemoteEnvironmentsKeyKinds) ProtoReflect() protoreflect.Message {
	mi := &file_bento_reports_v1_usage_proto_msgTypes[148]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*RemoteEnvironmentsKeyKinds) Descriptor() ([]byte, []int) {
	return file_bento_reports_v1_usage_proto_rawDescGZIP(), []int{148}
}

func (x *RemoteEnvironmentsKeyKinds) GetApiKey() uint32 {
	if x != nil {
		return x.ApiKey
	}
	return 0
}

func (x *RemoteEnvironmentsKeyKinds) GetGateway() uint32 {
	if x != nil {
		return x.Gateway
	}
	return 0
}

func (x *RemoteEnvironmentsKeyKinds) GetChatgptSignIn() uint32 {
	if x != nil {
		return x.ChatgptSignIn
	}
	return 0
}

type KeepRunningUsage struct {
	state                     protoimpl.MessageState     `protogen:"open.v1"`
	QuitsWithProgramsKept     uint32                     `protobuf:"varint,1,opt,name=quits_with_programs_kept,json=quitsWithProgramsKept,proto3" json:"quits_with_programs_kept,omitempty"`
	AgentsKeptAtQuit          uint32                     `protobuf:"varint,2,opt,name=agents_kept_at_quit,json=agentsKeptAtQuit,proto3" json:"agents_kept_at_quit,omitempty"`
	ShellTabsKeptAtQuit       uint32                     `protobuf:"varint,3,opt,name=shell_tabs_kept_at_quit,json=shellTabsKeptAtQuit,proto3" json:"shell_tabs_kept_at_quit,omitempty"`
	AgentsFoundAgain          uint32                     `protobuf:"varint,4,opt,name=agents_found_again,json=agentsFoundAgain,proto3" json:"agents_found_again,omitempty"`
	AgentsGone                *KeepRunningAgentsGone     `protobuf:"bytes,5,opt,name=agents_gone,json=agentsGone,proto3" json:"agents_gone,omitempty"`
	HelperUpdated             *KeepRunningHelperUpdated  `protobuf:"bytes,6,opt,name=helper_updated,json=helperUpdated,proto3" json:"helper_updated,omitempty"`
	UpdateAnswered            *KeepRunningUpdateAnswered `protobuf:"bytes,7,opt,name=update_answered,json=updateAnswered,proto3" json:"update_answered,omitempty"`
	QuitAndEndAgents          *KeepRunningQuitAndEnd     `protobuf:"bytes,8,opt,name=quit_and_end_agents,json=quitAndEndAgents,proto3" json:"quit_and_end_agents,omitempty"`
	SignInsRenewedWhileClosed *KeepRunningSignInsRenewed `protobuf:"bytes,9,opt,name=sign_ins_renewed_while_closed,json=signInsRenewedWhileClosed,proto3" json:"sign_ins_renewed_while_closed,omitempty"`
	UsageReadingsDropped      uint32                     `protobuf:"varint,10,opt,name=usage_readings_dropped,json=usageReadingsDropped,proto3" json:"usage_readings_dropped,omitempty"`
	unknownFields             protoimpl.UnknownFields
	sizeCache                 protoimpl.SizeCache
}

func (x *KeepRunningUsage) Reset() {
	*x = KeepRunningUsage{}
	mi := &file_bento_reports_v1_usage_proto_msgTypes[149]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *KeepRunningUsage) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*KeepRunningUsage) ProtoMessage() {}

func (x *KeepRunningUsage) ProtoReflect() protoreflect.Message {
	mi := &file_bento_reports_v1_usage_proto_msgTypes[149]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*KeepRunningUsage) Descriptor() ([]byte, []int) {
	return file_bento_reports_v1_usage_proto_rawDescGZIP(), []int{149}
}

func (x *KeepRunningUsage) GetQuitsWithProgramsKept() uint32 {
	if x != nil {
		return x.QuitsWithProgramsKept
	}
	return 0
}

func (x *KeepRunningUsage) GetAgentsKeptAtQuit() uint32 {
	if x != nil {
		return x.AgentsKeptAtQuit
	}
	return 0
}

func (x *KeepRunningUsage) GetShellTabsKeptAtQuit() uint32 {
	if x != nil {
		return x.ShellTabsKeptAtQuit
	}
	return 0
}

func (x *KeepRunningUsage) GetAgentsFoundAgain() uint32 {
	if x != nil {
		return x.AgentsFoundAgain
	}
	return 0
}

func (x *KeepRunningUsage) GetAgentsGone() *KeepRunningAgentsGone {
	if x != nil {
		return x.AgentsGone
	}
	return nil
}

func (x *KeepRunningUsage) GetHelperUpdated() *KeepRunningHelperUpdated {
	if x != nil {
		return x.HelperUpdated
	}
	return nil
}

func (x *KeepRunningUsage) GetUpdateAnswered() *KeepRunningUpdateAnswered {
	if x != nil {
		return x.UpdateAnswered
	}
	return nil
}

func (x *KeepRunningUsage) GetQuitAndEndAgents() *KeepRunningQuitAndEnd {
	if x != nil {
		return x.QuitAndEndAgents
	}
	return nil
}

func (x *KeepRunningUsage) GetSignInsRenewedWhileClosed() *KeepRunningSignInsRenewed {
	if x != nil {
		return x.SignInsRenewedWhileClosed
	}
	return nil
}

func (x *KeepRunningUsage) GetUsageReadingsDropped() uint32 {
	if x != nil {
		return x.UsageReadingsDropped
	}
	return 0
}

type KeepRunningAgentsGone struct {
	state            protoimpl.MessageState `protogen:"open.v1"`
	Lost             uint32                 `protobuf:"varint,1,opt,name=lost,proto3" json:"lost,omitempty"`
	EndedFromMenuBar uint32                 `protobuf:"varint,2,opt,name=ended_from_menu_bar,json=endedFromMenuBar,proto3" json:"ended_from_menu_bar,omitempty"`
	unknownFields    protoimpl.UnknownFields
	sizeCache        protoimpl.SizeCache
}

func (x *KeepRunningAgentsGone) Reset() {
	*x = KeepRunningAgentsGone{}
	mi := &file_bento_reports_v1_usage_proto_msgTypes[150]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *KeepRunningAgentsGone) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*KeepRunningAgentsGone) ProtoMessage() {}

func (x *KeepRunningAgentsGone) ProtoReflect() protoreflect.Message {
	mi := &file_bento_reports_v1_usage_proto_msgTypes[150]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*KeepRunningAgentsGone) Descriptor() ([]byte, []int) {
	return file_bento_reports_v1_usage_proto_rawDescGZIP(), []int{150}
}

func (x *KeepRunningAgentsGone) GetLost() uint32 {
	if x != nil {
		return x.Lost
	}
	return 0
}

func (x *KeepRunningAgentsGone) GetEndedFromMenuBar() uint32 {
	if x != nil {
		return x.EndedFromMenuBar
	}
	return 0
}

type KeepRunningHelperUpdated struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	HandedOver    uint32                 `protobuf:"varint,1,opt,name=handed_over,json=handedOver,proto3" json:"handed_over,omitempty"`
	Replaced      uint32                 `protobuf:"varint,2,opt,name=replaced,proto3" json:"replaced,omitempty"`
	CantHandOver  uint32                 `protobuf:"varint,3,opt,name=cant_hand_over,json=cantHandOver,proto3" json:"cant_hand_over,omitempty"`
	Failed        uint32                 `protobuf:"varint,4,opt,name=failed,proto3" json:"failed,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *KeepRunningHelperUpdated) Reset() {
	*x = KeepRunningHelperUpdated{}
	mi := &file_bento_reports_v1_usage_proto_msgTypes[151]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *KeepRunningHelperUpdated) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*KeepRunningHelperUpdated) ProtoMessage() {}

func (x *KeepRunningHelperUpdated) ProtoReflect() protoreflect.Message {
	mi := &file_bento_reports_v1_usage_proto_msgTypes[151]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*KeepRunningHelperUpdated) Descriptor() ([]byte, []int) {
	return file_bento_reports_v1_usage_proto_rawDescGZIP(), []int{151}
}

func (x *KeepRunningHelperUpdated) GetHandedOver() uint32 {
	if x != nil {
		return x.HandedOver
	}
	return 0
}

func (x *KeepRunningHelperUpdated) GetReplaced() uint32 {
	if x != nil {
		return x.Replaced
	}
	return 0
}

func (x *KeepRunningHelperUpdated) GetCantHandOver() uint32 {
	if x != nil {
		return x.CantHandOver
	}
	return 0
}

func (x *KeepRunningHelperUpdated) GetFailed() uint32 {
	if x != nil {
		return x.Failed
	}
	return 0
}

type KeepRunningUpdateAnswered struct {
	state              protoimpl.MessageState `protogen:"open.v1"`
	WhenIdle           uint32                 `protobuf:"varint,1,opt,name=when_idle,json=whenIdle,proto3" json:"when_idle,omitempty"`
	EndAgentsAndUpdate uint32                 `protobuf:"varint,2,opt,name=end_agents_and_update,json=endAgentsAndUpdate,proto3" json:"end_agents_and_update,omitempty"`
	unknownFields      protoimpl.UnknownFields
	sizeCache          protoimpl.SizeCache
}

func (x *KeepRunningUpdateAnswered) Reset() {
	*x = KeepRunningUpdateAnswered{}
	mi := &file_bento_reports_v1_usage_proto_msgTypes[152]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *KeepRunningUpdateAnswered) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*KeepRunningUpdateAnswered) ProtoMessage() {}

func (x *KeepRunningUpdateAnswered) ProtoReflect() protoreflect.Message {
	mi := &file_bento_reports_v1_usage_proto_msgTypes[152]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*KeepRunningUpdateAnswered) Descriptor() ([]byte, []int) {
	return file_bento_reports_v1_usage_proto_rawDescGZIP(), []int{152}
}

func (x *KeepRunningUpdateAnswered) GetWhenIdle() uint32 {
	if x != nil {
		return x.WhenIdle
	}
	return 0
}

func (x *KeepRunningUpdateAnswered) GetEndAgentsAndUpdate() uint32 {
	if x != nil {
		return x.EndAgentsAndUpdate
	}
	return 0
}

type KeepRunningQuitAndEnd struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	Ok            uint32                 `protobuf:"varint,1,opt,name=ok,proto3" json:"ok,omitempty"`
	Failed        uint32                 `protobuf:"varint,2,opt,name=failed,proto3" json:"failed,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *KeepRunningQuitAndEnd) Reset() {
	*x = KeepRunningQuitAndEnd{}
	mi := &file_bento_reports_v1_usage_proto_msgTypes[153]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *KeepRunningQuitAndEnd) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*KeepRunningQuitAndEnd) ProtoMessage() {}

func (x *KeepRunningQuitAndEnd) ProtoReflect() protoreflect.Message {
	mi := &file_bento_reports_v1_usage_proto_msgTypes[153]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*KeepRunningQuitAndEnd) Descriptor() ([]byte, []int) {
	return file_bento_reports_v1_usage_proto_rawDescGZIP(), []int{153}
}

func (x *KeepRunningQuitAndEnd) GetOk() uint32 {
	if x != nil {
		return x.Ok
	}
	return 0
}

func (x *KeepRunningQuitAndEnd) GetFailed() uint32 {
	if x != nil {
		return x.Failed
	}
	return 0
}

type KeepRunningSignInsRenewed struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	Claude        uint32                 `protobuf:"varint,1,opt,name=claude,proto3" json:"claude,omitempty"`
	Chatgpt       uint32                 `protobuf:"varint,2,opt,name=chatgpt,proto3" json:"chatgpt,omitempty"`
	NotKept       uint32                 `protobuf:"varint,3,opt,name=not_kept,json=notKept,proto3" json:"not_kept,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *KeepRunningSignInsRenewed) Reset() {
	*x = KeepRunningSignInsRenewed{}
	mi := &file_bento_reports_v1_usage_proto_msgTypes[154]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *KeepRunningSignInsRenewed) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*KeepRunningSignInsRenewed) ProtoMessage() {}

func (x *KeepRunningSignInsRenewed) ProtoReflect() protoreflect.Message {
	mi := &file_bento_reports_v1_usage_proto_msgTypes[154]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*KeepRunningSignInsRenewed) Descriptor() ([]byte, []int) {
	return file_bento_reports_v1_usage_proto_rawDescGZIP(), []int{154}
}

func (x *KeepRunningSignInsRenewed) GetClaude() uint32 {
	if x != nil {
		return x.Claude
	}
	return 0
}

func (x *KeepRunningSignInsRenewed) GetChatgpt() uint32 {
	if x != nil {
		return x.Chatgpt
	}
	return 0
}

func (x *KeepRunningSignInsRenewed) GetNotKept() uint32 {
	if x != nil {
		return x.NotKept
	}
	return 0
}

type StarAskUsage struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	Shown         uint32                 `protobuf:"varint,1,opt,name=shown,proto3" json:"shown,omitempty"`
	Starred       uint32                 `protobuf:"varint,2,opt,name=starred,proto3" json:"starred,omitempty"`
	Opened        uint32                 `protobuf:"varint,3,opt,name=opened,proto3" json:"opened,omitempty"`
	Already       uint32                 `protobuf:"varint,4,opt,name=already,proto3" json:"already,omitempty"`
	Later         uint32                 `protobuf:"varint,5,opt,name=later,proto3" json:"later,omitempty"`
	No            uint32                 `protobuf:"varint,6,opt,name=no,proto3" json:"no,omitempty"`
	Undone        uint32                 `protobuf:"varint,7,opt,name=undone,proto3" json:"undone,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *StarAskUsage) Reset() {
	*x = StarAskUsage{}
	mi := &file_bento_reports_v1_usage_proto_msgTypes[155]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *StarAskUsage) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*StarAskUsage) ProtoMessage() {}

func (x *StarAskUsage) ProtoReflect() protoreflect.Message {
	mi := &file_bento_reports_v1_usage_proto_msgTypes[155]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*StarAskUsage) Descriptor() ([]byte, []int) {
	return file_bento_reports_v1_usage_proto_rawDescGZIP(), []int{155}
}

func (x *StarAskUsage) GetShown() uint32 {
	if x != nil {
		return x.Shown
	}
	return 0
}

func (x *StarAskUsage) GetStarred() uint32 {
	if x != nil {
		return x.Starred
	}
	return 0
}

func (x *StarAskUsage) GetOpened() uint32 {
	if x != nil {
		return x.Opened
	}
	return 0
}

func (x *StarAskUsage) GetAlready() uint32 {
	if x != nil {
		return x.Already
	}
	return 0
}

func (x *StarAskUsage) GetLater() uint32 {
	if x != nil {
		return x.Later
	}
	return 0
}

func (x *StarAskUsage) GetNo() uint32 {
	if x != nil {
		return x.No
	}
	return 0
}

func (x *StarAskUsage) GetUndone() uint32 {
	if x != nil {
		return x.Undone
	}
	return 0
}

type SuggestionsUsage struct {
	state          protoimpl.MessageState `protogen:"open.v1"`
	KeyTip         *SuggestionCounts      `protobuf:"bytes,1,opt,name=key_tip,json=keyTip,proto3" json:"key_tip,omitempty"`
	KeysIntro      *SuggestionCounts      `protobuf:"bytes,2,opt,name=keys_intro,json=keysIntro,proto3" json:"keys_intro,omitempty"`
	StarAsk        *SuggestionCounts      `protobuf:"bytes,3,opt,name=star_ask,json=starAsk,proto3" json:"star_ask,omitempty"`
	PrSuggest      *SuggestionCounts      `protobuf:"bytes,4,opt,name=pr_suggest,json=prSuggest,proto3" json:"pr_suggest,omitempty"`
	MissedWait     *SuggestionCounts      `protobuf:"bytes,5,opt,name=missed_wait,json=missedWait,proto3" json:"missed_wait,omitempty"`
	Sandbox        *SuggestionCounts      `protobuf:"bytes,6,opt,name=sandbox,proto3" json:"sandbox,omitempty"`
	Overview       *SuggestionCounts      `protobuf:"bytes,7,opt,name=overview,proto3" json:"overview,omitempty"`
	BackgroundTask *SuggestionCounts      `protobuf:"bytes,8,opt,name=background_task,json=backgroundTask,proto3" json:"background_task,omitempty"`
	FirstTask      *SuggestionCounts      `protobuf:"bytes,9,opt,name=first_task,json=firstTask,proto3" json:"first_task,omitempty"`
	OverviewDeck   *SuggestionCounts      `protobuf:"bytes,10,opt,name=overview_deck,json=overviewDeck,proto3" json:"overview_deck,omitempty"`
	unknownFields  protoimpl.UnknownFields
	sizeCache      protoimpl.SizeCache
}

func (x *SuggestionsUsage) Reset() {
	*x = SuggestionsUsage{}
	mi := &file_bento_reports_v1_usage_proto_msgTypes[156]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *SuggestionsUsage) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*SuggestionsUsage) ProtoMessage() {}

func (x *SuggestionsUsage) ProtoReflect() protoreflect.Message {
	mi := &file_bento_reports_v1_usage_proto_msgTypes[156]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*SuggestionsUsage) Descriptor() ([]byte, []int) {
	return file_bento_reports_v1_usage_proto_rawDescGZIP(), []int{156}
}

func (x *SuggestionsUsage) GetKeyTip() *SuggestionCounts {
	if x != nil {
		return x.KeyTip
	}
	return nil
}

func (x *SuggestionsUsage) GetKeysIntro() *SuggestionCounts {
	if x != nil {
		return x.KeysIntro
	}
	return nil
}

func (x *SuggestionsUsage) GetStarAsk() *SuggestionCounts {
	if x != nil {
		return x.StarAsk
	}
	return nil
}

func (x *SuggestionsUsage) GetPrSuggest() *SuggestionCounts {
	if x != nil {
		return x.PrSuggest
	}
	return nil
}

func (x *SuggestionsUsage) GetMissedWait() *SuggestionCounts {
	if x != nil {
		return x.MissedWait
	}
	return nil
}

func (x *SuggestionsUsage) GetSandbox() *SuggestionCounts {
	if x != nil {
		return x.Sandbox
	}
	return nil
}

func (x *SuggestionsUsage) GetOverview() *SuggestionCounts {
	if x != nil {
		return x.Overview
	}
	return nil
}

func (x *SuggestionsUsage) GetBackgroundTask() *SuggestionCounts {
	if x != nil {
		return x.BackgroundTask
	}
	return nil
}

func (x *SuggestionsUsage) GetFirstTask() *SuggestionCounts {
	if x != nil {
		return x.FirstTask
	}
	return nil
}

func (x *SuggestionsUsage) GetOverviewDeck() *SuggestionCounts {
	if x != nil {
		return x.OverviewDeck
	}
	return nil
}

type SuggestionCounts struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	Shown         uint32                 `protobuf:"varint,1,opt,name=shown,proto3" json:"shown,omitempty"`
	Acted         uint32                 `protobuf:"varint,2,opt,name=acted,proto3" json:"acted,omitempty"`
	Closed        uint32                 `protobuf:"varint,3,opt,name=closed,proto3" json:"closed,omitempty"`
	Retired       uint32                 `protobuf:"varint,4,opt,name=retired,proto3" json:"retired,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *SuggestionCounts) Reset() {
	*x = SuggestionCounts{}
	mi := &file_bento_reports_v1_usage_proto_msgTypes[157]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *SuggestionCounts) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*SuggestionCounts) ProtoMessage() {}

func (x *SuggestionCounts) ProtoReflect() protoreflect.Message {
	mi := &file_bento_reports_v1_usage_proto_msgTypes[157]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*SuggestionCounts) Descriptor() ([]byte, []int) {
	return file_bento_reports_v1_usage_proto_rawDescGZIP(), []int{157}
}

func (x *SuggestionCounts) GetShown() uint32 {
	if x != nil {
		return x.Shown
	}
	return 0
}

func (x *SuggestionCounts) GetActed() uint32 {
	if x != nil {
		return x.Acted
	}
	return 0
}

func (x *SuggestionCounts) GetClosed() uint32 {
	if x != nil {
		return x.Closed
	}
	return 0
}

func (x *SuggestionCounts) GetRetired() uint32 {
	if x != nil {
		return x.Retired
	}
	return 0
}

type TypedSentencesUsage struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	Ran           *TypedSentencesRan     `protobuf:"bytes,1,opt,name=ran,proto3" json:"ran,omitempty"`
	NotWhatIMeant uint32                 `protobuf:"varint,2,opt,name=not_what_i_meant,json=notWhatIMeant,proto3" json:"not_what_i_meant,omitempty"`
	NothingFound  uint32                 `protobuf:"varint,3,opt,name=nothing_found,json=nothingFound,proto3" json:"nothing_found,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *TypedSentencesUsage) Reset() {
	*x = TypedSentencesUsage{}
	mi := &file_bento_reports_v1_usage_proto_msgTypes[158]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *TypedSentencesUsage) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*TypedSentencesUsage) ProtoMessage() {}

func (x *TypedSentencesUsage) ProtoReflect() protoreflect.Message {
	mi := &file_bento_reports_v1_usage_proto_msgTypes[158]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*TypedSentencesUsage) Descriptor() ([]byte, []int) {
	return file_bento_reports_v1_usage_proto_rawDescGZIP(), []int{158}
}

func (x *TypedSentencesUsage) GetRan() *TypedSentencesRan {
	if x != nil {
		return x.Ran
	}
	return nil
}

func (x *TypedSentencesUsage) GetNotWhatIMeant() uint32 {
	if x != nil {
		return x.NotWhatIMeant
	}
	return 0
}

func (x *TypedSentencesUsage) GetNothingFound() uint32 {
	if x != nil {
		return x.NothingFound
	}
	return 0
}

type TypedSentencesRan struct {
	state             protoimpl.MessageState `protogen:"open.v1"`
	NewAgent          uint32                 `protobuf:"varint,1,opt,name=new_agent,json=newAgent,proto3" json:"new_agent,omitempty"`
	NewWorktree       uint32                 `protobuf:"varint,2,opt,name=new_worktree,json=newWorktree,proto3" json:"new_worktree,omitempty"`
	NewShellTab       uint32                 `protobuf:"varint,3,opt,name=new_shell_tab,json=newShellTab,proto3" json:"new_shell_tab,omitempty"`
	OpenWorktree      uint32                 `protobuf:"varint,4,opt,name=open_worktree,json=openWorktree,proto3" json:"open_worktree,omitempty"`
	Commit            uint32                 `protobuf:"varint,5,opt,name=commit,proto3" json:"commit,omitempty"`
	Find              uint32                 `protobuf:"varint,6,opt,name=find,proto3" json:"find,omitempty"`
	StartWork         uint32                 `protobuf:"varint,7,opt,name=start_work,json=startWork,proto3" json:"start_work,omitempty"`
	CreatePullRequest uint32                 `protobuf:"varint,8,opt,name=create_pull_request,json=createPullRequest,proto3" json:"create_pull_request,omitempty"`
	NewIssue          uint32                 `protobuf:"varint,9,opt,name=new_issue,json=newIssue,proto3" json:"new_issue,omitempty"`
	RestartSet        uint32                 `protobuf:"varint,10,opt,name=restart_set,json=restartSet,proto3" json:"restart_set,omitempty"`
	SleepSet          uint32                 `protobuf:"varint,11,opt,name=sleep_set,json=sleepSet,proto3" json:"sleep_set,omitempty"`
	WakeSet           uint32                 `protobuf:"varint,12,opt,name=wake_set,json=wakeSet,proto3" json:"wake_set,omitempty"`
	Mute              uint32                 `protobuf:"varint,13,opt,name=mute,proto3" json:"mute,omitempty"`
	Unmute            uint32                 `protobuf:"varint,14,opt,name=unmute,proto3" json:"unmute,omitempty"`
	Budget            uint32                 `protobuf:"varint,15,opt,name=budget,proto3" json:"budget,omitempty"`
	Rename            uint32                 `protobuf:"varint,16,opt,name=rename,proto3" json:"rename,omitempty"`
	PortForward       uint32                 `protobuf:"varint,17,opt,name=port_forward,json=portForward,proto3" json:"port_forward,omitempty"`
	Several           uint32                 `protobuf:"varint,18,opt,name=several,proto3" json:"several,omitempty"`
	unknownFields     protoimpl.UnknownFields
	sizeCache         protoimpl.SizeCache
}

func (x *TypedSentencesRan) Reset() {
	*x = TypedSentencesRan{}
	mi := &file_bento_reports_v1_usage_proto_msgTypes[159]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *TypedSentencesRan) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*TypedSentencesRan) ProtoMessage() {}

func (x *TypedSentencesRan) ProtoReflect() protoreflect.Message {
	mi := &file_bento_reports_v1_usage_proto_msgTypes[159]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*TypedSentencesRan) Descriptor() ([]byte, []int) {
	return file_bento_reports_v1_usage_proto_rawDescGZIP(), []int{159}
}

func (x *TypedSentencesRan) GetNewAgent() uint32 {
	if x != nil {
		return x.NewAgent
	}
	return 0
}

func (x *TypedSentencesRan) GetNewWorktree() uint32 {
	if x != nil {
		return x.NewWorktree
	}
	return 0
}

func (x *TypedSentencesRan) GetNewShellTab() uint32 {
	if x != nil {
		return x.NewShellTab
	}
	return 0
}

func (x *TypedSentencesRan) GetOpenWorktree() uint32 {
	if x != nil {
		return x.OpenWorktree
	}
	return 0
}

func (x *TypedSentencesRan) GetCommit() uint32 {
	if x != nil {
		return x.Commit
	}
	return 0
}

func (x *TypedSentencesRan) GetFind() uint32 {
	if x != nil {
		return x.Find
	}
	return 0
}

func (x *TypedSentencesRan) GetStartWork() uint32 {
	if x != nil {
		return x.StartWork
	}
	return 0
}

func (x *TypedSentencesRan) GetCreatePullRequest() uint32 {
	if x != nil {
		return x.CreatePullRequest
	}
	return 0
}

func (x *TypedSentencesRan) GetNewIssue() uint32 {
	if x != nil {
		return x.NewIssue
	}
	return 0
}

func (x *TypedSentencesRan) GetRestartSet() uint32 {
	if x != nil {
		return x.RestartSet
	}
	return 0
}

func (x *TypedSentencesRan) GetSleepSet() uint32 {
	if x != nil {
		return x.SleepSet
	}
	return 0
}

func (x *TypedSentencesRan) GetWakeSet() uint32 {
	if x != nil {
		return x.WakeSet
	}
	return 0
}

func (x *TypedSentencesRan) GetMute() uint32 {
	if x != nil {
		return x.Mute
	}
	return 0
}

func (x *TypedSentencesRan) GetUnmute() uint32 {
	if x != nil {
		return x.Unmute
	}
	return 0
}

func (x *TypedSentencesRan) GetBudget() uint32 {
	if x != nil {
		return x.Budget
	}
	return 0
}

func (x *TypedSentencesRan) GetRename() uint32 {
	if x != nil {
		return x.Rename
	}
	return 0
}

func (x *TypedSentencesRan) GetPortForward() uint32 {
	if x != nil {
		return x.PortForward
	}
	return 0
}

func (x *TypedSentencesRan) GetSeveral() uint32 {
	if x != nil {
		return x.Several
	}
	return 0
}

var File_bento_reports_v1_usage_proto protoreflect.FileDescriptor

const file_bento_reports_v1_usage_proto_rawDesc = "" +
	"\n" +
	"\x1cbento/reports/v1/usage.proto\x12\x10bento.reports.v1\"\x94\x0e\n" +
	"\x05Usage\x12,\n" +
	"\x03app\x18\x01 \x01(\v2\x1a.bento.reports.v1.AppUsageR\x03app\x12K\n" +
	"\x0eagent_accounts\x18\x02 \x01(\v2$.bento.reports.v1.AgentAccountsUsageR\ragentAccounts\x12P\n" +
	"\x11code_host_sign_in\x18\x03 \x01(\v2%.bento.reports.v1.CodeHostSignInUsageR\x0ecodeHostSignIn\x12<\n" +
	"\tnew_space\x18\x04 \x01(\v2\x1f.bento.reports.v1.NewSpaceUsageR\bnewSpace\x125\n" +
	"\x06spaces\x18\x05 \x01(\v2\x1d.bento.reports.v1.SpacesUsageR\x06spaces\x125\n" +
	"\x06agents\x18\x06 \x01(\v2\x1d.bento.reports.v1.AgentsUsageR\x06agents\x12>\n" +
	"\tsandboxes\x18\a \x01(\v2 .bento.reports.v1.SandboxesUsageR\tsandboxes\x12>\n" +
	"\tworktrees\x18\b \x01(\v2 .bento.reports.v1.WorktreesUsageR\tworktrees\x12;\n" +
	"\bshipping\x18\t \x01(\v2\x1f.bento.reports.v1.ShippingUsageR\bshipping\x12>\n" +
	"\tapprovals\x18\n" +
	" \x01(\v2 .bento.reports.v1.ApprovalsUsageR\tapprovals\x12>\n" +
	"\tconcierge\x18\v \x01(\v2 .bento.reports.v1.ConciergeUsageR\tconcierge\x12<\n" +
	"\tcode_host\x18\f \x01(\v2\x1f.bento.reports.v1.CodeHostUsageR\bcodeHost\x125\n" +
	"\x06review\x18\r \x01(\v2\x1d.bento.reports.v1.ReviewUsageR\x06review\x12;\n" +
	"\boverview\x18\x0e \x01(\v2\x1f.bento.reports.v1.OverviewUsageR\boverview\x12N\n" +
	"\x11navigation_opened\x18\x0f \x01(\v2!.bento.reports.v1.NavigationUsageR\x10navigationOpened\x12/\n" +
	"\x04tabs\x18\x10 \x01(\v2\x1b.bento.reports.v1.TabsUsageR\x04tabs\x122\n" +
	"\x05diffs\x18\x11 \x01(\v2\x1c.bento.reports.v1.DiffsUsageR\x05diffs\x125\n" +
	"\x06editor\x18\x12 \x01(\v2\x1d.bento.reports.v1.EditorUsageR\x06editor\x12;\n" +
	"\bsettings\x18\x13 \x01(\v2\x1f.bento.reports.v1.SettingsUsageR\bsettings\x12J\n" +
	"\rnotifications\x18\x14 \x01(\v2$.bento.reports.v1.NotificationsUsageR\rnotifications\x12?\n" +
	"\n" +
	"tool_reads\x18\x15 \x01(\v2 .bento.reports.v1.ToolReadsUsageR\ttoolReads\x12/\n" +
	"\x04demo\x18\x16 \x01(\v2\x1b.bento.reports.v1.DemoUsageR\x04demo\x12H\n" +
	"\rtool_failures\x18\x17 \x01(\v2#.bento.reports.v1.ToolFailuresUsageR\ftoolFailures\x12Z\n" +
	"\x13remote_environments\x18\x18 \x01(\v2).bento.reports.v1.RemoteEnvironmentsUsageR\x12remoteEnvironments\x12E\n" +
	"\fkeep_running\x18\x19 \x01(\v2\".bento.reports.v1.KeepRunningUsageR\vkeepRunning\x129\n" +
	"\bstar_ask\x18\x1a \x01(\v2\x1e.bento.reports.v1.StarAskUsageR\astarAsk\x12D\n" +
	"\vsuggestions\x18\x1b \x01(\v2\".bento.reports.v1.SuggestionsUsageR\vsuggestions\x12N\n" +
	"\x0ftyped_sentences\x18\x1c \x01(\v2%.bento.reports.v1.TypedSentencesUsageR\x0etypedSentences\"\xbb\x01\n" +
	"\bAppUsage\x123\n" +
	"\x06update\x18\x02 \x01(\v2\x1b.bento.reports.v1.AppUpdateR\x06update\x129\n" +
	"\bfeedback\x18\x03 \x01(\v2\x1d.bento.reports.v1.AppFeedbackR\bfeedback\x12?\n" +
	"\fwindow_froze\x18\x04 \x01(\v2\x1c.bento.reports.v1.AppFreezesR\vwindowFroze\"\xcf\x06\n" +
	"\n" +
	"AppFreezes\x12+\n" +
	"\x12waiting_for_a_lock\x18\x01 \x01(\rR\x0fwaitingForALock\x12+\n" +
	"\x11inside_libghostty\x18\x02 \x01(\rR\x10insideLibghostty\x12%\n" +
	"\x0ebusy_computing\x18\x03 \x01(\rR\rbusyComputing\x12F\n" +
	"!waiting_for_a_program_or_the_disk\x18\x04 \x01(\rR\x1bwaitingForAProgramOrTheDisk\x126\n" +
	"\x18bento_stopped_as_a_whole\x18\x05 \x01(\rR\x14bentoStoppedAsAWhole\x12#\n" +
	"\rcomputer_busy\x18\x06 \x01(\rR\fcomputerBusy\x12+\n" +
	"\x12drawing_on_the_gpu\x18\a \x01(\rR\x0fdrawingOnTheGpu\x12\x18\n" +
	"\aunclear\x18\b \x01(\rR\aunclear\x12'\n" +
	"\x10not_given_a_core\x18\t \x01(\rR\rnotGivenACore\x12,\n" +
	"\x12waiting_for_memory\x18\n" +
	" \x01(\rR\x10waitingForMemory\x12,\n" +
	"\x12waiting_for_docker\x18\v \x01(\rR\x10waitingForDocker\x12A\n" +
	"\x1dmain_thread_stopped_answering\x18\f \x01(\rR\x1amainThreadStoppedAnswering\x12J\n" +
	"#waiting_for_macos_to_take_the_frame\x18\r \x01(\rR\x1dwaitingForMacosToTakeTheFrame\x12[\n" +
	",waiting_for_the_compositor_to_take_the_frame\x18\x0e \x01(\rR%waitingForTheCompositorToTakeTheFrame\x12)\n" +
	"\x11window_not_in_use\x18\x0f \x01(\rR\x0ewindowNotInUse\x128\n" +
	"\x18memory_pressure_critical\x18\x10 \x01(\rR\x16memoryPressureCritical\"=\n" +
	"\vAppFeedback\x12\x16\n" +
	"\x06opened\x18\x01 \x01(\rR\x06opened\x12\x16\n" +
	"\x06posted\x18\x02 \x01(\rR\x06posted\"\x81\x01\n" +
	"\tAppUpdate\x12\x1c\n" +
	"\tinstalled\x18\x01 \x01(\rR\tinstalled\x12H\n" +
	"\x0efailed_because\x18\x03 \x01(\v2!.bento.reports.v1.AppUpdateFailedR\rfailedBecauseJ\x04\b\x02\x10\x03R\x06failed\"\xd2\x01\n" +
	"\x0fAppUpdateFailed\x12#\n" +
	"\rnothing_newer\x18\x01 \x01(\rR\fnothingNewer\x12\x1a\n" +
	"\bdownload\x18\x02 \x01(\rR\bdownload\x122\n" +
	"\x15checksum_or_signature\x18\x03 \x01(\rR\x13checksumOrSignature\x12\x1a\n" +
	"\bhomebrew\x18\x04 \x01(\rR\bhomebrew\x12\x18\n" +
	"\areplace\x18\x05 \x01(\rR\areplace\x12\x14\n" +
	"\x05other\x18\x06 \x01(\rR\x05other\"\x87\x05\n" +
	"\x12AgentAccountsUsage\x12T\n" +
	"\x13test_button_pressed\x18\x01 \x01(\v2$.bento.reports.v1.AccountTestResultsR\x11testButtonPressed\x129\n" +
	"\asign_in\x18\x02 \x01(\v2 .bento.reports.v1.AccountsSignInR\x06signIn\x12d\n" +
	"\x1cagent_moved_to_other_account\x18\x03 \x01(\v2$.bento.reports.v1.AccountsAgentMovedR\x18agentMovedToOtherAccount\x12%\n" +
	"\x0eaccounts_added\x18\x04 \x01(\rR\raccountsAdded\x12'\n" +
	"\x0faccounts_edited\x18\x05 \x01(\rR\x0eaccountsEdited\x12)\n" +
	"\x10accounts_removed\x18\x06 \x01(\rR\x0faccountsRemoved\x128\n" +
	"\x06budget\x18\a \x01(\v2 .bento.reports.v1.AccountsBudgetR\x06budget\x12[\n" +
	"\x17default_account_changed\x18\b \x01(\v2#.bento.reports.v1.AccountChosenFromR\x15defaultAccountChanged\x12h\n" +
	"\x19concierge_account_changed\x18\t \x01(\v2,.bento.reports.v1.ConciergeAccountChosenFromR\x17conciergeAccountChanged\"o\n" +
	"\x1aConciergeAccountChosenFrom\x12\x1f\n" +
	"\vusage_popup\x18\x01 \x01(\rR\n" +
	"usagePopup\x12\x1a\n" +
	"\bsettings\x18\x02 \x01(\rR\bsettings\x12\x14\n" +
	"\x05other\x18\x03 \x01(\rR\x05other\"\x98\x01\n" +
	"\x11AccountChosenFrom\x12\x1f\n" +
	"\vusage_popup\x18\x01 \x01(\rR\n" +
	"usagePopup\x12\x16\n" +
	"\x06search\x18\x02 \x01(\rR\x06search\x12\x1a\n" +
	"\bsettings\x18\x03 \x01(\rR\bsettings\x12\x18\n" +
	"\aballoon\x18\x04 \x01(\rR\aballoon\x12\x14\n" +
	"\x05other\x18\x05 \x01(\rR\x05other\"i\n" +
	"\x12AccountTestResults\x12\x16\n" +
	"\x06passed\x18\x01 \x01(\rR\x06passed\x12;\n" +
	"\x06failed\x18\x02 \x01(\v2#.bento.reports.v1.AccountTestFailedR\x06failed\"\xfa\x03\n" +
	"\x11AccountTestFailed\x12&\n" +
	"\x0fsign_in_expired\x18\x01 \x01(\rR\rsignInExpired\x12&\n" +
	"\x0fsign_in_missing\x18\x02 \x01(\rR\rsignInMissing\x12,\n" +
	"\x12sign_in_unreadable\x18\x03 \x01(\rR\x10signInUnreadable\x121\n" +
	"\x15bento_sign_in_missing\x18\x04 \x01(\rR\x12bentoSignInMissing\x12%\n" +
	"\x0evariable_empty\x18\x05 \x01(\rR\rvariableEmpty\x123\n" +
	"\x16script_waits_for_input\x18\x06 \x01(\rR\x13scriptWaitsForInput\x124\n" +
	"\x16script_printed_nothing\x18\a \x01(\rR\x14scriptPrintedNothing\x12)\n" +
	"\x10provider_refused\x18\b \x01(\rR\x0fproviderRefused\x121\n" +
	"\x14provider_unreachable\x18\t \x01(\rR\x13providerUnreachable\x12\x14\n" +
	"\x05other\x18\n" +
	" \x01(\rR\x05other\x12.\n" +
	"\x13agent_not_installed\x18\v \x01(\rR\x11agentNotInstalled\"\xbe\x01\n" +
	"\x0eAccountsSignIn\x12N\n" +
	"\x0esigned_in_from\x18\x01 \x01(\v2(.bento.reports.v1.AccountsSignInSignedInR\fsignedInFrom\x12\x1c\n" +
	"\tcancelled\x18\x02 \x01(\rR\tcancelled\x12>\n" +
	"\x06failed\x18\x03 \x01(\v2&.bento.reports.v1.AccountsSignInFailedR\x06failed\"\xbd\x02\n" +
	"\x16AccountsSignInSignedIn\x12+\n" +
	"\x11settings_accounts\x18\x01 \x01(\rR\x10settingsAccounts\x12'\n" +
	"\x0ffailure_balloon\x18\x02 \x01(\rR\x0efailureBalloon\x12&\n" +
	"\x0fnew_space_sheet\x18\x03 \x01(\rR\rnewSpaceSheet\x12'\n" +
	"\x0fconcierge_error\x18\x04 \x01(\rR\x0econciergeError\x12,\n" +
	"\x12login_in_concierge\x18\x05 \x01(\rR\x10loginInConcierge\x12+\n" +
	"\x12login_in_agent_tab\x18\x06 \x01(\rR\x0floginInAgentTab\x12!\n" +
	"\fstart_screen\x18\a \x01(\rR\vstartScreen\"\x8e\x02\n" +
	"\x14AccountsSignInFailed\x12.\n" +
	"\x13agent_not_installed\x18\x01 \x01(\rR\x11agentNotInstalled\x12'\n" +
	"\x0fkeychain_denied\x18\x02 \x01(\rR\x0ekeychainDenied\x125\n" +
	"\x17other_account_signed_in\x18\x03 \x01(\rR\x14otherAccountSignedIn\x12\x1b\n" +
	"\ttimed_out\x18\x04 \x01(\rR\btimedOut\x123\n" +
	"\x16concierge_cant_sign_in\x18\x05 \x01(\rR\x13conciergeCantSignIn\x12\x14\n" +
	"\x05other\x18\x06 \x01(\rR\x05other\"\x8e\x01\n" +
	"\x12AccountsAgentMoved\x12A\n" +
	"\n" +
	"moved_from\x18\x01 \x01(\v2\".bento.reports.v1.AccountMovedFromR\tmovedFrom\x12\x16\n" +
	"\x06failed\x18\x02 \x01(\rR\x06failed\x12\x1d\n" +
	"\n" +
	"moved_back\x18\x03 \x01(\rR\tmovedBack\"\x92\x01\n" +
	"\x10AccountMovedFrom\x12\x1f\n" +
	"\vusage_popup\x18\x01 \x01(\rR\n" +
	"usagePopup\x12\x1b\n" +
	"\tmove_them\x18\x02 \x01(\rR\bmoveThem\x12\x16\n" +
	"\x06search\x18\x03 \x01(\rR\x06search\x12\x12\n" +
	"\x04tool\x18\x04 \x01(\rR\x04tool\x12\x14\n" +
	"\x05other\x18\x05 \x01(\rR\x05other\"8\n" +
	"\x0eAccountsBudget\x12\x10\n" +
	"\x03set\x18\x01 \x01(\rR\x03set\x12\x14\n" +
	"\x05ended\x18\x02 \x01(\rR\x05ended\"\xa4\x01\n" +
	"\x13CodeHostSignInUsage\x12?\n" +
	"\tsigned_in\x18\x01 \x01(\v2\".bento.reports.v1.GitHostsSignedInR\bsignedIn\x12L\n" +
	"\x0esign_in_failed\x18\x02 \x01(\v2&.bento.reports.v1.GitHostsSignInFailedR\fsignInFailed\"B\n" +
	"\x10GitHostsSignedIn\x12\x16\n" +
	"\x06github\x18\x01 \x01(\rR\x06github\x12\x16\n" +
	"\x06gitlab\x18\x02 \x01(\rR\x06gitlab\"\xd8\x02\n" +
	"\x14GitHostsSignInFailed\x12*\n" +
	"\x11denied_in_browser\x18\x01 \x01(\rR\x0fdeniedInBrowser\x12!\n" +
	"\fcode_expired\x18\x02 \x01(\rR\vcodeExpired\x12\x1f\n" +
	"\vglab_failed\x18\x03 \x01(\rR\n" +
	"glabFailed\x12#\n" +
	"\rtoken_refused\x18\x04 \x01(\rR\ftokenRefused\x12\x1b\n" +
	"\ttimed_out\x18\x05 \x01(\rR\btimedOut\x12\x14\n" +
	"\x05other\x18\x06 \x01(\rR\x05other\x12;\n" +
	"\x1acode_expired_page_unopened\x18\a \x01(\rR\x17codeExpiredPageUnopened\x12;\n" +
	"\x1acode_expired_window_closed\x18\b \x01(\rR\x17codeExpiredWindowClosed\"\xb7\a\n" +
	"\rNewSpaceUsage\x12A\n" +
	"\vopened_from\x18\x01 \x01(\v2 .bento.reports.v1.NewSpaceOpenedR\n" +
	"openedFrom\x125\n" +
	"\x05added\x18\x02 \x01(\v2\x1f.bento.reports.v1.NewSpaceAddedR\x05added\x12B\n" +
	"\n" +
	"add_failed\x18\x03 \x01(\v2#.bento.reports.v1.NewSpaceAddFailedR\taddFailed\x12g\n" +
	"\x17cancelled_while_showing\x18\x04 \x01(\v2/.bento.reports.v1.NewSpaceCancelledWhileShowingR\x15cancelledWhileShowing\x125\n" +
	"\x05clone\x18\x05 \x01(\v2\x1f.bento.reports.v1.NewSpaceCloneR\x05clone\x12W\n" +
	"\x11inside_repository\x18\x06 \x01(\v2*.bento.reports.v1.NewSpaceInsideRepositoryR\x10insideRepository\x12.\n" +
	"\x13handed_to_concierge\x18\a \x01(\rR\x11handedToConcierge\x120\n" +
	"\x14settings_opened_over\x18\b \x01(\rR\x12settingsOpenedOver\x128\n" +
	"\x06choose\x18\t \x01(\v2 .bento.reports.v1.NewSpaceChooseR\x06choose\x12D\n" +
	"\ragent_install\x18\n" +
	" \x01(\v2\x1f.bento.reports.v1.AgentInstallsR\fagentInstall\x12/\n" +
	"\x14use_docker_for_agent\x18\v \x01(\rR\x11useDockerForAgent\x12N\n" +
	"\x0eproject_screen\x18\f \x01(\v2'.bento.reports.v1.NewSpaceProjectScreenR\rprojectScreen\x12H\n" +
	"\fproject_from\x18\r \x01(\v2%.bento.reports.v1.NewSpaceProjectFromR\vprojectFrom\x12B\n" +
	"\n" +
	"first_task\x18\x0e \x01(\v2#.bento.reports.v1.NewSpaceFirstTaskR\tfirstTask\"\xd9\x01\n" +
	"\x11NewSpaceFirstTask\x12.\n" +
	"\x13closed_without_task\x18\x02 \x01(\rR\x11closedWithoutTask\x12\x1d\n" +
	"\n" +
	"from_typed\x18\x03 \x01(\rR\tfromTyped\x12!\n" +
	"\ffrom_starter\x18\x04 \x01(\rR\vfromStarter\x12\x1d\n" +
	"\n" +
	"from_empty\x18\x05 \x01(\rR\tfromEmpty\x12\x1b\n" +
	"\tfrom_link\x18\x06 \x01(\rR\bfromLinkJ\x04\b\x01\x10\x02R\x10window_by_itself\"\x9a\x01\n" +
	"\x15NewSpaceProjectScreen\x12\x19\n" +
	"\bno_agent\x18\x01 \x01(\rR\anoAgent\x12\x1b\n" +
	"\tone_agent\x18\x02 \x01(\rR\boneAgent\x12%\n" +
	"\x0eseveral_agents\x18\x03 \x01(\rR\rseveralAgents\x12\"\n" +
	"\rnot_signed_in\x18\x04 \x01(\rR\vnotSignedIn\"\x8f\x01\n" +
	"\x13NewSpaceProjectFrom\x12\x14\n" +
	"\x05found\x18\x01 \x01(\rR\x05found\x12\x16\n" +
	"\x06chosen\x18\x02 \x01(\rR\x06chosen\x12\x16\n" +
	"\x06pasted\x18\x03 \x01(\rR\x06pasted\x12\x18\n" +
	"\adropped\x18\x04 \x01(\rR\adropped\x12\x18\n" +
	"\acommand\x18\x05 \x01(\rR\acommand\"\xd6\x02\n" +
	"\rAgentInstalls\x12$\n" +
	"\x0efrom_new_space\x18\x01 \x01(\rR\ffromNewSpace\x12*\n" +
	"\x11from_start_screen\x18\x02 \x01(\rR\x0ffromStartScreen\x12\x1c\n" +
	"\tinstalled\x18\x03 \x01(\rR\tinstalled\x12&\n" +
	"\x0fnot_found_after\x18\x04 \x01(\rR\rnotFoundAfter\x124\n" +
	"\x16failed_program_missing\x18\x05 \x01(\rR\x14failedProgramMissing\x12*\n" +
	"\x11failed_npm_denied\x18\x06 \x01(\rR\x0ffailedNpmDenied\x12(\n" +
	"\x10failed_timed_out\x18\a \x01(\rR\x0efailedTimedOut\x12!\n" +
	"\ffailed_other\x18\b \x01(\rR\vfailedOther\"v\n" +
	"\x0eNewSpaceChoose\x12\x16\n" +
	"\x06opened\x18\x01 \x01(\rR\x06opened\x12\x16\n" +
	"\x06picked\x18\x02 \x01(\rR\x06picked\x12\x1c\n" +
	"\tcancelled\x18\x03 \x01(\rR\tcancelled\x12\x16\n" +
	"\x06failed\x18\x04 \x01(\rR\x06failed\"\xa0\x01\n" +
	"\x18NewSpaceInsideRepository\x12!\n" +
	"\fsheets_shown\x18\x01 \x01(\rR\vsheetsShown\x12\x1b\n" +
	"\tused_root\x18\x02 \x01(\rR\busedRoot\x121\n" +
	"\x15added_as_folder_space\x18\x04 \x01(\rR\x12addedAsFolderSpaceJ\x04\b\x03\x10\x04R\vkept_folder\"\xb0\x01\n" +
	"\x0eNewSpaceOpened\x12\x19\n" +
	"\bapp_menu\x18\x01 \x01(\rR\aappMenu\x12#\n" +
	"\rspaces_window\x18\x02 \x01(\rR\fspacesWindow\x12!\n" +
	"\fstart_screen\x18\x03 \x01(\rR\vstartScreen\x12\x1f\n" +
	"\vtool_window\x18\x04 \x01(\rR\n" +
	"toolWindow\x12\x1a\n" +
	"\boverview\x18\x05 \x01(\rR\boverview\"\x90\x01\n" +
	"\rNewSpaceAdded\x12=\n" +
	"\x06source\x18\x01 \x01(\v2%.bento.reports.v1.NewSpaceAddedSourceR\x06source\x12@\n" +
	"\asandbox\x18\x02 \x01(\v2&.bento.reports.v1.NewSpaceAddedSandboxR\asandbox\"A\n" +
	"\x13NewSpaceAddedSource\x12\x16\n" +
	"\x06folder\x18\x01 \x01(\rR\x06folder\x12\x12\n" +
	"\x04link\x18\x02 \x01(\rR\x04link\"s\n" +
	"\x14NewSpaceAddedSandbox\x12\x12\n" +
	"\x04none\x18\x01 \x01(\rR\x04none\x12\x1f\n" +
	"\vmac_sandbox\x18\x02 \x01(\rR\n" +
	"macSandbox\x12\x16\n" +
	"\x06docker\x18\x03 \x01(\rR\x06docker\x12\x0e\n" +
	"\x02vm\x18\x04 \x01(\rR\x02vm\"\xa0\x01\n" +
	"\x11NewSpaceAddFailed\x12%\n" +
	"\x0efolder_missing\x18\x01 \x01(\rR\rfolderMissing\x12\x1a\n" +
	"\tis_a_file\x18\x02 \x01(\rR\aisAFile\x122\n" +
	"\x15sandbox_network_unset\x18\x03 \x01(\rR\x13sandboxNetworkUnset\x12\x14\n" +
	"\x05other\x18\x04 \x01(\rR\x05other\"\xfa\x01\n" +
	"\x1dNewSpaceCancelledWhileShowing\x12\x1d\n" +
	"\n" +
	"no_problem\x18\x01 \x01(\rR\tnoProblem\x12'\n" +
	"\x0faccount_problem\x18\x02 \x01(\rR\x0eaccountProblem\x12'\n" +
	"\x0fsandbox_problem\x18\x03 \x01(\rR\x0esandboxProblem\x12%\n" +
	"\x0efolder_problem\x18\x04 \x01(\rR\rfolderProblem\x12#\n" +
	"\rclone_problem\x18\x05 \x01(\rR\fcloneProblem\x12\x1c\n" +
	"\tuntouched\x18\x06 \x01(\rR\tuntouched\"^\n" +
	"\rNewSpaceClone\x12\x0e\n" +
	"\x02ok\x18\x01 \x01(\rR\x02ok\x12=\n" +
	"\x06failed\x18\x02 \x01(\v2%.bento.reports.v1.NewSpaceCloneFailedR\x06failed\"\xed\x01\n" +
	"\x13NewSpaceCloneFailed\x12$\n" +
	"\x0ehost_not_found\x18\x01 \x01(\rR\fhostNotFound\x120\n" +
	"\x14repository_not_found\x18\x02 \x01(\rR\x12repositoryNotFound\x12&\n" +
	"\x0fsign_in_refused\x18\x03 \x01(\rR\rsignInRefused\x12\x1b\n" +
	"\tdisk_full\x18\x04 \x01(\rR\bdiskFull\x12#\n" +
	"\rfolder_exists\x18\x05 \x01(\rR\ffolderExists\x12\x14\n" +
	"\x05other\x18\x06 \x01(\rR\x05other\"\xc2\x02\n" +
	"\vSpacesUsage\x12@\n" +
	"\n" +
	"git_remote\x18\x01 \x01(\v2!.bento.reports.v1.SpacesGitRemoteR\tgitRemote\x12\x1a\n" +
	"\bselected\x18\x02 \x01(\rR\bselected\x12\x18\n" +
	"\arenamed\x18\x03 \x01(\rR\arenamed\x12\x16\n" +
	"\x06closed\x18\x04 \x01(\rR\x06closed\x12'\n" +
	"\x0fsettings_opened\x18\x05 \x01(\rR\x0esettingsOpened\x122\n" +
	"\x15settings_file_changed\x18\x06 \x01(\rR\x13settingsFileChanged\x12F\n" +
	"\frows_dragged\x18\a \x01(\v2#.bento.reports.v1.SpacesRowsDraggedR\vrowsDragged\"E\n" +
	"\x11SpacesRowsDragged\x12\x14\n" +
	"\x05space\x18\x01 \x01(\rR\x05space\x12\x1a\n" +
	"\bworktree\x18\x02 \x01(\rR\bworktree\"F\n" +
	"\x0fSpacesGitRemote\x12\x1d\n" +
	"\n" +
	"add_failed\x18\x01 \x01(\rR\taddFailed\x12\x14\n" +
	"\x05added\x18\x02 \x01(\rR\x05added\"\x9b\a\n" +
	"\vAgentsUsage\x129\n" +
	"\astarted\x18\x01 \x01(\v2\x1f.bento.reports.v1.AgentsStartedR\astarted\x12F\n" +
	"\fstart_failed\x18\x02 \x01(\v2#.bento.reports.v1.AgentsStartFailedR\vstartFailed\x129\n" +
	"\arestart\x18\x03 \x01(\v2\x1f.bento.reports.v1.AgentsRestartR\arestart\x12D\n" +
	"\fput_to_sleep\x18\x04 \x01(\v2\".bento.reports.v1.AgentsPutToSleepR\n" +
	"putToSleep\x12\x17\n" +
	"\awoke_up\x18\x05 \x01(\rR\x06wokeUp\x12\x16\n" +
	"\x06closed\x18\x06 \x01(\rR\x06closed\x12 \n" +
	"\vinterrupted\x18\a \x01(\rR\vinterrupted\x12\x18\n" +
	"\arenamed\x18\b \x01(\rR\arenamed\x12\x1f\n" +
	"\vinfo_opened\x18\t \x01(\rR\n" +
	"infoOpened\x12!\n" +
	"\fprompts_sent\x18\n" +
	" \x01(\rR\vpromptsSent\x12-\n" +
	"\x13next_that_needs_you\x18\v \x01(\rR\x10nextThatNeedsYou\x12%\n" +
	"\x0eturns_finished\x18\f \x01(\rR\rturnsFinished\x12!\n" +
	"\fnotified_you\x18\r \x01(\rR\vnotifiedYou\x12\x14\n" +
	"\x05ready\x18\x0e \x01(\rR\x05ready\x12\x16\n" +
	"\x06silent\x18\x0f \x01(\rR\x06silent\x12.\n" +
	"\x13exited_before_ready\x18\x10 \x01(\rR\x11exitedBeforeReady\x12@\n" +
	"\n" +
	"start_asks\x18\x11 \x01(\v2!.bento.reports.v1.AgentsStartAsksR\tstartAsks\x12I\n" +
	"\rrestart_cause\x18\x12 \x01(\v2$.bento.reports.v1.AgentsRestartCauseR\frestartCause\x12F\n" +
	"\frestart_from\x18\x13 \x01(\v2#.bento.reports.v1.AgentsRestartFromR\vrestartFrom\x12+\n" +
	"\x11turns_interrupted\x18\x14 \x01(\rR\x10turnsInterrupted\"\xf7\x01\n" +
	"\rAgentsStarted\x12:\n" +
	"\x05agent\x18\x01 \x01(\v2$.bento.reports.v1.AgentsStartedAgentR\x05agent\x12@\n" +
	"\asandbox\x18\x02 \x01(\v2&.bento.reports.v1.AgentsStartedSandboxR\asandbox\x122\n" +
	"\x15on_remote_environment\x18\x03 \x01(\rR\x13onRemoteEnvironment\x124\n" +
	"\x03how\x18\x04 \x01(\v2\".bento.reports.v1.AgentsStartedHowR\x03how\"s\n" +
	"\x10AgentsStartedHow\x12)\n" +
	"\x10new_conversation\x18\x01 \x01(\rR\x0fnewConversation\x12\x18\n" +
	"\aresumed\x18\x02 \x01(\rR\aresumed\x12\x1a\n" +
	"\battached\x18\x03 \x01(\rR\battached\"\x81\x01\n" +
	"\x0fAgentsStartAsks\x12\x1f\n" +
	"\vmcp_servers\x18\x01 \x01(\rR\n" +
	"mcpServers\x12!\n" +
	"\ftrust_folder\x18\x02 \x01(\rR\vtrustFolder\x12*\n" +
	"\x11claude_md_imports\x18\x03 \x01(\rR\x0fclaudeMdImports\"\xa4\x01\n" +
	"\x12AgentsRestartCause\x12\x14\n" +
	"\x05asked\x18\x01 \x01(\rR\x05asked\x12!\n" +
	"\fafter_answer\x18\x02 \x01(\rR\vafterAnswer\x12#\n" +
	"\rafter_setting\x18\x03 \x01(\rR\fafterSetting\x120\n" +
	"\x14after_account_change\x18\x04 \x01(\rR\x12afterAccountChange\"\x95\x01\n" +
	"\x11AgentsRestartFrom\x12\x14\n" +
	"\x05ended\x18\x01 \x01(\rR\x05ended\x12\x1d\n" +
	"\n" +
	"agent_menu\x18\x02 \x01(\rR\tagentMenu\x12!\n" +
	"\fafter_change\x18\x03 \x01(\rR\vafterChange\x12\x12\n" +
	"\x04tool\x18\x04 \x01(\rR\x04tool\x12\x14\n" +
	"\x05other\x18\x05 \x01(\rR\x05other\"\x88\x01\n" +
	"\x12AgentsStartedAgent\x12\x1f\n" +
	"\vclaude_code\x18\x01 \x01(\rR\n" +
	"claudeCode\x12\x14\n" +
	"\x05codex\x18\x02 \x01(\rR\x05codex\x12\x1f\n" +
	"\vother_agent\x18\x03 \x01(\rR\n" +
	"otherAgent\x12\x1a\n" +
	"\bopencode\x18\x04 \x01(\rR\bopencode\"s\n" +
	"\x14AgentsStartedSandbox\x12\x12\n" +
	"\x04none\x18\x01 \x01(\rR\x04none\x12\x1f\n" +
	"\vmac_sandbox\x18\x02 \x01(\rR\n" +
	"macSandbox\x12\x16\n" +
	"\x06docker\x18\x03 \x01(\rR\x06docker\x12\x0e\n" +
	"\x02vm\x18\x04 \x01(\rR\x02vm\"\x9b\x02\n" +
	"\x11AgentsStartFailed\x12#\n" +
	"\rnot_installed\x18\x01 \x01(\rR\fnotInstalled\x12$\n" +
	"\x0enot_in_sandbox\x18\x02 \x01(\rR\fnotInSandbox\x12/\n" +
	"\x14account_cant_be_used\x18\x03 \x01(\rR\x11accountCantBeUsed\x12.\n" +
	"\x13sandbox_didnt_start\x18\x04 \x01(\rR\x11sandboxDidntStart\x12\x14\n" +
	"\x05other\x18\x05 \x01(\rR\x05other\x12D\n" +
	"\x1eremote_environment_unreachable\x18\x06 \x01(\rR\x1cremoteEnvironmentUnreachable\"7\n" +
	"\rAgentsRestart\x12\x0e\n" +
	"\x02ok\x18\x01 \x01(\rR\x02ok\x12\x16\n" +
	"\x06failed\x18\x02 \x01(\rR\x06failed\"d\n" +
	"\x10AgentsPutToSleep\x12\x14\n" +
	"\x05asked\x18\x01 \x01(\rR\x05asked\x12\x12\n" +
	"\x04idle\x18\x02 \x01(\rR\x04idle\x12&\n" +
	"\x0fshort_of_memory\x18\x03 \x01(\rR\rshortOfMemory\"\x9c\x03\n" +
	"\x0eSandboxesUsage\x12I\n" +
	"\fstart_failed\x18\x01 \x01(\v2&.bento.reports.v1.SandboxesStartFailedR\vstartFailed\x12<\n" +
	"\astarted\x18\x02 \x01(\v2\".bento.reports.v1.SandboxesStartedR\astarted\x12<\n" +
	"\ablocked\x18\x03 \x01(\v2\".bento.reports.v1.SandboxesBlockedR\ablocked\x12=\n" +
	"\x1bcontainer_engine_app_opened\x18\x04 \x01(\rR\x18containerEngineAppOpened\x12L\n" +
	"\rstart_stopped\x18\x05 \x01(\v2'.bento.reports.v1.SandboxesStartStoppedR\fstartStopped\x126\n" +
	"\x05tried\x18\x06 \x01(\v2 .bento.reports.v1.SandboxesTriedR\x05tried\"\xc0\x01\n" +
	"\x0eSandboxesTried\x128\n" +
	"\x05works\x18\x01 \x01(\v2\".bento.reports.v1.SandboxesTriedInR\x05works\x128\n" +
	"\x05waits\x18\x02 \x01(\v2\".bento.reports.v1.SandboxesTriedInR\x05waits\x12:\n" +
	"\x06failed\x18\x03 \x01(\v2\".bento.reports.v1.SandboxesTriedInR\x06failed\"[\n" +
	"\x10SandboxesTriedIn\x12\x1f\n" +
	"\vmac_sandbox\x18\x01 \x01(\rR\n" +
	"macSandbox\x12\x16\n" +
	"\x06docker\x18\x02 \x01(\rR\x06docker\x12\x0e\n" +
	"\x02vm\x18\x03 \x01(\rR\x02vm\"\xd5\x01\n" +
	"\x15SandboxesStartStopped\x12A\n" +
	"\aat_step\x18\x01 \x01(\v2(.bento.reports.v1.SandboxesStoppedAtStepR\x06atStep\x12=\n" +
	"\x05cause\x18\x02 \x01(\v2'.bento.reports.v1.SandboxesStoppedCauseR\x05cause\x12:\n" +
	"\x04then\x18\x03 \x01(\v2&.bento.reports.v1.SandboxesStoppedThenR\x04then\"\xf2\x02\n" +
	"\x16SandboxesStoppedAtStep\x12\x0e\n" +
	"\x02vm\x18\x01 \x01(\rR\x02vm\x12\x1a\n" +
	"\bworktree\x18\x02 \x01(\rR\bworktree\x12\x1c\n" +
	"\tapprovals\x18\x03 \x01(\rR\tapprovals\x12\x14\n" +
	"\x05image\x18\x04 \x01(\rR\x05image\x12\x1a\n" +
	"\bpackages\x18\x05 \x01(\rR\bpackages\x12\x14\n" +
	"\x05tools\x18\x06 \x01(\rR\x05tools\x12\x1a\n" +
	"\bservices\x18\a \x01(\rR\bservices\x12#\n" +
	"\ragent_program\x18\b \x01(\rR\fagentProgram\x12\x18\n" +
	"\avolumes\x18\t \x01(\rR\avolumes\x12\x1c\n" +
	"\tcontainer\x18\n" +
	" \x01(\rR\tcontainer\x12*\n" +
	"\x11mac_sandbox_rules\x18\v \x01(\rR\x0fmacSandboxRules\x12!\n" +
	"\fanother_step\x18\f \x01(\rR\vanotherStep\"\x97\x01\n" +
	"\x15SandboxesStoppedCause\x12#\n" +
	"\rspace_setting\x18\x01 \x01(\rR\fspaceSetting\x12\x19\n" +
	"\bthis_mac\x18\x02 \x01(\rR\athisMac\x12\x18\n" +
	"\anetwork\x18\x03 \x01(\rR\anetwork\x12$\n" +
	"\x0enot_told_apart\x18\x04 \x01(\rR\fnotToldApart\"\x89\x04\n" +
	"\x14SandboxesStoppedThen\x121\n" +
	"\x15fixed_from_its_screen\x18\x01 \x01(\rR\x12fixedFromItsScreen\x12\x1d\n" +
	"\n" +
	"fix_failed\x18\x02 \x01(\rR\tfixFailed\x12\x1d\n" +
	"\n" +
	"fix_undone\x18\x03 \x01(\rR\tfixUndone\x12\x1f\n" +
	"\vtried_again\x18\x04 \x01(\rR\n" +
	"triedAgain\x12'\n" +
	"\x0fsettings_opened\x18\x05 \x01(\rR\x0esettingsOpened\x12'\n" +
	"\x0fconcierge_asked\x18\x06 \x01(\rR\x0econciergeAsked\x126\n" +
	"\x17started_without_sandbox\x18\a \x01(\rR\x15startedWithoutSandbox\x126\n" +
	"\x17setting_fixed_elsewhere\x18\b \x01(\rR\x15settingFixedElsewhere\x12\x1d\n" +
	"\n" +
	"tab_closed\x18\t \x01(\rR\ttabClosed\x12C\n" +
	"\x1estarted_without_network_limits\x18\n" +
	" \x01(\rR\x1bstartedWithoutNetworkLimits\x129\n" +
	"\x19network_limits_turned_off\x18\v \x01(\rR\x16networkLimitsTurnedOff\"\x94\x05\n" +
	"\x14SandboxesStartFailed\x12,\n" +
	"\x12engine_not_running\x18\x01 \x01(\rR\x10engineNotRunning\x12$\n" +
	"\x0eengine_too_old\x18\x02 \x01(\rR\fengineTooOld\x12#\n" +
	"\rengine_denied\x18\x03 \x01(\rR\fengineDenied\x12.\n" +
	"\x13no_container_engine\x18\x04 \x01(\rR\x11noContainerEngine\x12,\n" +
	"\x12lima_not_installed\x18\x05 \x01(\rR\x10limaNotInstalled\x12 \n" +
	"\fvm_disk_full\x18\x06 \x01(\rR\n" +
	"vmDiskFull\x12=\n" +
	"\x1bclaude_code_version_unknown\x18\a \x01(\rR\x18claudeCodeVersionUnknown\x12*\n" +
	"\x11image_user_failed\x18\b \x01(\rR\x0fimageUserFailed\x126\n" +
	"\x17container_create_failed\x18\t \x01(\rR\x15containerCreateFailed\x12*\n" +
	"\x11bento_helper_died\x18\n" +
	" \x01(\rR\x0fbentoHelperDied\x12\x14\n" +
	"\x05other\x18\v \x01(\rR\x05other\x124\n" +
	"\x16network_filter_missing\x18\f \x01(\rR\x14networkFilterMissing\x122\n" +
	"\x15network_filter_silent\x18\r \x01(\rR\x13networkFilterSilent\x124\n" +
	"\x16network_limits_refused\x18\x0e \x01(\rR\x14networkLimitsRefused\"[\n" +
	"\x10SandboxesStarted\x12\x1f\n" +
	"\vmac_sandbox\x18\x01 \x01(\rR\n" +
	"macSandbox\x12\x16\n" +
	"\x06docker\x18\x02 \x01(\rR\x06docker\x12\x0e\n" +
	"\x02vm\x18\x03 \x01(\rR\x02vm\"l\n" +
	"\x10SandboxesBlocked\x12\x18\n" +
	"\aaddress\x18\x01 \x01(\rR\aaddress\x12\x18\n" +
	"\acommand\x18\x02 \x01(\rR\acommand\x12$\n" +
	"\x0ememory_ran_out\x18\x03 \x01(\rR\fmemoryRanOut\"\xb1\a\n" +
	"\x0eWorktreesUsage\x12L\n" +
	"\rcreate_failed\x18\x01 \x01(\v2'.bento.reports.v1.WorktreesCreateFailedR\fcreateFailed\x12M\n" +
	"\x0ework_from_link\x18\x02 \x01(\v2'.bento.reports.v1.WorktreesWorkFromLinkR\fworkFromLink\x12L\n" +
	"\rchanges_moved\x18\x03 \x01(\v2'.bento.reports.v1.WorktreesChangesMovedR\fchangesMoved\x12<\n" +
	"\aremoved\x18\x04 \x01(\v2\".bento.reports.v1.WorktreesRemovedR\aremoved\x12^\n" +
	"\x17update_from_main_failed\x18\x05 \x01(\v2'.bento.reports.v1.WorktreesUpdateFailedR\x14updateFromMainFailed\x12V\n" +
	"\x11main_fetch_failed\x18\x06 \x01(\v2*.bento.reports.v1.WorktreesMainFetchFailedR\x0fmainFetchFailed\x12F\n" +
	"\vbranch_pull\x18\a \x01(\v2%.bento.reports.v1.WorktreesBranchPullR\n" +
	"branchPull\x12E\n" +
	"\fcreated_from\x18\b \x01(\v2\".bento.reports.v1.WorktreesCreatedR\vcreatedFrom\x12V\n" +
	"\x11updated_from_main\x18\t \x01(\v2*.bento.reports.v1.WorktreesUpdatedFromMainR\x0fupdatedFromMain\x12/\n" +
	"\x14link_opened_in_bento\x18\n" +
	" \x01(\rR\x11linkOpenedInBento\x12?\n" +
	"\vrun_command\x18\v \x01(\v2\x1e.bento.reports.v1.WorktreesRunR\n" +
	"runCommand\x125\n" +
	"\x17new_worktree_sheet_left\x18\f \x01(\rR\x14newWorktreeSheetLeft\x12.\n" +
	"\x13base_fast_forwarded\x18\r \x01(\rR\x11baseFastForwarded\"\x92\x01\n" +
	"\x15WorktreesCreateFailed\x12#\n" +
	"\rbranch_exists\x18\x01 \x01(\rR\fbranchExists\x12!\n" +
	"\fbase_missing\x18\x02 \x01(\rR\vbaseMissing\x12\x1b\n" +
	"\tdisk_full\x18\x03 \x01(\rR\bdiskFull\x12\x14\n" +
	"\x05other\x18\x04 \x01(\rR\x05other\"I\n" +
	"\x15WorktreesWorkFromLink\x12\x18\n" +
	"\astarted\x18\x01 \x01(\rR\astarted\x12\x16\n" +
	"\x06failed\x18\x02 \x01(\rR\x06failed\"?\n" +
	"\x15WorktreesChangesMoved\x12\x0e\n" +
	"\x02ok\x18\x01 \x01(\rR\x02ok\x12\x16\n" +
	"\x06failed\x18\x02 \x01(\rR\x06failed\"g\n" +
	"\x10WorktreesRemoved\x12\x0e\n" +
	"\x02ok\x18\x01 \x01(\rR\x02ok\x12+\n" +
	"\x12set_to_when_merged\x18\x02 \x01(\rR\x0fsetToWhenMerged\x12\x16\n" +
	"\x06failed\x18\x03 \x01(\rR\x06failed\"\xa6\x01\n" +
	"\x15WorktreesUpdateFailed\x12\x1c\n" +
	"\tconflicts\x18\x01 \x01(\rR\tconflicts\x12(\n" +
	"\x10not_fast_forward\x18\x02 \x01(\rR\x0enotFastForward\x12/\n" +
	"\x13uncommitted_changes\x18\x03 \x01(\rR\x12uncommittedChanges\x12\x14\n" +
	"\x05other\x18\x04 \x01(\rR\x05other\"\x87\x01\n" +
	"\x18WorktreesMainFetchFailed\x12-\n" +
	"\x12origin_unreachable\x18\x01 \x01(\rR\x11originUnreachable\x12&\n" +
	"\x0fsign_in_refused\x18\x02 \x01(\rR\rsignInRefused\x12\x14\n" +
	"\x05other\x18\x03 \x01(\rR\x05other\"=\n" +
	"\x13WorktreesBranchPull\x12\x0e\n" +
	"\x02ok\x18\x01 \x01(\rR\x02ok\x12\x16\n" +
	"\x06failed\x18\x02 \x01(\rR\x06failed\"\x82\x01\n" +
	"\x10WorktreesCreated\x12,\n" +
	"\x12new_worktree_sheet\x18\x01 \x01(\rR\x10newWorktreeSheet\x12#\n" +
	"\rspaces_window\x18\x02 \x01(\rR\fspacesWindow\x12\x1b\n" +
	"\ttool_call\x18\x03 \x01(\rR\btoolCall\"\x95\x01\n" +
	"\x18WorktreesUpdatedFromMain\x12\x14\n" +
	"\x05merge\x18\x01 \x01(\rR\x05merge\x12\x16\n" +
	"\x06rebase\x18\x02 \x01(\rR\x06rebase\x12!\n" +
	"\ffast_forward\x18\x03 \x01(\rR\vfastForward\x12(\n" +
	"\x10merge_with_agent\x18\x04 \x01(\rR\x0emergeWithAgent\"B\n" +
	"\fWorktreesRun\x12\x18\n" +
	"\astarted\x18\x01 \x01(\rR\astarted\x12\x18\n" +
	"\astopped\x18\x02 \x01(\rR\astopped\"\xc3\x05\n" +
	"\rShippingUsage\x12J\n" +
	"\x0ecommitted_from\x18\x01 \x01(\v2#.bento.reports.v1.ShippingCommittedR\rcommittedFrom\x12K\n" +
	"\rcommit_failed\x18\x02 \x01(\v2&.bento.reports.v1.ShippingCommitFailedR\fcommitFailed\x12\x16\n" +
	"\x06pushed\x18\x03 \x01(\rR\x06pushed\x12E\n" +
	"\vpush_failed\x18\x04 \x01(\v2$.bento.reports.v1.ShippingPushFailedR\n" +
	"pushFailed\x12W\n" +
	"\x11commits_rewritten\x18\x05 \x01(\v2*.bento.reports.v1.ShippingCommitsRewrittenR\x10commitsRewritten\x12T\n" +
	"\x13changes_rolled_back\x18\x06 \x01(\v2$.bento.reports.v1.ShippingRolledBackR\x11changesRolledBack\x12O\n" +
	"\x13commit_window_files\x18\a \x01(\v2\x1f.bento.reports.v1.ShippingFilesR\x11commitWindowFiles\x122\n" +
	"\x04ship\x18\b \x01(\v2\x1e.bento.reports.v1.ShippingShipR\x04ship\x12H\n" +
	"\fstep_refused\x18\t \x01(\v2%.bento.reports.v1.ShippingStepRefusedR\vstepRefused\x12<\n" +
	"\bturn_bar\x18\n" +
	" \x01(\v2!.bento.reports.v1.ShippingTurnBarR\aturnBar\"\xb5\x01\n" +
	"\x0fShippingTurnBar\x12\x14\n" +
	"\x05shown\x18\x01 \x01(\rR\x05shown\x12!\n" +
	"\fshow_changes\x18\x02 \x01(\rR\vshowChanges\x12\x12\n" +
	"\x04ship\x18\x03 \x01(\rR\x04ship\x12\x1b\n" +
	"\task_agent\x18\x04 \x01(\rR\baskAgent\x12\x16\n" +
	"\x06closed\x18\x05 \x01(\rR\x06closed\x12 \n" +
	"\fhow_it_works\x18\x06 \x01(\rR\n" +
	"howItWorks\"\xf1\x01\n" +
	"\x13ShippingStepRefused\x12\x1b\n" +
	"\tno_remote\x18\x01 \x01(\rR\bnoRemote\x12%\n" +
	"\x0eunknown_remote\x18\x02 \x01(\rR\runknownRemote\x12&\n" +
	"\x0fusers_ship_open\x18\x03 \x01(\rR\rusersShipOpen\x123\n" +
	"\x16other_agents_card_open\x18\x04 \x01(\rR\x13otherAgentsCardOpen\x129\n" +
	"\x19card_holds_other_worktree\x18\x05 \x01(\rR\x16cardHoldsOtherWorktree\"z\n" +
	"\x11ShippingCommitted\x12#\n" +
	"\rcommit_window\x18\x01 \x01(\rR\fcommitWindow\x12\x1b\n" +
	"\tship_card\x18\x02 \x01(\rR\bshipCard\x12#\n" +
	"\rapproval_card\x18\x03 \x01(\rR\fapprovalCard\"\xc5\x01\n" +
	"\x14ShippingCommitFailed\x12\x1d\n" +
	"\n" +
	"no_message\x18\x01 \x01(\rR\tnoMessage\x12.\n" +
	"\x13files_changed_since\x18\x02 \x01(\rR\x11filesChangedSince\x12!\n" +
	"\fhook_refused\x18\x03 \x01(\rR\vhookRefused\x12%\n" +
	"\x0esigning_failed\x18\x04 \x01(\rR\rsigningFailed\x12\x14\n" +
	"\x05other\x18\x05 \x01(\rR\x05other\"\xd2\x02\n" +
	"\x12ShippingPushFailed\x123\n" +
	"\x16branch_moved_on_origin\x18\x01 \x01(\rR\x13branchMovedOnOrigin\x12\x1f\n" +
	"\vlease_stale\x18\x02 \x01(\rR\n" +
	"leaseStale\x12)\n" +
	"\x10protected_branch\x18\x03 \x01(\rR\x0fprotectedBranch\x12!\n" +
	"\fsecret_found\x18\x04 \x01(\rR\vsecretFound\x121\n" +
	"\x15pre_push_hook_refused\x18\x05 \x01(\rR\x12prePushHookRefused\x12&\n" +
	"\x0fsign_in_refused\x18\x06 \x01(\rR\rsignInRefused\x12'\n" +
	"\x0falready_pushing\x18\a \x01(\rR\x0ealreadyPushing\x12\x14\n" +
	"\x05other\x18\b \x01(\rR\x05other\"B\n" +
	"\x18ShippingCommitsRewritten\x12\x0e\n" +
	"\x02ok\x18\x01 \x01(\rR\x02ok\x12\x16\n" +
	"\x06failed\x18\x02 \x01(\rR\x06failed\"<\n" +
	"\x12ShippingRolledBack\x12\x0e\n" +
	"\x02ok\x18\x01 \x01(\rR\x02ok\x12\x16\n" +
	"\x06failed\x18\x02 \x01(\rR\x06failed\"\x87\x01\n" +
	"\rShippingFiles\x12 \n" +
	"\fadded_to_git\x18\x01 \x01(\rR\n" +
	"addedToGit\x12\x18\n" +
	"\aignored\x18\x02 \x01(\rR\aignored\x12 \n" +
	"\fkept_on_disk\x18\x03 \x01(\rR\n" +
	"keptOnDisk\x12\x18\n" +
	"\adeleted\x18\x04 \x01(\rR\adeleted\"\xc4\x01\n" +
	"\fShippingShip\x12\x16\n" +
	"\x06opened\x18\x01 \x01(\rR\x06opened\x12\x1f\n" +
	"\vagent_asked\x18\x02 \x01(\rR\n" +
	"agentAsked\x12-\n" +
	"\x13notes_sent_to_agent\x18\x03 \x01(\rR\x10notesSentToAgent\x12'\n" +
	"\x0fcommit_reworded\x18\x04 \x01(\rR\x0ecommitReworded\x12#\n" +
	"\rcommit_undone\x18\x05 \x01(\rR\fcommitUndone\"\xe6\x02\n" +
	"\x0eApprovalsUsage\x12H\n" +
	"\vpermissions\x18\x01 \x01(\v2&.bento.reports.v1.ApprovalsPermissionsR\vpermissions\x126\n" +
	"\x05cards\x18\x02 \x01(\v2 .bento.reports.v1.ApprovalsCardsR\x05cards\x12Q\n" +
	"\x12card_rows_proposed\x18\x03 \x01(\v2#.bento.reports.v1.ApprovalsProposedR\x10cardRowsProposed\x12M\n" +
	"\x0fagent_requested\x18\x04 \x01(\v2$.bento.reports.v1.ApprovalsRequestedR\x0eagentRequested\x120\n" +
	"\x14review_rules_changed\x18\x05 \x01(\rR\x12reviewRulesChanged\"\xc4\x01\n" +
	"\x14ApprovalsPermissions\x12G\n" +
	"\aallowed\x18\x01 \x01(\v2-.bento.reports.v1.ApprovalsPermissionsAllowedR\aallowed\x12D\n" +
	"\x06denied\x18\x02 \x01(\v2,.bento.reports.v1.ApprovalsPermissionsDeniedR\x06denied\x12\x1d\n" +
	"\n" +
	"taken_back\x18\x03 \x01(\rR\ttakenBack\"\xcb\x01\n" +
	"\x1bApprovalsPermissionsAllowed\x12\x1d\n" +
	"\n" +
	"bento_tool\x18\x01 \x01(\rR\tbentoTool\x12$\n" +
	"\x0eother_mcp_tool\x18\x02 \x01(\rR\fotherMcpTool\x12\x16\n" +
	"\x06folder\x18\x03 \x01(\rR\x06folder\x12\x16\n" +
	"\x06script\x18\x04 \x01(\rR\x06script\x12$\n" +
	"\x0enew_mcp_server\x18\x05 \x01(\rR\fnewMcpServerJ\x04\b\x06\x10\aR\vgit_command\"\xeb\x01\n" +
	"\x1aApprovalsPermissionsDenied\x12\x1d\n" +
	"\n" +
	"bento_tool\x18\x01 \x01(\rR\tbentoTool\x12$\n" +
	"\x0eother_mcp_tool\x18\x02 \x01(\rR\fotherMcpTool\x12\x16\n" +
	"\x06folder\x18\x03 \x01(\rR\x06folder\x12\x16\n" +
	"\x06script\x18\x04 \x01(\rR\x06script\x12$\n" +
	"\x0enew_mcp_server\x18\x05 \x01(\rR\fnewMcpServer\x12\x1f\n" +
	"\vnever_again\x18\a \x01(\rR\n" +
	"neverAgainJ\x04\b\x06\x10\aR\vgit_command\"\xb4\x01\n" +
	"\x0eApprovalsCards\x12\x1a\n" +
	"\bproposed\x18\x01 \x01(\rR\bproposed\x12\x1a\n" +
	"\bapproved\x18\x02 \x01(\rR\bapproved\x12\x1a\n" +
	"\bdeclined\x18\x03 \x01(\rR\bdeclined\x12\x1c\n" +
	"\twithdrawn\x18\x04 \x01(\rR\twithdrawn\x120\n" +
	"\x14reviewed_in_settings\x18\x05 \x01(\rR\x12reviewedInSettings\"\x8a\x01\n" +
	"\x11ApprovalsProposed\x12'\n" +
	"\x0fpermission_rule\x18\x01 \x01(\rR\x0epermissionRule\x12#\n" +
	"\rsandbox_tools\x18\x02 \x01(\rR\fsandboxTools\x12'\n" +
	"\x0fsettings_change\x18\x03 \x01(\rR\x0esettingsChange\"T\n" +
	"\x12ApprovalsRequested\x12\x1d\n" +
	"\n" +
	"mcp_server\x18\x01 \x01(\rR\tmcpServer\x12\x1f\n" +
	"\vfolder_read\x18\x02 \x01(\rR\n" +
	"folderRead\"\x9f\x02\n" +
	"\x0eConciergeUsage\x12B\n" +
	"\vopened_from\x18\x01 \x01(\v2!.bento.reports.v1.ConciergeOpenedR\n" +
	"openedFrom\x12#\n" +
	"\rmessages_sent\x18\x02 \x01(\rR\fmessagesSent\x12O\n" +
	"\x0emessages_typed\x18\x03 \x01(\v2(.bento.reports.v1.ConciergeMessagesTypedR\rmessagesTyped\x12S\n" +
	"\x10folder_read_from\x18\x04 \x01(\v2).bento.reports.v1.ConciergeFolderReadFromR\x0efolderReadFrom\"a\n" +
	"\x17ConciergeFolderReadFrom\x12\x18\n" +
	"\aguessed\x18\x01 \x01(\rR\aguessed\x12\x14\n" +
	"\x05typed\x18\x02 \x01(\rR\x05typed\x12\x16\n" +
	"\x06chosen\x18\x03 \x01(\rR\x06chosen\"\xe0\x01\n" +
	"\x16ConciergeMessagesTyped\x12\x15\n" +
	"\x06set_up\x18\x01 \x01(\rR\x05setUp\x12 \n" +
	"\fspace_set_up\x18\x02 \x01(\rR\n" +
	"spaceSetUp\x12\x1d\n" +
	"\n" +
	"start_work\x18\x03 \x01(\rR\tstartWork\x12\x1f\n" +
	"\vcard_answer\x18\x04 \x01(\rR\n" +
	"cardAnswer\x12'\n" +
	"\x10new_space_set_up\x18\x05 \x01(\rR\rnewSpaceSetUp\x12$\n" +
	"\x0esandbox_set_up\x18\x06 \x01(\rR\fsandboxSetUp\"\xad\x01\n" +
	"\x0fConciergeOpened\x12\x1f\n" +
	"\vtool_window\x18\x01 \x01(\rR\n" +
	"toolWindow\x12#\n" +
	"\rask_concierge\x18\x02 \x01(\rR\faskConcierge\x121\n" +
	"\x15set_up_with_concierge\x18\x03 \x01(\rR\x12setUpWithConcierge\x12!\n" +
	"\fstart_screen\x18\x04 \x01(\rR\vstartScreen\"\xbe\x02\n" +
	"\rCodeHostUsage\x12K\n" +
	"\rpull_requests\x18\x01 \x01(\v2&.bento.reports.v1.CodeHostPullRequestsR\fpullRequests\x12,\n" +
	"\x02ci\x18\x02 \x01(\v2\x1c.bento.reports.v1.CodeHostCiR\x02ci\x128\n" +
	"\x06issues\x18\x03 \x01(\v2 .bento.reports.v1.CodeHostIssuesR\x06issues\x12>\n" +
	"\bcomments\x18\x04 \x01(\v2\".bento.reports.v1.CodeHostCommentsR\bcomments\x128\n" +
	"\x06errors\x18\x05 \x01(\v2 .bento.reports.v1.CodeHostErrorsR\x06errors\"\x9a\x06\n" +
	"\x14CodeHostPullRequests\x12G\n" +
	"\acreated\x18\x01 \x01(\v2-.bento.reports.v1.CodeHostPullRequestsCreatedR\acreated\x12D\n" +
	"\x06merged\x18\x02 \x01(\v2,.bento.reports.v1.CodeHostPullRequestsMergedR\x06merged\x12D\n" +
	"\x06closed\x18\x03 \x01(\v2,.bento.reports.v1.CodeHostPullRequestsClosedR\x06closed\x12J\n" +
	"\breopened\x18\x04 \x01(\v2..bento.reports.v1.CodeHostPullRequestsReopenedR\breopened\x12D\n" +
	"\x06edited\x18\x05 \x01(\v2,.bento.reports.v1.CodeHostPullRequestsEditedR\x06edited\x12T\n" +
	"\fmarked_ready\x18\x06 \x01(\v21.bento.reports.v1.CodeHostPullRequestsMarkedReadyR\vmarkedReady\x12d\n" +
	"\x12converted_to_draft\x18\a \x01(\v26.bento.reports.v1.CodeHostPullRequestsConvertedToDraftR\x10convertedToDraft\x12f\n" +
	"\x12review_rerequested\x18\b \x01(\v27.bento.reports.v1.CodeHostPullRequestsReviewRerequestedR\x11reviewRerequested\x12\"\n" +
	"\rsent_to_agent\x18\t \x01(\rR\vsentToAgent\x12/\n" +
	"\x13conversation_opened\x18\n" +
	" \x01(\rR\x12conversationOpened\x12\"\n" +
	"\ropened_on_web\x18\v \x01(\rR\vopenedOnWeb\"E\n" +
	"\x1bCodeHostPullRequestsCreated\x12\x0e\n" +
	"\x02ok\x18\x01 \x01(\rR\x02ok\x12\x16\n" +
	"\x06failed\x18\x02 \x01(\rR\x06failed\"D\n" +
	"\x1aCodeHostPullRequestsMerged\x12\x0e\n" +
	"\x02ok\x18\x01 \x01(\rR\x02ok\x12\x16\n" +
	"\x06failed\x18\x02 \x01(\rR\x06failed\"D\n" +
	"\x1aCodeHostPullRequestsClosed\x12\x0e\n" +
	"\x02ok\x18\x01 \x01(\rR\x02ok\x12\x16\n" +
	"\x06failed\x18\x02 \x01(\rR\x06failed\"F\n" +
	"\x1cCodeHostPullRequestsReopened\x12\x0e\n" +
	"\x02ok\x18\x01 \x01(\rR\x02ok\x12\x16\n" +
	"\x06failed\x18\x02 \x01(\rR\x06failed\"D\n" +
	"\x1aCodeHostPullRequestsEdited\x12\x0e\n" +
	"\x02ok\x18\x01 \x01(\rR\x02ok\x12\x16\n" +
	"\x06failed\x18\x02 \x01(\rR\x06failed\"I\n" +
	"\x1fCodeHostPullRequestsMarkedReady\x12\x0e\n" +
	"\x02ok\x18\x01 \x01(\rR\x02ok\x12\x16\n" +
	"\x06failed\x18\x02 \x01(\rR\x06failed\"N\n" +
	"$CodeHostPullRequestsConvertedToDraft\x12\x0e\n" +
	"\x02ok\x18\x01 \x01(\rR\x02ok\x12\x16\n" +
	"\x06failed\x18\x02 \x01(\rR\x06failed\"O\n" +
	"%CodeHostPullRequestsReviewRerequested\x12\x0e\n" +
	"\x02ok\x18\x01 \x01(\rR\x02ok\x12\x16\n" +
	"\x06failed\x18\x02 \x01(\rR\x06failed\"\xb1\x01\n" +
	"\n" +
	"CodeHostCi\x12W\n" +
	"\x11failed_jobs_rerun\x18\x01 \x01(\v2+.bento.reports.v1.CodeHostCiFailedJobsRerunR\x0ffailedJobsRerun\x12J\n" +
	"\fworkflow_run\x18\x02 \x01(\v2'.bento.reports.v1.CodeHostCiWorkflowRunR\vworkflowRun\"C\n" +
	"\x19CodeHostCiFailedJobsRerun\x12\x0e\n" +
	"\x02ok\x18\x01 \x01(\rR\x02ok\x12\x16\n" +
	"\x06failed\x18\x02 \x01(\rR\x06failed\"?\n" +
	"\x15CodeHostCiWorkflowRun\x12\x0e\n" +
	"\x02ok\x18\x01 \x01(\rR\x02ok\x12\x16\n" +
	"\x06failed\x18\x02 \x01(\rR\x06failed\"\x99\x02\n" +
	"\x0eCodeHostIssues\x12A\n" +
	"\acreated\x18\x01 \x01(\v2'.bento.reports.v1.CodeHostIssuesCreatedR\acreated\x12>\n" +
	"\x06closed\x18\x02 \x01(\v2&.bento.reports.v1.CodeHostIssuesClosedR\x06closed\x12D\n" +
	"\breopened\x18\x03 \x01(\v2(.bento.reports.v1.CodeHostIssuesReopenedR\breopened\x12>\n" +
	"\x06edited\x18\x04 \x01(\v2&.bento.reports.v1.CodeHostIssuesEditedR\x06edited\"?\n" +
	"\x15CodeHostIssuesCreated\x12\x0e\n" +
	"\x02ok\x18\x01 \x01(\rR\x02ok\x12\x16\n" +
	"\x06failed\x18\x02 \x01(\rR\x06failed\">\n" +
	"\x14CodeHostIssuesClosed\x12\x0e\n" +
	"\x02ok\x18\x01 \x01(\rR\x02ok\x12\x16\n" +
	"\x06failed\x18\x02 \x01(\rR\x06failed\"@\n" +
	"\x16CodeHostIssuesReopened\x12\x0e\n" +
	"\x02ok\x18\x01 \x01(\rR\x02ok\x12\x16\n" +
	"\x06failed\x18\x02 \x01(\rR\x06failed\">\n" +
	"\x14CodeHostIssuesEdited\x12\x0e\n" +
	"\x02ok\x18\x01 \x01(\rR\x02ok\x12\x16\n" +
	"\x06failed\x18\x02 \x01(\rR\x06failed\"Q\n" +
	"\x10CodeHostComments\x12%\n" +
	"\x0ecomments_added\x18\x01 \x01(\rR\rcommentsAdded\x12\x16\n" +
	"\x06failed\x18\x02 \x01(\rR\x06failed\"\x8a\x03\n" +
	"\x0eCodeHostErrors\x12+\n" +
	"\x12signed_out_of_host\x18\x01 \x01(\rR\x0fsignedOutOfHost\x12%\n" +
	"\x0etoken_rejected\x18\x02 \x01(\rR\rtokenRejected\x12\x1f\n" +
	"\vsso_blocked\x18\x03 \x01(\rR\n" +
	"ssoBlocked\x12\x1f\n" +
	"\vnot_allowed\x18\x04 \x01(\rR\n" +
	"notAllowed\x12/\n" +
	"\x14not_found_or_deleted\x18\x05 \x01(\rR\x11notFoundOrDeleted\x12&\n" +
	"\x0fchanged_on_host\x18\x06 \x01(\rR\rchangedOnHost\x12!\n" +
	"\frate_limited\x18\a \x01(\rR\vrateLimited\x12\x14\n" +
	"\x05other\x18\t \x01(\rR\x05other\x12*\n" +
	"\x11host_didnt_answer\x18\n" +
	" \x01(\rR\x0fhostDidntAnswerJ\x04\b\b\x10\tR\x1eremote_environment_unreachable\"\xa5\x01\n" +
	"\vReviewUsage\x120\n" +
	"\x14file_marked_reviewed\x18\x01 \x01(\rR\x12fileMarkedReviewed\x12,\n" +
	"\x12comment_batch_sent\x18\x02 \x01(\rR\x10commentBatchSent\x126\n" +
	"\x17comment_batch_discarded\x18\x03 \x01(\rR\x15commentBatchDiscarded\"\x9a\x01\n" +
	"\rOverviewUsage\x12\x16\n" +
	"\x06opened\x18\x01 \x01(\rR\x06opened\x12\x1f\n" +
	"\vcard_opened\x18\x02 \x01(\rR\n" +
	"cardOpened\x12(\n" +
	"\x10card_marked_done\x18\x03 \x01(\rR\x0ecardMarkedDone\x12&\n" +
	"\x0fcard_tab_opened\x18\x04 \x01(\rR\rcardTabOpened\"\xe9\x01\n" +
	"\x0fNavigationUsage\x12+\n" +
	"\x11search_everywhere\x18\x01 \x01(\rR\x10searchEverywhere\x12\x1f\n" +
	"\vrecent_tabs\x18\x02 \x01(\rR\n" +
	"recentTabs\x12\x17\n" +
	"\acpu_use\x18\x03 \x01(\rR\x06cpuUse\x12%\n" +
	"\x0esandboxes_page\x18\x04 \x01(\rR\rsandboxesPage\x12\x1b\n" +
	"\tusage_tab\x18\x05 \x01(\rR\busageTab\x12+\n" +
	"\x11notification_list\x18\x06 \x01(\rR\x10notificationList\"\xf1\x02\n" +
	"\tTabsUsage\x124\n" +
	"\x06opened\x18\x01 \x01(\v2\x1c.bento.reports.v1.TabsOpenedR\x06opened\x12\x16\n" +
	"\x06closed\x18\x02 \x01(\rR\x06closed\x12\x1a\n" +
	"\breopened\x18\x03 \x01(\rR\breopened\x12.\n" +
	"\x13undone_from_balloon\x18\x04 \x01(\rR\x11undoneFromBalloon\x12\x1d\n" +
	"\n" +
	"pane_split\x18\x05 \x01(\rR\tpaneSplit\x12Q\n" +
	"\x11tool_window_shown\x18\x06 \x01(\v2%.bento.reports.v1.TabsToolWindowShownR\x0ftoolWindowShown\x12X\n" +
	"\x14tool_window_moved_to\x18\a \x01(\v2'.bento.reports.v1.TabsToolWindowMovedToR\x11toolWindowMovedTo\"\xd7\x01\n" +
	"\x15TabsToolWindowMovedTo\x12\x19\n" +
	"\bleft_top\x18\x01 \x01(\rR\aleftTop\x12\x1f\n" +
	"\vleft_bottom\x18\x02 \x01(\rR\n" +
	"leftBottom\x12\x1b\n" +
	"\tright_top\x18\x03 \x01(\rR\brightTop\x12!\n" +
	"\fright_bottom\x18\x04 \x01(\rR\vrightBottom\x12\x1f\n" +
	"\vbottom_left\x18\x05 \x01(\rR\n" +
	"bottomLeft\x12!\n" +
	"\fbottom_right\x18\x06 \x01(\rR\vbottomRight\"\x8d\x01\n" +
	"\n" +
	"TabsOpened\x12\x14\n" +
	"\x05shell\x18\x01 \x01(\rR\x05shell\x12\x16\n" +
	"\x06editor\x18\x02 \x01(\rR\x06editor\x12!\n" +
	"\fpull_request\x18\x03 \x01(\rR\vpullRequest\x12\x14\n" +
	"\x05issue\x18\x04 \x01(\rR\x05issue\x12\x18\n" +
	"\asandbox\x18\x05 \x01(\rR\asandbox\"\xbc\x02\n" +
	"\x13TabsToolWindowShown\x12\x16\n" +
	"\x06agents\x18\x01 \x01(\rR\x06agents\x12\x16\n" +
	"\x06commit\x18\x02 \x01(\rR\x06commit\x12\x18\n" +
	"\acompose\x18\x03 \x01(\rR\acompose\x12\x1c\n" +
	"\tconcierge\x18\x04 \x01(\rR\tconcierge\x12\x1a\n" +
	"\bworktree\x18\x05 \x01(\rR\bworktree\x12#\n" +
	"\rpull_requests\x18\x06 \x01(\rR\fpullRequests\x12\x16\n" +
	"\x06spaces\x18\a \x01(\rR\x06spaces\x12\x1a\n" +
	"\bterminal\x18\b \x01(\rR\bterminal\x12'\n" +
	"\x0fterminal_window\x18\t \x01(\rR\x0eterminalWindow\x12\x1f\n" +
	"\vfind_window\x18\n" +
	" \x01(\rR\n" +
	"findWindow\"r\n" +
	"\n" +
	"DiffsUsage\x12\x16\n" +
	"\x06opened\x18\x01 \x01(\rR\x06opened\x12)\n" +
	"\x10commits_compared\x18\x02 \x01(\rR\x0fcommitsCompared\x12!\n" +
	"\fagent_beside\x18\x04 \x01(\rR\vagentBeside\"\xe0\x04\n" +
	"\vEditorUsage\x12L\n" +
	"\x10file_opened_from\x18\x01 \x01(\v2\".bento.reports.v1.EditorFileOpenedR\x0efileOpenedFrom\x120\n" +
	"\x14scratch_file_created\x18\x02 \x01(\rR\x12scratchFileCreated\x12$\n" +
	"\x0ewent_to_symbol\x18\x04 \x01(\rR\fwentToSymbol\x12.\n" +
	"\x13went_to_declaration\x18\x05 \x01(\rR\x11wentToDeclaration\x124\n" +
	"\x16went_to_implementation\x18\x06 \x01(\rR\x14wentToImplementation\x12!\n" +
	"\fusages_found\x18\a \x01(\rR\vusagesFound\x12\x1f\n" +
	"\vblame_shown\x18\b \x01(\rR\n" +
	"blameShown\x124\n" +
	"\x16markdown_view_switched\x18\n" +
	" \x01(\rR\x14markdownViewSwitched\x12/\n" +
	"\x14file_created_in_tree\x18\v \x01(\rR\x11fileCreatedInTree\x12F\n" +
	"\ffiles_edited\x18\f \x01(\v2#.bento.reports.v1.EditorFilesEditedR\vfilesEdited\x12R\n" +
	"\x10language_servers\x18\r \x01(\v2'.bento.reports.v1.EditorLanguageServersR\x0flanguageServers\"\xe3\x01\n" +
	"\x15EditorLanguageServers\x12\x1c\n" +
	"\tinstalled\x18\x01 \x01(\rR\tinstalled\x12\x18\n" +
	"\aupdated\x18\x02 \x01(\rR\aupdated\x12Z\n" +
	"\x0einstall_failed\x18\x03 \x01(\v23.bento.reports.v1.EditorLanguageServerInstallFailedR\rinstallFailed\x12\x17\n" +
	"\anot_now\x18\x04 \x01(\rR\x06notNow\x12\x1d\n" +
	"\n" +
	"kept_older\x18\x05 \x01(\rR\tkeptOlder\"\x91\x01\n" +
	"!EditorLanguageServerInstallFailed\x12'\n" +
	"\x0fdownload_failed\x18\x01 \x01(\rR\x0edownloadFailed\x12-\n" +
	"\x13not_the_file_pinned\x18\x02 \x01(\rR\x10notTheFilePinned\x12\x14\n" +
	"\x05other\x18\x03 \x01(\rR\x05other\"\x9a\x01\n" +
	"\x10EditorFileOpened\x12\x1c\n" +
	"\n" +
	"go_to_file\x18\x01 \x01(\rR\bgoToFile\x12\x1b\n" +
	"\tfile_tree\x18\x02 \x01(\rR\bfileTree\x12\x12\n" +
	"\x04link\x18\x03 \x01(\rR\x04link\x12#\n" +
	"\rsearch_result\x18\x04 \x01(\rR\fsearchResult\x12\x12\n" +
	"\x04diff\x18\x05 \x01(\rR\x04diff\"\x87\x01\n" +
	"\x11EditorFilesEdited\x125\n" +
	"\x02in\x18\x01 \x01(\v2%.bento.reports.v1.EditorFilesEditedInR\x02in\x12;\n" +
	"\x04kind\x18\x02 \x01(\v2'.bento.reports.v1.EditorFilesEditedKindR\x04kind\"e\n" +
	"\x13EditorFilesEditedIn\x12\x16\n" +
	"\x06editor\x18\x01 \x01(\rR\x06editor\x12\x19\n" +
	"\bdiff_tab\x18\x02 \x01(\rR\adiffTab\x12\x1b\n" +
	"\tship_card\x18\x03 \x01(\rR\bshipCard\"]\n" +
	"\x15EditorFilesEditedKind\x12\x12\n" +
	"\x04code\x18\x01 \x01(\rR\x04code\x12\x1a\n" +
	"\bmarkdown\x18\x02 \x01(\rR\bmarkdown\x12\x14\n" +
	"\x05other\x18\x03 \x01(\rR\x05other\"\x97\x01\n" +
	"\rSettingsUsage\x12A\n" +
	"\vpage_opened\x18\x01 \x01(\v2 .bento.reports.v1.SettingsOpenedR\n" +
	"pageOpened\x12\x18\n" +
	"\achanged\x18\x02 \x01(\rR\achanged\x12)\n" +
	"\x10shortcut_changed\x18\x03 \x01(\rR\x0fshortcutChanged\"\x99\x05\n" +
	"\x0eSettingsOpened\x12\x18\n" +
	"\ageneral\x18\x01 \x01(\rR\ageneral\x12$\n" +
	"\rnotifications\x18\x02 \x01(\rR\rnotifications\x12\x16\n" +
	"\x06keymap\x18\x03 \x01(\rR\x06keymap\x12\x1a\n" +
	"\bterminal\x18\x04 \x01(\rR\bterminal\x12\x16\n" +
	"\x06editor\x18\x05 \x01(\rR\x06editor\x12\x12\n" +
	"\x04diff\x18\x06 \x01(\rR\x04diff\x12\x16\n" +
	"\x06review\x18\a \x01(\rR\x06review\x12#\n" +
	"\rpull_requests\x18\b \x01(\rR\fpullRequests\x12\x1c\n" +
	"\tworktrees\x18\t \x01(\rR\tworktrees\x12\x1a\n" +
	"\baccounts\x18\n" +
	" \x01(\rR\baccounts\x12\x1e\n" +
	"\n" +
	"sandboxing\x18\v \x01(\rR\n" +
	"sandboxing\x12\x16\n" +
	"\x06github\x18\f \x01(\rR\x06github\x12\x16\n" +
	"\x06search\x18\r \x01(\rR\x06search\x12\x14\n" +
	"\x05usage\x18\x0e \x01(\rR\x05usage\x12\x12\n" +
	"\x04beta\x18\x0f \x01(\rR\x04beta\x12\x14\n" +
	"\x05debug\x18\x10 \x01(\rR\x05debug\x12\x1c\n" +
	"\tconcierge\x18\x11 \x01(\rR\tconcierge\x12 \n" +
	"\vpermissions\x18\x12 \x01(\rR\vpermissions\x12 \n" +
	"\fmcp_sign_ins\x18\x13 \x01(\rR\n" +
	"mcpSignIns\x12\x18\n" +
	"\ahistory\x18\x14 \x01(\rR\ahistory\x12\x1c\n" +
	"\tanalytics\x18\x15 \x01(\rR\tanalytics\x12\x16\n" +
	"\x06spaces\x18\x16 \x01(\rR\x06spaces\x12\x16\n" +
	"\x06gitlab\x18\x17 \x01(\rR\x06gitlab\x12\x16\n" +
	"\x06agents\x18\x18 \x01(\rR\x06agents\"w\n" +
	"\x12NotificationsUsage\x12\x14\n" +
	"\x05muted\x18\x01 \x01(\rR\x05muted\x12#\n" +
	"\rall_dismissed\x18\x02 \x01(\rR\fallDismissed\x12&\n" +
	"\x0fcut_words_shown\x18\x03 \x01(\rR\rcutWordsShown\"\xef\v\n" +
	"\x0eToolReadsUsage\x12\x1d\n" +
	"\n" +
	"agent_list\x18\x01 \x01(\rR\tagentList\x12#\n" +
	"\ragent_details\x18\x02 \x01(\rR\fagentDetails\x12#\n" +
	"\rapproval_card\x18\x03 \x01(\rR\fapprovalCard\x12)\n" +
	"\x10worktree_changes\x18\x04 \x01(\rR\x0fworktreeChanges\x12\x17\n" +
	"\acpu_use\x18\x05 \x01(\rR\x06cpuUse\x12)\n" +
	"\x10settings_history\x18\x06 \x01(\rR\x0fsettingsHistory\x12\x14\n" +
	"\x05issue\x18\a \x01(\rR\x05issue\x12!\n" +
	"\fpull_request\x18\b \x01(\rR\vpullRequest\x12\x1c\n" +
	"\tsandboxes\x18\t \x01(\rR\tsandboxes\x12\x1a\n" +
	"\bsettings\x18\n" +
	" \x01(\rR\bsettings\x12!\n" +
	"\freview_rules\x18\v \x01(\rR\vreviewRules\x12.\n" +
	"\x13space_settings_file\x18\f \x01(\rR\x11spaceSettingsFile\x12.\n" +
	"\x13sandbox_tool_source\x18\r \x01(\rR\x11sandboxToolSource\x12\x1f\n" +
	"\vtoken_usage\x18\x0e \x01(\rR\n" +
	"tokenUsage\x12!\n" +
	"\faccount_list\x18\x0f \x01(\rR\vaccountList\x12'\n" +
	"\x0fpermission_list\x18\x10 \x01(\rR\x0epermissionList\x12&\n" +
	"\x0fmcp_server_list\x18\x11 \x01(\rR\rmcpServerList\x12*\n" +
	"\x11pull_request_list\x18\x12 \x01(\rR\x0fpullRequestList\x12\x1d\n" +
	"\n" +
	"space_list\x18\x13 \x01(\rR\tspaceList\x128\n" +
	"\x18sandbox_tool_suggestions\x18\x14 \x01(\rR\x16sandboxToolSuggestions\x12#\n" +
	"\rworktree_list\x18\x15 \x01(\rR\fworktreeList\x12!\n" +
	"\fproject_file\x18\x16 \x01(\rR\vprojectFile\x124\n" +
	"\x16project_files_searched\x18\x17 \x01(\rR\x14projectFilesSearched\x12!\n" +
	"\fshell_output\x18\x18 \x01(\rR\vshellOutput\x12'\n" +
	"\x0fterminal_screen\x18\x19 \x01(\rR\x0eterminalScreen\x124\n" +
	"\x16sandbox_tools_searched\x18\x1a \x01(\rR\x14sandboxToolsSearched\x120\n" +
	"\x14repository_looked_up\x18\x1b \x01(\rR\x12repositoryLookedUp\x12%\n" +
	"\x0efolder_checked\x18\x1c \x01(\rR\rfolderChecked\x12\x1f\n" +
	"\vmac_checked\x18\x1d \x01(\rR\n" +
	"macChecked\x124\n" +
	"\x16space_settings_checked\x18\x1e \x01(\rR\x14spaceSettingsChecked\x126\n" +
	"\x17remote_environment_list\x18\x1f \x01(\rR\x15remoteEnvironmentList\x12!\n" +
	"\fports_listed\x18  \x01(\rR\vportsListed\x12\x16\n" +
	"\x06daemon\x18! \x01(\rR\x06daemon\x12#\n" +
	"\rdocs_searched\x18\" \x01(\rR\fdocsSearched\x12\x1b\n" +
	"\tdocs_page\x18# \x01(\rR\bdocsPage\x12\x1f\n" +
	"\vdocs_listed\x18$ \x01(\rR\n" +
	"docsListed\x12.\n" +
	"\x13language_server_log\x18% \x01(\rR\x11languageServerLog\x12\x1a\n" +
	"\bproblems\x18& \x01(\rR\bproblems\x12#\n" +
	"\rsandbox_tried\x18' \x01(\rR\fsandboxTried\"\xe9\x1f\n" +
	"\x11ToolFailuresUsage\x12*\n" +
	"\x11read_project_file\x18\x01 \x01(\rR\x0freadProjectFile\x120\n" +
	"\x14search_project_files\x18\x02 \x01(\rR\x12searchProjectFiles\x12\x1f\n" +
	"\vlist_spaces\x18\x03 \x01(\rR\n" +
	"listSpaces\x12%\n" +
	"\x0elist_worktrees\x18\x04 \x01(\rR\rlistWorktrees\x12\x1f\n" +
	"\vlist_agents\x18\x05 \x01(\rR\n" +
	"listAgents\x12\x1b\n" +
	"\tget_agent\x18\x06 \x01(\rR\bgetAgent\x12\x1f\n" +
	"\vget_changes\x18\a \x01(\rR\n" +
	"getChanges\x12,\n" +
	"\x12list_pull_requests\x18\b \x01(\rR\x10listPullRequests\x12(\n" +
	"\x10get_pull_request\x18\t \x01(\rR\x0egetPullRequest\x12\x1b\n" +
	"\tget_issue\x18\n" +
	" \x01(\rR\bgetIssue\x12'\n" +
	"\x0ffind_repository\x18\v \x01(\rR\x0efindRepository\x12(\n" +
	"\x10list_mcp_servers\x18\f \x01(\rR\x0elistMcpServers\x12-\n" +
	"\x12propose_permission\x18\r \x01(\rR\x11proposePermission\x12,\n" +
	"\x12request_mcp_server\x18\x0e \x01(\rR\x10requestMcpServer\x12(\n" +
	"\x10get_space_config\x18\x0f \x01(\rR\x0egetSpaceConfig\x12$\n" +
	"\x0eget_space_file\x18\x10 \x01(\rR\fgetSpaceFile\x12\x14\n" +
	"\x05focus\x18\x11 \x01(\rR\x05focus\x12\x18\n" +
	"\aarrange\x18\x12 \x01(\rR\aarrange\x12\x16\n" +
	"\x06notify\x18\x13 \x01(\rR\x06notify\x12#\n" +
	"\rread_terminal\x18\x14 \x01(\rR\freadTerminal\x12*\n" +
	"\x11read_shell_output\x18\x15 \x01(\rR\x0freadShellOutput\x12!\n" +
	"\fchoose_space\x18\x16 \x01(\rR\vchooseSpace\x12\x1b\n" +
	"\tadd_space\x18\x17 \x01(\rR\baddSpace\x12\x1d\n" +
	"\n" +
	"start_work\x18\x18 \x01(\rR\tstartWork\x12\x1d\n" +
	"\n" +
	"add_remote\x18\x19 \x01(\rR\taddRemote\x12)\n" +
	"\x10create_worktrees\x18\x1a \x01(\rR\x0fcreateWorktrees\x12!\n" +
	"\fsend_prompts\x18\x1b \x01(\rR\vsendPrompts\x12*\n" +
	"\x11send_pull_request\x18\x1c \x01(\rR\x0fsendPullRequest\x12(\n" +
	"\x10set_review_rules\x18\x1d \x01(\rR\x0esetReviewRules\x12$\n" +
	"\x0eset_space_file\x18\x1e \x01(\rR\fsetSpaceFile\x12\x16\n" +
	"\x06rename\x18\x1f \x01(\rR\x06rename\x12\x1d\n" +
	"\n" +
	"close_tabs\x18  \x01(\rR\tcloseTabs\x12\x1b\n" +
	"\topen_tabs\x18! \x01(\rR\bopenTabs\x12)\n" +
	"\x10interrupt_agents\x18\" \x01(\rR\x0finterruptAgents\x12!\n" +
	"\fsleep_agents\x18# \x01(\rR\vsleepAgents\x12!\n" +
	"\fclose_spaces\x18$ \x01(\rR\vcloseSpaces\x12\x18\n" +
	"\arestore\x18% \x01(\rR\arestore\x12\x1c\n" +
	"\n" +
	"run_on_mac\x18& \x01(\rR\brunOnMac\x12\x12\n" +
	"\x04mark\x18' \x01(\rR\x04mark\x12\x18\n" +
	"\acomment\x18( \x01(\rR\acomment\x12!\n" +
	"\fmove_changes\x18) \x01(\rR\vmoveChanges\x12)\n" +
	"\x10remove_worktrees\x18* \x01(\rR\x0fremoveWorktrees\x12\x1f\n" +
	"\vkill_agents\x18+ \x01(\rR\n" +
	"killAgents\x12%\n" +
	"\x0erestart_agents\x18, \x01(\rR\rrestartAgents\x12#\n" +
	"\rlist_accounts\x18- \x01(\rR\flistAccounts\x12&\n" +
	"\x0fmove_to_account\x18. \x01(\rR\rmoveToAccount\x12,\n" +
	"\x12merge_pull_request\x18/ \x01(\rR\x10mergePullRequest\x12%\n" +
	"\x0erequest_review\x180 \x01(\rR\rrequestReview\x12\x16\n" +
	"\x06commit\x181 \x01(\rR\x06commit\x12\x12\n" +
	"\x04push\x182 \x01(\rR\x04push\x12\x17\n" +
	"\aopen_pr\x183 \x01(\rR\x06openPr\x12\x1a\n" +
	"\brollback\x184 \x01(\rR\brollback\x12\x1f\n" +
	"\vtrack_files\x185 \x01(\rR\n" +
	"trackFiles\x12'\n" +
	"\x0fupdate_worktree\x186 \x01(\rR\x0eupdateWorktree\x12'\n" +
	"\x0frewrite_commits\x187 \x01(\rR\x0erewriteCommits\x12.\n" +
	"\x13update_pull_request\x188 \x01(\rR\x11updatePullRequest\x12!\n" +
	"\fupdate_issue\x189 \x01(\rR\vupdateIssue\x12\x1d\n" +
	"\n" +
	"open_issue\x18: \x01(\rR\topenIssue\x12\x15\n" +
	"\x06run_ci\x18; \x01(\rR\x05runCi\x12\x19\n" +
	"\bget_card\x18< \x01(\rR\agetCard\x12)\n" +
	"\x10request_approval\x18= \x01(\rR\x0frequestApproval\x12#\n" +
	"\rwithdraw_card\x18> \x01(\rR\fwithdrawCard\x12!\n" +
	"\fget_settings\x18? \x01(\rR\vgetSettings\x12.\n" +
	"\x13request_folder_read\x18@ \x01(\rR\x11requestFolderRead\x12\x1b\n" +
	"\tcheck_mac\x18A \x01(\rR\bcheckMac\x12)\n" +
	"\x10propose_settings\x18B \x01(\rR\x0fproposeSettings\x12!\n" +
	"\fcheck_folder\x18C \x01(\rR\vcheckFolder\x12#\n" +
	"\rpropose_space\x18D \x01(\rR\fproposeSpace\x12\x1f\n" +
	"\vget_history\x18E \x01(\rR\n" +
	"getHistory\x12\x1f\n" +
	"\vlist_grants\x18F \x01(\rR\n" +
	"listGrants\x12!\n" +
	"\frevoke_grant\x18G \x01(\rR\vrevokeGrant\x12\x1e\n" +
	"\vget_cpu_use\x18H \x01(\rR\tgetCpuUse\x12#\n" +
	"\rget_sandboxes\x18I \x01(\rR\fgetSandboxes\x12!\n" +
	"\fsearch_tools\x18J \x01(\rR\vsearchTools\x12&\n" +
	"\x0fget_tool_source\x18K \x01(\rR\rgetToolSource\x122\n" +
	"\x15list_tool_suggestions\x18L \x01(\rR\x13listToolSuggestions\x12#\n" +
	"\rpropose_tools\x18M \x01(\rR\fproposeTools\x120\n" +
	"\x14check_space_settings\x18N \x01(\rR\x12checkSpaceSettings\x12\x1b\n" +
	"\tget_usage\x18O \x01(\rR\bgetUsage\x12\x1d\n" +
	"\n" +
	"set_budget\x18P \x01(\rR\tsetBudget\x12/\n" +
	"\x14caller_runs_no_agent\x18Q \x01(\rR\x11callerRunsNoAgent\x12:\n" +
	"\x1asandbox_not_on_this_system\x18R \x01(\rR\x16sandboxNotOnThisSystem\x12.\n" +
	"\x13sandbox_not_running\x18S \x01(\rR\x11sandboxNotRunning\x128\n" +
	"\x18list_remote_environments\x18T \x01(\rR\x16listRemoteEnvironments\x124\n" +
	"\x16add_remote_environment\x18U \x01(\rR\x14addRemoteEnvironment\x12:\n" +
	"\x19remove_remote_environment\x18V \x01(\rR\x17removeRemoteEnvironment\x12:\n" +
	"\x19update_remote_environment\x18W \x01(\rR\x17updateRemoteEnvironment\x12A\n" +
	"\x1dset_remote_environment_folder\x18X \x01(\rR\x1asetRemoteEnvironmentFolder\x12,\n" +
	"\x12apply_team_changes\x18Y \x01(\rR\x10applyTeamChanges\x12\x1d\n" +
	"\n" +
	"move_agent\x18Z \x01(\rR\tmoveAgent\x12\x1d\n" +
	"\n" +
	"list_ports\x18[ \x01(\rR\tlistPorts\x12!\n" +
	"\fforward_port\x18\\ \x01(\rR\vforwardPort\x12'\n" +
	"\x0fstop_forwarding\x18] \x01(\rR\x0estopForwarding\x12G\n" +
	" remove_remote_environment_server\x18^ \x01(\rR\x1dremoveRemoteEnvironmentServer\x12\x1d\n" +
	"\n" +
	"star_bento\x18_ \x01(\rR\tstarBento\x12\x1d\n" +
	"\n" +
	"get_daemon\x18` \x01(\rR\tgetDaemon\x12\x1f\n" +
	"\vsearch_docs\x18a \x01(\rR\n" +
	"searchDocs\x12\x1b\n" +
	"\tread_docs\x18b \x01(\rR\breadDocs\x12\x1b\n" +
	"\tlist_docs\x18c \x01(\rR\blistDocs\x12%\n" +
	"\x0eshare_feedback\x18d \x01(\rR\rshareFeedback\x127\n" +
	"\x18read_language_server_log\x18e \x01(\rR\x15readLanguageServerLog\x12!\n" +
	"\fget_problems\x18f \x01(\rR\vgetProblems\x12\x1f\n" +
	"\vformat_file\x18i \x01(\rR\n" +
	"formatFile\x12#\n" +
	"\rcheck_sandbox\x18j \x01(\rR\fcheckSandbox\x12<\n" +
	"\arefused\x18g \x01(\v2\".bento.reports.v1.ToolCallsRefusedR\arefused\x12F\n" +
	"\vwrong_input\x18h \x01(\v2%.bento.reports.v1.ToolCallsWrongInputR\n" +
	"wrongInput\"|\n" +
	"\x10ToolCallsRefused\x12\x1d\n" +
	"\n" +
	"card_rules\x18\x01 \x01(\rR\tcardRules\x12\x16\n" +
	"\x06access\x18\x02 \x01(\rR\x06access\x12\x1d\n" +
	"\n" +
	"turned_off\x18\x03 \x01(\rR\tturnedOff\x12\x12\n" +
	"\x04busy\x18\x04 \x01(\rR\x04busy\"P\n" +
	"\x13ToolCallsWrongInput\x12\x1c\n" +
	"\targuments\x18\x01 \x01(\rR\targuments\x12\x1b\n" +
	"\tnot_there\x18\x02 \x01(\rR\bnotThere\"\x84\x04\n" +
	"\tDemoUsage\x120\n" +
	"\x14first_window_skipped\x18\x01 \x01(\rR\x12firstWindowSkipped\x127\n" +
	"\astarted\x18\x02 \x01(\v2\x1d.bento.reports.v1.DemoStartedR\astarted\x121\n" +
	"\x05ended\x18\x03 \x01(\v2\x1b.bento.reports.v1.DemoEndedR\x05ended\x12\x16\n" +
	"\x06paused\x18\x04 \x01(\rR\x06paused\x12\x1d\n" +
	"\n" +
	"taken_over\x18\x05 \x01(\rR\ttakenOver\x12\x1d\n" +
	"\n" +
	"next_scene\x18\x06 \x01(\rR\tnextScene\x12%\n" +
	"\x0eprevious_scene\x18\a \x01(\rR\rpreviousScene\x121\n" +
	"\x05sound\x18\b \x01(\v2\x1b.bento.reports.v1.DemoSoundR\x05sound\x12%\n" +
	"\x0efurthest_scene\x18\t \x03(\rR\rfurthestScene\x12#\n" +
	"\rstarted_muted\x18\n" +
	" \x01(\rR\fstartedMuted\x12,\n" +
	"\x12first_window_shown\x18\v \x01(\rR\x10firstWindowShown\x12/\n" +
	"\x14quit_on_first_window\x18\f \x01(\rR\x11quitOnFirstWindow\"w\n" +
	"\vDemoStarted\x12!\n" +
	"\ffirst_window\x18\x01 \x01(\rR\vfirstWindow\x12\x1b\n" +
	"\thelp_menu\x18\x02 \x01(\rR\bhelpMenu\x12(\n" +
	"\x10again_after_quit\x18\x03 \x01(\rR\x0eagainAfterQuit\"S\n" +
	"\tDemoEnded\x12\x1a\n" +
	"\bfinished\x18\x01 \x01(\rR\bfinished\x12\x16\n" +
	"\x06exited\x18\x02 \x01(\rR\x06exited\x12\x12\n" +
	"\x04quit\x18\x03 \x01(\rR\x04quit\"G\n" +
	"\tDemoSound\x12\x1d\n" +
	"\n" +
	"turned_off\x18\x01 \x01(\rR\tturnedOff\x12\x1b\n" +
	"\tturned_on\x18\x02 \x01(\rR\bturnedOn\"\xfd\t\n" +
	"\x17RemoteEnvironmentsUsage\x12e\n" +
	"\x19remote_environments_added\x18\x01 \x01(\v2).bento.reports.v1.RemoteEnvironmentsAddedR\x17remoteEnvironmentsAdded\x12@\n" +
	"\x06set_up\x18\x02 \x01(\v2).bento.reports.v1.RemoteEnvironmentsSetUpR\x05setUp\x12>\n" +
	"\x1bremote_environments_removed\x18\x03 \x01(\rR\x19remoteEnvironmentsRemoved\x12X\n" +
	"\x0eserver_updated\x18\x04 \x01(\v21.bento.reports.v1.RemoteEnvironmentsServerUpdatedR\rserverUpdated\x12!\n" +
	"\flink_dropped\x18\x05 \x01(\rR\vlinkDropped\x12O\n" +
	"\vagent_moved\x18\x06 \x01(\v2..bento.reports.v1.RemoteEnvironmentsAgentMovedR\n" +
	"agentMoved\x12^\n" +
	"\x10worktree_created\x18\a \x01(\v23.bento.reports.v1.RemoteEnvironmentsWorktreeCreatedR\x0fworktreeCreated\x12T\n" +
	"\x0fkey_handed_over\x18\b \x01(\v2,.bento.reports.v1.RemoteEnvironmentsKeyKindsR\rkeyHandedOver\x12R\n" +
	"\x0ekey_taken_back\x18\t \x01(\v2,.bento.reports.v1.RemoteEnvironmentsKeyKindsR\fkeyTakenBack\x12O\n" +
	"\vmoves_begun\x18\n" +
	" \x01(\v2..bento.reports.v1.RemoteEnvironmentsMovesBegunR\n" +
	"movesBegun\x121\n" +
	"\x15stop_and_move_pressed\x18\v \x01(\rR\x12stopAndMovePressed\x12'\n" +
	"\x0fmoves_cancelled\x18\f \x01(\rR\x0emovesCancelled\x12I\n" +
	"\tmoves_cut\x18\r \x01(\v2,.bento.reports.v1.RemoteEnvironmentsMovesCutR\bmovesCut\x12,\n" +
	"\x12typed_agents_moved\x18\x0e \x01(\rR\x10typedAgentsMoved\x12]\n" +
	"\x0eshell_programs\x18\x0f \x01(\v26.bento.reports.v1.RemoteEnvironmentsMovedShellProgramsR\rshellPrograms\x12l\n" +
	"\x16moves_by_ignored_files\x18\x10 \x01(\v27.bento.reports.v1.RemoteEnvironmentsMovesByIgnoredFilesR\x13movesByIgnoredFiles\x12.\n" +
	"\x14moves_told_to_go_now\x18\x11 \x01(\rR\x10movesToldToGoNow\"e\n" +
	"%RemoteEnvironmentsMovesByIgnoredFiles\x12\x10\n" +
	"\x03all\x18\x01 \x01(\rR\x03all\x12\x12\n" +
	"\x04none\x18\x02 \x01(\rR\x04none\x12\x16\n" +
	"\x06choose\x18\x03 \x01(\rR\x06choose\"m\n" +
	"$RemoteEnvironmentsMovedShellPrograms\x12\x14\n" +
	"\x05ended\x18\x01 \x01(\rR\x05ended\x12/\n" +
	"\x14asked_to_start_again\x18\x02 \x01(\rR\x11askedToStartAgain\"f\n" +
	"\x1aRemoteEnvironmentsMovesCut\x12\x1a\n" +
	"\bfinished\x18\x01 \x01(\rR\bfinished\x12\x16\n" +
	"\x06undone\x18\x02 \x01(\rR\x06undone\x12\x14\n" +
	"\x05waits\x18\x03 \x01(\rR\x05waits\"_\n" +
	"\x1cRemoteEnvironmentsMovesBegun\x12\x19\n" +
	"\bmove_now\x18\x01 \x01(\rR\amoveNow\x12$\n" +
	"\x0ewhen_turn_ends\x18\x02 \x01(\rR\fwhenTurnEnds\"A\n" +
	"\x17RemoteEnvironmentsAdded\x12\x0e\n" +
	"\x02ok\x18\x01 \x01(\rR\x02ok\x12\x16\n" +
	"\x06failed\x18\x02 \x01(\rR\x06failed\"\xc7\x01\n" +
	"\x17RemoteEnvironmentsSetUp\x12\x12\n" +
	"\x04done\x18\x01 \x01(\rR\x04done\x12J\n" +
	"\tfailed_at\x18\x02 \x01(\v2-.bento.reports.v1.RemoteEnvironmentsSetupStepR\bfailedAt\x12L\n" +
	"\n" +
	"stopped_at\x18\x03 \x01(\v2-.bento.reports.v1.RemoteEnvironmentsSetupStepR\tstoppedAt\"\x80\x01\n" +
	"\x1bRemoteEnvironmentsSetupStep\x12\x16\n" +
	"\x06server\x18\x01 \x01(\rR\x06server\x12\x16\n" +
	"\x06docker\x18\x02 \x01(\rR\x06docker\x12\x18\n" +
	"\asandbox\x18\x03 \x01(\rR\asandbox\x12\x17\n" +
	"\asign_in\x18\x04 \x01(\rR\x06signIn\"\x7f\n" +
	"\x1fRemoteEnvironmentsServerUpdated\x12\x0e\n" +
	"\x02ok\x18\x01 \x01(\rR\x02ok\x12\x16\n" +
	"\x06failed\x18\x02 \x01(\rR\x06failed\x124\n" +
	"\x16refused_agent_starting\x18\x03 \x01(\rR\x14refusedAgentStarting\"\x9a\x02\n" +
	"\x1cRemoteEnvironmentsAgentMoved\x129\n" +
	"\x19mac_to_remote_environment\x18\x01 \x01(\rR\x16macToRemoteEnvironment\x129\n" +
	"\x19remote_environment_to_mac\x18\x02 \x01(\rR\x16remoteEnvironmentToMac\x12l\n" +
	"4remote_environment_to_remote_environment_through_mac\x18\x03 \x01(\rR.remoteEnvironmentToRemoteEnvironmentThroughMac\x12\x16\n" +
	"\x06failed\x18\x04 \x01(\rR\x06failed\"\x7f\n" +
	"!RemoteEnvironmentsWorktreeCreated\x12!\n" +
	"\fcloned_there\x18\x01 \x01(\rR\vclonedThere\x127\n" +
	"\x18repository_sent_from_mac\x18\x02 \x01(\rR\x15repositorySentFromMac\"w\n" +
	"\x1aRemoteEnvironmentsKeyKinds\x12\x17\n" +
	"\aapi_key\x18\x01 \x01(\rR\x06apiKey\x12\x18\n" +
	"\agateway\x18\x02 \x01(\rR\agateway\x12&\n" +
	"\x0fchatgpt_sign_in\x18\x03 \x01(\rR\rchatgptSignIn\"\xce\x05\n" +
	"\x10KeepRunningUsage\x127\n" +
	"\x18quits_with_programs_kept\x18\x01 \x01(\rR\x15quitsWithProgramsKept\x12-\n" +
	"\x13agents_kept_at_quit\x18\x02 \x01(\rR\x10agentsKeptAtQuit\x124\n" +
	"\x17shell_tabs_kept_at_quit\x18\x03 \x01(\rR\x13shellTabsKeptAtQuit\x12,\n" +
	"\x12agents_found_again\x18\x04 \x01(\rR\x10agentsFoundAgain\x12H\n" +
	"\vagents_gone\x18\x05 \x01(\v2'.bento.reports.v1.KeepRunningAgentsGoneR\n" +
	"agentsGone\x12Q\n" +
	"\x0ehelper_updated\x18\x06 \x01(\v2*.bento.reports.v1.KeepRunningHelperUpdatedR\rhelperUpdated\x12T\n" +
	"\x0fupdate_answered\x18\a \x01(\v2+.bento.reports.v1.KeepRunningUpdateAnsweredR\x0eupdateAnswered\x12V\n" +
	"\x13quit_and_end_agents\x18\b \x01(\v2'.bento.reports.v1.KeepRunningQuitAndEndR\x10quitAndEndAgents\x12m\n" +
	"\x1dsign_ins_renewed_while_closed\x18\t \x01(\v2+.bento.reports.v1.KeepRunningSignInsRenewedR\x19signInsRenewedWhileClosed\x124\n" +
	"\x16usage_readings_dropped\x18\n" +
	" \x01(\rR\x14usageReadingsDropped\"Z\n" +
	"\x15KeepRunningAgentsGone\x12\x12\n" +
	"\x04lost\x18\x01 \x01(\rR\x04lost\x12-\n" +
	"\x13ended_from_menu_bar\x18\x02 \x01(\rR\x10endedFromMenuBar\"\x95\x01\n" +
	"\x18KeepRunningHelperUpdated\x12\x1f\n" +
	"\vhanded_over\x18\x01 \x01(\rR\n" +
	"handedOver\x12\x1a\n" +
	"\breplaced\x18\x02 \x01(\rR\breplaced\x12$\n" +
	"\x0ecant_hand_over\x18\x03 \x01(\rR\fcantHandOver\x12\x16\n" +
	"\x06failed\x18\x04 \x01(\rR\x06failed\"k\n" +
	"\x19KeepRunningUpdateAnswered\x12\x1b\n" +
	"\twhen_idle\x18\x01 \x01(\rR\bwhenIdle\x121\n" +
	"\x15end_agents_and_update\x18\x02 \x01(\rR\x12endAgentsAndUpdate\"?\n" +
	"\x15KeepRunningQuitAndEnd\x12\x0e\n" +
	"\x02ok\x18\x01 \x01(\rR\x02ok\x12\x16\n" +
	"\x06failed\x18\x02 \x01(\rR\x06failed\"h\n" +
	"\x19KeepRunningSignInsRenewed\x12\x16\n" +
	"\x06claude\x18\x01 \x01(\rR\x06claude\x12\x18\n" +
	"\achatgpt\x18\x02 \x01(\rR\achatgpt\x12\x19\n" +
	"\bnot_kept\x18\x03 \x01(\rR\anotKept\"\xae\x01\n" +
	"\fStarAskUsage\x12\x14\n" +
	"\x05shown\x18\x01 \x01(\rR\x05shown\x12\x18\n" +
	"\astarred\x18\x02 \x01(\rR\astarred\x12\x16\n" +
	"\x06opened\x18\x03 \x01(\rR\x06opened\x12\x18\n" +
	"\aalready\x18\x04 \x01(\rR\aalready\x12\x14\n" +
	"\x05later\x18\x05 \x01(\rR\x05later\x12\x0e\n" +
	"\x02no\x18\x06 \x01(\rR\x02no\x12\x16\n" +
	"\x06undone\x18\a \x01(\rR\x06undone\"\xb0\x05\n" +
	"\x10SuggestionsUsage\x12;\n" +
	"\akey_tip\x18\x01 \x01(\v2\".bento.reports.v1.SuggestionCountsR\x06keyTip\x12A\n" +
	"\n" +
	"keys_intro\x18\x02 \x01(\v2\".bento.reports.v1.SuggestionCountsR\tkeysIntro\x12=\n" +
	"\bstar_ask\x18\x03 \x01(\v2\".bento.reports.v1.SuggestionCountsR\astarAsk\x12A\n" +
	"\n" +
	"pr_suggest\x18\x04 \x01(\v2\".bento.reports.v1.SuggestionCountsR\tprSuggest\x12C\n" +
	"\vmissed_wait\x18\x05 \x01(\v2\".bento.reports.v1.SuggestionCountsR\n" +
	"missedWait\x12<\n" +
	"\asandbox\x18\x06 \x01(\v2\".bento.reports.v1.SuggestionCountsR\asandbox\x12>\n" +
	"\boverview\x18\a \x01(\v2\".bento.reports.v1.SuggestionCountsR\boverview\x12K\n" +
	"\x0fbackground_task\x18\b \x01(\v2\".bento.reports.v1.SuggestionCountsR\x0ebackgroundTask\x12A\n" +
	"\n" +
	"first_task\x18\t \x01(\v2\".bento.reports.v1.SuggestionCountsR\tfirstTask\x12G\n" +
	"\roverview_deck\x18\n" +
	" \x01(\v2\".bento.reports.v1.SuggestionCountsR\foverviewDeck\"p\n" +
	"\x10SuggestionCounts\x12\x14\n" +
	"\x05shown\x18\x01 \x01(\rR\x05shown\x12\x14\n" +
	"\x05acted\x18\x02 \x01(\rR\x05acted\x12\x16\n" +
	"\x06closed\x18\x03 \x01(\rR\x06closed\x12\x18\n" +
	"\aretired\x18\x04 \x01(\rR\aretired\"\x9a\x01\n" +
	"\x13TypedSentencesUsage\x125\n" +
	"\x03ran\x18\x01 \x01(\v2#.bento.reports.v1.TypedSentencesRanR\x03ran\x12'\n" +
	"\x10not_what_i_meant\x18\x02 \x01(\rR\rnotWhatIMeant\x12#\n" +
	"\rnothing_found\x18\x03 \x01(\rR\fnothingFound\"\xa6\x04\n" +
	"\x11TypedSentencesRan\x12\x1b\n" +
	"\tnew_agent\x18\x01 \x01(\rR\bnewAgent\x12!\n" +
	"\fnew_worktree\x18\x02 \x01(\rR\vnewWorktree\x12\"\n" +
	"\rnew_shell_tab\x18\x03 \x01(\rR\vnewShellTab\x12#\n" +
	"\ropen_worktree\x18\x04 \x01(\rR\fopenWorktree\x12\x16\n" +
	"\x06commit\x18\x05 \x01(\rR\x06commit\x12\x12\n" +
	"\x04find\x18\x06 \x01(\rR\x04find\x12\x1d\n" +
	"\n" +
	"start_work\x18\a \x01(\rR\tstartWork\x12.\n" +
	"\x13create_pull_request\x18\b \x01(\rR\x11createPullRequest\x12\x1b\n" +
	"\tnew_issue\x18\t \x01(\rR\bnewIssue\x12\x1f\n" +
	"\vrestart_set\x18\n" +
	" \x01(\rR\n" +
	"restartSet\x12\x1b\n" +
	"\tsleep_set\x18\v \x01(\rR\bsleepSet\x12\x19\n" +
	"\bwake_set\x18\f \x01(\rR\awakeSet\x12\x12\n" +
	"\x04mute\x18\r \x01(\rR\x04mute\x12\x16\n" +
	"\x06unmute\x18\x0e \x01(\rR\x06unmute\x12\x16\n" +
	"\x06budget\x18\x0f \x01(\rR\x06budget\x12\x16\n" +
	"\x06rename\x18\x10 \x01(\rR\x06rename\x12!\n" +
	"\fport_forward\x18\x11 \x01(\rR\vportForward\x12\x18\n" +
	"\aseveral\x18\x12 \x01(\rR\aseveralB<Z:github.com/ThreeDotsLabs/bento/internal/analytics/reportpbb\x06proto3"

var (
	file_bento_reports_v1_usage_proto_rawDescOnce sync.Once
	file_bento_reports_v1_usage_proto_rawDescData []byte
)

func file_bento_reports_v1_usage_proto_rawDescGZIP() []byte {
	file_bento_reports_v1_usage_proto_rawDescOnce.Do(func() {
		file_bento_reports_v1_usage_proto_rawDescData = protoimpl.X.CompressGZIP(unsafe.Slice(unsafe.StringData(file_bento_reports_v1_usage_proto_rawDesc), len(file_bento_reports_v1_usage_proto_rawDesc)))
	})
	return file_bento_reports_v1_usage_proto_rawDescData
}

var file_bento_reports_v1_usage_proto_msgTypes = make([]protoimpl.MessageInfo, 160)
var file_bento_reports_v1_usage_proto_goTypes = []any{
	(*Usage)(nil),
	(*AppUsage)(nil),
	(*AppFreezes)(nil),
	(*AppFeedback)(nil),
	(*AppUpdate)(nil),
	(*AppUpdateFailed)(nil),
	(*AgentAccountsUsage)(nil),
	(*ConciergeAccountChosenFrom)(nil),
	(*AccountChosenFrom)(nil),
	(*AccountTestResults)(nil),
	(*AccountTestFailed)(nil),
	(*AccountsSignIn)(nil),
	(*AccountsSignInSignedIn)(nil),
	(*AccountsSignInFailed)(nil),
	(*AccountsAgentMoved)(nil),
	(*AccountMovedFrom)(nil),
	(*AccountsBudget)(nil),
	(*CodeHostSignInUsage)(nil),
	(*GitHostsSignedIn)(nil),
	(*GitHostsSignInFailed)(nil),
	(*NewSpaceUsage)(nil),
	(*NewSpaceFirstTask)(nil),
	(*NewSpaceProjectScreen)(nil),
	(*NewSpaceProjectFrom)(nil),
	(*AgentInstalls)(nil),
	(*NewSpaceChoose)(nil),
	(*NewSpaceInsideRepository)(nil),
	(*NewSpaceOpened)(nil),
	(*NewSpaceAdded)(nil),
	(*NewSpaceAddedSource)(nil),
	(*NewSpaceAddedSandbox)(nil),
	(*NewSpaceAddFailed)(nil),
	(*NewSpaceCancelledWhileShowing)(nil),
	(*NewSpaceClone)(nil),
	(*NewSpaceCloneFailed)(nil),
	(*SpacesUsage)(nil),
	(*SpacesRowsDragged)(nil),
	(*SpacesGitRemote)(nil),
	(*AgentsUsage)(nil),
	(*AgentsStarted)(nil),
	(*AgentsStartedHow)(nil),
	(*AgentsStartAsks)(nil),
	(*AgentsRestartCause)(nil),
	(*AgentsRestartFrom)(nil),
	(*AgentsStartedAgent)(nil),
	(*AgentsStartedSandbox)(nil),
	(*AgentsStartFailed)(nil),
	(*AgentsRestart)(nil),
	(*AgentsPutToSleep)(nil),
	(*SandboxesUsage)(nil),
	(*SandboxesTried)(nil),
	(*SandboxesTriedIn)(nil),
	(*SandboxesStartStopped)(nil),
	(*SandboxesStoppedAtStep)(nil),
	(*SandboxesStoppedCause)(nil),
	(*SandboxesStoppedThen)(nil),
	(*SandboxesStartFailed)(nil),
	(*SandboxesStarted)(nil),
	(*SandboxesBlocked)(nil),
	(*WorktreesUsage)(nil),
	(*WorktreesCreateFailed)(nil),
	(*WorktreesWorkFromLink)(nil),
	(*WorktreesChangesMoved)(nil),
	(*WorktreesRemoved)(nil),
	(*WorktreesUpdateFailed)(nil),
	(*WorktreesMainFetchFailed)(nil),
	(*WorktreesBranchPull)(nil),
	(*WorktreesCreated)(nil),
	(*WorktreesUpdatedFromMain)(nil),
	(*WorktreesRun)(nil),
	(*ShippingUsage)(nil),
	(*ShippingTurnBar)(nil),
	(*ShippingStepRefused)(nil),
	(*ShippingCommitted)(nil),
	(*ShippingCommitFailed)(nil),
	(*ShippingPushFailed)(nil),
	(*ShippingCommitsRewritten)(nil),
	(*ShippingRolledBack)(nil),
	(*ShippingFiles)(nil),
	(*ShippingShip)(nil),
	(*ApprovalsUsage)(nil),
	(*ApprovalsPermissions)(nil),
	(*ApprovalsPermissionsAllowed)(nil),
	(*ApprovalsPermissionsDenied)(nil),
	(*ApprovalsCards)(nil),
	(*ApprovalsProposed)(nil),
	(*ApprovalsRequested)(nil),
	(*ConciergeUsage)(nil),
	(*ConciergeFolderReadFrom)(nil),
	(*ConciergeMessagesTyped)(nil),
	(*ConciergeOpened)(nil),
	(*CodeHostUsage)(nil),
	(*CodeHostPullRequests)(nil),
	(*CodeHostPullRequestsCreated)(nil),
	(*CodeHostPullRequestsMerged)(nil),
	(*CodeHostPullRequestsClosed)(nil),
	(*CodeHostPullRequestsReopened)(nil),
	(*CodeHostPullRequestsEdited)(nil),
	(*CodeHostPullRequestsMarkedReady)(nil),
	(*CodeHostPullRequestsConvertedToDraft)(nil),
	(*CodeHostPullRequestsReviewRerequested)(nil),
	(*CodeHostCi)(nil),
	(*CodeHostCiFailedJobsRerun)(nil),
	(*CodeHostCiWorkflowRun)(nil),
	(*CodeHostIssues)(nil),
	(*CodeHostIssuesCreated)(nil),
	(*CodeHostIssuesClosed)(nil),
	(*CodeHostIssuesReopened)(nil),
	(*CodeHostIssuesEdited)(nil),
	(*CodeHostComments)(nil),
	(*CodeHostErrors)(nil),
	(*ReviewUsage)(nil),
	(*OverviewUsage)(nil),
	(*NavigationUsage)(nil),
	(*TabsUsage)(nil),
	(*TabsToolWindowMovedTo)(nil),
	(*TabsOpened)(nil),
	(*TabsToolWindowShown)(nil),
	(*DiffsUsage)(nil),
	(*EditorUsage)(nil),
	(*EditorLanguageServers)(nil),
	(*EditorLanguageServerInstallFailed)(nil),
	(*EditorFileOpened)(nil),
	(*EditorFilesEdited)(nil),
	(*EditorFilesEditedIn)(nil),
	(*EditorFilesEditedKind)(nil),
	(*SettingsUsage)(nil),
	(*SettingsOpened)(nil),
	(*NotificationsUsage)(nil),
	(*ToolReadsUsage)(nil),
	(*ToolFailuresUsage)(nil),
	(*ToolCallsRefused)(nil),
	(*ToolCallsWrongInput)(nil),
	(*DemoUsage)(nil),
	(*DemoStarted)(nil),
	(*DemoEnded)(nil),
	(*DemoSound)(nil),
	(*RemoteEnvironmentsUsage)(nil),
	(*RemoteEnvironmentsMovesByIgnoredFiles)(nil),
	(*RemoteEnvironmentsMovedShellPrograms)(nil),
	(*RemoteEnvironmentsMovesCut)(nil),
	(*RemoteEnvironmentsMovesBegun)(nil),
	(*RemoteEnvironmentsAdded)(nil),
	(*RemoteEnvironmentsSetUp)(nil),
	(*RemoteEnvironmentsSetupStep)(nil),
	(*RemoteEnvironmentsServerUpdated)(nil),
	(*RemoteEnvironmentsAgentMoved)(nil),
	(*RemoteEnvironmentsWorktreeCreated)(nil),
	(*RemoteEnvironmentsKeyKinds)(nil),
	(*KeepRunningUsage)(nil),
	(*KeepRunningAgentsGone)(nil),
	(*KeepRunningHelperUpdated)(nil),
	(*KeepRunningUpdateAnswered)(nil),
	(*KeepRunningQuitAndEnd)(nil),
	(*KeepRunningSignInsRenewed)(nil),
	(*StarAskUsage)(nil),
	(*SuggestionsUsage)(nil),
	(*SuggestionCounts)(nil),
	(*TypedSentencesUsage)(nil),
	(*TypedSentencesRan)(nil),
}
var file_bento_reports_v1_usage_proto_depIdxs = []int32{
	1,
	6,
	17,
	20,
	35,
	38,
	49,
	59,
	70,
	80,
	87,
	91,
	111,
	112,
	113,
	114,
	118,
	119,
	126,
	128,
	129,
	133,
	130,
	137,
	149,
	155,
	156,
	158,
	4,
	3,
	2,
	5,
	9,
	11,
	14,
	16,
	8,
	7,
	10,
	12,
	13,
	15,
	18,
	19,
	27,
	28,
	31,
	32,
	33,
	26,
	25,
	24,
	22,
	23,
	21,
	29,
	30,
	34,
	37,
	36,
	39,
	46,
	47,
	48,
	41,
	42,
	43,
	44,
	45,
	40,
	56,
	57,
	58,
	52,
	50,
	51,
	51,
	51,
	53,
	54,
	55,
	60,
	61,
	62,
	63,
	64,
	65,
	66,
	67,
	68,
	69,
	73,
	74,
	75,
	76,
	77,
	78,
	79,
	72,
	71,
	81,
	84,
	85,
	86,
	82,
	83,
	90,
	89,
	88,
	92,
	101,
	104,
	109,
	110,
	93,
	94,
	95,
	96,
	97,
	98,
	99,
	100,
	102,
	103,
	105,
	106,
	107,
	108,
	116,
	117,
	115,
	122,
	123,
	120,
	121,
	124,
	125,
	127,
	131,
	132,
	134,
	135,
	136,
	142,
	143,
	145,
	146,
	147,
	148,
	148,
	141,
	140,
	139,
	138,
	144,
	144,
	150,
	151,
	152,
	153,
	154,
	157,
	157,
	157,
	157,
	157,
	157,
	157,
	157,
	157,
	157,
	159,
	172,
	172,
	172,
	172,
	0,
}

func init() { file_bento_reports_v1_usage_proto_init() }
func file_bento_reports_v1_usage_proto_init() {
	if File_bento_reports_v1_usage_proto != nil {
		return
	}
	type x struct{}
	out := protoimpl.TypeBuilder{
		File: protoimpl.DescBuilder{
			GoPackagePath: reflect.TypeOf(x{}).PkgPath(),
			RawDescriptor: unsafe.Slice(unsafe.StringData(file_bento_reports_v1_usage_proto_rawDesc), len(file_bento_reports_v1_usage_proto_rawDesc)),
			NumEnums:      0,
			NumMessages:   160,
			NumExtensions: 0,
			NumServices:   0,
		},
		GoTypes:           file_bento_reports_v1_usage_proto_goTypes,
		DependencyIndexes: file_bento_reports_v1_usage_proto_depIdxs,
		MessageInfos:      file_bento_reports_v1_usage_proto_msgTypes,
	}.Build()
	File_bento_reports_v1_usage_proto = out.File
	file_bento_reports_v1_usage_proto_goTypes = nil
	file_bento_reports_v1_usage_proto_depIdxs = nil
}
