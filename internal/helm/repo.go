package helm

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"helm.sh/helm/v3/pkg/getter"
	"helm.sh/helm/v3/pkg/helmpath"
	"helm.sh/helm/v3/pkg/repo"
)

func (h *Client) loadRepoFile() (*repo.File, string, string, error) {
	settings := h.newSettings("default")
	f, err := repo.LoadFile(settings.RepositoryConfig)
	if err != nil {
		if os.IsNotExist(err) {
			return repo.NewFile(), settings.RepositoryConfig, settings.RepositoryCache, nil
		}
		low := strings.ToLower(err.Error())
		if strings.Contains(low, "cannot find") || strings.Contains(low, "no such file") {
			return repo.NewFile(), settings.RepositoryConfig, settings.RepositoryCache, nil
		}
		return nil, settings.RepositoryConfig, settings.RepositoryCache, err
	}
	return f, settings.RepositoryConfig, settings.RepositoryCache, nil
}

// countRepoChartsFast counts chart names in Helm's lightweight <repo>-charts.txt
// sidecar file (a few KB) when present, avoiding unmarshaling multi-megabyte
// <repo>-index.yaml files just to obtain ChartCount.
func countRepoChartsFast(cacheDir, repoName string) (int, bool) {
	txtPath := filepath.Join(cacheDir, helmpath.CacheChartsFile(repoName))
	b, err := os.ReadFile(txtPath)
	if err != nil {
		return 0, false
	}
	cnt := 0
	for _, line := range strings.Split(string(b), "\n") {
		if strings.TrimSpace(line) != "" {
			cnt++
		}
	}
	return cnt, true
}

func (h *Client) ListRepos() ([]RepoItem, error) {
	rf, _, cacheDir, err := h.loadRepoFile()
	if err != nil {
		return nil, err
	}
	out := make([]RepoItem, 0, len(rf.Repositories))
	for _, entry := range rf.Repositories {
		if entry == nil {
			continue
		}
		cnt, ok := countRepoChartsFast(cacheDir, entry.Name)
		if !ok {
			idxPath := filepath.Join(cacheDir, helmpath.CacheIndexFile(entry.Name))
			if idx, err := repo.LoadIndexFile(idxPath); err == nil && idx != nil {
				cnt = len(idx.Entries)
			}
		}
		out = append(out, RepoItem{
			Name:       entry.Name,
			URL:        entry.URL,
			ChartCount: cnt,
		})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, nil
}

// ListReposAndSearchCharts loads repository metadata and searches cached chart
// indexes in a single pass, parsing each needed <repo>-index.yaml at most once.
func (h *Client) ListReposAndSearchCharts(repoFilter, query string, maxResults int) ([]RepoItem, []ChartItem, error) {
	rf, _, cacheDir, err := h.loadRepoFile()
	if err != nil {
		return nil, nil, err
	}
	q := strings.ToLower(strings.TrimSpace(query))
	if maxResults <= 0 {
		maxResults = 300
	}

	repos := make([]RepoItem, 0, len(rf.Repositories))
	var charts []ChartItem

	for _, entry := range rf.Repositories {
		if entry == nil {
			continue
		}
		includeCharts := repoFilter == "" || repoFilter == "All Repositories" || entry.Name == repoFilter
		if !includeCharts {
			cnt, ok := countRepoChartsFast(cacheDir, entry.Name)
			if !ok {
				idxPath := filepath.Join(cacheDir, helmpath.CacheIndexFile(entry.Name))
				if idx, lerr := repo.LoadIndexFile(idxPath); lerr == nil && idx != nil {
					cnt = len(idx.Entries)
				}
			}
			repos = append(repos, RepoItem{
				Name:       entry.Name,
				URL:        entry.URL,
				ChartCount: cnt,
			})
			continue
		}

		idxPath := filepath.Join(cacheDir, helmpath.CacheIndexFile(entry.Name))
		idx, lerr := repo.LoadIndexFile(idxPath)
		cnt := 0
		if lerr == nil && idx != nil {
			cnt = len(idx.Entries)
			for chartName, versions := range idx.Entries {
				if len(versions) == 0 || versions[0] == nil {
					continue
				}
				latest := versions[0]
				ref := entry.Name + "/" + chartName
				if q != "" {
					if !strings.Contains(strings.ToLower(ref), q) && !strings.Contains(strings.ToLower(latest.Description), q) {
						continue
					}
				}
				charts = append(charts, ChartItem{
					Repo:        entry.Name,
					Ref:         ref,
					Name:        chartName,
					Version:     latest.Version,
					AppVersion:  latest.AppVersion,
					Description: latest.Description,
					Home:        latest.Home,
				})
			}
		}
		repos = append(repos, RepoItem{
			Name:       entry.Name,
			URL:        entry.URL,
			ChartCount: cnt,
		})
	}

	sort.Slice(repos, func(i, j int) bool { return repos[i].Name < repos[j].Name })
	sort.Slice(charts, func(i, j int) bool { return charts[i].Ref < charts[j].Ref })
	if len(charts) > maxResults {
		charts = charts[:maxResults]
	}
	return repos, charts, nil
}

func (h *Client) AddOrUpdateRepo(name, repoURL string) error {
	name = strings.TrimSpace(name)
	repoURL = strings.TrimSpace(repoURL)
	if name == "" || repoURL == "" {
		return fmt.Errorf("repository name and URL are required")
	}
	rf, cfgPath, cacheDir, err := h.loadRepoFile()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(cfgPath), 0o755); err != nil {
		return err
	}
	if err := os.MkdirAll(cacheDir, 0o755); err != nil {
		return err
	}

	settings := h.newSettings("default")
	entry := &repo.Entry{
		Name: name,
		URL:  repoURL,
	}
	cr, err := repo.NewChartRepository(entry, getter.All(settings))
	if err != nil {
		return err
	}
	cr.CachePath = cacheDir
	if _, err := cr.DownloadIndexFile(); err != nil {
		return fmt.Errorf("download index from %s: %w", repoURL, err)
	}
	rf.Update(entry)
	return rf.WriteFile(cfgPath, 0o644)
}

