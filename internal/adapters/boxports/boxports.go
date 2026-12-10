package boxports

import (
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/forward"
)

const (
	TunnelCommand = forward.TunnelCommand
	PortsCommand  = forward.PortsCommand
)

type Proc struct{ Root string }

var _ forward.Proc = Proc{}

func (p Proc) at(name string) string {
	root := p.Root
	if root == "" {
		root = "/proc"
	}
	return filepath.Join(root, filepath.FromSlash(name))
}

func (p Proc) ReadFile(name string) ([]byte, error) { return os.ReadFile(p.at(name)) }

func (p Proc) ReadLink(name string) (string, error) { return os.Readlink(p.at(name)) }

func (p Proc) ReadDir(name string) ([]string, error) {
	es, err := os.ReadDir(p.at(name))
	if err != nil {
		return nil, err
	}
	names := make([]string, 0, len(es))
	for _, e := range es {
		names = append(names, e.Name())
	}
	return names, nil
}

func Ports(w io.Writer, own ...int) error {
	p := Proc{}
	self := ""
	if exe, err := p.ReadLink("self/exe"); err == nil {
		self = forward.CleanProgram(filepath.Base(exe))
	}
	_, err := io.WriteString(w, forward.Lines(forward.Without(forward.Read(p), self, own...)))
	return err
}

const dialWait = 3 * time.Second

func Tunnel(port string, in io.Reader, out io.Writer) error {
	p, err := strconv.ParseUint(port, 10, 16)
	if err != nil || p == 0 {
		return errors.New("a port is 1 to 65535")
	}
	var conn net.Conn
	for _, ip := range []string{"127.0.0.1", "::1"} {
		if conn, err = net.DialTimeout("tcp", net.JoinHostPort(ip, strconv.FormatUint(p, 10)), dialWait); err == nil {
			break
		}
	}
	if err != nil {
		return fmt.Errorf("nothing answers on localhost:%d inside the sandbox: %w", p, err)
	}
	defer conn.Close()
	done := make(chan struct{})
	go func() {
		_, _ = io.Copy(out, conn)
		close(done)
	}()
	_, _ = io.Copy(conn, in)
	if tc, ok := conn.(*net.TCPConn); ok {
		_ = tc.CloseWrite()
	}
	<-done
	return nil
}
