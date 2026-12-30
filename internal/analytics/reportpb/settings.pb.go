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

type TabsCloseGraceSetting int32

const (
	TabsCloseGraceSetting_TABS_CLOSE_GRACE_SETTING_UNSPECIFIED TabsCloseGraceSetting = 0
	TabsCloseGraceSetting_TABS_CLOSE_GRACE_SETTING_OFF         TabsCloseGraceSetting = 1
	TabsCloseGraceSetting_TABS_CLOSE_GRACE_SETTING_10_SECONDS  TabsCloseGraceSetting = 2
	TabsCloseGraceSetting_TABS_CLOSE_GRACE_SETTING_1_MINUTE    TabsCloseGraceSetting = 3
	TabsCloseGraceSetting_TABS_CLOSE_GRACE_SETTING_5_MINUTES   TabsCloseGraceSetting = 4
)

var (
	TabsCloseGraceSetting_name = map[int32]string{
		0: "TABS_CLOSE_GRACE_SETTING_UNSPECIFIED",
		1: "TABS_CLOSE_GRACE_SETTING_OFF",
		2: "TABS_CLOSE_GRACE_SETTING_10_SECONDS",
		3: "TABS_CLOSE_GRACE_SETTING_1_MINUTE",
		4: "TABS_CLOSE_GRACE_SETTING_5_MINUTES",
	}
	TabsCloseGraceSetting_value = map[string]int32{
		"TABS_CLOSE_GRACE_SETTING_UNSPECIFIED": 0,
		"TABS_CLOSE_GRACE_SETTING_OFF":         1,
		"TABS_CLOSE_GRACE_SETTING_10_SECONDS":  2,
		"TABS_CLOSE_GRACE_SETTING_1_MINUTE":    3,
		"TABS_CLOSE_GRACE_SETTING_5_MINUTES":   4,
	}
)

func (x TabsCloseGraceSetting) Enum() *TabsCloseGraceSetting {
	p := new(TabsCloseGraceSetting)
	*p = x
	return p
}

func (x TabsCloseGraceSetting) String() string {
	return protoimpl.X.EnumStringOf(x.Descriptor(), protoreflect.EnumNumber(x))
}

func (TabsCloseGraceSetting) Descriptor() protoreflect.EnumDescriptor {
	return file_bento_reports_v1_settings_proto_enumTypes[0].Descriptor()
}

func (TabsCloseGraceSetting) Type() protoreflect.EnumType {
	return &file_bento_reports_v1_settings_proto_enumTypes[0]
}

func (x TabsCloseGraceSetting) Number() protoreflect.EnumNumber {
	return protoreflect.EnumNumber(x)
}

func (TabsCloseGraceSetting) EnumDescriptor() ([]byte, []int) {
	return file_bento_reports_v1_settings_proto_rawDescGZIP(), []int{0}
}

type AgentsSleepAfterSetting int32

const (
	AgentsSleepAfterSetting_AGENTS_SLEEP_AFTER_SETTING_UNSPECIFIED AgentsSleepAfterSetting = 0
	AgentsSleepAfterSetting_AGENTS_SLEEP_AFTER_SETTING_NEVER       AgentsSleepAfterSetting = 1
	AgentsSleepAfterSetting_AGENTS_SLEEP_AFTER_SETTING_30_MINUTES  AgentsSleepAfterSetting = 2
	AgentsSleepAfterSetting_AGENTS_SLEEP_AFTER_SETTING_1_HOUR      AgentsSleepAfterSetting = 3
	AgentsSleepAfterSetting_AGENTS_SLEEP_AFTER_SETTING_4_HOURS     AgentsSleepAfterSetting = 4
	AgentsSleepAfterSetting_AGENTS_SLEEP_AFTER_SETTING_1_DAY       AgentsSleepAfterSetting = 5
)

var (
	AgentsSleepAfterSetting_name = map[int32]string{
		0: "AGENTS_SLEEP_AFTER_SETTING_UNSPECIFIED",
		1: "AGENTS_SLEEP_AFTER_SETTING_NEVER",
		2: "AGENTS_SLEEP_AFTER_SETTING_30_MINUTES",
		3: "AGENTS_SLEEP_AFTER_SETTING_1_HOUR",
		4: "AGENTS_SLEEP_AFTER_SETTING_4_HOURS",
		5: "AGENTS_SLEEP_AFTER_SETTING_1_DAY",
	}
	AgentsSleepAfterSetting_value = map[string]int32{
		"AGENTS_SLEEP_AFTER_SETTING_UNSPECIFIED": 0,
		"AGENTS_SLEEP_AFTER_SETTING_NEVER":       1,
		"AGENTS_SLEEP_AFTER_SETTING_30_MINUTES":  2,
		"AGENTS_SLEEP_AFTER_SETTING_1_HOUR":      3,
		"AGENTS_SLEEP_AFTER_SETTING_4_HOURS":     4,
		"AGENTS_SLEEP_AFTER_SETTING_1_DAY":       5,
	}
)

func (x AgentsSleepAfterSetting) Enum() *AgentsSleepAfterSetting {
	p := new(AgentsSleepAfterSetting)
	*p = x
	return p
}

func (x AgentsSleepAfterSetting) String() string {
	return protoimpl.X.EnumStringOf(x.Descriptor(), protoreflect.EnumNumber(x))
}

func (AgentsSleepAfterSetting) Descriptor() protoreflect.EnumDescriptor {
	return file_bento_reports_v1_settings_proto_enumTypes[1].Descriptor()
}

func (AgentsSleepAfterSetting) Type() protoreflect.EnumType {
	return &file_bento_reports_v1_settings_proto_enumTypes[1]
}

func (x AgentsSleepAfterSetting) Number() protoreflect.EnumNumber {
	return protoreflect.EnumNumber(x)
}

func (AgentsSleepAfterSetting) EnumDescriptor() ([]byte, []int) {
	return file_bento_reports_v1_settings_proto_rawDescGZIP(), []int{1}
}

type RestartWorkingAgentSetting int32

const (
	RestartWorkingAgentSetting_RESTART_WORKING_AGENT_SETTING_UNSPECIFIED RestartWorkingAgentSetting = 0
	RestartWorkingAgentSetting_RESTART_WORKING_AGENT_SETTING_MARK        RestartWorkingAgentSetting = 1
	RestartWorkingAgentSetting_RESTART_WORKING_AGENT_SETTING_RESUME      RestartWorkingAgentSetting = 2
	RestartWorkingAgentSetting_RESTART_WORKING_AGENT_SETTING_IDLE        RestartWorkingAgentSetting = 3
)

var (
	RestartWorkingAgentSetting_name = map[int32]string{
		0: "RESTART_WORKING_AGENT_SETTING_UNSPECIFIED",
		1: "RESTART_WORKING_AGENT_SETTING_MARK",
		2: "RESTART_WORKING_AGENT_SETTING_RESUME",
		3: "RESTART_WORKING_AGENT_SETTING_IDLE",
	}
	RestartWorkingAgentSetting_value = map[string]int32{
		"RESTART_WORKING_AGENT_SETTING_UNSPECIFIED": 0,
		"RESTART_WORKING_AGENT_SETTING_MARK":        1,
		"RESTART_WORKING_AGENT_SETTING_RESUME":      2,
		"RESTART_WORKING_AGENT_SETTING_IDLE":        3,
	}
)

func (x RestartWorkingAgentSetting) Enum() *RestartWorkingAgentSetting {
	p := new(RestartWorkingAgentSetting)
	*p = x
	return p
}

func (x RestartWorkingAgentSetting) String() string {
	return protoimpl.X.EnumStringOf(x.Descriptor(), protoreflect.EnumNumber(x))
}

func (RestartWorkingAgentSetting) Descriptor() protoreflect.EnumDescriptor {
	return file_bento_reports_v1_settings_proto_enumTypes[2].Descriptor()
}

func (RestartWorkingAgentSetting) Type() protoreflect.EnumType {
	return &file_bento_reports_v1_settings_proto_enumTypes[2]
}

func (x RestartWorkingAgentSetting) Number() protoreflect.EnumNumber {
	return protoreflect.EnumNumber(x)
}

func (RestartWorkingAgentSetting) EnumDescriptor() ([]byte, []int) {
	return file_bento_reports_v1_settings_proto_rawDescGZIP(), []int{2}
}

type KeymapPresetSetting int32

const (
	KeymapPresetSetting_KEYMAP_PRESET_SETTING_UNSPECIFIED KeymapPresetSetting = 0
	KeymapPresetSetting_KEYMAP_PRESET_SETTING_JETBRAINS   KeymapPresetSetting = 1
	KeymapPresetSetting_KEYMAP_PRESET_SETTING_PREFIX      KeymapPresetSetting = 2
)

var (
	KeymapPresetSetting_name = map[int32]string{
		0: "KEYMAP_PRESET_SETTING_UNSPECIFIED",
		1: "KEYMAP_PRESET_SETTING_JETBRAINS",
		2: "KEYMAP_PRESET_SETTING_PREFIX",
	}
	KeymapPresetSetting_value = map[string]int32{
		"KEYMAP_PRESET_SETTING_UNSPECIFIED": 0,
		"KEYMAP_PRESET_SETTING_JETBRAINS":   1,
		"KEYMAP_PRESET_SETTING_PREFIX":      2,
	}
)

func (x KeymapPresetSetting) Enum() *KeymapPresetSetting {
	p := new(KeymapPresetSetting)
	*p = x
	return p
}

func (x KeymapPresetSetting) String() string {
	return protoimpl.X.EnumStringOf(x.Descriptor(), protoreflect.EnumNumber(x))
}

func (KeymapPresetSetting) Descriptor() protoreflect.EnumDescriptor {
	return file_bento_reports_v1_settings_proto_enumTypes[3].Descriptor()
}

func (KeymapPresetSetting) Type() protoreflect.EnumType {
	return &file_bento_reports_v1_settings_proto_enumTypes[3]
}

func (x KeymapPresetSetting) Number() protoreflect.EnumNumber {
	return protoreflect.EnumNumber(x)
}

func (KeymapPresetSetting) EnumDescriptor() ([]byte, []int) {
	return file_bento_reports_v1_settings_proto_rawDescGZIP(), []int{3}
}

type TerminalTypedAgentsSetting int32

const (
	TerminalTypedAgentsSetting_TERMINAL_TYPED_AGENTS_SETTING_UNSPECIFIED TerminalTypedAgentsSetting = 0
	TerminalTypedAgentsSetting_TERMINAL_TYPED_AGENTS_SETTING_AGENTS      TerminalTypedAgentsSetting = 1
	TerminalTypedAgentsSetting_TERMINAL_TYPED_AGENTS_SETTING_TYPED       TerminalTypedAgentsSetting = 2
)

var (
	TerminalTypedAgentsSetting_name = map[int32]string{
		0: "TERMINAL_TYPED_AGENTS_SETTING_UNSPECIFIED",
		1: "TERMINAL_TYPED_AGENTS_SETTING_AGENTS",
		2: "TERMINAL_TYPED_AGENTS_SETTING_TYPED",
	}
	TerminalTypedAgentsSetting_value = map[string]int32{
		"TERMINAL_TYPED_AGENTS_SETTING_UNSPECIFIED": 0,
		"TERMINAL_TYPED_AGENTS_SETTING_AGENTS":      1,
		"TERMINAL_TYPED_AGENTS_SETTING_TYPED":       2,
	}
)

func (x TerminalTypedAgentsSetting) Enum() *TerminalTypedAgentsSetting {
	p := new(TerminalTypedAgentsSetting)
	*p = x
	return p
}

func (x TerminalTypedAgentsSetting) String() string {
	return protoimpl.X.EnumStringOf(x.Descriptor(), protoreflect.EnumNumber(x))
}

func (TerminalTypedAgentsSetting) Descriptor() protoreflect.EnumDescriptor {
	return file_bento_reports_v1_settings_proto_enumTypes[4].Descriptor()
}

func (TerminalTypedAgentsSetting) Type() protoreflect.EnumType {
	return &file_bento_reports_v1_settings_proto_enumTypes[4]
}

func (x TerminalTypedAgentsSetting) Number() protoreflect.EnumNumber {
	return protoreflect.EnumNumber(x)
}

func (TerminalTypedAgentsSetting) EnumDescriptor() ([]byte, []int) {
	return file_bento_reports_v1_settings_proto_rawDescGZIP(), []int{4}
}

type EditorOpenInSetting int32

const (
	EditorOpenInSetting_EDITOR_OPEN_IN_SETTING_UNSPECIFIED EditorOpenInSetting = 0
	EditorOpenInSetting_EDITOR_OPEN_IN_SETTING_PREVIEW     EditorOpenInSetting = 1
	EditorOpenInSetting_EDITOR_OPEN_IN_SETTING_NEW_TAB     EditorOpenInSetting = 2
)

var (
	EditorOpenInSetting_name = map[int32]string{
		0: "EDITOR_OPEN_IN_SETTING_UNSPECIFIED",
		1: "EDITOR_OPEN_IN_SETTING_PREVIEW",
		2: "EDITOR_OPEN_IN_SETTING_NEW_TAB",
	}
	EditorOpenInSetting_value = map[string]int32{
		"EDITOR_OPEN_IN_SETTING_UNSPECIFIED": 0,
		"EDITOR_OPEN_IN_SETTING_PREVIEW":     1,
		"EDITOR_OPEN_IN_SETTING_NEW_TAB":     2,
	}
)

func (x EditorOpenInSetting) Enum() *EditorOpenInSetting {
	p := new(EditorOpenInSetting)
	*p = x
	return p
}

func (x EditorOpenInSetting) String() string {
	return protoimpl.X.EnumStringOf(x.Descriptor(), protoreflect.EnumNumber(x))
}

func (EditorOpenInSetting) Descriptor() protoreflect.EnumDescriptor {
	return file_bento_reports_v1_settings_proto_enumTypes[5].Descriptor()
}

func (EditorOpenInSetting) Type() protoreflect.EnumType {
	return &file_bento_reports_v1_settings_proto_enumTypes[5]
}

func (x EditorOpenInSetting) Number() protoreflect.EnumNumber {
	return protoreflect.EnumNumber(x)
}

func (EditorOpenInSetting) EnumDescriptor() ([]byte, []int) {
	return file_bento_reports_v1_settings_proto_rawDescGZIP(), []int{5}
}

type EditorAutosaveSetting int32

const (
	EditorAutosaveSetting_EDITOR_AUTOSAVE_SETTING_UNSPECIFIED                     EditorAutosaveSetting = 0
	EditorAutosaveSetting_EDITOR_AUTOSAVE_SETTING_ON_SWITCH_IDLE_CLOSE_AND_COMMIT EditorAutosaveSetting = 1
	EditorAutosaveSetting_EDITOR_AUTOSAVE_SETTING_DELAY                           EditorAutosaveSetting = 2
	EditorAutosaveSetting_EDITOR_AUTOSAVE_SETTING_FOCUS                           EditorAutosaveSetting = 3
	EditorAutosaveSetting_EDITOR_AUTOSAVE_SETTING_WINDOW                          EditorAutosaveSetting = 4
	EditorAutosaveSetting_EDITOR_AUTOSAVE_SETTING_OFF                             EditorAutosaveSetting = 5
)

var (
	EditorAutosaveSetting_name = map[int32]string{
		0: "EDITOR_AUTOSAVE_SETTING_UNSPECIFIED",
		1: "EDITOR_AUTOSAVE_SETTING_ON_SWITCH_IDLE_CLOSE_AND_COMMIT",
		2: "EDITOR_AUTOSAVE_SETTING_DELAY",
		3: "EDITOR_AUTOSAVE_SETTING_FOCUS",
		4: "EDITOR_AUTOSAVE_SETTING_WINDOW",
		5: "EDITOR_AUTOSAVE_SETTING_OFF",
	}
	EditorAutosaveSetting_value = map[string]int32{
		"EDITOR_AUTOSAVE_SETTING_UNSPECIFIED":                     0,
		"EDITOR_AUTOSAVE_SETTING_ON_SWITCH_IDLE_CLOSE_AND_COMMIT": 1,
		"EDITOR_AUTOSAVE_SETTING_DELAY":                           2,
		"EDITOR_AUTOSAVE_SETTING_FOCUS":                           3,
		"EDITOR_AUTOSAVE_SETTING_WINDOW":                          4,
		"EDITOR_AUTOSAVE_SETTING_OFF":                             5,
	}
)

func (x EditorAutosaveSetting) Enum() *EditorAutosaveSetting {
	p := new(EditorAutosaveSetting)
	*p = x
	return p
}

func (x EditorAutosaveSetting) String() string {
	return protoimpl.X.EnumStringOf(x.Descriptor(), protoreflect.EnumNumber(x))
}

func (EditorAutosaveSetting) Descriptor() protoreflect.EnumDescriptor {
	return file_bento_reports_v1_settings_proto_enumTypes[6].Descriptor()
}

func (EditorAutosaveSetting) Type() protoreflect.EnumType {
	return &file_bento_reports_v1_settings_proto_enumTypes[6]
}

func (x EditorAutosaveSetting) Number() protoreflect.EnumNumber {
	return protoreflect.EnumNumber(x)
}

func (EditorAutosaveSetting) EnumDescriptor() ([]byte, []int) {
	return file_bento_reports_v1_settings_proto_rawDescGZIP(), []int{6}
}

type MarkdownOpensInSetting int32

const (
	MarkdownOpensInSetting_MARKDOWN_OPENS_IN_SETTING_UNSPECIFIED MarkdownOpensInSetting = 0
	MarkdownOpensInSetting_MARKDOWN_OPENS_IN_SETTING_RENDERED    MarkdownOpensInSetting = 1
	MarkdownOpensInSetting_MARKDOWN_OPENS_IN_SETTING_LIVE        MarkdownOpensInSetting = 4
	MarkdownOpensInSetting_MARKDOWN_OPENS_IN_SETTING_SPLIT       MarkdownOpensInSetting = 2
	MarkdownOpensInSetting_MARKDOWN_OPENS_IN_SETTING_SOURCE      MarkdownOpensInSetting = 3
)

var (
	MarkdownOpensInSetting_name = map[int32]string{
		0: "MARKDOWN_OPENS_IN_SETTING_UNSPECIFIED",
		1: "MARKDOWN_OPENS_IN_SETTING_RENDERED",
		4: "MARKDOWN_OPENS_IN_SETTING_LIVE",
		2: "MARKDOWN_OPENS_IN_SETTING_SPLIT",
		3: "MARKDOWN_OPENS_IN_SETTING_SOURCE",
	}
	MarkdownOpensInSetting_value = map[string]int32{
		"MARKDOWN_OPENS_IN_SETTING_UNSPECIFIED": 0,
		"MARKDOWN_OPENS_IN_SETTING_RENDERED":    1,
		"MARKDOWN_OPENS_IN_SETTING_LIVE":        4,
		"MARKDOWN_OPENS_IN_SETTING_SPLIT":       2,
		"MARKDOWN_OPENS_IN_SETTING_SOURCE":      3,
	}
)

func (x MarkdownOpensInSetting) Enum() *MarkdownOpensInSetting {
	p := new(MarkdownOpensInSetting)
	*p = x
	return p
}

func (x MarkdownOpensInSetting) String() string {
	return protoimpl.X.EnumStringOf(x.Descriptor(), protoreflect.EnumNumber(x))
}

func (MarkdownOpensInSetting) Descriptor() protoreflect.EnumDescriptor {
	return file_bento_reports_v1_settings_proto_enumTypes[7].Descriptor()
}

func (MarkdownOpensInSetting) Type() protoreflect.EnumType {
	return &file_bento_reports_v1_settings_proto_enumTypes[7]
}

func (x MarkdownOpensInSetting) Number() protoreflect.EnumNumber {
	return protoreflect.EnumNumber(x)
}

func (MarkdownOpensInSetting) EnumDescriptor() ([]byte, []int) {
	return file_bento_reports_v1_settings_proto_rawDescGZIP(), []int{7}
}

type DiffLiveChangesSetting int32

const (
	DiffLiveChangesSetting_DIFF_LIVE_CHANGES_SETTING_UNSPECIFIED DiffLiveChangesSetting = 0
	DiffLiveChangesSetting_DIFF_LIVE_CHANGES_SETTING_ANIMATED    DiffLiveChangesSetting = 1
	DiffLiveChangesSetting_DIFF_LIVE_CHANGES_SETTING_STATIC      DiffLiveChangesSetting = 2
	DiffLiveChangesSetting_DIFF_LIVE_CHANGES_SETTING_OFF         DiffLiveChangesSetting = 3
)

var (
	DiffLiveChangesSetting_name = map[int32]string{
		0: "DIFF_LIVE_CHANGES_SETTING_UNSPECIFIED",
		1: "DIFF_LIVE_CHANGES_SETTING_ANIMATED",
		2: "DIFF_LIVE_CHANGES_SETTING_STATIC",
		3: "DIFF_LIVE_CHANGES_SETTING_OFF",
	}
	DiffLiveChangesSetting_value = map[string]int32{
		"DIFF_LIVE_CHANGES_SETTING_UNSPECIFIED": 0,
		"DIFF_LIVE_CHANGES_SETTING_ANIMATED":    1,
		"DIFF_LIVE_CHANGES_SETTING_STATIC":      2,
		"DIFF_LIVE_CHANGES_SETTING_OFF":         3,
	}
)

