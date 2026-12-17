package mcp

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"maps"
	"math"
	"slices"
	"strings"
	"unicode/utf8"
)

type Transport string

const (
	HTTP  Transport = "http"
	SSE   Transport = "sse"
	Stdio Transport = "stdio"
)

type Source string

const (
	FromProject Source = "project"
	FromUser    Source = "user"
	FromLocal   Source = "local"
	FromBento   Source = "bento"
	FromSandbox Source = "sandbox"
)

type Server struct {
	Name                 string
	Source               Source
	Transport            Transport
	URL                  string
	Headers              map[string]string
	Command              string
	Args                 []string
	Env                  map[string]string
	OAuth                *App
	File                 string
	raw                  json.RawMessage
	odd, oddField, extra string
}

func (s Server) Remote() bool { return s.Transport == HTTP || s.Transport == SSE }

func (s Server) Hash() string {
	h := sha256.New()
	field := func(tag string, parts ...string) {
		fmt.Fprintf(h, "%s %d\n", tag, len(parts))
		for _, p := range parts {
			fmt.Fprintf(h, "%d %s\n", len(p), p)
		}
	}
	pairs := func(m map[string]string) []string {
		out := make([]string, 0, 2*len(m))
		for _, k := range slices.Sorted(maps.Keys(m)) {
			out = append(out, k, m[k])
		}
		return out
	}
	field("mcp-definition", "2")
	field("transport", string(s.Transport))
	field("url", s.URL)
	field("command", s.Command)
	field("args", s.Args...)
	field("headers", pairs(s.Headers)...)
	field("env", pairs(s.Env)...)
	if s.extra != "" {
		field("extra", s.extra)
	}
	return hex.EncodeToString(h.Sum(nil))
}

func (s Server) Malformed() string {
	bad := func(k string) bool {
		return strings.ContainsFunc(k, func(r rune) bool { return r < 0x20 || r == 0x7f || r >= 0x80 && r <= 0x9f })
	}
	if bad(s.Name) {
		return WhyBadKey
	}
	for _, m := range []map[string]string{s.Headers, s.Env} {
		for k := range m {
			if bad(k) {
				return WhyBadKey
			}
		}
	}
	if s.odd != "" {
		return s.odd
	}
	seen := map[string]bool{}
	for k, v := range s.Headers {
		if !headerName(k) || strings.ContainsFunc(v, func(r rune) bool { return r < 0x20 && r != '\t' || r == 0x7f }) {
			return WhyBadHeader
		}
		if l := strings.ToLower(k); seen[l] {
			return WhyTwoHeaders
		} else {
			seen[l] = true
		}
	}
	return ""
}

func (s Server) MalformedField() string {
	if s.Malformed() == s.odd {
		return s.oddField
	}
	return ""
}

func headerName(k string) bool {
	if k == "" {
		return false
	}
	for _, r := range k {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9':
		case strings.ContainsRune("!#$%&'*+-.^_`|~", r):
		default:
			return false
		}
	}
	return true
}

func (s Server) Host() string {
	if !s.Remote() {
		return ""
	}
	u := ShownAddress(s.Source, s.URL)
	if i := strings.Index(u, "://"); i >= 0 {
		u = u[i+3:]
	}
	if i := strings.IndexAny(u, "/?#"); i >= 0 {
		u = u[:i]
	}
	return u
}

func (s Server) CommandLine() string {
	if s.Remote() {
		return ""
	}
	return strings.TrimSpace(strings.Join(append([]string{s.Command}, s.Args...), " "))
}

func (s Server) Sends() string {
	shown := func(v string) string {
		if !variable.MatchString(v) {
			return "a value written in its file"
		}
		return v
	}
	var parts []string
	for _, k := range slices.Sorted(maps.Keys(s.Headers)) {
		parts = append(parts, k+": "+shown(s.Headers[k]))
	}
	for _, k := range slices.Sorted(maps.Keys(s.Env)) {
		parts = append(parts, k+"="+shown(s.Env[k]))
	}
	named := func(text, where string) {
		for _, m := range variable.FindAllString(text, -1) {
			if p := m + " in its " + where; !slices.Contains(parts, p) {
				parts = append(parts, p)
			}
		}
	}
	if s.Source != FromSandbox {
		named(s.URL, "address")
	}
	for _, a := range s.Args {
		named(a, "arguments")
	}
	return strings.Join(parts, " · ")
}

func ShownAddress(src Source, url string) string {
	if src == FromSandbox {
		return Shown(url)
	}
	return url
}

var (
	definitionFields = []string{"type", "url", "headers", "command", "args", "env", "oauth"}
	oauthFields      = []string{"clientId", "clientSecret", "callbackPort"}
)

