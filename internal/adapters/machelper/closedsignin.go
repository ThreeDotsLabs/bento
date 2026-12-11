package machelper

import (
	"context"
	"errors"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/adapters/chatgptauth"
	"github.com/ThreeDotsLabs/bento/internal/helper"
	"github.com/ThreeDotsLabs/bento/internal/remenvapi/remenvv1"
)

func signInOf(s *remenvv1.KeptSignIn) helper.SignIn {
	out := helper.SignIn{Account: s.GetAccount(), Kind: s.GetKind(), Access: s.GetAccessToken(), Refresh: s.GetRefreshToken(),
		TokenURL: s.GetTokenUrl(), IDToken: s.GetIdToken()}
	if ms := s.GetLastRefresh(); ms > 0 {
		out.LastRefresh = time.UnixMilli(ms)
	}
	return out
}

func keptSignIn(s helper.SignIn) *remenvv1.KeptSignIn {
	out := &remenvv1.KeptSignIn{Account: s.Account, Kind: s.Kind, AccessToken: s.Access, RefreshToken: s.Refresh,
		TokenUrl: s.TokenURL, IdToken: s.IDToken}
	if !s.LastRefresh.IsZero() {
		out.LastRefresh = s.LastRefresh.UnixMilli()
	}
	return out
}

func renewWhy(s helper.SignIn, now time.Time) (why string, holds bool) {
	switch s.Kind {
	case helper.SignInChatGPT:
		exp := chatgptauth.Exp(s.Access)
		holds = exp.IsZero() || now.Before(exp)
		return chatgptauth.Due(s.Access, s.LastRefresh, now), holds
	}
	return "", false
}

func renew(ctx context.Context, s helper.SignIn, why string, now time.Time) (helper.SignIn, error) {
	switch s.Kind {
	case helper.SignInChatGPT:
		if s.TokenURL == "" {
			return s, errors.New("the sign-in has no address to renew at")
		}
		got, err := chatgptauth.RenewAt(ctx, s.TokenURL, s.Refresh, why)
		if err != nil {
			return s, err
		}
		s.Access, s.LastRefresh = got.Access, now
		if got.Refresh != "" {
			s.Refresh = got.Refresh
		}
		if got.ID != "" {
			s.IDToken = got.ID
		}
		return s, nil
	}
	return s, errors.New("a sign-in of a kind Bento's daemon doesn't renew")
}

func (r *relay) signInKey(ctx context.Context, account string) (key string, ok bool) {
	r.mu.Lock()
	s, has := r.signIns[account]
	r.mu.Unlock()
	if !has {
		return "", false
	}
	now := time.Now()
	why, holds := renewWhy(s, now)
	if why == "" {
		return s.Access, holds
	}
	r.renewMu.Lock()
	defer r.renewMu.Unlock()
	r.mu.Lock()
	s, has = r.signIns[account]
	may := !r.frozen
	keep := r.keepSignIn
	r.mu.Unlock()
	if !has {
		return "", false
	}
	why, holds = renewWhy(s, now)
	if why == "" || !may {
		return s.Access, holds
	}
	got, err := renew(context.WithoutCancel(ctx), s, why, now)
	kept := true
	if got.Refresh != s.Refresh && keep != nil {
		if kerr := keep(got); kerr != nil {
			kept = false
			if r.log != nil {
				r.log("the helper renewed an account's sign-in and couldn't keep it where bento keeps it: %v", kerr)
			}
		}
	}
	closed := !r.isAttached()
	r.mu.Lock()
	defer r.mu.Unlock()
	if got.Refresh != s.Refresh && closed {
		r.countRenewed(got.Kind, kept)
	}
	if got.Refresh != s.Refresh {
		r.signIns[account] = got
		if r.log != nil {
			r.log("the helper renewed an account's sign-in")
		}
	}
	switch {
	case errors.Is(err, chatgptauth.ErrGone):
		delete(r.signIns, account)
		if r.log != nil {
			r.log("an account's sign-in can't be renewed any more: its agents wait for bento")
		}
		return "", false
	case err != nil:
		if r.log != nil {
			r.log("an account's sign-in wasn't renewed: %v", err)
		}
		got = s
		if c, ok := r.signIns[account]; ok {
			got = c
		}
	}
	_, holds = renewWhy(got, time.Now())
	return got.Access, holds
}

func (r *relay) countRenewed(kind string, kept bool) {
	switch {
	case !kept:
		r.renewed.NotKept++
	case kind == helper.SignInChatGPT:
		r.renewed.ChatGPT++
	}
}

func (r *relay) renewedOpened() helper.RenewedWhileClosed {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.renewed
}

func (r *relay) tookRenewed(took helper.RenewedWhileClosed) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.renewed.ChatGPT -= took.ChatGPT
	r.renewed.NotKept -= took.NotKept
}
