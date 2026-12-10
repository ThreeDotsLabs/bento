package core

import (
	"path/filepath"
	"slices"
	"strings"
)

const (
	DangerSudo       = "Asks for your Mac's password: it can't be typed here, so it will fail"
	DangerSSH        = "Touches your SSH keys in ~/.ssh"
	DangerKeychain   = "Reads or changes your keychain"
	DangerDisk       = "Can erase a disk"
	DangerPipeScript = "Runs a script from the internet as you, unread"
	DangerStops      = "Stops your Mac"
)

const RunAnyway = "Run Anyway"

func CommandDangers(it ApprovalItem) []string {
	if d := it.Param(RunParamDanger); d != "" {
		return strings.Split(d, "\n")
	}
	return nil
}

func CommandDanger(cmd, in, home string) []string {
	var out []string
	add := func(s string) {
		if s != "" && !slices.Contains(out, s) {
			out = append(out, s)
		}
	}
	if strings.Contains(cmd, "<(curl") || strings.Contains(cmd, "<(wget") {
		add(DangerPipeScript)
	}
	segs := splitShell(cmd)
	for i, seg := range segs {
		words, sudo := cmdUnwrap(seg.words)
		if sudo {
			add(DangerSudo)
		}
		if len(words) == 0 {
			continue
		}
		for _, w := range words {
			if slices.Contains(strings.Split(w, "/"), ".ssh") {
				add(DangerSSH)
			}
		}
		name, args := filepath.Base(words[0]), words[1:]
		switch name {
		case "rm":
			if cmdRecursive(args, "r", "R") {
				for _, t := range cmdTargets(args, 0) {
					if p := cmdResolve(t, in, home); cmdWide(p, home) {
						add("Deletes " + cmdTilde(p, home) + " and everything in it, with no Trash")
						break
					}
				}
			}
		case "chmod", "chown", "chgrp":
			if cmdRecursive(args, "R") {
				for _, t := range cmdTargets(args, 1) {
					if p := cmdResolve(t, in, home); cmdWide(p, home) {
						add("Changes who can use every file in " + cmdTilde(p, home))
						break
					}
				}
			}
		case "security":
			add(DangerKeychain)
		case "dd":
			add(DangerDisk)
		case "diskutil":
			for _, a := range args {
				l := strings.ToLower(a)
				for _, verb := range []string{"erase", "partition", "zero", "secureerase", "reformat", "randomdisk"} {
					if strings.HasPrefix(l, verb) {
						add(DangerDisk)
					}
				}
			}
		case "curl", "wget":
			if i+1 < len(segs) && segs[i+1].piped {
				if next, _ := cmdUnwrap(segs[i+1].words); len(next) > 0 && cmdIsShell(filepath.Base(next[0])) {
					add(DangerPipeScript)
				}
			}
		case "shutdown", "reboot", "halt":
			add(DangerStops)
		case "killall":
			if t := cmdTargets(args, 0); len(t) > 0 {
				add("Kills every " + t[0] + " process")
			}
		case "su":
			add(DangerSudo)
		}
		if cmdIsShell(name) {
			for _, a := range args {
				if strings.Contains(a, "curl ") || strings.Contains(a, "wget ") {
					add(DangerPipeScript)
				}
			}
		}
	}
	return out
}

type shellSeg struct {
	words []string
	piped bool
}

func splitShell(line string) []shellSeg {
	var segs []shellSeg
	cur := shellSeg{}
	var word strings.Builder
	inWord := false
	endWord := func() {
		if inWord {
			cur.words = append(cur.words, word.String())
			word.Reset()
			inWord = false
		}
	}
	endSeg := func(piped bool) {
		endWord()
		segs = append(segs, cur)
		cur = shellSeg{piped: piped}
	}
	rs := []rune(line)
	for i := 0; i < len(rs); i++ {
		r := rs[i]
		switch {
		case r == '\\' && i+1 < len(rs):
			i++
			word.WriteRune(rs[i])
			inWord = true
		case r == '\'' || r == '"':
			j := i + 1
			for j < len(rs) && rs[j] != r {
				if r == '"' && rs[j] == '\\' && j+1 < len(rs) {
					j++
				}
				word.WriteRune(rs[j])
				j++
			}
			i = j
			inWord = true
		case r == ' ' || r == '\t':
			endWord()
		case r == ';' || r == '\n' || r == '\r':
			endSeg(false)
		case r == '&':
			if i+1 < len(rs) && rs[i+1] == '&' {
				i++
			}
			endSeg(false)
		case r == '|':
			if i+1 < len(rs) && rs[i+1] == '|' {
				i++
				endSeg(false)
				continue
			}
			endSeg(true)
		default:
			word.WriteRune(r)
			inWord = true
		}
	}
	endSeg(false)
	return segs
}

func cmdUnwrap(words []string) (out []string, sudo bool) {
	for len(words) > 0 {
		w := words[0]
		switch {
		case w == "sudo" || w == "doas":
			sudo = true
			words = words[1:]
			for len(words) > 0 && strings.HasPrefix(words[0], "-") {
				words = words[1:]
			}
		case w == "env" || w == "command" || w == "exec" || w == "nohup" || w == "time":
			words = words[1:]
		case strings.Contains(w, "=") && !strings.HasPrefix(w, "=") && cmdIsName(w[:strings.Index(w, "=")]):
			words = words[1:]
		default:
			return words, sudo
		}
	}
	return nil, sudo
}

func cmdIsName(s string) bool {
	for i, r := range s {
		if !(r == '_' || r >= 'A' && r <= 'Z' || r >= 'a' && r <= 'z' || i > 0 && r >= '0' && r <= '9') {
			return false
		}
	}
	return s != ""
}

func cmdIsShell(name string) bool {
	return slices.Contains([]string{"sh", "bash", "zsh", "dash", "ksh", "fish"}, name)
}

func cmdRecursive(args []string, flags ...string) bool {
	for _, a := range args {
		if a == "--" {
			return false
		}
		if a == "--recursive" {
			return true
		}
		if strings.HasPrefix(a, "-") && !strings.HasPrefix(a, "--") {
			for _, f := range flags {
				if strings.Contains(a[1:], f) {
					return true
				}
			}
		}
	}
	return false
}

func cmdTargets(args []string, skip int) []string {
	var out []string
	flags := true
	for _, a := range args {
		if flags && a == "--" {
			flags = false
			continue
		}
		if flags && strings.HasPrefix(a, "-") {
			continue
		}
		out = append(out, a)
	}
	if len(out) < skip {
		return nil
	}
	return out[skip:]
}

func cmdResolve(t, in, home string) string {
	for _, h := range []string{"${HOME}", "$HOME", "~"} {
		if t == h || strings.HasPrefix(t, h+"/") {
			t = home + strings.TrimPrefix(t, h)
			break
		}
	}
	t = strings.TrimSuffix(strings.TrimSuffix(t, "*"), "/")
	if t == "" {
		return "/"
	}
	if !filepath.IsAbs(t) {
		t = filepath.Join(in, t)
	}
	return filepath.Clean(t)
}

func cmdWide(p, home string) bool {
	home = filepath.Clean(home)
	return p == "/" || p == home || filepath.Dir(p) == home || !strings.HasPrefix(p, home+"/")
}

func cmdTilde(p, home string) string {
	home = filepath.Clean(home)
	switch {
	case p == home:
		return "~"
	case strings.HasPrefix(p, home+"/"):
		return "~" + strings.TrimPrefix(p, home)
	}
	return p
}