func (h *Client) RemoveRepo(name string) error {
	rf, cfgPath, cacheDir, err := h.loadRepoFile()
	if err != nil {
		return err
	}
	if !rf.Remove(name) {
		return nil
	}
	for _, cacheFile := range []string{
		filepath.Join(cacheDir, helmpath.CacheIndexFile(name)),
		filepath.Join(cacheDir, helmpath.CacheChartsFile(name)),
	} {
		if err := os.Remove(cacheFile); err != nil && !os.IsNotExist(err) {
			return fmt.Errorf("remove cached repository file %s: %w", cacheFile, err)
		}
	}
	return rf.WriteFile(cfgPath, 0o644)
}

func (h *Client) UpdateAllRepos() error {
	rf, _, cacheDir, err := h.loadRepoFile()
	if err != nil {
		return err
	}
	if len(rf.Repositories) == 0 {
		return nil
	}
	if err := os.MkdirAll(cacheDir, 0o755); err != nil {
		return fmt.Errorf("create chart repository cache directory %s: %w", cacheDir, err)
	}
	settings := h.newSettings("default")
	var errs []string
	for _, entry := range rf.Repositories {
		if entry == nil {
			continue
		}
		cr, err := repo.NewChartRepository(entry, getter.All(settings))
		if err != nil {
			errs = append(errs, entry.Name+": "+err.Error())
			continue
		}
		cr.CachePath = cacheDir
		if _, err := cr.DownloadIndexFile(); err != nil {
			errs = append(errs, entry.Name+": "+err.Error())
		}
	}
	if len(errs) > 0 {
		return errors.New(strings.Join(errs, "; "))
	}
	return nil
}

func (h *Client) SearchRepoCharts(repoFilter, query string, maxResults int) ([]ChartItem, error) {
	rf, _, cacheDir, err := h.loadRepoFile()
	if err != nil {
		return nil, err
	}
	q := strings.ToLower(strings.TrimSpace(query))
	if maxResults <= 0 {
		maxResults = 300
	}

	var out []ChartItem
	for _, entry := range rf.Repositories {
		if entry == nil {
			continue
		}
		if repoFilter != "" && repoFilter != "All Repositories" && entry.Name != repoFilter {
			continue
		}
		idxPath := filepath.Join(cacheDir, helmpath.CacheIndexFile(entry.Name))
		idx, err := repo.LoadIndexFile(idxPath)
		if err != nil || idx == nil {
			continue
		}
		for chartName, versions := range idx.Entries {
			if len(versions) == 0 || versions[0] == nil {
				continue
			}
			latest := versions[0]
			ref := entry.Name + "/" + chartName
			if q != "" {
				desc := strings.ToLower(latest.Description)
				if !strings.Contains(strings.ToLower(ref), q) && !strings.Contains(desc, q) {
					continue
				}
			}
			out = append(out, ChartItem{
				Repo:        entry.Name,
				Ref:         ref,
				Name:        chartName,
				Version:     latest.Version,
				AppVersion:  latest.AppVersion,
				Description: latest.Description,
				Home:        latest.Home,
			})
		}
	}

	sort.Slice(out, func(i, j int) bool {
		return out[i].Ref < out[j].Ref
	})
	if len(out) > maxResults {
		out = out[:maxResults]
	}
	return out, nil
}
