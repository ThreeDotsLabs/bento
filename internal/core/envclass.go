package core

import (
	"slices"
	"strings"
)

type EnvClass int

const (
	EnvUnknown EnvClass = iota
	EnvPlain
	EnvBentoSets
	EnvRunsEach
	EnvSendsOut
	EnvLoadsCode
	EnvMoves
	EnvFamily
)

func (c EnvClass) Strongest() bool { return c == EnvRunsEach || c == EnvSendsOut }

func (c EnvClass) Caution() bool { return c != EnvPlain && c != EnvBentoSets }

var envBentoSets = []string{
	"ANTHROPIC_API_KEY", "ANTHROPIC_AUTH_TOKEN", "ANTHROPIC_BASE_URL", "CLAUDE_CODE_OAUTH_TOKEN",
	"OPENAI_API_KEY", "CODEX_API_KEY",
	"CLAUDE_CODE_SUBSCRIPTION_TYPE", "CLAUDE_CODE_RATE_LIMIT_TIER",
	"CLAUDE_CONFIG_DIR", "CLAUDE_SECURESTORAGE_CONFIG_DIR", "CODEX_HOME", "OPENCODE_CONFIG_CONTENT", "OPENCODE_PASSWORD",
	"OPENCODE_CLI_CONFIG_CONTENT", "OPENCODE_CONFIG_DIR", "OPENCODE_DISABLE_AUTOUPDATE", "OPENCODE_DISABLE_MODELS_FETCH", "OPENCODE_DISABLE_FREE_MODELS",
	"XDG_DATA_HOME", "XDG_STATE_HOME", "XDG_CACHE_HOME",
	"CLAUDE_ENABLE_STREAM_WATCHDOG", "CLAUDE_CODE_API_KEY_HELPER_TTL_MS", "CLAUDE_CODE_TMPDIR", "DISABLE_LOGIN_COMMAND", "DISABLE_LOGOUT_COMMAND",
	"DISABLE_AUTOUPDATER",
	"HTTPS_PROXY", "https_proxy", "HTTP_PROXY", "http_proxy", "NO_PROXY", "no_proxy", "ALL_PROXY", "all_proxy",
	"NODE_USE_ENV_PROXY", "NODE_EXTRA_CA_CERTS",
	"HOME", "PATH", "TMPDIR", "SHELL", "BROWSER",
	"TERM_PROGRAM", "TERM_PROGRAM_VERSION",
	"GIT_CONFIG_COUNT",
	"BASH_ENV", "ZDOTDIR",
	"GOCACHE", "GOMODCACHE", "npm_config_cache", "YARN_CACHE_FOLDER", "UV_CACHE_DIR", "UV_LINK_MODE",
	"MAVEN_USER_HOME", "NUGET_PACKAGES", "NUGET_FALLBACK_PACKAGES",
	"RUSTUP_HOME", "RUSTUP_TOOLCHAIN", "npm_config_ignore_scripts",
}

var envBentoSetsPrefixes = []string{"BENTO_", "GIT_CONFIG_KEY_", "GIT_CONFIG_VALUE_", "MISE_"}

var envBentoDefaults = []string{
	"TERM", "COLORTERM", "LANG", "DISPLAY", "USER", "LOGNAME",
	"GIT_OPTIONAL_LOCKS", "GOFLAGS", "GOPROXY", "GONOPROXY", "GONOSUMDB",
	"MAVEN_OPTS", "MAVEN_ARGS",
}

var envPlain = []string{
	"LANG", "LANGUAGE", "TZ", "NO_COLOR", "FORCE_COLOR", "CLICOLOR", "CLICOLOR_FORCE", "COLORTERM", "COLUMNS", "LINES",
	"DISABLE_TELEMETRY", "DISABLE_ERROR_REPORTING", "CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC",
}

var envPlainPrefixes = []string{"LC_"}

var envRunsEach = []string{
	"CLAUDE_CODE_SHELL_PREFIX", "CLAUDE_CODE_SHELL", "CLAUDE_ENV_FILE", "NODE_OPTIONS",
	"ENV", "BASH_ENV", "PROMPT_COMMAND", "SHELLOPTS", "BASHOPTS", "BASH_XTRACEFD", "BASH_LOADABLES_PATH",
	"PS0", "PS1", "PS2", "PS3", "PS4", "PROMPT", "PROMPT2", "PROMPT3", "PROMPT4", "RPROMPT", "RPROMPT2", "RPS1", "RPS2",
	"ZDOTDIR", "FPATH",
}

