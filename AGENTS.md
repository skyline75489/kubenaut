# AGENTS.md — Kubenaut

## Overview
**Kubenaut** is a generic, cross-platform, native Kubernetes & Helm desktop client written in pure Go using [`github.com/egoist/mygo`](https://github.com/egoist/mygo) (native GPU-drawn UI via `mygo/ui`, `mygo/style`, and Ghostty-powered `mygo/plugins/terminal`) and the official Helm Go SDK (`helm.sh/helm/v3`).

### Design Principles
- **Generic Kubernetes client**: Works with any standard Kubernetes cluster via `$KUBECONFIG` (supports multiple merged files, live context switching, client certs, bearer/file tokens, basic auth, and `exec` credential plugins) or `~/.kube/config`.
- **Real-time Kubernetes Watch & Log Streaming**: Multiplexed `?watch=true` informer streams (`WatchHub`) with automatic `410 Gone` re-list recovery, coalesced 100ms UI updates, instant Helm secret reactivity, and live `follow=true` pod log tailing (`ScrollView.FollowEnd()`).
- **Interactive Pod Shell & Port Forwarding**: Native Ghostty VT terminal (`mygo/plugins/terminal`) bridged to Kubernetes `pods/exec` (WebSocket v5 + SPDY fallback + TTY resize), plus a built-in local TCP Port-Forwarding manager (`127.0.0.1` tunnels for both Pods and Services).
- **First-class Helm SDK integration**: Uses `helm.sh/helm/v3` directly in Go (no `helm` CLI binary dependency) for release inspection, values/manifest/notes viewing, revision history & unified diffs, install, upgrade, rollback, uninstall, and HTTP/OCI chart repository management.
- **Modern Cross-Platform Embedded Titlebar**: Uses `mygo.TitleBarHidden` + `ui.Current().TitleBar()` + `.DragWindow()` across Windows (DWM shadow, rounded corners, Snap Layouts), macOS (vertically centered traffic lights), and Linux (GTK header buttons).
- **Pure Go (`CGO_ENABLED=0`)**: Single native binary, fast startup, low memory footprint.

## Repository Layout
```text
kubenaut/
├── main.go                       # Entrypoint: CLI flags, client wiring, embedded-titlebar window & App.Run
├── go.mod / go.sum               # Go 1.27.3+ module (mygo, helm/v3, client-go, yaml.v3)
└── internal/
    ├── brand/                    # Single source of truth for app name, slug & derived identifiers
    │   └── brand.go              # Name, Slug, FieldManager, PrefStorageKey, TrayID, TempFilePrefix, KubeconfigDir, LogDir
    ├── crashlog/                 # Bounded per-user crash report writer (shared by app, main & kube workers)
    │   └── crashlog.go           # Timestamped report formatting, 128 KiB rotation, path override for tests
    ├── kube/                     # Kubernetes API, Kubeconfig, Watch, Exec & Port-Forwarding (zero Helm/UI deps)
    │   ├── types.go              # Comparable resource models & ClusterSnapshot
    │   ├── config.go             # Multi-file $KUBECONFIG loader, SwitchContext, auth, RestConfig & Windows kubelogin coalescing
    │   ├── fetch.go              # Concurrent FetchSnapshot, shared LIST/WATCH parsers, CRD instance listing
    │   ├── extra_resources.go    # ReplicaSet, HPA, PDB, PV & StorageClass parsers & fetchers
    │   ├── gateway.go            # Gateway API discovery (v1/v1beta1/v1alpha2), parsers & fetchers (Gateway, Routes, GatewayClass)
    │   ├── metrics.go            # Live Node & Pod CPU/Memory metrics-server fetcher & C/R/L formatters
    │   ├── containers.go         # Pod container status/probe/resource parsers
    │   ├── gpu.go                # GPU & DRA resource claim parsers
    │   ├── certs.go              # X.509 PEM TLS certificate chain parser
    │   ├── provider.go           # Cluster cloud/distro provider detection (EKS/GKE/AKS/k3s/kind/etc.)
    │   ├── actions.go            # Pod logs & StreamPodLogs, Scale, Restart, CronJob trigger/suspend, ApplyYAML, Delete, Secret/CM decoders
    │   ├── watch.go              # WatchHub (?watch=true informers, 410 recovery, rolling log ring buffer)
    │   ├── exec.go               # PodExecConn & TerminalSizeQueue (WebSocket v5 + SPDY fallback)
    │   ├── portforward.go        # PortForwardManager & Service-to-Pod/targetPort resolver
    │   ├── proc_windows.go / proc_other.go # Windows CREATE_NO_WINDOW exec-plugin helper
    │   ├── recover.go            # recoverGoroutine guard for kube background worker goroutines
    │   └── *_test.go             # Unit, parser, streaming & provider tests
    ├── helm/                     # Official Helm v3 SDK & Diff Engine (zero Kube/UI deps)
    │   ├── types.go              # Release, Revision, Repo, Chart & Install/Upgrade models
    │   ├── client.go             # Release lifecycle (List, GetDetail, Install, Upgrade, Rollback, Uninstall, ShowValues)
    │   ├── repo.go               # Chart repository & index cache management + search
    │   ├── diff.go               # Pure-Go LCS unified diff for revision comparisons
    │   └── helm_test.go          # Repo index, search & diff unit tests
    └── app/                      # Native mygo/ui Desktop Application
        ├── app.go                # Core App struct (composed of domain sub-structs), New(), setters & postUI/toast/askConfirm
        ├── crash.go              # safeGo/runGuarded panic recovery, crash log wrappers & Copy Diagnostics text
        ├── guardrails.go         # Read-only mode, protected-context matcher, type-to-confirm rules & RBAC preflight cache
        ├── tables.go             # tableState & tableStates (all 26 table sort/selection pairs + clearSelections)
        ├── watch.go              # watchState, WatchHub lifecycle & inspected-target sync
        ├── metrics.go            # Live CPU/Memory metrics poller & async refresh
        ├── logs.go / log_terminal.go # podLogState, streaming/one-shot Pod logs & Ghostty VT log viewer/search/save
        ├── exec.go               # execState & interactive Pod shell lifecycle
        ├── portforward.go        # portForwardState & PortForwardManager lifecycle
        ├── crd.go                # crdState, CRD instance browser & Gateway route drill-down
        ├── helm.go               # helmUIState, Helm release list/detail/history & repo loading
        ├── clipboard.go          # Clipboard copy helpers (Copy Name, YAML, JSON, Event, CR, Inspector)
        ├── appearance.go         # Live theme application, editor/terminal font sync & UI scale/zoom
        ├── themes.go             # 10 Light+Dark theme families (UI, editor syntax, Ghostty terminal) + accents & density
        ├── filter.go             # Smart filter parser, drill-down scopes & namespace/term matching
        ├── a11y.go               # Accessibility helpers (keyboard activation, F6 landmark cycling, screen-reader announcements)
        ├── styles.go             # Shared mygo/style tokens, single-line cellText, statusCell, sectionHeader, empty states
        ├── icons.go              # Pure-Go vector SVG icon set, brand emblem & PNG rasterizer
        ├── preferences.go        # prefPersistence, UserPreferences (mygo/plugins/preferences) & MemoryPrefStore
        ├── prefs_dialog.go       # 3-tab Preferences modal (Language, Appearance, Editor & Terminal, Cluster & Logs)
        ├── i18n.go               # Live zero-restart i18n (Auto/en/zh-CN following official K8s zh-cn terminology)
        ├── editor.go             # Syntax-highlighted mygo/ui/editor & DiffView builders and scroll-preserving sync
        ├── external_editor.go    # extEditState & auto-detected external YAML editors (VS Code, Zed, Cursor, Notepad, TextEdit, custom)
        ├── proc_windows.go / proc_other.go # Windows CREATE_NO_WINDOW helper for CLI editor shims
        ├── tray.go               # trayState & dynamic OS System Tray / Menu Bar (context switcher & active port-forwards)
        ├── clusters.go           # Onboarding, multi-context switcher, kubeconfig import, Refresh & namespace aggregation
        ├── layout.go             # Root view, cross-platform embedded titlebar, sidebar, split workspace
        ├── overview.go           # Cluster Overview dashboard cards & unhealthy/warning feeds
        ├── views_workloads.go    # Nodes (with Cordon/Uncordon), Pods, Deployments, StatefulSets, DaemonSets, Jobs, CronJobs, Events
        ├── views_net_config.go   # Services, Ingresses, Gateways, Port Forwards, PVCs, ConfigMaps, Secrets, CRDs & Instance Browser
        ├── views_extra.go        # ReplicaSets, HPAs, PDBs, PVs & StorageClasses views
        ├── views_helm.go         # Helm Releases & Chart Repositories views
        ├── inspector.go          # Compact Bottom Inspector drawer (header, Actions/Options menus, Logs, Shell, Data, YAML/JSON, Helm DiffView)
        ├── inspector_state.go    # inspectorState, inspectorUIState, raw JSON & resource event loading
        ├── inspector_containers.go # Pod Inspector Containers tab (per-container live C/R/L & status)
        ├── inspector_configmap.go # ConfigMap Data tab with searchable bounded-height key picker
        ├── inspector_certs.go    # TLS Secret & ConfigMap X.509 certificate chain inspector
        ├── dialogs.go            # dialogStates & modals (Confirm, Scale, Apply YAML, External Editor, Helm Install/Upgrade, Port-Forward)
        └── *_test.go             # Headless ui.NewTester tests, log-find/HPA/containers tests, screenshot & optional live k3s test
```

## Build, Test & Run
Requires **Go 1.27.3+** (required by `egoist/mygo`). If `proxy.golang.org` is unreachable, set `GOPROXY=https://goproxy.cn,direct`.

```powershell
# Run unit & headless UI tests across all packages
$env:CGO_ENABLED = "0"
go test -v ./...

# Run live cluster integration test against ~/.kube/config
$env:CGO_ENABLED = "0"
$env:KUBENAUT_LIVE_TEST = "1"
go test -v ./internal/app -run TestLiveK3sCluster

# Build Windows GUI binary (no console window)
$env:CGO_ENABLED = "0"
go build -ldflags="-H windowsgui -w -s" -o kubenaut.exe .
```

On macOS/Linux:
```bash
CGO_ENABLED=0 go build -ldflags="-w -s" -o kubenaut .
```

## Critical `mygo/ui` Rules & Pitfalls
1. **Thread safety (`ui.Context.Post` / `mygo.RunOnMain`)**:
   - **Never** call `Signal.Set(...)` or `Signal.Update(...)` directly from a background goroutine. Use `a.postUI(func() { ... })`.
2. **`ui.Signal[T]` and `ui.Table` items require `T comparable`**:
   - Store pointers for structs containing slices/maps in signals, and keep table row structs strictly `comparable` (`PodItem.ContainersCSV`).
3. **Reactive patterns**:
   - Place `ui.Table` directly in a bounded flex container (`s.Grow(1)`), **not** inside a `ui.ScrollView`, and use `cellText(...)` (`s.SingleLine(true)` + `.TooltipTruncated()`) so long resource names truncate cleanly instead of wrapping.
   - Use `ScrollView().FollowEnd()` for live streaming logs.
   - Font weight constant is `s.Semibold` (lowercase `b`), not `s.SemiBold`.
