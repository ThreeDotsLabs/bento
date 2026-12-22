package remenvv1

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

type HoldWord int32

const (
	HoldWord_HOLD_WORD_UNSPECIFIED HoldWord = 0
	HoldWord_HOLD_WORD_WAITS       HoldWord = 1
	HoldWord_HOLD_WORD_BROKE       HoldWord = 2
	HoldWord_HOLD_WORD_REFUSED     HoldWord = 3
)

var (
	HoldWord_name = map[int32]string{
		0: "HOLD_WORD_UNSPECIFIED",
		1: "HOLD_WORD_WAITS",
		2: "HOLD_WORD_BROKE",
		3: "HOLD_WORD_REFUSED",
	}
	HoldWord_value = map[string]int32{
		"HOLD_WORD_UNSPECIFIED": 0,
		"HOLD_WORD_WAITS":       1,
		"HOLD_WORD_BROKE":       2,
		"HOLD_WORD_REFUSED":     3,
	}
)

func (x HoldWord) Enum() *HoldWord {
	p := new(HoldWord)
	*p = x
	return p
}

func (x HoldWord) String() string {
	return protoimpl.X.EnumStringOf(x.Descriptor(), protoreflect.EnumNumber(x))
}

func (HoldWord) Descriptor() protoreflect.EnumDescriptor {
	return file_bento_remenv_v1_session_proto_enumTypes[0].Descriptor()
}

func (HoldWord) Type() protoreflect.EnumType {
	return &file_bento_remenv_v1_session_proto_enumTypes[0]
}

func (x HoldWord) Number() protoreflect.EnumNumber {
	return protoreflect.EnumNumber(x)
}

func (HoldWord) EnumDescriptor() ([]byte, []int) {
	return file_bento_remenv_v1_session_proto_rawDescGZIP(), []int{0}
}

type HelloRequest struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	Major         uint32                 `protobuf:"varint,1,opt,name=major,proto3" json:"major,omitempty"`
	Build         string                 `protobuf:"bytes,2,opt,name=build,proto3" json:"build,omitempty"`
	Client        string                 `protobuf:"bytes,3,opt,name=client,proto3" json:"client,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *HelloRequest) Reset() {
	*x = HelloRequest{}
	mi := &file_bento_remenv_v1_session_proto_msgTypes[0]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *HelloRequest) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*HelloRequest) ProtoMessage() {}

func (x *HelloRequest) ProtoReflect() protoreflect.Message {
	mi := &file_bento_remenv_v1_session_proto_msgTypes[0]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*HelloRequest) Descriptor() ([]byte, []int) {
	return file_bento_remenv_v1_session_proto_rawDescGZIP(), []int{0}
}

func (x *HelloRequest) GetMajor() uint32 {
	if x != nil {
		return x.Major
	}
	return 0
}

func (x *HelloRequest) GetBuild() string {
	if x != nil {
		return x.Build
	}
	return ""
}

func (x *HelloRequest) GetClient() string {
	if x != nil {
		return x.Client
	}
	return ""
}

type HelloReply struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	Majors        []uint32               `protobuf:"varint,1,rep,packed,name=majors,proto3" json:"majors,omitempty"`
	Build         string                 `protobuf:"bytes,2,opt,name=build,proto3" json:"build,omitempty"`
	Capabilities  []string               `protobuf:"bytes,3,rep,name=capabilities,proto3" json:"capabilities,omitempty"`
	InstallId     string                 `protobuf:"bytes,4,opt,name=install_id,json=installId,proto3" json:"install_id,omitempty"`
	BootId        string                 `protobuf:"bytes,5,opt,name=boot_id,json=bootId,proto3" json:"boot_id,omitempty"`
	Server        *ServerBuild           `protobuf:"bytes,6,opt,name=server,proto3" json:"server,omitempty"`
	Started       *timestamppb.Timestamp `protobuf:"bytes,7,opt,name=started,proto3" json:"started,omitempty"`
	Uid           uint32                 `protobuf:"varint,8,opt,name=uid,proto3" json:"uid,omitempty"`
	Account       string                 `protobuf:"bytes,9,opt,name=account,proto3" json:"account,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *HelloReply) Reset() {
	*x = HelloReply{}
	mi := &file_bento_remenv_v1_session_proto_msgTypes[1]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *HelloReply) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*HelloReply) ProtoMessage() {}

func (x *HelloReply) ProtoReflect() protoreflect.Message {
	mi := &file_bento_remenv_v1_session_proto_msgTypes[1]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*HelloReply) Descriptor() ([]byte, []int) {
	return file_bento_remenv_v1_session_proto_rawDescGZIP(), []int{1}
}

func (x *HelloReply) GetMajors() []uint32 {
	if x != nil {
		return x.Majors
	}
	return nil
}

func (x *HelloReply) GetBuild() string {
	if x != nil {
		return x.Build
	}
	return ""
}

func (x *HelloReply) GetCapabilities() []string {
	if x != nil {
		return x.Capabilities
	}
	return nil
}

func (x *HelloReply) GetInstallId() string {
	if x != nil {
		return x.InstallId
	}
	return ""
}

func (x *HelloReply) GetBootId() string {
	if x != nil {
		return x.BootId
	}
	return ""
}

func (x *HelloReply) GetServer() *ServerBuild {
	if x != nil {
		return x.Server
	}
	return nil
}

func (x *HelloReply) GetStarted() *timestamppb.Timestamp {
	if x != nil {
		return x.Started
	}
	return nil
}

func (x *HelloReply) GetUid() uint32 {
	if x != nil {
		return x.Uid
	}
	return 0
}

func (x *HelloReply) GetAccount() string {
	if x != nil {
		return x.Account
	}
	return ""
}

type ServerBuild struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	Revision      uint64                 `protobuf:"varint,1,opt,name=revision,proto3" json:"revision,omitempty"`
	Sha256        string                 `protobuf:"bytes,2,opt,name=sha256,proto3" json:"sha256,omitempty"`
	Version       *Version               `protobuf:"bytes,3,opt,name=version,proto3" json:"version,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *ServerBuild) Reset() {
	*x = ServerBuild{}
	mi := &file_bento_remenv_v1_session_proto_msgTypes[2]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *ServerBuild) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*ServerBuild) ProtoMessage() {}

func (x *ServerBuild) ProtoReflect() protoreflect.Message {
	mi := &file_bento_remenv_v1_session_proto_msgTypes[2]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*ServerBuild) Descriptor() ([]byte, []int) {
	return file_bento_remenv_v1_session_proto_rawDescGZIP(), []int{2}
}

func (x *ServerBuild) GetRevision() uint64 {
	if x != nil {
		return x.Revision
	}
	return 0
}

func (x *ServerBuild) GetSha256() string {
	if x != nil {
		return x.Sha256
	}
	return ""
}

func (x *ServerBuild) GetVersion() *Version {
	if x != nil {
		return x.Version
	}
	return nil
}

type Version struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	Major         uint32                 `protobuf:"varint,1,opt,name=major,proto3" json:"major,omitempty"`
	Minor         uint32                 `protobuf:"varint,2,opt,name=minor,proto3" json:"minor,omitempty"`
	Patch         uint32                 `protobuf:"varint,3,opt,name=patch,proto3" json:"patch,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *Version) Reset() {
	*x = Version{}
	mi := &file_bento_remenv_v1_session_proto_msgTypes[3]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *Version) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*Version) ProtoMessage() {}

func (x *Version) ProtoReflect() protoreflect.Message {
	mi := &file_bento_remenv_v1_session_proto_msgTypes[3]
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
	return file_bento_remenv_v1_session_proto_rawDescGZIP(), []int{3}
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

type StatsRequest struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	Docker        string                 `protobuf:"bytes,1,opt,name=docker,proto3" json:"docker,omitempty"`
	Device        *Device                `protobuf:"bytes,2,opt,name=device,proto3" json:"device,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *StatsRequest) Reset() {
	*x = StatsRequest{}
	mi := &file_bento_remenv_v1_session_proto_msgTypes[4]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *StatsRequest) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*StatsRequest) ProtoMessage() {}

func (x *StatsRequest) ProtoReflect() protoreflect.Message {
	mi := &file_bento_remenv_v1_session_proto_msgTypes[4]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*StatsRequest) Descriptor() ([]byte, []int) {
	return file_bento_remenv_v1_session_proto_rawDescGZIP(), []int{4}
}

func (x *StatsRequest) GetDocker() string {
	if x != nil {
		return x.Docker
	}
	return ""
}

func (x *StatsRequest) GetDevice() *Device {
	if x != nil {
		return x.Device
	}
	return nil
}

type RemEnvStats struct {
	state           protoimpl.MessageState `protogen:"open.v1"`
	ServerMemory    uint64                 `protobuf:"varint,1,opt,name=server_memory,json=serverMemory,proto3" json:"server_memory,omitempty"`
	Agents          uint32                 `protobuf:"varint,2,opt,name=agents,proto3" json:"agents,omitempty"`
	Load            float64                `protobuf:"fixed64,3,opt,name=load,proto3" json:"load,omitempty"`
	Cores           uint32                 `protobuf:"varint,4,opt,name=cores,proto3" json:"cores,omitempty"`
	MemoryTotal     uint64                 `protobuf:"varint,5,opt,name=memory_total,json=memoryTotal,proto3" json:"memory_total,omitempty"`
	MemoryAvailable uint64                 `protobuf:"varint,6,opt,name=memory_available,json=memoryAvailable,proto3" json:"memory_available,omitempty"`
	Started         *timestamppb.Timestamp `protobuf:"bytes,7,opt,name=started,proto3" json:"started,omitempty"`
	DockerBytes     uint64                 `protobuf:"varint,8,opt,name=docker_bytes,json=dockerBytes,proto3" json:"docker_bytes,omitempty"`
	DiskFree        uint64                 `protobuf:"varint,9,opt,name=disk_free,json=diskFree,proto3" json:"disk_free,omitempty"`
	DiskTotal       uint64                 `protobuf:"varint,10,opt,name=disk_total,json=diskTotal,proto3" json:"disk_total,omitempty"`
	OwnAgents       uint32                 `protobuf:"varint,11,opt,name=own_agents,json=ownAgents,proto3" json:"own_agents,omitempty"`
	OtherDevices    []string               `protobuf:"bytes,12,rep,name=other_devices,json=otherDevices,proto3" json:"other_devices,omitempty"`
	unknownFields   protoimpl.UnknownFields
	sizeCache       protoimpl.SizeCache
}

func (x *RemEnvStats) Reset() {
	*x = RemEnvStats{}
	mi := &file_bento_remenv_v1_session_proto_msgTypes[5]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *RemEnvStats) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*RemEnvStats) ProtoMessage() {}

func (x *RemEnvStats) ProtoReflect() protoreflect.Message {
	mi := &file_bento_remenv_v1_session_proto_msgTypes[5]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*RemEnvStats) Descriptor() ([]byte, []int) {
	return file_bento_remenv_v1_session_proto_rawDescGZIP(), []int{5}
}

func (x *RemEnvStats) GetServerMemory() uint64 {
	if x != nil {
		return x.ServerMemory
	}
	return 0
}

func (x *RemEnvStats) GetAgents() uint32 {
	if x != nil {
		return x.Agents
	}
	return 0
}

func (x *RemEnvStats) GetLoad() float64 {
	if x != nil {
		return x.Load
	}
	return 0
}

func (x *RemEnvStats) GetCores() uint32 {
	if x != nil {
		return x.Cores
	}
	return 0
}

func (x *RemEnvStats) GetMemoryTotal() uint64 {
	if x != nil {
		return x.MemoryTotal
	}
	return 0
}

func (x *RemEnvStats) GetMemoryAvailable() uint64 {
	if x != nil {
		return x.MemoryAvailable
	}
	return 0
}

func (x *RemEnvStats) GetStarted() *timestamppb.Timestamp {
	if x != nil {
		return x.Started
	}
	return nil
}

func (x *RemEnvStats) GetDockerBytes() uint64 {
	if x != nil {
		return x.DockerBytes
	}
	return 0
}

func (x *RemEnvStats) GetDiskFree() uint64 {
	if x != nil {
		return x.DiskFree
	}
	return 0
}

func (x *RemEnvStats) GetDiskTotal() uint64 {
	if x != nil {
		return x.DiskTotal
	}
	return 0
}

func (x *RemEnvStats) GetOwnAgents() uint32 {
	if x != nil {
		return x.OwnAgents
	}
	return 0
}

func (x *RemEnvStats) GetOtherDevices() []string {
	if x != nil {
		return x.OtherDevices
	}
	return nil
}

type ListeningRequest struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *ListeningRequest) Reset() {
	*x = ListeningRequest{}
	mi := &file_bento_remenv_v1_session_proto_msgTypes[6]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *ListeningRequest) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*ListeningRequest) ProtoMessage() {}

func (x *ListeningRequest) ProtoReflect() protoreflect.Message {
	mi := &file_bento_remenv_v1_session_proto_msgTypes[6]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*ListeningRequest) Descriptor() ([]byte, []int) {
	return file_bento_remenv_v1_session_proto_rawDescGZIP(), []int{6}
}

type ListeningReply struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	Listeners     []*Listener            `protobuf:"bytes,1,rep,name=listeners,proto3" json:"listeners,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *ListeningReply) Reset() {
	*x = ListeningReply{}
	mi := &file_bento_remenv_v1_session_proto_msgTypes[7]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *ListeningReply) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*ListeningReply) ProtoMessage() {}

