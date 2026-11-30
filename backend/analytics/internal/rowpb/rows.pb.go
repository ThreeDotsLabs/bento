package rowpb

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

type ReportRow struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	Day           *int32                 `protobuf:"varint,1,opt,name=day" json:"day,omitempty"`
	ReceivedAt    *int64                 `protobuf:"varint,2,opt,name=received_at,json=receivedAt" json:"received_at,omitempty"`
	SentAt        *int64                 `protobuf:"varint,3,opt,name=sent_at,json=sentAt" json:"sent_at,omitempty"`
	InstallId     *string                `protobuf:"bytes,4,opt,name=install_id,json=installId" json:"install_id,omitempty"`
	LaunchId      *string                `protobuf:"bytes,5,opt,name=launch_id,json=launchId" json:"launch_id,omitempty"`
	Part          *int64                 `protobuf:"varint,6,opt,name=part" json:"part,omitempty"`
	Trigger       *string                `protobuf:"bytes,7,opt,name=trigger" json:"trigger,omitempty"`
	Version       *string                `protobuf:"bytes,8,opt,name=version" json:"version,omitempty"`
	Os            *string                `protobuf:"bytes,9,opt,name=os" json:"os,omitempty"`
	Country       *string                `protobuf:"bytes,10,opt,name=country" json:"country,omitempty"`
	Report        *string                `protobuf:"bytes,11,opt,name=report" json:"report,omitempty"`
	Counters      []*Counter             `protobuf:"bytes,12,rep,name=counters" json:"counters,omitempty"`
	Raw           []byte                 `protobuf:"bytes,13,opt,name=raw" json:"raw,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *ReportRow) Reset() {
	*x = ReportRow{}
	mi := &file_bento_analytics_v1_rows_proto_msgTypes[0]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *ReportRow) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*ReportRow) ProtoMessage() {}

func (x *ReportRow) ProtoReflect() protoreflect.Message {
	mi := &file_bento_analytics_v1_rows_proto_msgTypes[0]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*ReportRow) Descriptor() ([]byte, []int) {
	return file_bento_analytics_v1_rows_proto_rawDescGZIP(), []int{0}
}

func (x *ReportRow) GetDay() int32 {
	if x != nil && x.Day != nil {
		return *x.Day
	}
	return 0
}

func (x *ReportRow) GetReceivedAt() int64 {
	if x != nil && x.ReceivedAt != nil {
		return *x.ReceivedAt
	}
	return 0
}

func (x *ReportRow) GetSentAt() int64 {
	if x != nil && x.SentAt != nil {
		return *x.SentAt
	}
	return 0
}

func (x *ReportRow) GetInstallId() string {
	if x != nil && x.InstallId != nil {
		return *x.InstallId
	}
	return ""
}

func (x *ReportRow) GetLaunchId() string {
	if x != nil && x.LaunchId != nil {
		return *x.LaunchId
	}
	return ""
}

func (x *ReportRow) GetPart() int64 {
	if x != nil && x.Part != nil {
		return *x.Part
	}
	return 0
}

func (x *ReportRow) GetTrigger() string {
	if x != nil && x.Trigger != nil {
		return *x.Trigger
	}
	return ""
}

func (x *ReportRow) GetVersion() string {
	if x != nil && x.Version != nil {
		return *x.Version
	}
	return ""
}

func (x *ReportRow) GetOs() string {
	if x != nil && x.Os != nil {
		return *x.Os
	}
	return ""
}

func (x *ReportRow) GetCountry() string {
	if x != nil && x.Country != nil {
		return *x.Country
	}
	return ""
}

func (x *ReportRow) GetReport() string {
	if x != nil && x.Report != nil {
		return *x.Report
	}
	return ""
}

func (x *ReportRow) GetCounters() []*Counter {
	if x != nil {
		return x.Counters
	}
	return nil
}

func (x *ReportRow) GetRaw() []byte {
	if x != nil {
		return x.Raw
	}
	return nil
}

type Counter struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	Actor         *string                `protobuf:"bytes,1,opt,name=actor" json:"actor,omitempty"`
	Path          *string                `protobuf:"bytes,2,opt,name=path" json:"path,omitempty"`
	N             *int64                 `protobuf:"varint,3,opt,name=n" json:"n,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *Counter) Reset() {
	*x = Counter{}
	mi := &file_bento_analytics_v1_rows_proto_msgTypes[1]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *Counter) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*Counter) ProtoMessage() {}

func (x *Counter) ProtoReflect() protoreflect.Message {
	mi := &file_bento_analytics_v1_rows_proto_msgTypes[1]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*Counter) Descriptor() ([]byte, []int) {
	return file_bento_analytics_v1_rows_proto_rawDescGZIP(), []int{1}
}

func (x *Counter) GetActor() string {
	if x != nil && x.Actor != nil {
		return *x.Actor
	}
	return ""
}

func (x *Counter) GetPath() string {
	if x != nil && x.Path != nil {
		return *x.Path
	}
	return ""
}

func (x *Counter) GetN() int64 {
	if x != nil && x.N != nil {
		return *x.N
	}
	return 0
}

