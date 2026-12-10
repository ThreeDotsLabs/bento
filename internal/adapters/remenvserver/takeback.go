package remenvserver

import (
	"cmp"
	"context"
	"maps"
	"slices"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/ThreeDotsLabs/bento/internal/adapters/chatgptauth"
	"github.com/ThreeDotsLabs/bento/internal/remenvapi/remenvv1"
)

const takenBackWords = "a Mac of this account took this Mac back in this remote environment: a Mac there lets it back (Settings › Remote Environments › its page › Macs)"

func (s *Server) refuseTakenBack(dev string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.takenBack[dev]; ok && dev != "" {
		return status.Error(codes.PermissionDenied, takenBackWords)
	}
	return nil
}

func (s *Server) takenBackList() *remenvv1.TakenBack {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := &remenvv1.TakenBack{}
	for _, id := range slices.Sorted(maps.Keys(s.takenBack)) {
		out.Devices = append(out.Devices, &remenvv1.Device{Id: id, Name: s.takenBack[id]})
		out.By = append(out.By, &remenvv1.Device{Name: s.takenBy[id]})
	}
	return out
}

func (x accountsService) TakeBack(_ context.Context, r *remenvv1.TokenStateRequest) (*remenvv1.TakenBack, error) {
	dev, _, err := deviceOf(r.GetDevice())
	if err != nil {
		return nil, err
	}
	by, byName, err := deviceOf(r.GetBy())
	if err != nil {
		return nil, err
	}
	if dev == "" {
		return nil, status.Error(codes.InvalidArgument, "no device to take back")
	}
	x.s.mu.Lock()
	if x.s.takenBack == nil {
		x.s.takenBack = map[string]string{}
	}
	if _, ok := x.s.takenBack[dev]; !ok && len(x.s.takenBack) >= maxSignIns*4 {
		x.s.mu.Unlock()
		return nil, status.Error(codes.ResourceExhausted, "this remote environment's server keeps a list of so many Macs taken back at most")
	}
	x.s.takenBack[dev] = x.s.deviceNames[dev]
	if x.s.takenBy == nil {
		x.s.takenBy = map[string]string{}
	}
	x.s.takenBy[dev] = cmp.Or(byName, x.s.deviceNames[by])
	x.s.mu.Unlock()
	var revoke []string
	for _, account := range x.s.keys.chatgptAccounts(dev) {
		if refresh := x.s.keys.forgetChatGPT(dev, account); refresh != "" {
			revoke = append(revoke, refresh)
		}
	}
	x.s.keys.forgetAll(dev)
	x.s.keys.endWatches(dev)
	x.s.usage.forget(dev)
	notEnded := 0
	for _, refresh := range revoke {
		if chatgptauth.Revoke(context.Background(), refresh) != nil {
			notEnded++
			x.s.logf("a taken-back Mac's ChatGPT sign-in was forgotten; OpenAI didn't say it ended it")
		}
	}
	x.s.logf("a Mac was taken back: its keys and ChatGPT sign-ins forgotten")
	out := x.s.takenBackList()
	out.NotEnded = uint32(notEnded)
	return out, nil
}

const letSelfBackWords = "a Mac taken back doesn't let itself back: another Mac of this account lets it back"

func (x accountsService) LetBack(_ context.Context, r *remenvv1.TokenStateRequest) (*remenvv1.TakenBack, error) {
	dev, _, err := deviceOf(r.GetDevice())
	if err != nil {
		return nil, err
	}
	by, _, err := deviceOf(r.GetBy())
	if err != nil {
		return nil, err
	}
	if by != "" && by == dev {
		return nil, status.Error(codes.PermissionDenied, letSelfBackWords)
	}
	x.s.mu.Lock()
	delete(x.s.takenBack, dev)
	delete(x.s.takenBy, dev)
	x.s.mu.Unlock()
	x.s.logf("a Mac taken back was let back")
	return x.s.takenBackList(), nil
}

func (x accountsService) TakenBackList(context.Context, *remenvv1.TakenBackRequest) (*remenvv1.TakenBack, error) {
	return x.s.takenBackList(), nil
}

func (s *Server) storeUnlessTakenBack(dev string, store func() error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.takenBack[dev]; ok && dev != "" {
		return status.Error(codes.PermissionDenied, takenBackWords)
	}
	if handOverPause != nil {
		handOverPause()
	}
	return store()
}

var handOverPause func()
