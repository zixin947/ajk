package scan

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/asn1"
	"encoding/pem"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/zixin947/ajk/internal/testenv"
)

func TestPublicCertificate(t *testing.T) {
	normal, legacy := testenv.Certificates(t)
	cert := string(normal)
	block, _ := pem.Decode(normal)
	der := block.Bytes
	wrap := func(data []byte) string {
		return string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: data}))
	}
	rsaKey, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	pkcs8, err := x509.MarshalPKCS8PrivateKey(rsaKey)
	if err != nil {
		t.Fatal(err)
	}
	ecKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	ec, err := x509.MarshalECPrivateKey(ecKey)
	if err != nil {
		t.Fatal(err)
	}
	wrapped, err := asn1.Marshal(struct {
		TBS       asn1.RawValue
		Algorithm pkix.AlgorithmIdentifier
		Signature asn1.BitString
	}{asn1.RawValue{FullBytes: pkcs8}, pkix.AlgorithmIdentifier{Algorithm: asn1.ObjectIdentifier{1, 2, 840, 10045, 4, 3, 2}}, asn1.BitString{Bytes: []byte{1}, BitLength: 8}})
	if err != nil {
		t.Fatal(err)
	}
	var envelope asn1.RawValue
	if _, err = asn1.Unmarshal(der, &envelope); err != nil {
		t.Fatal(err)
	}
	envelope.FullBytes = nil
	envelope.Bytes = append(bytes.Clone(envelope.Bytes), asn1.NullBytes...)
	extra, err := asn1.Marshal(envelope)
	if err != nil {
		t.Fatal(err)
	}
	noise := make([]byte, 64)
	if _, err = rand.Read(noise); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		file, body string
		allow      bool
	}{
		{"dist/Demo.app/Contents/Resources/certifi/cacert.pem", "# Issuer: test\n" + cert + "\n" + cert, true},
		{"dist/Demo.app/Contents/Resources/grpc/_cython/_credentials/roots.pem", "# test\nCertificate:\n    Data:\n        Version: 3\n" + cert, true},
		{"dist/Legacy.app/Contents/Resources/grpc/_cython/_credentials/roots.pem", strings.Repeat(cert, 129) + string(legacy), true},
		{"dist/pkcs1.pem", wrap(x509.MarshalPKCS1PrivateKey(rsaKey)), false},
		{"dist/pkcs8.pem", wrap(pkcs8), false},
		{"dist/Demo.app/Contents/Resources/wrapped.pem", wrap(wrapped), false},
		{"dist/ec.pem", wrap(ec), false},
		{"dist/random.pem", wrap(noise), false},
		{"dist/trailing.pem", wrap(append(bytes.Clone(der), 0)), false},
		{"dist/extra.pem", wrap(extra), false},
		{"dist/combined.pem", string(legacy) + string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: pkcs8})), false},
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
