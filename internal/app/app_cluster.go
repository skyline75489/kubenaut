package app

import (
	"context"
	"sort"
	"time"

	"github.com/skyline75489/kubenaut/internal/kube"
)

func (a *App) Refresh() {
	if a.client == nil {
		return
	}
	a.cancelPendingRefresh()

	gen := a.contextGen.Load()
	client := a.client
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	a.refreshMu.Lock()
	a.refreshCancel = cancel
	a.refreshMu.Unlock()

	a.postUI(func() {
		if a.contextGen.Load() == gen {
			a.loading.Set(true)
		}
	})

	// Fetch Helm releases and live CPU/Memory metrics independently in parallel so they never block core K8s resources.
	a.refreshHelmAsync()
	a.refreshMetricsAsync()

	go func() {
		defer func() {
			cancel()
			a.refreshMu.Lock()
			if a.refreshCancel != nil {
				a.refreshCancel = nil
			}
			a.refreshMu.Unlock()
		}()

		snap := client.FetchSnapshotProgressive(ctx, func(partial kube.ClusterSnapshot) {
			if ctx.Err() != nil || a.contextGen.Load() != gen {
				return
			}
			pCopy := partial
			a.postUI(func() {
				if a.contextGen.Load() != gen {
					return
				}
				a.snapshot.Set(&pCopy)
				a.clusterSwitching.Set(false)
			})
		})

		if ctx.Err() != nil || a.contextGen.Load() != gen {
			a.postUI(func() {
				if a.contextGen.Load() == gen {
					a.loading.Set(false)
				}
			})
			return
		}

		a.watchMu.Lock()
		hub := a.watchHub
		a.watchMu.Unlock()
		if hub != nil {
			hub.SyncSnapshot(snap)
		}

		a.postUI(func() {
			if a.contextGen.Load() != gen {
				return
			}
			if hub == nil {
				a.snapshot.Set(&snap)
			}
			a.clusterSwitching.Set(false)
			a.loading.Set(false)
			if curCRD := a.activeCRD.Peek(); curCRD != nil && a.section.Peek() == sectionCRDs {
				a.loadCRDInstances(*curCRD)
			}
		})
	}()
}

func (a *App) allNamespaces() []string {
	sn := a.snapshot.Get()
	rels := *a.helmReleases.Get()
	allLbl := a.t("ns.all")
	seen := make(map[string]bool, len(sn.Namespaces))
	for _, n := range sn.Namespaces {
		if !isAllNamespaces(n) {
			seen[n] = true
		}
	}
	for _, r := range rels {
		if !isAllNamespaces(r.Namespace) {
			seen[r.Namespace] = true
		}
	}
	nss := make([]string, 0, len(seen))
	for n := range seen {
		nss = append(nss, n)
	}
	sort.Strings(nss)
	return append([]string{allLbl}, nss...)
}
