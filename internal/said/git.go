package said

import (
	"regexp"
	"strings"
)

var gitSignOffs = []signOff{
	{name: "git's hint", line: regexp.MustCompile(`^hint:( |$)`), hint: true},
	{name: "git's access advice", line: regexp.MustCompile(`^Please make sure you have the correct access rights$`)},
	{name: "git's repository advice", line: regexp.MustCompile(`^and the repository exists\.$`)},
	{name: "git's Aborting", line: regexp.MustCompile(`^Aborting$`)},
	{name: "git's failed push", line: regexp.MustCompile(`^error: failed to push some refs to `)},
	{name: "git's unread remote", line: regexp.MustCompile(`^fatal: Could not read from remote repository\.$`), fact: true},
	{name: "git's unwritten commit", line: regexp.MustCompile(`^fatal: failed to write commit object$`), fact: true},
	{name: "git's hang-up", line: regexp.MustCompile(`^fatal: (the remote end hung up unexpectedly|early EOF)$`), fact: true},
	{name: "git's askpass", line: regexp.MustCompile(`^error: unable to read askpass response from `)},
	{name: "gpg's status line", line: regexp.MustCompile(`^\[GNUPG:\] `)},
	{name: "git push's header", line: regexp.MustCompile(`^To \S+$`)},
	{name: "git push's Done", line: regexp.MustCompile(`^Done$`)},
	{name: "git merge's Updating", line: regexp.MustCompile(`^Updating [0-9a-f]+\.\.[0-9a-f]+$`)},
	{name: "git's stash advice", line: regexp.MustCompile(`^Please commit your changes or stash them before you (merge|switch branches)\.$`)},
	{name: "git's progress", line: regexp.MustCompile(`^(Preparing worktree \(|Cloning into '|(Enumerating|Counting|Compressing|Writing|Receiving) objects: |Resolving deltas: |Delta compression using up to |Total \d+ \(delta )`)},
	{name: "the host's progress", line: regexp.MustCompile(`^remote: ((Enumerating|Counting|Compressing) objects|Total \d+|Resolving deltas)|^remote:( =+)?$`)},
}

var gitMarks = []mark{
	{name: "gpg's refusal", line: regexp.MustCompile(`^gpg: signing failed: `), rank: specific},
	{name: "the host's error", line: regexp.MustCompile(`^remote: (error: |ERROR:? |fatal: |GitLab: )`), rank: marked, last: true},
	{name: "the host's denial", line: regexp.MustCompile(`^remote: Permission to \S+ denied to `), rank: marked},
}

func GitSaid(out string, err error) string {
	if by, l := GitBy(Why(out)); l != "" {
		return by + " said: " + l
	}
	return Nothing("git", err)
}

func Nothing(program string, err error) string {
	of := Of(err)
	switch {
	case of == "":
		return ""
	case strings.HasPrefix(of, "it "):
		return program + strings.TrimPrefix(of, "it") + " and said nothing."
	case strings.HasPrefix(of, program+" "):
		return of + "."
	}
	return program + " said nothing: " + of + "."
}

var sshsLine = regexp.MustCompile(`^(ssh: |\S+@\S+: Permission denied \(|Host key verification failed\.|kex_exchange_identification: |Connection (closed|reset) by |Connection timed out during banner exchange|no such identity: |Bad owner or permissions on |Unable to negotiate with )`)

func GitBy(l string) (program, line string) {
	switch {
	case sshsLine.MatchString(l):
		return "ssh", strings.TrimPrefix(l, "ssh: ")
	case strings.HasPrefix(l, "gpg: "):
		return "gpg", strings.TrimPrefix(l, "gpg: ")
	}
	return "git", l
}

var githubsCode = regexp.MustCompile(`^error: GH\d{3}: `)

func HostsLine(l string) (host, words string, ok bool) {
	rest, ok := strings.CutPrefix(l, "remote: ")
	if !ok {
		return "", "", false
	}
	if w, ok := strings.CutPrefix(rest, "GitLab: "); ok {
		return "GitLab", strings.TrimSpace(w), true
	}
	if code := githubsCode.FindString(rest); code != "" {
		return "GitHub", strings.TrimSpace(rest[len(code):]), true
	}
	return "", "", false
}

func HostsReason(out, l string) (host, words string, ok bool) {
	rest, ok := strings.CutPrefix(l, "remote: ")
	if !ok {
		return "", "", false
	}
	for other := range strings.SplitSeq(out, "\n") {
		if host, _, ok := HostsLine(strings.TrimSpace(other)); ok {
			return host, strings.TrimSpace(strings.TrimPrefix(rest, "error: ")), true
		}
	}
	return "", "", false
}