func (x DiffLiveChangesSetting) Enum() *DiffLiveChangesSetting {
	p := new(DiffLiveChangesSetting)
	*p = x
	return p
}

func (x DiffLiveChangesSetting) String() string {
	return protoimpl.X.EnumStringOf(x.Descriptor(), protoreflect.EnumNumber(x))
}

func (DiffLiveChangesSetting) Descriptor() protoreflect.EnumDescriptor {
	return file_bento_reports_v1_settings_proto_enumTypes[8].Descriptor()
}

func (DiffLiveChangesSetting) Type() protoreflect.EnumType {
	return &file_bento_reports_v1_settings_proto_enumTypes[8]
}

func (x DiffLiveChangesSetting) Number() protoreflect.EnumNumber {
	return protoreflect.EnumNumber(x)
}

func (DiffLiveChangesSetting) EnumDescriptor() ([]byte, []int) {
	return file_bento_reports_v1_settings_proto_rawDescGZIP(), []int{8}
}

type ReviewGroupSetting int32

const (
	ReviewGroupSetting_REVIEW_GROUP_SETTING_UNSPECIFIED             ReviewGroupSetting = 0
	ReviewGroupSetting_REVIEW_GROUP_SETTING_NEVER                   ReviewGroupSetting = 1
	ReviewGroupSetting_REVIEW_GROUP_SETTING_ABOVE_A_NUMBER_OF_FILES ReviewGroupSetting = 2
	ReviewGroupSetting_REVIEW_GROUP_SETTING_ALWAYS                  ReviewGroupSetting = 3
)

var (
	ReviewGroupSetting_name = map[int32]string{
		0: "REVIEW_GROUP_SETTING_UNSPECIFIED",
		1: "REVIEW_GROUP_SETTING_NEVER",
		2: "REVIEW_GROUP_SETTING_ABOVE_A_NUMBER_OF_FILES",
		3: "REVIEW_GROUP_SETTING_ALWAYS",
	}
	ReviewGroupSetting_value = map[string]int32{
		"REVIEW_GROUP_SETTING_UNSPECIFIED":             0,
		"REVIEW_GROUP_SETTING_NEVER":                   1,
		"REVIEW_GROUP_SETTING_ABOVE_A_NUMBER_OF_FILES": 2,
		"REVIEW_GROUP_SETTING_ALWAYS":                  3,
	}
)

func (x ReviewGroupSetting) Enum() *ReviewGroupSetting {
	p := new(ReviewGroupSetting)
	*p = x
	return p
}

func (x ReviewGroupSetting) String() string {
	return protoimpl.X.EnumStringOf(x.Descriptor(), protoreflect.EnumNumber(x))
}

func (ReviewGroupSetting) Descriptor() protoreflect.EnumDescriptor {
	return file_bento_reports_v1_settings_proto_enumTypes[9].Descriptor()
}

func (ReviewGroupSetting) Type() protoreflect.EnumType {
	return &file_bento_reports_v1_settings_proto_enumTypes[9]
}

func (x ReviewGroupSetting) Number() protoreflect.EnumNumber {
	return protoreflect.EnumNumber(x)
}

func (ReviewGroupSetting) EnumDescriptor() ([]byte, []int) {
	return file_bento_reports_v1_settings_proto_rawDescGZIP(), []int{9}
}

type ReviewRulesIdenticalSetting int32

const (
	ReviewRulesIdenticalSetting_REVIEW_RULES_IDENTICAL_SETTING_UNSPECIFIED ReviewRulesIdenticalSetting = 0
	ReviewRulesIdenticalSetting_REVIEW_RULES_IDENTICAL_SETTING_FOLD        ReviewRulesIdenticalSetting = 1
	ReviewRulesIdenticalSetting_REVIEW_RULES_IDENTICAL_SETTING_LOWER       ReviewRulesIdenticalSetting = 2
	ReviewRulesIdenticalSetting_REVIEW_RULES_IDENTICAL_SETTING_OFF         ReviewRulesIdenticalSetting = 3
)

var (
	ReviewRulesIdenticalSetting_name = map[int32]string{
		0: "REVIEW_RULES_IDENTICAL_SETTING_UNSPECIFIED",
		1: "REVIEW_RULES_IDENTICAL_SETTING_FOLD",
		2: "REVIEW_RULES_IDENTICAL_SETTING_LOWER",
		3: "REVIEW_RULES_IDENTICAL_SETTING_OFF",
	}
	ReviewRulesIdenticalSetting_value = map[string]int32{
		"REVIEW_RULES_IDENTICAL_SETTING_UNSPECIFIED": 0,
		"REVIEW_RULES_IDENTICAL_SETTING_FOLD":        1,
		"REVIEW_RULES_IDENTICAL_SETTING_LOWER":       2,
		"REVIEW_RULES_IDENTICAL_SETTING_OFF":         3,
	}
)

func (x ReviewRulesIdenticalSetting) Enum() *ReviewRulesIdenticalSetting {
	p := new(ReviewRulesIdenticalSetting)
	*p = x
	return p
}

func (x ReviewRulesIdenticalSetting) String() string {
	return protoimpl.X.EnumStringOf(x.Descriptor(), protoreflect.EnumNumber(x))
}

func (ReviewRulesIdenticalSetting) Descriptor() protoreflect.EnumDescriptor {
	return file_bento_reports_v1_settings_proto_enumTypes[10].Descriptor()
}

func (ReviewRulesIdenticalSetting) Type() protoreflect.EnumType {
	return &file_bento_reports_v1_settings_proto_enumTypes[10]
}

func (x ReviewRulesIdenticalSetting) Number() protoreflect.EnumNumber {
	return protoreflect.EnumNumber(x)
}

func (ReviewRulesIdenticalSetting) EnumDescriptor() ([]byte, []int) {
	return file_bento_reports_v1_settings_proto_rawDescGZIP(), []int{10}
}

type ReviewRulesGeneratedSetting int32

const (
	ReviewRulesGeneratedSetting_REVIEW_RULES_GENERATED_SETTING_UNSPECIFIED ReviewRulesGeneratedSetting = 0
	ReviewRulesGeneratedSetting_REVIEW_RULES_GENERATED_SETTING_FOLD        ReviewRulesGeneratedSetting = 1
	ReviewRulesGeneratedSetting_REVIEW_RULES_GENERATED_SETTING_LOWER       ReviewRulesGeneratedSetting = 2
	ReviewRulesGeneratedSetting_REVIEW_RULES_GENERATED_SETTING_OFF         ReviewRulesGeneratedSetting = 3
)

var (
	ReviewRulesGeneratedSetting_name = map[int32]string{
		0: "REVIEW_RULES_GENERATED_SETTING_UNSPECIFIED",
		1: "REVIEW_RULES_GENERATED_SETTING_FOLD",
		2: "REVIEW_RULES_GENERATED_SETTING_LOWER",
		3: "REVIEW_RULES_GENERATED_SETTING_OFF",
	}
	ReviewRulesGeneratedSetting_value = map[string]int32{
		"REVIEW_RULES_GENERATED_SETTING_UNSPECIFIED": 0,
		"REVIEW_RULES_GENERATED_SETTING_FOLD":        1,
		"REVIEW_RULES_GENERATED_SETTING_LOWER":       2,
		"REVIEW_RULES_GENERATED_SETTING_OFF":         3,
	}
)

func (x ReviewRulesGeneratedSetting) Enum() *ReviewRulesGeneratedSetting {
	p := new(ReviewRulesGeneratedSetting)
	*p = x
	return p
}

func (x ReviewRulesGeneratedSetting) String() string {
	return protoimpl.X.EnumStringOf(x.Descriptor(), protoreflect.EnumNumber(x))
}

func (ReviewRulesGeneratedSetting) Descriptor() protoreflect.EnumDescriptor {
	return file_bento_reports_v1_settings_proto_enumTypes[11].Descriptor()
}

func (ReviewRulesGeneratedSetting) Type() protoreflect.EnumType {
	return &file_bento_reports_v1_settings_proto_enumTypes[11]
}

func (x ReviewRulesGeneratedSetting) Number() protoreflect.EnumNumber {
	return protoreflect.EnumNumber(x)
}

func (ReviewRulesGeneratedSetting) EnumDescriptor() ([]byte, []int) {
	return file_bento_reports_v1_settings_proto_rawDescGZIP(), []int{11}
}

type ReviewRulesLockSetting int32

const (
	ReviewRulesLockSetting_REVIEW_RULES_LOCK_SETTING_UNSPECIFIED ReviewRulesLockSetting = 0
	ReviewRulesLockSetting_REVIEW_RULES_LOCK_SETTING_FOLD        ReviewRulesLockSetting = 1
	ReviewRulesLockSetting_REVIEW_RULES_LOCK_SETTING_LOWER       ReviewRulesLockSetting = 2
	ReviewRulesLockSetting_REVIEW_RULES_LOCK_SETTING_OFF         ReviewRulesLockSetting = 3
)

var (
	ReviewRulesLockSetting_name = map[int32]string{
		0: "REVIEW_RULES_LOCK_SETTING_UNSPECIFIED",
		1: "REVIEW_RULES_LOCK_SETTING_FOLD",
		2: "REVIEW_RULES_LOCK_SETTING_LOWER",
		3: "REVIEW_RULES_LOCK_SETTING_OFF",
	}
	ReviewRulesLockSetting_value = map[string]int32{
		"REVIEW_RULES_LOCK_SETTING_UNSPECIFIED": 0,
		"REVIEW_RULES_LOCK_SETTING_FOLD":        1,
		"REVIEW_RULES_LOCK_SETTING_LOWER":       2,
		"REVIEW_RULES_LOCK_SETTING_OFF":         3,
	}
)

func (x ReviewRulesLockSetting) Enum() *ReviewRulesLockSetting {
	p := new(ReviewRulesLockSetting)
	*p = x
	return p
}

func (x ReviewRulesLockSetting) String() string {
	return protoimpl.X.EnumStringOf(x.Descriptor(), protoreflect.EnumNumber(x))
}

func (ReviewRulesLockSetting) Descriptor() protoreflect.EnumDescriptor {
	return file_bento_reports_v1_settings_proto_enumTypes[12].Descriptor()
}

func (ReviewRulesLockSetting) Type() protoreflect.EnumType {
	return &file_bento_reports_v1_settings_proto_enumTypes[12]
}

func (x ReviewRulesLockSetting) Number() protoreflect.EnumNumber {
	return protoreflect.EnumNumber(x)
}

func (ReviewRulesLockSetting) EnumDescriptor() ([]byte, []int) {
	return file_bento_reports_v1_settings_proto_rawDescGZIP(), []int{12}
}

type ReviewRulesVendoredSetting int32

const (
	ReviewRulesVendoredSetting_REVIEW_RULES_VENDORED_SETTING_UNSPECIFIED ReviewRulesVendoredSetting = 0
	ReviewRulesVendoredSetting_REVIEW_RULES_VENDORED_SETTING_FOLD        ReviewRulesVendoredSetting = 1
	ReviewRulesVendoredSetting_REVIEW_RULES_VENDORED_SETTING_LOWER       ReviewRulesVendoredSetting = 2
	ReviewRulesVendoredSetting_REVIEW_RULES_VENDORED_SETTING_OFF         ReviewRulesVendoredSetting = 3
)

var (
	ReviewRulesVendoredSetting_name = map[int32]string{
		0: "REVIEW_RULES_VENDORED_SETTING_UNSPECIFIED",
		1: "REVIEW_RULES_VENDORED_SETTING_FOLD",
		2: "REVIEW_RULES_VENDORED_SETTING_LOWER",
		3: "REVIEW_RULES_VENDORED_SETTING_OFF",
	}
	ReviewRulesVendoredSetting_value = map[string]int32{
		"REVIEW_RULES_VENDORED_SETTING_UNSPECIFIED": 0,
		"REVIEW_RULES_VENDORED_SETTING_FOLD":        1,
		"REVIEW_RULES_VENDORED_SETTING_LOWER":       2,
		"REVIEW_RULES_VENDORED_SETTING_OFF":         3,
	}
)

func (x ReviewRulesVendoredSetting) Enum() *ReviewRulesVendoredSetting {
	p := new(ReviewRulesVendoredSetting)
	*p = x
	return p
}

func (x ReviewRulesVendoredSetting) String() string {
	return protoimpl.X.EnumStringOf(x.Descriptor(), protoreflect.EnumNumber(x))
}

func (ReviewRulesVendoredSetting) Descriptor() protoreflect.EnumDescriptor {
	return file_bento_reports_v1_settings_proto_enumTypes[13].Descriptor()
}

func (ReviewRulesVendoredSetting) Type() protoreflect.EnumType {
	return &file_bento_reports_v1_settings_proto_enumTypes[13]
}

func (x ReviewRulesVendoredSetting) Number() protoreflect.EnumNumber {
	return protoreflect.EnumNumber(x)
}

func (ReviewRulesVendoredSetting) EnumDescriptor() ([]byte, []int) {
	return file_bento_reports_v1_settings_proto_rawDescGZIP(), []int{13}
}

type ReviewRulesMovedSetting int32

const (
	ReviewRulesMovedSetting_REVIEW_RULES_MOVED_SETTING_UNSPECIFIED ReviewRulesMovedSetting = 0
	ReviewRulesMovedSetting_REVIEW_RULES_MOVED_SETTING_FOLD        ReviewRulesMovedSetting = 1
	ReviewRulesMovedSetting_REVIEW_RULES_MOVED_SETTING_LOWER       ReviewRulesMovedSetting = 2
	ReviewRulesMovedSetting_REVIEW_RULES_MOVED_SETTING_OFF         ReviewRulesMovedSetting = 3
)

var (
	ReviewRulesMovedSetting_name = map[int32]string{
		0: "REVIEW_RULES_MOVED_SETTING_UNSPECIFIED",
		1: "REVIEW_RULES_MOVED_SETTING_FOLD",
		2: "REVIEW_RULES_MOVED_SETTING_LOWER",
		3: "REVIEW_RULES_MOVED_SETTING_OFF",
	}
	ReviewRulesMovedSetting_value = map[string]int32{
		"REVIEW_RULES_MOVED_SETTING_UNSPECIFIED": 0,
		"REVIEW_RULES_MOVED_SETTING_FOLD":        1,
		"REVIEW_RULES_MOVED_SETTING_LOWER":       2,
		"REVIEW_RULES_MOVED_SETTING_OFF":         3,
	}
)

func (x ReviewRulesMovedSetting) Enum() *ReviewRulesMovedSetting {
	p := new(ReviewRulesMovedSetting)
	*p = x
	return p
}

func (x ReviewRulesMovedSetting) String() string {
	return protoimpl.X.EnumStringOf(x.Descriptor(), protoreflect.EnumNumber(x))
}

func (ReviewRulesMovedSetting) Descriptor() protoreflect.EnumDescriptor {
	return file_bento_reports_v1_settings_proto_enumTypes[14].Descriptor()
}

func (ReviewRulesMovedSetting) Type() protoreflect.EnumType {
	return &file_bento_reports_v1_settings_proto_enumTypes[14]
}

func (x ReviewRulesMovedSetting) Number() protoreflect.EnumNumber {
	return protoreflect.EnumNumber(x)
}

func (ReviewRulesMovedSetting) EnumDescriptor() ([]byte, []int) {
	return file_bento_reports_v1_settings_proto_rawDescGZIP(), []int{14}
}

type ReviewRulesSymlinksSetting int32

const (
	ReviewRulesSymlinksSetting_REVIEW_RULES_SYMLINKS_SETTING_UNSPECIFIED ReviewRulesSymlinksSetting = 0
	ReviewRulesSymlinksSetting_REVIEW_RULES_SYMLINKS_SETTING_FOLD        ReviewRulesSymlinksSetting = 1
	ReviewRulesSymlinksSetting_REVIEW_RULES_SYMLINKS_SETTING_LOWER       ReviewRulesSymlinksSetting = 2
	ReviewRulesSymlinksSetting_REVIEW_RULES_SYMLINKS_SETTING_OFF         ReviewRulesSymlinksSetting = 3
)

var (
	ReviewRulesSymlinksSetting_name = map[int32]string{
		0: "REVIEW_RULES_SYMLINKS_SETTING_UNSPECIFIED",
		1: "REVIEW_RULES_SYMLINKS_SETTING_FOLD",
		2: "REVIEW_RULES_SYMLINKS_SETTING_LOWER",
		3: "REVIEW_RULES_SYMLINKS_SETTING_OFF",
	}
	ReviewRulesSymlinksSetting_value = map[string]int32{
		"REVIEW_RULES_SYMLINKS_SETTING_UNSPECIFIED": 0,
		"REVIEW_RULES_SYMLINKS_SETTING_FOLD":        1,
		"REVIEW_RULES_SYMLINKS_SETTING_LOWER":       2,
		"REVIEW_RULES_SYMLINKS_SETTING_OFF":         3,
	}
)

func (x ReviewRulesSymlinksSetting) Enum() *ReviewRulesSymlinksSetting {
	p := new(ReviewRulesSymlinksSetting)
	*p = x
	return p
}

func (x ReviewRulesSymlinksSetting) String() string {
	return protoimpl.X.EnumStringOf(x.Descriptor(), protoreflect.EnumNumber(x))
}

func (ReviewRulesSymlinksSetting) Descriptor() protoreflect.EnumDescriptor {
	return file_bento_reports_v1_settings_proto_enumTypes[15].Descriptor()
}

func (ReviewRulesSymlinksSetting) Type() protoreflect.EnumType {
	return &file_bento_reports_v1_settings_proto_enumTypes[15]
}

func (x ReviewRulesSymlinksSetting) Number() protoreflect.EnumNumber {
	return protoreflect.EnumNumber(x)
}

func (ReviewRulesSymlinksSetting) EnumDescriptor() ([]byte, []int) {
	return file_bento_reports_v1_settings_proto_rawDescGZIP(), []int{15}
}

type ReviewRulesBinarySetting int32

const (
	ReviewRulesBinarySetting_REVIEW_RULES_BINARY_SETTING_UNSPECIFIED ReviewRulesBinarySetting = 0
	ReviewRulesBinarySetting_REVIEW_RULES_BINARY_SETTING_FOLD        ReviewRulesBinarySetting = 1
	ReviewRulesBinarySetting_REVIEW_RULES_BINARY_SETTING_LOWER       ReviewRulesBinarySetting = 2
	ReviewRulesBinarySetting_REVIEW_RULES_BINARY_SETTING_OFF         ReviewRulesBinarySetting = 3
)

var (
	ReviewRulesBinarySetting_name = map[int32]string{
		0: "REVIEW_RULES_BINARY_SETTING_UNSPECIFIED",
		1: "REVIEW_RULES_BINARY_SETTING_FOLD",
		2: "REVIEW_RULES_BINARY_SETTING_LOWER",
		3: "REVIEW_RULES_BINARY_SETTING_OFF",
	}
	ReviewRulesBinarySetting_value = map[string]int32{
		"REVIEW_RULES_BINARY_SETTING_UNSPECIFIED": 0,
		"REVIEW_RULES_BINARY_SETTING_FOLD":        1,
		"REVIEW_RULES_BINARY_SETTING_LOWER":       2,
		"REVIEW_RULES_BINARY_SETTING_OFF":         3,
	}
)

func (x ReviewRulesBinarySetting) Enum() *ReviewRulesBinarySetting {
	p := new(ReviewRulesBinarySetting)
	*p = x
	return p
}

func (x ReviewRulesBinarySetting) String() string {
	return protoimpl.X.EnumStringOf(x.Descriptor(), protoreflect.EnumNumber(x))
}

func (ReviewRulesBinarySetting) Descriptor() protoreflect.EnumDescriptor {
	return file_bento_reports_v1_settings_proto_enumTypes[16].Descriptor()
}

func (ReviewRulesBinarySetting) Type() protoreflect.EnumType {
	return &file_bento_reports_v1_settings_proto_enumTypes[16]
}

func (x ReviewRulesBinarySetting) Number() protoreflect.EnumNumber {
	return protoreflect.EnumNumber(x)
}

func (ReviewRulesBinarySetting) EnumDescriptor() ([]byte, []int) {
	return file_bento_reports_v1_settings_proto_rawDescGZIP(), []int{16}
}

type ReviewRulesFixturesSetting int32

const (
	ReviewRulesFixturesSetting_REVIEW_RULES_FIXTURES_SETTING_UNSPECIFIED ReviewRulesFixturesSetting = 0
	ReviewRulesFixturesSetting_REVIEW_RULES_FIXTURES_SETTING_FOLD        ReviewRulesFixturesSetting = 1
	ReviewRulesFixturesSetting_REVIEW_RULES_FIXTURES_SETTING_LOWER       ReviewRulesFixturesSetting = 2
	ReviewRulesFixturesSetting_REVIEW_RULES_FIXTURES_SETTING_OFF         ReviewRulesFixturesSetting = 3
)

