package sandbox

import (
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/core"
)

type Place = core.StartPlace

func PlaceOf(sb core.Sandbox) Place {
	if !sb.On() {
		return Place{}
	}
	return Place{Type: sb.Type, Network: sb.Net(), DockerSocket: hasMacDocker(sb)}
}

func RemEnvPlace(sb core.Sandbox) Place {
	return Place{RemEnv: true, Network: sb.Net()}
}

func hasMacDocker(sb core.Sandbox) bool {
	return sb.Type == core.SandboxDocker && sb.Docker == core.DockerSocket
}

func WithoutAsking(space core.Sandbox, at Place) bool {
	switch {
	case !EditsAllowed(space):
		return false
	case !at.RemEnv && at.Type == core.SandboxNone:
		return false
	case at.DockerSocket || opensMore(at, space):
		return false
	}
	return at.RemEnv || !LooserPick(space, at.Type)
}

func EditsAllowed(space core.Sandbox) bool {
	return space.Edits == core.EditsAllow && AllowWhy(space) == ""
}

func AllowWhy(space core.Sandbox) string {
	switch {
	case !space.On():
		return "Allow holds only inside a sandbox: without one, agents ask."
	case hasMacDocker(space):
		return "Agents with Docker's socket always ask: through it they can reach any folder on this Mac."
	}
	return ""
}

func AllowPausedWords(space core.Sandbox) string {
	if !hasMacDocker(space) {
		return AllowWhy(space)
	}
	return "Allow does nothing while agents have Docker's socket: through it they can reach any folder on this Mac, so they ask. It works again once Docker inside is None."
}

func AllowLeftWords(given core.AllowGiven, now core.SandboxType) string {
	const says = ".bento/space.local.yml still says Allow, but "
	if given.In == now || given.In == core.SandboxNone {
		return says + "this went back to Ask since. Choose Allow to give it again."
	}
	return says + "that was given for " + theSandbox(given.In) + ". Choose Allow to give it for " + theSandbox(now) + "."
}

func theSandbox(t core.SandboxType) string {
	if t == core.SandboxDocker {
		return t.Name()
	}
	return "the " + t.Name()
}

func opensMore(at Place, space core.Sandbox) bool {
	t, own := at.Type, space.Type
	if at.RemEnv {
		t, own = core.SandboxDocker, core.SandboxDocker
	}
	return NetworkRun(t, at.Network).Parts.Looser(NetworkRun(own, space.Net()).Parts)
}

const EditsAppliesWords = "An agent type of your own asks as its own settings say. Running agents change when they restart."

func EditsAskWords(space string, sb core.Sandbox, remEnvs []string) string {
	return "Agents ask before each edit and command, as they do outside a sandbox. " +
		"Allow lets every agent in " + space + ", now and later, work in " + editsPlaces(sb, remEnvs) + " without asking."
}

func EditsAllowWords(space string, sb core.Sandbox, remEnvs []string) string {
	return "Every agent in " + space + ", now and later, edits files and runs commands in " + strings.TrimSuffix(editsPlaces(sb, remEnvs), ",") +
		", until you set this back to Ask in Settings › " + space + " › Sandbox. " + stillHeldWords(sb)
}

func stillHeldWords(sb core.Sandbox) string {
	var held []string
	if !opensKeys(sb) {
		held = append(held, "keys")
	}
	held = append(held, "sudo")
	if !opensMacPorts(sb) {
		held = append(held, "ports")
	}
	return "The sandbox still keeps agents away from this Mac's " + core.AndList(held) + "."
}

func editsPlaces(sb core.Sandbox, remEnvs []string) string {
	own := "its " + ownSandboxName(sb.Type)
	if len(remEnvs) == 0 {
		return own
	}
	return own + ", and in Docker on " + core.AndList(remEnvs) + ","
}

func ownSandboxName(t core.SandboxType) string {
	switch t {
	case core.SandboxDocker:
		return "Docker sandbox"
	case core.SandboxNone:
		return "sandbox"
	}
	return t.Name()
}
