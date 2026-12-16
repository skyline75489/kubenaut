package app

import (
	"context"
	"sync"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/skyline75489/kubenaut/internal/kube"
)

type watchState struct {
	mu         sync.Mutex
	cancel     context.CancelFunc
	hub        *kube.WatchHub
	connecting *ui.Signal[bool]
}

func newWatchState() watchState {
	return watchState{
		connecting: ui.NewSignal(false),
	}
}

func (w *watchState) currentHub() *kube.WatchHub {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.hub
}

func (a *App) startWatchers() {
	if a.client == nil {
		return
	}
	a.stopWatchers()

	gen := a.contextGen.Load()
	client := a.client
	helmClient := a.helm
	ctx, cancel := context.WithCancel(context.Background())
	var hub *kube.WatchHub
	hub = kube.NewWatchHub(
		client,
		func(snap *kube.ClusterSnapshot) {
			a.postUI(func() {
				if a.contextGen.Load() != gen || a.watch.currentHub() != hub {
					return
				}
				a.snapshot.Set(snap)
				if !snap.Syncing || snap.Err != "" {
					a.clusterSwitching.Set(false)
				}
				if !snap.Syncing || snap.Err != "" {
					a.watch.connecting.Set(false)
				}
			})
		},
		func(kind, ns, name, rawJSON string) {
			a.postUI(func() {
				if a.contextGen.Load() != gen || a.watch.currentHub() != hub {
					return
				}
				ins := a.inspector.Peek()
				if ins.Open && ins.Kind == kind && ins.Namespace == ns && ins.Name == name {
					if ins.RawJSON == rawJSON {
						return
					}
					upd := *ins
					upd.RawJSON = rawJSON
					if kind == "Node" {
						upd.Unschedulable = kube.IsNodeUnschedulable(rawJSON)
					}
					a.inspector.Set(&upd)
				}
			})
		},
		func() {
			if a.contextGen.Load() != gen || a.watch.currentHub() != hub {
				return
			}
			a.refreshHelmAsyncFor(gen, helmClient)
		},
	)

	ins := a.inspector.Peek()
	if ins.Open && ins.Kind != "HelmRelease" {
		hub.SetInspectedTarget(ins.Kind, ins.Namespace, ins.Name)
	} else {
		hub.SetInspectedTarget("", "", "")
	}

	a.watch.mu.Lock()
	a.watch.cancel = cancel
	a.watch.hub = hub
	a.watch.mu.Unlock()

	a.postUI(func() {
		if a.contextGen.Load() == gen && a.watch.currentHub() == hub {
			a.watch.connecting.Set(true)
		}
	})
	a.safeGo("watch-hub", func() { hub.Run(ctx) })
	a.safeGo("metrics-poller", func() { a.runMetricsPoller(ctx, gen, client) })
}

// StartAutoRefreshFallback starts the low-frequency safety poll used only when
// live Watch streams are unavailable (ActiveWatches == 0).
func (a *App) StartAutoRefreshFallback() {
	a.safeGo("auto-refresh-fallback", func() {
		ticker := time.NewTicker(30 * time.Second)
		defer ticker.Stop()
		for range ticker.C {
			if a.AutoRefreshEnabled() && a.ActiveWatchesCount() == 0 {
				a.postUI(func() {
					if a.AutoRefreshEnabled() && a.ActiveWatchesCount() == 0 {
						a.Refresh()
					}
				})
			}
		}
	})
}

func (a *App) stopWatchers() {
	a.watch.mu.Lock()
	cancel := a.watch.cancel
	a.watch.cancel = nil
	a.watch.hub = nil
	a.watch.mu.Unlock()

	if cancel != nil {
		cancel()
		a.postUI(func() {
			if a.watch.currentHub() == nil {
				a.watch.connecting.Set(false)
			}
		})
	}
}

func (a *App) syncWatchInspectedTarget(kind, ns, name string) {
	if hub := a.watch.currentHub(); hub != nil {
		hub.SetInspectedTarget(kind, ns, name)
	}
}
