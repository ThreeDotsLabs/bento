package crash

import (
	"net/http"
	"runtime/debug"
)

func (r *Recorder) Handler(where string, h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		defer func() {
			v := recover()
			if v == nil {
				return
			}
			if v != http.ErrAbortHandler {
				r.Notify(r.record(where, v, debug.Stack()))
			}
			panic(http.ErrAbortHandler)
		}()
		h.ServeHTTP(w, req)
	})
}

func Handler(where string, h http.Handler) http.Handler { return Default.Handler(where, h) }