func (x *ListeningReply) ProtoReflect() protoreflect.Message {
	mi := &file_bento_remenv_v1_session_proto_msgTypes[7]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*ListeningReply) Descriptor() ([]byte, []int) {
	return file_bento_remenv_v1_session_proto_rawDescGZIP(), []int{7}
}

func (x *ListeningReply) GetListeners() []*Listener {
	if x != nil {
		return x.Listeners
	}
	return nil
}

type Listener struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	Port          uint32                 `protobuf:"varint,1,opt,name=port,proto3" json:"port,omitempty"`
	Address       string                 `protobuf:"bytes,2,opt,name=address,proto3" json:"address,omitempty"`
	Protocol      string                 `protobuf:"bytes,3,opt,name=protocol,proto3" json:"protocol,omitempty"`
	Program       string                 `protobuf:"bytes,4,opt,name=program,proto3" json:"program,omitempty"`
	Uid           uint32                 `protobuf:"varint,5,opt,name=uid,proto3" json:"uid,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *Listener) Reset() {
	*x = Listener{}
	mi := &file_bento_remenv_v1_session_proto_msgTypes[8]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *Listener) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*Listener) ProtoMessage() {}

func (x *Listener) ProtoReflect() protoreflect.Message {
	mi := &file_bento_remenv_v1_session_proto_msgTypes[8]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*Listener) Descriptor() ([]byte, []int) {
	return file_bento_remenv_v1_session_proto_rawDescGZIP(), []int{8}
}

func (x *Listener) GetPort() uint32 {
	if x != nil {
		return x.Port
	}
	return 0
}

func (x *Listener) GetAddress() string {
	if x != nil {
		return x.Address
	}
	return ""
}

func (x *Listener) GetProtocol() string {
	if x != nil {
		return x.Protocol
	}
	return ""
}

func (x *Listener) GetProgram() string {
	if x != nil {
		return x.Program
	}
	return ""
}

func (x *Listener) GetUid() uint32 {
	if x != nil {
		return x.Uid
	}
	return 0
}

type InstallDockerRequest struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	Version       string                 `protobuf:"bytes,1,opt,name=version,proto3" json:"version,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *InstallDockerRequest) Reset() {
	*x = InstallDockerRequest{}
	mi := &file_bento_remenv_v1_session_proto_msgTypes[9]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *InstallDockerRequest) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*InstallDockerRequest) ProtoMessage() {}

func (x *InstallDockerRequest) ProtoReflect() protoreflect.Message {
	mi := &file_bento_remenv_v1_session_proto_msgTypes[9]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*InstallDockerRequest) Descriptor() ([]byte, []int) {
	return file_bento_remenv_v1_session_proto_rawDescGZIP(), []int{9}
}

func (x *InstallDockerRequest) GetVersion() string {
	if x != nil {
		return x.Version
	}
	return ""
}

type RemoveDockerRequest struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *RemoveDockerRequest) Reset() {
	*x = RemoveDockerRequest{}
	mi := &file_bento_remenv_v1_session_proto_msgTypes[10]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *RemoveDockerRequest) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*RemoveDockerRequest) ProtoMessage() {}

func (x *RemoveDockerRequest) ProtoReflect() protoreflect.Message {
	mi := &file_bento_remenv_v1_session_proto_msgTypes[10]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*RemoveDockerRequest) Descriptor() ([]byte, []int) {
	return file_bento_remenv_v1_session_proto_rawDescGZIP(), []int{10}
}

type ProbeRequest struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	Dir           string                 `protobuf:"bytes,1,opt,name=dir,proto3" json:"dir,omitempty"`
	ImageUser     string                 `protobuf:"bytes,2,opt,name=image_user,json=imageUser,proto3" json:"image_user,omitempty"`
	Docker        string                 `protobuf:"bytes,3,opt,name=docker,proto3" json:"docker,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *ProbeRequest) Reset() {
	*x = ProbeRequest{}
	mi := &file_bento_remenv_v1_session_proto_msgTypes[11]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *ProbeRequest) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*ProbeRequest) ProtoMessage() {}

func (x *ProbeRequest) ProtoReflect() protoreflect.Message {
	mi := &file_bento_remenv_v1_session_proto_msgTypes[11]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*ProbeRequest) Descriptor() ([]byte, []int) {
	return file_bento_remenv_v1_session_proto_rawDescGZIP(), []int{11}
}

func (x *ProbeRequest) GetDir() string {
	if x != nil {
		return x.Dir
	}
	return ""
}

func (x *ProbeRequest) GetImageUser() string {
	if x != nil {
		return x.ImageUser
	}
	return ""
}

func (x *ProbeRequest) GetDocker() string {
	if x != nil {
		return x.Docker
	}
	return ""
}

type ProbeStep struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	Step          string                 `protobuf:"bytes,1,opt,name=step,proto3" json:"step,omitempty"`
	Text          string                 `protobuf:"bytes,2,opt,name=text,proto3" json:"text,omitempty"`
	Ok            bool                   `protobuf:"varint,3,opt,name=ok,proto3" json:"ok,omitempty"`
	Failed        string                 `protobuf:"bytes,4,opt,name=failed,proto3" json:"failed,omitempty"`
	SandboxUid    uint32                 `protobuf:"varint,5,opt,name=sandbox_uid,json=sandboxUid,proto3" json:"sandbox_uid,omitempty"`
	Finished      bool                   `protobuf:"varint,6,opt,name=finished,proto3" json:"finished,omitempty"`
	TookMs        uint32                 `protobuf:"varint,7,opt,name=took_ms,json=tookMs,proto3" json:"took_ms,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *ProbeStep) Reset() {
	*x = ProbeStep{}
	mi := &file_bento_remenv_v1_session_proto_msgTypes[12]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *ProbeStep) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*ProbeStep) ProtoMessage() {}

func (x *ProbeStep) ProtoReflect() protoreflect.Message {
	mi := &file_bento_remenv_v1_session_proto_msgTypes[12]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*ProbeStep) Descriptor() ([]byte, []int) {
	return file_bento_remenv_v1_session_proto_rawDescGZIP(), []int{12}
}

func (x *ProbeStep) GetStep() string {
	if x != nil {
		return x.Step
	}
	return ""
}

func (x *ProbeStep) GetText() string {
	if x != nil {
		return x.Text
	}
	return ""
}

func (x *ProbeStep) GetOk() bool {
	if x != nil {
		return x.Ok
	}
	return false
}

func (x *ProbeStep) GetFailed() string {
	if x != nil {
		return x.Failed
	}
	return ""
}

func (x *ProbeStep) GetSandboxUid() uint32 {
	if x != nil {
		return x.SandboxUid
	}
	return 0
}

func (x *ProbeStep) GetFinished() bool {
	if x != nil {
		return x.Finished
	}
	return false
}

func (x *ProbeStep) GetTookMs() uint32 {
	if x != nil {
		return x.TookMs
	}
	return 0
}

type StopRequest struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *StopRequest) Reset() {
	*x = StopRequest{}
	mi := &file_bento_remenv_v1_session_proto_msgTypes[13]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *StopRequest) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*StopRequest) ProtoMessage() {}

func (x *StopRequest) ProtoReflect() protoreflect.Message {
	mi := &file_bento_remenv_v1_session_proto_msgTypes[13]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*StopRequest) Descriptor() ([]byte, []int) {
	return file_bento_remenv_v1_session_proto_rawDescGZIP(), []int{13}
}

type StopReply struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *StopReply) Reset() {
	*x = StopReply{}
	mi := &file_bento_remenv_v1_session_proto_msgTypes[14]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *StopReply) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*StopReply) ProtoMessage() {}

func (x *StopReply) ProtoReflect() protoreflect.Message {
	mi := &file_bento_remenv_v1_session_proto_msgTypes[14]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*StopReply) Descriptor() ([]byte, []int) {
	return file_bento_remenv_v1_session_proto_rawDescGZIP(), []int{14}
}

type ClaudeSignInRequest struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	Account       string                 `protobuf:"bytes,1,opt,name=account,proto3" json:"account,omitempty"`
	ClaudeVersion string                 `protobuf:"bytes,2,opt,name=claude_version,json=claudeVersion,proto3" json:"claude_version,omitempty"`
	ClaudeSha256  string                 `protobuf:"bytes,3,opt,name=claude_sha256,json=claudeSha256,proto3" json:"claude_sha256,omitempty"`
	SignOut       bool                   `protobuf:"varint,4,opt,name=sign_out,json=signOut,proto3" json:"sign_out,omitempty"`
	Cols          uint32                 `protobuf:"varint,5,opt,name=cols,proto3" json:"cols,omitempty"`
	Rows          uint32                 `protobuf:"varint,6,opt,name=rows,proto3" json:"rows,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *ClaudeSignInRequest) Reset() {
	*x = ClaudeSignInRequest{}
	mi := &file_bento_remenv_v1_session_proto_msgTypes[15]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *ClaudeSignInRequest) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*ClaudeSignInRequest) ProtoMessage() {}

func (x *ClaudeSignInRequest) ProtoReflect() protoreflect.Message {
	mi := &file_bento_remenv_v1_session_proto_msgTypes[15]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*ClaudeSignInRequest) Descriptor() ([]byte, []int) {
	return file_bento_remenv_v1_session_proto_rawDescGZIP(), []int{15}
}

func (x *ClaudeSignInRequest) GetAccount() string {
	if x != nil {
		return x.Account
	}
	return ""
}

func (x *ClaudeSignInRequest) GetClaudeVersion() string {
	if x != nil {
		return x.ClaudeVersion
	}
	return ""
}

func (x *ClaudeSignInRequest) GetClaudeSha256() string {
	if x != nil {
		return x.ClaudeSha256
	}
	return ""
}

func (x *ClaudeSignInRequest) GetSignOut() bool {
	if x != nil {
		return x.SignOut
	}
	return false
}

func (x *ClaudeSignInRequest) GetCols() uint32 {
	if x != nil {
		return x.Cols
	}
	return 0
}

func (x *ClaudeSignInRequest) GetRows() uint32 {
	if x != nil {
		return x.Rows
	}
	return 0
}

type ClaudeSignInReply struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	TerminalId    string                 `protobuf:"bytes,1,opt,name=terminal_id,json=terminalId,proto3" json:"terminal_id,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *ClaudeSignInReply) Reset() {
	*x = ClaudeSignInReply{}
	mi := &file_bento_remenv_v1_session_proto_msgTypes[16]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *ClaudeSignInReply) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*ClaudeSignInReply) ProtoMessage() {}

