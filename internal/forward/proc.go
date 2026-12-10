package forward

import (
	"bufio"
	"path"
	"slices"
	"strconv"
	"strings"
	"unicode"
)

type Proc interface {
	ReadFile(name string) ([]byte, error)
	ReadDir(name string) ([]string, error)
	ReadLink(name string) (string, error)
}

type socket struct {
	port  int
	inode uint64
}

func listenSockets(text string) []socket {
	var out []socket
	sc := bufio.NewScanner(strings.NewReader(text))
	for sc.Scan() {
		f := strings.Fields(sc.Text())
		if len(f) < 4 || f[3] != "0A" {
			continue
		}
		i := strings.LastIndexByte(f[1], ':')
		if i < 0 {
			continue
		}
		p, err := strconv.ParseUint(f[1][i+1:], 16, 16)
		if err != nil || p == 0 {
			continue
		}
		s := socket{port: int(p)}
		if len(f) > 9 {
			s.inode, _ = strconv.ParseUint(f[9], 10, 64)
		}
		out = append(out, s)
	}
	return out
}

func ListeningPorts(text string) []Listening {
	var out []Listening
	for _, s := range listenSockets(text) {
		if !slices.ContainsFunc(out, func(l Listening) bool { return l.Port == s.port }) {
			out = append(out, Listening{Port: s.port})
		}
	}
	slices.SortFunc(out, func(a, b Listening) int { return a.Port - b.Port })
	return out
}

func Read(p Proc) []Listening {
	var socks []socket
	for _, name := range []string{"net/tcp", "net/tcp6"} {
		if b, err := p.ReadFile(name); err == nil {
			socks = append(socks, listenSockets(string(b))...)
		}
	}
	if len(socks) == 0 {
		return nil
	}
	owners := socketOwners(p, socks)
	var out []Listening
	for _, s := range socks {
		name := owners[s.inode]
		if i := slices.IndexFunc(out, func(l Listening) bool { return l.Port == s.port }); i >= 0 {
			if out[i].Program == "" {
				out[i].Program = name
			}
			continue
		}
		out = append(out, Listening{Port: s.port, Program: name})
	}
	slices.SortFunc(out, func(a, b Listening) int { return a.Port - b.Port })
	return out
}

func socketOwners(p Proc, socks []socket) map[uint64]string {
	want := map[string]uint64{}
	for _, s := range socks {
		if s.inode != 0 {
			want["socket:["+strconv.FormatUint(s.inode, 10)+"]"] = s.inode
		}
	}
	owners := map[uint64]string{}
	if len(want) == 0 {
		return owners
	}
	pids, err := p.ReadDir(".")
	if err != nil {
		return owners
	}
	for _, pid := range pids {
		if _, err := strconv.Atoi(pid); err != nil {
			continue
		}
		fds, err := p.ReadDir(path.Join(pid, "fd"))
		if err != nil {
			continue
		}
		name := ""
		for _, fd := range fds {
			link, err := p.ReadLink(path.Join(pid, "fd", fd))
			if err != nil {
				continue
			}
			inode, ok := want[link]
			if !ok || owners[inode] != "" {
				continue
			}
			if name == "" {
				name = programName(p, pid)
			}
			owners[inode] = name
		}
		if len(owners) == len(want) {
			break
		}
	}
	return owners
}

func programName(p Proc, pid string) string {
	if exe, err := p.ReadLink(path.Join(pid, "exe")); err == nil {
		exe = strings.TrimSuffix(exe, " (deleted)")
		if name := CleanProgram(path.Base(exe)); name != "" && name != "." && name != "/" {
			return name
		}
	}
	if b, err := p.ReadFile(path.Join(pid, "comm")); err == nil {
		return CleanProgram(string(b))
	}
	return ""
}

const maxProgram = 40

func CleanProgram(name string) string {
	name = strings.TrimSpace(name)
	var b strings.Builder
	n := 0
	for _, r := range name {
		if n == maxProgram {
			break
		}
		if unicode.IsSpace(r) {
			r = ' '
		}
		if !unicode.IsPrint(r) {
			continue
		}
		b.WriteRune(r)
		n++
	}
	return strings.TrimSpace(b.String())
}

func Without(ls []Listening, self string, ports ...int) []Listening {
	return slices.DeleteFunc(slices.Clone(ls), func(l Listening) bool {
		return (self != "" && l.Program == self) || (l.Port != 0 && slices.Contains(ports, l.Port))
	})
}

func Lines(ls []Listening) string {
	var b strings.Builder
	for _, l := range ls {
		b.WriteString(strconv.Itoa(l.Port))
		if name := CleanProgram(l.Program); name != "" {
			b.WriteByte('\t')
			b.WriteString(name)
		}
		b.WriteByte('\n')
	}
	return b.String()
}

func ParseLines(text string) []Listening {
	var out []Listening
	sc := bufio.NewScanner(strings.NewReader(text))
	for sc.Scan() {
		num, name, _ := strings.Cut(strings.TrimRight(sc.Text(), "\r"), "\t")
		port, err := strconv.Atoi(strings.TrimSpace(num))
		if err != nil || port < 1 || port > 65535 {
			continue
		}
		if slices.ContainsFunc(out, func(l Listening) bool { return l.Port == port }) {
			continue
		}
		out = append(out, Listening{Port: port, Program: CleanProgram(name)})
	}
	slices.SortFunc(out, func(a, b Listening) int { return a.Port - b.Port })
	return out
}
