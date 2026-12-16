package app

import (
	"context"
	"time"

	"github.com/skyline75489/kubenaut/internal/kube"
)

func (a *App) refreshMetricsAsync() {
	a.refreshMetricsAsyncFor(a.contextGen.Load(), a.client)
}

func (a *App) refreshMetricsAsyncFor(gen uint64, client *kube.Client) {
	if client == nil {
		return
	}
	a.metricsMu.Lock()
	if a.metricsFetching && a.metricsFetchingGen == gen {
		a.metricsMu.Unlock()
		return
	}
	a.metricsFetching = true
	a.metricsFetchingGen = gen
	a.metricsMu.Unlock()

	a.safeGo("metrics-refresh", func() {
		defer func() {
			a.metricsMu.Lock()
			if a.metricsFetchingGen == gen {
				a.metricsFetching = false
			}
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
	})
}

// runMetricsPoller refreshes CPU/Memory metrics every 15s only when live watch is
// enabled, metrics-server is supported, and the user is on a metrics-consuming view
// (Overview, Nodes, or Pods), avoiding any background overhead on large clusters.
func (a *App) runMetricsPoller(ctx context.Context, gen uint64, client *kube.Client) {
	a.refreshMetricsAsyncFor(gen, client)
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
			a.refreshMetricsAsyncFor(gen, client)
		}
	}
}
