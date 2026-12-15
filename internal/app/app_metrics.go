package app

import (
	"context"
	"time"
)

func (a *App) refreshMetricsAsync() {
	if a.client == nil {
		return
	}
	gen := a.contextGen.Load()
	client := a.client
	a.metricsMu.Lock()
	if a.metricsFetching {
		a.metricsMu.Unlock()
		return
	}
	a.metricsFetching = true
	a.metricsMu.Unlock()

	go func() {
		defer func() {
			a.metricsMu.Lock()
			a.metricsFetching = false
			a.metricsMu.Unlock()
		}()
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		m := client.FetchMetrics(ctx)
		if ctx.Err() != nil || a.contextGen.Load() != gen {
			return
		}
		mCopy := m
		a.postUI(func() {
			if a.contextGen.Load() != gen {
				return
			}
			a.metrics.Set(&mCopy)
		})
	}()
}

// runMetricsPoller refreshes CPU/Memory metrics every 15s only when live watch is
// enabled, metrics-server is supported, and the user is on a metrics-consuming view
// (Overview, Nodes, or Pods), avoiding any background overhead on large clusters.
func (a *App) runMetricsPoller(ctx context.Context, gen uint64) {
	a.refreshMetricsAsync()
	ticker := time.NewTicker(15 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if a.contextGen.Load() != gen || !a.autoRefresh.Peek() {
				continue
			}
			if cur := a.metrics.Peek(); cur != nil && cur.Unsupported {
				continue
			}
			sec := a.section.Peek()
			if sec != sectionOverview && sec != sectionNodes && sec != sectionPods {
				continue
			}
			a.refreshMetricsAsync()
		}
	}
}

func (a *App) stopWatchers() {
	a.watchMu.Lock()
	cancel := a.watchCancel
	a.watchCancel = nil
	a.watchHub = nil
	a.watchMu.Unlock()

	if cancel != nil {
		cancel()
		a.postUI(func() { a.watchConnecting.Set(false) })
	}
}
