package kube

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"strconv"
	"strings"
	"sync"
	"time"
)

// NodeMetric holds live CPU and Memory usage for a single Node from metrics.k8s.io (v1 with v1beta1 fallback).
type NodeMetric struct {
	CPUMilli   int64  // millicores
	MemBytes   int64  // bytes
	CPUDisplay string // e.g. "245m" or "1.42"
	MemDisplay string // e.g. "2.1 Gi"
}

// ContainerMetric holds live CPU and Memory usage for one container in a Pod.
type ContainerMetric struct {
	CPUMilli int64
	MemBytes int64
}

// PodMetric holds aggregated live CPU and Memory usage across all containers of a Pod,
// plus per-container usage for the Pod Inspector's Containers tab.
type PodMetric struct {
	CPUMilli   int64  // millicores
	MemBytes   int64  // bytes
	CPUDisplay string // e.g. "12m" or "1.05"
	MemDisplay string // e.g. "64 Mi"
	Containers map[string]ContainerMetric
}

// MetricsSnapshot is intentionally decoupled from ClusterSnapshot so 15s metrics
// polling never invalidates WatchHub snapshots or triggers full table refiltering.
type MetricsSnapshot struct {
	Available   bool
	Unsupported bool // true on HTTP 404/403 so background polling backs off cleanly
	Nodes       map[string]NodeMetric
	Pods        map[string]PodMetric // keyed by "namespace/name"
	TotalCPU    int64                // sum of node CPU usage (millicores)
	TotalMem    int64                // sum of node Memory usage (bytes)
	FetchedAt   time.Time
}

// ParseCPUQuantity parses a Kubernetes CPU quantity (e.g. "250m", "125000000n", "500u", "4", "0.5")
// into millicores. Returns 0 for empty or unparseable strings.
func ParseCPUQuantity(raw string) int64 {
	s := strings.TrimSpace(raw)
	if s == "" || s == "0" {
		return 0
	}
	switch {
	case strings.HasSuffix(s, "n"):
		if v, err := strconv.ParseInt(s[:len(s)-1], 10, 64); err == nil {
			// nanocores -> millicores (round to nearest, keep >=1m if non-zero and >=500_000n)
			return (v + 500_000) / 1_000_000
		}
		if f, err := strconv.ParseFloat(s[:len(s)-1], 64); err == nil {
			return int64(math.Round(f / 1_000_000))
		}
	case strings.HasSuffix(s, "u"):
		if v, err := strconv.ParseInt(s[:len(s)-1], 10, 64); err == nil {
			return (v + 500) / 1_000
		}
		if f, err := strconv.ParseFloat(s[:len(s)-1], 64); err == nil {
			return int64(math.Round(f / 1_000))
		}
	case strings.HasSuffix(s, "m"):
		if v, err := strconv.ParseInt(s[:len(s)-1], 10, 64); err == nil {
			return v
		}
		if f, err := strconv.ParseFloat(s[:len(s)-1], 64); err == nil {
			return int64(math.Round(f))
		}
	default:
		if v, err := strconv.ParseInt(s, 10, 64); err == nil {
			return v * 1000
		}
		if f, err := strconv.ParseFloat(s, 64); err == nil {
			return int64(math.Round(f * 1000))
		}
	}
	return 0
}

// ParseMemoryQuantity parses a Kubernetes memory quantity (e.g. "16384Ki", "512Mi", "2Gi", "1000M", "1048576")
// into bytes. Returns 0 for empty or unparseable strings.
func ParseMemoryQuantity(raw string) int64 {
	s := strings.TrimSpace(raw)
	if s == "" || s == "0" {
		return 0
	}
	type suffixScale struct {
		suf   string
		scale float64
	}
	scales := [...]suffixScale{
		{"Ki", 1024},
		{"Mi", 1024 * 1024},
		{"Gi", 1024 * 1024 * 1024},
		{"Ti", 1024 * 1024 * 1024 * 1024},
		{"Pi", 1024 * 1024 * 1024 * 1024 * 1024},
		{"KiB", 1024},
		{"MiB", 1024 * 1024},
		{"GiB", 1024 * 1024 * 1024},
		{"TiB", 1024 * 1024 * 1024 * 1024},
		{" Gi", 1024 * 1024 * 1024},
		{" Mi", 1024 * 1024},
		{" Ki", 1024},
		{" Ti", 1024 * 1024 * 1024 * 1024},
		{"k", 1e3},
		{"K", 1e3},
		{"M", 1e6},
		{"G", 1e9},
		{"T", 1e12},
		{"P", 1e15},
	}
	for _, sc := range scales {
		if strings.HasSuffix(s, sc.suf) {
			num := strings.TrimSpace(s[:len(s)-len(sc.suf)])
			if v, err := strconv.ParseInt(num, 10, 64); err == nil {
				return int64(float64(v) * sc.scale)
			}
			if f, err := strconv.ParseFloat(num, 64); err == nil {
				return int64(math.Round(f * sc.scale))
			}
			return 0
		}
	}
	if v, err := strconv.ParseInt(s, 10, 64); err == nil {
		return v
	}
	if f, err := strconv.ParseFloat(s, 64); err == nil {
		return int64(math.Round(f))
	}
	return 0
}

