package kube

import (
	"net/url"
	"strings"
)

// DetectContextProvider infers a concise Kubernetes distribution or cloud provider
// label (e.g. "AKS", "EKS", "GKE", "Kind", "Minikube") from kubeconfig context
// metadata alone, without making any network calls. Returns "" when unknown.
func DetectContextProvider(ctx ContextInfo) string {
	host := ""
	if ctx.Server != "" {
		if u, err := url.Parse(ctx.Server); err == nil {
			host = strings.ToLower(u.Hostname())
		}
	}
	if host != "" {
		switch {
		case strings.HasSuffix(host, ".azmk8s.io"), strings.HasSuffix(host, ".azmk8s.cn"), strings.HasSuffix(host, ".azmk8s.us"):
			return "AKS"
		case strings.HasSuffix(host, ".eks.amazonaws.com"), strings.HasSuffix(host, ".eks.amazonaws.com.cn"):
			return "EKS"
		case strings.HasSuffix(host, ".gke.io"):
			return "GKE"
		case strings.HasSuffix(host, ".k8s.ondigitalocean.com"):
			return "DOKS"
		case strings.HasSuffix(host, ".lke.linode.com"):
			return "LKE"
		case strings.HasSuffix(host, ".k8s.ovh.net"):
			return "OVH"
		case strings.HasSuffix(host, ".aliyuncs.com"):
			return "ACK"
		case strings.HasSuffix(host, ".ccs.tencent-cloud.com"), strings.HasSuffix(host, ".ccs.tencentyun.com"):
			return "TKE"
		}
	}

	for _, raw := range []string{ctx.Cluster, ctx.Name} {
		s := strings.ToLower(strings.TrimSpace(raw))
		if s == "" {
			continue
		}
		switch {
		case strings.HasPrefix(s, "arn:aws:eks:"), strings.HasPrefix(s, "arn:aws-cn:eks:"), strings.HasPrefix(s, "arn:aws-us-gov:eks:"):
			return "EKS"
		case strings.HasPrefix(s, "gke_"):
			return "GKE"
		case strings.HasPrefix(s, "kind-"), s == "kind":
			return "Kind"
		case strings.HasPrefix(s, "k3d-"), s == "k3d":
			return "k3d"
		case s == "minikube" || strings.HasPrefix(s, "minikube-"):
			return "Minikube"
		case s == "docker-desktop" || s == "docker-for-desktop":
			return "Docker Desktop"
		case s == "rancher-desktop":
			return "Rancher Desktop"
		case s == "orbstack":
			return "OrbStack"
		case s == "colima" || strings.HasPrefix(s, "colima-"):
			return "Colima"
		case s == "microk8s" || strings.HasPrefix(s, "microk8s-"):
			return "MicroK8s"
		}
	}
	return ""
}

// DetectClusterProvider infers a concise Kubernetes distribution or cloud provider
// label using live node metadata first, falling back to kubeconfig context metadata.
// Returns "" for generic/unknown clusters so callers can omit the badge cleanly.
func DetectClusterProvider(ctx ContextInfo, nodes []NodeItem) string {
	// 1. Live node kubelet version / providerID / OS image (inspect up to 4 nodes).
	limit := len(nodes)
	if limit > 4 {
		limit = 4
	}
	for i := 0; i < limit; i++ {
		if p := detectProviderFromNode(nodes[i]); p != "" {
			return p
		}
	}

	// 2. Fallback to kubeconfig server URL / cluster / context naming.
	return DetectContextProvider(ctx)
}

func detectProviderFromNode(n NodeItem) string {
	ver := strings.ToLower(n.Version)
	switch {
	case strings.Contains(ver, "+k3s"):
		return "k3s"
	case strings.Contains(ver, "+rke2"):
		return "RKE2"
	case strings.Contains(ver, "+k0s"):
		return "k0s"
	case strings.Contains(ver, "-eks-"):
		return "EKS"
	case strings.Contains(ver, "-gke."):
		return "GKE"
	case strings.Contains(ver, "-aliyun"), strings.Contains(ver, "-ack"):
		return "ACK"
	case strings.Contains(ver, "-tke"):
		return "TKE"
	case strings.Contains(ver, "-doks"):
		return "DOKS"
	}

	pid := strings.ToLower(n.ProviderID)
	switch {
	case strings.HasPrefix(pid, "k3s://"):
		return "k3s"
	case strings.HasPrefix(pid, "kind://"):
		return "Kind"
	case strings.HasPrefix(pid, "azure://"):
		return "AKS"
	case strings.HasPrefix(pid, "gce://"):
		return "GKE"
	case strings.HasPrefix(pid, "digitalocean://"):
		return "DOKS"
	case strings.HasPrefix(pid, "alicloud://"):
		return "ACK"
	case strings.HasPrefix(pid, "linode://"):
		return "LKE"
	}

	osImg := strings.ToLower(n.OSImage)
	switch {
	case strings.Contains(osImg, "talos"):
		return "Talos"
	case strings.Contains(osImg, "red hat enterprise linux coreos"), strings.Contains(osImg, "rhcos"):
		return "OpenShift"
	case strings.Contains(osImg, "bottlerocket") && strings.HasPrefix(pid, "aws://"):
		return "EKS"
	case strings.Contains(osImg, "docker desktop"):
		return "Docker Desktop"
	}

	// Generic aws:// providerID without +k3s/-eks- is usually EKS if server matches,
	// so let DetectContextProvider handle server URL before guessing EKS for self-managed EC2.
	return ""
}
