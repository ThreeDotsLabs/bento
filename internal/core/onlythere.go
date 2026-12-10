package core

import (
	"path"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/ThreeDotsLabs/bento/internal/remenv"
)

const WhyChanged = "it changed while bento copied it, so bento couldn't check that the copy on This Mac is whole: something there still wrote it after its agents ended"

func OnlyThereTag(place string) string { return "only on " + place }

func KeepItWords(place, why, home string, files []string) string {
	if why == WhyChanged {
		return "Cancel, then Remove bento's Server… copies it again once nothing writes it on " + place + "."
	}
	dir := ""
	if len(files) > 0 {
		dir = path.Dir(files[0])
		for _, f := range files[1:] {
			for !strings.HasPrefix(f, dir+"/") && dir != "/" && dir != "." {
				dir = path.Dir(dir)
			}
		}
	}
	if home != "" {
		if rest, ok := strings.CutPrefix(dir, strings.TrimSuffix(home, "/")+"/"); ok {
			dir = remenv.Tilde(rest)
		}
	}
	if dir == "" || dir == "." {
		dir = "~/" + remenv.AgentsRoot
	}
	return "To keep it, copy it from " + place + " yourself first: it is in " + dir + "."
}

type ConvCopyCheck struct {
	Same, HereNewer bool
	HereMore        int64
	ThereMore       int64
	Rewritten       bool
	Written         time.Time
	CantBring       string
}

func (c ConvCopyCheck) Differs() bool { return c.ThereMore > 0 || c.Rewritten }

func (c ConvCopyCheck) Tag(place string) string {
	if c.Differs() {
		return "newer on " + place
	}
	return "on This Mac too"
}

func (c ConvCopyCheck) Fact() string {
	switch {
	case c.Same:
		return "the same as the copy on This Mac"
	case c.HereNewer:
		return "the copy on This Mac is " + SizeWords(c.HereMore) + " longer"
	case c.Rewritten:
		return "rewritten since the copy on This Mac"
	}
	return SizeWords(c.ThereMore) + " longer than the copy on This Mac"
}

func (c ConvCopyCheck) Keep() string {
	switch {
	case c.Same, c.HereNewer:
		return ""
	case c.CantBring != "":
		return "bento can't copy the newer one: " + strings.TrimSuffix(c.CantBring, ".") + "."
	case c.Rewritten:
		return "Cancel, then Remove bento's Server… copies it to This Mac first, beside the older one."
	}
	return "Cancel, then Remove bento's Server… copies the rest to This Mac first."
}

func (c ConvCopyCheck) Words(place string) string {
	when := c.Written.Local().Format("Jan 2 15:04")
	switch {
	case c.Same:
		return "bento compared it with the copy on This Mac after the question was asked: they are the same. Remove bento's Server deletes the one on " + place + "; the copy here stays."
	case c.HereNewer:
		return "The copy on This Mac is the newer one: it holds all of the one on " + place + " and " + SizeWords(c.HereMore) + " more. Remove bento's Server deletes the one on " + place + "; nothing of it is lost."
	}
	what := "The one on " + place + " is " + SizeWords(c.ThereMore) + " longer, last written " + when
	if c.Rewritten {
		what = "The one on " + place + " was rewritten after bento's copy, last written " + when
	}
	return what + "; the copy on This Mac is the older one. Remove bento's Server deletes the newer one; the copy here stays. " + c.Keep()
}

func StayWords(place, why, home string, files []string) string {
	return WhySentence(why) + " Remove bento's Server deletes it. " + KeepItWords(place, why, home, files)
}

func WhySentence(why string) string {
	why = strings.TrimSuffix(strings.TrimSpace(why), ".")
	if why == "" {
		return ""
	}
	if !strings.HasPrefix(why, "bento") {
		r, n := utf8.DecodeRuneInString(why)
		why = string(unicode.ToUpper(r)) + why[n:]
	}
	return why + "."
}

func OlderListWords(place, update string) string {
	s := "bento's server on " + place + " is an older version: it lists only the conversations of agents started from this Mac. Others are on " + place + " too and not on this list."
	if update != "" {
		return s + " " + update + " on " + place + "'s page lists them all."
	}
	return s + " This bento carries no newer server to update it with."
}

func ServerDeletesWords(place string) string {
	return "Then bento deletes on " + place + " what it put there: its server and its logs (" + remenv.Tilde(remenv.ServerRoot) + ", " + remenv.Tilde(remenv.StateDir) +
		"), its service, the agent programs it sent, the agents' containers and the images bento built, and the agents' folders, " + remenv.Tilde(remenv.AgentsRoot) + ", with every conversation in them."
}
