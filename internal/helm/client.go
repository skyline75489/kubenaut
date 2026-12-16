package helm

import (
	"bufio"
	"bytes"
	"compress/gzip"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"gopkg.in/yaml.v3"
	"helm.sh/helm/v3/pkg/action"
	"helm.sh/helm/v3/pkg/chart"
	"helm.sh/helm/v3/pkg/chart/loader"
	"helm.sh/helm/v3/pkg/chartutil"
	"helm.sh/helm/v3/pkg/cli"
	"helm.sh/helm/v3/pkg/registry"
	"helm.sh/helm/v3/pkg/release"
	"helm.sh/helm/v3/pkg/storage/driver"
	"k8s.io/cli-runtime/pkg/genericclioptions"
	"k8s.io/client-go/rest"
)

type Client struct {
	mu             sync.RWMutex
	kubeconfigPath string
	kubeContext    string
	helmDriver     string
	repoConfigPath string
	repoCacheDir   string
	restConfigFn   func() (*rest.Config, error)

	restMu      sync.Mutex
	restKey     string
	restBaseURL string
	restHTTP    *http.Client
}

func NewClient(kubeconfigPath, kubeContext string) *Client {
	settings := cli.New()
	driverName := os.Getenv("HELM_DRIVER")
	if driverName == "" {
		driverName = "secret"
	}
	return &Client{
		kubeconfigPath: kubeconfigPath,
		kubeContext:    kubeContext,
		helmDriver:     driverName,
		repoConfigPath: settings.RepositoryConfig,
		repoCacheDir:   settings.RepositoryCache,
	}
}

func NewClientWithPaths(helmDriver, repoConfigPath, repoCacheDir string) *Client {
	return &Client{
		helmDriver:     helmDriver,
		repoConfigPath: repoConfigPath,
		repoCacheDir:   repoCacheDir,
	}
}

func (h *Client) SetContext(kubeconfigPath, kubeContext string) {
	h.mu.Lock()
	if kubeconfigPath != "" {
		h.kubeconfigPath = kubeconfigPath
	}
	h.kubeContext = kubeContext
	h.mu.Unlock()

	h.restMu.Lock()
	if h.restHTTP != nil {
		h.restHTTP.CloseIdleConnections()
	}
	h.restHTTP = nil
	h.restBaseURL = ""
	h.restKey = ""
	h.restMu.Unlock()
}

// SetRestConfigProvider lets callers share a Kubernetes *rest.Config builder
// (e.g. kube.Client.RestConfig) so Helm reuses the same auth/exec-plugin cache
// and Windows CREATE_NO_WINDOW behavior without coupling internal/helm to internal/kube.
func (h *Client) SetRestConfigProvider(fn func() (*rest.Config, error)) {
	h.mu.Lock()
	h.restConfigFn = fn
	h.mu.Unlock()

	h.restMu.Lock()
	if h.restHTTP != nil {
		h.restHTTP.CloseIdleConnections()
	}
	h.restHTTP = nil
	h.restBaseURL = ""
	h.restKey = ""
	h.restMu.Unlock()
}

type overrideRESTClientGetter struct {
	genericclioptions.RESTClientGetter
	fn func() (*rest.Config, error)
}

func (g overrideRESTClientGetter) ToRESTConfig() (*rest.Config, error) {
	if g.fn != nil {
		return g.fn()
	}
	return g.RESTClientGetter.ToRESTConfig()
}

