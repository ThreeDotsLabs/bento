package shipview

import (
	"net/url"
	"strings"

	"gioui.org/layout"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

type madeLinks struct {
	url, inBento, onWeb, host string
}

func madeLinksOf(it core.ApprovalItem) madeLinks {
	if it.Result != core.ResultDone && it.Result != core.ResultFailed {
		return madeLinks{}
	}
	raw := strings.TrimSpace(it.Out["url"])
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" {
		return madeLinks{}
	}
	host := strings.TrimPrefix(strings.ToLower(u.Hostname()), "www.")
	site := it.PRWords().SiteName()
	if uiview.IsGitHubHost(host) {
		site = uiview.GitHubSite
	}
	m := madeLinks{url: raw, onWeb: "Open on " + site + " ↗", host: host}
	if ref, _, ok := core.GitHubRef(raw); ok {
		_, mark, n := core.RefParts(ref)
		m.inBento = "Open " + mark + n
	}
	return m
}

func (u *ShipView) MadeLinks(it core.ApprovalItem, r *uiview.ApprovalRow, id string) layout.Widget {
	m := madeLinksOf(it)
	if m.url == "" {
		return nil
	}
	return func(gtx layout.Context) layout.Dimensions {
		if r.OpenMade.Clicked(gtx) && m.inBento != "" {
			u.Sink().Push(core.OpenGitHubLink{Link: m.url})
		}
		if r.OpenMadeWeb.Clicked(gtx) && u.Pulls() != nil {
			u.Pulls().OpenURL(m.url)
		}
		links := []layout.FlexChild{}
		if m.inBento != "" {
			links = append(links, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.LinkSized(gtx, &r.OpenMade, id+":open-made", m.inBento, theme.TextSizeSmall)
			}), kit.Hspace(theme.Pad))
		}
		links = append(links, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.TipWith(gtx, id+":open-made-web:tip", m.host, "", kit.TipAbove, func(gtx layout.Context) layout.Dimensions {
				return u.LinkSized(gtx, &r.OpenMadeWeb, id+":open-made-web", m.onWeb, theme.TextSizeSmall)
			})
		}))
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx, links...)
	}
}
