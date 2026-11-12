package ui

import (
	"path/filepath"
	"slices"

	"gioui.org/layout"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/files"
	"github.com/ThreeDotsLabs/bento/internal/spaceconfig"
	"github.com/ThreeDotsLabs/bento/internal/spacefile"
	"github.com/ThreeDotsLabs/bento/internal/spacesettings"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

const proposalRoot = "/proposal"

func (u *UI) proposalTextsOf(sp core.Space) ([2][]byte, bool) {
	pv := &u.settings.win.proposal
	if !u.inProposal || pv.ov == nil {
		return [2][]byte{}, false
	}
	if t, ok := pv.ov.texts[sp.ID]; ok {
		return t, true
	}
	src, ok := u.spaceSettings.(spaceTextsSource)
	if !ok || sp.Path == "" {
		return [2][]byte{}, true
	}
	team, you, err := src.SpaceTexts(sp.Path)
	if err != nil {
		return [2][]byte{}, true
	}
	return [2][]byte{team, you}, true
}

func textsFS(texts [2][]byte) (*files.Memory, error) {
	m, err := files.NewMemory(proposalRoot, nil)
	if err != nil {
		return nil, err
	}
	if err := m.MkdirAll(filepath.Join(proposalRoot, ".bento"), 0o755); err != nil {
		return nil, err
	}
	for i, l := range []spacefile.Layer{spacefile.Project, spacefile.Mine} {
		if texts[i] == nil {
			continue
		}
		if err := m.WriteFile(filepath.Join(proposalRoot, l.Rel()), texts[i], 0o644); err != nil {
			return nil, err
		}
	}
	return m, nil
}

func textsOfFS(m *files.Memory) [2][]byte {
	var out [2][]byte
	for i, l := range []spacefile.Layer{spacefile.Project, spacefile.Mine} {
		if b, err := m.ReadFile(filepath.Join(proposalRoot, l.Rel())); err == nil {
			out[i] = b
		}
	}
	return out
}

type sideEdit struct {
	side       core.ChangeSide
	key, value string
}

func fileWriter(cmd core.Command) func(fsys files.FS, dir string) error {
	switch c := cmd.(type) {
	case core.SaveSpaceWorktree:
		return func(fsys files.FS, dir string) error {
			return spacefile.SetWorktree(fsys, dir, fileLayerOf(c.Project), spacefile.Worktree{Path: c.WorktreePath}, []string{"path"})
		}
	case core.EditSpaceReview:
		return func(fsys files.FS, dir string) error { return spacesettings.WriteReview(fsys, dir, c) }
	case core.EditSpaceReviews:
		return func(fsys files.FS, dir string) error {
			for _, e := range c.Edits {
				if err := spacesettings.WriteReview(fsys, dir, e); err != nil {
					return err
				}
			}
			return nil
		}
	case core.SaveSpaceMCP:
		return func(fsys files.FS, dir string) error {
			return spacefile.SetMCP(fsys, dir, fileLayerOf(c.Project), c.MCP, c.Keys)
		}
	case core.SaveSpaceRules:
		return func(fsys files.FS, dir string) error {
			return spacefile.SetMCPRules(fsys, dir, fileLayerOf(c.Project), c.Rules)
		}
	}
	return nil
}

func fileLayerOf(project bool) spacefile.Layer {
	if project {
		return spacefile.Project
	}
	return spacefile.Mine
}

func replayOnTexts(texts [2][]byte, cmds []core.Command) (edits []sideEdit, rest []core.Command, err error) {
	var writes []func(files.FS, string) error
	for _, c := range cmds {
		if w := fileWriter(c); w != nil {
			writes = append(writes, w)
			continue
		}
		rest = append(rest, c)
	}
	if len(writes) == 0 {
		return nil, rest, nil
	}
	m, err := textsFS(texts)
	if err != nil {
		return nil, rest, err
	}
	for _, w := range writes {
		if err := w(m, proposalRoot); err != nil {
			return nil, rest, err
		}
	}
	after := textsOfFS(m)
	for i, side := range []core.ChangeSide{core.SideTeam, core.SideYou} {
		was, now := spacesettings.TeamValues(texts[i]), spacesettings.TeamValues(after[i])
		keys := make([]string, 0, len(was)+len(now))
		for k := range now {
			keys = append(keys, k)
		}
		for k := range was {
			if _, ok := now[k]; !ok {
				keys = append(keys, k)
			}
		}
		slices.Sort(keys)
		for _, k := range keys {
			if !spacefile.SameValue(was[k], now[k]) {
				edits = append(edits, sideEdit{side: side, key: k, value: now[k]})
			}
		}
	}
	return edits, rest, nil
}

func (u *UI) loadProposalForms(d *dialogState, sp core.Space) {
	texts, ok := u.proposalTextsOf(sp)
	if !ok {
		return
	}
	if f, err := spacefile.FromText(texts[0], texts[1]); err == nil {
		w := &d.worktrees
		w.w = f.Worktree
		w.forProject = f.Shared && !f.IsMine("worktree", "path")
		w.path.SetText(f.Worktree.Path)
		w.loaded = f.Worktree.Path
	}
	if m, err := textsFS(texts); err == nil {
		if cfg, err := spaceconfig.Load(m, proposalRoot); err == nil {
			d.review.loadFrom(cfg.Review)
		}
	}
	if d.mcp.loaded == sp.ID {
		d.mcp.reseed(sp)
	}
}

func proposalOverlayMCP(st *core.State, id core.ID, f spacefile.File) {
	var mine []string
	for _, k := range []string{"through", "hold-writes", "read-only", "not-marked", "destructive", "servers"} {
		if f.IsMine("mcp", k) {
			mine = append(mine, k)
		}
	}
	_, _ = core.Apply(st, core.SetSpaceMCP{SpaceID: id, MCP: f.MCP, Mine: mine})
}

func (u *UI) proposalPageChanges(d *dialogState, sp core.Space) layout.Widget {
	card, ok := u.shownProposal()
	if !ok {
		return nil
	}
	var keys []string
	for _, it := range card.Items {
		ch, ok := core.SettingChangeOf(it)
		if !ok || it.Off || ch.SpaceID != sp.ID || slices.Contains(keys, ch.Key) {
			continue
		}
		github := ch.Key == "mac.github-reads" && d.spaceTab == spaceTabGitHub
		if tabOfKey(ch.Key) != d.spaceTab && !github {
			continue
		}
		keys = append(keys, ch.Key)
	}
	if len(keys) == 0 {
		return nil
	}
	return func(gtx layout.Context) layout.Dimensions {
		p := u.newSpacePage(d, sp)
		children := []layout.FlexChild{layout.Rigid(u.area("proposal-page-changes", u.label(theme.FontUIBold, theme.TextSizeSmall, theme.TextDim, plural(len(keys), "change", "changes")+" of the proposal on this page").Layout))}
		for _, k := range keys {
			r := setRow{key: k, label: settingName(sp.ID, k), noTag: true}
			children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.setRowView(gtx, p, r) }))
		}
		children = append(children, vspace(10))
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
	}
}
