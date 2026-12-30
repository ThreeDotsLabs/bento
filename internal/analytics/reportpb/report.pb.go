package reportpb

import (
	protoreflect "google.golang.org/protobuf/reflect/protoreflect"
	protoimpl "google.golang.org/protobuf/runtime/protoimpl"
	timestamppb "google.golang.org/protobuf/types/known/timestamppb"
	reflect "reflect"
	sync "sync"
	unsafe "unsafe"
)

const (
	_ = protoimpl.EnforceVersion(20 - protoimpl.MinVersion)
	_ = protoimpl.EnforceVersion(protoimpl.MaxVersion - 20)
)

type Trigger int32

const (
	Trigger_TRIGGER_UNSPECIFIED     Trigger = 0
	Trigger_TRIGGER_DAILY           Trigger = 1
	Trigger_TRIGGER_QUIT            Trigger = 2
	Trigger_TRIGGER_FAILURE         Trigger = 3
	Trigger_TRIGGER_ONBOARDING_DONE Trigger = 4
	Trigger_TRIGGER_UNEXPECTED_QUIT Trigger = 5
)

var (
	Trigger_name = map[int32]string{
		0: "TRIGGER_UNSPECIFIED",
		1: "TRIGGER_DAILY",
		2: "TRIGGER_QUIT",
		3: "TRIGGER_FAILURE",
		4: "TRIGGER_ONBOARDING_DONE",
		5: "TRIGGER_UNEXPECTED_QUIT",
	}
	Trigger_value = map[string]int32{
		"TRIGGER_UNSPECIFIED":     0,
		"TRIGGER_DAILY":           1,
		"TRIGGER_QUIT":            2,
		"TRIGGER_FAILURE":         3,
		"TRIGGER_ONBOARDING_DONE": 4,
		"TRIGGER_UNEXPECTED_QUIT": 5,
	}
)

func (x Trigger) Enum() *Trigger {
	p := new(Trigger)
	*p = x
	return p
}

func (x Trigger) String() string {
	return protoimpl.X.EnumStringOf(x.Descriptor(), protoreflect.EnumNumber(x))
}

func (Trigger) Descriptor() protoreflect.EnumDescriptor {
	return file_bento_reports_v1_report_proto_enumTypes[0].Descriptor()
}

func (Trigger) Type() protoreflect.EnumType {
	return &file_bento_reports_v1_report_proto_enumTypes[0]
}

func (x Trigger) Number() protoreflect.EnumNumber {
	return protoreflect.EnumNumber(x)
}

func (Trigger) EnumDescriptor() ([]byte, []int) {
	return file_bento_reports_v1_report_proto_rawDescGZIP(), []int{0}
}

type OperatingSystem int32

const (
	OperatingSystem_OPERATING_SYSTEM_UNSPECIFIED OperatingSystem = 0
	OperatingSystem_OPERATING_SYSTEM_MACOS       OperatingSystem = 1
	OperatingSystem_OPERATING_SYSTEM_LINUX       OperatingSystem = 2
	OperatingSystem_OPERATING_SYSTEM_WINDOWS     OperatingSystem = 3
)

var (
	OperatingSystem_name = map[int32]string{
		0: "OPERATING_SYSTEM_UNSPECIFIED",
		1: "OPERATING_SYSTEM_MACOS",
		2: "OPERATING_SYSTEM_LINUX",
		3: "OPERATING_SYSTEM_WINDOWS",
	}
	OperatingSystem_value = map[string]int32{
		"OPERATING_SYSTEM_UNSPECIFIED": 0,
		"OPERATING_SYSTEM_MACOS":       1,
		"OPERATING_SYSTEM_LINUX":       2,
		"OPERATING_SYSTEM_WINDOWS":     3,
	}
)

func (x OperatingSystem) Enum() *OperatingSystem {
	p := new(OperatingSystem)
	*p = x
	return p
}

func (x OperatingSystem) String() string {
	return protoimpl.X.EnumStringOf(x.Descriptor(), protoreflect.EnumNumber(x))
}

func (OperatingSystem) Descriptor() protoreflect.EnumDescriptor {
	return file_bento_reports_v1_report_proto_enumTypes[1].Descriptor()
}

func (OperatingSystem) Type() protoreflect.EnumType {
	return &file_bento_reports_v1_report_proto_enumTypes[1]
}

func (x OperatingSystem) Number() protoreflect.EnumNumber {
	return protoreflect.EnumNumber(x)
}

func (OperatingSystem) EnumDescriptor() ([]byte, []int) {
	return file_bento_reports_v1_report_proto_rawDescGZIP(), []int{1}
}

type CpuArchitecture int32

const (
	CpuArchitecture_CPU_ARCHITECTURE_UNSPECIFIED CpuArchitecture = 0
	CpuArchitecture_CPU_ARCHITECTURE_OTHER       CpuArchitecture = 1
	CpuArchitecture_CPU_ARCHITECTURE_ARM64       CpuArchitecture = 2
	CpuArchitecture_CPU_ARCHITECTURE_X86_64      CpuArchitecture = 3
)

var (
	CpuArchitecture_name = map[int32]string{
		0: "CPU_ARCHITECTURE_UNSPECIFIED",
		1: "CPU_ARCHITECTURE_OTHER",
		2: "CPU_ARCHITECTURE_ARM64",
		3: "CPU_ARCHITECTURE_X86_64",
	}
	CpuArchitecture_value = map[string]int32{
		"CPU_ARCHITECTURE_UNSPECIFIED": 0,
		"CPU_ARCHITECTURE_OTHER":       1,
		"CPU_ARCHITECTURE_ARM64":       2,
		"CPU_ARCHITECTURE_X86_64":      3,
	}
)

func (x CpuArchitecture) Enum() *CpuArchitecture {
	p := new(CpuArchitecture)
	*p = x
	return p
}

func (x CpuArchitecture) String() string {
	return protoimpl.X.EnumStringOf(x.Descriptor(), protoreflect.EnumNumber(x))
}

func (CpuArchitecture) Descriptor() protoreflect.EnumDescriptor {
	return file_bento_reports_v1_report_proto_enumTypes[2].Descriptor()
}

func (CpuArchitecture) Type() protoreflect.EnumType {
	return &file_bento_reports_v1_report_proto_enumTypes[2]
}

func (x CpuArchitecture) Number() protoreflect.EnumNumber {
	return protoreflect.EnumNumber(x)
}

func (CpuArchitecture) EnumDescriptor() ([]byte, []int) {
	return file_bento_reports_v1_report_proto_rawDescGZIP(), []int{2}
}

type Distribution int32

const (
	Distribution_DISTRIBUTION_UNSPECIFIED Distribution = 0
	Distribution_DISTRIBUTION_OTHER       Distribution = 1
	Distribution_DISTRIBUTION_UBUNTU      Distribution = 2
	Distribution_DISTRIBUTION_DEBIAN      Distribution = 3
	Distribution_DISTRIBUTION_FEDORA      Distribution = 4
	Distribution_DISTRIBUTION_ARCH        Distribution = 5
	Distribution_DISTRIBUTION_NIXOS       Distribution = 6
	Distribution_DISTRIBUTION_OPENSUSE    Distribution = 7
)

var (
	Distribution_name = map[int32]string{
		0: "DISTRIBUTION_UNSPECIFIED",
		1: "DISTRIBUTION_OTHER",
		2: "DISTRIBUTION_UBUNTU",
		3: "DISTRIBUTION_DEBIAN",
		4: "DISTRIBUTION_FEDORA",
		5: "DISTRIBUTION_ARCH",
		6: "DISTRIBUTION_NIXOS",
		7: "DISTRIBUTION_OPENSUSE",
	}
	Distribution_value = map[string]int32{
		"DISTRIBUTION_UNSPECIFIED": 0,
		"DISTRIBUTION_OTHER":       1,
		"DISTRIBUTION_UBUNTU":      2,
		"DISTRIBUTION_DEBIAN":      3,
		"DISTRIBUTION_FEDORA":      4,
		"DISTRIBUTION_ARCH":        5,
		"DISTRIBUTION_NIXOS":       6,
		"DISTRIBUTION_OPENSUSE":    7,
	}
)

func (x Distribution) Enum() *Distribution {
	p := new(Distribution)
	*p = x
	return p
}

func (x Distribution) String() string {
	return protoimpl.X.EnumStringOf(x.Descriptor(), protoreflect.EnumNumber(x))
}

func (Distribution) Descriptor() protoreflect.EnumDescriptor {
	return file_bento_reports_v1_report_proto_enumTypes[3].Descriptor()
}

func (Distribution) Type() protoreflect.EnumType {
	return &file_bento_reports_v1_report_proto_enumTypes[3]
}

func (x Distribution) Number() protoreflect.EnumNumber {
	return protoreflect.EnumNumber(x)
}

func (Distribution) EnumDescriptor() ([]byte, []int) {
	return file_bento_reports_v1_report_proto_rawDescGZIP(), []int{3}
}

type DisplayServer int32

const (
	DisplayServer_DISPLAY_SERVER_UNSPECIFIED DisplayServer = 0
	DisplayServer_DISPLAY_SERVER_WAYLAND     DisplayServer = 1
	DisplayServer_DISPLAY_SERVER_X11         DisplayServer = 2
)

var (
	DisplayServer_name = map[int32]string{
		0: "DISPLAY_SERVER_UNSPECIFIED",
		1: "DISPLAY_SERVER_WAYLAND",
		2: "DISPLAY_SERVER_X11",
	}
	DisplayServer_value = map[string]int32{
		"DISPLAY_SERVER_UNSPECIFIED": 0,
		"DISPLAY_SERVER_WAYLAND":     1,
		"DISPLAY_SERVER_X11":         2,
	}
)

func (x DisplayServer) Enum() *DisplayServer {
	p := new(DisplayServer)
	*p = x
	return p
}

func (x DisplayServer) String() string {
	return protoimpl.X.EnumStringOf(x.Descriptor(), protoreflect.EnumNumber(x))
}

func (DisplayServer) Descriptor() protoreflect.EnumDescriptor {
	return file_bento_reports_v1_report_proto_enumTypes[4].Descriptor()
}

func (DisplayServer) Type() protoreflect.EnumType {
	return &file_bento_reports_v1_report_proto_enumTypes[4]
}

func (x DisplayServer) Number() protoreflect.EnumNumber {
	return protoreflect.EnumNumber(x)
}

func (DisplayServer) EnumDescriptor() ([]byte, []int) {
	return file_bento_reports_v1_report_proto_rawDescGZIP(), []int{4}
}

type Desktop int32

const (
	Desktop_DESKTOP_UNSPECIFIED Desktop = 0
	Desktop_DESKTOP_OTHER       Desktop = 1
	Desktop_DESKTOP_GNOME       Desktop = 2
	Desktop_DESKTOP_KDE         Desktop = 3
	Desktop_DESKTOP_HYPRLAND    Desktop = 4
	Desktop_DESKTOP_SWAY        Desktop = 5
	Desktop_DESKTOP_COSMIC      Desktop = 6
	Desktop_DESKTOP_XFCE        Desktop = 7
	Desktop_DESKTOP_CINNAMON    Desktop = 8
)

var (
	Desktop_name = map[int32]string{
		0: "DESKTOP_UNSPECIFIED",
		1: "DESKTOP_OTHER",
		2: "DESKTOP_GNOME",
		3: "DESKTOP_KDE",
		4: "DESKTOP_HYPRLAND",
		5: "DESKTOP_SWAY",
		6: "DESKTOP_COSMIC",
		7: "DESKTOP_XFCE",
		8: "DESKTOP_CINNAMON",
	}
	Desktop_value = map[string]int32{
		"DESKTOP_UNSPECIFIED": 0,
		"DESKTOP_OTHER":       1,
		"DESKTOP_GNOME":       2,
		"DESKTOP_KDE":         3,
		"DESKTOP_HYPRLAND":    4,
		"DESKTOP_SWAY":        5,
		"DESKTOP_COSMIC":      6,
		"DESKTOP_XFCE":        7,
		"DESKTOP_CINNAMON":    8,
	}
)

func (x Desktop) Enum() *Desktop {
	p := new(Desktop)
	*p = x
	return p
}

func (x Desktop) String() string {
	return protoimpl.X.EnumStringOf(x.Descriptor(), protoreflect.EnumNumber(x))
}

func (Desktop) Descriptor() protoreflect.EnumDescriptor {
	return file_bento_reports_v1_report_proto_enumTypes[5].Descriptor()
}

func (Desktop) Type() protoreflect.EnumType {
	return &file_bento_reports_v1_report_proto_enumTypes[5]
}

func (x Desktop) Number() protoreflect.EnumNumber {
	return protoreflect.EnumNumber(x)
}

func (Desktop) EnumDescriptor() ([]byte, []int) {
	return file_bento_reports_v1_report_proto_rawDescGZIP(), []int{5}
}

type Agent int32

const (
	Agent_AGENT_UNSPECIFIED Agent = 0
	Agent_AGENT_OTHER       Agent = 1
	Agent_AGENT_CLAUDE_CODE Agent = 2
	Agent_AGENT_CODEX       Agent = 3
	Agent_AGENT_OPENCODE    Agent = 4
)

var (
	Agent_name = map[int32]string{
		0: "AGENT_UNSPECIFIED",
		1: "AGENT_OTHER",
		2: "AGENT_CLAUDE_CODE",
		3: "AGENT_CODEX",
		4: "AGENT_OPENCODE",
	}
	Agent_value = map[string]int32{
		"AGENT_UNSPECIFIED": 0,
		"AGENT_OTHER":       1,
		"AGENT_CLAUDE_CODE": 2,
		"AGENT_CODEX":       3,
		"AGENT_OPENCODE":    4,
	}
)

func (x Agent) Enum() *Agent {
	p := new(Agent)
	*p = x
	return p
}

func (x Agent) String() string {
	return protoimpl.X.EnumStringOf(x.Descriptor(), protoreflect.EnumNumber(x))
}

func (Agent) Descriptor() protoreflect.EnumDescriptor {
	return file_bento_reports_v1_report_proto_enumTypes[6].Descriptor()
}

func (Agent) Type() protoreflect.EnumType {
	return &file_bento_reports_v1_report_proto_enumTypes[6]
}

func (x Agent) Number() protoreflect.EnumNumber {
	return protoreflect.EnumNumber(x)
}

func (Agent) EnumDescriptor() ([]byte, []int) {
	return file_bento_reports_v1_report_proto_rawDescGZIP(), []int{6}
}

type ContainerEngine int32

const (
	ContainerEngine_CONTAINER_ENGINE_UNSPECIFIED     ContainerEngine = 0
	ContainerEngine_CONTAINER_ENGINE_OTHER           ContainerEngine = 1
	ContainerEngine_CONTAINER_ENGINE_ORBSTACK        ContainerEngine = 2
	ContainerEngine_CONTAINER_ENGINE_DOCKER_DESKTOP  ContainerEngine = 3
	ContainerEngine_CONTAINER_ENGINE_COLIMA          ContainerEngine = 4
	ContainerEngine_CONTAINER_ENGINE_RANCHER_DESKTOP ContainerEngine = 5
	ContainerEngine_CONTAINER_ENGINE_LIMA            ContainerEngine = 6
	ContainerEngine_CONTAINER_ENGINE_DOCKER_ENGINE   ContainerEngine = 7
	ContainerEngine_CONTAINER_ENGINE_PODMAN          ContainerEngine = 8
)

