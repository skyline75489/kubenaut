package kube

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"time"
)

func decodeReplicaSetItem(dec *json.Decoder, intern stringInterner) (ReplicaSetItem, bool, error) {
	var obj struct {
		Metadata struct {
			Name              string            `json:"name"`
			Namespace         string            `json:"namespace"`
			CreationTimestamp time.Time         `json:"creationTimestamp"`
			Labels            map[string]string `json:"labels"`
			Annotations       map[string]string `json:"annotations"`
			OwnerReferences   []ownerRefMeta    `json:"ownerReferences"`
		} `json:"metadata"`
		Spec struct {
			Replicas *int `json:"replicas"`
			Selector struct {
				MatchLabels map[string]string `json:"matchLabels"`
			} `json:"selector"`
		} `json:"spec"`
		Status struct {
			Replicas      int `json:"replicas"`
			ReadyReplicas int `json:"readyReplicas"`
		} `json:"status"`
	}
	if err := dec.Decode(&obj); err != nil {
		return ReplicaSetItem{}, false, err
	}
	if obj.Metadata.Name == "" {
		return ReplicaSetItem{}, false, nil
	}
	desired := 1
	if obj.Spec.Replicas != nil {
		desired = *obj.Spec.Replicas
	}
	ownerKind, ownerName := primaryOwner(obj.Metadata.OwnerReferences)
	return ReplicaSetItem{
		Name:            obj.Metadata.Name,
		Namespace:       intern.get(obj.Metadata.Namespace),
		DesiredReplicas: desired,
		CurrentReplicas: obj.Status.Replicas,
		ReadyReplicas:   obj.Status.ReadyReplicas,
		Ready:           fmt.Sprintf("%d/%d", obj.Status.ReadyReplicas, desired),
		OwnerKind:       intern.get(ownerKind),
		OwnerName:       ownerName,
		SelectorKV:      EncodeLabelMap(obj.Spec.Selector.MatchLabels),
		HelmRelease:     intern.get(extractHelmRelease(obj.Metadata.Labels, obj.Metadata.Annotations)),
		CreatedAt:       obj.Metadata.CreationTimestamp,
		Age:             FormatAge(obj.Metadata.CreationTimestamp),
	}, true, nil
}

func parseReplicaSetItem(raw json.RawMessage) (ReplicaSetItem, bool) {
	item, ok, err := decodeReplicaSetItem(json.NewDecoder(bytes.NewReader(raw)), nil)
	return item, ok && err == nil
}

