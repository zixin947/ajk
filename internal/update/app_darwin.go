package update

import (
	"context"
	"errors"
	"fmt"
	"golang.org/x/sys/unix"
	"net"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

// The first run of a new program can wait for the system to look it over.
func command(name string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	b, e := exec.CommandContext(ctx, name, args...).Output()
	return strings.TrimSpace(string(b)), e
}
func systemProxy() *url.URL {
	out, e := command("/usr/sbin/scutil", "--proxy")
	if e != nil {
		return nil
	}
	vals := map[string]string{}
	for _, line := range strings.Split(out, "\n") {
		k, v, ok := strings.Cut(strings.TrimSpace(line), " : ")
		if ok {
			vals[k] = v
		}
	}
	for _, key := range []string{"HTTPS", "SOCKS"} {
		host, port := vals[key+"Proxy"], vals[key+"Port"]
		if vals[key+"Enable"] == "1" && host != "" && port != "" {
			scheme := "http"
			if key == "SOCKS" {
				scheme = "socks5"
			}
			return &url.URL{Scheme: scheme, Host: net.JoinHostPort(host, port)}
		}
	}
	return nil
}
func Desktop(v string) *App {
	exe, e := os.Executable()
	if e != nil || !version.MatchString(v) || source.MatchString(v) || !strings.HasSuffix(exe, ".app/Contents/MacOS/ajk") {
		return nil
	}
	return &App{Path: strings.TrimSuffix(exe, "/Contents/MacOS/ajk"), Current: v}
}
func (a App) stage() string       { return filepath.Join(filepath.Dir(a.Path), ".ajk-update") }
func owned(uid, user uint32) bool { return uid == user }
func (a App) checkStage() error {
	st, e := os.Lstat(a.stage())
	if e != nil {
		return e
	}
	if !st.IsDir() || !owned(st.Sys().(*syscall.Stat_t).Uid, uint32(os.Getuid())) {
		return errors.New("unsafe staging directory")
	}
	return nil
}
func (a App) Cleanup() error {
	e := a.checkStage()
	if os.IsNotExist(e) {
		return nil
	}
	if e != nil {
		return e
	}
	return os.RemoveAll(a.stage())
}
func (a App) preflight() error {
	if !version.MatchString(a.Current) || !strings.HasSuffix(a.Path, ".app") || strings.Contains(a.Path, "/AppTranslocation/") {
		return fail("moved", errors.New("application location"))
	}
	writable := func(d string, s os.FileInfo, e error) error {
		if e != nil || !s.IsDir() || s.Mode().Perm()&0222 == 0 || unix.Access(d, unix.W_OK) != nil {
			return fail("readonly", fmt.Errorf("not writable: %s", d))
		}
		return nil
	}
	dir := filepath.Dir(a.Path)
	s, e := os.Lstat(dir)
	if e = writable(dir, s, e); e != nil {
		return e
	}
	// Every folder inside too, or the old version could not be removed afterwards.
	if e = filepath.Walk(a.Path, func(p string, s os.FileInfo, e error) error {
		if e == nil && !s.IsDir() && p != a.Path {
			return nil
		}
		return writable(p, s, e)
	}); e != nil {
		return e
	}
	for _, n := range []string{"data", ".portable"} {
		if _, e := os.Lstat(filepath.Join(a.Path, "Contents/MacOS", n)); !os.IsNotExist(e) {
			return fail("moved", errors.New("portable data"))
		}
	}
	if !identity(a.Path, a.Current) {
		return errors.New("installed version changed")
	}
	return nil
}
func plist(p, key string) (string, error) {
	return command("/usr/bin/plutil", "-extract", key, "raw", "-o", "-", filepath.Join(p, "Contents/Info.plist"))
}
func identity(p, v string) bool {
	for _, part := range []string{"", "Contents", "Contents/MacOS", "Contents/MacOS/ajk", "Contents/Info.plist"} {
		st, e := os.Lstat(filepath.Join(p, part))
		if e != nil || st.Mode()&os.ModeSymlink != 0 {
			return false
		}
	}
	id, e := plist(p, "CFBundleIdentifier")
	if e != nil || id != "io.github.zixin947.ajk" {
		return false
	}
	number, _, _ := strings.Cut(strings.TrimPrefix(v, "v"), "-")
	actual, e := plist(p, "CFBundleShortVersionString")
	return e == nil && actual == number
}
func (a App) validate(tag string) error {
	if e := a.checkStage(); e != nil {
		return e
	}
	entries, e := os.ReadDir(a.stage())
	p := filepath.Join(a.stage(), "AJK.app")
	if e != nil || len(entries) != 1 || !entries[0].IsDir() || entries[0].Name() != "AJK.app" || !identity(p, tag) {
		return fail("damaged", errors.New("unexpected application bundle"))
	}
	minimum, e := plist(p, "LSMinimumSystemVersion")
	if e != nil {
		return fail("damaged", e)
	}
	current, e := command("/usr/bin/sw_vers", "-productVersion")
	if e != nil {
		return e
	}
	if compare(minimum, current) > 0 {
		return fail("system", errors.New("macOS too old"))
	}
	if _, e = command("/usr/bin/codesign", "--verify", "--strict", "--deep", p); e != nil {
		return fail("damaged", e)
	}
	got, e := command(filepath.Join(p, "Contents/MacOS/ajk"), "version")
	if e != nil || got != tag {
		return fail("damaged", fmt.Errorf("version check: %v", e))
	}
	return nil
}
func (a App) Prepare(tag string, progress Progress) (err error) {
	if !newer(tag, a.Current) {
		return fail("damaged", errors.New("invalid upgrade"))
	}
	if err = a.preflight(); err != nil {
		return err
	}
	if err = a.Cleanup(); err != nil {
		return err
	}
	if err = os.Mkdir(a.stage(), 0700); err != nil {
		return err
	}
	defer func() {
		if err != nil {
			Code(a.Cleanup())
		}
	}()
	get := files(tag, progress)
	sums, e := get("SHA256SUMS", 64<<10)
	if e != nil {
		return e
	}
	data, e := get(archive, 200<<20)
	if e != nil {
		return e
	}
	if e = verify(sums, data); e != nil {
		return fail("damaged", e)
	}
	if e = a.checkStage(); e != nil {
		return e
	}
	// Kept inside, so whatever cuts this short leaves one folder to clear.
	f, e := os.CreateTemp(a.stage(), ".*.zip")
	if e != nil {
		return e
	}
	_, e = f.Write(data)
	ce := f.Close()
	if e != nil {
		return e
	}
	if ce != nil {
		return ce
	}
	if e = exec.Command("/usr/bin/ditto", "-x", "-k", f.Name(), a.stage()).Run(); e != nil {
		return fail("damaged", e)
	}
	if e = os.Remove(f.Name()); e != nil {
		return e
	}
	return a.validate(tag)
}
func (a App) Swap(tag string) error {
	defer func() { Code(a.Cleanup()) }()
	if !newer(tag, a.Current) {
		return errors.New("invalid upgrade")
	}
	if e := a.validate(tag); e != nil {
		return e
	}
	if e := a.preflight(); e != nil {
		return e
	}
	return unix.RenamexNp(a.Path, filepath.Join(a.stage(), "AJK.app"), unix.RENAME_SWAP)
}
func (a App) Restart() error {
	cmd := exec.Command("/bin/sh", "-c", `while kill -0 "$1" 2>/dev/null; do sleep 0.2; done; exec /usr/bin/open "$2"`, "ajk", fmt.Sprint(os.Getpid()), a.Path)
	cmd.Dir = "/"
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if e := cmd.Start(); e != nil {
		return e
	}
	return cmd.Process.Release()
}
