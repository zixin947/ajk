package testenv

import (
	"os"
	"path/filepath"
	"testing"
	"unsafe"

	"golang.org/x/sys/windows"
)

// SQLite is a database of another program, as it is while that runs.
type SQLite struct {
	t  testing.TB
	db uintptr
}

var library = windows.NewLazySystemDLL("winsqlite3.dll")

func OpenSQLite(t testing.TB, path string) *SQLite {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	name, err := windows.BytePtrFromString(path)
	if err != nil {
		t.Fatal(err)
	}
	s := &SQLite{t: t}
	// To read, write and create.
	if code, _, _ := library.NewProc("sqlite3_open_v2").Call(uintptr(unsafe.Pointer(name)), uintptr(unsafe.Pointer(&s.db)), 6, 0); code != 0 {
		t.Fatal("open", path, code)
	}
	t.Cleanup(s.Close)
	return s
}

func (s *SQLite) Exec(statements ...string) {
	s.t.Helper()
	for _, text := range statements {
		sql, err := windows.BytePtrFromString(text)
		if err != nil {
			s.t.Fatal(err)
		}
		if code, _, _ := library.NewProc("sqlite3_exec").Call(s.db, uintptr(unsafe.Pointer(sql)), 0, 0, 0); code != 0 {
			s.t.Fatal(text, code)
		}
	}
}

func (s *SQLite) Close() {
	if s.db != 0 {
		_, _, _ = library.NewProc("sqlite3_close_v2").Call(s.db)
		s.db = 0
	}
}
