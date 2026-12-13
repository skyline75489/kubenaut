package helm

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"sort"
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
)

type Client struct {
	mu             sync.RWMutex
	kubeconfigPath string
	kubeContext    string
	helmDriver     string
	repoConfigPath string
	repoCacheDir   string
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
	defer h.mu.Unlock()
	if kubeconfigPath != "" {
		h.kubeconfigPath = kubeconfigPath
	}
	h.kubeContext = kubeContext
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
	h.mu.RUnlock()

	if err := cfg.Init(settings.RESTClientGetter(), namespace, drv, func(string, ...interface{}) {}); err != nil {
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

func (h *Client) ListReleases(namespace string) ([]ReleaseItem, error) {
	ns := namespace
	allNS := false
	if ns == "" || ns == "All Namespaces" {
		ns = ""
		allNS = true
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

func (h *Client) GetReleaseDetail(namespace, name string) (*ReleaseDetail, error) {
	cfg, _, err := h.newActionConfig(namespace)
	if err != nil {
		return nil, err
	}
	getAct := action.NewGet(cfg)
	rel, err := getAct.Run(name)
	if err != nil {
		return nil, err
	}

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

	detail := &ReleaseDetail{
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

	histAct := action.NewHistory(cfg)
	histAct.Max = 64
	if revs, err := histAct.Run(name); err == nil {
		sort.Slice(revs, func(i, j int) bool {
			return revs[i].Version > revs[j].Version
		})
		for _, rv := range revs {
			if rv == nil {
				continue
			}
			rsum := formatReleaseSummary(rv)
			detail.History = append(detail.History, RevisionItem{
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
