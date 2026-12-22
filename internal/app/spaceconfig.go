package app

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"syscall"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/ThreeDotsLabs/bento/internal/agent"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/files"
	"github.com/ThreeDotsLabs/bento/internal/said"
	"github.com/ThreeDotsLabs/bento/internal/spaceconfig"
	"github.com/ThreeDotsLabs/bento/internal/spacefile"
)

func (a *App) SpaceConfig(root string) (spaceconfig.Config, error) {
	a.configMu.Lock()
	ahead, ok := a.configAhead[root]
	a.configMu.Unlock()
	if ok {
		return ahead.cfg, ahead.err
	}
	dir := expandPath(a.Files, root)
	cfg, err := filedConfig(a.Files, dir)
	if err != nil {
		return cfg, err
	}
	a.keepGoodConfig(dir, cfg)
	if o, ok := a.configOverride(dir); ok {
		overlay(&cfg, o)
	}
	return cfg, nil
}

type readConfig struct {
	cfg spaceconfig.Config
	err error
}

func (a *App) readConfigOf(root string) *readConfig {
	if root == "" {
		return nil
	}
	cfg, err := a.SpaceConfig(root)
	return &readConfig{cfg: cfg, err: err}
}

func (a *App) withConfigAhead(root string, read *readConfig, f func()) {
	if read == nil {
		f()
		return
	}
	a.configMu.Lock()
	if a.configAhead == nil {
		a.configAhead = map[string]readConfig{}
	}
	a.configAhead[root] = *read
	a.configMu.Unlock()
	defer func() {
		a.configMu.Lock()
		delete(a.configAhead, root)
		a.configMu.Unlock()
	}()
	f()
}

type lastGood struct {
	cfg  spaceconfig.Config
	kept time.Time
}

func (a *App) keepGoodConfig(dir string, cfg spaceconfig.Config) {
	texts := goodTexts(a.Files, dir)
	a.configMu.Lock()
	if a.goodConfigs == nil {
		a.goodConfigs = map[string]lastGood{}
	}
	a.goodConfigs[dir] = lastGood{cfg: cfg}
	same := a.goodKept[dir] == texts
	a.configMu.Unlock()
	if a.GoodFilesDir == "" || same {
		return
	}
	if err := writeGoodTexts(a.Files, a.goodDir(dir), dir); err != nil {
		return
	}
	a.configMu.Lock()
	if a.goodKept == nil {
		a.goodKept = map[string]string{}
	}
	a.goodKept[dir] = texts
	a.configMu.Unlock()
}

func (a *App) goodConfig(dir string) (spaceconfig.Config, bool) {
	g, ok := a.lastGood(dir)
	return g.cfg, ok
}

func (a *App) lastGood(dir string) (lastGood, bool) {
	a.configMu.Lock()
	g, ok := a.goodConfigs[dir]
	a.configMu.Unlock()
	if ok || a.GoodFilesDir == "" {
		return g, ok
	}
	kept := a.goodDir(dir)
	st, err := a.Files.Stat(filepath.Join(kept, spaceconfig.Dir))
	if err != nil {
		return g, false
	}
	cfg, err := filedConfig(a.Files, kept)
	if err != nil {
		return g, false
	}
	g = lastGood{cfg: cfg, kept: st.ModTime()}
	a.configMu.Lock()
	if _, ok := a.goodConfigs[dir]; !ok {
		a.goodConfigs[dir] = g
	}
	a.configMu.Unlock()
	return g, true
}

func (a *App) goodDir(dir string) string {
	sum := sha256.Sum256([]byte(filepath.Clean(dir)))
	return filepath.Join(a.GoodFilesDir, hex.EncodeToString(sum[:8]))
}

var goodFiles = []string{spacefile.Project.Rel(), spacefile.Mine.Rel(), filepath.Join(spaceconfig.Dir, spaceconfig.SharedFile), filepath.Join(spaceconfig.Dir, spaceconfig.LocalFile)}

func goodTexts(fsys files.FS, dir string) string {
	var b strings.Builder
	for _, rel := range goodFiles {
		path := filepath.Join(dir, rel)
		if rel == spacefile.Mine.Rel() {
			path = spacefile.LayerPath(fsys, dir, spacefile.Mine)
		}
		var t []byte
		if path != "" {
			t, _ = spacefile.ReadIn(fsys, dir, path)
		}
		if rel == spacefile.Project.Rel() {
			t, _ = spacefile.InUseText(dir, t)
		}
		b.WriteString(rel)
		b.WriteByte(0)
		b.Write(t)
		b.WriteByte(0)
	}
	return b.String()
}

