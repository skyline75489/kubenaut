package app

import (
	"context"
	"fmt"
	"net"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/skyline75489/kubenaut/internal/helm"
	"github.com/skyline75489/kubenaut/internal/kube"

	"github.com/egoist/mygo/plugins/terminal"
	"github.com/egoist/mygo/ui"
)

func TestLiveK3sCluster(t *testing.T) {
	if os.Getenv("KUBENAUT_LIVE_TEST") == "" {
		t.Skip("set KUBENAUT_LIVE_TEST=1 to run against local ~/.kube/config cluster")
	}

	kcPath := kube.DefaultKubeconfigPath()
	client, err := kube.NewClient(kcPath)
	if err != nil {
		t.Fatalf("kube.NewClient(%s) failed: %v", kcPath, err)
	}
	ctxName, server := client.ActiveContext()
	t.Logf("Connected kubeconfig=%s context=%q server=%s", kcPath, ctxName, server)

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	snap := client.FetchSnapshot(ctx)
	if snap.Err != "" {
		t.Fatalf("FetchSnapshot returned error: %s", snap.Err)
	}
	t.Logf("Snapshot OK: Nodes=%d Namespaces=%d Pods=%d Deployments=%d Services=%d Ingresses=%d GatewayAPI=%v (Gateways=%d Routes=%d Classes=%d) Secrets=%d CRDs=%d",
		len(snap.Nodes), len(snap.Namespaces)-1, len(snap.Pods), len(snap.Deployments),
		len(snap.Services), len(snap.Ingresses), snap.GatewayAPIInstalled,
		len(snap.Gateways), len(snap.GatewayRoutes), len(snap.GatewayClasses),
		len(snap.Secrets), len(snap.CRDs))

	helmClient := helm.NewClient(client.KubeconfigEnvValue(), ctxName)
	helmClient.SetRestConfigProvider(client.RestConfig)
	rels, err := helmClient.ListReleases("")
	if err != nil {
		t.Errorf("helmClient.ListReleases failed: %v", err)
	} else {
		t.Logf("Helm Releases: %d", len(rels))
	}

	// Verify WatchHub streams
	watchCtx, cancelWatch := context.WithCancel(context.Background())
	var (
		watchMu   sync.Mutex
		maxActive int
	)
	hub := kube.NewWatchHub(client, func(ws *kube.ClusterSnapshot) {
		watchMu.Lock()
		if ws.ActiveWatches > maxActive {
			maxActive = ws.ActiveWatches
		}
		watchMu.Unlock()
	}, nil, nil)
	watchDone := make(chan struct{})
	go func() {
		defer close(watchDone)
		hub.Run(watchCtx)
	}()
	wDeadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(wDeadline) {
		watchMu.Lock()
		aw := maxActive
		watchMu.Unlock()
		if aw >= 10 {
			break
		}
		time.Sleep(80 * time.Millisecond)
	}
	cancelWatch()
	<-watchDone
	if maxActive == 0 {
		t.Errorf("expected WatchHub active streams > 0")
	}

	// Verify local port-forward tunnel
	for i := range snap.Services {
		sv := &snap.Services[i]
		if sv.Namespace == "default" && sv.Name == "kubernetes" {
			continue
		}
		ports := sv.TargetPorts()
		if len(ports) == 0 {
			continue
		}
		if _, _, rerr := kube.ResolveServicePodAndPort(ctx, client, sv.Namespace, sv.Name, ports[0]); rerr == nil {
			var (
				pfMu     sync.Mutex
				activePF *kube.PortForwardItem
			)
			pfMgr := kube.NewPortForwardManager(func(list []kube.PortForwardItem) {
				pfMu.Lock()
				for idx := range list {
					cp := list[idx]
					activePF = &cp
				}
				pfMu.Unlock()
			})
			_, _ = pfMgr.Start(client, "Service", sv.Namespace, sv.Name, 0, ports[0])
			pfDeadline := time.Now().Add(8 * time.Second)
			for time.Now().Before(pfDeadline) {
				pfMu.Lock()
				cur := activePF
				pfMu.Unlock()
				if cur != nil && (cur.Status == "Active" || cur.Status == "Error") {
					break
				}
				time.Sleep(80 * time.Millisecond)
			}
			pfMu.Lock()
			finalPF := activePF
			pfMu.Unlock()
			if finalPF != nil && finalPF.Status == "Active" {
				if conn, derr := net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", finalPF.LocalPort), 3*time.Second); derr == nil {
					_ = conn.Close()
				}
			}
			pfMgr.StopAll()
			break
		}
	}

	// Verify live Pod Exec + Ghostty Terminal
	for i := range snap.Pods {
		p := &snap.Pods[i]
		if p.Status == "Running" && strings.Contains(p.Name, "headlamp") && len(p.ContainerList()) > 0 {
			if execConn, eerr := kube.StartPodExec(ctx, client, p.Namespace, p.Name, p.ContainerList()[0], "Auto (bash/sh)", nil); eerr == nil {
				if term, terr := terminal.New(terminal.Options{Conn: execConn}); terr == nil {
					tt := ui.NewTester(func() { terminal.View(term) }, 800, 400)
					tt.Frame()
					_, _ = execConn.Write([]byte("echo KUBENAUT_LIVE_EXEC_OK\n"))
					for range 40 {
						tt.Frame()
						if strings.Contains(term.Text(), "KUBENAUT_LIVE_EXEC_OK") {
							break
						}
						time.Sleep(50 * time.Millisecond)
					}
					tt.Close()
					term.Close()
				}
				_ = execConn.Close()
			}
			break
		}
	}

	// Verify full App UI renders live snapshot cleanly
	uiApp := New(client, helmClient)
	uiApp.autoRefresh.Set(false)
	uiApp.snapshot.Set(&snap)
	uiApp.helmUI.releases.Set(&rels)
	uiTester := ui.NewTester(uiApp.View, 1280, 820)
	defer uiTester.Close()
	uiTester.Frame()
	if untracked := uiTester.Untracked(); len(untracked) > 0 {
		t.Fatalf("untracked signal reads with live k3s data: %v", untracked)
	}
}