// FormatCPUMilli formats millicores cleanly for table cells and cards.
func FormatCPUMilli(milli int64) string {
	if milli <= 0 {
		return "0m"
	}
	if milli < 1000 {
		return fmt.Sprintf("%dm", milli)
	}
	cores := float64(milli) / 1000.0
	if cores < 10 {
		return fmt.Sprintf("%.2f", cores)
	}
	return fmt.Sprintf("%.1f", cores)
}

// FormatMemoryBytes formats bytes into compact binary units (Ki / Mi / Gi / Ti).
func FormatMemoryBytes(b int64) string {
	if b <= 0 {
		return "0 Mi"
	}
	const (
		ki = 1024.0
		mi = 1024.0 * 1024.0
		gi = 1024.0 * 1024.0 * 1024.0
		ti = 1024.0 * 1024.0 * 1024.0 * 1024.0
	)
	fb := float64(b)
	switch {
	case fb >= ti:
		return fmt.Sprintf("%.1f Ti", fb/ti)
	case fb >= gi:
		return fmt.Sprintf("%.1f Gi", fb/gi)
	case fb >= mi:
		return fmt.Sprintf("%.0f Mi", fb/mi)
	case fb >= ki:
		return fmt.Sprintf("%.0f Ki", fb/ki)
	default:
		return fmt.Sprintf("%d B", b)
	}
}

// FormatCPUMilliCompact formats millicores concisely for dense C/R/L cells
// (e.g. 42m, 500m, 1, 1.5, 2.25).
func FormatCPUMilliCompact(milli int64) string {
	if milli <= 0 {
		return "0m"
	}
	if milli < 1000 {
		return fmt.Sprintf("%dm", milli)
	}
	if milli%1000 == 0 {
		return fmt.Sprintf("%d", milli/1000)
	}
	s := fmt.Sprintf("%.2f", float64(milli)/1000.0)
	s = strings.TrimRight(s, "0")
	return strings.TrimRight(s, ".")
}

// FormatMemoryBytesCompact formats bytes into compact binary units without a space
// (e.g. 128Mi, 1.5Gi, 512Ki) for dense C/R/L cells.
func FormatMemoryBytesCompact(b int64) string {
	if b <= 0 {
		return "0Mi"
	}
	const (
		ki = 1024.0
		mi = 1024.0 * 1024.0
		gi = 1024.0 * 1024.0 * 1024.0
		ti = 1024.0 * 1024.0 * 1024.0 * 1024.0
	)
	fb := float64(b)
	switch {
	case fb >= ti:
		return strings.TrimSuffix(fmt.Sprintf("%.1f", fb/ti), ".0") + "Ti"
	case fb >= gi:
		return strings.TrimSuffix(fmt.Sprintf("%.1f", fb/gi), ".0") + "Gi"
	case fb >= mi:
		return fmt.Sprintf("%.0fMi", fb/mi)
	case fb >= ki:
		return fmt.Sprintf("%.0fKi", fb/ki)
	default:
		return fmt.Sprintf("%dB", b)
	}
}

func isMetricsUnsupportedErr(err error) bool {
	if err == nil {
		return false
	}
	msg := err.Error()
	return strings.Contains(msg, "HTTP 404") || strings.Contains(msg, "HTTP 403")
}

func isMetricsNotFoundErr(err error) bool {
	return err != nil && strings.Contains(err.Error(), "HTTP 404")
}

