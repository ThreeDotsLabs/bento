package app

import (
	"errors"
	"path/filepath"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/spacefile"
	"github.com/ThreeDotsLabs/bento/internal/spacesettings"
)

type spaceWrite struct {
	key, text string
}

func (a *App) WriteSpaceAccount(now time.Time, was, acc core.Account, team bool) ([]core.Command, error) {
	sp, ok := a.State.Space(acc.SpaceID)
	if !ok || sp.Path == "" {
		return nil, errors.New("the space isn't there any more: nothing was written")
	}
	if team && sp.NoGit {
		return nil, errors.New(sp.Name + " isn't a git repository: nothing is shared")
	}
	acc.Name = strings.TrimSpace(acc.Name)
	if err := a.State.ValidateSpaceAccount(sp.ID, acc, was.Name); err != nil {
		return nil, err
	}
	root := expandPath(a.Files, sp.Path)
	f, err := spacefile.Read(a.Files, root)
	if err != nil {
		return nil, errors.New("Couldn't read " + sp.Name + "'s files: " + err.Error() + ". Nothing was written; your text stays here.")
	}
	layer := spacefile.Mine
	if team {
		layer = spacefile.Project
	}
	var writes []spaceWrite
	var scripts []core.Script
	sameFile := was.FromSecret != "" && was.Mine == !team
	if sameFile && core.SameAccountName(was.Name, acc.Name) && acc.Kind == core.AccountPlan && acc.Agent.Name() == string(core.AgentClaude) {
		sec, ok := secretOf(f, was.FromSecret, team)
		if !ok {
			return nil, errors.New(was.FromSecret + " isn't in " + layer.Rel() + " any more: nothing was written")
		}
		sec.Sources = accountSources(acc)
		key := spacefile.JoinPath("sandbox", "secrets", sec.Name)
		writes = append(writes, spaceWrite{key: key, text: spacefile.SecretText(sec)})
		for _, src := range sec.Sources {
			if src.Kind == core.SourceCommand {
				scripts = append(scripts, core.Script{Kind: core.ScriptSandbox, Name: sec.Name, Key: key, Text: src.Value})
			}
		}
	} else {
		key := spacefile.JoinPath("accounts", acc.Name)
		entry := acc
		if len(entry.Sources) > 0 && entry.Value == "" {
			first := entry.Sources[0]
			entry.Way, entry.Value = sourceWay(first.Kind), first.Value
		}
		writes = append(writes, spaceWrite{key: key, text: spacefile.AccountText(entry)})
		if entry.Way == core.WayScript {
			scripts = append(scripts, core.Script{Kind: core.ScriptAccountKey, Name: acc.Name, Key: key, Text: entry.Value})
		}
		if was.Name != "" && !core.SameAccountName(was.Name, acc.Name) && was.FromSecret == "" && was.Mine == !team {
			writes = append(writes, spaceWrite{key: spacefile.JoinPath("accounts", was.Name)})
		}
	}
	undo, err := a.writeSpaceKeys(sp, root, layer, team, writes)
	if err != nil {
		return nil, err
	}
	if team && len(scripts) > 0 {
		a.apply(now, core.AllowScripts{Repo: sp.Repo(), Scripts: scripts})
	}
	if !team {
		if t := teamAccountText(f, sp.Name, acc.Name); t != "" {
			undo = append(undo, core.SeeTeamAccount{SpaceID: sp.ID, Name: acc.Name, Text: sp.AccountsSeen[acc.Name]})
			a.apply(now, core.SeeTeamAccount{SpaceID: sp.ID, Name: acc.Name, Text: t})
		}
	}
	a.reloadSpaceAfterWrite(now, sp)
	return undo, nil
}

func (a *App) UseTeamAccount(now time.Time, acc core.Account) ([]core.Command, error) {
	sp, ok := a.State.Space(acc.SpaceID)
	if !ok || sp.Path == "" {
		return nil, errors.New("the space isn't there any more")
	}
	if !acc.Mine || !acc.OverTeam {
		return nil, errors.New(acc.Name + " is the team's already")
	}
	key := spacefile.JoinPath("accounts", acc.Name)
	if acc.FromSecret != "" {
		key = spacefile.JoinPath("sandbox", "secrets", acc.FromSecret)
	}
	root := expandPath(a.Files, sp.Path)
	undo, err := a.writeSpaceKeys(sp, root, spacefile.Mine, false, []spaceWrite{{key: key}})
	if err != nil {
		return nil, err
	}
	undo = append(undo, core.SeeTeamAccount{SpaceID: sp.ID, Name: acc.Name, Text: sp.AccountsSeen[acc.Name]})
	a.apply(now, core.SeeTeamAccount{SpaceID: sp.ID, Name: acc.Name})
	a.reloadSpaceAfterWrite(now, sp)
	return undo, nil
}

