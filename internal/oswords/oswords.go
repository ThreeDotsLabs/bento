package oswords

import (
	"os"
	"regexp"
	"runtime"
	"sort"
	"strings"
	"sync"
	"unicode"
	"unicode/utf8"
)

type vocabulary interface {
	say(s string) string
	fileManager() string
	keyring() string
	install(program string) string
}

type mac struct{}

func (mac) say(s string) string { return s }
func (mac) fileManager() string { return "Finder" }
func (mac) keyring() string     { return "Keychain" }

func (mac) install(program string) string { return "brew install " + program }

type pc struct {
	files, keys string
	words       *regexp.Regexp
	to          map[string]string
	mu          sync.Mutex
	said        map[string]string
}

func newPC(desktop string) *pc {
	d := strings.ToUpper(desktop)
	files, keys := "the file manager", "the keyring"
	switch {
	case strings.Contains(d, "KDE"):
		files, keys = "Dolphin", "KWallet"
	case strings.Contains(d, "GNOME"), strings.Contains(d, "UNITY"):
		files, keys = "Files", "GNOME Keyring"
	case strings.Contains(d, "CINNAMON"):
		files, keys = "Nemo", "GNOME Keyring"
	case strings.Contains(d, "XFCE"):
		files = "Thunar"
	}
	pairs := append([]string{
		"Finder", files,
		"Keychain", keys,
		"the Keychain item", "the " + strings.TrimPrefix(keys, "the ") + " item",
	}, pcPairs...)
	if bare, ok := strings.CutPrefix(keys, "the "); ok {
		for _, before := range []string{"the ", "The ", "your ", "Your ", "a ", "A ", "login ", "'s "} {
			pairs = append(pairs, before+"Keychain", before+bare)
		}
	}
	for i, n := 0, len(pairs); i < n; i += 2 {
		if strings.HasSuffix(pairs[i], "Mac") {
			pairs = append(pairs, pairs[i]+" sandbox", pairs[i]+" sandbox", pairs[i]+" Sandbox", pairs[i]+" Sandbox")
		}
	}
	type pair struct{ mac, pc string }
	var sorted []pair
	for i := 0; i < len(pairs); i += 2 {
		sorted = append(sorted, pair{pairs[i], pairs[i+1]})
	}
	sort.SliceStable(sorted, func(i, j int) bool { return len(sorted[i].mac) > len(sorted[j].mac) })
	to := map[string]string{}
	var alts []string
	for _, p := range sorted {
		to[p.mac] = p.pc
		alt := regexp.QuoteMeta(p.mac)
		if first, _ := utf8.DecodeRuneInString(p.mac); unicode.IsLetter(first) {
			alt = `\b` + alt
		}
		if last, _ := utf8.DecodeLastRuneInString(p.mac); unicode.IsLetter(last) && !strings.HasSuffix(p.mac, "sandbox") {
			alt += `\b`
		}
		alts = append(alts, alt)
	}
	return &pc{
		files: files, keys: keys, said: map[string]string{}, to: to,
		words: regexp.MustCompile(strings.Join(alts, "|")),
	}
}

func (p *pc) install(program string) string {
	return "install " + program + " with your package manager"
}