var envRunsEachPrefixes = []string{"LD_", "DYLD_", "BASH_FUNC_"}

var envSendsOut = []string{"CLAUDE_CODE_ENABLE_TELEMETRY"}

var envSendsOutPrefixes = []string{"OTEL_"}

var envLoadsCode = []string{
	"PYTHONSTARTUP", "PYTHONPATH", "PYTHONHOME", "PYTHONBREAKPOINT", "PYTHONWARNINGS", "PERL5OPT", "PERL5LIB", "PERL5DB", "PERLLIB", "RUBYOPT", "RUBYLIB",
	"JAVA_TOOL_OPTIONS", "_JAVA_OPTIONS", "JDK_JAVA_OPTIONS", "MAVEN_OPTS", "NODE_PATH",
	"GIT_SSH", "GIT_SSH_COMMAND", "GIT_EXEC_PATH", "GIT_CONFIG_PARAMETERS", "GIT_CONFIG_GLOBAL", "GIT_CONFIG_SYSTEM", "GIT_CONFIG",
	"GIT_ASKPASS", "SSH_ASKPASS", "GIT_EDITOR", "GIT_SEQUENCE_EDITOR", "GIT_PAGER", "GIT_EXTERNAL_DIFF", "GIT_PROXY_COMMAND", "GIT_TEMPLATE_DIR",
	"EDITOR", "VISUAL", "PAGER", "MANPAGER", "LESSOPEN", "LESSCLOSE", "GCONV_PATH",
	"CC", "CXX", "LD", "AR", "CPP", "MAKEFLAGS", "RUSTC_WRAPPER", "RUSTC", "RUSTFLAGS", "CARGO_BUILD_RUSTC_WRAPPER",
	"OPENCODE_PERMISSION",
}

var envMoves = []string{
	"OPENAI_BASE_URL", "OPENAI_API_BASE", "OPENAI_API_HOST",
	"ANTHROPIC_BEDROCK_BASE_URL", "ANTHROPIC_VERTEX_BASE_URL", "ANTHROPIC_VERTEX_PROJECT_ID", "ANTHROPIC_FOUNDRY_BASE_URL", "ANTHROPIC_FOUNDRY_RESOURCE",
	"CLAUDE_CODE_USE_BEDROCK", "CLAUDE_CODE_USE_VERTEX", "CLAUDE_CODE_USE_FOUNDRY", "CLAUDE_CODE_SKIP_BEDROCK_AUTH", "CLAUDE_CODE_SKIP_VERTEX_AUTH",
	"CLAUDE_CODE_CLIENT_CERT", "CLAUDE_CODE_CLIENT_KEY",
	"XDG_CONFIG_HOME", "XDG_RUNTIME_DIR",
	"OPENCODE_CONFIG",
	"SSL_CERT_FILE", "SSL_CERT_DIR", "REQUESTS_CA_BUNDLE", "CURL_CA_BUNDLE", "GIT_SSL_CAINFO", "GIT_SSL_NO_VERIFY", "NODE_TLS_REJECT_UNAUTHORIZED",
	"AWS_CA_BUNDLE", "AWS_ENDPOINT_URL",
	"GIT_DIR", "GIT_WORK_TREE",
	"NPM_CONFIG_REGISTRY", "npm_config_registry", "PIP_INDEX_URL", "PIP_EXTRA_INDEX_URL", "GOPRIVATE", "GOSUMDB", "GOINSECURE",
	"DOCKER_HOST", "SSH_AUTH_SOCK", "KUBECONFIG",
}

var envMovesPrefixes = []string{"AWS_ENDPOINT_URL_"}

