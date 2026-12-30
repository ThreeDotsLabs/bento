package agent

import (
	"encoding/json"
	"maps"
	"slices"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/pelletier/go-toml/v2"
)

func ExplainControlledConfiguration(l Launch, from Provenance) []core.CommandLine {
	if _, native := nativeCodexCommand(l.Command); native {
		if from.Words == "" {
			from.Words = l.Command
		}
		l.CodexConfig = slices.Clone(l.CodexConfig)
		prepared, err := normalizeCodexCommand(l)
		if err != nil {
			return []core.CommandLine{{Text: "Cannot configure Codex: " + err.Error(), Why: "the requested native command cannot be controlled", Setting: core.CommandFromAgents}}
		}
		l = prepared
	}
	l.RemoteURL = ""
	lines := Explain(l.Invocation(from))
	for i := range lines {
		line := &lines[i]
		line.Why = "requested provider configuration: " + line.Why
		if strings.HasPrefix(line.Text, "CODEX_HOME=") || strings.HasPrefix(line.Text, "BENTO_CODEX_REMOTE=") || line.Text == "--no-daemon" || line.Setting == core.CommandFromTask {
			line.Ephemeral = true
		}
	}
	if source := CodexConfigHome(l); source != "" {
		lines = append(lines, core.CommandLine{Text: "Source configuration: " + source, Why: "the original configuration copied into the owned session home", Setting: core.CommandFromAgents})
	}
	heading := core.CommandLine{Text: "Provider configuration request", Why: "stable settings used to configure the session; actual execution is recorded separately", Ephemeral: true}
	if len(lines) == 0 {
		return []core.CommandLine{heading}
	}
	out := []core.CommandLine{lines[0], heading}
	return append(out, lines[1:]...)
}

func ExplainControlled(l Launch, trace SessionLaunchTrace, terminal Invocation) []core.CommandLine {
	lines := ExplainControlledConfiguration(l, terminal.From)
	add := func(text, why string, depth int) {
		lines = append(lines, core.CommandLine{Text: text, Why: why, Depth: depth, Ephemeral: true})
	}
	add("Backend process", "the exact process started for this session", 0)
	add(trace.Process.Command, "process executable", 1)
	for _, arg := range trace.Process.Args {
		for _, override := range trace.ProcessOverrides {
			masked := maskNativeOverride(override)
			arg = strings.ReplaceAll(arg, shellQuote(override), shellQuote(masked))
			arg = strings.ReplaceAll(arg, override, masked)
		}
		add(maskProcessArgument(arg, append(trace.Process.Env, l.Key.Env...)), "process argument", 1)
	}
	if trace.Process.Dir != "" {
		add("Working directory: "+trace.Process.Dir, "backend process directory", 1)
	}
	for _, env := range trace.Process.Env {
		name, value, _ := strings.Cut(env, "=")
		add(name+"="+maskValue(name, value), "backend process environment", 1)
	}
	if len(trace.ProcessOverrides) > 0 {
		add("Backend native overrides", "exact -c values passed to the backend process", 0)
		for _, override := range trace.ProcessOverrides {
			add(maskNativeOverride(override), "native process override", 1)
		}
	}
	showCall := func(method string, params json.RawMessage) {
		if method == "" {
			return
		}
		add(method, "confirmed native setup call", 0)
		var fields map[string]any
		if json.Unmarshal(params, &fields) != nil {
			add("<unreadable setup parameters>", "the trace could not be decoded", 1)
			return
		}
		for _, name := range slices.Sorted(maps.Keys(fields)) {
			value := maskStructured(name, fields[name])
			raw, _ := json.Marshal(value)
			add(name+"="+string(raw), "native RPC parameter", 1)
		}
	}
	showCall(trace.ThreadMethod, trace.ThreadParams)
	for _, call := range trace.SetupCalls {
		showCall(call.Method, call.Params)
	}
	return append(lines, terminalLines("Terminal attachment", "the terminal connects to the configured backend", terminal)...)
}

func ExplainKept(l Launch, runs Invocation) []core.CommandLine {
	asked := runs.From
	asked.Words = strings.TrimSpace(l.Command)
	return append(ExplainControlledConfiguration(l, asked), terminalLines("In bento's daemon", "bento's program there runs its server and its screen", runs)...)
}

func terminalLines(heading, why string, inv Invocation) []core.CommandLine {
	lines := []core.CommandLine{{Text: heading, Why: why, Ephemeral: true}}
	for _, line := range Explain(inv) {
		line.Ephemeral = true
		line.Depth++
		lines = append(lines, line)
	}
	return lines
}

func maskProcessArgument(text string, env []string) string {
	for _, kv := range env {
		name, value, _ := strings.Cut(kv, "=")
		if secretName.MatchString(name) && value != "" {
			text = strings.ReplaceAll(text, shellQuote(value), shellQuote(Masked))
			text = strings.ReplaceAll(text, value, Masked)
		}
	}
	return maskText(text)
}

func maskNativeOverride(value string) string {
	var parsed map[string]any
	if err := toml.Unmarshal([]byte(value), &parsed); err != nil {
		return "<unreadable native override>"
	}
	var scrub func(string, any, bool)
	scrub = func(name string, item any, private bool) {
		private = private || secretName.MatchString(name) || name == "headers" || name == "http_headers"
		switch item := item.(type) {
		case string:
			if private && item != "" {
				value = strings.ReplaceAll(value, item, Masked)
			}
		case map[string]any:
			for key, child := range item {
				scrub(key, child, private)
			}
		case []any:
			for _, child := range item {
				scrub("", child, private)
			}
		}
	}
	scrub("", parsed, false)
	return maskText(value)
}

func maskStructured(name string, value any) any {
	if secretName.MatchString(name) {
		return Masked
	}
	if name == "headers" || name == "http_headers" {
		return "<credential headers>"
	}
	switch v := value.(type) {
	case string:
		return maskText(v)
	case map[string]any:
		out := make(map[string]any, len(v))
		for k, item := range v {
			out[k] = maskStructured(k, item)
		}
		return out
	case []any:
		out := make([]any, len(v))
		for i, item := range v {
			out[i] = maskStructured("", item)
		}
		return out
	default:
		return value
	}
}