func (h *Client) kubeHTTPClient() (string, *http.Client, error) {
	h.mu.RLock()
	key := h.kubeconfigPath + "\x00" + h.kubeContext
	rcFn := h.restConfigFn
	h.mu.RUnlock()

	h.restMu.Lock()
	defer h.restMu.Unlock()
	if h.restHTTP != nil && h.restKey == key {
		return h.restBaseURL, h.restHTTP, nil
	}

	var (
		restCfg *rest.Config
		err     error
	)
	if rcFn != nil {
		restCfg, err = rcFn()
	} else {
		settings := h.newSettings("")
		restCfg, err = settings.RESTClientGetter().ToRESTConfig()
	}
	if err != nil {
		return "", nil, err
	}
	restCfg = rest.CopyConfig(restCfg)
	restCfg.Timeout = 30 * time.Second
	hc, err := rest.HTTPClientFor(restCfg)
	if err != nil {
		return "", nil, err
	}
	host := strings.TrimSpace(restCfg.Host)
	if host == "" {
		return "", nil, fmt.Errorf("empty Kubernetes server host")
	}
	if !strings.Contains(host, "://") {
		host = "https://" + host
	}
	baseURL := strings.TrimRight(host, "/") + strings.TrimRight(restCfg.APIPath, "/")

	if h.restHTTP != nil {
		h.restHTTP.CloseIdleConnections()
	}
	h.restKey = key
	h.restBaseURL = baseURL
	h.restHTTP = hc
	return baseURL, hc, nil
}

func (h *Client) newSettings(namespace string) *cli.EnvSettings {
	h.mu.RLock()
	kc := h.kubeconfigPath
	kctx := h.kubeContext
	repoCfg := h.repoConfigPath
	repoCache := h.repoCacheDir
	h.mu.RUnlock()

	settings := cli.New()
	if kc != "" {
		settings.KubeConfig = kc
	}
	if kctx != "" {
		settings.KubeContext = kctx
	}
	if repoCfg != "" {
		settings.RepositoryConfig = repoCfg
	}
	if repoCache != "" {
		settings.RepositoryCache = repoCache
	}
	if namespace != "" {
		settings.SetNamespace(namespace)
	}
	return settings
}

func (h *Client) newActionConfig(namespace string) (*action.Configuration, *cli.EnvSettings, error) {
	settings := h.newSettings(namespace)
	cfg := new(action.Configuration)
	h.mu.RLock()
	drv := h.helmDriver
	rcFn := h.restConfigFn
	h.mu.RUnlock()

	getter := settings.RESTClientGetter()
	if rcFn != nil {
		getter = overrideRESTClientGetter{RESTClientGetter: getter, fn: rcFn}
	}
	if err := cfg.Init(getter, namespace, drv, func(string, ...interface{}) {}); err != nil {
		return nil, settings, err
	}
	if regClient, err := registry.NewClient(
		registry.ClientOptWriter(io.Discard),
		registry.ClientOptCredentialsFile(settings.RegistryConfig),
	); err == nil {
		cfg.RegistryClient = regClient
	}
	return cfg, settings, nil
}

func formatAge(t time.Time) string {
	if t.IsZero() {
		return "-"
	}
	d := time.Since(t)
	if d < 0 {
		d = 0
	}
	switch {
	case d < time.Minute:
		return fmt.Sprintf("%ds", int(d.Seconds()))
	case d < time.Hour:
		return fmt.Sprintf("%dm", int(d.Minutes()))
	case d < 48*time.Hour:
		return fmt.Sprintf("%dh", int(d.Hours()))
	default:
		return fmt.Sprintf("%dd", int(d.Hours()/24))
	}
}

func formatReleaseSummary(r *release.Release) ReleaseItem {
	var status, desc, updatedStr string
	var updatedAt time.Time
	if r.Info != nil {
		status = r.Info.Status.String()
		desc = r.Info.Description
		if !r.Info.LastDeployed.IsZero() {
			updatedAt = r.Info.LastDeployed.Time
			updatedStr = updatedAt.Local().Format("2006-01-02 15:04:05")
		}
	}
	var chartName, chartVer, appVer, chartFull string
	if r.Chart != nil && r.Chart.Metadata != nil {
		chartName = r.Chart.Metadata.Name
		chartVer = r.Chart.Metadata.Version
		appVer = r.Chart.Metadata.AppVersion
		if chartVer != "" {
			chartFull = chartName + "-" + chartVer
		} else {
			chartFull = chartName
		}
	}
	return ReleaseItem{
		Name:         r.Name,
		Namespace:    r.Namespace,
		Revision:     r.Version,
		Status:       status,
		Chart:        chartFull,
		ChartName:    chartName,
		ChartVersion: chartVer,
		AppVersion:   appVer,
		Description:  desc,
		UpdatedAt:    updatedAt,
		Updated:      updatedStr,
		Age:          formatAge(updatedAt),
	}
}

