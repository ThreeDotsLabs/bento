package app

import (
	"regexp"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/lang/server"
)

type langCauseRule struct {
	re    *regexp.Regexp
	say   func(m []string) string
	alone bool
	vague bool
	need  func(m []string) *server.Runtime
}

func needJava(m []string) *server.Runtime {
	return &server.Runtime{Kind: server.Java, Version: m[1]}
}

var langCauseRules = []langCauseRule{
	{re: regexp.MustCompile(`Cannot find a Java installation on your machine .*matching: \{languageVersion=(\d+)`),
		say: func(m []string) string {
			return "its Gradle build wants Java " + m[1] + ", which this Mac doesn't have"
		}, need: needJava},
	{re: regexp.MustCompile(`(?:invalid target release|release version):? (\d+)(?: not supported)?`),
		say: func(m []string) string { return "its Maven build wants Java " + m[1] + ", which this Mac doesn't have" }, need: needJava},
	{re: regexp.MustCompile(`Requested SDK version: ([0-9][0-9A-Za-z.\-]*)`),
		say:  func(m []string) string { return ".NET SDK " + m[1] + ", which global.json asks for, isn't on this Mac" },
		need: func(m []string) *server.Runtime { return &server.Runtime{Kind: server.DotNet, Version: m[1]} }},
	{re: regexp.MustCompile(`No \.NET SDKs were found`),
		say: func([]string) string { return "this Mac has no .NET SDK" }, vague: true},
	{re: regexp.MustCompile(`go: download go([0-9][0-9.a-z]*) for [^:]+: toolchain not available`),
		say: func(m []string) string { return "its go.mod wants Go " + m[1] + ", which this Mac's go couldn't get" }},
	{re: regexp.MustCompile("using an outdated toolchain version `([^`]+)` but rust-analyzer only supports `([^`]+)` and higher"),
		say: func(m []string) string {
			return "this Mac's Rust is " + m[1] + ", and this rust-analyzer supports Rust " + strings.TrimSuffix(m[2], ".0") + " and newer"
		}},
	{re: regexp.MustCompile(`^Could not resolve: (\S+)`),
		say: func(m []string) string { return "its Gradle build couldn't find " + m[1] }, alone: true},
	{re: regexp.MustCompile(`\[error\]: Failed to clone repository (\S+?):?$`),
		say: func(m []string) string { return "Swift couldn't clone " + m[1] }, alone: true},
}

var langDepsAgain = regexp.MustCompile(`\[debug\]: resolving and updating 'Package\.resolved'`)

var langSyncFailed = regexp.MustCompile(`Synchronize project \S+ failed due to`)

func langTraceCause(text string) string {
	cause := ""
	for _, l := range strings.Split(text, "\n") {
		if l = strings.TrimSpace(l); strings.HasSuffix(cause, ":") && l != "" {
			cause += " " + l
			continue
		}
		if _, after, ok := strings.Cut(l, "Caused by: "); ok {
			cause = after
			if class, said, ok := strings.Cut(after, ": "); ok && !strings.Contains(class, " ") {
				cause = said
			}
		}
	}
	return cause
}

var langBuildFiles = []string{"*.gradle", "*.gradle.kts", "gradle.properties", "libs.versions.toml", "pom.xml", "global.json", "*.csproj"}

func langCause(text string) string {
	cause, _, _ := langCauseOf(text)
	return cause
}

func langCauseOf(text string) (string, langCauseRule, *server.Runtime) {
	for _, line := range strings.Split(text, "\n") {
		for _, r := range langCauseRules {
			if m := r.re.FindStringSubmatch(line); m != nil {
				var need *server.Runtime
				if r.need != nil {
					need = r.need(m)
				}
				return r.say(m), r, need
			}
		}
	}
	return "", langCauseRule{}, nil
}

func langLogOnly(text string) bool {
	return strings.HasPrefix(text, "Security Warning! The gradle wrapper")
}

func langFirstLine(text string) string {
	for _, l := range strings.Split(text, "\n") {
		if l = strings.TrimSpace(l); l != "" {
			return l
		}
	}
	return ""
}
