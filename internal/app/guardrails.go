package app

import (
	"context"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo/ui"
)

// rbacCache is a short-lived, fail-open cache of SelfSubjectAccessReview
// outcomes keyed by context|verb|group|resource|namespace|name.
type rbacCacheEntry struct {
	allowed bool
	reason  string
	expires time.Time
}

type rbacCache struct {
	mu       sync.RWMutex
	mm       map[string]rbacCacheEntry
	inFlight map[string]bool
	ttl      time.Duration
	rev      *ui.Signal[uint64]
}

func newRBACCache() rbacCache {
	return rbacCache{
		mm:       make(map[string]rbacCacheEntry),
		inFlight: make(map[string]bool),
		ttl:      60 * time.Second,
		rev:      ui.NewSignal[uint64](0),
	}
}

func (c *rbacCache) key(ctxName, verb, group, resource, ns, name string) string {
	return ctxName + "|" + verb + "|" + group + "|" + resource + "|" + ns + "|" + name
}

func (c *rbacCache) get(key string) (rbacCacheEntry, bool) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	e, ok := c.mm[key]
	if ok && time.Now().Before(e.expires) {
		return e, true
	}
	return rbacCacheEntry{}, false
}

func (c *rbacCache) set(key string, allowed bool, reason string) {
	c.mu.Lock()
	c.mm[key] = rbacCacheEntry{allowed: allowed, reason: reason, expires: time.Now().Add(c.ttl)}
	delete(c.inFlight, key)
	c.mu.Unlock()
	if c.rev != nil {
		c.rev.Set(c.rev.Peek() + 1)
	}
}

func (c *rbacCache) clear() {
	c.mu.Lock()
	c.mm = make(map[string]rbacCacheEntry)
	c.inFlight = make(map[string]bool)
	c.mu.Unlock()
}

func (c *rbacCache) invalidate() {
	c.clear()
	if c.rev != nil {
		c.rev.Set(c.rev.Peek() + 1)
	}
}

func (a *App) invalidateRBAC() {
	a.rbac.clear()
	if a.uiCtx == nil && !a.hasWindow {
		if a.rbac.rev != nil {
			a.rbac.rev.Set(a.rbac.rev.Peek() + 1)
		}
		return
	}
	a.postUI(func() {
		if a.rbac.rev != nil {
			a.rbac.rev.Set(a.rbac.rev.Peek() + 1)
		}
	})
}

// setTestEntry injects a cache entry directly (for headless tests).
func (c *rbacCache) setTestEntry(key string, allowed bool, reason string) {
	c.set(key, allowed, reason)
}

// matchWildcardPattern reports whether name matches pattern. The pattern
// supports '*' (any run of characters, including '/') and '?' (exactly one
// character). Matching is case-insensitive and treats '/' as a literal
// character (path.Match is intentionally not used).
func matchWildcardPattern(pattern, name string) bool {
	p := []rune(pattern)
	n := []rune(name)
	m, nlen := len(p), len(n)
	dp := make([][]bool, m+1)
	for i := range dp {
		dp[i] = make([]bool, nlen+1)
	}
	dp[0][0] = true
	for i := 1; i <= m; i++ {
		dp[i][0] = p[i-1] == '*' && dp[i-1][0]
		for j := 1; j <= nlen; j++ {
			switch {
			case p[i-1] == '*':
				dp[i][j] = dp[i-1][j] || dp[i][j-1]
			case p[i-1] == '?' || p[i-1] == n[j-1]:
				dp[i][j] = dp[i-1][j-1]
			}
		}
	}
	return dp[m][nlen]
}

// matchContextPatterns reports whether ctxName matches any of the
// comma-separated, trimmed, case-insensitive glob patterns.
func matchContextPatterns(patterns, ctxName string) bool {
	if patterns == "" {
		return false
	}
	ctxLower := strings.ToLower(ctxName)
	for _, part := range strings.Split(patterns, ",") {
		p := strings.TrimSpace(strings.ToLower(part))
		if p == "" {
			continue
		}
		if matchWildcardPattern(p, ctxLower) {
			return true
		}
	}
	return false
}

func (a *App) isContextProtected(ctxName string) bool {
	return matchContextPatterns(a.protectedContexts.Peek(), ctxName)
}

// cleanServerHost strips scheme and path from a server URL so it can be shown
// compactly in a context banner.
func cleanServerHost(server string) string {
	s := strings.TrimSpace(server)
	if s == "" {
		return ""
	}
	s = strings.TrimPrefix(s, "https://")
	s = strings.TrimPrefix(s, "http://")
	if idx := strings.Index(s, "/"); idx >= 0 {
		s = s[:idx]
	}
	return s
}

// contextBannerInfo builds the compact "Context: <name> · <server>" banner and
// reports whether the active context is protected. Empty values fall back to
// "Unknown".
func (a *App) contextBannerInfo(ctxName, server string) (banner string, protected bool) {
	ctxDisp := strings.TrimSpace(ctxName)
	if ctxDisp == "" {
		ctxDisp = "Unknown"
	}
	srvDisp := cleanServerHost(server)
	if srvDisp == "" {
		srvDisp = "Unknown"
	}
	banner = a.tf("ctx.banner", ctxDisp, srvDisp)
	protected = a.isContextProtected(ctxName)
	return banner, protected
}

// blockIfReadOnly returns true (and shows a localized toast) when read-only
// mode is active, so callers can skip the mutation entirely.
func (a *App) blockIfReadOnly(actionLabel string) bool {
	if a.readOnly.Peek() {
		a.toast(a.tf("toast.readOnlyBlocked", actionLabel))
		return true
	}
	return false
}