func FormatAges(items []ReleaseItem) []ReleaseItem {
	out := append([]ReleaseItem(nil), items...)
	for i := range out {
		out[i].Age = formatAge(out[i].UpdatedAt)
	}
	return out
}

type jsonDiscard struct{}

func (*jsonDiscard) UnmarshalJSON([]byte) error { return nil }

type releaseSummaryPayload struct {
	Name      string `json:"name"`
	Namespace string `json:"namespace"`
	Version   int    `json:"version"`
	Info      *struct {
		Status       string    `json:"status"`
		Description  string    `json:"description"`
		LastDeployed time.Time `json:"last_deployed"`
	} `json:"info"`
	Chart *struct {
		Metadata *struct {
			Name       string `json:"name"`
			Version    string `json:"version"`
			AppVersion string `json:"appVersion"`
		} `json:"metadata"`
	} `json:"chart"`
}

func formatSummaryPayload(p *releaseSummaryPayload, fallbackNS string) ReleaseItem {
	ns := p.Namespace
	if ns == "" {
		ns = fallbackNS
	}
	var status, desc, updatedStr string
	var updatedAt time.Time
	if p.Info != nil {
		status = p.Info.Status
		desc = p.Info.Description
		if !p.Info.LastDeployed.IsZero() {
			updatedAt = p.Info.LastDeployed
			updatedStr = updatedAt.Local().Format("2006-01-02 15:04:05")
		}
	}
	var chartName, chartVer, appVer, chartFull string
	if p.Chart != nil && p.Chart.Metadata != nil {
		chartName = p.Chart.Metadata.Name
		chartVer = p.Chart.Metadata.Version
		appVer = p.Chart.Metadata.AppVersion
		if chartVer != "" {
			chartFull = chartName + "-" + chartVer
		} else {
			chartFull = chartName
		}
	}
	return ReleaseItem{
		Name:         p.Name,
		Namespace:    ns,
		Revision:     p.Version,
		Status:       status,
		Chart:        chartFull,
		ChartName:    chartName,
		ChartVersion: chartVer,
		AppVersion:   appVer,
		Description:  desc,
		UpdatedAt:    updatedAt,
		Updated:      updatedStr,
		Age:          formatAge(updatedAt),
	}
}

