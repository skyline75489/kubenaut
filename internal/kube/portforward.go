package kube

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"k8s.io/client-go/tools/portforward"
	"k8s.io/client-go/transport/spdy"
	"k8s.io/streaming/pkg/httpstream"
)

type PortForwardItem struct {
	ID         string
	TargetKind string // "Pod" or "Service"
	Namespace  string
	TargetName string
	PodName    string
	LocalPort  int
	RemotePort int
	Status     string // "Starting", "Active", "Error"
	ErrorMsg   string
	StartedAt  time.Time
}

func (pf PortForwardItem) LocalAddress() string {
	if pf.LocalPort <= 0 {
		return "127.0.0.1:..."
	}
	return fmt.Sprintf("127.0.0.1:%d", pf.LocalPort)
}

func (pf PortForwardItem) LocalURL() string {
	if pf.LocalPort <= 0 {
		return ""
	}
	scheme := "http"
	if pf.RemotePort == 443 || pf.RemotePort == 8443 || pf.RemotePort == 6443 {
		scheme = "https"
	}
	return fmt.Sprintf("%s://127.0.0.1:%d", scheme, pf.LocalPort)
}

func (pf PortForwardItem) TargetDisplay() string {
	if pf.TargetKind == "Service" && pf.PodName != "" {
		return fmt.Sprintf("Service/%s → %s", pf.TargetName, pf.PodName)
	}
	return fmt.Sprintf("%s/%s", pf.TargetKind, pf.TargetName)
}

type activeForwardEntry struct {
	item   PortForwardItem
	stopCh chan struct{}
	closed bool
}

type PortForwardManager struct {
	mu       sync.Mutex
	seq      atomic.Uint64
	entries  map[string]*activeForwardEntry
	onChange func([]PortForwardItem)
}

func NewPortForwardManager(onChange func([]PortForwardItem)) *PortForwardManager {
	return &PortForwardManager{
		entries:  make(map[string]*activeForwardEntry),
		onChange: onChange,
	}
}

func (m *PortForwardManager) snapshotLocked() []PortForwardItem {
	out := make([]PortForwardItem, 0, len(m.entries))
	for _, e := range m.entries {
		out = append(out, e.item)
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].StartedAt.Before(out[j].StartedAt)
	})
	return out
}

func (m *PortForwardManager) notify() {
	m.mu.Lock()
	list := m.snapshotLocked()
	cb := m.onChange
	m.mu.Unlock()
	if cb != nil {
		cb(list)
	}
}

func (m *PortForwardManager) Stop(id string) {
	m.mu.Lock()
	e, ok := m.entries[id]
	if ok {
		if !e.closed {
			e.closed = true
			close(e.stopCh)
		}
		delete(m.entries, id)
	}
	m.mu.Unlock()
	if ok {
		m.notify()
	}
}

func (m *PortForwardManager) StopAll() {
	m.mu.Lock()
	for id, e := range m.entries {
		if !e.closed {
			e.closed = true
			close(e.stopCh)
		}
		delete(m.entries, id)
	}
	m.mu.Unlock()
	m.notify()
}

func (m *PortForwardManager) Start(
	client *Client,
	targetKind, namespace, targetName string,
	localPort, remotePort int,
) (string, error) {
	if client == nil {
		return "", fmt.Errorf("no Kubernetes client configured")
	}
	if remotePort <= 0 || remotePort > 65535 {
		return "", fmt.Errorf("remote port must be between 1 and 65535")
	}
	if localPort < 0 || localPort > 65535 {
		return "", fmt.Errorf("local port must be between 0 (auto) and 65535")
	}
	if namespace == "" || namespace == "All Namespaces" {
		namespace = "default"
	}

	id := fmt.Sprintf("pf-%d", m.seq.Add(1))
	stopCh := make(chan struct{})
	entry := &activeForwardEntry{
		stopCh: stopCh,
		item: PortForwardItem{
			ID:         id,
			TargetKind: targetKind,
			Namespace:  namespace,
			TargetName: targetName,
			LocalPort:  localPort,
			RemotePort: remotePort,
			Status:     "Starting",
			StartedAt:  time.Now(),
		},
	}

	m.mu.Lock()
	m.entries[id] = entry
	m.mu.Unlock()
	m.notify()

	go func() {
		defer recoverGoroutine("port-forward-session")
		m.runForwardSession(client, id, stopCh)
	}()
	return id, nil
}

