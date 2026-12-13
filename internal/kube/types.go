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
	InternalIP    string
	CPU           string
	Memory        string
	OSImage       string
	CreatedAt     time.Time
	Age           string
	RawJSON       string
}

type PodItem struct {
	Name          string
	Namespace     string
	Status        string
	Ready         string
	ReadyCount    int
	TotalCount    int
	Restarts      int
	NodeName      string
	PodIP         string
	CreatedAt     time.Time
	Age           string
	ContainersCSV string
	OwnerKind     string
	OwnerName     string
	LabelsKV      string
	HelmRelease   string
	ConfigMapsCSV string
	SecretsCSV    string
	PVCsCSV       string
	RawJSON       string
}

func (p PodItem) ContainerList() []string {
	if p.ContainersCSV == "" {
		return nil
	}
	return strings.Split(p.ContainersCSV, ",")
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
	Name        string
	Namespace   string
	Type        string
	ClusterIP   string
	ExternalIP  string
	Ports       string
	SelectorKV  string
	HelmRelease string
	CreatedAt   time.Time
	Age         string
	RawJSON     string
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

type ClusterSnapshot struct {
	Nodes            []NodeItem
	Pods             []PodItem
	Deployments      []DeploymentItem
	StatefulSets     []StatefulSetItem
	DaemonSets       []DaemonSetItem
	Jobs             []JobItem
	CronJobs         []CronJobItem
	Services            []ServiceItem
	Ingresses           []IngressItem
	Gateways            []GatewayItem
	GatewayRoutes       []GatewayRouteItem
	GatewayClasses      []GatewayClassItem
	GatewayAPIInstalled bool
	GatewayAPIVersions  map[string]string
	PVCs                []PVCItem
	ConfigMaps       []ConfigMapItem
	Secrets          []SecretItem
	CRDs             []CRDItem
	Events           []EventItem
	Namespaces       []string
	ResourceVersions map[string]string
	ActiveWatches    int
	SyncDone         int
	SyncTotal        int
	Syncing          bool
	FetchedAt        time.Time
	Err              string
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
