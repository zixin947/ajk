package scan

import (
	"bytes"
	"crypto/x509/pkix"
	"encoding/asn1"
	"encoding/pem"
	"io"
	"os"
	"path/filepath"
	"strings"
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

// Recognize the three fields of an X.509 Certificate without interpreting
// the TBS fields. Legacy roots can have a negative serial number.
func certificateDER(der []byte) bool {
	sequence := func(v asn1.RawValue) bool {
		return v.Class == asn1.ClassUniversal && v.Tag == asn1.TagSequence && v.IsCompound && len(v.Bytes) > 0
	}
	var cert, tbs asn1.RawValue
	rest, err := asn1.Unmarshal(der, &cert)
	if err != nil || len(rest) != 0 || !sequence(cert) {
		return false
	}
	// Decode individually: unmarshalling into a struct allows extra fields.
	rest, err = asn1.Unmarshal(cert.Bytes, &tbs)
	if err != nil || !sequence(tbs) {
		return false
	}
	var algorithm pkix.AlgorithmIdentifier
	rest, err = asn1.Unmarshal(rest, &algorithm)
	if err != nil {
		return false
	}
	var signature asn1.BitString
	rest, err = asn1.Unmarshal(rest, &signature)
	return err == nil && len(rest) == 0 && signature.BitLength > 0
}
