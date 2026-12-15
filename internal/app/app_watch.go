package app

import (
	"context"

	"github.com/skyline75489/kubenaut/internal/kube"
)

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
					a.watchConnecting.Set(false)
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

	a.watchMu.Lock()
	a.watchCancel = cancel
	a.watchHub = hub
	a.watchMu.Unlock()

	a.postUI(func() {
		if a.contextGen.Load() == gen {
			a.watchConnecting.Set(true)
		}
	})
	go hub.Run(ctx)
	go a.runMetricsPoller(ctx, gen)
}

func (a *App) cancelPendingRefresh() {
	a.refreshMu.Lock()
	cancel := a.refreshCancel
	a.refreshCancel = nil
	a.refreshMu.Unlock()
	if cancel != nil {
		cancel()
	}
}

func (a *App) stopLogStream() {
	a.logStreamMu.Lock()
	cancel := a.logStreamCancel
	a.logStreamCancel = nil
	a.logStreamSeq++
	stopSeq := a.logStreamSeq
	a.logStreamMu.Unlock()

	if cancel != nil {
		cancel()
		a.postUI(func() {
			a.logStreamMu.Lock()
			same := a.logStreamSeq == stopSeq
			a.logStreamMu.Unlock()
			if same {
				a.podStreamLive.Set(false)
				a.podLogsLoading.Set(false)
			}
		})
	}
}
