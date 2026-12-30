package main

import (
	"context"
	"image"
	"net"
	"net/netip"
	"os"
	"path/filepath"
	"runtime"

	gioapp "gioui.org/app"
	"gioui.org/io/system"

	"github.com/ThreeDotsLabs/bento/internal/adapters/claudesignin"
	"github.com/ThreeDotsLabs/bento/internal/adapters/defaultapp"
	"github.com/ThreeDotsLabs/bento/internal/adapters/gitcmd"
	"github.com/ThreeDotsLabs/bento/internal/agent"
	"github.com/ThreeDotsLabs/bento/internal/app"
	"github.com/ThreeDotsLabs/bento/internal/appicon"
	"github.com/ThreeDotsLabs/bento/internal/browser"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/files"
	"github.com/ThreeDotsLabs/bento/internal/fswatch"
	"github.com/ThreeDotsLabs/bento/internal/git"
	"github.com/ThreeDotsLabs/bento/internal/mermaid"
	"github.com/ThreeDotsLabs/bento/internal/notify"
	"github.com/ThreeDotsLabs/bento/internal/outside"
	"github.com/ThreeDotsLabs/bento/internal/perf"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/inspect"
	"github.com/ThreeDotsLabs/bento/internal/term"
	"github.com/ThreeDotsLabs/bento/internal/trash"
	"github.com/ThreeDotsLabs/bento/internal/usagerec"
)

var macFiles files.FS = files.OS{}

