package sshremenv

import (
	"bufio"
	"errors"
	"io"
	"io/fs"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/files"
	"github.com/ThreeDotsLabs/bento/internal/remenv"
)

func ConfigHosts(fsys files.FS) ([]remenv.ConfigHost, error) {
	home, err := fsys.UserHomeDir()
	if err != nil {
		return nil, err
	}
	var out []remenv.ConfigHost
	seen := map[string]bool{}
	err = readConfig(fsys, filepath.Join(home, ".ssh", "config"), home, 0, &out, seen)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	return out, err
}

func readConfig(fsys files.FS, p, home string, depth int, out *[]remenv.ConfigHost, seen map[string]bool) error {
	b, err := fsys.ReadFile(p)
	if err != nil {
		return err
	}
	return parseConfig(fsys, strings.NewReader(string(b)), home, depth, out, seen)
}

func parseConfig(fsys files.FS, r io.Reader, home string, depth int, out *[]remenv.ConfigHost, seen map[string]bool) error {
	var cur []int
	sc := bufio.NewScanner(r)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		key, val := splitConfigLine(line)
		switch strings.ToLower(key) {
		case "host":
			cur = nil
			for _, name := range strings.Fields(val) {
				if strings.ContainsAny(name, "*?!") || seen[name] {
					continue
				}
				seen[name] = true
				*out = append(*out, remenv.ConfigHost{Name: name})
				cur = append(cur, len(*out)-1)
			}
		case "match":
			cur = nil
		case "hostname":
			for _, i := range cur {
				(*out)[i].HostName = val
			}
		case "user":
			for _, i := range cur {
				(*out)[i].User = val
			}
		case "port":
			n, _ := strconv.Atoi(val)
			for _, i := range cur {
				(*out)[i].Port = n
			}
		case "proxyjump":
			for _, i := range cur {
				(*out)[i].Jump = val
			}
		case "include":
			if depth > 4 {
				continue
			}
			for _, pat := range strings.Fields(val) {
				if strings.HasPrefix(pat, "~/") {
					pat = filepath.Join(home, pat[2:])
				} else if !filepath.IsAbs(pat) {
					pat = filepath.Join(home, ".ssh", pat)
				}
				matches, _ := fsys.Glob(pat)
				for _, m := range matches {
					_ = readConfig(fsys, m, home, depth+1, out, seen)
				}
			}
		}
	}
	return sc.Err()
}

func splitConfigLine(line string) (string, string) {
	i := strings.IndexAny(line, " \t=")
	if i < 0 {
		return line, ""
	}
	key := line[:i]
	val := strings.TrimLeft(line[i:], " \t=")
	return key, strings.Trim(strings.TrimSpace(val), `"`)
}

func SSHHosts(fsys files.FS) ([]remenv.ConfigHost, error) {
	list, err := ConfigHosts(fsys)
	if err != nil {
		return nil, err
	}
	named := map[string]bool{}
	for _, c := range list {
		named[c.Name] = true
		if c.HostName != "" {
			named[c.HostName] = true
		}
	}
	known, _ := KnownHosts(fsys)
	for _, k := range known {
		if !named[k.Name] {
			list = append(list, k)
		}
	}
	return list, nil
}

const (
	maxKnownBytes = 1 << 20
	maxKnownHosts = 500
)

var forges = map[string]bool{
	"github.com": true, "gitlab.com": true, "bitbucket.org": true, "codeberg.org": true,
	"ssh.dev.azure.com": true, "vs-ssh.visualstudio.com": true, "git.sr.ht": true,
}

func KnownHosts(fsys files.FS) ([]remenv.ConfigHost, error) {
	home, err := fsys.UserHomeDir()
	if err != nil {
		return nil, err
	}
	b, err := fsys.ReadFile(filepath.Join(home, ".ssh", "known_hosts"))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if len(b) > maxKnownBytes {
		b = b[:maxKnownBytes]
	}
	var out []remenv.ConfigHost
	names, keys := map[string]bool{}, map[string]bool{}
	sc := bufio.NewScanner(strings.NewReader(string(b)))
	sc.Buffer(make([]byte, 64<<10), 256<<10)
	for sc.Scan() && len(out) < maxKnownHosts {
		f := strings.Fields(sc.Text())
		if len(f) < 3 || strings.HasPrefix(f[0], "#") || strings.HasPrefix(f[0], "@") {
			continue
		}
		key := f[1] + " " + f[2]
		for _, n := range strings.Split(f[0], ",") {
			name, port := knownName(n)
			if name == "" || forges[strings.ToLower(name)] {
				continue
			}
			id := name + ":" + strconv.Itoa(port)
			if !names[id] && !keys[key] {
				out = append(out, remenv.ConfigHost{Name: name, Port: port, Known: true})
			}
			names[id], keys[key] = true, true
			break
		}
	}
	return out, nil
}

func knownName(n string) (string, int) {
	if n == "" || strings.HasPrefix(n, "|") || strings.ContainsAny(n, "*?!") {
		return "", 0
	}
	if !strings.HasPrefix(n, "[") {
		return n, 0
	}
	end := strings.Index(n, "]:")
	if end < 0 {
		return "", 0
	}
	port, err := strconv.Atoi(n[end+2:])
	if err != nil || port <= 0 || port > 65535 {
		return "", 0
	}
	return n[1:end], port
}
