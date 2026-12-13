package kube

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"sync"
	"time"
)

const gatewayAPIGroup = "gateway.networking.k8s.io"

type gatewayRouteSpec struct {
	plural string
	kind   string
}

var gatewayRouteSpecs = []gatewayRouteSpec{
	{plural: "httproutes", kind: "HTTPRoute"},
	{plural: "grpcroutes", kind: "GRPCRoute"},
	{plural: "tlsroutes", kind: "TLSRoute"},
	{plural: "tcproutes", kind: "TCPRoute"},
	{plural: "udproutes", kind: "UDPRoute"},
}

var knownGatewayPlurals = map[string]bool{
	"gatewayclasses": true,
	"gateways":       true,
	"httproutes":     true,
	"grpcroutes":     true,
	"tlsroutes":      true,
	"tcproutes":      true,
	"udproutes":      true,
}

func gatewayVersionRank(ver string) int {
	switch ver {
	case "v1":
		return 100
	case "v1beta1":
		return 80
	case "v1alpha3":
		return 60
	case "v1alpha2":
		return 40
	case "v1alpha1":
		return 20
	default:
		return 10
	}
}

func gatewayListPath(version, plural string) string {
	return fmt.Sprintf("/apis/%s/%s/%s", gatewayAPIGroup, url.PathEscape(version), url.PathEscape(plural))
}

func gatewayAPIVersion(version string) string {
	return gatewayAPIGroup + "/" + version
}

// discoverGatewayVersions inspects /apis/gateway.networking.k8s.io to determine
// whether Kubernetes Gateway API CRDs are installed and which preferred API
// version serves each Gateway API resource (e.g. v1 for Gateway/HTTPRoute,
// v1alpha2 for TCPRoute/UDPRoute).
func (c *Client) discoverGatewayVersions(ctx context.Context) (map[string]string, bool) {
	b, err := c.do(ctx, http.MethodGet, "/apis/"+gatewayAPIGroup)
	if err != nil {
		msg := err.Error()
		if strings.HasPrefix(msg, "HTTP 404:") {
			return nil, false
		}
		// If group discovery is blocked by RBAC (403), probe core v1 endpoints directly.
		if strings.HasPrefix(msg, "HTTP 403:") {
			return c.probeGatewayV1Fallback(ctx)
		}
		return nil, false
	}

	var grp struct {
		Versions []struct {
			GroupVersion string `json:"groupVersion"`
			Version      string `json:"version"`
		} `json:"versions"`
	}
	if err := json.Unmarshal(b, &grp); err != nil || len(grp.Versions) == 0 {
		return nil, false
	}

	seen := make(map[string]bool, len(grp.Versions))
	versions := make([]string, 0, len(grp.Versions))
	for _, v := range grp.Versions {
		ver := strings.TrimSpace(v.Version)
		if ver == "" && strings.Contains(v.GroupVersion, "/") {
			ver = strings.SplitN(v.GroupVersion, "/", 2)[1]
		}
		if ver != "" && !seen[ver] {
			seen[ver] = true
			versions = append(versions, ver)
		}
	}
	sort.Slice(versions, func(i, j int) bool {
		ri, rj := gatewayVersionRank(versions[i]), gatewayVersionRank(versions[j])
		if ri != rj {
			return ri > rj
		}
		return versions[i] > versions[j]
	})

	type resListResult struct {
		ver       string
		resources []string
	}
	results := make([]resListResult, len(versions))
	var wg sync.WaitGroup
	for i, ver := range versions {
		wg.Add(1)
		go func(idx int, v string) {
			defer wg.Done()
			rb, rerr := c.do(ctx, http.MethodGet, "/apis/"+gatewayAPIGroup+"/"+url.PathEscape(v))
			if rerr != nil {
				return
			}
			var rl struct {
				Resources []struct {
					Name string `json:"name"`
				} `json:"resources"`
			}
			if json.Unmarshal(rb, &rl) != nil {
				return
			}
			var plurals []string
			for _, r := range rl.Resources {
				if strings.Contains(r.Name, "/") {
					continue
				}
				if knownGatewayPlurals[r.Name] {
					plurals = append(plurals, r.Name)
				}
			}
			results[idx] = resListResult{ver: v, resources: plurals}
		}(i, ver)
	}
	wg.Wait()

	best := make(map[string]string)
	for _, r := range results {
		for _, plural := range r.resources {
			cur, ok := best[plural]
			if !ok || gatewayVersionRank(r.ver) > gatewayVersionRank(cur) {
				best[plural] = r.ver
			}
		}
	}
	if len(best) == 0 {
		// Group exists (200) even if individual APIResourceList queries were restricted.
		return c.probeGatewayV1Fallback(ctx)
	}
	return best, true
}

