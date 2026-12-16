package app

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/skyline75489/kubenaut/internal/kube"
)

func TestPartialSyncStatusIndicatorClearsOnSuccess(t *testing.T) {
	a := New(nil, nil)
	a.hasClient.Set(true)
	a.kubeContext.Set("ctx-prod")
	a.activeServer.Set("https://127.0.0.1:6443")

	now := time.Now()
	snap := &kube.ClusterSnapshot{
		Namespaces:    []string{"All Namespaces", "default"},
		FetchedAt:     now,
		ActiveWatches: 8,
		Nodes:         []kube.NodeItem{{Name: "node-1", Status: "Ready", Age: "1d"}},
	}
	a.snapshot.Set(snap)

	tester := ui.NewTester(a.View, 1280, 820)
	defer tester.Close()
	tester.Frame()
	if !tester.HasText("Watching") {
		t.Fatalf("expected healthy snapshot to show Watching status")
	}

	// A background refresh with partial failures (one or more resource groups
	// unavailable) keeps stale data but surfaces a calm status indicator.
	partial := *snap
	partial.FetchedAt = now.Add(time.Second)
	partial.PartialErr = "pods: HTTP 503\nreplicasets: HTTP 403"
	partial.ResourceErrors = map[string]string{"pods": "HTTP 503", "replicasets": "HTTP 403"}
	a.snapshot.Set(&partial)
	tester.Frame()
	if !tester.HasText("Partially synced") {
		t.Fatalf("expected partial failure to show Partially synced status")
	}

	// The next successful refresh clears PartialErr and restores the healthy
	// status without any banner or modal taking over the UI.
	fresh := *snap
	fresh.FetchedAt = now.Add(time.Minute)
	a.snapshot.Set(&fresh)
	tester.Frame()
	if tester.HasText("Partially synced") {
		t.Fatalf("expected successful refresh to clear partial status")
	}
	if !tester.HasText("Watching") {
		t.Fatalf("expected healthy status to return after successful refresh")
	}
}
