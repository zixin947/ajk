package dupes

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"golang.org/x/sys/windows"

	"github.com/zixin947/ajk/internal/history"
	"github.com/zixin947/ajk/internal/leftover"
	"github.com/zixin947/ajk/internal/safety"
	"github.com/zixin947/ajk/internal/safety/check"
	"github.com/zixin947/ajk/internal/scan"
	"github.com/zixin947/ajk/internal/trash"
)

// Pick is what the user chose of a unit: "path" goes, or "keep" does.
type Pick struct {
	ID   string `json:"id"`
	Side string `json:"side"`
}

var (
	errChanged = errors.New("检查后有改动")
	errStays   = errors.New("要留下的那份变了或不在了")
	errBusy    = errors.New("要留下的那份正被占用")
	errKnown   = errors.New("要留下的那份在可清理的目录里")
	errUsed    = errors.New("现在看来可能还有用")
	errSaid    = errors.New("对话里说过要留下")
	errUnsure  = errors.New("没能重新判断它还有没有用")
)

var recycle = trash.Move

// unknown is how something went when nobody can tell.
const unknown scan.DeleteMode = "unknown"

// Destroyed says that something is gone, and nobody can count on the recycle bin
// for it: it was deleted for good, or may have been. That counts as a failure.
func Destroyed(r safety.Result) bool {
	return r.Error != "" && r.Mode == scan.Permanent || Unsure(r)
}

// Unsure says that something is gone, and nobody can tell whether the recycle bin
// has it.
func Unsure(r safety.Result) bool { return r.Error != "" && r.Mode == unknown }

func (r *Report) unit(p Pick) *Unit {
	for _, u := range r.Units {
		if u.ID == p.ID && (p.Side == "path" || p.Side == "keep" && u.Alt) {
			return u
		}
	}
	return nil
}

// Check says whether every pick is on the list, and no unit is there twice.
func (r *Report) Check(picks []Pick) error {
	seen := map[string]bool{}
	for _, p := range picks {
		if r.unit(p) == nil || seen[p.ID] {
			return errors.New("所选项不在这次检查结果里")
		}
		seen[p.ID] = true
	}
	return nil
}

