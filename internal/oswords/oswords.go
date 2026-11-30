package oswords

import (
	"os"
	"runtime"
	"strings"
	"sync"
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
	replacer    *strings.Replacer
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
	return &pc{
		files: files, keys: keys, said: map[string]string{},
		replacer: strings.NewReplacer(
			"the Mac sandbox", "the Mac sandbox",
			"Mac sandbox", "Mac sandbox",
			"This Mac", "This Computer",
			"this Mac", "this computer",
			"your Mac's", "your computer's",
			"your Mac", "your computer",
			"the Mac's", "the computer's",
			"the Mac", "the computer",
			"on a Mac", "on a computer",
			"Finder", files,
			"Keychain", keys,
			"~/Library/Logs/bento", "~/.local/state/bento",
		),
	}
}

func (p *pc) install(program string) string {
	return "install " + program + " with your package manager"
}

func (p *pc) say(s string) string {
	if !strings.Contains(s, "Mac") && !strings.Contains(s, "Finder") && !strings.Contains(s, "Keychain") && !strings.Contains(s, "Library/Logs") {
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
	out := p.replacer.Replace(s)
	p.said[s] = out
	return out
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
