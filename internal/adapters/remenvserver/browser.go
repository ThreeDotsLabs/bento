package remenvserver

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"

	"github.com/ThreeDotsLabs/bento/internal/mcp"
	"github.com/ThreeDotsLabs/bento/internal/remenv"
	"github.com/ThreeDotsLabs/bento/internal/said"
)

func Browser(args []string, stderr io.Writer) int {
	return browserTo(AgentHooksSocket, args, stderr)
}

func browserTo(sock string, args []string, stderr io.Writer) int {
	if len(args) == 0 {
		_, _ = fmt.Fprintln(stderr, "usage: xdg-open <sign-in page>")
		return 1
	}
	page, err := mcp.BrowserSignIn(args[0])
	if err != nil {
		_, _ = fmt.Fprintln(stderr, "Not opened: "+err.Error()+".")
		return 4
	}
	body, _ := json.Marshal(page.URL)
	if err := sendHook(sock, remenv.HookBrowser, bytes.NewReader(body), io.Discard); err != nil {
		_, _ = fmt.Fprintln(stderr, "Not opened: bento's server here didn't take it ("+said.Of(err)+").")
		return 4
	}
	_, _ = fmt.Fprintln(stderr, "bento asks you in this tab to open "+page.Host+"'s sign-in page in your Mac's browser.")
	return 0
}

func IsBrowserShim(argv0 string) bool {
	name := argv0
	for i := len(name) - 1; i >= 0; i-- {
		if name[i] == '/' {
			name = name[i+1:]
			break
		}
	}
	return name == remenv.BrowserShim
}
