package notify

import (
	"bufio"
	"io"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/adapters/spawn"
	"github.com/ThreeDotsLabs/bento/internal/crash"
	"github.com/ThreeDotsLabs/bento/internal/files"
)

type NativeToaster struct {
	fallback Toaster
	onClick  func(id string)
	log      *Log
	fsys     files.FS
	program  string
	replace  bool

	posts chan Toast
	start sync.Once

	mu    sync.Mutex
	shown map[string]shownBanner
	post  int
}

type shownBanner struct {
	server string
	post   int
}

const idWait = 2 * time.Second

func NewNativeToaster(fsys files.FS, fallback Toaster, onClick func(id string), log *Log) (*NativeToaster, bool) {
	program, err := exec.LookPath("notify-send")
	if err != nil {
		return nil, false
	}
	out, err := exec.Command(program, "--help").CombinedOutput()
	if err != nil || !strings.Contains(string(out), "--action") || !strings.Contains(string(out), "--wait") {
		return nil, false
	}
	replace := strings.Contains(string(out), "--replace-id") && strings.Contains(string(out), "--print-id")
	return &NativeToaster{fallback: fallback, onClick: onClick, log: log, fsys: fsys, program: program, replace: replace,
		posts: make(chan Toast, 64), shown: map[string]shownBanner{}}, true
}

func (n *NativeToaster) Replaces() bool { return n.replace }

func (n *NativeToaster) Toast(t Toast) error {
	if n.log != nil {
		n.log.Record(Entry{At: time.Now(), Event: "toast", Key: t.ID, Title: t.Title, Result: "sent"})
	}
	n.start.Do(func() {
		crash.Go("posting notifications", func() {
			for t := range n.posts {
				n.send(t)
			}
		})
	})
	select {
	case n.posts <- t:
	default:
		crash.Go("posting a notification", func() { n.send(t) })
	}
	return nil
}

func (n *NativeToaster) send(t Toast) {
	body := t.Body
	if t.Subtitle != "" {
		body = t.Subtitle + "\n" + body
	}
	args := []string{"--app-name=bento", "--action=default=Open", "--wait"}
	if t.Action.ID != "" {
		args = append(args, "--action="+t.Action.ID+"="+t.Action.Title)
	}
	n.mu.Lock()
	n.post++
	post := n.post
	before, shown := n.shown[t.ID]
	n.mu.Unlock()
	if n.replace {
		args = append(args, "--print-id")
		if shown {
			args = append(args, "--replace-id="+before.server)
		}
	}
	args = append(args, t.Title, body)
	r, w := io.Pipe()
	started, err := spawn.Cmd{Path: n.program, Args: args, Env: n.fsys.Environ()}.Start(w)
	if err != nil {
		n.failed(t, err)
		return
	}
	ids := make(chan string, 1)
	crash.Go("waiting for a notification's click", func() {
		err := started.Wait()
		w.Close()
		if err != nil {
			n.failed(t, err)
		}
	})
	crash.Go("reading a notification's click", func() {
		defer close(ids)
		lines := bufio.NewScanner(r)
		id := n.replace
		for lines.Scan() {
			line := strings.TrimSpace(lines.Text())
			if id {
				if _, err := strconv.ParseUint(line, 10, 32); err == nil {
					id = false
					n.mu.Lock()
					n.shown[t.ID] = shownBanner{server: line, post: post}
					n.mu.Unlock()
					ids <- line
					continue
				}
			}
			switch line {
			case "":
			case "default":
				n.clicked(post, t.ID, t.ID)
			default:
				n.clicked(post, t.ID, ActionClick(t.ID, line))
			}
		}
		n.closed(post, t.ID)
	})
	if !n.replace {
		return
	}
	select {
	case <-ids:
	case <-time.After(idWait):
	}
}

func (n *NativeToaster) clicked(post int, id, click string) {
	n.mu.Lock()
	now, ok := n.shown[id]
	n.mu.Unlock()
	if ok && now.post != post {
		return
	}
	n.onClick(click)
}

func (n *NativeToaster) closed(post int, id string) {
	n.mu.Lock()
	defer n.mu.Unlock()
	if now, ok := n.shown[id]; ok && now.post == post {
		delete(n.shown, id)
	}
}

func (n *NativeToaster) failed(t Toast, err error) {
	if n.log != nil {
		n.log.Record(Entry{At: time.Now(), Event: "toast", Key: t.ID, Title: t.Title, Result: "failed", Error: err.Error()})
	}
}

func (*NativeToaster) Permission() Permission { return PermissionNotNeeded }

func (*NativeToaster) PermissionWhy() string { return "" }

func (*NativeToaster) Ask() {}