// computeConfirmRequireText implements the type-to-confirm gating rules:
//   - always require the target name for Namespace, PersistentVolume,
//     CustomResourceDefinition, Node, and HelmRelease (uninstall);
//   - otherwise, in a protected context, destructive confirmations require
//     the context name;
//   - otherwise no typing is required ("").
func (a *App) computeConfirmRequireText(kind, targetName, ctxName string, destructive bool) string {
	if !destructive {
		return ""
	}
	switch strings.ToUpper(strings.TrimSpace(kind)) {
	case "NAMESPACE", "PERSISTENTVOLUME", "CUSTOMRESOURCEDEFINITION", "NODE", "HELMRELEASE":
		return strings.TrimSpace(targetName)
	}
	if destructive && a.isContextProtected(ctxName) {
		return strings.TrimSpace(ctxName)
	}
	return ""
}

// rbacGroupResource maps a Kubernetes apiVersion/kind (or CR instance) to its
// RBAC API group and plural resource name for SelfSubjectAccessReview.
func rbacGroupResource(apiVersion, kind string) (group, resource string) {
	if idx := strings.IndexByte(apiVersion, '/'); idx >= 0 {
		group = apiVersion[:idx]
	}
	switch kind {
	case "Pod":
		return "", "pods"
	case "Node":
		return "", "nodes"
	case "Namespace":
		return "", "namespaces"
	case "Service":
		return "", "services"
	case "ConfigMap":
		return "", "configmaps"
	case "Secret":
		return "", "secrets"
	case "PersistentVolumeClaim":
		return "", "persistentvolumeclaims"
	case "PersistentVolume":
		return "", "persistentvolumes"
	case "Event":
		return "", "events"
	case "Deployment":
		return "apps", "deployments"
	case "StatefulSet":
		return "apps", "statefulsets"
	case "DaemonSet":
		return "apps", "daemonsets"
	case "ReplicaSet":
		return "apps", "replicasets"
	case "Job":
		return "batch", "jobs"
	case "CronJob":
		return "batch", "cronjobs"
	case "Ingress":
		return "networking.k8s.io", "ingresses"
	case "HorizontalPodAutoscaler":
		return "autoscaling", "horizontalpodautoscalers"
	case "PodDisruptionBudget":
		return "policy", "poddisruptionbudgets"
	case "StorageClass":
		return "storage.k8s.io", "storageclasses"
	case "CustomResourceDefinition":
		return "apiextensions.k8s.io", "customresourcedefinitions"
	case "Gateway":
		if group == "" {
			group = "gateway.networking.k8s.io"
		}
		return group, "gateways"
	case "GatewayClass":
		if group == "" {
			group = "gateway.networking.k8s.io"
		}
		return group, "gatewayclasses"
	case "HTTPRoute":
		if group == "" {
			group = "gateway.networking.k8s.io"
		}
		return group, "httproutes"
	case "GRPCRoute":
		if group == "" {
			group = "gateway.networking.k8s.io"
		}
		return group, "grpcroutes"
	case "TLSRoute":
		if group == "" {
			group = "gateway.networking.k8s.io"
		}
		return group, "tlsroutes"
	case "TCPRoute":
		if group == "" {
			group = "gateway.networking.k8s.io"
		}
		return group, "tcproutes"
	case "UDPRoute":
		if group == "" {
			group = "gateway.networking.k8s.io"
		}
		return group, "udproutes"
	default:
		low := strings.ToLower(strings.TrimSpace(kind))
		if strings.HasSuffix(low, "s") {
			return group, low + "es"
		}
		return group, low + "s"
	}
}

// actionDisabledReason reports whether a mutating action is disabled and why.
// Read-only mode takes precedence over RBAC denial. On a cache miss the review
// is fetched asynchronously (fail-open) and the item is not disabled yet.
func (a *App) actionDisabledReason(verb, group, resource, ns, name string) (disabled bool, reason string) {
	if a.readOnly.Get() {
		return true, a.t("rbac.readOnlyTooltip")
	}
	if a.client == nil {
		return false, ""
	}
	ctxName := a.kubeContext.Get()
	key := a.rbac.key(ctxName, verb, group, resource, ns, name)

	// Reactive dependency: re-evaluate when read-only toggles, context switches,
	// or the cache revision bumps (async CanI completion).
	_ = a.rbac.rev.Get()

	if entry, ok := a.rbac.get(key); ok {
		if !entry.allowed {
			return true, a.tf("rbac.notPermitted", entry.reason)
		}
		return false, ""
	}

	a.rbac.mu.Lock()
	if a.rbac.inFlight[key] {
		a.rbac.mu.Unlock()
		return false, ""
	}
	a.rbac.inFlight[key] = true
	a.rbac.mu.Unlock()

	v, g, res, n, nm := verb, group, resource, ns, name
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	a.safeGo("rbac-preflight", func() {
		allowed, reason, err := a.client.CanI(ctx, v, g, res, n, nm)
		if err != nil {
			// Fail-open: review errors/timeouts are treated as allowed/unknown.
			allowed = true
			reason = ""
		}
		a.postUI(func() {
			a.rbac.mu.Lock()
			delete(a.rbac.inFlight, key)
			a.rbac.mu.Unlock()
			a.rbac.set(key, allowed, reason)
		})
	})
	return false, ""
}
