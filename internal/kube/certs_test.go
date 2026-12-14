package kube

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"math/big"
	"net"
	"strings"
	"testing"
	"time"
)

func makeTestCertPEM(t *testing.T, cn string, isCA bool, notBefore, notAfter time.Time, dnsNames []string, ips []net.IP) []byte {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	tmpl := &x509.Certificate{
		SerialNumber:          big.NewInt(0x1234abcd),
		Subject:               pkix.Name{CommonName: cn, Organization: []string{"Kubenaut Test"}},
		NotBefore:             notBefore,
		NotAfter:              notAfter,
		DNSNames:              dnsNames,
		IPAddresses:           ips,
		IsCA:                  isCA,
		BasicConstraintsValid: true,
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	return pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
}

func TestParseTLSSecretCertificates(t *testing.T) {
	now := time.Date(2026, 12, 15, 12, 0, 0, 0, time.UTC)

	leafPEM := makeTestCertPEM(t, "api.example.com", false,
		now.Add(-10*24*time.Hour), now.Add(90*24*time.Hour),
		[]string{"api.example.com", "*.example.com"},
		[]net.IP{net.ParseIP("10.0.0.1")},
	)
	caPEM := makeTestCertPEM(t, "Example Root CA", true,
		now.Add(-365*24*time.Hour), now.Add(15*24*time.Hour),
		nil, nil,
	)

	payload, err := json.Marshal(map[string]any{
		"apiVersion": "v1",
		"kind":       "Secret",
		"type":       "kubernetes.io/tls",
		"metadata":   map[string]any{"name": "api-tls", "namespace": "prod"},
		"data": map[string]string{
			"tls.crt": base64.StdEncoding.EncodeToString(leafPEM),
			"ca.crt":  base64.StdEncoding.EncodeToString(caPEM),
		},
	})
	if err != nil {
		t.Fatal(err)
	}

	if got := ExtractSecretType(string(payload)); got != "kubernetes.io/tls" {
		t.Fatalf("ExtractSecretType = %q", got)
	}

	certs, err := ParseTLSSecretCertificates(string(payload), now)
	if err != nil {
		t.Fatalf("ParseTLSSecretCertificates failed: %v", err)
	}
	if len(certs) != 2 {
		t.Fatalf("expected 2 certs (tls.crt + ca.crt), got %d", len(certs))
	}

	leaf := certs[0]
	if leaf.SourceKey != "tls.crt" || leaf.Subject != "api.example.com" || leaf.Status != "Valid" || leaf.DaysRemaining != 90 {
		t.Fatalf("unexpected leaf cert: %+v", leaf)
	}
	if leaf.KeyAlgorithm != "ECDSA P-256" || !leaf.SelfSigned || leaf.IsCA {
		t.Fatalf("unexpected leaf metadata: %+v", leaf)
	}
	if len(leaf.DNSNames) != 2 || len(leaf.IPAddresses) != 1 || leaf.IPAddresses[0] != "10.0.0.1" {
		t.Fatalf("unexpected leaf SANs: dns=%v ips=%v", leaf.DNSNames, leaf.IPAddresses)
	}
	if !strings.Contains(leaf.FingerprintSHA256, ":") || leaf.SerialNumber != "1234ABCD" {
		t.Fatalf("unexpected fingerprint/serial: fp=%q serial=%q", leaf.FingerprintSHA256, leaf.SerialNumber)
	}

	ca := certs[1]
	if ca.SourceKey != "ca.crt" || !ca.IsCA || ca.Status != "Expiring Soon" || ca.DaysRemaining != 15 {
		t.Fatalf("unexpected CA cert: %+v", ca)
	}

	// Verify Expired detection
	expiredCerts, err := ParseTLSSecretCertificates(string(payload), now.Add(120*24*time.Hour))
	if err != nil || len(expiredCerts) != 2 || expiredCerts[0].Status != "Expired" || expiredCerts[0].DaysRemaining >= 0 {
		t.Fatalf("expected expired status, got %+v err=%v", expiredCerts, err)
	}
}