var (
	ReviewRulesFixturesSetting_name = map[int32]string{
		0: "REVIEW_RULES_FIXTURES_SETTING_UNSPECIFIED",
		1: "REVIEW_RULES_FIXTURES_SETTING_FOLD",
		2: "REVIEW_RULES_FIXTURES_SETTING_LOWER",
		3: "REVIEW_RULES_FIXTURES_SETTING_OFF",
	}
	ReviewRulesFixturesSetting_value = map[string]int32{
		"REVIEW_RULES_FIXTURES_SETTING_UNSPECIFIED": 0,
		"REVIEW_RULES_FIXTURES_SETTING_FOLD":        1,
		"REVIEW_RULES_FIXTURES_SETTING_LOWER":       2,
		"REVIEW_RULES_FIXTURES_SETTING_OFF":         3,
	}
)

func (x ReviewRulesFixturesSetting) Enum() *ReviewRulesFixturesSetting {
	p := new(ReviewRulesFixturesSetting)
	*p = x
	return p
}

func (x ReviewRulesFixturesSetting) String() string {
	return protoimpl.X.EnumStringOf(x.Descriptor(), protoreflect.EnumNumber(x))
}

func (ReviewRulesFixturesSetting) Descriptor() protoreflect.EnumDescriptor {
	return file_bento_reports_v1_settings_proto_enumTypes[17].Descriptor()
}

func (ReviewRulesFixturesSetting) Type() protoreflect.EnumType {
	return &file_bento_reports_v1_settings_proto_enumTypes[17]
}

func (x ReviewRulesFixturesSetting) Number() protoreflect.EnumNumber {
	return protoreflect.EnumNumber(x)
}

func (ReviewRulesFixturesSetting) EnumDescriptor() ([]byte, []int) {
	return file_bento_reports_v1_settings_proto_rawDescGZIP(), []int{17}
}

type ReviewRulesWhitespaceSetting int32

const (
	ReviewRulesWhitespaceSetting_REVIEW_RULES_WHITESPACE_SETTING_UNSPECIFIED ReviewRulesWhitespaceSetting = 0
	ReviewRulesWhitespaceSetting_REVIEW_RULES_WHITESPACE_SETTING_FOLD        ReviewRulesWhitespaceSetting = 1
	ReviewRulesWhitespaceSetting_REVIEW_RULES_WHITESPACE_SETTING_LOWER       ReviewRulesWhitespaceSetting = 2
	ReviewRulesWhitespaceSetting_REVIEW_RULES_WHITESPACE_SETTING_OFF         ReviewRulesWhitespaceSetting = 3
)

var (
	ReviewRulesWhitespaceSetting_name = map[int32]string{
		0: "REVIEW_RULES_WHITESPACE_SETTING_UNSPECIFIED",
		1: "REVIEW_RULES_WHITESPACE_SETTING_FOLD",
		2: "REVIEW_RULES_WHITESPACE_SETTING_LOWER",
		3: "REVIEW_RULES_WHITESPACE_SETTING_OFF",
	}
	ReviewRulesWhitespaceSetting_value = map[string]int32{
		"REVIEW_RULES_WHITESPACE_SETTING_UNSPECIFIED": 0,
		"REVIEW_RULES_WHITESPACE_SETTING_FOLD":        1,
		"REVIEW_RULES_WHITESPACE_SETTING_LOWER":       2,
		"REVIEW_RULES_WHITESPACE_SETTING_OFF":         3,
	}
)

func (x ReviewRulesWhitespaceSetting) Enum() *ReviewRulesWhitespaceSetting {
	p := new(ReviewRulesWhitespaceSetting)
	*p = x
	return p
}

func (x ReviewRulesWhitespaceSetting) String() string {
	return protoimpl.X.EnumStringOf(x.Descriptor(), protoreflect.EnumNumber(x))
}

func (ReviewRulesWhitespaceSetting) Descriptor() protoreflect.EnumDescriptor {
	return file_bento_reports_v1_settings_proto_enumTypes[18].Descriptor()
}

func (ReviewRulesWhitespaceSetting) Type() protoreflect.EnumType {
	return &file_bento_reports_v1_settings_proto_enumTypes[18]
}

func (x ReviewRulesWhitespaceSetting) Number() protoreflect.EnumNumber {
	return protoreflect.EnumNumber(x)
}

func (ReviewRulesWhitespaceSetting) EnumDescriptor() ([]byte, []int) {
	return file_bento_reports_v1_settings_proto_rawDescGZIP(), []int{18}
}

type ReviewRulesDeletedSetting int32

const (
	ReviewRulesDeletedSetting_REVIEW_RULES_DELETED_SETTING_UNSPECIFIED ReviewRulesDeletedSetting = 0
	ReviewRulesDeletedSetting_REVIEW_RULES_DELETED_SETTING_FOLD        ReviewRulesDeletedSetting = 1
	ReviewRulesDeletedSetting_REVIEW_RULES_DELETED_SETTING_LOWER       ReviewRulesDeletedSetting = 2
	ReviewRulesDeletedSetting_REVIEW_RULES_DELETED_SETTING_OFF         ReviewRulesDeletedSetting = 3
)

var (
	ReviewRulesDeletedSetting_name = map[int32]string{
		0: "REVIEW_RULES_DELETED_SETTING_UNSPECIFIED",
		1: "REVIEW_RULES_DELETED_SETTING_FOLD",
		2: "REVIEW_RULES_DELETED_SETTING_LOWER",
		3: "REVIEW_RULES_DELETED_SETTING_OFF",
	}
	ReviewRulesDeletedSetting_value = map[string]int32{
		"REVIEW_RULES_DELETED_SETTING_UNSPECIFIED": 0,
		"REVIEW_RULES_DELETED_SETTING_FOLD":        1,
		"REVIEW_RULES_DELETED_SETTING_LOWER":       2,
		"REVIEW_RULES_DELETED_SETTING_OFF":         3,
	}
)

func (x ReviewRulesDeletedSetting) Enum() *ReviewRulesDeletedSetting {
	p := new(ReviewRulesDeletedSetting)
	*p = x
	return p
}

func (x ReviewRulesDeletedSetting) String() string {
	return protoimpl.X.EnumStringOf(x.Descriptor(), protoreflect.EnumNumber(x))
}

func (ReviewRulesDeletedSetting) Descriptor() protoreflect.EnumDescriptor {
	return file_bento_reports_v1_settings_proto_enumTypes[19].Descriptor()
}

func (ReviewRulesDeletedSetting) Type() protoreflect.EnumType {
	return &file_bento_reports_v1_settings_proto_enumTypes[19]
}

func (x ReviewRulesDeletedSetting) Number() protoreflect.EnumNumber {
	return protoreflect.EnumNumber(x)
}

func (ReviewRulesDeletedSetting) EnumDescriptor() ([]byte, []int) {
	return file_bento_reports_v1_settings_proto_rawDescGZIP(), []int{19}
}

type PullRequestsSuggestSetting int32

const (
	PullRequestsSuggestSetting_PULL_REQUESTS_SUGGEST_SETTING_UNSPECIFIED PullRequestsSuggestSetting = 0
	PullRequestsSuggestSetting_PULL_REQUESTS_SUGGEST_SETTING_BALLOON     PullRequestsSuggestSetting = 1
	PullRequestsSuggestSetting_PULL_REQUESTS_SUGGEST_SETTING_MARK        PullRequestsSuggestSetting = 2
	PullRequestsSuggestSetting_PULL_REQUESTS_SUGGEST_SETTING_OFF         PullRequestsSuggestSetting = 3
)

var (
	PullRequestsSuggestSetting_name = map[int32]string{
		0: "PULL_REQUESTS_SUGGEST_SETTING_UNSPECIFIED",
		1: "PULL_REQUESTS_SUGGEST_SETTING_BALLOON",
		2: "PULL_REQUESTS_SUGGEST_SETTING_MARK",
		3: "PULL_REQUESTS_SUGGEST_SETTING_OFF",
	}
	PullRequestsSuggestSetting_value = map[string]int32{
		"PULL_REQUESTS_SUGGEST_SETTING_UNSPECIFIED": 0,
		"PULL_REQUESTS_SUGGEST_SETTING_BALLOON":     1,
		"PULL_REQUESTS_SUGGEST_SETTING_MARK":        2,
		"PULL_REQUESTS_SUGGEST_SETTING_OFF":         3,
	}
)

func (x PullRequestsSuggestSetting) Enum() *PullRequestsSuggestSetting {
	p := new(PullRequestsSuggestSetting)
	*p = x
	return p
}

func (x PullRequestsSuggestSetting) String() string {
	return protoimpl.X.EnumStringOf(x.Descriptor(), protoreflect.EnumNumber(x))
}

func (PullRequestsSuggestSetting) Descriptor() protoreflect.EnumDescriptor {
	return file_bento_reports_v1_settings_proto_enumTypes[20].Descriptor()
}

func (PullRequestsSuggestSetting) Type() protoreflect.EnumType {
	return &file_bento_reports_v1_settings_proto_enumTypes[20]
}

func (x PullRequestsSuggestSetting) Number() protoreflect.EnumNumber {
	return protoreflect.EnumNumber(x)
}

func (PullRequestsSuggestSetting) EnumDescriptor() ([]byte, []int) {
	return file_bento_reports_v1_settings_proto_rawDescGZIP(), []int{20}
}

type NewSpaceAgentSetting int32

const (
	NewSpaceAgentSetting_NEW_SPACE_AGENT_SETTING_UNSPECIFIED NewSpaceAgentSetting = 0
	NewSpaceAgentSetting_NEW_SPACE_AGENT_SETTING_OTHER       NewSpaceAgentSetting = 1
	NewSpaceAgentSetting_NEW_SPACE_AGENT_SETTING_CLAUDE      NewSpaceAgentSetting = 2
	NewSpaceAgentSetting_NEW_SPACE_AGENT_SETTING_CODEX       NewSpaceAgentSetting = 3
	NewSpaceAgentSetting_NEW_SPACE_AGENT_SETTING_OPENCODE    NewSpaceAgentSetting = 4
)

var (
	NewSpaceAgentSetting_name = map[int32]string{
		0: "NEW_SPACE_AGENT_SETTING_UNSPECIFIED",
		1: "NEW_SPACE_AGENT_SETTING_OTHER",
		2: "NEW_SPACE_AGENT_SETTING_CLAUDE",
		3: "NEW_SPACE_AGENT_SETTING_CODEX",
		4: "NEW_SPACE_AGENT_SETTING_OPENCODE",
	}
	NewSpaceAgentSetting_value = map[string]int32{
		"NEW_SPACE_AGENT_SETTING_UNSPECIFIED": 0,
		"NEW_SPACE_AGENT_SETTING_OTHER":       1,
		"NEW_SPACE_AGENT_SETTING_CLAUDE":      2,
		"NEW_SPACE_AGENT_SETTING_CODEX":       3,
		"NEW_SPACE_AGENT_SETTING_OPENCODE":    4,
	}
)

func (x NewSpaceAgentSetting) Enum() *NewSpaceAgentSetting {
	p := new(NewSpaceAgentSetting)
	*p = x
	return p
}

func (x NewSpaceAgentSetting) String() string {
	return protoimpl.X.EnumStringOf(x.Descriptor(), protoreflect.EnumNumber(x))
}

func (NewSpaceAgentSetting) Descriptor() protoreflect.EnumDescriptor {
	return file_bento_reports_v1_settings_proto_enumTypes[21].Descriptor()
}

func (NewSpaceAgentSetting) Type() protoreflect.EnumType {
	return &file_bento_reports_v1_settings_proto_enumTypes[21]
}

func (x NewSpaceAgentSetting) Number() protoreflect.EnumNumber {
	return protoreflect.EnumNumber(x)
}

func (NewSpaceAgentSetting) EnumDescriptor() ([]byte, []int) {
	return file_bento_reports_v1_settings_proto_rawDescGZIP(), []int{21}
}

type SandboxingNewSpacesRunInSetting int32

const (
	SandboxingNewSpacesRunInSetting_SANDBOXING_NEW_SPACES_RUN_IN_SETTING_UNSPECIFIED SandboxingNewSpacesRunInSetting = 0
	SandboxingNewSpacesRunInSetting_SANDBOXING_NEW_SPACES_RUN_IN_SETTING_NO_SANDBOX  SandboxingNewSpacesRunInSetting = 1
	SandboxingNewSpacesRunInSetting_SANDBOXING_NEW_SPACES_RUN_IN_SETTING_MAC_SANDBOX SandboxingNewSpacesRunInSetting = 2
	SandboxingNewSpacesRunInSetting_SANDBOXING_NEW_SPACES_RUN_IN_SETTING_DOCKER      SandboxingNewSpacesRunInSetting = 3
	SandboxingNewSpacesRunInSetting_SANDBOXING_NEW_SPACES_RUN_IN_SETTING_PRIVATE_VM  SandboxingNewSpacesRunInSetting = 4
)

var (
	SandboxingNewSpacesRunInSetting_name = map[int32]string{
		0: "SANDBOXING_NEW_SPACES_RUN_IN_SETTING_UNSPECIFIED",
		1: "SANDBOXING_NEW_SPACES_RUN_IN_SETTING_NO_SANDBOX",
		2: "SANDBOXING_NEW_SPACES_RUN_IN_SETTING_MAC_SANDBOX",
		3: "SANDBOXING_NEW_SPACES_RUN_IN_SETTING_DOCKER",
		4: "SANDBOXING_NEW_SPACES_RUN_IN_SETTING_PRIVATE_VM",
	}
	SandboxingNewSpacesRunInSetting_value = map[string]int32{
		"SANDBOXING_NEW_SPACES_RUN_IN_SETTING_UNSPECIFIED": 0,
		"SANDBOXING_NEW_SPACES_RUN_IN_SETTING_NO_SANDBOX":  1,
		"SANDBOXING_NEW_SPACES_RUN_IN_SETTING_MAC_SANDBOX": 2,
		"SANDBOXING_NEW_SPACES_RUN_IN_SETTING_DOCKER":      3,
		"SANDBOXING_NEW_SPACES_RUN_IN_SETTING_PRIVATE_VM":  4,
	}
)

func (x SandboxingNewSpacesRunInSetting) Enum() *SandboxingNewSpacesRunInSetting {
	p := new(SandboxingNewSpacesRunInSetting)
	*p = x
	return p
}

func (x SandboxingNewSpacesRunInSetting) String() string {
	return protoimpl.X.EnumStringOf(x.Descriptor(), protoreflect.EnumNumber(x))
}

func (SandboxingNewSpacesRunInSetting) Descriptor() protoreflect.EnumDescriptor {
	return file_bento_reports_v1_settings_proto_enumTypes[22].Descriptor()
}

func (SandboxingNewSpacesRunInSetting) Type() protoreflect.EnumType {
	return &file_bento_reports_v1_settings_proto_enumTypes[22]
}

func (x SandboxingNewSpacesRunInSetting) Number() protoreflect.EnumNumber {
	return protoreflect.EnumNumber(x)
}

func (SandboxingNewSpacesRunInSetting) EnumDescriptor() ([]byte, []int) {
	return file_bento_reports_v1_settings_proto_rawDescGZIP(), []int{22}
}

type SandboxingUsualNetworkSetting int32

const (
	SandboxingUsualNetworkSetting_SANDBOXING_USUAL_NETWORK_SETTING_UNSPECIFIED SandboxingUsualNetworkSetting = 0
	SandboxingUsualNetworkSetting_SANDBOXING_USUAL_NETWORK_SETTING_ASK         SandboxingUsualNetworkSetting = 1
	SandboxingUsualNetworkSetting_SANDBOXING_USUAL_NETWORK_SETTING_LISTED      SandboxingUsualNetworkSetting = 5
	SandboxingUsualNetworkSetting_SANDBOXING_USUAL_NETWORK_SETTING_NO_LOCAL    SandboxingUsualNetworkSetting = 3
	SandboxingUsualNetworkSetting_SANDBOXING_USUAL_NETWORK_SETTING_OPEN        SandboxingUsualNetworkSetting = 2
	SandboxingUsualNetworkSetting_SANDBOXING_USUAL_NETWORK_SETTING_HOST        SandboxingUsualNetworkSetting = 4
)

var (
	SandboxingUsualNetworkSetting_name = map[int32]string{
		0: "SANDBOXING_USUAL_NETWORK_SETTING_UNSPECIFIED",
		1: "SANDBOXING_USUAL_NETWORK_SETTING_ASK",
		5: "SANDBOXING_USUAL_NETWORK_SETTING_LISTED",
		3: "SANDBOXING_USUAL_NETWORK_SETTING_NO_LOCAL",
		2: "SANDBOXING_USUAL_NETWORK_SETTING_OPEN",
		4: "SANDBOXING_USUAL_NETWORK_SETTING_HOST",
	}
	SandboxingUsualNetworkSetting_value = map[string]int32{
		"SANDBOXING_USUAL_NETWORK_SETTING_UNSPECIFIED": 0,
		"SANDBOXING_USUAL_NETWORK_SETTING_ASK":         1,
		"SANDBOXING_USUAL_NETWORK_SETTING_LISTED":      5,
		"SANDBOXING_USUAL_NETWORK_SETTING_NO_LOCAL":    3,
		"SANDBOXING_USUAL_NETWORK_SETTING_OPEN":        2,
		"SANDBOXING_USUAL_NETWORK_SETTING_HOST":        4,
	}
)

func (x SandboxingUsualNetworkSetting) Enum() *SandboxingUsualNetworkSetting {
	p := new(SandboxingUsualNetworkSetting)
	*p = x
	return p
}

func (x SandboxingUsualNetworkSetting) String() string {
	return protoimpl.X.EnumStringOf(x.Descriptor(), protoreflect.EnumNumber(x))
}

func (SandboxingUsualNetworkSetting) Descriptor() protoreflect.EnumDescriptor {
	return file_bento_reports_v1_settings_proto_enumTypes[23].Descriptor()
}

func (SandboxingUsualNetworkSetting) Type() protoreflect.EnumType {
	return &file_bento_reports_v1_settings_proto_enumTypes[23]
}

func (x SandboxingUsualNetworkSetting) Number() protoreflect.EnumNumber {
	return protoreflect.EnumNumber(x)
}

func (SandboxingUsualNetworkSetting) EnumDescriptor() ([]byte, []int) {
	return file_bento_reports_v1_settings_proto_rawDescGZIP(), []int{23}
}

type UsageRulesBurstActionSetting int32

const (
	UsageRulesBurstActionSetting_USAGE_RULES_BURST_ACTION_SETTING_UNSPECIFIED UsageRulesBurstActionSetting = 0
	UsageRulesBurstActionSetting_USAGE_RULES_BURST_ACTION_SETTING_HOLD        UsageRulesBurstActionSetting = 1
	UsageRulesBurstActionSetting_USAGE_RULES_BURST_ACTION_SETTING_TELL        UsageRulesBurstActionSetting = 2
	UsageRulesBurstActionSetting_USAGE_RULES_BURST_ACTION_SETTING_OFF         UsageRulesBurstActionSetting = 3
)

var (
	UsageRulesBurstActionSetting_name = map[int32]string{
		0: "USAGE_RULES_BURST_ACTION_SETTING_UNSPECIFIED",
		1: "USAGE_RULES_BURST_ACTION_SETTING_HOLD",
		2: "USAGE_RULES_BURST_ACTION_SETTING_TELL",
		3: "USAGE_RULES_BURST_ACTION_SETTING_OFF",
	}
	UsageRulesBurstActionSetting_value = map[string]int32{
		"USAGE_RULES_BURST_ACTION_SETTING_UNSPECIFIED": 0,
		"USAGE_RULES_BURST_ACTION_SETTING_HOLD":        1,
		"USAGE_RULES_BURST_ACTION_SETTING_TELL":        2,
		"USAGE_RULES_BURST_ACTION_SETTING_OFF":         3,
	}
)

func (x UsageRulesBurstActionSetting) Enum() *UsageRulesBurstActionSetting {
	p := new(UsageRulesBurstActionSetting)
	*p = x
	return p
}

func (x UsageRulesBurstActionSetting) String() string {
	return protoimpl.X.EnumStringOf(x.Descriptor(), protoreflect.EnumNumber(x))
}

func (UsageRulesBurstActionSetting) Descriptor() protoreflect.EnumDescriptor {
	return file_bento_reports_v1_settings_proto_enumTypes[24].Descriptor()
}

func (UsageRulesBurstActionSetting) Type() protoreflect.EnumType {
	return &file_bento_reports_v1_settings_proto_enumTypes[24]
}

func (x UsageRulesBurstActionSetting) Number() protoreflect.EnumNumber {
	return protoreflect.EnumNumber(x)
}

func (UsageRulesBurstActionSetting) EnumDescriptor() ([]byte, []int) {
	return file_bento_reports_v1_settings_proto_rawDescGZIP(), []int{24}
}

type UsageRulesDayActionSetting int32

const (
	UsageRulesDayActionSetting_USAGE_RULES_DAY_ACTION_SETTING_UNSPECIFIED UsageRulesDayActionSetting = 0
	UsageRulesDayActionSetting_USAGE_RULES_DAY_ACTION_SETTING_HOLD        UsageRulesDayActionSetting = 1
	UsageRulesDayActionSetting_USAGE_RULES_DAY_ACTION_SETTING_TELL        UsageRulesDayActionSetting = 2
	UsageRulesDayActionSetting_USAGE_RULES_DAY_ACTION_SETTING_OFF         UsageRulesDayActionSetting = 3
)

