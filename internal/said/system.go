package said

import (
	"regexp"
	"strings"
)

var systemSignOffs = []signOff{
	{name: "an exit status", line: regexp.MustCompile(`^(exit status \d+|signal: [\w ]+)$`)},

	{name: "a shell's locale warning", line: regexp.MustCompile(`^-?(\S*/)?(ba|z|da)?sh: warning: setlocale: `)},
	{name: "perl's locale warning", line: regexp.MustCompile(`^(perl: warning: |(LANGUAGE|LC_ALL|LC_\w+|LANG) = |are supported and installed on your system\.$)`)},
	{name: "manpath's locale warning", line: regexp.MustCompile(`^manpath: can't set the locale`)},
	{name: "stty with no terminal", line: regexp.MustCompile(`^stty: '?standard input'?: Inappropriate ioctl for device$`)},
	{name: "mesg with no terminal", line: regexp.MustCompile(`^mesg: ttyname failed: `)},
	{name: "bash with no job control", line: regexp.MustCompile(`^-?(\S*/)?(ba)?sh: no job control in this shell$`)},
	{name: "a start file's error", line: startFile, fact: true},

	{name: "ssh's known hosts", line: regexp.MustCompile(`^Warning: Permanently added .* to the list of known hosts\.?$`)},
	{name: "ssh's closed connection", line: regexp.MustCompile(`^(Shared connection|Connection) to \S+ closed\.$`)},
	{name: "ssh's disconnect", line: regexp.MustCompile(`^Disconnected from `)},
	{name: "ssh's debug", line: regexp.MustCompile(`^debug\d: `)},
	{name: "ssh's forwarding", line: regexp.MustCompile(`^stdio forwarding failed$`)},
	{name: "ssh's no terminal", line: regexp.MustCompile(`^Pseudo-terminal will not be allocated because stdin is not a terminal\.$`)},
	{name: "ssh's closed by", line: regexp.MustCompile(`^Connection closed by .* port \d+$`), fact: true},
	{name: "ssh's closed exchange", line: regexp.MustCompile(`^kex_exchange_identification: Connection closed by remote host$`), fact: true},

	{name: "systemd's job", line: regexp.MustCompile(`^Job for \S+ failed`), fact: true},
	{name: "systemd's details", line: regexp.MustCompile(`^See "(systemctl|journalctl) .*" for details\.$`)},
	{name: "systemd's journal", line: regexp.MustCompile(`^(\S+\.(service|socket): (Main process exited, |Failed with result |Start request repeated too quickly|Scheduled restart job)|Failed to start \S+)`), fact: true},

	{name: "apt's sub-process", line: regexp.MustCompile(`^E: Sub-process \S+ returned an error code \(\d+\)$`)},
	{name: "apt's progress", line: regexp.MustCompile(`^((Reading package lists|Building dependency tree|Reading state information)\.\.\.( Done)?|(Get|Hit|Ign):\d+ .*|Fetched .* in .*)$`)},

	{name: "tar's exit", line: regexp.MustCompile(`^tar: (Exiting with failure status due to previous errors|Error is not recoverable: exiting now|Child returned status \d+)$`)},
}

var startFile = regexp.MustCompile(`^(\S*/)?(` +
	`\.(zprofile|zshrc|zshenv|zlogin|zlogout|profile|bash_profile|bashrc|bash_login|bash_aliases|cargo/env)` +
	`|etc/(profile|zprofile|zshrc|zshenv|zlogin|bash\.bashrc|bashrc)` +
	`|(\.config/(zsh|fish|bash)|\.oh-my-zsh|\.zsh|\.profile\.d|\.bashrc\.d|\.zshrc\.d|etc/profile\.d|etc/zsh|etc/fish)/\S*?` +
	`)(:\d+:|: line \d+:| \(line \d+\):)(\s|$)`)

var systemMarks = []mark{
	{name: "apt's E:", line: regexp.MustCompile(`^E: `), rank: marked},
	{name: "op's [ERROR]", line: regexp.MustCompile(`^\[ERROR\] `), rank: marked},
}

var opPrefix = regexp.MustCompile(`^\[ERROR\] \d{4}/\d{2}/\d{2} \d{2}:\d{2}:\d{2} `)

func opLevel(l string) string {
	if loc := opPrefix.FindStringIndex(l); loc != nil {
		return strings.TrimSpace(l[loc[1]:])
	}
	return l
}