func decodeHPAItem(dec *json.Decoder, intern stringInterner) (HPAItem, bool, error) {
	var obj struct {
		Metadata struct {
			Name              string            `json:"name"`
			Namespace         string            `json:"namespace"`
			CreationTimestamp time.Time         `json:"creationTimestamp"`
			Labels            map[string]string `json:"labels"`
			Annotations       map[string]string `json:"annotations"`
		} `json:"metadata"`
		Spec struct {
			ScaleTargetRef struct {
				Kind string `json:"kind"`
				Name string `json:"name"`
			} `json:"scaleTargetRef"`
			MinReplicas *int `json:"minReplicas"`
			MaxReplicas int  `json:"maxReplicas"`
			Metrics     []struct {
				Type     string `json:"type"`
				Resource *struct {
					Name   string `json:"name"`
					Target struct {
						Type               string `json:"type"`
						AverageUtilization *int   `json:"averageUtilization"`
						AverageValue       string `json:"averageValue"`
						Value              string `json:"value"`
					} `json:"target"`
				} `json:"resource"`
			} `json:"metrics"`
		} `json:"spec"`
		Status struct {
			CurrentReplicas int `json:"currentReplicas"`
			DesiredReplicas int `json:"desiredReplicas"`
			Conditions      []struct {
				Type    string `json:"type"`
				Status  string `json:"status"`
				Reason  string `json:"reason"`
				Message string `json:"message"`
			} `json:"conditions"`
			CurrentMetrics []struct {
				Type     string `json:"type"`
				Resource *struct {
					Name    string `json:"name"`
					Current struct {
						AverageUtilization *int   `json:"averageUtilization"`
						AverageValue       string `json:"averageValue"`
						Value              string `json:"value"`
					} `json:"current"`
				} `json:"resource"`
			} `json:"currentMetrics"`
		} `json:"status"`
	}
	if err := dec.Decode(&obj); err != nil {
		return HPAItem{}, false, err
	}
	if obj.Metadata.Name == "" {
		return HPAItem{}, false, nil
	}
	minRep := 1
	if obj.Spec.MinReplicas != nil {
		minRep = *obj.Spec.MinReplicas
	}
	target := obj.Spec.ScaleTargetRef.Name
	if obj.Spec.ScaleTargetRef.Kind != "" && target != "" {
		target = obj.Spec.ScaleTargetRef.Kind + "/" + target
	}
	if target == "" {
		target = "-"
	}

	curByRes := make(map[string]string, len(obj.Status.CurrentMetrics))
	for _, cm := range obj.Status.CurrentMetrics {
		if cm.Resource == nil {
			continue
		}
		if cm.Resource.Current.AverageUtilization != nil {
			curByRes[cm.Resource.Name] = fmt.Sprintf("%d%%", *cm.Resource.Current.AverageUtilization)
		} else if cm.Resource.Current.AverageValue != "" {
			curByRes[cm.Resource.Name] = cm.Resource.Current.AverageValue
		} else if cm.Resource.Current.Value != "" {
			curByRes[cm.Resource.Name] = cm.Resource.Current.Value
		}
	}

	var parts []string
	for _, m := range obj.Spec.Metrics {
		if m.Resource != nil {
			want := "-"
			if m.Resource.Target.AverageUtilization != nil {
				want = fmt.Sprintf("%d%%", *m.Resource.Target.AverageUtilization)
			} else if m.Resource.Target.AverageValue != "" {
				want = m.Resource.Target.AverageValue
			} else if m.Resource.Target.Value != "" {
				want = m.Resource.Target.Value
			}
			cur := curByRes[m.Resource.Name]
			if cur == "" {
				cur = "<unknown>"
			}
			parts = append(parts, fmt.Sprintf("%s: %s/%s", m.Resource.Name, cur, want))
		} else if m.Type != "" {
			parts = append(parts, m.Type)
		}
	}
	targets := strings.Join(parts, ", ")
	if targets == "" {
		targets = "-"
	}

	var scalingLimited bool
	var scalingErr string
	for _, cond := range obj.Status.Conditions {
		switch cond.Type {
		case "ScalingLimited":
			if cond.Status == "True" && strings.EqualFold(cond.Reason, "TooManyReplicas") {
				scalingLimited = true
			}
		case "AbleToScale", "ScalingActive":
			if cond.Status == "False" && scalingErr == "" && cond.Reason != "ScalingDisabled" {
				if cond.Message != "" {
					scalingErr = cond.Reason + ": " + cond.Message
				} else if cond.Reason != "" {
					scalingErr = cond.Reason
				}
			}
		}
	}

	return HPAItem{
		Name:            obj.Metadata.Name,
		Namespace:       intern.get(obj.Metadata.Namespace),
		Target:          target,
		TargetKind:      intern.get(obj.Spec.ScaleTargetRef.Kind),
		TargetName:      obj.Spec.ScaleTargetRef.Name,
		MinReplicas:     minRep,
		MaxReplicas:     obj.Spec.MaxReplicas,
		Replicas:        obj.Status.CurrentReplicas,
		DesiredReplicas: obj.Status.DesiredReplicas,
		ScalingLimited:  scalingLimited,
		ScalingError:    scalingErr,
		Targets:         targets,
		HelmRelease:     intern.get(extractHelmRelease(obj.Metadata.Labels, obj.Metadata.Annotations)),
		CreatedAt:       obj.Metadata.CreationTimestamp,
		Age:             FormatAge(obj.Metadata.CreationTimestamp),
	}, true, nil
}

func parseHPAItem(raw json.RawMessage) (HPAItem, bool) {
	item, ok, err := decodeHPAItem(json.NewDecoder(bytes.NewReader(raw)), nil)
	return item, ok && err == nil
}

func formatIntOrStringJSON(raw json.RawMessage) string {
	s := strings.TrimSpace(string(raw))
	if s == "" || s == "null" {
		return "-"
	}
	if len(s) >= 2 && s[0] == '"' && s[len(s)-1] == '"' {
		var str string
		if err := json.Unmarshal(raw, &str); err == nil && str != "" {
			return str
		}
	}
	return s
}

