package analytics

import (
	"cmp"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"

	"github.com/ThreeDotsLabs/bento/internal/analytics/reportpb"
)

const lineWidth = 100

type Shown struct {
	Text     string
	Balloons map[int]Balloon
}

type Balloon struct {
	Column int
	Says   string
}

func Text(m proto.Message) string {
	var w textWriter
	w.message(m.ProtoReflect(), "")
	return w.text.String()
}

func Show(m proto.Message) Shown {
	var w textWriter
	w.message(m.ProtoReflect(), "")
	return Shown{Text: w.shown.String(), Balloons: w.balloons}
}

type textWriter struct {
	text, shown strings.Builder
	n           int
	balloons    map[int]Balloon
}

func (w *textWriter) line(s string) {
	w.text.WriteString(s + "\n")
	w.shown.WriteString(s + "\n")
	w.n++
}

func (w *textWriter) balloonLine(s, code string, column int, says string) {
	if w.balloons == nil {
		w.balloons = map[int]Balloon{}
	}
	w.balloons[w.n] = Balloon{Column: column, Says: says}
	w.text.WriteString(s + "\n")
	w.shown.WriteString(code + "\n")
	w.n++
}

type line struct {
	code    string
	comment string
	balloon string
	aligns  bool
	opens   protoreflect.Message
}

func (w *textWriter) message(m protoreflect.Message, indent string) {
	lines := linesOf(m, indent)
	for i, l := range lines {
		whole := indent + l.code
		if l.comment != "" {
			whole = fmt.Sprintf("%s%-*s  # %s", indent, commentAt(lines, i), l.code, l.comment)
		}
		switch {
		case l.opens != nil:
			w.line(whole + " {")
			w.message(l.opens, indent+"  ")
			w.line(indent + "}")
		case l.comment != "" || l.balloon != "":
			w.balloonLine(whole, indent+l.code, len(indent)+commentAt(lines, i)+2, cmp.Or(l.balloon, l.comment))
		default:
			w.line(whole)
		}
	}
}

func commentAt(lines []line, i int) int {
	if !lines[i].aligns {
		return len(lines[i].code)
	}
	from, to := i, i
	for from > 0 && lines[from-1].aligns {
		from--
	}
	for to+1 < len(lines) && lines[to+1].aligns {
		to++
	}
	at := 0
	for _, l := range lines[from : to+1] {
		at = max(at, len(l.code))
	}
	return at
}

func linesOf(m protoreflect.Message, indent string) []line {
	var out []line
	for _, f := range fieldsOf(m) {
		switch {
		case f.fd.IsMap():
			out = append(out, mapLines(f.fd, f.v.Map())...)
		case f.fd.IsList():
			l := f.v.List()
			for i := range l.Len() {
				li := lineOf(f.fd, l.Get(i), indent)
				if says, ok := numberMeans[f.fd.FullName()]; ok {
					li.balloon = fmt.Sprintf(says, l.Get(i).Uint())
				}
				out = append(out, li)
			}
		default:
			out = append(out, lineOf(f.fd, f.v, indent))
		}
	}
	return out
}

func mapLines(fd protoreflect.FieldDescriptor, m protoreflect.Map) []line {
	var keys []protoreflect.MapKey
	m.Range(func(k protoreflect.MapKey, _ protoreflect.Value) bool {
		keys = append(keys, k)
		return true
	})
	slices.SortFunc(keys, func(a, b protoreflect.MapKey) int { return cmp.Compare(a.Value().Uint(), b.Value().Uint()) })
	var out []line
	for _, k := range keys {
		code := fmt.Sprintf("%s { key: %s value: %s }", fd.Name(), scalarText(fd.MapKey(), k.Value()), scalarText(fd.MapValue(), m.Get(k)))
		out = append(out, line{code: code})
	}
	return out
}

var numberMeans = map[protoreflect.FullName]string{
	"bento.reports.v1.DemoUsage.furthest_scene": "scene %d of this version's demo · the furthest one run got",
}

func lineOf(fd protoreflect.FieldDescriptor, v protoreflect.Value, indent string) line {
	name := string(fd.Name())
	switch fd.Kind() {
	case protoreflect.MessageKind:
		m := v.Message()
		if one, ok := oneLine(m); ok && len(indent)+len(name)+len(one)+1 <= lineWidth {
			return line{code: name + " " + one, comment: when(m), balloon: cmp.Or(withoutPatch(m), bentosOwnCode(m))}
		}
		return line{code: name, opens: m}
	case protoreflect.EnumKind:
		n := v.Enum()
		label := enumName(fd.Enum(), n)
		return line{code: name + ": " + strconv.Itoa(int(n)), comment: label, balloon: enumBalloon(fd.Enum(), n, label), aligns: true}
	}
	if rng, ok := roundedRange(fd, v); ok {
		return line{code: name + ": " + scalarText(fd, v), comment: rng, balloon: rng + " · rounded down, never the exact number, so it's harder to fingerprint your Mac", aligns: true}
	}
	return line{code: name + ": " + scalarText(fd, v)}
}

func oneLine(m protoreflect.Message) (string, bool) {
	var parts []string
	for _, f := range fieldsOf(m) {
		if f.fd.IsList() || f.fd.Kind() == protoreflect.MessageKind || f.fd.Kind() == protoreflect.EnumKind || isRounded(f.fd) {
			return "", false
		}
		parts = append(parts, string(f.fd.Name())+": "+scalarText(f.fd, f.v))
	}
	if len(parts) == 0 {
		return "{}", true
	}
	return "{ " + strings.Join(parts, " ") + " }", true
}

