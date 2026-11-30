package receive

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ThreeDotsLabs/bento/backend/analytics/internal/envelope"
	"github.com/ThreeDotsLabs/bento/backend/analytics/internal/format"
	"github.com/ThreeDotsLabs/bento/backend/analytics/internal/report"
	"github.com/ThreeDotsLabs/bento/backend/analytics/internal/rowpb"
)

const Method = "/bento.reports.v1.ReportService/SendReport"

const (
	MaxBody     = 32 << 10
	MaxUnzipped = 32 << 10
)

const (
	headerEdge    = "Bento-Edge-Secret"
	headerCountry = "Bento-Country"
)

type Writer interface {
	WriteReport(ctx context.Context, row *rowpb.ReportRow) error
	WritePaths(ctx context.Context, rows []*rowpb.PathRow) error
}

type Formats interface {
	Get(ctx context.Context, version string) (*format.Format, error)
}

type Limiter interface {
	Allow(installID [16]byte) bool
}

type Ceiling interface {
	Allow() bool
}

type Budget interface {
	Spend(n int) bool
}

type Config struct {
	EdgeSecret string
	Formats    Formats
	Writer     Writer
	Limiter    Limiter
	Ceiling    Ceiling
	Budget     Budget
	Stats      *Stats
	Now        func() time.Time
}

type Handler struct {
	edge    [sha256.Size]byte
	formats Formats
	writer  Writer
	limiter Limiter
	ceiling Ceiling
	budget  Budget
	stats   *Stats
	now     func() time.Time
	paths   pathsOnce
}

func New(c Config) http.Handler {
	h := &Handler{
		edge:    sha256.Sum256([]byte(c.EdgeSecret)),
		formats: c.Formats,
		writer:  c.Writer,
		limiter: c.Limiter,
		ceiling: c.Ceiling,
		budget:  c.Budget,
		stats:   c.Stats,
		now:     c.Now,
		paths:   pathsOnce{done: map[string]bool{}, busy: map[string]bool{}},
	}
	mux := http.NewServeMux()
	mux.Handle("POST "+Method, h)
	return mux
}

func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	h.stats.report()
	received := h.now()
	defer func() {
		if p := recover(); p != nil {
			h.fail(w, http.StatusInternalServerError, errPanic, fmt.Errorf("%v", p))
		}
	}()
	raw, env, ok := h.admit(w, r)
	if !ok {
		return
	}
	h.keep(w, r, raw, env, received)
}

func (h *Handler) admit(w http.ResponseWriter, r *http.Request) (raw []byte, env envelope.Envelope, ok bool) {
	got := sha256.Sum256([]byte(r.Header.Get(headerEdge)))
	if subtle.ConstantTimeCompare(got[:], h.edge[:]) != 1 {
		h.fail(w, http.StatusForbidden, errForbidden, nil)
		return nil, env, false
	}
	if h.ceiling != nil && !h.ceiling.Allow() {
		h.fail(w, http.StatusTooManyRequests, errRateLimited, nil)
		return nil, env, false
	}
	if mediaType(r.Header.Get("Content-Type")) != "application/proto" {
		h.fail(w, http.StatusUnsupportedMediaType, errUnsupported, nil)
		return nil, env, false
	}
	body, refusal := readBody(w, r)
	if refusal != nil {
		h.fail(w, refusal.status, refusal.kind, nil)
		return nil, env, false
	}
	raw, err := envelope.Report(body)
	if err == nil {
		env, err = envelope.Parse(raw)
	}
	if err != nil || !env.Version.Plausible() {
		h.fail(w, http.StatusBadRequest, errBadReport, nil)
		return nil, env, false
	}
	if !h.limiter.Allow(env.InstallID) {
		h.fail(w, http.StatusTooManyRequests, errRateLimited, nil)
		return nil, env, false
	}
	return raw, env, true
}

func (h *Handler) keep(w http.ResponseWriter, r *http.Request, raw []byte, env envelope.Envelope, received time.Time) {
	version := env.Version.String()
	row := envelopeRow(env, raw, received, r.Header.Get(headerCountry))
	var f *format.Format
	var err error
	if !env.Version.Local {
		f, err = h.formats.Get(r.Context(), version)
	}
	switch {
	case env.Version.Local:
	case errors.Is(err, format.ErrMissing):
		h.stats.fail(errNoFormat, err)
	case err != nil:
		h.fail(w, http.StatusServiceUnavailable, errFormatFetch, err)
		return
	default:
		d, err := report.Decode(f.Report, raw)
		if errors.Is(err, report.ErrTooLarge) {
			h.fail(w, http.StatusRequestEntityTooLarge, errTooLarge, nil)
			return
		}
		if err != nil {
			h.fail(w, http.StatusBadRequest, errDecode, nil)
			return
		}
		addDecoded(row, d)
	}

	if h.budget != nil && !h.budget.Spend(proto.Size(row)) {
		h.fail(w, http.StatusTooManyRequests, errOverBudget, nil)
		return
	}
	if err := h.writer.WriteReport(r.Context(), row); err != nil {
		h.fail(w, http.StatusServiceUnavailable, errWrite, err)
		return
	}
	h.stats.row()
	if f != nil {
		h.writePaths(r.Context(), version, f)
	}
	w.Header().Set("Content-Type", "application/proto")
	w.WriteHeader(http.StatusOK)
}

