package remenvserver

import (
	"bufio"
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"maps"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"

	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/ThreeDotsLabs/bento/internal/remenvapi/remenvv1"
)

func (x remEnvService) Stats(ctx context.Context, r *remenvv1.StatsRequest) (*remenvv1.RemEnvStats, error) {
	st := &remenvv1.RemEnvStats{
		ServerMemory: selfRSS(),
		Cores:        uint32(runtime.NumCPU()),
		Started:      timestamppb.New(x.s.started),
	}
	st.Load = loadAvg()
	st.MemoryTotal, st.MemoryAvailable = memInfo()
	d := x.s.diskOf(ctx, r.GetDocker())
	st.DiskFree, st.DiskTotal = d.free, d.total
	dev, _, err := deviceOf(r.GetDevice())
	if err != nil {
		return nil, err
	}
	x.s.noteDevice(r.GetDevice())
	st.OwnAgents, st.OtherDevices = x.s.whoseAgents(dev)
	x.s.mu.Lock()
	st.Agents = uint32(len(x.s.containers))
	x.s.mu.Unlock()
	return st, nil
}

func (s *Server) whoseAgents(device string) (uint32, []string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var own uint32
	others := map[string]bool{}
	for _, c := range s.containers {
		switch {
		case c.shell:
		case c.device == "":
		case c.device == device:
			own++
		default:
			if name := s.deviceNames[c.device]; name != "" {
				others[name] = true
			}
		}
	}
	return own, slices.Sorted(maps.Keys(others))
}

func (x remEnvService) Stop(context.Context, *remenvv1.StopRequest) (*remenvv1.StopReply, error) {
	x.s.Log.Printf("asked to stop")
	go x.s.Stop()
	return &remenvv1.StopReply{}, nil
}

func (x remEnvService) Listening(context.Context, *remenvv1.ListeningRequest) (*remenvv1.ListeningReply, error) {
	if runtime.GOOS != "linux" {
		return &remenvv1.ListeningReply{}, nil
	}
	own := ownSockets()
	var out []*remenvv1.Listener
	for _, f := range []struct{ file, proto string }{
		{"/proc/net/tcp", "tcp"}, {"/proc/net/tcp6", "tcp"}, {"/proc/net/udp", "udp"}, {"/proc/net/udp6", "udp"},
	} {
		b, err := os.ReadFile(f.file)
		if err != nil {
			continue
		}
		for _, l := range ParseProcNet(string(b), f.proto) {
			l.Program = own[l.inode]
			out = append(out, &remenvv1.Listener{Port: l.Port, Address: l.Address, Protocol: l.Protocol, Program: l.Program, Uid: l.UID})
		}
	}
	return &remenvv1.ListeningReply{Listeners: out}, nil
}

type ProcListener struct {
	Port     uint32
	Address  string
	Protocol string
	UID      uint32
	Program  string
	inode    string
}

func ParseProcNet(text, proto string) []ProcListener {
	var out []ProcListener
	sc := bufio.NewScanner(strings.NewReader(text))
	first := true
	for sc.Scan() {
		if first {
			first = false
			continue
		}
		f := strings.Fields(sc.Text())
		if len(f) < 10 {
			continue
		}
		state := f[3]
		if proto == "tcp" && state != "0A" || proto == "udp" && state != "07" {
			continue
		}
		ip, port, ok := hexAddr(f[1])
		if !ok || ip.IsLoopback() {
			continue
		}
		uid, _ := strconv.ParseUint(f[7], 10, 32)
		out = append(out, ProcListener{Port: port, Address: ip.String(), Protocol: proto, UID: uint32(uid), inode: f[9]})
	}
	return out
}

func hexAddr(s string) (net.IP, uint32, bool) {
	a, p, ok := strings.Cut(s, ":")
	if !ok {
		return nil, 0, false
	}
	port, err := strconv.ParseUint(p, 16, 16)
	if err != nil {
		return nil, 0, false
	}
	b, err := hex.DecodeString(a)
	if err != nil || len(b) != 4 && len(b) != 16 {
		return nil, 0, false
	}
	ip := make(net.IP, len(b))
	for i := 0; i < len(b); i += 4 {
		ip[i], ip[i+1], ip[i+2], ip[i+3] = b[i+3], b[i+2], b[i+1], b[i]
	}
	return ip, uint32(port), true
}

func ownSockets() map[string]string {
	out := map[string]string{}
	pids, _ := os.ReadDir("/proc")
	for _, d := range pids {
		if _, err := strconv.Atoi(d.Name()); err != nil {
			continue
		}
		comm, err := os.ReadFile(filepath.Join("/proc", d.Name(), "comm"))
		if err != nil {
			continue
		}
		fds, err := os.ReadDir(filepath.Join("/proc", d.Name(), "fd"))
		if err != nil {
			continue
		}
		for _, fd := range fds {
			t, err := os.Readlink(filepath.Join("/proc", d.Name(), "fd", fd.Name()))
			if err != nil || !strings.HasPrefix(t, "socket:[") {
				continue
			}
			out[strings.TrimSuffix(strings.TrimPrefix(t, "socket:["), "]")] = strings.TrimSpace(string(comm))
		}
	}
	return out
}

func selfRSS() uint64 {
	b, err := os.ReadFile("/proc/self/status")
	if err != nil {
		return 0
	}
	for _, l := range strings.Split(string(b), "\n") {
		if v, ok := strings.CutPrefix(l, "VmRSS:"); ok {
			return kb(v)
		}
	}
	return 0
}

func loadAvg() float64 {
	b, err := os.ReadFile("/proc/loadavg")
	if err != nil {
		return 0
	}
	f := strings.Fields(string(b))
	if len(f) == 0 {
		return 0
	}
	v, _ := strconv.ParseFloat(f[0], 64)
	return v
}

func memInfo() (total, avail uint64) {
	b, err := os.ReadFile("/proc/meminfo")
	if err != nil {
		return 0, 0
	}
	for _, l := range strings.Split(string(b), "\n") {
		if v, ok := strings.CutPrefix(l, "MemTotal:"); ok {
			total = kb(v)
		}
		if v, ok := strings.CutPrefix(l, "MemAvailable:"); ok {
			avail = kb(v)
		}
	}
	return total, avail
}

func kb(v string) uint64 {
	f := strings.Fields(v)
	if len(f) == 0 {
		return 0
	}
	n, _ := strconv.ParseUint(f[0], 10, 64)
	return n * 1024
}

func (l ProcListener) String() string {
	return fmt.Sprintf("%s %s:%d %s", l.Protocol, l.Address, l.Port, l.Program)
}

func (x remEnvService) HandOver(_ context.Context, r *remenvv1.HandOverRequest) (*remenvv1.HandOverReply, error) {
	if err := x.s.handOver(r.GetProgram(), r.GetSha256()); err != nil {
		if errors.Is(err, errStarting) {
			return nil, status.Error(codes.Aborted, err.Error())
		}
		return nil, status.Error(codes.FailedPrecondition, err.Error())
	}
	return &remenvv1.HandOverReply{}, nil
}