func (x *ClaudeSignInReply) ProtoReflect() protoreflect.Message {
	mi := &file_bento_remenv_v1_session_proto_msgTypes[16]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*ClaudeSignInReply) Descriptor() ([]byte, []int) {
	return file_bento_remenv_v1_session_proto_rawDescGZIP(), []int{16}
}

func (x *ClaudeSignInReply) GetTerminalId() string {
	if x != nil {
		return x.TerminalId
	}
	return ""
}

type ClaudeSignInStatusReply struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	Output        []byte                 `protobuf:"bytes,1,opt,name=output,proto3" json:"output,omitempty"`
	Code          int32                  `protobuf:"varint,2,opt,name=code,proto3" json:"code,omitempty"`
	Said          string                 `protobuf:"bytes,3,opt,name=said,proto3" json:"said,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *ClaudeSignInStatusReply) Reset() {
	*x = ClaudeSignInStatusReply{}
	mi := &file_bento_remenv_v1_session_proto_msgTypes[17]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *ClaudeSignInStatusReply) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*ClaudeSignInStatusReply) ProtoMessage() {}

func (x *ClaudeSignInStatusReply) ProtoReflect() protoreflect.Message {
	mi := &file_bento_remenv_v1_session_proto_msgTypes[17]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*ClaudeSignInStatusReply) Descriptor() ([]byte, []int) {
	return file_bento_remenv_v1_session_proto_rawDescGZIP(), []int{17}
}

func (x *ClaudeSignInStatusReply) GetOutput() []byte {
	if x != nil {
		return x.Output
	}
	return nil
}

func (x *ClaudeSignInStatusReply) GetCode() int32 {
	if x != nil {
		return x.Code
	}
	return 0
}

func (x *ClaudeSignInStatusReply) GetSaid() string {
	if x != nil {
		return x.Said
	}
	return ""
}

type UsageFrom struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	Device        *Device                `protobuf:"bytes,1,opt,name=device,proto3" json:"device,omitempty"`
	After         uint64                 `protobuf:"varint,2,opt,name=after,proto3" json:"after,omitempty"`
	Totals        bool                   `protobuf:"varint,3,opt,name=totals,proto3" json:"totals,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *UsageFrom) Reset() {
	*x = UsageFrom{}
	mi := &file_bento_remenv_v1_session_proto_msgTypes[18]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *UsageFrom) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*UsageFrom) ProtoMessage() {}

func (x *UsageFrom) ProtoReflect() protoreflect.Message {
	mi := &file_bento_remenv_v1_session_proto_msgTypes[18]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*UsageFrom) Descriptor() ([]byte, []int) {
	return file_bento_remenv_v1_session_proto_rawDescGZIP(), []int{18}
}

func (x *UsageFrom) GetDevice() *Device {
	if x != nil {
		return x.Device
	}
	return nil
}

func (x *UsageFrom) GetAfter() uint64 {
	if x != nil {
		return x.After
	}
	return 0
}

func (x *UsageFrom) GetTotals() bool {
	if x != nil {
		return x.Totals
	}
	return false
}

type UsageTaken struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	Waiting       uint64                 `protobuf:"varint,1,opt,name=waiting,proto3" json:"waiting,omitempty"`
	Lost          uint64                 `protobuf:"varint,2,opt,name=lost,proto3" json:"lost,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *UsageTaken) Reset() {
	*x = UsageTaken{}
	mi := &file_bento_remenv_v1_session_proto_msgTypes[19]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *UsageTaken) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*UsageTaken) ProtoMessage() {}

func (x *UsageTaken) ProtoReflect() protoreflect.Message {
	mi := &file_bento_remenv_v1_session_proto_msgTypes[19]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*UsageTaken) Descriptor() ([]byte, []int) {
	return file_bento_remenv_v1_session_proto_rawDescGZIP(), []int{19}
}

func (x *UsageTaken) GetWaiting() uint64 {
	if x != nil {
		return x.Waiting
	}
	return 0
}

func (x *UsageTaken) GetLost() uint64 {
	if x != nil {
		return x.Lost
	}
	return 0
}

type UsageReport struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	Seq           uint64                 `protobuf:"varint,1,opt,name=seq,proto3" json:"seq,omitempty"`
	TerminalId    string                 `protobuf:"bytes,2,opt,name=terminal_id,json=terminalId,proto3" json:"terminal_id,omitempty"`
	Account       string                 `protobuf:"bytes,3,opt,name=account,proto3" json:"account,omitempty"`
	Model         string                 `protobuf:"bytes,4,opt,name=model,proto3" json:"model,omitempty"`
	Input         int64                  `protobuf:"varint,5,opt,name=input,proto3" json:"input,omitempty"`
	Output        int64                  `protobuf:"varint,6,opt,name=output,proto3" json:"output,omitempty"`
	CacheRead     int64                  `protobuf:"varint,7,opt,name=cache_read,json=cacheRead,proto3" json:"cache_read,omitempty"`
	CacheWrite    int64                  `protobuf:"varint,8,opt,name=cache_write,json=cacheWrite,proto3" json:"cache_write,omitempty"`
	Failed        bool                   `protobuf:"varint,9,opt,name=failed,proto3" json:"failed,omitempty"`
	Unread        bool                   `protobuf:"varint,10,opt,name=unread,proto3" json:"unread,omitempty"`
	At            *timestamppb.Timestamp `protobuf:"bytes,11,opt,name=at,proto3" json:"at,omitempty"`
	Limits        []*UsageLimitRead      `protobuf:"bytes,12,rep,name=limits,proto3" json:"limits,omitempty"`
	Lost          uint64                 `protobuf:"varint,13,opt,name=lost,proto3" json:"lost,omitempty"`
	Answers       uint32                 `protobuf:"varint,14,opt,name=answers,proto3" json:"answers,omitempty"`
	FailedAnswers uint32                 `protobuf:"varint,15,opt,name=failed_answers,json=failedAnswers,proto3" json:"failed_answers,omitempty"`
	Org           string                 `protobuf:"bytes,16,opt,name=org,proto3" json:"org,omitempty"`
	Refused       bool                   `protobuf:"varint,17,opt,name=refused,proto3" json:"refused,omitempty"`
	Cost          float64                `protobuf:"fixed64,18,opt,name=cost,proto3" json:"cost,omitempty"`
	Hold          HoldWord               `protobuf:"varint,19,opt,name=hold,proto3,enum=bento.remenv.v1.HoldWord" json:"hold,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *UsageReport) Reset() {
	*x = UsageReport{}
	mi := &file_bento_remenv_v1_session_proto_msgTypes[20]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *UsageReport) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*UsageReport) ProtoMessage() {}

func (x *UsageReport) ProtoReflect() protoreflect.Message {
	mi := &file_bento_remenv_v1_session_proto_msgTypes[20]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*UsageReport) Descriptor() ([]byte, []int) {
	return file_bento_remenv_v1_session_proto_rawDescGZIP(), []int{20}
}

func (x *UsageReport) GetSeq() uint64 {
	if x != nil {
		return x.Seq
	}
	return 0
}

func (x *UsageReport) GetTerminalId() string {
	if x != nil {
		return x.TerminalId
	}
	return ""
}

func (x *UsageReport) GetAccount() string {
	if x != nil {
		return x.Account
	}
	return ""
}

func (x *UsageReport) GetModel() string {
	if x != nil {
		return x.Model
	}
	return ""
}

func (x *UsageReport) GetInput() int64 {
	if x != nil {
		return x.Input
	}
	return 0
}

func (x *UsageReport) GetOutput() int64 {
	if x != nil {
		return x.Output
	}
	return 0
}

func (x *UsageReport) GetCacheRead() int64 {
	if x != nil {
		return x.CacheRead
	}
	return 0
}

func (x *UsageReport) GetCacheWrite() int64 {
	if x != nil {
		return x.CacheWrite
	}
	return 0
}

func (x *UsageReport) GetFailed() bool {
	if x != nil {
		return x.Failed
	}
	return false
}

func (x *UsageReport) GetUnread() bool {
	if x != nil {
		return x.Unread
	}
	return false
}

func (x *UsageReport) GetAt() *timestamppb.Timestamp {
	if x != nil {
		return x.At
	}
	return nil
}

func (x *UsageReport) GetLimits() []*UsageLimitRead {
	if x != nil {
		return x.Limits
	}
	return nil
}

func (x *UsageReport) GetLost() uint64 {
	if x != nil {
		return x.Lost
	}
	return 0
}

func (x *UsageReport) GetAnswers() uint32 {
	if x != nil {
		return x.Answers
	}
	return 0
}

func (x *UsageReport) GetFailedAnswers() uint32 {
	if x != nil {
		return x.FailedAnswers
	}
	return 0
}

func (x *UsageReport) GetOrg() string {
	if x != nil {
		return x.Org
	}
	return ""
}

func (x *UsageReport) GetRefused() bool {
	if x != nil {
		return x.Refused
	}
	return false
}

func (x *UsageReport) GetCost() float64 {
	if x != nil {
		return x.Cost
	}
	return 0
}

func (x *UsageReport) GetHold() HoldWord {
	if x != nil {
		return x.Hold
	}
	return HoldWord_HOLD_WORD_UNSPECIFIED
}

type UsageLimitRead struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	Kind          string                 `protobuf:"bytes,1,opt,name=kind,proto3" json:"kind,omitempty"`
	Scope         string                 `protobuf:"bytes,2,opt,name=scope,proto3" json:"scope,omitempty"`
	Percent       float64                `protobuf:"fixed64,3,opt,name=percent,proto3" json:"percent,omitempty"`
	ResetsAt      *timestamppb.Timestamp `protobuf:"bytes,4,opt,name=resets_at,json=resetsAt,proto3" json:"resets_at,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *UsageLimitRead) Reset() {
	*x = UsageLimitRead{}
	mi := &file_bento_remenv_v1_session_proto_msgTypes[21]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *UsageLimitRead) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*UsageLimitRead) ProtoMessage() {}

func (x *UsageLimitRead) ProtoReflect() protoreflect.Message {
	mi := &file_bento_remenv_v1_session_proto_msgTypes[21]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*UsageLimitRead) Descriptor() ([]byte, []int) {
	return file_bento_remenv_v1_session_proto_rawDescGZIP(), []int{21}
}

func (x *UsageLimitRead) GetKind() string {
	if x != nil {
		return x.Kind
	}
	return ""
}

func (x *UsageLimitRead) GetScope() string {
	if x != nil {
		return x.Scope
	}
	return ""
}

func (x *UsageLimitRead) GetPercent() float64 {
	if x != nil {
		return x.Percent
	}
	return 0
}

func (x *UsageLimitRead) GetResetsAt() *timestamppb.Timestamp {
	if x != nil {
		return x.ResetsAt
	}
	return nil
}

type Allowance struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	Device        *Device                `protobuf:"bytes,1,opt,name=device,proto3" json:"device,omitempty"`
	TerminalId    string                 `protobuf:"bytes,2,opt,name=terminal_id,json=terminalId,proto3" json:"terminal_id,omitempty"`
	Held          bool                   `protobuf:"varint,3,opt,name=held,proto3" json:"held,omitempty"`
	Sentence      string                 `protobuf:"bytes,4,opt,name=sentence,proto3" json:"sentence,omitempty"`
	Limitless     bool                   `protobuf:"varint,5,opt,name=limitless,proto3" json:"limitless,omitempty"`
	Left          float64                `protobuf:"fixed64,6,opt,name=left,proto3" json:"left,omitempty"`
	AtLimit       string                 `protobuf:"bytes,7,opt,name=at_limit,json=atLimit,proto3" json:"at_limit,omitempty"`
	Ended         string                 `protobuf:"bytes,8,opt,name=ended,proto3" json:"ended,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *Allowance) Reset() {
	*x = Allowance{}
	mi := &file_bento_remenv_v1_session_proto_msgTypes[22]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *Allowance) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*Allowance) ProtoMessage() {}