func (m *PortForwardManager) setError(id string, err error) {
	m.mu.Lock()
	if e, ok := m.entries[id]; ok {
		e.item.Status = "Error"
		e.item.ErrorMsg = err.Error()
	}
	m.mu.Unlock()
	m.notify()
}

func (m *PortForwardManager) runForwardSession(client *Client, id string, stopCh chan struct{}) {
	m.mu.Lock()
	e, ok := m.entries[id]
	if !ok {
		m.mu.Unlock()
		return
	}
	item := e.item
	m.mu.Unlock()

	podName := item.TargetName
	targetPodPort := item.RemotePort

	if item.TargetKind == "Service" {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		resolvedPod, resolvedPort, err := ResolveServicePodAndPort(ctx, client, item.Namespace, item.TargetName, item.RemotePort)
		cancel()
		if err != nil {
			m.setError(id, err)
			return
		}
		podName = resolvedPod
		targetPodPort = resolvedPort

		m.mu.Lock()
		if cur, exists := m.entries[id]; exists {
			cur.item.PodName = podName
		}
		m.mu.Unlock()
		m.notify()
	} else {
		m.mu.Lock()
		if cur, exists := m.entries[id]; exists {
			cur.item.PodName = podName
		}
		m.mu.Unlock()
	}

	restCfg, err := client.RestConfig()
	if err != nil {
		m.setError(id, err)
		return
	}

	pfURL, err := url.Parse(strings.TrimRight(restCfg.Host, "/"))
	if err != nil {
		m.setError(id, err)
		return
	}
	pfURL.Path = strings.TrimRight(pfURL.Path, "/") + fmt.Sprintf("/api/v1/namespaces/%s/pods/%s/portforward",
		url.PathEscape(item.Namespace), url.PathEscape(podName))

	transport, upgrader, err := spdy.RoundTripperFor(restCfg)
	if err != nil {
		m.setError(id, err)
		return
	}
	spdyDialer := spdy.NewDialerForStreaming(upgrader, &http.Client{Transport: transport}, http.MethodPost, pfURL)
	var dialer httpstream.Dialer = spdyDialer
	if wsDialer, wsErr := portforward.NewSPDYOverWebsocketDialerForStreaming(pfURL, restCfg); wsErr == nil {
		dialer = portforward.NewFallbackDialerForStreaming(wsDialer, spdyDialer, func(err error) bool {
			return httpstream.IsUpgradeFailure(err) || httpstream.IsHTTPSProxyError(err)
		})
	}

	readyCh := make(chan struct{})
	var errBuf bytes.Buffer
	portSpec := fmt.Sprintf("%d:%d", item.LocalPort, targetPodPort)
	fw, err := portforward.NewOnAddressesForStreaming(dialer, []string{"127.0.0.1"}, []string{portSpec}, stopCh, readyCh, io.Discard, &errBuf)
	if err != nil {
		m.setError(id, err)
		return
	}

	go func() {
		defer recoverGoroutine("port-forward-ready")
		<-readyCh
		boundLocal := item.LocalPort
		if ports, perr := fw.GetPorts(); perr == nil && len(ports) > 0 {
			boundLocal = int(ports[0].Local)
		}
		m.mu.Lock()
		if cur, exists := m.entries[id]; exists {
			cur.item.LocalPort = boundLocal
			cur.item.Status = "Active"
			cur.item.ErrorMsg = ""
		}
		m.mu.Unlock()
		m.notify()
	}()

	if runErr := fw.ForwardPorts(); runErr != nil {
		select {
		case <-stopCh:
			return
		default:
			msg := runErr.Error()
			if extra := strings.TrimSpace(errBuf.String()); extra != "" {
				msg += ": " + extra
			}
			m.setError(id, fmt.Errorf("%s", msg))
		}
	}
}