var (
	ContainerEngine_name = map[int32]string{
		0: "CONTAINER_ENGINE_UNSPECIFIED",
		1: "CONTAINER_ENGINE_OTHER",
		2: "CONTAINER_ENGINE_ORBSTACK",
		3: "CONTAINER_ENGINE_DOCKER_DESKTOP",
		4: "CONTAINER_ENGINE_COLIMA",
		5: "CONTAINER_ENGINE_RANCHER_DESKTOP",
		6: "CONTAINER_ENGINE_LIMA",
		7: "CONTAINER_ENGINE_DOCKER_ENGINE",
		8: "CONTAINER_ENGINE_PODMAN",
	}
	ContainerEngine_value = map[string]int32{
		"CONTAINER_ENGINE_UNSPECIFIED":     0,
		"CONTAINER_ENGINE_OTHER":           1,
		"CONTAINER_ENGINE_ORBSTACK":        2,
		"CONTAINER_ENGINE_DOCKER_DESKTOP":  3,
		"CONTAINER_ENGINE_COLIMA":          4,
		"CONTAINER_ENGINE_RANCHER_DESKTOP": 5,
		"CONTAINER_ENGINE_LIMA":            6,
		"CONTAINER_ENGINE_DOCKER_ENGINE":   7,
		"CONTAINER_ENGINE_PODMAN":          8,
	}
)

func (x ContainerEngine) Enum() *ContainerEngine {
	p := new(ContainerEngine)
	*p = x
	return p
}

func (x ContainerEngine) String() string {
	return protoimpl.X.EnumStringOf(x.Descriptor(), protoreflect.EnumNumber(x))
}

func (ContainerEngine) Descriptor() protoreflect.EnumDescriptor {
	return file_bento_reports_v1_report_proto_enumTypes[7].Descriptor()
}

func (ContainerEngine) Type() protoreflect.EnumType {
	return &file_bento_reports_v1_report_proto_enumTypes[7]
}

func (x ContainerEngine) Number() protoreflect.EnumNumber {
	return protoreflect.EnumNumber(x)
}

func (ContainerEngine) EnumDescriptor() ([]byte, []int) {
	return file_bento_reports_v1_report_proto_rawDescGZIP(), []int{7}
}

type Shell int32

const (
	Shell_SHELL_UNSPECIFIED Shell = 0
	Shell_SHELL_OTHER       Shell = 1
	Shell_SHELL_ZSH         Shell = 2
	Shell_SHELL_BASH        Shell = 3
	Shell_SHELL_FISH        Shell = 4
	Shell_SHELL_NUSHELL     Shell = 5
)

var (
	Shell_name = map[int32]string{
		0: "SHELL_UNSPECIFIED",
		1: "SHELL_OTHER",
		2: "SHELL_ZSH",
		3: "SHELL_BASH",
		4: "SHELL_FISH",
		5: "SHELL_NUSHELL",
	}
	Shell_value = map[string]int32{
		"SHELL_UNSPECIFIED": 0,
		"SHELL_OTHER":       1,
		"SHELL_ZSH":         2,
		"SHELL_BASH":        3,
		"SHELL_FISH":        4,
		"SHELL_NUSHELL":     5,
	}
)

func (x Shell) Enum() *Shell {
	p := new(Shell)
	*p = x
	return p
}

func (x Shell) String() string {
	return protoimpl.X.EnumStringOf(x.Descriptor(), protoreflect.EnumNumber(x))
}

func (Shell) Descriptor() protoreflect.EnumDescriptor {
	return file_bento_reports_v1_report_proto_enumTypes[8].Descriptor()
}

func (Shell) Type() protoreflect.EnumType {
	return &file_bento_reports_v1_report_proto_enumTypes[8]
}

func (x Shell) Number() protoreflect.EnumNumber {
	return protoreflect.EnumNumber(x)
}

func (Shell) EnumDescriptor() ([]byte, []int) {
	return file_bento_reports_v1_report_proto_rawDescGZIP(), []int{8}
}

type LanguageServerName int32

const (
	LanguageServerName_LANGUAGE_SERVER_NAME_UNSPECIFIED          LanguageServerName = 0
	LanguageServerName_LANGUAGE_SERVER_NAME_OTHER                LanguageServerName = 1
	LanguageServerName_LANGUAGE_SERVER_NAME_GOPLS                LanguageServerName = 2
	LanguageServerName_LANGUAGE_SERVER_NAME_VTSLS                LanguageServerName = 3
	LanguageServerName_LANGUAGE_SERVER_NAME_RUST_ANALYZER        LanguageServerName = 4
	LanguageServerName_LANGUAGE_SERVER_NAME_TY                   LanguageServerName = 5
	LanguageServerName_LANGUAGE_SERVER_NAME_CLANGD               LanguageServerName = 6
	LanguageServerName_LANGUAGE_SERVER_NAME_JDTLS                LanguageServerName = 7
	LanguageServerName_LANGUAGE_SERVER_NAME_KOTLIN_LSP           LanguageServerName = 8
	LanguageServerName_LANGUAGE_SERVER_NAME_CSHARP_LS            LanguageServerName = 9
	LanguageServerName_LANGUAGE_SERVER_NAME_PHPACTOR             LanguageServerName = 10
	LanguageServerName_LANGUAGE_SERVER_NAME_SOURCEKIT_LSP        LanguageServerName = 11
	LanguageServerName_LANGUAGE_SERVER_NAME_BASH_LANGUAGE_SERVER LanguageServerName = 12
	LanguageServerName_LANGUAGE_SERVER_NAME_SQLS                 LanguageServerName = 13
)

var (
	LanguageServerName_name = map[int32]string{
		0:  "LANGUAGE_SERVER_NAME_UNSPECIFIED",
		1:  "LANGUAGE_SERVER_NAME_OTHER",
		2:  "LANGUAGE_SERVER_NAME_GOPLS",
		3:  "LANGUAGE_SERVER_NAME_VTSLS",
		4:  "LANGUAGE_SERVER_NAME_RUST_ANALYZER",
		5:  "LANGUAGE_SERVER_NAME_TY",
		6:  "LANGUAGE_SERVER_NAME_CLANGD",
		7:  "LANGUAGE_SERVER_NAME_JDTLS",
		8:  "LANGUAGE_SERVER_NAME_KOTLIN_LSP",
		9:  "LANGUAGE_SERVER_NAME_CSHARP_LS",
		10: "LANGUAGE_SERVER_NAME_PHPACTOR",
		11: "LANGUAGE_SERVER_NAME_SOURCEKIT_LSP",
		12: "LANGUAGE_SERVER_NAME_BASH_LANGUAGE_SERVER",
		13: "LANGUAGE_SERVER_NAME_SQLS",
	}
	LanguageServerName_value = map[string]int32{
		"LANGUAGE_SERVER_NAME_UNSPECIFIED":          0,
		"LANGUAGE_SERVER_NAME_OTHER":                1,
		"LANGUAGE_SERVER_NAME_GOPLS":                2,
		"LANGUAGE_SERVER_NAME_VTSLS":                3,
		"LANGUAGE_SERVER_NAME_RUST_ANALYZER":        4,
		"LANGUAGE_SERVER_NAME_TY":                   5,
		"LANGUAGE_SERVER_NAME_CLANGD":               6,
		"LANGUAGE_SERVER_NAME_JDTLS":                7,
		"LANGUAGE_SERVER_NAME_KOTLIN_LSP":           8,
		"LANGUAGE_SERVER_NAME_CSHARP_LS":            9,
		"LANGUAGE_SERVER_NAME_PHPACTOR":             10,
		"LANGUAGE_SERVER_NAME_SOURCEKIT_LSP":        11,
		"LANGUAGE_SERVER_NAME_BASH_LANGUAGE_SERVER": 12,
		"LANGUAGE_SERVER_NAME_SQLS":                 13,
	}
)

func (x LanguageServerName) Enum() *LanguageServerName {
	p := new(LanguageServerName)
	*p = x
	return p
}

func (x LanguageServerName) String() string {
	return protoimpl.X.EnumStringOf(x.Descriptor(), protoreflect.EnumNumber(x))
}

func (LanguageServerName) Descriptor() protoreflect.EnumDescriptor {
	return file_bento_reports_v1_report_proto_enumTypes[9].Descriptor()
}

func (LanguageServerName) Type() protoreflect.EnumType {
	return &file_bento_reports_v1_report_proto_enumTypes[9]
}

func (x LanguageServerName) Number() protoreflect.EnumNumber {
	return protoreflect.EnumNumber(x)
}

func (LanguageServerName) EnumDescriptor() ([]byte, []int) {
	return file_bento_reports_v1_report_proto_rawDescGZIP(), []int{9}
}

type LanguageServerFound int32

const (
	LanguageServerFound_LANGUAGE_SERVER_FOUND_UNSPECIFIED     LanguageServerFound = 0
	LanguageServerFound_LANGUAGE_SERVER_FOUND_BENTOS_COPY     LanguageServerFound = 1
	LanguageServerFound_LANGUAGE_SERVER_FOUND_ON_YOUR_PATH    LanguageServerFound = 2
	LanguageServerFound_LANGUAGE_SERVER_FOUND_TOO_OLD         LanguageServerFound = 3
	LanguageServerFound_LANGUAGE_SERVER_FOUND_NOT_FOUND       LanguageServerFound = 4
	LanguageServerFound_LANGUAGE_SERVER_FOUND_NEEDS_TOOLCHAIN LanguageServerFound = 5
)

var (
	LanguageServerFound_name = map[int32]string{
		0: "LANGUAGE_SERVER_FOUND_UNSPECIFIED",
		1: "LANGUAGE_SERVER_FOUND_BENTOS_COPY",
		2: "LANGUAGE_SERVER_FOUND_ON_YOUR_PATH",
		3: "LANGUAGE_SERVER_FOUND_TOO_OLD",
		4: "LANGUAGE_SERVER_FOUND_NOT_FOUND",
		5: "LANGUAGE_SERVER_FOUND_NEEDS_TOOLCHAIN",
	}
	LanguageServerFound_value = map[string]int32{
		"LANGUAGE_SERVER_FOUND_UNSPECIFIED":     0,
		"LANGUAGE_SERVER_FOUND_BENTOS_COPY":     1,
		"LANGUAGE_SERVER_FOUND_ON_YOUR_PATH":    2,
		"LANGUAGE_SERVER_FOUND_TOO_OLD":         3,
		"LANGUAGE_SERVER_FOUND_NOT_FOUND":       4,
		"LANGUAGE_SERVER_FOUND_NEEDS_TOOLCHAIN": 5,
	}
)

func (x LanguageServerFound) Enum() *LanguageServerFound {
	p := new(LanguageServerFound)
	*p = x
	return p
}

func (x LanguageServerFound) String() string {
	return protoimpl.X.EnumStringOf(x.Descriptor(), protoreflect.EnumNumber(x))
}

func (LanguageServerFound) Descriptor() protoreflect.EnumDescriptor {
	return file_bento_reports_v1_report_proto_enumTypes[10].Descriptor()
}

func (LanguageServerFound) Type() protoreflect.EnumType {
	return &file_bento_reports_v1_report_proto_enumTypes[10]
}

func (x LanguageServerFound) Number() protoreflect.EnumNumber {
	return protoreflect.EnumNumber(x)
}

func (LanguageServerFound) EnumDescriptor() ([]byte, []int) {
	return file_bento_reports_v1_report_proto_rawDescGZIP(), []int{10}
}

type SpaceSandboxKind int32

const (
	SpaceSandboxKind_SPACE_SANDBOX_KIND_UNSPECIFIED SpaceSandboxKind = 0
	SpaceSandboxKind_SPACE_SANDBOX_KIND_NONE        SpaceSandboxKind = 1
	SpaceSandboxKind_SPACE_SANDBOX_KIND_MAC         SpaceSandboxKind = 2
	SpaceSandboxKind_SPACE_SANDBOX_KIND_DOCKER      SpaceSandboxKind = 3
	SpaceSandboxKind_SPACE_SANDBOX_KIND_VM          SpaceSandboxKind = 4
)

var (
	SpaceSandboxKind_name = map[int32]string{
		0: "SPACE_SANDBOX_KIND_UNSPECIFIED",
		1: "SPACE_SANDBOX_KIND_NONE",
		2: "SPACE_SANDBOX_KIND_MAC",
		3: "SPACE_SANDBOX_KIND_DOCKER",
		4: "SPACE_SANDBOX_KIND_VM",
	}
	SpaceSandboxKind_value = map[string]int32{
		"SPACE_SANDBOX_KIND_UNSPECIFIED": 0,
		"SPACE_SANDBOX_KIND_NONE":        1,
		"SPACE_SANDBOX_KIND_MAC":         2,
		"SPACE_SANDBOX_KIND_DOCKER":      3,
		"SPACE_SANDBOX_KIND_VM":          4,
	}
)

func (x SpaceSandboxKind) Enum() *SpaceSandboxKind {
	p := new(SpaceSandboxKind)
	*p = x
	return p
}

func (x SpaceSandboxKind) String() string {
	return protoimpl.X.EnumStringOf(x.Descriptor(), protoreflect.EnumNumber(x))
}

func (SpaceSandboxKind) Descriptor() protoreflect.EnumDescriptor {
	return file_bento_reports_v1_report_proto_enumTypes[11].Descriptor()
}

func (SpaceSandboxKind) Type() protoreflect.EnumType {
	return &file_bento_reports_v1_report_proto_enumTypes[11]
}

func (x SpaceSandboxKind) Number() protoreflect.EnumNumber {
	return protoreflect.EnumNumber(x)
}

func (SpaceSandboxKind) EnumDescriptor() ([]byte, []int) {
	return file_bento_reports_v1_report_proto_rawDescGZIP(), []int{11}
}

type NetworkInternet int32

const (
	NetworkInternet_NETWORK_INTERNET_UNSPECIFIED      NetworkInternet = 0
	NetworkInternet_NETWORK_INTERNET_EVERY_PORT       NetworkInternet = 1
	NetworkInternet_NETWORK_INTERNET_HTTPS            NetworkInternet = 2
	NetworkInternet_NETWORK_INTERNET_LISTED_ADDRESSES NetworkInternet = 3
)

var (
	NetworkInternet_name = map[int32]string{
		0: "NETWORK_INTERNET_UNSPECIFIED",
		1: "NETWORK_INTERNET_EVERY_PORT",
		2: "NETWORK_INTERNET_HTTPS",
		3: "NETWORK_INTERNET_LISTED_ADDRESSES",
	}
	NetworkInternet_value = map[string]int32{
		"NETWORK_INTERNET_UNSPECIFIED":      0,
		"NETWORK_INTERNET_EVERY_PORT":       1,
		"NETWORK_INTERNET_HTTPS":            2,
		"NETWORK_INTERNET_LISTED_ADDRESSES": 3,
	}
)

func (x NetworkInternet) Enum() *NetworkInternet {
	p := new(NetworkInternet)
	*p = x
	return p
}

func (x NetworkInternet) String() string {
	return protoimpl.X.EnumStringOf(x.Descriptor(), protoreflect.EnumNumber(x))
}