func objectKeys(raw []byte) ([]string, bool) {
	d := json.NewDecoder(bytes.NewReader(raw))
	if t, err := d.Token(); err != nil || t != json.Delim('{') {
		return nil, false
	}
	var keys []string
	for d.More() {
		t, err := d.Token()
		k, isKey := t.(string)
		if err != nil || !isKey {
			return nil, false
		}
		var skip json.RawMessage
		if d.Decode(&skip) != nil {
			return nil, false
		}
		keys = append(keys, k)
	}
	return keys, true
}

func oddKeys(raw []byte, known []string) (why, field string) {
	keys, ok := objectKeys(raw)
	if !ok {
		return "", ""
	}
	seen := map[string]bool{}
	for _, k := range keys {
		if seen[k] {
			return WhyKeyTwoWays, k
		}
		seen[k] = true
	}
	for _, k := range keys {
		if known == nil || slices.Contains(known, k) {
			continue
		}
		for _, f := range known {
			if strings.EqualFold(k, f) {
				return WhyKeyTwoWays, k
			}
		}
		return WhyUnknownField, k
	}
	return "", ""
}

func exactly(raw []byte, fields map[string]any, strictNull bool) bool {
	var obj map[string]json.RawMessage
	if json.Unmarshal(raw, &obj) != nil || obj == nil {
		return false
	}
	for k, dst := range fields {
		if v, ok := obj[k]; ok {
			if string(v) == "null" && !strictNull {
				continue
			}
			if string(v) == "null" || json.Unmarshal(v, dst) != nil {
				return false
			}
		}
	}
	return true
}

type member struct {
	name  string
	key   []byte
	value json.RawMessage
}

func members(raw []byte) ([]member, bool) {
	d := json.NewDecoder(bytes.NewReader(raw))
	if t, err := d.Token(); err != nil || t != json.Delim('{') {
		return nil, false
	}
	var out []member
	for d.More() {
		from := d.InputOffset()
		t, err := d.Token()
		name, isKey := t.(string)
		if err != nil || !isKey {
			return nil, false
		}
		key := bytes.TrimLeft(raw[from:d.InputOffset()], " \t\r\n,")
		var v json.RawMessage
		if d.Decode(&v) != nil {
			return nil, false
		}
		out = append(out, member{name: name, key: key, value: v})
	}
	return out, true
}

func loneSurrogate(text []byte) bool {
	hex4 := func(i int) (rune, bool) {
		if i+6 > len(text) || text[i] != '\\' || text[i+1] != 'u' {
			return 0, false
		}
		var r rune
		for _, c := range text[i+2 : i+6] {
			switch {
			case c >= '0' && c <= '9':
				r = r*16 + rune(c-'0')
			case c >= 'a' && c <= 'f':
				r = r*16 + rune(c-'a'+10)
			case c >= 'A' && c <= 'F':
				r = r*16 + rune(c-'A'+10)
			default:
				return 0, false
			}
		}
		return r, true
	}
	for i := 0; i < len(text); i++ {
		if text[i] != '\\' || i+1 >= len(text) {
			continue
		}
		if text[i+1] != 'u' {
			i++
			continue
		}
		r, ok := hex4(i)
		switch {
		case !ok:
		case r >= 0xD800 && r <= 0xDBFF:
			if lo, ok := hex4(i + 6); ok && lo >= 0xDC00 && lo <= 0xDFFF {
				i += 11
				continue
			}
			return true
		case r >= 0xDC00 && r <= 0xDFFF:
			return true
		}
		i += 5
	}
	return false
}

func ParseServers(raw json.RawMessage, src Source) []Server {
	ms, ok := members(raw)
	if len(raw) == 0 || !ok {
		return nil
	}
	reviewed := src == FromProject || src == FromSandbox
	var whole string
	byName := map[string]json.RawMessage{}
	for _, m := range ms {
		if loneSurrogate(m.key) {
			whole = WhyUnread
		}
		byName[m.name] = m.value
	}
	if whole == "" {
		whole, _ = oddKeys(raw, nil)
	}
	var out []Server
	for _, name := range slices.Sorted(maps.Keys(byName)) {
		s, read := readDefinition(name, byName[name], src)
		switch {
		case !read && !reviewed:
			continue
		case !read:
			s = Server{Name: name, Source: src, odd: WhyUnread}
		}
		if whole != "" {
			s.odd, s.oddField = whole, ""
		}
		s.raw = byName[name]
		out = append(out, s)
	}
	return out
}

