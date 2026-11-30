package receive_test

import (
	"bytes"
	"compress/gzip"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/encoding/protowire"
	"google.golang.org/protobuf/proto"

	"github.com/ThreeDotsLabs/bento/backend/analytics/internal/format"
	"github.com/ThreeDotsLabs/bento/backend/analytics/internal/formattest"
	"github.com/ThreeDotsLabs/bento/backend/analytics/internal/ratelimit"
	"github.com/ThreeDotsLabs/bento/backend/analytics/internal/receive"
	"github.com/ThreeDotsLabs/bento/backend/analytics/internal/rowpb"
)

const secret = "edge-secret"

var received = time.Date(2026, 11, 26, 13, 14, 15, 0, time.UTC)

type fakeWriter struct {
	mu        sync.Mutex
	reports   []*rowpb.ReportRow
	paths     [][]*rowpb.PathRow
	reportErr error
	pathsErr  error
}

func (w *fakeWriter) WriteReport(_ context.Context, row *rowpb.ReportRow) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.reportErr != nil {
		return w.reportErr
	}
	w.reports = append(w.reports, row)
	return nil
}

func (w *fakeWriter) WritePaths(_ context.Context, rows []*rowpb.PathRow) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.paths = append(w.paths, rows)
	return w.pathsErr
}

type fetcher struct {
	format []byte
	err    error
}

func (f fetcher) Fetch(context.Context, string) ([]byte, error) {
	return f.format, f.err
}

type setup struct {
	handler http.Handler
	writer  *fakeWriter
	stats   *receive.Stats
}

func newSetup(t *testing.T, f format.Fetcher, reportsAnHour int) setup {
	t.Helper()
	now := func() time.Time { return received }
	w := &fakeWriter{}
	stats := receive.NewStats()
	h := receive.New(receive.Config{
		EdgeSecret: secret,
		Formats:    format.NewCache(f, now),
		Writer:     w,
		Limiter:    ratelimit.New(reportsAnHour, time.Hour, 100, now),
		Stats:      stats,
		Now:        now,
	})
	return setup{handler: h, writer: w, stats: stats}
}

func newDefault(t *testing.T) setup {
	return newSetup(t, fetcher{format: formattest.Binary}, 60)
}

const sample = formattest.InstallID + `
launch_id: 0x1234
part: 2
sent_at { seconds: 1764100000 }
trigger: TRIGGER_DAILY
bento_version { major: 0 minor: 15 patch: 0 }
os: OPERATING_SYSTEM_MACOS
environment { machine { cpu_architecture: CPU_ARCHITECTURE_ARM64 } }
by_you { agents { closed: 1 } }
languages { edited { language: LANGUAGE_GO files: 7 } }
`

func request(body []byte) *http.Request {
	r := httptest.NewRequest(http.MethodPost, receive.Method, bytes.NewReader(body))
	r.Header.Set("Content-Type", "application/proto")
	r.Header.Set("Connect-Protocol-Version", "1")
	r.Header.Set("Bento-Edge-Secret", secret)
	return r
}

func send(s setup, r *http.Request) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	s.handler.ServeHTTP(rec, r)
	return rec
}

func sampleRequest(t *testing.T) *http.Request {
	return request(formattest.Request(formattest.Report(t, sample)))
}

func TestReceive_KeepsAReportAsOneRow(t *testing.T) {
	s := newDefault(t)
	raw := formattest.Report(t, sample)
	r := request(formattest.Request(raw))
	r.Header.Set("Bento-Country", "PL")

	rec := send(s, r)

	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	assert.Equal(t, "application/proto", rec.Header().Get("Content-Type"))
	assert.Empty(t, rec.Body.Bytes())
	require.Len(t, s.writer.reports, 1)
	row := s.writer.reports[0]
	assert.Equal(t, int32(received.Unix()/86400), row.GetDay())
	assert.Equal(t, received.UnixMicro(), row.GetReceivedAt())
	assert.Equal(t, time.Unix(1764100000, 0).UnixMicro(), row.GetSentAt())
	assert.Equal(t, formattest.InstallIDHex, row.GetInstallId())
	assert.Equal(t, "0000000000001234", row.GetLaunchId())
	assert.Equal(t, int64(2), row.GetPart())
	assert.Equal(t, "TRIGGER_DAILY", row.GetTrigger())
	assert.Equal(t, "0.15.0", row.GetVersion())
	assert.Equal(t, "OPERATING_SYSTEM_MACOS", row.GetOs())
	assert.Equal(t, "PL", row.GetCountry())
	assert.JSONEq(t, `{"environment":{"machine":{"cpu_architecture":"CPU_ARCHITECTURE_ARM64"}}}`, row.GetReport())
	assert.Equal(t, []string{" languages.edited.GO 7", "you agents.closed 1"}, counters(row))
	assert.Equal(t, raw, row.GetRaw())
}

