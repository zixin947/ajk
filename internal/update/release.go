package update

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strings"
	"time"
)

var origin = "https://github.com"

const releases = "/zixin947/ajk/releases/"
const archive = "AJK-macos.zip"

var stable = regexp.MustCompile(`^v[0-9]+\.[0-9]+\.[0-9]+$`)
var version = regexp.MustCompile(`^v[0-9]+\.[0-9]+\.[0-9]+(-[A-Za-z0-9]+([.-][A-Za-z0-9]+)*)?$`)

// What git describe says of a build from source. It is ahead of the release it
// names, so that release must not be offered as something new.
var source = regexp.MustCompile(`-([0-9]+-g[0-9a-f]+|dirty)(-dirty)?$`)

// Renaming the account or the repository makes GitHub answer under the new name.
var tagged = regexp.MustCompile(`^/[^/]+/[^/]+/releases/tag/(.+)$`)

func Notes(tag string) string { return origin + releases + "tag/" + tag }
func newer(tag, current string) bool {
	if !stable.MatchString(tag) || !version.MatchString(current) {
		return false
	}
	v, _, pre := strings.Cut(current, "-")
	c := compare(tag[1:], v[1:])
	return c > 0 || c == 0 && pre
}
func compare(a, b string) int {
	x, y := strings.Split(a, "."), strings.Split(b, ".")
	for i := 0; i < max(len(x), len(y)); i++ {
		var l, r string
		if i < len(x) {
			l = strings.TrimLeft(x[i], "0")
		}
		if i < len(y) {
			r = strings.TrimLeft(y[i], "0")
		}
		if len(l) != len(r) {
			return len(l) - len(r)
		}
		if l != r {
			return strings.Compare(l, r)
		}
	}
	return 0
}

type App struct{ Path, Current string }
type Progress func(done, total int64)
type failure struct {
	code string
	error
}

func fail(code string, e error) error { return &failure{code, e} }
func Code(e error) string {
	if e == nil {
		return ""
	}
	log.Printf("update: %v", e)
	var f *failure
	if errors.As(e, &f) {
		return f.code
	}
	return "failed"
}
func allowed(u *url.URL) bool {
	if u.User != nil {
		return false
	}
	if u.Scheme+"://"+u.Host == origin {
		return u.Scheme == "https" || u.Scheme == "http" && (net.ParseIP(u.Hostname()).IsLoopback() || u.Hostname() == "localhost")
	}
	return u.Scheme == "https" && (u.Hostname() == "github.com" || strings.HasSuffix(u.Hostname(), ".githubusercontent.com"))
}
func Check(current string) (string, error) {
	var tag string
	_, e := fetch(origin+releases+"latest", &tag, 0, nil, 30*time.Second)
	if !newer(tag, current) {
		tag = ""
	}
	return tag, e
}
func fetch(address string, tag *string, limit int64, progress Progress, idle time.Duration) ([]byte, error) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	req, e := http.NewRequestWithContext(ctx, "GET", address, nil)
	if e != nil || !allowed(req.URL) {
		return nil, errors.New("invalid release origin")
	}
	req.Header.Set("User-Agent", "")
	tr := http.DefaultTransport.(*http.Transport).Clone()
	defer tr.CloseIdleConnections()
	if os.Getenv("HTTPS_PROXY") == "" && os.Getenv("https_proxy") == "" && os.Getenv("HTTP_PROXY") == "" && os.Getenv("http_proxy") == "" {
		if proxy := systemProxy(); proxy != nil && !net.ParseIP(req.URL.Hostname()).IsLoopback() && req.URL.Hostname() != "localhost" {
			tr.Proxy = http.ProxyURL(proxy)
		}
	}
	client := http.Client{Transport: tr, CheckRedirect: func(r *http.Request, via []*http.Request) error {
		if len(via) > 8 || !allowed(r.URL) {
			return errors.New("拒绝下载重定向")
		}
		if tag != nil && r.URL.Scheme+"://"+r.URL.Host == origin {
			if m := tagged.FindStringSubmatch(r.URL.Path); m != nil {
				*tag = m[1]
				return http.ErrUseLastResponse
			}
		}
		return nil
	}}
	timer := time.AfterFunc(idle, cancel)
	defer timer.Stop()
	resp, e := client.Do(req)
	if e != nil {
		return nil, fail("offline", e)
	}
	defer resp.Body.Close()
	if tag != nil {
		if *tag != "" {
			if !stable.MatchString(*tag) {
				return nil, fmt.Errorf("unexpected release tag %q", *tag)
			}
			return nil, nil
		}
		// Without a release GitHub shows the empty list instead.
		if resp.StatusCode == 200 || resp.StatusCode == 404 {
			return nil, nil
		}
		return nil, fail("offline", fmt.Errorf("查询失败 %d", resp.StatusCode))
	}
	if resp.StatusCode == 404 {
		return nil, fmt.Errorf("发布里没有这个文件: %s", req.URL.Path)
	}
	if resp.StatusCode != 200 {
		return nil, fail("offline", fmt.Errorf("下载失败 %d", resp.StatusCode))
	}
	var out bytes.Buffer
	buf := make([]byte, 64<<10)
	for {
		n, err := resp.Body.Read(buf)
		if n > 0 {
			timer.Reset(idle)
			if int64(out.Len()+n) > limit || resp.ContentLength > limit {
				return nil, fail("damaged", errors.New("更新文件过大"))
			}
			out.Write(buf[:n])
			if progress != nil {
				progress(int64(out.Len()), max(0, resp.ContentLength))
			}
		}
		if err == io.EOF {
			return out.Bytes(), nil
		}
		if err != nil {
			return nil, fail("offline", err)
		}
	}
}
func files(tag string, p Progress) func(string, int64) ([]byte, error) {
	return func(name string, limit int64) ([]byte, error) {
		var cb Progress
		if name == archive {
			cb = p
		}
		return fetch(origin+releases+"download/"+tag+"/"+name, nil, limit, cb, 30*time.Second)
	}
}
func verify(sums, data []byte) error {
	hash, e := digest(sums, archive)
	if e != nil {
		return e
	}
	if fmt.Sprintf("%x", sha256.Sum256(data)) != hash {
		return errors.New("SHA256 校验失败")
	}
	return nil
}