func writeGoodTexts(fsys files.FS, kept, dir string) error {
	tmp := kept + ".new"
	_ = fsys.RemoveAll(tmp)
	for _, rel := range goodFiles {
		path := filepath.Join(dir, rel)
		if rel == spacefile.Mine.Rel() {
			if path = spacefile.LayerPath(fsys, dir, spacefile.Mine); path == "" {
				continue
			}
		}
		b, err := spacefile.ReadIn(fsys, dir, path)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return err
		}
		if rel == spacefile.Project.Rel() {
			b, _ = spacefile.InUseText(dir, b)
		}
		if err := fsys.MkdirAll(filepath.Join(tmp, filepath.Dir(rel)), 0o700); err != nil {
			return err
		}
		if err := fsys.WriteFile(filepath.Join(tmp, rel), b, 0o600); err != nil {
			return err
		}
	}
	if err := fsys.MkdirAll(filepath.Join(tmp, spaceconfig.Dir), 0o700); err != nil {
		return err
	}
	if _, err := filedConfig(fsys, tmp); err != nil {
		_ = fsys.RemoveAll(tmp)
		return err
	}
	_ = fsys.RemoveAll(kept)
	return fsys.Rename(tmp, kept)
}

func (a *App) configOverride(dir string) (spaceconfig.Agent, bool) {
	a.configMu.Lock()
	defer a.configMu.Unlock()
	o, ok := a.configOverrides[dir]
	return o, ok
}

func (a *App) setConfigOverride(dir string, o spaceconfig.Agent) {
	a.configMu.Lock()
	defer a.configMu.Unlock()
	if o == (spaceconfig.Agent{}) {
		delete(a.configOverrides, dir)
		return
	}
	a.configOverrides[dir] = o
}

func filedConfig(fsys files.FS, dir string) (spaceconfig.Config, error) {
	cfg, err := spaceconfig.Load(fsys, dir)
	if err != nil {
		return cfg, err
	}
	if cfg.CommandFrom != spaceconfig.LayerDefault {
		cfg.OlderCommand, cfg.OlderFrom = cfg.Agent.Command, cfg.CommandFrom
	}
	if f, ferr := spacefile.Read(fsys, dir); ferr != nil {
		return cfg, &spaceconfig.FileError{Path: fileErrorPath(ferr), Msg: fileErrorMsg(ferr)}
	} else if f.Found {
		fileConfig(&cfg, f)
		if strings.TrimSpace(f.Agent.Command) != "" {
			cfg.OlderCommand, cfg.OlderFrom = "", spaceconfig.LayerDefault
		}
	}
	return cfg, nil
}

func fileErrorPath(err error) string {
	var fe *spacefile.Error
	if errors.As(err, &fe) {
		return fe.Path
	}
	return spacefile.Project.Rel()
}

func fileErrorMsg(err error) string {
	var fe *spacefile.Error
	if errors.As(err, &fe) {
		if fe.Line > 0 {
			return fmt.Sprintf("line %d: %s", fe.Line, fe.Msg)
		}
		return fe.Msg
	}
	return err.Error()
}

func (a *App) agentConfig(sp core.Space) (spaceconfig.Agent, error) {
	cfg, err := a.runConfig(sp)
	if err != nil {
		return cfg.Agent, err
	}
	if sp.LegacyAgentCommand != "" {
		overlay(&cfg, spaceconfig.Agent{Command: sp.LegacyAgentCommand})
	}
	return cfg.Agent, nil
}

func (a *App) runConfig(sp core.Space) (spaceconfig.Config, error) {
	cfg, err := a.SpaceConfig(sp.Path)
	if err == nil {
		return cfg, nil
	}
	dir := expandPath(a.Files, sp.Path)
	good, ok := a.goodConfig(dir)
	if !ok {
		return cfg, err
	}
	if o, ok := a.configOverride(dir); ok {
		overlay(&good, o)
	}
	return good, nil
}

func (a *App) tomlCommand(sp core.Space) string {
	if sp.Path == "" || sp.LegacyAgentCommand != "" {
		return ""
	}
	cfg, err := a.runConfig(sp)
	if err != nil {
		return ""
	}
	cmd := strings.TrimSpace(cfg.OlderCommand)
	if cmd == "" || core.BuiltInAgentWord(cmd) || strings.TrimSpace(cfg.Agent.Command) != cmd {
		return ""
	}
	return cmd
}