// ResolveServicePodAndPort resolves a Service's selector + servicePort into a running Pod name and container port.
func ResolveServicePodAndPort(ctx context.Context, client *Client, namespace, svcName string, svcPort int) (string, int, error) {
	svcPath := fmt.Sprintf("/api/v1/namespaces/%s/services/%s", url.PathEscape(namespace), url.PathEscape(svcName))
	rawSvc, err := client.do(ctx, http.MethodGet, svcPath)
	if err != nil {
		return "", 0, fmt.Errorf("get service %s/%s: %w", namespace, svcName, err)
	}

	var svc struct {
		Spec struct {
			Selector map[string]string `json:"selector"`
			Ports    []struct {
				Port       int `json:"port"`
				TargetPort any `json:"targetPort"`
			} `json:"ports"`
		} `json:"spec"`
	}
	if err := json.Unmarshal(rawSvc, &svc); err != nil {
		return "", 0, fmt.Errorf("parse service: %w", err)
	}
	if len(svc.Spec.Selector) == 0 {
		return "", 0, fmt.Errorf("service %s/%s has no pod selector", namespace, svcName)
	}

	targetPortInt := svcPort
	targetPortName := ""
	for _, pt := range svc.Spec.Ports {
		if pt.Port == svcPort {
			switch v := pt.TargetPort.(type) {
			case float64:
				if int(v) > 0 {
					targetPortInt = int(v)
				}
			case string:
				if n, nerr := strconv.Atoi(v); nerr == nil && n > 0 {
					targetPortInt = n
				} else if v != "" {
					targetPortName = v
				}
			}
			break
		}
	}

	var selParts []string
	for k, v := range svc.Spec.Selector {
		selParts = append(selParts, k+"="+v)
	}
	sort.Strings(selParts)
	podsPath := fmt.Sprintf("/api/v1/namespaces/%s/pods?labelSelector=%s",
		url.PathEscape(namespace), url.QueryEscape(strings.Join(selParts, ",")))

	var chosenPod string
	var fallbackPod string
	matchedCount := 0
	_, err = client.streamKubeList(ctx, podsPath, func(dec *json.Decoder, _ stringInterner) error {
		var p struct {
			Metadata struct {
				Name              string     `json:"name"`
				DeletionTimestamp *time.Time `json:"deletionTimestamp"`
			} `json:"metadata"`
			Spec struct {
				Containers []struct {
					Ports []struct {
						Name          string `json:"name"`
						ContainerPort int    `json:"containerPort"`
					} `json:"ports"`
				} `json:"containers"`
			} `json:"spec"`
			Status struct {
				Phase      string `json:"phase"`
				Conditions []struct {
					Type   string `json:"type"`
					Status string `json:"status"`
				} `json:"conditions"`
			} `json:"status"`
		}
		if derr := dec.Decode(&p); derr != nil {
			if isFatalDecodeErr(ctx, derr) {
				return derr
			}
			return nil
		}
		matchedCount++
		if chosenPod != "" || p.Metadata.DeletionTimestamp != nil {
			return nil
		}
		if fallbackPod == "" && p.Status.Phase == "Running" {
			fallbackPod = p.Metadata.Name
		}
		isReady := false
		for _, cond := range p.Status.Conditions {
			if cond.Type == "Ready" && cond.Status == "True" {
				isReady = true
				break
			}
		}
		if p.Status.Phase == "Running" && isReady {
			chosenPod = p.Metadata.Name
			if targetPortName != "" {
				for _, c := range p.Spec.Containers {
					for _, cp := range c.Ports {
						if cp.Name == targetPortName && cp.ContainerPort > 0 {
							targetPortInt = cp.ContainerPort
						}
					}
				}
			}
		}
		return nil
	})
	if err != nil {
		return "", 0, fmt.Errorf("list backing pods: %w", err)
	}
	if matchedCount == 0 {
		return "", 0, fmt.Errorf("no pods match selector for service %s/%s", namespace, svcName)
	}

	if chosenPod == "" {
		chosenPod = fallbackPod
	}
	if chosenPod == "" {
		return "", 0, fmt.Errorf("no running pods found for service %s/%s", namespace, svcName)
	}
	return chosenPod, targetPortInt, nil
}

// ExtractTargetPorts extracts declared containerPort / service port numbers from a Pod or Service RawJSON.
func ExtractTargetPorts(rawJSON string) []int {
	if strings.TrimSpace(rawJSON) == "" {
		return nil
	}
	var obj struct {
		Spec struct {
			Ports []struct {
				Port int `json:"port"`
			} `json:"ports"`
			Containers []struct {
				Ports []struct {
					ContainerPort int `json:"containerPort"`
				} `json:"ports"`
			} `json:"containers"`
		} `json:"spec"`
	}
	if json.Unmarshal([]byte(rawJSON), &obj) != nil {
		return nil
	}
	seen := map[int]bool{}
	var out []int
	for _, sp := range obj.Spec.Ports {
		if sp.Port > 0 && !seen[sp.Port] {
			seen[sp.Port] = true
			out = append(out, sp.Port)
		}
	}
	for _, c := range obj.Spec.Containers {
		for _, cp := range c.Ports {
			if cp.ContainerPort > 0 && !seen[cp.ContainerPort] {
				seen[cp.ContainerPort] = true
				out = append(out, cp.ContainerPort)
			}
		}
	}
	sort.Ints(out)
	return out
}
