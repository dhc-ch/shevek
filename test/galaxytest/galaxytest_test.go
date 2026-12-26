package galaxytest

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestServerError(t *testing.T) {
	pause = 0
	for name, c := range map[string]struct {
		answers []int
		want    string
	}{
		"up":             {[]int{200}, ""},
		"down":           {[]int{503, 503, 503}, "503 Service Unavailable"},
		"back at once":   {[]int{503, 200}, ""},
		"client's fault": {[]int{403}, ""},
	} {
		t.Run(name, func(t *testing.T) {
			n := 0
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(c.answers[n])
				n++
			}))
			defer srv.Close()
			if got := serverError(srv.URL); got != c.want || n != len(c.answers) {
				t.Errorf("got %q after %d requests, want %q after %d", got, n, c.want, len(c.answers))
			}
		})
	}
	t.Run("unreachable", func(t *testing.T) {
		srv := httptest.NewServer(http.NotFoundHandler())
		srv.Close()
		if got := serverError(srv.URL); got != "" {
			t.Errorf("got %q for a server that does not answer", got)
		}
	})
}
