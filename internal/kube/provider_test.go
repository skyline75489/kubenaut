package kube

import "testing"

func TestDetectContextProvider(t *testing.T) {
	cases := []struct {
		name string
		ctx  ContextInfo
		want string
	}{
		{"AKS", ContextInfo{Name: "prod", Server: "https://mycluster-dns-1234.hcp.eastus.azmk8s.io:443"}, "AKS"},
		{"EKS URL", ContextInfo{Name: "prod", Server: "https://ABCDEF.gr7.us-east-1.eks.amazonaws.com"}, "EKS"},
		{"EKS ARN", ContextInfo{Name: "arn:aws:eks:us-west-2:123456789012:cluster/demo", Server: "https://10.0.0.1:443"}, "EKS"},
		{"GKE Name", ContextInfo{Name: "gke_my-proj_us-central1_cluster-1", Server: "https://34.12.34.56"}, "GKE"},
		{"Kind", ContextInfo{Name: "kind-dev", Cluster: "kind-dev", Server: "https://127.0.0.1:54321"}, "Kind"},
		{"k3d", ContextInfo{Name: "k3d-local", Server: "https://0.0.0.0:6445"}, "k3d"},
		{"Minikube", ContextInfo{Name: "minikube", Server: "https://192.168.49.2:8443"}, "Minikube"},
		{"Docker Desktop", ContextInfo{Name: "docker-desktop", Server: "https://kubernetes.docker.internal:6443"}, "Docker Desktop"},
		{"OrbStack", ContextInfo{Name: "orbstack", Server: "https://127.0.0.1:26443"}, "OrbStack"},
		{"DOKS", ContextInfo{Name: "do", Server: "https://abc.k8s.ondigitalocean.com"}, "DOKS"},
		{"Unknown", ContextInfo{Name: "default", Cluster: "default", Server: "https://127.0.0.1:6443"}, ""},
	}
	for _, tc := range cases {
		if got := DetectContextProvider(tc.ctx); got != tc.want {
			t.Errorf("%s: DetectContextProvider() = %q, want %q", tc.name, got, tc.want)
		}
	}
}

func TestDetectClusterProvider(t *testing.T) {
	genericCtx := ContextInfo{Name: "default", Cluster: "default", Server: "https://127.0.0.1:6443"}

	cases := []struct {
		name  string
		ctx   ContextInfo
		nodes []NodeItem
		want  string
	}{
		{"k3s version", genericCtx, []NodeItem{{Version: "v1.31.4+k3s1"}}, "k3s"},
		{"RKE2 version", genericCtx, []NodeItem{{Version: "v1.30.3+rke2r1"}}, "RKE2"},
		{"k0s version", genericCtx, []NodeItem{{Version: "v1.30.2+k0s.0"}}, "k0s"},
		{"EKS version", genericCtx, []NodeItem{{Version: "v1.30.6-eks-94953ac"}}, "EKS"},
		{"GKE version", genericCtx, []NodeItem{{Version: "v1.30.5-gke.1014001"}}, "GKE"},
		{"AKS providerID", genericCtx, []NodeItem{{Version: "v1.30.4", ProviderID: "azure:///subscriptions/123/resourceGroups/rg/providers/Microsoft.Compute/virtualMachineScaleSets/vmss/virtualMachines/0"}}, "AKS"},
		{"Kind providerID", genericCtx, []NodeItem{{Version: "v1.31.0", ProviderID: "kind://docker/kind/kind-control-plane"}}, "Kind"},
		{"Talos OSImage", genericCtx, []NodeItem{{Version: "v1.31.1", OSImage: "Talos (v1.8.0)"}}, "Talos"},
		{"OpenShift OSImage", genericCtx, []NodeItem{{Version: "v1.30.0", OSImage: "Red Hat Enterprise Linux CoreOS 417.94"}}, "OpenShift"},
		{"Fallback to context", ContextInfo{Name: "prod", Server: "https://x.hcp.westus.azmk8s.io:443"}, []NodeItem{{Version: "v1.30.4"}}, "AKS"},
		{"Unknown vanilla", genericCtx, []NodeItem{{Version: "v1.31.0", OSImage: "Ubuntu 24.04 LTS"}}, ""},
	}
	for _, tc := range cases {
		if got := DetectClusterProvider(tc.ctx, tc.nodes); got != tc.want {
			t.Errorf("%s: DetectClusterProvider() = %q, want %q", tc.name, got, tc.want)
		}
	}
}
