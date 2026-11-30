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

type Language int32

const (
	Language_LANGUAGE_UNSPECIFIED      Language = 0
	Language_LANGUAGE_OTHER            Language = 1
	Language_LANGUAGE_ASSEMBLY         Language = 2
	Language_LANGUAGE_C                Language = 3
	Language_LANGUAGE_C_SHARP          Language = 4
	Language_LANGUAGE_C_PLUS_PLUS      Language = 5
	Language_LANGUAGE_CSS              Language = 6
	Language_LANGUAGE_DART             Language = 7
	Language_LANGUAGE_DOCKERFILE       Language = 8
	Language_LANGUAGE_GO               Language = 9
	Language_LANGUAGE_GROOVY           Language = 10
	Language_LANGUAGE_HCL              Language = 11
	Language_LANGUAGE_HTML             Language = 12
	Language_LANGUAGE_JAVA             Language = 13
	Language_LANGUAGE_JAVA_SCRIPT      Language = 14
	Language_LANGUAGE_JSON             Language = 15
	Language_LANGUAGE_KOTLIN           Language = 16
	Language_LANGUAGE_LUA              Language = 17
	Language_LANGUAGE_MAKEFILE         Language = 18
	Language_LANGUAGE_MARKDOWN         Language = 19
	Language_LANGUAGE_PHP              Language = 20
	Language_LANGUAGE_POWER_SHELL      Language = 21
	Language_LANGUAGE_PYTHON           Language = 22
	Language_LANGUAGE_R                Language = 23
	Language_LANGUAGE_RUBY             Language = 24
	Language_LANGUAGE_RUST             Language = 25
	Language_LANGUAGE_SCSS             Language = 26
	Language_LANGUAGE_SHELL            Language = 27
	Language_LANGUAGE_SQL              Language = 28
	Language_LANGUAGE_SWIFT            Language = 29
	Language_LANGUAGE_TOML             Language = 30
	Language_LANGUAGE_TSX              Language = 31
	Language_LANGUAGE_TYPE_SCRIPT      Language = 32
	Language_LANGUAGE_VBA              Language = 33
	Language_LANGUAGE_VISUAL_BASIC_NET Language = 34
	Language_LANGUAGE_XML              Language = 35
	Language_LANGUAGE_YAML             Language = 36
)

var (
	Language_name = map[int32]string{
		0:  "LANGUAGE_UNSPECIFIED",
		1:  "LANGUAGE_OTHER",
		2:  "LANGUAGE_ASSEMBLY",
		3:  "LANGUAGE_C",
		4:  "LANGUAGE_C_SHARP",
		5:  "LANGUAGE_C_PLUS_PLUS",
		6:  "LANGUAGE_CSS",
		7:  "LANGUAGE_DART",
		8:  "LANGUAGE_DOCKERFILE",
		9:  "LANGUAGE_GO",
		10: "LANGUAGE_GROOVY",
		11: "LANGUAGE_HCL",
		12: "LANGUAGE_HTML",
		13: "LANGUAGE_JAVA",
		14: "LANGUAGE_JAVA_SCRIPT",
		15: "LANGUAGE_JSON",
		16: "LANGUAGE_KOTLIN",
		17: "LANGUAGE_LUA",
		18: "LANGUAGE_MAKEFILE",
		19: "LANGUAGE_MARKDOWN",
		20: "LANGUAGE_PHP",
		21: "LANGUAGE_POWER_SHELL",
		22: "LANGUAGE_PYTHON",
		23: "LANGUAGE_R",
		24: "LANGUAGE_RUBY",
		25: "LANGUAGE_RUST",
		26: "LANGUAGE_SCSS",
		27: "LANGUAGE_SHELL",
		28: "LANGUAGE_SQL",
		29: "LANGUAGE_SWIFT",
		30: "LANGUAGE_TOML",
		31: "LANGUAGE_TSX",
		32: "LANGUAGE_TYPE_SCRIPT",
		33: "LANGUAGE_VBA",
		34: "LANGUAGE_VISUAL_BASIC_NET",
		35: "LANGUAGE_XML",
		36: "LANGUAGE_YAML",
	}
	Language_value = map[string]int32{
		"LANGUAGE_UNSPECIFIED":      0,
		"LANGUAGE_OTHER":            1,
		"LANGUAGE_ASSEMBLY":         2,
		"LANGUAGE_C":                3,
		"LANGUAGE_C_SHARP":          4,
		"LANGUAGE_C_PLUS_PLUS":      5,
		"LANGUAGE_CSS":              6,
		"LANGUAGE_DART":             7,
		"LANGUAGE_DOCKERFILE":       8,
		"LANGUAGE_GO":               9,
		"LANGUAGE_GROOVY":           10,
		"LANGUAGE_HCL":              11,
		"LANGUAGE_HTML":             12,
		"LANGUAGE_JAVA":             13,
		"LANGUAGE_JAVA_SCRIPT":      14,
		"LANGUAGE_JSON":             15,
		"LANGUAGE_KOTLIN":           16,
		"LANGUAGE_LUA":              17,
		"LANGUAGE_MAKEFILE":         18,
		"LANGUAGE_MARKDOWN":         19,
		"LANGUAGE_PHP":              20,
		"LANGUAGE_POWER_SHELL":      21,
		"LANGUAGE_PYTHON":           22,
		"LANGUAGE_R":                23,
		"LANGUAGE_RUBY":             24,
		"LANGUAGE_RUST":             25,
		"LANGUAGE_SCSS":             26,
		"LANGUAGE_SHELL":            27,
		"LANGUAGE_SQL":              28,
		"LANGUAGE_SWIFT":            29,
		"LANGUAGE_TOML":             30,
		"LANGUAGE_TSX":              31,
		"LANGUAGE_TYPE_SCRIPT":      32,
		"LANGUAGE_VBA":              33,
		"LANGUAGE_VISUAL_BASIC_NET": 34,
		"LANGUAGE_XML":              35,
		"LANGUAGE_YAML":             36,
	}
)