var (
	UsageRulesDayActionSetting_name = map[int32]string{
		0: "USAGE_RULES_DAY_ACTION_SETTING_UNSPECIFIED",
		1: "USAGE_RULES_DAY_ACTION_SETTING_HOLD",
		2: "USAGE_RULES_DAY_ACTION_SETTING_TELL",
		3: "USAGE_RULES_DAY_ACTION_SETTING_OFF",
	}
	UsageRulesDayActionSetting_value = map[string]int32{
		"USAGE_RULES_DAY_ACTION_SETTING_UNSPECIFIED": 0,
		"USAGE_RULES_DAY_ACTION_SETTING_HOLD":        1,
		"USAGE_RULES_DAY_ACTION_SETTING_TELL":        2,
		"USAGE_RULES_DAY_ACTION_SETTING_OFF":         3,
	}
)

func (x UsageRulesDayActionSetting) Enum() *UsageRulesDayActionSetting {
	p := new(UsageRulesDayActionSetting)
	*p = x
	return p
}

func (x UsageRulesDayActionSetting) String() string {
	return protoimpl.X.EnumStringOf(x.Descriptor(), protoreflect.EnumNumber(x))
}

func (UsageRulesDayActionSetting) Descriptor() protoreflect.EnumDescriptor {
	return file_bento_reports_v1_settings_proto_enumTypes[25].Descriptor()
}

func (UsageRulesDayActionSetting) Type() protoreflect.EnumType {
	return &file_bento_reports_v1_settings_proto_enumTypes[25]
}

func (x UsageRulesDayActionSetting) Number() protoreflect.EnumNumber {
	return protoreflect.EnumNumber(x)
}

func (UsageRulesDayActionSetting) EnumDescriptor() ([]byte, []int) {
	return file_bento_reports_v1_settings_proto_rawDescGZIP(), []int{25}
}

type SettingsInUse struct {
	state              protoimpl.MessageState      `protogen:"open.v1"`
	General            *GeneralSettings            `protobuf:"bytes,1,opt,name=general,proto3" json:"general,omitempty"`
	Agents             *AgentsSettings             `protobuf:"bytes,16,opt,name=agents,proto3" json:"agents,omitempty"`
	Notifications      *NotificationsSettings      `protobuf:"bytes,2,opt,name=notifications,proto3" json:"notifications,omitempty"`
	Keymap             *KeymapSettings             `protobuf:"bytes,3,opt,name=keymap,proto3" json:"keymap,omitempty"`
	Terminal           *TerminalSettings           `protobuf:"bytes,4,opt,name=terminal,proto3" json:"terminal,omitempty"`
	Editor             *EditorSettings             `protobuf:"bytes,5,opt,name=editor,proto3" json:"editor,omitempty"`
	Diff               *DiffSettings               `protobuf:"bytes,6,opt,name=diff,proto3" json:"diff,omitempty"`
	Review             *ReviewSettings             `protobuf:"bytes,7,opt,name=review,proto3" json:"review,omitempty"`
	PullRequests       *PullRequestsSettings       `protobuf:"bytes,8,opt,name=pull_requests,json=pullRequests,proto3" json:"pull_requests,omitempty"`
	Worktrees          *WorktreesSettings          `protobuf:"bytes,9,opt,name=worktrees,proto3" json:"worktrees,omitempty"`
	Accounts           *AccountsSettings           `protobuf:"bytes,10,opt,name=accounts,proto3" json:"accounts,omitempty"`
	RemoteEnvironments *RemoteEnvironmentsSettings `protobuf:"bytes,17,opt,name=remote_environments,json=remoteEnvironments,proto3" json:"remote_environments,omitempty"`
	Sandboxing         *SandboxingSettings         `protobuf:"bytes,11,opt,name=sandboxing,proto3" json:"sandboxing,omitempty"`
	Github             *GitHubSettings             `protobuf:"bytes,12,opt,name=github,proto3" json:"github,omitempty"`
	Search             *SearchSettings             `protobuf:"bytes,13,opt,name=search,proto3" json:"search,omitempty"`
	Usage              *UsageSettings              `protobuf:"bytes,14,opt,name=usage,proto3" json:"usage,omitempty"`
	Beta               *BetaSettings               `protobuf:"bytes,15,opt,name=beta,proto3" json:"beta,omitempty"`
	unknownFields      protoimpl.UnknownFields
	sizeCache          protoimpl.SizeCache
}

func (x *SettingsInUse) Reset() {
	*x = SettingsInUse{}
	mi := &file_bento_reports_v1_settings_proto_msgTypes[0]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *SettingsInUse) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*SettingsInUse) ProtoMessage() {}

func (x *SettingsInUse) ProtoReflect() protoreflect.Message {
	mi := &file_bento_reports_v1_settings_proto_msgTypes[0]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*SettingsInUse) Descriptor() ([]byte, []int) {
	return file_bento_reports_v1_settings_proto_rawDescGZIP(), []int{0}
}

func (x *SettingsInUse) GetGeneral() *GeneralSettings {
	if x != nil {
		return x.General
	}
	return nil
}

func (x *SettingsInUse) GetAgents() *AgentsSettings {
	if x != nil {
		return x.Agents
	}
	return nil
}

func (x *SettingsInUse) GetNotifications() *NotificationsSettings {
	if x != nil {
		return x.Notifications
	}
	return nil
}

func (x *SettingsInUse) GetKeymap() *KeymapSettings {
	if x != nil {
		return x.Keymap
	}
	return nil
}

func (x *SettingsInUse) GetTerminal() *TerminalSettings {
	if x != nil {
		return x.Terminal
	}
	return nil
}

func (x *SettingsInUse) GetEditor() *EditorSettings {
	if x != nil {
		return x.Editor
	}
	return nil
}

func (x *SettingsInUse) GetDiff() *DiffSettings {
	if x != nil {
		return x.Diff
	}
	return nil
}

func (x *SettingsInUse) GetReview() *ReviewSettings {
	if x != nil {
		return x.Review
	}
	return nil
}

func (x *SettingsInUse) GetPullRequests() *PullRequestsSettings {
	if x != nil {
		return x.PullRequests
	}
	return nil
}

func (x *SettingsInUse) GetWorktrees() *WorktreesSettings {
	if x != nil {
		return x.Worktrees
	}
	return nil
}

func (x *SettingsInUse) GetAccounts() *AccountsSettings {
	if x != nil {
		return x.Accounts
	}
	return nil
}

func (x *SettingsInUse) GetRemoteEnvironments() *RemoteEnvironmentsSettings {
	if x != nil {
		return x.RemoteEnvironments
	}
	return nil
}

func (x *SettingsInUse) GetSandboxing() *SandboxingSettings {
	if x != nil {
		return x.Sandboxing
	}
	return nil
}

func (x *SettingsInUse) GetGithub() *GitHubSettings {
	if x != nil {
		return x.Github
	}
	return nil
}

func (x *SettingsInUse) GetSearch() *SearchSettings {
	if x != nil {
		return x.Search
	}
	return nil
}

func (x *SettingsInUse) GetUsage() *UsageSettings {
	if x != nil {
		return x.Usage
	}
	return nil
}

func (x *SettingsInUse) GetBeta() *BetaSettings {
	if x != nil {
		return x.Beta
	}
	return nil
}

type GeneralSettings struct {
	state                protoimpl.MessageState `protogen:"open.v1"`
	TabsCloseGrace       TabsCloseGraceSetting  `protobuf:"varint,1,opt,name=tabs_close_grace,json=tabsCloseGrace,proto3,enum=bento.reports.v1.TabsCloseGraceSetting" json:"tabs_close_grace,omitempty"`
	TabsCloseOnCleanExit *bool                  `protobuf:"varint,2,opt,name=tabs_close_on_clean_exit,json=tabsCloseOnCleanExit,proto3,oneof" json:"tabs_close_on_clean_exit,omitempty"`
	unknownFields        protoimpl.UnknownFields
	sizeCache            protoimpl.SizeCache
}

func (x *GeneralSettings) Reset() {
	*x = GeneralSettings{}
	mi := &file_bento_reports_v1_settings_proto_msgTypes[1]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *GeneralSettings) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*GeneralSettings) ProtoMessage() {}

func (x *GeneralSettings) ProtoReflect() protoreflect.Message {
	mi := &file_bento_reports_v1_settings_proto_msgTypes[1]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*GeneralSettings) Descriptor() ([]byte, []int) {
	return file_bento_reports_v1_settings_proto_rawDescGZIP(), []int{1}
}

func (x *GeneralSettings) GetTabsCloseGrace() TabsCloseGraceSetting {
	if x != nil {
		return x.TabsCloseGrace
	}
	return TabsCloseGraceSetting_TABS_CLOSE_GRACE_SETTING_UNSPECIFIED
}

func (x *GeneralSettings) GetTabsCloseOnCleanExit() bool {
	if x != nil && x.TabsCloseOnCleanExit != nil {
		return *x.TabsCloseOnCleanExit
	}
	return false
}

type AgentsSettings struct {
	state                     protoimpl.MessageState     `protogen:"open.v1"`
	AgentsSleepAfter          AgentsSleepAfterSetting    `protobuf:"varint,1,opt,name=agents_sleep_after,json=agentsSleepAfter,proto3,enum=bento.reports.v1.AgentsSleepAfterSetting" json:"agents_sleep_after,omitempty"`
	RestartWorkingAgent       RestartWorkingAgentSetting `protobuf:"varint,2,opt,name=restart_working_agent,json=restartWorkingAgent,proto3,enum=bento.reports.v1.RestartWorkingAgentSetting" json:"restart_working_agent,omitempty"`
	TabsStopWorkingAgent      *bool                      `protobuf:"varint,3,opt,name=tabs_stop_working_agent,json=tabsStopWorkingAgent,proto3,oneof" json:"tabs_stop_working_agent,omitempty"`
	ComputerKeepAwake         *bool                      `protobuf:"varint,4,opt,name=computer_keep_awake,json=computerKeepAwake,proto3,oneof" json:"computer_keep_awake,omitempty"`
	ComputerAwakeOnBattery    *bool                      `protobuf:"varint,5,opt,name=computer_awake_on_battery,json=computerAwakeOnBattery,proto3,oneof" json:"computer_awake_on_battery,omitempty"`
	ComputerAwakeLidClosed    *bool                      `protobuf:"varint,6,opt,name=computer_awake_lid_closed,json=computerAwakeLidClosed,proto3,oneof" json:"computer_awake_lid_closed,omitempty"`
	ComputerAwakeWhileWaiting *bool                      `protobuf:"varint,7,opt,name=computer_awake_while_waiting,json=computerAwakeWhileWaiting,proto3,oneof" json:"computer_awake_while_waiting,omitempty"`
	ComputerKeepDisplayOn     *bool                      `protobuf:"varint,8,opt,name=computer_keep_display_on,json=computerKeepDisplayOn,proto3,oneof" json:"computer_keep_display_on,omitempty"`
	unknownFields             protoimpl.UnknownFields
	sizeCache                 protoimpl.SizeCache
}

func (x *AgentsSettings) Reset() {
	*x = AgentsSettings{}
	mi := &file_bento_reports_v1_settings_proto_msgTypes[2]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *AgentsSettings) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*AgentsSettings) ProtoMessage() {}

func (x *AgentsSettings) ProtoReflect() protoreflect.Message {
	mi := &file_bento_reports_v1_settings_proto_msgTypes[2]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*AgentsSettings) Descriptor() ([]byte, []int) {
	return file_bento_reports_v1_settings_proto_rawDescGZIP(), []int{2}
}

func (x *AgentsSettings) GetAgentsSleepAfter() AgentsSleepAfterSetting {
	if x != nil {
		return x.AgentsSleepAfter
	}
	return AgentsSleepAfterSetting_AGENTS_SLEEP_AFTER_SETTING_UNSPECIFIED
}

func (x *AgentsSettings) GetRestartWorkingAgent() RestartWorkingAgentSetting {
	if x != nil {
		return x.RestartWorkingAgent
	}
	return RestartWorkingAgentSetting_RESTART_WORKING_AGENT_SETTING_UNSPECIFIED
}

func (x *AgentsSettings) GetTabsStopWorkingAgent() bool {
	if x != nil && x.TabsStopWorkingAgent != nil {
		return *x.TabsStopWorkingAgent
	}
	return false
}

func (x *AgentsSettings) GetComputerKeepAwake() bool {
	if x != nil && x.ComputerKeepAwake != nil {
		return *x.ComputerKeepAwake
	}
	return false
}

func (x *AgentsSettings) GetComputerAwakeOnBattery() bool {
	if x != nil && x.ComputerAwakeOnBattery != nil {
		return *x.ComputerAwakeOnBattery
	}
	return false
}

func (x *AgentsSettings) GetComputerAwakeLidClosed() bool {
	if x != nil && x.ComputerAwakeLidClosed != nil {
		return *x.ComputerAwakeLidClosed
	}
	return false
}

func (x *AgentsSettings) GetComputerAwakeWhileWaiting() bool {
	if x != nil && x.ComputerAwakeWhileWaiting != nil {
		return *x.ComputerAwakeWhileWaiting
	}
	return false
}

func (x *AgentsSettings) GetComputerKeepDisplayOn() bool {
	if x != nil && x.ComputerKeepDisplayOn != nil {
		return *x.ComputerKeepDisplayOn
	}
	return false
}

type NotificationsSettings struct {
	state                  protoimpl.MessageState `protogen:"open.v1"`
	NotificationsSound     *bool                  `protobuf:"varint,1,opt,name=notifications_sound,json=notificationsSound,proto3,oneof" json:"notifications_sound,omitempty"`
	NotificationsDockBadge *bool                  `protobuf:"varint,2,opt,name=notifications_dock_badge,json=notificationsDockBadge,proto3,oneof" json:"notifications_dock_badge,omitempty"`
	NotificationsNotice    *bool                  `protobuf:"varint,3,opt,name=notifications_notice,json=notificationsNotice,proto3,oneof" json:"notifications_notice,omitempty"`
	NotificationsPulse     *bool                  `protobuf:"varint,4,opt,name=notifications_pulse,json=notificationsPulse,proto3,oneof" json:"notifications_pulse,omitempty"`
	NotificationsToast     *bool                  `protobuf:"varint,5,opt,name=notifications_toast,json=notificationsToast,proto3,oneof" json:"notifications_toast,omitempty"`
	unknownFields          protoimpl.UnknownFields
	sizeCache              protoimpl.SizeCache
}

func (x *NotificationsSettings) Reset() {
	*x = NotificationsSettings{}
	mi := &file_bento_reports_v1_settings_proto_msgTypes[3]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *NotificationsSettings) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*NotificationsSettings) ProtoMessage() {}

func (x *NotificationsSettings) ProtoReflect() protoreflect.Message {
	mi := &file_bento_reports_v1_settings_proto_msgTypes[3]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*NotificationsSettings) Descriptor() ([]byte, []int) {
	return file_bento_reports_v1_settings_proto_rawDescGZIP(), []int{3}
}

func (x *NotificationsSettings) GetNotificationsSound() bool {
	if x != nil && x.NotificationsSound != nil {
		return *x.NotificationsSound
	}
	return false
}

func (x *NotificationsSettings) GetNotificationsDockBadge() bool {
	if x != nil && x.NotificationsDockBadge != nil {
		return *x.NotificationsDockBadge
	}
	return false
}

func (x *NotificationsSettings) GetNotificationsNotice() bool {
	if x != nil && x.NotificationsNotice != nil {
		return *x.NotificationsNotice
	}
	return false
}

func (x *NotificationsSettings) GetNotificationsPulse() bool {
	if x != nil && x.NotificationsPulse != nil {
		return *x.NotificationsPulse
	}
	return false
}

func (x *NotificationsSettings) GetNotificationsToast() bool {
	if x != nil && x.NotificationsToast != nil {
		return *x.NotificationsToast
	}
	return false
}

