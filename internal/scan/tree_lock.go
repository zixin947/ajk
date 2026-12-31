package scan

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"syscall"

	"github.com/zixin947/ajk/internal/appdir"
	"github.com/zixin947/ajk/internal/safety/check"
)

// The journal and the registration must agree on the exact lock and index.
type TreeLock struct {
	Main, Path, Meta, Reason, Index, Head, Branch string
}

func indexHash(meta string) string {
	path := filepath.Join(meta, "index")
	st, e := os.Lstat(path)
	if e != nil || !st.Mode().IsRegular() {
		return ""
	}
	f, e := os.Open(path)
	if e != nil {
		return ""
	}
	defer f.Close()
	h := sha256.New()
	if _, e = io.Copy(h, f); e != nil {
		return ""
	}
	return fmt.Sprintf("%x", h.Sum(nil))
}

func NewTreeLock(ctx context.Context, i Item) (*TreeLock, error) {
	main, meta := identity(ctx, i.Path)
	if main == "" || main != i.Project.Root {
		return nil, errors.New("工作树登记变化")
	}
	l := &TreeLock{main, i.Path, meta, "AJK-" + rand.Text(), indexHash(meta), i.Head, i.Branch}
	if l.Index == "" {
		return nil, errors.New("工作树索引不可读")
	}
	return l, nil
}
func (l *TreeLock) valid(ctx context.Context) bool {
	if l == nil || !strings.HasPrefix(l.Reason, "AJK-") || filepath.Dir(l.Meta) != filepath.Join(l.Main, ".git/worktrees") || !realDir(l.Meta) || !realDir(filepath.Join(l.Main, ".git/worktrees")) || !realDir(filepath.Join(l.Main, ".git")) || l.Index == "" || indexHash(l.Meta) != l.Index {
		return false
	}
	if absolute(l.Meta, pointer(filepath.Join(l.Meta, "gitdir"))) != filepath.Join(l.Path, ".git") || absolute(l.Meta, pointer(filepath.Join(l.Meta, "commondir"))) != filepath.Join(l.Main, ".git") {
		return false
	}
	head, e := git(ctx, l.Main, "--git-dir="+l.Meta, "rev-parse", "HEAD")
	if e != nil || head != l.Head {
		return false
	}
	branch, e := git(ctx, l.Main, "--git-dir="+l.Meta, "rev-parse", "--abbrev-ref", "HEAD")
	return e == nil && branch == l.Branch
}
func (l *TreeLock) Acquire(ctx context.Context) error {
	if !l.valid(ctx) {
		return errors.New("工作树索引或登记已变化")
	}
	_, e := git(ctx, l.Main, "worktree", "lock", "--reason", l.Reason, l.Path)
	// Git can finish writing the lock just before cancellation.
	if e != nil && pointer(filepath.Join(l.Meta, "locked")) == l.Reason {
		return errors.Join(e, errManualLock)
	}
	return e
}
func (l *TreeLock) Check(ctx context.Context, dir string) error {
	if !l.valid(ctx) || pointer(filepath.Join(l.Meta, "locked")) != l.Reason {
		return errors.New("工作树登记、锁、HEAD 或索引不匹配")
	}
	if dir != "" {
		target, ok := strings.CutPrefix(pointer(filepath.Join(dir, ".git")), "gitdir: ")
		if !ok || absolute(l.Path, target) != l.Meta {
			return errors.New("工作树指针已变化")
		}
	}
	return nil
}

// Git has no compare-and-unlock operation. Even after Check succeeds,
// another owner may replace locked before Git removes it by pathname.
var errManualLock = errors.New("请核对工作树登记和锁的归属，确认后手动解锁")

func (l *TreeLock) Release(ctx context.Context) error {
	if e := l.Check(ctx, ""); e != nil {
		return e
	}
	return errManualLock
}

// CheckRestored only observes the result of a manual unlock. Never remove a lock.
func (l *TreeLock) CheckRestored(ctx context.Context) error {
	if !l.valid(ctx) {
		return errors.New("工作树登记、锁、HEAD 或索引不匹配")
	}
	target, ok := strings.CutPrefix(pointer(filepath.Join(l.Path, ".git")), "gitdir: ")
	if !ok || absolute(l.Path, target) != l.Meta {
		return errors.New("工作树指针已变化")
	}
	name := filepath.Join(l.Meta, "locked")
	if st, err := os.Lstat(name); !os.IsNotExist(err) {
		if err != nil {
			return err
		}
		if !st.Mode().IsRegular() || pointer(name) != l.Reason {
			return errors.New("工作树登记、锁、HEAD 或索引不匹配")
		}
		return errManualLock
	}
	return nil
}