func decodePDBItem(dec *json.Decoder, intern stringInterner) (PDBItem, bool, error) {
	var obj struct {
		Metadata struct {
			Name              string            `json:"name"`
			Namespace         string            `json:"namespace"`
			CreationTimestamp time.Time         `json:"creationTimestamp"`
			Labels            map[string]string `json:"labels"`
			Annotations       map[string]string `json:"annotations"`
		} `json:"metadata"`
		Spec struct {
			MinAvailable   json.RawMessage `json:"minAvailable"`
			MaxUnavailable json.RawMessage `json:"maxUnavailable"`
			Selector       struct {
				MatchLabels map[string]string `json:"matchLabels"`
			} `json:"selector"`
		} `json:"spec"`
		Status struct {
			DisruptionsAllowed int `json:"disruptionsAllowed"`
			CurrentHealthy     int `json:"currentHealthy"`
			DesiredHealthy     int `json:"desiredHealthy"`
			ExpectedPods       int `json:"expectedPods"`
		} `json:"status"`
	}
	if err := dec.Decode(&obj); err != nil {
		return PDBItem{}, false, err
	}
	if obj.Metadata.Name == "" {
		return PDBItem{}, false, nil
	}
	return PDBItem{
		Name:               obj.Metadata.Name,
		Namespace:          intern.get(obj.Metadata.Namespace),
		MinAvailable:       formatIntOrStringJSON(obj.Spec.MinAvailable),
		MaxUnavailable:     formatIntOrStringJSON(obj.Spec.MaxUnavailable),
		AllowedDisruptions: obj.Status.DisruptionsAllowed,
		CurrentHealthy:     obj.Status.CurrentHealthy,
		DesiredHealthy:     obj.Status.DesiredHealthy,
		ExpectedPods:       obj.Status.ExpectedPods,
		SelectorKV:         EncodeLabelMap(obj.Spec.Selector.MatchLabels),
		HelmRelease:        intern.get(extractHelmRelease(obj.Metadata.Labels, obj.Metadata.Annotations)),
		CreatedAt:          obj.Metadata.CreationTimestamp,
		Age:                FormatAge(obj.Metadata.CreationTimestamp),
	}, true, nil
}

func parsePDBItem(raw json.RawMessage) (PDBItem, bool) {
	item, ok, err := decodePDBItem(json.NewDecoder(bytes.NewReader(raw)), nil)
	return item, ok && err == nil
}

func decodePVItem(dec *json.Decoder, intern stringInterner) (PVItem, bool, error) {
	var obj struct {
		Metadata struct {
			Name              string    `json:"name"`
			CreationTimestamp time.Time `json:"creationTimestamp"`
		} `json:"metadata"`
		Spec struct {
			Capacity                      map[string]string `json:"capacity"`
			AccessModes                   []string          `json:"accessModes"`
			PersistentVolumeReclaimPolicy string            `json:"persistentVolumeReclaimPolicy"`
			StorageClassName              string            `json:"storageClassName"`
			VolumeMode                    string            `json:"volumeMode"`
			ClaimRef                      *struct {
				Namespace string `json:"namespace"`
				Name      string `json:"name"`
			} `json:"claimRef"`
		} `json:"spec"`
		Status struct {
			Phase string `json:"phase"`
		} `json:"status"`
	}
	if err := dec.Decode(&obj); err != nil {
		return PVItem{}, false, err
	}
	if obj.Metadata.Name == "" {
		return PVItem{}, false, nil
	}
	capStr := obj.Spec.Capacity["storage"]
	if capStr == "" {
		capStr = "-"
	}
	modes := make([]string, 0, len(obj.Spec.AccessModes))
	for _, m := range obj.Spec.AccessModes {
		switch m {
		case "ReadWriteOnce":
			modes = append(modes, "RWO")
		case "ReadOnlyMany":
			modes = append(modes, "ROX")
		case "ReadWriteMany":
			modes = append(modes, "RWX")
		case "ReadWriteOncePod":
			modes = append(modes, "RWOP")
		default:
			modes = append(modes, m)
		}
	}
	modeStr := strings.Join(modes, ",")
	if modeStr == "" {
		modeStr = "-"
	}
	reclaim := obj.Spec.PersistentVolumeReclaimPolicy
	if reclaim == "" {
		reclaim = "-"
	}
	sc := obj.Spec.StorageClassName
	if sc == "" {
		sc = "-"
	}
	claim := "-"
	if obj.Spec.ClaimRef != nil && obj.Spec.ClaimRef.Name != "" {
		if obj.Spec.ClaimRef.Namespace != "" {
			claim = obj.Spec.ClaimRef.Namespace + "/" + obj.Spec.ClaimRef.Name
		} else {
			claim = obj.Spec.ClaimRef.Name
		}
	}
	status := obj.Status.Phase
	if status == "" {
		status = "Unknown"
	}
	volMode := obj.Spec.VolumeMode
	if volMode == "" {
		volMode = "Filesystem"
	}
	return PVItem{
		Name:          obj.Metadata.Name,
		Status:        intern.get(status),
		Capacity:      capStr,
		AccessModes:   intern.get(modeStr),
		ReclaimPolicy: intern.get(reclaim),
		StorageClass:  intern.get(sc),
		Claim:         claim,
		VolumeMode:    intern.get(volMode),
		CreatedAt:     obj.Metadata.CreationTimestamp,
		Age:           FormatAge(obj.Metadata.CreationTimestamp),
	}, true, nil
}

