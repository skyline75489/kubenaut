package app

import (
	"context"
	"sync"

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
	ctx, cancel := context.WithCancel(context.Background())
	hub := kube.NewWatchHub(
		client,
		func(snap *kube.ClusterSnapshot) {
			a.postUI(func() {
				if a.contextGen.Load() != gen {
					return
				}
				a.snapshot.Set(snap)
				if !snap.Syncing || snap.SyncDone > 0 || snap.Err != "" {
					a.clusterSwitching.Set(false)
				}
				if !snap.Syncing || snap.Err != "" {
					a.watch.connecting.Set(false)
				}
			})
		},
		func(kind, ns, name, rawJSON string) {
			a.postUI(func() {
				if a.contextGen.Load() != gen {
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
		a.refreshHelmAsync,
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
		if a.contextGen.Load() == gen {
			a.watch.connecting.Set(true)
		}
	})
	go hub.Run(ctx)
	go a.runMetricsPoller(ctx, gen)
}

func (a *App) stopWatchers() {
	a.watch.mu.Lock()
	cancel := a.watch.cancel
	a.watch.cancel = nil
	a.watch.hub = nil
	a.watch.mu.Unlock()

	if cancel != nil {
		cancel()
		a.postUI(func() { a.watch.connecting.Set(false) })
	}
}

func (a *App) syncWatchInspectedTarget(kind, ns, name string) {
	if hub := a.watch.currentHub(); hub != nil {
		hub.SetInspectedTarget(kind, ns, name)
	}
}