func tomlScript(cmd string) core.Script {
	return core.Script{Kind: core.ScriptAgent, Key: "agent.command", Text: cmd}
}

func (a *App) tomlCommandFrom(sp core.Space) string {
	file := spaceconfig.SharedFile
	if cfg, err := a.runConfig(sp); err == nil && cfg.OlderFrom == spaceconfig.LayerLocal {
		file = spaceconfig.LocalFile
	}
	return filepath.Join(spaceconfig.Dir, file) + " › [agent] command"
}

func (a *App) heldCommandIn(sp core.Space, p core.Pane, contained bool) string {
	_, wt, _, _ := a.State.Pane(p.ID)
	if a.State.WorktreePlace(wt).SandboxIsAContainer() {
		name := string(wt.RemEnv)
		if h, ok := a.State.RemEnv(wt.RemEnv); ok {
			name = h.Name
		}
		return "on " + name + ", in a container"
	}
	if sb := a.paneSandbox(sp, p); contained || sb.On() {
		return "in " + sp.Name + "'s sandbox (" + sb.Type.Name() + ")"
	}
	return ""
}

func overlay(cfg *spaceconfig.Config, o spaceconfig.Agent) {
	if o.Command != "" {
		cfg.Agent.Command, cfg.CommandFrom = o.Command, spaceconfig.LayerLocal
	}
	if o.Dir != "" {
		cfg.Agent.Dir, cfg.DirFrom = o.Dir, spaceconfig.LayerLocal
	}
	if o.Effort != "" {
		cfg.Agent.Effort, cfg.EffortFrom = o.Effort, spaceconfig.LayerLocal
	}
}

func (a *App) saveSpaceConfig(ev core.SpaceConfigSaveRequested) error {
	dir := expandPath(a.Files, ev.Path)
	if ev.CommandOnly {
		o, _ := a.configOverride(dir)
		if err := savePersonalCommand(a.Files, dir, ev.Command); err != nil {
			o.Command = ev.Command
			a.setConfigOverride(dir, o)
			return err
		}
		o.Command = ""
		a.setConfigOverride(dir, o)
		return nil
	}
	values := spaceconfig.Agent{Command: ev.Command, Dir: ev.Dir}
	if ev.Effort != nil {
		values.Effort = *ev.Effort
	}
	if values.Command == "" {
		values.Command = spaceconfig.DefaultCommand
	}
	if values.Dir == "" {
		values.Dir = spaceconfig.DefaultDir
	}
	err := saveAgent(a.Files, dir, values, ev.Shared)
	if err == nil && ev.Effort != nil {
		err = saveEffort(a.Files, dir, *ev.Effort, ev.Shared)
	}
	if err != nil {
		a.setConfigOverride(dir, values)
		return err
	}
	a.setConfigOverride(dir, spaceconfig.Agent{})
	return nil
}

func savePersonalCommand(fsys files.FS, dir, command string) error {
	f, err := spacefile.Read(fsys, dir)
	if err != nil {
		return err
	}
	out := spacefile.Agent{Command: command}
	if f.IsMine("agent", "dir") {
		out.Dir = f.Agent.Dir
	}
	return spacefile.SetAgent(fsys, dir, spacefile.Mine, out)
}

func saveAgent(fsys files.FS, dir string, values spaceconfig.Agent, shared bool) error {
	out := spacefile.Agent{Command: values.Command, Dir: values.Dir}
	if shared {
		if out.Command == spaceconfig.DefaultCommand {
			out.Command = ""
		}
		return spacefile.SetAgent(fsys, dir, spacefile.Project, out)
	}
	cur, err := spaceconfig.Load(fsys, dir)
	if err != nil {
		return err
	}
	if f, err := spacefile.Read(fsys, dir); err != nil {
		return err
	} else {
		if v := f.Project.Agent.Command; v != "" {
			cur.Project.Command = v
		}
		if v := f.Project.Agent.Dir; v != "" {
			cur.Project.Dir = v
		}
	}
	if out.Command == cur.Project.Command {
		out.Command = ""
	}
	if out.Dir == cur.Project.Dir {
		out.Dir = ""
	}
	return spacefile.SetAgent(fsys, dir, spacefile.Mine, out)
}

func saveEffort(fsys files.FS, dir, effort string, shared bool) error {
	return spacefile.SetEffort(fsys, dir, layerOf(shared), effort)
}

func layerOf(shared bool) spacefile.Layer {
	if shared {
		return spacefile.Project
	}
	return spacefile.Mine
}