func parsePVItem(raw json.RawMessage) (PVItem, bool) {
	item, ok, err := decodePVItem(json.NewDecoder(bytes.NewReader(raw)), nil)
	return item, ok && err == nil
}

func decodeStorageClassItem(dec *json.Decoder, intern stringInterner) (StorageClassItem, bool, error) {
	var obj struct {
		Metadata struct {
			Name              string            `json:"name"`
			CreationTimestamp time.Time         `json:"creationTimestamp"`
			Annotations       map[string]string `json:"annotations"`
		} `json:"metadata"`
		Provisioner          string `json:"provisioner"`
		ReclaimPolicy        string `json:"reclaimPolicy"`
		VolumeBindingMode    string `json:"volumeBindingMode"`
		AllowVolumeExpansion *bool  `json:"allowVolumeExpansion"`
	}
	if err := dec.Decode(&obj); err != nil {
		return StorageClassItem{}, false, err
	}
	if obj.Metadata.Name == "" {
		return StorageClassItem{}, false, nil
	}
	reclaim := obj.ReclaimPolicy
	if reclaim == "" {
		reclaim = "Delete"
	}
	binding := obj.VolumeBindingMode
	if binding == "" {
		binding = "Immediate"
	}
	expand := obj.AllowVolumeExpansion != nil && *obj.AllowVolumeExpansion
	isDefault := obj.Metadata.Annotations["storageclass.kubernetes.io/is-default-class"] == "true" ||
		obj.Metadata.Annotations["storageclass.beta.kubernetes.io/is-default-class"] == "true"
	return StorageClassItem{
		Name:                 obj.Metadata.Name,
		Provisioner:          intern.get(obj.Provisioner),
		ReclaimPolicy:        intern.get(reclaim),
		VolumeBindingMode:    intern.get(binding),
		AllowVolumeExpansion: expand,
		IsDefault:            isDefault,
		CreatedAt:            obj.Metadata.CreationTimestamp,
		Age:                  FormatAge(obj.Metadata.CreationTimestamp),
	}, true, nil
}

func parseStorageClassItem(raw json.RawMessage) (StorageClassItem, bool) {
	item, ok, err := decodeStorageClassItem(json.NewDecoder(bytes.NewReader(raw)), nil)
	return item, ok && err == nil
}

func (c *Client) fetchReplicaSets(ctx context.Context) ([]ReplicaSetItem, string, error) {
	out, rv, err := fetchTypedList(ctx, c, "/apis/apps/v1/replicasets", decodeReplicaSetItem)
	if err != nil {
		return nil, "", err
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Namespace != out[j].Namespace {
			return out[i].Namespace < out[j].Namespace
		}
		return out[i].Name < out[j].Name
	})
	return out, rv, nil
}

func (c *Client) fetchHPAs(ctx context.Context) ([]HPAItem, string, error) {
	out, rv, err := fetchTypedList(ctx, c, "/apis/autoscaling/v2/horizontalpodautoscalers", decodeHPAItem)
	if err != nil {
		return nil, "", err
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Namespace != out[j].Namespace {
			return out[i].Namespace < out[j].Namespace
		}
		return out[i].Name < out[j].Name
	})
	return out, rv, nil
}

func (c *Client) fetchPDBs(ctx context.Context) ([]PDBItem, string, error) {
	out, rv, err := fetchTypedList(ctx, c, "/apis/policy/v1/poddisruptionbudgets", decodePDBItem)
	if err != nil {
		return nil, "", err
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Namespace != out[j].Namespace {
			return out[i].Namespace < out[j].Namespace
		}
		return out[i].Name < out[j].Name
	})
	return out, rv, nil
}

func (c *Client) fetchPVs(ctx context.Context) ([]PVItem, string, error) {
	out, rv, err := fetchTypedList(ctx, c, "/api/v1/persistentvolumes", decodePVItem)
	if err != nil {
		return nil, "", err
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].Name < out[j].Name
	})
	return out, rv, nil
}

func (c *Client) fetchStorageClasses(ctx context.Context) ([]StorageClassItem, string, error) {
	out, rv, err := fetchTypedList(ctx, c, "/apis/storage.k8s.io/v1/storageclasses", decodeStorageClassItem)
	if err != nil {
		return nil, "", err
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].Name < out[j].Name
	})
	return out, rv, nil
}
