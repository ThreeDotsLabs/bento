package notify

import (
	"bufio"
	"fmt"
	"os/exec"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/crash"
)

type NativeToaster struct {
	fallback Toaster
	onClick  func(id string)
	log      *Log
}

func NewNativeToaster(fallback Toaster, onClick func(id string), log *Log) (*NativeToaster, bool) {
	out, err := exec.Command("notify-send", "--help").CombinedOutput()
	if err != nil || !strings.Contains(string(out), "--action") || !strings.Contains(string(out), "--wait") {
		return nil, false
	}
	return &NativeToaster{fallback: fallback, onClick: onClick, log: log}, true
}

func (n *NativeToaster) Toast(t Toast) error {
	body := t.Body
	if t.Subtitle != "" {
		body = t.Subtitle + "\n" + body
	}
	args := []string{"--app-name=bento", "--action=default=Open", "--wait"}
	if t.Action.ID != "" {
		args = append(args, "--action="+t.Action.ID+"="+t.Action.Title)
	}
	cmd := exec.Command("notify-send", append(args, t.Title, body)...)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return fmt.Errorf("notification: %w", err)
	}
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("notification: %w", err)
	}
	if n.log != nil {
		n.log.Record(Entry{At: time.Now(), Event: "toast", Key: t.ID, Title: t.Title, Result: "sent"})
	}
	crash.Go("waiting for a notification's click", func() {
		sc := bufio.NewScanner(stdout)
		for sc.Scan() {
			switch action := strings.TrimSpace(sc.Text()); action {
			case "":
			case "default":
				n.onClick(t.ID)
			default:
				n.onClick(ActionClick(t.ID, action))
			}
		}
		_ = cmd.Wait()
	})
	return nil
}

func (*NativeToaster) Permission() Permission { return PermissionGranted }
