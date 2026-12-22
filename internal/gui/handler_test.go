package gui

import (
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/zixin947/ajk/internal/testenv"
)

func TestHandler(t *testing.T) {
	testenv.Home(t)
	handler := Handler(Options{Version: "test"})
	request := func(host, path string, want int) string {
		t.Helper()
		r := httptest.NewRequest("GET", path, nil)
		r.Host = host
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		if w.Code != want {
			t.Fatalf("%q %s: got %d, want %d", host, path, w.Code, want)
		}
		return w.Body.String()
	}
	for _, host := range []string{"localhost", "localhost:8080", "127.0.0.1", "127.0.0.1:80", "[::1]", "[::1]:123"} {
		var state map[string]any
		body := request(host, "/api/state", 200)
		if json.Unmarshal([]byte(body), &state) != nil || state["version"] != "test" {
			t.Fatal(body)
		}
	}
	if !strings.Contains(request("localhost", "/", 200), "AJK") {
		t.Fatal("missing title")
	}
	for _, host := range []string{"", "evil.example", "localhost.example", "[localhost]:80", "localhost:65536", "127.0.0.1:x", "::1"} {
		request(host, "/", 403)
		request(host, "/api/state", 403)
	}
}