type KeymapSettings struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	KeymapPreset  KeymapPresetSetting    `protobuf:"varint,1,opt,name=keymap_preset,json=keymapPreset,proto3,enum=bento.reports.v1.KeymapPresetSetting" json:"keymap_preset,omitempty"`
	KeymapKeyTips *bool                  `protobuf:"varint,2,opt,name=keymap_key_tips,json=keymapKeyTips,proto3,oneof" json:"keymap_key_tips,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *KeymapSettings) Reset() {
	*x = KeymapSettings{}
	mi := &file_bento_reports_v1_settings_proto_msgTypes[4]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *KeymapSettings) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*KeymapSettings) ProtoMessage() {}

func (x *KeymapSettings) ProtoReflect() protoreflect.Message {
	mi := &file_bento_reports_v1_settings_proto_msgTypes[4]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*KeymapSettings) Descriptor() ([]byte, []int) {
	return file_bento_reports_v1_settings_proto_rawDescGZIP(), []int{4}
}

func (x *KeymapSettings) GetKeymapPreset() KeymapPresetSetting {
	if x != nil {
		return x.KeymapPreset
	}
	return KeymapPresetSetting_KEYMAP_PRESET_SETTING_UNSPECIFIED
}

func (x *KeymapSettings) GetKeymapKeyTips() bool {
	if x != nil && x.KeymapKeyTips != nil {
		return *x.KeymapKeyTips
	}
	return false
}

type TerminalSettings struct {
	state                       protoimpl.MessageState     `protogen:"open.v1"`
	TerminalBlockAgentEscape    *bool                      `protobuf:"varint,1,opt,name=terminal_block_agent_escape,json=terminalBlockAgentEscape,proto3,oneof" json:"terminal_block_agent_escape,omitempty"`
	TerminalSecurePrompts       *bool                      `protobuf:"varint,5,opt,name=terminal_secure_prompts,json=terminalSecurePrompts,proto3,oneof" json:"terminal_secure_prompts,omitempty"`
	TerminalSecureKeyboardEntry *bool                      `protobuf:"varint,6,opt,name=terminal_secure_keyboard_entry,json=terminalSecureKeyboardEntry,proto3,oneof" json:"terminal_secure_keyboard_entry,omitempty"`
	TerminalShellIntegration    *bool                      `protobuf:"varint,2,opt,name=terminal_shell_integration,json=terminalShellIntegration,proto3,oneof" json:"terminal_shell_integration,omitempty"`
	TerminalTypedAgents         TerminalTypedAgentsSetting `protobuf:"varint,3,opt,name=terminal_typed_agents,json=terminalTypedAgents,proto3,enum=bento.reports.v1.TerminalTypedAgentsSetting" json:"terminal_typed_agents,omitempty"`
	TerminalOfferRerun          *bool                      `protobuf:"varint,4,opt,name=terminal_offer_rerun,json=terminalOfferRerun,proto3,oneof" json:"terminal_offer_rerun,omitempty"`
	unknownFields               protoimpl.UnknownFields
	sizeCache                   protoimpl.SizeCache
}

func (x *TerminalSettings) Reset() {
	*x = TerminalSettings{}
	mi := &file_bento_reports_v1_settings_proto_msgTypes[5]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *TerminalSettings) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*TerminalSettings) ProtoMessage() {}

func (x *TerminalSettings) ProtoReflect() protoreflect.Message {
	mi := &file_bento_reports_v1_settings_proto_msgTypes[5]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*TerminalSettings) Descriptor() ([]byte, []int) {
	return file_bento_reports_v1_settings_proto_rawDescGZIP(), []int{5}
}

func (x *TerminalSettings) GetTerminalBlockAgentEscape() bool {
	if x != nil && x.TerminalBlockAgentEscape != nil {
		return *x.TerminalBlockAgentEscape
	}
	return false
}

func (x *TerminalSettings) GetTerminalSecurePrompts() bool {
	if x != nil && x.TerminalSecurePrompts != nil {
		return *x.TerminalSecurePrompts
	}
	return false
}

func (x *TerminalSettings) GetTerminalSecureKeyboardEntry() bool {
	if x != nil && x.TerminalSecureKeyboardEntry != nil {
		return *x.TerminalSecureKeyboardEntry
	}
	return false
}

func (x *TerminalSettings) GetTerminalShellIntegration() bool {
	if x != nil && x.TerminalShellIntegration != nil {
		return *x.TerminalShellIntegration
	}
	return false
}

func (x *TerminalSettings) GetTerminalTypedAgents() TerminalTypedAgentsSetting {
	if x != nil {
		return x.TerminalTypedAgents
	}
	return TerminalTypedAgentsSetting_TERMINAL_TYPED_AGENTS_SETTING_UNSPECIFIED
}

func (x *TerminalSettings) GetTerminalOfferRerun() bool {
	if x != nil && x.TerminalOfferRerun != nil {
		return *x.TerminalOfferRerun
	}
	return false
}

type EditorSettings struct {
	state                            protoimpl.MessageState `protogen:"open.v1"`
	EditorOpenIn                     EditorOpenInSetting    `protobuf:"varint,1,opt,name=editor_open_in,json=editorOpenIn,proto3,enum=bento.reports.v1.EditorOpenInSetting" json:"editor_open_in,omitempty"`
	EditorAutosave                   EditorAutosaveSetting  `protobuf:"varint,2,opt,name=editor_autosave,json=editorAutosave,proto3,enum=bento.reports.v1.EditorAutosaveSetting" json:"editor_autosave,omitempty"`
	MarkdownOpensIn                  MarkdownOpensInSetting `protobuf:"varint,3,opt,name=markdown_opens_in,json=markdownOpensIn,proto3,enum=bento.reports.v1.MarkdownOpensInSetting" json:"markdown_opens_in,omitempty"`
	MarkdownRemoteImages             *bool                  `protobuf:"varint,4,opt,name=markdown_remote_images,json=markdownRemoteImages,proto3,oneof" json:"markdown_remote_images,omitempty"`
	EditorHoverDocs                  *bool                  `protobuf:"varint,18,opt,name=editor_hover_docs,json=editorHoverDocs,proto3,oneof" json:"editor_hover_docs,omitempty"`
	EditorFormatOnSaveGo             *bool                  `protobuf:"varint,19,opt,name=editor_format_on_save_go,json=editorFormatOnSaveGo,proto3,oneof" json:"editor_format_on_save_go,omitempty"`
	EditorFormatOnSaveTypescript     *bool                  `protobuf:"varint,20,opt,name=editor_format_on_save_typescript,json=editorFormatOnSaveTypescript,proto3,oneof" json:"editor_format_on_save_typescript,omitempty"`
	EditorFormatOnSaveRust           *bool                  `protobuf:"varint,21,opt,name=editor_format_on_save_rust,json=editorFormatOnSaveRust,proto3,oneof" json:"editor_format_on_save_rust,omitempty"`
	EditorFormatOnSavePython         *bool                  `protobuf:"varint,22,opt,name=editor_format_on_save_python,json=editorFormatOnSavePython,proto3,oneof" json:"editor_format_on_save_python,omitempty"`
	EditorFormatOnSaveC              *bool                  `protobuf:"varint,23,opt,name=editor_format_on_save_c,json=editorFormatOnSaveC,proto3,oneof" json:"editor_format_on_save_c,omitempty"`
	EditorFormatOnSaveJava           *bool                  `protobuf:"varint,24,opt,name=editor_format_on_save_java,json=editorFormatOnSaveJava,proto3,oneof" json:"editor_format_on_save_java,omitempty"`
	EditorFormatOnSaveKotlin         *bool                  `protobuf:"varint,25,opt,name=editor_format_on_save_kotlin,json=editorFormatOnSaveKotlin,proto3,oneof" json:"editor_format_on_save_kotlin,omitempty"`
	EditorFormatOnSaveCsharp         *bool                  `protobuf:"varint,26,opt,name=editor_format_on_save_csharp,json=editorFormatOnSaveCsharp,proto3,oneof" json:"editor_format_on_save_csharp,omitempty"`
	EditorFormatOnSavePhp            *bool                  `protobuf:"varint,27,opt,name=editor_format_on_save_php,json=editorFormatOnSavePhp,proto3,oneof" json:"editor_format_on_save_php,omitempty"`
	EditorFormatOnSaveSwift          *bool                  `protobuf:"varint,28,opt,name=editor_format_on_save_swift,json=editorFormatOnSaveSwift,proto3,oneof" json:"editor_format_on_save_swift,omitempty"`
	EditorFormatOnSaveShellscript    *bool                  `protobuf:"varint,29,opt,name=editor_format_on_save_shellscript,json=editorFormatOnSaveShellscript,proto3,oneof" json:"editor_format_on_save_shellscript,omitempty"`
	EditorFormatOnSaveSql            *bool                  `protobuf:"varint,30,opt,name=editor_format_on_save_sql,json=editorFormatOnSaveSql,proto3,oneof" json:"editor_format_on_save_sql,omitempty"`
	EditorLanguageServersGo          *bool                  `protobuf:"varint,5,opt,name=editor_language_servers_go,json=editorLanguageServersGo,proto3,oneof" json:"editor_language_servers_go,omitempty"`
	EditorLanguageServersTypescript  *bool                  `protobuf:"varint,6,opt,name=editor_language_servers_typescript,json=editorLanguageServersTypescript,proto3,oneof" json:"editor_language_servers_typescript,omitempty"`
	EditorLanguageServersRust        *bool                  `protobuf:"varint,7,opt,name=editor_language_servers_rust,json=editorLanguageServersRust,proto3,oneof" json:"editor_language_servers_rust,omitempty"`
	EditorLanguageServersPython      *bool                  `protobuf:"varint,9,opt,name=editor_language_servers_python,json=editorLanguageServersPython,proto3,oneof" json:"editor_language_servers_python,omitempty"`
	EditorLanguageServersC           *bool                  `protobuf:"varint,10,opt,name=editor_language_servers_c,json=editorLanguageServersC,proto3,oneof" json:"editor_language_servers_c,omitempty"`
	EditorLanguageServersJava        *bool                  `protobuf:"varint,11,opt,name=editor_language_servers_java,json=editorLanguageServersJava,proto3,oneof" json:"editor_language_servers_java,omitempty"`
	EditorLanguageServersKotlin      *bool                  `protobuf:"varint,12,opt,name=editor_language_servers_kotlin,json=editorLanguageServersKotlin,proto3,oneof" json:"editor_language_servers_kotlin,omitempty"`
	EditorLanguageServersCsharp      *bool                  `protobuf:"varint,13,opt,name=editor_language_servers_csharp,json=editorLanguageServersCsharp,proto3,oneof" json:"editor_language_servers_csharp,omitempty"`
	EditorLanguageServersPhp         *bool                  `protobuf:"varint,14,opt,name=editor_language_servers_php,json=editorLanguageServersPhp,proto3,oneof" json:"editor_language_servers_php,omitempty"`
	EditorLanguageServersSwift       *bool                  `protobuf:"varint,15,opt,name=editor_language_servers_swift,json=editorLanguageServersSwift,proto3,oneof" json:"editor_language_servers_swift,omitempty"`
	EditorLanguageServersShellscript *bool                  `protobuf:"varint,16,opt,name=editor_language_servers_shellscript,json=editorLanguageServersShellscript,proto3,oneof" json:"editor_language_servers_shellscript,omitempty"`
	EditorLanguageServersSql         *bool                  `protobuf:"varint,17,opt,name=editor_language_servers_sql,json=editorLanguageServersSql,proto3,oneof" json:"editor_language_servers_sql,omitempty"`
	EditorVim                        *bool                  `protobuf:"varint,8,opt,name=editor_vim,json=editorVim,proto3,oneof" json:"editor_vim,omitempty"`
	unknownFields                    protoimpl.UnknownFields
	sizeCache                        protoimpl.SizeCache
}

func (x *EditorSettings) Reset() {
	*x = EditorSettings{}
	mi := &file_bento_reports_v1_settings_proto_msgTypes[6]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *EditorSettings) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*EditorSettings) ProtoMessage() {}

func (x *EditorSettings) ProtoReflect() protoreflect.Message {
	mi := &file_bento_reports_v1_settings_proto_msgTypes[6]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*EditorSettings) Descriptor() ([]byte, []int) {
	return file_bento_reports_v1_settings_proto_rawDescGZIP(), []int{6}
}

func (x *EditorSettings) GetEditorOpenIn() EditorOpenInSetting {
	if x != nil {
		return x.EditorOpenIn
	}
	return EditorOpenInSetting_EDITOR_OPEN_IN_SETTING_UNSPECIFIED
}

func (x *EditorSettings) GetEditorAutosave() EditorAutosaveSetting {
	if x != nil {
		return x.EditorAutosave
	}
	return EditorAutosaveSetting_EDITOR_AUTOSAVE_SETTING_UNSPECIFIED
}

func (x *EditorSettings) GetMarkdownOpensIn() MarkdownOpensInSetting {
	if x != nil {
		return x.MarkdownOpensIn
	}
	return MarkdownOpensInSetting_MARKDOWN_OPENS_IN_SETTING_UNSPECIFIED
}

func (x *EditorSettings) GetMarkdownRemoteImages() bool {
	if x != nil && x.MarkdownRemoteImages != nil {
		return *x.MarkdownRemoteImages
	}
	return false
}

func (x *EditorSettings) GetEditorHoverDocs() bool {
	if x != nil && x.EditorHoverDocs != nil {
		return *x.EditorHoverDocs
	}
	return false
}

func (x *EditorSettings) GetEditorFormatOnSaveGo() bool {
	if x != nil && x.EditorFormatOnSaveGo != nil {
		return *x.EditorFormatOnSaveGo
	}
	return false
}

func (x *EditorSettings) GetEditorFormatOnSaveTypescript() bool {
	if x != nil && x.EditorFormatOnSaveTypescript != nil {
		return *x.EditorFormatOnSaveTypescript
	}
	return false
}

func (x *EditorSettings) GetEditorFormatOnSaveRust() bool {
	if x != nil && x.EditorFormatOnSaveRust != nil {
		return *x.EditorFormatOnSaveRust
	}
	return false
}

func (x *EditorSettings) GetEditorFormatOnSavePython() bool {
	if x != nil && x.EditorFormatOnSavePython != nil {
		return *x.EditorFormatOnSavePython
	}
	return false
}

func (x *EditorSettings) GetEditorFormatOnSaveC() bool {
	if x != nil && x.EditorFormatOnSaveC != nil {
		return *x.EditorFormatOnSaveC
	}
	return false
}

func (x *EditorSettings) GetEditorFormatOnSaveJava() bool {
	if x != nil && x.EditorFormatOnSaveJava != nil {
		return *x.EditorFormatOnSaveJava
	}
	return false
}

func (x *EditorSettings) GetEditorFormatOnSaveKotlin() bool {
	if x != nil && x.EditorFormatOnSaveKotlin != nil {
		return *x.EditorFormatOnSaveKotlin
	}
	return false
}

func (x *EditorSettings) GetEditorFormatOnSaveCsharp() bool {
	if x != nil && x.EditorFormatOnSaveCsharp != nil {
		return *x.EditorFormatOnSaveCsharp
	}
	return false
}

func (x *EditorSettings) GetEditorFormatOnSavePhp() bool {
	if x != nil && x.EditorFormatOnSavePhp != nil {
		return *x.EditorFormatOnSavePhp
	}
	return false
}

func (x *EditorSettings) GetEditorFormatOnSaveSwift() bool {
	if x != nil && x.EditorFormatOnSaveSwift != nil {
		return *x.EditorFormatOnSaveSwift
	}
	return false
}

func (x *EditorSettings) GetEditorFormatOnSaveShellscript() bool {
	if x != nil && x.EditorFormatOnSaveShellscript != nil {
		return *x.EditorFormatOnSaveShellscript
	}
	return false
}

func (x *EditorSettings) GetEditorFormatOnSaveSql() bool {
	if x != nil && x.EditorFormatOnSaveSql != nil {
		return *x.EditorFormatOnSaveSql
	}
	return false
}

func (x *EditorSettings) GetEditorLanguageServersGo() bool {
	if x != nil && x.EditorLanguageServersGo != nil {
		return *x.EditorLanguageServersGo
	}
	return false
}

func (x *EditorSettings) GetEditorLanguageServersTypescript() bool {
	if x != nil && x.EditorLanguageServersTypescript != nil {
		return *x.EditorLanguageServersTypescript
	}
	return false
}

func (x *EditorSettings) GetEditorLanguageServersRust() bool {
	if x != nil && x.EditorLanguageServersRust != nil {
		return *x.EditorLanguageServersRust
	}
	return false
}

func (x *EditorSettings) GetEditorLanguageServersPython() bool {
	if x != nil && x.EditorLanguageServersPython != nil {
		return *x.EditorLanguageServersPython
	}
	return false
}

func (x *EditorSettings) GetEditorLanguageServersC() bool {
	if x != nil && x.EditorLanguageServersC != nil {
		return *x.EditorLanguageServersC
	}
	return false
}

func (x *EditorSettings) GetEditorLanguageServersJava() bool {
	if x != nil && x.EditorLanguageServersJava != nil {
		return *x.EditorLanguageServersJava
	}
	return false
}

func (x *EditorSettings) GetEditorLanguageServersKotlin() bool {
	if x != nil && x.EditorLanguageServersKotlin != nil {
		return *x.EditorLanguageServersKotlin
	}
	return false
}

func (x *EditorSettings) GetEditorLanguageServersCsharp() bool {
	if x != nil && x.EditorLanguageServersCsharp != nil {
		return *x.EditorLanguageServersCsharp
	}
	return false
}

func (x *EditorSettings) GetEditorLanguageServersPhp() bool {
	if x != nil && x.EditorLanguageServersPhp != nil {
		return *x.EditorLanguageServersPhp
	}
	return false
}

func (x *EditorSettings) GetEditorLanguageServersSwift() bool {
	if x != nil && x.EditorLanguageServersSwift != nil {
		return *x.EditorLanguageServersSwift
	}
	return false
}

func (x *EditorSettings) GetEditorLanguageServersShellscript() bool {
	if x != nil && x.EditorLanguageServersShellscript != nil {
		return *x.EditorLanguageServersShellscript
	}
	return false
}

func (x *EditorSettings) GetEditorLanguageServersSql() bool {
	if x != nil && x.EditorLanguageServersSql != nil {
		return *x.EditorLanguageServersSql
	}
	return false
}

func (x *EditorSettings) GetEditorVim() bool {
	if x != nil && x.EditorVim != nil {
		return *x.EditorVim
	}
	return false
}

type DiffSettings struct {
	state           protoimpl.MessageState `protogen:"open.v1"`
	DiffLiveChanges DiffLiveChangesSetting `protobuf:"varint,1,opt,name=diff_live_changes,json=diffLiveChanges,proto3,enum=bento.reports.v1.DiffLiveChangesSetting" json:"diff_live_changes,omitempty"`
	unknownFields   protoimpl.UnknownFields
	sizeCache       protoimpl.SizeCache
}

func (x *DiffSettings) Reset() {
	*x = DiffSettings{}
	mi := &file_bento_reports_v1_settings_proto_msgTypes[7]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *DiffSettings) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*DiffSettings) ProtoMessage() {}

func (x *DiffSettings) ProtoReflect() protoreflect.Message {
	mi := &file_bento_reports_v1_settings_proto_msgTypes[7]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*DiffSettings) Descriptor() ([]byte, []int) {
	return file_bento_reports_v1_settings_proto_rawDescGZIP(), []int{7}
}

func (x *DiffSettings) GetDiffLiveChanges() DiffLiveChangesSetting {
	if x != nil {
		return x.DiffLiveChanges
	}
	return DiffLiveChangesSetting_DIFF_LIVE_CHANGES_SETTING_UNSPECIFIED
}

type ReviewSettings struct {
	state                 protoimpl.MessageState       `protogen:"open.v1"`
	ReviewGroup           ReviewGroupSetting           `protobuf:"varint,1,opt,name=review_group,json=reviewGroup,proto3,enum=bento.reports.v1.ReviewGroupSetting" json:"review_group,omitempty"`
	ReviewFold            *bool                        `protobuf:"varint,2,opt,name=review_fold,json=reviewFold,proto3,oneof" json:"review_fold,omitempty"`
	ReviewRulesIdentical  ReviewRulesIdenticalSetting  `protobuf:"varint,3,opt,name=review_rules_identical,json=reviewRulesIdentical,proto3,enum=bento.reports.v1.ReviewRulesIdenticalSetting" json:"review_rules_identical,omitempty"`
	ReviewRulesGenerated  ReviewRulesGeneratedSetting  `protobuf:"varint,4,opt,name=review_rules_generated,json=reviewRulesGenerated,proto3,enum=bento.reports.v1.ReviewRulesGeneratedSetting" json:"review_rules_generated,omitempty"`
	ReviewRulesLock       ReviewRulesLockSetting       `protobuf:"varint,5,opt,name=review_rules_lock,json=reviewRulesLock,proto3,enum=bento.reports.v1.ReviewRulesLockSetting" json:"review_rules_lock,omitempty"`
	ReviewRulesVendored   ReviewRulesVendoredSetting   `protobuf:"varint,6,opt,name=review_rules_vendored,json=reviewRulesVendored,proto3,enum=bento.reports.v1.ReviewRulesVendoredSetting" json:"review_rules_vendored,omitempty"`
	ReviewRulesMoved      ReviewRulesMovedSetting      `protobuf:"varint,7,opt,name=review_rules_moved,json=reviewRulesMoved,proto3,enum=bento.reports.v1.ReviewRulesMovedSetting" json:"review_rules_moved,omitempty"`
	ReviewRulesSymlinks   ReviewRulesSymlinksSetting   `protobuf:"varint,8,opt,name=review_rules_symlinks,json=reviewRulesSymlinks,proto3,enum=bento.reports.v1.ReviewRulesSymlinksSetting" json:"review_rules_symlinks,omitempty"`
	ReviewRulesBinary     ReviewRulesBinarySetting     `protobuf:"varint,9,opt,name=review_rules_binary,json=reviewRulesBinary,proto3,enum=bento.reports.v1.ReviewRulesBinarySetting" json:"review_rules_binary,omitempty"`
	ReviewRulesFixtures   ReviewRulesFixturesSetting   `protobuf:"varint,10,opt,name=review_rules_fixtures,json=reviewRulesFixtures,proto3,enum=bento.reports.v1.ReviewRulesFixturesSetting" json:"review_rules_fixtures,omitempty"`
	ReviewRulesWhitespace ReviewRulesWhitespaceSetting `protobuf:"varint,11,opt,name=review_rules_whitespace,json=reviewRulesWhitespace,proto3,enum=bento.reports.v1.ReviewRulesWhitespaceSetting" json:"review_rules_whitespace,omitempty"`
	ReviewRulesDeleted    ReviewRulesDeletedSetting    `protobuf:"varint,12,opt,name=review_rules_deleted,json=reviewRulesDeleted,proto3,enum=bento.reports.v1.ReviewRulesDeletedSetting" json:"review_rules_deleted,omitempty"`
	ReviewSignalsSize     *bool                        `protobuf:"varint,13,opt,name=review_signals_size,json=reviewSignalsSize,proto3,oneof" json:"review_signals_size,omitempty"`
	ReviewSignalsChurn    *bool                        `protobuf:"varint,14,opt,name=review_signals_churn,json=reviewSignalsChurn,proto3,oneof" json:"review_signals_churn,omitempty"`
	ReviewSignalsAuthors  *bool                        `protobuf:"varint,15,opt,name=review_signals_authors,json=reviewSignalsAuthors,proto3,oneof" json:"review_signals_authors,omitempty"`
	ReviewSignalsAge      *bool                        `protobuf:"varint,16,opt,name=review_signals_age,json=reviewSignalsAge,proto3,oneof" json:"review_signals_age,omitempty"`
	ReviewSignalsKind     *bool                        `protobuf:"varint,17,opt,name=review_signals_kind,json=reviewSignalsKind,proto3,oneof" json:"review_signals_kind,omitempty"`
	ReviewChannels        *bool                        `protobuf:"varint,18,opt,name=review_channels,json=reviewChannels,proto3,oneof" json:"review_channels,omitempty"`
	CommitStagedSplit     *bool                        `protobuf:"varint,19,opt,name=commit_staged_split,json=commitStagedSplit,proto3,oneof" json:"commit_staged_split,omitempty"`
	unknownFields         protoimpl.UnknownFields
	sizeCache             protoimpl.SizeCache
}

func (x *ReviewSettings) Reset() {
	*x = ReviewSettings{}
	mi := &file_bento_reports_v1_settings_proto_msgTypes[8]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *ReviewSettings) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*ReviewSettings) ProtoMessage() {}

func (x *ReviewSettings) ProtoReflect() protoreflect.Message {
	mi := &file_bento_reports_v1_settings_proto_msgTypes[8]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*ReviewSettings) Descriptor() ([]byte, []int) {
	return file_bento_reports_v1_settings_proto_rawDescGZIP(), []int{8}
}

func (x *ReviewSettings) GetReviewGroup() ReviewGroupSetting {
	if x != nil {
		return x.ReviewGroup
	}
	return ReviewGroupSetting_REVIEW_GROUP_SETTING_UNSPECIFIED
}

func (x *ReviewSettings) GetReviewFold() bool {
	if x != nil && x.ReviewFold != nil {
		return *x.ReviewFold
	}
	return false
}

func (x *ReviewSettings) GetReviewRulesIdentical() ReviewRulesIdenticalSetting {
	if x != nil {
		return x.ReviewRulesIdentical
	}
	return ReviewRulesIdenticalSetting_REVIEW_RULES_IDENTICAL_SETTING_UNSPECIFIED
}

func (x *ReviewSettings) GetReviewRulesGenerated() ReviewRulesGeneratedSetting {
	if x != nil {
		return x.ReviewRulesGenerated
	}
	return ReviewRulesGeneratedSetting_REVIEW_RULES_GENERATED_SETTING_UNSPECIFIED
}

func (x *ReviewSettings) GetReviewRulesLock() ReviewRulesLockSetting {
	if x != nil {
		return x.ReviewRulesLock
	}
	return ReviewRulesLockSetting_REVIEW_RULES_LOCK_SETTING_UNSPECIFIED
}

func (x *ReviewSettings) GetReviewRulesVendored() ReviewRulesVendoredSetting {
	if x != nil {
		return x.ReviewRulesVendored
	}
	return ReviewRulesVendoredSetting_REVIEW_RULES_VENDORED_SETTING_UNSPECIFIED
}

func (x *ReviewSettings) GetReviewRulesMoved() ReviewRulesMovedSetting {
	if x != nil {
		return x.ReviewRulesMoved
	}
	return ReviewRulesMovedSetting_REVIEW_RULES_MOVED_SETTING_UNSPECIFIED
}

func (x *ReviewSettings) GetReviewRulesSymlinks() ReviewRulesSymlinksSetting {
	if x != nil {
		return x.ReviewRulesSymlinks
	}
	return ReviewRulesSymlinksSetting_REVIEW_RULES_SYMLINKS_SETTING_UNSPECIFIED
}

func (x *ReviewSettings) GetReviewRulesBinary() ReviewRulesBinarySetting {
	if x != nil {
		return x.ReviewRulesBinary
	}
	return ReviewRulesBinarySetting_REVIEW_RULES_BINARY_SETTING_UNSPECIFIED
}

func (x *ReviewSettings) GetReviewRulesFixtures() ReviewRulesFixturesSetting {
	if x != nil {
		return x.ReviewRulesFixtures
	}
	return ReviewRulesFixturesSetting_REVIEW_RULES_FIXTURES_SETTING_UNSPECIFIED
}

func (x *ReviewSettings) GetReviewRulesWhitespace() ReviewRulesWhitespaceSetting {
	if x != nil {
		return x.ReviewRulesWhitespace
	}
	return ReviewRulesWhitespaceSetting_REVIEW_RULES_WHITESPACE_SETTING_UNSPECIFIED
}

func (x *ReviewSettings) GetReviewRulesDeleted() ReviewRulesDeletedSetting {
	if x != nil {
		return x.ReviewRulesDeleted
	}
	return ReviewRulesDeletedSetting_REVIEW_RULES_DELETED_SETTING_UNSPECIFIED
}

func (x *ReviewSettings) GetReviewSignalsSize() bool {
	if x != nil && x.ReviewSignalsSize != nil {
		return *x.ReviewSignalsSize
	}
	return false
}

func (x *ReviewSettings) GetReviewSignalsChurn() bool {
	if x != nil && x.ReviewSignalsChurn != nil {
		return *x.ReviewSignalsChurn
	}
	return false
}

func (x *ReviewSettings) GetReviewSignalsAuthors() bool {
	if x != nil && x.ReviewSignalsAuthors != nil {
		return *x.ReviewSignalsAuthors
	}
	return false
}

func (x *ReviewSettings) GetReviewSignalsAge() bool {
	if x != nil && x.ReviewSignalsAge != nil {
		return *x.ReviewSignalsAge
	}
	return false
}

func (x *ReviewSettings) GetReviewSignalsKind() bool {
	if x != nil && x.ReviewSignalsKind != nil {
		return *x.ReviewSignalsKind
	}
	return false
}

func (x *ReviewSettings) GetReviewChannels() bool {
	if x != nil && x.ReviewChannels != nil {
		return *x.ReviewChannels
	}
	return false
}

func (x *ReviewSettings) GetCommitStagedSplit() bool {
	if x != nil && x.CommitStagedSplit != nil {
		return *x.CommitStagedSplit
	}
	return false
}

type PullRequestsSettings struct {
	state                                   protoimpl.MessageState     `protogen:"open.v1"`
	NotificationsPullRequests               *bool                      `protobuf:"varint,1,opt,name=notifications_pull_requests,json=notificationsPullRequests,proto3,oneof" json:"notifications_pull_requests,omitempty"`
	NotificationsPullRequestsComments       *bool                      `protobuf:"varint,2,opt,name=notifications_pull_requests_comments,json=notificationsPullRequestsComments,proto3,oneof" json:"notifications_pull_requests_comments,omitempty"`
	NotificationsPullRequestsReviews        *bool                      `protobuf:"varint,3,opt,name=notifications_pull_requests_reviews,json=notificationsPullRequestsReviews,proto3,oneof" json:"notifications_pull_requests_reviews,omitempty"`
	NotificationsPullRequestsChecks         *bool                      `protobuf:"varint,4,opt,name=notifications_pull_requests_checks,json=notificationsPullRequestsChecks,proto3,oneof" json:"notifications_pull_requests_checks,omitempty"`
	NotificationsPullRequestsReviewRequests *bool                      `protobuf:"varint,5,opt,name=notifications_pull_requests_review_requests,json=notificationsPullRequestsReviewRequests,proto3,oneof" json:"notifications_pull_requests_review_requests,omitempty"`
	PullRequestsSuggest                     PullRequestsSuggestSetting `protobuf:"varint,6,opt,name=pull_requests_suggest,json=pullRequestsSuggest,proto3,enum=bento.reports.v1.PullRequestsSuggestSetting" json:"pull_requests_suggest,omitempty"`
	unknownFields                           protoimpl.UnknownFields
	sizeCache                               protoimpl.SizeCache
}

func (x *PullRequestsSettings) Reset() {
	*x = PullRequestsSettings{}
	mi := &file_bento_reports_v1_settings_proto_msgTypes[9]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *PullRequestsSettings) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*PullRequestsSettings) ProtoMessage() {}

func (x *PullRequestsSettings) ProtoReflect() protoreflect.Message {
	mi := &file_bento_reports_v1_settings_proto_msgTypes[9]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*PullRequestsSettings) Descriptor() ([]byte, []int) {
	return file_bento_reports_v1_settings_proto_rawDescGZIP(), []int{9}
}

func (x *PullRequestsSettings) GetNotificationsPullRequests() bool {
	if x != nil && x.NotificationsPullRequests != nil {
		return *x.NotificationsPullRequests
	}
	return false
}

func (x *PullRequestsSettings) GetNotificationsPullRequestsComments() bool {
	if x != nil && x.NotificationsPullRequestsComments != nil {
		return *x.NotificationsPullRequestsComments
	}
	return false
}

func (x *PullRequestsSettings) GetNotificationsPullRequestsReviews() bool {
	if x != nil && x.NotificationsPullRequestsReviews != nil {
		return *x.NotificationsPullRequestsReviews
	}
	return false
}

func (x *PullRequestsSettings) GetNotificationsPullRequestsChecks() bool {
	if x != nil && x.NotificationsPullRequestsChecks != nil {
		return *x.NotificationsPullRequestsChecks
	}
	return false
}

func (x *PullRequestsSettings) GetNotificationsPullRequestsReviewRequests() bool {
	if x != nil && x.NotificationsPullRequestsReviewRequests != nil {
		return *x.NotificationsPullRequestsReviewRequests
	}
	return false
}

func (x *PullRequestsSettings) GetPullRequestsSuggest() PullRequestsSuggestSetting {
	if x != nil {
		return x.PullRequestsSuggest
	}
	return PullRequestsSuggestSetting_PULL_REQUESTS_SUGGEST_SETTING_UNSPECIFIED
}

type WorktreesSettings struct {
	state              protoimpl.MessageState `protogen:"open.v1"`
	WorktreesLastPlace *bool                  `protobuf:"varint,2,opt,name=worktrees_last_place,json=worktreesLastPlace,proto3,oneof" json:"worktrees_last_place,omitempty"`
	WorktreesFetchMain *bool                  `protobuf:"varint,1,opt,name=worktrees_fetch_main,json=worktreesFetchMain,proto3,oneof" json:"worktrees_fetch_main,omitempty"`
	unknownFields      protoimpl.UnknownFields
	sizeCache          protoimpl.SizeCache
}

func (x *WorktreesSettings) Reset() {
	*x = WorktreesSettings{}
	mi := &file_bento_reports_v1_settings_proto_msgTypes[10]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *WorktreesSettings) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*WorktreesSettings) ProtoMessage() {}

func (x *WorktreesSettings) ProtoReflect() protoreflect.Message {
	mi := &file_bento_reports_v1_settings_proto_msgTypes[10]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*WorktreesSettings) Descriptor() ([]byte, []int) {
	return file_bento_reports_v1_settings_proto_rawDescGZIP(), []int{10}
}

func (x *WorktreesSettings) GetWorktreesLastPlace() bool {
	if x != nil && x.WorktreesLastPlace != nil {
		return *x.WorktreesLastPlace
	}
	return false
}

func (x *WorktreesSettings) GetWorktreesFetchMain() bool {
	if x != nil && x.WorktreesFetchMain != nil {
		return *x.WorktreesFetchMain
	}
	return false
}

type AccountsSettings struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	NewSpaceAgent NewSpaceAgentSetting   `protobuf:"varint,1,opt,name=new_space_agent,json=newSpaceAgent,proto3,enum=bento.reports.v1.NewSpaceAgentSetting" json:"new_space_agent,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *AccountsSettings) Reset() {
	*x = AccountsSettings{}
	mi := &file_bento_reports_v1_settings_proto_msgTypes[11]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *AccountsSettings) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*AccountsSettings) ProtoMessage() {}