func (p *pc) say(s string) string {
	if out, ok := pcWhole[s]; ok {
		return out
	}
	if !namesTheMac(s) {
		return s
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if out, ok := p.said[s]; ok {
		return out
	}
	if len(p.said) > 4096 {
		clear(p.said)
	}
	out := p.words.ReplaceAllStringFunc(s, func(w string) string { return p.to[w] })
	p.said[s] = out
	return out
}

var macNames = []string{"Mac", "macOS", "Finder", "Keychain", "Library/Logs", "OrbStack", "System Settings", "faster tests", "brew install", "Activity Monitor"}

func namesTheMac(s string) bool {
	for _, n := range macNames {
		if strings.Contains(s, n) {
			return true
		}
	}
	return false
}

var pcWhole = map[string]string{
	"Macs": "Computers",
}

var pcPairs = []string{
	"the Mac sandbox", "the Mac sandbox",
	"Mac sandbox", "Mac sandbox",
	"a Mac with Apple silicon", "a Mac with Apple silicon",
	"install OrbStack or Docker Desktop", "install Docker (or Podman)",
	" (brew install lima)", "",
	"brew install lima", "install Lima",
	" (problem: ssh's words, and where macOS most likely keeps Bento off the local network, Bento's on what the user does: Privacy & Security › Local Network)", " (problem: ssh's words)",
	"~/Library/Logs/bento", "~/.local/state/bento",

	"This Mac has", "This computer has",
	"This Mac", "This Computer",
	"this Mac", "this computer",
	"your Mac", "your computer",
	"Your Mac", "Your computer",
	"Runs on Your Mac", "Runs on Your Computer",
	"Run on Your Mac", "Run on Your Computer",
	"the Mac", "the computer",
	"A closed Mac", "A closed computer",
	"The Mac", "The computer",
	"a Mac", "a computer",
	"A Mac", "A computer",
	"that Mac", "that computer",
	"another Mac", "another computer",
	"Another Mac", "Another computer",
	"each Mac", "each computer",
	"every Mac", "every computer",
	"one Mac", "one computer",
	"which Mac", "which computer",
	"no Mac", "no computer",
	"the user's Mac", "the user's computer",
	"their own Mac", "their own computer",
	"their Mac", "their computer",
	"whole Mac", "whole computer",
	"busy Mac", "busy computer",
	"quiet Mac", "quiet computer",
	"taken-back Mac", "taken-back computer",
	"network or Mac", "network or computer",
	"Mac busy", "Computer busy",
	"Mac facts", "Computer facts",
	"Macs", "computers",
	"a Mac folder", "a folder of this computer",
	"a Mac account", "an account of this computer",

	"the macOS clipboard", "the system clipboard",
	"in Activity Monitor", "in System Monitor",
	" or macOS says memory is short", "",
	", unless macOS says memory is short", "",
	"Allowed in System Settings.", "Your desktop shows them.",
	"Turned off for bento in System Settings.", "Turned off for bento in your desktop's settings.",
	"Not allowed yet. macOS asks when you press Turn On Notifications.", "Not allowed yet: allow bento in your desktop's notification settings.",
	"if macOS lets it", "if your desktop lets it",
	"macOS shows no test yet. Turn On Notifications first.", "Your desktop shows no test yet. Turn On Notifications first.",
	"Any sound file macOS plays, up to 30 seconds (wav, mp3, aiff).", "Any file paplay or aplay can play (wav).",
	"Sandboxes can't reach this Mac's Keychain, where claude keeps the sign-in you already have,", "Sandboxes can't read ~/.claude, where claude keeps the sign-in you already have,",
	"Sandboxes can't reach this Mac's Keychain, where claude keeps its sign-ins on this Mac,", "Sandboxes can't read ~/.claude, where claude keeps its sign-ins on this computer,",
	" macOS only.", " Linux has no secure input: it does nothing here.",
	"The token is kept in the Keychain.", "The token is kept in a file only you can read, in bento's config folder.",
	"Same build speed, faster tests, ready in a fraction of a second.", "The same speed as outside it, ready in a fraction of a second.",
	"Tests after an edit, faster than on the Mac", "Tests after an edit, as fast as outside it",
	"Shares your Mac's Docker VM with other containers", "Shares your computer's Docker with other containers, and its kernel where Docker runs in no VM",
	"Auto follows macOS appearance.", "Bento doesn't read the desktop's appearance on Linux yet, so Auto is Light.",
	"Light or dark, or as macOS is.", "Light or dark; Auto is Light on Linux, where Bento doesn't read the desktop's appearance yet.",
	"no sandbox, the macOS sandbox, Docker or a Private VM", "no sandbox, Docker or a Private VM",
	"native modules built for macOS break on Linux, and the other way round", "native modules built for this computer's system can break on the container's Debian, and the other way round",
	"an Intel Mac's Docker", "Docker on an x64 computer",
}

func (p *pc) fileManager() string { return p.files }
func (p *pc) keyring() string     { return p.keys }

var (
	vocabMu sync.RWMutex
	vocab   = vocabularyOf(runtime.GOOS, os.Getenv("XDG_CURRENT_DESKTOP"))
)

func vocabularyOf(goos, desktop string) vocabulary {
	if goos == "darwin" {
		return mac{}
	}
	return newPC(desktop)
}

func current() vocabulary {
	vocabMu.RLock()
	defer vocabMu.RUnlock()
	return vocab
}

func Say(s string) string { return current().say(s) }

func FileManager() string { return current().fileManager() }

func Keyring() string { return current().keyring() }

func Install(program string) string { return current().install(program) }

func UseMac() (restore func()) { return use(mac{}) }

func UseLinux(desktop string) (restore func()) { return use(newPC(desktop)) }

func use(v vocabulary) func() {
	vocabMu.Lock()
	prev := vocab
	vocab = v
	vocabMu.Unlock()
	return func() {
		vocabMu.Lock()
		vocab = prev
		vocabMu.Unlock()
	}
}
