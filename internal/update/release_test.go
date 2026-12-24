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
		if (e != nil) != (v == "") || (got != "") != (v == "v1.10.0") {
			t.Fatal(v, got, e)
		}
	}
	for _, dest = range []string{Notes("v2.0.0/a"), Notes("v2.0.0!"), "https://example.org", "http://github.com"} {
		if v, _ := Check("v1.0.0"); v != "" {
			t.Fatal(v)
		}
	}
	dest = strings.Replace(Notes("v2.0.0"), "zixin947", "renamed", 1)
	if v, e := Check("v1.0.0"); v != "v2.0.0" || e != nil {
		t.Fatal("renamed", v, e)
	}
	if !newer("v1.0.0", "v1.0.0-rc.1") {
		t.Fatal("prerelease")
	}
}
func TestSourceBuild(t *testing.T) {
	for v, want := range map[[2]string]bool{{"v0.3.0", "v0.3.0-45-g0a95642"}: false, {"v0.3.0", "v0.3.0-dirty"}: false, {"v0.4.0", "v0.3.0-45-g0a95642"}: true, {"v0.3.0", "v0.3.0-rc.1"}: true} {
		if newer(v[0], v[1]) != want {
			t.Error(v)
		}
	}
	for v, want := range map[string]bool{"v0.3.0-45-g0a95642": true, "v0.3.0-45-g0a95642-dirty": true, "v0.3.0-dirty": true, "v0.3.0": false, "v0.4.0-dev": false, "v0.4.0-rc.1": false, "v0.4.0-rc-2": false} {
		if source.MatchString(v) != want {
			t.Error(v)
		}
	}
}
func TestAnswers(t *testing.T) {
	old := origin
	defer func() { origin = old }()
	status := 200
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/latest") && status == 200 {
			http.Redirect(w, r, "/zixin947/ajk/releases", 302)
			return
		}
		w.WriteHeader(status)
	}))
	defer s.Close()
	origin = s.URL
	for code, want := range map[int]string{200: "failed", 404: "failed", 429: "offline", 503: "offline"} {
		status = code
		if v, e := Check("v1.0.0"); v != "" || Code(e) != want {
			t.Error(code, v, e)
		}
	}
	for code, want := range map[int]string{404: "failed", 503: "offline"} {
		status = code
		if _, e := files("v2.0.0", nil)(archive, 10); Code(e) != want {
			t.Error(code, e)
		}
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
