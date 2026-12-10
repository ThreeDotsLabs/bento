package remenv

import (
	"slices"
	"strings"
)

var sudoGroups = []string{"sudo", "wheel", "admin"}

var rootGroups = []string{"lxd", "incus-admin", "libvirt", "disk"}

var RootGroupNames = append(append(append([]string{}, sudoGroups...), "docker"), rootGroups...)

func dockerIsRoot(f Facts, docker DockerAnswer) bool {
	return docker == AnswerMachine || f.Docker.Machine.Running
}

type ReachRow struct {
	Who, How, Reach string
}

type Reach struct {
	Title, Sub string
	Rows       []ReachRow
	Foot       string
}

func ReachTable(f Facts, remEnv string, docker DockerAnswer) Reach {
	name := Name(f.Account, remEnv)
	r := Reach{Title: "Who can reach what on " + remEnv, Foot: "At least these: bento reads the groups and this account's keys. Rules in /etc/sudoers and keys sshd finds elsewhere it can't see."}
	if docker == AnswerMachine {
		r.Sub = "with the machine's Docker, as picked at step 2"
	} else {
		r.Sub = "with Docker in this account, as picked at step 2"
	}
	own := ReachRow{Who: name, How: keysCell(f), Reach: "This account: its files, bento's server and its agents, the Claude sign-in"}
	if docker == AnswerMachine || f.Docker.Machine.Running && slices.Contains(memberList(f, "docker"), f.Account) {
		own.Reach = "Everything on " + remEnv + ", as root, through the docker group"
	}
	r.Rows = append(r.Rows, own)
	seen := map[string]bool{"root": true}
	for _, g := range sudoGroups {
		grp := groupOf(f.Groups, g)
		if grp == nil {
			continue
		}
		if len(grp.Members) == 0 && grp.Directory {
			r.Rows = append(r.Rows, ReachRow{Who: "the " + g + " group", How: "sudo", Reach: "Everything on " + remEnv + ", as root: bento can't see who is in it"})
			continue
		}
		for _, m := range grp.Members {
			if seen[m] {
				continue
			}
			seen[m] = true
			who := m
			if m == f.Account {
				who = name
			}
			r.Rows = append(r.Rows, ReachRow{Who: who, How: "sudo", Reach: "Everything on " + remEnv + ", as root"})
		}
	}
	for _, g := range rootGroups {
		grp := groupOf(f.Groups, g)
		if grp == nil {
			continue
		}
		if len(grp.Members) == 0 && grp.Directory {
			r.Rows = append(r.Rows, ReachRow{Who: "the " + g + " group", How: "the " + g + " group", Reach: "Everything on " + remEnv + ", as root: bento can't see who is in it"})
			continue
		}
		for _, m := range grp.Members {
			if seen[m] {
				continue
			}
			seen[m] = true
			who := m
			if m == f.Account {
				who = name
			}
			r.Rows = append(r.Rows, ReachRow{Who: who, How: "the " + g + " group", Reach: "Everything on " + remEnv + ", as root"})
		}
	}
	if grp := groupOf(f.Groups, "docker"); grp != nil {
		reach := "Its own account. With the machine's Docker: everything, as root"
		if dockerIsRoot(f, docker) {
			reach = "Everything on " + remEnv + ", as root, through the docker group"
		}
		if len(grp.Members) == 0 && grp.Directory {
			r.Rows = append(r.Rows, ReachRow{Who: "the docker group", How: "the docker group", Reach: reach + ": bento can't see who is in it"})
		}
		for _, m := range grp.Members {
			if seen[m] {
				continue
			}
			seen[m] = true
			who := m
			if m == f.Account {
				who = name
			}
			r.Rows = append(r.Rows, ReachRow{Who: who, How: "the docker group", Reach: reach})
		}
	}
	r.Rows = append(r.Rows, ReachRow{Who: "root", Reach: "Everything on " + remEnv})
	return r
}

