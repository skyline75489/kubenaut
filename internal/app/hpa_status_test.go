package app

import (
	"testing"

	"github.com/skyline75489/kubenaut/internal/kube"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func TestHPAReplicaStatusColorsAndDisplay(t *testing.T) {
	a := New(nil, nil)

	cases := []struct {
		name      string
		hpa       kube.HPAItem
		wantLabel string
		wantCol   s.Color
	}{
		{
			name:      "Ready",
			hpa:       kube.HPAItem{MinReplicas: 2, MaxReplicas: 10, Replicas: 3, DesiredReplicas: 3},
			wantLabel: "3",
			wantCol:   s.Palette.Success,
		},
		{
			name:      "Progressing",
			hpa:       kube.HPAItem{MinReplicas: 2, MaxReplicas: 10, Replicas: 2, DesiredReplicas: 5},
			wantLabel: "2 → 5",
			wantCol:   s.Palette.Accent,
		},
		{
			name:      "MaxedOut",
			hpa:       kube.HPAItem{MinReplicas: 2, MaxReplicas: 10, Replicas: 10, DesiredReplicas: 10, ScalingLimited: true},
			wantLabel: "10",
			wantCol:   s.Palette.Warning,
		},
		{
			name:      "ScalingError",
			hpa:       kube.HPAItem{MinReplicas: 2, MaxReplicas: 10, Replicas: 2, DesiredReplicas: 2, ScalingError: "FailedGetResourceMetric: unable to fetch"},
			wantLabel: "2",
			wantCol:   s.Palette.Danger,
		},
	}

	for _, tc := range cases {
		lbl, col, tip := a.hpaReplicaStatus(tc.hpa)
		if lbl != tc.wantLabel || col != tc.wantCol || tip == "" {
			t.Errorf("%s: got (%q, %v, %q), want (%q, %v, non-empty)", tc.name, lbl, col, tip, tc.wantLabel, tc.wantCol)
		}
	}

	a.hasClient.Set(true)
	a.snapshot.Set(&kube.ClusterSnapshot{
		Namespaces: []string{"All Namespaces", "prod"},
		HPAs: []kube.HPAItem{
			{Name: "api-hpa", Namespace: "prod", Target: "Deployment/api", MinReplicas: 2, MaxReplicas: 10, Replicas: 2, DesiredReplicas: 5, Targets: "cpu: 92%/70%"},
		},
	})
	a.section.Set(sectionHPAs)
	tester := ui.NewTester(a.View, 1280, 800)
	tester.Frame()
	if !tester.HasText("2 → 5") {
		t.Fatalf("expected HPA table to display progressing replica transition '2 → 5'")
	}
	if untracked := tester.Untracked(); len(untracked) > 0 {
		t.Fatalf("untracked signal reads: %v", untracked)
	}
}

func TestPDBHealthyStatusColorsAndDisplay(t *testing.T) {
	a := New(nil, nil)

	cases := []struct {
		name      string
		pdb       kube.PDBItem
		wantLabel string
		wantCol   s.Color
		wantPill  bool
	}{
		{
			name:      "Healthy",
			pdb:       kube.PDBItem{CurrentHealthy: 3, DesiredHealthy: 2, ExpectedPods: 3, AllowedDisruptions: 1},
			wantLabel: "3 / 2",
			wantCol:   s.Palette.Success,
			wantPill:  true,
		},
		{
			name:      "AtThreshold",
			pdb:       kube.PDBItem{CurrentHealthy: 2, DesiredHealthy: 2, ExpectedPods: 2, AllowedDisruptions: 0},
			wantLabel: "2 / 2",
			wantCol:   s.Palette.Warning,
			wantPill:  true,
		},
		{
			name:      "Unhealthy",
			pdb:       kube.PDBItem{CurrentHealthy: 1, DesiredHealthy: 2, ExpectedPods: 2, AllowedDisruptions: 0},
			wantLabel: "1 / 2",
			wantCol:   s.Palette.Danger,
			wantPill:  true,
		},
		{
			name:      "NoMatchingPods",
			pdb:       kube.PDBItem{CurrentHealthy: 0, DesiredHealthy: 0, ExpectedPods: 0, AllowedDisruptions: 0},
			wantLabel: "0 / 0",
			wantCol:   s.Palette.TextMuted,
			wantPill:  false,
		},
	}

	for _, tc := range cases {
		lbl, col, pill, tip := a.pdbHealthyStatus(tc.pdb)
		if lbl != tc.wantLabel || col != tc.wantCol || pill != tc.wantPill || tip == "" {
			t.Errorf("%s: got (%q, %v, %v, %q), want (%q, %v, %v, non-empty)", tc.name, lbl, col, pill, tip, tc.wantLabel, tc.wantCol, tc.wantPill)
		}
	}

	a.hasClient.Set(true)
	a.snapshot.Set(&kube.ClusterSnapshot{
		Namespaces: []string{"All Namespaces", "prod"},
		PDBs: []kube.PDBItem{
			{Name: "web-pdb", Namespace: "prod", MinAvailable: "2", MaxUnavailable: "-", CurrentHealthy: 3, DesiredHealthy: 2, ExpectedPods: 3, AllowedDisruptions: 1},
		},
	})
	a.section.Set(sectionPDBs)
	tester := ui.NewTester(a.View, 1280, 800)
	tester.Frame()
	if !tester.HasText("3 / 2") {
		t.Fatalf("expected PDB table to display '3 / 2' in Healthy column")
	}
	if untracked := tester.Untracked(); len(untracked) > 0 {
		t.Fatalf("untracked signal reads: %v", untracked)
	}
}