func (NetworkInternet) Descriptor() protoreflect.EnumDescriptor {
	return file_bento_reports_v1_report_proto_enumTypes[12].Descriptor()
}

func (NetworkInternet) Type() protoreflect.EnumType {
	return &file_bento_reports_v1_report_proto_enumTypes[12]
}

func (x NetworkInternet) Number() protoreflect.EnumNumber {
	return protoreflect.EnumNumber(x)
}

func (NetworkInternet) EnumDescriptor() ([]byte, []int) {
	return file_bento_reports_v1_report_proto_rawDescGZIP(), []int{12}
}

type AgentAccountKind int32

const (
	AgentAccountKind_AGENT_ACCOUNT_KIND_UNSPECIFIED AgentAccountKind = 0
	AgentAccountKind_AGENT_ACCOUNT_KIND_OTHER       AgentAccountKind = 1
	AgentAccountKind_AGENT_ACCOUNT_KIND_PLAN        AgentAccountKind = 2
	AgentAccountKind_AGENT_ACCOUNT_KIND_API_KEY     AgentAccountKind = 3
	AgentAccountKind_AGENT_ACCOUNT_KIND_GATEWAY     AgentAccountKind = 4
)

var (
	AgentAccountKind_name = map[int32]string{
		0: "AGENT_ACCOUNT_KIND_UNSPECIFIED",
		1: "AGENT_ACCOUNT_KIND_OTHER",
		2: "AGENT_ACCOUNT_KIND_PLAN",
		3: "AGENT_ACCOUNT_KIND_API_KEY",
		4: "AGENT_ACCOUNT_KIND_GATEWAY",
	}
	AgentAccountKind_value = map[string]int32{
		"AGENT_ACCOUNT_KIND_UNSPECIFIED": 0,
		"AGENT_ACCOUNT_KIND_OTHER":       1,
		"AGENT_ACCOUNT_KIND_PLAN":        2,
		"AGENT_ACCOUNT_KIND_API_KEY":     3,
		"AGENT_ACCOUNT_KIND_GATEWAY":     4,
	}
)

func (x AgentAccountKind) Enum() *AgentAccountKind {
	p := new(AgentAccountKind)
	*p = x
	return p
}

func (x AgentAccountKind) String() string {
	return protoimpl.X.EnumStringOf(x.Descriptor(), protoreflect.EnumNumber(x))
}

func (AgentAccountKind) Descriptor() protoreflect.EnumDescriptor {
	return file_bento_reports_v1_report_proto_enumTypes[13].Descriptor()
}

func (AgentAccountKind) Type() protoreflect.EnumType {
	return &file_bento_reports_v1_report_proto_enumTypes[13]
}

func (x AgentAccountKind) Number() protoreflect.EnumNumber {
	return protoreflect.EnumNumber(x)
}

func (AgentAccountKind) EnumDescriptor() ([]byte, []int) {
	return file_bento_reports_v1_report_proto_rawDescGZIP(), []int{13}
}

type AgentAccountKeyFrom int32

const (
	AgentAccountKeyFrom_AGENT_ACCOUNT_KEY_FROM_UNSPECIFIED      AgentAccountKeyFrom = 0
	AgentAccountKeyFrom_AGENT_ACCOUNT_KEY_FROM_OTHER            AgentAccountKeyFrom = 1
	AgentAccountKeyFrom_AGENT_ACCOUNT_KEY_FROM_BROWSER_SIGN_IN  AgentAccountKeyFrom = 2
	AgentAccountKeyFrom_AGENT_ACCOUNT_KEY_FROM_TERMINAL_SIGN_IN AgentAccountKeyFrom = 3
	AgentAccountKeyFrom_AGENT_ACCOUNT_KEY_FROM_PASTED           AgentAccountKeyFrom = 4
	AgentAccountKeyFrom_AGENT_ACCOUNT_KEY_FROM_SHELL_VARIABLE   AgentAccountKeyFrom = 5
	AgentAccountKeyFrom_AGENT_ACCOUNT_KEY_FROM_SCRIPT           AgentAccountKeyFrom = 6
	AgentAccountKeyFrom_AGENT_ACCOUNT_KEY_FROM_FILE             AgentAccountKeyFrom = 7
)

var (
	AgentAccountKeyFrom_name = map[int32]string{
		0: "AGENT_ACCOUNT_KEY_FROM_UNSPECIFIED",
		1: "AGENT_ACCOUNT_KEY_FROM_OTHER",
		2: "AGENT_ACCOUNT_KEY_FROM_BROWSER_SIGN_IN",
		3: "AGENT_ACCOUNT_KEY_FROM_TERMINAL_SIGN_IN",
		4: "AGENT_ACCOUNT_KEY_FROM_PASTED",
		5: "AGENT_ACCOUNT_KEY_FROM_SHELL_VARIABLE",
		6: "AGENT_ACCOUNT_KEY_FROM_SCRIPT",
		7: "AGENT_ACCOUNT_KEY_FROM_FILE",
	}
	AgentAccountKeyFrom_value = map[string]int32{
		"AGENT_ACCOUNT_KEY_FROM_UNSPECIFIED":      0,
		"AGENT_ACCOUNT_KEY_FROM_OTHER":            1,
		"AGENT_ACCOUNT_KEY_FROM_BROWSER_SIGN_IN":  2,
		"AGENT_ACCOUNT_KEY_FROM_TERMINAL_SIGN_IN": 3,
		"AGENT_ACCOUNT_KEY_FROM_PASTED":           4,
		"AGENT_ACCOUNT_KEY_FROM_SHELL_VARIABLE":   5,
		"AGENT_ACCOUNT_KEY_FROM_SCRIPT":           6,
		"AGENT_ACCOUNT_KEY_FROM_FILE":             7,
	}
)

func (x AgentAccountKeyFrom) Enum() *AgentAccountKeyFrom {
	p := new(AgentAccountKeyFrom)
	*p = x
	return p
}

func (x AgentAccountKeyFrom) String() string {
	return protoimpl.X.EnumStringOf(x.Descriptor(), protoreflect.EnumNumber(x))
}

func (AgentAccountKeyFrom) Descriptor() protoreflect.EnumDescriptor {
	return file_bento_reports_v1_report_proto_enumTypes[14].Descriptor()
}

func (AgentAccountKeyFrom) Type() protoreflect.EnumType {
	return &file_bento_reports_v1_report_proto_enumTypes[14]
}

func (x AgentAccountKeyFrom) Number() protoreflect.EnumNumber {
	return protoreflect.EnumNumber(x)
}

func (AgentAccountKeyFrom) EnumDescriptor() ([]byte, []int) {
	return file_bento_reports_v1_report_proto_rawDescGZIP(), []int{14}
}

type CrashKind int32

const (
	CrashKind_CRASH_KIND_UNSPECIFIED   CrashKind = 0
	CrashKind_CRASH_KIND_PANIC         CrashKind = 1
	CrashKind_CRASH_KIND_FATAL_ERROR   CrashKind = 2
	CrashKind_CRASH_KIND_SIGNAL        CrashKind = 3
	CrashKind_CRASH_KIND_OUT_OF_MEMORY CrashKind = 4
)

var (
	CrashKind_name = map[int32]string{
		0: "CRASH_KIND_UNSPECIFIED",
		1: "CRASH_KIND_PANIC",
		2: "CRASH_KIND_FATAL_ERROR",
		3: "CRASH_KIND_SIGNAL",
		4: "CRASH_KIND_OUT_OF_MEMORY",
	}
	CrashKind_value = map[string]int32{
		"CRASH_KIND_UNSPECIFIED":   0,
		"CRASH_KIND_PANIC":         1,
		"CRASH_KIND_FATAL_ERROR":   2,
		"CRASH_KIND_SIGNAL":        3,
		"CRASH_KIND_OUT_OF_MEMORY": 4,
	}
)

func (x CrashKind) Enum() *CrashKind {
	p := new(CrashKind)
	*p = x
	return p
}

func (x CrashKind) String() string {
	return protoimpl.X.EnumStringOf(x.Descriptor(), protoreflect.EnumNumber(x))
}

func (CrashKind) Descriptor() protoreflect.EnumDescriptor {
	return file_bento_reports_v1_report_proto_enumTypes[15].Descriptor()
}

func (CrashKind) Type() protoreflect.EnumType {
	return &file_bento_reports_v1_report_proto_enumTypes[15]
}

func (x CrashKind) Number() protoreflect.EnumNumber {
	return protoreflect.EnumNumber(x)
}

func (CrashKind) EnumDescriptor() ([]byte, []int) {
	return file_bento_reports_v1_report_proto_rawDescGZIP(), []int{15}
}

type SendReportRequest struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	Report        *Report                `protobuf:"bytes,1,opt,name=report,proto3" json:"report,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *SendReportRequest) Reset() {
	*x = SendReportRequest{}
	mi := &file_bento_reports_v1_report_proto_msgTypes[0]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *SendReportRequest) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*SendReportRequest) ProtoMessage() {}

func (x *SendReportRequest) ProtoReflect() protoreflect.Message {
	mi := &file_bento_reports_v1_report_proto_msgTypes[0]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*SendReportRequest) Descriptor() ([]byte, []int) {
	return file_bento_reports_v1_report_proto_rawDescGZIP(), []int{0}
}

func (x *SendReportRequest) GetReport() *Report {
	if x != nil {
		return x.Report
	}
	return nil
}

type SendReportResponse struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *SendReportResponse) Reset() {
	*x = SendReportResponse{}
	mi := &file_bento_reports_v1_report_proto_msgTypes[1]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *SendReportResponse) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*SendReportResponse) ProtoMessage() {}

func (x *SendReportResponse) ProtoReflect() protoreflect.Message {
	mi := &file_bento_reports_v1_report_proto_msgTypes[1]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*SendReportResponse) Descriptor() ([]byte, []int) {
	return file_bento_reports_v1_report_proto_rawDescGZIP(), []int{1}
}

type Report struct {
	state           protoimpl.MessageState `protogen:"open.v1"`
	InstallId       []byte                 `protobuf:"bytes,1,opt,name=install_id,json=installId,proto3" json:"install_id,omitempty"`
	LaunchId        uint64                 `protobuf:"fixed64,2,opt,name=launch_id,json=launchId,proto3" json:"launch_id,omitempty"`
	Part            uint32                 `protobuf:"varint,3,opt,name=part,proto3" json:"part,omitempty"`
	SentAt          *timestamppb.Timestamp `protobuf:"bytes,4,opt,name=sent_at,json=sentAt,proto3" json:"sent_at,omitempty"`
	Trigger         Trigger                `protobuf:"varint,5,opt,name=trigger,proto3,enum=bento.reports.v1.Trigger" json:"trigger,omitempty"`
	BentoVersion    *Version               `protobuf:"bytes,6,opt,name=bento_version,json=bentoVersion,proto3" json:"bento_version,omitempty"`
	Os              OperatingSystem        `protobuf:"varint,7,opt,name=os,proto3,enum=bento.reports.v1.OperatingSystem" json:"os,omitempty"`
	Environment     *Environment           `protobuf:"bytes,8,opt,name=environment,proto3" json:"environment,omitempty"`
	Onboarding      *Onboarding            `protobuf:"bytes,9,opt,name=onboarding,proto3" json:"onboarding,omitempty"`
	BentoProblems   *BentoProblems         `protobuf:"bytes,10,opt,name=bento_problems,json=bentoProblems,proto3" json:"bento_problems,omitempty"`
	SettingsInUse   *SettingsInUse         `protobuf:"bytes,11,opt,name=settings_in_use,json=settingsInUse,proto3" json:"settings_in_use,omitempty"`
	FirstFrameDrawn bool                   `protobuf:"varint,12,opt,name=first_frame_drawn,json=firstFrameDrawn,proto3" json:"first_frame_drawn,omitempty"`
	ByYou           *Usage                 `protobuf:"bytes,20,opt,name=by_you,json=byYou,proto3" json:"by_you,omitempty"`
	ByConcierge     *Usage                 `protobuf:"bytes,21,opt,name=by_concierge,json=byConcierge,proto3" json:"by_concierge,omitempty"`
	ByAgents        *Usage                 `protobuf:"bytes,22,opt,name=by_agents,json=byAgents,proto3" json:"by_agents,omitempty"`
	ByBento         *Usage                 `protobuf:"bytes,23,opt,name=by_bento,json=byBento,proto3" json:"by_bento,omitempty"`
	Actions         *Actions               `protobuf:"bytes,24,opt,name=actions,proto3" json:"actions,omitempty"`
	Timings         *Timings               `protobuf:"bytes,25,opt,name=timings,proto3" json:"timings,omitempty"`
	Languages       *Languages             `protobuf:"bytes,26,opt,name=languages,proto3" json:"languages,omitempty"`
	unknownFields   protoimpl.UnknownFields
	sizeCache       protoimpl.SizeCache
}

func (x *Report) Reset() {
	*x = Report{}
	mi := &file_bento_reports_v1_report_proto_msgTypes[2]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *Report) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*Report) ProtoMessage() {}

func (x *Report) ProtoReflect() protoreflect.Message {
	mi := &file_bento_reports_v1_report_proto_msgTypes[2]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*Report) Descriptor() ([]byte, []int) {
	return file_bento_reports_v1_report_proto_rawDescGZIP(), []int{2}
}

func (x *Report) GetInstallId() []byte {
	if x != nil {
		return x.InstallId
	}
	return nil
}

func (x *Report) GetLaunchId() uint64 {
	if x != nil {
		return x.LaunchId
	}
	return 0
}

func (x *Report) GetPart() uint32 {
	if x != nil {
		return x.Part
	}
	return 0
}

func (x *Report) GetSentAt() *timestamppb.Timestamp {
	if x != nil {
		return x.SentAt
	}
	return nil
}

func (x *Report) GetTrigger() Trigger {
	if x != nil {
		return x.Trigger
	}
	return Trigger_TRIGGER_UNSPECIFIED
}

func (x *Report) GetBentoVersion() *Version {
	if x != nil {
		return x.BentoVersion
	}
	return nil
}

func (x *Report) GetOs() OperatingSystem {
	if x != nil {
		return x.Os
	}
	return OperatingSystem_OPERATING_SYSTEM_UNSPECIFIED
}

func (x *Report) GetEnvironment() *Environment {
	if x != nil {
		return x.Environment
	}
	return nil
}

func (x *Report) GetOnboarding() *Onboarding {
	if x != nil {
		return x.Onboarding
	}
	return nil
}

func (x *Report) GetBentoProblems() *BentoProblems {
	if x != nil {
		return x.BentoProblems
	}
	return nil
}

func (x *Report) GetSettingsInUse() *SettingsInUse {
	if x != nil {
		return x.SettingsInUse
	}
	return nil
}

func (x *Report) GetFirstFrameDrawn() bool {
	if x != nil {
		return x.FirstFrameDrawn
	}
	return false
}

func (x *Report) GetByYou() *Usage {
	if x != nil {
		return x.ByYou
	}
	return nil
}

func (x *Report) GetByConcierge() *Usage {
	if x != nil {
		return x.ByConcierge
	}
	return nil
}

func (x *Report) GetByAgents() *Usage {
	if x != nil {
		return x.ByAgents
	}
	return nil
}

func (x *Report) GetByBento() *Usage {
	if x != nil {
		return x.ByBento
	}
	return nil
}

func (x *Report) GetActions() *Actions {
	if x != nil {
		return x.Actions
	}
	return nil
}

func (x *Report) GetTimings() *Timings {
	if x != nil {
		return x.Timings
	}
	return nil
}

func (x *Report) GetLanguages() *Languages {
	if x != nil {
		return x.Languages
	}
	return nil
}

type Version struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	Major         uint32                 `protobuf:"varint,1,opt,name=major,proto3" json:"major,omitempty"`
	Minor         uint32                 `protobuf:"varint,2,opt,name=minor,proto3" json:"minor,omitempty"`
	Patch         uint32                 `protobuf:"varint,3,opt,name=patch,proto3" json:"patch,omitempty"`
	Local         bool                   `protobuf:"varint,4,opt,name=local,proto3" json:"local,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *Version) Reset() {
	*x = Version{}
	mi := &file_bento_reports_v1_report_proto_msgTypes[3]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *Version) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*Version) ProtoMessage() {}

