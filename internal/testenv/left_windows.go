package testenv

import (
	"encoding/json"
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

// Left makes a project in which an agent worked two days ago. It downloaded
// temp\sdk.zip and never used it again, and handed over 成片\a.mp4. home is
// where the agent keeps its sessions.
func Left(t testing.TB, home string) (root string) {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	root = filepath.Join(root, "film")
	at := time.Now().Add(-48 * time.Hour)
	for name, size := range map[string]int64{`temp\sdk.zip`: 40e6, `成片\a.mp4`: 30e6} {
		Aged(t, filepath.Join(root, name), size, at.Add(10*time.Second))
	}
	talk(t, home, root, at, "curl -L https://example.com/sdk.zip -o temp/sdk.zip")
	return root
}

// Takes makes a project in which an agent recorded two takes nine days ago, and
// made a film of them.
func Takes(t testing.TB, home string) (root string) {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	root = filepath.Join(root, "film")
	at := time.Now().Add(-9 * 24 * time.Hour)
	for i, name := range []string{`temp\takes\1.mp4`, `temp\takes\2.mp4`, `成片\a.mp4`} {
		Aged(t, filepath.Join(root, name), int64(30+i)*1e6, at.Add(time.Duration(5+i)*time.Second))
	}
	talk(t, home, root, at, "ffmpeg -f gdigrab -i desktop temp/takes/1.mp4; ffmpeg -f gdigrab -i desktop temp/takes/2.mp4; ffmpeg -f concat -i list.txt 成片/a.mp4")
	return root
}

// talk writes down how an agent was asked for a film, ran a command and told
// where the film is.
func talk(t testing.TB, home, root string, at time.Time, command string) {
	t.Helper()
	var lines []byte
	say := func(after time.Duration, kind string, message any) {
		b, _ := json.Marshal(map[string]any{"type": kind, "cwd": root, "sessionId": "s1", "timestamp": at.Add(after).UTC().Format(time.RFC3339Nano), "message": message})
		lines = append(append(lines, b...), '\n')
	}
	say(0, "user", map[string]any{"role": "user", "content": "做一个片头"})
	say(time.Second, "assistant", map[string]any{"role": "assistant", "stop_reason": "tool_use", "content": []any{map[string]any{"type": "tool_use", "id": "c1", "name": "Bash", "input": map[string]any{"command": command}}}})
	say(20*time.Second, "user", map[string]any{"role": "user", "content": []any{map[string]any{"type": "tool_result", "tool_use_id": "c1"}}})
	say(25*time.Second, "assistant", map[string]any{"role": "assistant", "stop_reason": "end_turn", "content": []any{map[string]any{"type": "text", "text": `成片在 成片\a.mp4。`}}})
	p := filepath.Join(home, ".claude", "projects", "film", "00000000-0000-4000-8000-000000000001.jsonl")
	if err := os.MkdirAll(filepath.Dir(p), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, lines, 0600); err != nil {
		t.Fatal(err)
	}
}

// Aged makes a file that came to its place at a given time, as did the folders
// that were not there yet.
func Aged(t testing.TB, path string, size int64, at time.Time) {
	t.Helper()
	made := []string{path}
	for dir := filepath.Dir(path); ; dir = filepath.Dir(dir) {
		if _, err := os.Lstat(dir); err == nil {
			break
		}
		made = append(made, dir)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	f, err := os.Create(path)
	if err == nil {
		err = f.Truncate(size)
	}
	if e := f.Close(); err != nil || e != nil {
		t.Fatal(err, e)
	}
	when := syscall.NsecToFiletime(at.UnixNano())
	for _, p := range made {
		name, err := syscall.UTF16PtrFromString(p)
		if err != nil {
			t.Fatal(err)
		}
		h, err := syscall.CreateFile(name, syscall.FILE_WRITE_ATTRIBUTES, syscall.FILE_SHARE_READ|syscall.FILE_SHARE_WRITE, nil, syscall.OPEN_EXISTING, syscall.FILE_FLAG_BACKUP_SEMANTICS, 0)
		if err != nil {
			t.Fatal(err)
		}
		err = syscall.SetFileTime(h, &when, &when, &when)
		if e := syscall.CloseHandle(h); err != nil || e != nil {
			t.Fatal(err, e)
		}
	}
}
