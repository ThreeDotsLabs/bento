package said

import (
	"encoding/json"
	"regexp"
	"strconv"
	"strings"
)

var limaSignOffs = []signOff{
	{name: "lima's status", line: regexp.MustCompile(`level=fatal msg="(exiting|degraded), status=\{|^FATA\[\d+\] (exiting|degraded), status=\{|^\{.*"level":"fatal".*"msg":"(exiting|degraded), status=\{`)},
	{name: "logrus's progress", line: regexp.MustCompile(`^(time="[^"]*" )?level=(info|debug|trace) msg=|^(INFO|DEBU|TRAC)\[\d+\] |^\{.*"level":"(info|debug|trace)"`)},
}

var limaMarks = []mark{
	{name: "logrus's error", line: regexp.MustCompile(`\blevel=(error|fatal) |^(ERRO|FATA)\[\d+\] |^\{.*"level":"(error|fatal)"`), rank: marked},
}

var logrusLevel = regexp.MustCompile(`^(time="[^"]*" )?level=\w+ msg=`)

var logrusTerminal = regexp.MustCompile(`^(PANI|FATA|ERRO|WARN|INFO|DEBU|TRAC)\[\d+\]\s+`)

func logrusMsg(l string) string {
	if loc := logrusTerminal.FindStringIndex(l); loc != nil {
		return l[loc[1]:]
	}
	if m, ok := logrusJSON(l); ok {
		return m
	}
	loc := logrusLevel.FindStringIndex(l)
	if loc == nil {
		return l
	}
	rest := l[loc[1]:]
	q, err := strconv.QuotedPrefix(rest)
	if err != nil {
		msg, fields, _ := strings.Cut(rest, " ")
		return strings.TrimSpace(msg + " " + fields)
	}
	msg, _ := strconv.Unquote(q)
	return strings.TrimSpace(msg + " " + strings.TrimSpace(rest[len(q):]))
}

func logrusJSON(l string) (string, bool) {
	if !strings.HasPrefix(l, "{") || !strings.Contains(l, `"level":`) {
		return "", false
	}
	var e struct {
		Level string `json:"level"`
		Msg   string `json:"msg"`
		Error string `json:"error"`
	}
	if json.Unmarshal([]byte(l), &e) != nil || e.Level == "" || e.Msg == "" {
		return "", false
	}
	if e.Error != "" {
		return e.Msg + " error=" + strconv.Quote(e.Error), true
	}
	return e.Msg, true
}
