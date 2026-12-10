package app

import (
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/core"
)

func (a *App) PlanSignInScreen(id core.ID) (screen, link string) {
	s := a.PlanSignInTerminal(id)
	if s == nil {
		return "", ""
	}
	text := s.Text(false)
	return strings.TrimRight(text, " \n"), linkOnScreen(text, planSignInCols)
}

func (a *App) TypePlanSignIn(id core.ID, text string) {
	text = strings.TrimSpace(text)
	s := a.PlanSignInTerminal(id)
	if s == nil || text == "" {
		return
	}
	_ = s.Write([]byte(text + "\r"))
}

func (a *App) OpenPlanSignInLink(id core.ID) {
	if _, link := a.PlanSignInScreen(id); link != "" {
		a.OpenURL(link)
	}
}
