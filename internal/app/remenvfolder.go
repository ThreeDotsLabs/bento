package app

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/remenv"
)

type remEnvFolderKey struct {
	remEnv core.ID
	dir    string
}

func folderKey(id core.ID, dir string) remEnvFolderKey {
	return remEnvFolderKey{id, strings.TrimSuffix(dir, "/")}
}

func (a *App) CheckRemEnvFolder(id core.ID, dir string) {
	h, ok := a.State.RemEnv(id)
	if !ok || a.RemEnvs.Link == nil || remenv.SandboxDirProblem(dir) != "" {
		return
	}
	st := a.remEnvsState()
	if st.folders == nil {
		st.folders = map[remEnvFolderKey]remenv.FolderCheck{}
	}
	key := folderKey(id, dir)
	was := st.folders[key]
	if was.Checking {
		return
	}
	st.folders[key] = remenv.FolderCheck{Dir: dir, Checking: true}
	link := a.RemEnvs.Link
	a.background(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		l, err := link.LookFolder(ctx, h.Name, h.Target, dir)
		a.post(func() {
			c := remenv.FolderCheck{Dir: dir, Done: true, Look: l}
			if err != nil {
				c.Failed = err.Error()
			}
			a.remEnvsState().folders[key] = c
		})
	})
}

func (a *App) RemEnvFolderCheck(id core.ID, dir string) (remenv.FolderCheck, bool) {
	c, ok := a.remEnvsState().folders[folderKey(id, dir)]
	return c, ok
}

func (a *App) RemEnvFolderChange(id core.ID) (remenv.FolderChange, bool) {
	c, ok := a.remEnvsState().folderChange[id]
	return c, ok
}

func (a *App) ForgetRemEnvFolderChange(id core.ID) {
	if c, ok := a.remEnvsState().folderChange[id]; ok && !c.Running {
		delete(a.remEnvsState().folderChange, id)
	}
}

func (a *App) ChangeRemEnvFolder(id core.ID, dir string, done func(error)) {
	if done == nil {
		done = func(error) {}
	}
	dir = strings.TrimSpace(dir)
	h, ok := a.State.RemEnv(id)
	switch {
	case !ok:
		done(core.NotFoundError{Kind: "remote environment", ID: id})
		return
	case remenv.SandboxDirProblem(dir) != "":
		done(errors.New(remenv.SandboxDirProblem(dir)))
		return
	case h.Setup.State == core.SetupRunning || h.Setup.State == core.SetupWaits:
		done(fmt.Errorf("%s is being set up: change the folder when it ends", h.Name))
		return
	case a.RemEnvs.Link == nil:
		done(errors.New("this bento reaches no remote environment: it was built without ssh"))
		return
	}
	st := a.remEnvsState()
	if st.folderChange == nil {
		st.folderChange = map[core.ID]remenv.FolderChange{}
	}
	if st.folderChange[id].Running {
		done(fmt.Errorf("%s's folder is being changed already", h.Name))
		return
	}
	if remenv.SameDir(h.Choice.DirOf(), dir) {
		delete(st.folderChange, id)
		done(nil)
		return
	}
	take := func() {
		ch := h.Choice
		if cur, ok := a.State.RemEnv(id); ok {
			ch = cur.Choice
		}
		ch.SandboxDir = dir
		a.apply(a.now(), core.SetRemEnvChoice{ID: id, Choice: ch, FolderTried: true})
	}
	if h.Setup.State != core.SetupDone {
		take()
		done(nil)
		return
	}
	st.folderChange[id] = remenv.FolderChange{Dir: dir, Running: true}
	link := a.RemEnvs.Link
	account := h.Facts.Account
	a.background(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
		defer cancel()
		var ran []remenv.ProbeStep
		err := func() error {
			l, err := link.LookFolder(ctx, h.Name, h.Target, dir)
			if err != nil {
				return fmt.Errorf("bento couldn't look at %s on %s: %w", dir, h.Name, err)
			}
			if s := remenv.StandOf(dir, account, h.Name, 0, remenv.FolderCheck{Dir: dir, Done: true, Look: l}); s.Problem != "" {
				return errors.New(s.Problem)
			}
			api, _, release, err := a.remEnvAPIFresh(ctx, h)
			if err != nil {
				return fmt.Errorf("bento couldn't reach its server on %s: %w", h.Name, err)
			}
			defer release()
			docker := h.Docker
			if docker == "" {
				docker = remenv.AnswerAccount
			}
			if err := api.Probe(ctx, dir, remEnvAgentImageUser, docker, func(ps remenv.ProbeStep) { ran = append(ran, ps) }); err != nil {
				var pe *remenv.ProbeError
				if errors.As(err, &pe) {
					msg := fmt.Sprintf("The sandbox's try in %s on %s failed at: %s (%s)", dir, h.Name, pe.Text, pe.Why)
					if said := remenv.ProbeSaid(pe.Printed+"\n"+pe.Why, docker, h.Name); said != "" {
						msg += ". " + said
					}
					return errors.New(msg)
				}
				return fmt.Errorf("The sandbox's try in %s on %s failed: %w", dir, h.Name, err)
			}
			return nil
		}()
		a.post(func() {
			st := a.remEnvsState()
			if err != nil {
				st.folderChange[id] = remenv.FolderChange{Dir: dir, Failed: strings.TrimSuffix(err.Error(), ".") + ". " + h.Name + " keeps " + h.Choice.DirOf() + ".", Ran: ran}
				done(err)
				return
			}
			delete(st.folderChange, id)
			take()
			done(nil)
		})
	})
}

func remEnvWorktreeFolders(s *core.State, id core.ID) []string {
	var out []string
	for _, sp := range s.Spaces {
		for _, wt := range sp.Worktrees {
			if wt.RemEnv != id {
				continue
			}
			if _, remote, ok := remenv.SplitRemEnvPath(wt.Path); ok {
				out = append(out, remote)
			}
		}
	}
	return out
}