func (x *AccountsSettings) ProtoReflect() protoreflect.Message {
	mi := &file_bento_reports_v1_settings_proto_msgTypes[11]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*AccountsSettings) Descriptor() ([]byte, []int) {
	return file_bento_reports_v1_settings_proto_rawDescGZIP(), []int{11}
}

func (x *AccountsSettings) GetNewSpaceAgent() NewSpaceAgentSetting {
	if x != nil {
		return x.NewSpaceAgent
	}
	return NewSpaceAgentSetting_NEW_SPACE_AGENT_SETTING_UNSPECIFIED
}

type RemoteEnvironmentsSettings struct {
	state                           protoimpl.MessageState `protogen:"open.v1"`
	RemoteEnvironmentsNeverSendKeys *bool                  `protobuf:"varint,1,opt,name=remote_environments_never_send_keys,json=remoteEnvironmentsNeverSendKeys,proto3,oneof" json:"remote_environments_never_send_keys,omitempty"`
	unknownFields                   protoimpl.UnknownFields
	sizeCache                       protoimpl.SizeCache
}

func (x *RemoteEnvironmentsSettings) Reset() {
	*x = RemoteEnvironmentsSettings{}
	mi := &file_bento_reports_v1_settings_proto_msgTypes[12]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *RemoteEnvironmentsSettings) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*RemoteEnvironmentsSettings) ProtoMessage() {}

func (x *RemoteEnvironmentsSettings) ProtoReflect() protoreflect.Message {
	mi := &file_bento_reports_v1_settings_proto_msgTypes[12]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*RemoteEnvironmentsSettings) Descriptor() ([]byte, []int) {
	return file_bento_reports_v1_settings_proto_rawDescGZIP(), []int{12}
}

func (x *RemoteEnvironmentsSettings) GetRemoteEnvironmentsNeverSendKeys() bool {
	if x != nil && x.RemoteEnvironmentsNeverSendKeys != nil {
		return *x.RemoteEnvironmentsNeverSendKeys
	}
	return false
}

type SandboxingSettings struct {
	state                    protoimpl.MessageState          `protogen:"open.v1"`
	SandboxingNewSpacesRunIn SandboxingNewSpacesRunInSetting `protobuf:"varint,1,opt,name=sandboxing_new_spaces_run_in,json=sandboxingNewSpacesRunIn,proto3,enum=bento.reports.v1.SandboxingNewSpacesRunInSetting" json:"sandboxing_new_spaces_run_in,omitempty"`
	SandboxingUsualNetwork   SandboxingUsualNetworkSetting   `protobuf:"varint,2,opt,name=sandboxing_usual_network,json=sandboxingUsualNetwork,proto3,enum=bento.reports.v1.SandboxingUsualNetworkSetting" json:"sandboxing_usual_network,omitempty"`
	unknownFields            protoimpl.UnknownFields
	sizeCache                protoimpl.SizeCache
}

func (x *SandboxingSettings) Reset() {
	*x = SandboxingSettings{}
	mi := &file_bento_reports_v1_settings_proto_msgTypes[13]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *SandboxingSettings) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*SandboxingSettings) ProtoMessage() {}

func (x *SandboxingSettings) ProtoReflect() protoreflect.Message {
	mi := &file_bento_reports_v1_settings_proto_msgTypes[13]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*SandboxingSettings) Descriptor() ([]byte, []int) {
	return file_bento_reports_v1_settings_proto_rawDescGZIP(), []int{13}
}

func (x *SandboxingSettings) GetSandboxingNewSpacesRunIn() SandboxingNewSpacesRunInSetting {
	if x != nil {
		return x.SandboxingNewSpacesRunIn
	}
	return SandboxingNewSpacesRunInSetting_SANDBOXING_NEW_SPACES_RUN_IN_SETTING_UNSPECIFIED
}

func (x *SandboxingSettings) GetSandboxingUsualNetwork() SandboxingUsualNetworkSetting {
	if x != nil {
		return x.SandboxingUsualNetwork
	}
	return SandboxingUsualNetworkSetting_SANDBOXING_USUAL_NETWORK_SETTING_UNSPECIFIED
}

type GitHubSettings struct {
	state            protoimpl.MessageState `protogen:"open.v1"`
	GithubViewedSync *bool                  `protobuf:"varint,1,opt,name=github_viewed_sync,json=githubViewedSync,proto3,oneof" json:"github_viewed_sync,omitempty"`
	unknownFields    protoimpl.UnknownFields
	sizeCache        protoimpl.SizeCache
}

func (x *GitHubSettings) Reset() {
	*x = GitHubSettings{}
	mi := &file_bento_reports_v1_settings_proto_msgTypes[14]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *GitHubSettings) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*GitHubSettings) ProtoMessage() {}

func (x *GitHubSettings) ProtoReflect() protoreflect.Message {
	mi := &file_bento_reports_v1_settings_proto_msgTypes[14]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*GitHubSettings) Descriptor() ([]byte, []int) {
	return file_bento_reports_v1_settings_proto_rawDescGZIP(), []int{14}
}

func (x *GitHubSettings) GetGithubViewedSync() bool {
	if x != nil && x.GithubViewedSync != nil {
		return *x.GithubViewedSync
	}
	return false
}

type SearchSettings struct {
	state               protoimpl.MessageState `protogen:"open.v1"`
	SearchReadSentences *bool                  `protobuf:"varint,1,opt,name=search_read_sentences,json=searchReadSentences,proto3,oneof" json:"search_read_sentences,omitempty"`
	unknownFields       protoimpl.UnknownFields
	sizeCache           protoimpl.SizeCache
}

func (x *SearchSettings) Reset() {
	*x = SearchSettings{}
	mi := &file_bento_reports_v1_settings_proto_msgTypes[15]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *SearchSettings) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*SearchSettings) ProtoMessage() {}

func (x *SearchSettings) ProtoReflect() protoreflect.Message {
	mi := &file_bento_reports_v1_settings_proto_msgTypes[15]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*SearchSettings) Descriptor() ([]byte, []int) {
	return file_bento_reports_v1_settings_proto_rawDescGZIP(), []int{15}
}

func (x *SearchSettings) GetSearchReadSentences() bool {
	if x != nil && x.SearchReadSentences != nil {
		return *x.SearchReadSentences
	}
	return false
}

type UsageSettings struct {
	state                 protoimpl.MessageState       `protogen:"open.v1"`
	UsageRulesBurstAction UsageRulesBurstActionSetting `protobuf:"varint,1,opt,name=usage_rules_burst_action,json=usageRulesBurstAction,proto3,enum=bento.reports.v1.UsageRulesBurstActionSetting" json:"usage_rules_burst_action,omitempty"`
	UsageRulesDayAction   UsageRulesDayActionSetting   `protobuf:"varint,2,opt,name=usage_rules_day_action,json=usageRulesDayAction,proto3,enum=bento.reports.v1.UsageRulesDayActionSetting" json:"usage_rules_day_action,omitempty"`
	UsageShow             *bool                        `protobuf:"varint,3,opt,name=usage_show,json=usageShow,proto3,oneof" json:"usage_show,omitempty"`
	UsageAlerts           *bool                        `protobuf:"varint,4,opt,name=usage_alerts,json=usageAlerts,proto3,oneof" json:"usage_alerts,omitempty"`
	UsagePace             *bool                        `protobuf:"varint,5,opt,name=usage_pace,json=usagePace,proto3,oneof" json:"usage_pace,omitempty"`
	UsageReset            *bool                        `protobuf:"varint,6,opt,name=usage_reset,json=usageReset,proto3,oneof" json:"usage_reset,omitempty"`
	UsageShares           *bool                        `protobuf:"varint,7,opt,name=usage_shares,json=usageShares,proto3,oneof" json:"usage_shares,omitempty"`
	unknownFields         protoimpl.UnknownFields
	sizeCache             protoimpl.SizeCache
}

func (x *UsageSettings) Reset() {
	*x = UsageSettings{}
	mi := &file_bento_reports_v1_settings_proto_msgTypes[16]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *UsageSettings) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*UsageSettings) ProtoMessage() {}

func (x *UsageSettings) ProtoReflect() protoreflect.Message {
	mi := &file_bento_reports_v1_settings_proto_msgTypes[16]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*UsageSettings) Descriptor() ([]byte, []int) {
	return file_bento_reports_v1_settings_proto_rawDescGZIP(), []int{16}
}

func (x *UsageSettings) GetUsageRulesBurstAction() UsageRulesBurstActionSetting {
	if x != nil {
		return x.UsageRulesBurstAction
	}
	return UsageRulesBurstActionSetting_USAGE_RULES_BURST_ACTION_SETTING_UNSPECIFIED
}

func (x *UsageSettings) GetUsageRulesDayAction() UsageRulesDayActionSetting {
	if x != nil {
		return x.UsageRulesDayAction
	}
	return UsageRulesDayActionSetting_USAGE_RULES_DAY_ACTION_SETTING_UNSPECIFIED
}

func (x *UsageSettings) GetUsageShow() bool {
	if x != nil && x.UsageShow != nil {
		return *x.UsageShow
	}
	return false
}

func (x *UsageSettings) GetUsageAlerts() bool {
	if x != nil && x.UsageAlerts != nil {
		return *x.UsageAlerts
	}
	return false
}

func (x *UsageSettings) GetUsagePace() bool {
	if x != nil && x.UsagePace != nil {
		return *x.UsagePace
	}
	return false
}

func (x *UsageSettings) GetUsageReset() bool {
	if x != nil && x.UsageReset != nil {
		return *x.UsageReset
	}
	return false
}

func (x *UsageSettings) GetUsageShares() bool {
	if x != nil && x.UsageShares != nil {
		return *x.UsageShares
	}
	return false
}