// listReleasesStreaming streams non-superseded Helm release Secrets or ConfigMaps
// directly from the Kubernetes API, reusing a single gzip.Reader and decoding only
// the 9 summary metadata fields (skipping manifests, templates, chart files, and
// values). This avoids Helm action.List's 200+ MB allocation spike on clusters
// with many releases and historical revisions.
func (h *Client) listReleasesStreaming(ns string) ([]ReleaseItem, bool, error) {
	h.mu.RLock()
	drv := strings.ToLower(strings.TrimSpace(h.helmDriver))
	h.mu.RUnlock()

	isSecret := drv == "" || drv == "secret" || drv == "secrets"
	isConfigMap := drv == "configmap" || drv == "configmaps"
	if !isSecret && !isConfigMap {
		return nil, false, nil
	}

	baseURL, hc, err := h.kubeHTTPClient()
	if err != nil {
		return nil, false, nil
	}

	plural := "secrets"
	if isConfigMap {
		plural = "configmaps"
	}
	q := url.Values{}
	q.Set("labelSelector", "owner=helm,status!=superseded")
	var reqURL string
	if ns != "" {
		reqURL = fmt.Sprintf("%s/api/v1/namespaces/%s/%s?%s", baseURL, url.PathEscape(ns), plural, q.Encode())
	} else {
		reqURL = fmt.Sprintf("%s/api/v1/%s?%s", baseURL, plural, q.Encode())
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, reqURL, nil)
	if err != nil {
		return nil, false, nil
	}
	req.Header.Set("Accept", "application/json")

	resp, err := hc.Do(req)
	if err != nil {
		return nil, true, err
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 400 {
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return nil, true, fmt.Errorf("HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(b)))
	}

	dec := json.NewDecoder(bufio.NewReaderSize(resp.Body, 32*1024))
	tok, err := dec.Token()
	if err != nil {
		return nil, true, err
	}
	if delim, ok := tok.(json.Delim); !ok || delim != '{' {
		return nil, false, nil
	}

	type relKey struct {
		ns   string
		name string
	}
	latest := make(map[relKey]ReleaseItem, 32)
	br := bufio.NewReaderSize(strings.NewReader(""), 4096)
	var gz *gzip.Reader

	decodeOneRelease := func(rawData, itemNS string, hintVer int) (ReleaseItem, bool) {
		if rawData == "" {
			return ReleaseItem{}, false
		}
		var r io.Reader = strings.NewReader(rawData)
		if isSecret {
			r = base64.NewDecoder(base64.StdEncoding, r)
		}
		r = base64.NewDecoder(base64.StdEncoding, r)
		br.Reset(r)

		var payloadReader io.Reader = br
		if hdr, _ := br.Peek(3); len(hdr) == 3 && hdr[0] == 0x1f && hdr[1] == 0x8b && hdr[2] == 0x08 {
			if gz == nil {
				var gerr error
				gz, gerr = gzip.NewReader(br)
				if gerr != nil {
					return ReleaseItem{}, false
				}
			} else if gerr := gz.Reset(br); gerr != nil {
				return ReleaseItem{}, false
			}
			payloadReader = gz
		}

		rdec := json.NewDecoder(payloadReader)
		openTok, err := rdec.Token()
		if err != nil {
			return ReleaseItem{}, false
		}
		if d, ok := openTok.(json.Delim); !ok || d != '{' {
			return ReleaseItem{}, false
		}

		var p releaseSummaryPayload
		p.Version = hintVer
		var gotName, gotInfo, gotChartMeta bool

	fieldLoop:
		for rdec.More() {
			kt, err := rdec.Token()
			if err != nil {
				break
			}
			k, _ := kt.(string)
			switch k {
			case "name":
				if rdec.Decode(&p.Name) != nil {
					return ReleaseItem{}, false
				}
				gotName = p.Name != ""
			case "namespace":
				if rdec.Decode(&p.Namespace) != nil {
					return ReleaseItem{}, false
				}
			case "version":
				var v int
				if rdec.Decode(&v) == nil && v > 0 {
					p.Version = v
				}
			case "info":
				if rdec.Decode(&p.Info) != nil {
					return ReleaseItem{}, false
				}
				gotInfo = true
			case "chart":
				ctok, err := rdec.Token()
				if err != nil {
					return ReleaseItem{}, false
				}
				if ctok == nil {
					gotChartMeta = true
				} else if cd, ok := ctok.(json.Delim); ok && cd == '{' {
					earlyStop := false
					for rdec.More() {
						ckt, err := rdec.Token()
						if err != nil {
							break
						}
						ck, _ := ckt.(string)
						if ck == "metadata" {
							p.Chart = &struct {
								Metadata *struct {
									Name       string `json:"name"`
									Version    string `json:"version"`
									AppVersion string `json:"appVersion"`
								} `json:"metadata"`
							}{}
							if rdec.Decode(&p.Chart.Metadata) != nil {
								return ReleaseItem{}, false
							}
							gotChartMeta = true
							// In Helm's Release JSON, "name", "info", and "chart.metadata"
							// precede all large fields ("templates", "values", "files",
							// "config", "manifest", "hooks"). Stop immediately once summary
							// metadata and version are known so we never gunzip or buffer
							// megabytes of templates and rendered manifests.
							if gotName && gotInfo && p.Version > 0 {
								earlyStop = true
								break
							}
						} else {
							var skip jsonDiscard
							if rdec.Decode(&skip) != nil {
								break
							}
						}
					}
					if earlyStop {
						return formatSummaryPayload(&p, itemNS), true
					}
					if _, err := rdec.Token(); err != nil {
						return ReleaseItem{}, false
					}
				}
			default:
				var skip jsonDiscard
				if rdec.Decode(&skip) != nil {
					break fieldLoop
				}
			}
			if gotName && gotInfo && gotChartMeta && p.Version > 0 {
				break
			}
		}

		if p.Name == "" {
			return ReleaseItem{}, false
		}
		return formatSummaryPayload(&p, itemNS), true
	}

	for dec.More() {
		kt, err := dec.Token()
		if err != nil {
			return nil, true, err
		}
		key, _ := kt.(string)
		if key != "items" {
			var skip jsonDiscard
			if err := dec.Decode(&skip); err != nil {
				return nil, true, err
			}
			continue
		}
		arrTok, err := dec.Token()
		if err != nil {
			return nil, true, err
		}
		if arrTok == nil {
			continue
		}
		if delim, ok := arrTok.(json.Delim); !ok || delim != '[' {
			return nil, false, nil
		}
		for dec.More() {
			var obj struct {
				Metadata struct {
					Name      string            `json:"name"`
					Namespace string            `json:"namespace"`
					Labels    map[string]string `json:"labels"`
				} `json:"metadata"`
				Data struct {
					Release string `json:"release"`
				} `json:"data"`
			}
			if err := dec.Decode(&obj); err != nil {
				if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
					return nil, true, err
				}
				var syn *json.SyntaxError
				if errors.As(err, &syn) {
					return nil, true, err
				}
				continue
			}
			hintVer, _ := strconv.Atoi(obj.Metadata.Labels["version"]) // absent/non-numeric label just skips the hint
			if hintVer <= 0 {
				if i := strings.LastIndex(obj.Metadata.Name, ".v"); i >= 0 {
					if parsed, err := strconv.Atoi(obj.Metadata.Name[i+2:]); err == nil {
						hintVer = parsed
					}
				}
			}
			if relName := obj.Metadata.Labels["name"]; relName != "" && hintVer > 0 {
				if prev, exists := latest[relKey{ns: obj.Metadata.Namespace, name: relName}]; exists && prev.Revision >= hintVer {
					continue
				}
			}
			if item, ok := decodeOneRelease(obj.Data.Release, obj.Metadata.Namespace, hintVer); ok {
				rk := relKey{ns: item.Namespace, name: item.Name}
				if prev, exists := latest[rk]; !exists || item.Revision > prev.Revision {
					latest[rk] = item
				}
			}
		}
		if _, err := dec.Token(); err != nil {
			return nil, true, err
		}
	}

	out := make([]ReleaseItem, 0, len(latest))
	for _, it := range latest {
		out = append(out, it)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Namespace != out[j].Namespace {
			return out[i].Namespace < out[j].Namespace
		}
		return out[i].Name < out[j].Name
	})
	return out, true, nil
}

