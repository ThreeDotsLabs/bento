package report_test

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/encoding/protowire"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protodesc"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/descriptorpb"
	"google.golang.org/protobuf/types/dynamicpb"

	"github.com/ThreeDotsLabs/bento/backend/analytics/internal/formattest"
	"github.com/ThreeDotsLabs/bento/backend/analytics/internal/report"
)

var sample = formattest.InstallID + `
launch_id: 1
part: 2
sent_at { seconds: 1764100000 }
trigger: TRIGGER_DAILY
bento_version { major: 0 minor: 15 patch: 0 }
os: OPERATING_SYSTEM_MACOS
environment {
  machine { cpu_architecture: CPU_ARCHITECTURE_ARM64 memory_gb: 16 }
  tools { github_cli_installed: true }
}
onboarding { seconds_to_first_working_agent: 240 }
by_you {
  agents { closed: 1 }
  agent_accounts { sign_in { failed { timed_out: 2 } } }
  demo { furthest_scene: [2, 14, 2, 2] }
}
by_concierge {
  concierge { opened_from { tool_window: 3 } messages_sent: 4 }
}
actions {
  navigation { back { shortcut: 5 click: 1 } }
}
timings {
  app_start { under_one_second: 1 }
  agent_start { one_to_three_seconds: 2 over_two_minutes: 1 }
}
languages {
  edited { language: LANGUAGE_GO files: 7 }
  edited { language: LANGUAGE_TYPE_SCRIPT files: 2 }
  committed { language: LANGUAGE_OTHER files: 1 }
}
`

func TestDecode_CountersAreTheLeavesWithTheirPaths(t *testing.T) {
	f := formattest.Format(t)

	d, err := report.Decode(f.Report, formattest.Report(t, sample))

	require.NoError(t, err)
	var got []string
	for _, c := range d.Counters {
		got = append(got, c.Actor+" "+c.Path+" "+strconv.Itoa(int(c.N)))
	}
	want := []string{
		" actions.navigation.back.click 1",
		" actions.navigation.back.shortcut 5",
		" languages.committed.OTHER 1",
		" languages.edited.GO 7",
		" languages.edited.TYPE_SCRIPT 2",
		" timings.agent_start.one_to_three_seconds 2",
		" timings.agent_start.over_two_minutes 1",
		" timings.app_start.under_one_second 1",
		"concierge concierge.messages_sent 4",
		"concierge concierge.opened_from.tool_window 3",
		"you agent_accounts.sign_in.failed.timed_out 2",
		"you agents.closed 1",
		"you demo.furthest_scene.14 1",
		"you demo.furthest_scene.2 3",
	}
	assert.Equal(t, want, got)
}

func TestDecode_JSONHoldsTheKeptFieldsAndNoCounters(t *testing.T) {
	f := formattest.Format(t)

	d, err := report.Decode(f.Report, formattest.Report(t, sample))

	require.NoError(t, err)
	var got map[string]any
	require.NoError(t, json.Unmarshal(d.JSON, &got))
	want := map[string]any{
		"environment": map[string]any{
			"machine": map[string]any{"cpu_architecture": "CPU_ARCHITECTURE_ARM64", "memory_gb": float64(16)},
			"tools":   map[string]any{"github_cli_installed": true},
		},
		"onboarding": map[string]any{"seconds_to_first_working_agent": float64(240)},
	}
	assert.Equal(t, want, got)
}

func TestDecode_ReportWithoutKeptFieldsHasNoJSON(t *testing.T) {
	f := formattest.Format(t)

	d, err := report.Decode(f.Report, formattest.Report(t, formattest.InstallID+`
by_you { agents { closed: 1 } }
`))

	require.NoError(t, err)
	assert.Nil(t, d.JSON)
}

func TestDecode_EnvelopeEnumsAreFullNames(t *testing.T) {
	f := formattest.Format(t)

	d, err := report.Decode(f.Report, formattest.Report(t, sample))

	require.NoError(t, err)
	assert.Equal(t, "TRIGGER_DAILY", d.Trigger)
	assert.Equal(t, "OPERATING_SYSTEM_MACOS", d.OS)
}

func TestDecode_UnsetEnvelopeEnumIsItsZeroValue(t *testing.T) {
	f := formattest.Format(t)

	d, err := report.Decode(f.Report, formattest.Report(t, formattest.InstallID))

	require.NoError(t, err)
	assert.Equal(t, "TRIGGER_UNSPECIFIED", d.Trigger)
}

func TestDecode_GarbageIsAnError(t *testing.T) {
	f := formattest.Format(t)

	_, err := report.Decode(f.Report, []byte{0x0a, 0x10, 0x01})

	assert.Error(t, err)
}

