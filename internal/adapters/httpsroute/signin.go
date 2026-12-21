package httpsroute

import (
	"fmt"
	"net/http"
)

const WhyOnlyRenewal = "at HTTPS to listed addresses only claude's sign-in renewal goes there"

func SignInOnly(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || !TokenExchange(r.URL.Path) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusForbidden)
			_, _ = fmt.Fprintf(w, `{"type":"error","error":{"type":"permission_error","message":%q}}`, "bento: "+WhyOnlyRenewal)
			return
		}
		h.ServeHTTP(w, r)
	})
}
