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

type Actions struct {
	state              protoimpl.MessageState     `protogen:"open.v1"`
	Spaces             *SpacesActions             `protobuf:"bytes,1,opt,name=spaces,proto3" json:"spaces,omitempty"`
	Worktrees          *WorktreesActions          `protobuf:"bytes,2,opt,name=worktrees,proto3" json:"worktrees,omitempty"`
	Tabs               *TabsActions               `protobuf:"bytes,3,opt,name=tabs,proto3" json:"tabs,omitempty"`
	Agents             *AgentsActions             `protobuf:"bytes,4,opt,name=agents,proto3" json:"agents,omitempty"`
	ToolWindows        *ToolWindowsActions        `protobuf:"bytes,5,opt,name=tool_windows,json=toolWindows,proto3" json:"tool_windows,omitempty"`
	Usage              *UsageActions              `protobuf:"bytes,6,opt,name=usage,proto3" json:"usage,omitempty"`
	Navigation         *NavigationActions         `protobuf:"bytes,7,opt,name=navigation,proto3" json:"navigation,omitempty"`
	Overview           *OverviewActions           `protobuf:"bytes,8,opt,name=overview,proto3" json:"overview,omitempty"`
	RemoteEnvironments *RemoteEnvironmentsActions `protobuf:"bytes,21,opt,name=remote_environments,json=remoteEnvironments,proto3" json:"remote_environments,omitempty"`
	Terminal           *TerminalActions           `protobuf:"bytes,9,opt,name=terminal,proto3" json:"terminal,omitempty"`
	Panes              *PanesActions              `protobuf:"bytes,10,opt,name=panes,proto3" json:"panes,omitempty"`
	FileTrees          *FileTreesActions          `protobuf:"bytes,11,opt,name=file_trees,json=fileTrees,proto3" json:"file_trees,omitempty"`
	Window             *WindowActions             `protobuf:"bytes,12,opt,name=window,proto3" json:"window,omitempty"`
	Commit             *CommitActions             `protobuf:"bytes,13,opt,name=commit,proto3" json:"commit,omitempty"`
	Ship               *ShipActions               `protobuf:"bytes,14,opt,name=ship,proto3" json:"ship,omitempty"`
	PullRequests       *PullRequestsActions       `protobuf:"bytes,15,opt,name=pull_requests,json=pullRequests,proto3" json:"pull_requests,omitempty"`
	Diff               *DiffActions               `protobuf:"bytes,16,opt,name=diff,proto3" json:"diff,omitempty"`
	Review             *ReviewActions             `protobuf:"bytes,17,opt,name=review,proto3" json:"review,omitempty"`
	Concierge          *ConciergeActions          `protobuf:"bytes,18,opt,name=concierge,proto3" json:"concierge,omitempty"`
	Editor             *EditorActions             `protobuf:"bytes,19,opt,name=editor,proto3" json:"editor,omitempty"`
	Markdown           *MarkdownActions           `protobuf:"bytes,20,opt,name=markdown,proto3" json:"markdown,omitempty"`
	unknownFields      protoimpl.UnknownFields
	sizeCache          protoimpl.SizeCache
}

func (x *Actions) Reset() {
	*x = Actions{}
	mi := &file_bento_reports_v1_actions_proto_msgTypes[0]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *Actions) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*Actions) ProtoMessage() {}

func (x *Actions) ProtoReflect() protoreflect.Message {
	mi := &file_bento_reports_v1_actions_proto_msgTypes[0]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*Actions) Descriptor() ([]byte, []int) {
	return file_bento_reports_v1_actions_proto_rawDescGZIP(), []int{0}
}

func (x *Actions) GetSpaces() *SpacesActions {
	if x != nil {
		return x.Spaces
	}
	return nil
}

func (x *Actions) GetWorktrees() *WorktreesActions {
	if x != nil {
		return x.Worktrees
	}
	return nil
}

func (x *Actions) GetTabs() *TabsActions {
	if x != nil {
		return x.Tabs
	}
	return nil
}

func (x *Actions) GetAgents() *AgentsActions {
	if x != nil {
		return x.Agents
	}
	return nil
}

func (x *Actions) GetToolWindows() *ToolWindowsActions {
	if x != nil {
		return x.ToolWindows
	}
	return nil
}

func (x *Actions) GetUsage() *UsageActions {
	if x != nil {
		return x.Usage
	}
	return nil
}

func (x *Actions) GetNavigation() *NavigationActions {
	if x != nil {
		return x.Navigation
	}
	return nil
}

func (x *Actions) GetOverview() *OverviewActions {
	if x != nil {
		return x.Overview
	}
	return nil
}

func (x *Actions) GetRemoteEnvironments() *RemoteEnvironmentsActions {
	if x != nil {
		return x.RemoteEnvironments
	}
	return nil
}

func (x *Actions) GetTerminal() *TerminalActions {
	if x != nil {
		return x.Terminal
	}
	return nil
}

func (x *Actions) GetPanes() *PanesActions {
	if x != nil {
		return x.Panes
	}
	return nil
}

func (x *Actions) GetFileTrees() *FileTreesActions {
	if x != nil {
		return x.FileTrees
	}
	return nil
}

func (x *Actions) GetWindow() *WindowActions {
	if x != nil {
		return x.Window
	}
	return nil
}

func (x *Actions) GetCommit() *CommitActions {
	if x != nil {
		return x.Commit
	}
	return nil
}

func (x *Actions) GetShip() *ShipActions {
	if x != nil {
		return x.Ship
	}
	return nil
}

func (x *Actions) GetPullRequests() *PullRequestsActions {
	if x != nil {
		return x.PullRequests
	}
	return nil
}

func (x *Actions) GetDiff() *DiffActions {
	if x != nil {
		return x.Diff
	}
	return nil
}

func (x *Actions) GetReview() *ReviewActions {
	if x != nil {
		return x.Review
	}
	return nil
}

func (x *Actions) GetConcierge() *ConciergeActions {
	if x != nil {
		return x.Concierge
	}
	return nil
}

func (x *Actions) GetEditor() *EditorActions {
	if x != nil {
		return x.Editor
	}
	return nil
}

func (x *Actions) GetMarkdown() *MarkdownActions {
	if x != nil {
		return x.Markdown
	}
	return nil
}

