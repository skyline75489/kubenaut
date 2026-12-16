package kube

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

func TestCanIAllowed(t *testing.T) {
	var mu sync.Mutex
	allowedSeen := false
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		if r.Method == http.MethodPost && r.URL.Path == "/apis/authorization.k8s.io/v1/selfsubjectaccessreviews" {
			allowedSeen = true
		}
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"status":{"allowed":true,"reason":""}}`))
	}))
	defer srv.Close()

	cli := &Client{Server: srv.URL, httpClient: srv.Client()}
	allowed, reason, err := cli.CanI(context.Background(), "create", "apps", "deployments", "default", "web")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !allowed {
		t.Fatalf("expected allowed=true, got false")
	}
	if reason != "" {
		t.Fatalf("expected empty reason, got %q", reason)
	}
	if !allowedSeen {
		t.Fatalf("expected SelfSubjectAccessReview POST to be issued")
	}
}

func TestCanIDeniedWithReason(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"status":{"allowed":false,"reason":"forbidden: no RBAC permission"}}`))
	}))
	defer srv.Close()

	cli := &Client{Server: srv.URL, httpClient: srv.Client()}
	allowed, reason, err := cli.CanI(context.Background(), "delete", "", "namespaces", "prod", "prod")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if allowed {
		t.Fatalf("expected allowed=false, got true")
	}
	if reason == "" {
		t.Fatalf("expected non-empty reason")
	}
	if !strings.Contains(reason, "no RBAC permission") {
		t.Fatalf("unexpected reason: %q", reason)
	}
}

func TestCanIHTTPError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte(`{"message":"boom"}`))
	}))
	defer srv.Close()

	cli := &Client{Server: srv.URL, httpClient: srv.Client()}
	allowed, _, err := cli.CanI(context.Background(), "get", "", "pods", "default", "web")
	if err == nil {
		t.Fatalf("expected error on HTTP 500, got allowed=%v", allowed)
	}
	if allowed {
		t.Fatalf("expected allowed=false on error")
	}
}

func TestApplyYAMLDryRunSendsDryRunAll(t *testing.T) {
	var mu sync.Mutex
	var sawDryRun, sawPlain bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		if r.URL.Query().Get("dryRun") == "All" {
			sawDryRun = true
		}
		if r.URL.Query().Get("dryRun") == "" {
			sawPlain = true
		}
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"metadata":{"resourceVersion":"1"}}`))
	}))
	defer srv.Close()

	cli := &Client{Server: srv.URL, httpClient: srv.Client()}
	ctx := context.Background()

	manifest := `apiVersion: v1
kind: ConfigMap
metadata:
  name: dry-run-cm
  namespace: default
data:
  key: value
`
	if err := cli.ApplyYAMLDryRun(ctx, manifest); err != nil {
		t.Fatalf("dry-run apply failed: %v", err)
	}
	if !sawDryRun {
		t.Fatalf("expected dryRun=All query param on dry-run request")
	}

	sawDryRun = false
	sawPlain = false
	if err := cli.ApplyYAML(ctx, manifest); err != nil {
		t.Fatalf("plain apply failed: %v", err)
	}
	if !sawPlain {
		t.Fatalf("expected non-dry-run request without dryRun param")
	}
	if sawDryRun {
		t.Fatalf("dryRun=All should not be present on a non-dry-run write")
	}
}

func TestApplyYAMLDryRunRejectsInvalidYAMLWithoutRequest(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Fatalf("expected no HTTP request for invalid YAML, got %s %s", r.Method, r.URL.Path)
	}))
	defer srv.Close()

	cli := &Client{Server: srv.URL, httpClient: srv.Client()}
	err := cli.ApplyYAMLDryRun(context.Background(), "not: [valid")
	if err == nil {
		t.Fatalf("expected error for invalid YAML")
	}
	if !strings.Contains(err.Error(), "invalid YAML") {
		t.Fatalf("unexpected error: %v", err)
	}
}