func (c *Client) probeGatewayV1Fallback(ctx context.Context) (map[string]string, bool) {
	probes := []struct {
		plural   string
		versions []string
	}{
		{"gatewayclasses", []string{"v1", "v1beta1"}},
		{"gateways", []string{"v1", "v1beta1"}},
		{"httproutes", []string{"v1", "v1beta1"}},
		{"grpcroutes", []string{"v1", "v1alpha2"}},
		{"tlsroutes", []string{"v1", "v1alpha3", "v1alpha2"}},
		{"tcproutes", []string{"v1", "v1alpha2"}},
		{"udproutes", []string{"v1", "v1alpha2"}},
	}
	var (
		mu   sync.Mutex
		wg   sync.WaitGroup
		best = make(map[string]string)
	)
	for _, p := range probes {
		wg.Add(1)
		go func(plural string, vers []string) {
			defer wg.Done()
			for _, v := range vers {
				if _, _, err := c.fetchRawList(ctx, gatewayListPath(v, plural)+"?limit=1"); err == nil {
					mu.Lock()
					best[plural] = v
					mu.Unlock()
					return
				}
			}
		}(p.plural, p.versions)
	}
	wg.Wait()
	return best, len(best) > 0
}

type gatewayFetchResult struct {
	installed bool
	versions  map[string]string
	classes   []GatewayClassItem
	gateways  []GatewayItem
	routes    []GatewayRouteItem
	rvs       map[string]string
}

func (c *Client) fetchGatewaySnapshot(ctx context.Context) gatewayFetchResult {
	vers, installed := c.discoverGatewayVersions(ctx)
	res := gatewayFetchResult{
		installed: installed,
		versions:  vers,
		rvs:       make(map[string]string),
	}
	if !installed || len(vers) == 0 {
		return res
	}

	var (
		mu sync.Mutex
		wg sync.WaitGroup
	)

	if v, ok := vers["gatewayclasses"]; ok {
		wg.Add(1)
		go func(ver string) {
			defer wg.Done()
			items, rv, err := c.fetchGatewayClasses(ctx, ver)
			if err != nil {
				return
			}
			mu.Lock()
			res.classes = items
			res.rvs["gatewayclasses"] = rv
			mu.Unlock()
		}(v)
	}

	if v, ok := vers["gateways"]; ok {
		wg.Add(1)
		go func(ver string) {
			defer wg.Done()
			items, rv, err := c.fetchGateways(ctx, ver)
			if err != nil {
				return
			}
			mu.Lock()
			res.gateways = items
			res.rvs["gateways"] = rv
			mu.Unlock()
		}(v)
	}

	for _, spec := range gatewayRouteSpecs {
		if v, ok := vers[spec.plural]; ok {
			wg.Add(1)
			go func(sp gatewayRouteSpec, ver string) {
				defer wg.Done()
				items, rv, err := c.fetchGatewayRoutes(ctx, ver, sp.plural, sp.kind)
				if err != nil {
					return
				}
				mu.Lock()
				res.routes = append(res.routes, items...)
				res.rvs["gw:"+sp.plural] = rv
				mu.Unlock()
			}(spec, v)
		}
	}

	wg.Wait()

	sort.Slice(res.classes, func(i, j int) bool {
		return res.classes[i].Name < res.classes[j].Name
	})
	sort.Slice(res.gateways, func(i, j int) bool {
		if res.gateways[i].Namespace != res.gateways[j].Namespace {
			return res.gateways[i].Namespace < res.gateways[j].Namespace
		}
		return res.gateways[i].Name < res.gateways[j].Name
	})
	sort.Slice(res.routes, func(i, j int) bool {
		if res.routes[i].Namespace != res.routes[j].Namespace {
			return res.routes[i].Namespace < res.routes[j].Namespace
		}
		if res.routes[i].Kind != res.routes[j].Kind {
			return res.routes[i].Kind < res.routes[j].Kind
		}
		return res.routes[i].Name < res.routes[j].Name
	})

	return res
}

// --- List Fetchers ---

