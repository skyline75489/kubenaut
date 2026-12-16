package kube

import (
	"context"
	"encoding/base64"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/skyline75489/kubenaut/internal/crashlog"
)

func writeKubeconfig(t *testing.T, dir, content string) string {
	t.Helper()
	path := filepath.Join(dir, "config.yaml")
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatalf("write kubeconfig: %v", err)
	}
	return path
}

func TestSwitchContextTLSMaterialErrors(t *testing.T) {
	serverURL := "https://127.0.0.1:6443"
	base := func(clusterExtra, userExtra string) string {
		return "apiVersion: v1\ncurrent-context: ctx\ncontexts:\n  - name: ctx\n    context:\n      cluster: cl\n      user: usr\nclusters:\n  - name: cl\n    cluster:\n      server: " + serverURL + "\n" + clusterExtra + "users:\n  - name: usr\n    user:\n" + userExtra
	}

	t.Run("invalid CA data base64", func(t *testing.T) {
		kc := writeKubeconfig(t, t.TempDir(), base("      certificate-authority-data: \"not-base64!!!\"\n", "      token: t\n"))
		_, err := NewClient(kc)
		if err == nil || !strings.Contains(err.Error(), "certificate-authority-data") || !strings.Contains(err.Error(), "cl") {
			t.Fatalf("expected wrapped CA data error, got %v", err)
		}
	})

	t.Run("missing CA file", func(t *testing.T) {
		kc := writeKubeconfig(t, t.TempDir(), base("      certificate-authority: missing-ca.pem\n", "      token: t\n"))
		_, err := NewClient(kc)
		if err == nil || !strings.Contains(err.Error(), "certificate-authority file") || !strings.Contains(err.Error(), "missing-ca.pem") {
			t.Fatalf("expected wrapped missing CA file error, got %v", err)
		}
	})

	t.Run("invalid CA PEM", func(t *testing.T) {
		badPEM := base64.StdEncoding.EncodeToString([]byte("this is not a certificate"))
		kc := writeKubeconfig(t, t.TempDir(), base("      certificate-authority-data: "+badPEM+"\n", "      token: t\n"))
		_, err := NewClient(kc)
		if err == nil || !strings.Contains(err.Error(), "no valid PEM certificates") {
			t.Fatalf("expected invalid CA PEM error, got %v", err)
		}
	})

	t.Run("invalid client certificate data base64", func(t *testing.T) {
		kc := writeKubeconfig(t, t.TempDir(), base("      insecure-skip-tls-verify: true\n", "      client-certificate-data: \"@@@\"\n      client-key-data: \"@@@\"\n"))
		_, err := NewClient(kc)
		if err == nil || !strings.Contains(err.Error(), "client-certificate-data") || !strings.Contains(err.Error(), "usr") {
			t.Fatalf("expected wrapped client cert data error, got %v", err)
		}
	})

	t.Run("invalid client key data base64", func(t *testing.T) {
		cert := base64.StdEncoding.EncodeToString([]byte("cert"))
		kc := writeKubeconfig(t, t.TempDir(), base("      insecure-skip-tls-verify: true\n", "      client-certificate-data: "+cert+"\n      client-key-data: \"@@@\"\n"))
		_, err := NewClient(kc)
		if err == nil || !strings.Contains(err.Error(), "client-key-data") || !strings.Contains(err.Error(), "usr") {
			t.Fatalf("expected wrapped client key data error, got %v", err)
		}
	})

	t.Run("missing client certificate file", func(t *testing.T) {
		kc := writeKubeconfig(t, t.TempDir(), base("      insecure-skip-tls-verify: true\n", "      client-certificate: missing-cert.pem\n      client-key: missing-key.pem\n"))
		_, err := NewClient(kc)
		if err == nil || !strings.Contains(err.Error(), "client-certificate file") || !strings.Contains(err.Error(), "missing-cert.pem") {
			t.Fatalf("expected wrapped missing client cert file error, got %v", err)
		}
	})

	t.Run("missing client key file", func(t *testing.T) {
		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, "cert.pem"), []byte("dummy-cert"), 0o600); err != nil {
			t.Fatal(err)
		}
		kc := writeKubeconfig(t, dir, base("      insecure-skip-tls-verify: true\n", "      client-certificate: cert.pem\n      client-key: missing-key.pem\n"))
		_, err := NewClient(kc)
		if err == nil || !strings.Contains(err.Error(), "client-key file") || !strings.Contains(err.Error(), "missing-key.pem") {
			t.Fatalf("expected wrapped missing client key file error, got %v", err)
		}
	})

	t.Run("missing token file", func(t *testing.T) {
		kc := writeKubeconfig(t, t.TempDir(), base("      insecure-skip-tls-verify: true\n", "      tokenFile: missing-token.txt\n"))
		_, err := NewClient(kc)
		if err == nil || !strings.Contains(err.Error(), "token file") || !strings.Contains(err.Error(), "missing-token.txt") {
			t.Fatalf("expected wrapped missing token file error, got %v", err)
		}
	})
}

