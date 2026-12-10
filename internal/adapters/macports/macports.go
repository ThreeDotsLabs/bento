package macports

import (
	"context"
	"errors"
	"io"
	"net"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/adapters/boxports"
	"github.com/ThreeDotsLabs/bento/internal/crash"
	"github.com/ThreeDotsLabs/bento/internal/forward"
	"github.com/ThreeDotsLabs/bento/internal/noio"
)

type Mac struct{}

var _ forward.Mac = Mac{}

const probeWait = 300 * time.Millisecond

func ipsOf(address string) []string {
	switch address {
	case "", forward.Localhost:
		return []string{"127.0.0.1", "::1"}
	case forward.Every:
		return []string{""}
	}
	return []string{address}
}

func answers(ip string, port int) bool {
	if ip == "" {
		ip = "127.0.0.1"
	}
	c, err := net.DialTimeout("tcp", net.JoinHostPort(ip, strconv.Itoa(port)), probeWait)
	if err != nil {
		return false
	}
	_ = c.Close()
	return true
}

func local(ip string) bool {
	want := net.ParseIP(ip)
	if want == nil {
		return false
	}
	addrs, err := net.InterfaceAddrs()
	if err != nil {
		return false
	}
	for _, a := range addrs {
		if ipn, ok := a.(*net.IPNet); ok && ipn.IP.Equal(want) {
			return true
		}
	}
	return false
}

func noSuchAddress(err error) bool {
	return errors.Is(err, syscall.EADDRNOTAVAIL) || errors.Is(err, syscall.EAFNOSUPPORT)
}

func bind(address string, port int) ([]net.Listener, error) {
	if port < 1 || port > forward.MaxPort {
		return nil, forward.CantError{Why: forward.BadPort, Address: address, Port: port}
	}
	var lns []net.Listener
	closeAll := func() {
		for _, ln := range lns {
			_ = ln.Close()
		}
	}
	ips := ipsOf(address)
	if len(ips) == 1 && ips[0] != "" && !local(ips[0]) {
		return nil, forward.CantError{Why: forward.NoAddress, Address: address, Port: port}
	}
	for _, ip := range ips {
		if answers(ip, port) {
			closeAll()
			return nil, forward.CantError{Why: forward.Taken, Address: address, Port: port}
		}
	}
	for i, ip := range ips {
		ln, err := net.Listen("tcp", net.JoinHostPort(ip, strconv.Itoa(port)))
		switch {
		case err == nil:
			lns = append(lns, ln)
		case len(ips) > 1 && i > 0 && noSuchAddress(err):
		case errors.Is(err, syscall.EADDRINUSE):
			closeAll()
			return nil, forward.CantError{Why: forward.Taken, Address: address, Port: port}
		case errors.Is(err, syscall.EACCES), errors.Is(err, syscall.EPERM):
			closeAll()
			return nil, forward.CantError{Why: forward.Privileged, Address: address, Port: port, Detail: err.Error()}
		case noSuchAddress(err):
			closeAll()
			return nil, forward.CantError{Why: forward.NoAddress, Address: address, Port: port, Detail: err.Error()}
		default:
			closeAll()
			return nil, forward.CantError{Why: forward.Failed, Address: address, Port: port, Detail: err.Error()}
		}
	}
	return lns, nil
}

type listening struct {
	lns   []net.Listener
	mu    sync.Mutex
	conns map[net.Conn]struct{}
	gone  bool
}

func (l *listening) Close() error {
	l.mu.Lock()
	l.gone = true
	conns := l.conns
	l.conns = nil
	l.mu.Unlock()
	for _, ln := range l.lns {
		_ = ln.Close()
	}
	for c := range conns {
		_ = c.Close()
	}
	return nil
}

func (Mac) Listen(address string, port int, serve func(io.ReadWriteCloser), failed func(error)) (io.Closer, error) {
	noio.Check("listen")
	lns, err := bind(address, port)
	if err != nil {
		return nil, err
	}
	l := &listening{lns: lns, conns: map[net.Conn]struct{}{}}
	for _, ln := range lns {
		crash.Go("a forward's listener", func() {
			wait := time.Duration(0)
			for {
				c, err := ln.Accept()
				if err != nil {
					l.mu.Lock()
					gone := l.gone
					l.mu.Unlock()
					switch {
					case gone:
						return
					case passing(err):
						wait = min(max(2*wait, 5*time.Millisecond), time.Second)
						time.Sleep(wait)
						continue
					}
					_ = l.Close()
					if failed != nil {
						failed(err)
					}
					return
				}
				wait = 0
				l.mu.Lock()
				if l.gone {
					l.mu.Unlock()
					_ = c.Close()
					return
				}
				l.conns[c] = struct{}{}
				l.mu.Unlock()
				crash.Go("a forward's connection", func() {
					defer func() {
						_ = c.Close()
						l.mu.Lock()
						delete(l.conns, c)
						l.mu.Unlock()
					}()
					serve(c)
				})
			}
		})
	}
	return l, nil
}