func (c *Client) fetchGatewayClasses(ctx context.Context, version string) ([]GatewayClassItem, string, error) {
	items, rv, err := c.fetchRawList(ctx, gatewayListPath(version, "gatewayclasses"))
	if err != nil {
		return nil, "", err
	}
	apiVer := gatewayAPIVersion(version)
	out := make([]GatewayClassItem, 0, len(items))
	for _, raw := range items {
		if it, ok := parseGatewayClassItem(raw, apiVer); ok {
			out = append(out, it)
		}
	}
	return out, rv, nil
}

func (c *Client) fetchGateways(ctx context.Context, version string) ([]GatewayItem, string, error) {
	items, rv, err := c.fetchRawList(ctx, gatewayListPath(version, "gateways"))
	if err != nil {
		return nil, "", err
	}
	apiVer := gatewayAPIVersion(version)
	out := make([]GatewayItem, 0, len(items))
	for _, raw := range items {
		if it, ok := parseGatewayItem(raw, apiVer); ok {
			out = append(out, it)
		}
	}
	return out, rv, nil
}

func (c *Client) fetchGatewayRoutes(ctx context.Context, version, plural, kind string) ([]GatewayRouteItem, string, error) {
	items, rv, err := c.fetchRawList(ctx, gatewayListPath(version, plural))
	if err != nil {
		return nil, "", err
	}
	apiVer := gatewayAPIVersion(version)
	out := make([]GatewayRouteItem, 0, len(items))
	for _, raw := range items {
		if it, ok := parseGatewayRouteItem(raw, kind, apiVer); ok {
			out = append(out, it)
		}
	}
	return out, rv, nil
}

// --- Pure Resource Item Parsers (shared by LIST and WATCH) ---

func ensureGVKJSON(raw json.RawMessage, apiVersion, kind string) string {
	var obj map[string]any
	if err := json.Unmarshal(raw, &obj); err != nil {
		return prettyJSON(raw)
	}
	changed := false
	if v, _ := obj["apiVersion"].(string); v == "" && apiVersion != "" {
		obj["apiVersion"] = apiVersion
		changed = true
	}
	if v, _ := obj["kind"].(string); v == "" && kind != "" {
		obj["kind"] = kind
		changed = true
	}
	if !changed {
		return string(raw)
	}
	b, err := json.Marshal(obj)
	if err != nil {
		return string(raw)
	}
	return string(b)
}

func parseGatewayClassItem(raw json.RawMessage, defaultAPIVersion string) (GatewayClassItem, bool) {
	var gc struct {
		APIVersion string `json:"apiVersion"`
		Metadata   struct {
			Name              string    `json:"name"`
			CreationTimestamp time.Time `json:"creationTimestamp"`
		} `json:"metadata"`
		Spec struct {
			ControllerName string `json:"controllerName"`
			Description    string `json:"description"`
		} `json:"spec"`
		Status struct {
			Conditions []struct {
				Type   string `json:"type"`
				Status string `json:"status"`
				Reason string `json:"reason"`
			} `json:"conditions"`
		} `json:"status"`
	}
	if json.Unmarshal(raw, &gc) != nil || gc.Metadata.Name == "" {
		return GatewayClassItem{}, false
	}
	apiVer := gc.APIVersion
	if apiVer == "" {
		apiVer = defaultAPIVersion
	}
	status := "Pending"
	for _, cond := range gc.Status.Conditions {
		if cond.Type == "Accepted" {
			switch cond.Status {
			case "True":
				status = "Accepted"
			case "False":
				if cond.Reason != "" {
					status = cond.Reason
				} else {
					status = "NotAccepted"
				}
			default:
				status = "Unknown"
			}
			break
		}
	}
	desc := strings.TrimSpace(gc.Spec.Description)
	if desc == "" {
		desc = "-"
	}
	ctrl := strings.TrimSpace(gc.Spec.ControllerName)
	if ctrl == "" {
		ctrl = "-"
	}
	return GatewayClassItem{
		Name:        gc.Metadata.Name,
		Controller:  ctrl,
		Description: desc,
		Status:      status,
		APIVersion:  apiVer,
		CreatedAt:   gc.Metadata.CreationTimestamp,
		Age:         FormatAge(gc.Metadata.CreationTimestamp),
		RawJSON:     ensureGVKJSON(raw, apiVer, "GatewayClass"),
	}, true
}

