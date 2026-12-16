package kube

import (
	"fmt"
	"strings"
	"time"
)

type ContextInfo struct {
	Name       string
	Cluster    string
	User       string
	Server     string
	Namespace  string
	SourceFile string
}

type NodeItem struct {
	Name          string
	Status        string
	Unschedulable bool
	Roles         string
	Version       string
	ProviderID    string
	InternalIP    string
	CPU           string
	Memory        string
	GPUCount      int64
	GPUDetail     string
	OSImage       string
	CreatedAt     time.Time
	Age           string
	RawJSON       string
}

type PodItem struct {
	Name           string
	Namespace      string
	Status         string
	Ready          string
	ReadyCount     int
	TotalCount     int
	Restarts       int
	NodeName       string
	PodIP          string
	CreatedAt      time.Time
	Age            string
	ContainersCSV  string
	TargetPortsCSV string
	OwnerKind      string
	OwnerName      string
	LabelsKV       string
	HelmRelease    string
	ConfigMapsCSV  string
	SecretsCSV     string
	PVCsCSV        string
	CPUReqMillis   int64
	CPULimMillis   int64
	MemReqBytes    int64
	MemLimBytes    int64
	GPUCount       int64
	DRAClaimCount  int
	GPUDisplay     string
	GPUDetail      string
	RawJSON        string
}

// CanExec reports whether the pod is currently running and eligible for an interactive shell.
func (p PodItem) CanExec() bool {
	return strings.EqualFold(p.Status, "Running")
}

func (p PodItem) ContainerList() []string {
	if p.ContainersCSV == "" {
		return nil
	}
	return strings.Split(p.ContainersCSV, ",")
}

func (p PodItem) TargetPorts() []int {
	if p.TargetPortsCSV != "" {
		return ParseTargetPortsCSV(p.TargetPortsCSV)
	}
	if p.RawJSON != "" {
		return ExtractTargetPorts(p.RawJSON)
	}
	return nil
}

type DeploymentItem struct {
	Name            string
	Namespace       string
	Ready           string
	ReadyReplicas   int
	DesiredReplicas int
	UpToDate        int
	Available       int
	SelectorKV      string
	HelmRelease     string
	CreatedAt       time.Time
	Age             string
	RawJSON         string
}

type StatefulSetItem struct {
	Name            string
	Namespace       string
	Ready           string
	ReadyReplicas   int
	DesiredReplicas int
	SelectorKV      string
	HelmRelease     string
	CreatedAt       time.Time
	Age             string
	RawJSON         string
}

type DaemonSetItem struct {
	Name         string
	Namespace    string
	Desired      int
	Current      int
	Ready        int
	UpToDate     int
	Available    int
	NodeSelector string
	SelectorKV   string
	HelmRelease  string
	CreatedAt    time.Time
	Age          string
	RawJSON      string
}

type JobItem struct {
	Name              string
	Namespace         string
	Status            string
	Completions       string
	Succeeded         int
	TargetCompletions int
	Duration          string
	OwnerKind         string
	OwnerName         string
	SelectorKV        string
	HelmRelease       string
	CreatedAt         time.Time
	Age               string
	RawJSON           string
}

type CronJobItem struct {
	Name         string
	Namespace    string
	Schedule     string
	Suspend      bool
	Active       int
	LastSchedule string
	HelmRelease  string
	CreatedAt    time.Time
	Age          string
	RawJSON      string
}

type ServiceItem struct {
	Name           string
	Namespace      string
	Type           string
	ClusterIP      string
	ExternalIP     string
	Ports          string
	TargetPortsCSV string
	SelectorKV     string
	HelmRelease    string
	CreatedAt      time.Time
	Age            string
	RawJSON        string
}

func (s ServiceItem) TargetPorts() []int {
	if s.TargetPortsCSV != "" {
		return ParseTargetPortsCSV(s.TargetPortsCSV)
	}
	if s.RawJSON != "" {
		return ExtractTargetPorts(s.RawJSON)
	}
	return nil
}