func TestReceive_ReadsAGzippedBody(t *testing.T) {
	s := newDefault(t)
	r := request(gzipped(t, formattest.Request(formattest.Report(t, sample))))
	r.Header.Set("Content-Encoding", "gzip")

	rec := send(s, r)

	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	require.Len(t, s.writer.reports, 1)
	assert.Equal(t, "0.15.0", s.writer.reports[0].GetVersion())
}

func TestReceive_WithoutTheEdgeSecretIs403(t *testing.T) {
	for name, header := range map[string]string{"missing": "", "wrong": "not-the-secret"} {
		t.Run(name, func(t *testing.T) {
			s := newDefault(t)
			r := sampleRequest(t)
			r.Header.Set("Bento-Edge-Secret", header)

			rec := send(s, r)

			assert.Equal(t, http.StatusForbidden, rec.Code)
			assert.Empty(t, s.writer.reports)
		})
	}
}

func TestReceive_BodyOverMaxBodyIs413(t *testing.T) {
	s := newDefault(t)
	body := formattest.Request(bytes.Repeat([]byte{0}, receive.MaxBody))

	rec := send(s, request(body))

	assert.Equal(t, http.StatusRequestEntityTooLarge, rec.Code)
}

func TestReceive_BodyOverMaxBodyWithoutContentLengthIs413(t *testing.T) {
	s := newDefault(t)
	r := request(bytes.Repeat([]byte{0}, receive.MaxBody+1))
	r.ContentLength = -1

	rec := send(s, r)

	assert.Equal(t, http.StatusRequestEntityTooLarge, rec.Code)
}

func TestReceive_GzipOverTheUnzippedLimitIs413(t *testing.T) {
	s := newDefault(t)
	r := request(gzipped(t, bytes.Repeat([]byte{0}, receive.MaxUnzipped+1)))
	r.Header.Set("Content-Encoding", "gzip")

	rec := send(s, r)

	assert.Equal(t, http.StatusRequestEntityTooLarge, rec.Code)
}

func TestReceive_KeepsNoBytesTheFormatDoesntName(t *testing.T) {
	s := newDefault(t)
	report := formattest.Report(t, sample)
	junked := protowire.AppendTag(append([]byte(nil), report...), 999, protowire.BytesType)
	junked = protowire.AppendBytes(junked, make([]byte, receive.MaxUnzipped-len(report)-16))
	r := request(gzipped(t, formattest.Request(junked)))
	r.Header.Set("Content-Encoding", "gzip")

	rec := send(s, r)

	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	require.Len(t, s.writer.reports, 1)
	assert.Equal(t, report, s.writer.reports[0].GetRaw())
}

func TestReceive_ALocalReportOverTheUnzippedLimitIs413(t *testing.T) {
	s := newDefault(t)
	report := formattest.Report(t, formattest.InstallID+"\nbento_version { local: true }")
	report = protowire.AppendTag(report, 999, protowire.BytesType)
	report = protowire.AppendBytes(report, make([]byte, receive.MaxUnzipped))
	r := request(gzipped(t, formattest.Request(report)))
	r.Header.Set("Content-Encoding", "gzip")

	rec := send(s, r)

	assert.Equal(t, http.StatusRequestEntityTooLarge, rec.Code)
	assert.Empty(t, s.writer.reports)
}

func TestReceive_NotAReportIs400(t *testing.T) {
	for name, body := range map[string][]byte{
		"text":                   []byte("hello, this is not a report"),
		"empty":                  nil,
		"no install id":          formattest.Request(formattest.Report(t, `part: 1`)),
		"a version no bento has": formattest.Request(formattest.Report(t, formattest.InstallID+"\nbento_version { major: 4000000000 }")),
		"short install id":       formattest.Request(formattest.Report(t, `install_id: "\x01"`)),
	} {
		t.Run(name, func(t *testing.T) {
			s := newDefault(t)

			rec := send(s, request(body))

			assert.Equal(t, http.StatusBadRequest, rec.Code)
			assert.Empty(t, s.writer.reports)
		})
	}
}