func (x *Version) ProtoReflect() protoreflect.Message {
	mi := &file_bento_reports_v1_report_proto_msgTypes[3]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*Version) Descriptor() ([]byte, []int) {
	return file_bento_reports_v1_report_proto_rawDescGZIP(), []int{3}
}

func (x *Version) GetMajor() uint32 {
	if x != nil {
		return x.Major
	}
	return 0
}

func (x *Version) GetMinor() uint32 {
	if x != nil {
		return x.Minor
	}
	return 0
}

func (x *Version) GetPatch() uint32 {
	if x != nil {
		return x.Patch
	}
	return 0
}

func (x *Version) GetLocal() bool {
	if x != nil {
		return x.Local
	}
	return false
}

type MajorMinor struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	Major         uint32                 `protobuf:"varint,1,opt,name=major,proto3" json:"major,omitempty"`
	Minor         uint32                 `protobuf:"varint,2,opt,name=minor,proto3" json:"minor,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *MajorMinor) Reset() {
	*x = MajorMinor{}
	mi := &file_bento_reports_v1_report_proto_msgTypes[4]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *MajorMinor) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*MajorMinor) ProtoMessage() {}

func (x *MajorMinor) ProtoReflect() protoreflect.Message {
	mi := &file_bento_reports_v1_report_proto_msgTypes[4]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*MajorMinor) Descriptor() ([]byte, []int) {
	return file_bento_reports_v1_report_proto_rawDescGZIP(), []int{4}
}

func (x *MajorMinor) GetMajor() uint32 {
	if x != nil {
		return x.Major
	}
	return 0
}

func (x *MajorMinor) GetMinor() uint32 {
	if x != nil {
		return x.Minor
	}
	return 0
}

type Environment struct {
	state            protoimpl.MessageState `protogen:"open.v1"`
	Machine          *Machine               `protobuf:"bytes,1,opt,name=machine,proto3" json:"machine,omitempty"`
	Linux            *Linux                 `protobuf:"bytes,2,opt,name=linux,proto3" json:"linux,omitempty"`
	Agents           []*AgentProgram        `protobuf:"bytes,3,rep,name=agents,proto3" json:"agents,omitempty"`
	ContainerEngines []ContainerEngine      `protobuf:"varint,4,rep,packed,name=container_engines,json=containerEngines,proto3,enum=bento.reports.v1.ContainerEngine" json:"container_engines,omitempty"`
	Tools            *Tools                 `protobuf:"bytes,5,opt,name=tools,proto3" json:"tools,omitempty"`
	Setup            *Setup                 `protobuf:"bytes,6,opt,name=setup,proto3" json:"setup,omitempty"`
	LaunchFactsRead  bool                   `protobuf:"varint,7,opt,name=launch_facts_read,json=launchFactsRead,proto3" json:"launch_facts_read,omitempty"`
	unknownFields    protoimpl.UnknownFields
	sizeCache        protoimpl.SizeCache
}

func (x *Environment) Reset() {
	*x = Environment{}
	mi := &file_bento_reports_v1_report_proto_msgTypes[5]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *Environment) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*Environment) ProtoMessage() {}

func (x *Environment) ProtoReflect() protoreflect.Message {
	mi := &file_bento_reports_v1_report_proto_msgTypes[5]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*Environment) Descriptor() ([]byte, []int) {
	return file_bento_reports_v1_report_proto_rawDescGZIP(), []int{5}
}

func (x *Environment) GetMachine() *Machine {
	if x != nil {
		return x.Machine
	}
	return nil
}

func (x *Environment) GetLinux() *Linux {
	if x != nil {
		return x.Linux
	}
	return nil
}

func (x *Environment) GetAgents() []*AgentProgram {
	if x != nil {
		return x.Agents
	}
	return nil
}

func (x *Environment) GetContainerEngines() []ContainerEngine {
	if x != nil {
		return x.ContainerEngines
	}
	return nil
}

func (x *Environment) GetTools() *Tools {
	if x != nil {
		return x.Tools
	}
	return nil
}

func (x *Environment) GetSetup() *Setup {
	if x != nil {
		return x.Setup
	}
	return nil
}

func (x *Environment) GetLaunchFactsRead() bool {
	if x != nil {
		return x.LaunchFactsRead
	}
	return false
}

type Machine struct {
	state           protoimpl.MessageState `protogen:"open.v1"`
	OsVersion       *MajorMinor            `protobuf:"bytes,1,opt,name=os_version,json=osVersion,proto3" json:"os_version,omitempty"`
	CpuArchitecture CpuArchitecture        `protobuf:"varint,2,opt,name=cpu_architecture,json=cpuArchitecture,proto3,enum=bento.reports.v1.CpuArchitecture" json:"cpu_architecture,omitempty"`
	MemoryGb        uint32                 `protobuf:"varint,3,opt,name=memory_gb,json=memoryGb,proto3" json:"memory_gb,omitempty"`
	Cores           uint32                 `protobuf:"varint,4,opt,name=cores,proto3" json:"cores,omitempty"`
	CpuSpeedMs      uint32                 `protobuf:"varint,5,opt,name=cpu_speed_ms,json=cpuSpeedMs,proto3" json:"cpu_speed_ms,omitempty"`
	unknownFields   protoimpl.UnknownFields
	sizeCache       protoimpl.SizeCache
}

func (x *Machine) Reset() {
	*x = Machine{}
	mi := &file_bento_reports_v1_report_proto_msgTypes[6]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *Machine) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*Machine) ProtoMessage() {}

func (x *Machine) ProtoReflect() protoreflect.Message {
	mi := &file_bento_reports_v1_report_proto_msgTypes[6]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*Machine) Descriptor() ([]byte, []int) {
	return file_bento_reports_v1_report_proto_rawDescGZIP(), []int{6}
}

func (x *Machine) GetOsVersion() *MajorMinor {
	if x != nil {
		return x.OsVersion
	}
	return nil
}

func (x *Machine) GetCpuArchitecture() CpuArchitecture {
	if x != nil {
		return x.CpuArchitecture
	}
	return CpuArchitecture_CPU_ARCHITECTURE_UNSPECIFIED
}

func (x *Machine) GetMemoryGb() uint32 {
	if x != nil {
		return x.MemoryGb
	}
	return 0
}

func (x *Machine) GetCores() uint32 {
	if x != nil {
		return x.Cores
	}
	return 0
}

func (x *Machine) GetCpuSpeedMs() uint32 {
	if x != nil {
		return x.CpuSpeedMs
	}
	return 0
}

type Linux struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	Distribution  Distribution           `protobuf:"varint,1,opt,name=distribution,proto3,enum=bento.reports.v1.Distribution" json:"distribution,omitempty"`
	DisplayServer DisplayServer          `protobuf:"varint,2,opt,name=display_server,json=displayServer,proto3,enum=bento.reports.v1.DisplayServer" json:"display_server,omitempty"`
	Desktop       Desktop                `protobuf:"varint,3,opt,name=desktop,proto3,enum=bento.reports.v1.Desktop" json:"desktop,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *Linux) Reset() {
	*x = Linux{}
	mi := &file_bento_reports_v1_report_proto_msgTypes[7]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *Linux) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*Linux) ProtoMessage() {}

func (x *Linux) ProtoReflect() protoreflect.Message {
	mi := &file_bento_reports_v1_report_proto_msgTypes[7]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*Linux) Descriptor() ([]byte, []int) {
	return file_bento_reports_v1_report_proto_rawDescGZIP(), []int{7}
}

func (x *Linux) GetDistribution() Distribution {
	if x != nil {
		return x.Distribution
	}
	return Distribution_DISTRIBUTION_UNSPECIFIED
}

func (x *Linux) GetDisplayServer() DisplayServer {
	if x != nil {
		return x.DisplayServer
	}
	return DisplayServer_DISPLAY_SERVER_UNSPECIFIED
}

func (x *Linux) GetDesktop() Desktop {
	if x != nil {
		return x.Desktop
	}
	return Desktop_DESKTOP_UNSPECIFIED
}

type AgentProgram struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	Agent         Agent                  `protobuf:"varint,1,opt,name=agent,proto3,enum=bento.reports.v1.Agent" json:"agent,omitempty"`
	Version       *MajorMinor            `protobuf:"bytes,2,opt,name=version,proto3" json:"version,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *AgentProgram) Reset() {
	*x = AgentProgram{}
	mi := &file_bento_reports_v1_report_proto_msgTypes[8]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *AgentProgram) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*AgentProgram) ProtoMessage() {}

func (x *AgentProgram) ProtoReflect() protoreflect.Message {
	mi := &file_bento_reports_v1_report_proto_msgTypes[8]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*AgentProgram) Descriptor() ([]byte, []int) {
	return file_bento_reports_v1_report_proto_rawDescGZIP(), []int{8}
}

func (x *AgentProgram) GetAgent() Agent {
	if x != nil {
		return x.Agent
	}
	return Agent_AGENT_UNSPECIFIED
}

func (x *AgentProgram) GetVersion() *MajorMinor {
	if x != nil {
		return x.Version
	}
	return nil
}

type Tools struct {
	state              protoimpl.MessageState `protogen:"open.v1"`
	GithubCliInstalled bool                   `protobuf:"varint,1,opt,name=github_cli_installed,json=githubCliInstalled,proto3" json:"github_cli_installed,omitempty"`
	GitlabCliInstalled bool                   `protobuf:"varint,2,opt,name=gitlab_cli_installed,json=gitlabCliInstalled,proto3" json:"gitlab_cli_installed,omitempty"`
	Shell              Shell                  `protobuf:"varint,3,opt,name=shell,proto3,enum=bento.reports.v1.Shell" json:"shell,omitempty"`
	LanguageServers    []*LanguageServer      `protobuf:"bytes,4,rep,name=language_servers,json=languageServers,proto3" json:"language_servers,omitempty"`
	unknownFields      protoimpl.UnknownFields
	sizeCache          protoimpl.SizeCache
}

func (x *Tools) Reset() {
	*x = Tools{}
	mi := &file_bento_reports_v1_report_proto_msgTypes[9]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *Tools) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*Tools) ProtoMessage() {}

func (x *Tools) ProtoReflect() protoreflect.Message {
	mi := &file_bento_reports_v1_report_proto_msgTypes[9]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*Tools) Descriptor() ([]byte, []int) {
	return file_bento_reports_v1_report_proto_rawDescGZIP(), []int{9}
}

func (x *Tools) GetGithubCliInstalled() bool {
	if x != nil {
		return x.GithubCliInstalled
	}
	return false
}

func (x *Tools) GetGitlabCliInstalled() bool {
	if x != nil {
		return x.GitlabCliInstalled
	}
	return false
}

func (x *Tools) GetShell() Shell {
	if x != nil {
		return x.Shell
	}
	return Shell_SHELL_UNSPECIFIED
}

func (x *Tools) GetLanguageServers() []*LanguageServer {
	if x != nil {
		return x.LanguageServers
	}
	return nil
}

type LanguageServer struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	Name          LanguageServerName     `protobuf:"varint,1,opt,name=name,proto3,enum=bento.reports.v1.LanguageServerName" json:"name,omitempty"`
	Found         LanguageServerFound    `protobuf:"varint,2,opt,name=found,proto3,enum=bento.reports.v1.LanguageServerFound" json:"found,omitempty"`
	Version       *MajorMinor            `protobuf:"bytes,3,opt,name=version,proto3" json:"version,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *LanguageServer) Reset() {
	*x = LanguageServer{}
	mi := &file_bento_reports_v1_report_proto_msgTypes[10]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *LanguageServer) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*LanguageServer) ProtoMessage() {}

func (x *LanguageServer) ProtoReflect() protoreflect.Message {
	mi := &file_bento_reports_v1_report_proto_msgTypes[10]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*LanguageServer) Descriptor() ([]byte, []int) {
	return file_bento_reports_v1_report_proto_rawDescGZIP(), []int{10}
}

func (x *LanguageServer) GetName() LanguageServerName {
	if x != nil {
		return x.Name
	}
	return LanguageServerName_LANGUAGE_SERVER_NAME_UNSPECIFIED
}

func (x *LanguageServer) GetFound() LanguageServerFound {
	if x != nil {
		return x.Found
	}
	return LanguageServerFound_LANGUAGE_SERVER_FOUND_UNSPECIFIED
}

func (x *LanguageServer) GetVersion() *MajorMinor {
	if x != nil {
		return x.Version
	}
	return nil
}

type Setup struct {
	state                    protoimpl.MessageState    `protogen:"open.v1"`
	Spaces                   uint32                    `protobuf:"varint,1,opt,name=spaces,proto3" json:"spaces,omitempty"`
	Worktrees                uint32                    `protobuf:"varint,2,opt,name=worktrees,proto3" json:"worktrees,omitempty"`
	AgentsOpen               uint32                    `protobuf:"varint,3,opt,name=agents_open,json=agentsOpen,proto3" json:"agents_open,omitempty"`
	AgentAccounts            []*AgentAccount           `protobuf:"bytes,4,rep,name=agent_accounts,json=agentAccounts,proto3" json:"agent_accounts,omitempty"`
	AgentsUseComputersSignIn bool                      `protobuf:"varint,5,opt,name=agents_use_computers_sign_in,json=agentsUseComputersSignIn,proto3" json:"agents_use_computers_sign_in,omitempty"`
	RemoteEnvironments       uint32                    `protobuf:"varint,6,opt,name=remote_environments,json=remoteEnvironments,proto3" json:"remote_environments,omitempty"`
	RemoteEnvironmentClasses *RemoteEnvironmentClasses `protobuf:"bytes,7,opt,name=remote_environment_classes,json=remoteEnvironmentClasses,proto3" json:"remote_environment_classes,omitempty"`
	SpaceNetworks            []*SpaceNetwork           `protobuf:"bytes,8,rep,name=space_networks,json=spaceNetworks,proto3" json:"space_networks,omitempty"`
	unknownFields            protoimpl.UnknownFields
	sizeCache                protoimpl.SizeCache
}

func (x *Setup) Reset() {
	*x = Setup{}
	mi := &file_bento_reports_v1_report_proto_msgTypes[11]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *Setup) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*Setup) ProtoMessage() {}

