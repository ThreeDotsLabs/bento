package core

import "fmt"

const BentoCommandLabel = "Install the bento Command…"

const RunOpInstallCommand = "install_command"

type BentoCommandState int

const (
	BentoCommandWrites BentoCommandState = iota
	BentoCommandHere
	BentoCommandOther
	BentoCommandByHand
	BentoCommandMoveFirst
)

type BentoCommand struct {
	State   BentoCommandState
	Program string
	Link    string
	Points  string
	Line    string
	Why     string
}

type InstallBentoCommand struct{ Link string }

func (InstallBentoCommand) isCommand() {}

type BentoCommandAsked struct{ Link string }

func (BentoCommandAsked) isEvent() {}

func (c BentoCommand) Said() (title, body string, ok bool) {
	switch c.State {
	case BentoCommandHere:
		return "The bento command is installed already", c.Link + " starts this app.", true
	case BentoCommandOther:
		what := c.Link + " is there already, and it isn't this app's."
		if c.Points != "" {
			what = c.Link + " starts " + c.Points + "."
		}
		return "Another bento is on your PATH", what + " It stays as it is. To use this app, remove that one, then choose " + BentoCommandLabel + " again.", true
	case BentoCommandMoveFirst:
		return "Move bento to Applications first", c.Why, true
	}
	return "", "", false
}

func BentoCommandInstalled(link string) Notice {
	return Notice{Title: "The bento command is installed", Body: fmt.Sprintf("Type bento . in a project's folder to open it here. The link is %s.", link), Info: true}
}

func BentoCommandNotInstalled(why string) Notice {
	return Notice{Title: "The bento command wasn't installed", Body: why}
}
