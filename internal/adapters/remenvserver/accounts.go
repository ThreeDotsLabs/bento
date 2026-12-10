package remenvserver

import (
	"regexp"
	"slices"
	"unicode"
	"unicode/utf8"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/ThreeDotsLabs/bento/internal/remenvapi/remenvv1"
)

const maxSignIns = 32

var deviceID = regexp.MustCompile(`^[0-9a-f]{16}$`)

func deviceOf(d *remenvv1.Device) (id, name string, err error) {
	id, name = d.GetId(), d.GetName()
	if id != "" && !deviceID.MatchString(id) {
		return "", "", status.Error(codes.InvalidArgument, "a device id is 16 lower hex")
	}
	if len(name) > 128 || !utf8.ValidString(name) || slices.ContainsFunc([]rune(name), unicode.IsControl) {
		return "", "", status.Error(codes.InvalidArgument, "a device's name is up to 128 bytes of text")
	}
	return id, name, nil
}

func (s *Server) noteDevice(d *remenvv1.Device) {
	id, name, err := deviceOf(d)
	if err != nil || id == "" || name == "" {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.deviceNames == nil {
		s.deviceNames = map[string]string{}
	}
	if _, ok := s.deviceNames[id]; !ok && len(s.deviceNames) >= maxSignIns*4 {
		return
	}
	s.deviceNames[id] = name
}

type accountsService struct {
	remenvv1.UnimplementedAccountsServer
	s *Server
}