type IngressItem struct {
	Name        string
	Namespace   string
	Class       string
	Hosts       string
	Address     string
	Ports       string
	BackendsCSV string
	HelmRelease string
	CreatedAt   time.Time
	Age         string
	RawJSON     string
}

type GatewayClassItem struct {
	Name        string
	Controller  string
	Description string
	Status      string
	APIVersion  string
	CreatedAt   time.Time
	Age         string
	RawJSON     string
}

type GatewayItem struct {
	Name           string
	Namespace      string
	Class          string
	Listeners      string
	Addresses      string
	AttachedRoutes int
	Status         string
	APIVersion     string
	HelmRelease    string
	CreatedAt      time.Time
	Age            string
	RawJSON        string
}

type GatewayRouteItem struct {
	Key         string
	Kind        string
	Name        string
	Namespace   string
	ParentRefs  string
	Hostnames   string
	Backends    string
	Status      string
	APIVersion  string
	HelmRelease string
	CreatedAt   time.Time
	Age         string
	RawJSON     string
}

type ReplicaSetItem struct {
	Name            string
	Namespace       string
	DesiredReplicas int
	CurrentReplicas int
	ReadyReplicas   int
	Ready           string
	OwnerKind       string
	OwnerName       string
	SelectorKV      string
	HelmRelease     string
	CreatedAt       time.Time
	Age             string
	RawJSON         string
}

type HPAItem struct {
	Name            string
	Namespace       string
	Target          string // e.g. "Deployment/web"
	TargetKind      string
	TargetName      string
	MinReplicas     int
	MaxReplicas     int
	Replicas        int
	DesiredReplicas int
	ScalingLimited  bool
	ScalingError    string
	Targets         string // e.g. "cpu: 45%/80%"
	HelmRelease     string
	CreatedAt       time.Time
	Age             string
	RawJSON         string
}

type PDBItem struct {
	Name               string
	Namespace          string
	MinAvailable       string
	MaxUnavailable     string
	AllowedDisruptions int
	CurrentHealthy     int
	DesiredHealthy     int
	ExpectedPods       int
	SelectorKV         string
	HelmRelease        string
	CreatedAt          time.Time
	Age                string
	RawJSON            string
}

type PVItem struct {
	Name          string
	Status        string
	Capacity      string
	AccessModes   string
	ReclaimPolicy string
	StorageClass  string
	Claim         string // "namespace/name" or "-"
	VolumeMode    string
	CreatedAt     time.Time
	Age           string
	RawJSON       string
}

type StorageClassItem struct {
	Name                 string
	Provisioner          string
	ReclaimPolicy        string
	VolumeBindingMode    string
	AllowVolumeExpansion bool
	IsDefault            bool
	CreatedAt            time.Time
	Age                  string
	RawJSON              string
}

type PVCItem struct {
	Name         string
	Namespace    string
	Status       string
	Volume       string
	Capacity     string
	AccessModes  string
	StorageClass string
	HelmRelease  string
	CreatedAt    time.Time
	Age          string
	RawJSON      string
}

type ConfigMapItem struct {
	Name        string
	Namespace   string
	KeysCount   int
	KeysPreview string
	HelmRelease string
	CreatedAt   time.Time
	Age         string
	RawJSON     string
}

type SecretItem struct {
	Name        string
	Namespace   string
	Type        string
	KeysCount   int
	KeysPreview string
	HelmRelease string
	CreatedAt   time.Time
	Age         string
	RawJSON     string
}

type CRDItem struct {
	Name      string
	Group     string
	Version   string
	Kind      string
	Plural    string
	Scope     string
	CreatedAt time.Time
	Age       string
	RawJSON   string
}

type CRInstanceItem struct {
	Key       string
	Name      string
	Namespace string
	Group     string
	Version   string
	Kind      string
	Plural    string
	Scope     string
	Status    string
	CreatedAt time.Time
	Age       string
	RawJSON   string
}

type EventItem struct {
	Key          string
	Name         string
	Type         string
	Reason       string
	Namespace    string
	Object       string
	InvolvedKind string
	InvolvedName string
	InvolvedNS   string
	InvolvedUID  string
	Source       string
	Count        int
	Message      string
	Timestamp    time.Time
	Age          string
	RawJSON      string
}