func when(m protoreflect.Message) string {
	d := m.Descriptor()
	if d.FullName() != "google.protobuf.Timestamp" {
		return ""
	}
	secs := m.Get(d.Fields().ByName("seconds")).Int()
	return time.Unix(secs, 0).Local().Format("15:04 Jan 2")
}

func enumBalloon(e protoreflect.EnumDescriptor, n protoreflect.EnumNumber, label string) string {
	if e.Values().ByNumber(n) == nil {
		return label
	}
	if why, ok := whySent[reportpb.Trigger(n)]; ok && e.FullName() == triggerEnum {
		return fmt.Sprintf("%d = %s (enum) · %s · only the number is sent, no strings sent by design", n, label, why)
	}
	return fmt.Sprintf("%d = %s (enum) · only the number is sent, no strings sent by design", n, label)
}

var triggerEnum = (reportpb.Trigger)(0).Descriptor().FullName()

var whySent = map[reportpb.Trigger]string{
	reportpb.Trigger_TRIGGER_DAILY:           "sent once a day",
	reportpb.Trigger_TRIGGER_QUIT:            "sent when you quit",
	reportpb.Trigger_TRIGGER_FAILURE:         "sent after something failed, so we can fix it right away",
	reportpb.Trigger_TRIGGER_ONBOARDING_DONE: "sent when your first agent finished its first turn, so getting started stays smooth for everyone after you",
	reportpb.Trigger_TRIGGER_UNEXPECTED_QUIT: "what bento counted before it crashed, was force-quit or the Mac went off, sent at the next start so we see what led to it and fix it",
}

type rounding struct {
	unit string
	next func(uint64) uint64
}

var rounded = map[protoreflect.FullName]rounding{
	"bento.reports.v1.Machine.memory_gb":                 {"GB", nextPowerOfTwo},
	"bento.reports.v1.Machine.cores":                     {"", nextPowerOfTwo},
	"bento.reports.v1.Machine.cpu_speed_ms":              {"ms for one core to search 1 MB", nextSpeedStep},
	"bento.reports.v1.Setup.spaces":                      {"", nextPowerOfTwo},
	"bento.reports.v1.Setup.remote_environments":         {"", nextPowerOfTwo},
	"bento.reports.v1.SpaceNetwork.spaces":               {"", nextPowerOfTwo},
	"bento.reports.v1.RemoteEnvironmentClasses.weaker":   {"", nextPowerOfTwo},
	"bento.reports.v1.RemoteEnvironmentClasses.alike":    {"", nextPowerOfTwo},
	"bento.reports.v1.RemoteEnvironmentClasses.stronger": {"", nextPowerOfTwo},
}

func isRounded(fd protoreflect.FieldDescriptor) bool {
	_, ok := rounded[fd.FullName()]
	return ok
}

func roundedRange(fd protoreflect.FieldDescriptor, v protoreflect.Value) (string, bool) {
	r, ok := rounded[fd.FullName()]
	if !ok {
		return "", false
	}
	n := v.Uint()
	var says string
	switch next := r.next(n); {
	case n == 0:
		says = "under 1"
	case next-1 == n:
		says = strconv.FormatUint(n, 10)
	default:
		says = fmt.Sprintf("%d–%d", n, next-1)
	}
	if r.unit != "" {
		says += " " + r.unit
	}
	return says, true
}

func withoutPatch(m protoreflect.Message) string {
	if m.Descriptor().FullName() != "bento.reports.v1.MajorMinor" {
		return ""
	}
	return "without the patch, so it's harder to fingerprint your Mac"
}

func bentosOwnCode(m protoreflect.Message) string {
	if m.Descriptor().FullName() != "bento.reports.v1.BentoSourceLine" {
		return ""
	}
	return "a line of bento's own source code, never of yours · file is the number of its path in bento's repository"
}

func enumName(e protoreflect.EnumDescriptor, n protoreflect.EnumNumber) string {
	v := e.Values().ByNumber(n)
	if v == nil {
		return "not in this version's format"
	}
	return strings.TrimPrefix(string(v.Name()), upperSnake(string(e.Name()))+"_")
}

func upperSnake(name string) string {
	var b strings.Builder
	for i, r := range name {
		if i > 0 && r >= 'A' && r <= 'Z' {
			b.WriteByte('_')
		}
		b.WriteRune(r)
	}
	return strings.ToUpper(b.String())
}

func scalarText(fd protoreflect.FieldDescriptor, v protoreflect.Value) string {
	switch fd.Kind() {
	case protoreflect.BytesKind:
		if b := v.Bytes(); len(b) == 16 {
			return uuidText(b)
		}
		var b strings.Builder
		for _, c := range v.Bytes() {
			fmt.Fprintf(&b, `\x%02x`, c)
		}
		return `"` + b.String() + `"`
	case protoreflect.StringKind:
		return strconv.Quote(v.String())
	case protoreflect.BoolKind:
		return strconv.FormatBool(v.Bool())
	case protoreflect.Int32Kind, protoreflect.Int64Kind, protoreflect.Sint32Kind, protoreflect.Sint64Kind, protoreflect.Sfixed32Kind, protoreflect.Sfixed64Kind:
		return strconv.FormatInt(v.Int(), 10)
	case protoreflect.FloatKind, protoreflect.DoubleKind:
		return strconv.FormatFloat(v.Float(), 'g', -1, 64)
	}
	return strconv.FormatUint(v.Uint(), 10)
}

func uuidText(b []byte) string {
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

type field struct {
	fd protoreflect.FieldDescriptor
	v  protoreflect.Value
}

func fieldsOf(m protoreflect.Message) []field {
	var out []field
	fields := m.Descriptor().Fields()
	for i := range fields.Len() {
		if fd := fields.Get(i); m.Has(fd) {
			out = append(out, field{fd, m.Get(fd)})
		}
	}
	return out
}