func (x *Allowance) ProtoReflect() protoreflect.Message {
	mi := &file_bento_remenv_v1_session_proto_msgTypes[22]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*Allowance) Descriptor() ([]byte, []int) {
	return file_bento_remenv_v1_session_proto_rawDescGZIP(), []int{22}
}

func (x *Allowance) GetDevice() *Device {
	if x != nil {
		return x.Device
	}
	return nil
}

func (x *Allowance) GetTerminalId() string {
	if x != nil {
		return x.TerminalId
	}
	return ""
}

func (x *Allowance) GetHeld() bool {
	if x != nil {
		return x.Held
	}
	return false
}

func (x *Allowance) GetSentence() string {
	if x != nil {
		return x.Sentence
	}
	return ""
}

func (x *Allowance) GetLimitless() bool {
	if x != nil {
		return x.Limitless
	}
	return false
}

func (x *Allowance) GetLeft() float64 {
	if x != nil {
		return x.Left
	}
	return 0
}

func (x *Allowance) GetAtLimit() string {
	if x != nil {
		return x.AtLimit
	}
	return ""
}

func (x *Allowance) GetEnded() string {
	if x != nil {
		return x.Ended
	}
	return ""
}

type AllowanceSet struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	Left          float64                `protobuf:"fixed64,1,opt,name=left,proto3" json:"left,omitempty"`
	Held          bool                   `protobuf:"varint,2,opt,name=held,proto3" json:"held,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *AllowanceSet) Reset() {
	*x = AllowanceSet{}
	mi := &file_bento_remenv_v1_session_proto_msgTypes[23]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *AllowanceSet) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*AllowanceSet) ProtoMessage() {}

func (x *AllowanceSet) ProtoReflect() protoreflect.Message {
	mi := &file_bento_remenv_v1_session_proto_msgTypes[23]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*AllowanceSet) Descriptor() ([]byte, []int) {
	return file_bento_remenv_v1_session_proto_rawDescGZIP(), []int{23}
}

func (x *AllowanceSet) GetLeft() float64 {
	if x != nil {
		return x.Left
	}
	return 0
}

func (x *AllowanceSet) GetHeld() bool {
	if x != nil {
		return x.Held
	}
	return false
}

type TakenBackRequest struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *TakenBackRequest) Reset() {
	*x = TakenBackRequest{}
	mi := &file_bento_remenv_v1_session_proto_msgTypes[24]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *TakenBackRequest) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*TakenBackRequest) ProtoMessage() {}

func (x *TakenBackRequest) ProtoReflect() protoreflect.Message {
	mi := &file_bento_remenv_v1_session_proto_msgTypes[24]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*TakenBackRequest) Descriptor() ([]byte, []int) {
	return file_bento_remenv_v1_session_proto_rawDescGZIP(), []int{24}
}

type TakenBack struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	Devices       []*Device              `protobuf:"bytes,1,rep,name=devices,proto3" json:"devices,omitempty"`
	NotEnded      uint32                 `protobuf:"varint,2,opt,name=not_ended,json=notEnded,proto3" json:"not_ended,omitempty"`
	By            []*Device              `protobuf:"bytes,3,rep,name=by,proto3" json:"by,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *TakenBack) Reset() {
	*x = TakenBack{}
	mi := &file_bento_remenv_v1_session_proto_msgTypes[25]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *TakenBack) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*TakenBack) ProtoMessage() {}

func (x *TakenBack) ProtoReflect() protoreflect.Message {
	mi := &file_bento_remenv_v1_session_proto_msgTypes[25]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*TakenBack) Descriptor() ([]byte, []int) {
	return file_bento_remenv_v1_session_proto_rawDescGZIP(), []int{25}
}

func (x *TakenBack) GetDevices() []*Device {
	if x != nil {
		return x.Devices
	}
	return nil
}

func (x *TakenBack) GetNotEnded() uint32 {
	if x != nil {
		return x.NotEnded
	}
	return 0
}

func (x *TakenBack) GetBy() []*Device {
	if x != nil {
		return x.By
	}
	return nil
}

type KeyRenewed struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	Account       string                 `protobuf:"bytes,1,opt,name=account,proto3" json:"account,omitempty"`
	AccessToken   string                 `protobuf:"bytes,2,opt,name=access_token,json=accessToken,proto3" json:"access_token,omitempty"`
	RefreshToken  string                 `protobuf:"bytes,3,opt,name=refresh_token,json=refreshToken,proto3" json:"refresh_token,omitempty"`
	IdToken       string                 `protobuf:"bytes,4,opt,name=id_token,json=idToken,proto3" json:"id_token,omitempty"`
	LastRefresh   *timestamppb.Timestamp `protobuf:"bytes,5,opt,name=last_refresh,json=lastRefresh,proto3" json:"last_refresh,omitempty"`
	Gone          bool                   `protobuf:"varint,6,opt,name=gone,proto3" json:"gone,omitempty"`
	Expires       *timestamppb.Timestamp `protobuf:"bytes,7,opt,name=expires,proto3" json:"expires,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *KeyRenewed) Reset() {
	*x = KeyRenewed{}
	mi := &file_bento_remenv_v1_session_proto_msgTypes[26]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *KeyRenewed) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*KeyRenewed) ProtoMessage() {}

func (x *KeyRenewed) ProtoReflect() protoreflect.Message {
	mi := &file_bento_remenv_v1_session_proto_msgTypes[26]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*KeyRenewed) Descriptor() ([]byte, []int) {
	return file_bento_remenv_v1_session_proto_rawDescGZIP(), []int{26}
}

func (x *KeyRenewed) GetAccount() string {
	if x != nil {
		return x.Account
	}
	return ""
}

func (x *KeyRenewed) GetAccessToken() string {
	if x != nil {
		return x.AccessToken
	}
	return ""
}

func (x *KeyRenewed) GetRefreshToken() string {
	if x != nil {
		return x.RefreshToken
	}
	return ""
}

func (x *KeyRenewed) GetIdToken() string {
	if x != nil {
		return x.IdToken
	}
	return ""
}

func (x *KeyRenewed) GetLastRefresh() *timestamppb.Timestamp {
	if x != nil {
		return x.LastRefresh
	}
	return nil
}

func (x *KeyRenewed) GetGone() bool {
	if x != nil {
		return x.Gone
	}
	return false
}

func (x *KeyRenewed) GetExpires() *timestamppb.Timestamp {
	if x != nil {
		return x.Expires
	}
	return nil
}

type PutKeyRequest struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	Device        *Device                `protobuf:"bytes,1,opt,name=device,proto3" json:"device,omitempty"`
	Account       string                 `protobuf:"bytes,2,opt,name=account,proto3" json:"account,omitempty"`
	Kind          string                 `protobuf:"bytes,3,opt,name=kind,proto3" json:"kind,omitempty"`
	Key           string                 `protobuf:"bytes,4,opt,name=key,proto3" json:"key,omitempty"`
	GatewayUrl    string                 `protobuf:"bytes,5,opt,name=gateway_url,json=gatewayUrl,proto3" json:"gateway_url,omitempty"`
	Agent         string                 `protobuf:"bytes,6,opt,name=agent,proto3" json:"agent,omitempty"`
	RefreshToken  string                 `protobuf:"bytes,7,opt,name=refresh_token,json=refreshToken,proto3" json:"refresh_token,omitempty"`
	IdToken       string                 `protobuf:"bytes,8,opt,name=id_token,json=idToken,proto3" json:"id_token,omitempty"`
	AccountId     string                 `protobuf:"bytes,9,opt,name=account_id,json=accountId,proto3" json:"account_id,omitempty"`
	LastRefresh   *timestamppb.Timestamp `protobuf:"bytes,10,opt,name=last_refresh,json=lastRefresh,proto3" json:"last_refresh,omitempty"`
	Expires       *timestamppb.Timestamp `protobuf:"bytes,11,opt,name=expires,proto3" json:"expires,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *PutKeyRequest) Reset() {
	*x = PutKeyRequest{}
	mi := &file_bento_remenv_v1_session_proto_msgTypes[27]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *PutKeyRequest) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*PutKeyRequest) ProtoMessage() {}

func (x *PutKeyRequest) ProtoReflect() protoreflect.Message {
	mi := &file_bento_remenv_v1_session_proto_msgTypes[27]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*PutKeyRequest) Descriptor() ([]byte, []int) {
	return file_bento_remenv_v1_session_proto_rawDescGZIP(), []int{27}
}

func (x *PutKeyRequest) GetDevice() *Device {
	if x != nil {
		return x.Device
	}
	return nil
}

func (x *PutKeyRequest) GetAccount() string {
	if x != nil {
		return x.Account
	}
	return ""
}

func (x *PutKeyRequest) GetKind() string {
	if x != nil {
		return x.Kind
	}
	return ""
}

func (x *PutKeyRequest) GetKey() string {
	if x != nil {
		return x.Key
	}
	return ""
}

func (x *PutKeyRequest) GetGatewayUrl() string {
	if x != nil {
		return x.GatewayUrl
	}
	return ""
}

func (x *PutKeyRequest) GetAgent() string {
	if x != nil {
		return x.Agent
	}
	return ""
}

func (x *PutKeyRequest) GetRefreshToken() string {
	if x != nil {
		return x.RefreshToken
	}
	return ""
}

func (x *PutKeyRequest) GetIdToken() string {
	if x != nil {
		return x.IdToken
	}
	return ""
}

func (x *PutKeyRequest) GetAccountId() string {
	if x != nil {
		return x.AccountId
	}
	return ""
}

func (x *PutKeyRequest) GetLastRefresh() *timestamppb.Timestamp {
	if x != nil {
		return x.LastRefresh
	}
	return nil
}

func (x *PutKeyRequest) GetExpires() *timestamppb.Timestamp {
	if x != nil {
		return x.Expires
	}
	return nil
}

type KeyRequest struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	Device        *Device                `protobuf:"bytes,1,opt,name=device,proto3" json:"device,omitempty"`
	Account       string                 `protobuf:"bytes,2,opt,name=account,proto3" json:"account,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *KeyRequest) Reset() {
	*x = KeyRequest{}
	mi := &file_bento_remenv_v1_session_proto_msgTypes[28]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *KeyRequest) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*KeyRequest) ProtoMessage() {}

func (x *KeyRequest) ProtoReflect() protoreflect.Message {
	mi := &file_bento_remenv_v1_session_proto_msgTypes[28]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*KeyRequest) Descriptor() ([]byte, []int) {
	return file_bento_remenv_v1_session_proto_rawDescGZIP(), []int{28}
}

func (x *KeyRequest) GetDevice() *Device {
	if x != nil {
		return x.Device
	}
	return nil
}

func (x *KeyRequest) GetAccount() string {
	if x != nil {
		return x.Account
	}
	return ""
}

type KeysHeld struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	Accounts      []string               `protobuf:"bytes,1,rep,name=accounts,proto3" json:"accounts,omitempty"`
	Revoked       bool                   `protobuf:"varint,2,opt,name=revoked,proto3" json:"revoked,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *KeysHeld) Reset() {
	*x = KeysHeld{}
	mi := &file_bento_remenv_v1_session_proto_msgTypes[29]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *KeysHeld) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*KeysHeld) ProtoMessage() {}