// ParseTargetPortsCSV parses a comma-separated list of positive port numbers.
func ParseTargetPortsCSV(csv string) []int {
	if csv == "" {
		return nil
	}
	var out []int
	rest := csv
	for {
		var part string
		comma := strings.IndexByte(rest, ',')
		if comma >= 0 {
			part = rest[:comma]
			rest = rest[comma+1:]
		} else {
			part = rest
		}
		n := 0
		valid := len(part) > 0
		for i := 0; i < len(part); i++ {
			c := part[i]
			if c < '0' || c > '9' {
				valid = false
				break
			}
			n = n*10 + int(c-'0')
		}
		if valid && n > 0 {
			out = append(out, n)
		}
		if comma < 0 {
			break
		}
	}
	return out
}

// SnapshotGens tracks per-resource monotonic change generations populated by WatchHub.
// UI memos use these generations to skip filtering, sorting, and Table diffing for
// resource slices that did not change on a Watch tick.
type SnapshotGens struct {
	Nodes          uint64
	Pods           uint64
	Deployments    uint64
	ReplicaSets    uint64
	StatefulSets   uint64
	DaemonSets     uint64
	Jobs           uint64
	CronJobs       uint64
	HPAs           uint64
	PDBs           uint64
	Services       uint64
	Ingresses      uint64
	Gateways       uint64
	GatewayRoutes  uint64
	GatewayClasses uint64
	PVCs           uint64
	PVs            uint64
	StorageClasses uint64
	ConfigMaps     uint64
	Secrets        uint64
	CRDs           uint64
	Events         uint64
	Namespaces     uint64
}

type ClusterSnapshot struct {
	Nodes               []NodeItem
	Pods                []PodItem
	Deployments         []DeploymentItem
	ReplicaSets         []ReplicaSetItem
	StatefulSets        []StatefulSetItem
	DaemonSets          []DaemonSetItem
	Jobs                []JobItem
	CronJobs            []CronJobItem
	HPAs                []HPAItem
	PDBs                []PDBItem
	Services            []ServiceItem
	Ingresses           []IngressItem
	Gateways            []GatewayItem
	GatewayRoutes       []GatewayRouteItem
	GatewayClasses      []GatewayClassItem
	GatewayAPIInstalled bool
	GatewayAPIVersions  map[string]string
	PVCs                []PVCItem
	PVs                 []PVItem
	StorageClasses      []StorageClassItem
	ConfigMaps          []ConfigMapItem
	Secrets             []SecretItem
	CRDs                []CRDItem
	Events              []EventItem
	Namespaces          []string
	Gens                SnapshotGens
	ResourceVersions    map[string]string
	ActiveWatches       int
	SyncDone            int
	SyncTotal           int
	Syncing             bool
	FetchedAt           time.Time
	// Err is set when a full fetch failed with no usable data at all.
	Err string
	// PartialErr summarizes non-fatal per-resource fetch/list or watch stream
	// failures; data shown for those resources may be stale. Cleared on the
	// next successful fetch or watch reconnect.
	PartialErr string
	// ResourceErrors maps a resource group or watch stream key to its latest
	// non-fatal error so individual recoveries can clear just their own entry.
	ResourceErrors map[string]string
	// ServerVersion is the API server's semantic version as reported by
	// GET /version, e.g. "v1.32.2". It stays empty when the probe fails or
	// the endpoint is unreachable; that failure is never treated as a fetch
	// error, so the version simply is not shown.
	ServerVersion string
}

func FormatAge(t time.Time) string {
	if t.IsZero() {
		return "-"
	}
	d := time.Since(t)
	if d < 0 {
		d = 0
	}
	switch {
	case d < time.Minute:
		return fmt.Sprintf("%ds", int(d.Seconds()))
	case d < time.Hour:
		return fmt.Sprintf("%dm", int(d.Minutes()))
	case d < 48*time.Hour:
		return fmt.Sprintf("%dh", int(d.Hours()))
	default:
		return fmt.Sprintf("%dd", int(d.Hours()/24))
	}
}