func (x *Setup) ProtoReflect() protoreflect.Message {
	mi := &file_bento_reports_v1_report_proto_msgTypes[11]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*Setup) Descriptor() ([]byte, []int) {
	return file_bento_reports_v1_report_proto_rawDescGZIP(), []int{11}
}

func (x *Setup) GetSpaces() uint32 {
	if x != nil {
		return x.Spaces
	}
	return 0
}

func (x *Setup) GetWorktrees() uint32 {
	if x != nil {
		return x.Worktrees
	}
	return 0
}

func (x *Setup) GetAgentsOpen() uint32 {
	if x != nil {
		return x.AgentsOpen
	}
	return 0
}

func (x *Setup) GetAgentAccounts() []*AgentAccount {
	if x != nil {
		return x.AgentAccounts
	}
	return nil
}

func (x *Setup) GetAgentsUseComputersSignIn() bool {
	if x != nil {
		return x.AgentsUseComputersSignIn
	}
	return false
}

func (x *Setup) GetRemoteEnvironments() uint32 {
	if x != nil {
		return x.RemoteEnvironments
	}
	return 0
}

func (x *Setup) GetRemoteEnvironmentClasses() *RemoteEnvironmentClasses {
	if x != nil {
		return x.RemoteEnvironmentClasses
	}
	return nil
}

func (x *Setup) GetSpaceNetworks() []*SpaceNetwork {
	if x != nil {
		return x.SpaceNetworks
	}
	return nil
}

type SpaceNetwork struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	Kind          SpaceSandboxKind       `protobuf:"varint,1,opt,name=kind,proto3,enum=bento.reports.v1.SpaceSandboxKind" json:"kind,omitempty"`
	Preset        bool                   `protobuf:"varint,2,opt,name=preset,proto3" json:"preset,omitempty"`
	Internet      NetworkInternet        `protobuf:"varint,3,opt,name=internet,proto3,enum=bento.reports.v1.NetworkInternet" json:"internet,omitempty"`
	MacPorts      bool                   `protobuf:"varint,4,opt,name=mac_ports,json=macPorts,proto3" json:"mac_ports,omitempty"`
	LocalNetwork  bool                   `protobuf:"varint,5,opt,name=local_network,json=localNetwork,proto3" json:"local_network,omitempty"`
	Host          bool                   `protobuf:"varint,6,opt,name=host,proto3" json:"host,omitempty"`
	Spaces        uint32                 `protobuf:"varint,7,opt,name=spaces,proto3" json:"spaces,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *SpaceNetwork) Reset() {
	*x = SpaceNetwork{}
	mi := &file_bento_reports_v1_report_proto_msgTypes[12]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *SpaceNetwork) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*SpaceNetwork) ProtoMessage() {}

func (x *SpaceNetwork) ProtoReflect() protoreflect.Message {
	mi := &file_bento_reports_v1_report_proto_msgTypes[12]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*SpaceNetwork) Descriptor() ([]byte, []int) {
	return file_bento_reports_v1_report_proto_rawDescGZIP(), []int{12}
}

func (x *SpaceNetwork) GetKind() SpaceSandboxKind {
	if x != nil {
		return x.Kind
	}
	return SpaceSandboxKind_SPACE_SANDBOX_KIND_UNSPECIFIED
}

func (x *SpaceNetwork) GetPreset() bool {
	if x != nil {
		return x.Preset
	}
	return false
}

func (x *SpaceNetwork) GetInternet() NetworkInternet {
	if x != nil {
		return x.Internet
	}
	return NetworkInternet_NETWORK_INTERNET_UNSPECIFIED
}

func (x *SpaceNetwork) GetMacPorts() bool {
	if x != nil {
		return x.MacPorts
	}
	return false
}

func (x *SpaceNetwork) GetLocalNetwork() bool {
	if x != nil {
		return x.LocalNetwork
	}
	return false
}

func (x *SpaceNetwork) GetHost() bool {
	if x != nil {
		return x.Host
	}
	return false
}

func (x *SpaceNetwork) GetSpaces() uint32 {
	if x != nil {
		return x.Spaces
	}
	return 0
}

type RemoteEnvironmentClasses struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	Weaker        uint32                 `protobuf:"varint,1,opt,name=weaker,proto3" json:"weaker,omitempty"`
	Alike         uint32                 `protobuf:"varint,2,opt,name=alike,proto3" json:"alike,omitempty"`
	Stronger      uint32                 `protobuf:"varint,3,opt,name=stronger,proto3" json:"stronger,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *RemoteEnvironmentClasses) Reset() {
	*x = RemoteEnvironmentClasses{}
	mi := &file_bento_reports_v1_report_proto_msgTypes[13]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *RemoteEnvironmentClasses) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*RemoteEnvironmentClasses) ProtoMessage() {}

func (x *RemoteEnvironmentClasses) ProtoReflect() protoreflect.Message {
	mi := &file_bento_reports_v1_report_proto_msgTypes[13]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*RemoteEnvironmentClasses) Descriptor() ([]byte, []int) {
	return file_bento_reports_v1_report_proto_rawDescGZIP(), []int{13}
}

func (x *RemoteEnvironmentClasses) GetWeaker() uint32 {
	if x != nil {
		return x.Weaker
	}
	return 0
}

func (x *RemoteEnvironmentClasses) GetAlike() uint32 {
	if x != nil {
		return x.Alike
	}
	return 0
}

func (x *RemoteEnvironmentClasses) GetStronger() uint32 {
	if x != nil {
		return x.Stronger
	}
	return 0
}

type AgentAccount struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	Kind          AgentAccountKind       `protobuf:"varint,1,opt,name=kind,proto3,enum=bento.reports.v1.AgentAccountKind" json:"kind,omitempty"`
	KeyFrom       AgentAccountKeyFrom    `protobuf:"varint,2,opt,name=key_from,json=keyFrom,proto3,enum=bento.reports.v1.AgentAccountKeyFrom" json:"key_from,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *AgentAccount) Reset() {
	*x = AgentAccount{}
	mi := &file_bento_reports_v1_report_proto_msgTypes[14]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *AgentAccount) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*AgentAccount) ProtoMessage() {}

func (x *AgentAccount) ProtoReflect() protoreflect.Message {
	mi := &file_bento_reports_v1_report_proto_msgTypes[14]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*AgentAccount) Descriptor() ([]byte, []int) {
	return file_bento_reports_v1_report_proto_rawDescGZIP(), []int{14}
}

func (x *AgentAccount) GetKind() AgentAccountKind {
	if x != nil {
		return x.Kind
	}
	return AgentAccountKind_AGENT_ACCOUNT_KIND_UNSPECIFIED
}

func (x *AgentAccount) GetKeyFrom() AgentAccountKeyFrom {
	if x != nil {
		return x.KeyFrom
	}
	return AgentAccountKeyFrom_AGENT_ACCOUNT_KEY_FROM_UNSPECIFIED
}

type Onboarding struct {
	state                      protoimpl.MessageState `protogen:"open.v1"`
	DemoSeconds                *uint32                `protobuf:"varint,1,opt,name=demo_seconds,json=demoSeconds,proto3,oneof" json:"demo_seconds,omitempty"`
	SecondsToFirstWorkingAgent *uint32                `protobuf:"varint,2,opt,name=seconds_to_first_working_agent,json=secondsToFirstWorkingAgent,proto3,oneof" json:"seconds_to_first_working_agent,omitempty"`
	SecondsToFirstPullRequest  *uint32                `protobuf:"varint,3,opt,name=seconds_to_first_pull_request,json=secondsToFirstPullRequest,proto3,oneof" json:"seconds_to_first_pull_request,omitempty"`
	unknownFields              protoimpl.UnknownFields
	sizeCache                  protoimpl.SizeCache
}

func (x *Onboarding) Reset() {
	*x = Onboarding{}
	mi := &file_bento_reports_v1_report_proto_msgTypes[15]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *Onboarding) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*Onboarding) ProtoMessage() {}

func (x *Onboarding) ProtoReflect() protoreflect.Message {
	mi := &file_bento_reports_v1_report_proto_msgTypes[15]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*Onboarding) Descriptor() ([]byte, []int) {
	return file_bento_reports_v1_report_proto_rawDescGZIP(), []int{15}
}

func (x *Onboarding) GetDemoSeconds() uint32 {
	if x != nil && x.DemoSeconds != nil {
		return *x.DemoSeconds
	}
	return 0
}

func (x *Onboarding) GetSecondsToFirstWorkingAgent() uint32 {
	if x != nil && x.SecondsToFirstWorkingAgent != nil {
		return *x.SecondsToFirstWorkingAgent
	}
	return 0
}

func (x *Onboarding) GetSecondsToFirstPullRequest() uint32 {
	if x != nil && x.SecondsToFirstPullRequest != nil {
		return *x.SecondsToFirstPullRequest
	}
	return 0
}

type BentoSourceLine struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	File          uint32                 `protobuf:"fixed32,1,opt,name=file,proto3" json:"file,omitempty"`
	Line          uint32                 `protobuf:"varint,2,opt,name=line,proto3" json:"line,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *BentoSourceLine) Reset() {
	*x = BentoSourceLine{}
	mi := &file_bento_reports_v1_report_proto_msgTypes[16]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *BentoSourceLine) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*BentoSourceLine) ProtoMessage() {}

func (x *BentoSourceLine) ProtoReflect() protoreflect.Message {
	mi := &file_bento_reports_v1_report_proto_msgTypes[16]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*BentoSourceLine) Descriptor() ([]byte, []int) {
	return file_bento_reports_v1_report_proto_rawDescGZIP(), []int{16}
}

func (x *BentoSourceLine) GetFile() uint32 {
	if x != nil {
		return x.File
	}
	return 0
}

func (x *BentoSourceLine) GetLine() uint32 {
	if x != nil {
		return x.Line
	}
	return 0
}

type BentoProblems struct {
	state           protoimpl.MessageState `protogen:"open.v1"`
	UnnamedFailures []*BentoSourceLine     `protobuf:"bytes,1,rep,name=unnamed_failures,json=unnamedFailures,proto3" json:"unnamed_failures,omitempty"`
	Crashes         []*Crash               `protobuf:"bytes,2,rep,name=crashes,proto3" json:"crashes,omitempty"`
	Bugs            []*Bug                 `protobuf:"bytes,3,rep,name=bugs,proto3" json:"bugs,omitempty"`
	unknownFields   protoimpl.UnknownFields
	sizeCache       protoimpl.SizeCache
}

func (x *BentoProblems) Reset() {
	*x = BentoProblems{}
	mi := &file_bento_reports_v1_report_proto_msgTypes[17]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *BentoProblems) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*BentoProblems) ProtoMessage() {}

func (x *BentoProblems) ProtoReflect() protoreflect.Message {
	mi := &file_bento_reports_v1_report_proto_msgTypes[17]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*BentoProblems) Descriptor() ([]byte, []int) {
	return file_bento_reports_v1_report_proto_rawDescGZIP(), []int{17}
}

func (x *BentoProblems) GetUnnamedFailures() []*BentoSourceLine {
	if x != nil {
		return x.UnnamedFailures
	}
	return nil
}

func (x *BentoProblems) GetCrashes() []*Crash {
	if x != nil {
		return x.Crashes
	}
	return nil
}

func (x *BentoProblems) GetBugs() []*Bug {
	if x != nil {
		return x.Bugs
	}
	return nil
}

type Crash struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	Kind          CrashKind              `protobuf:"varint,1,opt,name=kind,proto3,enum=bento.reports.v1.CrashKind" json:"kind,omitempty"`
	Stack         []*BentoSourceLine     `protobuf:"bytes,2,rep,name=stack,proto3" json:"stack,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *Crash) Reset() {
	*x = Crash{}
	mi := &file_bento_reports_v1_report_proto_msgTypes[18]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *Crash) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*Crash) ProtoMessage() {}

func (x *Crash) ProtoReflect() protoreflect.Message {
	mi := &file_bento_reports_v1_report_proto_msgTypes[18]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*Crash) Descriptor() ([]byte, []int) {
	return file_bento_reports_v1_report_proto_rawDescGZIP(), []int{18}
}

func (x *Crash) GetKind() CrashKind {
	if x != nil {
		return x.Kind
	}
	return CrashKind_CRASH_KIND_UNSPECIFIED
}

func (x *Crash) GetStack() []*BentoSourceLine {
	if x != nil {
		return x.Stack
	}
	return nil
}

type Bug struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	At            *BentoSourceLine       `protobuf:"bytes,1,opt,name=at,proto3" json:"at,omitempty"`
	Times         uint32                 `protobuf:"varint,2,opt,name=times,proto3" json:"times,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *Bug) Reset() {
	*x = Bug{}
	mi := &file_bento_reports_v1_report_proto_msgTypes[19]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *Bug) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*Bug) ProtoMessage() {}

func (x *Bug) ProtoReflect() protoreflect.Message {
	mi := &file_bento_reports_v1_report_proto_msgTypes[19]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*Bug) Descriptor() ([]byte, []int) {
	return file_bento_reports_v1_report_proto_rawDescGZIP(), []int{19}
}

func (x *Bug) GetAt() *BentoSourceLine {
	if x != nil {
		return x.At
	}
	return nil
}

func (x *Bug) GetTimes() uint32 {
	if x != nil {
		return x.Times
	}
	return 0
}

