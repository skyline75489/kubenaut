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
		cnt := 0
		idxPath := filepath.Join(cacheDir, helmpath.CacheIndexFile(entry.Name))
		if idx, err := repo.LoadIndexFile(idxPath); err == nil && idx != nil {
			cnt = len(idx.Entries)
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
	_ = os.Remove(filepath.Join(cacheDir, helmpath.CacheIndexFile(name)))
	_ = os.Remove(filepath.Join(cacheDir, helmpath.CacheChartsFile(name)))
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
	_ = os.MkdirAll(cacheDir, 0o755)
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