func (h *Client) ListReleases(namespace string) ([]ReleaseItem, error) {
	ns := namespace
	allNS := false
	if ns == "" || ns == "All Namespaces" {
		ns = ""
		allNS = true
	}

	if items, handled, err := h.listReleasesStreaming(ns); handled {
		return items, err
	}

	cfg, _, err := h.newActionConfig(ns)
	if err != nil {
		return nil, err
	}
	listAct := action.NewList(cfg)
	listAct.All = true
	listAct.AllNamespaces = allNS
	listAct.StateMask = action.ListAll

	rels, err := listAct.Run()
	if err != nil {
		return nil, err
	}
	out := make([]ReleaseItem, 0, len(rels))
	for _, r := range rels {
		if r == nil {
			continue
		}
		out = append(out, formatReleaseSummary(r))
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Namespace != out[j].Namespace {
			return out[i].Namespace < out[j].Namespace
		}
		return out[i].Name < out[j].Name
	})
	return out, nil
}

func encodeYAMLMap(m map[string]interface{}) string {
	if len(m) == 0 {
		return "{}\n"
	}
	var buf bytes.Buffer
	enc := yaml.NewEncoder(&buf)
	enc.SetIndent(2)
	if err := enc.Encode(m); err != nil {
		return fmt.Sprintf("# error encoding YAML: %v\n", err)
	}
	// Encoder.Close only releases state for this in-memory buffer; the YAML
	// document has already been flushed into buf by Encode.
	_ = enc.Close()
	return buf.String()
}

