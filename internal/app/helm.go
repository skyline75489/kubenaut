package app

import (
	"github.com/skyline75489/kubenaut/internal/helm"
)

func (a *App) refreshHelmAsync() {
	if a.helm == nil || a.client == nil {
		return
	}
	gen := a.contextGen.Load()
	hc := a.helm
	a.helmRefreshMu.Lock()
	if a.helmFetching {
		a.helmRefreshMu.Unlock()
		return
	}
	a.helmFetching = true
	a.helmRefreshMu.Unlock()

	a.postUI(func() {
		if a.contextGen.Load() == gen {
			a.helmListLoading.Set(true)
		}
	})

	go func() {
		defer func() {
			a.helmRefreshMu.Lock()
			a.helmFetching = false
			a.helmRefreshMu.Unlock()
		}()
		rels, err := hc.ListReleases("")
		a.postUI(func() {
			if a.contextGen.Load() != gen {
				return
			}
			a.helmListLoading.Set(false)
			if err != nil {
				a.helmErr.Set(err.Error())
				return
			}
			a.helmErr.Set("")
			a.helmReleases.Set(&rels)
		})
	}()
}

func (a *App) reloadHelmRepos() {
	if a.helm == nil {
		return
	}
	repoFilter := a.helmRepoFilter.Peek()
	if isAllRepos(repoFilter) {
		repoFilter = allReposCanonical
	}
	query := a.helmChartQuery.Peek()
	go func() {
		repos, charts, _ := a.helm.ListReposAndSearchCharts(repoFilter, query, 400)
		a.postUI(func() {
			a.helmRepos.Set(&repos)
			a.helmCharts.Set(&charts)
		})
	}()
}

func (a *App) loadHelmDetail(ns, name string) {
	if a.helm == nil {
		return
	}
	gen := a.contextGen.Load()
	seq := a.helmDetailSeq.Add(1)
	a.helmHistSeq.Add(1)
	a.helmHistLoaded = ""
	a.helmHistLoading.Set(false)
	hc := a.helm
	a.helmLoading.Set(true)
	a.helmDetail.Set(nil)
	go func() {
		detail, err := hc.GetReleaseLatestDetail(ns, name)
		a.postUI(func() {
			if a.contextGen.Load() != gen || a.helmDetailSeq.Load() != seq {
				return
			}
			a.helmLoading.Set(false)
			if err != nil {
				a.helmDetail.Set(&helm.ReleaseDetail{
					Name:      name,
					Namespace: ns,
					Status:    "error",
					Notes:     "Error loading release details: " + err.Error(),
				})
				return
			}
			a.helmDiffRev.Set(0)
			a.helmDetail.Set(detail)
			if a.helmInspTab.Peek() == 4 {
				a.loadHelmHistory()
			}
		})
	}()
}

// loadHelmHistory lazily fetches revision history for the inspected Helm release
// the first time the user enters the History & Diff tab.
func (a *App) loadHelmHistory() {
	if a.helm == nil {
		return
	}
	ins := a.inspector.Peek()
	det := a.helmDetail.Peek()
	if !ins.Open || ins.Kind != "HelmRelease" || det == nil || det.Status == "error" || len(det.History) > 0 {
		return
	}
	key := det.Namespace + "/" + det.Name
	if a.helmHistLoaded == key {
		return
	}
	a.helmHistLoaded = key
	gen := a.contextGen.Load()
	detSeq := a.helmDetailSeq.Load()
	seq := a.helmHistSeq.Add(1)
	hc := a.helm
	ns, name := det.Namespace, det.Name

	a.helmHistLoading.Set(true)

	go func() {
		revs, err := hc.GetReleaseHistory(ns, name, 20)
		a.postUI(func() {
			if a.contextGen.Load() != gen || a.helmDetailSeq.Load() != detSeq || a.helmHistSeq.Load() != seq {
				return
			}
			a.helmHistLoading.Set(false)
			if err != nil || len(revs) == 0 {
				return
			}
			cur := a.helmDetail.Peek()
			if cur == nil || cur.Namespace != ns || cur.Name != name {
				return
			}
			upd := *cur
			upd.History = revs
			diffRev := 0
			for _, rv := range revs {
				if rv.Revision != upd.Revision {
					diffRev = rv.Revision
					break
				}
			}
			if diffRev == 0 {
				diffRev = revs[0].Revision
			}
			a.helmDiffRev.Set(diffRev)
			a.helmDetail.Set(&upd)
		})
	}()
}
