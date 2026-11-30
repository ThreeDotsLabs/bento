package main

import (
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"syscall"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/crash"
)

const (
	envReceiverSocket = "BENTO_RECEIVER_SOCKET"
	envReceiverPort   = "BENTO_RECEIVER_PORT"
)

func ensureForward(getenv func(string) string) error {
	socket, port := getenv(envReceiverSocket), getenv(envReceiverPort)
	if socket == "" || port == "" {
		return nil
	}
	addr := net.JoinHostPort("127.0.0.1", port)
	if answers(addr) {
		return nil
	}
	exe, err := os.Executable()
	if err != nil {
		return fmt.Errorf("starting the forward to bento: %w", err)
	}
	cmd := exec.Command(exe, "forward")
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("starting the forward to bento: %w", err)
	}
	_ = cmd.Process.Release()
	for deadline := time.Now().Add(3 * time.Second); time.Now().Before(deadline); time.Sleep(20 * time.Millisecond) {
		if answers(addr) {
			return nil
		}
	}
	return fmt.Errorf("the forward to bento at %s didn't start", addr)
}

func answers(addr string) bool {
	c, err := net.DialTimeout("tcp", addr, 200*time.Millisecond)
	if err != nil {
		return false
	}
	_ = c.Close()
	return true
}

func forwardCmd(getenv func(string) string) error {
	socket, port := getenv(envReceiverSocket), getenv(envReceiverPort)
	if socket == "" || port == "" {
		return errors.New("forward needs " + envReceiverSocket + " and " + envReceiverPort)
	}
	ln, err := net.Listen("tcp", net.JoinHostPort("127.0.0.1", port))
	if err != nil {
		return err
	}
	return serveForward(ln, socket, net.JoinHostPort("host.docker.internal", port))
}

func serveForward(ln net.Listener, socket, fallback string) error {
	for {
		c, err := ln.Accept()
		if err != nil {
			return err
		}
		crash.Go("forwarding a connection to bento", func() { carry(c, socket, fallback) })
	}
}

func carry(c net.Conn, socket, fallback string) {
	defer c.Close()
	up, err := net.DialTimeout("unix", socket, 2*time.Second)
	if err != nil {
		up, err = net.DialTimeout("tcp", fallback, 5*time.Second)
	}
	if err != nil {
		return
	}
	defer up.Close()
	done := make(chan struct{}, 2)
	crash.Go("forwarding to bento", func() { _, _ = io.Copy(up, c); closeWrite(up); done <- struct{}{} })
	crash.Go("forwarding from bento", func() { _, _ = io.Copy(c, up); closeWrite(c); done <- struct{}{} })
	<-done
	<-done
}

func closeWrite(c net.Conn) {
	if cw, ok := c.(interface{ CloseWrite() error }); ok {
		_ = cw.CloseWrite()
	}
}