func parseYAMLValues(raw string) (map[string]interface{}, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || trimmed == "{}" {
		return map[string]interface{}{}, nil
	}
	vals := map[string]interface{}{}
	if err := yaml.Unmarshal([]byte(raw), &vals); err != nil {
		return nil, fmt.Errorf("parse values YAML: %w", err)
	}
	if vals == nil {
		vals = map[string]interface{}{}
	}
	return vals, nil
}

func buildReleaseDetailFromRelease(rel *release.Release) *ReleaseDetail {
	userVals := encodeYAMLMap(rel.Config)
	computedVals := userVals
	if rel.Chart != nil {
		if merged, err := chartutil.CoalesceValues(rel.Chart, rel.Config); err == nil {
			computedVals = encodeYAMLMap(merged.AsMap())
		}
	}

	var hooksBuf strings.Builder
	for _, hk := range rel.Hooks {
		if hk == nil || strings.TrimSpace(hk.Manifest) == "" {
			continue
		}
		hooksBuf.WriteString("---\n# Source: " + hk.Path + "\n")
		hooksBuf.WriteString(strings.TrimSpace(hk.Manifest) + "\n")
	}

	sum := formatReleaseSummary(rel)
	var notes string
	if rel.Info != nil {
		notes = rel.Info.Notes
	}

	return &ReleaseDetail{
		Name:               rel.Name,
		Namespace:          rel.Namespace,
		Revision:           rel.Version,
		Status:             sum.Status,
		Description:        sum.Description,
		ChartName:          sum.ChartName,
		ChartVersion:       sum.ChartVersion,
		AppVersion:         sum.AppVersion,
		Updated:            sum.Updated,
		Notes:              notes,
		UserValuesYAML:     userVals,
		ComputedValuesYAML: computedVals,
		ManifestYAML:       rel.Manifest,
		HooksYAML:          hooksBuf.String(),
	}
}

// GetReleaseUserValues fetches only the active revision's user-supplied values YAML
// without decoding full revision history or coalesced chart defaults.
func (h *Client) GetReleaseUserValues(namespace, name string) (string, error) {
	cfg, _, err := h.newActionConfig(namespace)
	if err != nil {
		return "", err
	}
	rel, err := action.NewGet(cfg).Run(name)
	if err != nil {
		return "", err
	}
	return encodeYAMLMap(rel.Config), nil
}

// GetReleaseLatestDetail fetches only the active revision's details (Notes, Values,
// Computed Values, Manifest, Hooks) without decoding historical revisions.
func (h *Client) GetReleaseLatestDetail(namespace, name string) (*ReleaseDetail, error) {
	cfg, _, err := h.newActionConfig(namespace)
	if err != nil {
		return nil, err
	}
	rel, err := action.NewGet(cfg).Run(name)
	if err != nil {
		return nil, err
	}
	return buildReleaseDetailFromRelease(rel), nil
}

