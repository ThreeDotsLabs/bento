package app

import (
	"io/fs"
	"path/filepath"
	"slices"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/files"
	"github.com/ThreeDotsLabs/bento/internal/sandbox"
)

type skillHold struct {
	fsys     files.FS
	write    bool
	spaceID  core.ID
	space    string
	settings core.SandboxSettings
}

func (a *App) skillHoldFor(sp core.Space, sb core.Sandbox, settings core.SandboxSettings) skillHold {
	return skillHold{fsys: a.Files, write: sb.Skills == core.SkillsWrite, spaceID: sp.ID, space: sp.Name, settings: settings}
}

func (h skillHold) hold(folders []sandbox.SkillsFolder) ([]sandbox.SkillsFolder, []string) {
	var kept []core.SkillLink
	chosen := false
	if h.write {
		var out []core.SkillLink
		for _, f := range folders {
			for _, l := range f.Links {
				if l.ReadOnly {
					out = append(out, skillLinkOf(f, l))
				}
			}
		}
		kept, chosen = h.settings.SkillLinksKept(h.spaceID, out)
	}
	var left []string
	old := h.write && h.settings.SkillLinksFromAStart(h.spaceID)
	if old {
		left = append(left, "Left out the links out of the skills folders an earlier Bento took at a start: it took them before it could tell yours from an agent's. To bring them, choose them in Settings › "+h.space+" › Sandbox › Skills › "+sandbox.SkillsChooseLabel)
	}
	held := make([]sandbox.SkillsFolder, 0, len(folders))
	for _, f := range folders {
		links := make([]sandbox.HomeLink, 0, len(f.Links))
		for _, l := range f.Links {
			if !l.ReadOnly {
				links = append(links, l)
				continue
			}
			p := filepath.Join(f.Source, l.Name)
			var e core.SkillLink
			if h.write {
				i := slices.IndexFunc(kept, skillLinkOf(f, l).Same)
				if i < 0 && old {
					continue
				}
				if i < 0 {
					why := "a link made after you chose the links Skills write brings"
					if !chosen {
						why = "you haven't chosen the links Skills write brings"
					}
					left = append(left, skillLeftOut(p, l.To, why, h.space, true))
					continue
				}
				e = kept[i]
			}
			src, why := skillTarget(h.fsys, p, l.To)
			if why != "" {
				left = append(left, skillLeftOut(p, l.To, why, h.space, false))
				continue
			}
			if e.ID != "" && h.idOf(src) != e.ID {
				left = append(left, skillLeftOut(p, l.To, src+" isn't the folder it was when you chose it", h.space, true))
				continue
			}
			l.Source = src
			l.ID = e.ID
			links = append(links, l)
		}
		f.Links = links
		held = append(held, f)
	}
	return held, left
}

func (h skillHold) idOf(p string) string {
	fi, err := h.fsys.Lstat(p)
	if err != nil {
		return ""
	}
	return files.IDOf(fi)
}

func skillTarget(fsys files.FS, path, to string) (string, string) {
	t := to
	if !filepath.IsAbs(t) {
		t = filepath.Join(filepath.Dir(path), t)
	}
	t = filepath.Clean(t)
	cur := "/"
	for _, part := range strings.Split(strings.TrimPrefix(t, "/"), "/") {
		if part == "" {
			continue
		}
		next := filepath.Join(cur, part)
		fi, err := fsys.Lstat(next)
		if err != nil {
			return "", next + " isn't there"
		}
		if fi.Mode()&fs.ModeSymlink != 0 {
			if cur != "/" {
				return "", "it leads through the link " + next + ", which may be an agent's"
			}
			r, err := fsys.EvalSymlinks(next)
			if err != nil {
				return "", next + " isn't there"
			}
			next = r
		}
		cur = next
	}
	return cur, ""
}

func skillLinkOf(f sandbox.SkillsFolder, l sandbox.HomeLink) core.SkillLink {
	return core.SkillLink{Path: filepath.Join(f.Source, l.Name), To: l.To}
}

func skillLeftOut(path, to, why, space string, relist bool) string {
	way := "make the link name the folder itself, with no link on its way"
	if relist {
		way = "choose it in Settings › " + space + " › Sandbox › Skills › " + sandbox.SkillsChooseLabel
	}
	return "Left out " + path + " → " + to + ": " + why + ". To bring it, " + way
}

func macSkillLinks(fsys files.FS, claudeHome, codexHome, macHome string) []core.SkillLink {
	var out []core.SkillLink
	h := skillHold{fsys: fsys}
	for _, kind := range []core.AgentKind{core.AgentClaude, core.AgentCodex} {
		for _, f := range skillsFolders(fsys, kind, claudeHome, codexHome, macHome) {
			for _, l := range f.Links {
				if !l.ReadOnly {
					continue
				}
				link := skillLinkOf(f, l)
				src, why := skillTarget(fsys, link.Path, l.To)
				if why != "" || slices.ContainsFunc(out, link.Same) {
					continue
				}
				link.ID = h.idOf(src)
				out = append(out, link)
			}
		}
	}
	return out
}