func (x *KeysHeld) ProtoReflect() protoreflect.Message {
	mi := &file_bento_remenv_v1_session_proto_msgTypes[29]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*KeysHeld) Descriptor() ([]byte, []int) {
	return file_bento_remenv_v1_session_proto_rawDescGZIP(), []int{29}
}

func (x *KeysHeld) GetAccounts() []string {
	if x != nil {
		return x.Accounts
	}
	return nil
}

func (x *KeysHeld) GetRevoked() bool {
	if x != nil {
		return x.Revoked
	}
	return false
}

type PutTokenRequest struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	Token         string                 `protobuf:"bytes,1,opt,name=token,proto3" json:"token,omitempty"`
	Until         *timestamppb.Timestamp `protobuf:"bytes,2,opt,name=until,proto3" json:"until,omitempty"`
	Device        *Device                `protobuf:"bytes,3,opt,name=device,proto3" json:"device,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *PutTokenRequest) Reset() {
	*x = PutTokenRequest{}
	mi := &file_bento_remenv_v1_session_proto_msgTypes[30]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *PutTokenRequest) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*PutTokenRequest) ProtoMessage() {}

func (x *PutTokenRequest) ProtoReflect() protoreflect.Message {
	mi := &file_bento_remenv_v1_session_proto_msgTypes[30]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*PutTokenRequest) Descriptor() ([]byte, []int) {
	return file_bento_remenv_v1_session_proto_rawDescGZIP(), []int{30}
}

func (x *PutTokenRequest) GetToken() string {
	if x != nil {
		return x.Token
	}
	return ""
}

func (x *PutTokenRequest) GetUntil() *timestamppb.Timestamp {
	if x != nil {
		return x.Until
	}
	return nil
}

func (x *PutTokenRequest) GetDevice() *Device {
	if x != nil {
		return x.Device
	}
	return nil
}

type TokenStateRequest struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	Device        *Device                `protobuf:"bytes,1,opt,name=device,proto3" json:"device,omitempty"`
	By            *Device                `protobuf:"bytes,2,opt,name=by,proto3" json:"by,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *TokenStateRequest) Reset() {
	*x = TokenStateRequest{}
	mi := &file_bento_remenv_v1_session_proto_msgTypes[31]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *TokenStateRequest) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*TokenStateRequest) ProtoMessage() {}

func (x *TokenStateRequest) ProtoReflect() protoreflect.Message {
	mi := &file_bento_remenv_v1_session_proto_msgTypes[31]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*TokenStateRequest) Descriptor() ([]byte, []int) {
	return file_bento_remenv_v1_session_proto_rawDescGZIP(), []int{31}
}

func (x *TokenStateRequest) GetDevice() *Device {
	if x != nil {
		return x.Device
	}
	return nil
}

func (x *TokenStateRequest) GetBy() *Device {
	if x != nil {
		return x.By
	}
	return nil
}

type TokenState struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	Held          bool                   `protobuf:"varint,1,opt,name=held,proto3" json:"held,omitempty"`
	Until         *timestamppb.Timestamp `protobuf:"bytes,2,opt,name=until,proto3" json:"until,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *TokenState) Reset() {
	*x = TokenState{}
	mi := &file_bento_remenv_v1_session_proto_msgTypes[32]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *TokenState) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*TokenState) ProtoMessage() {}

func (x *TokenState) ProtoReflect() protoreflect.Message {
	mi := &file_bento_remenv_v1_session_proto_msgTypes[32]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*TokenState) Descriptor() ([]byte, []int) {
	return file_bento_remenv_v1_session_proto_rawDescGZIP(), []int{32}
}

func (x *TokenState) GetHeld() bool {
	if x != nil {
		return x.Held
	}
	return false
}

func (x *TokenState) GetUntil() *timestamppb.Timestamp {
	if x != nil {
		return x.Until
	}
	return nil
}

type DiskUseRequest struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	Docker        string                 `protobuf:"bytes,1,opt,name=docker,proto3" json:"docker,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *DiskUseRequest) Reset() {
	*x = DiskUseRequest{}
	mi := &file_bento_remenv_v1_session_proto_msgTypes[33]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *DiskUseRequest) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*DiskUseRequest) ProtoMessage() {}

func (x *DiskUseRequest) ProtoReflect() protoreflect.Message {
	mi := &file_bento_remenv_v1_session_proto_msgTypes[33]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*DiskUseRequest) Descriptor() ([]byte, []int) {
	return file_bento_remenv_v1_session_proto_rawDescGZIP(), []int{33}
}

func (x *DiskUseRequest) GetDocker() string {
	if x != nil {
		return x.Docker
	}
	return ""
}

type DiskUseReply struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	Images        int64                  `protobuf:"varint,1,opt,name=images,proto3" json:"images,omitempty"`
	BuildCache    int64                  `protobuf:"varint,2,opt,name=build_cache,json=buildCache,proto3" json:"build_cache,omitempty"`
	Reclaimable   int64                  `protobuf:"varint,3,opt,name=reclaimable,proto3" json:"reclaimable,omitempty"`
	Free          int64                  `protobuf:"varint,4,opt,name=free,proto3" json:"free,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *DiskUseReply) Reset() {
	*x = DiskUseReply{}
	mi := &file_bento_remenv_v1_session_proto_msgTypes[34]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *DiskUseReply) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*DiskUseReply) ProtoMessage() {}

func (x *DiskUseReply) ProtoReflect() protoreflect.Message {
	mi := &file_bento_remenv_v1_session_proto_msgTypes[34]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*DiskUseReply) Descriptor() ([]byte, []int) {
	return file_bento_remenv_v1_session_proto_rawDescGZIP(), []int{34}
}

func (x *DiskUseReply) GetImages() int64 {
	if x != nil {
		return x.Images
	}
	return 0
}

func (x *DiskUseReply) GetBuildCache() int64 {
	if x != nil {
		return x.BuildCache
	}
	return 0
}

func (x *DiskUseReply) GetReclaimable() int64 {
	if x != nil {
		return x.Reclaimable
	}
	return 0
}

func (x *DiskUseReply) GetFree() int64 {
	if x != nil {
		return x.Free
	}
	return 0
}

type ComposeRequest struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	Dir           string                 `protobuf:"bytes,1,opt,name=dir,proto3" json:"dir,omitempty"`
	Docker        string                 `protobuf:"bytes,2,opt,name=docker,proto3" json:"docker,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *ComposeRequest) Reset() {
	*x = ComposeRequest{}
	mi := &file_bento_remenv_v1_session_proto_msgTypes[35]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *ComposeRequest) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*ComposeRequest) ProtoMessage() {}

func (x *ComposeRequest) ProtoReflect() protoreflect.Message {
	mi := &file_bento_remenv_v1_session_proto_msgTypes[35]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*ComposeRequest) Descriptor() ([]byte, []int) {
	return file_bento_remenv_v1_session_proto_rawDescGZIP(), []int{35}
}

func (x *ComposeRequest) GetDir() string {
	if x != nil {
		return x.Dir
	}
	return ""
}

func (x *ComposeRequest) GetDocker() string {
	if x != nil {
		return x.Docker
	}
	return ""
}

type ComposeListRequest struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	Docker        string                 `protobuf:"bytes,1,opt,name=docker,proto3" json:"docker,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *ComposeListRequest) Reset() {
	*x = ComposeListRequest{}
	mi := &file_bento_remenv_v1_session_proto_msgTypes[36]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *ComposeListRequest) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*ComposeListRequest) ProtoMessage() {}

func (x *ComposeListRequest) ProtoReflect() protoreflect.Message {
	mi := &file_bento_remenv_v1_session_proto_msgTypes[36]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*ComposeListRequest) Descriptor() ([]byte, []int) {
	return file_bento_remenv_v1_session_proto_rawDescGZIP(), []int{36}
}

func (x *ComposeListRequest) GetDocker() string {
	if x != nil {
		return x.Docker
	}
	return ""
}

type ComposeContainer struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	Id            string                 `protobuf:"bytes,1,opt,name=id,proto3" json:"id,omitempty"`
	Name          string                 `protobuf:"bytes,2,opt,name=name,proto3" json:"name,omitempty"`
	Service       string                 `protobuf:"bytes,3,opt,name=service,proto3" json:"service,omitempty"`
	Project       string                 `protobuf:"bytes,4,opt,name=project,proto3" json:"project,omitempty"`
	State         string                 `protobuf:"bytes,5,opt,name=state,proto3" json:"state,omitempty"`
	Health        string                 `protobuf:"bytes,6,opt,name=health,proto3" json:"health,omitempty"`
	ExitCode      int32                  `protobuf:"varint,7,opt,name=exit_code,json=exitCode,proto3" json:"exit_code,omitempty"`
	Status        string                 `protobuf:"bytes,8,opt,name=status,proto3" json:"status,omitempty"`
	Ports         string                 `protobuf:"bytes,9,opt,name=ports,proto3" json:"ports,omitempty"`
	Image         string                 `protobuf:"bytes,10,opt,name=image,proto3" json:"image,omitempty"`
	ConfigFiles   []string               `protobuf:"bytes,11,rep,name=config_files,json=configFiles,proto3" json:"config_files,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *ComposeContainer) Reset() {
	*x = ComposeContainer{}
	mi := &file_bento_remenv_v1_session_proto_msgTypes[37]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *ComposeContainer) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*ComposeContainer) ProtoMessage() {}

func (x *ComposeContainer) ProtoReflect() protoreflect.Message {
	mi := &file_bento_remenv_v1_session_proto_msgTypes[37]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*ComposeContainer) Descriptor() ([]byte, []int) {
	return file_bento_remenv_v1_session_proto_rawDescGZIP(), []int{37}
}

func (x *ComposeContainer) GetId() string {
	if x != nil {
		return x.Id
	}
	return ""
}

func (x *ComposeContainer) GetName() string {
	if x != nil {
		return x.Name
	}
	return ""
}

func (x *ComposeContainer) GetService() string {
	if x != nil {
		return x.Service
	}
	return ""
}

func (x *ComposeContainer) GetProject() string {
	if x != nil {
		return x.Project
	}
	return ""
}

func (x *ComposeContainer) GetState() string {
	if x != nil {
		return x.State
	}
	return ""
}

func (x *ComposeContainer) GetHealth() string {
	if x != nil {
		return x.Health
	}
	return ""
}

func (x *ComposeContainer) GetExitCode() int32 {
	if x != nil {
		return x.ExitCode
	}
	return 0
}

func (x *ComposeContainer) GetStatus() string {
	if x != nil {
		return x.Status
	}
	return ""
}

func (x *ComposeContainer) GetPorts() string {
	if x != nil {
		return x.Ports
	}
	return ""
}

func (x *ComposeContainer) GetImage() string {
	if x != nil {
		return x.Image
	}
	return ""
}

func (x *ComposeContainer) GetConfigFiles() []string {
	if x != nil {
		return x.ConfigFiles
	}
	return nil
}