// GetReleaseHistory fetches up to maxRevs historical revisions (newest-first) on demand
// when the user opens the History & Diff tab.
func (h *Client) GetReleaseHistory(namespace, name string, maxRevs int) ([]RevisionItem, error) {
	if maxRevs <= 0 {
		maxRevs = 20
	}
	cfg, _, err := h.newActionConfig(namespace)
	if err != nil {
		return nil, err
	}
	histAct := action.NewHistory(cfg)
	histAct.Max = maxRevs
	revs, err := histAct.Run(name)
	if err != nil {
		return nil, err
	}
	sort.Slice(revs, func(i, j int) bool {
		return revs[i].Version > revs[j].Version
	})
	out := make([]RevisionItem, 0, len(revs))
	for _, rv := range revs {
		if rv == nil {
			continue
		}
		rsum := formatReleaseSummary(rv)
		out = append(out, RevisionItem{
			Revision:       rv.Version,
			Status:         rsum.Status,
			Chart:          rsum.Chart,
			AppVersion:     rsum.AppVersion,
			Description:    rsum.Description,
			UpdatedAt:      rsum.UpdatedAt,
			Updated:        rsum.Updated,
			UserValuesYAML: encodeYAMLMap(rv.Config),
			ManifestYAML:   rv.Manifest,
		})
	}
	return out, nil
}

func (h *Client) GetReleaseDetail(namespace, name string) (*ReleaseDetail, error) {
	detail, err := h.GetReleaseLatestDetail(namespace, name)
	if err != nil {
		return nil, err
	}
	if hist, herr := h.GetReleaseHistory(namespace, name, 20); herr == nil {
		detail.History = hist
	}
	return detail, nil
}

func (h *Client) LoadChartDefaultValues(chartRef, repoURL, version string) (string, error) {
	cfg, settings, err := h.newActionConfig("default")
	if err != nil {
		settings = h.newSettings("default")
		cfg = new(action.Configuration)
		if regClient, rerr := registry.NewClient(registry.ClientOptWriter(io.Discard)); rerr == nil {
			cfg.RegistryClient = regClient
		}
	}
	showAct := action.NewShowWithConfig(action.ShowValues, cfg)
	showAct.RepoURL = strings.TrimSpace(repoURL)
	showAct.Version = strings.TrimSpace(version)
	if cfg.RegistryClient != nil {
		showAct.SetRegistryClient(cfg.RegistryClient)
	}
	chartPath, err := showAct.ChartPathOptions.LocateChart(strings.TrimSpace(chartRef), settings)
	if err != nil {
		return "", err
	}
	return showAct.Run(chartPath)
}

func loadChartFromOptions(cpo *action.ChartPathOptions, chartRef string, settings *cli.EnvSettings) (*chart.Chart, error) {
	chartPath, err := cpo.LocateChart(strings.TrimSpace(chartRef), settings)
	if err != nil {
		return nil, fmt.Errorf("locate chart %q: %w", chartRef, err)
	}
	ch, err := loader.Load(chartPath)
	if err != nil {
		return nil, fmt.Errorf("load chart %q: %w", chartPath, err)
	}
	if ch.Metadata != nil && ch.Metadata.Type != "" && ch.Metadata.Type != "application" {
		return nil, fmt.Errorf("chart %q has type %q and is not installable", ch.Name(), ch.Metadata.Type)
	}
	return ch, nil
}

