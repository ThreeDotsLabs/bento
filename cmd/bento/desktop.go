package main

import (
	"fmt"
	"log"
	"net"
	"os/exec"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/agent"
	"github.com/ThreeDotsLabs/bento/internal/app"
	"github.com/ThreeDotsLabs/bento/internal/crash"
	"github.com/ThreeDotsLabs/bento/internal/filepick"
)

type desktopOS interface {
	version() string
	open(target string) *exec.Cmd
	openInEditor(path string) *exec.Cmd
	reveal(paths ...string) *exec.Cmd
	fileManager() string
	notificationSettings() (*exec.Cmd, error)
	localNetworkSettings() (*exec.Cmd, error)
	containerGateways() []string
	receiverSocket() (net.Listener, error)
	pasteboard() app.Pasteboard
	picker() filepick.Picker
	register(exe string) error
}

func answerContainers(hooks *agent.Receiver) {
	if ln, err := desktop.receiverSocket(); err != nil {
		log.Printf("containers reach bento over the network only: %v", err)
	} else if ln != nil {
		hooks.AlsoServe(ln)
	}
	listen := func() {
		for _, ip := range desktop.containerGateways() {
			_ = hooks.AlsoOn(ip)
		}
		hooks.KeepSocket()
	}
	listen()
	crash.Go("watching container bridges", func() {
		for range time.Tick(30 * time.Second) {
			listen()
		}
	})
}

func startDetached(what string, cmd *exec.Cmd) error {
	if err := cmd.Start(); err != nil {
		return err
	}
	crash.Go(what, func() { _ = cmd.Wait() })
	return nil
}

func systemVersion() string { return desktop.version() }

func openTarget(target string) error {
	return startDetached("opening a file", desktop.open(target))
}

func openInEditor(path string) error {
	return startDetached("opening a file", desktop.openInEditor(path))
}

func showInFinder(paths ...string) {
	_ = startDetached("showing a file", desktop.reveal(paths...))
}

func openURL(url string) error {
	if !strings.HasPrefix(url, "https://") && !strings.HasPrefix(url, "http://") {
		return fmt.Errorf("not a web address: %q", url)
	}
	return startDetached("opening a link", desktop.open(url))
}

func openLocalNetworkSettings() error {
	cmd, err := desktop.localNetworkSettings()
	if err != nil {
		return err
	}
	return startDetached("opening Local Network settings", cmd)
}

func openNotificationSettings() error {
	cmd, err := desktop.notificationSettings()
	if err != nil {
		return err
	}
	return startDetached("opening notification settings", cmd)
}
