package helm

import (
	"bytes"
	"compress/gzip"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"helm.sh/helm/v3/pkg/chart"
	"helm.sh/helm/v3/pkg/release"
	helmtime "helm.sh/helm/v3/pkg/time"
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
	repos2, charts, err := hc.ListReposAndSearchCharts("testrepo", "redis", 50)
	if err != nil || len(repos2) != 1 || repos2[0].ChartCount != 2 || len(charts) != 1 || charts[0].Ref != "testrepo/redis" {
		t.Fatalf("unexpected ListReposAndSearchCharts results: repos=%+v charts=%+v err=%v", repos2, charts, err)
	}
	if err := hc.RemoveRepo("testrepo"); err != nil {
		t.Fatalf("RemoveRepo failed: %v", err)
	}

	diff := UnifiedDiff("rev-1", "rev-2", "replicaCount: 1\nimage: nginx:1.26\n", "replicaCount: 3\nimage: nginx:1.26\n")
	if !strings.Contains(diff, "-replicaCount: 1") || !strings.Contains(diff, "+replicaCount: 3") {
		t.Fatalf("unexpected diff output:\n%s", diff)
	}
}

func encodeTestHelmSecretData(t *testing.T, rel *release.Release, compress bool) string {
	t.Helper()
	rawJSON, err := json.Marshal(rel)
	if err != nil {
		t.Fatal(err)
	}
	payload := rawJSON
	if compress {
		var buf bytes.Buffer
		gz := gzip.NewWriter(&buf)
		if _, err := gz.Write(rawJSON); err != nil {
			t.Fatal(err)
		}
		if err := gz.Close(); err != nil {
			t.Fatal(err)
		}
		payload = buf.Bytes()
	}
	helmB64 := base64.StdEncoding.EncodeToString(payload)
	return base64.StdEncoding.EncodeToString([]byte(helmB64))
}

func TestStreamingHelmReleaseList(t *testing.T) {
	now := helmtime.Time{Time: time.Date(2026, 12, 14, 10, 0, 0, 0, time.UTC)}
	bigManifest := strings.Repeat("apiVersion: v1\nkind: ConfigMap\n---\n", 8000) // ~280 KB

	relV1 := &release.Release{
		Name:      "api-gateway",
		Namespace: "prod",
		Version:   1,
		Info:      &release.Info{Status: release.StatusFailed, Description: "Initial fail", LastDeployed: now},
		Chart:     &chart.Chart{Metadata: &chart.Metadata{Name: "gateway", Version: "1.0.0", AppVersion: "2.1.0"}},
		Manifest:  bigManifest,
	}
	relV2 := &release.Release{
		Name:      "api-gateway",
		Namespace: "prod",
		Version:   2,
		Info:      &release.Info{Status: release.StatusDeployed, Description: "Upgrade complete", LastDeployed: now},
		Chart: &chart.Chart{
			Metadata:  &chart.Metadata{Name: "gateway", Version: "1.2.0", AppVersion: "2.3.0"},
			Templates: []*chart.File{{Name: "templates/deploy.yaml", Data: []byte(bigManifest)}},
		},
		Manifest: bigManifest,
	}
	relLegacy := &release.Release{
		Name:      "redis",
		Namespace: "cache",
		Version:   3,
		Info:      &release.Info{Status: release.StatusDeployed, Description: "Install complete", LastDeployed: now},
		Chart:     &chart.Chart{Metadata: &chart.Metadata{Name: "redis", Version: "20.1.0", AppVersion: "7.4.0"}},
	}

	var sawSelector string
	apiSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sawSelector = r.URL.Query().Get("labelSelector")
		w.Header().Set("Content-Type", "application/json")
		resp := map[string]any{
			"kind":       "SecretList",
			"apiVersion": "v1",
			"items": []map[string]any{
				{
					"metadata": map[string]any{
						"name":      "sh.helm.release.v1.api-gateway.v1",
						"namespace": "prod",
						"labels":    map[string]string{"owner": "helm", "name": "api-gateway", "version": "1", "status": "failed"},
					},
					"data": map[string]string{"release": encodeTestHelmSecretData(t, relV1, true)},
				},
				{
					"metadata": map[string]any{
						"name":      "sh.helm.release.v1.api-gateway.v2",
						"namespace": "prod",
						"labels":    map[string]string{"owner": "helm", "name": "api-gateway", "version": "2", "status": "deployed"},
					},
					"data": map[string]string{"release": encodeTestHelmSecretData(t, relV2, true)},
				},
				{
					"metadata": map[string]any{
						"name":      "sh.helm.release.v1.redis.v3",
						"namespace": "cache",
						"labels":    map[string]string{"owner": "helm", "name": "redis", "version": "3", "status": "deployed"},
					},
					"data": map[string]string{"release": encodeTestHelmSecretData(t, relLegacy, false)},
				},
			},
		}
		_ = json.NewEncoder(w).Encode(resp)
	}))
	defer apiSrv.Close()

	kcPath := filepath.Join(t.TempDir(), "kubeconfig")
	kcYAML := "apiVersion: v1\nkind: Config\nclusters:\n- name: test\n  cluster:\n    server: " + apiSrv.URL + "\ncontexts:\n- name: test\n  context:\n    cluster: test\n    user: test\ncurrent-context: test\nusers:\n- name: test\n  user:\n    token: dummy\n"
	if err := os.WriteFile(kcPath, []byte(kcYAML), 0o600); err != nil {
		t.Fatal(err)
	}

	hc := NewClient(kcPath, "test")
	rels, err := hc.ListReleases("")
	if err != nil {
		t.Fatalf("ListReleases failed: %v", err)
	}
	if sawSelector != "owner=helm,status!=superseded" {
		t.Fatalf("expected server-side non-superseded labelSelector, got %q", sawSelector)
	}
	if len(rels) != 2 {
		t.Fatalf("expected 2 latest releases, got %d: %+v", len(rels), rels)
	}
	// Sorted by Namespace then Name: cache/redis, prod/api-gateway
	if rels[0].Namespace != "cache" || rels[0].Name != "redis" || rels[0].Revision != 3 || rels[0].Chart != "redis-20.1.0" {
		t.Fatalf("unexpected first release: %+v", rels[0])
	}
	if rels[1].Namespace != "prod" || rels[1].Name != "api-gateway" || rels[1].Revision != 2 || rels[1].Status != "deployed" || rels[1].Chart != "gateway-1.2.0" || rels[1].AppVersion != "2.3.0" {
		t.Fatalf("unexpected second release (expected v2 winner): %+v", rels[1])
	}
}

