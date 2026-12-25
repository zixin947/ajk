package gui

import (
	"net/http/httptest"
	"runtime"
	"strings"
	"testing"

	"github.com/zixin947/ajk/internal/testenv"
)

func TestStarPlatform(t *testing.T) {
	testenv.Home(t)
	h, a := newHandler(Options{})
	_, s := post(t, a, "/api/state", nil)
	if _, present := s["star"]; present != (runtime.GOOS == "darwin") {
		t.Fatal("unexpected star availability")
	}
	req := httptest.NewRequest("POST", "http://localhost/api/star", strings.NewReader(`{"action":"dismiss"}`))
	req.Header.Set("Origin", "https://other.invalid")
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-AJK-Token", a.token)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	if w.Code != 403 {
		t.Fatal(w.Code)
	}
	if runtime.GOOS != "darwin" {
		if code, _ := post(t, a, "/api/star", object{"action": "dismiss"}); code != 404 {
			t.Fatal(code)
		}
	}
}
