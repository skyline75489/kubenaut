package kube

import (
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"math"
	"strings"
	"time"
)

// TLSCertInfo describes a single X.509 certificate decoded from a Kubernetes TLS Secret.
type TLSCertInfo struct {
	SourceKey         string // e.g. "tls.crt" or "ca.crt"
	ChainIndex        int    // 0 = leaf, 1+ = intermediate/root
	Subject           string
	Issuer            string
	DNSNames          []string
	IPAddresses       []string
	NotBefore         time.Time
	NotAfter          time.Time
	DaysRemaining     int
	Status            string // "Valid", "Expiring Soon", "Expired", "Not Yet Valid"
	KeyAlgorithm      string // e.g. "RSA 2048", "ECDSA P-256", "Ed25519"
	SignatureAlg      string
	SerialNumber      string
	FingerprintSHA256 string
	IsCA              bool
	SelfSigned        bool
}

// ExtractSecretType returns the top-level "type" field of a Secret JSON object, if present.
func ExtractSecretType(rawJSON string) string {
	if strings.TrimSpace(rawJSON) == "" {
		return ""
	}
	var obj struct {
		Type string `json:"type"`
	}
	if err := json.Unmarshal([]byte(rawJSON), &obj); err != nil {
		return ""
	}
	return obj.Type
}

// IsCertificateKeyName reports whether a ConfigMap/Secret key name looks like a
// PEM/X.509 certificate file (.pem, .crt, .cer, .cert).
func IsCertificateKeyName(key string) bool {
	lower := strings.ToLower(strings.TrimSpace(key))
	return strings.HasSuffix(lower, ".pem") ||
		strings.HasSuffix(lower, ".crt") ||
		strings.HasSuffix(lower, ".cer") ||
		strings.HasSuffix(lower, ".cert")
}

// ParsePEMCertificates decodes all X.509 CERTIFICATE PEM blocks in pemBytes.
// Non-certificate PEM blocks (e.g. private keys or CSRs) are skipped.
func ParsePEMCertificates(sourceKey string, pemBytes []byte, now time.Time) ([]TLSCertInfo, error) {
	if len(pemBytes) == 0 {
		return nil, nil
	}
	if now.IsZero() {
		now = time.Now()
	}
	var out []TLSCertInfo
	idx := 0
	rest := pemBytes
	for len(rest) > 0 {
		var block *pem.Block
		block, rest = pem.Decode(rest)
		if block == nil {
			break
		}
		if block.Type != "CERTIFICATE" {
			continue
		}
		cert, err := x509.ParseCertificate(block.Bytes)
		if err != nil {
			return nil, fmt.Errorf("parse %s cert #%d: %w", sourceKey, idx, err)
		}
		out = append(out, buildTLSCertInfo(sourceKey, idx, cert, now))
		idx++
	}
	return out, nil
}

// ParseTLSSecretCertificates parses all X.509 certificates stored in a Secret's
// data["tls.crt"] (and data["ca.crt"] if present). Designed to run lazily on-demand
// when inspecting a TLS Secret so List/Watch memory stays unaffected.
func ParseTLSSecretCertificates(rawJSON string, now time.Time) ([]TLSCertInfo, error) {
	if strings.TrimSpace(rawJSON) == "" {
		return nil, nil
	}
	if now.IsZero() {
		now = time.Now()
	}
	var obj struct {
		Type       string            `json:"type"`
		Data       map[string]string `json:"data"`
		StringData map[string]string `json:"stringData"`
	}
	if err := json.Unmarshal([]byte(rawJSON), &obj); err != nil {
		return nil, fmt.Errorf("parse secret JSON: %w", err)
	}

	var out []TLSCertInfo
	parseKey := func(key string) error {
		var pemBytes []byte
		if b64, ok := obj.Data[key]; ok && strings.TrimSpace(b64) != "" {
			dec, err := base64.StdEncoding.DecodeString(strings.TrimSpace(b64))
			if err != nil {
				return fmt.Errorf("decode %s: %w", key, err)
			}
			pemBytes = dec
		} else if raw, ok := obj.StringData[key]; ok && strings.TrimSpace(raw) != "" {
			pemBytes = []byte(raw)
		} else {
			return nil
		}

		certs, err := ParsePEMCertificates(key, pemBytes, now)
		if err != nil {
			return err
		}
		out = append(out, certs...)
		return nil
	}

	if err := parseKey("tls.crt"); err != nil {
		return nil, err
	}
	if err := parseKey("ca.crt"); err != nil {
		return nil, err
	}
	return out, nil
}

func buildTLSCertInfo(sourceKey string, chainIdx int, cert *x509.Certificate, now time.Time) TLSCertInfo {
	subj := cert.Subject.CommonName
	if subj == "" {
		subj = cert.Subject.String()
	}
	if subj == "" && len(cert.DNSNames) > 0 {
		subj = cert.DNSNames[0]
	}
	if subj == "" {
		subj = "(unnamed)"
	}

	issuer := cert.Issuer.CommonName
	if issuer == "" {
		issuer = cert.Issuer.String()
	}
	if issuer == "" {
		issuer = "-"
	}

	ips := make([]string, 0, len(cert.IPAddresses))
	for _, ip := range cert.IPAddresses {
		ips = append(ips, ip.String())
	}

	daysRemaining := int(math.Floor(cert.NotAfter.Sub(now).Hours() / 24.0))
	status := "Valid"
	switch {
	case now.Before(cert.NotBefore):
		status = "Not Yet Valid"
	case now.After(cert.NotAfter):
		status = "Expired"
	case daysRemaining <= 30:
		status = "Expiring Soon"
	}

	sum := sha256.Sum256(cert.Raw)
	fpParts := make([]string, len(sum))
	for i, b := range sum {
		fpParts[i] = fmt.Sprintf("%02X", b)
	}

	serial := "-"
	if cert.SerialNumber != nil {
		serial = strings.ToUpper(cert.SerialNumber.Text(16))
	}

	selfSigned := cert.Subject.String() != "" && cert.Subject.String() == cert.Issuer.String()

	return TLSCertInfo{
		SourceKey:         sourceKey,
		ChainIndex:        chainIdx,
		Subject:           subj,
		Issuer:            issuer,
		DNSNames:          append([]string(nil), cert.DNSNames...),
		IPAddresses:       ips,
		NotBefore:         cert.NotBefore.UTC(),
		NotAfter:          cert.NotAfter.UTC(),
		DaysRemaining:     daysRemaining,
		Status:            status,
		KeyAlgorithm:      describePublicKey(cert.PublicKey),
		SignatureAlg:      cert.SignatureAlgorithm.String(),
		SerialNumber:      serial,
		FingerprintSHA256: strings.Join(fpParts, ":"),
		IsCA:              cert.IsCA,
		SelfSigned:        selfSigned,
	}
}

func describePublicKey(pub any) string {
	switch k := pub.(type) {
	case *rsa.PublicKey:
		return fmt.Sprintf("RSA %d", k.N.BitLen())
	case *ecdsa.PublicKey:
		if k.Curve != nil {
			return fmt.Sprintf("ECDSA %s", k.Curve.Params().Name)
		}
		return "ECDSA"
	case ed25519.PublicKey:
		return "Ed25519"
	default:
		return fmt.Sprintf("%T", pub)
	}
}