type Timings struct {
	state                                                  protoimpl.MessageState `protogen:"open.v1"`
	AppStart                                               *Spread                `protobuf:"bytes,1,opt,name=app_start,json=appStart,proto3" json:"app_start,omitempty"`
	AppReady                                               *Spread                `protobuf:"bytes,2,opt,name=app_ready,json=appReady,proto3" json:"app_ready,omitempty"`
	AgentStart                                             *Spread                `protobuf:"bytes,3,opt,name=agent_start,json=agentStart,proto3" json:"agent_start,omitempty"`
	AgentWake                                              *Spread                `protobuf:"bytes,4,opt,name=agent_wake,json=agentWake,proto3" json:"agent_wake,omitempty"`
	SandboxStartDocker                                     *Spread                `protobuf:"bytes,5,opt,name=sandbox_start_docker,json=sandboxStartDocker,proto3" json:"sandbox_start_docker,omitempty"`
	SandboxStartVm                                         *Spread                `protobuf:"bytes,6,opt,name=sandbox_start_vm,json=sandboxStartVm,proto3" json:"sandbox_start_vm,omitempty"`
	SandboxStartMac                                        *Spread                `protobuf:"bytes,7,opt,name=sandbox_start_mac,json=sandboxStartMac,proto3" json:"sandbox_start_mac,omitempty"`
	WindowFroze                                            *Spread                `protobuf:"bytes,8,opt,name=window_froze,json=windowFroze,proto3" json:"window_froze,omitempty"`
	WorktreeCreate                                         *Spread                `protobuf:"bytes,9,opt,name=worktree_create,json=worktreeCreate,proto3" json:"worktree_create,omitempty"`
	Clone                                                  *Spread                `protobuf:"bytes,10,opt,name=clone,proto3" json:"clone,omitempty"`
	LanguageServerInstall                                  *Spread                `protobuf:"bytes,11,opt,name=language_server_install,json=languageServerInstall,proto3" json:"language_server_install,omitempty"`
	AgentSleptBeforeWoken                                  *Spread                `protobuf:"bytes,12,opt,name=agent_slept_before_woken,json=agentSleptBeforeWoken,proto3" json:"agent_slept_before_woken,omitempty"`
	SandboxStoppedUntilRunning                             *Spread                `protobuf:"bytes,13,opt,name=sandbox_stopped_until_running,json=sandboxStoppedUntilRunning,proto3" json:"sandbox_stopped_until_running,omitempty"`
	AgentStartOnRemoteEnvironment                          *Spread                `protobuf:"bytes,14,opt,name=agent_start_on_remote_environment,json=agentStartOnRemoteEnvironment,proto3" json:"agent_start_on_remote_environment,omitempty"`
	AgentMoveToRemoteEnvironment                           *Spread                `protobuf:"bytes,15,opt,name=agent_move_to_remote_environment,json=agentMoveToRemoteEnvironment,proto3" json:"agent_move_to_remote_environment,omitempty"`
	AgentMoveToMac                                         *Spread                `protobuf:"bytes,16,opt,name=agent_move_to_mac,json=agentMoveToMac,proto3" json:"agent_move_to_mac,omitempty"`
	AgentMoveRemoteEnvironmentToRemoteEnvironment          *Spread                `protobuf:"bytes,17,opt,name=agent_move_remote_environment_to_remote_environment,json=agentMoveRemoteEnvironmentToRemoteEnvironment,proto3" json:"agent_move_remote_environment_to_remote_environment,omitempty"`
	WorktreeCreateOnRemoteEnvironment                      *Spread                `protobuf:"bytes,18,opt,name=worktree_create_on_remote_environment,json=worktreeCreateOnRemoteEnvironment,proto3" json:"worktree_create_on_remote_environment,omitempty"`
	AgentStoppedMovingToRemoteEnvironment                  *Spread                `protobuf:"bytes,19,opt,name=agent_stopped_moving_to_remote_environment,json=agentStoppedMovingToRemoteEnvironment,proto3" json:"agent_stopped_moving_to_remote_environment,omitempty"`
	AgentStoppedMovingToMac                                *Spread                `protobuf:"bytes,20,opt,name=agent_stopped_moving_to_mac,json=agentStoppedMovingToMac,proto3" json:"agent_stopped_moving_to_mac,omitempty"`
	AgentStoppedMovingRemoteEnvironmentToRemoteEnvironment *Spread                `protobuf:"bytes,21,opt,name=agent_stopped_moving_remote_environment_to_remote_environment,json=agentStoppedMovingRemoteEnvironmentToRemoteEnvironment,proto3" json:"agent_stopped_moving_remote_environment_to_remote_environment,omitempty"`
	AgentReady                                             *Spread                `protobuf:"bytes,22,opt,name=agent_ready,json=agentReady,proto3" json:"agent_ready,omitempty"`
	AgentLeftUnprompted                                    *Spread                `protobuf:"bytes,23,opt,name=agent_left_unprompted,json=agentLeftUnprompted,proto3" json:"agent_left_unprompted,omitempty"`
	unknownFields                                          protoimpl.UnknownFields
	sizeCache                                              protoimpl.SizeCache
}

func (x *Timings) Reset() {
	*x = Timings{}
	mi := &file_bento_reports_v1_report_proto_msgTypes[20]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *Timings) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*Timings) ProtoMessage() {}

func (x *Timings) ProtoReflect() protoreflect.Message {
	mi := &file_bento_reports_v1_report_proto_msgTypes[20]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*Timings) Descriptor() ([]byte, []int) {
	return file_bento_reports_v1_report_proto_rawDescGZIP(), []int{20}
}

func (x *Timings) GetAppStart() *Spread {
	if x != nil {
		return x.AppStart
	}
	return nil
}

func (x *Timings) GetAppReady() *Spread {
	if x != nil {
		return x.AppReady
	}
	return nil
}

func (x *Timings) GetAgentStart() *Spread {
	if x != nil {
		return x.AgentStart
	}
	return nil
}

func (x *Timings) GetAgentWake() *Spread {
	if x != nil {
		return x.AgentWake
	}
	return nil
}

func (x *Timings) GetSandboxStartDocker() *Spread {
	if x != nil {
		return x.SandboxStartDocker
	}
	return nil
}

func (x *Timings) GetSandboxStartVm() *Spread {
	if x != nil {
		return x.SandboxStartVm
	}
	return nil
}

func (x *Timings) GetSandboxStartMac() *Spread {
	if x != nil {
		return x.SandboxStartMac
	}
	return nil
}

func (x *Timings) GetWindowFroze() *Spread {
	if x != nil {
		return x.WindowFroze
	}
	return nil
}

func (x *Timings) GetWorktreeCreate() *Spread {
	if x != nil {
		return x.WorktreeCreate
	}
	return nil
}

func (x *Timings) GetClone() *Spread {
	if x != nil {
		return x.Clone
	}
	return nil
}

func (x *Timings) GetLanguageServerInstall() *Spread {
	if x != nil {
		return x.LanguageServerInstall
	}
	return nil
}

func (x *Timings) GetAgentSleptBeforeWoken() *Spread {
	if x != nil {
		return x.AgentSleptBeforeWoken
	}
	return nil
}

func (x *Timings) GetSandboxStoppedUntilRunning() *Spread {
	if x != nil {
		return x.SandboxStoppedUntilRunning
	}
	return nil
}

func (x *Timings) GetAgentStartOnRemoteEnvironment() *Spread {
	if x != nil {
		return x.AgentStartOnRemoteEnvironment
	}
	return nil
}

func (x *Timings) GetAgentMoveToRemoteEnvironment() *Spread {
	if x != nil {
		return x.AgentMoveToRemoteEnvironment
	}
	return nil
}

func (x *Timings) GetAgentMoveToMac() *Spread {
	if x != nil {
		return x.AgentMoveToMac
	}
	return nil
}

func (x *Timings) GetAgentMoveRemoteEnvironmentToRemoteEnvironment() *Spread {
	if x != nil {
		return x.AgentMoveRemoteEnvironmentToRemoteEnvironment
	}
	return nil
}

func (x *Timings) GetWorktreeCreateOnRemoteEnvironment() *Spread {
	if x != nil {
		return x.WorktreeCreateOnRemoteEnvironment
	}
	return nil
}

func (x *Timings) GetAgentStoppedMovingToRemoteEnvironment() *Spread {
	if x != nil {
		return x.AgentStoppedMovingToRemoteEnvironment
	}
	return nil
}

func (x *Timings) GetAgentStoppedMovingToMac() *Spread {
	if x != nil {
		return x.AgentStoppedMovingToMac
	}
	return nil
}

func (x *Timings) GetAgentStoppedMovingRemoteEnvironmentToRemoteEnvironment() *Spread {
	if x != nil {
		return x.AgentStoppedMovingRemoteEnvironmentToRemoteEnvironment
	}
	return nil
}

func (x *Timings) GetAgentReady() *Spread {
	if x != nil {
		return x.AgentReady
	}
	return nil
}

func (x *Timings) GetAgentLeftUnprompted() *Spread {
	if x != nil {
		return x.AgentLeftUnprompted
	}
	return nil
}

type Spread struct {
	state                     protoimpl.MessageState `protogen:"open.v1"`
	UnderOneSecond            uint32                 `protobuf:"varint,1,opt,name=under_one_second,json=underOneSecond,proto3" json:"under_one_second,omitempty"`
	OneToThreeSeconds         uint32                 `protobuf:"varint,2,opt,name=one_to_three_seconds,json=oneToThreeSeconds,proto3" json:"one_to_three_seconds,omitempty"`
	ThreeToTenSeconds         uint32                 `protobuf:"varint,3,opt,name=three_to_ten_seconds,json=threeToTenSeconds,proto3" json:"three_to_ten_seconds,omitempty"`
	TenToThirtySeconds        uint32                 `protobuf:"varint,4,opt,name=ten_to_thirty_seconds,json=tenToThirtySeconds,proto3" json:"ten_to_thirty_seconds,omitempty"`
	ThirtySecondsToTwoMinutes uint32                 `protobuf:"varint,5,opt,name=thirty_seconds_to_two_minutes,json=thirtySecondsToTwoMinutes,proto3" json:"thirty_seconds_to_two_minutes,omitempty"`
	OverTwoMinutes            uint32                 `protobuf:"varint,6,opt,name=over_two_minutes,json=overTwoMinutes,proto3" json:"over_two_minutes,omitempty"`
	unknownFields             protoimpl.UnknownFields
	sizeCache                 protoimpl.SizeCache
}

func (x *Spread) Reset() {
	*x = Spread{}
	mi := &file_bento_reports_v1_report_proto_msgTypes[21]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *Spread) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*Spread) ProtoMessage() {}

func (x *Spread) ProtoReflect() protoreflect.Message {
	mi := &file_bento_reports_v1_report_proto_msgTypes[21]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*Spread) Descriptor() ([]byte, []int) {
	return file_bento_reports_v1_report_proto_rawDescGZIP(), []int{21}
}

func (x *Spread) GetUnderOneSecond() uint32 {
	if x != nil {
		return x.UnderOneSecond
	}
	return 0
}

func (x *Spread) GetOneToThreeSeconds() uint32 {
	if x != nil {
		return x.OneToThreeSeconds
	}
	return 0
}

func (x *Spread) GetThreeToTenSeconds() uint32 {
	if x != nil {
		return x.ThreeToTenSeconds
	}
	return 0
}

func (x *Spread) GetTenToThirtySeconds() uint32 {
	if x != nil {
		return x.TenToThirtySeconds
	}
	return 0
}

func (x *Spread) GetThirtySecondsToTwoMinutes() uint32 {
	if x != nil {
		return x.ThirtySecondsToTwoMinutes
	}
	return 0
}

func (x *Spread) GetOverTwoMinutes() uint32 {
	if x != nil {
		return x.OverTwoMinutes
	}
	return 0
}

type Languages struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	Edited        []*LanguageFiles       `protobuf:"bytes,1,rep,name=edited,proto3" json:"edited,omitempty"`
	Committed     []*LanguageFiles       `protobuf:"bytes,2,rep,name=committed,proto3" json:"committed,omitempty"`
	Reviewed      []*LanguageFiles       `protobuf:"bytes,3,rep,name=reviewed,proto3" json:"reviewed,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *Languages) Reset() {
	*x = Languages{}
	mi := &file_bento_reports_v1_report_proto_msgTypes[22]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *Languages) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*Languages) ProtoMessage() {}

func (x *Languages) ProtoReflect() protoreflect.Message {
	mi := &file_bento_reports_v1_report_proto_msgTypes[22]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*Languages) Descriptor() ([]byte, []int) {
	return file_bento_reports_v1_report_proto_rawDescGZIP(), []int{22}
}

func (x *Languages) GetEdited() []*LanguageFiles {
	if x != nil {
		return x.Edited
	}
	return nil
}

func (x *Languages) GetCommitted() []*LanguageFiles {
	if x != nil {
		return x.Committed
	}
	return nil
}

func (x *Languages) GetReviewed() []*LanguageFiles {
	if x != nil {
		return x.Reviewed
	}
	return nil
}

type LanguageFiles struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	Language      Language               `protobuf:"varint,1,opt,name=language,proto3,enum=bento.reports.v1.Language" json:"language,omitempty"`
	Files         uint32                 `protobuf:"varint,2,opt,name=files,proto3" json:"files,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *LanguageFiles) Reset() {
	*x = LanguageFiles{}
	mi := &file_bento_reports_v1_report_proto_msgTypes[23]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *LanguageFiles) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*LanguageFiles) ProtoMessage() {}

func (x *LanguageFiles) ProtoReflect() protoreflect.Message {
	mi := &file_bento_reports_v1_report_proto_msgTypes[23]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*LanguageFiles) Descriptor() ([]byte, []int) {
	return file_bento_reports_v1_report_proto_rawDescGZIP(), []int{23}
}

func (x *LanguageFiles) GetLanguage() Language {
	if x != nil {
		return x.Language
	}
	return Language_LANGUAGE_UNSPECIFIED
}

func (x *LanguageFiles) GetFiles() uint32 {
	if x != nil {
		return x.Files
	}
	return 0
}

var File_bento_reports_v1_report_proto protoreflect.FileDescriptor