func (a *App) migrateAgentCommands(now time.Time) {
	for _, sp := range a.State.Spaces {
		if sp.LegacyAgentCommand == "" || sp.Path == "" {
			continue
		}
		dir := expandPath(a.Files, sp.Path)
		cfg, err := spaceconfig.Load(a.Files, dir)
		if err != nil {
			continue
		}
		if cfg.CommandFrom != spaceconfig.LayerLocal {
			if err := saveAgent(a.Files, dir, spaceconfig.Agent{Command: sp.LegacyAgentCommand, Dir: cfg.Agent.Dir}, false); err != nil {
				continue
			}
		}
		a.apply(now, core.ClearLegacyAgentCommand{SpaceID: sp.ID})
	}
}

func startDir(fsys files.FS, worktree string, p core.Pane, cfg spaceconfig.Agent, resume bool) (rel, abs string, err error) {
	rel = cfg.Dir
	if resume && p.AgentDir != "" {
		rel = p.AgentDir
	}
	abs, err = spaceconfig.ResolveDir(fsys, worktree, rel)
	return rel, abs, err
}

func conversationGone(paneID core.ID, kind core.AgentKind, why string) core.SetPaneStart {
	return core.SetPaneStart{PaneID: paneID, Error: kind.Name() + "'s conversation " + why, Conversation: true}
}

func startFailed(paneID core.ID, err error) core.SetPaneStart {
	cmd := core.SetPaneStart{PaneID: paneID, Error: didntStartWords(err), Output: errOutput(err), Row: core.RowOf(err)}
	var f *agent.StartFailed
	if cmd.Output == "" && errors.As(err, &f) {
		cmd.Output = f.Output
	}
	var fe *spaceconfig.FileError
	if errors.As(err, &fe) {
		p := spacefile.ProblemOf(err)
		cmd.Error, cmd.File = p.String(), p.Path
	}
	return cmd
}

func startFailedAt(paneID core.ID, err error, at time.Time) core.SetPaneStart {
	cmd := startFailed(paneID, err)
	cmd.At = at
	return cmd
}

func didntStartWords(err error) string {
	text := err.Error()
	if bentosSentence(text) {
		return said.Scrub(text)
	}
	w := said.Of(err)
	if bentosSentence(w) || w == text {
		return w
	}
	return "The agent didn't start: " + strings.TrimSuffix(w, ".") + "."
}

func bentosSentence(s string) bool {
	r, _ := utf8.DecodeRuneInString(s)
	return unicode.IsUpper(r) || strings.HasPrefix(s, "bento ")
}

func expandPath(fsys files.FS, p string) string {
	rest, ok := "", false
	for _, home := range []string{"~", "$HOME", "${HOME}"} {
		if p == home || strings.HasPrefix(p, home+"/") {
			rest, ok = strings.TrimPrefix(p, home), true
			break
		}
	}
	if !ok {
		return p
	}
	home, err := fsys.UserHomeDir()
	if err != nil {
		return p
	}
	return filepath.Join(home, rest)
}

func (a *App) SpaceDirs(root string) []string {
	return spaceconfig.Dirs(a.Files, expandPath(a.Files, root))
}

func paneEffort(p core.Pane, cfg spaceconfig.Agent) (level, from string) {
	switch {
	case p.Effort != "":
		return p.Effort, core.EffortFromStart
	case cfg.Effort != "" && p.AgentPick == "":
		return cfg.Effort, core.EffortFromSpace
	}
	return "", ""
}

func (a *App) paneAgentConfig(sp core.Space, p core.Pane, resume bool) (spaceconfig.Agent, error) {
	cfg, err := a.agentConfig(sp)
	return a.paneConfigOf(cfg, err, p, resume)
}

func (a *App) paneConfigOf(cfg spaceconfig.Agent, err error, p core.Pane, resume bool) (spaceconfig.Agent, error) {
	if err != nil || p.AgentPick != "" {
		return cfg, err
	}
	ran := p.AgentRan
	if ran == "" && resume {
		if ag, ok := a.State.AgentForPane(p.ID); ok {
			ran = core.AgentKind(ag.Name)
		}
	}
	if ran != "" && a.State.AgentTypeOf(cfg.Command) != ran {
		cfg.Command = ran.Name()
	}
	return cfg, nil
}

