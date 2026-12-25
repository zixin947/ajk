// Package check shares filesystem checks between scanning and final inspection.
package check

import (
	"errors"
	"os"
	"strings"
	"time"
)

type Fingerprint struct {
	Device, Inode uint64
	Modified      time.Time
}

func Capture(path string) (Fingerprint, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return Fingerprint{}, err
	}
	if (!info.IsDir() && !info.Mode().IsRegular()) || info.Mode()&os.ModeSymlink != 0 {
		return Fingerprint{}, errors.New("不是普通目录")
	}
	dev, ino, err := identity(path, info)
	if err != nil {
		return Fingerprint{}, err
	}
	return Fingerprint{dev, ino, info.ModTime()}, nil
}

// platformSynced knows the names sync folders have only on this system.
var platformSynced func(lower string) bool

func Synced(name string) bool {
	n := strings.ToLower(name)
	if platformSynced != nil && platformSynced(n) {
		return true
	}
	switch n {
	case "icloud", "icloud drive", "mobile documents", "cloudstorage", "onedrive", "dropbox", "google drive", "googledrive":
		return true
	}
	return strings.HasPrefix(n, "onedrive - ") || strings.HasPrefix(n, "dropbox (") || strings.HasPrefix(n, "googledrive-")
}

func Entry(name string, build bool) string {
	n := strings.ToLower(name)
	if n == ".git" {
		return "嵌套 Git 仓库"
	}
	if Synced(n) {
		return "同步盘"
	}
	if !build {
		return ""
	}
	for _, suffix := range []string{".pem", ".key", ".p12", ".pfx", ".keystore", ".jks"} {
		if strings.HasSuffix(n, suffix) {
			return "密钥或环境文件"
		}
	}
	for _, prefix := range []string{"id_rsa", "id_ed25519", "id_ecdsa", ".env.", "credentials"} {
		if strings.HasPrefix(n, prefix) {
			return "密钥或环境文件"
		}
	}
	if n == ".env" {
		return "密钥或环境文件"
	}
	return ""
}

// DependencyFile is only for direct children. Package contents commonly
// include certificates and database fixtures. Never follow a package link.
func DependencyFile(d os.DirEntry) string {
	if !d.Type().IsRegular() {
		return ""
	}
	if reason := Entry(d.Name(), true); reason != "" {
		return reason
	}
	n := strings.ToLower(d.Name())
	for _, suffix := range []string{"-wal", "-shm", "-journal"} {
		if strings.HasSuffix(n, suffix) {
			n = strings.TrimSuffix(n, suffix)
			break
		}
	}
	for _, ext := range []string{".db", ".sqlite", ".sqlite3", ".db3"} {
		if strings.HasSuffix(n, ext) {
			return "依赖目录最外层含数据库或旁文件"
		}
	}
	return ""
}
