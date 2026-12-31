package scan

import (
	"bytes"
	"crypto/x509/pkix"
	"encoding/asn1"
	"encoding/pem"
	"io"
	"math/big"
	"os"
	"path/filepath"
	"strings"
	"time"
)

func init() { publicCertificate = macPublicCertificate }

// This exception is about the file's contents, not the issuer's trust.
// An unreadable file must still pass the existing package or copy checks.
func macPublicCertificate(path, rel string) bool {
	name := strings.ToLower(filepath.Base(path))
	if sensitiveCertificateName(name) || personalLocation(rel) {
		return false
	}
	const limit = 2 << 20
	st, err := os.Lstat(path)
	if err != nil || !availableFile(st) || st.Size() > limit {
		return false
	}
	f := openRegular(path, st)
	if f == nil {
		return false
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil || int64(len(data)) != st.Size() || bytes.Contains(bytes.ToUpper(data), []byte("PRIVATE KEY")) {
		return false
	}
	return certificateBundle(data) && (evidenceGroup{{path, st}}).unchanged()
}

// certifi includes comment lines, and grpcio prints the OpenSSL text dump
// before each PEM block. Don't let pem.Decode silently skip other data.
func certificateBundle(data []byte) bool {
	found, description := false, false
	for len(data) > 0 {
		line, rest, _ := bytes.Cut(data, []byte("\n"))
		line = bytes.TrimSuffix(line, []byte("\r"))
		switch {
		case string(line) == "-----BEGIN CERTIFICATE-----":
			const footer = "-----END CERTIFICATE-----"
			end := bytes.Index(data, []byte(footer))
			if end < 0 || bytes.Contains(data[1:end], []byte("-----BEGIN")) {
				return false
			}
			end += len(footer)
			block, tail := pem.Decode(data[:end])
			if block == nil || block.Type != "CERTIFICATE" || len(block.Headers) != 0 || len(tail) != 0 {
				return false
			}
			if !certificateDER(block.Bytes) {
				return false
			}
			found, description = true, false
			data = data[end:]
			continue
		case len(line) == 0 || line[0] == '#':
		case string(line) == "Certificate:" && bytes.HasPrefix(rest, []byte("    Data:")):
			description = true
		case description && line[0] == ' ' && !bytes.Contains(line, []byte("-----")):
		default:
			return false
		}
		data = rest
	}
	return found && !description
}

// Decode the full TBS structure without imposing a serial number policy.
// Capture extra fields that Unmarshal would otherwise silently ignore.
func certificateDER(der []byte) bool {
	var cert struct {
		TBS struct {
			Version   int `asn1:"optional,explicit,tag:0,default:0"`
			Serial    *big.Int
			Signature pkix.AlgorithmIdentifier
			Issuer    pkix.RDNSequence
			Validity  struct{ Start, End time.Time }
			Subject   pkix.RDNSequence
			PublicKey struct {
				Algorithm pkix.AlgorithmIdentifier
				Key       asn1.BitString
			}
			IssuerID   asn1.BitString   `asn1:"optional,tag:1"`
			SubjectID  asn1.BitString   `asn1:"optional,tag:2"`
			Extensions []pkix.Extension `asn1:"optional,explicit,tag:3"`
			Extra      asn1.RawValue    `asn1:"optional"`
		}
		Algorithm pkix.AlgorithmIdentifier
		Signature asn1.BitString
		Extra     asn1.RawValue `asn1:"optional"`
	}
	rest, err := asn1.Unmarshal(der, &cert)
	return err == nil && len(rest) == 0 && len(cert.Extra.FullBytes) == 0 && len(cert.TBS.Extra.FullBytes) == 0 && cert.Signature.BitLength > 0 && cert.TBS.PublicKey.Key.BitLength > 0
}
