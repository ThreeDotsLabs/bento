package forward

import (
	"errors"
	"io"
	"strconv"
	"strings"
)

var ErrOwnPort = errors.New("a port of bento's own in the sandbox")

type Listening struct {
	Port    int
	Program string
}

const (
	TunnelCommand = "agent-tunnel"
	PortsCommand  = "agent-ports"
)

const PanelName = "Ports"

const (
	Localhost = "localhost"
	Every     = "every"
)

type Interface struct {
	Name    string
	Address string
}

type Mac interface {
	Listen(address string, port int, serve func(io.ReadWriteCloser), failed func(error)) (io.Closer, error)
	Free(address string, port int) bool
	Holder(port int) string
	Addresses() []Interface
}

type CantError struct {
	Why     Why
	Address string
	Port    int
	Detail  string
}

func (e CantError) Error() string {
	at := AddressWords(e.Address, e.Port)
	switch e.Why {
	case Taken:
		return at + " is taken on this Mac"
	case Privileged:
		return at + ": this Mac opens ports under 1024 to an administrator only"
	case NoAddress:
		return at + ": this Mac has no such address now"
	case BadPort:
		return at + ": a port is 1 to 65535"
	}
	return at + ": " + e.Detail
}

func AddressWords(address string, port int) string {
	switch {
	case address == "" || address == Localhost:
		address = Localhost
	case address == Every:
		address = "0.0.0.0"
	case strings.Contains(address, ":"):
		address = "[" + address + "]"
	}
	return address + ":" + strconv.Itoa(port)
}

func URL(address string, port int) string {
	if address == Every {
		address = Localhost
	}
	return "http://" + AddressWords(address, port)
}

func Overlap(a, b string) bool {
	if a == "" {
		a = Localhost
	}
	if b == "" {
		b = Localhost
	}
	return a == b || a == Every || b == Every
}

func ParseAddressWords(words string) (address string, port int, ok bool) {
	i := strings.LastIndex(words, ":")
	if i <= 0 {
		return "", 0, false
	}
	n, err := strconv.Atoi(words[i+1:])
	if err != nil || n < 1 || n > 65535 {
		return "", 0, false
	}
	address = strings.TrimSuffix(strings.TrimPrefix(words[:i], "["), "]")
	if address == "0.0.0.0" {
		address = Every
	}
	return address, n, true
}