func TestHelmValuesFormattingDetailAndRepoUpdates(t *testing.T) {
	// 1. parseYAMLValues & encodeYAMLMap
	vals, err := parseYAMLValues("")
	if err != nil || len(vals) != 0 {
		t.Fatalf("expected empty map for blank YAML, got %v err=%v", vals, err)
	}
	vals, err = parseYAMLValues("replicaCount: 3\nimage:\n  tag: \"1.27\"\n")
	if err != nil || vals["replicaCount"] != 3 {
		t.Fatalf("parseYAMLValues failed: %v err=%v", vals, err)
	}
	if _, err := parseYAMLValues(":\n  - [unclosed"); err == nil {
		t.Fatalf("expected error on invalid YAML")
	}
	if got := encodeYAMLMap(nil); got != "{}\n" {
		t.Fatalf("expected empty map YAML '{}\\n', got %q", got)
	}
	if got := encodeYAMLMap(vals); !strings.Contains(got, "replicaCount: 3") {
		t.Fatalf("unexpected encodeYAMLMap output: %q", got)
	}

	// 2. formatReleaseSummary, FormatAges, buildReleaseDetailFromRelease
	now := helmtime.Time{Time: time.Now().Add(-2 * time.Hour)}
	rel := &release.Release{
		Name:      "web",
		Namespace: "prod",
		Version:   4,
		Info:      &release.Info{Status: release.StatusDeployed, Description: "Upgrade complete", Notes: "Visit http://web", LastDeployed: now},
		Chart: &chart.Chart{
			Metadata: &chart.Metadata{Name: "nginx", Version: "18.2.0", AppVersion: "1.27.2"},
			Values:   map[string]any{"replicaCount": 1, "service": map[string]any{"port": 80}},
		},
		Config:   map[string]any{"replicaCount": 3},
		Manifest: "apiVersion: v1\nkind: Service\nmetadata:\n  name: web\n",
	}
	item := formatReleaseSummary(rel)
	if item.Name != "web" || item.Revision != 4 || item.Chart != "nginx-18.2.0" || item.Age == "" {
		t.Fatalf("unexpected formatReleaseSummary: %+v", item)
	}
	items := FormatAges([]ReleaseItem{{Name: "web", UpdatedAt: time.Now().Add(-90 * time.Minute)}})
	if items[0].Age != "1h" {
		t.Fatalf("expected FormatAges to compute 1h, got %q", items[0].Age)
	}
	det := buildReleaseDetailFromRelease(rel)
	if det.Notes != "Visit http://web" || !strings.Contains(det.UserValuesYAML, "replicaCount: 3") ||
		!strings.Contains(det.ComputedValuesYAML, "port: 80") || !strings.Contains(det.ManifestYAML, "kind: Service") {
		t.Fatalf("unexpected buildReleaseDetailFromRelease: %+v", det)
	}

	// 3. UnifiedDiff edge cases
	if d := UnifiedDiff("a", "b", "same: 1\n", "same: 1\n"); !strings.Contains(strings.ToLower(d), "no differences") {
		t.Fatalf("expected no differences message, got %q", d)
	}
	if d := UnifiedDiff("a", "b", "", "added: true\n"); !strings.Contains(d, "+added: true") {
		t.Fatalf("expected addition diff, got %q", d)
	}

	// 4. UpdateAllRepos, SearchRepoCharts & SetContext
	repoSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/index.yaml" {
			w.Header().Set("Content-Type", "application/x-yaml")
			_, _ = w.Write([]byte("apiVersion: v1\nentries:\n  myapp:\n    - name: myapp\n      version: 1.0.0\n      appVersion: \"1.0.0\"\n      description: Demo chart\n      urls:\n        - https://example.com/myapp-1.0.0.tgz\n"))
			return
		}
		http.NotFound(w, r)
	}))
	defer repoSrv.Close()

	tmp := t.TempDir()
	hc := NewClientWithPaths("memory", filepath.Join(tmp, "repositories.yaml"), filepath.Join(tmp, "cache"))
	if err := hc.AddOrUpdateRepo("demo", repoSrv.URL); err != nil {
		t.Fatalf("AddOrUpdateRepo: %v", err)
	}
	if err := hc.UpdateAllRepos(); err != nil {
		t.Fatalf("UpdateAllRepos: %v", err)
	}
	charts, err := hc.SearchRepoCharts("demo", "myapp", 10)
	if err != nil || len(charts) != 1 || charts[0].Ref != "demo/myapp" {
		t.Fatalf("SearchRepoCharts unexpected: %+v err=%v", charts, err)
	}
	hc.SetContext("", "prod-ctx")
	if hc.kubeContext != "prod-ctx" {
		t.Fatalf("expected SetContext to update kubeContext, got %q", hc.kubeContext)
	}
}
