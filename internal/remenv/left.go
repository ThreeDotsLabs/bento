package remenv

import (
	"regexp"
	"strconv"
	"strings"
)

const (
	LeftImageOtherBento      = "image-other-bento"
	LeftImageOtherContainers = "image-other-containers"
	LeftDockerUnknownInstall = "docker-install-unknown"
)

const (
	LeftKey    = "BNTO:leftkind="
	OldLeftKey = "BNTO:left="
)

type Left struct {
	Kind, Name string
	Old        string
}

const (
	maxLeftName  = 100
	maxLeftShown = 8
)

var kindForm = regexp.MustCompile(`^[a-z][a-z-]{0,39}$`)

var oldImageLine = regexp.MustCompile(`^the image (\S+), which agents of another bento on this machine use too$`)

func ParseLeft(out string) []Left {
	var left []Left
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimSuffix(line, "\r")
		if rest, ok := strings.CutPrefix(line, LeftKey); ok {
			kind, name, _ := strings.Cut(rest, " ")
			left = append(left, Left{Kind: kind, Name: name})
			continue
		}
		if rest, ok := strings.CutPrefix(line, OldLeftKey); ok {
			if m := oldImageLine.FindStringSubmatch(rest); m != nil {
				left = append(left, Left{Kind: LeftImageOtherBento, Name: m[1]})
				continue
			}
			left = append(left, Left{Old: rest})
		}
	}
	return left
}

func LeftWords(remEnv string, left []Left) string {
	if len(left) == 0 {
		return ""
	}
	var parts []string
	for i, l := range left {
		if i == maxLeftShown {
			parts = append(parts, "and "+strconv.Itoa(len(left)-maxLeftShown)+" more")
			break
		}
		parts = append(parts, leftSentence(remEnv, l))
	}
	return "Left there: " + strings.Join(parts, "; ") + "."
}

func leftSentence(remEnv string, l Left) string {
	switch {
	case l.Old != "":
		return remEnv + " said: " + quoted(l.Old)
	case l.Kind == LeftImageOtherBento:
		return "the image " + quoted(l.Name) + ", which agents of another bento on this machine use too"
	case l.Kind == LeftImageOtherContainers:
		return "the image " + quoted(l.Name) + ", which other containers on this machine run on"
	case l.Kind == LeftDockerUnknownInstall:
		return "bento's containers, volumes and images in Docker, as the id that tells this install's own from another bento's couldn't be read"
	case kindForm.MatchString(l.Kind):
		return "something " + remEnv + " named: " + quoted(l.Name)
	}
	return "something " + remEnv + " named: " + quoted(strings.TrimSpace(l.Kind+" "+l.Name))
}

func quoted(s string) string {
	s = strings.NewReplacer("“", "", "”", "", `"`, "").Replace(s)
	return "“" + Line(s, maxLeftName) + "”"
}

func RemoveStaysWords(f Facts) string {
	var parts []string
	if f.Server.DockerRecord {
		parts = append(parts, "Docker's record "+Tilde(DockerPut)+", which Remove Docker… needs")
	}
	if f.Server.ShareKept {
		parts = append(parts, "the other files in "+Tilde(ShareRoot)+", which aren't the server's")
	}
	if f.Server.StateKept {
		parts = append(parts, "the other files in "+Tilde(OldStateDir)+", which aren't the server's")
	}
	if f.Server.InstallID == "" && (f.Docker.Account.Installed || f.Docker.Machine.Path != "") {
		parts = append(parts, "whatever bento's agents have in Docker, as this Mac couldn't read the id that tells this install's own from another bento's")
	}
	if len(parts) == 0 {
		return ""
	}
	return "Stays: " + strings.Join(parts, "; ") + "."
}
