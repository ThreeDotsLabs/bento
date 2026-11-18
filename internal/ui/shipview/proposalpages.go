package shipview

import (
	"path/filepath"
	"slices"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/files"
	"github.com/ThreeDotsLabs/bento/internal/spacefile"
	"github.com/ThreeDotsLabs/bento/internal/spacesettings"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

const ProposalRoot = "/proposal"

func (u *ShipView) ProposalTextsOf(sp core.Space) ([2][]byte, bool) {
	pv := u.ShipProposalWin()
	if !u.InProposal() || pv.Ov == nil {
		return [2][]byte{}, false
	}
	if t, ok := pv.Ov.Texts[sp.ID]; ok {
		return t, true
	}
	src, ok := u.SpaceSettings().(uiview.SpaceTextsSource)
	if !ok || sp.Path == "" {
		return [2][]byte{}, true
	}
	team, you, err := src.SpaceTexts(sp.Path)
	if err != nil {
		return [2][]byte{}, true
	}
	return [2][]byte{team, you}, true
}

func TextsFS(texts [2][]byte) (*files.Memory, error) {
	m, err := files.NewMemory(ProposalRoot, nil)
	if err != nil {
		return nil, err
	}
	if err := m.MkdirAll(filepath.Join(ProposalRoot, ".bento"), 0o755); err != nil {
		return nil, err
	}
	for i, l := range []spacefile.Layer{spacefile.Project, spacefile.Mine} {
		if texts[i] == nil {
			continue
		}
		if err := m.WriteFile(filepath.Join(ProposalRoot, l.Rel()), texts[i], 0o644); err != nil {
			return nil, err
		}
	}
	return m, nil
}

func textsOfFS(m *files.Memory) [2][]byte {
	var out [2][]byte
	for i, l := range []spacefile.Layer{spacefile.Project, spacefile.Mine} {
		if b, err := m.ReadFile(filepath.Join(ProposalRoot, l.Rel())); err == nil {
			out[i] = b
		}
	}
	return out
}

type SideEdit struct {
	Side       core.ChangeSide
	Key, Value string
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

func ReplayOnTexts(texts [2][]byte, cmds []core.Command) (edits []SideEdit, rest []core.Command, err error) {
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
	m, err := TextsFS(texts)
	if err != nil {
		return nil, rest, err
	}
	for _, w := range writes {
		if err := w(m, ProposalRoot); err != nil {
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
				edits = append(edits, SideEdit{Side: side, Key: k, Value: now[k]})
			}
		}
	}
	return edits, rest, nil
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