func (c *Client) fetchMetricsVersion(ctx context.Context, apiVer string) (MetricsSnapshot, error, error) {
	snap := MetricsSnapshot{
		FetchedAt: time.Now(),
	}
	var (
		wg       sync.WaitGroup
		nodeMap  map[string]NodeMetric
		podMap   map[string]PodMetric
		totalCPU int64
		totalMem int64
		nodeErr  error
		podErr   error
	)

	nodesPath := "/apis/metrics.k8s.io/" + apiVer + "/nodes"
	podsPath := "/apis/metrics.k8s.io/" + apiVer + "/pods"

	wg.Add(2)
	go func() {
		defer wg.Done()
		defer recoverGoroutine("fetch-node-metrics")
		nodes := make(map[string]NodeMetric, 8)
		_, nodeErr = c.streamKubeList(ctx, nodesPath, func(dec *json.Decoder, intern stringInterner) error {
			var obj struct {
				Metadata struct {
					Name string `json:"name"`
				} `json:"metadata"`
				Usage struct {
					CPU    string `json:"cpu"`
					Memory string `json:"memory"`
				} `json:"usage"`
			}
			if err := dec.Decode(&obj); err != nil {
				return err
			}
			if obj.Metadata.Name == "" {
				return nil
			}
			cpu := ParseCPUQuantity(obj.Usage.CPU)
			mem := ParseMemoryQuantity(obj.Usage.Memory)
			nodes[obj.Metadata.Name] = NodeMetric{
				CPUMilli:   cpu,
				MemBytes:   mem,
				CPUDisplay: FormatCPUMilli(cpu),
				MemDisplay: FormatMemoryBytes(mem),
			}
			totalCPU += cpu
			totalMem += mem
			return nil
		})
		if nodeErr == nil {
			nodeMap = nodes
		}
	}()

	go func() {
		defer wg.Done()
		defer recoverGoroutine("fetch-pod-metrics")
		pods := make(map[string]PodMetric, 64)
		_, podErr = c.streamKubeList(ctx, podsPath, func(dec *json.Decoder, intern stringInterner) error {
			var obj struct {
				Metadata struct {
					Name      string `json:"name"`
					Namespace string `json:"namespace"`
				} `json:"metadata"`
				Containers []struct {
					Name  string `json:"name"`
					Usage struct {
						CPU    string `json:"cpu"`
						Memory string `json:"memory"`
					} `json:"usage"`
				} `json:"containers"`
			}
			if err := dec.Decode(&obj); err != nil {
				return err
			}
			if obj.Metadata.Name == "" {
				return nil
			}
			var cpu, mem int64
			var ctrMap map[string]ContainerMetric
			if len(obj.Containers) > 0 {
				ctrMap = make(map[string]ContainerMetric, len(obj.Containers))
			}
			for _, ctr := range obj.Containers {
				cCPU := ParseCPUQuantity(ctr.Usage.CPU)
				cMem := ParseMemoryQuantity(ctr.Usage.Memory)
				cpu += cCPU
				mem += cMem
				if ctr.Name != "" {
					ctrMap[ctr.Name] = ContainerMetric{CPUMilli: cCPU, MemBytes: cMem}
				}
			}
			pods[obj.Metadata.Namespace+"/"+obj.Metadata.Name] = PodMetric{
				CPUMilli:   cpu,
				MemBytes:   mem,
				CPUDisplay: FormatCPUMilli(cpu),
				MemDisplay: FormatMemoryBytes(mem),
				Containers: ctrMap,
			}
			return nil
		})
		if podErr == nil {
			podMap = pods
		}
	}()

	wg.Wait()

	if nodeErr != nil && podErr != nil {
		if isMetricsUnsupportedErr(nodeErr) && isMetricsUnsupportedErr(podErr) {
			snap.Unsupported = true
		}
		return snap, nodeErr, podErr
	}

	snap.Available = true
	snap.Nodes = nodeMap
	snap.Pods = podMap
	snap.TotalCPU = totalCPU
	snap.TotalMem = totalMem
	return snap, nodeErr, podErr
}

// FetchMetrics concurrently streams node and pod metrics from metrics.k8s.io/v1
// (falling back automatically to deprecated metrics.k8s.io/v1beta1 on older clusters
// and caching the discovered version per context).
// Returns Available=false (and Unsupported=true on 404/403) when metrics-server is absent.
func (c *Client) FetchMetrics(ctx context.Context) MetricsSnapshot {
	if c == nil {
		return MetricsSnapshot{FetchedAt: time.Now()}
	}

	c.mu.RLock()
	cachedVer := c.metricsAPIVer
	c.mu.RUnlock()

	if cachedVer != "" {
		snap, _, _ := c.fetchMetricsVersion(ctx, cachedVer)
		return snap
	}

	// Prefer GA metrics.k8s.io/v1 first.
	snap, nodeErr, podErr := c.fetchMetricsVersion(ctx, "v1")
	if snap.Available {
		c.mu.Lock()
		c.metricsAPIVer = "v1"
		c.mu.Unlock()
		return snap
	}

	// Fall back to metrics.k8s.io/v1beta1 on older clusters where v1 returns 404.
	if isMetricsNotFoundErr(nodeErr) && isMetricsNotFoundErr(podErr) {
		snapBeta, _, _ := c.fetchMetricsVersion(ctx, "v1beta1")
		if snapBeta.Available {
			c.mu.Lock()
			c.metricsAPIVer = "v1beta1"
			c.mu.Unlock()
		}
		return snapBeta
	}

	return snap
}