type ComposeListReply struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	Containers    []*ComposeContainer    `protobuf:"bytes,1,rep,name=containers,proto3" json:"containers,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *ComposeListReply) Reset() {
	*x = ComposeListReply{}
	mi := &file_bento_remenv_v1_session_proto_msgTypes[38]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *ComposeListReply) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*ComposeListReply) ProtoMessage() {}

func (x *ComposeListReply) ProtoReflect() protoreflect.Message {
	mi := &file_bento_remenv_v1_session_proto_msgTypes[38]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*ComposeListReply) Descriptor() ([]byte, []int) {
	return file_bento_remenv_v1_session_proto_rawDescGZIP(), []int{38}
}

func (x *ComposeListReply) GetContainers() []*ComposeContainer {
	if x != nil {
		return x.Containers
	}
	return nil
}

type ComposeRunRequest struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	Dir           string                 `protobuf:"bytes,1,opt,name=dir,proto3" json:"dir,omitempty"`
	Args          []string               `protobuf:"bytes,2,rep,name=args,proto3" json:"args,omitempty"`
	Docker        string                 `protobuf:"bytes,3,opt,name=docker,proto3" json:"docker,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *ComposeRunRequest) Reset() {
	*x = ComposeRunRequest{}
	mi := &file_bento_remenv_v1_session_proto_msgTypes[39]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *ComposeRunRequest) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*ComposeRunRequest) ProtoMessage() {}

func (x *ComposeRunRequest) ProtoReflect() protoreflect.Message {
	mi := &file_bento_remenv_v1_session_proto_msgTypes[39]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*ComposeRunRequest) Descriptor() ([]byte, []int) {
	return file_bento_remenv_v1_session_proto_rawDescGZIP(), []int{39}
}

func (x *ComposeRunRequest) GetDir() string {
	if x != nil {
		return x.Dir
	}
	return ""
}

func (x *ComposeRunRequest) GetArgs() []string {
	if x != nil {
		return x.Args
	}
	return nil
}

func (x *ComposeRunRequest) GetDocker() string {
	if x != nil {
		return x.Docker
	}
	return ""
}

type ComposeRunLine struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	Line          string                 `protobuf:"bytes,1,opt,name=line,proto3" json:"line,omitempty"`
	Done          bool                   `protobuf:"varint,2,opt,name=done,proto3" json:"done,omitempty"`
	Error         string                 `protobuf:"bytes,3,opt,name=error,proto3" json:"error,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *ComposeRunLine) Reset() {
	*x = ComposeRunLine{}
	mi := &file_bento_remenv_v1_session_proto_msgTypes[40]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *ComposeRunLine) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*ComposeRunLine) ProtoMessage() {}

func (x *ComposeRunLine) ProtoReflect() protoreflect.Message {
	mi := &file_bento_remenv_v1_session_proto_msgTypes[40]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*ComposeRunLine) Descriptor() ([]byte, []int) {
	return file_bento_remenv_v1_session_proto_rawDescGZIP(), []int{40}
}

func (x *ComposeRunLine) GetLine() string {
	if x != nil {
		return x.Line
	}
	return ""
}

func (x *ComposeRunLine) GetDone() bool {
	if x != nil {
		return x.Done
	}
	return false
}

func (x *ComposeRunLine) GetError() string {
	if x != nil {
		return x.Error
	}
	return ""
}

type ComposeReply struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	Services      []string               `protobuf:"bytes,1,rep,name=services,proto3" json:"services,omitempty"`
	Volumes       []string               `protobuf:"bytes,2,rep,name=volumes,proto3" json:"volumes,omitempty"`
	Projects      []string               `protobuf:"bytes,3,rep,name=projects,proto3" json:"projects,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *ComposeReply) Reset() {
	*x = ComposeReply{}
	mi := &file_bento_remenv_v1_session_proto_msgTypes[41]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *ComposeReply) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*ComposeReply) ProtoMessage() {}

func (x *ComposeReply) ProtoReflect() protoreflect.Message {
	mi := &file_bento_remenv_v1_session_proto_msgTypes[41]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*ComposeReply) Descriptor() ([]byte, []int) {
	return file_bento_remenv_v1_session_proto_rawDescGZIP(), []int{41}
}

func (x *ComposeReply) GetServices() []string {
	if x != nil {
		return x.Services
	}
	return nil
}

func (x *ComposeReply) GetVolumes() []string {
	if x != nil {
		return x.Volumes
	}
	return nil
}

func (x *ComposeReply) GetProjects() []string {
	if x != nil {
		return x.Projects
	}
	return nil
}

