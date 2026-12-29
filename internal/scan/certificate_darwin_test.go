package scan

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/x509"
	"encoding/pem"
	"math/big"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestPublicCertificate(t *testing.T) {
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	template := &x509.Certificate{SerialNumber: big.NewInt(1), NotBefore: time.Unix(1, 0), NotAfter: time.Unix(100, 0)}
	der, err := x509.CreateCertificate(rand.Reader, template, template, pub, priv)
	if err != nil {
		t.Fatal(err)
	}
	cert := string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}))
	for _, tc := range []struct {
		file, body string
		allow      bool
	}{
		{"dist/Demo.app/Contents/Resources/certifi/cacert.pem", "# Issuer: test\n" + cert + "\n" + cert, true},
		{"dist/Demo.app/Contents/Resources/grpc/_cython/_credentials/roots.pem", "# test\nCertificate:\n    Data:\n        Version: 3\n" + cert, true},
		{"node_modules/root.CRT", cert, true},
		{"node_modules/roots.pem", cert, true},
		{"node_modules/roots.pem", cert + "PRIVATE KEY", false},
		{"node_modules/unknown/root.pem", cert, true},
		{".venv/lib/ca.cer", cert, true},
		{"dist/cert.cer", strings.ReplaceAll(cert, "\n", "\r\n"), true},
		{"dist/cert.crt", cert + "-----BEGIN RSA PRIVATE KEY-----\n", false},
		{"dist/server.pem", "# PRIVATE KEY\n" + cert, false},
		{"dist/unknown.pem", "unknown\n" + cert, false},
		{"dist/partial.pem", cert + "-----BEGIN CERTIFICATE-----\n", false},
		{"dist/unknown.crt", "-----BEGIN CERTIFICATE-----\nYQ==\n-----END CERTIFICATE-----\n" + cert, false},
		{"dist/no-cert.cer", "# CERTIFICATE", false},
		{"dist/large.pem", cert + strings.Repeat("\n", 2<<20), false},
		{"dist/cert.key", cert, false},
		{"dist/cert.p12", cert, false},
		{"dist/cert.pfx", cert, false},
		{"dist/.env.pem", cert, false},
		{"node_modules/pkg/profiles/tls.pem", cert, false},
		{"node_modules/credentials.pem", cert, false},
	} {
		t.Run(tc.file, func(t *testing.T) {
			h := sandbox(t)
			write(t, filepath.Join(h, tc.file), tc.body)
			name, _, _ := strings.Cut(tc.file, "/")
			kind := Build
			if name != "dist" {
				kind = Dependency
			}
			if tc.file == "node_modules/roots.pem" {
				item := Item{Path: filepath.Join(h, name), Kind: kind}
				entries, err := os.ReadDir(item.Path)
				if err != nil || len(entries) != 1 {
					t.Fatal(err)
				}
				if got := item.RootFileReason(entries[0]); (got == "") != tc.allow {
					t.Fatalf("root check: allow=%v reason=%q", tc.allow, got)
				}
			}
			if got := protectionFor(t, filepath.Join(h, name), kind); (got == "") != tc.allow {
				t.Fatalf("allow=%v reason=%q", tc.allow, got)
			}
		})
	}
}
