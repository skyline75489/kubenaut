package app

import (
	"encoding/base64"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/skyline75489/kubenaut/internal/helm"
	"github.com/skyline75489/kubenaut/internal/kube"

	"github.com/egoist/mygo/ui"
)

func TestGenerateReadmeScreenshots(t *testing.T) {
	if os.Getenv("KUBENAUT_CAPTURE_SCREENSHOTS") == "" {
		t.Skip("set KUBENAUT_CAPTURE_SCREENSHOTS=1 to regenerate README screenshots")
	}

	outDir := filepath.Join("..", "..", "docs", "screenshots")
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", outDir, err)
	}

	now := time.Date(2026, 12, 13, 14, 32, 8, 0, time.UTC)

	apiPodRaw := `{
  "apiVersion": "v1",
  "kind": "Pod",
  "metadata": {
    "name": "api-gateway-7c9f8b4d6-x4k2m",
    "namespace": "production",
    "labels": {
      "app.kubernetes.io/name": "api-gateway",
      "app.kubernetes.io/version": "2.14.0",
      "tier": "edge"
    }
  },
  "spec": {
    "nodeName": "worker-us-east-1b",
    "serviceAccountName": "api-gateway",
    "containers": [
      {
        "name": "gateway",
        "image": "ghcr.io/acme/api-gateway:2.14.0",
        "ports": [
          {"name": "https", "containerPort": 8443},
          {"name": "metrics", "containerPort": 9090}
        ],
        "resources": {
          "requests": {"cpu": "250m", "memory": "256Mi"},
          "limits": {"cpu": "1000m", "memory": "512Mi"}
        }
      }
    ]
  },
  "status": {
    "phase": "Running",
    "podIP": "10.244.2.18",
    "hostIP": "10.0.12.21"
  }
}`

	secRaw := `{"apiVersion":"v1","kind":"Secret","type":"Opaque","metadata":{"name":"stripe-webhook","namespace":"production"},"data":{"signing_key":"` +
		base64.StdEncoding.EncodeToString([]byte("whsec_demo_redacted")) + `"}}`

	snap := &kube.ClusterSnapshot{
		Namespaces:          []string{"All Namespaces", "production", "staging", "observability", "kube-system"},
		FetchedAt:           now,
		ActiveWatches:       16,
		GatewayAPIInstalled: true,
		Nodes: []kube.NodeItem{
			{Name: "control-plane-1", Status: "Ready", Roles: "control-plane", CPU: "4", Memory: "16.0 Gi", Version: "v1.32.2", InternalIP: "10.0.12.10", OSImage: "Ubuntu 24.04.2 LTS", CreatedAt: now.Add(-42 * 24 * time.Hour), Age: "42d", RawJSON: `{"kind":"Node"}`},
			{Name: "worker-us-east-1a", Status: "Ready", Roles: "worker", CPU: "16", Memory: "64.0 Gi", Version: "v1.32.2", InternalIP: "10.0.12.20", OSImage: "Ubuntu 24.04.2 LTS", CreatedAt: now.Add(-42 * 24 * time.Hour), Age: "42d", RawJSON: `{"kind":"Node"}`},
			{Name: "worker-us-east-1b", Status: "Ready", Roles: "worker", CPU: "16", Memory: "64.0 Gi", Version: "v1.32.2", InternalIP: "10.0.12.21", OSImage: "Ubuntu 24.04.2 LTS", CreatedAt: now.Add(-38 * 24 * time.Hour), Age: "38d", RawJSON: `{"kind":"Node"}`},
			{Name: "worker-us-east-1c", Status: "Ready", Roles: "worker", CPU: "16", Memory: "64.0 Gi", Version: "v1.32.2", InternalIP: "10.0.12.22", OSImage: "Ubuntu 24.04.2 LTS", CreatedAt: now.Add(-15 * 24 * time.Hour), Age: "15d", RawJSON: `{"kind":"Node"}`},
		},
		Pods: []kube.PodItem{
			{Name: "api-gateway-7c9f8b4d6-x4k2m", Namespace: "production", Status: "Running", Ready: "1/1", Restarts: 0, NodeName: "worker-us-east-1b", PodIP: "10.244.2.18", ContainersCSV: "gateway,envoy-sidecar", CreatedAt: now.Add(-6 * time.Hour), Age: "6h", RawJSON: apiPodRaw},
			{Name: "api-gateway-7c9f8b4d6-p9n7q", Namespace: "production", Status: "Running", Ready: "1/1", Restarts: 0, NodeName: "worker-us-east-1a", PodIP: "10.244.1.44", ContainersCSV: "gateway", CreatedAt: now.Add(-6 * time.Hour), Age: "6h", RawJSON: apiPodRaw},
			{Name: "checkout-service-6b7c5-m2r9l", Namespace: "production", Status: "Running", Ready: "2/2", Restarts: 0, NodeName: "worker-us-east-1c", PodIP: "10.244.3.12", ContainersCSV: "checkout,otel", CreatedAt: now.Add(-14 * time.Hour), Age: "14h", RawJSON: `{"kind":"Pod"}`},
			{Name: "payments-worker-5f8d9-k8t1v", Namespace: "production", Status: "Running", Ready: "1/1", Restarts: 1, NodeName: "worker-us-east-1a", PodIP: "10.244.1.63", ContainersCSV: "worker", CreatedAt: now.Add(-2 * 24 * time.Hour), Age: "2d", RawJSON: `{"kind":"Pod"}`},
			{Name: "postgres-primary-0", Namespace: "production", Status: "Running", Ready: "1/1", Restarts: 0, NodeName: "worker-us-east-1b", PodIP: "10.244.2.8", ContainersCSV: "postgres", CreatedAt: now.Add(-18 * 24 * time.Hour), Age: "18d", RawJSON: `{"kind":"Pod"}`},
			{Name: "redis-cache-0", Namespace: "production", Status: "Running", Ready: "1/1", Restarts: 0, NodeName: "worker-us-east-1c", PodIP: "10.244.3.9", ContainersCSV: "redis", CreatedAt: now.Add(-18 * 24 * time.Hour), Age: "18d", RawJSON: `{"kind":"Pod"}`},
			{Name: "search-indexer-8d4c2-q7v5z", Namespace: "staging", Status: "CrashLoopBackOff", Ready: "0/1", Restarts: 5, NodeName: "worker-us-east-1c", PodIP: "10.244.3.71", ContainersCSV: "indexer", CreatedAt: now.Add(-22 * time.Minute), Age: "22m", RawJSON: `{"kind":"Pod"}`},
			{Name: "prometheus-server-0", Namespace: "observability", Status: "Running", Ready: "2/2", Restarts: 0, NodeName: "worker-us-east-1a", PodIP: "10.244.1.25", ContainersCSV: "prometheus,reloader", CreatedAt: now.Add(-9 * 24 * time.Hour), Age: "9d", RawJSON: `{"kind":"Pod"}`},
			{Name: "grafana-58d7c6f9-w3j4n", Namespace: "observability", Status: "Running", Ready: "1/1", Restarts: 0, NodeName: "worker-us-east-1b", PodIP: "10.244.2.31", ContainersCSV: "grafana", CreatedAt: now.Add(-9 * 24 * time.Hour), Age: "9d", RawJSON: `{"kind":"Pod"}`},
			{Name: "coredns-6f6b679f8f-n8c2p", Namespace: "kube-system", Status: "Running", Ready: "1/1", Restarts: 0, NodeName: "control-plane-1", PodIP: "10.244.0.4", ContainersCSV: "coredns", CreatedAt: now.Add(-42 * 24 * time.Hour), Age: "42d", RawJSON: `{"kind":"Pod"}`},
		},
		Deployments: []kube.DeploymentItem{
			{Name: "api-gateway", Namespace: "production", Ready: "2/2", ReadyReplicas: 2, DesiredReplicas: 2, UpToDate: 2, Available: 2, CreatedAt: now.Add(-12 * 24 * time.Hour), Age: "12d", RawJSON: `{"kind":"Deployment"}`},
			{Name: "checkout-service", Namespace: "production", Ready: "3/3", ReadyReplicas: 3, DesiredReplicas: 3, UpToDate: 3, Available: 3, CreatedAt: now.Add(-10 * 24 * time.Hour), Age: "10d", RawJSON: `{"kind":"Deployment"}`},
			{Name: "payments-worker", Namespace: "production", Ready: "2/2", ReadyReplicas: 2, DesiredReplicas: 2, UpToDate: 2, Available: 2, CreatedAt: now.Add(-8 * 24 * time.Hour), Age: "8d", RawJSON: `{"kind":"Deployment"}`},
			{Name: "grafana", Namespace: "observability", Ready: "1/1", ReadyReplicas: 1, DesiredReplicas: 1, UpToDate: 1, Available: 1, CreatedAt: now.Add(-9 * 24 * time.Hour), Age: "9d", RawJSON: `{"kind":"Deployment"}`},
		},
		StatefulSets: []kube.StatefulSetItem{
			{Name: "postgres-primary", Namespace: "production", Ready: "1/1", ReadyReplicas: 1, DesiredReplicas: 1, CreatedAt: now.Add(-18 * 24 * time.Hour), Age: "18d", RawJSON: `{"kind":"StatefulSet"}`},
			{Name: "redis-cache", Namespace: "production", Ready: "1/1", ReadyReplicas: 1, DesiredReplicas: 1, CreatedAt: now.Add(-18 * 24 * time.Hour), Age: "18d", RawJSON: `{"kind":"StatefulSet"}`},
			{Name: "prometheus-server", Namespace: "observability", Ready: "1/1", ReadyReplicas: 1, DesiredReplicas: 1, CreatedAt: now.Add(-9 * 24 * time.Hour), Age: "9d", RawJSON: `{"kind":"StatefulSet"}`},
		},
		DaemonSets: []kube.DaemonSetItem{
			{Name: "node-exporter", Namespace: "observability", Desired: 4, Current: 4, Ready: 4, Available: 4, CreatedAt: now.Add(-30 * 24 * time.Hour), Age: "30d", RawJSON: `{"kind":"DaemonSet"}`},
			{Name: "cilium", Namespace: "kube-system", Desired: 4, Current: 4, Ready: 4, Available: 4, CreatedAt: now.Add(-42 * 24 * time.Hour), Age: "42d", RawJSON: `{"kind":"DaemonSet"}`},
		},
		Jobs: []kube.JobItem{
			{Name: "db-migrate-v214", Namespace: "production", Status: "Complete", Completions: "1/1", Succeeded: 1, TargetCompletions: 1, Duration: "18s", CreatedAt: now.Add(-6 * time.Hour), Age: "6h", RawJSON: `{"kind":"Job"}`},
		},
		CronJobs: []kube.CronJobItem{
			{Name: "nightly-pg-backup", Namespace: "production", Schedule: "0 3 * * *", LastSchedule: "11h", CreatedAt: now.Add(-20 * 24 * time.Hour), Age: "20d", RawJSON: `{"kind":"CronJob"}`},
		},
		Services: []kube.ServiceItem{
			{Name: "api-gateway", Namespace: "production", Type: "ClusterIP", ClusterIP: "10.96.14.20", ExternalIP: "<none>", Ports: "443/TCP, 9090/TCP", CreatedAt: now.Add(-12 * 24 * time.Hour), Age: "12d", RawJSON: `{"kind":"Service"}`},
			{Name: "checkout-service", Namespace: "production", Type: "ClusterIP", ClusterIP: "10.96.14.35", ExternalIP: "<none>", Ports: "8080/TCP", CreatedAt: now.Add(-10 * 24 * time.Hour), Age: "10d", RawJSON: `{"kind":"Service"}`},
			{Name: "postgres-primary", Namespace: "production", Type: "ClusterIP", ClusterIP: "10.96.18.10", ExternalIP: "<none>", Ports: "5432/TCP", CreatedAt: now.Add(-18 * 24 * time.Hour), Age: "18d", RawJSON: `{"kind":"Service"}`},
			{Name: "grafana", Namespace: "observability", Type: "ClusterIP", ClusterIP: "10.96.22.50", ExternalIP: "<none>", Ports: "3000/TCP", CreatedAt: now.Add(-9 * 24 * time.Hour), Age: "9d", RawJSON: `{"kind":"Service"}`},
		},
		Ingresses: []kube.IngressItem{
			{Name: "grafana-ingress", Namespace: "observability", Class: "nginx", Hosts: "grafana.example.com", Address: "203.0.113.42", Ports: "80, 443", CreatedAt: now.Add(-9 * 24 * time.Hour), Age: "9d", RawJSON: `{"kind":"Ingress"}`},
		},
		Gateways: []kube.GatewayItem{
			{Name: "prod-edge-gw", Namespace: "production", Class: "envoy-gateway", Listeners: "80/HTTP, 443/HTTPS", Addresses: "203.0.113.10", AttachedRoutes: 4, Status: "Programmed", APIVersion: "gateway.networking.k8s.io/v1", CreatedAt: now.Add(-14 * 24 * time.Hour), Age: "14d", RawJSON: `{"apiVersion":"gateway.networking.k8s.io/v1","kind":"Gateway"}`},
			{Name: "internal-grpc-gw", Namespace: "production", Class: "envoy-gateway", Listeners: "9443/HTTPS", Addresses: "10.0.12.90", AttachedRoutes: 2, Status: "Programmed", APIVersion: "gateway.networking.k8s.io/v1", CreatedAt: now.Add(-7 * 24 * time.Hour), Age: "7d", RawJSON: `{"apiVersion":"gateway.networking.k8s.io/v1","kind":"Gateway"}`},
		},
		GatewayRoutes: []kube.GatewayRouteItem{
			{Key: "HTTPRoute/production/api-v2", Kind: "HTTPRoute", Name: "api-v2", Namespace: "production", ParentRefs: "prod-edge-gw:https", Hostnames: "api.example.com", Backends: "api-gateway:443", Status: "Accepted", APIVersion: "gateway.networking.k8s.io/v1", CreatedAt: now.Add(-12 * 24 * time.Hour), Age: "12d", RawJSON: `{"kind":"HTTPRoute"}`},
			{Key: "GRPCRoute/production/checkout-rpc", Kind: "GRPCRoute", Name: "checkout-rpc", Namespace: "production", ParentRefs: "internal-grpc-gw", Hostnames: "rpc.internal", Backends: "checkout-service:8080", Status: "Accepted", APIVersion: "gateway.networking.k8s.io/v1", CreatedAt: now.Add(-7 * 24 * time.Hour), Age: "7d", RawJSON: `{"kind":"GRPCRoute"}`},
		},
		GatewayClasses: []kube.GatewayClassItem{
			{Name: "envoy-gateway", Controller: "gateway.envoyproxy.io/gatewayclass-controller", Description: "Envoy Gateway Proxy", Status: "Accepted", APIVersion: "gateway.networking.k8s.io/v1", CreatedAt: now.Add(-30 * 24 * time.Hour), Age: "30d", RawJSON: `{"kind":"GatewayClass"}`},
		},
		PVCs: []kube.PVCItem{
			{Name: "pg-data-postgres-primary-0", Namespace: "production", Status: "Bound", Volume: "pvc-8a2c4f", Capacity: "200Gi", AccessModes: "RWO", StorageClass: "gp3-encrypted", CreatedAt: now.Add(-18 * 24 * time.Hour), Age: "18d", RawJSON: `{"kind":"PersistentVolumeClaim"}`},
			{Name: "prom-tsdb-0", Namespace: "observability", Status: "Bound", Volume: "pvc-5d9b1e", Capacity: "100Gi", AccessModes: "RWO", StorageClass: "gp3", CreatedAt: now.Add(-9 * 24 * time.Hour), Age: "9d", RawJSON: `{"kind":"PersistentVolumeClaim"}`},
		},
		ConfigMaps: []kube.ConfigMapItem{
			{Name: "api-gateway-config", Namespace: "production", KeysCount: 4, KeysPreview: "LOG_LEVEL, RATE_LIMIT, TIMEOUT_MS, CORS_ORIGINS", CreatedAt: now.Add(-12 * 24 * time.Hour), Age: "12d", RawJSON: `{"kind":"ConfigMap"}`},
		},
		Secrets: []kube.SecretItem{
			{Name: "stripe-webhook", Namespace: "production", Type: "Opaque", KeysCount: 1, KeysPreview: "signing_key", CreatedAt: now.Add(-12 * 24 * time.Hour), Age: "12d", RawJSON: secRaw},
		},
		CRDs: []kube.CRDItem{
			{Name: "certificates.cert-manager.io", Group: "cert-manager.io", Version: "v1", Kind: "Certificate", Plural: "certificates", Scope: "Namespaced", CreatedAt: now.Add(-40 * 24 * time.Hour), Age: "40d", RawJSON: `{"kind":"CustomResourceDefinition"}`},
			{Name: "gateways.gateway.networking.k8s.io", Group: "gateway.networking.k8s.io", Version: "v1", Kind: "Gateway", Plural: "gateways", Scope: "Namespaced", CreatedAt: now.Add(-30 * 24 * time.Hour), Age: "30d", RawJSON: `{"kind":"CustomResourceDefinition"}`},
			{Name: "httproutes.gateway.networking.k8s.io", Group: "gateway.networking.k8s.io", Version: "v1", Kind: "HTTPRoute", Plural: "httproutes", Scope: "Namespaced", CreatedAt: now.Add(-30 * 24 * time.Hour), Age: "30d", RawJSON: `{"kind":"CustomResourceDefinition"}`},
		},
		Events: []kube.EventItem{
			{Key: "ev-1", Type: "Warning", Reason: "BackOff", Namespace: "staging", Object: "Pod/search-indexer-8d4c2-q7v5z", Count: 5, Message: "Back-off restarting failed container indexer in pod search-indexer-8d4c2-q7v5z", Timestamp: now.Add(-2 * time.Minute), Age: "2m", RawJSON: `{"kind":"Event"}`},
			{Key: "ev-2", Type: "Warning", Reason: "Unhealthy", Namespace: "staging", Object: "Pod/search-indexer-8d4c2-q7v5z", Count: 3, Message: "Readiness probe failed: HTTP probe failed with statuscode: 503", Timestamp: now.Add(-5 * time.Minute), Age: "5m", RawJSON: `{"kind":"Event"}`},
			{Key: "ev-3", Type: "Normal", Reason: "Scaled", Namespace: "production", Object: "Deployment/checkout-service", Count: 1, Message: "Scaled up replica set checkout-service-6b7c5 from 2 to 3", Timestamp: now.Add(-45 * time.Minute), Age: "45m", RawJSON: `{"kind":"Event"}`},
		},
	}

	rels := []helm.ReleaseItem{
		{Name: "api-gateway", Namespace: "production", Revision: 5, Status: "deployed", Chart: "api-gateway-2.14.0", AppVersion: "2.14.0", Description: "Upgrade complete", UpdatedAt: now.Add(-6 * time.Hour), Age: "6h"},
		{Name: "envoy-gateway", Namespace: "production", Revision: 2, Status: "deployed", Chart: "gateway-helm-1.3.0", AppVersion: "v1.3.0", Description: "Upgrade complete", UpdatedAt: now.Add(-14 * 24 * time.Hour), Age: "14d"},
		{Name: "kube-prometheus-stack", Namespace: "observability", Revision: 4, Status: "deployed", Chart: "kube-prometheus-stack-66.2.1", AppVersion: "v0.78.2", Description: "Upgrade complete", UpdatedAt: now.Add(-9 * 24 * time.Hour), Age: "9d"},
		{Name: "cert-manager", Namespace: "kube-system", Revision: 1, Status: "deployed", Chart: "cert-manager-v1.16.2", AppVersion: "v1.16.2", Description: "Install complete", UpdatedAt: now.Add(-40 * 24 * time.Hour), Age: "40d"},
	}

	pfs := []kube.PortForwardItem{
		{ID: "pf-1", TargetKind: "Service", Namespace: "observability", TargetName: "grafana", PodName: "grafana-58d7c6f9-w3j4n", LocalPort: 3000, RemotePort: 3000, Status: "Active", StartedAt: now.Add(-15 * time.Minute)},
		{ID: "pf-2", TargetKind: "Service", Namespace: "production", TargetName: "postgres-primary", PodName: "postgres-primary-0", LocalPort: 5432, RemotePort: 5432, Status: "Active", StartedAt: now.Add(-8 * time.Minute)},
	}

	ctxs := []kube.ContextInfo{
		{Name: "prod-us-east", Cluster: "eks-prod-us-east", Server: "https://k8s.prod.example.com:6443"},
		{Name: "staging-eu-west", Cluster: "eks-staging-eu-west", Server: "https://k8s.staging.example.com:6443", Namespace: "staging"},
		{Name: "local-k3s", Cluster: "default", Server: "https://127.0.0.1:6443"},
	}

	makeApp := func(themePreset string, themeMode int) *App {
		prefs := DefaultPreferences()
		prefs.Language = langEN
		prefs.ThemePreset = themePreset
		prefs.ThemeMode = themeMode
		prefs.WatchEnabled = true
		prefs.SidebarWidth = 225
		prefs.InspectorHeight = 335
		store := NewMemoryPrefStore(&prefs)

		a := New(nil, nil)
		a.BindPreferences(store)
		a.hasClient.Set(true)
		a.kubeContext.Set("prod-us-east")
		a.activeServer.Set("https://k8s.prod.example.com:6443")
		a.contextsList.Set(&ctxs)
		a.snapshot.Set(snap)
		a.helmUI.releases.Set(&rels)
		a.pf.items.Set(&pfs)
		return a
	}

	saveShot := func(name string, tt *ui.Tester) {
		t.Helper()
		tt.Frame()
		tt.Frame()
		img := tt.Image()
		path := filepath.Join(outDir, name)
		f, err := os.Create(path)
		if err != nil {
			t.Fatalf("create %s: %v", path, err)
		}
		defer f.Close()
		if err := png.Encode(f, img); err != nil {
			t.Fatalf("encode %s: %v", path, err)
		}
		fi, _ := f.Stat()
		t.Logf("wrote %s (%dx%d, %d KB)", path, img.Bounds().Dx(), img.Bounds().Dy(), fi.Size()/1024)
	}

	// 1. Hero Dark Screenshot: Pods table + syntax-highlighted YAML Inspector (GitHub Dark)
	{
		a := makeApp("github", 2)
		a.section.Set(sectionPods)
		a.tables.pods.sel.Set("production/api-gateway-7c9f8b4d6-x4k2m")
		tt := ui.NewTesterWith(a.View, 1320, 850, ui.TesterOptions{Dark: true, Now: now})
		tt.SetScale(1.5)
		tt.SetTitleBar(ui.TitleBar{Height: EmbeddedTitleBarHeight})
		a.openInspector("Pod", "production", "api-gateway-7c9f8b4d6-x4k2m", apiPodRaw, []string{"gateway", "envoy-sidecar"}, 0)
		a.insp.tab.Set(inspTabYAML) // YAML syntax-highlighted view
		saveShot("pods-inspector-dark.png", tt)
		tt.Close()
	}

	// 2. Cluster Overview Dark Screenshot (Tokyo Night)
	{
		a := makeApp("tokyonight", 2)
		a.section.Set(sectionOverview)
		tt := ui.NewTesterWith(a.View, 1320, 850, ui.TesterOptions{Dark: true, Now: now})
		tt.SetScale(1.5)
		tt.SetTitleBar(ui.TitleBar{Height: EmbeddedTitleBarHeight})
		saveShot("overview-dark.png", tt)
		tt.Close()
	}

	// 3. Helm Releases + Split Revision Diff Light Screenshot (GitHub Light)
	{
		a := makeApp("github", 1)
		a.section.Set(sectionHelmReleases)
		a.tables.helmReleases.sel.Set("production/api-gateway")
		tt := ui.NewTesterWith(a.View, 1320, 850, ui.TesterOptions{Dark: false, Now: now})
		tt.SetScale(1.5)
		tt.SetTitleBar(ui.TitleBar{Height: EmbeddedTitleBarHeight})
		a.openInspector("HelmRelease", "production", "api-gateway", "", nil, 0)
		a.helmUI.loading.Set(false)
		a.helmUI.diffRev.Set(4)
		a.helmUI.detail.Set(&helm.ReleaseDetail{
			Name:           "api-gateway",
			Namespace:      "production",
			Revision:       5,
			Status:         "deployed",
			ChartName:      "api-gateway",
			ChartVersion:   "2.14.0",
			AppVersion:     "2.14.0",
			Updated:        now.Add(-6 * time.Hour).Format(time.RFC3339),
			Description:    "Upgrade complete",
			UserValuesYAML: "replicaCount: 3\nimage:\n  repository: ghcr.io/acme/api-gateway\n  tag: \"2.14.0\"\nautoscaling:\n  enabled: true\n  minReplicas: 2\n  maxReplicas: 12\nresources:\n  requests:\n    cpu: 250m\n    memory: 256Mi\n  limits:\n    cpu: 1000m\n    memory: 512Mi\n",
			History: []helm.RevisionItem{
				{Revision: 5, Status: "deployed", Chart: "api-gateway-2.14.0", Description: "Upgrade complete", UserValuesYAML: "replicaCount: 3\nimage:\n  repository: ghcr.io/acme/api-gateway\n  tag: \"2.14.0\"\nautoscaling:\n  enabled: true\n  minReplicas: 2\n  maxReplicas: 12\nresources:\n  requests:\n    cpu: 250m\n    memory: 256Mi\n  limits:\n    cpu: 1000m\n    memory: 512Mi\n"},
				{Revision: 4, Status: "superseded", Chart: "api-gateway-2.13.1", Description: "Scale gateway", UserValuesYAML: "replicaCount: 2\nimage:\n  repository: ghcr.io/acme/api-gateway\n  tag: \"2.13.1\"\nautoscaling:\n  enabled: true\n  minReplicas: 2\n  maxReplicas: 8\nresources:\n  requests:\n    cpu: 200m\n    memory: 256Mi\n  limits:\n    cpu: 500m\n    memory: 512Mi\n"},
				{Revision: 3, Status: "superseded", Chart: "api-gateway-2.12.0", Description: "Enable TLS 1.3", UserValuesYAML: "replicaCount: 2\n"},
			},
		})
		a.helmUI.inspTab.Set(4)    // History & Diff
		a.helmUI.diffLayout.Set(0) // Split DiffView
		a.helmUI.diffExpand.Set(true)
		saveShot("helm-diff-light.png", tt)
		tt.Close()
	}
}