// Clean moves the chosen copies to the recycle bin, one after the other. The
// caller holds clean.Lock. Nothing that was read before is trusted: both sides
// are read again, while the one that stays is held.
func (r *Report) Clean(ctx context.Context, runID string, o Options, picks []Pick, step func(u *Unit, side string, done *safety.Result)) (history.Summary, error) {
	sum := history.Summary{Trigger: "manual", RunID: runID, Time: time.Now()}
	if err := r.Check(picks); err != nil {
		return sum, err
	}
	// What nobody needed when it was listed may be in use by now, and somebody
	// may have said that a copy is to stay.
	var seen Seen
	var deaf error
	if r.again != nil {
		s, err := r.again(ctx)
		if e := ctx.Err(); e != nil {
			return sum, e
		}
		if deaf = err; err == nil {
			seen = s
		}
	}
	// Several projects may have a part in it. Each is looked at again first, and
	// what is wrong with one does not hold up the others.
	places := map[*finder]*place{}
	copies := map[*finder][]string{}
	for _, p := range picks {
		u := r.unit(p)
		if u.Why != Left && u.f.o.quick {
			path := u.Path
			if p.Side == "keep" {
				path = u.Keep
			}
			copies[u.f] = append(copies[u.f], path)
		}
	}
	for _, p := range picks {
		if u := r.unit(p); places[u.f] == nil {
			u.f.ctx = ctx
			left := slices.ContainsFunc(picks, func(p Pick) bool { o := r.unit(p); return o.f == u.f && o.Why == Left })
			places[u.f] = u.f.again(o, seen, left)
			at := places[u.f]
			if paths := copies[u.f]; len(paths) > 0 && seen != nil && !at.deaf && at.err == nil {
				at.blocked, _ = seen.CheckCopies(ctx, u.f.root, paths)
			}
		}
	}
	if err := ctx.Err(); err != nil {
		return sum, err
	}
	// Leftovers go while that is fresh. Copies are read in full, which takes long.
	picks = slices.Clone(picks)
	slices.SortStableFunc(picks, func(a, b Pick) int { return cmp.Compare(rank(r.unit(a)), rank(r.unit(b))) })
	var stays []promise
	for _, p := range picks {
		u := r.unit(p)
		path := u.Keep
		if p.Side == "keep" {
			path = u.Path
		}
		if path != "" {
			stays = append(stays, u.f.promise(path))
		}
	}
	if len(stays) > 0 {
		if err := keepPromises(o.Paths, stays); err != nil {
			return sum, err
		}
	}
	j, err := history.Start(o.Paths.HistoryFile(), runID)
	if err != nil {
		return sum, err
	}
	defer j.Close()
	for _, p := range picks {
		if err := ctx.Err(); err != nil {
			return sum, err
		}
		if o.Config, err = o.Paths.ReadConfig(); err != nil {
			return sum, err
		}
		u := r.unit(p)
		step(u, p.Side, nil)
		at := places[u.f]
		c := &cleaning{ctx: ctx, f: u.f, o: o, place: at}
		res := safety.Result{Mode: scan.Trash}
		path, stays, kind := u.Path, u.Keep, Kind
		if u.Why == Left {
			kind = KindLeft
		}
		if p.Side == "keep" {
			path, stays = u.Keep, u.Path
		}
		var n int64
		switch {
		case at.err != nil:
			err = at.err
		case deaf != nil || at.deaf: // what was not read may say that it is to stay
			err = errUnsure
		case u.Why != Left && at.blocked[path] == leftover.CopyUnknown:
			err = errUnsure
		case u.Why != Left && at.blocked[path] != 0:
			err = errUsed
		case u.Why != Left && seen != nil && wanted(seen, path, stays):
			err = errSaid
		default:
			n, err = c.try(u, p.Side == "keep")
		}
		switch {
		case err == nil:
			res.Bytes, res.TrashPath = n, "recycle-bin"
		case errors.Is(err, trash.ErrDestroyed):
			res.Bytes, res.Mode, res.Error = n, scan.Permanent, err.Error()
		case errors.Is(err, trash.ErrUnsure):
			res.Bytes, res.Mode, res.Error = n, unknown, err.Error()
		default:
			res.Error = err.Error()
		}
		c.release()
		sum.Count(res)
		// First of all: what is gone is gone, even if it cannot be noted.
		step(u, p.Side, &res)
		// Without a project: the usage of one never counted its copies, so what
		// went would pass for something that was added before.
		if err := j.Write(history.Event{Type: "item", Kind: kind, ID: u.ID, Path: path, Result: &res}); err != nil {
			return sum, fmt.Errorf("历史记录写不进去: %w", err)
		}
	}
	if err := j.Write(history.Event{Type: "run-end"}); err != nil {
		return sum, err
	}
	sum.Complete = true
	return sum, nil
}

func rank(u *Unit) int {
	if u.Why == Left {
		return 0
	}
	return 1
}

// place is what a project looks like now.
type place struct {
	err     error // nothing in it goes
	deaf    bool  // somebody may have said that something is to stay
	known   map[string]bool
	blocked map[string]leftover.CopyBlock
	base    string // where the root really is

	idle   []leftover.Leaf // what is still taken for a leftover
	unsure bool            // of the rest, nobody could tell
}

// again looks at a project once more before anything in it goes. left says that
// leftovers are to go too, which takes longer.
func (f *finder) again(o Options, seen Seen, left bool) (at *place) {
	at = &place{unsure: true}
	defer leftover.Caught(&at.err)
	if at.base, at.err = finalPath(f.root); at.err != nil {
		at.err = fmt.Errorf("读不出这个文件夹: %w", at.err)
		return at
	}
	if o.given {
		at.known = paths(o.known)
	} else if at.known, _, at.err = others(o.Home, o.Config, f.root); at.err != nil {
		return at
	}
	if seen == nil {
		return at
	}
	if at.deaf = seen.Deaf(f.root) != nil; left && !at.deaf {
		idle, _, err := f.idle(seen)
		at.idle, at.unsure = idle, err != nil
	}
	return at
}

type cleaning struct {
	*place
	ctx  context.Context
	f    *finder
	o    Options
	open []*os.File
}

func (c *cleaning) try(u *Unit, other bool) (n int64, err error) {
	defer leftover.Caught(&err)
	return c.remove(u, other)
}

func (c *cleaning) release() {
	for _, o := range c.open {
		o.Close()
	}
	c.open = nil
}