func TestPaths_HoldEveryCounterOfTheSample(t *testing.T) {
	f := formattest.Format(t)
	d, err := report.Decode(f.Report, formattest.Report(t, sample))
	require.NoError(t, err)

	paths, err := report.Paths(f.Report)
	require.NoError(t, err)

	for _, c := range d.Counters {
		if strings.HasPrefix(c.Path, "demo.furthest_scene.") {
			assert.NotContains(t, paths, c.Path)
			continue
		}
		assert.Contains(t, paths, c.Path)
	}
}

func TestPaths_ListEnumPairsByValueWithoutUnspecified(t *testing.T) {
	f := formattest.Format(t)

	paths, err := report.Paths(f.Report)
	require.NoError(t, err)

	assert.Contains(t, paths, "languages.edited.GO")
	assert.Contains(t, paths, "languages.reviewed.OTHER")
	assert.NotContains(t, paths, "languages.edited.UNSPECIFIED")
}

func TestPaths_ByActorsShareTheirPathsAndOthersStartWithTheirName(t *testing.T) {
	f := formattest.Format(t)

	paths, err := report.Paths(f.Report)
	require.NoError(t, err)

	assert.Contains(t, paths, "agent_accounts.sign_in.failed.timed_out")
	assert.Contains(t, paths, "actions.navigation.back.shortcut")
	assert.Contains(t, paths, "timings.app_start.under_one_second")
	for _, p := range paths {
		assert.False(t, strings.HasPrefix(p, "by_"), "%s starts with by_", p)
		assert.False(t, strings.HasPrefix(p, "environment."), "%s is a kept field, not a counter", p)
	}
}

func TestPaths_AreSortedAndUnique(t *testing.T) {
	f := formattest.Format(t)

	paths, err := report.Paths(f.Report)
	require.NoError(t, err)

	assert.IsIncreasing(t, paths)
}

func TestValueName_StripsTheEnumsPrefixFromEveryValueOfTheFormat(t *testing.T) {
	f := formattest.Format(t)
	enums := allEnums(f.Report.ParentFile(), map[string]bool{})
	require.NotEmpty(t, enums)

	for _, e := range enums {
		for i := range e.Values().Len() {
			v := e.Values().Get(i)
			assert.NotEqual(t, string(v.Name()), report.ValueName(e, v.Number()),
				"%s has no prefix %s_", v.FullName(), report.UpperSnake(string(e.Name())))
		}
	}
}

func allEnums(file protoreflect.FileDescriptor, seen map[string]bool) []protoreflect.EnumDescriptor {
	if seen[file.Path()] {
		return nil
	}
	seen[file.Path()] = true
	var out []protoreflect.EnumDescriptor
	for i := range file.Enums().Len() {
		out = append(out, file.Enums().Get(i))
	}
	for i := range file.Imports().Len() {
		out = append(out, allEnums(file.Imports().Get(i).FileDescriptor, seen)...)
	}
	return out
}

func TestUpperSnake(t *testing.T) {
	for name, want := range map[string]string{
		"Language":           "LANGUAGE",
		"LanguageServerName": "LANGUAGE_SERVER_NAME",
		"HTTPCode":           "HTTP_CODE",
		"HTTP2Server":        "HTTP2_SERVER",
		"Tab5":               "TAB5",
		"OperatingSystem":    "OPERATING_SYSTEM",
	} {
		assert.Equal(t, want, report.UpperSnake(name), name)
	}
}

func TestDecode_AReportThatUnpacksHugeIsRefused(t *testing.T) {
	f := formattest.Format(t)
	var b strings.Builder
	b.WriteString(formattest.InstallID + "\nenvironment {\n")
	for range report.MaxEntries + 1 {
		b.WriteString("  container_engines: CONTAINER_ENGINE_ORBSTACK\n")
	}
	b.WriteString("}\n")

	_, err := report.Decode(f.Report, formattest.Report(t, b.String()))

	require.ErrorIs(t, err, report.ErrTooLarge)
}

func TestDecode_CountsOnlyWhatTheFormatNames(t *testing.T) {
	f := formattest.Format(t)

	d, err := report.Decode(f.Report, formattest.Report(t, formattest.InstallID+`
languages {
  edited { language: LANGUAGE_GO files: 1 }
  edited { language: 9999 files: 5 }
}
by_you {
  demo { furthest_scene: [3, 4000000] }
}
`))

	require.NoError(t, err)
	var got []string
	for _, c := range d.Counters {
		got = append(got, c.Path)
	}
	assert.Equal(t, []string{"languages.edited.GO", "demo.furthest_scene.3"}, got)
}