func realWorld(statePath string, w *gioapp.Window, clicks chan<- string) app.World {
	root := filepath.Dir(statePath)
	wd := app.World{
		Root:     root,
		Git:      git.New(macFiles),
		Programs: app.RealPrograms(macFiles),
		Files:    macFiles,
		StartTerminal: func(opts term.Options) (*term.Session, error) {
			emu, err := newEmulator(opts.Cols, opts.Rows)
			if err != nil {
				return nil, err
			}
			return term.Start(emu, opts)
		},
		NewEmulator:               newEmulator,
		MemoryPressure:            perf.MemoryPressure,
		KeepAwake:                 core.KeepAwakeFor(perf.TotalMemory()),
		StartCodex:                agent.StartCodexBackend,
		StartController:           agent.StartProviderController,
		ListOpencodeModels:        agent.ListOpencodeModels,
		ExportOpencodeCredentials: agent.ExportOpencodeCredentials,
		MirrorConversation:        agent.MirrorConversation,
		ReadOwnSignIns:            agent.ReadOwnSignIns,
		OldHookFiles:              oldHookFiles(),
		TypedHelper:               typedHelper(),
		Player:                    notify.NewSystemPlayer(macFiles),
		Toaster:                   notify.NewSystemToaster(macFiles),
		NotifyLog:                 notify.NewLog(macFiles, notify.DefaultLogPath(macFiles)),
		PushLog:                   app.NewPushLog(macFiles, app.DefaultPushLogPath(macFiles)),
		RemoveLog:                 app.NewRemoveLog(macFiles, app.DefaultRemoveLogPath(macFiles)),
		MoveLog:                   app.NewLineLog(macFiles, app.DefaultMoveLogPath(macFiles)),
		DeliveryLog:               app.NewLineLog(macFiles, app.DefaultDeliveryLogPath(macFiles)),
		LauncherLog:               app.NewLineLog(macFiles, app.DefaultLauncherLogPath(macFiles)),
		BlockLog:                  app.NewLineLog(macFiles, app.DefaultBlockLogPath(macFiles)),
		LinkLog:                   app.NewLineLog(macFiles, app.DefaultLinkLogPath(macFiles)),
		ClickLog:                  app.NewLineLog(macFiles, app.DefaultClickLogPath(macFiles)),
		OutputDir:                 app.DefaultOutputDir(macFiles),
		CommandLog:                app.NewLineLog(macFiles, app.DefaultCommandLogPath(macFiles)),
		StateLog:                  app.NewLineLog(macFiles, app.DefaultStateLogPath(macFiles)),
		ReuseDir:                  gitcmd.ReuseDir(),
		DockBadge:                 appicon.Badge,
		DockBounce:                appicon.Bounce,
		ClaudeSignIns: claudesignin.Reader{
			Program: func() string { return agent.ResolveClaude(macFiles) },
			Environ: macFiles.Environ,
		},
		HistoryDir:             filepath.Join(root, "history"),
		ShellIntegrationDir:    filepath.Join(root, "shell-integration"),
		ScratchDir:             filepath.Join(root, "scratches"),
		LSPDir:                 filepath.Join(root, "lsp"),
		LSPLogDir:              app.DefaultLSPLogDir(macFiles),
		RemEnvConversationsDir: filepath.Join(root, "remote-environment-conversations"),
		BuildsFile:             filepath.Join(root, "image-builds.json"),
		GoodFilesDir:           filepath.Join(root, "space-files"),
		LocalFilesDir:          filepath.Join(root, "space-local-files"),
		NewWatcher: func(roots []string) (fswatch.Source, error) {
			return fswatch.New(macFiles, roots, fswatch.Options{})
		},
		OpenFile:             openInEditor,
		OpenTarget:           openTarget,
		DefaultApp:           defaultapp.Name,
		FileManager:          desktop.fileManager(),
		ShowInFinder:         showInFinder,
		NotificationSettings: openNotificationSettings,
		LocalNetworkSettings: openLocalNetworkSettings,
		Trash:                trash.System{},
		DrawDiagram: func(ctx context.Context, src string, scale float32, dark bool) (image.Image, error) {
			return mermaid.Render(ctx, src, mermaid.Options{Dark: dark, Scale: scale})
		},
		ConciergeDir:   filepath.Join(root, "concierge"),
		ManagedMCPPath: agent.ManagedMCPPath,
		AdoptEnv:       adoptShellEnv,
		TaskShell:      app.MacTaskShell,
		Helper:         helperLink(root, statePath),
		HelperBuild:    "bento " + version(),
	}
	native, ok := notify.NewNativeToaster(macFiles, wd.Toaster, func(id string) {
		select {
		case clicks <- id:
		default:
		}
		w.Perform(system.ActionRaise)
		w.Invalidate()
	}, wd.NotifyLog)
	if ok {
		wd.Toaster = native
	}
	wd.OpenAgent = func(id string) {
		select {
		case clicks <- id:
		default:
		}
		w.Perform(system.ActionRaise)
		w.Invalidate()
	}
	wd.UsageRecord = usagerec.NewLog(macFiles, filepath.Join(root, usagerec.FileName))
	wd.Accounts.CodexHomes = filepath.Join(root, "codex-homes")
	wd.Accounts.CADir = filepath.Join(root, "agents-ca")
	wd.Accounts.SignInDir = filepath.Join(root, "sign-in")
	wd.Accounts.ClaudeHomes = filepath.Join(root, "claude-homes")
	wd.Accounts.ClaudeSessions = filepath.Join(root, "claude-sessions")
	wd.Accounts.ForgetKeychain = func(service string) error { return app.ForgetKeychainItem(wd.Programs, service) }
	wd.Accounts.APILog = app.NewLineLog(macFiles, app.DefaultAPILogPath(macFiles))
	passed := outside.NewIDLog(macFiles, filepath.Join(root, outside.IDsFileName))
	wd.Accounts.PassedOn = passed
	if dir, err := inspect.ClaudeDir(macFiles); err == nil {
		wd.OutsideReaders = append(wd.OutsideReaders, outside.NewClaudeReader(macFiles, filepath.Join(dir, "projects"), filepath.Join(root, outside.StateFileName(core.AgentClaude)), passed))
	}
	if home := agent.CodexHome(macFiles); home != "" {
		wd.OutsideReaders = append(wd.OutsideReaders, outside.NewCodexReader(macFiles, filepath.Join(home, "sessions"), filepath.Join(root, outside.StateFileName(core.AgentCodex)), passed))
	}
	wd.GitHub.OpenURL = openURL
	wd.Sandbox.Pasteboard = desktop.pasteboard()
	wd.Sandbox.AutoMeasure = true
	wd.Sandbox.MacAddresses = macAddresses
	wd.Sandbox.SharedConfig = filepath.Join(root, "claude-config.noindex")
	if exe, err := os.Executable(); err == nil {
		wd.ChannelBinary = exe
		wd.SelfBinary = exe
		if runtime.GOOS == "darwin" {
			wd.DirWritable = dirWritable
		}
	}
	if dir := macFiles.Getenv("CLAUDE_CONFIG_DIR"); dir != "" {
		wd.ClaudeConfig = filepath.Join(dir, ".claude.json")
	} else if home, err := macFiles.UserHomeDir(); err == nil {
		wd.ClaudeConfig = filepath.Join(home, ".claude.json")
	}
	wd.MCPServers.LogDir = filepath.Join(root, "mcp-calls")
	wd.MCPServers.ToolsFile = filepath.Join(root, "mcp-tools.json")
	wd.Forges.HostKindsFile = filepath.Join(root, "host-kinds.json")
	wd.MCPServers.LearnTools = true
	wd.MCPServers.Browser = browser.Default
	return wd
}

func oldHookFiles() []string {
	var out []string
	if p, err := agent.UserSettingsPath(macFiles); err == nil {
		out = append(out, p)
	}
	if home := agent.CodexHome(macFiles); home != "" {
		out = append(out, agent.CodexHooksPath(home))
	}
	return out
}

func typedHelper() string {
	p, err := os.Executable()
	if err != nil {
		return ""
	}
	return p
}

func macAddresses() []netip.Addr {
	addrs, err := net.InterfaceAddrs()
	if err != nil {
		return nil
	}
	var out []netip.Addr
	for _, a := range addrs {
		if n, ok := a.(*net.IPNet); ok {
			if ip, ok := netip.AddrFromSlice(n.IP); ok {
				out = append(out, ip.Unmap())
			}
		}
	}
	return out
}