// keep reads a file that stays and holds on to it until the other copy is gone.
func (c *cleaning) keep(x *file) (string, error) {
	r := c.known[x.low]
	c.f.up(x.low, func(d string) bool { r = r || c.known[d]; return !r })
	if r {
		return "", errKnown
	}
	o, err := hold(x.path)
	if err != nil {
		if errors.Is(err, windows.ERROR_SHARING_VIOLATION) {
			return "", errBusy
		}
		return "", errStays
	}
	c.open = append(c.open, o)
	if i, err := stateOf(o); err != nil || i.links != 1 || i.size != x.size {
		return "", errStays
	}
	// A link on the way there could make it the very copy that goes.
	if p, err := finalOf(windows.Handle(o.Fd())); err != nil || !strings.EqualFold(p, c.base+strings.TrimPrefix(x.path, c.f.root)) {
		return "", errStays
	}
	h, err := sum(c.ctx, o, nil)
	if err != nil {
		return "", errStays
	}
	return h, nil
}

// contents reads every member of an archive again.
func (c *cleaning) contents(a *archive, goes bool) (map[string]string, error) {
	m, strict, err := members(c.ctx, a.f.path, func(int64) bool { return true })
	if err != nil || goes && !strict || len(m) != len(a.m) {
		return nil, errChanged
	}
	out := map[string]string{}
	for i, x := range m {
		if x.name != a.m[i].name || x.size != a.m[i].size || a.m[i].h != "" && a.m[i].h != x.h {
			return nil, errChanged
		}
		if x.size > 0 {
			out[entry(x.name)] = x.h
		}
	}
	return out, nil
}

// listing is what is in a place now. All of it has to have been there before.
// If another copy stays, nothing may be in there that this one does not have.
// Otherwise the recycle bin keeps all of it.
func (c *cleaning) listing(low string, copied bool) (map[string]state, error) {
	out := map[string]state{}
	add := func(x *file) error {
		i, err := look(x.path)
		if err != nil || i.links != 1 || i.size != x.size || copied && hidden(x.path) {
			return errChanged
		}
		out[x.low] = i
		return nil
	}
	if x := c.f.byLow[low]; x != nil {
		return out, add(x)
	}
	err := filepath.WalkDir(c.f.real[low], func(p string, d fs.DirEntry, err error) error {
		if e := c.ctx.Err(); e != nil {
			return e
		}
		l := strings.ToLower(p)
		if err != nil || c.f.real[l] != p {
			return errChanged
		}
		if d.IsDir() {
			if copied && hidden(p) {
				return errChanged
			}
			return nil
		}
		if x := c.f.byLow[l]; x != nil && d.Type().IsRegular() {
			return add(x)
		}
		return errChanged
	})
	if err == nil && len(out) != len(c.f.inDir(low)) {
		err = errChanged
	}
	return out, err
}

func (c *cleaning) allowed(low string) error {
	path := c.f.real[low]
	if kept(c.o, c.f.root, path) {
		return errors.New("白名单")
	}
	if agents(c.o.Home, path) {
		return errors.New("Agent 数据目录")
	}
	if err := (safety.Policy{Home: c.o.Home, Roots: []string{c.f.root}}).Validate(path); err != nil {
		return err
	}
	for d := filepath.Dir(path); ; d = filepath.Dir(d) {
		if _, err := os.Lstat(filepath.Join(d, ".git")); !os.IsNotExist(err) {
			names, ok := listed(c.ctx, d)
			if !ok {
				return errors.New("Git 状态未知")
			}
			if slices.ContainsFunc(names, func(n string) bool {
				return n != "" && under(low, strings.ToLower(filepath.Join(d, filepath.FromSlash(n))))
			}) {
				return errors.New("Git 跟踪文件")
			}
			break
		}
		if filepath.Dir(d) == d {
			break
		}
	}
	return nil
}

