package views_test

import (
	"bytes"
	"flag"
	"os"
	"regexp"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/encoding/prototext"
	"google.golang.org/protobuf/reflect/protodesc"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/descriptorpb"

	"github.com/ThreeDotsLabs/bento/backend/analytics/internal/formattest"
	"github.com/ThreeDotsLabs/bento/backend/analytics/internal/views"
)

var update = flag.Bool("update", false, "write testdata/views.sql from the format")

func write(t *testing.T, desc protoreflect.MessageDescriptor) string {
	t.Helper()
	var b bytes.Buffer
	require.NoError(t, views.Write(&b, desc, "bento_reports"))
	return b.String()
}

func TestWrite_MatchesTheGoldenFile(t *testing.T) {
	got := write(t, formattest.Format(t).Report)

	if *update {
		require.NoError(t, os.WriteFile("testdata/views.sql", []byte(got), 0o644))
	}
	want, err := os.ReadFile("testdata/views.sql")
	require.NoError(t, err)
	assert.Equal(t, string(want), got, "go test ./internal/views -update writes it again")
}

func TestWrite_MakesAViewPerKeptFieldOnly(t *testing.T) {
	got := write(t, formattest.Format(t).Report)

	views := regexp.MustCompile("VIEW `bento_reports.([a-z_]+)`").FindAllStringSubmatch(got, -1)
	var names []string
	for _, v := range views {
		names = append(names, v[1])
	}
	assert.Equal(t, []string{"environment", "onboarding", "bento_problems", "settings_in_use"}, names)
}

func TestWrite_EnumIsItsNameAndItsZeroWhenItsMessageIsThere(t *testing.T) {
	got := write(t, formattest.Format(t).Report)

	assert.Contains(t, got, "IF(report.environment.machine IS NULL, NULL, "+
		"COALESCE(STRING(report.environment.machine.cpu_architecture), 'CPU_ARCHITECTURE_UNSPECIFIED')) AS machine_cpu_architecture")
}

func TestWrite_NumberIsZeroWhenItsMessageIsThere(t *testing.T) {
	got := write(t, formattest.Format(t).Report)

	assert.Contains(t, got, "IF(report.environment.machine.os_version IS NULL, NULL, "+
		"COALESCE(INT64(report.environment.machine.os_version.major), 0)) AS machine_os_version_major")
}

func TestWrite_OptionalFieldIsNullWhenMissing(t *testing.T) {
	got := write(t, formattest.Format(t).Report)

	assert.Contains(t, got, "  BOOL(report.settings_in_use.general.tabs_close_on_clean_exit) AS general_tabs_close_on_clean_exit,\n")
}

func TestWrite_RepeatedMessageIsAnArrayOfStructs(t *testing.T) {
	got := write(t, formattest.Format(t).Report)

	assert.Contains(t, got, "ARRAY(SELECT AS STRUCT COALESCE(STRING(x1.agent), 'AGENT_UNSPECIFIED') AS agent, ")
	assert.Contains(t, got, "FROM UNNEST(JSON_QUERY_ARRAY(report.environment.agents)) AS x1 WITH OFFSET AS i1 ORDER BY i1) AS agents,")
}

func TestWrite_ReservedNameIsQuoted(t *testing.T) {
	got := write(t, formattest.Format(t).Report)

	assert.Contains(t, got, "COALESCE(INT64(x1['at'].file), 0)")
}

func report(t *testing.T, text string) protoreflect.MessageDescriptor {
	t.Helper()
	var fdp descriptorpb.FileDescriptorProto
	require.NoError(t, prototext.Unmarshal([]byte(text), &fdp))
	f, err := protodesc.NewFile(&fdp, nil)
	require.NoError(t, err)
	return f.Messages().ByName("Report")
}

func TestWrite_OtherKindsReadAsProtojsonWritesThem(t *testing.T) {
	desc := report(t, `
name: "r.proto" package: "bento.reports.v1" syntax: "proto3"
message_type {
  name: "Report"
  field { name: "install_id" number: 1 type: TYPE_BYTES label: LABEL_OPTIONAL }
  field { name: "extra" number: 12 type: TYPE_MESSAGE label: LABEL_OPTIONAL type_name: ".bento.reports.v1.Extra" }
  field { name: "total" number: 13 type: TYPE_UINT64 label: LABEL_OPTIONAL }
}
message_type {
  name: "Extra"
  field { name: "big" number: 1 type: TYPE_INT64 label: LABEL_OPTIONAL }
  field { name: "ratio" number: 2 type: TYPE_DOUBLE label: LABEL_OPTIONAL }
  field { name: "again" number: 3 type: TYPE_MESSAGE label: LABEL_OPTIONAL type_name: ".bento.reports.v1.Extra" }
  field { name: "ids" number: 4 type: TYPE_UINT32 label: LABEL_REPEATED }
}`)

	got := write(t, desc)

	assert.Contains(t, got, "  COALESCE(LAX_INT64(report.extra.big), 0) AS big,\n")
	assert.Contains(t, got, "  COALESCE(LAX_FLOAT64(report.extra.ratio), 0.0) AS ratio,\n")
	assert.Contains(t, got, "  report.extra.again AS again,\n", "a message inside itself stays JSON")
	assert.Contains(t, got, "  ARRAY(SELECT INT64(x1) FROM UNNEST(JSON_QUERY_ARRAY(report.extra.ids)) AS x1 WITH OFFSET AS i1 ORDER BY i1) AS ids\n")
	assert.Contains(t, got, "CREATE OR REPLACE VIEW `bento_reports.total` AS")
	assert.Contains(t, got, "  COALESCE(LAX_INT64(report.total), 0) AS total\n")
	assert.Contains(t, got, "WHERE report.total IS NOT NULL;")
}

func TestWrite_TwoColumnsOfOneNameIsAnError(t *testing.T) {
	desc := report(t, `
name: "r.proto" package: "bento.reports.v1" syntax: "proto3"
message_type {
  name: "Report"
  field { name: "extra" number: 12 type: TYPE_MESSAGE label: LABEL_OPTIONAL type_name: ".bento.reports.v1.Extra" }
}
message_type {
  name: "Extra"
  field { name: "a_b" number: 1 type: TYPE_UINT32 label: LABEL_OPTIONAL }
  field { name: "a" number: 2 type: TYPE_MESSAGE label: LABEL_OPTIONAL type_name: ".bento.reports.v1.B" }
}
message_type {
  name: "B"
  field { name: "b" number: 1 type: TYPE_UINT32 label: LABEL_OPTIONAL }
}`)

	err := views.Write(&bytes.Buffer{}, desc, "bento_reports")

	assert.ErrorContains(t, err, "two columns are named a_b")
}
