# Kubenaut

**Kubenaut** is a fast, cross-platform, native Kubernetes & Helm desktop client written in pure Go (`CGO_ENABLED=0`). It uses a native GPU-rendered UI powered by [`mygo`](https://github.com/egoist/mygo) and embeds the official Helm v3 Go SDK directly—no Electron, no browser runtime, and no `kubectl` or `helm` CLI binaries required.

![Kubenaut Pods & YAML Inspector (GitHub Dark)](docs/screenshots/pods-inspector-dark.png)

## Highlights

- **Multi-Cluster & Real-Time Sync**
  - Loads merged `$KUBECONFIG` files and `~/.kube/config` with support for client certificates, bearer/file tokens, basic auth, and `exec` credential plugins.
  - Built-in multi-context switcher, kubeconfig file picker, paste-YAML import, and system tray context switching.
  - Multiplexed Kubernetes Watch streams with automatic `410 Gone` recovery, progressive loading for high-latency clusters, and one-click Live Watch pause/resume.
- **Comprehensive Cluster Views**
  - **Cluster**: Overview dashboard (health cards, unhealthy pods, warning feed), Nodes (with confirmed Cordon/Uncordon), Events, CRDs & Custom Resource instance browser.
  - **Workloads**: Pods, Deployments, StatefulSets, DaemonSets, Jobs, CronJobs (scale, rolling restart, trigger job, suspend/resume).
  - **Networking & Storage**: Services, Ingresses, **Gateway API** (`Gateway`, `HTTPRoute`, `GRPCRoute`, `TLSRoute`, `TCPRoute`, `UDPRoute`, `GatewayClass` with automatic API version discovery), local Port Forwards, and PVCs.
  - **Configuration**: ConfigMaps and Secrets (values masked by default with one-click reveal).
- **Interactive Pod Shell, Live Logs & Port Forwarding**
  - Built-in GPU-rendered VT terminal bridged to Kubernetes `pods/exec` (WebSocket v5 with SPDY fallback and live TTY resize).
  - Live-following Pod log viewer with container picker, tail lines, timestamps, previous container logs, and line filtering.
  - Local `127.0.0.1` TCP Port-Forwarding manager for both Pods and Services, with optional minimize-to-tray background persistence.
- **First-Class Helm v3 Integration**
  - Embedded `helm.sh/helm/v3` SDK: browse releases, notes, user/computed values, rendered manifests, and revision history.
  - Built-in **Split** and **Unified** syntax-highlighted revision diff viewer with hunk navigation.
  - Install, upgrade, rollback, and uninstall releases, plus HTTP and OCI chart repository management.
- **Native Craft, Themes, Localization & Accessibility**
  - Cross-platform embedded title bar across Windows, macOS, and Linux.
  - 10 Light + Dark theme families (System Default, Catppuccin, Tokyo Night, Nord, Rosé Pine, Gruvbox, GitHub, Dracula, Solarized, One Dark Pro), 8 accent overrides, and 3 UI densities.
  - Built-in syntax-highlighted YAML/JSON editor plus auto-detected and custom external editors (VS Code, Cursor, Zed, Notepad, TextEdit, etc.).
  - Live zero-restart localization (**English** and **Simplified Chinese (`zh-CN`)**).
  - Keyboard-first accessibility (`F6` / `Shift+F6` landmark cycling, arrow/Enter/Space navigation across all interactive surfaces), semantic screen-reader landmarks/labels/live regions, and live OS High Contrast & Text Scale support.

## Screenshots

### Cluster Overview (Tokyo Night)
![Kubenaut Cluster Overview (Tokyo Night)](docs/screenshots/overview-dark.png)

### Helm Releases & Split Revision Diff (GitHub Light)
![Kubenaut Helm Releases & Split Revision Diff (GitHub Light)](docs/screenshots/helm-diff-light.png)

## Keyboard Shortcuts

| Shortcut | Action |
| --- | --- |
| `Ctrl+K` / `Cmd+K` or `Ctrl+F` / `Cmd+F` | Focus global resource filter |
| `Ctrl+R` / `Cmd+R` or `F5` | Refresh cluster resources |
| `Ctrl+,` / `Cmd+,` | Open Preferences |
| `F6` / `Shift+F6` | Cycle focus across Top Bar, Sidebar, Main Content, and Inspector |
| `Esc` | Close active dialog/popover, or close Inspector drawer |

## Building from Source

### Prerequisites
- **Go 1.27.3+**

### Build

**Windows (GUI binary without console window):**
```powershell
$env:CGO_ENABLED = "0"
go build -trimpath -ldflags="-H windowsgui -w -s" -o kubenaut.exe .
```

**macOS / Linux:**
```bash
CGO_ENABLED=0 go build -trimpath -ldflags="-w -s" -o kubenaut .
```

### Usage
```bash
# Uses $KUBECONFIG or ~/.kube/config by default
./kubenaut

# Or specify one or more kubeconfig paths explicitly
./kubenaut -kubeconfig /path/to/kubeconfig
```

## Testing

```bash
# Run unit and headless UI/accessibility tests
CGO_ENABLED=0 go test -v ./...

# Optional: run live integration tests against your active ~/.kube/config cluster
CGO_ENABLED=0 KUBENAUT_LIVE_TEST=1 go test -v ./internal/app -run TestLiveK3sCluster
```

## Architecture

- `main.go` — CLI entrypoint, window/titlebar setup, system tray, and application lifecycle.
- `internal/brand` — Single source of truth for application identity and identifiers.
- `internal/kube` — Standalone Kubernetes API client, multi-file kubeconfig loader, Watch informers, Gateway API discovery, `pods/exec`, and port forwarding.
- `internal/helm` — Standalone Helm v3 SDK client, chart repository/index manager, and unified diff engine.
- `internal/app` — Native `mygo/ui` desktop interface, themes, i18n, accessibility, inspector, dialogs, and headless UI test suite.

## Verifying Releases

Every release asset published by GitHub Actions includes SHA-256 checksums (`checksums.txt`) and a signed [SLSA build provenance attestation](https://docs.github.com/en/actions/security-for-github-actions/using-artifact-attestations/using-artifact-attestations-to-establish-provenance-for-builds) via Sigstore. You can verify any downloaded installer or archive with the [GitHub CLI](https://cli.github.com/):

```bash
gh attestation verify <downloaded-file> --repo skyline75489/kubenaut
```

See [CODE_SIGNING_POLICY.md](CODE_SIGNING_POLICY.md) for release roles, build origin, privacy guarantees, and signing status.

## License

Licensed under the [Apache License 2.0](LICENSE).
