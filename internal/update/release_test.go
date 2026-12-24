package update

import (
	"crypto/sha256"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestRelease(t *testing.T) {
	old := origin
	defer func() { origin = old }()
	dest := ""
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasSuffix(r.URL.Path, "/latest") {
			t.Error("unexpected page")
			return
		}
		if dest == "" {
			w.WriteHeader(404)
			return
		}
		http.Redirect(w, r, dest, 302)
	}))
	defer s.Close()
	origin = s.URL
	for _, v := range []string{"", "v1.2.2", "v1.2.3", "v1.10.0"} {
		if v != "" {
			dest = Notes(v)
		}
		got, e := Check("v1.2.3")
		if e != nil || (got != "") != (v == "v1.10.0") {
			t.Fatal(v, got, e)
		}
	}
	for _, dest = range []string{Notes("v2.0.0/a"), Notes("v2.0.0!"), "https://example.org", "http://github.com"} {
		if v, _ := Check("v1.0.0"); v != "" {
			t.Fatal(v)
		}
	}
	if !newer("v1.0.0", "v1.0.0-rc.1") {
		t.Fatal("prerelease")
	}
}
func TestInterrupted(t *testing.T) {
	old := origin
	defer func() { origin = old }()
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Length", "10")
		w.Write([]byte("x"))
		w.(http.Flusher).Flush()
		<-r.Context().Done()
	}))
	defer s.Close()
	origin = s.URL
	if _, e := fetch(origin, nil, 20, nil, 100*time.Millisecond); e == nil {
		t.Fatal("stall")
	}
}
func TestBadArchive(t *testing.T) {
	sum := fmt.Sprintf("%x  AJK-macos.zip\n", sha256.Sum256([]byte("x")))
	for _, m := range []string{"", sum + sum, strings.Repeat("0", 64) + "  AJK-macos.zip"} {
		if verify([]byte(m), []byte("x")) == nil {
			t.Fatal(m)
		}
	}
}