func TestFetchSnapshotPartialErrorsAggregateAndSurface(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/v1/pods":
			http.Error(w, `{"message":"pods unavailable"}`, http.StatusServiceUnavailable)
		case "/apis/apps/v1/replicasets":
			http.Error(w, `{"message":"replicasets forbidden"}`, http.StatusForbidden)
		default:
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"metadata":{"resourceVersion":"1"},"items":[]}`))
		}
	}))
	defer srv.Close()

	dir := t.TempDir()
	kc := writeKubeconfig(t, dir, "apiVersion: v1\ncurrent-context: ctx\ncontexts:\n  - name: ctx\n    context:\n      cluster: cl\nclusters:\n  - name: cl\n    cluster:\n      server: "+srv.URL+"\n")
	client, err := NewClient(kc)
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}
	snap := client.FetchSnapshot(context.Background())
	if snap.Err != "" {
		t.Fatalf("partial failure should not set fatal Err, got %q", snap.Err)
	}
	for _, want := range []string{"pods:", "replicasets:", "503", "403"} {
		if !strings.Contains(snap.PartialErr, want) {
			t.Fatalf("PartialErr missing %q: %q", want, snap.PartialErr)
		}
	}
	if snap.ResourceErrors["pods"] == "" || snap.ResourceErrors["replicasets"] == "" {
		t.Fatalf("expected per-resource errors, got %#v", snap.ResourceErrors)
	}
	if _, ok := snap.ResourceErrors["nodes"]; ok {
		t.Fatalf("healthy resource should not have an error entry: %#v", snap.ResourceErrors)
	}
}

func TestFetchSnapshotAllFailedSetsErr(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, `{"message":"down"}`, http.StatusServiceUnavailable)
	}))
	defer srv.Close()

	kc := writeKubeconfig(t, t.TempDir(), "apiVersion: v1\ncurrent-context: ctx\ncontexts:\n  - name: ctx\n    context:\n      cluster: cl\nclusters:\n  - name: cl\n    cluster:\n      server: "+srv.URL+"\n")
	client, err := NewClient(kc)
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}
	snap := client.FetchSnapshot(context.Background())
	if snap.Err == "" {
		t.Fatalf("expected fatal Err when every resource fetch fails")
	}
	for _, want := range []string{"nodes:", "pods:", "HTTP 503"} {
		if !strings.Contains(snap.Err, want) {
			t.Fatalf("Err missing %q: %q", want, snap.Err)
		}
	}
	if snap.PartialErr != "" {
		t.Fatalf("total failure should use Err, not PartialErr: %q", snap.PartialErr)
	}
}

func TestRecoverGoroutineWritesSharedCrashLog(t *testing.T) {
	path := filepath.Join(t.TempDir(), "logs", "crash.log")
	crashlog.SetPath(path)
	t.Cleanup(func() { crashlog.SetPath("") })

	func() {
		defer recoverGoroutine("kube-test-worker")
		panic("kube-worker-boom")
	}()

	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("expected kube goroutine panic in shared crash log: %v", err)
	}
	text := string(raw)
	for _, want := range []string{"Source: kube-test-worker", "kube-worker-boom", "Stack:"} {
		if !strings.Contains(text, want) {
			t.Fatalf("kube crash report missing %q:\n%s", want, text)
		}
	}
}

func TestWatchHubResourceErrorsClearOnRecovery(t *testing.T) {
	w := NewWatchHub(nil, nil, nil, nil)

	// Simulate a partial initial fetch plus a watch stream failure.
	w.SyncSnapshot(ClusterSnapshot{
		Namespaces:     []string{"All Namespaces"},
		ResourceErrors: map[string]string{"pods": "HTTP 503", "nodes": "HTTP 500"},
	})
	w.setWatchError("services", errors.New("watch services: HTTP 403"))
	w.mu.Lock()
	out, _ := w.cloneLocked(false)
	w.mu.Unlock()
	if !strings.Contains(out.PartialErr, "pods: HTTP 503") ||
		!strings.Contains(out.PartialErr, "nodes: HTTP 500") ||
		!strings.Contains(out.PartialErr, "services: watch services: HTTP 403") {
		t.Fatalf("unexpected aggregated PartialErr: %q", out.PartialErr)
	}

	// A successful watch reconnect clears that key; other failures remain.
	w.clearWatchError("pods")
	w.mu.Lock()
	out, _ = w.cloneLocked(false)
	w.mu.Unlock()
	if strings.Contains(out.PartialErr, "pods:") {
		t.Fatalf("pods error should clear after recovery: %q", out.PartialErr)
	}
	if !strings.Contains(out.PartialErr, "nodes: HTTP 500") || !strings.Contains(out.PartialErr, "services:") {
		t.Fatalf("unrelated errors should stay: %q", out.PartialErr)
	}

	// Clearing every failure yields a clean snapshot ready for a fresh status.
	w.clearWatchError("nodes")
	w.clearWatchError("services")
	w.mu.Lock()
	out, _ = w.cloneLocked(false)
	w.mu.Unlock()
	if out.PartialErr != "" || len(out.ResourceErrors) != 0 {
		t.Fatalf("expected clean snapshot after all recoveries, got partial=%q errors=%v", out.PartialErr, out.ResourceErrors)
	}
}
