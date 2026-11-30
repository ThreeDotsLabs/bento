package envelope_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/reflect/protoreflect"

	"github.com/ThreeDotsLabs/bento/backend/analytics/internal/envelope"
	"github.com/ThreeDotsLabs/bento/backend/analytics/internal/formattest"
)

func TestParse_ReadsTheEnvelopeWithoutTheFormat(t *testing.T) {
	raw := formattest.Report(t, formattest.InstallID+`
launch_id: 0x00ab00cd00ef0012
part: 3
sent_at { seconds: 1764100000 nanos: 5000 }
trigger: TRIGGER_QUIT
bento_version { major: 1 minor: 2 patch: 3 }
os: OPERATING_SYSTEM_LINUX
by_you { agents { closed: 1 } }
`)

	e, err := envelope.Parse(raw)

	require.NoError(t, err)
	assert.Equal(t, [16]byte{0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15}, e.InstallID)
	assert.Equal(t, uint64(0x00ab00cd00ef0012), e.LaunchID)
	assert.Equal(t, uint32(3), e.Part)
	assert.Equal(t, time.Unix(1764100000, 5000).UTC(), e.SentAt)
	assert.Equal(t, int32(2), e.Trigger)
	assert.Equal(t, "1.2.3", e.Version.String())
	assert.Equal(t, int32(2), e.OS)
}

func TestParse_MissingFieldsAreZero(t *testing.T) {
	e, err := envelope.Parse(formattest.Report(t, formattest.InstallID))

	require.NoError(t, err)
	assert.True(t, e.SentAt.IsZero())
	assert.Equal(t, "0.0.0", e.Version.String())
}

func TestParse_ReportWithoutInstallIDIsAnError(t *testing.T) {
	_, err := envelope.Parse(formattest.Report(t, `part: 1`))

	assert.ErrorContains(t, err, "no install id")
}

func TestParse_InstallIDOfOtherLengthIsAnError(t *testing.T) {
	_, err := envelope.Parse(formattest.Report(t, `install_id: "\x01\x02"`))

	assert.ErrorContains(t, err, "16 bytes")
}

func TestParse_TruncatedReportIsAnError(t *testing.T) {
	raw := formattest.Report(t, formattest.InstallID+` by_you { agents { closed: 1 } }`)

	_, err := envelope.Parse(raw[:len(raw)-2])

	assert.Error(t, err)
}

func TestReport_IsField1OfTheRequest(t *testing.T) {
	raw := formattest.Report(t, formattest.InstallID)

	got, err := envelope.Report(formattest.Request(raw))

	require.NoError(t, err)
	assert.Equal(t, raw, got)
}

func TestReport_EmptyRequestHasNoReport(t *testing.T) {
	_, err := envelope.Report(nil)

	assert.ErrorIs(t, err, envelope.ErrNoReport)
}

func TestReport_GarbageIsAnError(t *testing.T) {
	_, err := envelope.Report([]byte("not a protobuf, just text"))

	assert.Error(t, err)
}

func TestTriggersAndSystems_AreTheFormatsNames(t *testing.T) {
	f := formattest.Format(t)
	for _, c := range []struct {
		enum  string
		names map[int32]string
	}{{"Trigger", envelope.Triggers}, {"OperatingSystem", envelope.Systems}} {
		ed := f.Report.ParentFile().Enums().ByName(protoreflect.Name(c.enum))
		require.NotNil(t, ed, c.enum)
		for n, name := range c.names {
			v := ed.Values().ByNumber(protoreflect.EnumNumber(n))
			require.NotNil(t, v, "%s %d", c.enum, n)
			assert.Equal(t, string(v.Name()), name)
		}
	}
}
