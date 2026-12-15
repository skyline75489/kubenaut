package kube

import (
	"strings"
	"testing"
)

func TestParsePodContainers(t *testing.T) {
	raw := `{
		"apiVersion": "v1",
		"kind": "Pod",
		"metadata": {"name": "ml-worker-0", "namespace": "ml"},
		"spec": {
			"resourceClaims": [
				{"name": "gpu-claim", "resourceClaimTemplateName": "h100-single"}
			],
			"initContainers": [
				{
					"name": "download-weights",
					"image": "alpine/curl:8.10",
					"resources": {"requests": {"cpu": "100m", "memory": "128Mi"}}
				}
			],
			"containers": [
				{
					"name": "trainer",
					"image": "ghcr.io/example/trainer:v2.1",
					"ports": [{"containerPort": 8080, "protocol": "TCP"}, {"containerPort": 9090}],
					"resources": {
						"requests": {"cpu": "500m", "memory": "2Gi"},
						"limits": {"cpu": "2", "memory": "4Gi", "nvidia.com/gpu": "1"},
						"claims": [{"name": "gpu-claim"}]
					}
				},
				{
					"name": "sidecar",
					"image": "envoyproxy/envoy:v1.31",
					"resources": {
						"requests": {"cpu": "50m", "memory": "64Mi"},
						"limits": {"cpu": "200m", "memory": "256Mi"}
					}
				}
			]
		},
		"status": {
			"initContainerStatuses": [
				{"name": "download-weights", "ready": true, "restartCount": 0, "state": {"terminated": {"reason": "Completed", "exitCode": 0}}}
			],
			"containerStatuses": [
				{"name": "trainer", "ready": true, "restartCount": 1, "state": {"running": {"startedAt": "2026-12-15T00:00:00Z"}}},
				{"name": "sidecar", "ready": false, "restartCount": 4, "state": {"waiting": {"reason": "CrashLoopBackOff", "message": "back-off 5m0s"}}}
			]
		}
	}`

	ctrs := ParsePodContainers(raw)
	if len(ctrs) != 3 {
		t.Fatalf("expected 3 containers (2 regular + 1 init), got %d", len(ctrs))
	}

	trainer := ctrs[0]
	if trainer.Name != "trainer" || trainer.Kind != "Container" || trainer.State != "Running" || !trainer.Ready || trainer.Restarts != 1 {
		t.Fatalf("unexpected trainer: %+v", trainer)
	}
	if trainer.Ports != "8080/TCP, 9090/TCP" {
		t.Fatalf("unexpected trainer ports: %q", trainer.Ports)
	}
	if trainer.CPUReqMillis != 500 || trainer.CPULimMillis != 2000 || trainer.GPUCount != 1 || trainer.DRAClaimCount != 1 || trainer.GPUDisplay != "1+1DRA" {
		t.Fatalf("unexpected trainer resources: %+v", trainer)
	}
	if !strings.Contains(trainer.GPUDetail, "nvidia.com/gpu: 1") || !strings.Contains(trainer.GPUDetail, "h100-single") {
		t.Fatalf("unexpected trainer GPUDetail: %q", trainer.GPUDetail)
	}

	sidecar := ctrs[1]
	if sidecar.State != "CrashLoopBackOff" || sidecar.Ready || sidecar.Restarts != 4 || sidecar.Ports != "-" {
		t.Fatalf("unexpected sidecar: %+v", sidecar)
	}

	initC := ctrs[2]
	if initC.Name != "download-weights" || initC.Kind != "Init" || initC.State != "Completed" || !strings.Contains(initC.StateDetail, "Exit code: 0") {
		t.Fatalf("unexpected init container: %+v", initC)
	}
}