func keysWords(f Facts) string {
	if !f.KeysRead {
		return "ssh, by ways bento can't read"
	}
	if len(f.SSHKeys) == 0 {
		return "ssh, with no key in authorized_keys"
	}
	return plural(len(f.SSHKeys), "ssh key") + ": " + keyNames(f)
}

func keyNames(f Facts) string {
	var named []string
	for _, k := range f.SSHKeys {
		w := "one with no name"
		if k.Comment != "" {
			w = "\"" + k.Comment + "\""
		}
		switch {
		case k.ThisMac && k.CA:
			w += " (this Mac's, a certificate authority)"
		case k.ThisMac:
			w += " (this Mac's)"
		case k.CA:
			w += " (a certificate authority)"
		}
		named = append(named, w)
	}
	return strings.Join(named, ", ")
}

func keysCell(f Facts) string {
	if !f.KeysRead || len(f.SSHKeys) == 0 {
		return keysWords(f)
	}
	var short []string
	for _, k := range f.SSHKeys {
		short = append(short, k.Short())
	}
	return plural(len(f.SSHKeys), "ssh key") + " · " + strings.Join(short, ", ")
}

func memberList(f Facts, name string) []string {
	if g := groupOf(f.Groups, name); g != nil {
		return g.Members
	}
	return nil
}

func rootWho(f Facts, remEnv string, docker DockerAnswer) []string {
	out := []string{"root"}
	seen := map[string]bool{"root": true, f.Account: true}
	var sudoers []string
	for _, g := range sudoGroups {
		grp := groupOf(f.Groups, g)
		if grp == nil {
			continue
		}
		for _, m := range grp.Members {
			if !seen[m] {
				seen[m] = true
				sudoers = append(sudoers, m)
			}
		}
	}
	if len(sudoers) > 0 {
		out = append(out, strings.Join(sudoers, ", ")+" (sudo)")
	}
	if dockerIsRoot(f, docker) {
		if grp := groupOf(f.Groups, "docker"); grp != nil {
			var dk []string
			for _, m := range grp.Members {
				if !seen[m] {
					seen[m] = true
					dk = append(dk, m)
				}
			}
			if len(dk) > 0 {
				out = append(out, strings.Join(dk, ", ")+" (the docker group)")
			}
		}
	}
	for _, g := range rootGroups {
		grp := groupOf(f.Groups, g)
		if grp == nil {
			continue
		}
		var in []string
		for _, m := range grp.Members {
			if !seen[m] {
				seen[m] = true
				in = append(in, m)
			}
		}
		if len(in) > 0 {
			out = append(out, strings.Join(in, ", ")+" ("+g+")")
		}
	}
	return out
}

type PageReach struct {
	Account, Root, RootNote string
}

func PageReachOf(f Facts, remEnv string, docker DockerAnswer) PageReach {
	p := PageReach{Account: keysWords(f), Root: strings.Join(rootWho(f, remEnv, docker), ", ") + ", at least"}
	var notes []string
	if !dockerIsRoot(f, docker) {
		if grp := groupOf(f.Groups, "docker"); grp != nil {
			var dk []string
			for _, m := range grp.Members {
				if m != f.Account {
					dk = append(dk, m)
				}
			}
			if len(dk) > 0 {
				notes = append(notes, joinAnd(dk)+" "+isAre(len(dk))+" in the docker group: root too, if the machine's Docker is installed.")
			}
			if len(grp.Members) == 0 && grp.Directory {
				notes = append(notes, "The docker group comes from a directory: bento can't see who is in it.")
			}
		}
	}
	notes = append(notes, "Rules in /etc/sudoers and keys sshd finds elsewhere bento can't see.")
	p.RootNote = strings.Join(notes, " ")
	return p
}

func isAre(n int) string {
	if n == 1 {
		return "is"
	}
	return "are"
}