type BetaSettings struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	BetaPrivateVm *bool                  `protobuf:"varint,1,opt,name=beta_private_vm,json=betaPrivateVm,proto3,oneof" json:"beta_private_vm,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *BetaSettings) Reset() {
	*x = BetaSettings{}
	mi := &file_bento_reports_v1_settings_proto_msgTypes[17]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *BetaSettings) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*BetaSettings) ProtoMessage() {}

func (x *BetaSettings) ProtoReflect() protoreflect.Message {
	mi := &file_bento_reports_v1_settings_proto_msgTypes[17]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*BetaSettings) Descriptor() ([]byte, []int) {
	return file_bento_reports_v1_settings_proto_rawDescGZIP(), []int{17}
}

func (x *BetaSettings) GetBetaPrivateVm() bool {
	if x != nil && x.BetaPrivateVm != nil {
		return *x.BetaPrivateVm
	}
	return false
}

var File_bento_reports_v1_settings_proto protoreflect.FileDescriptor

const file_bento_reports_v1_settings_proto_rawDesc = "" +
	"\n" +
	"\x1fbento/reports/v1/settings.proto\x12\x10bento.reports.v1\"\xcb\b\n" +
	"\rSettingsInUse\x12;\n" +
	"\ageneral\x18\x01 \x01(\v2!.bento.reports.v1.GeneralSettingsR\ageneral\x128\n" +
	"\x06agents\x18\x10 \x01(\v2 .bento.reports.v1.AgentsSettingsR\x06agents\x12M\n" +
	"\rnotifications\x18\x02 \x01(\v2'.bento.reports.v1.NotificationsSettingsR\rnotifications\x128\n" +
	"\x06keymap\x18\x03 \x01(\v2 .bento.reports.v1.KeymapSettingsR\x06keymap\x12>\n" +
	"\bterminal\x18\x04 \x01(\v2\".bento.reports.v1.TerminalSettingsR\bterminal\x128\n" +
	"\x06editor\x18\x05 \x01(\v2 .bento.reports.v1.EditorSettingsR\x06editor\x122\n" +
	"\x04diff\x18\x06 \x01(\v2\x1e.bento.reports.v1.DiffSettingsR\x04diff\x128\n" +
	"\x06review\x18\a \x01(\v2 .bento.reports.v1.ReviewSettingsR\x06review\x12K\n" +
	"\rpull_requests\x18\b \x01(\v2&.bento.reports.v1.PullRequestsSettingsR\fpullRequests\x12A\n" +
	"\tworktrees\x18\t \x01(\v2#.bento.reports.v1.WorktreesSettingsR\tworktrees\x12>\n" +
	"\baccounts\x18\n" +
	" \x01(\v2\".bento.reports.v1.AccountsSettingsR\baccounts\x12]\n" +
	"\x13remote_environments\x18\x11 \x01(\v2,.bento.reports.v1.RemoteEnvironmentsSettingsR\x12remoteEnvironments\x12D\n" +
	"\n" +
	"sandboxing\x18\v \x01(\v2$.bento.reports.v1.SandboxingSettingsR\n" +
	"sandboxing\x128\n" +
	"\x06github\x18\f \x01(\v2 .bento.reports.v1.GitHubSettingsR\x06github\x128\n" +
	"\x06search\x18\r \x01(\v2 .bento.reports.v1.SearchSettingsR\x06search\x125\n" +
	"\x05usage\x18\x0e \x01(\v2\x1f.bento.reports.v1.UsageSettingsR\x05usage\x122\n" +
	"\x04beta\x18\x0f \x01(\v2\x1e.bento.reports.v1.BetaSettingsR\x04beta\"\x94\x02\n" +
	"\x0fGeneralSettings\x12Q\n" +
	"\x10tabs_close_grace\x18\x01 \x01(\x0e2'.bento.reports.v1.TabsCloseGraceSettingR\x0etabsCloseGrace\x12;\n" +
	"\x18tabs_close_on_clean_exit\x18\x02 \x01(\bH\x00R\x14tabsCloseOnCleanExit\x88\x01\x01B\x1b\n" +
	"\x19_tabs_close_on_clean_exitJ\x04\b\x03\x10\x04J\x04\b\x04\x10\x05J\x04\b\x05\x10\x06R\x12agents_sleep_afterR\x15restart_working_agentR\x17tabs_stop_working_agent\"\xee\x05\n" +
	"\x0eAgentsSettings\x12W\n" +
	"\x12agents_sleep_after\x18\x01 \x01(\x0e2).bento.reports.v1.AgentsSleepAfterSettingR\x10agentsSleepAfter\x12`\n" +
	"\x15restart_working_agent\x18\x02 \x01(\x0e2,.bento.reports.v1.RestartWorkingAgentSettingR\x13restartWorkingAgent\x12:\n" +
	"\x17tabs_stop_working_agent\x18\x03 \x01(\bH\x00R\x14tabsStopWorkingAgent\x88\x01\x01\x123\n" +
	"\x13computer_keep_awake\x18\x04 \x01(\bH\x01R\x11computerKeepAwake\x88\x01\x01\x12>\n" +
	"\x19computer_awake_on_battery\x18\x05 \x01(\bH\x02R\x16computerAwakeOnBattery\x88\x01\x01\x12>\n" +
	"\x19computer_awake_lid_closed\x18\x06 \x01(\bH\x03R\x16computerAwakeLidClosed\x88\x01\x01\x12D\n" +
	"\x1ccomputer_awake_while_waiting\x18\a \x01(\bH\x04R\x19computerAwakeWhileWaiting\x88\x01\x01\x12<\n" +
	"\x18computer_keep_display_on\x18\b \x01(\bH\x05R\x15computerKeepDisplayOn\x88\x01\x01B\x1a\n" +
	"\x18_tabs_stop_working_agentB\x16\n" +
	"\x14_computer_keep_awakeB\x1c\n" +
	"\x1a_computer_awake_on_batteryB\x1c\n" +
	"\x1a_computer_awake_lid_closedB\x1f\n" +
	"\x1d_computer_awake_while_waitingB\x1b\n" +
	"\x19_computer_keep_display_on\"\xae\x03\n" +
	"\x15NotificationsSettings\x124\n" +
	"\x13notifications_sound\x18\x01 \x01(\bH\x00R\x12notificationsSound\x88\x01\x01\x12=\n" +
	"\x18notifications_dock_badge\x18\x02 \x01(\bH\x01R\x16notificationsDockBadge\x88\x01\x01\x126\n" +
	"\x14notifications_notice\x18\x03 \x01(\bH\x02R\x13notificationsNotice\x88\x01\x01\x124\n" +
	"\x13notifications_pulse\x18\x04 \x01(\bH\x03R\x12notificationsPulse\x88\x01\x01\x124\n" +
	"\x13notifications_toast\x18\x05 \x01(\bH\x04R\x12notificationsToast\x88\x01\x01B\x16\n" +
	"\x14_notifications_soundB\x1b\n" +
	"\x19_notifications_dock_badgeB\x17\n" +
	"\x15_notifications_noticeB\x16\n" +
	"\x14_notifications_pulseB\x16\n" +
	"\x14_notifications_toast\"\x9d\x01\n" +
	"\x0eKeymapSettings\x12J\n" +
	"\rkeymap_preset\x18\x01 \x01(\x0e2%.bento.reports.v1.KeymapPresetSettingR\fkeymapPreset\x12+\n" +
	"\x0fkeymap_key_tips\x18\x02 \x01(\bH\x00R\rkeymapKeyTips\x88\x01\x01B\x12\n" +
	"\x10_keymap_key_tips\"\xd0\x04\n" +
	"\x10TerminalSettings\x12B\n" +
	"\x1bterminal_block_agent_escape\x18\x01 \x01(\bH\x00R\x18terminalBlockAgentEscape\x88\x01\x01\x12;\n" +
	"\x17terminal_secure_prompts\x18\x05 \x01(\bH\x01R\x15terminalSecurePrompts\x88\x01\x01\x12H\n" +
	"\x1eterminal_secure_keyboard_entry\x18\x06 \x01(\bH\x02R\x1bterminalSecureKeyboardEntry\x88\x01\x01\x12A\n" +
	"\x1aterminal_shell_integration\x18\x02 \x01(\bH\x03R\x18terminalShellIntegration\x88\x01\x01\x12`\n" +
	"\x15terminal_typed_agents\x18\x03 \x01(\x0e2,.bento.reports.v1.TerminalTypedAgentsSettingR\x13terminalTypedAgents\x125\n" +
	"\x14terminal_offer_rerun\x18\x04 \x01(\bH\x04R\x12terminalOfferRerun\x88\x01\x01B\x1e\n" +
	"\x1c_terminal_block_agent_escapeB\x1a\n" +
	"\x18_terminal_secure_promptsB!\n" +
	"\x1f_terminal_secure_keyboard_entryB\x1d\n" +
	"\x1b_terminal_shell_integrationB\x17\n" +
	"\x15_terminal_offer_rerun\"\xf7\x16\n" +
	"\x0eEditorSettings\x12K\n" +
	"\x0eeditor_open_in\x18\x01 \x01(\x0e2%.bento.reports.v1.EditorOpenInSettingR\feditorOpenIn\x12P\n" +
	"\x0feditor_autosave\x18\x02 \x01(\x0e2'.bento.reports.v1.EditorAutosaveSettingR\x0eeditorAutosave\x12T\n" +
	"\x11markdown_opens_in\x18\x03 \x01(\x0e2(.bento.reports.v1.MarkdownOpensInSettingR\x0fmarkdownOpensIn\x129\n" +
	"\x16markdown_remote_images\x18\x04 \x01(\bH\x00R\x14markdownRemoteImages\x88\x01\x01\x12/\n" +
	"\x11editor_hover_docs\x18\x12 \x01(\bH\x01R\x0feditorHoverDocs\x88\x01\x01\x12;\n" +
	"\x18editor_format_on_save_go\x18\x13 \x01(\bH\x02R\x14editorFormatOnSaveGo\x88\x01\x01\x12K\n" +
	" editor_format_on_save_typescript\x18\x14 \x01(\bH\x03R\x1ceditorFormatOnSaveTypescript\x88\x01\x01\x12?\n" +
	"\x1aeditor_format_on_save_rust\x18\x15 \x01(\bH\x04R\x16editorFormatOnSaveRust\x88\x01\x01\x12C\n" +
	"\x1ceditor_format_on_save_python\x18\x16 \x01(\bH\x05R\x18editorFormatOnSavePython\x88\x01\x01\x129\n" +
	"\x17editor_format_on_save_c\x18\x17 \x01(\bH\x06R\x13editorFormatOnSaveC\x88\x01\x01\x12?\n" +
	"\x1aeditor_format_on_save_java\x18\x18 \x01(\bH\aR\x16editorFormatOnSaveJava\x88\x01\x01\x12C\n" +
	"\x1ceditor_format_on_save_kotlin\x18\x19 \x01(\bH\bR\x18editorFormatOnSaveKotlin\x88\x01\x01\x12C\n" +
	"\x1ceditor_format_on_save_csharp\x18\x1a \x01(\bH\tR\x18editorFormatOnSaveCsharp\x88\x01\x01\x12=\n" +
	"\x19editor_format_on_save_php\x18\x1b \x01(\bH\n" +
	"R\x15editorFormatOnSavePhp\x88\x01\x01\x12A\n" +
	"\x1beditor_format_on_save_swift\x18\x1c \x01(\bH\vR\x17editorFormatOnSaveSwift\x88\x01\x01\x12M\n" +
	"!editor_format_on_save_shellscript\x18\x1d \x01(\bH\fR\x1deditorFormatOnSaveShellscript\x88\x01\x01\x12=\n" +
	"\x19editor_format_on_save_sql\x18\x1e \x01(\bH\rR\x15editorFormatOnSaveSql\x88\x01\x01\x12@\n" +
	"\x1aeditor_language_servers_go\x18\x05 \x01(\bH\x0eR\x17editorLanguageServersGo\x88\x01\x01\x12P\n" +
	"\"editor_language_servers_typescript\x18\x06 \x01(\bH\x0fR\x1feditorLanguageServersTypescript\x88\x01\x01\x12D\n" +
	"\x1ceditor_language_servers_rust\x18\a \x01(\bH\x10R\x19editorLanguageServersRust\x88\x01\x01\x12H\n" +
	"\x1eeditor_language_servers_python\x18\t \x01(\bH\x11R\x1beditorLanguageServersPython\x88\x01\x01\x12>\n" +
	"\x19editor_language_servers_c\x18\n" +
	" \x01(\bH\x12R\x16editorLanguageServersC\x88\x01\x01\x12D\n" +
	"\x1ceditor_language_servers_java\x18\v \x01(\bH\x13R\x19editorLanguageServersJava\x88\x01\x01\x12H\n" +
	"\x1eeditor_language_servers_kotlin\x18\f \x01(\bH\x14R\x1beditorLanguageServersKotlin\x88\x01\x01\x12H\n" +
	"\x1eeditor_language_servers_csharp\x18\r \x01(\bH\x15R\x1beditorLanguageServersCsharp\x88\x01\x01\x12B\n" +
	"\x1beditor_language_servers_php\x18\x0e \x01(\bH\x16R\x18editorLanguageServersPhp\x88\x01\x01\x12F\n" +
	"\x1deditor_language_servers_swift\x18\x0f \x01(\bH\x17R\x1aeditorLanguageServersSwift\x88\x01\x01\x12R\n" +
	"#editor_language_servers_shellscript\x18\x10 \x01(\bH\x18R editorLanguageServersShellscript\x88\x01\x01\x12B\n" +
	"\x1beditor_language_servers_sql\x18\x11 \x01(\bH\x19R\x18editorLanguageServersSql\x88\x01\x01\x12\"\n" +
	"\n" +
	"editor_vim\x18\b \x01(\bH\x1aR\teditorVim\x88\x01\x01B\x19\n" +
	"\x17_markdown_remote_imagesB\x14\n" +
	"\x12_editor_hover_docsB\x1b\n" +
	"\x19_editor_format_on_save_goB#\n" +
	"!_editor_format_on_save_typescriptB\x1d\n" +
	"\x1b_editor_format_on_save_rustB\x1f\n" +
	"\x1d_editor_format_on_save_pythonB\x1a\n" +
	"\x18_editor_format_on_save_cB\x1d\n" +
	"\x1b_editor_format_on_save_javaB\x1f\n" +
	"\x1d_editor_format_on_save_kotlinB\x1f\n" +
	"\x1d_editor_format_on_save_csharpB\x1c\n" +
	"\x1a_editor_format_on_save_phpB\x1e\n" +
	"\x1c_editor_format_on_save_swiftB$\n" +
	"\"_editor_format_on_save_shellscriptB\x1c\n" +
	"\x1a_editor_format_on_save_sqlB\x1d\n" +
	"\x1b_editor_language_servers_goB%\n" +
	"#_editor_language_servers_typescriptB\x1f\n" +
	"\x1d_editor_language_servers_rustB!\n" +
	"\x1f_editor_language_servers_pythonB\x1c\n" +
	"\x1a_editor_language_servers_cB\x1f\n" +
	"\x1d_editor_language_servers_javaB!\n" +
	"\x1f_editor_language_servers_kotlinB!\n" +
	"\x1f_editor_language_servers_csharpB\x1e\n" +
	"\x1c_editor_language_servers_phpB \n" +
	"\x1e_editor_language_servers_swiftB&\n" +
	"$_editor_language_servers_shellscriptB\x1e\n" +
	"\x1c_editor_language_servers_sqlB\r\n" +
	"\v_editor_vim\"d\n" +
	"\fDiffSettings\x12T\n" +
	"\x11diff_live_changes\x18\x01 \x01(\x0e2(.bento.reports.v1.DiffLiveChangesSettingR\x0fdiffLiveChanges\"\xea\f\n" +
	"\x0eReviewSettings\x12G\n" +
	"\freview_group\x18\x01 \x01(\x0e2$.bento.reports.v1.ReviewGroupSettingR\vreviewGroup\x12$\n" +
	"\vreview_fold\x18\x02 \x01(\bH\x00R\n" +
	"reviewFold\x88\x01\x01\x12c\n" +
	"\x16review_rules_identical\x18\x03 \x01(\x0e2-.bento.reports.v1.ReviewRulesIdenticalSettingR\x14reviewRulesIdentical\x12c\n" +
	"\x16review_rules_generated\x18\x04 \x01(\x0e2-.bento.reports.v1.ReviewRulesGeneratedSettingR\x14reviewRulesGenerated\x12T\n" +
	"\x11review_rules_lock\x18\x05 \x01(\x0e2(.bento.reports.v1.ReviewRulesLockSettingR\x0freviewRulesLock\x12`\n" +
	"\x15review_rules_vendored\x18\x06 \x01(\x0e2,.bento.reports.v1.ReviewRulesVendoredSettingR\x13reviewRulesVendored\x12W\n" +
	"\x12review_rules_moved\x18\a \x01(\x0e2).bento.reports.v1.ReviewRulesMovedSettingR\x10reviewRulesMoved\x12`\n" +
	"\x15review_rules_symlinks\x18\b \x01(\x0e2,.bento.reports.v1.ReviewRulesSymlinksSettingR\x13reviewRulesSymlinks\x12Z\n" +
	"\x13review_rules_binary\x18\t \x01(\x0e2*.bento.reports.v1.ReviewRulesBinarySettingR\x11reviewRulesBinary\x12`\n" +
	"\x15review_rules_fixtures\x18\n" +
	" \x01(\x0e2,.bento.reports.v1.ReviewRulesFixturesSettingR\x13reviewRulesFixtures\x12f\n" +
	"\x17review_rules_whitespace\x18\v \x01(\x0e2..bento.reports.v1.ReviewRulesWhitespaceSettingR\x15reviewRulesWhitespace\x12]\n" +
	"\x14review_rules_deleted\x18\f \x01(\x0e2+.bento.reports.v1.ReviewRulesDeletedSettingR\x12reviewRulesDeleted\x123\n" +
	"\x13review_signals_size\x18\r \x01(\bH\x01R\x11reviewSignalsSize\x88\x01\x01\x125\n" +
	"\x14review_signals_churn\x18\x0e \x01(\bH\x02R\x12reviewSignalsChurn\x88\x01\x01\x129\n" +
	"\x16review_signals_authors\x18\x0f \x01(\bH\x03R\x14reviewSignalsAuthors\x88\x01\x01\x121\n" +
	"\x12review_signals_age\x18\x10 \x01(\bH\x04R\x10reviewSignalsAge\x88\x01\x01\x123\n" +
	"\x13review_signals_kind\x18\x11 \x01(\bH\x05R\x11reviewSignalsKind\x88\x01\x01\x12,\n" +
	"\x0freview_channels\x18\x12 \x01(\bH\x06R\x0ereviewChannels\x88\x01\x01\x123\n" +
	"\x13commit_staged_split\x18\x13 \x01(\bH\aR\x11commitStagedSplit\x88\x01\x01B\x0e\n" +
	"\f_review_foldB\x16\n" +
	"\x14_review_signals_sizeB\x17\n" +
	"\x15_review_signals_churnB\x19\n" +
	"\x17_review_signals_authorsB\x15\n" +
	"\x13_review_signals_ageB\x16\n" +
	"\x14_review_signals_kindB\x12\n" +
	"\x10_review_channelsB\x16\n" +
	"\x14_commit_staged_split\"\xe4\x05\n" +
	"\x14PullRequestsSettings\x12C\n" +
	"\x1bnotifications_pull_requests\x18\x01 \x01(\bH\x00R\x19notificationsPullRequests\x88\x01\x01\x12T\n" +
	"$notifications_pull_requests_comments\x18\x02 \x01(\bH\x01R!notificationsPullRequestsComments\x88\x01\x01\x12R\n" +
	"#notifications_pull_requests_reviews\x18\x03 \x01(\bH\x02R notificationsPullRequestsReviews\x88\x01\x01\x12P\n" +
	"\"notifications_pull_requests_checks\x18\x04 \x01(\bH\x03R\x1fnotificationsPullRequestsChecks\x88\x01\x01\x12a\n" +
	"+notifications_pull_requests_review_requests\x18\x05 \x01(\bH\x04R'notificationsPullRequestsReviewRequests\x88\x01\x01\x12`\n" +
	"\x15pull_requests_suggest\x18\x06 \x01(\x0e2,.bento.reports.v1.PullRequestsSuggestSettingR\x13pullRequestsSuggestB\x1e\n" +
	"\x1c_notifications_pull_requestsB'\n" +
	"%_notifications_pull_requests_commentsB&\n" +
	"$_notifications_pull_requests_reviewsB%\n" +
	"#_notifications_pull_requests_checksB.\n" +
	",_notifications_pull_requests_review_requests\"\xb3\x01\n" +
	"\x11WorktreesSettings\x125\n" +
	"\x14worktrees_last_place\x18\x02 \x01(\bH\x00R\x12worktreesLastPlace\x88\x01\x01\x125\n" +
	"\x14worktrees_fetch_main\x18\x01 \x01(\bH\x01R\x12worktreesFetchMain\x88\x01\x01B\x17\n" +
	"\x15_worktrees_last_placeB\x17\n" +
	"\x15_worktrees_fetch_main\"b\n" +
	"\x10AccountsSettings\x12N\n" +
	"\x0fnew_space_agent\x18\x01 \x01(\x0e2&.bento.reports.v1.NewSpaceAgentSettingR\rnewSpaceAgent\"\x97\x01\n" +
	"\x1aRemoteEnvironmentsSettings\x12Q\n" +
	"#remote_environments_never_send_keys\x18\x01 \x01(\bH\x00R\x1fremoteEnvironmentsNeverSendKeys\x88\x01\x01B&\n" +
	"$_remote_environments_never_send_keys\"\xf2\x01\n" +
	"\x12SandboxingSettings\x12q\n" +
	"\x1csandboxing_new_spaces_run_in\x18\x01 \x01(\x0e21.bento.reports.v1.SandboxingNewSpacesRunInSettingR\x18sandboxingNewSpacesRunIn\x12i\n" +
	"\x18sandboxing_usual_network\x18\x02 \x01(\x0e2/.bento.reports.v1.SandboxingUsualNetworkSettingR\x16sandboxingUsualNetwork\"Z\n" +
	"\x0eGitHubSettings\x121\n" +
	"\x12github_viewed_sync\x18\x01 \x01(\bH\x00R\x10githubViewedSync\x88\x01\x01B\x15\n" +
	"\x13_github_viewed_sync\"c\n" +
	"\x0eSearchSettings\x127\n" +
	"\x15search_read_sentences\x18\x01 \x01(\bH\x00R\x13searchReadSentences\x88\x01\x01B\x18\n" +
	"\x16_search_read_sentences\"\xe9\x03\n" +
	"\rUsageSettings\x12g\n" +
	"\x18usage_rules_burst_action\x18\x01 \x01(\x0e2..bento.reports.v1.UsageRulesBurstActionSettingR\x15usageRulesBurstAction\x12a\n" +
	"\x16usage_rules_day_action\x18\x02 \x01(\x0e2,.bento.reports.v1.UsageRulesDayActionSettingR\x13usageRulesDayAction\x12\"\n" +
	"\n" +
	"usage_show\x18\x03 \x01(\bH\x00R\tusageShow\x88\x01\x01\x12&\n" +
	"\fusage_alerts\x18\x04 \x01(\bH\x01R\vusageAlerts\x88\x01\x01\x12\"\n" +
	"\n" +
	"usage_pace\x18\x05 \x01(\bH\x02R\tusagePace\x88\x01\x01\x12$\n" +
	"\vusage_reset\x18\x06 \x01(\bH\x03R\n" +
	"usageReset\x88\x01\x01\x12&\n" +
	"\fusage_shares\x18\a \x01(\bH\x04R\vusageShares\x88\x01\x01B\r\n" +
	"\v_usage_showB\x0f\n" +
	"\r_usage_alertsB\r\n" +
	"\v_usage_paceB\x0e\n" +
	"\f_usage_resetB\x0f\n" +
	"\r_usage_shares\"\x88\x01\n" +
	"\fBetaSettings\x12+\n" +
	"\x0fbeta_private_vm\x18\x01 \x01(\bH\x00R\rbetaPrivateVm\x88\x01\x01B\x12\n" +
	"\x10_beta_private_vmJ\x04\b\x02\x10\x03J\x04\b\x03\x10\x04R\x11beta_keep_runningR\x18beta_remote_environments*\xdb\x01\n" +
	"\x15TabsCloseGraceSetting\x12(\n" +
	"$TABS_CLOSE_GRACE_SETTING_UNSPECIFIED\x10\x00\x12 \n" +
	"\x1cTABS_CLOSE_GRACE_SETTING_OFF\x10\x01\x12'\n" +
	"#TABS_CLOSE_GRACE_SETTING_10_SECONDS\x10\x02\x12%\n" +
	"!TABS_CLOSE_GRACE_SETTING_1_MINUTE\x10\x03\x12&\n" +
	"\"TABS_CLOSE_GRACE_SETTING_5_MINUTES\x10\x04*\x8b\x02\n" +
	"\x17AgentsSleepAfterSetting\x12*\n" +
	"&AGENTS_SLEEP_AFTER_SETTING_UNSPECIFIED\x10\x00\x12$\n" +
	" AGENTS_SLEEP_AFTER_SETTING_NEVER\x10\x01\x12)\n" +
	"%AGENTS_SLEEP_AFTER_SETTING_30_MINUTES\x10\x02\x12%\n" +
	"!AGENTS_SLEEP_AFTER_SETTING_1_HOUR\x10\x03\x12&\n" +
	"\"AGENTS_SLEEP_AFTER_SETTING_4_HOURS\x10\x04\x12$\n" +
	" AGENTS_SLEEP_AFTER_SETTING_1_DAY\x10\x05*\xc5\x01\n" +
	"\x1aRestartWorkingAgentSetting\x12-\n" +
	")RESTART_WORKING_AGENT_SETTING_UNSPECIFIED\x10\x00\x12&\n" +
	"\"RESTART_WORKING_AGENT_SETTING_MARK\x10\x01\x12(\n" +
	"$RESTART_WORKING_AGENT_SETTING_RESUME\x10\x02\x12&\n" +
	"\"RESTART_WORKING_AGENT_SETTING_IDLE\x10\x03*\x83\x01\n" +
	"\x13KeymapPresetSetting\x12%\n" +
	"!KEYMAP_PRESET_SETTING_UNSPECIFIED\x10\x00\x12#\n" +
	"\x1fKEYMAP_PRESET_SETTING_JETBRAINS\x10\x01\x12 \n" +
	"\x1cKEYMAP_PRESET_SETTING_PREFIX\x10\x02*\x9e\x01\n" +
	"\x1aTerminalTypedAgentsSetting\x12-\n" +
	")TERMINAL_TYPED_AGENTS_SETTING_UNSPECIFIED\x10\x00\x12(\n" +
	"$TERMINAL_TYPED_AGENTS_SETTING_AGENTS\x10\x01\x12'\n" +
	"#TERMINAL_TYPED_AGENTS_SETTING_TYPED\x10\x02*\x85\x01\n" +
	"\x13EditorOpenInSetting\x12&\n" +
	"\"EDITOR_OPEN_IN_SETTING_UNSPECIFIED\x10\x00\x12\"\n" +
	"\x1eEDITOR_OPEN_IN_SETTING_PREVIEW\x10\x01\x12\"\n" +
	"\x1eEDITOR_OPEN_IN_SETTING_NEW_TAB\x10\x02*\x88\x02\n" +
	"\x15EditorAutosaveSetting\x12'\n" +
	"#EDITOR_AUTOSAVE_SETTING_UNSPECIFIED\x10\x00\x12;\n" +
	"7EDITOR_AUTOSAVE_SETTING_ON_SWITCH_IDLE_CLOSE_AND_COMMIT\x10\x01\x12!\n" +
	"\x1dEDITOR_AUTOSAVE_SETTING_DELAY\x10\x02\x12!\n" +
	"\x1dEDITOR_AUTOSAVE_SETTING_FOCUS\x10\x03\x12\"\n" +
	"\x1eEDITOR_AUTOSAVE_SETTING_WINDOW\x10\x04\x12\x1f\n" +
	"\x1bEDITOR_AUTOSAVE_SETTING_OFF\x10\x05*\xda\x01\n" +
	"\x16MarkdownOpensInSetting\x12)\n" +
	"%MARKDOWN_OPENS_IN_SETTING_UNSPECIFIED\x10\x00\x12&\n" +
	"\"MARKDOWN_OPENS_IN_SETTING_RENDERED\x10\x01\x12\"\n" +
	"\x1eMARKDOWN_OPENS_IN_SETTING_LIVE\x10\x04\x12#\n" +
	"\x1fMARKDOWN_OPENS_IN_SETTING_SPLIT\x10\x02\x12$\n" +
	" MARKDOWN_OPENS_IN_SETTING_SOURCE\x10\x03*\xb4\x01\n" +
	"\x16DiffLiveChangesSetting\x12)\n" +
	"%DIFF_LIVE_CHANGES_SETTING_UNSPECIFIED\x10\x00\x12&\n" +
	"\"DIFF_LIVE_CHANGES_SETTING_ANIMATED\x10\x01\x12$\n" +
	" DIFF_LIVE_CHANGES_SETTING_STATIC\x10\x02\x12!\n" +
	"\x1dDIFF_LIVE_CHANGES_SETTING_OFF\x10\x03*\xad\x01\n" +
	"\x12ReviewGroupSetting\x12$\n" +
	" REVIEW_GROUP_SETTING_UNSPECIFIED\x10\x00\x12\x1e\n" +
	"\x1aREVIEW_GROUP_SETTING_NEVER\x10\x01\x120\n" +
	",REVIEW_GROUP_SETTING_ABOVE_A_NUMBER_OF_FILES\x10\x02\x12\x1f\n" +
	"\x1bREVIEW_GROUP_SETTING_ALWAYS\x10\x03*\xc8\x01\n" +
	"\x1bReviewRulesIdenticalSetting\x12.\n" +
	"*REVIEW_RULES_IDENTICAL_SETTING_UNSPECIFIED\x10\x00\x12'\n" +
	"#REVIEW_RULES_IDENTICAL_SETTING_FOLD\x10\x01\x12(\n" +
	"$REVIEW_RULES_IDENTICAL_SETTING_LOWER\x10\x02\x12&\n" +
	"\"REVIEW_RULES_IDENTICAL_SETTING_OFF\x10\x03*\xc8\x01\n" +
	"\x1bReviewRulesGeneratedSetting\x12.\n" +
	"*REVIEW_RULES_GENERATED_SETTING_UNSPECIFIED\x10\x00\x12'\n" +
	"#REVIEW_RULES_GENERATED_SETTING_FOLD\x10\x01\x12(\n" +
	"$REVIEW_RULES_GENERATED_SETTING_LOWER\x10\x02\x12&\n" +
	"\"REVIEW_RULES_GENERATED_SETTING_OFF\x10\x03*\xaf\x01\n" +
	"\x16ReviewRulesLockSetting\x12)\n" +
	"%REVIEW_RULES_LOCK_SETTING_UNSPECIFIED\x10\x00\x12\"\n" +
	"\x1eREVIEW_RULES_LOCK_SETTING_FOLD\x10\x01\x12#\n" +
	"\x1fREVIEW_RULES_LOCK_SETTING_LOWER\x10\x02\x12!\n" +
	"\x1dREVIEW_RULES_LOCK_SETTING_OFF\x10\x03*\xc3\x01\n" +
	"\x1aReviewRulesVendoredSetting\x12-\n" +
	")REVIEW_RULES_VENDORED_SETTING_UNSPECIFIED\x10\x00\x12&\n" +
	"\"REVIEW_RULES_VENDORED_SETTING_FOLD\x10\x01\x12'\n" +
	"#REVIEW_RULES_VENDORED_SETTING_LOWER\x10\x02\x12%\n" +
	"!REVIEW_RULES_VENDORED_SETTING_OFF\x10\x03*\xb4\x01\n" +
	"\x17ReviewRulesMovedSetting\x12*\n" +
	"&REVIEW_RULES_MOVED_SETTING_UNSPECIFIED\x10\x00\x12#\n" +
	"\x1fREVIEW_RULES_MOVED_SETTING_FOLD\x10\x01\x12$\n" +
	" REVIEW_RULES_MOVED_SETTING_LOWER\x10\x02\x12\"\n" +
	"\x1eREVIEW_RULES_MOVED_SETTING_OFF\x10\x03*\xc3\x01\n" +
	"\x1aReviewRulesSymlinksSetting\x12-\n" +
	")REVIEW_RULES_SYMLINKS_SETTING_UNSPECIFIED\x10\x00\x12&\n" +
	"\"REVIEW_RULES_SYMLINKS_SETTING_FOLD\x10\x01\x12'\n" +
	"#REVIEW_RULES_SYMLINKS_SETTING_LOWER\x10\x02\x12%\n" +
	"!REVIEW_RULES_SYMLINKS_SETTING_OFF\x10\x03*\xb9\x01\n" +
	"\x18ReviewRulesBinarySetting\x12+\n" +
	"'REVIEW_RULES_BINARY_SETTING_UNSPECIFIED\x10\x00\x12$\n" +
	" REVIEW_RULES_BINARY_SETTING_FOLD\x10\x01\x12%\n" +
	"!REVIEW_RULES_BINARY_SETTING_LOWER\x10\x02\x12#\n" +
	"\x1fREVIEW_RULES_BINARY_SETTING_OFF\x10\x03*\xc3\x01\n" +
	"\x1aReviewRulesFixturesSetting\x12-\n" +
	")REVIEW_RULES_FIXTURES_SETTING_UNSPECIFIED\x10\x00\x12&\n" +
	"\"REVIEW_RULES_FIXTURES_SETTING_FOLD\x10\x01\x12'\n" +
	"#REVIEW_RULES_FIXTURES_SETTING_LOWER\x10\x02\x12%\n" +
	"!REVIEW_RULES_FIXTURES_SETTING_OFF\x10\x03*\xcd\x01\n" +
	"\x1cReviewRulesWhitespaceSetting\x12/\n" +
	"+REVIEW_RULES_WHITESPACE_SETTING_UNSPECIFIED\x10\x00\x12(\n" +
	"$REVIEW_RULES_WHITESPACE_SETTING_FOLD\x10\x01\x12)\n" +
	"%REVIEW_RULES_WHITESPACE_SETTING_LOWER\x10\x02\x12'\n" +
	"#REVIEW_RULES_WHITESPACE_SETTING_OFF\x10\x03*\xbe\x01\n" +
	"\x19ReviewRulesDeletedSetting\x12,\n" +
	"(REVIEW_RULES_DELETED_SETTING_UNSPECIFIED\x10\x00\x12%\n" +
	"!REVIEW_RULES_DELETED_SETTING_FOLD\x10\x01\x12&\n" +
	"\"REVIEW_RULES_DELETED_SETTING_LOWER\x10\x02\x12$\n" +
	" REVIEW_RULES_DELETED_SETTING_OFF\x10\x03*\xc5\x01\n" +
	"\x1aPullRequestsSuggestSetting\x12-\n" +
	")PULL_REQUESTS_SUGGEST_SETTING_UNSPECIFIED\x10\x00\x12)\n" +
	"%PULL_REQUESTS_SUGGEST_SETTING_BALLOON\x10\x01\x12&\n" +
	"\"PULL_REQUESTS_SUGGEST_SETTING_MARK\x10\x02\x12%\n" +
	"!PULL_REQUESTS_SUGGEST_SETTING_OFF\x10\x03*\xcf\x01\n" +
	"\x14NewSpaceAgentSetting\x12'\n" +
	"#NEW_SPACE_AGENT_SETTING_UNSPECIFIED\x10\x00\x12!\n" +
	"\x1dNEW_SPACE_AGENT_SETTING_OTHER\x10\x01\x12\"\n" +
	"\x1eNEW_SPACE_AGENT_SETTING_CLAUDE\x10\x02\x12!\n" +
	"\x1dNEW_SPACE_AGENT_SETTING_CODEX\x10\x03\x12$\n" +
	" NEW_SPACE_AGENT_SETTING_OPENCODE\x10\x04*\xa8\x02\n" +
	"\x1fSandboxingNewSpacesRunInSetting\x124\n" +
	"0SANDBOXING_NEW_SPACES_RUN_IN_SETTING_UNSPECIFIED\x10\x00\x123\n" +
	"/SANDBOXING_NEW_SPACES_RUN_IN_SETTING_NO_SANDBOX\x10\x01\x124\n" +
	"0SANDBOXING_NEW_SPACES_RUN_IN_SETTING_MAC_SANDBOX\x10\x02\x12/\n" +
	"+SANDBOXING_NEW_SPACES_RUN_IN_SETTING_DOCKER\x10\x03\x123\n" +
	"/SANDBOXING_NEW_SPACES_RUN_IN_SETTING_PRIVATE_VM\x10\x04*\xad\x02\n" +
	"\x1dSandboxingUsualNetworkSetting\x120\n" +
	",SANDBOXING_USUAL_NETWORK_SETTING_UNSPECIFIED\x10\x00\x12(\n" +
	"$SANDBOXING_USUAL_NETWORK_SETTING_ASK\x10\x01\x12+\n" +
	"'SANDBOXING_USUAL_NETWORK_SETTING_LISTED\x10\x05\x12-\n" +
	")SANDBOXING_USUAL_NETWORK_SETTING_NO_LOCAL\x10\x03\x12)\n" +
	"%SANDBOXING_USUAL_NETWORK_SETTING_OPEN\x10\x02\x12)\n" +
	"%SANDBOXING_USUAL_NETWORK_SETTING_HOST\x10\x04*\xd0\x01\n" +
	"\x1cUsageRulesBurstActionSetting\x120\n" +
	",USAGE_RULES_BURST_ACTION_SETTING_UNSPECIFIED\x10\x00\x12)\n" +
	"%USAGE_RULES_BURST_ACTION_SETTING_HOLD\x10\x01\x12)\n" +
	"%USAGE_RULES_BURST_ACTION_SETTING_TELL\x10\x02\x12(\n" +
	"$USAGE_RULES_BURST_ACTION_SETTING_OFF\x10\x03*\xc6\x01\n" +
	"\x1aUsageRulesDayActionSetting\x12.\n" +
	"*USAGE_RULES_DAY_ACTION_SETTING_UNSPECIFIED\x10\x00\x12'\n" +
	"#USAGE_RULES_DAY_ACTION_SETTING_HOLD\x10\x01\x12'\n" +
	"#USAGE_RULES_DAY_ACTION_SETTING_TELL\x10\x02\x12&\n" +
	"\"USAGE_RULES_DAY_ACTION_SETTING_OFF\x10\x03B<Z:github.com/ThreeDotsLabs/bento/internal/analytics/reportpbb\x06proto3"

