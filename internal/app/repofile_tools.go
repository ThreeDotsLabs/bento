package app

import (
	"strconv"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/oswords"
	"github.com/ThreeDotsLabs/bento/internal/said"
	"github.com/ThreeDotsLabs/bento/internal/spacesettings"
)

type fileRowOut struct {
	Group   string `json:"group"`
	Setting string `json:"setting"`
	Key     string `json:"key"`
	Value   string `json:"value"`
	Was     string `json:"was,omitempty"`
	Lets    string `json:"lets_through"`
	Commit  string `json:"commit,omitempty"`
}

func (a *App) repoFileOut(sp core.Space) map[string]any {
	if sp.Path == "" {
		return nil
	}
	out := map[string]any{}
	trust := a.State.RepoTrustOf(sp.ID)
	if trust.Trusted {
		state := "Trusted"
		if !trust.Since.IsZero() {
			state += " since " + trust.Since.Local().Format("2 Jan 2006")
		}
		if w := trust.Via.Words(); w != "" {
			state += " (set by the user " + w + ")"
		}
		out["repository"] = state + ": " + sp.Name + "'s space.yml applies without asking, after every change"
	} else {
		out["repository"] = "Restricted: each value of " + sp.Name + "'s space.yml that reaches the Mac waits for the user's Allow"
	}
	rows := func(cs []core.TeamChange) []fileRowOut {
		sb := spacesettings.PromptSandbox(cs, sp.Sandbox.Type)
		var rs []fileRowOut
		for _, c := range cs {
			r := fileRowOut{Group: oswords.Say(spacesettings.PromptGroupTitle(spacesettings.PromptGroupOf(c.Key, c.Now, sb), sp.Name, sb)),
				Setting: said.Marked(c.Label), Key: c.Key, Value: spacesettings.PromptValue(c.Now),
				Lets: oswords.Say(spacesettings.PromptSubIn(sp, cs, c, sb, a.newWorktreesOn(sp)))}
			if r.Setting == "" {
				r.Setting = spacesettings.Name(c.Key)
			}
			if c.Was != "" {
				r.Was = spacesettings.PromptValue(c.Was)
			}
			if c.From.Hash != "" {
				r.Commit = cutHash(c.From.Hash) + " " + c.From.Subject
				if c.From.By != "" {
					r.Commit += " by " + c.From.By
				}
			}
			rs = append(rs, r)
		}
		return rs
	}
	asking := sp.Team.Asking()
	var kept []core.TeamChange
	for _, c := range sp.Team.Waiting {
		if c.Kept {
			kept = append(kept, c)
		}
	}
	switch {
	case len(asking) > 0:
		sb := spacesettings.PromptSandbox(asking, sp.Sandbox.Type)
		out["waits_for_the_user"] = map[string]any{
			"prompt": oswords.Say(spacesettings.PromptTitle(sp.Name, asking, sb)),
			"rows":   rows(asking),
		}
	default:
		out["waits_for_the_user"] = "nothing"
	}
	if len(kept) > 0 {
		out["not_allowed"] = map[string]any{
			"said": "the user said Don't Allow: agents start without these until space.yml changes one",
			"rows": rows(kept),
		}
	}
	switch w := a.fileWaits(sp.ID); {
	case w != nil:
		out["starts"] = "stopped: " + w.Error() + ", never answered: no agent, Run, new worktree or service starts in " + sp.Name + " until the user answers; a tab it stopped starts then by itself, a refused call isn't kept: call again"
	case sp.Team.Why == core.TeamWaitsNoRecord && len(asking) > 0:
		out["starts"] = "go on: bento has no record that the user allowed these; what it used before stays in use until the user answers, without what changed since"
	case len(asking) > 0:
		out["starts"] = "go on: agents start with what the user allowed before, without what waits"
	}
	var findings []string
	if f := sp.LocalFinding; f != nil {
		if f.Fix != "" {
			findings = append(findings, sp.Name+"'s repository tracks "+f.Path+", so Bento doesn't read it: it is for one person's settings. The fix, the user's: "+f.Fix+", then commit")
		} else {
			findings = append(findings, "Bento doesn't read "+f.Path+": git couldn't say whose it is ("+f.Why+")")
		}
	}
	set := a.SpaceSettings(sp.Path)
	if pr := set.Problem; pr != nil {
		switch {
		case pr.Invalid:
			findings = append(findings, sp.Name+"'s space.yml is not in use: "+pr.Msg)
		case pr.Typo:
			findings = append(findings, sp.Name+"'s "+pr.Head()+": "+pr.Detail())
		default:
			findings = append(findings, sp.Name+"'s space.yml doesn't read: "+pr.Detail())
		}
	}
	if key := set.File.Closed; key != "" {
		findings = append(findings, "Bento keeps all of "+sp.Name+"'s space.yml out: it couldn't keep "+spacesettings.Name(key)+" ("+key+") out alone; the values in use before stay in use")
	}
	for _, k := range set.Unknown {
		findings = append(findings, "This Bento doesn't know "+k.Key+" (line "+strconv.Itoa(k.Line)+" of "+k.Path+"): left out")
	}
	if len(findings) > 0 {
		out["findings"] = findings
	}
	can := "Nothing of it by yourself: only the user answers, in Settings › " + sp.Name + " › Overview."
	if len(asking) > 0 || len(kept) > 0 {
		can += " You can propose their Allow on your card: apply_team_changes, the whole file at once, as its prompt (one Allow, no row alone)."
	}
	if trust.Trusted {
		can += " Revoke of Trusted: propose_settings " + core.RepoTrustKey + " " + core.RepoTrustRestricted + "."
	} else {
		can += " Trusted (every later change applies without asking; anyone who can change space.yml can then run commands on the Mac): propose_settings " + core.RepoTrustKey + " " + core.RepoTrustTrusted + ", only if the user asks for it."
	}
	out["you_can"] = oswords.Say(can)
	return out
}

func fileReaches(sp core.Space, remote string, old, now []byte, mine bool) string {
	cs := spacesettings.FileAsks(old, now, mine)
	sb := spacesettings.PromptSandbox(cs, sp.Sandbox.Type)
	var parts []string
	for _, c := range cs {
		g := spacesettings.PromptGroupTitle(spacesettings.PromptGroupOf(c.Key, c.Now, sb), sp.Name, sb)
		parts = append(parts, g+": "+spacesettings.Name(c.Key)+" "+spacesettings.PromptValue(c.Now)+" ("+spacesettings.PromptSubIn(sp, cs, c, sb, remote)+")")
	}
	if line := spacesettings.StandingAllowFileLine(sp, old, now, mine); line != "" {
		parts = append(parts, line)
	}
	return oswords.Say(strings.Join(parts, "; "))
}