type ActionUse struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	Shortcut      uint32                 `protobuf:"varint,1,opt,name=shortcut,proto3" json:"shortcut,omitempty"`
	Menu          uint32                 `protobuf:"varint,2,opt,name=menu,proto3" json:"menu,omitempty"`
	FindAction    uint32                 `protobuf:"varint,3,opt,name=find_action,json=findAction,proto3" json:"find_action,omitempty"`
	Click         uint32                 `protobuf:"varint,4,opt,name=click,proto3" json:"click,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *ActionUse) Reset() {
	*x = ActionUse{}
	mi := &file_bento_reports_v1_actions_proto_msgTypes[1]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *ActionUse) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*ActionUse) ProtoMessage() {}

func (x *ActionUse) ProtoReflect() protoreflect.Message {
	mi := &file_bento_reports_v1_actions_proto_msgTypes[1]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*ActionUse) Descriptor() ([]byte, []int) {
	return file_bento_reports_v1_actions_proto_rawDescGZIP(), []int{1}
}

func (x *ActionUse) GetShortcut() uint32 {
	if x != nil {
		return x.Shortcut
	}
	return 0
}

func (x *ActionUse) GetMenu() uint32 {
	if x != nil {
		return x.Menu
	}
	return 0
}

func (x *ActionUse) GetFindAction() uint32 {
	if x != nil {
		return x.FindAction
	}
	return 0
}

func (x *ActionUse) GetClick() uint32 {
	if x != nil {
		return x.Click
	}
	return 0
}

type SpacesActions struct {
	state                         protoimpl.MessageState `protogen:"open.v1"`
	NewSpace                      *ActionUse             `protobuf:"bytes,1,opt,name=new_space,json=newSpace,proto3" json:"new_space,omitempty"`
	SelectSpace1                  *ActionUse             `protobuf:"bytes,2,opt,name=select_space1,json=selectSpace1,proto3" json:"select_space1,omitempty"`
	SelectSpace2                  *ActionUse             `protobuf:"bytes,3,opt,name=select_space2,json=selectSpace2,proto3" json:"select_space2,omitempty"`
	SelectSpace3                  *ActionUse             `protobuf:"bytes,4,opt,name=select_space3,json=selectSpace3,proto3" json:"select_space3,omitempty"`
	SelectSpace4                  *ActionUse             `protobuf:"bytes,5,opt,name=select_space4,json=selectSpace4,proto3" json:"select_space4,omitempty"`
	SelectSpace5                  *ActionUse             `protobuf:"bytes,6,opt,name=select_space5,json=selectSpace5,proto3" json:"select_space5,omitempty"`
	SelectSpace6                  *ActionUse             `protobuf:"bytes,7,opt,name=select_space6,json=selectSpace6,proto3" json:"select_space6,omitempty"`
	SelectSpace7                  *ActionUse             `protobuf:"bytes,8,opt,name=select_space7,json=selectSpace7,proto3" json:"select_space7,omitempty"`
	SelectSpace8                  *ActionUse             `protobuf:"bytes,9,opt,name=select_space8,json=selectSpace8,proto3" json:"select_space8,omitempty"`
	SelectSpace9                  *ActionUse             `protobuf:"bytes,10,opt,name=select_space9,json=selectSpace9,proto3" json:"select_space9,omitempty"`
	NextSpace                     *ActionUse             `protobuf:"bytes,11,opt,name=next_space,json=nextSpace,proto3" json:"next_space,omitempty"`
	PreviousSpace                 *ActionUse             `protobuf:"bytes,12,opt,name=previous_space,json=previousSpace,proto3" json:"previous_space,omitempty"`
	RenameSpace                   *ActionUse             `protobuf:"bytes,13,opt,name=rename_space,json=renameSpace,proto3" json:"rename_space,omitempty"`
	MoveSpaceUp                   *ActionUse             `protobuf:"bytes,14,opt,name=move_space_up,json=moveSpaceUp,proto3" json:"move_space_up,omitempty"`
	MoveSpaceDown                 *ActionUse             `protobuf:"bytes,15,opt,name=move_space_down,json=moveSpaceDown,proto3" json:"move_space_down,omitempty"`
	SpaceSettings                 *ActionUse             `protobuf:"bytes,16,opt,name=space_settings,json=spaceSettings,proto3" json:"space_settings,omitempty"`
	SpaceSettingsFromSpacesWindow *ActionUse             `protobuf:"bytes,17,opt,name=space_settings_from_spaces_window,json=spaceSettingsFromSpacesWindow,proto3" json:"space_settings_from_spaces_window,omitempty"`
	AddRemote                     *ActionUse             `protobuf:"bytes,18,opt,name=add_remote,json=addRemote,proto3" json:"add_remote,omitempty"`
	DeleteSelected                *ActionUse             `protobuf:"bytes,19,opt,name=delete_selected,json=deleteSelected,proto3" json:"delete_selected,omitempty"`
	unknownFields                 protoimpl.UnknownFields
	sizeCache                     protoimpl.SizeCache
}

func (x *SpacesActions) Reset() {
	*x = SpacesActions{}
	mi := &file_bento_reports_v1_actions_proto_msgTypes[2]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *SpacesActions) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*SpacesActions) ProtoMessage() {}

func (x *SpacesActions) ProtoReflect() protoreflect.Message {
	mi := &file_bento_reports_v1_actions_proto_msgTypes[2]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*SpacesActions) Descriptor() ([]byte, []int) {
	return file_bento_reports_v1_actions_proto_rawDescGZIP(), []int{2}
}

func (x *SpacesActions) GetNewSpace() *ActionUse {
	if x != nil {
		return x.NewSpace
	}
	return nil
}

func (x *SpacesActions) GetSelectSpace1() *ActionUse {
	if x != nil {
		return x.SelectSpace1
	}
	return nil
}

func (x *SpacesActions) GetSelectSpace2() *ActionUse {
	if x != nil {
		return x.SelectSpace2
	}
	return nil
}

func (x *SpacesActions) GetSelectSpace3() *ActionUse {
	if x != nil {
		return x.SelectSpace3
	}
	return nil
}

func (x *SpacesActions) GetSelectSpace4() *ActionUse {
	if x != nil {
		return x.SelectSpace4
	}
	return nil
}

func (x *SpacesActions) GetSelectSpace5() *ActionUse {
	if x != nil {
		return x.SelectSpace5
	}
	return nil
}

func (x *SpacesActions) GetSelectSpace6() *ActionUse {
	if x != nil {
		return x.SelectSpace6
	}
	return nil
}

func (x *SpacesActions) GetSelectSpace7() *ActionUse {
	if x != nil {
		return x.SelectSpace7
	}
	return nil
}

func (x *SpacesActions) GetSelectSpace8() *ActionUse {
	if x != nil {
		return x.SelectSpace8
	}
	return nil
}

func (x *SpacesActions) GetSelectSpace9() *ActionUse {
	if x != nil {
		return x.SelectSpace9
	}
	return nil
}

func (x *SpacesActions) GetNextSpace() *ActionUse {
	if x != nil {
		return x.NextSpace
	}
	return nil
}

func (x *SpacesActions) GetPreviousSpace() *ActionUse {
	if x != nil {
		return x.PreviousSpace
	}
	return nil
}

func (x *SpacesActions) GetRenameSpace() *ActionUse {
	if x != nil {
		return x.RenameSpace
	}
	return nil
}

func (x *SpacesActions) GetMoveSpaceUp() *ActionUse {
	if x != nil {
		return x.MoveSpaceUp
	}
	return nil
}

func (x *SpacesActions) GetMoveSpaceDown() *ActionUse {
	if x != nil {
		return x.MoveSpaceDown
	}
	return nil
}

func (x *SpacesActions) GetSpaceSettings() *ActionUse {
	if x != nil {
		return x.SpaceSettings
	}
	return nil
}

func (x *SpacesActions) GetSpaceSettingsFromSpacesWindow() *ActionUse {
	if x != nil {
		return x.SpaceSettingsFromSpacesWindow
	}
	return nil
}

func (x *SpacesActions) GetAddRemote() *ActionUse {
	if x != nil {
		return x.AddRemote
	}
	return nil
}

func (x *SpacesActions) GetDeleteSelected() *ActionUse {
	if x != nil {
		return x.DeleteSelected
	}
	return nil
}

type WorktreesActions struct {
	state                                      protoimpl.MessageState `protogen:"open.v1"`
	NewWorktree                                *ActionUse             `protobuf:"bytes,1,opt,name=new_worktree,json=newWorktree,proto3" json:"new_worktree,omitempty"`
	StartWorkFromALink                         *ActionUse             `protobuf:"bytes,2,opt,name=start_work_from_a_link,json=startWorkFromALink,proto3" json:"start_work_from_a_link,omitempty"`
	OpenALinkInBento                           *ActionUse             `protobuf:"bytes,3,opt,name=open_a_link_in_bento,json=openALinkInBento,proto3" json:"open_a_link_in_bento,omitempty"`
	RemoveWorktree                             *ActionUse             `protobuf:"bytes,4,opt,name=remove_worktree,json=removeWorktree,proto3" json:"remove_worktree,omitempty"`
	RenameWorktree                             *ActionUse             `protobuf:"bytes,19,opt,name=rename_worktree,json=renameWorktree,proto3" json:"rename_worktree,omitempty"`
	MoveChangesToNewWorktree                   *ActionUse             `protobuf:"bytes,5,opt,name=move_changes_to_new_worktree,json=moveChangesToNewWorktree,proto3" json:"move_changes_to_new_worktree,omitempty"`
	CopyPath                                   *ActionUse             `protobuf:"bytes,6,opt,name=copy_path,json=copyPath,proto3" json:"copy_path,omitempty"`
	RunOrStop                                  *ActionUse             `protobuf:"bytes,7,opt,name=run_or_stop,json=runOrStop,proto3" json:"run_or_stop,omitempty"`
	UpdateFromMain                             *ActionUse             `protobuf:"bytes,15,opt,name=update_from_main,json=updateFromMain,proto3" json:"update_from_main,omitempty"`
	PullTheBranchFromOrigin                    *ActionUse             `protobuf:"bytes,11,opt,name=pull_the_branch_from_origin,json=pullTheBranchFromOrigin,proto3" json:"pull_the_branch_from_origin,omitempty"`
	MergeTheBranchIntoMain                     *ActionUse             `protobuf:"bytes,16,opt,name=merge_the_branch_into_main,json=mergeTheBranchIntoMain,proto3" json:"merge_the_branch_into_main,omitempty"`
	FetchMainFromOrigin                        *ActionUse             `protobuf:"bytes,12,opt,name=fetch_main_from_origin,json=fetchMainFromOrigin,proto3" json:"fetch_main_from_origin,omitempty"`
	BringMainFromTheRemoteEnvironmentToThisMac *ActionUse             `protobuf:"bytes,17,opt,name=bring_main_from_the_remote_environment_to_this_mac,json=bringMainFromTheRemoteEnvironmentToThisMac,proto3" json:"bring_main_from_the_remote_environment_to_this_mac,omitempty"`
	UseThisMacsMainOnTheRemoteEnvironment      *ActionUse             `protobuf:"bytes,18,opt,name=use_this_macs_main_on_the_remote_environment,json=useThisMacsMainOnTheRemoteEnvironment,proto3" json:"use_this_macs_main_on_the_remote_environment,omitempty"`
	RemoveWhenMerged                           *ActionUse             `protobuf:"bytes,13,opt,name=remove_when_merged,json=removeWhenMerged,proto3" json:"remove_when_merged,omitempty"`
	unknownFields                              protoimpl.UnknownFields
	sizeCache                                  protoimpl.SizeCache
}

func (x *WorktreesActions) Reset() {
	*x = WorktreesActions{}
	mi := &file_bento_reports_v1_actions_proto_msgTypes[3]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *WorktreesActions) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*WorktreesActions) ProtoMessage() {}

func (x *WorktreesActions) ProtoReflect() protoreflect.Message {
	mi := &file_bento_reports_v1_actions_proto_msgTypes[3]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*WorktreesActions) Descriptor() ([]byte, []int) {
	return file_bento_reports_v1_actions_proto_rawDescGZIP(), []int{3}
}

func (x *WorktreesActions) GetNewWorktree() *ActionUse {
	if x != nil {
		return x.NewWorktree
	}
	return nil
}

func (x *WorktreesActions) GetStartWorkFromALink() *ActionUse {
	if x != nil {
		return x.StartWorkFromALink
	}
	return nil
}

func (x *WorktreesActions) GetOpenALinkInBento() *ActionUse {
	if x != nil {
		return x.OpenALinkInBento
	}
	return nil
}

func (x *WorktreesActions) GetRemoveWorktree() *ActionUse {
	if x != nil {
		return x.RemoveWorktree
	}
	return nil
}

func (x *WorktreesActions) GetRenameWorktree() *ActionUse {
	if x != nil {
		return x.RenameWorktree
	}
	return nil
}

func (x *WorktreesActions) GetMoveChangesToNewWorktree() *ActionUse {
	if x != nil {
		return x.MoveChangesToNewWorktree
	}
	return nil
}

func (x *WorktreesActions) GetCopyPath() *ActionUse {
	if x != nil {
		return x.CopyPath
	}
	return nil
}

func (x *WorktreesActions) GetRunOrStop() *ActionUse {
	if x != nil {
		return x.RunOrStop
	}
	return nil
}

func (x *WorktreesActions) GetUpdateFromMain() *ActionUse {
	if x != nil {
		return x.UpdateFromMain
	}
	return nil
}

func (x *WorktreesActions) GetPullTheBranchFromOrigin() *ActionUse {
	if x != nil {
		return x.PullTheBranchFromOrigin
	}
	return nil
}

func (x *WorktreesActions) GetMergeTheBranchIntoMain() *ActionUse {
	if x != nil {
		return x.MergeTheBranchIntoMain
	}
	return nil
}

func (x *WorktreesActions) GetFetchMainFromOrigin() *ActionUse {
	if x != nil {
		return x.FetchMainFromOrigin
	}
	return nil
}

func (x *WorktreesActions) GetBringMainFromTheRemoteEnvironmentToThisMac() *ActionUse {
	if x != nil {
		return x.BringMainFromTheRemoteEnvironmentToThisMac
	}
	return nil
}

func (x *WorktreesActions) GetUseThisMacsMainOnTheRemoteEnvironment() *ActionUse {
	if x != nil {
		return x.UseThisMacsMainOnTheRemoteEnvironment
	}
	return nil
}

func (x *WorktreesActions) GetRemoveWhenMerged() *ActionUse {
	if x != nil {
		return x.RemoveWhenMerged
	}
	return nil
}

type TabsActions struct {
	state              protoimpl.MessageState `protogen:"open.v1"`
	NewTab             *ActionUse             `protobuf:"bytes,1,opt,name=new_tab,json=newTab,proto3" json:"new_tab,omitempty"`
	NewAgentTab        *ActionUse             `protobuf:"bytes,2,opt,name=new_agent_tab,json=newAgentTab,proto3" json:"new_agent_tab,omitempty"`
	NewShellTab        *ActionUse             `protobuf:"bytes,3,opt,name=new_shell_tab,json=newShellTab,proto3" json:"new_shell_tab,omitempty"`
	CloseTab           *ActionUse             `protobuf:"bytes,4,opt,name=close_tab,json=closeTab,proto3" json:"close_tab,omitempty"`
	CloseTabNow        *ActionUse             `protobuf:"bytes,5,opt,name=close_tab_now,json=closeTabNow,proto3" json:"close_tab_now,omitempty"`
	ReopenClosedTab    *ActionUse             `protobuf:"bytes,6,opt,name=reopen_closed_tab,json=reopenClosedTab,proto3" json:"reopen_closed_tab,omitempty"`
	UndoFromTheBalloon *ActionUse             `protobuf:"bytes,7,opt,name=undo_from_the_balloon,json=undoFromTheBalloon,proto3" json:"undo_from_the_balloon,omitempty"`
	CloseAllTabs       *ActionUse             `protobuf:"bytes,8,opt,name=close_all_tabs,json=closeAllTabs,proto3" json:"close_all_tabs,omitempty"`
	NextTab            *ActionUse             `protobuf:"bytes,9,opt,name=next_tab,json=nextTab,proto3" json:"next_tab,omitempty"`
	PreviousTab        *ActionUse             `protobuf:"bytes,10,opt,name=previous_tab,json=previousTab,proto3" json:"previous_tab,omitempty"`
	SelectTab1         *ActionUse             `protobuf:"bytes,11,opt,name=select_tab1,json=selectTab1,proto3" json:"select_tab1,omitempty"`
	SelectTab2         *ActionUse             `protobuf:"bytes,12,opt,name=select_tab2,json=selectTab2,proto3" json:"select_tab2,omitempty"`
	SelectTab3         *ActionUse             `protobuf:"bytes,13,opt,name=select_tab3,json=selectTab3,proto3" json:"select_tab3,omitempty"`
	SelectTab4         *ActionUse             `protobuf:"bytes,14,opt,name=select_tab4,json=selectTab4,proto3" json:"select_tab4,omitempty"`
	SelectTab5         *ActionUse             `protobuf:"bytes,15,opt,name=select_tab5,json=selectTab5,proto3" json:"select_tab5,omitempty"`
	SelectTab6         *ActionUse             `protobuf:"bytes,16,opt,name=select_tab6,json=selectTab6,proto3" json:"select_tab6,omitempty"`
	SelectTab7         *ActionUse             `protobuf:"bytes,17,opt,name=select_tab7,json=selectTab7,proto3" json:"select_tab7,omitempty"`
	SelectTab8         *ActionUse             `protobuf:"bytes,18,opt,name=select_tab8,json=selectTab8,proto3" json:"select_tab8,omitempty"`
	SelectTab9         *ActionUse             `protobuf:"bytes,19,opt,name=select_tab9,json=selectTab9,proto3" json:"select_tab9,omitempty"`
	RenameTab          *ActionUse             `protobuf:"bytes,20,opt,name=rename_tab,json=renameTab,proto3" json:"rename_tab,omitempty"`
	MoveTabLeft        *ActionUse             `protobuf:"bytes,21,opt,name=move_tab_left,json=moveTabLeft,proto3" json:"move_tab_left,omitempty"`
	MoveTabRight       *ActionUse             `protobuf:"bytes,22,opt,name=move_tab_right,json=moveTabRight,proto3" json:"move_tab_right,omitempty"`
	unknownFields      protoimpl.UnknownFields
	sizeCache          protoimpl.SizeCache
}

func (x *TabsActions) Reset() {
	*x = TabsActions{}
	mi := &file_bento_reports_v1_actions_proto_msgTypes[4]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *TabsActions) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*TabsActions) ProtoMessage() {}

func (x *TabsActions) ProtoReflect() protoreflect.Message {
	mi := &file_bento_reports_v1_actions_proto_msgTypes[4]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*TabsActions) Descriptor() ([]byte, []int) {
	return file_bento_reports_v1_actions_proto_rawDescGZIP(), []int{4}
}

func (x *TabsActions) GetNewTab() *ActionUse {
	if x != nil {
		return x.NewTab
	}
	return nil
}

func (x *TabsActions) GetNewAgentTab() *ActionUse {
	if x != nil {
		return x.NewAgentTab
	}
	return nil
}

func (x *TabsActions) GetNewShellTab() *ActionUse {
	if x != nil {
		return x.NewShellTab
	}
	return nil
}

func (x *TabsActions) GetCloseTab() *ActionUse {
	if x != nil {
		return x.CloseTab
	}
	return nil
}

func (x *TabsActions) GetCloseTabNow() *ActionUse {
	if x != nil {
		return x.CloseTabNow
	}
	return nil
}

func (x *TabsActions) GetReopenClosedTab() *ActionUse {
	if x != nil {
		return x.ReopenClosedTab
	}
	return nil
}

func (x *TabsActions) GetUndoFromTheBalloon() *ActionUse {
	if x != nil {
		return x.UndoFromTheBalloon
	}
	return nil
}

func (x *TabsActions) GetCloseAllTabs() *ActionUse {
	if x != nil {
		return x.CloseAllTabs
	}
	return nil
}

func (x *TabsActions) GetNextTab() *ActionUse {
	if x != nil {
		return x.NextTab
	}
	return nil
}

func (x *TabsActions) GetPreviousTab() *ActionUse {
	if x != nil {
		return x.PreviousTab
	}
	return nil
}

func (x *TabsActions) GetSelectTab1() *ActionUse {
	if x != nil {
		return x.SelectTab1
	}
	return nil
}

func (x *TabsActions) GetSelectTab2() *ActionUse {
	if x != nil {
		return x.SelectTab2
	}
	return nil
}

func (x *TabsActions) GetSelectTab3() *ActionUse {
	if x != nil {
		return x.SelectTab3
	}
	return nil
}

func (x *TabsActions) GetSelectTab4() *ActionUse {
	if x != nil {
		return x.SelectTab4
	}
	return nil
}

func (x *TabsActions) GetSelectTab5() *ActionUse {
	if x != nil {
		return x.SelectTab5
	}
	return nil
}

func (x *TabsActions) GetSelectTab6() *ActionUse {
	if x != nil {
		return x.SelectTab6
	}
	return nil
}

func (x *TabsActions) GetSelectTab7() *ActionUse {
	if x != nil {
		return x.SelectTab7
	}
	return nil
}

func (x *TabsActions) GetSelectTab8() *ActionUse {
	if x != nil {
		return x.SelectTab8
	}
	return nil
}

func (x *TabsActions) GetSelectTab9() *ActionUse {
	if x != nil {
		return x.SelectTab9
	}
	return nil
}

func (x *TabsActions) GetRenameTab() *ActionUse {
	if x != nil {
		return x.RenameTab
	}
	return nil
}

func (x *TabsActions) GetMoveTabLeft() *ActionUse {
	if x != nil {
		return x.MoveTabLeft
	}
	return nil
}

func (x *TabsActions) GetMoveTabRight() *ActionUse {
	if x != nil {
		return x.MoveTabRight
	}
	return nil
}

type AgentsActions struct {
	state                                  protoimpl.MessageState `protogen:"open.v1"`
	CloseAgent                             *ActionUse             `protobuf:"bytes,1,opt,name=close_agent,json=closeAgent,proto3" json:"close_agent,omitempty"`
	CloseAgentNow                          *ActionUse             `protobuf:"bytes,2,opt,name=close_agent_now,json=closeAgentNow,proto3" json:"close_agent_now,omitempty"`
	RenameAgent                            *ActionUse             `protobuf:"bytes,3,opt,name=rename_agent,json=renameAgent,proto3" json:"rename_agent,omitempty"`
	CopyPath                               *ActionUse             `protobuf:"bytes,4,opt,name=copy_path,json=copyPath,proto3" json:"copy_path,omitempty"`
	MarkAsUnread                           *ActionUse             `protobuf:"bytes,5,opt,name=mark_as_unread,json=markAsUnread,proto3" json:"mark_as_unread,omitempty"`
	PutAgentToSleep                        *ActionUse             `protobuf:"bytes,6,opt,name=put_agent_to_sleep,json=putAgentToSleep,proto3" json:"put_agent_to_sleep,omitempty"`
	WakeUpAgent                            *ActionUse             `protobuf:"bytes,7,opt,name=wake_up_agent,json=wakeUpAgent,proto3" json:"wake_up_agent,omitempty"`
	MoveToAccount                          *ActionUse             `protobuf:"bytes,8,opt,name=move_to_account,json=moveToAccount,proto3" json:"move_to_account,omitempty"`
	GetInfoOnThisAgent                     *ActionUse             `protobuf:"bytes,9,opt,name=get_info_on_this_agent,json=getInfoOnThisAgent,proto3" json:"get_info_on_this_agent,omitempty"`
	GetInfoOnThisWorktreesAgent            *ActionUse             `protobuf:"bytes,10,opt,name=get_info_on_this_worktrees_agent,json=getInfoOnThisWorktreesAgent,proto3" json:"get_info_on_this_worktrees_agent,omitempty"`
	RestartAgent                           *ActionUse             `protobuf:"bytes,11,opt,name=restart_agent,json=restartAgent,proto3" json:"restart_agent,omitempty"`
	RestartSelectedAgents                  *ActionUse             `protobuf:"bytes,12,opt,name=restart_selected_agents,json=restartSelectedAgents,proto3" json:"restart_selected_agents,omitempty"`
	RestartAgentInANewConversation         *ActionUse             `protobuf:"bytes,13,opt,name=restart_agent_in_a_new_conversation,json=restartAgentInANewConversation,proto3" json:"restart_agent_in_a_new_conversation,omitempty"`
	ForkConversation                       *ActionUse             `protobuf:"bytes,17,opt,name=fork_conversation,json=forkConversation,proto3" json:"fork_conversation,omitempty"`
	StartTheDockerEngineThatStopped        *ActionUse             `protobuf:"bytes,19,opt,name=start_the_docker_engine_that_stopped,json=startTheDockerEngineThatStopped,proto3" json:"start_the_docker_engine_that_stopped,omitempty"`
	DontStartTheDockerEngineThatStopped    *ActionUse             `protobuf:"bytes,20,opt,name=dont_start_the_docker_engine_that_stopped,json=dontStartTheDockerEngineThatStopped,proto3" json:"dont_start_the_docker_engine_that_stopped,omitempty"`
	OpenTheDockerEngineThatDidntStart      *ActionUse             `protobuf:"bytes,21,opt,name=open_the_docker_engine_that_didnt_start,json=openTheDockerEngineThatDidntStart,proto3" json:"open_the_docker_engine_that_didnt_start,omitempty"`
	InterruptTheAgentsThatWentOn           *ActionUse             `protobuf:"bytes,22,opt,name=interrupt_the_agents_that_went_on,json=interruptTheAgentsThatWentOn,proto3" json:"interrupt_the_agents_that_went_on,omitempty"`
	RestartTheDockerEngineThatDoesntAnswer *ActionUse             `protobuf:"bytes,24,opt,name=restart_the_docker_engine_that_doesnt_answer,json=restartTheDockerEngineThatDoesntAnswer,proto3" json:"restart_the_docker_engine_that_doesnt_answer,omitempty"`
	TryTheRemoteEnvironmentNotReachedAgain *ActionUse             `protobuf:"bytes,23,opt,name=try_the_remote_environment_not_reached_again,json=tryTheRemoteEnvironmentNotReachedAgain,proto3" json:"try_the_remote_environment_not_reached_again,omitempty"`
	MoveAgentToAnotherPlace                *ActionUse             `protobuf:"bytes,18,opt,name=move_agent_to_another_place,json=moveAgentToAnotherPlace,proto3" json:"move_agent_to_another_place,omitempty"`
	FilterAgents                           *ActionUse             `protobuf:"bytes,14,opt,name=filter_agents,json=filterAgents,proto3" json:"filter_agents,omitempty"`
	NextThatNeedsYou                       *ActionUse             `protobuf:"bytes,15,opt,name=next_that_needs_you,json=nextThatNeedsYou,proto3" json:"next_that_needs_you,omitempty"`
	PreviousThatNeedsYou                   *ActionUse             `protobuf:"bytes,16,opt,name=previous_that_needs_you,json=previousThatNeedsYou,proto3" json:"previous_that_needs_you,omitempty"`
	unknownFields                          protoimpl.UnknownFields
	sizeCache                              protoimpl.SizeCache
}

func (x *AgentsActions) Reset() {
	*x = AgentsActions{}
	mi := &file_bento_reports_v1_actions_proto_msgTypes[5]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *AgentsActions) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*AgentsActions) ProtoMessage() {}

func (x *AgentsActions) ProtoReflect() protoreflect.Message {
	mi := &file_bento_reports_v1_actions_proto_msgTypes[5]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*AgentsActions) Descriptor() ([]byte, []int) {
	return file_bento_reports_v1_actions_proto_rawDescGZIP(), []int{5}
}

func (x *AgentsActions) GetCloseAgent() *ActionUse {
	if x != nil {
		return x.CloseAgent
	}
	return nil
}

func (x *AgentsActions) GetCloseAgentNow() *ActionUse {
	if x != nil {
		return x.CloseAgentNow
	}
	return nil
}

func (x *AgentsActions) GetRenameAgent() *ActionUse {
	if x != nil {
		return x.RenameAgent
	}
	return nil
}

func (x *AgentsActions) GetCopyPath() *ActionUse {
	if x != nil {
		return x.CopyPath
	}
	return nil
}

func (x *AgentsActions) GetMarkAsUnread() *ActionUse {
	if x != nil {
		return x.MarkAsUnread
	}
	return nil
}

func (x *AgentsActions) GetPutAgentToSleep() *ActionUse {
	if x != nil {
		return x.PutAgentToSleep
	}
	return nil
}

func (x *AgentsActions) GetWakeUpAgent() *ActionUse {
	if x != nil {
		return x.WakeUpAgent
	}
	return nil
}

func (x *AgentsActions) GetMoveToAccount() *ActionUse {
	if x != nil {
		return x.MoveToAccount
	}
	return nil
}

func (x *AgentsActions) GetGetInfoOnThisAgent() *ActionUse {
	if x != nil {
		return x.GetInfoOnThisAgent
	}
	return nil
}

func (x *AgentsActions) GetGetInfoOnThisWorktreesAgent() *ActionUse {
	if x != nil {
		return x.GetInfoOnThisWorktreesAgent
	}
	return nil
}

func (x *AgentsActions) GetRestartAgent() *ActionUse {
	if x != nil {
		return x.RestartAgent
	}
	return nil
}

func (x *AgentsActions) GetRestartSelectedAgents() *ActionUse {
	if x != nil {
		return x.RestartSelectedAgents
	}
	return nil
}

func (x *AgentsActions) GetRestartAgentInANewConversation() *ActionUse {
	if x != nil {
		return x.RestartAgentInANewConversation
	}
	return nil
}

func (x *AgentsActions) GetForkConversation() *ActionUse {
	if x != nil {
		return x.ForkConversation
	}
	return nil
}

func (x *AgentsActions) GetStartTheDockerEngineThatStopped() *ActionUse {
	if x != nil {
		return x.StartTheDockerEngineThatStopped
	}
	return nil
}

func (x *AgentsActions) GetDontStartTheDockerEngineThatStopped() *ActionUse {
	if x != nil {
		return x.DontStartTheDockerEngineThatStopped
	}
	return nil
}

func (x *AgentsActions) GetOpenTheDockerEngineThatDidntStart() *ActionUse {
	if x != nil {
		return x.OpenTheDockerEngineThatDidntStart
	}
	return nil
}

func (x *AgentsActions) GetInterruptTheAgentsThatWentOn() *ActionUse {
	if x != nil {
		return x.InterruptTheAgentsThatWentOn
	}
	return nil
}

func (x *AgentsActions) GetRestartTheDockerEngineThatDoesntAnswer() *ActionUse {
	if x != nil {
		return x.RestartTheDockerEngineThatDoesntAnswer
	}
	return nil
}

func (x *AgentsActions) GetTryTheRemoteEnvironmentNotReachedAgain() *ActionUse {
	if x != nil {
		return x.TryTheRemoteEnvironmentNotReachedAgain
	}
	return nil
}

func (x *AgentsActions) GetMoveAgentToAnotherPlace() *ActionUse {
	if x != nil {
		return x.MoveAgentToAnotherPlace
	}
	return nil
}

func (x *AgentsActions) GetFilterAgents() *ActionUse {
	if x != nil {
		return x.FilterAgents
	}
	return nil
}

func (x *AgentsActions) GetNextThatNeedsYou() *ActionUse {
	if x != nil {
		return x.NextThatNeedsYou
	}
	return nil
}

func (x *AgentsActions) GetPreviousThatNeedsYou() *ActionUse {
	if x != nil {
		return x.PreviousThatNeedsYou
	}
	return nil
}

type ToolWindowsActions struct {
	state                protoimpl.MessageState `protogen:"open.v1"`
	SpacesToolWindow     *ActionUse             `protobuf:"bytes,1,opt,name=spaces_tool_window,json=spacesToolWindow,proto3" json:"spaces_tool_window,omitempty"`
	AgentsToolWindow     *ActionUse             `protobuf:"bytes,2,opt,name=agents_tool_window,json=agentsToolWindow,proto3" json:"agents_tool_window,omitempty"`
	WorktreeToolWindow   *ActionUse             `protobuf:"bytes,3,opt,name=worktree_tool_window,json=worktreeToolWindow,proto3" json:"worktree_tool_window,omitempty"`
	ComposeToolWindow    *ActionUse             `protobuf:"bytes,4,opt,name=compose_tool_window,json=composeToolWindow,proto3" json:"compose_tool_window,omitempty"`
	TerminalToolWindow   *ActionUse             `protobuf:"bytes,9,opt,name=terminal_tool_window,json=terminalToolWindow,proto3" json:"terminal_tool_window,omitempty"`
	FindToolWindow       *ActionUse             `protobuf:"bytes,10,opt,name=find_tool_window,json=findToolWindow,proto3" json:"find_tool_window,omitempty"`
	BranchToolWindow     *ActionUse             `protobuf:"bytes,14,opt,name=branch_tool_window,json=branchToolWindow,proto3" json:"branch_tool_window,omitempty"`
	BranchChanges        *ActionUse             `protobuf:"bytes,15,opt,name=branch_changes,json=branchChanges,proto3" json:"branch_changes,omitempty"`
	BranchHistory        *ActionUse             `protobuf:"bytes,16,opt,name=branch_history,json=branchHistory,proto3" json:"branch_history,omitempty"`
	Terminal             *ActionUse             `protobuf:"bytes,5,opt,name=terminal,proto3" json:"terminal,omitempty"`
	FocusActivePane      *ActionUse             `protobuf:"bytes,6,opt,name=focus_active_pane,json=focusActivePane,proto3" json:"focus_active_pane,omitempty"`
	HideActiveToolWindow *ActionUse             `protobuf:"bytes,7,opt,name=hide_active_tool_window,json=hideActiveToolWindow,proto3" json:"hide_active_tool_window,omitempty"`
	HideAllToolWindows   *ActionUse             `protobuf:"bytes,8,opt,name=hide_all_tool_windows,json=hideAllToolWindows,proto3" json:"hide_all_tool_windows,omitempty"`
	Resize               *ActionUse             `protobuf:"bytes,11,opt,name=resize,proto3" json:"resize,omitempty"`
	ResizeNarrower       *ActionUse             `protobuf:"bytes,12,opt,name=resize_narrower,json=resizeNarrower,proto3" json:"resize_narrower,omitempty"`
	ResizeWider          *ActionUse             `protobuf:"bytes,13,opt,name=resize_wider,json=resizeWider,proto3" json:"resize_wider,omitempty"`
	unknownFields        protoimpl.UnknownFields
	sizeCache            protoimpl.SizeCache
}

func (x *ToolWindowsActions) Reset() {
	*x = ToolWindowsActions{}
	mi := &file_bento_reports_v1_actions_proto_msgTypes[6]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *ToolWindowsActions) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*ToolWindowsActions) ProtoMessage() {}

func (x *ToolWindowsActions) ProtoReflect() protoreflect.Message {
	mi := &file_bento_reports_v1_actions_proto_msgTypes[6]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*ToolWindowsActions) Descriptor() ([]byte, []int) {
	return file_bento_reports_v1_actions_proto_rawDescGZIP(), []int{6}
}

func (x *ToolWindowsActions) GetSpacesToolWindow() *ActionUse {
	if x != nil {
		return x.SpacesToolWindow
	}
	return nil
}

func (x *ToolWindowsActions) GetAgentsToolWindow() *ActionUse {
	if x != nil {
		return x.AgentsToolWindow
	}
	return nil
}

func (x *ToolWindowsActions) GetWorktreeToolWindow() *ActionUse {
	if x != nil {
		return x.WorktreeToolWindow
	}
	return nil
}

func (x *ToolWindowsActions) GetComposeToolWindow() *ActionUse {
	if x != nil {
		return x.ComposeToolWindow
	}
	return nil
}

func (x *ToolWindowsActions) GetTerminalToolWindow() *ActionUse {
	if x != nil {
		return x.TerminalToolWindow
	}
	return nil
}

func (x *ToolWindowsActions) GetFindToolWindow() *ActionUse {
	if x != nil {
		return x.FindToolWindow
	}
	return nil
}

func (x *ToolWindowsActions) GetBranchToolWindow() *ActionUse {
	if x != nil {
		return x.BranchToolWindow
	}
	return nil
}

func (x *ToolWindowsActions) GetBranchChanges() *ActionUse {
	if x != nil {
		return x.BranchChanges
	}
	return nil
}

func (x *ToolWindowsActions) GetBranchHistory() *ActionUse {
	if x != nil {
		return x.BranchHistory
	}
	return nil
}

func (x *ToolWindowsActions) GetTerminal() *ActionUse {
	if x != nil {
		return x.Terminal
	}
	return nil
}

func (x *ToolWindowsActions) GetFocusActivePane() *ActionUse {
	if x != nil {
		return x.FocusActivePane
	}
	return nil
}

func (x *ToolWindowsActions) GetHideActiveToolWindow() *ActionUse {
	if x != nil {
		return x.HideActiveToolWindow
	}
	return nil
}

func (x *ToolWindowsActions) GetHideAllToolWindows() *ActionUse {
	if x != nil {
		return x.HideAllToolWindows
	}
	return nil
}

func (x *ToolWindowsActions) GetResize() *ActionUse {
	if x != nil {
		return x.Resize
	}
	return nil
}

func (x *ToolWindowsActions) GetResizeNarrower() *ActionUse {
	if x != nil {
		return x.ResizeNarrower
	}
	return nil
}

func (x *ToolWindowsActions) GetResizeWider() *ActionUse {
	if x != nil {
		return x.ResizeWider
	}
	return nil
}

type UsageActions struct {
	state                 protoimpl.MessageState `protogen:"open.v1"`
	OpenUsage             *ActionUse             `protobuf:"bytes,1,opt,name=open_usage,json=openUsage,proto3" json:"open_usage,omitempty"`
	BudgetForAWhile       *ActionUse             `protobuf:"bytes,2,opt,name=budget_for_a_while,json=budgetForAWhile,proto3" json:"budget_for_a_while,omitempty"`
	EndTheBudgetForAWhile *ActionUse             `protobuf:"bytes,3,opt,name=end_the_budget_for_a_while,json=endTheBudgetForAWhile,proto3" json:"end_the_budget_for_a_while,omitempty"`
	unknownFields         protoimpl.UnknownFields
	sizeCache             protoimpl.SizeCache
}

func (x *UsageActions) Reset() {
	*x = UsageActions{}
	mi := &file_bento_reports_v1_actions_proto_msgTypes[7]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *UsageActions) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*UsageActions) ProtoMessage() {}

func (x *UsageActions) ProtoReflect() protoreflect.Message {
	mi := &file_bento_reports_v1_actions_proto_msgTypes[7]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*UsageActions) Descriptor() ([]byte, []int) {
	return file_bento_reports_v1_actions_proto_rawDescGZIP(), []int{7}
}

func (x *UsageActions) GetOpenUsage() *ActionUse {
	if x != nil {
		return x.OpenUsage
	}
	return nil
}

func (x *UsageActions) GetBudgetForAWhile() *ActionUse {
	if x != nil {
		return x.BudgetForAWhile
	}
	return nil
}

func (x *UsageActions) GetEndTheBudgetForAWhile() *ActionUse {
	if x != nil {
		return x.EndTheBudgetForAWhile
	}
	return nil
}

type NavigationActions struct {
	state                             protoimpl.MessageState `protogen:"open.v1"`
	Back                              *ActionUse             `protobuf:"bytes,1,opt,name=back,proto3" json:"back,omitempty"`
	Forward                           *ActionUse             `protobuf:"bytes,2,opt,name=forward,proto3" json:"forward,omitempty"`
	Switcher                          *ActionUse             `protobuf:"bytes,3,opt,name=switcher,proto3" json:"switcher,omitempty"`
	SwitcherBackward                  *ActionUse             `protobuf:"bytes,17,opt,name=switcher_backward,json=switcherBackward,proto3" json:"switcher_backward,omitempty"`
	RecentTabs                        *ActionUse             `protobuf:"bytes,4,opt,name=recent_tabs,json=recentTabs,proto3" json:"recent_tabs,omitempty"`
	Overview                          *ActionUse             `protobuf:"bytes,5,opt,name=overview,proto3" json:"overview,omitempty"`
	Notifications                     *ActionUse             `protobuf:"bytes,6,opt,name=notifications,proto3" json:"notifications,omitempty"`
	MuteOrUnmuteNotifications         *ActionUse             `protobuf:"bytes,7,opt,name=mute_or_unmute_notifications,json=muteOrUnmuteNotifications,proto3" json:"mute_or_unmute_notifications,omitempty"`
	DismissAllNotifications           *ActionUse             `protobuf:"bytes,8,opt,name=dismiss_all_notifications,json=dismissAllNotifications,proto3" json:"dismiss_all_notifications,omitempty"`
	GoToTheNewestBalloon              *ActionUse             `protobuf:"bytes,23,opt,name=go_to_the_newest_balloon,json=goToTheNewestBalloon,proto3" json:"go_to_the_newest_balloon,omitempty"`
	ShowContextMenu                   *ActionUse             `protobuf:"bytes,24,opt,name=show_context_menu,json=showContextMenu,proto3" json:"show_context_menu,omitempty"`
	ShowContextMenuWithTheMenuKey     *ActionUse             `protobuf:"bytes,25,opt,name=show_context_menu_with_the_menu_key,json=showContextMenuWithTheMenuKey,proto3" json:"show_context_menu_with_the_menu_key,omitempty"`
	ShowCpuUse                        *ActionUse             `protobuf:"bytes,9,opt,name=show_cpu_use,json=showCpuUse,proto3" json:"show_cpu_use,omitempty"`
	Sandboxes                         *ActionUse             `protobuf:"bytes,10,opt,name=sandboxes,proto3" json:"sandboxes,omitempty"`
	RemoteEnvironments                *ActionUse             `protobuf:"bytes,16,opt,name=remote_environments,json=remoteEnvironments,proto3" json:"remote_environments,omitempty"`
	RemovedWorktrees                  *ActionUse             `protobuf:"bytes,26,opt,name=removed_worktrees,json=removedWorktrees,proto3" json:"removed_worktrees,omitempty"`
	LastPane                          *ActionUse             `protobuf:"bytes,11,opt,name=last_pane,json=lastPane,proto3" json:"last_pane,omitempty"`
	SearchEverywhere                  *ActionUse             `protobuf:"bytes,12,opt,name=search_everywhere,json=searchEverywhere,proto3" json:"search_everywhere,omitempty"`
	FindAction                        *ActionUse             `protobuf:"bytes,13,opt,name=find_action,json=findAction,proto3" json:"find_action,omitempty"`
	KeyboardShortcuts                 *ActionUse             `protobuf:"bytes,18,opt,name=keyboard_shortcuts,json=keyboardShortcuts,proto3" json:"keyboard_shortcuts,omitempty"`
	KeyboardShortcutsWithTheSecondKey *ActionUse             `protobuf:"bytes,27,opt,name=keyboard_shortcuts_with_the_second_key,json=keyboardShortcutsWithTheSecondKey,proto3" json:"keyboard_shortcuts_with_the_second_key,omitempty"`
	Ports                             *ActionUse             `protobuf:"bytes,20,opt,name=ports,proto3" json:"ports,omitempty"`
	ShareFeedback                     *ActionUse             `protobuf:"bytes,28,opt,name=share_feedback,json=shareFeedback,proto3" json:"share_feedback,omitempty"`
	WhatsNew                          *ActionUse             `protobuf:"bytes,31,opt,name=whats_new,json=whatsNew,proto3" json:"whats_new,omitempty"`
	BentoDocs                         *ActionUse             `protobuf:"bytes,32,opt,name=bento_docs,json=bentoDocs,proto3" json:"bento_docs,omitempty"`
	InstallTheBentoCommand            *ActionUse             `protobuf:"bytes,33,opt,name=install_the_bento_command,json=installTheBentoCommand,proto3" json:"install_the_bento_command,omitempty"`
	WriteFeedbackOnGithub             *ActionUse             `protobuf:"bytes,30,opt,name=write_feedback_on_github,json=writeFeedbackOnGithub,proto3" json:"write_feedback_on_github,omitempty"`
	Settings                          *ActionUse             `protobuf:"bytes,14,opt,name=settings,proto3" json:"settings,omitempty"`
	CycleAppearance                   *ActionUse             `protobuf:"bytes,15,opt,name=cycle_appearance,json=cycleAppearance,proto3" json:"cycle_appearance,omitempty"`
	KeepThisMacAwakeWhileAgentsWork   *ActionUse             `protobuf:"bytes,34,opt,name=keep_this_mac_awake_while_agents_work,json=keepThisMacAwakeWhileAgentsWork,proto3" json:"keep_this_mac_awake_while_agents_work,omitempty"`
	SecureKeyboardEntry               *ActionUse             `protobuf:"bytes,21,opt,name=secure_keyboard_entry,json=secureKeyboardEntry,proto3" json:"secure_keyboard_entry,omitempty"`
	TurnOffSecureInputNow             *ActionUse             `protobuf:"bytes,22,opt,name=turn_off_secure_input_now,json=turnOffSecureInputNow,proto3" json:"turn_off_secure_input_now,omitempty"`
	StarBentoOnGithub                 *ActionUse             `protobuf:"bytes,29,opt,name=star_bento_on_github,json=starBentoOnGithub,proto3" json:"star_bento_on_github,omitempty"`
	unknownFields                     protoimpl.UnknownFields
	sizeCache                         protoimpl.SizeCache
}

func (x *NavigationActions) Reset() {
	*x = NavigationActions{}
	mi := &file_bento_reports_v1_actions_proto_msgTypes[8]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *NavigationActions) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*NavigationActions) ProtoMessage() {}

func (x *NavigationActions) ProtoReflect() protoreflect.Message {
	mi := &file_bento_reports_v1_actions_proto_msgTypes[8]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*NavigationActions) Descriptor() ([]byte, []int) {
	return file_bento_reports_v1_actions_proto_rawDescGZIP(), []int{8}
}

func (x *NavigationActions) GetBack() *ActionUse {
	if x != nil {
		return x.Back
	}
	return nil
}

func (x *NavigationActions) GetForward() *ActionUse {
	if x != nil {
		return x.Forward
	}
	return nil
}

func (x *NavigationActions) GetSwitcher() *ActionUse {
	if x != nil {
		return x.Switcher
	}
	return nil
}

func (x *NavigationActions) GetSwitcherBackward() *ActionUse {
	if x != nil {
		return x.SwitcherBackward
	}
	return nil
}

func (x *NavigationActions) GetRecentTabs() *ActionUse {
	if x != nil {
		return x.RecentTabs
	}
	return nil
}

func (x *NavigationActions) GetOverview() *ActionUse {
	if x != nil {
		return x.Overview
	}
	return nil
}

func (x *NavigationActions) GetNotifications() *ActionUse {
	if x != nil {
		return x.Notifications
	}
	return nil
}

func (x *NavigationActions) GetMuteOrUnmuteNotifications() *ActionUse {
	if x != nil {
		return x.MuteOrUnmuteNotifications
	}
	return nil
}

func (x *NavigationActions) GetDismissAllNotifications() *ActionUse {
	if x != nil {
		return x.DismissAllNotifications
	}
	return nil
}

func (x *NavigationActions) GetGoToTheNewestBalloon() *ActionUse {
	if x != nil {
		return x.GoToTheNewestBalloon
	}
	return nil
}

func (x *NavigationActions) GetShowContextMenu() *ActionUse {
	if x != nil {
		return x.ShowContextMenu
	}
	return nil
}

func (x *NavigationActions) GetShowContextMenuWithTheMenuKey() *ActionUse {
	if x != nil {
		return x.ShowContextMenuWithTheMenuKey
	}
	return nil
}

func (x *NavigationActions) GetShowCpuUse() *ActionUse {
	if x != nil {
		return x.ShowCpuUse
	}
	return nil
}

func (x *NavigationActions) GetSandboxes() *ActionUse {
	if x != nil {
		return x.Sandboxes
	}
	return nil
}

func (x *NavigationActions) GetRemoteEnvironments() *ActionUse {
	if x != nil {
		return x.RemoteEnvironments
	}
	return nil
}

func (x *NavigationActions) GetRemovedWorktrees() *ActionUse {
	if x != nil {
		return x.RemovedWorktrees
	}
	return nil
}

func (x *NavigationActions) GetLastPane() *ActionUse {
	if x != nil {
		return x.LastPane
	}
	return nil
}

func (x *NavigationActions) GetSearchEverywhere() *ActionUse {
	if x != nil {
		return x.SearchEverywhere
	}
	return nil
}

func (x *NavigationActions) GetFindAction() *ActionUse {
	if x != nil {
		return x.FindAction
	}
	return nil
}

func (x *NavigationActions) GetKeyboardShortcuts() *ActionUse {
	if x != nil {
		return x.KeyboardShortcuts
	}
	return nil
}

func (x *NavigationActions) GetKeyboardShortcutsWithTheSecondKey() *ActionUse {
	if x != nil {
		return x.KeyboardShortcutsWithTheSecondKey
	}
	return nil
}

func (x *NavigationActions) GetPorts() *ActionUse {
	if x != nil {
		return x.Ports
	}
	return nil
}

func (x *NavigationActions) GetShareFeedback() *ActionUse {
	if x != nil {
		return x.ShareFeedback
	}
	return nil
}

func (x *NavigationActions) GetWhatsNew() *ActionUse {
	if x != nil {
		return x.WhatsNew
	}
	return nil
}

func (x *NavigationActions) GetBentoDocs() *ActionUse {
	if x != nil {
		return x.BentoDocs
	}
	return nil
}

func (x *NavigationActions) GetInstallTheBentoCommand() *ActionUse {
	if x != nil {
		return x.InstallTheBentoCommand
	}
	return nil
}

func (x *NavigationActions) GetWriteFeedbackOnGithub() *ActionUse {
	if x != nil {
		return x.WriteFeedbackOnGithub
	}
	return nil
}

func (x *NavigationActions) GetSettings() *ActionUse {
	if x != nil {
		return x.Settings
	}
	return nil
}

func (x *NavigationActions) GetCycleAppearance() *ActionUse {
	if x != nil {
		return x.CycleAppearance
	}
	return nil
}

func (x *NavigationActions) GetKeepThisMacAwakeWhileAgentsWork() *ActionUse {
	if x != nil {
		return x.KeepThisMacAwakeWhileAgentsWork
	}
	return nil
}

func (x *NavigationActions) GetSecureKeyboardEntry() *ActionUse {
	if x != nil {
		return x.SecureKeyboardEntry
	}
	return nil
}

func (x *NavigationActions) GetTurnOffSecureInputNow() *ActionUse {
	if x != nil {
		return x.TurnOffSecureInputNow
	}
	return nil
}

func (x *NavigationActions) GetStarBentoOnGithub() *ActionUse {
	if x != nil {
		return x.StarBentoOnGithub
	}
	return nil
}

type OverviewActions struct {
	state                     protoimpl.MessageState `protogen:"open.v1"`
	OpenTheCard               *ActionUse             `protobuf:"bytes,1,opt,name=open_the_card,json=openTheCard,proto3" json:"open_the_card,omitempty"`
	BackToBoard               *ActionUse             `protobuf:"bytes,2,opt,name=back_to_board,json=backToBoard,proto3" json:"back_to_board,omitempty"`
	PutTheCardsDown           *ActionUse             `protobuf:"bytes,3,opt,name=put_the_cards_down,json=putTheCardsDown,proto3" json:"put_the_cards_down,omitempty"`
	OpenItsTab                *ActionUse             `protobuf:"bytes,4,opt,name=open_its_tab,json=openItsTab,proto3" json:"open_its_tab,omitempty"`
	HideOrShowOnTheBoard      *ActionUse             `protobuf:"bytes,5,opt,name=hide_or_show_on_the_board,json=hideOrShowOnTheBoard,proto3" json:"hide_or_show_on_the_board,omitempty"`
	CloseAgent                *ActionUse             `protobuf:"bytes,6,opt,name=close_agent,json=closeAgent,proto3" json:"close_agent,omitempty"`
	NextCard                  *ActionUse             `protobuf:"bytes,7,opt,name=next_card,json=nextCard,proto3" json:"next_card,omitempty"`
	PreviousCard              *ActionUse             `protobuf:"bytes,8,opt,name=previous_card,json=previousCard,proto3" json:"previous_card,omitempty"`
	NextCardWithPrefixKey     *ActionUse             `protobuf:"bytes,9,opt,name=next_card_with_prefix_key,json=nextCardWithPrefixKey,proto3" json:"next_card_with_prefix_key,omitempty"`
	PreviousCardWithPrefixKey *ActionUse             `protobuf:"bytes,10,opt,name=previous_card_with_prefix_key,json=previousCardWithPrefixKey,proto3" json:"previous_card_with_prefix_key,omitempty"`
	Done                      *ActionUse             `protobuf:"bytes,11,opt,name=done,proto3" json:"done,omitempty"`
	DoneWithAllFinished       *ActionUse             `protobuf:"bytes,12,opt,name=done_with_all_finished,json=doneWithAllFinished,proto3" json:"done_with_all_finished,omitempty"`
	ResumeAll                 *ActionUse             `protobuf:"bytes,13,opt,name=resume_all,json=resumeAll,proto3" json:"resume_all,omitempty"`
	QuickLook                 *ActionUse             `protobuf:"bytes,14,opt,name=quick_look,json=quickLook,proto3" json:"quick_look,omitempty"`
	PinOrUnpinTheBalloon      *ActionUse             `protobuf:"bytes,15,opt,name=pin_or_unpin_the_balloon,json=pinOrUnpinTheBalloon,proto3" json:"pin_or_unpin_the_balloon,omitempty"`
	Recent                    *ActionUse             `protobuf:"bytes,16,opt,name=recent,proto3" json:"recent,omitempty"`
	Undo                      *ActionUse             `protobuf:"bytes,17,opt,name=undo,proto3" json:"undo,omitempty"`
	Find                      *ActionUse             `protobuf:"bytes,18,opt,name=find,proto3" json:"find,omitempty"`
	ZoomIn                    *ActionUse             `protobuf:"bytes,19,opt,name=zoom_in,json=zoomIn,proto3" json:"zoom_in,omitempty"`
	ZoomOut                   *ActionUse             `protobuf:"bytes,20,opt,name=zoom_out,json=zoomOut,proto3" json:"zoom_out,omitempty"`
	ActualSize                *ActionUse             `protobuf:"bytes,21,opt,name=actual_size,json=actualSize,proto3" json:"actual_size,omitempty"`
	NextViewOfTheCard         *ActionUse             `protobuf:"bytes,22,opt,name=next_view_of_the_card,json=nextViewOfTheCard,proto3" json:"next_view_of_the_card,omitempty"`
	unknownFields             protoimpl.UnknownFields
	sizeCache                 protoimpl.SizeCache
}

func (x *OverviewActions) Reset() {
	*x = OverviewActions{}
	mi := &file_bento_reports_v1_actions_proto_msgTypes[9]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *OverviewActions) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*OverviewActions) ProtoMessage() {}

func (x *OverviewActions) ProtoReflect() protoreflect.Message {
	mi := &file_bento_reports_v1_actions_proto_msgTypes[9]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*OverviewActions) Descriptor() ([]byte, []int) {
	return file_bento_reports_v1_actions_proto_rawDescGZIP(), []int{9}
}

func (x *OverviewActions) GetOpenTheCard() *ActionUse {
	if x != nil {
		return x.OpenTheCard
	}
	return nil
}

func (x *OverviewActions) GetBackToBoard() *ActionUse {
	if x != nil {
		return x.BackToBoard
	}
	return nil
}

func (x *OverviewActions) GetPutTheCardsDown() *ActionUse {
	if x != nil {
		return x.PutTheCardsDown
	}
	return nil
}

func (x *OverviewActions) GetOpenItsTab() *ActionUse {
	if x != nil {
		return x.OpenItsTab
	}
	return nil
}

func (x *OverviewActions) GetHideOrShowOnTheBoard() *ActionUse {
	if x != nil {
		return x.HideOrShowOnTheBoard
	}
	return nil
}

func (x *OverviewActions) GetCloseAgent() *ActionUse {
	if x != nil {
		return x.CloseAgent
	}
	return nil
}

func (x *OverviewActions) GetNextCard() *ActionUse {
	if x != nil {
		return x.NextCard
	}
	return nil
}

func (x *OverviewActions) GetPreviousCard() *ActionUse {
	if x != nil {
		return x.PreviousCard
	}
	return nil
}

func (x *OverviewActions) GetNextCardWithPrefixKey() *ActionUse {
	if x != nil {
		return x.NextCardWithPrefixKey
	}
	return nil
}

func (x *OverviewActions) GetPreviousCardWithPrefixKey() *ActionUse {
	if x != nil {
		return x.PreviousCardWithPrefixKey
	}
	return nil
}

func (x *OverviewActions) GetDone() *ActionUse {
	if x != nil {
		return x.Done
	}
	return nil
}

func (x *OverviewActions) GetDoneWithAllFinished() *ActionUse {
	if x != nil {
		return x.DoneWithAllFinished
	}
	return nil
}

func (x *OverviewActions) GetResumeAll() *ActionUse {
	if x != nil {
		return x.ResumeAll
	}
	return nil
}

func (x *OverviewActions) GetQuickLook() *ActionUse {
	if x != nil {
		return x.QuickLook
	}
	return nil
}

func (x *OverviewActions) GetPinOrUnpinTheBalloon() *ActionUse {
	if x != nil {
		return x.PinOrUnpinTheBalloon
	}
	return nil
}

func (x *OverviewActions) GetRecent() *ActionUse {
	if x != nil {
		return x.Recent
	}
	return nil
}

func (x *OverviewActions) GetUndo() *ActionUse {
	if x != nil {
		return x.Undo
	}
	return nil
}

func (x *OverviewActions) GetFind() *ActionUse {
	if x != nil {
		return x.Find
	}
	return nil
}

func (x *OverviewActions) GetZoomIn() *ActionUse {
	if x != nil {
		return x.ZoomIn
	}
	return nil
}

func (x *OverviewActions) GetZoomOut() *ActionUse {
	if x != nil {
		return x.ZoomOut
	}
	return nil
}

func (x *OverviewActions) GetActualSize() *ActionUse {
	if x != nil {
		return x.ActualSize
	}
	return nil
}

func (x *OverviewActions) GetNextViewOfTheCard() *ActionUse {
	if x != nil {
		return x.NextViewOfTheCard
	}
	return nil
}

type RemoteEnvironmentsActions struct {
	state                                           protoimpl.MessageState `protogen:"open.v1"`
	AddARemoteEnvironment                           *ActionUse             `protobuf:"bytes,1,opt,name=add_a_remote_environment,json=addARemoteEnvironment,proto3" json:"add_a_remote_environment,omitempty"`
	RemoveThisRemoteEnvironmentFromBento            *ActionUse             `protobuf:"bytes,2,opt,name=remove_this_remote_environment_from_bento,json=removeThisRemoteEnvironmentFromBento,proto3" json:"remove_this_remote_environment_from_bento,omitempty"`
	UpdateBentosServerInThisRemoteEnvironment       *ActionUse             `protobuf:"bytes,3,opt,name=update_bentos_server_in_this_remote_environment,json=updateBentosServerInThisRemoteEnvironment,proto3" json:"update_bentos_server_in_this_remote_environment,omitempty"`
	UpdateBentosServerInEveryRemoteEnvironment      *ActionUse             `protobuf:"bytes,7,opt,name=update_bentos_server_in_every_remote_environment,json=updateBentosServerInEveryRemoteEnvironment,proto3" json:"update_bentos_server_in_every_remote_environment,omitempty"`
	ChangeThisRemoteEnvironmentsFolderForSourceCode *ActionUse             `protobuf:"bytes,4,opt,name=change_this_remote_environments_folder_for_source_code,json=changeThisRemoteEnvironmentsFolderForSourceCode,proto3" json:"change_this_remote_environments_folder_for_source_code,omitempty"`
	RemoveBentosServerFromThisRemoteEnvironment     *ActionUse             `protobuf:"bytes,5,opt,name=remove_bentos_server_from_this_remote_environment,json=removeBentosServerFromThisRemoteEnvironment,proto3" json:"remove_bentos_server_from_this_remote_environment,omitempty"`
	ShowThisRemoteEnvironmentsConversations         *ActionUse             `protobuf:"bytes,6,opt,name=show_this_remote_environments_conversations,json=showThisRemoteEnvironmentsConversations,proto3" json:"show_this_remote_environments_conversations,omitempty"`
	unknownFields                                   protoimpl.UnknownFields
	sizeCache                                       protoimpl.SizeCache
}

func (x *RemoteEnvironmentsActions) Reset() {
	*x = RemoteEnvironmentsActions{}
	mi := &file_bento_reports_v1_actions_proto_msgTypes[10]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *RemoteEnvironmentsActions) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*RemoteEnvironmentsActions) ProtoMessage() {}

func (x *RemoteEnvironmentsActions) ProtoReflect() protoreflect.Message {
	mi := &file_bento_reports_v1_actions_proto_msgTypes[10]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*RemoteEnvironmentsActions) Descriptor() ([]byte, []int) {
	return file_bento_reports_v1_actions_proto_rawDescGZIP(), []int{10}
}

func (x *RemoteEnvironmentsActions) GetAddARemoteEnvironment() *ActionUse {
	if x != nil {
		return x.AddARemoteEnvironment
	}
	return nil
}

func (x *RemoteEnvironmentsActions) GetRemoveThisRemoteEnvironmentFromBento() *ActionUse {
	if x != nil {
		return x.RemoveThisRemoteEnvironmentFromBento
	}
	return nil
}

func (x *RemoteEnvironmentsActions) GetUpdateBentosServerInThisRemoteEnvironment() *ActionUse {
	if x != nil {
		return x.UpdateBentosServerInThisRemoteEnvironment
	}
	return nil
}

func (x *RemoteEnvironmentsActions) GetUpdateBentosServerInEveryRemoteEnvironment() *ActionUse {
	if x != nil {
		return x.UpdateBentosServerInEveryRemoteEnvironment
	}
	return nil
}

func (x *RemoteEnvironmentsActions) GetChangeThisRemoteEnvironmentsFolderForSourceCode() *ActionUse {
	if x != nil {
		return x.ChangeThisRemoteEnvironmentsFolderForSourceCode
	}
	return nil
}

func (x *RemoteEnvironmentsActions) GetRemoveBentosServerFromThisRemoteEnvironment() *ActionUse {
	if x != nil {
		return x.RemoveBentosServerFromThisRemoteEnvironment
	}
	return nil
}

func (x *RemoteEnvironmentsActions) GetShowThisRemoteEnvironmentsConversations() *ActionUse {
	if x != nil {
		return x.ShowThisRemoteEnvironmentsConversations
	}
	return nil
}

type TerminalActions struct {
	state                                    protoimpl.MessageState `protogen:"open.v1"`
	ClearBuffer                              *ActionUse             `protobuf:"bytes,1,opt,name=clear_buffer,json=clearBuffer,proto3" json:"clear_buffer,omitempty"`
	Find                                     *ActionUse             `protobuf:"bytes,2,opt,name=find,proto3" json:"find,omitempty"`
	PressTheBarsMainButton                   *ActionUse             `protobuf:"bytes,3,opt,name=press_the_bars_main_button,json=pressTheBarsMainButton,proto3" json:"press_the_bars_main_button,omitempty"`
	AnswerThePermissionPromptWithTheKeyboard *ActionUse             `protobuf:"bytes,4,opt,name=answer_the_permission_prompt_with_the_keyboard,json=answerThePermissionPromptWithTheKeyboard,proto3" json:"answer_the_permission_prompt_with_the_keyboard,omitempty"`
	IncreaseFontSize                         *ActionUse             `protobuf:"bytes,5,opt,name=increase_font_size,json=increaseFontSize,proto3" json:"increase_font_size,omitempty"`
	DecreaseFontSize                         *ActionUse             `protobuf:"bytes,6,opt,name=decrease_font_size,json=decreaseFontSize,proto3" json:"decrease_font_size,omitempty"`
	ResetFontSize                            *ActionUse             `protobuf:"bytes,7,opt,name=reset_font_size,json=resetFontSize,proto3" json:"reset_font_size,omitempty"`
	unknownFields                            protoimpl.UnknownFields
	sizeCache                                protoimpl.SizeCache
}

func (x *TerminalActions) Reset() {
	*x = TerminalActions{}
	mi := &file_bento_reports_v1_actions_proto_msgTypes[11]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *TerminalActions) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*TerminalActions) ProtoMessage() {}

func (x *TerminalActions) ProtoReflect() protoreflect.Message {
	mi := &file_bento_reports_v1_actions_proto_msgTypes[11]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*TerminalActions) Descriptor() ([]byte, []int) {
	return file_bento_reports_v1_actions_proto_rawDescGZIP(), []int{11}
}

func (x *TerminalActions) GetClearBuffer() *ActionUse {
	if x != nil {
		return x.ClearBuffer
	}
	return nil
}

func (x *TerminalActions) GetFind() *ActionUse {
	if x != nil {
		return x.Find
	}
	return nil
}

func (x *TerminalActions) GetPressTheBarsMainButton() *ActionUse {
	if x != nil {
		return x.PressTheBarsMainButton
	}
	return nil
}

func (x *TerminalActions) GetAnswerThePermissionPromptWithTheKeyboard() *ActionUse {
	if x != nil {
		return x.AnswerThePermissionPromptWithTheKeyboard
	}
	return nil
}

func (x *TerminalActions) GetIncreaseFontSize() *ActionUse {
	if x != nil {
		return x.IncreaseFontSize
	}
	return nil
}

func (x *TerminalActions) GetDecreaseFontSize() *ActionUse {
	if x != nil {
		return x.DecreaseFontSize
	}
	return nil
}

func (x *TerminalActions) GetResetFontSize() *ActionUse {
	if x != nil {
		return x.ResetFontSize
	}
	return nil
}

type PanesActions struct {
	state               protoimpl.MessageState `protogen:"open.v1"`
	FindInPane          *ActionUse             `protobuf:"bytes,1,opt,name=find_in_pane,json=findInPane,proto3" json:"find_in_pane,omitempty"`
	SplitPane           *ActionUse             `protobuf:"bytes,11,opt,name=split_pane,json=splitPane,proto3" json:"split_pane,omitempty"`
	SplitRight          *ActionUse             `protobuf:"bytes,2,opt,name=split_right,json=splitRight,proto3" json:"split_right,omitempty"`
	SplitDown           *ActionUse             `protobuf:"bytes,3,opt,name=split_down,json=splitDown,proto3" json:"split_down,omitempty"`
	FocusPaneOnTheLeft  *ActionUse             `protobuf:"bytes,4,opt,name=focus_pane_on_the_left,json=focusPaneOnTheLeft,proto3" json:"focus_pane_on_the_left,omitempty"`
	FocusPaneOnTheRight *ActionUse             `protobuf:"bytes,5,opt,name=focus_pane_on_the_right,json=focusPaneOnTheRight,proto3" json:"focus_pane_on_the_right,omitempty"`
	FocusPaneAbove      *ActionUse             `protobuf:"bytes,6,opt,name=focus_pane_above,json=focusPaneAbove,proto3" json:"focus_pane_above,omitempty"`
	FocusPaneBelow      *ActionUse             `protobuf:"bytes,7,opt,name=focus_pane_below,json=focusPaneBelow,proto3" json:"focus_pane_below,omitempty"`
	NextPane            *ActionUse             `protobuf:"bytes,8,opt,name=next_pane,json=nextPane,proto3" json:"next_pane,omitempty"`
	ZoomPane            *ActionUse             `protobuf:"bytes,9,opt,name=zoom_pane,json=zoomPane,proto3" json:"zoom_pane,omitempty"`
	ClosePane           *ActionUse             `protobuf:"bytes,10,opt,name=close_pane,json=closePane,proto3" json:"close_pane,omitempty"`
	unknownFields       protoimpl.UnknownFields
	sizeCache           protoimpl.SizeCache
}

func (x *PanesActions) Reset() {
	*x = PanesActions{}
	mi := &file_bento_reports_v1_actions_proto_msgTypes[12]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *PanesActions) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*PanesActions) ProtoMessage() {}

func (x *PanesActions) ProtoReflect() protoreflect.Message {
	mi := &file_bento_reports_v1_actions_proto_msgTypes[12]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*PanesActions) Descriptor() ([]byte, []int) {
	return file_bento_reports_v1_actions_proto_rawDescGZIP(), []int{12}
}

func (x *PanesActions) GetFindInPane() *ActionUse {
	if x != nil {
		return x.FindInPane
	}
	return nil
}

func (x *PanesActions) GetSplitPane() *ActionUse {
	if x != nil {
		return x.SplitPane
	}
	return nil
}

func (x *PanesActions) GetSplitRight() *ActionUse {
	if x != nil {
		return x.SplitRight
	}
	return nil
}

func (x *PanesActions) GetSplitDown() *ActionUse {
	if x != nil {
		return x.SplitDown
	}
	return nil
}

func (x *PanesActions) GetFocusPaneOnTheLeft() *ActionUse {
	if x != nil {
		return x.FocusPaneOnTheLeft
	}
	return nil
}

func (x *PanesActions) GetFocusPaneOnTheRight() *ActionUse {
	if x != nil {
		return x.FocusPaneOnTheRight
	}
	return nil
}

func (x *PanesActions) GetFocusPaneAbove() *ActionUse {
	if x != nil {
		return x.FocusPaneAbove
	}
	return nil
}

func (x *PanesActions) GetFocusPaneBelow() *ActionUse {
	if x != nil {
		return x.FocusPaneBelow
	}
	return nil
}

func (x *PanesActions) GetNextPane() *ActionUse {
	if x != nil {
		return x.NextPane
	}
	return nil
}

func (x *PanesActions) GetZoomPane() *ActionUse {
	if x != nil {
		return x.ZoomPane
	}
	return nil
}

func (x *PanesActions) GetClosePane() *ActionUse {
	if x != nil {
		return x.ClosePane
	}
	return nil
}

type FileTreesActions struct {
	state            protoimpl.MessageState `protogen:"open.v1"`
	FilterFiles      *ActionUse             `protobuf:"bytes,1,opt,name=filter_files,json=filterFiles,proto3" json:"filter_files,omitempty"`
	SelectOpenedFile *ActionUse             `protobuf:"bytes,2,opt,name=select_opened_file,json=selectOpenedFile,proto3" json:"select_opened_file,omitempty"`
	NewFile          *ActionUse             `protobuf:"bytes,3,opt,name=new_file,json=newFile,proto3" json:"new_file,omitempty"`
	PasteFiles       *ActionUse             `protobuf:"bytes,4,opt,name=paste_files,json=pasteFiles,proto3" json:"paste_files,omitempty"`
	Rename           *ActionUse             `protobuf:"bytes,5,opt,name=rename,proto3" json:"rename,omitempty"`
	Delete           *ActionUse             `protobuf:"bytes,6,opt,name=delete,proto3" json:"delete,omitempty"`
	MoveToTrash      *ActionUse             `protobuf:"bytes,7,opt,name=move_to_trash,json=moveToTrash,proto3" json:"move_to_trash,omitempty"`
	Cut              *ActionUse             `protobuf:"bytes,8,opt,name=cut,proto3" json:"cut,omitempty"`
	Copy             *ActionUse             `protobuf:"bytes,9,opt,name=copy,proto3" json:"copy,omitempty"`
	MoveHere         *ActionUse             `protobuf:"bytes,10,opt,name=move_here,json=moveHere,proto3" json:"move_here,omitempty"`
	Duplicate        *ActionUse             `protobuf:"bytes,11,opt,name=duplicate,proto3" json:"duplicate,omitempty"`
	unknownFields    protoimpl.UnknownFields
	sizeCache        protoimpl.SizeCache
}

func (x *FileTreesActions) Reset() {
	*x = FileTreesActions{}
	mi := &file_bento_reports_v1_actions_proto_msgTypes[13]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *FileTreesActions) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*FileTreesActions) ProtoMessage() {}

func (x *FileTreesActions) ProtoReflect() protoreflect.Message {
	mi := &file_bento_reports_v1_actions_proto_msgTypes[13]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*FileTreesActions) Descriptor() ([]byte, []int) {
	return file_bento_reports_v1_actions_proto_rawDescGZIP(), []int{13}
}

func (x *FileTreesActions) GetFilterFiles() *ActionUse {
	if x != nil {
		return x.FilterFiles
	}
	return nil
}

func (x *FileTreesActions) GetSelectOpenedFile() *ActionUse {
	if x != nil {
		return x.SelectOpenedFile
	}
	return nil
}

func (x *FileTreesActions) GetNewFile() *ActionUse {
	if x != nil {
		return x.NewFile
	}
	return nil
}

func (x *FileTreesActions) GetPasteFiles() *ActionUse {
	if x != nil {
		return x.PasteFiles
	}
	return nil
}

func (x *FileTreesActions) GetRename() *ActionUse {
	if x != nil {
		return x.Rename
	}
	return nil
}

func (x *FileTreesActions) GetDelete() *ActionUse {
	if x != nil {
		return x.Delete
	}
	return nil
}

func (x *FileTreesActions) GetMoveToTrash() *ActionUse {
	if x != nil {
		return x.MoveToTrash
	}
	return nil
}

func (x *FileTreesActions) GetCut() *ActionUse {
	if x != nil {
		return x.Cut
	}
	return nil
}

func (x *FileTreesActions) GetCopy() *ActionUse {
	if x != nil {
		return x.Copy
	}
	return nil
}

func (x *FileTreesActions) GetMoveHere() *ActionUse {
	if x != nil {
		return x.MoveHere
	}
	return nil
}

func (x *FileTreesActions) GetDuplicate() *ActionUse {
	if x != nil {
		return x.Duplicate
	}
	return nil
}

type WindowActions struct {
	state              protoimpl.MessageState `protogen:"open.v1"`
	ZoomInterfaceIn    *ActionUse             `protobuf:"bytes,1,opt,name=zoom_interface_in,json=zoomInterfaceIn,proto3" json:"zoom_interface_in,omitempty"`
	ZoomInterfaceOut   *ActionUse             `protobuf:"bytes,2,opt,name=zoom_interface_out,json=zoomInterfaceOut,proto3" json:"zoom_interface_out,omitempty"`
	ResetInterfaceZoom *ActionUse             `protobuf:"bytes,3,opt,name=reset_interface_zoom,json=resetInterfaceZoom,proto3" json:"reset_interface_zoom,omitempty"`
	unknownFields      protoimpl.UnknownFields
	sizeCache          protoimpl.SizeCache
}

func (x *WindowActions) Reset() {
	*x = WindowActions{}
	mi := &file_bento_reports_v1_actions_proto_msgTypes[14]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *WindowActions) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*WindowActions) ProtoMessage() {}

func (x *WindowActions) ProtoReflect() protoreflect.Message {
	mi := &file_bento_reports_v1_actions_proto_msgTypes[14]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*WindowActions) Descriptor() ([]byte, []int) {
	return file_bento_reports_v1_actions_proto_rawDescGZIP(), []int{14}
}

func (x *WindowActions) GetZoomInterfaceIn() *ActionUse {
	if x != nil {
		return x.ZoomInterfaceIn
	}
	return nil
}

func (x *WindowActions) GetZoomInterfaceOut() *ActionUse {
	if x != nil {
		return x.ZoomInterfaceOut
	}
	return nil
}

func (x *WindowActions) GetResetInterfaceZoom() *ActionUse {
	if x != nil {
		return x.ResetInterfaceZoom
	}
	return nil
}

type CommitActions struct {
	state             protoimpl.MessageState `protogen:"open.v1"`
	CommitToolWindow  *ActionUse             `protobuf:"bytes,1,opt,name=commit_tool_window,json=commitToolWindow,proto3" json:"commit_tool_window,omitempty"`
	GoToCommitMessage *ActionUse             `protobuf:"bytes,2,opt,name=go_to_commit_message,json=goToCommitMessage,proto3" json:"go_to_commit_message,omitempty"`
	Push              *ActionUse             `protobuf:"bytes,3,opt,name=push,proto3" json:"push,omitempty"`
	Commit            *ActionUse             `protobuf:"bytes,4,opt,name=commit,proto3" json:"commit,omitempty"`
	CommitAndPush     *ActionUse             `protobuf:"bytes,5,opt,name=commit_and_push,json=commitAndPush,proto3" json:"commit_and_push,omitempty"`
	ShowDiff          *ActionUse             `protobuf:"bytes,6,opt,name=show_diff,json=showDiff,proto3" json:"show_diff,omitempty"`
	Rollback          *ActionUse             `protobuf:"bytes,7,opt,name=rollback,proto3" json:"rollback,omitempty"`
	DeleteFiles       *ActionUse             `protobuf:"bytes,8,opt,name=delete_files,json=deleteFiles,proto3" json:"delete_files,omitempty"`
	IncludeInCommit   *ActionUse             `protobuf:"bytes,9,opt,name=include_in_commit,json=includeInCommit,proto3" json:"include_in_commit,omitempty"`
	AddToGit          *ActionUse             `protobuf:"bytes,10,opt,name=add_to_git,json=addToGit,proto3" json:"add_to_git,omitempty"`
	KeepOnDisk        *ActionUse             `protobuf:"bytes,11,opt,name=keep_on_disk,json=keepOnDisk,proto3" json:"keep_on_disk,omitempty"`
	AddToGitignore    *ActionUse             `protobuf:"bytes,12,opt,name=add_to_gitignore,json=addToGitignore,proto3" json:"add_to_gitignore,omitempty"`
	IgnoreForMe       *ActionUse             `protobuf:"bytes,13,opt,name=ignore_for_me,json=ignoreForMe,proto3" json:"ignore_for_me,omitempty"`
	ExpandAll         *ActionUse             `protobuf:"bytes,14,opt,name=expand_all,json=expandAll,proto3" json:"expand_all,omitempty"`
	CollapseAll       *ActionUse             `protobuf:"bytes,15,opt,name=collapse_all,json=collapseAll,proto3" json:"collapse_all,omitempty"`
	Refresh           *ActionUse             `protobuf:"bytes,16,opt,name=refresh,proto3" json:"refresh,omitempty"`
	unknownFields     protoimpl.UnknownFields
	sizeCache         protoimpl.SizeCache
}

func (x *CommitActions) Reset() {
	*x = CommitActions{}
	mi := &file_bento_reports_v1_actions_proto_msgTypes[15]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *CommitActions) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*CommitActions) ProtoMessage() {}

func (x *CommitActions) ProtoReflect() protoreflect.Message {
	mi := &file_bento_reports_v1_actions_proto_msgTypes[15]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*CommitActions) Descriptor() ([]byte, []int) {
	return file_bento_reports_v1_actions_proto_rawDescGZIP(), []int{15}
}

func (x *CommitActions) GetCommitToolWindow() *ActionUse {
	if x != nil {
		return x.CommitToolWindow
	}
	return nil
}

func (x *CommitActions) GetGoToCommitMessage() *ActionUse {
	if x != nil {
		return x.GoToCommitMessage
	}
	return nil
}

func (x *CommitActions) GetPush() *ActionUse {
	if x != nil {
		return x.Push
	}
	return nil
}

func (x *CommitActions) GetCommit() *ActionUse {
	if x != nil {
		return x.Commit
	}
	return nil
}

func (x *CommitActions) GetCommitAndPush() *ActionUse {
	if x != nil {
		return x.CommitAndPush
	}
	return nil
}

func (x *CommitActions) GetShowDiff() *ActionUse {
	if x != nil {
		return x.ShowDiff
	}
	return nil
}

func (x *CommitActions) GetRollback() *ActionUse {
	if x != nil {
		return x.Rollback
	}
	return nil
}

func (x *CommitActions) GetDeleteFiles() *ActionUse {
	if x != nil {
		return x.DeleteFiles
	}
	return nil
}

func (x *CommitActions) GetIncludeInCommit() *ActionUse {
	if x != nil {
		return x.IncludeInCommit
	}
	return nil
}

func (x *CommitActions) GetAddToGit() *ActionUse {
	if x != nil {
		return x.AddToGit
	}
	return nil
}

func (x *CommitActions) GetKeepOnDisk() *ActionUse {
	if x != nil {
		return x.KeepOnDisk
	}
	return nil
}

func (x *CommitActions) GetAddToGitignore() *ActionUse {
	if x != nil {
		return x.AddToGitignore
	}
	return nil
}

func (x *CommitActions) GetIgnoreForMe() *ActionUse {
	if x != nil {
		return x.IgnoreForMe
	}
	return nil
}

func (x *CommitActions) GetExpandAll() *ActionUse {
	if x != nil {
		return x.ExpandAll
	}
	return nil
}

func (x *CommitActions) GetCollapseAll() *ActionUse {
	if x != nil {
		return x.CollapseAll
	}
	return nil
}

func (x *CommitActions) GetRefresh() *ActionUse {
	if x != nil {
		return x.Refresh
	}
	return nil
}

type ShipActions struct {
	state                  protoimpl.MessageState `protogen:"open.v1"`
	ShipApprove            *ActionUse             `protobuf:"bytes,1,opt,name=ship_approve,json=shipApprove,proto3" json:"ship_approve,omitempty"`
	ShipSendNotesToAgent   *ActionUse             `protobuf:"bytes,2,opt,name=ship_send_notes_to_agent,json=shipSendNotesToAgent,proto3" json:"ship_send_notes_to_agent,omitempty"`
	ShipSendBackToTheAgent *ActionUse             `protobuf:"bytes,3,opt,name=ship_send_back_to_the_agent,json=shipSendBackToTheAgent,proto3" json:"ship_send_back_to_the_agent,omitempty"`
	ShipNextView           *ActionUse             `protobuf:"bytes,4,opt,name=ship_next_view,json=shipNextView,proto3" json:"ship_next_view,omitempty"`
	ShipNextStep           *ActionUse             `protobuf:"bytes,5,opt,name=ship_next_step,json=shipNextStep,proto3" json:"ship_next_step,omitempty"`
	ShipPreviousStep       *ActionUse             `protobuf:"bytes,6,opt,name=ship_previous_step,json=shipPreviousStep,proto3" json:"ship_previous_step,omitempty"`
	Ship                   *ActionUse             `protobuf:"bytes,7,opt,name=ship,proto3" json:"ship,omitempty"`
	AskTheAgentToShip      *ActionUse             `protobuf:"bytes,8,opt,name=ask_the_agent_to_ship,json=askTheAgentToShip,proto3" json:"ask_the_agent_to_ship,omitempty"`
	ShipShow               *ActionUse             `protobuf:"bytes,9,opt,name=ship_show,json=shipShow,proto3" json:"ship_show,omitempty"`
	ShipRewordCommit       *ActionUse             `protobuf:"bytes,10,opt,name=ship_reword_commit,json=shipRewordCommit,proto3" json:"ship_reword_commit,omitempty"`
	ShipUndoCommit         *ActionUse             `protobuf:"bytes,11,opt,name=ship_undo_commit,json=shipUndoCommit,proto3" json:"ship_undo_commit,omitempty"`
	unknownFields          protoimpl.UnknownFields
	sizeCache              protoimpl.SizeCache
}

func (x *ShipActions) Reset() {
	*x = ShipActions{}
	mi := &file_bento_reports_v1_actions_proto_msgTypes[16]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *ShipActions) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*ShipActions) ProtoMessage() {}

func (x *ShipActions) ProtoReflect() protoreflect.Message {
	mi := &file_bento_reports_v1_actions_proto_msgTypes[16]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*ShipActions) Descriptor() ([]byte, []int) {
	return file_bento_reports_v1_actions_proto_rawDescGZIP(), []int{16}
}

func (x *ShipActions) GetShipApprove() *ActionUse {
	if x != nil {
		return x.ShipApprove
	}
	return nil
}

func (x *ShipActions) GetShipSendNotesToAgent() *ActionUse {
	if x != nil {
		return x.ShipSendNotesToAgent
	}
	return nil
}

func (x *ShipActions) GetShipSendBackToTheAgent() *ActionUse {
	if x != nil {
		return x.ShipSendBackToTheAgent
	}
	return nil
}

func (x *ShipActions) GetShipNextView() *ActionUse {
	if x != nil {
		return x.ShipNextView
	}
	return nil
}

func (x *ShipActions) GetShipNextStep() *ActionUse {
	if x != nil {
		return x.ShipNextStep
	}
	return nil
}

func (x *ShipActions) GetShipPreviousStep() *ActionUse {
	if x != nil {
		return x.ShipPreviousStep
	}
	return nil
}

func (x *ShipActions) GetShip() *ActionUse {
	if x != nil {
		return x.Ship
	}
	return nil
}

func (x *ShipActions) GetAskTheAgentToShip() *ActionUse {
	if x != nil {
		return x.AskTheAgentToShip
	}
	return nil
}

func (x *ShipActions) GetShipShow() *ActionUse {
	if x != nil {
		return x.ShipShow
	}
	return nil
}

func (x *ShipActions) GetShipRewordCommit() *ActionUse {
	if x != nil {
		return x.ShipRewordCommit
	}
	return nil
}

func (x *ShipActions) GetShipUndoCommit() *ActionUse {
	if x != nil {
		return x.ShipUndoCommit
	}
	return nil
}

type PullRequestsActions struct {
	state                       protoimpl.MessageState `protogen:"open.v1"`
	DeleteFiles                 *ActionUse             `protobuf:"bytes,1,opt,name=delete_files,json=deleteFiles,proto3" json:"delete_files,omitempty"`
	PullRequestsToolWindow      *ActionUse             `protobuf:"bytes,2,opt,name=pull_requests_tool_window,json=pullRequestsToolWindow,proto3" json:"pull_requests_tool_window,omitempty"`
	CreatePullRequest           *ActionUse             `protobuf:"bytes,3,opt,name=create_pull_request,json=createPullRequest,proto3" json:"create_pull_request,omitempty"`
	RefreshPullRequests         *ActionUse             `protobuf:"bytes,4,opt,name=refresh_pull_requests,json=refreshPullRequests,proto3" json:"refresh_pull_requests,omitempty"`
	OpenOnGithubOrGitlab        *ActionUse             `protobuf:"bytes,5,opt,name=open_on_github_or_gitlab,json=openOnGithubOrGitlab,proto3" json:"open_on_github_or_gitlab,omitempty"`
	OpenPullRequestConversation *ActionUse             `protobuf:"bytes,6,opt,name=open_pull_request_conversation,json=openPullRequestConversation,proto3" json:"open_pull_request_conversation,omitempty"`
	SendPullRequestToAgent      *ActionUse             `protobuf:"bytes,7,opt,name=send_pull_request_to_agent,json=sendPullRequestToAgent,proto3" json:"send_pull_request_to_agent,omitempty"`
	ConvertToDraft              *ActionUse             `protobuf:"bytes,8,opt,name=convert_to_draft,json=convertToDraft,proto3" json:"convert_to_draft,omitempty"`
	ReadyForReview              *ActionUse             `protobuf:"bytes,9,opt,name=ready_for_review,json=readyForReview,proto3" json:"ready_for_review,omitempty"`
	ReRequestReview             *ActionUse             `protobuf:"bytes,10,opt,name=re_request_review,json=reRequestReview,proto3" json:"re_request_review,omitempty"`
	ClosePullRequest            *ActionUse             `protobuf:"bytes,11,opt,name=close_pull_request,json=closePullRequest,proto3" json:"close_pull_request,omitempty"`
	ReopenPullRequest           *ActionUse             `protobuf:"bytes,12,opt,name=reopen_pull_request,json=reopenPullRequest,proto3" json:"reopen_pull_request,omitempty"`
	EditPullRequest             *ActionUse             `protobuf:"bytes,13,opt,name=edit_pull_request,json=editPullRequest,proto3" json:"edit_pull_request,omitempty"`
	ReRunFailedJobs             *ActionUse             `protobuf:"bytes,14,opt,name=re_run_failed_jobs,json=reRunFailedJobs,proto3" json:"re_run_failed_jobs,omitempty"`
	RunWorkflow                 *ActionUse             `protobuf:"bytes,15,opt,name=run_workflow,json=runWorkflow,proto3" json:"run_workflow,omitempty"`
	HideChangedLines            *ActionUse             `protobuf:"bytes,20,opt,name=hide_changed_lines,json=hideChangedLines,proto3" json:"hide_changed_lines,omitempty"`
	ShowChangedLines            *ActionUse             `protobuf:"bytes,21,opt,name=show_changed_lines,json=showChangedLines,proto3" json:"show_changed_lines,omitempty"`
	NewIssue                    *ActionUse             `protobuf:"bytes,16,opt,name=new_issue,json=newIssue,proto3" json:"new_issue,omitempty"`
	CloseIssue                  *ActionUse             `protobuf:"bytes,17,opt,name=close_issue,json=closeIssue,proto3" json:"close_issue,omitempty"`
	ReopenIssue                 *ActionUse             `protobuf:"bytes,18,opt,name=reopen_issue,json=reopenIssue,proto3" json:"reopen_issue,omitempty"`
	EditIssue                   *ActionUse             `protobuf:"bytes,19,opt,name=edit_issue,json=editIssue,proto3" json:"edit_issue,omitempty"`
	unknownFields               protoimpl.UnknownFields
	sizeCache                   protoimpl.SizeCache
}

func (x *PullRequestsActions) Reset() {
	*x = PullRequestsActions{}
	mi := &file_bento_reports_v1_actions_proto_msgTypes[17]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *PullRequestsActions) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*PullRequestsActions) ProtoMessage() {}

func (x *PullRequestsActions) ProtoReflect() protoreflect.Message {
	mi := &file_bento_reports_v1_actions_proto_msgTypes[17]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*PullRequestsActions) Descriptor() ([]byte, []int) {
	return file_bento_reports_v1_actions_proto_rawDescGZIP(), []int{17}
}

func (x *PullRequestsActions) GetDeleteFiles() *ActionUse {
	if x != nil {
		return x.DeleteFiles
	}
	return nil
}

func (x *PullRequestsActions) GetPullRequestsToolWindow() *ActionUse {
	if x != nil {
		return x.PullRequestsToolWindow
	}
	return nil
}

func (x *PullRequestsActions) GetCreatePullRequest() *ActionUse {
	if x != nil {
		return x.CreatePullRequest
	}
	return nil
}

func (x *PullRequestsActions) GetRefreshPullRequests() *ActionUse {
	if x != nil {
		return x.RefreshPullRequests
	}
	return nil
}

func (x *PullRequestsActions) GetOpenOnGithubOrGitlab() *ActionUse {
	if x != nil {
		return x.OpenOnGithubOrGitlab
	}
	return nil
}

func (x *PullRequestsActions) GetOpenPullRequestConversation() *ActionUse {
	if x != nil {
		return x.OpenPullRequestConversation
	}
	return nil
}

func (x *PullRequestsActions) GetSendPullRequestToAgent() *ActionUse {
	if x != nil {
		return x.SendPullRequestToAgent
	}
	return nil
}

func (x *PullRequestsActions) GetConvertToDraft() *ActionUse {
	if x != nil {
		return x.ConvertToDraft
	}
	return nil
}

func (x *PullRequestsActions) GetReadyForReview() *ActionUse {
	if x != nil {
		return x.ReadyForReview
	}
	return nil
}

func (x *PullRequestsActions) GetReRequestReview() *ActionUse {
	if x != nil {
		return x.ReRequestReview
	}
	return nil
}

func (x *PullRequestsActions) GetClosePullRequest() *ActionUse {
	if x != nil {
		return x.ClosePullRequest
	}
	return nil
}

func (x *PullRequestsActions) GetReopenPullRequest() *ActionUse {
	if x != nil {
		return x.ReopenPullRequest
	}
	return nil
}

func (x *PullRequestsActions) GetEditPullRequest() *ActionUse {
	if x != nil {
		return x.EditPullRequest
	}
	return nil
}

func (x *PullRequestsActions) GetReRunFailedJobs() *ActionUse {
	if x != nil {
		return x.ReRunFailedJobs
	}
	return nil
}

func (x *PullRequestsActions) GetRunWorkflow() *ActionUse {
	if x != nil {
		return x.RunWorkflow
	}
	return nil
}

func (x *PullRequestsActions) GetHideChangedLines() *ActionUse {
	if x != nil {
		return x.HideChangedLines
	}
	return nil
}

func (x *PullRequestsActions) GetShowChangedLines() *ActionUse {
	if x != nil {
		return x.ShowChangedLines
	}
	return nil
}

func (x *PullRequestsActions) GetNewIssue() *ActionUse {
	if x != nil {
		return x.NewIssue
	}
	return nil
}

func (x *PullRequestsActions) GetCloseIssue() *ActionUse {
	if x != nil {
		return x.CloseIssue
	}
	return nil
}

func (x *PullRequestsActions) GetReopenIssue() *ActionUse {
	if x != nil {
		return x.ReopenIssue
	}
	return nil
}

func (x *PullRequestsActions) GetEditIssue() *ActionUse {
	if x != nil {
		return x.EditIssue
	}
	return nil
}

type DiffActions struct {
	state                   protoimpl.MessageState `protogen:"open.v1"`
	NextChange              *ActionUse             `protobuf:"bytes,1,opt,name=next_change,json=nextChange,proto3" json:"next_change,omitempty"`
	PreviousChange          *ActionUse             `protobuf:"bytes,2,opt,name=previous_change,json=previousChange,proto3" json:"previous_change,omitempty"`
	NextFile                *ActionUse             `protobuf:"bytes,3,opt,name=next_file,json=nextFile,proto3" json:"next_file,omitempty"`
	PreviousFile            *ActionUse             `protobuf:"bytes,4,opt,name=previous_file,json=previousFile,proto3" json:"previous_file,omitempty"`
	UnifiedOrSideBySide     *ActionUse             `protobuf:"bytes,5,opt,name=unified_or_side_by_side,json=unifiedOrSideBySide,proto3" json:"unified_or_side_by_side,omitempty"`
	ExpandAllUnchangedLines *ActionUse             `protobuf:"bytes,6,opt,name=expand_all_unchanged_lines,json=expandAllUnchangedLines,proto3" json:"expand_all_unchanged_lines,omitempty"`
	NextUnseenChange        *ActionUse             `protobuf:"bytes,7,opt,name=next_unseen_change,json=nextUnseenChange,proto3" json:"next_unseen_change,omitempty"`
	PreviousUnseenChange    *ActionUse             `protobuf:"bytes,8,opt,name=previous_unseen_change,json=previousUnseenChange,proto3" json:"previous_unseen_change,omitempty"`
	CommentOnLines          *ActionUse             `protobuf:"bytes,9,opt,name=comment_on_lines,json=commentOnLines,proto3" json:"comment_on_lines,omitempty"`
	RollbackChanges         *ActionUse             `protobuf:"bytes,10,opt,name=rollback_changes,json=rollbackChanges,proto3" json:"rollback_changes,omitempty"`
	CompareTwoCommits       *ActionUse             `protobuf:"bytes,11,opt,name=compare_two_commits,json=compareTwoCommits,proto3" json:"compare_two_commits,omitempty"`
	ShowAllCommits          *ActionUse             `protobuf:"bytes,12,opt,name=show_all_commits,json=showAllCommits,proto3" json:"show_all_commits,omitempty"`
	IncreaseFontSize        *ActionUse             `protobuf:"bytes,13,opt,name=increase_font_size,json=increaseFontSize,proto3" json:"increase_font_size,omitempty"`
	DecreaseFontSize        *ActionUse             `protobuf:"bytes,14,opt,name=decrease_font_size,json=decreaseFontSize,proto3" json:"decrease_font_size,omitempty"`
	ResetFontSize           *ActionUse             `protobuf:"bytes,15,opt,name=reset_font_size,json=resetFontSize,proto3" json:"reset_font_size,omitempty"`
	SoftWrapLines           *ActionUse             `protobuf:"bytes,16,opt,name=soft_wrap_lines,json=softWrapLines,proto3" json:"soft_wrap_lines,omitempty"`
	AgentBesideTheDiff      *ActionUse             `protobuf:"bytes,17,opt,name=agent_beside_the_diff,json=agentBesideTheDiff,proto3" json:"agent_beside_the_diff,omitempty"`
	unknownFields           protoimpl.UnknownFields
	sizeCache               protoimpl.SizeCache
}

func (x *DiffActions) Reset() {
	*x = DiffActions{}
	mi := &file_bento_reports_v1_actions_proto_msgTypes[18]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *DiffActions) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*DiffActions) ProtoMessage() {}

func (x *DiffActions) ProtoReflect() protoreflect.Message {
	mi := &file_bento_reports_v1_actions_proto_msgTypes[18]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*DiffActions) Descriptor() ([]byte, []int) {
	return file_bento_reports_v1_actions_proto_rawDescGZIP(), []int{18}
}

func (x *DiffActions) GetNextChange() *ActionUse {
	if x != nil {
		return x.NextChange
	}
	return nil
}

func (x *DiffActions) GetPreviousChange() *ActionUse {
	if x != nil {
		return x.PreviousChange
	}
	return nil
}

func (x *DiffActions) GetNextFile() *ActionUse {
	if x != nil {
		return x.NextFile
	}
	return nil
}

func (x *DiffActions) GetPreviousFile() *ActionUse {
	if x != nil {
		return x.PreviousFile
	}
	return nil
}

func (x *DiffActions) GetUnifiedOrSideBySide() *ActionUse {
	if x != nil {
		return x.UnifiedOrSideBySide
	}
	return nil
}

func (x *DiffActions) GetExpandAllUnchangedLines() *ActionUse {
	if x != nil {
		return x.ExpandAllUnchangedLines
	}
	return nil
}

func (x *DiffActions) GetNextUnseenChange() *ActionUse {
	if x != nil {
		return x.NextUnseenChange
	}
	return nil
}

func (x *DiffActions) GetPreviousUnseenChange() *ActionUse {
	if x != nil {
		return x.PreviousUnseenChange
	}
	return nil
}

func (x *DiffActions) GetCommentOnLines() *ActionUse {
	if x != nil {
		return x.CommentOnLines
	}
	return nil
}

func (x *DiffActions) GetRollbackChanges() *ActionUse {
	if x != nil {
		return x.RollbackChanges
	}
	return nil
}

func (x *DiffActions) GetCompareTwoCommits() *ActionUse {
	if x != nil {
		return x.CompareTwoCommits
	}
	return nil
}

func (x *DiffActions) GetShowAllCommits() *ActionUse {
	if x != nil {
		return x.ShowAllCommits
	}
	return nil
}

func (x *DiffActions) GetIncreaseFontSize() *ActionUse {
	if x != nil {
		return x.IncreaseFontSize
	}
	return nil
}

func (x *DiffActions) GetDecreaseFontSize() *ActionUse {
	if x != nil {
		return x.DecreaseFontSize
	}
	return nil
}

func (x *DiffActions) GetResetFontSize() *ActionUse {
	if x != nil {
		return x.ResetFontSize
	}
	return nil
}

func (x *DiffActions) GetSoftWrapLines() *ActionUse {
	if x != nil {
		return x.SoftWrapLines
	}
	return nil
}

func (x *DiffActions) GetAgentBesideTheDiff() *ActionUse {
	if x != nil {
		return x.AgentBesideTheDiff
	}
	return nil
}

type ReviewActions struct {
	state                   protoimpl.MessageState `protogen:"open.v1"`
	Outbox                  *ActionUse             `protobuf:"bytes,1,opt,name=outbox,proto3" json:"outbox,omitempty"`
	MarkReviewedAndGoToNext *ActionUse             `protobuf:"bytes,2,opt,name=mark_reviewed_and_go_to_next,json=markReviewedAndGoToNext,proto3" json:"mark_reviewed_and_go_to_next,omitempty"`
	SendBatchToAgent        *ActionUse             `protobuf:"bytes,3,opt,name=send_batch_to_agent,json=sendBatchToAgent,proto3" json:"send_batch_to_agent,omitempty"`
	ShowBatch               *ActionUse             `protobuf:"bytes,4,opt,name=show_batch,json=showBatch,proto3" json:"show_batch,omitempty"`
	DiscardBatch            *ActionUse             `protobuf:"bytes,5,opt,name=discard_batch,json=discardBatch,proto3" json:"discard_batch,omitempty"`
	unknownFields           protoimpl.UnknownFields
	sizeCache               protoimpl.SizeCache
}

func (x *ReviewActions) Reset() {
	*x = ReviewActions{}
	mi := &file_bento_reports_v1_actions_proto_msgTypes[19]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *ReviewActions) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*ReviewActions) ProtoMessage() {}

func (x *ReviewActions) ProtoReflect() protoreflect.Message {
	mi := &file_bento_reports_v1_actions_proto_msgTypes[19]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*ReviewActions) Descriptor() ([]byte, []int) {
	return file_bento_reports_v1_actions_proto_rawDescGZIP(), []int{19}
}

func (x *ReviewActions) GetOutbox() *ActionUse {
	if x != nil {
		return x.Outbox
	}
	return nil
}

func (x *ReviewActions) GetMarkReviewedAndGoToNext() *ActionUse {
	if x != nil {
		return x.MarkReviewedAndGoToNext
	}
	return nil
}

func (x *ReviewActions) GetSendBatchToAgent() *ActionUse {
	if x != nil {
		return x.SendBatchToAgent
	}
	return nil
}

func (x *ReviewActions) GetShowBatch() *ActionUse {
	if x != nil {
		return x.ShowBatch
	}
	return nil
}

func (x *ReviewActions) GetDiscardBatch() *ActionUse {
	if x != nil {
		return x.DiscardBatch
	}
	return nil
}

type ConciergeActions struct {
	state                      protoimpl.MessageState `protogen:"open.v1"`
	ConciergeToolWindow        *ActionUse             `protobuf:"bytes,1,opt,name=concierge_tool_window,json=conciergeToolWindow,proto3" json:"concierge_tool_window,omitempty"`
	AskTheConcierge            *ActionUse             `protobuf:"bytes,5,opt,name=ask_the_concierge,json=askTheConcierge,proto3" json:"ask_the_concierge,omitempty"`
	ReviewProposalInSettings   *ActionUse             `protobuf:"bytes,3,opt,name=review_proposal_in_settings,json=reviewProposalInSettings,proto3" json:"review_proposal_in_settings,omitempty"`
	SetUpBentoWithTheConcierge *ActionUse             `protobuf:"bytes,4,opt,name=set_up_bento_with_the_concierge,json=setUpBentoWithTheConcierge,proto3" json:"set_up_bento_with_the_concierge,omitempty"`
	unknownFields              protoimpl.UnknownFields
	sizeCache                  protoimpl.SizeCache
}

func (x *ConciergeActions) Reset() {
	*x = ConciergeActions{}
	mi := &file_bento_reports_v1_actions_proto_msgTypes[20]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *ConciergeActions) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*ConciergeActions) ProtoMessage() {}

func (x *ConciergeActions) ProtoReflect() protoreflect.Message {
	mi := &file_bento_reports_v1_actions_proto_msgTypes[20]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*ConciergeActions) Descriptor() ([]byte, []int) {
	return file_bento_reports_v1_actions_proto_rawDescGZIP(), []int{20}
}

func (x *ConciergeActions) GetConciergeToolWindow() *ActionUse {
	if x != nil {
		return x.ConciergeToolWindow
	}
	return nil
}

func (x *ConciergeActions) GetAskTheConcierge() *ActionUse {
	if x != nil {
		return x.AskTheConcierge
	}
	return nil
}

func (x *ConciergeActions) GetReviewProposalInSettings() *ActionUse {
	if x != nil {
		return x.ReviewProposalInSettings
	}
	return nil
}

func (x *ConciergeActions) GetSetUpBentoWithTheConcierge() *ActionUse {
	if x != nil {
		return x.SetUpBentoWithTheConcierge
	}
	return nil
}

type EditorActions struct {
	state                         protoimpl.MessageState `protogen:"open.v1"`
	GoToFile                      *ActionUse             `protobuf:"bytes,1,opt,name=go_to_file,json=goToFile,proto3" json:"go_to_file,omitempty"`
	FindInFiles                   *ActionUse             `protobuf:"bytes,2,opt,name=find_in_files,json=findInFiles,proto3" json:"find_in_files,omitempty"`
	NewScratchFile                *ActionUse             `protobuf:"bytes,3,opt,name=new_scratch_file,json=newScratchFile,proto3" json:"new_scratch_file,omitempty"`
	Save                          *ActionUse             `protobuf:"bytes,4,opt,name=save,proto3" json:"save,omitempty"`
	GoToLine                      *ActionUse             `protobuf:"bytes,5,opt,name=go_to_line,json=goToLine,proto3" json:"go_to_line,omitempty"`
	Replace                       *ActionUse             `protobuf:"bytes,6,opt,name=replace,proto3" json:"replace,omitempty"`
	FindNext                      *ActionUse             `protobuf:"bytes,7,opt,name=find_next,json=findNext,proto3" json:"find_next,omitempty"`
	FindPrevious                  *ActionUse             `protobuf:"bytes,8,opt,name=find_previous,json=findPrevious,proto3" json:"find_previous,omitempty"`
	DuplicateLineOrSelection      *ActionUse             `protobuf:"bytes,9,opt,name=duplicate_line_or_selection,json=duplicateLineOrSelection,proto3" json:"duplicate_line_or_selection,omitempty"`
	DeleteLine                    *ActionUse             `protobuf:"bytes,10,opt,name=delete_line,json=deleteLine,proto3" json:"delete_line,omitempty"`
	MoveLineUp                    *ActionUse             `protobuf:"bytes,11,opt,name=move_line_up,json=moveLineUp,proto3" json:"move_line_up,omitempty"`
	MoveLineDown                  *ActionUse             `protobuf:"bytes,12,opt,name=move_line_down,json=moveLineDown,proto3" json:"move_line_down,omitempty"`
	MoveStatementUp               *ActionUse             `protobuf:"bytes,13,opt,name=move_statement_up,json=moveStatementUp,proto3" json:"move_statement_up,omitempty"`
	MoveStatementDown             *ActionUse             `protobuf:"bytes,14,opt,name=move_statement_down,json=moveStatementDown,proto3" json:"move_statement_down,omitempty"`
	CommentWithLineComment        *ActionUse             `protobuf:"bytes,15,opt,name=comment_with_line_comment,json=commentWithLineComment,proto3" json:"comment_with_line_comment,omitempty"`
	ExtendSelection               *ActionUse             `protobuf:"bytes,16,opt,name=extend_selection,json=extendSelection,proto3" json:"extend_selection,omitempty"`
	ShrinkSelection               *ActionUse             `protobuf:"bytes,17,opt,name=shrink_selection,json=shrinkSelection,proto3" json:"shrink_selection,omitempty"`
	AddSelectionForNextOccurrence *ActionUse             `protobuf:"bytes,18,opt,name=add_selection_for_next_occurrence,json=addSelectionForNextOccurrence,proto3" json:"add_selection_for_next_occurrence,omitempty"`
	UnselectOccurrence            *ActionUse             `protobuf:"bytes,19,opt,name=unselect_occurrence,json=unselectOccurrence,proto3" json:"unselect_occurrence,omitempty"`
	SelectAllOccurrences          *ActionUse             `protobuf:"bytes,20,opt,name=select_all_occurrences,json=selectAllOccurrences,proto3" json:"select_all_occurrences,omitempty"`
	CloneCaretAbove               *ActionUse             `protobuf:"bytes,21,opt,name=clone_caret_above,json=cloneCaretAbove,proto3" json:"clone_caret_above,omitempty"`
	CloneCaretBelow               *ActionUse             `protobuf:"bytes,22,opt,name=clone_caret_below,json=cloneCaretBelow,proto3" json:"clone_caret_below,omitempty"`
	GoToDeclaration               *ActionUse             `protobuf:"bytes,23,opt,name=go_to_declaration,json=goToDeclaration,proto3" json:"go_to_declaration,omitempty"`
	GoToImplementation            *ActionUse             `protobuf:"bytes,24,opt,name=go_to_implementation,json=goToImplementation,proto3" json:"go_to_implementation,omitempty"`
	FindUsages                    *ActionUse             `protobuf:"bytes,25,opt,name=find_usages,json=findUsages,proto3" json:"find_usages,omitempty"`
	UsagesInFile                  *ActionUse             `protobuf:"bytes,26,opt,name=usages_in_file,json=usagesInFile,proto3" json:"usages_in_file,omitempty"`
	GoToSymbol                    *ActionUse             `protobuf:"bytes,27,opt,name=go_to_symbol,json=goToSymbol,proto3" json:"go_to_symbol,omitempty"`
	CommentOnLines                *ActionUse             `protobuf:"bytes,28,opt,name=comment_on_lines,json=commentOnLines,proto3" json:"comment_on_lines,omitempty"`
	ShowDocumentation             *ActionUse             `protobuf:"bytes,45,opt,name=show_documentation,json=showDocumentation,proto3" json:"show_documentation,omitempty"`
	ReformatCode                  *ActionUse             `protobuf:"bytes,43,opt,name=reformat_code,json=reformatCode,proto3" json:"reformat_code,omitempty"`
	ReformatFile                  *ActionUse             `protobuf:"bytes,44,opt,name=reformat_file,json=reformatFile,proto3" json:"reformat_file,omitempty"`
	RollbackLines                 *ActionUse             `protobuf:"bytes,29,opt,name=rollback_lines,json=rollbackLines,proto3" json:"rollback_lines,omitempty"`
	NextChange                    *ActionUse             `protobuf:"bytes,30,opt,name=next_change,json=nextChange,proto3" json:"next_change,omitempty"`
	AnnotateWithGitBlame          *ActionUse             `protobuf:"bytes,31,opt,name=annotate_with_git_blame,json=annotateWithGitBlame,proto3" json:"annotate_with_git_blame,omitempty"`
	PreviousChange                *ActionUse             `protobuf:"bytes,32,opt,name=previous_change,json=previousChange,proto3" json:"previous_change,omitempty"`
	IncreaseFontSize              *ActionUse             `protobuf:"bytes,33,opt,name=increase_font_size,json=increaseFontSize,proto3" json:"increase_font_size,omitempty"`
	DecreaseFontSize              *ActionUse             `protobuf:"bytes,34,opt,name=decrease_font_size,json=decreaseFontSize,proto3" json:"decrease_font_size,omitempty"`
	ResetFontSize                 *ActionUse             `protobuf:"bytes,35,opt,name=reset_font_size,json=resetFontSize,proto3" json:"reset_font_size,omitempty"`
	SoftWrapLines                 *ActionUse             `protobuf:"bytes,36,opt,name=soft_wrap_lines,json=softWrapLines,proto3" json:"soft_wrap_lines,omitempty"`
	ToggleRenderedMarkdown        *ActionUse             `protobuf:"bytes,37,opt,name=toggle_rendered_markdown,json=toggleRenderedMarkdown,proto3" json:"toggle_rendered_markdown,omitempty"`
	ToggleVimMotions              *ActionUse             `protobuf:"bytes,38,opt,name=toggle_vim_motions,json=toggleVimMotions,proto3" json:"toggle_vim_motions,omitempty"`
	ShowLanguageServerLog         *ActionUse             `protobuf:"bytes,41,opt,name=show_language_server_log,json=showLanguageServerLog,proto3" json:"show_language_server_log,omitempty"`
	ShowProblemsInCode            *ActionUse             `protobuf:"bytes,42,opt,name=show_problems_in_code,json=showProblemsInCode,proto3" json:"show_problems_in_code,omitempty"`
	ShowVimKeys                   *ActionUse             `protobuf:"bytes,39,opt,name=show_vim_keys,json=showVimKeys,proto3" json:"show_vim_keys,omitempty"`
	KeepTabOpen                   *ActionUse             `protobuf:"bytes,40,opt,name=keep_tab_open,json=keepTabOpen,proto3" json:"keep_tab_open,omitempty"`
	unknownFields                 protoimpl.UnknownFields
	sizeCache                     protoimpl.SizeCache
}

func (x *EditorActions) Reset() {
	*x = EditorActions{}
	mi := &file_bento_reports_v1_actions_proto_msgTypes[21]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *EditorActions) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*EditorActions) ProtoMessage() {}

func (x *EditorActions) ProtoReflect() protoreflect.Message {
	mi := &file_bento_reports_v1_actions_proto_msgTypes[21]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*EditorActions) Descriptor() ([]byte, []int) {
	return file_bento_reports_v1_actions_proto_rawDescGZIP(), []int{21}
}

func (x *EditorActions) GetGoToFile() *ActionUse {
	if x != nil {
		return x.GoToFile
	}
	return nil
}

func (x *EditorActions) GetFindInFiles() *ActionUse {
	if x != nil {
		return x.FindInFiles
	}
	return nil
}

func (x *EditorActions) GetNewScratchFile() *ActionUse {
	if x != nil {
		return x.NewScratchFile
	}
	return nil
}

func (x *EditorActions) GetSave() *ActionUse {
	if x != nil {
		return x.Save
	}
	return nil
}

func (x *EditorActions) GetGoToLine() *ActionUse {
	if x != nil {
		return x.GoToLine
	}
	return nil
}

func (x *EditorActions) GetReplace() *ActionUse {
	if x != nil {
		return x.Replace
	}
	return nil
}

func (x *EditorActions) GetFindNext() *ActionUse {
	if x != nil {
		return x.FindNext
	}
	return nil
}

func (x *EditorActions) GetFindPrevious() *ActionUse {
	if x != nil {
		return x.FindPrevious
	}
	return nil
}

func (x *EditorActions) GetDuplicateLineOrSelection() *ActionUse {
	if x != nil {
		return x.DuplicateLineOrSelection
	}
	return nil
}

func (x *EditorActions) GetDeleteLine() *ActionUse {
	if x != nil {
		return x.DeleteLine
	}
	return nil
}

func (x *EditorActions) GetMoveLineUp() *ActionUse {
	if x != nil {
		return x.MoveLineUp
	}
	return nil
}

func (x *EditorActions) GetMoveLineDown() *ActionUse {
	if x != nil {
		return x.MoveLineDown
	}
	return nil
}

func (x *EditorActions) GetMoveStatementUp() *ActionUse {
	if x != nil {
		return x.MoveStatementUp
	}
	return nil
}

func (x *EditorActions) GetMoveStatementDown() *ActionUse {
	if x != nil {
		return x.MoveStatementDown
	}
	return nil
}

func (x *EditorActions) GetCommentWithLineComment() *ActionUse {
	if x != nil {
		return x.CommentWithLineComment
	}
	return nil
}

func (x *EditorActions) GetExtendSelection() *ActionUse {
	if x != nil {
		return x.ExtendSelection
	}
	return nil
}

func (x *EditorActions) GetShrinkSelection() *ActionUse {
	if x != nil {
		return x.ShrinkSelection
	}
	return nil
}

func (x *EditorActions) GetAddSelectionForNextOccurrence() *ActionUse {
	if x != nil {
		return x.AddSelectionForNextOccurrence
	}
	return nil
}

func (x *EditorActions) GetUnselectOccurrence() *ActionUse {
	if x != nil {
		return x.UnselectOccurrence
	}
	return nil
}

func (x *EditorActions) GetSelectAllOccurrences() *ActionUse {
	if x != nil {
		return x.SelectAllOccurrences
	}
	return nil
}

func (x *EditorActions) GetCloneCaretAbove() *ActionUse {
	if x != nil {
		return x.CloneCaretAbove
	}
	return nil
}

func (x *EditorActions) GetCloneCaretBelow() *ActionUse {
	if x != nil {
		return x.CloneCaretBelow
	}
	return nil
}

func (x *EditorActions) GetGoToDeclaration() *ActionUse {
	if x != nil {
		return x.GoToDeclaration
	}
	return nil
}

func (x *EditorActions) GetGoToImplementation() *ActionUse {
	if x != nil {
		return x.GoToImplementation
	}
	return nil
}

func (x *EditorActions) GetFindUsages() *ActionUse {
	if x != nil {
		return x.FindUsages
	}
	return nil
}

func (x *EditorActions) GetUsagesInFile() *ActionUse {
	if x != nil {
		return x.UsagesInFile
	}
	return nil
}

func (x *EditorActions) GetGoToSymbol() *ActionUse {
	if x != nil {
		return x.GoToSymbol
	}
	return nil
}

func (x *EditorActions) GetCommentOnLines() *ActionUse {
	if x != nil {
		return x.CommentOnLines
	}
	return nil
}

func (x *EditorActions) GetShowDocumentation() *ActionUse {
	if x != nil {
		return x.ShowDocumentation
	}
	return nil
}

func (x *EditorActions) GetReformatCode() *ActionUse {
	if x != nil {
		return x.ReformatCode
	}
	return nil
}

func (x *EditorActions) GetReformatFile() *ActionUse {
	if x != nil {
		return x.ReformatFile
	}
	return nil
}

func (x *EditorActions) GetRollbackLines() *ActionUse {
	if x != nil {
		return x.RollbackLines
	}
	return nil
}

func (x *EditorActions) GetNextChange() *ActionUse {
	if x != nil {
		return x.NextChange
	}
	return nil
}

func (x *EditorActions) GetAnnotateWithGitBlame() *ActionUse {
	if x != nil {
		return x.AnnotateWithGitBlame
	}
	return nil
}

func (x *EditorActions) GetPreviousChange() *ActionUse {
	if x != nil {
		return x.PreviousChange
	}
	return nil
}

func (x *EditorActions) GetIncreaseFontSize() *ActionUse {
	if x != nil {
		return x.IncreaseFontSize
	}
	return nil
}

func (x *EditorActions) GetDecreaseFontSize() *ActionUse {
	if x != nil {
		return x.DecreaseFontSize
	}
	return nil
}

func (x *EditorActions) GetResetFontSize() *ActionUse {
	if x != nil {
		return x.ResetFontSize
	}
	return nil
}

func (x *EditorActions) GetSoftWrapLines() *ActionUse {
	if x != nil {
		return x.SoftWrapLines
	}
	return nil
}

func (x *EditorActions) GetToggleRenderedMarkdown() *ActionUse {
	if x != nil {
		return x.ToggleRenderedMarkdown
	}
	return nil
}

func (x *EditorActions) GetToggleVimMotions() *ActionUse {
	if x != nil {
		return x.ToggleVimMotions
	}
	return nil
}

func (x *EditorActions) GetShowLanguageServerLog() *ActionUse {
	if x != nil {
		return x.ShowLanguageServerLog
	}
	return nil
}

func (x *EditorActions) GetShowProblemsInCode() *ActionUse {
	if x != nil {
		return x.ShowProblemsInCode
	}
	return nil
}

func (x *EditorActions) GetShowVimKeys() *ActionUse {
	if x != nil {
		return x.ShowVimKeys
	}
	return nil
}

func (x *EditorActions) GetKeepTabOpen() *ActionUse {
	if x != nil {
		return x.KeepTabOpen
	}
	return nil
}

type MarkdownActions struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	Formatting    *ActionUse             `protobuf:"bytes,1,opt,name=formatting,proto3" json:"formatting,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *MarkdownActions) Reset() {
	*x = MarkdownActions{}
	mi := &file_bento_reports_v1_actions_proto_msgTypes[22]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *MarkdownActions) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*MarkdownActions) ProtoMessage() {}