func (h *Client) InstallRelease(ctx context.Context, opts InstallOptions) (*ReleaseItem, error) {
	name := strings.TrimSpace(opts.ReleaseName)
	ns := strings.TrimSpace(opts.Namespace)
	if ns == "" || ns == "All Namespaces" {
		ns = "default"
	}
	if name == "" {
		return nil, fmt.Errorf("release name is required")
	}
	if strings.TrimSpace(opts.ChartRef) == "" {
		return nil, fmt.Errorf("chart reference is required (e.g. repo/chart, URL, local path, or oci://...)")
	}
	vals, err := parseYAMLValues(opts.ValuesYAML)
	if err != nil {
		return nil, err
	}

	cfg, settings, err := h.newActionConfig(ns)
	if err != nil {
		return nil, err
	}
	inst := action.NewInstall(cfg)
	inst.ReleaseName = name
	inst.Namespace = ns
	inst.CreateNamespace = opts.CreateNamespace
	inst.RepoURL = strings.TrimSpace(opts.RepoURL)
	inst.Version = strings.TrimSpace(opts.Version)
	inst.Wait = opts.Wait
	if opts.Timeout > 0 {
		inst.Timeout = opts.Timeout
	} else {
		inst.Timeout = 2 * time.Minute
	}
	if cfg.RegistryClient != nil {
		inst.SetRegistryClient(cfg.RegistryClient)
	}

	ch, err := loadChartFromOptions(&inst.ChartPathOptions, opts.ChartRef, settings)
	if err != nil {
		return nil, err
	}

	rel, err := inst.RunWithContext(ctx, ch, vals)
	if err != nil {
		return nil, err
	}
	sum := formatReleaseSummary(rel)
	return &sum, nil
}

func (h *Client) UpgradeRelease(ctx context.Context, opts UpgradeOptions) (*ReleaseItem, error) {
	name := strings.TrimSpace(opts.ReleaseName)
	ns := strings.TrimSpace(opts.Namespace)
	if ns == "" || ns == "All Namespaces" {
		ns = "default"
	}
	if name == "" {
		return nil, fmt.Errorf("release name is required")
	}
	vals, err := parseYAMLValues(opts.ValuesYAML)
	if err != nil {
		return nil, err
	}

	cfg, settings, err := h.newActionConfig(ns)
	if err != nil {
		return nil, err
	}
	upg := action.NewUpgrade(cfg)
	upg.Namespace = ns
	upg.RepoURL = strings.TrimSpace(opts.RepoURL)
	upg.Version = strings.TrimSpace(opts.Version)
	upg.ReuseValues = opts.ReuseValues
	upg.ResetValues = opts.ResetValues
	upg.Wait = opts.Wait
	upg.MaxHistory = 10
	if opts.Timeout > 0 {
		upg.Timeout = opts.Timeout
	} else {
		upg.Timeout = 2 * time.Minute
	}
	if cfg.RegistryClient != nil {
		upg.SetRegistryClient(cfg.RegistryClient)
	}

	var ch *chart.Chart
	if strings.TrimSpace(opts.ChartRef) == "" {
		curRel, gerr := action.NewGet(cfg).Run(name)
		if gerr != nil {
			return nil, fmt.Errorf("fetch existing release %q: %w", name, gerr)
		}
		if curRel.Chart == nil {
			return nil, fmt.Errorf("existing release %q has no embedded chart; specify a chart reference", name)
		}
		ch = curRel.Chart
	} else {
		ch, err = loadChartFromOptions(&upg.ChartPathOptions, opts.ChartRef, settings)
		if err != nil {
			return nil, err
		}
	}

	rel, err := upg.RunWithContext(ctx, name, ch, vals)
	if err != nil {
		return nil, err
	}
	sum := formatReleaseSummary(rel)
	return &sum, nil
}

func (h *Client) RollbackRelease(namespace, name string, revision int) error {
	cfg, _, err := h.newActionConfig(namespace)
	if err != nil {
		return err
	}
	rb := action.NewRollback(cfg)
	rb.Version = revision
	rb.MaxHistory = 10
	rb.Timeout = 2 * time.Minute
	return rb.Run(name)
}

func (h *Client) UninstallRelease(namespace, name string, keepHistory bool) error {
	cfg, _, err := h.newActionConfig(namespace)
	if err != nil {
		return err
	}
	un := action.NewUninstall(cfg)
	un.KeepHistory = keepHistory
	un.Timeout = 2 * time.Minute
	_, err = un.Run(name)
	if errors.Is(err, driver.ErrReleaseNotFound) {
		return nil
	}
	return err
}
