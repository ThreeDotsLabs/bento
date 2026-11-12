package app

import (
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/github"
)

func (a *App) readRowContext(cardID core.ID) {
	card, ok := a.State.Card(cardID)
	if !ok || !card.Open() {
		return
	}
	for _, it := range card.Items {
		if it.Kind != core.KindAddRemote || it.Param(core.AddRemoteParamURL) != "" || a.rowReads[it.ID] {
			continue
		}
		if a.rowReads == nil {
			a.rowReads = map[core.ID]bool{}
		}
		a.rowReads[it.ID] = true
		l, err := github.ParseLink(it.Param("remote"))
		if err != nil {
			continue
		}
		itemID := it.ID
		sp, inSpace := a.State.Space(core.ID(it.Param("space")))
		if !inSpace {
			use, _ := card.UseRow()
			url := a.cloneURL(l.Repo, isSSH(use.Param(core.UseParamURL)))
			have := "origin → " + use.Param(core.UseParamRepo) + " (after the row above)"
			a.apply(a.now(), core.SetRowFacts{CardID: cardID, ItemID: itemID, Facts: it.Facts, Params: map[string]string{core.AddRemoteParamURL: url, core.AddRemoteParamHave: have}})
			continue
		}
		dir := expandPath(a.Files, sp.Path)
		a.background(func() {
			ssh := false
			var lines []string
			for _, r := range a.remotesOf(dir) {
				u, _ := a.remoteURLOf(dir, r.Name)
				kind := "HTTPS"
				if isSSH(u) {
					kind = "SSH"
				}
				if r.Name == "origin" {
					ssh = isSSH(u)
				}
				lines = append(lines, r.Name+" → "+r.Repo+" ("+kind+")")
			}
			url := a.cloneURL(l.Repo, ssh)
			a.post(func() {
				c, ok := a.State.Card(cardID)
				if !ok || !c.Open() {
					return
				}
				row, ok := c.Item(itemID)
				if !ok {
					return
				}
				a.apply(a.now(), core.SetRowFacts{CardID: cardID, ItemID: itemID, Facts: row.Facts,
					Params: map[string]string{core.AddRemoteParamURL: url, core.AddRemoteParamHave: strings.Join(lines, "\n")}})
			})
		})
	}
}