func (x *MarkdownActions) ProtoReflect() protoreflect.Message {
	mi := &file_bento_reports_v1_actions_proto_msgTypes[22]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*MarkdownActions) Descriptor() ([]byte, []int) {
	return file_bento_reports_v1_actions_proto_rawDescGZIP(), []int{22}
}

func (x *MarkdownActions) GetFormatting() *ActionUse {
	if x != nil {
		return x.Formatting
	}
	return nil
}

var File_bento_reports_v1_actions_proto protoreflect.FileDescriptor

const file_bento_reports_v1_actions_proto_rawDesc = "" +
	"\n" +
	"\x1ebento/reports/v1/actions.proto\x12\x10bento.reports.v1\"\xa0\n" +
	"\n" +
	"\aActions\x127\n" +
	"\x06spaces\x18\x01 \x01(\v2\x1f.bento.reports.v1.SpacesActionsR\x06spaces\x12@\n" +
	"\tworktrees\x18\x02 \x01(\v2\".bento.reports.v1.WorktreesActionsR\tworktrees\x121\n" +
	"\x04tabs\x18\x03 \x01(\v2\x1d.bento.reports.v1.TabsActionsR\x04tabs\x127\n" +
	"\x06agents\x18\x04 \x01(\v2\x1f.bento.reports.v1.AgentsActionsR\x06agents\x12G\n" +
	"\ftool_windows\x18\x05 \x01(\v2$.bento.reports.v1.ToolWindowsActionsR\vtoolWindows\x124\n" +
	"\x05usage\x18\x06 \x01(\v2\x1e.bento.reports.v1.UsageActionsR\x05usage\x12C\n" +
	"\n" +
	"navigation\x18\a \x01(\v2#.bento.reports.v1.NavigationActionsR\n" +
	"navigation\x12=\n" +
	"\boverview\x18\b \x01(\v2!.bento.reports.v1.OverviewActionsR\boverview\x12\\\n" +
	"\x13remote_environments\x18\x15 \x01(\v2+.bento.reports.v1.RemoteEnvironmentsActionsR\x12remoteEnvironments\x12=\n" +
	"\bterminal\x18\t \x01(\v2!.bento.reports.v1.TerminalActionsR\bterminal\x124\n" +
	"\x05panes\x18\n" +
	" \x01(\v2\x1e.bento.reports.v1.PanesActionsR\x05panes\x12A\n" +
	"\n" +
	"file_trees\x18\v \x01(\v2\".bento.reports.v1.FileTreesActionsR\tfileTrees\x127\n" +
	"\x06window\x18\f \x01(\v2\x1f.bento.reports.v1.WindowActionsR\x06window\x127\n" +
	"\x06commit\x18\r \x01(\v2\x1f.bento.reports.v1.CommitActionsR\x06commit\x121\n" +
	"\x04ship\x18\x0e \x01(\v2\x1d.bento.reports.v1.ShipActionsR\x04ship\x12J\n" +
	"\rpull_requests\x18\x0f \x01(\v2%.bento.reports.v1.PullRequestsActionsR\fpullRequests\x121\n" +
	"\x04diff\x18\x10 \x01(\v2\x1d.bento.reports.v1.DiffActionsR\x04diff\x127\n" +
	"\x06review\x18\x11 \x01(\v2\x1f.bento.reports.v1.ReviewActionsR\x06review\x12@\n" +
	"\tconcierge\x18\x12 \x01(\v2\".bento.reports.v1.ConciergeActionsR\tconcierge\x127\n" +
	"\x06editor\x18\x13 \x01(\v2\x1f.bento.reports.v1.EditorActionsR\x06editor\x12=\n" +
	"\bmarkdown\x18\x14 \x01(\v2!.bento.reports.v1.MarkdownActionsR\bmarkdown\"r\n" +
	"\tActionUse\x12\x1a\n" +
	"\bshortcut\x18\x01 \x01(\rR\bshortcut\x12\x12\n" +
	"\x04menu\x18\x02 \x01(\rR\x04menu\x12\x1f\n" +
	"\vfind_action\x18\x03 \x01(\rR\n" +
	"findAction\x12\x14\n" +
	"\x05click\x18\x04 \x01(\rR\x05click\"\x8e\n" +
	"\n" +
	"\rSpacesActions\x128\n" +
	"\tnew_space\x18\x01 \x01(\v2\x1b.bento.reports.v1.ActionUseR\bnewSpace\x12@\n" +
	"\rselect_space1\x18\x02 \x01(\v2\x1b.bento.reports.v1.ActionUseR\fselectSpace1\x12@\n" +
	"\rselect_space2\x18\x03 \x01(\v2\x1b.bento.reports.v1.ActionUseR\fselectSpace2\x12@\n" +
	"\rselect_space3\x18\x04 \x01(\v2\x1b.bento.reports.v1.ActionUseR\fselectSpace3\x12@\n" +
	"\rselect_space4\x18\x05 \x01(\v2\x1b.bento.reports.v1.ActionUseR\fselectSpace4\x12@\n" +
	"\rselect_space5\x18\x06 \x01(\v2\x1b.bento.reports.v1.ActionUseR\fselectSpace5\x12@\n" +
	"\rselect_space6\x18\a \x01(\v2\x1b.bento.reports.v1.ActionUseR\fselectSpace6\x12@\n" +
	"\rselect_space7\x18\b \x01(\v2\x1b.bento.reports.v1.ActionUseR\fselectSpace7\x12@\n" +
	"\rselect_space8\x18\t \x01(\v2\x1b.bento.reports.v1.ActionUseR\fselectSpace8\x12@\n" +
	"\rselect_space9\x18\n" +
	" \x01(\v2\x1b.bento.reports.v1.ActionUseR\fselectSpace9\x12:\n" +
	"\n" +
	"next_space\x18\v \x01(\v2\x1b.bento.reports.v1.ActionUseR\tnextSpace\x12B\n" +
	"\x0eprevious_space\x18\f \x01(\v2\x1b.bento.reports.v1.ActionUseR\rpreviousSpace\x12>\n" +
	"\frename_space\x18\r \x01(\v2\x1b.bento.reports.v1.ActionUseR\vrenameSpace\x12?\n" +
	"\rmove_space_up\x18\x0e \x01(\v2\x1b.bento.reports.v1.ActionUseR\vmoveSpaceUp\x12C\n" +
	"\x0fmove_space_down\x18\x0f \x01(\v2\x1b.bento.reports.v1.ActionUseR\rmoveSpaceDown\x12B\n" +
	"\x0espace_settings\x18\x10 \x01(\v2\x1b.bento.reports.v1.ActionUseR\rspaceSettings\x12e\n" +
	"!space_settings_from_spaces_window\x18\x11 \x01(\v2\x1b.bento.reports.v1.ActionUseR\x1dspaceSettingsFromSpacesWindow\x12:\n" +
	"\n" +
	"add_remote\x18\x12 \x01(\v2\x1b.bento.reports.v1.ActionUseR\taddRemote\x12D\n" +
	"\x0fdelete_selected\x18\x13 \x01(\v2\x1b.bento.reports.v1.ActionUseR\x0edeleteSelected\"\xe9\n" +
	"\n" +
	"\x10WorktreesActions\x12>\n" +
	"\fnew_worktree\x18\x01 \x01(\v2\x1b.bento.reports.v1.ActionUseR\vnewWorktree\x12O\n" +
	"\x16start_work_from_a_link\x18\x02 \x01(\v2\x1b.bento.reports.v1.ActionUseR\x12startWorkFromALink\x12K\n" +
	"\x14open_a_link_in_bento\x18\x03 \x01(\v2\x1b.bento.reports.v1.ActionUseR\x10openALinkInBento\x12D\n" +
	"\x0fremove_worktree\x18\x04 \x01(\v2\x1b.bento.reports.v1.ActionUseR\x0eremoveWorktree\x12D\n" +
	"\x0frename_worktree\x18\x13 \x01(\v2\x1b.bento.reports.v1.ActionUseR\x0erenameWorktree\x12[\n" +
	"\x1cmove_changes_to_new_worktree\x18\x05 \x01(\v2\x1b.bento.reports.v1.ActionUseR\x18moveChangesToNewWorktree\x128\n" +
	"\tcopy_path\x18\x06 \x01(\v2\x1b.bento.reports.v1.ActionUseR\bcopyPath\x12;\n" +
	"\vrun_or_stop\x18\a \x01(\v2\x1b.bento.reports.v1.ActionUseR\trunOrStop\x12E\n" +
	"\x10update_from_main\x18\x0f \x01(\v2\x1b.bento.reports.v1.ActionUseR\x0eupdateFromMain\x12Y\n" +
	"\x1bpull_the_branch_from_origin\x18\v \x01(\v2\x1b.bento.reports.v1.ActionUseR\x17pullTheBranchFromOrigin\x12W\n" +
	"\x1amerge_the_branch_into_main\x18\x10 \x01(\v2\x1b.bento.reports.v1.ActionUseR\x16mergeTheBranchIntoMain\x12P\n" +
	"\x16fetch_main_from_origin\x18\f \x01(\v2\x1b.bento.reports.v1.ActionUseR\x13fetchMainFromOrigin\x12\x83\x01\n" +
	"2bring_main_from_the_remote_environment_to_this_mac\x18\x11 \x01(\v2\x1b.bento.reports.v1.ActionUseR*bringMainFromTheRemoteEnvironmentToThisMac\x12x\n" +
	",use_this_macs_main_on_the_remote_environment\x18\x12 \x01(\v2\x1b.bento.reports.v1.ActionUseR%useThisMacsMainOnTheRemoteEnvironment\x12I\n" +
	"\x12remove_when_merged\x18\r \x01(\v2\x1b.bento.reports.v1.ActionUseR\x10removeWhenMergedJ\x04\b\b\x10\tJ\x04\b\t\x10\n" +
	"J\x04\b\n" +
	"\x10\vJ\x04\b\x0e\x10\x0fR\x1ffast_forward_main_to_the_branchR\x16update_from_main_mergeR\x15update_from_main_pullR\x17update_from_main_rebase\"\x82\v\n" +
	"\vTabsActions\x124\n" +
	"\anew_tab\x18\x01 \x01(\v2\x1b.bento.reports.v1.ActionUseR\x06newTab\x12?\n" +
	"\rnew_agent_tab\x18\x02 \x01(\v2\x1b.bento.reports.v1.ActionUseR\vnewAgentTab\x12?\n" +
	"\rnew_shell_tab\x18\x03 \x01(\v2\x1b.bento.reports.v1.ActionUseR\vnewShellTab\x128\n" +
	"\tclose_tab\x18\x04 \x01(\v2\x1b.bento.reports.v1.ActionUseR\bcloseTab\x12?\n" +
	"\rclose_tab_now\x18\x05 \x01(\v2\x1b.bento.reports.v1.ActionUseR\vcloseTabNow\x12G\n" +
	"\x11reopen_closed_tab\x18\x06 \x01(\v2\x1b.bento.reports.v1.ActionUseR\x0freopenClosedTab\x12N\n" +
	"\x15undo_from_the_balloon\x18\a \x01(\v2\x1b.bento.reports.v1.ActionUseR\x12undoFromTheBalloon\x12A\n" +
	"\x0eclose_all_tabs\x18\b \x01(\v2\x1b.bento.reports.v1.ActionUseR\fcloseAllTabs\x126\n" +
	"\bnext_tab\x18\t \x01(\v2\x1b.bento.reports.v1.ActionUseR\anextTab\x12>\n" +
	"\fprevious_tab\x18\n" +
	" \x01(\v2\x1b.bento.reports.v1.ActionUseR\vpreviousTab\x12<\n" +
	"\vselect_tab1\x18\v \x01(\v2\x1b.bento.reports.v1.ActionUseR\n" +
	"selectTab1\x12<\n" +
	"\vselect_tab2\x18\f \x01(\v2\x1b.bento.reports.v1.ActionUseR\n" +
	"selectTab2\x12<\n" +
	"\vselect_tab3\x18\r \x01(\v2\x1b.bento.reports.v1.ActionUseR\n" +
	"selectTab3\x12<\n" +
	"\vselect_tab4\x18\x0e \x01(\v2\x1b.bento.reports.v1.ActionUseR\n" +
	"selectTab4\x12<\n" +
	"\vselect_tab5\x18\x0f \x01(\v2\x1b.bento.reports.v1.ActionUseR\n" +
	"selectTab5\x12<\n" +
	"\vselect_tab6\x18\x10 \x01(\v2\x1b.bento.reports.v1.ActionUseR\n" +
	"selectTab6\x12<\n" +
	"\vselect_tab7\x18\x11 \x01(\v2\x1b.bento.reports.v1.ActionUseR\n" +
	"selectTab7\x12<\n" +
	"\vselect_tab8\x18\x12 \x01(\v2\x1b.bento.reports.v1.ActionUseR\n" +
	"selectTab8\x12<\n" +
	"\vselect_tab9\x18\x13 \x01(\v2\x1b.bento.reports.v1.ActionUseR\n" +
	"selectTab9\x12:\n" +
	"\n" +
	"rename_tab\x18\x14 \x01(\v2\x1b.bento.reports.v1.ActionUseR\trenameTab\x12?\n" +
	"\rmove_tab_left\x18\x15 \x01(\v2\x1b.bento.reports.v1.ActionUseR\vmoveTabLeft\x12A\n" +
	"\x0emove_tab_right\x18\x16 \x01(\v2\x1b.bento.reports.v1.ActionUseR\fmoveTabRight\"\x8a\x10\n" +
	"\rAgentsActions\x12<\n" +
	"\vclose_agent\x18\x01 \x01(\v2\x1b.bento.reports.v1.ActionUseR\n" +
	"closeAgent\x12C\n" +
	"\x0fclose_agent_now\x18\x02 \x01(\v2\x1b.bento.reports.v1.ActionUseR\rcloseAgentNow\x12>\n" +
	"\frename_agent\x18\x03 \x01(\v2\x1b.bento.reports.v1.ActionUseR\vrenameAgent\x128\n" +
	"\tcopy_path\x18\x04 \x01(\v2\x1b.bento.reports.v1.ActionUseR\bcopyPath\x12A\n" +
	"\x0emark_as_unread\x18\x05 \x01(\v2\x1b.bento.reports.v1.ActionUseR\fmarkAsUnread\x12H\n" +
	"\x12put_agent_to_sleep\x18\x06 \x01(\v2\x1b.bento.reports.v1.ActionUseR\x0fputAgentToSleep\x12?\n" +
	"\rwake_up_agent\x18\a \x01(\v2\x1b.bento.reports.v1.ActionUseR\vwakeUpAgent\x12C\n" +
	"\x0fmove_to_account\x18\b \x01(\v2\x1b.bento.reports.v1.ActionUseR\rmoveToAccount\x12O\n" +
	"\x16get_info_on_this_agent\x18\t \x01(\v2\x1b.bento.reports.v1.ActionUseR\x12getInfoOnThisAgent\x12b\n" +
	" get_info_on_this_worktrees_agent\x18\n" +
	" \x01(\v2\x1b.bento.reports.v1.ActionUseR\x1bgetInfoOnThisWorktreesAgent\x12@\n" +
	"\rrestart_agent\x18\v \x01(\v2\x1b.bento.reports.v1.ActionUseR\frestartAgent\x12S\n" +
	"\x17restart_selected_agents\x18\f \x01(\v2\x1b.bento.reports.v1.ActionUseR\x15restartSelectedAgents\x12h\n" +
	"#restart_agent_in_a_new_conversation\x18\r \x01(\v2\x1b.bento.reports.v1.ActionUseR\x1erestartAgentInANewConversation\x12H\n" +
	"\x11fork_conversation\x18\x11 \x01(\v2\x1b.bento.reports.v1.ActionUseR\x10forkConversation\x12j\n" +
	"$start_the_docker_engine_that_stopped\x18\x13 \x01(\v2\x1b.bento.reports.v1.ActionUseR\x1fstartTheDockerEngineThatStopped\x12s\n" +
	")dont_start_the_docker_engine_that_stopped\x18\x14 \x01(\v2\x1b.bento.reports.v1.ActionUseR#dontStartTheDockerEngineThatStopped\x12o\n" +
	"'open_the_docker_engine_that_didnt_start\x18\x15 \x01(\v2\x1b.bento.reports.v1.ActionUseR!openTheDockerEngineThatDidntStart\x12d\n" +
	"!interrupt_the_agents_that_went_on\x18\x16 \x01(\v2\x1b.bento.reports.v1.ActionUseR\x1cinterruptTheAgentsThatWentOn\x12y\n" +
	",restart_the_docker_engine_that_doesnt_answer\x18\x18 \x01(\v2\x1b.bento.reports.v1.ActionUseR&restartTheDockerEngineThatDoesntAnswer\x12y\n" +
	",try_the_remote_environment_not_reached_again\x18\x17 \x01(\v2\x1b.bento.reports.v1.ActionUseR&tryTheRemoteEnvironmentNotReachedAgain\x12Y\n" +
	"\x1bmove_agent_to_another_place\x18\x12 \x01(\v2\x1b.bento.reports.v1.ActionUseR\x17moveAgentToAnotherPlace\x12@\n" +
	"\rfilter_agents\x18\x0e \x01(\v2\x1b.bento.reports.v1.ActionUseR\ffilterAgents\x12J\n" +
	"\x13next_that_needs_you\x18\x0f \x01(\v2\x1b.bento.reports.v1.ActionUseR\x10nextThatNeedsYou\x12R\n" +
	"\x17previous_that_needs_you\x18\x10 \x01(\v2\x1b.bento.reports.v1.ActionUseR\x14previousThatNeedsYou\"\x90\t\n" +
	"\x12ToolWindowsActions\x12I\n" +
	"\x12spaces_tool_window\x18\x01 \x01(\v2\x1b.bento.reports.v1.ActionUseR\x10spacesToolWindow\x12I\n" +
	"\x12agents_tool_window\x18\x02 \x01(\v2\x1b.bento.reports.v1.ActionUseR\x10agentsToolWindow\x12M\n" +
	"\x14worktree_tool_window\x18\x03 \x01(\v2\x1b.bento.reports.v1.ActionUseR\x12worktreeToolWindow\x12K\n" +
	"\x13compose_tool_window\x18\x04 \x01(\v2\x1b.bento.reports.v1.ActionUseR\x11composeToolWindow\x12M\n" +
	"\x14terminal_tool_window\x18\t \x01(\v2\x1b.bento.reports.v1.ActionUseR\x12terminalToolWindow\x12E\n" +
	"\x10find_tool_window\x18\n" +
	" \x01(\v2\x1b.bento.reports.v1.ActionUseR\x0efindToolWindow\x12I\n" +
	"\x12branch_tool_window\x18\x0e \x01(\v2\x1b.bento.reports.v1.ActionUseR\x10branchToolWindow\x12B\n" +
	"\x0ebranch_changes\x18\x0f \x01(\v2\x1b.bento.reports.v1.ActionUseR\rbranchChanges\x12B\n" +
	"\x0ebranch_history\x18\x10 \x01(\v2\x1b.bento.reports.v1.ActionUseR\rbranchHistory\x127\n" +
	"\bterminal\x18\x05 \x01(\v2\x1b.bento.reports.v1.ActionUseR\bterminal\x12G\n" +
	"\x11focus_active_pane\x18\x06 \x01(\v2\x1b.bento.reports.v1.ActionUseR\x0ffocusActivePane\x12R\n" +
	"\x17hide_active_tool_window\x18\a \x01(\v2\x1b.bento.reports.v1.ActionUseR\x14hideActiveToolWindow\x12N\n" +
	"\x15hide_all_tool_windows\x18\b \x01(\v2\x1b.bento.reports.v1.ActionUseR\x12hideAllToolWindows\x123\n" +
	"\x06resize\x18\v \x01(\v2\x1b.bento.reports.v1.ActionUseR\x06resize\x12D\n" +
	"\x0fresize_narrower\x18\f \x01(\v2\x1b.bento.reports.v1.ActionUseR\x0eresizeNarrower\x12>\n" +
	"\fresize_wider\x18\r \x01(\v2\x1b.bento.reports.v1.ActionUseR\vresizeWider\"\xec\x01\n" +
	"\fUsageActions\x12:\n" +
	"\n" +
	"open_usage\x18\x01 \x01(\v2\x1b.bento.reports.v1.ActionUseR\topenUsage\x12H\n" +
	"\x12budget_for_a_while\x18\x02 \x01(\v2\x1b.bento.reports.v1.ActionUseR\x0fbudgetForAWhile\x12V\n" +
	"\x1aend_the_budget_for_a_while\x18\x03 \x01(\v2\x1b.bento.reports.v1.ActionUseR\x15endTheBudgetForAWhile\"\x97\x13\n" +
	"\x11NavigationActions\x12/\n" +
	"\x04back\x18\x01 \x01(\v2\x1b.bento.reports.v1.ActionUseR\x04back\x125\n" +
	"\aforward\x18\x02 \x01(\v2\x1b.bento.reports.v1.ActionUseR\aforward\x127\n" +
	"\bswitcher\x18\x03 \x01(\v2\x1b.bento.reports.v1.ActionUseR\bswitcher\x12H\n" +
	"\x11switcher_backward\x18\x11 \x01(\v2\x1b.bento.reports.v1.ActionUseR\x10switcherBackward\x12<\n" +
	"\vrecent_tabs\x18\x04 \x01(\v2\x1b.bento.reports.v1.ActionUseR\n" +
	"recentTabs\x127\n" +
	"\boverview\x18\x05 \x01(\v2\x1b.bento.reports.v1.ActionUseR\boverview\x12A\n" +
	"\rnotifications\x18\x06 \x01(\v2\x1b.bento.reports.v1.ActionUseR\rnotifications\x12\\\n" +
	"\x1cmute_or_unmute_notifications\x18\a \x01(\v2\x1b.bento.reports.v1.ActionUseR\x19muteOrUnmuteNotifications\x12W\n" +
	"\x19dismiss_all_notifications\x18\b \x01(\v2\x1b.bento.reports.v1.ActionUseR\x17dismissAllNotifications\x12S\n" +
	"\x18go_to_the_newest_balloon\x18\x17 \x01(\v2\x1b.bento.reports.v1.ActionUseR\x14goToTheNewestBalloon\x12G\n" +
	"\x11show_context_menu\x18\x18 \x01(\v2\x1b.bento.reports.v1.ActionUseR\x0fshowContextMenu\x12g\n" +
	"#show_context_menu_with_the_menu_key\x18\x19 \x01(\v2\x1b.bento.reports.v1.ActionUseR\x1dshowContextMenuWithTheMenuKey\x12=\n" +
	"\fshow_cpu_use\x18\t \x01(\v2\x1b.bento.reports.v1.ActionUseR\n" +
	"showCpuUse\x129\n" +
	"\tsandboxes\x18\n" +
	" \x01(\v2\x1b.bento.reports.v1.ActionUseR\tsandboxes\x12L\n" +
	"\x13remote_environments\x18\x10 \x01(\v2\x1b.bento.reports.v1.ActionUseR\x12remoteEnvironments\x12H\n" +
	"\x11removed_worktrees\x18\x1a \x01(\v2\x1b.bento.reports.v1.ActionUseR\x10removedWorktrees\x128\n" +
	"\tlast_pane\x18\v \x01(\v2\x1b.bento.reports.v1.ActionUseR\blastPane\x12H\n" +
	"\x11search_everywhere\x18\f \x01(\v2\x1b.bento.reports.v1.ActionUseR\x10searchEverywhere\x12<\n" +
	"\vfind_action\x18\r \x01(\v2\x1b.bento.reports.v1.ActionUseR\n" +
	"findAction\x12J\n" +
	"\x12keyboard_shortcuts\x18\x12 \x01(\v2\x1b.bento.reports.v1.ActionUseR\x11keyboardShortcuts\x12n\n" +
	"&keyboard_shortcuts_with_the_second_key\x18\x1b \x01(\v2\x1b.bento.reports.v1.ActionUseR!keyboardShortcutsWithTheSecondKey\x121\n" +
	"\x05ports\x18\x14 \x01(\v2\x1b.bento.reports.v1.ActionUseR\x05ports\x12B\n" +
	"\x0eshare_feedback\x18\x1c \x01(\v2\x1b.bento.reports.v1.ActionUseR\rshareFeedback\x128\n" +
	"\twhats_new\x18\x1f \x01(\v2\x1b.bento.reports.v1.ActionUseR\bwhatsNew\x12:\n" +
	"\n" +
	"bento_docs\x18  \x01(\v2\x1b.bento.reports.v1.ActionUseR\tbentoDocs\x12V\n" +
	"\x19install_the_bento_command\x18! \x01(\v2\x1b.bento.reports.v1.ActionUseR\x16installTheBentoCommand\x12T\n" +
	"\x18write_feedback_on_github\x18\x1e \x01(\v2\x1b.bento.reports.v1.ActionUseR\x15writeFeedbackOnGithub\x127\n" +
	"\bsettings\x18\x0e \x01(\v2\x1b.bento.reports.v1.ActionUseR\bsettings\x12F\n" +
	"\x10cycle_appearance\x18\x0f \x01(\v2\x1b.bento.reports.v1.ActionUseR\x0fcycleAppearance\x12k\n" +
	"%keep_this_mac_awake_while_agents_work\x18\" \x01(\v2\x1b.bento.reports.v1.ActionUseR\x1fkeepThisMacAwakeWhileAgentsWork\x12O\n" +
	"\x15secure_keyboard_entry\x18\x15 \x01(\v2\x1b.bento.reports.v1.ActionUseR\x13secureKeyboardEntry\x12U\n" +
	"\x19turn_off_secure_input_now\x18\x16 \x01(\v2\x1b.bento.reports.v1.ActionUseR\x15turnOffSecureInputNow\x12L\n" +
	"\x14star_bento_on_github\x18\x1d \x01(\v2\x1b.bento.reports.v1.ActionUseR\x11starBentoOnGithubJ\x04\b\x13\x10\x14R\n" +
	"forwarding\"\xc4\v\n" +
	"\x0fOverviewActions\x12?\n" +
	"\ropen_the_card\x18\x01 \x01(\v2\x1b.bento.reports.v1.ActionUseR\vopenTheCard\x12?\n" +
	"\rback_to_board\x18\x02 \x01(\v2\x1b.bento.reports.v1.ActionUseR\vbackToBoard\x12H\n" +
	"\x12put_the_cards_down\x18\x03 \x01(\v2\x1b.bento.reports.v1.ActionUseR\x0fputTheCardsDown\x12=\n" +
	"\fopen_its_tab\x18\x04 \x01(\v2\x1b.bento.reports.v1.ActionUseR\n" +
	"openItsTab\x12T\n" +
	"\x19hide_or_show_on_the_board\x18\x05 \x01(\v2\x1b.bento.reports.v1.ActionUseR\x14hideOrShowOnTheBoard\x12<\n" +
	"\vclose_agent\x18\x06 \x01(\v2\x1b.bento.reports.v1.ActionUseR\n" +
	"closeAgent\x128\n" +
	"\tnext_card\x18\a \x01(\v2\x1b.bento.reports.v1.ActionUseR\bnextCard\x12@\n" +
	"\rprevious_card\x18\b \x01(\v2\x1b.bento.reports.v1.ActionUseR\fpreviousCard\x12U\n" +
	"\x19next_card_with_prefix_key\x18\t \x01(\v2\x1b.bento.reports.v1.ActionUseR\x15nextCardWithPrefixKey\x12]\n" +
	"\x1dprevious_card_with_prefix_key\x18\n" +
	" \x01(\v2\x1b.bento.reports.v1.ActionUseR\x19previousCardWithPrefixKey\x12/\n" +
	"\x04done\x18\v \x01(\v2\x1b.bento.reports.v1.ActionUseR\x04done\x12P\n" +
	"\x16done_with_all_finished\x18\f \x01(\v2\x1b.bento.reports.v1.ActionUseR\x13doneWithAllFinished\x12:\n" +
	"\n" +
	"resume_all\x18\r \x01(\v2\x1b.bento.reports.v1.ActionUseR\tresumeAll\x12:\n" +
	"\n" +
	"quick_look\x18\x0e \x01(\v2\x1b.bento.reports.v1.ActionUseR\tquickLook\x12S\n" +
	"\x18pin_or_unpin_the_balloon\x18\x0f \x01(\v2\x1b.bento.reports.v1.ActionUseR\x14pinOrUnpinTheBalloon\x123\n" +
	"\x06recent\x18\x10 \x01(\v2\x1b.bento.reports.v1.ActionUseR\x06recent\x12/\n" +
	"\x04undo\x18\x11 \x01(\v2\x1b.bento.reports.v1.ActionUseR\x04undo\x12/\n" +
	"\x04find\x18\x12 \x01(\v2\x1b.bento.reports.v1.ActionUseR\x04find\x124\n" +
	"\azoom_in\x18\x13 \x01(\v2\x1b.bento.reports.v1.ActionUseR\x06zoomIn\x126\n" +
	"\bzoom_out\x18\x14 \x01(\v2\x1b.bento.reports.v1.ActionUseR\azoomOut\x12<\n" +
	"\vactual_size\x18\x15 \x01(\v2\x1b.bento.reports.v1.ActionUseR\n" +
	"actualSize\x12M\n" +
	"\x15next_view_of_the_card\x18\x16 \x01(\v2\x1b.bento.reports.v1.ActionUseR\x11nextViewOfTheCard\"\xfc\x06\n" +
	"\x19RemoteEnvironmentsActions\x12T\n" +
	"\x18add_a_remote_environment\x18\x01 \x01(\v2\x1b.bento.reports.v1.ActionUseR\x15addARemoteEnvironment\x12t\n" +
	")remove_this_remote_environment_from_bento\x18\x02 \x01(\v2\x1b.bento.reports.v1.ActionUseR$removeThisRemoteEnvironmentFromBento\x12\x7f\n" +
	"/update_bentos_server_in_this_remote_environment\x18\x03 \x01(\v2\x1b.bento.reports.v1.ActionUseR)updateBentosServerInThisRemoteEnvironment\x12\x81\x01\n" +
	"0update_bentos_server_in_every_remote_environment\x18\a \x01(\v2\x1b.bento.reports.v1.ActionUseR*updateBentosServerInEveryRemoteEnvironment\x12\x8c\x01\n" +
	"6change_this_remote_environments_folder_for_source_code\x18\x04 \x01(\v2\x1b.bento.reports.v1.ActionUseR/changeThisRemoteEnvironmentsFolderForSourceCode\x12\x83\x01\n" +
	"1remove_bentos_server_from_this_remote_environment\x18\x05 \x01(\v2\x1b.bento.reports.v1.ActionUseR+removeBentosServerFromThisRemoteEnvironment\x12y\n" +
	"+show_this_remote_environments_conversations\x18\x06 \x01(\v2\x1b.bento.reports.v1.ActionUseR'showThisRemoteEnvironmentsConversations\"\xb5\x04\n" +
	"\x0fTerminalActions\x12>\n" +
	"\fclear_buffer\x18\x01 \x01(\v2\x1b.bento.reports.v1.ActionUseR\vclearBuffer\x12/\n" +
	"\x04find\x18\x02 \x01(\v2\x1b.bento.reports.v1.ActionUseR\x04find\x12W\n" +
	"\x1apress_the_bars_main_button\x18\x03 \x01(\v2\x1b.bento.reports.v1.ActionUseR\x16pressTheBarsMainButton\x12}\n" +
	".answer_the_permission_prompt_with_the_keyboard\x18\x04 \x01(\v2\x1b.bento.reports.v1.ActionUseR(answerThePermissionPromptWithTheKeyboard\x12I\n" +
	"\x12increase_font_size\x18\x05 \x01(\v2\x1b.bento.reports.v1.ActionUseR\x10increaseFontSize\x12I\n" +
	"\x12decrease_font_size\x18\x06 \x01(\v2\x1b.bento.reports.v1.ActionUseR\x10decreaseFontSize\x12C\n" +
	"\x0freset_font_size\x18\a \x01(\v2\x1b.bento.reports.v1.ActionUseR\rresetFontSize\"\xe5\x05\n" +
	"\fPanesActions\x12=\n" +
	"\ffind_in_pane\x18\x01 \x01(\v2\x1b.bento.reports.v1.ActionUseR\n" +
	"findInPane\x12:\n" +
	"\n" +
	"split_pane\x18\v \x01(\v2\x1b.bento.reports.v1.ActionUseR\tsplitPane\x12<\n" +
	"\vsplit_right\x18\x02 \x01(\v2\x1b.bento.reports.v1.ActionUseR\n" +
	"splitRight\x12:\n" +
	"\n" +
	"split_down\x18\x03 \x01(\v2\x1b.bento.reports.v1.ActionUseR\tsplitDown\x12O\n" +
	"\x16focus_pane_on_the_left\x18\x04 \x01(\v2\x1b.bento.reports.v1.ActionUseR\x12focusPaneOnTheLeft\x12Q\n" +
	"\x17focus_pane_on_the_right\x18\x05 \x01(\v2\x1b.bento.reports.v1.ActionUseR\x13focusPaneOnTheRight\x12E\n" +
	"\x10focus_pane_above\x18\x06 \x01(\v2\x1b.bento.reports.v1.ActionUseR\x0efocusPaneAbove\x12E\n" +
	"\x10focus_pane_below\x18\a \x01(\v2\x1b.bento.reports.v1.ActionUseR\x0efocusPaneBelow\x128\n" +
	"\tnext_pane\x18\b \x01(\v2\x1b.bento.reports.v1.ActionUseR\bnextPane\x128\n" +
	"\tzoom_pane\x18\t \x01(\v2\x1b.bento.reports.v1.ActionUseR\bzoomPane\x12:\n" +
	"\n" +
	"close_pane\x18\n" +
	" \x01(\v2\x1b.bento.reports.v1.ActionUseR\tclosePane\"\x93\x05\n" +
	"\x10FileTreesActions\x12>\n" +
	"\ffilter_files\x18\x01 \x01(\v2\x1b.bento.reports.v1.ActionUseR\vfilterFiles\x12I\n" +
	"\x12select_opened_file\x18\x02 \x01(\v2\x1b.bento.reports.v1.ActionUseR\x10selectOpenedFile\x126\n" +
	"\bnew_file\x18\x03 \x01(\v2\x1b.bento.reports.v1.ActionUseR\anewFile\x12<\n" +
	"\vpaste_files\x18\x04 \x01(\v2\x1b.bento.reports.v1.ActionUseR\n" +
	"pasteFiles\x123\n" +
	"\x06rename\x18\x05 \x01(\v2\x1b.bento.reports.v1.ActionUseR\x06rename\x123\n" +
	"\x06delete\x18\x06 \x01(\v2\x1b.bento.reports.v1.ActionUseR\x06delete\x12?\n" +
	"\rmove_to_trash\x18\a \x01(\v2\x1b.bento.reports.v1.ActionUseR\vmoveToTrash\x12-\n" +
	"\x03cut\x18\b \x01(\v2\x1b.bento.reports.v1.ActionUseR\x03cut\x12/\n" +
	"\x04copy\x18\t \x01(\v2\x1b.bento.reports.v1.ActionUseR\x04copy\x128\n" +
	"\tmove_here\x18\n" +
	" \x01(\v2\x1b.bento.reports.v1.ActionUseR\bmoveHere\x129\n" +
	"\tduplicate\x18\v \x01(\v2\x1b.bento.reports.v1.ActionUseR\tduplicate\"\xf2\x01\n" +
	"\rWindowActions\x12G\n" +
	"\x11zoom_interface_in\x18\x01 \x01(\v2\x1b.bento.reports.v1.ActionUseR\x0fzoomInterfaceIn\x12I\n" +
	"\x12zoom_interface_out\x18\x02 \x01(\v2\x1b.bento.reports.v1.ActionUseR\x10zoomInterfaceOut\x12M\n" +
	"\x14reset_interface_zoom\x18\x03 \x01(\v2\x1b.bento.reports.v1.ActionUseR\x12resetInterfaceZoom\"\x84\b\n" +
	"\rCommitActions\x12I\n" +
	"\x12commit_tool_window\x18\x01 \x01(\v2\x1b.bento.reports.v1.ActionUseR\x10commitToolWindow\x12L\n" +
	"\x14go_to_commit_message\x18\x02 \x01(\v2\x1b.bento.reports.v1.ActionUseR\x11goToCommitMessage\x12/\n" +
	"\x04push\x18\x03 \x01(\v2\x1b.bento.reports.v1.ActionUseR\x04push\x123\n" +
	"\x06commit\x18\x04 \x01(\v2\x1b.bento.reports.v1.ActionUseR\x06commit\x12C\n" +
	"\x0fcommit_and_push\x18\x05 \x01(\v2\x1b.bento.reports.v1.ActionUseR\rcommitAndPush\x128\n" +
	"\tshow_diff\x18\x06 \x01(\v2\x1b.bento.reports.v1.ActionUseR\bshowDiff\x127\n" +
	"\brollback\x18\a \x01(\v2\x1b.bento.reports.v1.ActionUseR\brollback\x12>\n" +
	"\fdelete_files\x18\b \x01(\v2\x1b.bento.reports.v1.ActionUseR\vdeleteFiles\x12G\n" +
	"\x11include_in_commit\x18\t \x01(\v2\x1b.bento.reports.v1.ActionUseR\x0fincludeInCommit\x129\n" +
	"\n" +
	"add_to_git\x18\n" +
	" \x01(\v2\x1b.bento.reports.v1.ActionUseR\baddToGit\x12=\n" +
	"\fkeep_on_disk\x18\v \x01(\v2\x1b.bento.reports.v1.ActionUseR\n" +
	"keepOnDisk\x12E\n" +
	"\x10add_to_gitignore\x18\f \x01(\v2\x1b.bento.reports.v1.ActionUseR\x0eaddToGitignore\x12?\n" +
	"\rignore_for_me\x18\r \x01(\v2\x1b.bento.reports.v1.ActionUseR\vignoreForMe\x12:\n" +
	"\n" +
	"expand_all\x18\x0e \x01(\v2\x1b.bento.reports.v1.ActionUseR\texpandAll\x12>\n" +
	"\fcollapse_all\x18\x0f \x01(\v2\x1b.bento.reports.v1.ActionUseR\vcollapseAll\x125\n" +
	"\arefresh\x18\x10 \x01(\v2\x1b.bento.reports.v1.ActionUseR\arefresh\"\x99\x06\n" +
	"\vShipActions\x12>\n" +
	"\fship_approve\x18\x01 \x01(\v2\x1b.bento.reports.v1.ActionUseR\vshipApprove\x12S\n" +
	"\x18ship_send_notes_to_agent\x18\x02 \x01(\v2\x1b.bento.reports.v1.ActionUseR\x14shipSendNotesToAgent\x12X\n" +
	"\x1bship_send_back_to_the_agent\x18\x03 \x01(\v2\x1b.bento.reports.v1.ActionUseR\x16shipSendBackToTheAgent\x12A\n" +
	"\x0eship_next_view\x18\x04 \x01(\v2\x1b.bento.reports.v1.ActionUseR\fshipNextView\x12A\n" +
	"\x0eship_next_step\x18\x05 \x01(\v2\x1b.bento.reports.v1.ActionUseR\fshipNextStep\x12I\n" +
	"\x12ship_previous_step\x18\x06 \x01(\v2\x1b.bento.reports.v1.ActionUseR\x10shipPreviousStep\x12/\n" +
	"\x04ship\x18\a \x01(\v2\x1b.bento.reports.v1.ActionUseR\x04ship\x12M\n" +
	"\x15ask_the_agent_to_ship\x18\b \x01(\v2\x1b.bento.reports.v1.ActionUseR\x11askTheAgentToShip\x128\n" +
	"\tship_show\x18\t \x01(\v2\x1b.bento.reports.v1.ActionUseR\bshipShow\x12I\n" +
	"\x12ship_reword_commit\x18\n" +
	" \x01(\v2\x1b.bento.reports.v1.ActionUseR\x10shipRewordCommit\x12E\n" +
	"\x10ship_undo_commit\x18\v \x01(\v2\x1b.bento.reports.v1.ActionUseR\x0eshipUndoCommit\"\xa7\f\n" +
	"\x13PullRequestsActions\x12>\n" +
	"\fdelete_files\x18\x01 \x01(\v2\x1b.bento.reports.v1.ActionUseR\vdeleteFiles\x12V\n" +
	"\x19pull_requests_tool_window\x18\x02 \x01(\v2\x1b.bento.reports.v1.ActionUseR\x16pullRequestsToolWindow\x12K\n" +
	"\x13create_pull_request\x18\x03 \x01(\v2\x1b.bento.reports.v1.ActionUseR\x11createPullRequest\x12O\n" +
	"\x15refresh_pull_requests\x18\x04 \x01(\v2\x1b.bento.reports.v1.ActionUseR\x13refreshPullRequests\x12S\n" +
	"\x18open_on_github_or_gitlab\x18\x05 \x01(\v2\x1b.bento.reports.v1.ActionUseR\x14openOnGithubOrGitlab\x12`\n" +
	"\x1eopen_pull_request_conversation\x18\x06 \x01(\v2\x1b.bento.reports.v1.ActionUseR\x1bopenPullRequestConversation\x12W\n" +
	"\x1asend_pull_request_to_agent\x18\a \x01(\v2\x1b.bento.reports.v1.ActionUseR\x16sendPullRequestToAgent\x12E\n" +
	"\x10convert_to_draft\x18\b \x01(\v2\x1b.bento.reports.v1.ActionUseR\x0econvertToDraft\x12E\n" +
	"\x10ready_for_review\x18\t \x01(\v2\x1b.bento.reports.v1.ActionUseR\x0ereadyForReview\x12G\n" +
	"\x11re_request_review\x18\n" +
	" \x01(\v2\x1b.bento.reports.v1.ActionUseR\x0freRequestReview\x12I\n" +
	"\x12close_pull_request\x18\v \x01(\v2\x1b.bento.reports.v1.ActionUseR\x10closePullRequest\x12K\n" +
	"\x13reopen_pull_request\x18\f \x01(\v2\x1b.bento.reports.v1.ActionUseR\x11reopenPullRequest\x12G\n" +
	"\x11edit_pull_request\x18\r \x01(\v2\x1b.bento.reports.v1.ActionUseR\x0feditPullRequest\x12H\n" +
	"\x12re_run_failed_jobs\x18\x0e \x01(\v2\x1b.bento.reports.v1.ActionUseR\x0freRunFailedJobs\x12>\n" +
	"\frun_workflow\x18\x0f \x01(\v2\x1b.bento.reports.v1.ActionUseR\vrunWorkflow\x12I\n" +
	"\x12hide_changed_lines\x18\x14 \x01(\v2\x1b.bento.reports.v1.ActionUseR\x10hideChangedLines\x12I\n" +
	"\x12show_changed_lines\x18\x15 \x01(\v2\x1b.bento.reports.v1.ActionUseR\x10showChangedLines\x128\n" +
	"\tnew_issue\x18\x10 \x01(\v2\x1b.bento.reports.v1.ActionUseR\bnewIssue\x12<\n" +
	"\vclose_issue\x18\x11 \x01(\v2\x1b.bento.reports.v1.ActionUseR\n" +
	"closeIssue\x12>\n" +
	"\freopen_issue\x18\x12 \x01(\v2\x1b.bento.reports.v1.ActionUseR\vreopenIssue\x12:\n" +
	"\n" +
	"edit_issue\x18\x13 \x01(\v2\x1b.bento.reports.v1.ActionUseR\teditIssue\"\xeb\t\n" +
	"\vDiffActions\x12<\n" +
	"\vnext_change\x18\x01 \x01(\v2\x1b.bento.reports.v1.ActionUseR\n" +
	"nextChange\x12D\n" +
	"\x0fprevious_change\x18\x02 \x01(\v2\x1b.bento.reports.v1.ActionUseR\x0epreviousChange\x128\n" +
	"\tnext_file\x18\x03 \x01(\v2\x1b.bento.reports.v1.ActionUseR\bnextFile\x12@\n" +
	"\rprevious_file\x18\x04 \x01(\v2\x1b.bento.reports.v1.ActionUseR\fpreviousFile\x12Q\n" +
	"\x17unified_or_side_by_side\x18\x05 \x01(\v2\x1b.bento.reports.v1.ActionUseR\x13unifiedOrSideBySide\x12X\n" +
	"\x1aexpand_all_unchanged_lines\x18\x06 \x01(\v2\x1b.bento.reports.v1.ActionUseR\x17expandAllUnchangedLines\x12I\n" +
	"\x12next_unseen_change\x18\a \x01(\v2\x1b.bento.reports.v1.ActionUseR\x10nextUnseenChange\x12Q\n" +
	"\x16previous_unseen_change\x18\b \x01(\v2\x1b.bento.reports.v1.ActionUseR\x14previousUnseenChange\x12E\n" +
	"\x10comment_on_lines\x18\t \x01(\v2\x1b.bento.reports.v1.ActionUseR\x0ecommentOnLines\x12F\n" +
	"\x10rollback_changes\x18\n" +
	" \x01(\v2\x1b.bento.reports.v1.ActionUseR\x0frollbackChanges\x12K\n" +
	"\x13compare_two_commits\x18\v \x01(\v2\x1b.bento.reports.v1.ActionUseR\x11compareTwoCommits\x12E\n" +
	"\x10show_all_commits\x18\f \x01(\v2\x1b.bento.reports.v1.ActionUseR\x0eshowAllCommits\x12I\n" +
	"\x12increase_font_size\x18\r \x01(\v2\x1b.bento.reports.v1.ActionUseR\x10increaseFontSize\x12I\n" +
	"\x12decrease_font_size\x18\x0e \x01(\v2\x1b.bento.reports.v1.ActionUseR\x10decreaseFontSize\x12C\n" +
	"\x0freset_font_size\x18\x0f \x01(\v2\x1b.bento.reports.v1.ActionUseR\rresetFontSize\x12C\n" +
	"\x0fsoft_wrap_lines\x18\x10 \x01(\v2\x1b.bento.reports.v1.ActionUseR\rsoftWrapLines\x12N\n" +
	"\x15agent_beside_the_diff\x18\x11 \x01(\v2\x1b.bento.reports.v1.ActionUseR\x12agentBesideTheDiff\"\xea\x02\n" +
	"\rReviewActions\x123\n" +
	"\x06outbox\x18\x01 \x01(\v2\x1b.bento.reports.v1.ActionUseR\x06outbox\x12Z\n" +
	"\x1cmark_reviewed_and_go_to_next\x18\x02 \x01(\v2\x1b.bento.reports.v1.ActionUseR\x17markReviewedAndGoToNext\x12J\n" +
	"\x13send_batch_to_agent\x18\x03 \x01(\v2\x1b.bento.reports.v1.ActionUseR\x10sendBatchToAgent\x12:\n" +
	"\n" +
	"show_batch\x18\x04 \x01(\v2\x1b.bento.reports.v1.ActionUseR\tshowBatch\x12@\n" +
	"\rdiscard_batch\x18\x05 \x01(\v2\x1b.bento.reports.v1.ActionUseR\fdiscardBatch\"\xff\x02\n" +
	"\x10ConciergeActions\x12O\n" +
	"\x15concierge_tool_window\x18\x01 \x01(\v2\x1b.bento.reports.v1.ActionUseR\x13conciergeToolWindow\x12G\n" +
	"\x11ask_the_concierge\x18\x05 \x01(\v2\x1b.bento.reports.v1.ActionUseR\x0faskTheConcierge\x12Z\n" +
	"\x1breview_proposal_in_settings\x18\x03 \x01(\v2\x1b.bento.reports.v1.ActionUseR\x18reviewProposalInSettings\x12`\n" +
	"\x1fset_up_bento_with_the_concierge\x18\x04 \x01(\v2\x1b.bento.reports.v1.ActionUseR\x1asetUpBentoWithTheConciergeJ\x04\b\x02\x10\x03R\rask_concierge\"\x9a\x19\n" +
	"\rEditorActions\x129\n" +
	"\n" +
	"go_to_file\x18\x01 \x01(\v2\x1b.bento.reports.v1.ActionUseR\bgoToFile\x12?\n" +
	"\rfind_in_files\x18\x02 \x01(\v2\x1b.bento.reports.v1.ActionUseR\vfindInFiles\x12E\n" +
	"\x10new_scratch_file\x18\x03 \x01(\v2\x1b.bento.reports.v1.ActionUseR\x0enewScratchFile\x12/\n" +
	"\x04save\x18\x04 \x01(\v2\x1b.bento.reports.v1.ActionUseR\x04save\x129\n" +
	"\n" +
	"go_to_line\x18\x05 \x01(\v2\x1b.bento.reports.v1.ActionUseR\bgoToLine\x125\n" +
	"\areplace\x18\x06 \x01(\v2\x1b.bento.reports.v1.ActionUseR\areplace\x128\n" +
	"\tfind_next\x18\a \x01(\v2\x1b.bento.reports.v1.ActionUseR\bfindNext\x12@\n" +
	"\rfind_previous\x18\b \x01(\v2\x1b.bento.reports.v1.ActionUseR\ffindPrevious\x12Z\n" +
	"\x1bduplicate_line_or_selection\x18\t \x01(\v2\x1b.bento.reports.v1.ActionUseR\x18duplicateLineOrSelection\x12<\n" +
	"\vdelete_line\x18\n" +
	" \x01(\v2\x1b.bento.reports.v1.ActionUseR\n" +
	"deleteLine\x12=\n" +
	"\fmove_line_up\x18\v \x01(\v2\x1b.bento.reports.v1.ActionUseR\n" +
	"moveLineUp\x12A\n" +
	"\x0emove_line_down\x18\f \x01(\v2\x1b.bento.reports.v1.ActionUseR\fmoveLineDown\x12G\n" +
	"\x11move_statement_up\x18\r \x01(\v2\x1b.bento.reports.v1.ActionUseR\x0fmoveStatementUp\x12K\n" +
	"\x13move_statement_down\x18\x0e \x01(\v2\x1b.bento.reports.v1.ActionUseR\x11moveStatementDown\x12V\n" +
	"\x19comment_with_line_comment\x18\x0f \x01(\v2\x1b.bento.reports.v1.ActionUseR\x16commentWithLineComment\x12F\n" +
	"\x10extend_selection\x18\x10 \x01(\v2\x1b.bento.reports.v1.ActionUseR\x0fextendSelection\x12F\n" +
	"\x10shrink_selection\x18\x11 \x01(\v2\x1b.bento.reports.v1.ActionUseR\x0fshrinkSelection\x12e\n" +
	"!add_selection_for_next_occurrence\x18\x12 \x01(\v2\x1b.bento.reports.v1.ActionUseR\x1daddSelectionForNextOccurrence\x12L\n" +
	"\x13unselect_occurrence\x18\x13 \x01(\v2\x1b.bento.reports.v1.ActionUseR\x12unselectOccurrence\x12Q\n" +
	"\x16select_all_occurrences\x18\x14 \x01(\v2\x1b.bento.reports.v1.ActionUseR\x14selectAllOccurrences\x12G\n" +
	"\x11clone_caret_above\x18\x15 \x01(\v2\x1b.bento.reports.v1.ActionUseR\x0fcloneCaretAbove\x12G\n" +
	"\x11clone_caret_below\x18\x16 \x01(\v2\x1b.bento.reports.v1.ActionUseR\x0fcloneCaretBelow\x12G\n" +
	"\x11go_to_declaration\x18\x17 \x01(\v2\x1b.bento.reports.v1.ActionUseR\x0fgoToDeclaration\x12M\n" +
	"\x14go_to_implementation\x18\x18 \x01(\v2\x1b.bento.reports.v1.ActionUseR\x12goToImplementation\x12<\n" +
	"\vfind_usages\x18\x19 \x01(\v2\x1b.bento.reports.v1.ActionUseR\n" +
	"findUsages\x12A\n" +
	"\x0eusages_in_file\x18\x1a \x01(\v2\x1b.bento.reports.v1.ActionUseR\fusagesInFile\x12=\n" +
	"\fgo_to_symbol\x18\x1b \x01(\v2\x1b.bento.reports.v1.ActionUseR\n" +
	"goToSymbol\x12E\n" +
	"\x10comment_on_lines\x18\x1c \x01(\v2\x1b.bento.reports.v1.ActionUseR\x0ecommentOnLines\x12J\n" +
	"\x12show_documentation\x18- \x01(\v2\x1b.bento.reports.v1.ActionUseR\x11showDocumentation\x12@\n" +
	"\rreformat_code\x18+ \x01(\v2\x1b.bento.reports.v1.ActionUseR\freformatCode\x12@\n" +
	"\rreformat_file\x18, \x01(\v2\x1b.bento.reports.v1.ActionUseR\freformatFile\x12B\n" +
	"\x0erollback_lines\x18\x1d \x01(\v2\x1b.bento.reports.v1.ActionUseR\rrollbackLines\x12<\n" +
	"\vnext_change\x18\x1e \x01(\v2\x1b.bento.reports.v1.ActionUseR\n" +
	"nextChange\x12R\n" +
	"\x17annotate_with_git_blame\x18\x1f \x01(\v2\x1b.bento.reports.v1.ActionUseR\x14annotateWithGitBlame\x12D\n" +
	"\x0fprevious_change\x18  \x01(\v2\x1b.bento.reports.v1.ActionUseR\x0epreviousChange\x12I\n" +
	"\x12increase_font_size\x18! \x01(\v2\x1b.bento.reports.v1.ActionUseR\x10increaseFontSize\x12I\n" +
	"\x12decrease_font_size\x18\" \x01(\v2\x1b.bento.reports.v1.ActionUseR\x10decreaseFontSize\x12C\n" +
	"\x0freset_font_size\x18# \x01(\v2\x1b.bento.reports.v1.ActionUseR\rresetFontSize\x12C\n" +
	"\x0fsoft_wrap_lines\x18$ \x01(\v2\x1b.bento.reports.v1.ActionUseR\rsoftWrapLines\x12U\n" +
	"\x18toggle_rendered_markdown\x18% \x01(\v2\x1b.bento.reports.v1.ActionUseR\x16toggleRenderedMarkdown\x12I\n" +
	"\x12toggle_vim_motions\x18& \x01(\v2\x1b.bento.reports.v1.ActionUseR\x10toggleVimMotions\x12T\n" +
	"\x18show_language_server_log\x18) \x01(\v2\x1b.bento.reports.v1.ActionUseR\x15showLanguageServerLog\x12N\n" +
	"\x15show_problems_in_code\x18* \x01(\v2\x1b.bento.reports.v1.ActionUseR\x12showProblemsInCode\x12?\n" +
	"\rshow_vim_keys\x18' \x01(\v2\x1b.bento.reports.v1.ActionUseR\vshowVimKeys\x12?\n" +
	"\rkeep_tab_open\x18( \x01(\v2\x1b.bento.reports.v1.ActionUseR\vkeepTabOpen\"N\n" +
	"\x0fMarkdownActions\x12;\n" +
	"\n" +
	"formatting\x18\x01 \x01(\v2\x1b.bento.reports.v1.ActionUseR\n" +
	"formattingB<Z:github.com/ThreeDotsLabs/bento/internal/analytics/reportpbb\x06proto3"

