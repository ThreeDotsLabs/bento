package main

import (
	"bytes"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/mcp"
	"github.com/ThreeDotsLabs/bento/internal/said"
)

func openPage(base string, args []string, stderr io.Writer) int {
	if len(args) == 0 {
		_, _ = fmt.Fprintln(stderr, "usage: xdg-open <sign-in page>")
		return 1
	}
	page, err := mcp.BrowserSignIn(args[0])
	if err != nil {
		_, _ = fmt.Fprintln(stderr, "Not opened: "+err.Error()+".")
		return 4
	}
	if base == "" {
		_, _ = fmt.Fprintln(stderr, "Not opened: this agent wasn't started by bento.")
		return 4
	}
	c := &http.Client{Timeout: 2 * time.Second}
	resp, err := c.Post(base+"/browser", "text/plain", bytes.NewReader([]byte(page.URL)))
	if err != nil {
		_, _ = fmt.Fprintln(stderr, "Not opened: bento didn't take it ("+said.Of(err)+").")
		return 4
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		_, _ = fmt.Fprintf(stderr, "Not opened: bento didn't take it (it answered %d).\n", resp.StatusCode)
		return 4
	}
	_, _ = fmt.Fprintln(stderr, "bento asks you in this tab to open "+page.Host+"'s sign-in page in your Mac's browser.")
	return 0
}
