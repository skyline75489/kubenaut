package app

import (
	"sync"
	"sync/atomic"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"github.com/skyline75489/kubenaut/internal/helm"
)

type helmUIState struct {
	// Release list
	releases    *ui.Signal[*[]helm.ReleaseItem]
	listLoading *ui.Signal[bool]
	err         *ui.Signal[string]
	refreshMu   sync.Mutex
	fetching    bool
	fetchingGen uint64

	// Release inspector & diff
	detailSeq   atomic.Uint64
	detail      *ui.Signal[*helm.ReleaseDetail]
	loading     *ui.Signal[bool]
	histLoading *ui.Signal[bool]
	histSeq     atomic.Uint64
	histLoaded  string
	inspTab     *ui.Signal[int]
	diffRev     *ui.Signal[int]
	diffMode    *ui.Signal[int]
	diffLayout  *ui.Signal[int] // 0 = Split, 1 = Unified
	diffExpand  *ui.Signal[bool]
	diffHunkIdx *ui.Signal[int]
	editor      *editor.State
	diffEditor  *editor.DiffState

	// Chart repositories & browser
	repos       *ui.Signal[*[]helm.RepoItem]
	charts      *ui.Signal[*[]helm.ChartItem]
	repoFilter  *ui.Signal[string]
	chartQuery  *ui.Signal[string]
	newRepoName *ui.Signal[string]
	newRepoURL  *ui.Signal[string]
	repoLoading *ui.Signal[bool]
	repoErr     *ui.Signal[string]
}

func newHelmUIState() helmUIState {
	emptyRels := []helm.ReleaseItem{}
	emptyRepos := []helm.RepoItem{}
	emptyCharts := []helm.ChartItem{}
	return helmUIState{
		releases:    ui.NewSignal(&emptyRels),
		listLoading: ui.NewSignal(false),
		err:         ui.NewSignal(""),

		detail:      ui.NewSignal[*helm.ReleaseDetail](nil),
		loading:     ui.NewSignal(false),
		histLoading: ui.NewSignal(false),
		inspTab:     ui.NewSignal(0),
		diffRev:     ui.NewSignal(0),
		diffMode:    ui.NewSignal(0),
		diffLayout:  ui.NewSignal(0),
		diffExpand:  ui.NewSignal(false),
		diffHunkIdx: ui.NewSignal(0),
		editor:      newReadOnlyCodeEditor(langYAML, false),
		diffEditor:  newYAMLDiffState(),

		repos:       ui.NewSignal(&emptyRepos),
		charts:      ui.NewSignal(&emptyCharts),
		repoFilter:  ui.NewSignal("All Repositories"),
		chartQuery:  ui.NewSignal(""),
		newRepoName: ui.NewSignal(""),
		newRepoURL:  ui.NewSignal(""),
		repoLoading: ui.NewSignal(false),
		repoErr:     ui.NewSignal(""),
	}
}

func (a *App) refreshHelmAsync() {
	if a.client == nil || a.helm == nil {
		return
	}
	a.refreshHelmAsyncFor(a.contextGen.Load(), a.helm)
}

func (a *App) refreshHelmAsyncFor(gen uint64, hc *helm.Client) {
	if hc == nil {
		return
	}
	a.helmUI.refreshMu.Lock()
	if a.helmUI.fetching && a.helmUI.fetchingGen == gen {
		a.helmUI.refreshMu.Unlock()
		return
	}
	a.helmUI.fetching = true
	a.helmUI.fetchingGen = gen
	a.helmUI.refreshMu.Unlock()

	a.postUI(func() {
		if a.contextGen.Load() == gen {
			a.helmUI.listLoading.Set(true)
		}
	})

	a.safeGo("helm-releases", func() {
		defer func() {
			a.helmUI.refreshMu.Lock()
			if a.helmUI.fetchingGen == gen {
				a.helmUI.fetching = false
			}
			a.helmUI.refreshMu.Unlock()
		}()
		rels, err := hc.ListReleases("")
		a.postUI(func() {
			if a.contextGen.Load() != gen {
				return
			}
			a.helmUI.listLoading.Set(false)
			if err != nil {
				a.helmUI.err.Set(err.Error())
				return
			}
			a.helmUI.err.Set("")
			a.helmUI.releases.Set(&rels)
		})
	})
}

