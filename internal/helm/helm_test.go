package helm

import (
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
)

func TestRepoManagementSearchAndDiff(t *testing.T) {
	repoSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/index.yaml" {
			w.Header().Set("Content-Type", "application/x-yaml")
			_, _ = w.Write([]byte(`apiVersion: v1
entries:
  nginx:
    - name: nginx
      version: 18.2.0
      appVersion: 1.27.2
      description: NGINX Open Source web server
      urls:
        - https://example.com/nginx-18.2.0.tgz
  redis:
    - name: redis
      version: 20.1.0
      appVersion: 7.4.0
      description: Redis in-memory data store
      urls:
        - https://example.com/redis-20.1.0.tgz
`))
			return
		}
		http.NotFound(w, r)
	}))
	defer repoSrv.Close()

	tmp := t.TempDir()
	hc := NewClientWithPaths(
		"memory",
		filepath.Join(tmp, "repositories.yaml"),
		filepath.Join(tmp, "cache"),
	)

	if err := hc.AddOrUpdateRepo("testrepo", repoSrv.URL); err != nil {
		t.Fatalf("AddOrUpdateRepo failed: %v", err)
	}
	repos, err := hc.ListRepos()
	if err != nil || len(repos) != 1 || repos[0].ChartCount != 2 {
		t.Fatalf("unexpected repos: %+v (err=%v)", repos, err)
	}
	charts, err := hc.SearchRepoCharts("testrepo", "redis", 50)
	if err != nil || len(charts) != 1 || charts[0].Ref != "testrepo/redis" {
		t.Fatalf("unexpected chart search results: %+v (err=%v)", charts, err)
	}
	if err := hc.RemoveRepo("testrepo"); err != nil {
		t.Fatalf("RemoveRepo failed: %v", err)
	}

	diff := UnifiedDiff("rev-1", "rev-2", "replicaCount: 1\nimage: nginx:1.26\n", "replicaCount: 3\nimage: nginx:1.26\n")
	if !strings.Contains(diff, "-replicaCount: 1") || !strings.Contains(diff, "+replicaCount: 3") {
		t.Fatalf("unexpected diff output:\n%s", diff)
	}
}
