package gui

import (
	"github.com/zixin947/ajk/internal/appdir"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestHolderReview(t *testing.T) {
	a, d, _ := cachedV(t)
	i := &a.result.Items[0]
	q := object{"scanId": a.scanID, "id": i.ID}
	for _, reason := range []string{"", "白名单", "正被占用；有修改", "占用状态未知"} {
		i.Protected = reason
		if code, _ := post(t, a, "/api/stop", q); code != 409 {
			t.Fatal(reason)
		}
	}
	i.Protected = "正被占用"
	cmd := exec.Command("/bin/sleep", "90")
	cmd.Dir = filepath.Join(d, "node_modules")
	mustV(t, cmd.Start())
	defer cmd.Process.Kill()
	code, r := post(t, a, "/api/holders", q)
	if code != 200 || len(r["holders"].([]any)) != 1 {
		t.Fatal(code, r)
	}
	h := r["holders"].([]any)[0].(map[string]any)
	if h["why"] != "self" || h["canStop"] != false {
		t.Fatal(h)
	}
	q["holders"] = r["holders"]
	if code, b := post(t, a, "/api/stop", q); code != 409 || b["code"] != "holders_changed" || b["holders"] == nil {
		t.Fatal(code, b)
	}
	mustV(t, cmd.Process.Kill())
	cmd.Wait()
	code, r = post(t, a, "/api/holders", q)
	if code != 200 || r["protected"] != "" || a.result.Items[0].DefaultSelected {
		t.Fatal(code, r)
	}
	p, _ := appdir.Resolve()
	b, e := os.ReadFile(p.LastScan())
	mustV(t, e)
	if strings.Contains(string(b), "正被占用") {
		t.Fatal("stale cache")
	}
}
func TestHolderTracked(t *testing.T) {
	a, d, _ := cachedV(t)
	i := &a.result.Items[0]
	i.Protected = "正被占用"
	repoGit(t, d, "init", "-b", "main")
	repoGit(t, d, "add", "-f", "node_modules/a/b/c")
	code, _ := post(t, a, "/api/stop", object{"scanId": a.scanID, "id": i.ID})
	if code != 409 || !strings.Contains(a.result.Items[0].Protected, "Git") {
		t.Fatal(code, a.result.Items[0].Protected)
	}
}

func TestHoldersCancelBackgroundScan(t *testing.T) {
	for _, route := range []string{"/api/holders", "/api/stop"} {
		t.Run(route, func(t *testing.T) {
			a, _, _ := cachedV(t)
			i := &a.result.Items[0]
			i.Protected = "正被占用"
			a.scan = object{"status": "running"}
			job := &operation{done: make(chan struct{})}
			job.cancel = func() {
				a.scanning = nil
				a.scan = object{"status": "idle"}
				close(job.done)
			}
			a.scanning = job
			code, r := post(t, a, route, object{"scanId": a.scanID, "id": i.ID})
			if code != 200 || r["protected"] != "" || a.scanning != nil || a.result.Items[0].DefaultSelected {
				t.Fatal(code, r)
			}
		})
	}
}