func TestPaths_AFormatOfTooManyPathsIsRefused(t *testing.T) {
	const levels, fields = 6, 10
	file := &descriptorpb.FileDescriptorProto{
		Name:    proto.String("wide.proto"),
		Package: proto.String("wide"),
		Syntax:  proto.String("proto3"),
	}
	top := &descriptorpb.DescriptorProto{Name: proto.String("Report")}
	top.Field = append(top.Field, &descriptorpb.FieldDescriptorProto{
		Name: proto.String("by_you"), Number: proto.Int32(20), Label: descriptorpb.FieldDescriptorProto_LABEL_OPTIONAL.Enum(),
		Type: descriptorpb.FieldDescriptorProto_TYPE_MESSAGE.Enum(), TypeName: proto.String(".wide.L0"),
	})
	file.MessageType = append(file.MessageType, top)
	for l := range levels {
		m := &descriptorpb.DescriptorProto{Name: proto.String(fmt.Sprintf("L%d", l))}
		for i := range fields {
			f := &descriptorpb.FieldDescriptorProto{
				Name: proto.String(fmt.Sprintf("f%d", i)), Number: proto.Int32(int32(i + 1)),
				Label: descriptorpb.FieldDescriptorProto_LABEL_OPTIONAL.Enum(),
				Type:  descriptorpb.FieldDescriptorProto_TYPE_UINT32.Enum(),
			}
			if l < levels-1 {
				f.Type, f.TypeName = descriptorpb.FieldDescriptorProto_TYPE_MESSAGE.Enum(), proto.String(fmt.Sprintf(".wide.L%d", l+1))
			}
			m.Field = append(m.Field, f)
		}
		file.MessageType = append(file.MessageType, m)
	}
	fd, err := protodesc.NewFile(file, nil)
	require.NoError(t, err)

	_, err = report.Paths(fd.Messages().ByName("Report"))

	require.ErrorIs(t, err, report.ErrTooManyPaths)
}

func TestDecode_RawHoldsOnlyWhatTheFormatNames(t *testing.T) {
	f := formattest.Format(t)
	want := formattest.Report(t, sample)
	sent := formattest.Report(t, sample)
	inside := protowire.AppendBytes(protowire.AppendTag(nil, 999, protowire.BytesType), []byte("junk"))
	sent = protowire.AppendBytes(protowire.AppendTag(sent, 20, protowire.BytesType), inside)
	sent = protowire.AppendTag(sent, 999, protowire.BytesType)
	sent = protowire.AppendBytes(sent, make([]byte, 10_000))

	d, err := report.Decode(f.Report, sent)

	require.NoError(t, err)
	assert.Equal(t, want, d.Raw)
}

func TestDecode_RawOfAKnownReportIsAsSent(t *testing.T) {
	f := formattest.Format(t)
	sent := formattest.Report(t, sample)

	d, err := report.Decode(f.Report, sent)

	require.NoError(t, err)
	assert.Equal(t, sent, d.Raw)
}

func TestDecode_MoreCountersThanMaxIsRefused(t *testing.T) {
	f := formattest.Format(t)
	m := dynamicpb.NewMessage(f.Report)
	fields := f.Report.Fields()
	for i := range fields.Len() {
		if fd := fields.Get(i); fd.Number() >= report.FirstCounter {
			fillCounters(m, fd)
		}
	}
	raw, err := proto.Marshal(m)
	require.NoError(t, err)
	require.Greater(t, len(report.Counters(m)), report.MaxCounters, "the format has fewer counters than the limit")

	_, err = report.Decode(f.Report, append(formattest.Report(t, formattest.InstallID), raw...))

	require.ErrorIs(t, err, report.ErrTooLarge)
}

func fillCounters(m protoreflect.Message, fd protoreflect.FieldDescriptor) {
	switch {
	case fd.IsMap():
	case fd.IsList() && fd.Kind() == protoreflect.MessageKind:
		var name, count protoreflect.FieldDescriptor
		for i := range fd.Message().Fields().Len() {
			switch f := fd.Message().Fields().Get(i); f.Kind() {
			case protoreflect.EnumKind:
				name = f
			case protoreflect.Uint32Kind:
				count = f
			}
		}
		if name == nil || count == nil {
			return
		}
		list := m.Mutable(fd).List()
		values := name.Enum().Values()
		for i := 1; i < values.Len(); i++ {
			e := list.NewElement()
			e.Message().Set(name, protoreflect.ValueOfEnum(values.Get(i).Number()))
			e.Message().Set(count, protoreflect.ValueOfUint32(1))
			list.Append(e)
		}
	case fd.IsList():
	case fd.Kind() == protoreflect.Uint32Kind:
		m.Set(fd, protoreflect.ValueOfUint32(1))
	case fd.Kind() == protoreflect.MessageKind:
		child := m.Mutable(fd).Message()
		fields := fd.Message().Fields()
		for i := range fields.Len() {
			fillCounters(child, fields.Get(i))
		}
	}
}
