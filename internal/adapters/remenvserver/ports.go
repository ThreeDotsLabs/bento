package remenvserver

import (
	"bufio"
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"net"
	"os"
	"strconv"
	"sync"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/ThreeDotsLabs/bento/internal/adapters/boxports"
	"github.com/ThreeDotsLabs/bento/internal/forward"
	"github.com/ThreeDotsLabs/bento/internal/remenvapi"
	"github.com/ThreeDotsLabs/bento/internal/remenvapi/remenvv1"
)

type agentContainer struct {
	name, docker      string
	cfg               string
	modelPort         uint32
	device            string
	netPort           uint32
	toolsPort         uint32
	agent             string
	uid               uint32
	wt, common, image string
	signIn            string
	files             string
	shell             bool
}

func randomHex(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func (s *Server) containerOf(id string) (agentContainer, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	c, ok := s.containers[id]
	return c, ok
}

func (s *Server) agentPorts(ctx context.Context, id string) ([]forward.Listening, error) {
	c, ok := s.containerOf(id)
	if !ok {
		return nil, errors.New("no agent's container for that terminal")
	}
	var ports []forward.Listening
	out, err := s.dockerCmd(ctx, c.docker, "exec", c.name, AgentInitPath, boxports.PortsCommand).Output()
	if err == nil {
		ports = forward.ParseLines(string(out))
	} else {
		out, err = s.dockerCmd(ctx, c.docker, "exec", c.name, "cat", "/proc/net/tcp", "/proc/net/tcp6").Output()
		if err != nil && len(out) == 0 {
			return nil, fmt.Errorf("reading the container's ports: %w", err)
		}
		ports = forward.ListeningPorts(string(out))
	}
	return forward.Without(ports, "", int(c.modelPort), int(c.netPort), int(c.toolsPort)), nil
}

func (x agentsService) Ports(ctx context.Context, r *remenvv1.PortsRequest) (*remenvv1.PortsReply, error) {
	ports, err := x.s.agentPorts(ctx, r.GetTerminalId())
	if err != nil {
		return nil, status.Error(codes.NotFound, err.Error())
	}
	reply := &remenvv1.PortsReply{}
	for _, p := range ports {
		reply.Ports = append(reply.Ports, uint32(p.Port))
		reply.Listening = append(reply.Listening, &remenvv1.ListeningPort{Port: uint32(p.Port), Program: p.Program})
	}
	return reply, nil
}

func (s *Server) serveTunnel(c net.Conn, br *bufio.Reader, id string, port uint32) {
	ac, ok := s.containerOf(id)
	refuse := func(words string) {
		_ = remenvapi.WriteFrame(c, &remenvv1.ServerFrame{Kind: &remenvv1.ServerFrame_Error{Error: &remenvv1.StreamError{Message: words}}})
	}
	switch {
	case !ok:
		refuse("no agent's container for that terminal")
		return
	case port == 0 || port > 65535 || port == ac.modelPort || port == ac.netPort || port == ac.toolsPort:
		refuse(remenvapi.OwnPortRefused)
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	cmd := s.dockerCmd(ctx, ac.docker, "exec", "-i", ac.name, AgentInitPath, "agent-tunnel", strconv.FormatUint(uint64(port), 10))
	in, err := cmd.StdinPipe()
	if err != nil {
		return
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		return
	}
	if err := cmd.Start(); err != nil {
		_ = remenvapi.WriteFrame(c, &remenvv1.ServerFrame{Kind: &remenvv1.ServerFrame_Error{Error: &remenvv1.StreamError{Message: err.Error()}}})
		return
	}
	var wmu sync.Mutex
	write := func(f *remenvv1.ServerFrame) error {
		wmu.Lock()
		defer wmu.Unlock()
		return remenvapi.WriteFrame(c, f)
	}
	if err := write(&remenvv1.ServerFrame{Kind: &remenvv1.ServerFrame_Opened{Opened: &remenvv1.Opened{TerminalId: id}}}); err != nil {
		return
	}
	go func() {
		defer s.recovered("a tunnel's input", func() { _ = in.Close() })
		defer in.Close()
		for {
			var f remenvv1.ClientFrame
			if err := remenvapi.ReadFrame(br, &f); err != nil {
				return
			}
			switch k := f.GetKind().(type) {
			case *remenvv1.ClientFrame_Input:
				if _, err := in.Write(k.Input); err != nil {
					return
				}
			case *remenvv1.ClientFrame_Close:
				return
			}
		}
	}()
	buf := make([]byte, 32<<10)
	for {
		n, err := out.Read(buf)
		if n > 0 {
			if werr := write(&remenvv1.ServerFrame{Kind: &remenvv1.ServerFrame_Output{Output: append([]byte(nil), buf[:n]...)}}); werr != nil {
				break
			}
		}
		if err != nil {
			break
		}
	}
	_ = cmd.Wait()
	_ = write(&remenvv1.ServerFrame{Kind: &remenvv1.ServerFrame_Exited{Exited: &remenvv1.Exited{}}})
}

func AgentTunnel(port string) error {
	return boxports.Tunnel(port, os.Stdin, os.Stdout)
}
