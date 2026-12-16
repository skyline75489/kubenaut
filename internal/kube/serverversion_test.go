package kube

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func newVersionTestClient(srv *httptest.Server) *Client {
	return &Client{
		Server:      srv.URL,
		httpClient:  srv.Client(),
		ContextName: "version-test",
	}
}

func TestFetchServerVersionParsesPayloads(t *testing.T) {
	cases := []struct {
		name string
		body string
		want string
	}{
		{"gitVersion wins and is trimmed", `{"major":"1","minor":"31","gitVersion":" v1.32.2 "}`, "v1.32.2"},
		{"major/minor fallback strips trailing plus", `{"major":"1","minor":"32+"}`, "v1.32"},
		{"major/minor fallback without plus", `{"major":"1","minor":"29"}`, "v1.29"},
		{"malformed payload yields empty version without error", `not-json`, ""},
		{"empty object yields empty version", `{}`, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != "/version" {
					http.NotFound(w, r)
					return
				}
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write([]byte(tc.body))
			}))
			defer srv.Close()

			got, err := newVersionTestClient(srv).fetchServerVersion(context.Background())
			if err != nil {
				t.Fatalf("fetchServerVersion returned error for %q: %v", tc.name, err)
			}
			if got != tc.want {
				t.Fatalf("fetchServerVersion = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestFetchServerVersionHTTPError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, `{"message":" forbidden"}`, http.StatusInternalServerError)
	}))
	defer srv.Close()

	got, err := newVersionTestClient(srv).fetchServerVersion(context.Background())
	if err == nil {
		t.Fatalf("expected error for /version 500 response")
	}
	if got != "" {
		t.Fatalf("expected empty version on error, got %q", got)
	}
}

// emptyListServer answers every list/discovery path with an empty List and
// routes /version to the given status + body, so FetchSnapshot can be exercised
// end-to-end without per-resource fixtures.
func emptyListServer(t *testing.T, versionStatus int, versionBody string) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/version" {
			w.WriteHeader(versionStatus)
			_, _ = w.Write([]byte(versionBody))
			return
		}
		_, _ = w.Write([]byte(`{"kind":"List","apiVersion":"v1","metadata":{"resourceVersion":"1"},"items":[]}`))
	}))
}

func TestFetchSnapshotIncludesServerVersion(t *testing.T) {
	srv := emptyListServer(t, http.StatusOK, `{"major":"1","minor":"32","gitVersion":"v1.32.2"}`)
	defer srv.Close()

	snap := newVersionTestClient(srv).FetchSnapshot(context.Background())
	if snap.ServerVersion != "v1.32.2" {
		t.Fatalf("FetchSnapshot ServerVersion = %q, want %q", snap.ServerVersion, "v1.32.2")
	}
}

func TestFetchSnapshotVersionFailureIsSilent(t *testing.T) {
	for _, status := range []int{http.StatusInternalServerError, http.StatusForbidden} {
		srv := emptyListServer(t, status, `{"message":"version probe denied"}`)
		snap := newVersionTestClient(srv).FetchSnapshot(context.Background())
		srv.Close()

		if snap.ServerVersion != "" {
			t.Fatalf("status %d: expected empty ServerVersion, got %q", status, snap.ServerVersion)
		}
		if snap.Err != "" {
			t.Fatalf("status %d: /version failure must not set Err, got %q", status, snap.Err)
		}
		if snap.PartialErr != "" {
			t.Fatalf("status %d: /version failure must not set PartialErr, got %q", status, snap.PartialErr)
		}
		for k := range snap.ResourceErrors {
			if k == "version" {
				t.Fatalf("status %d: /version failure must not add a ResourceErrors entry", status)
			}
		}
	}
}

func TestWatchHubSyncSnapshotPreservesServerVersion(t *testing.T) {
	var latest *ClusterSnapshot
	hub := NewWatchHub(nil, func(s *ClusterSnapshot) { latest = s }, nil, nil)
	hub.SyncSnapshot(ClusterSnapshot{
		ServerVersion: "v1.32.2",
		Namespaces:    []string{"All Namespaces", "default"},
	})
	if latest == nil {
		t.Fatal("expected SyncSnapshot to emit a snapshot")
	}
	if latest.ServerVersion != "v1.32.2" {
		t.Fatalf("WatchHub snapshot ServerVersion = %q, want %q", latest.ServerVersion, "v1.32.2")
	}
}