const file_bento_reports_v1_report_proto_rawDesc = "" +
	"\n" +
	"\x1dbento/reports/v1/report.proto\x12\x10bento.reports.v1\x1a\x1ebento/reports/v1/actions.proto\x1a\x1fbento/reports/v1/language.proto\x1a\x1fbento/reports/v1/settings.proto\x1a\x1cbento/reports/v1/usage.proto\x1a\x1fgoogle/protobuf/timestamp.proto\"E\n" +
	"\x11SendReportRequest\x120\n" +
	"\x06report\x18\x01 \x01(\v2\x18.bento.reports.v1.ReportR\x06report\"\x14\n" +
	"\x12SendReportResponse\"\xec\a\n" +
	"\x06Report\x12\x1d\n" +
	"\n" +
	"install_id\x18\x01 \x01(\fR\tinstallId\x12\x1b\n" +
	"\tlaunch_id\x18\x02 \x01(\x06R\blaunchId\x12\x12\n" +
	"\x04part\x18\x03 \x01(\rR\x04part\x123\n" +
	"\asent_at\x18\x04 \x01(\v2\x1a.google.protobuf.TimestampR\x06sentAt\x123\n" +
	"\atrigger\x18\x05 \x01(\x0e2\x19.bento.reports.v1.TriggerR\atrigger\x12>\n" +
	"\rbento_version\x18\x06 \x01(\v2\x19.bento.reports.v1.VersionR\fbentoVersion\x121\n" +
	"\x02os\x18\a \x01(\x0e2!.bento.reports.v1.OperatingSystemR\x02os\x12?\n" +
	"\venvironment\x18\b \x01(\v2\x1d.bento.reports.v1.EnvironmentR\venvironment\x12<\n" +
	"\n" +
	"onboarding\x18\t \x01(\v2\x1c.bento.reports.v1.OnboardingR\n" +
	"onboarding\x12F\n" +
	"\x0ebento_problems\x18\n" +
	" \x01(\v2\x1f.bento.reports.v1.BentoProblemsR\rbentoProblems\x12G\n" +
	"\x0fsettings_in_use\x18\v \x01(\v2\x1f.bento.reports.v1.SettingsInUseR\rsettingsInUse\x12*\n" +
	"\x11first_frame_drawn\x18\f \x01(\bR\x0ffirstFrameDrawn\x12.\n" +
	"\x06by_you\x18\x14 \x01(\v2\x17.bento.reports.v1.UsageR\x05byYou\x12:\n" +
	"\fby_concierge\x18\x15 \x01(\v2\x17.bento.reports.v1.UsageR\vbyConcierge\x124\n" +
	"\tby_agents\x18\x16 \x01(\v2\x17.bento.reports.v1.UsageR\bbyAgents\x122\n" +
	"\bby_bento\x18\x17 \x01(\v2\x17.bento.reports.v1.UsageR\abyBento\x123\n" +
	"\aactions\x18\x18 \x01(\v2\x19.bento.reports.v1.ActionsR\aactions\x123\n" +
	"\atimings\x18\x19 \x01(\v2\x19.bento.reports.v1.TimingsR\atimings\x129\n" +
	"\tlanguages\x18\x1a \x01(\v2\x1b.bento.reports.v1.LanguagesR\tlanguages\"a\n" +
	"\aVersion\x12\x14\n" +
	"\x05major\x18\x01 \x01(\rR\x05major\x12\x14\n" +
	"\x05minor\x18\x02 \x01(\rR\x05minor\x12\x14\n" +
	"\x05patch\x18\x03 \x01(\rR\x05patch\x12\x14\n" +
	"\x05local\x18\x04 \x01(\bR\x05local\"8\n" +
	"\n" +
	"MajorMinor\x12\x14\n" +
	"\x05major\x18\x01 \x01(\rR\x05major\x12\x14\n" +
	"\x05minor\x18\x02 \x01(\rR\x05minor\"\x83\x03\n" +
	"\vEnvironment\x123\n" +
	"\amachine\x18\x01 \x01(\v2\x19.bento.reports.v1.MachineR\amachine\x12-\n" +
	"\x05linux\x18\x02 \x01(\v2\x17.bento.reports.v1.LinuxR\x05linux\x126\n" +
	"\x06agents\x18\x03 \x03(\v2\x1e.bento.reports.v1.AgentProgramR\x06agents\x12N\n" +
	"\x11container_engines\x18\x04 \x03(\x0e2!.bento.reports.v1.ContainerEngineR\x10containerEngines\x12-\n" +
	"\x05tools\x18\x05 \x01(\v2\x17.bento.reports.v1.ToolsR\x05tools\x12-\n" +
	"\x05setup\x18\x06 \x01(\v2\x17.bento.reports.v1.SetupR\x05setup\x12*\n" +
	"\x11launch_facts_read\x18\a \x01(\bR\x0flaunchFactsRead\"\xe9\x01\n" +
	"\aMachine\x12;\n" +
	"\n" +
	"os_version\x18\x01 \x01(\v2\x1c.bento.reports.v1.MajorMinorR\tosVersion\x12L\n" +
	"\x10cpu_architecture\x18\x02 \x01(\x0e2!.bento.reports.v1.CpuArchitectureR\x0fcpuArchitecture\x12\x1b\n" +
	"\tmemory_gb\x18\x03 \x01(\rR\bmemoryGb\x12\x14\n" +
	"\x05cores\x18\x04 \x01(\rR\x05cores\x12 \n" +
	"\fcpu_speed_ms\x18\x05 \x01(\rR\n" +
	"cpuSpeedMs\"\xc8\x01\n" +
	"\x05Linux\x12B\n" +
	"\fdistribution\x18\x01 \x01(\x0e2\x1e.bento.reports.v1.DistributionR\fdistribution\x12F\n" +
	"\x0edisplay_server\x18\x02 \x01(\x0e2\x1f.bento.reports.v1.DisplayServerR\rdisplayServer\x123\n" +
	"\adesktop\x18\x03 \x01(\x0e2\x19.bento.reports.v1.DesktopR\adesktop\"u\n" +
	"\fAgentProgram\x12-\n" +
	"\x05agent\x18\x01 \x01(\x0e2\x17.bento.reports.v1.AgentR\x05agent\x126\n" +
	"\aversion\x18\x02 \x01(\v2\x1c.bento.reports.v1.MajorMinorR\aversion\"\xe7\x01\n" +
	"\x05Tools\x120\n" +
	"\x14github_cli_installed\x18\x01 \x01(\bR\x12githubCliInstalled\x120\n" +
	"\x14gitlab_cli_installed\x18\x02 \x01(\bR\x12gitlabCliInstalled\x12-\n" +
	"\x05shell\x18\x03 \x01(\x0e2\x17.bento.reports.v1.ShellR\x05shell\x12K\n" +
	"\x10language_servers\x18\x04 \x03(\v2 .bento.reports.v1.LanguageServerR\x0flanguageServers\"\xbf\x01\n" +
	"\x0eLanguageServer\x128\n" +
	"\x04name\x18\x01 \x01(\x0e2$.bento.reports.v1.LanguageServerNameR\x04name\x12;\n" +
	"\x05found\x18\x02 \x01(\x0e2%.bento.reports.v1.LanguageServerFoundR\x05found\x126\n" +
	"\aversion\x18\x03 \x01(\v2\x1c.bento.reports.v1.MajorMinorR\aversion\"\xc7\x03\n" +
	"\x05Setup\x12\x16\n" +
	"\x06spaces\x18\x01 \x01(\rR\x06spaces\x12\x1c\n" +
	"\tworktrees\x18\x02 \x01(\rR\tworktrees\x12\x1f\n" +
	"\vagents_open\x18\x03 \x01(\rR\n" +
	"agentsOpen\x12E\n" +
	"\x0eagent_accounts\x18\x04 \x03(\v2\x1e.bento.reports.v1.AgentAccountR\ragentAccounts\x12>\n" +
	"\x1cagents_use_computers_sign_in\x18\x05 \x01(\bR\x18agentsUseComputersSignIn\x12/\n" +
	"\x13remote_environments\x18\x06 \x01(\rR\x12remoteEnvironments\x12h\n" +
	"\x1aremote_environment_classes\x18\a \x01(\v2*.bento.reports.v1.RemoteEnvironmentClassesR\x18remoteEnvironmentClasses\x12E\n" +
	"\x0espace_networks\x18\b \x03(\v2\x1e.bento.reports.v1.SpaceNetworkR\rspaceNetworks\"\x8b\x02\n" +
	"\fSpaceNetwork\x126\n" +
	"\x04kind\x18\x01 \x01(\x0e2\".bento.reports.v1.SpaceSandboxKindR\x04kind\x12\x16\n" +
	"\x06preset\x18\x02 \x01(\bR\x06preset\x12=\n" +
	"\binternet\x18\x03 \x01(\x0e2!.bento.reports.v1.NetworkInternetR\binternet\x12\x1b\n" +
	"\tmac_ports\x18\x04 \x01(\bR\bmacPorts\x12#\n" +
	"\rlocal_network\x18\x05 \x01(\bR\flocalNetwork\x12\x12\n" +
	"\x04host\x18\x06 \x01(\bR\x04host\x12\x16\n" +
	"\x06spaces\x18\a \x01(\rR\x06spaces\"d\n" +
	"\x18RemoteEnvironmentClasses\x12\x16\n" +
	"\x06weaker\x18\x01 \x01(\rR\x06weaker\x12\x14\n" +
	"\x05alike\x18\x02 \x01(\rR\x05alike\x12\x1a\n" +
	"\bstronger\x18\x03 \x01(\rR\bstronger\"\x88\x01\n" +
	"\fAgentAccount\x126\n" +
	"\x04kind\x18\x01 \x01(\x0e2\".bento.reports.v1.AgentAccountKindR\x04kind\x12@\n" +
	"\bkey_from\x18\x02 \x01(\x0e2%.bento.reports.v1.AgentAccountKeyFromR\akeyFrom\"\x9a\x02\n" +
	"\n" +
	"Onboarding\x12&\n" +
	"\fdemo_seconds\x18\x01 \x01(\rH\x00R\vdemoSeconds\x88\x01\x01\x12G\n" +
	"\x1eseconds_to_first_working_agent\x18\x02 \x01(\rH\x01R\x1asecondsToFirstWorkingAgent\x88\x01\x01\x12E\n" +
	"\x1dseconds_to_first_pull_request\x18\x03 \x01(\rH\x02R\x19secondsToFirstPullRequest\x88\x01\x01B\x0f\n" +
	"\r_demo_secondsB!\n" +
	"\x1f_seconds_to_first_working_agentB \n" +
	"\x1e_seconds_to_first_pull_request\"9\n" +
	"\x0fBentoSourceLine\x12\x12\n" +
	"\x04file\x18\x01 \x01(\aR\x04file\x12\x12\n" +
	"\x04line\x18\x02 \x01(\rR\x04line\"\xbb\x01\n" +
	"\rBentoProblems\x12L\n" +
	"\x10unnamed_failures\x18\x01 \x03(\v2!.bento.reports.v1.BentoSourceLineR\x0funnamedFailures\x121\n" +
	"\acrashes\x18\x02 \x03(\v2\x17.bento.reports.v1.CrashR\acrashes\x12)\n" +
	"\x04bugs\x18\x03 \x03(\v2\x15.bento.reports.v1.BugR\x04bugs\"q\n" +
	"\x05Crash\x12/\n" +
	"\x04kind\x18\x01 \x01(\x0e2\x1b.bento.reports.v1.CrashKindR\x04kind\x127\n" +
	"\x05stack\x18\x02 \x03(\v2!.bento.reports.v1.BentoSourceLineR\x05stack\"N\n" +
	"\x03Bug\x121\n" +
	"\x02at\x18\x01 \x01(\v2!.bento.reports.v1.BentoSourceLineR\x02at\x12\x14\n" +
	"\x05times\x18\x02 \x01(\rR\x05times\"\xe1\x0e\n" +
	"\aTimings\x125\n" +
	"\tapp_start\x18\x01 \x01(\v2\x18.bento.reports.v1.SpreadR\bappStart\x125\n" +
	"\tapp_ready\x18\x02 \x01(\v2\x18.bento.reports.v1.SpreadR\bappReady\x129\n" +
	"\vagent_start\x18\x03 \x01(\v2\x18.bento.reports.v1.SpreadR\n" +
	"agentStart\x127\n" +
	"\n" +
	"agent_wake\x18\x04 \x01(\v2\x18.bento.reports.v1.SpreadR\tagentWake\x12J\n" +
	"\x14sandbox_start_docker\x18\x05 \x01(\v2\x18.bento.reports.v1.SpreadR\x12sandboxStartDocker\x12B\n" +
	"\x10sandbox_start_vm\x18\x06 \x01(\v2\x18.bento.reports.v1.SpreadR\x0esandboxStartVm\x12D\n" +
	"\x11sandbox_start_mac\x18\a \x01(\v2\x18.bento.reports.v1.SpreadR\x0fsandboxStartMac\x12;\n" +
	"\fwindow_froze\x18\b \x01(\v2\x18.bento.reports.v1.SpreadR\vwindowFroze\x12A\n" +
	"\x0fworktree_create\x18\t \x01(\v2\x18.bento.reports.v1.SpreadR\x0eworktreeCreate\x12.\n" +
	"\x05clone\x18\n" +
	" \x01(\v2\x18.bento.reports.v1.SpreadR\x05clone\x12P\n" +
	"\x17language_server_install\x18\v \x01(\v2\x18.bento.reports.v1.SpreadR\x15languageServerInstall\x12Q\n" +
	"\x18agent_slept_before_woken\x18\f \x01(\v2\x18.bento.reports.v1.SpreadR\x15agentSleptBeforeWoken\x12[\n" +
	"\x1dsandbox_stopped_until_running\x18\r \x01(\v2\x18.bento.reports.v1.SpreadR\x1asandboxStoppedUntilRunning\x12b\n" +
	"!agent_start_on_remote_environment\x18\x0e \x01(\v2\x18.bento.reports.v1.SpreadR\x1dagentStartOnRemoteEnvironment\x12`\n" +
	" agent_move_to_remote_environment\x18\x0f \x01(\v2\x18.bento.reports.v1.SpreadR\x1cagentMoveToRemoteEnvironment\x12C\n" +
	"\x11agent_move_to_mac\x18\x10 \x01(\v2\x18.bento.reports.v1.SpreadR\x0eagentMoveToMac\x12\x84\x01\n" +
	"3agent_move_remote_environment_to_remote_environment\x18\x11 \x01(\v2\x18.bento.reports.v1.SpreadR-agentMoveRemoteEnvironmentToRemoteEnvironment\x12j\n" +
	"%worktree_create_on_remote_environment\x18\x12 \x01(\v2\x18.bento.reports.v1.SpreadR!worktreeCreateOnRemoteEnvironment\x12s\n" +
	"*agent_stopped_moving_to_remote_environment\x18\x13 \x01(\v2\x18.bento.reports.v1.SpreadR%agentStoppedMovingToRemoteEnvironment\x12V\n" +
	"\x1bagent_stopped_moving_to_mac\x18\x14 \x01(\v2\x18.bento.reports.v1.SpreadR\x17agentStoppedMovingToMac\x12\x97\x01\n" +
	"=agent_stopped_moving_remote_environment_to_remote_environment\x18\x15 \x01(\v2\x18.bento.reports.v1.SpreadR6agentStoppedMovingRemoteEnvironmentToRemoteEnvironment\x129\n" +
	"\vagent_ready\x18\x16 \x01(\v2\x18.bento.reports.v1.SpreadR\n" +
	"agentReady\x12L\n" +
	"\x15agent_left_unprompted\x18\x17 \x01(\v2\x18.bento.reports.v1.SpreadR\x13agentLeftUnprompted\"\xb3\x02\n" +
	"\x06Spread\x12(\n" +
	"\x10under_one_second\x18\x01 \x01(\rR\x0eunderOneSecond\x12/\n" +
	"\x14one_to_three_seconds\x18\x02 \x01(\rR\x11oneToThreeSeconds\x12/\n" +
	"\x14three_to_ten_seconds\x18\x03 \x01(\rR\x11threeToTenSeconds\x121\n" +
	"\x15ten_to_thirty_seconds\x18\x04 \x01(\rR\x12tenToThirtySeconds\x12@\n" +
	"\x1dthirty_seconds_to_two_minutes\x18\x05 \x01(\rR\x19thirtySecondsToTwoMinutes\x12(\n" +
	"\x10over_two_minutes\x18\x06 \x01(\rR\x0eoverTwoMinutes\"\xc0\x01\n" +
	"\tLanguages\x127\n" +
	"\x06edited\x18\x01 \x03(\v2\x1f.bento.reports.v1.LanguageFilesR\x06edited\x12=\n" +
	"\tcommitted\x18\x02 \x03(\v2\x1f.bento.reports.v1.LanguageFilesR\tcommitted\x12;\n" +
	"\breviewed\x18\x03 \x03(\v2\x1f.bento.reports.v1.LanguageFilesR\breviewed\"]\n" +
	"\rLanguageFiles\x126\n" +
	"\blanguage\x18\x01 \x01(\x0e2\x1a.bento.reports.v1.LanguageR\blanguage\x12\x14\n" +
	"\x05files\x18\x02 \x01(\rR\x05files*\x96\x01\n" +
	"\aTrigger\x12\x17\n" +
	"\x13TRIGGER_UNSPECIFIED\x10\x00\x12\x11\n" +
	"\rTRIGGER_DAILY\x10\x01\x12\x10\n" +
	"\fTRIGGER_QUIT\x10\x02\x12\x13\n" +
	"\x0fTRIGGER_FAILURE\x10\x03\x12\x1b\n" +
	"\x17TRIGGER_ONBOARDING_DONE\x10\x04\x12\x1b\n" +
	"\x17TRIGGER_UNEXPECTED_QUIT\x10\x05*\x89\x01\n" +
	"\x0fOperatingSystem\x12 \n" +
	"\x1cOPERATING_SYSTEM_UNSPECIFIED\x10\x00\x12\x1a\n" +
	"\x16OPERATING_SYSTEM_MACOS\x10\x01\x12\x1a\n" +
	"\x16OPERATING_SYSTEM_LINUX\x10\x02\x12\x1c\n" +
	"\x18OPERATING_SYSTEM_WINDOWS\x10\x03*\x88\x01\n" +
	"\x0fCpuArchitecture\x12 \n" +
	"\x1cCPU_ARCHITECTURE_UNSPECIFIED\x10\x00\x12\x1a\n" +
	"\x16CPU_ARCHITECTURE_OTHER\x10\x01\x12\x1a\n" +
	"\x16CPU_ARCHITECTURE_ARM64\x10\x02\x12\x1b\n" +
	"\x17CPU_ARCHITECTURE_X86_64\x10\x03*\xd9\x01\n" +
	"\fDistribution\x12\x1c\n" +
	"\x18DISTRIBUTION_UNSPECIFIED\x10\x00\x12\x16\n" +
	"\x12DISTRIBUTION_OTHER\x10\x01\x12\x17\n" +
	"\x13DISTRIBUTION_UBUNTU\x10\x02\x12\x17\n" +
	"\x13DISTRIBUTION_DEBIAN\x10\x03\x12\x17\n" +
	"\x13DISTRIBUTION_FEDORA\x10\x04\x12\x15\n" +
	"\x11DISTRIBUTION_ARCH\x10\x05\x12\x16\n" +
	"\x12DISTRIBUTION_NIXOS\x10\x06\x12\x19\n" +
	"\x15DISTRIBUTION_OPENSUSE\x10\a*c\n" +
	"\rDisplayServer\x12\x1e\n" +
	"\x1aDISPLAY_SERVER_UNSPECIFIED\x10\x00\x12\x1a\n" +
	"\x16DISPLAY_SERVER_WAYLAND\x10\x01\x12\x16\n" +
	"\x12DISPLAY_SERVER_X11\x10\x02*\xbd\x01\n" +
	"\aDesktop\x12\x17\n" +
	"\x13DESKTOP_UNSPECIFIED\x10\x00\x12\x11\n" +
	"\rDESKTOP_OTHER\x10\x01\x12\x11\n" +
	"\rDESKTOP_GNOME\x10\x02\x12\x0f\n" +
	"\vDESKTOP_KDE\x10\x03\x12\x14\n" +
	"\x10DESKTOP_HYPRLAND\x10\x04\x12\x10\n" +
	"\fDESKTOP_SWAY\x10\x05\x12\x12\n" +
	"\x0eDESKTOP_COSMIC\x10\x06\x12\x10\n" +
	"\fDESKTOP_XFCE\x10\a\x12\x14\n" +
	"\x10DESKTOP_CINNAMON\x10\b*k\n" +
	"\x05Agent\x12\x15\n" +
	"\x11AGENT_UNSPECIFIED\x10\x00\x12\x0f\n" +
	"\vAGENT_OTHER\x10\x01\x12\x15\n" +
	"\x11AGENT_CLAUDE_CODE\x10\x02\x12\x0f\n" +
	"\vAGENT_CODEX\x10\x03\x12\x12\n" +
	"\x0eAGENT_OPENCODE\x10\x04*\xb2\x02\n" +
	"\x0fContainerEngine\x12 \n" +
	"\x1cCONTAINER_ENGINE_UNSPECIFIED\x10\x00\x12\x1a\n" +
	"\x16CONTAINER_ENGINE_OTHER\x10\x01\x12\x1d\n" +
	"\x19CONTAINER_ENGINE_ORBSTACK\x10\x02\x12#\n" +
	"\x1fCONTAINER_ENGINE_DOCKER_DESKTOP\x10\x03\x12\x1b\n" +
	"\x17CONTAINER_ENGINE_COLIMA\x10\x04\x12$\n" +
	" CONTAINER_ENGINE_RANCHER_DESKTOP\x10\x05\x12\x19\n" +
	"\x15CONTAINER_ENGINE_LIMA\x10\x06\x12\"\n" +
	"\x1eCONTAINER_ENGINE_DOCKER_ENGINE\x10\a\x12\x1b\n" +
	"\x17CONTAINER_ENGINE_PODMAN\x10\b*q\n" +
	"\x05Shell\x12\x15\n" +
	"\x11SHELL_UNSPECIFIED\x10\x00\x12\x0f\n" +
	"\vSHELL_OTHER\x10\x01\x12\r\n" +
	"\tSHELL_ZSH\x10\x02\x12\x0e\n" +
	"\n" +
	"SHELL_BASH\x10\x03\x12\x0e\n" +
	"\n" +
	"SHELL_FISH\x10\x04\x12\x11\n" +
	"\rSHELL_NUSHELL\x10\x05*\x82\x04\n" +
	"\x12LanguageServerName\x12$\n" +
	" LANGUAGE_SERVER_NAME_UNSPECIFIED\x10\x00\x12\x1e\n" +
	"\x1aLANGUAGE_SERVER_NAME_OTHER\x10\x01\x12\x1e\n" +
	"\x1aLANGUAGE_SERVER_NAME_GOPLS\x10\x02\x12\x1e\n" +
	"\x1aLANGUAGE_SERVER_NAME_VTSLS\x10\x03\x12&\n" +
	"\"LANGUAGE_SERVER_NAME_RUST_ANALYZER\x10\x04\x12\x1b\n" +
	"\x17LANGUAGE_SERVER_NAME_TY\x10\x05\x12\x1f\n" +
	"\x1bLANGUAGE_SERVER_NAME_CLANGD\x10\x06\x12\x1e\n" +
	"\x1aLANGUAGE_SERVER_NAME_JDTLS\x10\a\x12#\n" +
	"\x1fLANGUAGE_SERVER_NAME_KOTLIN_LSP\x10\b\x12\"\n" +
	"\x1eLANGUAGE_SERVER_NAME_CSHARP_LS\x10\t\x12!\n" +
	"\x1dLANGUAGE_SERVER_NAME_PHPACTOR\x10\n" +
	"\x12&\n" +
	"\"LANGUAGE_SERVER_NAME_SOURCEKIT_LSP\x10\v\x12-\n" +
	")LANGUAGE_SERVER_NAME_BASH_LANGUAGE_SERVER\x10\f\x12\x1d\n" +
	"\x19LANGUAGE_SERVER_NAME_SQLS\x10\r*\xfe\x01\n" +
	"\x13LanguageServerFound\x12%\n" +
	"!LANGUAGE_SERVER_FOUND_UNSPECIFIED\x10\x00\x12%\n" +
	"!LANGUAGE_SERVER_FOUND_BENTOS_COPY\x10\x01\x12&\n" +
	"\"LANGUAGE_SERVER_FOUND_ON_YOUR_PATH\x10\x02\x12!\n" +
	"\x1dLANGUAGE_SERVER_FOUND_TOO_OLD\x10\x03\x12#\n" +
	"\x1fLANGUAGE_SERVER_FOUND_NOT_FOUND\x10\x04\x12)\n" +
	"%LANGUAGE_SERVER_FOUND_NEEDS_TOOLCHAIN\x10\x05*\xa9\x01\n" +
	"\x10SpaceSandboxKind\x12\"\n" +
	"\x1eSPACE_SANDBOX_KIND_UNSPECIFIED\x10\x00\x12\x1b\n" +
	"\x17SPACE_SANDBOX_KIND_NONE\x10\x01\x12\x1a\n" +
	"\x16SPACE_SANDBOX_KIND_MAC\x10\x02\x12\x1d\n" +
	"\x19SPACE_SANDBOX_KIND_DOCKER\x10\x03\x12\x19\n" +
	"\x15SPACE_SANDBOX_KIND_VM\x10\x04*\x97\x01\n" +
	"\x0fNetworkInternet\x12 \n" +
	"\x1cNETWORK_INTERNET_UNSPECIFIED\x10\x00\x12\x1f\n" +
	"\x1bNETWORK_INTERNET_EVERY_PORT\x10\x01\x12\x1a\n" +
	"\x16NETWORK_INTERNET_HTTPS\x10\x02\x12%\n" +
	"!NETWORK_INTERNET_LISTED_ADDRESSES\x10\x03*\xb1\x01\n" +
	"\x10AgentAccountKind\x12\"\n" +
	"\x1eAGENT_ACCOUNT_KIND_UNSPECIFIED\x10\x00\x12\x1c\n" +
	"\x18AGENT_ACCOUNT_KIND_OTHER\x10\x01\x12\x1b\n" +
	"\x17AGENT_ACCOUNT_KIND_PLAN\x10\x02\x12\x1e\n" +
	"\x1aAGENT_ACCOUNT_KIND_API_KEY\x10\x03\x12\x1e\n" +
	"\x1aAGENT_ACCOUNT_KIND_GATEWAY\x10\x04*\xca\x02\n" +
	"\x13AgentAccountKeyFrom\x12&\n" +
	"\"AGENT_ACCOUNT_KEY_FROM_UNSPECIFIED\x10\x00\x12 \n" +
	"\x1cAGENT_ACCOUNT_KEY_FROM_OTHER\x10\x01\x12*\n" +
	"&AGENT_ACCOUNT_KEY_FROM_BROWSER_SIGN_IN\x10\x02\x12+\n" +
	"'AGENT_ACCOUNT_KEY_FROM_TERMINAL_SIGN_IN\x10\x03\x12!\n" +
	"\x1dAGENT_ACCOUNT_KEY_FROM_PASTED\x10\x04\x12)\n" +
	"%AGENT_ACCOUNT_KEY_FROM_SHELL_VARIABLE\x10\x05\x12!\n" +
	"\x1dAGENT_ACCOUNT_KEY_FROM_SCRIPT\x10\x06\x12\x1f\n" +
	"\x1bAGENT_ACCOUNT_KEY_FROM_FILE\x10\a*\x8e\x01\n" +
	"\tCrashKind\x12\x1a\n" +
	"\x16CRASH_KIND_UNSPECIFIED\x10\x00\x12\x14\n" +
	"\x10CRASH_KIND_PANIC\x10\x01\x12\x1a\n" +
	"\x16CRASH_KIND_FATAL_ERROR\x10\x02\x12\x15\n" +
	"\x11CRASH_KIND_SIGNAL\x10\x03\x12\x1c\n" +
	"\x18CRASH_KIND_OUT_OF_MEMORY\x10\x042h\n" +
	"\rReportService\x12W\n" +
	"\n" +
	"SendReport\x12#.bento.reports.v1.SendReportRequest\x1a$.bento.reports.v1.SendReportResponseB<Z:github.com/ThreeDotsLabs/bento/internal/analytics/reportpbb\x06proto3"