func fileConfig(cfg *spaceconfig.Config, f spacefile.File) {
	if v := f.Project.Agent.Command; v != "" {
		cfg.Agent.Command, cfg.Project.Command, cfg.CommandFrom = v, v, spaceconfig.LayerShared
	}
	if v := f.Project.Agent.Dir; v != "" {
		cfg.Agent.Dir, cfg.Project.Dir, cfg.DirFrom = v, v, spaceconfig.LayerShared
	}
	if f.IsMine("agent", "command") {
		cfg.Agent.Command, cfg.CommandFrom = f.Agent.Command, spaceconfig.LayerLocal
	}
	if f.IsMine("agent", "dir") {
		cfg.Agent.Dir, cfg.DirFrom = f.Agent.Dir, spaceconfig.LayerLocal
	}
	cfg.Agent.Effort, cfg.Project.Effort = f.Agent.Effort, f.Project.Agent.Effort
	switch {
	case f.IsMine("agent", "effort"):
		cfg.EffortFrom = spaceconfig.LayerLocal
	case f.Agent.Effort != "":
		cfg.EffortFrom = spaceconfig.LayerShared
	}
	cfg.WorktreePath = f.Worktree.Path
	cfg.Run, cfg.RunProject = f.Run, f.Project.Run
	switch {
	case f.RunMine():
		cfg.RunFrom = spaceconfig.LayerLocal
	case f.Run != "":
		cfg.RunFrom = spaceconfig.LayerShared
	}
	cfg.RunName, cfg.RunNameProject = f.RunName, f.Project.RunName
	switch {
	case f.RunNameMine():
		cfg.RunNameFrom = spaceconfig.LayerLocal
	case f.RunName != "":
		cfg.RunNameFrom = spaceconfig.LayerShared
	}
}

func (a *App) personalCommandUndo(ev core.SpaceConfigSaveRequested) core.Command {
	if ev.UndoFor == "" || !ev.CommandOnly {
		return nil
	}
	f, err := spacefile.Read(a.Files, expandPath(a.Files, ev.Path))
	if err == nil && f.IsMine("agent", "command") {
		return core.WriteSpaceSetting{SpaceID: ev.UndoFor, Key: "agent.command", Text: strconv.Quote(f.Agent.Command)}
	}
	return core.RemoveSpaceSetting{SpaceID: ev.UndoFor, Key: "agent.command"}
}

func (a *App) plainClaudeNotice(now time.Time, ev core.SpaceConfigSaveRequested, undo core.Command) {
	name := "the space"
	if sp, ok := a.State.Space(ev.UndoFor); ok {
		name = sp.Name
	}
	a.apply(now, core.AddNotice{Notice: core.Notice{
		Title: name + "'s agents start plain claude, for you",
		Body: "agent: command: claude is in " + spacefile.Mine.Rel() + ", which git ignores: your new tabs in " + name +
			" start claude as bento starts it, until you change it in Settings › " + name + " › Agent. The team's command stays in " + spacefile.Project.Rel() + ".",
		Info: true, SpaceID: ev.UndoFor, Until: now.Add(core.AnswerUndoFor),
		Actions: []core.NoticeAction{{Label: "Undo", Cmd: undo, Plain: true}},
	}})
}

func spaceWriteWords(place, root string, err error) string {
	if files.Says(err, syscall.ENOSPC) || files.Says(err, syscall.EROFS) {
		return upperFirst(saveWordsOn(err, place))
	}
	var pe *fs.PathError
	if errors.As(err, &pe) {
		denied := errors.Is(err, syscall.EACCES) || errors.Is(err, syscall.EPERM) || errors.Is(err, syscall.EROFS)
		if !denied || bentosOwn(pe.Path) {
			return upperFirst(saveWords(err))
		}
		name := pe.Path
		if rel, rerr := filepath.Rel(root, pe.Path); rerr == nil && !strings.HasPrefix(rel, "..") {
			name = filepath.ToSlash(rel)
		}
		return name + " can't be written here (" + said.Of(pe.Err) + ")"
	}
	if p := spacefile.ProblemOf(err); p.Path != "" {
		return p.String()
	}
	return upperFirst(saveWords(err))
}

func spaceReadWords(err error) string {
	if p := spacefile.ProblemOf(err); p.Path != "" {
		return strings.TrimSuffix(p.String(), ".") + "."
	}
	return upperFirst(strings.TrimSuffix(said.Of(err), ".")) + "."
}

func bentosOwn(path string) bool {
	return besideTemp.MatchString(filepath.Base(path))
}

var besideTemp = regexp.MustCompile(`^\..+\.((bento-save-)?\d+|bento-[0-9a-f]{16})$`)