func parseGatewayItem(raw json.RawMessage, defaultAPIVersion string) (GatewayItem, bool) {
	var gw struct {
		APIVersion string `json:"apiVersion"`
		Metadata   struct {
			Name              string            `json:"name"`
			Namespace         string            `json:"namespace"`
			Labels            map[string]string `json:"labels"`
			Annotations       map[string]string `json:"annotations"`
			CreationTimestamp time.Time         `json:"creationTimestamp"`
		} `json:"metadata"`
		Spec struct {
			GatewayClassName string `json:"gatewayClassName"`
			Listeners        []struct {
				Name     string `json:"name"`
				Hostname string `json:"hostname"`
				Port     int    `json:"port"`
				Protocol string `json:"protocol"`
			} `json:"listeners"`
		} `json:"spec"`
		Status struct {
			Addresses []struct {
				Type  string `json:"type"`
				Value string `json:"value"`
			} `json:"addresses"`
			Conditions []struct {
				Type   string `json:"type"`
				Status string `json:"status"`
				Reason string `json:"reason"`
			} `json:"conditions"`
			Listeners []struct {
				Name           string `json:"name"`
				AttachedRoutes int    `json:"attachedRoutes"`
			} `json:"listeners"`
		} `json:"status"`
	}
	if json.Unmarshal(raw, &gw) != nil || gw.Metadata.Name == "" {
		return GatewayItem{}, false
	}
	apiVer := gw.APIVersion
	if apiVer == "" {
		apiVer = defaultAPIVersion
	}
	cls := strings.TrimSpace(gw.Spec.GatewayClassName)
	if cls == "" {
		cls = "<none>"
	}

	var listeners []string
	for _, l := range gw.Spec.Listeners {
		proto := l.Protocol
		if proto == "" {
			proto = "TCP"
		}
		entry := fmt.Sprintf("%d/%s", l.Port, proto)
		if l.Hostname != "" {
			entry += " (" + l.Hostname + ")"
		}
		listeners = append(listeners, entry)
	}
	listenerStr := "<none>"
	if len(listeners) > 0 {
		listenerStr = strings.Join(listeners, ", ")
	}

	var addrs []string
	for _, a := range gw.Status.Addresses {
		if a.Value != "" {
			addrs = append(addrs, a.Value)
		}
	}
	addrStr := "<pending>"
	if len(addrs) > 0 {
		addrStr = strings.Join(addrs, ", ")
	}

	attached := 0
	for _, sl := range gw.Status.Listeners {
		attached += sl.AttachedRoutes
	}

	var (
		acceptedStatus, acceptedReason     string
		programmedStatus, programmedReason string
		readyStatus                        string
	)
	for _, cond := range gw.Status.Conditions {
		switch cond.Type {
		case "Accepted":
			acceptedStatus, acceptedReason = cond.Status, cond.Reason
		case "Programmed":
			programmedStatus, programmedReason = cond.Status, cond.Reason
		case "Ready":
			readyStatus = cond.Status
		}
	}
	status := "Pending"
	switch {
	case acceptedStatus == "False":
		if acceptedReason != "" {
			status = acceptedReason
		} else {
			status = "NotAccepted"
		}
	case programmedStatus == "True" || readyStatus == "True":
		status = "Programmed"
	case programmedStatus == "False":
		if programmedReason != "" {
			status = programmedReason
		} else {
			status = "NotProgrammed"
		}
	case acceptedStatus == "True":
		status = "Accepted"
	}

	return GatewayItem{
		Name:           gw.Metadata.Name,
		Namespace:      gw.Metadata.Namespace,
		Class:          cls,
		Listeners:      listenerStr,
		Addresses:      addrStr,
		AttachedRoutes: attached,
		Status:         status,
		APIVersion:     apiVer,
		HelmRelease:    extractHelmRelease(gw.Metadata.Labels, gw.Metadata.Annotations),
		CreatedAt:      gw.Metadata.CreationTimestamp,
		Age:            FormatAge(gw.Metadata.CreationTimestamp),
		RawJSON:        ensureGVKJSON(raw, apiVer, "Gateway"),
	}, true
}

