package httppool

import (
	"net/http"
	"strings"
	"sync"
	"time"
)

const (
	Silence = 10 * time.Second
	Answer  = 5 * time.Second
)

func CheckHealth() {
	if t, ok := http.DefaultTransport.(*http.Transport); ok {
		Check(t, Silence, Answer)
	}
}

func Check(t *http.Transport, silence, answer time.Duration) {
	c := http.HTTP2Config{}
	if t.HTTP2 != nil {
		c = *t.HTTP2
	}
	c.SendPingTimeout, c.PingTimeout = silence, answer
	t.HTTP2 = &c
}

var PassThrough = sync.OnceValue(func() http.RoundTripper {
	t, ok := http.DefaultTransport.(*http.Transport)
	if !ok {
		return http.DefaultTransport
	}
	t = t.Clone()
	t.HTTP2 = nil
	return t
})

func Lost(err error) bool {
	return err != nil && strings.Contains(err.Error(), "http2: client connection lost")
}