func (a *App) writeSpaceKeys(sp core.Space, root string, layer spacefile.Layer, team bool, writes []spaceWrite) ([]core.Command, error) {
	side := spacesettings.You
	if team {
		side = spacesettings.Team
	}
	b, err := a.Files.ReadFile(filepath.Join(root, layer.Rel()))
	if err != nil {
		b = nil
	}
	doc := spacefile.ParseDoc(b)
	var undo []core.Command
	for _, w := range writes {
		var back core.Command = core.RemoveSpaceSetting{SpaceID: sp.ID, Key: w.key, Team: team}
		if was, ok := doc.Lookup(w.key)[w.key]; ok {
			back = core.WriteSpaceSetting{SpaceID: sp.ID, Key: w.key, Text: spacefile.BlockOf(was.Text), Team: team}
		}
		if err := spacesettings.Set(a.Files, root, side, w.key, w.text); err != nil {
			for i := len(undo) - 1; i >= 0; i-- {
				a.putBack(root, side, undo[i])
			}
			return nil, errors.New("Couldn't write " + layer.Rel() + ": " + strings.TrimPrefix(err.Error(), layer.Rel()+": ") + ". Nothing was written; your text stays here.")
		}
		undo = append(undo, back)
	}
	return undo, nil
}

func (a *App) putBack(root string, side spacesettings.Source, c core.Command) {
	switch c := c.(type) {
	case core.WriteSpaceSetting:
		_ = spacesettings.Set(a.Files, root, side, c.Key, c.Text)
	case core.RemoveSpaceSetting:
		_ = spacesettings.Set(a.Files, root, side, c.Key, "")
	}
}

func (a *App) reloadSpaceAfterWrite(now time.Time, sp core.Space) {
	if f, err := spacefile.Read(a.Files, expandPath(a.Files, sp.Path)); err == nil {
		a.spaceFiles[sp.ID] = f.Hash
	}
	if err := a.loadSpaceFile(now, sp.ID); err != nil {
		a.apply(now, core.AddNotice{Notice: core.Notice{Title: "Couldn't read the space's files", Body: err.Error() + ".", SpacePath: sp.Path}})
	}
}

func teamAccountText(f spacefile.File, spaceName, name string) string {
	for _, p := range f.Project.Accounts {
		if core.SameAccountName(p.Name, name) {
			return spacefile.AccountText(p)
		}
	}
	if !core.SameAccountName(spaceName, name) {
		return ""
	}
	for _, p := range f.Project.Accounts {
		if p.Agent.Name() == string(core.AgentClaude) {
			return ""
		}
	}
	for _, sec := range f.Project.Sandbox.Secrets {
		if sec.Group == core.SecretSignIn || sec.Name == "CLAUDE_CODE_OAUTH_TOKEN" {
			return spacefile.SecretText(sec)
		}
	}
	return ""
}

func secretOf(f spacefile.File, name string, team bool) (core.Secret, bool) {
	secrets := f.Sandbox.Secrets
	if team {
		secrets = f.Project.Sandbox.Secrets
	}
	for _, s := range secrets {
		if s.Name == name {
			return s, true
		}
	}
	return core.Secret{}, false
}

func accountSources(acc core.Account) []core.SecretSource {
	if len(acc.Sources) > 0 {
		return acc.Sources
	}
	kind := map[core.AccountWay]core.SecretSourceKind{core.WayScript: core.SourceCommand, core.WayEnv: core.SourceEnv, core.WayFile: core.SourceFile}[acc.Way]
	return []core.SecretSource{{Kind: kind, Value: acc.Value}}
}

func sourceWay(k core.SecretSourceKind) core.AccountWay {
	switch k {
	case core.SourceEnv:
		return core.WayEnv
	case core.SourceFile:
		return core.WayFile
	}
	return core.WayScript
}
