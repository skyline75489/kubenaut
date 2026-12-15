package kube

import (
	"encoding/json"
	"fmt"
	"strings"
)

// PodContainerInfo is a strictly comparable summary of a single container
// (regular, init, or ephemeral) inside an inspected Pod.
type PodContainerInfo struct {
	Name          string
	Kind          string // "Container", "Init", "Ephemeral"
	Image         string
	State         string // e.g. "Running", "Completed", "CrashLoopBackOff", "Pending"
	StateDetail   string // optional extra context (exit code, reason, message) for tooltip
	Ready         bool
	Restarts      int
	Ports         string // e.g. "80/TCP, 443/TCP" or "-"
	CPUReqMillis  int64
	CPULimMillis  int64
	MemReqBytes   int64
	MemLimBytes   int64
	GPUCount      int64
	DRAClaimCount int
	GPUDisplay    string
	GPUDetail     string
}

// ParsePodContainers extracts per-container specs and live statuses lazily from a Pod's RawJSON.
func ParsePodContainers(rawJSON string) []PodContainerInfo {
	if strings.TrimSpace(rawJSON) == "" {
		return nil
	}
	type containerSpec struct {
		Name  string `json:"name"`
		Image string `json:"image"`
		Ports []struct {
			Name          string `json:"name"`
			ContainerPort int    `json:"containerPort"`
			Protocol      string `json:"protocol"`
		} `json:"ports"`
		Resources struct {
			Requests map[string]string `json:"requests"`
			Limits   map[string]string `json:"limits"`
			Claims   []struct {
				Name string `json:"name"`
			} `json:"claims"`
		} `json:"resources"`
	}
	type containerStatus struct {
		Name         string `json:"name"`
		Ready        bool   `json:"ready"`
		RestartCount int    `json:"restartCount"`
		State        struct {
			Running *struct {
				StartedAt string `json:"startedAt"`
			} `json:"running"`
			Waiting *struct {
				Reason  string `json:"reason"`
				Message string `json:"message"`
			} `json:"waiting"`
			Terminated *struct {
				Reason   string `json:"reason"`
				ExitCode int    `json:"exitCode"`
				Message  string `json:"message"`
			} `json:"terminated"`
		} `json:"state"`
	}
	var pod struct {
		Spec struct {
			Containers          []containerSpec  `json:"containers"`
			InitContainers      []containerSpec  `json:"initContainers"`
			EphemeralContainers []containerSpec  `json:"ephemeralContainers"`
			ResourceClaims      []podDRAClaimRef `json:"resourceClaims"`
		} `json:"spec"`
		Status struct {
			ContainerStatuses          []containerStatus `json:"containerStatuses"`
			InitContainerStatuses      []containerStatus `json:"initContainerStatuses"`
			EphemeralContainerStatuses []containerStatus `json:"ephemeralContainerStatuses"`
		} `json:"status"`
	}
	if err := json.Unmarshal([]byte(rawJSON), &pod); err != nil {
		return nil
	}

	claimByName := make(map[string]podDRAClaimRef, len(pod.Spec.ResourceClaims))
	for _, rc := range pod.Spec.ResourceClaims {
		if rc.Name != "" {
			claimByName[rc.Name] = rc
		}
	}

	buildList := func(kind string, specs []containerSpec, statuses []containerStatus) []PodContainerInfo {
		if len(specs) == 0 {
			return nil
		}
		stMap := make(map[string]containerStatus, len(statuses))
		for _, cs := range statuses {
			stMap[cs.Name] = cs
		}
		out := make([]PodContainerInfo, 0, len(specs))
		for _, sp := range specs {
			info := PodContainerInfo{
				Name:         sp.Name,
				Kind:         kind,
				Image:        sp.Image,
				State:        "Pending",
				CPUReqMillis: ParseCPUQuantity(sp.Resources.Requests["cpu"]),
				CPULimMillis: ParseCPUQuantity(sp.Resources.Limits["cpu"]),
				MemReqBytes:  ParseMemoryQuantity(sp.Resources.Requests["memory"]),
				MemLimBytes:  ParseMemoryQuantity(sp.Resources.Limits["memory"]),
			}

			// Ports
			if len(sp.Ports) > 0 {
				var ps []string
				for _, pt := range sp.Ports {
					if pt.ContainerPort <= 0 {
						continue
					}
					proto := pt.Protocol
					if proto == "" {
						proto = "TCP"
					}
					ps = append(ps, fmt.Sprintf("%d/%s", pt.ContainerPort, proto))
				}
				if len(ps) > 0 {
					info.Ports = strings.Join(ps, ", ")
				}
			}
			if info.Ports == "" {
				info.Ports = "-"
			}

			// GPU extended resources + DRA claims referenced by this container
			var gpuReq, gpuLim map[string]int64
			for k, v := range sp.Resources.Requests {
				if IsGPUResourceName(k) {
					if n := ParseIntQuantity(v); n > 0 {
						if gpuReq == nil {
							gpuReq = make(map[string]int64, 2)
						}
						gpuReq[k] = n
					}
				}
			}
			for k, v := range sp.Resources.Limits {
				if IsGPUResourceName(k) {
					if n := ParseIntQuantity(v); n > 0 {
						if gpuLim == nil {
							gpuLim = make(map[string]int64, 2)
						}
						gpuLim[k] = n
					}
				}
			}
			var claims []podDRAClaimRef
			for _, cl := range sp.Resources.Claims {
				if ref, ok := claimByName[cl.Name]; ok {
					claims = append(claims, ref)
				} else if cl.Name != "" {
					claims = append(claims, podDRAClaimRef{Name: cl.Name})
				}
			}
			info.GPUCount, info.GPUDisplay, info.GPUDetail = summarizePodGPU(gpuReq, gpuLim, claims)
			info.DRAClaimCount = len(claims)

			// Status
			if cs, ok := stMap[sp.Name]; ok {
				info.Ready = cs.Ready
				info.Restarts = cs.RestartCount
				switch {
				case cs.State.Running != nil:
					info.State = "Running"
					if cs.State.Running.StartedAt != "" {
						info.StateDetail = "Started: " + cs.State.Running.StartedAt
					}
				case cs.State.Waiting != nil:
					if cs.State.Waiting.Reason != "" {
						info.State = cs.State.Waiting.Reason
					} else {
						info.State = "Waiting"
					}
					info.StateDetail = cs.State.Waiting.Message
				case cs.State.Terminated != nil:
					if cs.State.Terminated.Reason != "" {
						info.State = cs.State.Terminated.Reason
					} else {
						info.State = "Terminated"
					}
					detail := fmt.Sprintf("Exit code: %d", cs.State.Terminated.ExitCode)
					if cs.State.Terminated.Message != "" {
						detail += "\n" + cs.State.Terminated.Message
					}
					info.StateDetail = detail
				}
			}

			out = append(out, info)
		}
		return out
	}

	var all []PodContainerInfo
	all = append(all, buildList("Container", pod.Spec.Containers, pod.Status.ContainerStatuses)...)
	all = append(all, buildList("Init", pod.Spec.InitContainers, pod.Status.InitContainerStatuses)...)
	all = append(all, buildList("Ephemeral", pod.Spec.EphemeralContainers, pod.Status.EphemeralContainerStatuses)...)
	return all
}