type PathRow struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	Version       *string                `protobuf:"bytes,1,opt,name=version" json:"version,omitempty"`
	Path          *string                `protobuf:"bytes,2,opt,name=path" json:"path,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *PathRow) Reset() {
	*x = PathRow{}
	mi := &file_bento_analytics_v1_rows_proto_msgTypes[2]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *PathRow) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*PathRow) ProtoMessage() {}

func (x *PathRow) ProtoReflect() protoreflect.Message {
	mi := &file_bento_analytics_v1_rows_proto_msgTypes[2]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

func (*PathRow) Descriptor() ([]byte, []int) {
	return file_bento_analytics_v1_rows_proto_rawDescGZIP(), []int{2}
}

func (x *PathRow) GetVersion() string {
	if x != nil && x.Version != nil {
		return *x.Version
	}
	return ""
}

func (x *PathRow) GetPath() string {
	if x != nil && x.Path != nil {
		return *x.Path
	}
	return ""
}

var File_bento_analytics_v1_rows_proto protoreflect.FileDescriptor

const file_bento_analytics_v1_rows_proto_rawDesc = "" +
	"\n" +
	"\x1dbento/analytics/v1/rows.proto\x12\x12bento.analytics.v1\"\xe8\x02\n" +
	"\tReportRow\x12\x10\n" +
	"\x03day\x18\x01 \x01(\x05R\x03day\x12\x1f\n" +
	"\vreceived_at\x18\x02 \x01(\x03R\n" +
	"receivedAt\x12\x17\n" +
	"\asent_at\x18\x03 \x01(\x03R\x06sentAt\x12\x1d\n" +
	"\n" +
	"install_id\x18\x04 \x01(\tR\tinstallId\x12\x1b\n" +
	"\tlaunch_id\x18\x05 \x01(\tR\blaunchId\x12\x12\n" +
	"\x04part\x18\x06 \x01(\x03R\x04part\x12\x18\n" +
	"\atrigger\x18\a \x01(\tR\atrigger\x12\x18\n" +
	"\aversion\x18\b \x01(\tR\aversion\x12\x0e\n" +
	"\x02os\x18\t \x01(\tR\x02os\x12\x18\n" +
	"\acountry\x18\n" +
	" \x01(\tR\acountry\x12\x16\n" +
	"\x06report\x18\v \x01(\tR\x06report\x127\n" +
	"\bcounters\x18\f \x03(\v2\x1b.bento.analytics.v1.CounterR\bcounters\x12\x10\n" +
	"\x03raw\x18\r \x01(\fR\x03raw\"A\n" +
	"\aCounter\x12\x14\n" +
	"\x05actor\x18\x01 \x01(\tR\x05actor\x12\x12\n" +
	"\x04path\x18\x02 \x01(\tR\x04path\x12\f\n" +
	"\x01n\x18\x03 \x01(\x03R\x01n\"7\n" +
	"\aPathRow\x12\x18\n" +
	"\aversion\x18\x01 \x01(\tR\aversion\x12\x12\n" +
	"\x04path\x18\x02 \x01(\tR\x04pathBAZ?github.com/ThreeDotsLabs/bento/backend/analytics/internal/rowpb"

var (
	file_bento_analytics_v1_rows_proto_rawDescOnce sync.Once
	file_bento_analytics_v1_rows_proto_rawDescData []byte
)

func file_bento_analytics_v1_rows_proto_rawDescGZIP() []byte {
	file_bento_analytics_v1_rows_proto_rawDescOnce.Do(func() {
		file_bento_analytics_v1_rows_proto_rawDescData = protoimpl.X.CompressGZIP(unsafe.Slice(unsafe.StringData(file_bento_analytics_v1_rows_proto_rawDesc), len(file_bento_analytics_v1_rows_proto_rawDesc)))
	})
	return file_bento_analytics_v1_rows_proto_rawDescData
}

var file_bento_analytics_v1_rows_proto_msgTypes = make([]protoimpl.MessageInfo, 3)
var file_bento_analytics_v1_rows_proto_goTypes = []any{
	(*ReportRow)(nil),
	(*Counter)(nil),
	(*PathRow)(nil),
}
var file_bento_analytics_v1_rows_proto_depIdxs = []int32{
	1,
	1,
	1,
	1,
	1,
	0,
}

func init() { file_bento_analytics_v1_rows_proto_init() }
func file_bento_analytics_v1_rows_proto_init() {
	if File_bento_analytics_v1_rows_proto != nil {
		return
	}
	type x struct{}
	out := protoimpl.TypeBuilder{
		File: protoimpl.DescBuilder{
			GoPackagePath: reflect.TypeOf(x{}).PkgPath(),
			RawDescriptor: unsafe.Slice(unsafe.StringData(file_bento_analytics_v1_rows_proto_rawDesc), len(file_bento_analytics_v1_rows_proto_rawDesc)),
			NumEnums:      0,
			NumMessages:   3,
			NumExtensions: 0,
			NumServices:   0,
		},
		GoTypes:           file_bento_analytics_v1_rows_proto_goTypes,
		DependencyIndexes: file_bento_analytics_v1_rows_proto_depIdxs,
		MessageInfos:      file_bento_analytics_v1_rows_proto_msgTypes,
	}.Build()
	File_bento_analytics_v1_rows_proto = out.File
	file_bento_analytics_v1_rows_proto_goTypes = nil
	file_bento_analytics_v1_rows_proto_depIdxs = nil
}
