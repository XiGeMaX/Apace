//go:build fnos

package fnos

import (
	"net/http"
	"strings"
)

// gatewayHandler removes fnOS identity headers at the adapter edge. Apace has
// a single shared workspace without per-user accounts, so the gateway is only
// an authenticating transport and none of the identity headers reach the core.
func gatewayHandler(next http.Handler) http.Handler {
	return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		cloned := request.Clone(request.Context())
		for name := range cloned.Header {
			if strings.HasPrefix(strings.ToLower(name), "x-trim-") {
				cloned.Header.Del(name)
			}
		}
		next.ServeHTTP(writer, cloned)
	})
}