func (x Language) Enum() *Language {
	p := new(Language)
	*p = x
	return p
}

func (x Language) String() string {
	return protoimpl.X.EnumStringOf(x.Descriptor(), protoreflect.EnumNumber(x))
}

func (Language) Descriptor() protoreflect.EnumDescriptor {
	return file_bento_reports_v1_language_proto_enumTypes[0].Descriptor()
}

func (Language) Type() protoreflect.EnumType {
	return &file_bento_reports_v1_language_proto_enumTypes[0]
}

func (x Language) Number() protoreflect.EnumNumber {
	return protoreflect.EnumNumber(x)
}

func (Language) EnumDescriptor() ([]byte, []int) {
	return file_bento_reports_v1_language_proto_rawDescGZIP(), []int{0}
}

var File_bento_reports_v1_language_proto protoreflect.FileDescriptor

const file_bento_reports_v1_language_proto_rawDesc = "" +
	"\n" +
	"\x1fbento/reports/v1/language.proto\x12\x10bento.reports.v1*\x86\x06\n" +
	"\bLanguage\x12\x18\n" +
	"\x14LANGUAGE_UNSPECIFIED\x10\x00\x12\x12\n" +
	"\x0eLANGUAGE_OTHER\x10\x01\x12\x15\n" +
	"\x11LANGUAGE_ASSEMBLY\x10\x02\x12\x0e\n" +
	"\n" +
	"LANGUAGE_C\x10\x03\x12\x14\n" +
	"\x10LANGUAGE_C_SHARP\x10\x04\x12\x18\n" +
	"\x14LANGUAGE_C_PLUS_PLUS\x10\x05\x12\x10\n" +
	"\fLANGUAGE_CSS\x10\x06\x12\x11\n" +
	"\rLANGUAGE_DART\x10\a\x12\x17\n" +
	"\x13LANGUAGE_DOCKERFILE\x10\b\x12\x0f\n" +
	"\vLANGUAGE_GO\x10\t\x12\x13\n" +
	"\x0fLANGUAGE_GROOVY\x10\n" +
	"\x12\x10\n" +
	"\fLANGUAGE_HCL\x10\v\x12\x11\n" +
	"\rLANGUAGE_HTML\x10\f\x12\x11\n" +
	"\rLANGUAGE_JAVA\x10\r\x12\x18\n" +
	"\x14LANGUAGE_JAVA_SCRIPT\x10\x0e\x12\x11\n" +
	"\rLANGUAGE_JSON\x10\x0f\x12\x13\n" +
	"\x0fLANGUAGE_KOTLIN\x10\x10\x12\x10\n" +
	"\fLANGUAGE_LUA\x10\x11\x12\x15\n" +
	"\x11LANGUAGE_MAKEFILE\x10\x12\x12\x15\n" +
	"\x11LANGUAGE_MARKDOWN\x10\x13\x12\x10\n" +
	"\fLANGUAGE_PHP\x10\x14\x12\x18\n" +
	"\x14LANGUAGE_POWER_SHELL\x10\x15\x12\x13\n" +
	"\x0fLANGUAGE_PYTHON\x10\x16\x12\x0e\n" +
	"\n" +
	"LANGUAGE_R\x10\x17\x12\x11\n" +
	"\rLANGUAGE_RUBY\x10\x18\x12\x11\n" +
	"\rLANGUAGE_RUST\x10\x19\x12\x11\n" +
	"\rLANGUAGE_SCSS\x10\x1a\x12\x12\n" +
	"\x0eLANGUAGE_SHELL\x10\x1b\x12\x10\n" +
	"\fLANGUAGE_SQL\x10\x1c\x12\x12\n" +
	"\x0eLANGUAGE_SWIFT\x10\x1d\x12\x11\n" +
	"\rLANGUAGE_TOML\x10\x1e\x12\x10\n" +
	"\fLANGUAGE_TSX\x10\x1f\x12\x18\n" +
	"\x14LANGUAGE_TYPE_SCRIPT\x10 \x12\x10\n" +
	"\fLANGUAGE_VBA\x10!\x12\x1d\n" +
	"\x19LANGUAGE_VISUAL_BASIC_NET\x10\"\x12\x10\n" +
	"\fLANGUAGE_XML\x10#\x12\x11\n" +
	"\rLANGUAGE_YAML\x10$B<Z:github.com/ThreeDotsLabs/bento/internal/analytics/reportpbb\x06proto3"