var (
	file_bento_reports_v1_actions_proto_rawDescOnce sync.Once
	file_bento_reports_v1_actions_proto_rawDescData []byte
)

func file_bento_reports_v1_actions_proto_rawDescGZIP() []byte {
	file_bento_reports_v1_actions_proto_rawDescOnce.Do(func() {
		file_bento_reports_v1_actions_proto_rawDescData = protoimpl.X.CompressGZIP(unsafe.Slice(unsafe.StringData(file_bento_reports_v1_actions_proto_rawDesc), len(file_bento_reports_v1_actions_proto_rawDesc)))
	})
	return file_bento_reports_v1_actions_proto_rawDescData
}

var file_bento_reports_v1_actions_proto_msgTypes = make([]protoimpl.MessageInfo, 23)
var file_bento_reports_v1_actions_proto_goTypes = []any{
	(*Actions)(nil),
	(*ActionUse)(nil),
	(*SpacesActions)(nil),
	(*WorktreesActions)(nil),
	(*TabsActions)(nil),
	(*AgentsActions)(nil),
	(*ToolWindowsActions)(nil),
	(*UsageActions)(nil),
	(*NavigationActions)(nil),
	(*OverviewActions)(nil),
	(*RemoteEnvironmentsActions)(nil),
	(*TerminalActions)(nil),
	(*PanesActions)(nil),
	(*FileTreesActions)(nil),
	(*WindowActions)(nil),
	(*CommitActions)(nil),
	(*ShipActions)(nil),
	(*PullRequestsActions)(nil),
	(*DiffActions)(nil),
	(*ReviewActions)(nil),
	(*ConciergeActions)(nil),
	(*EditorActions)(nil),
	(*MarkdownActions)(nil),
}
var file_bento_reports_v1_actions_proto_depIdxs = []int32{
	2,
	3,
	4,
	5,
	6,
	7,
	8,
	9,
	10,
	11,
	12,
	13,
	14,
	15,
	16,
	17,
	18,
	19,
	20,
	21,
	22,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	1,
	334,
	334,
	334,
	334,
	0,
}

func init() { file_bento_reports_v1_actions_proto_init() }
func file_bento_reports_v1_actions_proto_init() {
	if File_bento_reports_v1_actions_proto != nil {
		return
	}
	type x struct{}
	out := protoimpl.TypeBuilder{
		File: protoimpl.DescBuilder{
			GoPackagePath: reflect.TypeOf(x{}).PkgPath(),
			RawDescriptor: unsafe.Slice(unsafe.StringData(file_bento_reports_v1_actions_proto_rawDesc), len(file_bento_reports_v1_actions_proto_rawDesc)),
			NumEnums:      0,
			NumMessages:   23,
			NumExtensions: 0,
			NumServices:   0,
		},
		GoTypes:           file_bento_reports_v1_actions_proto_goTypes,
		DependencyIndexes: file_bento_reports_v1_actions_proto_depIdxs,
		MessageInfos:      file_bento_reports_v1_actions_proto_msgTypes,
	}.Build()
	File_bento_reports_v1_actions_proto = out.File
	file_bento_reports_v1_actions_proto_goTypes = nil
	file_bento_reports_v1_actions_proto_depIdxs = nil
}