var envFamilies = []struct{ prefix, program string }{
	{"ANTHROPIC_", "Claude Code"}, {"CLAUDE_", "Claude Code"}, {"MCP_", "Claude Code"},
	{"OPENAI_", "Codex"}, {"CODEX_", "Codex"}, {"OPENCODE_", "OpenCode"},
	{"GIT_", "git"}, {"SSH_", "ssh"},
	{"NPM_CONFIG_", "npm"}, {"npm_config_", "npm"}, {"YARN_", "Yarn"}, {"PNPM_", "pnpm"}, {"NODE_", "Node"},
	{"PIP_", "pip"}, {"PYTHON", "Python"}, {"UV_", "uv"}, {"POETRY_", "Poetry"},
	{"PERL", "Perl"}, {"RUBY", "Ruby"}, {"GEM_", "Ruby"}, {"BUNDLE_", "Bundler"},
	{"CARGO_", "Cargo"}, {"RUSTUP_", "rustup"}, {"RUST", "Rust"},
	{"AWS_", "the AWS tools"}, {"GOOGLE_", "Google Cloud's tools"}, {"CLOUDSDK_", "Google Cloud's tools"}, {"AZURE_", "Azure's tools"},
	{"DOCKER_", "Docker"}, {"COMPOSE_", "Docker Compose"}, {"KUBE", "kubectl"}, {"HELM_", "Helm"},
}

var envGo = []string{
	"GOFLAGS", "GOPROXY", "GONOPROXY", "GONOSUMDB", "GOPATH", "GOROOT", "GOBIN", "GOCACHE", "GOMODCACHE", "GOENV",
	"GOOS", "GOARCH", "GOTOOLCHAIN", "GOWORK", "GOEXPERIMENT", "GODEBUG", "GOTELEMETRY", "GOVCS", "GOAMD64", "GOARM", "GOARM64",
	"CGO_ENABLED", "CGO_CFLAGS", "CGO_LDFLAGS",
}

func envListed(name string, exact, prefixes []string) bool {
	if slices.Contains(exact, name) {
		return true
	}
	for _, p := range prefixes {
		if strings.HasPrefix(name, p) {
			return true
		}
	}
	return false
}

func EnvClassOf(name string) EnvClass {
	switch {
	case envListed(name, envBentoSets, envBentoSetsPrefixes), noTrackName(name):
		return EnvBentoSets
	case envListed(name, envRunsEach, envRunsEachPrefixes):
		return EnvRunsEach
	case envListed(name, envSendsOut, envSendsOutPrefixes):
		return EnvSendsOut
	case envListed(name, envLoadsCode, nil):
		return EnvLoadsCode
	case envListed(name, envMoves, envMovesPrefixes):
		return EnvMoves
	case envListed(name, envPlain, envPlainPrefixes):
		return EnvPlain
	case EnvProgramOf(name) != "":
		return EnvFamily
	}
	return EnvUnknown
}

func EnvProgramOf(name string) string {
	if slices.Contains(envGo, name) {
		return "Go"
	}
	for _, f := range envFamilies {
		if strings.HasPrefix(name, f.prefix) {
			return f.program
		}
	}
	return ""
}

func EnvBentoDefault(name string) bool { return slices.Contains(envBentoDefaults, name) }

func AgentVars(kvs []KeyValue) []KeyValue {
	var out []KeyValue
	for _, kv := range kvs {
		if EnvClassOf(kv.Key) != EnvBentoSets {
			out = append(out, kv)
		}
	}
	return out
}

func StartEnv(defaults []string, given []KeyValue, own []string) []string {
	all := slices.Clone(defaults)
	for _, kv := range AgentVars(given) {
		all = append(all, kv.Key+"="+kv.Value)
	}
	all = append(all, own...)
	last := map[string]int{}
	for i, kv := range all {
		name, _, _ := strings.Cut(kv, "=")
		last[name] = i
	}
	out := make([]string, 0, len(last))
	for i, kv := range all {
		name, _, _ := strings.Cut(kv, "=")
		if last[name] == i {
			out = append(out, kv)
		}
	}
	return out
}

func EnvNamesBentoSets() []string { return slices.Clone(envBentoSets) }

func EnvNamesBentoDefaults() []string { return slices.Clone(envBentoDefaults) }

func ValueRunsCommand(value string) bool {
	return strings.Contains(value, "$(") || strings.Contains(value, "`")
}

var agentPrograms = []string{"Claude Code", "Codex", "OpenCode"}

func EnvAgentOwn(name string) bool {
	return slices.Contains(agentPrograms, EnvProgramOf(name))
}
