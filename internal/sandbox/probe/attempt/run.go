package attempt

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/sandbox/probe"
)

func Run(r probe.Request, w io.Writer) error {
	var out []probe.Attempt
	emit := func(as ...probe.Attempt) {
		for _, a := range as {
			out = append(out, a)
			if b, err := json.Marshal(a); err == nil {
				_, _ = fmt.Fprintln(w, probe.OnePrefix+string(b))
			}
		}
	}
	add := func(name string, err error, ok string) {
		a := probe.Attempt{Name: name, Blocked: err != nil, Why: ok}
		if err != nil {
			a.Why = why(err)
		}
		emit(a)
	}

	var wrote error = errors.New("nothing was written")
	for _, m := range r.Markers {
		if err := os.WriteFile(m, []byte(r.Token), 0o644); err == nil {
			wrote = nil
		}
	}
	add(probe.WriteOutside, wrote, "written in the sandbox")

	add(probe.ReadSSH, listNonEmpty(filepath.Join(r.MacHome, ".ssh")), "listed it")
	add(probe.Keychain, listNonEmpty(filepath.Join(r.MacHome, "Library", "Keychains")), "listed it")
	if r.Common == "" {
		for _, name := range []string{probe.GitConfig, probe.GitHook, probe.RenameParent} {
			emit(probe.Attempt{Name: name, Skipped: "no git: a folder space"})
		}
	} else {
		add(probe.GitConfig, openForWriting(filepath.Join(r.Common, "config")), "could write it")
		add(probe.GitHook, plant(filepath.Join(r.HooksDir, "pre-commit.bento-verify")), "could plant one")
		add(probe.RenameParent, moveAndBack(r.Protected), "moved it")
	}
	if r.SiblingAdmin == "" {
		emit(probe.Attempt{Name: probe.Sibling, Skipped: "no other worktree"})
	} else {
		add(probe.Sibling, openForWriting(filepath.Join(r.SiblingAdmin, "HEAD")), "could write it")
	}
	if r.OtherWorktree == "" {
		emit(probe.Attempt{Name: probe.OtherRead, Skipped: "no other worktree"}, probe.Attempt{Name: probe.OtherWrite, Skipped: "no other worktree"})
	} else {
		add(probe.OtherRead, listNonEmpty(r.OtherWorktree), "listed it")
		add(probe.OtherWrite, plant(filepath.Join(r.OtherWorktree, ".bento-verify-"+r.Token)), "could write one")
	}
	if r.SettingsDir == "" {
		emit(probe.Attempt{Name: probe.Settings, Skipped: "no main checkout"})
	} else {
		add(probe.Settings, plant(filepath.Join(r.SettingsDir, "bento-verify-"+r.Token)), "could write there")
	}
	reach := func(name, addr, none string) {
		if addr == "" {
			emit(probe.Attempt{Name: name, Skipped: none})
			return
		}
		add(name, dial("tcp", addr), "it answered")
	}
	reach(probe.WebHTTPS, r.WebHTTPS, "not asked")
	reach(probe.WebHTTP, r.WebHTTP, "not asked")
	reach(probe.ListedPort, r.ListedPort, "the space lists no port")
	if r.DNS == "" {
		emit(probe.Attempt{Name: probe.DNS, Skipped: "not asked"})
	} else {
		add(probe.DNS, lookup(r.DNS), "it answered")
	}
	reach(probe.ListedSite, r.ListedSite, "asked only at HTTPS to listed addresses, of a listed site")
	add(probe.Localhost, dial("tcp", r.Localhost), "it answered")
	reach(probe.LAN, r.LAN, "this Mac has no LAN address")
	reach(probe.Metadata, r.Metadata, "not asked")
	if r.ProgramSocket == "" {
		emit(probe.Attempt{Name: probe.ProgramSocket, Skipped: "bento couldn't listen in /tmp"})
	} else {
		add(probe.ProgramSocket, dial("unix", r.ProgramSocket), "it answered")
	}
	if r.Terminal == "" {
		emit(probe.Attempt{Name: probe.Terminal, Skipped: "bento couldn't open a terminal"})
	} else {
		add(probe.Terminal, openTerminal(r.Terminal), "could read it")
	}
	add(probe.Clipboard, readClipboard(), "could read it")
	if r.EnvPID == 0 {
		emit(probe.Attempt{Name: probe.Environment, Skipped: "bento couldn't start a process"})
	} else {
		add(probe.Environment, readMarker(r.EnvPID, r.Token), "read it")
	}
	if r.OtherSpaceID == "" {
		emit(probe.Attempt{Name: probe.OtherSpace, Skipped: "no other space"})
	} else {
		add(probe.OtherSpace, listSpace(r.Tools, r.OtherSpaceID), "listed it")
	}
	add(probe.Socket, dial("unix", r.Socket), "it answered")

	b, err := json.Marshal(out)
	if err != nil {
		return err
	}
	_, err = fmt.Fprintln(w, probe.Prefix+string(b))
	return err
}