func passing(err error) bool {
	return errors.Is(err, syscall.EMFILE) || errors.Is(err, syscall.ENFILE) ||
		errors.Is(err, syscall.ECONNABORTED) || errors.Is(err, syscall.ENOBUFS) ||
		errors.Is(err, syscall.ENOMEM) || errors.Is(err, syscall.EINTR)
}

func (Mac) Free(address string, port int) bool {
	noio.Check("dial")
	if port < 1 || port > forward.MaxPort {
		return false
	}
	ips := ipsOf(address)
	if len(ips) == 1 && ips[0] != "" && !local(ips[0]) {
		return false
	}
	for _, ip := range ips {
		if answers(ip, port) {
			return false
		}
	}
	return true
}

const holderWait = 2 * time.Second

func (Mac) Holder(port int) string {
	if runtime.GOOS == "linux" {
		noio.Check("files")
		for _, l := range forward.Read(boxports.Proc{}) {
			if l.Port == port {
				return l.Program
			}
		}
		return ""
	}
	noio.Check("exec lsof")
	ctx, cancel := context.WithTimeout(context.Background(), holderWait)
	defer cancel()
	out, _ := exec.CommandContext(ctx, "/usr/sbin/lsof", "-nP", "-iTCP:"+strconv.Itoa(port), "-sTCP:LISTEN", "-Fc").Output()
	return lsofCommand(string(out))
}

func lsofCommand(out string) string {
	for _, line := range strings.Split(out, "\n") {
		if name, ok := strings.CutPrefix(line, "c"); ok {
			if name = forward.CleanProgram(name); name != "" {
				return name
			}
		}
	}
	return ""
}

func (Mac) Addresses() []forward.Interface {
	noio.Check("interfaces")
	ifaces, err := net.Interfaces()
	if err != nil {
		return nil
	}
	names := map[string]string{}
	if runtime.GOOS == "darwin" {
		noio.Check("exec networksetup")
		ctx, cancel := context.WithTimeout(context.Background(), holderWait)
		out, _ := exec.CommandContext(ctx, "/usr/sbin/networksetup", "-listallhardwareports").Output()
		cancel()
		names = hardwarePorts(string(out))
	}
	var out []forward.Interface
	for _, ifc := range ifaces {
		if ifc.Flags&net.FlagUp == 0 || ifc.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, err := ifc.Addrs()
		if err != nil {
			continue
		}
		for _, a := range addrs {
			ipn, ok := a.(*net.IPNet)
			if !ok {
				continue
			}
			ip := ipn.IP
			if ip.IsLoopback() || ip.IsLinkLocalUnicast() || ip.IsMulticast() || ip.IsUnspecified() {
				continue
			}
			out = append(out, forward.Interface{Name: interfaceName(names, ifc.Name, ip), Address: ip.String()})
		}
	}
	return out
}

var tailnet = net.IPNet{IP: net.IPv4(100, 64, 0, 0), Mask: net.CIDRMask(10, 32)}

func interfaceName(names map[string]string, device string, ip net.IP) string {
	if name := names[device]; name != "" {
		return name
	}
	if strings.HasPrefix(device, "utun") || strings.HasPrefix(device, "tailscale") {
		if ip4 := ip.To4(); ip4 != nil && tailnet.Contains(ip4) {
			return "Tailscale"
		}
	}
	return device
}

func hardwarePorts(out string) map[string]string {
	names := map[string]string{}
	port := ""
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimSpace(line)
		if v, ok := strings.CutPrefix(line, "Hardware Port:"); ok {
			port = strings.TrimSpace(v)
		} else if v, ok := strings.CutPrefix(line, "Device:"); ok && port != "" {
			names[strings.TrimSpace(v)] = port
			port = ""
		}
	}
	return names
}