var (
	file_bento_reports_v1_language_proto_rawDescOnce sync.Once
	file_bento_reports_v1_language_proto_rawDescData []byte
)

func file_bento_reports_v1_language_proto_rawDescGZIP() []byte {
	file_bento_reports_v1_language_proto_rawDescOnce.Do(func() {
		file_bento_reports_v1_language_proto_rawDescData = protoimpl.X.CompressGZIP(unsafe.Slice(unsafe.StringData(file_bento_reports_v1_language_proto_rawDesc), len(file_bento_reports_v1_language_proto_rawDesc)))
	})
	return file_bento_reports_v1_language_proto_rawDescData
}

var file_bento_reports_v1_language_proto_enumTypes = make([]protoimpl.EnumInfo, 1)
var file_bento_reports_v1_language_proto_goTypes = []any{
	(Language)(0),
}
var file_bento_reports_v1_language_proto_depIdxs = []int32{
	0,
	0,
	0,
	0,
	0,
}

func init() { file_bento_reports_v1_language_proto_init() }
func file_bento_reports_v1_language_proto_init() {
	if File_bento_reports_v1_language_proto != nil {
		return
	}
	type x struct{}
	out := protoimpl.TypeBuilder{
		File: protoimpl.DescBuilder{
			GoPackagePath: reflect.TypeOf(x{}).PkgPath(),
			RawDescriptor: unsafe.Slice(unsafe.StringData(file_bento_reports_v1_language_proto_rawDesc), len(file_bento_reports_v1_language_proto_rawDesc)),
			NumEnums:      1,
			NumMessages:   0,
			NumExtensions: 0,
			NumServices:   0,
		},
		GoTypes:           file_bento_reports_v1_language_proto_goTypes,
		DependencyIndexes: file_bento_reports_v1_language_proto_depIdxs,
		EnumInfos:         file_bento_reports_v1_language_proto_enumTypes,
	}.Build()
	File_bento_reports_v1_language_proto = out.File
	file_bento_reports_v1_language_proto_goTypes = nil
	file_bento_reports_v1_language_proto_depIdxs = nil
}