type HandOverRequest struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	Program       string                 `protobuf:"bytes,1,opt,name=program,proto3" json:"program,omitempty"`
	Sha256        string                 `protobuf:"bytes,2,opt,name=sha256,proto3" json:"sha256,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *HandOverRequest) Reset() {
	*x = HandOverRequest{}
	mi := &file_bento_remenv_v1_session_proto_msgTypes[42]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *HandOverRequest) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*HandOverRequest) ProtoMessage() {}

func (x *HandOverRequest) ProtoReflect() protoreflect.Message {
	mi := &file_bento_remenv_v1_session_proto_msgTypes[42]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*HandOverRequest) Descriptor() ([]byte, []int) {
	return file_bento_remenv_v1_session_proto_rawDescGZIP(), []int{42}
}

func (x *HandOverRequest) GetProgram() string {
	if x != nil {
		return x.Program
	}
	return ""
}

func (x *HandOverRequest) GetSha256() string {
	if x != nil {
		return x.Sha256
	}
	return ""
}

type HandOverReply struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *HandOverReply) Reset() {
	*x = HandOverReply{}
	mi := &file_bento_remenv_v1_session_proto_msgTypes[43]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *HandOverReply) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*HandOverReply) ProtoMessage() {}

func (x *HandOverReply) ProtoReflect() protoreflect.Message {
	mi := &file_bento_remenv_v1_session_proto_msgTypes[43]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*HandOverReply) Descriptor() ([]byte, []int) {
	return file_bento_remenv_v1_session_proto_rawDescGZIP(), []int{43}
}

var File_bento_remenv_v1_session_proto protoreflect.FileDescriptor

const file_bento_remenv_v1_session_proto_rawDesc = "" +
	"\n" +
	"\x1dbento/remenv/v1/session.proto\x12\x0fbento.remenv.v1\x1a\x1cbento/remenv/v1/common.proto\x1a\x1fgoogle/protobuf/timestamp.proto\"R\n" +
	"\fHelloRequest\x12\x14\n" +
	"\x05major\x18\x01 \x01(\rR\x05major\x12\x14\n" +
	"\x05build\x18\x02 \x01(\tR\x05build\x12\x16\n" +
	"\x06client\x18\x03 \x01(\tR\x06client\"\xae\x02\n" +
	"\n" +
	"HelloReply\x12\x16\n" +
	"\x06majors\x18\x01 \x03(\rR\x06majors\x12\x14\n" +
	"\x05build\x18\x02 \x01(\tR\x05build\x12\"\n" +
	"\fcapabilities\x18\x03 \x03(\tR\fcapabilities\x12\x1d\n" +
	"\n" +
	"install_id\x18\x04 \x01(\tR\tinstallId\x12\x17\n" +
	"\aboot_id\x18\x05 \x01(\tR\x06bootId\x124\n" +
	"\x06server\x18\x06 \x01(\v2\x1c.bento.remenv.v1.ServerBuildR\x06server\x124\n" +
	"\astarted\x18\a \x01(\v2\x1a.google.protobuf.TimestampR\astarted\x12\x10\n" +
	"\x03uid\x18\b \x01(\rR\x03uid\x12\x18\n" +
	"\aaccount\x18\t \x01(\tR\aaccount\"u\n" +
	"\vServerBuild\x12\x1a\n" +
	"\brevision\x18\x01 \x01(\x04R\brevision\x12\x16\n" +
	"\x06sha256\x18\x02 \x01(\tR\x06sha256\x122\n" +
	"\aversion\x18\x03 \x01(\v2\x18.bento.remenv.v1.VersionR\aversion\"K\n" +
	"\aVersion\x12\x14\n" +
	"\x05major\x18\x01 \x01(\rR\x05major\x12\x14\n" +
	"\x05minor\x18\x02 \x01(\rR\x05minor\x12\x14\n" +
	"\x05patch\x18\x03 \x01(\rR\x05patch\"W\n" +
	"\fStatsRequest\x12\x16\n" +
	"\x06docker\x18\x01 \x01(\tR\x06docker\x12/\n" +
	"\x06device\x18\x02 \x01(\v2\x17.bento.remenv.v1.DeviceR\x06device\"\x9b\x03\n" +
	"\vRemEnvStats\x12#\n" +
	"\rserver_memory\x18\x01 \x01(\x04R\fserverMemory\x12\x16\n" +
	"\x06agents\x18\x02 \x01(\rR\x06agents\x12\x12\n" +
	"\x04load\x18\x03 \x01(\x01R\x04load\x12\x14\n" +
	"\x05cores\x18\x04 \x01(\rR\x05cores\x12!\n" +
	"\fmemory_total\x18\x05 \x01(\x04R\vmemoryTotal\x12)\n" +
	"\x10memory_available\x18\x06 \x01(\x04R\x0fmemoryAvailable\x124\n" +
	"\astarted\x18\a \x01(\v2\x1a.google.protobuf.TimestampR\astarted\x12!\n" +
	"\fdocker_bytes\x18\b \x01(\x04R\vdockerBytes\x12\x1b\n" +
	"\tdisk_free\x18\t \x01(\x04R\bdiskFree\x12\x1d\n" +
	"\n" +
	"disk_total\x18\n" +
	" \x01(\x04R\tdiskTotal\x12\x1d\n" +
	"\n" +
	"own_agents\x18\v \x01(\rR\townAgents\x12#\n" +
	"\rother_devices\x18\f \x03(\tR\fotherDevices\"\x12\n" +
	"\x10ListeningRequest\"I\n" +
	"\x0eListeningReply\x127\n" +
	"\tlisteners\x18\x01 \x03(\v2\x19.bento.remenv.v1.ListenerR\tlisteners\"\x80\x01\n" +
	"\bListener\x12\x12\n" +
	"\x04port\x18\x01 \x01(\rR\x04port\x12\x18\n" +
	"\aaddress\x18\x02 \x01(\tR\aaddress\x12\x1a\n" +
	"\bprotocol\x18\x03 \x01(\tR\bprotocol\x12\x18\n" +
	"\aprogram\x18\x04 \x01(\tR\aprogram\x12\x10\n" +
	"\x03uid\x18\x05 \x01(\rR\x03uid\"0\n" +
	"\x14InstallDockerRequest\x12\x18\n" +
	"\aversion\x18\x01 \x01(\tR\aversion\"\x15\n" +
	"\x13RemoveDockerRequest\"W\n" +
	"\fProbeRequest\x12\x10\n" +
	"\x03dir\x18\x01 \x01(\tR\x03dir\x12\x1d\n" +
	"\n" +
	"image_user\x18\x02 \x01(\tR\timageUser\x12\x16\n" +
	"\x06docker\x18\x03 \x01(\tR\x06docker\"\xb1\x01\n" +
	"\tProbeStep\x12\x12\n" +
	"\x04step\x18\x01 \x01(\tR\x04step\x12\x12\n" +
	"\x04text\x18\x02 \x01(\tR\x04text\x12\x0e\n" +
	"\x02ok\x18\x03 \x01(\bR\x02ok\x12\x16\n" +
	"\x06failed\x18\x04 \x01(\tR\x06failed\x12\x1f\n" +
	"\vsandbox_uid\x18\x05 \x01(\rR\n" +
	"sandboxUid\x12\x1a\n" +
	"\bfinished\x18\x06 \x01(\bR\bfinished\x12\x17\n" +
	"\atook_ms\x18\a \x01(\rR\x06tookMs\"\r\n" +
	"\vStopRequest\"\v\n" +
	"\tStopReply\"\xbe\x01\n" +
	"\x13ClaudeSignInRequest\x12\x18\n" +
	"\aaccount\x18\x01 \x01(\tR\aaccount\x12%\n" +
	"\x0eclaude_version\x18\x02 \x01(\tR\rclaudeVersion\x12#\n" +
	"\rclaude_sha256\x18\x03 \x01(\tR\fclaudeSha256\x12\x19\n" +
	"\bsign_out\x18\x04 \x01(\bR\asignOut\x12\x12\n" +
	"\x04cols\x18\x05 \x01(\rR\x04cols\x12\x12\n" +
	"\x04rows\x18\x06 \x01(\rR\x04rows\"4\n" +
	"\x11ClaudeSignInReply\x12\x1f\n" +
	"\vterminal_id\x18\x01 \x01(\tR\n" +
	"terminalId\"Y\n" +
	"\x17ClaudeSignInStatusReply\x12\x16\n" +
	"\x06output\x18\x01 \x01(\fR\x06output\x12\x12\n" +
	"\x04code\x18\x02 \x01(\x05R\x04code\x12\x12\n" +
	"\x04said\x18\x03 \x01(\tR\x04said\"j\n" +
	"\tUsageFrom\x12/\n" +
	"\x06device\x18\x01 \x01(\v2\x17.bento.remenv.v1.DeviceR\x06device\x12\x14\n" +
	"\x05after\x18\x02 \x01(\x04R\x05after\x12\x16\n" +
	"\x06totals\x18\x03 \x01(\bR\x06totals\":\n" +
	"\n" +
	"UsageTaken\x12\x18\n" +
	"\awaiting\x18\x01 \x01(\x04R\awaiting\x12\x12\n" +
	"\x04lost\x18\x02 \x01(\x04R\x04lost\"\xb7\x04\n" +
	"\vUsageReport\x12\x10\n" +
	"\x03seq\x18\x01 \x01(\x04R\x03seq\x12\x1f\n" +
	"\vterminal_id\x18\x02 \x01(\tR\n" +
	"terminalId\x12\x18\n" +
	"\aaccount\x18\x03 \x01(\tR\aaccount\x12\x14\n" +
	"\x05model\x18\x04 \x01(\tR\x05model\x12\x14\n" +
	"\x05input\x18\x05 \x01(\x03R\x05input\x12\x16\n" +
	"\x06output\x18\x06 \x01(\x03R\x06output\x12\x1d\n" +
	"\n" +
	"cache_read\x18\a \x01(\x03R\tcacheRead\x12\x1f\n" +
	"\vcache_write\x18\b \x01(\x03R\n" +
	"cacheWrite\x12\x16\n" +
	"\x06failed\x18\t \x01(\bR\x06failed\x12\x16\n" +
	"\x06unread\x18\n" +
	" \x01(\bR\x06unread\x12*\n" +
	"\x02at\x18\v \x01(\v2\x1a.google.protobuf.TimestampR\x02at\x127\n" +
	"\x06limits\x18\f \x03(\v2\x1f.bento.remenv.v1.UsageLimitReadR\x06limits\x12\x12\n" +
	"\x04lost\x18\r \x01(\x04R\x04lost\x12\x18\n" +
	"\aanswers\x18\x0e \x01(\rR\aanswers\x12%\n" +
	"\x0efailed_answers\x18\x0f \x01(\rR\rfailedAnswers\x12\x10\n" +
	"\x03org\x18\x10 \x01(\tR\x03org\x12\x18\n" +
	"\arefused\x18\x11 \x01(\bR\arefused\x12\x12\n" +
	"\x04cost\x18\x12 \x01(\x01R\x04cost\x12-\n" +
	"\x04hold\x18\x13 \x01(\x0e2\x19.bento.remenv.v1.HoldWordR\x04hold\"\x8d\x01\n" +
	"\x0eUsageLimitRead\x12\x12\n" +
	"\x04kind\x18\x01 \x01(\tR\x04kind\x12\x14\n" +
	"\x05scope\x18\x02 \x01(\tR\x05scope\x12\x18\n" +
	"\apercent\x18\x03 \x01(\x01R\apercent\x127\n" +
	"\tresets_at\x18\x04 \x01(\v2\x1a.google.protobuf.TimestampR\bresetsAt\"\xf0\x01\n" +
	"\tAllowance\x12/\n" +
	"\x06device\x18\x01 \x01(\v2\x17.bento.remenv.v1.DeviceR\x06device\x12\x1f\n" +
	"\vterminal_id\x18\x02 \x01(\tR\n" +
	"terminalId\x12\x12\n" +
	"\x04held\x18\x03 \x01(\bR\x04held\x12\x1a\n" +
	"\bsentence\x18\x04 \x01(\tR\bsentence\x12\x1c\n" +
	"\tlimitless\x18\x05 \x01(\bR\tlimitless\x12\x12\n" +
	"\x04left\x18\x06 \x01(\x01R\x04left\x12\x19\n" +
	"\bat_limit\x18\a \x01(\tR\aatLimit\x12\x14\n" +
	"\x05ended\x18\b \x01(\tR\x05ended\"6\n" +
	"\fAllowanceSet\x12\x12\n" +
	"\x04left\x18\x01 \x01(\x01R\x04left\x12\x12\n" +
	"\x04held\x18\x02 \x01(\bR\x04held\"\x12\n" +
	"\x10TakenBackRequest\"\x84\x01\n" +
	"\tTakenBack\x121\n" +
	"\adevices\x18\x01 \x03(\v2\x17.bento.remenv.v1.DeviceR\adevices\x12\x1b\n" +
	"\tnot_ended\x18\x02 \x01(\rR\bnotEnded\x12'\n" +
	"\x02by\x18\x03 \x03(\v2\x17.bento.remenv.v1.DeviceR\x02by\"\x92\x02\n" +
	"\n" +
	"KeyRenewed\x12\x18\n" +
	"\aaccount\x18\x01 \x01(\tR\aaccount\x12!\n" +
	"\faccess_token\x18\x02 \x01(\tR\vaccessToken\x12#\n" +
	"\rrefresh_token\x18\x03 \x01(\tR\frefreshToken\x12\x19\n" +
	"\bid_token\x18\x04 \x01(\tR\aidToken\x12=\n" +
	"\flast_refresh\x18\x05 \x01(\v2\x1a.google.protobuf.TimestampR\vlastRefresh\x12\x12\n" +
	"\x04gone\x18\x06 \x01(\bR\x04gone\x124\n" +
	"\aexpires\x18\a \x01(\v2\x1a.google.protobuf.TimestampR\aexpires\"\x8b\x03\n" +
	"\rPutKeyRequest\x12/\n" +
	"\x06device\x18\x01 \x01(\v2\x17.bento.remenv.v1.DeviceR\x06device\x12\x18\n" +
	"\aaccount\x18\x02 \x01(\tR\aaccount\x12\x12\n" +
	"\x04kind\x18\x03 \x01(\tR\x04kind\x12\x10\n" +
	"\x03key\x18\x04 \x01(\tR\x03key\x12\x1f\n" +
	"\vgateway_url\x18\x05 \x01(\tR\n" +
	"gatewayUrl\x12\x14\n" +
	"\x05agent\x18\x06 \x01(\tR\x05agent\x12#\n" +
	"\rrefresh_token\x18\a \x01(\tR\frefreshToken\x12\x19\n" +
	"\bid_token\x18\b \x01(\tR\aidToken\x12\x1d\n" +
	"\n" +
	"account_id\x18\t \x01(\tR\taccountId\x12=\n" +
	"\flast_refresh\x18\n" +
	" \x01(\v2\x1a.google.protobuf.TimestampR\vlastRefresh\x124\n" +
	"\aexpires\x18\v \x01(\v2\x1a.google.protobuf.TimestampR\aexpires\"W\n" +
	"\n" +
	"KeyRequest\x12/\n" +
	"\x06device\x18\x01 \x01(\v2\x17.bento.remenv.v1.DeviceR\x06device\x12\x18\n" +
	"\aaccount\x18\x02 \x01(\tR\aaccount\"@\n" +
	"\bKeysHeld\x12\x1a\n" +
	"\baccounts\x18\x01 \x03(\tR\baccounts\x12\x18\n" +
	"\arevoked\x18\x02 \x01(\bR\arevoked\"\x8a\x01\n" +
	"\x0fPutTokenRequest\x12\x14\n" +
	"\x05token\x18\x01 \x01(\tR\x05token\x120\n" +
	"\x05until\x18\x02 \x01(\v2\x1a.google.protobuf.TimestampR\x05until\x12/\n" +
	"\x06device\x18\x03 \x01(\v2\x17.bento.remenv.v1.DeviceR\x06device\"m\n" +
	"\x11TokenStateRequest\x12/\n" +
	"\x06device\x18\x01 \x01(\v2\x17.bento.remenv.v1.DeviceR\x06device\x12'\n" +
	"\x02by\x18\x02 \x01(\v2\x17.bento.remenv.v1.DeviceR\x02by\"R\n" +
	"\n" +
	"TokenState\x12\x12\n" +
	"\x04held\x18\x01 \x01(\bR\x04held\x120\n" +
	"\x05until\x18\x02 \x01(\v2\x1a.google.protobuf.TimestampR\x05until\"(\n" +
	"\x0eDiskUseRequest\x12\x16\n" +
	"\x06docker\x18\x01 \x01(\tR\x06docker\"}\n" +
	"\fDiskUseReply\x12\x16\n" +
	"\x06images\x18\x01 \x01(\x03R\x06images\x12\x1f\n" +
	"\vbuild_cache\x18\x02 \x01(\x03R\n" +
	"buildCache\x12 \n" +
	"\vreclaimable\x18\x03 \x01(\x03R\vreclaimable\x12\x12\n" +
	"\x04free\x18\x04 \x01(\x03R\x04free\":\n" +
	"\x0eComposeRequest\x12\x10\n" +
	"\x03dir\x18\x01 \x01(\tR\x03dir\x12\x16\n" +
	"\x06docker\x18\x02 \x01(\tR\x06docker\",\n" +
	"\x12ComposeListRequest\x12\x16\n" +
	"\x06docker\x18\x01 \x01(\tR\x06docker\"\x9c\x02\n" +
	"\x10ComposeContainer\x12\x0e\n" +
	"\x02id\x18\x01 \x01(\tR\x02id\x12\x12\n" +
	"\x04name\x18\x02 \x01(\tR\x04name\x12\x18\n" +
	"\aservice\x18\x03 \x01(\tR\aservice\x12\x18\n" +
	"\aproject\x18\x04 \x01(\tR\aproject\x12\x14\n" +
	"\x05state\x18\x05 \x01(\tR\x05state\x12\x16\n" +
	"\x06health\x18\x06 \x01(\tR\x06health\x12\x1b\n" +
	"\texit_code\x18\a \x01(\x05R\bexitCode\x12\x16\n" +
	"\x06status\x18\b \x01(\tR\x06status\x12\x14\n" +
	"\x05ports\x18\t \x01(\tR\x05ports\x12\x14\n" +
	"\x05image\x18\n" +
	" \x01(\tR\x05image\x12!\n" +
	"\fconfig_files\x18\v \x03(\tR\vconfigFiles\"U\n" +
	"\x10ComposeListReply\x12A\n" +
	"\n" +
	"containers\x18\x01 \x03(\v2!.bento.remenv.v1.ComposeContainerR\n" +
	"containers\"Q\n" +
	"\x11ComposeRunRequest\x12\x10\n" +
	"\x03dir\x18\x01 \x01(\tR\x03dir\x12\x12\n" +
	"\x04args\x18\x02 \x03(\tR\x04args\x12\x16\n" +
	"\x06docker\x18\x03 \x01(\tR\x06docker\"N\n" +
	"\x0eComposeRunLine\x12\x12\n" +
	"\x04line\x18\x01 \x01(\tR\x04line\x12\x12\n" +
	"\x04done\x18\x02 \x01(\bR\x04done\x12\x14\n" +
	"\x05error\x18\x03 \x01(\tR\x05error\"`\n" +
	"\fComposeReply\x12\x1a\n" +
	"\bservices\x18\x01 \x03(\tR\bservices\x12\x18\n" +
	"\avolumes\x18\x02 \x03(\tR\avolumes\x12\x1a\n" +
	"\bprojects\x18\x03 \x03(\tR\bprojects\"C\n" +
	"\x0fHandOverRequest\x12\x18\n" +
	"\aprogram\x18\x01 \x01(\tR\aprogram\x12\x16\n" +
	"\x06sha256\x18\x02 \x01(\tR\x06sha256\"\x0f\n" +
	"\rHandOverReply*f\n" +
	"\bHoldWord\x12\x19\n" +
	"\x15HOLD_WORD_UNSPECIFIED\x10\x00\x12\x13\n" +
	"\x0fHOLD_WORD_WAITS\x10\x01\x12\x13\n" +
	"\x0fHOLD_WORD_BROKE\x10\x02\x12\x15\n" +
	"\x11HOLD_WORD_REFUSED\x10\x032N\n" +
	"\aSession\x12C\n" +
	"\x05Hello\x12\x1d.bento.remenv.v1.HelloRequest\x1a\x1b.bento.remenv.v1.HelloReply2\xfd\a\n" +
	"\x06RemEnv\x12D\n" +
	"\x05Stats\x12\x1d.bento.remenv.v1.StatsRequest\x1a\x1c.bento.remenv.v1.RemEnvStats\x12O\n" +
	"\tListening\x12!.bento.remenv.v1.ListeningRequest\x1a\x1f.bento.remenv.v1.ListeningReply\x12I\n" +
	"\aDiskUse\x12\x1f.bento.remenv.v1.DiskUseRequest\x1a\x1d.bento.remenv.v1.DiskUseReply\x12M\n" +
	"\vFreeUpSpace\x12\x1f.bento.remenv.v1.DiskUseRequest\x1a\x1d.bento.remenv.v1.DiskUseReply\x12I\n" +
	"\aCompose\x12\x1f.bento.remenv.v1.ComposeRequest\x1a\x1d.bento.remenv.v1.ComposeReply\x12M\n" +
	"\vComposeStop\x12\x1f.bento.remenv.v1.ComposeRequest\x1a\x1d.bento.remenv.v1.ComposeReply\x12U\n" +
	"\vComposeList\x12#.bento.remenv.v1.ComposeListRequest\x1a!.bento.remenv.v1.ComposeListReply\x12S\n" +
	"\n" +
	"ComposeRun\x12\".bento.remenv.v1.ComposeRunRequest\x1a\x1f.bento.remenv.v1.ComposeRunLine0\x01\x12L\n" +
	"\bHandOver\x12 .bento.remenv.v1.HandOverRequest\x1a\x1e.bento.remenv.v1.HandOverReply\x12S\n" +
	"\rInstallDocker\x12%.bento.remenv.v1.InstallDockerRequest\x1a\x19.bento.remenv.v1.Progress0\x01\x12Q\n" +
	"\fRemoveDocker\x12$.bento.remenv.v1.RemoveDockerRequest\x1a\x19.bento.remenv.v1.Progress0\x01\x12D\n" +
	"\x05Probe\x12\x1d.bento.remenv.v1.ProbeRequest\x1a\x1a.bento.remenv.v1.ProbeStep0\x01\x12@\n" +
	"\x04Stop\x12\x1c.bento.remenv.v1.StopRequest\x1a\x1a.bento.remenv.v1.StopReply2\x9e\t\n" +
	"\bAccounts\x12I\n" +
	"\bPutToken\x12 .bento.remenv.v1.PutTokenRequest\x1a\x1b.bento.remenv.v1.TokenState\x12P\n" +
	"\rGetTokenState\x12\".bento.remenv.v1.TokenStateRequest\x1a\x1b.bento.remenv.v1.TokenState\x12N\n" +
	"\vForgetToken\x12\".bento.remenv.v1.TokenStateRequest\x1a\x1b.bento.remenv.v1.TokenState\x12C\n" +
	"\x06PutKey\x12\x1e.bento.remenv.v1.PutKeyRequest\x1a\x19.bento.remenv.v1.KeysHeld\x12C\n" +
	"\tForgetKey\x12\x1b.bento.remenv.v1.KeyRequest\x1a\x19.bento.remenv.v1.KeysHeld\x12I\n" +
	"\bHeldKeys\x12\".bento.remenv.v1.TokenStateRequest\x1a\x19.bento.remenv.v1.KeysHeld\x12J\n" +
	"\bTakeBack\x12\".bento.remenv.v1.TokenStateRequest\x1a\x1a.bento.remenv.v1.TakenBack\x12I\n" +
	"\aLetBack\x12\".bento.remenv.v1.TokenStateRequest\x1a\x1a.bento.remenv.v1.TakenBack\x12N\n" +
	"\rTakenBackList\x12!.bento.remenv.v1.TakenBackRequest\x1a\x1a.bento.remenv.v1.TakenBack\x12N\n" +
	"\tWatchKeys\x12\".bento.remenv.v1.TokenStateRequest\x1a\x1b.bento.remenv.v1.KeyRenewed0\x01\x12H\n" +
	"\n" +
	"WatchUsage\x12\x1a.bento.remenv.v1.UsageFrom\x1a\x1c.bento.remenv.v1.UsageReport0\x01\x12D\n" +
	"\tTakeUsage\x12\x1a.bento.remenv.v1.UsageFrom\x1a\x1b.bento.remenv.v1.UsageTaken\x12I\n" +
	"\fSetAllowance\x12\x1a.bento.remenv.v1.Allowance\x1a\x1d.bento.remenv.v1.AllowanceSet\x12X\n" +
	"\fClaudeSignIn\x12$.bento.remenv.v1.ClaudeSignInRequest\x1a\".bento.remenv.v1.ClaudeSignInReply\x12d\n" +
	"\x12ClaudeSignInStatus\x12$.bento.remenv.v1.ClaudeSignInRequest\x1a(.bento.remenv.v1.ClaudeSignInStatusReplyBEZCgithub.com/ThreeDotsLabs/bento/internal/remenvapi/remenvv1;remenvv1b\x06proto3"

