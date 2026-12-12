package web

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

// Assets are embedded without modification times, so browsers would cache
// them heuristically and keep an old panel after a hub upgrade.
func TestAssetsRevalidate(t *testing.T) {
	srv := httptest.NewServer(Handler())
	defer srv.Close()
	for _, p := range []string{"/", "/app.js", "/app.css"} {
		resp, err := http.Get(srv.URL + p)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if cc := resp.Header.Get("Cache-Control"); resp.StatusCode != 200 || (cc != "no-cache" && cc != "no-store") {
			t.Fatalf("%s: %d Cache-Control=%q", p, resp.StatusCode, cc)
		}
	}
}