func TestReceive_ReportTheFormatCantReadIs400(t *testing.T) {
	s := newDefault(t)
	raw := formattest.Report(t, formattest.InstallID)
	raw = append(raw, 0xa2, 0x01, 0x01, 0x08)

	rec := send(s, request(formattest.Request(raw)))

	assert.Equal(t, http.StatusBadRequest, rec.Code)
	assert.Empty(t, s.writer.reports)
}

func TestReceive_OtherContentTypeIs415(t *testing.T) {
	s := newDefault(t)
	r := sampleRequest(t)
	r.Header.Set("Content-Type", "application/json")

	rec := send(s, r)

	assert.Equal(t, http.StatusUnsupportedMediaType, rec.Code)
}

func TestReceive_OtherMethodIs405(t *testing.T) {
	s := newDefault(t)
	r := sampleRequest(t)
	r.Method = http.MethodGet

	rec := send(s, r)

	assert.Equal(t, http.StatusMethodNotAllowed, rec.Code)
}

func TestReceive_Over60ReportsAnHourIs429(t *testing.T) {
	s := newDefault(t)
	for range 60 {
		require.Equal(t, http.StatusOK, send(s, sampleRequest(t)).Code)
	}

	rec := send(s, sampleRequest(t))

	assert.Equal(t, http.StatusTooManyRequests, rec.Code)
	assert.Len(t, s.writer.reports, 60)
}

func TestReceive_FormatThatCantBeFetchedIs503(t *testing.T) {
	s := newSetup(t, fetcher{err: errors.New("github is down")}, 60)

	rec := send(s, sampleRequest(t))

	assert.Equal(t, http.StatusServiceUnavailable, rec.Code)
	assert.Empty(t, s.writer.reports)
	assert.Contains(t, s.stats.Take().LastError["format_fetch"], "github is down")
}

func TestReceive_VersionWithoutAFormatIsKeptRaw(t *testing.T) {
	s := newSetup(t, fetcher{err: fmt.Errorf("%w: 404", format.ErrMissing)}, 60)
	raw := formattest.Report(t, sample)

	rec := send(s, request(formattest.Request(raw)))

	require.Equal(t, http.StatusOK, rec.Code)
	require.Len(t, s.writer.reports, 1)
	row := s.writer.reports[0]
	assert.Equal(t, raw, row.GetRaw())
	assert.Equal(t, "0.15.0", row.GetVersion())
	assert.Equal(t, formattest.InstallIDHex, row.GetInstallId())
	assert.Nil(t, row.Report)
	assert.Nil(t, row.Counters)
	assert.Equal(t, "TRIGGER_DAILY", row.GetTrigger(), "the envelope's names, without the format")
	assert.Empty(t, s.writer.paths)
}

func TestReceive_ALocalBuildsReportIsKeptRawAsLocal(t *testing.T) {
	s := newSetup(t, fetcher{err: errors.New("no format is fetched for a local build")}, 60)
	raw := formattest.Report(t, strings.Replace(sample, "bento_version { major: 0 minor: 15 patch: 0 }", "bento_version { local: true }", 1))

	rec := send(s, request(formattest.Request(raw)))

	require.Equal(t, http.StatusOK, rec.Code)
	require.Len(t, s.writer.reports, 1)
	row := s.writer.reports[0]
	assert.Equal(t, "local", row.GetVersion())
	assert.Equal(t, raw, row.GetRaw())
	assert.Nil(t, row.Counters)
	assert.Empty(t, s.writer.paths)
	assert.Empty(t, s.stats.Take().LastError, "no failure")
}

func TestReceive_BigQueryFailingIs503(t *testing.T) {
	s := newDefault(t)
	s.writer.reportErr = errors.New("bigquery is down")

	rec := send(s, sampleRequest(t))

	assert.Equal(t, http.StatusServiceUnavailable, rec.Code)
}

func TestReceive_KeepsOnlyACountryOfTwoCapitals(t *testing.T) {
	for header, want := range map[string]*string{
		"PL":  proto.String("PL"),
		"XX":  proto.String("XX"),
		"":    nil,
		"pl":  nil,
		"T1":  nil,
		"POL": nil,
		"P":   nil,
	} {
		t.Run(header, func(t *testing.T) {
			s := newDefault(t)
			r := sampleRequest(t)
			r.Header.Set("Bento-Country", header)

			rec := send(s, r)

			require.Equal(t, http.StatusOK, rec.Code)
			assert.Equal(t, want, s.writer.reports[0].Country)
		})
	}
}