var (
	file_bento_remenv_v1_session_proto_rawDescOnce sync.Once
	file_bento_remenv_v1_session_proto_rawDescData []byte
)

func file_bento_remenv_v1_session_proto_rawDescGZIP() []byte {
	file_bento_remenv_v1_session_proto_rawDescOnce.Do(func() {
		file_bento_remenv_v1_session_proto_rawDescData = protoimpl.X.CompressGZIP(unsafe.Slice(unsafe.StringData(file_bento_remenv_v1_session_proto_rawDesc), len(file_bento_remenv_v1_session_proto_rawDesc)))
	})
	return file_bento_remenv_v1_session_proto_rawDescData
}

var file_bento_remenv_v1_session_proto_enumTypes = make([]protoimpl.EnumInfo, 1)
var file_bento_remenv_v1_session_proto_msgTypes = make([]protoimpl.MessageInfo, 44)
var file_bento_remenv_v1_session_proto_goTypes = []any{
	(HoldWord)(0),
	(*HelloRequest)(nil),
	(*HelloReply)(nil),
	(*ServerBuild)(nil),
	(*Version)(nil),
	(*StatsRequest)(nil),
	(*RemEnvStats)(nil),
	(*ListeningRequest)(nil),
	(*ListeningReply)(nil),
	(*Listener)(nil),
	(*InstallDockerRequest)(nil),
	(*RemoveDockerRequest)(nil),
	(*ProbeRequest)(nil),
	(*ProbeStep)(nil),
	(*StopRequest)(nil),
	(*StopReply)(nil),
	(*ClaudeSignInRequest)(nil),
	(*ClaudeSignInReply)(nil),
	(*ClaudeSignInStatusReply)(nil),
	(*UsageFrom)(nil),
	(*UsageTaken)(nil),
	(*UsageReport)(nil),
	(*UsageLimitRead)(nil),
	(*Allowance)(nil),
	(*AllowanceSet)(nil),
	(*TakenBackRequest)(nil),
	(*TakenBack)(nil),
	(*KeyRenewed)(nil),
	(*PutKeyRequest)(nil),
	(*KeyRequest)(nil),
	(*KeysHeld)(nil),
	(*PutTokenRequest)(nil),
	(*TokenStateRequest)(nil),
	(*TokenState)(nil),
	(*DiskUseRequest)(nil),
	(*DiskUseReply)(nil),
	(*ComposeRequest)(nil),
	(*ComposeListRequest)(nil),
	(*ComposeContainer)(nil),
	(*ComposeListReply)(nil),
	(*ComposeRunRequest)(nil),
	(*ComposeRunLine)(nil),
	(*ComposeReply)(nil),
	(*HandOverRequest)(nil),
	(*HandOverReply)(nil),
	(*timestamppb.Timestamp)(nil),
	(*Device)(nil),
	(*Progress)(nil),
}
var file_bento_remenv_v1_session_proto_depIdxs = []int32{
	3,
	45,
	4,
	46,
	45,
	9,
	46,
	45,
	22,
	0,
	45,
	46,
	46,
	46,
	45,
	45,
	46,
	45,
	45,
	46,
	45,
	46,
	46,
	46,
	45,
	38,
	1,
	5,
	7,
	34,
	34,
	36,
	36,
	37,
	40,
	43,
	10,
	11,
	12,
	14,
	31,
	32,
	32,
	28,
	29,
	32,
	32,
	32,
	25,
	32,
	19,
	19,
	23,
	16,
	16,
	2,
	6,
	8,
	35,
	35,
	42,
	42,
	39,
	41,
	44,
	47,
	47,
	13,
	15,
	33,
	33,
	33,
	30,
	30,
	30,
	26,
	26,
	26,
	27,
	21,
	20,
	24,
	17,
	18,
	55,
	26,
	26,
	26,
	0,
}

func init() { file_bento_remenv_v1_session_proto_init() }
func file_bento_remenv_v1_session_proto_init() {
	if File_bento_remenv_v1_session_proto != nil {
		return
	}
	file_bento_remenv_v1_common_proto_init()
	type x struct{}
	out := protoimpl.TypeBuilder{
		File: protoimpl.DescBuilder{
			GoPackagePath: reflect.TypeOf(x{}).PkgPath(),
			RawDescriptor: unsafe.Slice(unsafe.StringData(file_bento_remenv_v1_session_proto_rawDesc), len(file_bento_remenv_v1_session_proto_rawDesc)),
			NumEnums:      1,
			NumMessages:   44,
			NumExtensions: 0,
			NumServices:   3,
		},
		GoTypes:           file_bento_remenv_v1_session_proto_goTypes,
		DependencyIndexes: file_bento_remenv_v1_session_proto_depIdxs,
		EnumInfos:         file_bento_remenv_v1_session_proto_enumTypes,
		MessageInfos:      file_bento_remenv_v1_session_proto_msgTypes,
	}.Build()
	File_bento_remenv_v1_session_proto = out.File
	file_bento_remenv_v1_session_proto_goTypes = nil
	file_bento_remenv_v1_session_proto_depIdxs = nil
}
