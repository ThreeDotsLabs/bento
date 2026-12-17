package app

import (
	"context"
	"errors"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/adapters/gitcmd"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/files"
	"github.com/ThreeDotsLabs/bento/internal/git"
	"github.com/ThreeDotsLabs/bento/internal/mcp"
	"github.com/ThreeDotsLabs/bento/internal/worktree"
)

type mcpFactsKey struct {
	worktree   core.ID
	name, hash string
}

func (a *App) MCPServerFacts(worktree core.ID, name, hash string) (mcp.ServerFacts, bool) {
	f, ok := a.mcpv.facts[mcpFactsKey{worktree, name, hash}]
	return f, ok
}

func (a *App) ReadMCPServerFacts(space, worktree core.ID, use core.MCPServerUse) {
	sp, ok := a.State.Space(space)
	if !ok {
		return
	}
	wt, ok := a.State.Worktree(worktree)
	if !ok {
		return
	}
	key := mcpFactsKey{wt.ID, use.Name, use.Hash}
	v := &a.mcpv
	if v.readingFacts[key] {
		return
	}
	if v.readingFacts == nil {
		v.readingFacts = map[mcpFactsKey]bool{}
	}
	v.readingFacts[key] = true
	root := expandPath(a.Files, wt.Path)
	dirs := []string{root, expandPath(a.Files, sp.Path)}
	config := a.ClaudeConfig
	_, consented := a.State.MCPConsented(sp.ID, wt.ID, use.Name, use.Hash)
	var server mcp.Server
	if plan, ok := v.spaces[sp.ID]; ok {
		for _, u := range plan.Uses {
			if u.Name == use.Name && u.Hash() == use.Hash {
				server = u.Server
			}
		}
	}
	a.background(func() {
		f := readServerFacts(a.Files, a.gitAt, root, dirs, config, use.File, use.Name, use.Hash)
		if server.Name == "" {
			for _, s := range mcp.ParseMCPJSONFiles(readMCPJSON(a.Files, root, "", "").mcp) {
				if s.Name == use.Name && s.Hash() == use.Hash {
					server = s
				}
			}
		}
		if server.Remote() && (server.Source != mcp.FromProject || consented) {
			ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
			tools, err := a.listMCPTools(ctx, "", sp.ID, wt.ID, server)
			cancel()
			f.Listed, f.Tools = true, tools
			switch {
			case errors.Is(err, mcp.ErrSignIn):
				f.ToolsErr = "it wants a sign-in first: Sign In after Use"
			case err != nil:
				f.ToolsErr = err.Error()
			}
		}
		f.Read = a.now()
		a.post(func() {
			delete(v.readingFacts, key)
			if v.facts == nil {
				v.facts = map[mcpFactsKey]mcp.ServerFacts{}
			}
			v.facts[key] = f
		})
	})
}

func readServerFacts(fsys files.FS, gitAt func(string) git.Repo, root string, dirs []string, config, file, name, hash string) mcp.ServerFacts {
	var f mcp.ServerFacts
	rel := ".mcp.json"
	if file != "" {
		r, err := filepath.Rel(root, file)
		if err != nil || r == ".." || strings.HasPrefix(r, ".."+string(filepath.Separator)) {
			rel = ""
		} else {
			rel = filepath.ToSlash(r)
		}
	}
	if rel == "" || !worktree.GitAt(fsys, root) {
	} else if head, ok := headBytes(gitAt(root), rel); ok {
		for _, s := range mcp.ParseMCPJSON(head) {
			if s.Name == name && s.Hash() == hash {
				f.Committed = true
			}
		}
	}
	if f.Committed {
		out, err := gitcmd.Run(fsys, root, "log", "-1", "--format=%h%x00%an%x00%at", "-S", strconv.Quote(name), "--", rel)
		if parts := strings.Split(strings.TrimSpace(out), "\x00"); err == nil && len(parts) == 3 {
			f.Commit, f.Author = parts[0], parts[1]
			if sec, err := strconv.ParseInt(parts[2], 10, 64); err == nil {
				f.At = time.Unix(sec, 0)
			}
		}
	}
	if config != "" {
		if b, err := fsys.ReadFile(config); err == nil {
			f.Allowed = mcp.PlainClaudeAllowed(b, dirs, name)
		}
	}
	return f
}