func readDefinition(name string, def json.RawMessage, src Source) (Server, bool) {
	var (
		typ, url, command string
		headers, env      map[string]string
		args              []string
		oauth             json.RawMessage
	)
	reviewed := src == FromProject || src == FromSandbox
	if !exactly(def, map[string]any{"type": &typ, "url": &url, "headers": &headers, "command": &command, "args": &args, "env": &env}, reviewed) {
		return Server{}, false
	}
	if !exactly(def, map[string]any{"oauth": &oauth}, false) {
		return Server{}, false
	}
	if loneSurrogate(def) {
		return Server{}, false
	}
	s := Server{Name: name, Source: src, URL: url, Headers: headers, Command: command, Args: args, Env: env}
	s.odd, s.oddField = oddKeys(def, definitionFields)
	var obj map[string]json.RawMessage
	_ = json.Unmarshal(def, &obj)
	var extra bytes.Buffer
	for _, k := range slices.Sorted(maps.Keys(obj)) {
		if !slices.Contains(definitionFields, k) {
			fmt.Fprintf(&extra, "%d %s ", len(k), k)
			_ = json.Compact(&extra, obj[k])
			extra.WriteByte('\n')
		}
	}
	s.extra = extra.String()
	for _, f := range []string{"headers", "env"} {
		if v, ok := obj[f]; ok && s.odd == "" {
			s.odd, s.oddField = oddKeys(v, nil)
		}
	}
	if len(oauth) > 0 && string(oauth) != "null" {
		if s.odd == "" {
			s.odd, s.oddField = oddKeys(oauth, oauthFields)
		}
		var app struct {
			ClientID, ClientSecret string
			CallbackPort           json.Number
		}
		if !exactly(oauth, map[string]any{"clientId": &app.ClientID, "clientSecret": &app.ClientSecret, "callbackPort": &app.CallbackPort}, reviewed) {
			return Server{}, false
		}
		port := 0
		if app.CallbackPort != "" {
			f, err := app.CallbackPort.Float64()
			if err != nil || f != math.Trunc(f) || f < 0 || f > 65535 {
				return Server{}, false
			}
			port = int(f)
		}
		if strings.TrimSpace(app.ClientID) != "" {
			s.OAuth = &App{ClientID: strings.TrimSpace(app.ClientID), Secret: app.ClientSecret, Port: port, From: AppFromConfig}
			if src == FromSandbox {
				s.OAuth.From = AppFromSandbox
			}
		}
	}
	switch typ {
	case "http", "streamable-http":
		s.Transport = HTTP
	case "sse":
		s.Transport = SSE
	case "stdio":
		s.Transport = Stdio
	case "ws":
		if s.odd == "" {
			s.odd = WhyWebSocket
		}
		s.Transport = HTTP
	case "":
		if url != "" && reviewed {
			return Server{}, false
		}
		s.Transport = Stdio
		if url != "" {
			s.Transport = HTTP
		}
	default:
		return Server{}, false
	}
	if s.odd == "" && url != "" && command != "" {
		s.odd = WhyAddressAndCommand
	}
	return s, true
}

const FileRow = ".mcp.json"

func ParseMCPJSON(b []byte) []Server {
	b = bytes.TrimPrefix(b, []byte("\xef\xbb\xbf"))
	unread := []Server{{Name: FileRow, Source: FromProject, odd: WhyFileUnread}}
	var top map[string]json.RawMessage
	if err := json.Unmarshal(b, &top); err != nil {
		if strings.Contains(err.Error(), "exceeded max depth") {
			return unread
		}
		return nil
	}
	out := ParseServers(top["mcpServers"], FromProject)
	keys, _ := objectKeys(b)
	n := 0
	for _, k := range keys {
		if strings.EqualFold(k, "mcpServers") {
			n++
		}
	}
	if n > 1 {
		for i := range out {
			out[i].odd, out[i].oddField = WhyKeyTwoWays, "mcpServers"
		}
	}
	if !utf8.Valid(b) || loneSurrogate(b) {
		for i := range out {
			out[i].odd, out[i].oddField = WhyFileUnread, ""
		}
		if len(out) == 0 {
			return unread
		}
	}
	return out
}

func (s Server) Definition() json.RawMessage { return s.raw }

type File struct {
	Path   string
	Data   []byte
	Unread bool
}

func ParseMCPJSONFiles(files []File) []Server {
	var out []Server
	seen := map[string]bool{}
	for _, f := range files {
		servers := ParseMCPJSON(f.Data)
		if f.Unread {
			servers = []Server{{Name: FileRow, Source: FromProject, odd: WhyFileUnread}}
		}
		for _, s := range servers {
			if seen[s.Name] {
				continue
			}
			seen[s.Name] = true
			s.File = f.Path
			out = append(out, s)
		}
	}
	return out
}

func Shown(s string) string {
	return variable.ReplaceAllStringFunc(s, func(m string) string {
		if parts := variable.FindStringSubmatch(m); parts[2] != "" {
			return parts[3]
		}
		return m
	})
}