func TestReceive_WritesAVersionsPathsOnce(t *testing.T) {
	s := newDefault(t)

	send(s, sampleRequest(t))
	send(s, sampleRequest(t))

	require.Len(t, s.writer.paths, 1)
	rows := s.writer.paths[0]
	assert.Greater(t, len(rows), 1000)
	var paths []string
	for _, r := range rows {
		assert.Equal(t, "0.15.0", r.GetVersion())
		paths = append(paths, r.GetPath())
	}
	assert.Contains(t, paths, "agents.closed")
	assert.Contains(t, paths, "languages.edited.GO")
}

func TestReceive_PathsThatFailedAreWrittenWithTheNextReport(t *testing.T) {
	s := newDefault(t)
	s.writer.pathsErr = errors.New("bigquery is down")
	first := send(s, sampleRequest(t))
	s.writer.pathsErr = nil

	send(s, sampleRequest(t))
	send(s, sampleRequest(t))

	assert.Equal(t, http.StatusOK, first.Code, "the report was kept all the same")
	assert.Len(t, s.writer.paths, 2)
}

func TestStats_SummaryHoldsNoReportsText(t *testing.T) {
	s := newDefault(t)
	send(s, sampleRequest(t))
	send(s, request([]byte("not a report")))

	sum := s.stats.Take()

	assert.Equal(t, 2, sum.Reports)
	assert.Equal(t, 1, sum.Rows)
	assert.Equal(t, map[string]int{"bad_report": 1}, sum.Errors)
	assert.Empty(t, sum.LastError)
}

func TestStats_LogWritesOneLineOfCountsWithoutIDs(t *testing.T) {
	s := newDefault(t)
	send(s, sampleRequest(t))
	var out bytes.Buffer
	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	s.stats.Log(ctx, slog.New(slog.NewJSONHandler(&out, nil)), time.Hour)

	line := out.String()
	assert.Contains(t, line, `"reports":1`)
	assert.Contains(t, line, `"rows":1`)
	assert.NotContains(t, line, formattest.InstallIDHex)
	assert.Equal(t, 1, bytes.Count(out.Bytes(), []byte("\n")))
}

func TestStats_LogWritesNothingForAQuietMinute(t *testing.T) {
	s := newDefault(t)
	var out bytes.Buffer
	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	s.stats.Log(ctx, slog.New(slog.NewJSONHandler(&out, nil)), time.Hour)

	assert.Empty(t, out.String())
}

func TestReceive_OtherContentEncodingIs415(t *testing.T) {
	s := newDefault(t)
	r := sampleRequest(t)
	r.Header.Set("Content-Encoding", "br")

	rec := send(s, r)

	assert.Equal(t, http.StatusUnsupportedMediaType, rec.Code)
}

func counters(row *rowpb.ReportRow) []string {
	var out []string
	for _, c := range row.GetCounters() {
		out = append(out, fmt.Sprintf("%s %s %d", c.GetActor(), c.GetPath(), c.GetN()))
	}
	return out
}

func gzipped(t *testing.T, b []byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	w := gzip.NewWriter(&buf)
	_, err := w.Write(b)
	require.NoError(t, err)
	require.NoError(t, w.Close())
	return buf.Bytes()
}

type budget struct{ spent []int }

func (b *budget) Spend(n int) bool {
	b.spent = append(b.spent, n)
	return false
}

func TestReceive_OverTheInstancesBytesIs429AndWritesNothing(t *testing.T) {
	now := func() time.Time { return received }
	w := &fakeWriter{}
	b := &budget{}
	h := receive.New(receive.Config{
		EdgeSecret: secret,
		Formats:    format.NewCache(fetcher{format: formattest.Binary}, now),
		Writer:     w,
		Limiter:    ratelimit.New(60, time.Hour, 100, now),
		Budget:     b,
		Stats:      receive.NewStats(),
		Now:        now,
	})
	rec := httptest.NewRecorder()

	h.ServeHTTP(rec, sampleRequest(t))

	assert.Equal(t, http.StatusTooManyRequests, rec.Code)
	assert.Empty(t, w.reports)
	require.Len(t, b.spent, 1)
	assert.Greater(t, b.spent[0], len(formattest.Report(t, sample)), "the row's bytes, raw and the rest")
}