var (
	file_bento_reports_v1_report_proto_rawDescOnce sync.Once
	file_bento_reports_v1_report_proto_rawDescData []byte
)

func file_bento_reports_v1_report_proto_rawDescGZIP() []byte {
	file_bento_reports_v1_report_proto_rawDescOnce.Do(func() {
		file_bento_reports_v1_report_proto_rawDescData = protoimpl.X.CompressGZIP(unsafe.Slice(unsafe.StringData(file_bento_reports_v1_report_proto_rawDesc), len(file_bento_reports_v1_report_proto_rawDesc)))
	})
	return file_bento_reports_v1_report_proto_rawDescData
}

var file_bento_reports_v1_report_proto_enumTypes = make([]protoimpl.EnumInfo, 16)
var file_bento_reports_v1_report_proto_msgTypes = make([]protoimpl.MessageInfo, 24)
var file_bento_reports_v1_report_proto_goTypes = []any{
	(Trigger)(0),
	(OperatingSystem)(0),
	(CpuArchitecture)(0),
	(Distribution)(0),
	(DisplayServer)(0),
	(Desktop)(0),
	(Agent)(0),
	(ContainerEngine)(0),
	(Shell)(0),
	(LanguageServerName)(0),
	(LanguageServerFound)(0),
	(SpaceSandboxKind)(0),
	(NetworkInternet)(0),
	(AgentAccountKind)(0),
	(AgentAccountKeyFrom)(0),
	(CrashKind)(0),
	(*SendReportRequest)(nil),
	(*SendReportResponse)(nil),
	(*Report)(nil),
	(*Version)(nil),
	(*MajorMinor)(nil),
	(*Environment)(nil),
	(*Machine)(nil),
	(*Linux)(nil),
	(*AgentProgram)(nil),
	(*Tools)(nil),
	(*LanguageServer)(nil),
	(*Setup)(nil),
	(*SpaceNetwork)(nil),
	(*RemoteEnvironmentClasses)(nil),
	(*AgentAccount)(nil),
	(*Onboarding)(nil),
	(*BentoSourceLine)(nil),
	(*BentoProblems)(nil),
	(*Crash)(nil),
	(*Bug)(nil),
	(*Timings)(nil),
	(*Spread)(nil),
	(*Languages)(nil),
	(*LanguageFiles)(nil),
	(*timestamppb.Timestamp)(nil),
	(*SettingsInUse)(nil),
	(*Usage)(nil),
	(*Actions)(nil),
	(Language)(0),
}
var file_bento_reports_v1_report_proto_depIdxs = []int32{
	18,
	40,
	0,
	19,
	1,
	21,
	31,
	33,
	41,
	42,
	42,
	42,
	42,
	43,
	36,
	38,
	22,
	23,
	24,
	7,
	25,
	27,
	20,
	2,
	3,
	4,
	5,
	6,
	20,
	8,
	26,
	9,
	10,
	20,
	30,
	29,
	28,
	11,
	12,
	13,
	14,
	32,
	34,
	35,
	15,
	32,
	32,
	37,
	37,
	37,
	37,
	37,
	37,
	37,
	37,
	37,
	37,
	37,
	37,
	37,
	37,
	37,
	37,
	37,
	37,
	37,
	37,
	37,
	37,
	37,
	39,
	39,
	39,
	44,
	16,
	17,
	75,
	74,
	74,
	74,
	0,
}

func init() { file_bento_reports_v1_report_proto_init() }
func file_bento_reports_v1_report_proto_init() {
	if File_bento_reports_v1_report_proto != nil {
		return
	}
	file_bento_reports_v1_actions_proto_init()
	file_bento_reports_v1_language_proto_init()
	file_bento_reports_v1_settings_proto_init()
	file_bento_reports_v1_usage_proto_init()
	file_bento_reports_v1_report_proto_msgTypes[15].OneofWrappers = []any{}
	type x struct{}
	out := protoimpl.TypeBuilder{
		File: protoimpl.DescBuilder{
			GoPackagePath: reflect.TypeOf(x{}).PkgPath(),
			RawDescriptor: unsafe.Slice(unsafe.StringData(file_bento_reports_v1_report_proto_rawDesc), len(file_bento_reports_v1_report_proto_rawDesc)),
			NumEnums:      16,
			NumMessages:   24,
			NumExtensions: 0,
			NumServices:   1,
		},
		GoTypes:           file_bento_reports_v1_report_proto_goTypes,
		DependencyIndexes: file_bento_reports_v1_report_proto_depIdxs,
		EnumInfos:         file_bento_reports_v1_report_proto_enumTypes,
		MessageInfos:      file_bento_reports_v1_report_proto_msgTypes,
	}.Build()
	File_bento_reports_v1_report_proto = out.File
	file_bento_reports_v1_report_proto_goTypes = nil
	file_bento_reports_v1_report_proto_depIdxs = nil
}
