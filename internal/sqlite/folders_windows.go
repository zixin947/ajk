// Package sqlite asks the databases of other programs in which folders they
// worked, with the SQLite that comes with Windows.
package sqlite

import (
	"context"
	"errors"
	"fmt"
	"math"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

const limit = 2048

// ErrFormat says that a database lacks what it was asked for.
var ErrFormat = errors.New("数据库结构不同")

var errLimit = errors.New("项目数量超过上限")

var (
	library   = windows.NewLazySystemDLL("winsqlite3.dll")
	open      = library.NewProc("sqlite3_open_v2")
	timeout   = library.NewProc("sqlite3_busy_timeout")
	interrupt = library.NewProc("sqlite3_interrupt")
	prepare   = library.NewProc("sqlite3_prepare_v2")
	step      = library.NewProc("sqlite3_step")
	text      = library.NewProc("sqlite3_column_text")
	size      = library.NewProc("sqlite3_column_bytes")
	finalize  = library.NewProc("sqlite3_finalize")
	closeDB   = library.NewProc("sqlite3_close_v2")
)

// Folders runs a query for folders, and when each was last used in seconds or
// milliseconds since 1970. A time that is not known is zero. The database and
// the files next to it stay as they are.
func Folders(ctx context.Context, path, query string) (map[string]time.Time, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, errors.New("数据库不是普通文件")
	}
	if err := library.Load(); err != nil {
		return nil, err
	}
	name := filepath.ToSlash(path)
	if !strings.HasPrefix(name, "/") {
		name = "/" + name
	}
	query = fmt.Sprintf("SELECT folder, max(used) FROM (%s) WHERE length(folder) BETWEEN 1 AND 4096 GROUP BY folder ORDER BY 2 DESC LIMIT %d", query, limit+1)
	// While its owner runs, the latest is in a log next to the database. Where
	// there is none, SQLite would make one, unless told that nothing changes.
	modes := []string{"mode=ro&immutable=1"}
	if log, err := os.Stat(path + "-wal"); err == nil && log.Size() > 0 {
		if _, err := os.Stat(path + "-shm"); err == nil {
			modes = []string{"mode=ro&readonly_shm=1", modes[0]}
		}
	}
	for _, mode := range modes {
		uri := url.URL{Scheme: "file", Path: name, RawQuery: mode}
		var found map[string]time.Time
		found, err = folders(ctx, uri.String(), query)
		if err == nil || errors.Is(err, errLimit) || errors.Is(err, ErrFormat) || ctx.Err() != nil {
			return found, err
		}
	}
	return nil, err
}

func folders(ctx context.Context, uri, query string) (map[string]time.Time, error) {
	name, err := windows.BytePtrFromString(uri)
	if err != nil {
		return nil, err
	}
	sql, err := windows.BytePtrFromString(query)
	if err != nil {
		return nil, err
	}
	var db, rows uintptr
	const readOnly, isURI = 0x1, 0x40
	code, _, _ := open.Call(uintptr(unsafe.Pointer(name)), uintptr(unsafe.Pointer(&db)), readOnly|isURI, 0)
	// There is one to close even when it could not be opened.
	defer closeDB.Call(db)
	if code != 0 {
		return nil, failed(code)
	}
	_, _, _ = timeout.Call(db, 250)
	done := make(chan struct{})
	stop := context.AfterFunc(ctx, func() {
		defer close(done)
		_, _, _ = interrupt.Call(db)
	})
	defer func() {
		if !stop() {
			<-done
		}
	}()
	if code, _, _ = prepare.Call(db, uintptr(unsafe.Pointer(sql)), ^uintptr(0), uintptr(unsafe.Pointer(&rows)), 0); code != 0 {
		return nil, failed(code)
	}
	defer finalize.Call(rows)
	found := map[string]time.Time{}
	for {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		code, _, _ := step.Call(rows)
		switch int32(code) {
		case 100:
			if len(found) == limit {
				return found, errLimit
			}
			found[column(rows, 0)] = when(column(rows, 1))
		case 101:
			return found, nil
		default:
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			return nil, failed(code)
		}
	}
}

func failed(code uintptr) error {
	if code == 1 {
		return ErrFormat
	}
	return fmt.Errorf("数据库无法读取（SQLite %d）", int32(code))
}

func column(rows, n uintptr) string {
	at, _, _ := text.Call(rows, n)
	length, _, _ := size.Call(rows, n)
	if at == 0 {
		return ""
	}
	// SQLite owns this until the next row.
	return string(unsafe.Slice(*(**byte)(unsafe.Pointer(&at)), int32(length)))
}

func when(text string) time.Time {
	n, err := strconv.ParseFloat(text, 64)
	if n > 1e11 {
		n /= 1000
	}
	if err != nil || n <= 0 || n > 1e11 {
		return time.Time{}
	}
	return time.UnixMilli(int64(math.Round(n * 1000)))
}
