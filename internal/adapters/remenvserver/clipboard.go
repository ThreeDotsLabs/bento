package remenvserver

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/ThreeDotsLabs/bento/internal/remenv"
	"github.com/ThreeDotsLabs/bento/internal/said"
)

func Clipboard(name string, args []string, in io.Reader, stderr io.Writer) int {
	return clipboardTo(AgentHooksSocket, name, args, in, stderr)
}

func clipboardTo(sock, name string, args []string, in io.Reader, stderr io.Writer) int {
	if !clipboardIn(name, args) {
		return clipboardOut(args, filepath.Join(remenv.AgentPasteDir, "latest.png"), os.Stdout, time.Now())
	}
	b, err := io.ReadAll(io.LimitReader(in, remenv.MaxClipboard+1))
	switch {
	case err != nil:
		return nothingCopied(stderr, "it couldn't be read ("+said.Of(err)+").")
	case len(b) > remenv.MaxClipboard:
		return nothingCopied(stderr, fmt.Sprintf("it is over %d MiB, more than a copy takes to the Mac.", remenv.MaxClipboard>>20))
	case !utf8.Valid(b):
		return nothingCopied(stderr, "it isn't text.")
	}
	body, _ := json.Marshal(string(b))
	if err := sendHook(sock, remenv.HookClipboard, bytes.NewReader(body), io.Discard); err != nil {
		return nothingCopied(stderr, "bento's server here didn't take it ("+said.Of(err)+").")
	}
	return 0
}

func nothingCopied(stderr io.Writer, why string) int {
	_, _ = fmt.Fprintln(stderr, "Nothing was copied: "+why)
	return 1
}

func clipboardIn(name string, args []string) bool {
	joined := " " + strings.Join(args, " ") + " "
	switch name {
	case "wl-copy":
		return true
	case "xsel":
		return strings.Contains(joined, " -i ") || strings.Contains(joined, " --input ")
	case "xclip":
		return strings.Contains(joined, " -i ") || !strings.Contains(joined, " -o ") && !strings.Contains(joined, " -out ")
	}
	return false
}

func IsClipboardShim(argv0 string) (string, bool) {
	name := argv0
	if i := strings.LastIndexByte(name, '/'); i >= 0 {
		name = name[i+1:]
	}
	for _, s := range remenv.ClipboardShims {
		if s == name {
			return name, true
		}
	}
	return "", false
}

func clipboardOut(args []string, latest string, out io.Writer, now time.Time) int {
	joined := " " + strings.Join(args, " ") + " "
	st, err := os.Stat(latest)
	fresh := err == nil && now.Sub(st.ModTime()) < 2*time.Minute
	switch {
	case strings.Contains(joined, "TARGETS") || strings.Contains(joined, "--list-types") || strings.Contains(joined, " -l "):
		if fresh {
			_, _ = io.WriteString(out, "image/png\n")
			return 0
		}
		_, _ = io.WriteString(out, "text/plain\n")
		return 0
	case strings.Contains(joined, "image/") && fresh:
		b, err := os.ReadFile(latest)
		if err != nil {
			return 1
		}
		_, _ = out.Write(b)
		return 0
	}
	return 1
}
