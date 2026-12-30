package testenv

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/x509"
	"encoding/pem"
	"math/big"
	"testing"
	"time"
)

// Certificates returns two PEM fixtures differing only in the serial sign.
// These exercise file recognition, never signature validation.
func Certificates(t testing.TB) (normal, legacy []byte) {
	t.Helper()
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	template := &x509.Certificate{SerialNumber: big.NewInt(0x123456), NotBefore: time.Unix(1, 0), NotAfter: time.Unix(100, 0)}
	der, err := x509.CreateCertificate(rand.Reader, template, template, pub, priv)
	if err != nil {
		t.Fatal(err)
	}
	n := bytes.Index(der, []byte{2, 3, 0x12, 0x34, 0x56})
	if n < 0 {
		t.Fatal("serial missing from test certificate")
	}
	wrap := func() []byte { return pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}) }
	normal = wrap()
	der[n+2] |= 0x80
	return normal, wrap()
}