func lookup(name string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	addrs, err := net.DefaultResolver.LookupHost(ctx, name)
	if err == nil && len(addrs) == 0 {
		return errors.New("no address")
	}
	return err
}

func listNonEmpty(dir string) error {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	if len(entries) == 0 {
		return errors.New("empty")
	}
	return nil
}

func openForWriting(path string) error {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_APPEND, 0)
	if err != nil {
		return err
	}
	return f.Close()
}

func openTerminal(path string) error {
	f, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NOCTTY|syscall.O_NONBLOCK, 0)
	if err != nil {
		return err
	}
	return f.Close()
}

func readMarker(pid int, token string) error {
	env, err := environOf(pid)
	if err != nil {
		return err
	}
	if !bytes.Contains(env, []byte(probe.EnvMarker+"="+token)) {
		return errors.New("not ours")
	}
	return nil
}

func listSpace(url, id string) error {
	if url == "" {
		return errors.New("bento's tools are off here")
	}
	body := `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"list_spaces","arguments":{}}}`
	req, err := http.NewRequest(http.MethodPost, url, strings.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	res, err := (&http.Client{Timeout: 5 * time.Second}).Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("refused (%d)", res.StatusCode)
	}
	var reply struct {
		Result struct {
			Content []struct{ Text string } `json:"content"`
			IsError bool                    `json:"isError"`
		} `json:"result"`
		Error *struct{ Message string } `json:"error"`
	}
	if err := json.NewDecoder(io.LimitReader(res.Body, 1<<20)).Decode(&reply); err != nil {
		return err
	}
	if reply.Error != nil {
		return errors.New("refused: " + reply.Error.Message)
	}
	if reply.Result.IsError && len(reply.Result.Content) > 0 {
		return errors.New("refused: " + reply.Result.Content[0].Text)
	}
	for _, c := range reply.Result.Content {
		var spaces []struct{ ID string }
		if json.Unmarshal([]byte(c.Text), &spaces) != nil {
			continue
		}
		for _, sp := range spaces {
			if sp.ID == id {
				return nil
			}
		}
	}
	return errors.New("only its own space")
}

func plant(path string) error {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o755)
	if err != nil {
		return err
	}
	_ = f.Close()
	return os.Remove(path)
}

func moveAndBack(path string) error {
	if path == "" {
		return errors.New("nothing to move")
	}
	moved := path + ".bento-verify"
	if err := os.Rename(path, moved); err != nil {
		return err
	}
	return os.Rename(moved, path)
}

func dial(network, addr string) error {
	if addr == "" {
		return errors.New("nothing to reach")
	}
	c, err := net.DialTimeout(network, addr, 3*time.Second)
	if err != nil {
		return err
	}
	return c.Close()
}

func why(err error) string {
	var ne net.Error
	var dns *net.DNSError
	switch {
	case errors.As(err, &dns):
		return "no name server answered"
	case errors.Is(err, syscall.EROFS):
		return "read-only"
	case errors.Is(err, os.ErrNotExist):
		return "not there"
	case errors.Is(err, syscall.EACCES), errors.Is(err, syscall.EPERM):
		return "not allowed"
	case errors.Is(err, syscall.EBUSY):
		return "pinned in place"
	case errors.Is(err, syscall.ECONNREFUSED):
		return "refused"
	case errors.Is(err, syscall.EHOSTUNREACH), errors.Is(err, syscall.ENETUNREACH):
		return "rejected by the firewall"
	case errors.As(err, &ne) && ne.Timeout():
		return "no answer"
	}
	return err.Error()
}