func (a *App) reloadHelmRepos() {
	if a.helm == nil {
		return
	}
	hc := a.helm
	repoFilter := a.helmUI.repoFilter.Peek()
	if isAllRepos(repoFilter) {
		repoFilter = allReposCanonical
	}
	query := a.helmUI.chartQuery.Peek()
	a.safeGo("helm-repos", func() {
		repos, charts, err := hc.ListReposAndSearchCharts(repoFilter, query, 400)
		a.postUI(func() {
			if err != nil {
				a.helmUI.repoErr.Set(err.Error())
				return
			}
			a.helmUI.repoErr.Set("")
			a.helmUI.repos.Set(&repos)
			a.helmUI.charts.Set(&charts)
		})
	})
}

func (a *App) loadHelmDetail(ns, name string) {
	if a.helm == nil {
		return
	}
	gen := a.contextGen.Load()
	seq := a.helmUI.detailSeq.Add(1)
	a.helmUI.histSeq.Add(1)
	a.helmUI.histLoaded = ""
	a.helmUI.histLoading.Set(false)
	hc := a.helm
	a.helmUI.loading.Set(true)
	a.helmUI.detail.Set(nil)
	a.safeGo("helm-detail", func() {
		detail, err := hc.GetReleaseLatestDetail(ns, name)
		a.postUI(func() {
			if a.contextGen.Load() != gen || a.helmUI.detailSeq.Load() != seq {
				return
			}
			a.helmUI.loading.Set(false)
			if err != nil {
				a.helmUI.detail.Set(&helm.ReleaseDetail{
					Name:      name,
					Namespace: ns,
					Status:    "error",
					Notes:     "Error loading release details: " + err.Error(),
				})
				return
			}
			a.helmUI.diffRev.Set(0)
			a.helmUI.detail.Set(detail)
			if a.helmUI.inspTab.Peek() == 4 {
				a.loadHelmHistory()
			}
		})
	})
}

// loadHelmHistory lazily fetches revision history for the inspected Helm release
// the first time the user enters the History & Diff tab.
func (a *App) loadHelmHistory() {
	if a.helm == nil {
		return
	}
	ins := a.inspector.Peek()
	det := a.helmUI.detail.Peek()
	if !ins.Open || ins.Kind != "HelmRelease" || det == nil || det.Status == "error" || len(det.History) > 0 {
		return
	}
	key := det.Namespace + "/" + det.Name
	if a.helmUI.histLoaded == key {
		return
	}
	a.helmUI.histLoaded = key
	gen := a.contextGen.Load()
	detSeq := a.helmUI.detailSeq.Load()
	seq := a.helmUI.histSeq.Add(1)
	hc := a.helm
	ns, name := det.Namespace, det.Name

	a.helmUI.histLoading.Set(true)

	a.safeGo("helm-history", func() {
		revs, err := hc.GetReleaseHistory(ns, name, 20)
		a.postUI(func() {
			if a.contextGen.Load() != gen || a.helmUI.detailSeq.Load() != detSeq || a.helmUI.histSeq.Load() != seq {
				return
			}
			a.helmUI.histLoading.Set(false)
			if err != nil {
				a.toast(a.tf("toast.helmHistoryLoadFailed", err.Error()))
				return
			}
			if len(revs) == 0 {
				return
			}
			cur := a.helmUI.detail.Peek()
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
			a.helmUI.diffRev.Set(diffRev)
			a.helmUI.detail.Set(&upd)
		})
	})
}
