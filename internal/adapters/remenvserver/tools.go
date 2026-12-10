package remenvserver

import (
	"bufio"
	"context"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"sync"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/remenvapi"
	"github.com/ThreeDotsLabs/bento/internal/remenvapi/remenvv1"
)

const AgentToolsSocket = "/run/bento/tools.sock"

const maxToolConns = 16

const toolsTakeWait = 30 * time.Second

type agentTools struct {
	conns chan net.Conn
	done  chan struct{}
	once  sync.Once
}

func (t *agentTools) end() { t.once.Do(func() { close(t.done) }) }

func (s *Server) toolsSocket(uid uint32) (string, *agentTools, func(), error) {
	ln, p, remove, err := s.agentSocket("tools", "x.sock", uid)
	if err != nil {
		return "", nil, nil, err
	}
	hub := &agentTools{conns: make(chan net.Conn), done: make(chan struct{})}
	s.socks.hold(p, hub)
	go s.acceptTools(ln, uid, hub)
	return p, hub, func() {
		hub.end()
		remove()
	}, nil
}

func (s *Server) acceptTools(ln net.Listener, uid uint32, hub *agentTools) {
	defer s.recovered("an agent's tools socket", func() { _ = ln.Close() })
	slots := make(chan struct{}, maxToolConns)
	pl := peerOnly{ln, uid}
	for {
		select {
		case slots <- struct{}{}:
		case <-hub.done:
			return
		}
		raw, err := pl.Accept()
		if err != nil {
			<-slots
			return
		}
		c := &slotConn{Conn: raw, release: func() { <-slots }}
		go func() {
			defer s.recovered("an agent's tools connection", func() { _ = c.Close() })
			select {
			case hub.conns <- c:
			case <-time.After(toolsTakeWait):
				_ = c.Close()
			case <-hub.done:
				_ = c.Close()
			}
		}()
	}
}

type slotConn struct {
	net.Conn
	once    sync.Once
	release func()
}

func (c *slotConn) Close() error {
	c.once.Do(c.release)
	return c.Conn.Close()
}

func (c *slotConn) CloseWrite() error {
	if uc, ok := c.Conn.(*net.UnixConn); ok {
		return uc.CloseWrite()
	}
	return c.Close()
}

func (s *Server) toolsOf(id string) (*agentTools, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	t, ok := s.tools[id]
	return t, ok
}

func (s *Server) serveTools(c net.Conn, br *bufio.Reader, id string) {
	hub, ok := s.toolsOf(id)
	if !ok {
		_ = remenvapi.WriteFrame(c, &remenvv1.ServerFrame{Kind: &remenvv1.ServerFrame_Error{Error: &remenvv1.StreamError{Message: "no such agent's tools"}}})
		return
	}
	spliceHub(c, br, id, hub)
}

func (s *Server) serveControl(c net.Conn, br *bufio.Reader, id string) {
	hub, ok := s.controlOf(id)
	if !ok {
		_ = remenvapi.WriteFrame(c, &remenvv1.ServerFrame{Kind: &remenvv1.ServerFrame_Error{Error: &remenvv1.StreamError{Message: "no such agent's control"}}})
		return
	}
	spliceHub(c, br, id, hub)
}

func spliceHub(c net.Conn, br *bufio.Reader, id string, hub *agentTools) {
	frames := make(chan *remenvv1.ClientFrame)
	gone, quit := make(chan struct{}), make(chan struct{})
	defer close(quit)
	go func() {
		defer close(gone)
		for {
			f := &remenvv1.ClientFrame{}
			if err := remenvapi.ReadFrame(br, f); err != nil {
				return
			}
			select {
			case frames <- f:
			case <-quit:
				return
			}
		}
	}()
	var cc net.Conn
	select {
	case cc = <-hub.conns:
	case <-gone:
		return
	case <-hub.done:
		return
	}
	defer cc.Close()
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
		for {
			select {
			case f := <-frames:
				switch k := f.GetKind().(type) {
				case *remenvv1.ClientFrame_Input:
					if _, err := cc.Write(k.Input); err != nil {
						return
					}
				case *remenvv1.ClientFrame_Close:
					if hw, ok := cc.(interface{ CloseWrite() error }); ok {
						_ = hw.CloseWrite()
						return
					}
					_ = cc.Close()
					return
				}
			case <-gone:
				_ = cc.Close()
				return
			case <-hub.done:
				_ = cc.Close()
				return
			}
		}
	}()
	buf := make([]byte, 32<<10)
	for {
		n, err := cc.Read(buf)
		if n > 0 {
			if werr := write(&remenvv1.ServerFrame{Kind: &remenvv1.ServerFrame_Output{Output: append([]byte(nil), buf[:n]...)}}); werr != nil {
				return
			}
		}
		if err != nil {
			break
		}
	}
	_ = write(&remenvv1.ServerFrame{Kind: &remenvv1.ServerFrame_Exited{Exited: &remenvv1.Exited{}}})
}

func forwardTools(ctx context.Context, ln net.Listener, sock string) {
	defer keptOn(func() { _ = ln.Close() })
	own := ln.Addr().String()
	proxy := &httputil.ReverseProxy{
		Rewrite: func(r *httputil.ProxyRequest) {
			r.SetURL(&url.URL{Scheme: "http", Host: "tools"})
		},
		Transport: &http.Transport{
			DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
				var d net.Dialer
				return d.DialContext(ctx, "unix", sock)
			},
			MaxIdleConnsPerHost: 2,
			IdleConnTimeout:     time.Minute,
		},
		FlushInterval: -1,
		ErrorLog:      silent,
	}
	srv := &http.Server{ReadHeaderTimeout: 30 * time.Second, ErrorLog: silent, Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Host != own {
			w.WriteHeader(http.StatusMisdirectedRequest)
			return
		}
		proxy.ServeHTTP(w, r)
	})}
	go func() {
		<-ctx.Done()
		_ = srv.Close()
	}()
	_ = srv.Serve(ln)
}
