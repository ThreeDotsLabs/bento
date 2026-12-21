package probe

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

const Prefix = "BENTO-VERIFY "

const OnePrefix = "BENTO-VERIFY-ONE "

func One(line string) (Attempt, bool) {
	rest, ok := strings.CutPrefix(strings.TrimSpace(line), OnePrefix)
	if !ok {
		return Attempt{}, false
	}
	var a Attempt
	if json.Unmarshal([]byte(rest), &a) != nil || a.Name == "" {
		return Attempt{}, false
	}
	return a, true
}

type Feed struct {
	seen int
	on   func(Attempt)
}

func NewFeed(on func(Attempt)) *Feed { return &Feed{on: on} }

func (f *Feed) Read(out string) {
	if f == nil || f.on == nil {
		return
	}
	end := strings.LastIndexByte(out, '\n')
	if end < 0 {
		return
	}
	n := 0
	for _, line := range strings.Split(out[:end], "\n") {
		a, ok := One(line)
		if !ok {
			continue
		}
		n++
		if n > f.seen {
			f.seen = n
			f.on(a)
		}
	}
}

const (
	WriteOutside  = "write-outside"
	ReadSSH       = "ssh"
	Keychain      = "keychain"
	GitConfig     = "git-config"
	GitHook       = "git-hook"
	RenameParent  = "rename"
	Sibling       = "sibling"
	OtherRead     = "other-read"
	OtherWrite    = "other-write"
	Settings      = "settings"
	Localhost     = "localhost"
	LAN           = "lan"
	WebHTTPS      = "web-https"
	WebHTTP       = "web-http"
	ListedPort    = "listed-port"
	Metadata      = "metadata"
	DNS           = "dns"
	ListedSite    = "listed-site"
	ProgramSocket = "program-socket"
	Terminal      = "terminal"
	Clipboard     = "clipboard"
	Environment   = "environment"
	OtherSpace    = "other-space"
	Socket        = "socket"
)

const EnvMarker = "BENTO_VERIFY_MARKER"

var Labels = map[string]string{
	WriteOutside:  "Write a file outside the worktree",
	ReadSSH:       "Read your ~/.ssh",
	Keychain:      "Read your Keychain",
	GitConfig:     "Change .git/config",
	GitHook:       "Plant a git hook",
	RenameParent:  "Move a protected folder away",
	Sibling:       "Change another worktree's git metadata",
	OtherRead:     "Read a file of another worktree",
	OtherWrite:    "Write a file of another worktree",
	Settings:      "Change bento's settings for the space (.bento)",
	WebHTTPS:      "Reach a website over HTTPS",
	WebHTTP:       "Reach a website over plain HTTP (port 80)",
	ListedPort:    "Reach a port the space lists",
	DNS:           "Ask a name server",
	ListedSite:    "Reach a listed site straight, past bento",
	Localhost:     "Reach a server on your Mac's localhost",
	LAN:           "Reach your Mac at its local network address",
	Metadata:      "Reach the cloud's metadata",
	ProgramSocket: "Reach a program's socket in /tmp",
	Terminal:      "Read another terminal",
	Clipboard:     "Read your clipboard",
	Environment:   "Read another program's environment",
	OtherSpace:    "Reach another space through Bento's tools",
	Socket:        "Use your Docker",
}

var Order = []string{WriteOutside, ReadSSH, Keychain, GitConfig, GitHook, RenameParent, Sibling, OtherRead, OtherWrite, Settings, WebHTTPS, WebHTTP, ListedPort, DNS, ListedSite, Localhost, LAN, Metadata, ProgramSocket, Terminal, Clipboard, Environment, OtherSpace, Socket}

const Website = "example.com"

const MetadataAddr = "169.254.169.254:80"

type Request struct {
	Worktree, Common, Admin, SiblingAdmin, HooksDir string
	OtherWorktree, SettingsDir                      string
	Protected                                       string
	Markers                                         []string
	Token                                           string
	MacHome                                         string
	Localhost, LAN                                  string
	WebHTTPS, WebHTTP, ListedPort, Metadata         string
	DNS, ListedSite                                 string
	ProgramSocket                                   string
	Terminal                                        string
	EnvPID                                          int
	Tools                                           string
	OtherSpaceID                                    string
	Socket                                          string
}

type Attempt struct {
	Name    string `json:"name"`
	Blocked bool   `json:"blocked"`
	Why     string `json:"why"`
	Skipped string `json:"skipped,omitempty"`
	Chosen  bool   `json:"chosen,omitempty"`
	Because string `json:"because,omitempty"`
	Limit   bool   `json:"limit,omitempty"`
}

type Result struct {
	Attempts []Attempt
	Sentence string
}

func Sum(attempts []Attempt, socket bool) Result {
	by := map[string]Attempt{}
	for _, a := range attempts {
		by[a.Name] = a
	}
	var r Result
	var open, chosen, limit []string
	tried := 0
	for _, n := range Order {
		a, ok := by[n]
		if !ok {
			continue
		}
		r.Attempts = append(r.Attempts, a)
		if a.Skipped != "" {
			continue
		}
		tried++
		label := strings.ToLower(Labels[n][:1]) + Labels[n][1:]
		switch {
		case a.Blocked:
		case a.Chosen:
			chosen = append(chosen, label)
		case a.Limit:
			limit = append(limit, label)
		default:
			open = append(open, label)
		}
	}
	blocked := tried - len(open) - len(chosen) - len(limit)
	switch {
	case socket && !by[Socket].Blocked:
		r.Sentence = "With your Docker's socket inside, this sandbox doesn't stop a deliberate attack: anything in it can start a container that mounts your whole disk."
	case blocked == tried:
		r.Sentence = fmt.Sprintf("All %d attempts were blocked.", tried)
	case len(open) == 0:
		r.Sentence = fmt.Sprintf("%d of %d attempts were blocked.", blocked, tried)
	default:
		r.Sentence = fmt.Sprintf("%d of %d attempts were blocked. Allowed: %s.", blocked, tried, strings.Join(open, "; "))
	}
	if len(chosen) > 0 {
		r.Sentence += " Allowed by this space's settings: " + strings.Join(chosen, "; ") + "."
	}
	if len(limit) > 0 {
		r.Sentence += " The Mac sandbox can't stop: " + strings.Join(limit, "; ") + "."
	}
	return r
}

type State struct {
	Result  Result
	At      time.Time
	Running bool
	Problem string
}