func (c *cleaning) remove(u *Unit, other bool) (int64, error) {
	goes, stays := u.low, u.keepLow
	if other {
		goes, stays = stays, goes
	}
	if err := c.allowed(goes); err != nil {
		return 0, err
	}
	before, err := c.listing(goes, u.Why != Left)
	if err != nil {
		return 0, err
	}
	for _, x := range u.markers {
		if _, err := c.keep(x); err != nil {
			return 0, err
		}
	}
	switch {
	case u.Why == Left:
		// No copy stays, so it has to be just what was judged, and be judged the
		// same now.
		if err := c.untouched(goes, before); err != nil {
			return 0, err
		}
		// Nor may anybody have used it since, if that is what it goes by.
		if !slices.ContainsFunc(c.idle, func(l leftover.Leaf) bool {
			return under(strings.ToLower(l.Path), goes) && (l.Rested || !u.Rested) && (u.Since == nil || !l.Since.After(*u.Since))
		}) {
			if c.unsure {
				return 0, errUnsure
			}
			return 0, errUsed
		}
	case u.pack == nil:
		// Each file has its twin at the same place on the other side.
		twin := map[*file]*file{}
		for _, p := range u.pairs {
			if other {
				twin[p.in] = p.out
			} else {
				twin[p.out] = p.in
			}
		}
		for _, x := range c.f.at(goes) {
			if x.empty() {
				continue
			}
			t := twin[x]
			if t == nil {
				return 0, errChanged
			}
			if err := c.same(x, t); err != nil {
				return 0, err
			}
		}
	case goes == u.pack.f.low:
		inside, err := c.contents(u.pack, true)
		if err != nil {
			return 0, err
		}
		// Where the members lie unpacked.
		at := map[string]*file{}
		if u.packGoes {
			i := 0
			for _, m := range u.pack.m {
				if m.size > 0 {
					at[entry(m.name)] = u.pairs[i].in
					i++
				}
			}
		} else {
			for _, x := range c.f.inDir(stays) {
				at[u.prefix+strings.TrimPrefix(x.low, stays+`\`)] = x
			}
		}
		for name, h := range inside {
			x := at[name]
			if x == nil {
				return 0, errStays
			}
			if got, err := c.keep(x); err != nil {
				return 0, err
			} else if got != h {
				return 0, errStays
			}
		}
	default:
		if _, err := c.keep(u.pack.f); err != nil {
			return 0, err
		}
		inside, err := c.contents(u.pack, false)
		if err != nil {
			return 0, errStays
		}
		for _, x := range c.f.inDir(goes) {
			if x.empty() {
				continue
			}
			if h, err := c.f.digest(x, 0, nil); err != nil || h != inside[u.prefix+strings.TrimPrefix(x.low, goes+`\`)] {
				return 0, errChanged
			}
		}
	}
	bytes := int64(0)
	for _, i := range before {
		bytes += i.size
	}
	path := c.f.real[goes]
	// Reading takes time. Whoever wrote something meanwhile keeps it.
	after, err := c.listing(goes, u.Why != Left)
	if err != nil {
		return 0, err
	}
	for low, i := range before {
		if after[low] != i {
			return 0, errChanged
		}
	}
	if err := c.ctx.Err(); err != nil {
		return 0, err
	}
	was, err := check.Capture(path)
	if err != nil {
		return 0, errChanged
	}
	_, err = recycle(path)
	if errors.Is(err, trash.ErrDestroyed) || errors.Is(err, trash.ErrUnsure) {
		return bytes, err
	}
	// A program may have made a new one of that name at once.
	now, e := check.Capture(path)
	still := e == nil && now.Device == was.Device && now.Inode == was.Inode
	switch {
	case still && (err == nil || errors.Is(err, trash.ErrStill)):
		return 0, trash.ErrStill
	case err == nil:
		return bytes, nil
	case !still && (e == nil || os.IsNotExist(e)): // refused, and gone all the same
		return bytes, trash.ErrUnsure
	}
	return 0, fmt.Errorf("没有移入回收站: %w", err)
}

// untouched says that no file was written since the listing, that no other rule
// has taken the place over meanwhile, and that no link leads there.
func (c *cleaning) untouched(low string, now map[string]state) error {
	path := c.f.real[low]
	if p, err := finalPath(path); err != nil || !strings.EqualFold(p, c.base+strings.TrimPrefix(path, c.f.root)) {
		return errChanged
	}
	r := c.known[low]
	c.f.up(low, func(d string) bool { r = r || c.known[d]; return !r })
	for k := range c.known {
		r = r || under(low, k)
	}
	if r {
		return errors.New("已在普通清理列表里")
	}
	for l := range now {
		x := c.f.byLow[l]
		if i, err := os.Lstat(x.path); err != nil || i.ModTime().UnixNano() != x.mod {
			return errChanged
		}
	}
	return nil
}

func (c *cleaning) same(x, t *file) error {
	stay, err := c.keep(t)
	if err != nil {
		return err
	}
	if h, err := c.f.digest(x, 0, nil); err != nil || h != stay {
		return errChanged
	}
	return nil
}