var (
	file_bento_reports_v1_settings_proto_rawDescOnce sync.Once
	file_bento_reports_v1_settings_proto_rawDescData []byte
)

func file_bento_reports_v1_settings_proto_rawDescGZIP() []byte {
	file_bento_reports_v1_settings_proto_rawDescOnce.Do(func() {
		file_bento_reports_v1_settings_proto_rawDescData = protoimpl.X.CompressGZIP(unsafe.Slice(unsafe.StringData(file_bento_reports_v1_settings_proto_rawDesc), len(file_bento_reports_v1_settings_proto_rawDesc)))
	})
	return file_bento_reports_v1_settings_proto_rawDescData
}

var file_bento_reports_v1_settings_proto_enumTypes = make([]protoimpl.EnumInfo, 26)
var file_bento_reports_v1_settings_proto_msgTypes = make([]protoimpl.MessageInfo, 18)
var file_bento_reports_v1_settings_proto_goTypes = []any{
	(TabsCloseGraceSetting)(0),
	(AgentsSleepAfterSetting)(0),
	(RestartWorkingAgentSetting)(0),
	(KeymapPresetSetting)(0),
	(TerminalTypedAgentsSetting)(0),
	(EditorOpenInSetting)(0),
	(EditorAutosaveSetting)(0),
	(MarkdownOpensInSetting)(0),
	(DiffLiveChangesSetting)(0),
	(ReviewGroupSetting)(0),
	(ReviewRulesIdenticalSetting)(0),
	(ReviewRulesGeneratedSetting)(0),
	(ReviewRulesLockSetting)(0),
	(ReviewRulesVendoredSetting)(0),
	(ReviewRulesMovedSetting)(0),
	(ReviewRulesSymlinksSetting)(0),
	(ReviewRulesBinarySetting)(0),
	(ReviewRulesFixturesSetting)(0),
	(ReviewRulesWhitespaceSetting)(0),
	(ReviewRulesDeletedSetting)(0),
	(PullRequestsSuggestSetting)(0),
	(NewSpaceAgentSetting)(0),
	(SandboxingNewSpacesRunInSetting)(0),
	(SandboxingUsualNetworkSetting)(0),
	(UsageRulesBurstActionSetting)(0),
	(UsageRulesDayActionSetting)(0),
	(*SettingsInUse)(nil),
	(*GeneralSettings)(nil),
	(*AgentsSettings)(nil),
	(*NotificationsSettings)(nil),
	(*KeymapSettings)(nil),
	(*TerminalSettings)(nil),
	(*EditorSettings)(nil),
	(*DiffSettings)(nil),
	(*ReviewSettings)(nil),
	(*PullRequestsSettings)(nil),
	(*WorktreesSettings)(nil),
	(*AccountsSettings)(nil),
	(*RemoteEnvironmentsSettings)(nil),
	(*SandboxingSettings)(nil),
	(*GitHubSettings)(nil),
	(*SearchSettings)(nil),
	(*UsageSettings)(nil),
	(*BetaSettings)(nil),
}
var file_bento_reports_v1_settings_proto_depIdxs = []int32{
	27,
	28,
	29,
	30,
	31,
	32,
	33,
	34,
	35,
	36,
	37,
	38,
	39,
	40,
	41,
	42,
	43,
	0,
	1,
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
	23,
	24,
	25,
	43,
	43,
	43,
	43,
	0,
}

func init() { file_bento_reports_v1_settings_proto_init() }
func file_bento_reports_v1_settings_proto_init() {
	if File_bento_reports_v1_settings_proto != nil {
		return
	}
	file_bento_reports_v1_settings_proto_msgTypes[1].OneofWrappers = []any{}
	file_bento_reports_v1_settings_proto_msgTypes[2].OneofWrappers = []any{}
	file_bento_reports_v1_settings_proto_msgTypes[3].OneofWrappers = []any{}
	file_bento_reports_v1_settings_proto_msgTypes[4].OneofWrappers = []any{}
	file_bento_reports_v1_settings_proto_msgTypes[5].OneofWrappers = []any{}
	file_bento_reports_v1_settings_proto_msgTypes[6].OneofWrappers = []any{}
	file_bento_reports_v1_settings_proto_msgTypes[8].OneofWrappers = []any{}
	file_bento_reports_v1_settings_proto_msgTypes[9].OneofWrappers = []any{}
	file_bento_reports_v1_settings_proto_msgTypes[10].OneofWrappers = []any{}
	file_bento_reports_v1_settings_proto_msgTypes[12].OneofWrappers = []any{}
	file_bento_reports_v1_settings_proto_msgTypes[14].OneofWrappers = []any{}
	file_bento_reports_v1_settings_proto_msgTypes[15].OneofWrappers = []any{}
	file_bento_reports_v1_settings_proto_msgTypes[16].OneofWrappers = []any{}
	file_bento_reports_v1_settings_proto_msgTypes[17].OneofWrappers = []any{}
	type x struct{}
	out := protoimpl.TypeBuilder{
		File: protoimpl.DescBuilder{
			GoPackagePath: reflect.TypeOf(x{}).PkgPath(),
			RawDescriptor: unsafe.Slice(unsafe.StringData(file_bento_reports_v1_settings_proto_rawDesc), len(file_bento_reports_v1_settings_proto_rawDesc)),
			NumEnums:      26,
			NumMessages:   18,
			NumExtensions: 0,
			NumServices:   0,
		},
		GoTypes:           file_bento_reports_v1_settings_proto_goTypes,
		DependencyIndexes: file_bento_reports_v1_settings_proto_depIdxs,
		EnumInfos:         file_bento_reports_v1_settings_proto_enumTypes,
		MessageInfos:      file_bento_reports_v1_settings_proto_msgTypes,
	}.Build()
	File_bento_reports_v1_settings_proto = out.File
	file_bento_reports_v1_settings_proto_goTypes = nil
	file_bento_reports_v1_settings_proto_depIdxs = nil
}