type refused struct {
	status int
	kind   string
}

var (
	tooLarge   = &refused{http.StatusRequestEntityTooLarge, errTooLarge}
	badBody    = &refused{http.StatusBadRequest, errBadReport}
	notEncoded = &refused{http.StatusUnsupportedMediaType, errUnsupported}
)

func readBody(w http.ResponseWriter, r *http.Request) ([]byte, *refused) {
	if r.ContentLength > MaxBody {
		return nil, tooLarge
	}
	b, err := io.ReadAll(http.MaxBytesReader(w, r.Body, MaxBody))
	if err != nil {
		if _, ok := errors.AsType[*http.MaxBytesError](err); ok {
			return nil, tooLarge
		}
		return nil, badBody
	}
	switch r.Header.Get("Content-Encoding") {
	case "", "identity":
		return b, nil
	case "gzip":
	default:
		return nil, notEncoded
	}
	zr, err := gzip.NewReader(bytes.NewReader(b))
	if err != nil {
		return nil, badBody
	}
	b, err = io.ReadAll(io.LimitReader(zr, MaxUnzipped+1))
	if err != nil {
		return nil, badBody
	}
	if len(b) > MaxUnzipped {
		return nil, tooLarge
	}
	return b, nil
}

func mediaType(contentType string) string {
	t, _, _ := strings.Cut(contentType, ";")
	return strings.ToLower(strings.TrimSpace(t))
}

func envelopeRow(env envelope.Envelope, raw []byte, received time.Time, country string) *rowpb.ReportRow {
	row := &rowpb.ReportRow{
		Day:        proto.Int32(int32(received.UTC().Unix() / (24 * 60 * 60))),
		ReceivedAt: proto.Int64(received.UnixMicro()),
		InstallId:  proto.String(hex.EncodeToString(env.InstallID[:])),
		LaunchId:   proto.String(fmt.Sprintf("%016x", env.LaunchID)),
		Part:       proto.Int64(int64(env.Part)),
		Version:    proto.String(env.Version.String()),
		Raw:        raw,
	}
	if inTimestampRange(env.SentAt) {
		row.SentAt = proto.Int64(env.SentAt.UnixMicro())
	}
	if isCountry(country) {
		row.Country = proto.String(country)
	}
	if name, ok := envelope.Triggers[env.Trigger]; ok {
		row.Trigger = proto.String(name)
	}
	if name, ok := envelope.Systems[env.OS]; ok {
		row.Os = proto.String(name)
	}
	return row
}

func addDecoded(row *rowpb.ReportRow, d report.Decoded) {
	row.Raw = d.Raw
	row.Trigger = proto.String(d.Trigger)
	row.Os = proto.String(d.OS)
	if d.JSON != nil {
		row.Report = proto.String(string(d.JSON))
	}
	for _, c := range d.Counters {
		counter := &rowpb.Counter{Path: proto.String(c.Path), N: proto.Int64(int64(c.N))}
		if c.Actor != "" {
			counter.Actor = proto.String(c.Actor)
		}
		row.Counters = append(row.Counters, counter)
	}
}

var (
	minTimestamp = time.Date(1, 1, 1, 0, 0, 0, 0, time.UTC)
	maxTimestamp = time.Date(10000, 1, 1, 0, 0, 0, 0, time.UTC)
)

func inTimestampRange(t time.Time) bool {
	return !t.IsZero() && !t.Before(minTimestamp) && t.Before(maxTimestamp)
}

func isCountry(s string) bool {
	return len(s) == 2 && 'A' <= s[0] && s[0] <= 'Z' && 'A' <= s[1] && s[1] <= 'Z'
}

func (h *Handler) writePaths(ctx context.Context, version string, f *format.Format) {
	if !h.paths.start(version) {
		return
	}
	paths, err := report.Paths(f.Report)
	if err != nil {
		h.paths.finish(version, true)
		h.stats.fail(errPathsWrite, err)
		return
	}
	rows := make([]*rowpb.PathRow, len(paths))
	for i, p := range paths {
		rows[i] = &rowpb.PathRow{Version: proto.String(version), Path: proto.String(p)}
	}
	err = h.writer.WritePaths(ctx, rows)
	h.paths.finish(version, err == nil)
	if err != nil {
		h.stats.fail(errPathsWrite, err)
		return
	}
	h.stats.paths(len(rows))
}

func (h *Handler) fail(w http.ResponseWriter, status int, kind string, err error) {
	h.stats.fail(kind, err)
	code := map[int]string{
		http.StatusBadRequest:            "invalid_argument",
		http.StatusForbidden:             "permission_denied",
		http.StatusRequestEntityTooLarge: "resource_exhausted",
		http.StatusUnsupportedMediaType:  "invalid_argument",
		http.StatusTooManyRequests:       "resource_exhausted",
		http.StatusInternalServerError:   "internal",
		http.StatusServiceUnavailable:    "unavailable",
	}[status]
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	fmt.Fprintf(w, `{"code":%q}`, code)
}