func parseGatewayRouteItem(raw json.RawMessage, defaultKind, defaultAPIVersion string) (GatewayRouteItem, bool) {
	var rt struct {
		APIVersion string `json:"apiVersion"`
		Kind       string `json:"kind"`
		Metadata   struct {
			Name              string            `json:"name"`
			Namespace         string            `json:"namespace"`
			Labels            map[string]string `json:"labels"`
			Annotations       map[string]string `json:"annotations"`
			CreationTimestamp time.Time         `json:"creationTimestamp"`
		} `json:"metadata"`
		Spec struct {
			ParentRefs []struct {
				Namespace   string `json:"namespace"`
				Name        string `json:"name"`
				SectionName string `json:"sectionName"`
				Port        *int   `json:"port"`
			} `json:"parentRefs"`
			Hostnames []string `json:"hostnames"`
			Rules     []struct {
				BackendRefs []struct {
					Kind      string `json:"kind"`
					Namespace string `json:"namespace"`
					Name      string `json:"name"`
					Port      *int   `json:"port"`
				} `json:"backendRefs"`
			} `json:"rules"`
		} `json:"spec"`
		Status struct {
			Parents []struct {
				Conditions []struct {
					Type   string `json:"type"`
					Status string `json:"status"`
					Reason string `json:"reason"`
				} `json:"conditions"`
			} `json:"parents"`
		} `json:"status"`
	}
	if json.Unmarshal(raw, &rt) != nil || rt.Metadata.Name == "" {
		return GatewayRouteItem{}, false
	}
	kind := rt.Kind
	if kind == "" {
		kind = defaultKind
	}
	apiVer := rt.APIVersion
	if apiVer == "" {
		apiVer = defaultAPIVersion
	}

	var parents []string
	for _, p := range rt.Spec.ParentRefs {
		if p.Name == "" {
			continue
		}
		ref := p.Name
		if p.Namespace != "" && p.Namespace != rt.Metadata.Namespace {
			ref = p.Namespace + "/" + p.Name
		}
		if p.SectionName != "" {
			ref += ":" + p.SectionName
		} else if p.Port != nil && *p.Port > 0 {
			ref += fmt.Sprintf(":%d", *p.Port)
		}
		parents = append(parents, ref)
	}
	parentStr := "<none>"
	if len(parents) > 0 {
		parentStr = strings.Join(parents, ", ")
	}

	hostStr := "*"
	if len(rt.Spec.Hostnames) > 0 {
		hostStr = strings.Join(rt.Spec.Hostnames, ", ")
	} else if kind == "TCPRoute" || kind == "UDPRoute" {
		hostStr = "-"
	}

	seenBackends := make(map[string]bool)
	var backends []string
	for _, rule := range rt.Spec.Rules {
		for _, b := range rule.BackendRefs {
			if b.Name == "" {
				continue
			}
			entry := b.Name
			if b.Namespace != "" && b.Namespace != rt.Metadata.Namespace {
				entry = b.Namespace + "/" + entry
			}
			if b.Kind != "" && b.Kind != "Service" {
				entry = b.Kind + "/" + entry
			}
			if b.Port != nil && *b.Port > 0 {
				entry += fmt.Sprintf(":%d", *b.Port)
			}
			if !seenBackends[entry] {
				seenBackends[entry] = true
				backends = append(backends, entry)
			}
		}
	}
	backendStr := "<none>"
	if len(backends) > 0 {
		backendStr = strings.Join(backends, ", ")
	}

	status := "Pending"
	if len(rt.Status.Parents) > 0 {
		var (
			acceptedCount     int
			notAcceptedReason string
			unresolvedReason  string
		)
		for _, p := range rt.Status.Parents {
			for _, cond := range p.Conditions {
				switch cond.Type {
				case "Accepted":
					if cond.Status == "True" {
						acceptedCount++
					} else if cond.Status == "False" && notAcceptedReason == "" {
						if cond.Reason != "" {
							notAcceptedReason = cond.Reason
						} else {
							notAcceptedReason = "NotAccepted"
						}
					}
				case "ResolvedRefs":
					if cond.Status == "False" && unresolvedReason == "" {
						if cond.Reason != "" {
							unresolvedReason = cond.Reason
						} else {
							unresolvedReason = "UnresolvedRefs"
						}
					}
				}
			}
		}
		switch {
		case notAcceptedReason != "":
			status = notAcceptedReason
		case unresolvedReason != "":
			status = unresolvedReason
		case acceptedCount > 0:
			status = "Accepted"
		}
	}

	return GatewayRouteItem{
		Key:        kind + "/" + rt.Metadata.Namespace + "/" + rt.Metadata.Name,
		Kind:       kind,
		Name:       rt.Metadata.Name,
		Namespace:  rt.Metadata.Namespace,
		ParentRefs: parentStr,
		Hostnames:  hostStr,
		Backends:   backendStr,
		Status:      status,
		APIVersion:  apiVer,
		HelmRelease: extractHelmRelease(rt.Metadata.Labels, rt.Metadata.Annotations),
		CreatedAt:   rt.Metadata.CreationTimestamp,
		Age:        FormatAge(rt.Metadata.CreationTimestamp),
		RawJSON:    ensureGVKJSON(raw, apiVer, kind),
	}, true
}
