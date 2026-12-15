package app

import (
	"strings"
	"testing"

	"github.com/skyline75489/kubenaut/internal/kube"

	"github.com/egoist/mygo/ui"
)

func TestPodInspectorContainersTab(t *testing.T) {
	a := New(nil, nil)
	const mi = int64(1024 * 1024)
	podRaw := `{
		"apiVersion": "v1",
		"kind": "Pod",
		"metadata": {"name": "ml-0", "namespace": "prod"},
		"spec": {
			"initContainers": [
				{"name": "init-cfg", "image": "busybox:1.37", "resources": {"requests": {"cpu": "50m", "memory": "32Mi"}}}
			],
			"containers": [
				{
					"name": "worker",
					"image": "ghcr.io/example/worker:v1.2",
					"ports": [{"containerPort": 8080, "protocol": "TCP"}],
					"resources": {
						"requests": {"cpu": "200m", "memory": "256Mi"},
						"limits": {"cpu": "1", "memory": "512Mi", "nvidia.com/gpu": "2"}
					}
				}
			]
		},
		"status": {
			"initContainerStatuses": [
				{"name": "init-cfg", "ready": true, "restartCount": 0, "state": {"terminated": {"reason": "Completed", "exitCode": 0}}}
			],
			"containerStatuses": [
				{"name": "worker", "ready": true, "restartCount": 2, "state": {"running": {"startedAt": "2026-12-15T01:00:00Z"}}}
			]
		}
	}`

	a.metrics.Set(&kube.MetricsSnapshot{
		Available: true,
		Pods: map[string]kube.PodMetric{
			"prod/ml-0": {
				CPUMilli: 120,
				MemBytes: 180 * mi,
				Containers: map[string]kube.ContainerMetric{
					"worker": {CPUMilli: 120, MemBytes: 180 * mi},
				},
			},
		},
	})

	tester := ui.NewTester(a.View, 1440, 800)
	a.openInspector("Pod", "prod", "ml-0", podRaw, []string{"worker", "init-cfg"}, 0)
	a.insp.tab.Set(podTabContainers)
	tester.Frame()

	for _, want := range []string{"Containers", "worker", "init-cfg", "Init", "Running", "Completed", "120m/200m/1", "180Mi/256Mi/512Mi", "GPU", "8080/TCP", "ghcr.io/example/worker:v1.2"} {
		if !tester.HasText(want) {
			t.Fatalf("expected Pod Containers tab to display %q", want)
		}
	}

	copied := formatContainersForCopy(kube.ParsePodContainers(podRaw), a.metrics.Peek().Pods["prod/ml-0"], true)
	if !strings.Contains(copied, "worker") || !strings.Contains(copied, "cpu=120m/200m/1") || !strings.Contains(copied, "gpu=2") {
		t.Fatalf("unexpected formatContainersForCopy output: %q", copied)
	}

	a.closeInspector()
	tester.Frame()

	if untracked := tester.Untracked(); len(untracked) > 0 {
		t.Fatalf("untracked signal reads: %v", untracked)
	}
}
