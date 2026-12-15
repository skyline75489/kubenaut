package kube

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
)

// IsGPUResourceName reports whether a Kubernetes extended resource key represents
// a GPU or AI/ML hardware accelerator (Device Plugin or DRA extendedResourceName).
func IsGPUResourceName(name string) bool {
	k := strings.ToLower(strings.TrimSpace(name))
	if k == "" || k == "cpu" || k == "memory" || k == "ephemeral-storage" || k == "pods" || strings.HasPrefix(k, "hugepages-") {
		return false
	}
	if strings.HasSuffix(k, "/gpu") || strings.Contains(k, "/gpu-") {
		return true
	}
	switch {
	case strings.HasPrefix(k, "nvidia.com/mig-"),
		strings.HasPrefix(k, "gpu.intel.com/"),
		strings.HasPrefix(k, "huawei.com/ascend"),
		k == "habana.ai/gaudi",
		k == "aws.amazon.com/neuron",
		k == "aws.amazon.com/neuroncore",
		k == "google.com/tpu",
		k == "tencent.com/vcuda-core":
		return true
	}
	return false
}

// ParseIntQuantity parses a whole-number Kubernetes resource quantity (e.g. "1", "8", "1k").
func ParseIntQuantity(raw string) int64 {
	s := strings.TrimSpace(raw)
	if s == "" {
		return 0
	}
	if v, err := strconv.ParseInt(s, 10, 64); err == nil {
		if v < 0 {
			return 0
		}
		return v
	}
	// Handle simple decimal or k/M suffix if present.
	mult := int64(1)
	switch {
	case strings.HasSuffix(s, "k"):
		mult = 1000
		s = strings.TrimSuffix(s, "k")
	case strings.HasSuffix(s, "M"):
		mult = 1_000_000
		s = strings.TrimSuffix(s, "M")
	}
	if f, err := strconv.ParseFloat(s, 64); err == nil && f > 0 {
		return int64(f * float64(mult))
	}
	return 0
}

type podDRAClaimRef struct {
	Name                      string `json:"name"`
	ResourceClaimName         string `json:"resourceClaimName"`
	ResourceClaimTemplateName string `json:"resourceClaimTemplateName"`
}

func summarizeNodeGPU(capMap, allocMap map[string]string) (count int64, detail string) {
	keys := map[string]struct{}{}
	for k := range capMap {
		if IsGPUResourceName(k) {
			keys[k] = struct{}{}
		}
	}
	for k := range allocMap {
		if IsGPUResourceName(k) {
			keys[k] = struct{}{}
		}
	}
	if len(keys) == 0 {
		return 0, ""
	}
	sorted := make([]string, 0, len(keys))
	for k := range keys {
		sorted = append(sorted, k)
	}
	sort.Strings(sorted)

	var lines []string
	for _, k := range sorted {
		capN := ParseIntQuantity(capMap[k])
		allocN := ParseIntQuantity(allocMap[k])
		eff := allocN
		if eff == 0 {
			eff = capN
		}
		if eff == 0 {
			continue
		}
		count += eff
		if allocN > 0 && capN > 0 {
			lines = append(lines, fmt.Sprintf("%s: %d allocatable / %d capacity", k, allocN, capN))
		} else {
			lines = append(lines, fmt.Sprintf("%s: %d", k, eff))
		}
	}
	return count, strings.Join(lines, "\n")
}

func summarizePodGPU(reqMap, limMap map[string]int64, draClaims []podDRAClaimRef) (count int64, display, detail string) {
	keys := map[string]struct{}{}
	for k, v := range reqMap {
		if v > 0 {
			keys[k] = struct{}{}
		}
	}
	for k, v := range limMap {
		if v > 0 {
			keys[k] = struct{}{}
		}
	}

	sorted := make([]string, 0, len(keys))
	for k := range keys {
		sorted = append(sorted, k)
	}
	sort.Strings(sorted)

	allMIG := len(sorted) > 0
	var lines []string
	for _, k := range sorted {
		req := reqMap[k]
		lim := limMap[k]
		eff := lim
		if req > eff {
			eff = req
		}
		if eff <= 0 {
			continue
		}
		count += eff
		if !strings.HasPrefix(strings.ToLower(k), "nvidia.com/mig-") {
			allMIG = false
		}
		switch {
		case req > 0 && lim > 0 && req != lim:
			lines = append(lines, fmt.Sprintf("%s: req %d / lim %d", k, req, lim))
		default:
			lines = append(lines, fmt.Sprintf("%s: %d", k, eff))
		}
	}

	for _, c := range draClaims {
		switch {
		case c.ResourceClaimTemplateName != "":
			lines = append(lines, fmt.Sprintf("DRA claim %s (template: %s)", c.Name, c.ResourceClaimTemplateName))
		case c.ResourceClaimName != "":
			lines = append(lines, fmt.Sprintf("DRA claim %s (claim: %s)", c.Name, c.ResourceClaimName))
		case c.Name != "":
			lines = append(lines, fmt.Sprintf("DRA claim %s", c.Name))
		}
	}

	draN := len(draClaims)
	switch {
	case count > 0 && draN > 0:
		display = fmt.Sprintf("%d+%dDRA", count, draN)
	case count > 0 && allMIG:
		display = fmt.Sprintf("%d MIG", count)
	case count > 0:
		display = fmt.Sprintf("%d", count)
	case draN > 0:
		display = fmt.Sprintf("%d DRA", draN)
	}

	return count, display, strings.Join(lines, "\n")
}