type trashReceipt struct {
	Lock           TreeLock
	Dest           string
	Folder, Parent check.Fingerprint
}

func receiptPath(meta string) string {
	p, e := appdir.Resolve()
	if e != nil {
		return ""
	}
	return filepath.Join(p.State, fmt.Sprintf("tree-%x.json", sha256.Sum256([]byte(meta))))
}
func (l *TreeLock) RememberTrash(dest string, source check.Fingerprint) error {
	fp, e := check.Capture(dest)
	if e != nil {
		return e
	}
	if fp.Device != source.Device || fp.Inode != source.Inode || fp.Inode == 0 {
		return errors.New("移入废纸篓后目录身份不一致")
	}
	parent, e := check.Capture(filepath.Dir(dest))
	if e != nil {
		return e
	}
	data, e := json.Marshal(trashReceipt{*l, dest, fp, parent})
	if e != nil {
		return e
	}
	file := receiptPath(l.Meta)
	if file == "" {
		return errors.New("无登记凭据目录")
	}
	if e = os.MkdirAll(filepath.Dir(file), 0700); e != nil {
		return e
	}
	temp, e := os.CreateTemp(filepath.Dir(file), "receipt-")
	if e != nil {
		return e
	}
	defer os.Remove(temp.Name())
	_, e = temp.Write(data)
	closeErr := temp.Close()
	if e != nil || closeErr != nil {
		return errors.Join(e, closeErr)
	}
	return os.Rename(temp.Name(), file)
}
func (l *TreeLock) ForgetTrash() { _ = os.Remove(receiptPath(l.Meta)) }
func releaseEmpty(ctx context.Context, home, main, path, meta string) {
	file := receiptPath(meta)
	data, e := os.ReadFile(file)
	var r trashReceipt
	if e != nil || json.Unmarshal(data, &r) != nil || r.Lock.Meta != meta || r.Lock.Path != path || r.Lock.Main != main || filepath.Dir(r.Dest) != filepath.Join(home, ".Trash") {
		return
	}
	if _, e = os.Lstat(path); !os.IsNotExist(e) {
		return
	}
	if !r.folderGone(os.Lstat) {
		return
	}
	if _, err := os.Lstat(filepath.Join(meta, "locked")); os.IsNotExist(err) {
		r.Lock.ForgetTrash()
	}
}

func (l *TreeLock) CheckIsolated(ctx context.Context, item Item) error {
	if e := l.Check(ctx, item.Path); e != nil {
		return e
	}
	meta, e := git(ctx, item.Path, "rev-parse", "--absolute-git-dir")
	if e != nil || meta != l.Meta {
		return errors.New("隔离工作树登记异常")
	}
	found := map[string]Item{}
	if reason := checkGit(ctx, &item, l.Main, l.Meta, found, l.Reason); reason != "" {
		return errors.New(reason)
	}
	if item.DeleteMode != GitWorktreeRemove {
		return errors.New("隔离后发现新增改动")
	}
	if reason := checkIgnoredContents(ctx, found, nil, nil); reason != "" {
		return errors.New(reason)
	}
	return l.Check(ctx, item.Path)
}

// A missing pathname says nothing about a renamed checkout. Verify the
// volume lookup itself against a known live directory before trusting ENOENT.
func (r trashReceipt) folderGone(lookup func(string) (os.FileInfo, error)) bool {
	if r.Folder.Device == 0 || r.Folder.Inode == 0 || r.Folder.Device != r.Parent.Device {
		return false
	}
	parent := filepath.Dir(r.Dest)
	info, e := os.Lstat(parent)
	if e != nil || !info.IsDir() {
		return false
	}
	vol := func(id check.Fingerprint) string { return fmt.Sprintf("/.vol/%d/%d", id.Device, id.Inode) }
	live, e := lookup(vol(r.Parent))
	if e != nil || !os.SameFile(info, live) {
		return false
	}
	_, e = lookup(vol(r.Folder))
	return errors.Is(e, syscall.ENOENT)
}
