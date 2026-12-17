package app

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/skyline75489/kubenaut/internal/brand"
	"github.com/skyline75489/kubenaut/internal/helm"
	"github.com/skyline75489/kubenaut/internal/kube"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

func (a *App) syncClientSignals() {
	if a.client == nil {
		empty := []kube.ContextInfo{}
		a.hasClient.Set(false)
		a.kubeContext.Set("")
		a.activeServer.Set("")
		a.contextsList.Set(&empty)
		return
	}
	ctxName, srv := a.client.ActiveContext()
	infos := a.client.ContextInfos()
	a.hasClient.Set(true)
	a.kubeContext.Set(ctxName)
	a.activeServer.Set(srv)
	a.contextsList.Set(&infos)
	a.kubeconfigErr.Set("")
}

func snapshotHasAnyData(sn *kube.ClusterSnapshot) bool {
	if sn == nil {
		return false
	}
	return !sn.FetchedAt.IsZero() ||
		sn.Err != "" ||
		len(sn.Nodes) > 0 ||
		len(sn.Pods) > 0 ||
		len(sn.Deployments) > 0 ||
		len(sn.Services) > 0 ||
		len(sn.Ingresses) > 0 ||
		len(sn.Gateways) > 0 ||
		len(sn.GatewayRoutes) > 0 ||
		len(sn.GatewayClasses) > 0 ||
		len(sn.CRDs) > 0 ||
		len(sn.Events) > 0 ||
		sn.GatewayAPIInstalled
}

func (a *App) hasClusterOrMockData() bool {
	if a.hasClient.Get() {
		return true
	}
	if len(*a.helmUI.releases.Get()) > 0 || len(*a.pf.items.Get()) > 0 {
		return true
	}
	return snapshotHasAnyData(a.snapshot.Get())
}

func (a *App) SwitchToContext(ctxName string) {
	ctxName = strings.TrimSpace(ctxName)
	if a.client == nil || ctxName == "" {
		return
	}
	curCtx, _ := a.client.ActiveContext()
	a.ctxPickerOpen.Set(false)
	if ctxName == curCtx {
		return
	}

	a.contextGen.Add(1)
	a.invalidateRBAC()
	a.stopWatchers()
	a.cancelPendingRefresh()
	a.stopLogStream()
	a.stopPodExecSession()

	newClient, err := a.client.CloneForContext(ctxName)
	if err != nil {
		a.toast(a.tf("toast.switchCtxFailed", err.Error()))
		// The switch failed but the previous context is still active: the
		// teardown above stopped watchers/refresh, so re-arm live updates to
		// keep the old cluster's data fresh instead of leaving the app stale.
		if a.autoRefresh.Peek() {
			a.startWatchers()
		} else {
			a.Refresh()
		}
		return
	}
	a.client = newClient
	helmClient := helm.NewClient(newClient.KubeconfigEnvValue(), ctxName)
	helmClient.SetRestConfigProvider(newClient.RestConfig)
	a.helm = helmClient
	a.pf.stopAll()

	// Clear old cluster resources immediately so data from the previous cluster never lingers.
	emptySnap := &kube.ClusterSnapshot{Namespaces: []string{allNamespacesCanonical}}
	emptyRels := []helm.ReleaseItem{}
	a.filterCache = nil
	a.snapshot.Set(emptySnap)
	a.metrics.Set(&kube.MetricsSnapshot{})
	a.helmUI.releases.Set(&emptyRels)
	a.helmUI.err.Set("")
	a.helmUI.repoErr.Set("")
	a.clearActiveCRD()
	a.drillReturn.Set(nil)
	a.gwRouteKind.Set(a.t("gw.routes.all"))
	if defNS := strings.TrimSpace(newClient.DefaultNamespace()); defNS != "" {
		a.namespace.Set(defNS)
	} else {
		a.namespace.Set(a.t("ns.all"))
	}
	a.closeInspector()
	a.loading.Set(false)
	a.clusterSwitching.Set(true)
	a.syncClientSignals()
	a.refreshTray()
	a.toast(a.tf("toast.switchedCtx", ctxName))

	if a.autoRefresh.Peek() {
		a.startWatchers()
	} else {
		a.Refresh()
	}
}

func (a *App) combinedKubeconfigPaths(extraPaths []string) []string {
	var all []string
	if a.explicitKubeconfig != "" {
		all = append(all, kube.DefaultKubeconfigPaths(a.explicitKubeconfig)...)
	} else {
		all = append(all, kube.DefaultKubeconfigPaths("")...)
	}
	all = append(all, extraPaths...)
	return all
}

func (a *App) reloadKubeconfigSources(extraPaths []string, preferredCtx string, startLive bool) error {
	allPaths := a.combinedKubeconfigPaths(extraPaths)
	newClient, err := kube.NewClientWithPaths(allPaths)
	if err != nil {
		a.kubeconfigErr.Set(err.Error())
		if a.client == nil {
			a.syncClientSignals()
		}
		return err
	}

	if preferredCtx != "" && slices.Contains(newClient.Contexts, preferredCtx) {
		if err := newClient.SwitchContext(preferredCtx); err != nil {
			a.kubeconfigErr.Set(err.Error())
			return fmt.Errorf("switch to context %q: %w", preferredCtx, err)
		}
	}

	a.contextGen.Add(1)
	a.stopWatchers()
	a.cancelPendingRefresh()
	a.stopLogStream()
	a.stopPodExecSession()
	a.pf.stopAll()

	a.client = newClient
	activeCtx, _ := newClient.ActiveContext()
	helmClient := helm.NewClient(newClient.KubeconfigEnvValue(), activeCtx)
	helmClient.SetRestConfigProvider(newClient.RestConfig)
	a.helm = helmClient

	emptySnap := &kube.ClusterSnapshot{Namespaces: []string{allNamespacesCanonical}}
	emptyRels := []helm.ReleaseItem{}
	a.filterCache = nil
	a.snapshot.Set(emptySnap)
	a.metrics.Set(&kube.MetricsSnapshot{})
	a.helmUI.releases.Set(&emptyRels)
	a.helmUI.err.Set("")
	a.helmUI.repoErr.Set("")
	a.clearActiveCRD()
	a.drillReturn.Set(nil)
	a.gwRouteKind.Set(a.t("gw.routes.all"))
	if defNS := strings.TrimSpace(newClient.DefaultNamespace()); defNS != "" {
		a.namespace.Set(defNS)
	} else if isAllNamespaces(a.namespace.Peek()) {
		a.namespace.Set(a.t("ns.all"))
	}
	a.closeInspector()
	a.loading.Set(false)
	a.clusterSwitching.Set(startLive)
	a.syncClientSignals()
	a.refreshTray()

	if startLive {
		if a.autoRefresh.Peek() {
			a.startWatchers()
		} else {
			a.Refresh()
		}
	}
	return nil
}

func (a *App) AddKubeconfigFiles(paths []string) error {
	if len(paths) == 0 {
		return nil
	}
	prev := append([]string(nil), (*a.kubeconfigPaths.Peek())...)
	merged := append([]string(nil), prev...)
	seen := make(map[string]bool, len(merged))
	for _, p := range merged {
		seen[strings.ToLower(filepath.Clean(p))] = true
	}
	var added []string
	for _, p := range paths {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		clean := filepath.Clean(p)
		key := strings.ToLower(clean)
		if !seen[key] {
			seen[key] = true
			merged = append(merged, clean)
			added = append(added, clean)
		}
	}

	// Prefer the first context from the newly added file when user explicitly adds one.
	preferredCtx := a.kubeContext.Peek()
	if len(added) > 0 {
		if raw, err := os.ReadFile(added[0]); err == nil {
			if ctxs, verr := kube.ValidateKubeconfigYAML(raw); verr == nil && len(ctxs) > 0 {
				preferredCtx = ctxs[0].Name
			}
		}
	}

	a.kubeconfigPaths.Set(&merged)
	if err := a.reloadKubeconfigSources(merged, preferredCtx, true); err != nil {
		a.kubeconfigPaths.Set(&prev)
		a.toast(a.tf("toast.kubeconfigFailed", err.Error()))
		return err
	}
	a.toast(a.tf("toast.loadedKubeconfig", len(*a.contextsList.Peek())))
	return nil
}

func (a *App) RemoveKubeconfigFile(target string) {
	targetKey := strings.ToLower(filepath.Clean(target))
	cur := *a.kubeconfigPaths.Peek()
	next := make([]string, 0, len(cur))
	for _, p := range cur {
		if strings.ToLower(filepath.Clean(p)) != targetKey {
			next = append(next, p)
		}
	}
	a.kubeconfigPaths.Set(&next)
	if err := a.reloadKubeconfigSources(next, a.kubeContext.Peek(), true); err != nil {
		// All sources may now be absent; clear active client gracefully.
		a.contextGen.Add(1)
		a.stopWatchers()
		a.cancelPendingRefresh()
		a.client = nil
		a.clusterSwitching.Set(false)
		emptySnap := &kube.ClusterSnapshot{Namespaces: []string{allNamespacesCanonical}}
		a.snapshot.Set(emptySnap)
		a.metrics.Set(&kube.MetricsSnapshot{})
		a.syncClientSignals()
		a.kubeconfigErr.Set(err.Error())
		a.refreshTray()
	}
}

func (a *App) RescanKubeconfigs() {
	a.ctxPickerOpen.Set(false)
	extra := append([]string(nil), (*a.kubeconfigPaths.Peek())...)
	if err := a.reloadKubeconfigSources(extra, a.kubeContext.Peek(), true); err != nil {
		a.toast(a.t("toast.noKubeconfigFound"))
		return
	}
	a.toast(a.tf("toast.loadedKubeconfig", len(*a.contextsList.Peek())))
}

func (a *App) OpenKubeconfigFileDialog() {
	a.ctxPickerOpen.Set(false)
	win := a.sysTray.window()

	defaultDir := ""
	if home, err := os.UserHomeDir(); err == nil {
		kubeDir := filepath.Join(home, ".kube")
		if info, serr := os.Stat(kubeDir); serr == nil && info.IsDir() {
			defaultDir = kubeDir
		} else {
			defaultDir = home
		}
	}

	a.safeGo("open-kubeconfig-dialog", func() {
		chosen, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Parent:          win,
			Title:           a.t("onboard.openFile"),
			DefaultPath:     defaultDir,
			Multiple:        true,
			ShowHiddenFiles: true,
			Filters: []mygo.FileFilter{
				{Name: "Kubeconfig Files", Extensions: []string{"yaml", "yml", "conf", "config", "*"}},
			},
		})
		if err != nil || len(chosen) == 0 {
			return
		}
		a.postUI(func() {
			if isMobileOS() {
				if err := a.ImportKubeconfigFiles(chosen); err != nil {
					return
				}
				return
			}
			if err := a.AddKubeconfigFiles(chosen); err != nil {
				// AddKubeconfigFiles already surfaced the failure via toast and kubeconfigErr.
				return
			}
		})
	})
}

func (a *App) openPasteKubeconfigModal() {
	a.ctxPickerOpen.Set(false)
	a.dialogs.kcPaste.name.Set("imported-cluster")
	a.dialogs.kcPaste.err.Set("")
	a.dialogs.kcPaste.editor.Buffer.Reset("apiVersion: v1\nkind: Config\nclusters:\n  - name: my-cluster\n    cluster:\n      server: https://127.0.0.1:6443\ncontexts:\n  - name: my-context\n    context:\n      cluster: my-cluster\n      user: my-user\ncurrent-context: my-context\nusers:\n  - name: my-user\n    user:\n      token: \"\"\n")
	a.dialogs.kcPaste.editor.ScrollTo(0)
	a.dialogs.kcPaste.editor.Refresh()
	a.dialogs.kcPaste.open.Set(true)
}

func sanitizeConfigFilename(name string) string {
	name = strings.TrimSpace(name)
	name = strings.TrimSuffix(name, ".yaml")
	name = strings.TrimSuffix(name, ".yml")
	var sb strings.Builder
	for _, r := range name {
		switch {
		case (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '-' || r == '_':
			sb.WriteRune(r)
		case r == ' ' || r == '.' || r == '/':
			sb.WriteRune('-')
		}
	}
	out := strings.Trim(sb.String(), "-_")
	if out == "" {
		out = "imported-cluster"
	}
	return out + ".yaml"
}

func (a *App) kubeconfigImportDir() (string, error) {
	if a.hasWindow {
		if dir, err := mygo.App.Path(mygo.PathUserData); err == nil && dir != "" {
			target := filepath.Join(dir, "kubeconfigs")
			if mkErr := os.MkdirAll(target, 0o700); mkErr == nil {
				return target, nil
			}
		}
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	target := filepath.Join(home, ".kube", brand.KubeconfigDir)
	if err := os.MkdirAll(target, 0o700); err != nil {
		return "", err
	}
	return target, nil
}

// ImportKubeconfigFiles validates and copies kubeconfig files into the app's
// persistent kubeconfig directory before registering them. This is used on
// mobile platforms where document-picker and Share-sheet paths are temporary
// cache copies that the OS may reclaim.
func (a *App) ImportKubeconfigFiles(paths []string) error {
	return a.importKubeconfigFilesToDir("", paths)
}

func (a *App) importKubeconfigFilesToDir(dir string, paths []string) error {
	if len(paths) == 0 {
		return nil
	}
	if dir == "" {
		var err error
		dir, err = a.kubeconfigImportDir()
		if err != nil {
			a.toast(a.tf("toast.kubeconfigFailed", err.Error()))
			return err
		}
	} else if err := os.MkdirAll(dir, 0o700); err != nil {
		a.toast(a.tf("toast.kubeconfigFailed", err.Error()))
		return err
	}

	var copied []string
	var firstErr error
	for _, p := range paths {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		raw, err := os.ReadFile(p)
		if err != nil {
			if firstErr == nil {
				firstErr = err
			}
			continue
		}
		if _, err := kube.ValidateKubeconfigYAML(raw); err != nil {
			if firstErr == nil {
				firstErr = err
			}
			continue
		}
		dest := filepath.Join(dir, sanitizeConfigFilename(filepath.Base(p)))
		if err := os.WriteFile(dest, raw, 0o600); err != nil {
			if firstErr == nil {
				firstErr = err
			}
			continue
		}
		copied = append(copied, dest)
	}
	if len(copied) == 0 {
		if firstErr != nil {
			a.toast(a.tf("toast.kubeconfigFailed", firstErr.Error()))
		}
		return firstErr
	}
	return a.AddKubeconfigFiles(copied)
}

// HandleOpenFile handles OS-level file-open / Android Share-sheet intents.
func (a *App) HandleOpenFile(path string) {
	path = strings.TrimSpace(path)
	if path == "" {
		return
	}
	a.postUI(func() {
		if isMobileOS() {
			_ = a.ImportKubeconfigFiles([]string{path})
			return
		}
		_ = a.AddKubeconfigFiles([]string{path})
	})
}

func (a *App) ImportKubeconfigYAML(name, rawYAML string) error {
	return a.ImportKubeconfigYAMLToDir("", name, rawYAML)
}

func (a *App) ImportKubeconfigYAMLToDir(dir, name, rawYAML string) error {
	ctxs, err := kube.ValidateKubeconfigYAML([]byte(rawYAML))
	if err != nil {
		return err
	}
	if dir == "" {
		dir, err = a.kubeconfigImportDir()
		if err != nil {
			return err
		}
	} else if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	fname := sanitizeConfigFilename(name)
	dest := filepath.Join(dir, fname)
	if err := os.WriteFile(dest, []byte(rawYAML), 0o600); err != nil {
		return err
	}

	prev := append([]string(nil), (*a.kubeconfigPaths.Peek())...)
	merged := append([]string(nil), prev...)
	seen := make(map[string]bool, len(merged))
	for _, p := range merged {
		seen[strings.ToLower(filepath.Clean(p))] = true
	}
	if !seen[strings.ToLower(filepath.Clean(dest))] {
		merged = append(merged, dest)
	}
	preferred := ""
	if len(ctxs) > 0 {
		preferred = ctxs[0].Name
	}
	a.kubeconfigPaths.Set(&merged)
	if err := a.reloadKubeconfigSources(merged, preferred, true); err != nil {
		a.kubeconfigPaths.Set(&prev)
		return err
	}
	a.toast(a.tf("toast.loadedKubeconfig", len(*a.contextsList.Peek())))
	return nil
}

func (a *App) activeClusterProvider() string {
	if !a.hasClient.Get() {
		return ""
	}
	curName := a.kubeContext.Get()
	ctxInfo := kube.ContextInfo{Name: curName, Server: a.activeServer.Get()}
	for _, cx := range *a.contextsList.Get() {
		if cx.Name == curName {
			ctxInfo = cx
			break
		}
	}
	return kube.DetectClusterProvider(ctxInfo, a.snapshot.Get().Nodes)
}

// contextSwitcherView renders the compact top-bar cluster context button and its rich multi-context popover.
func (a *App) contextSwitcherView() {
	statusColorFn := func() s.Color {
		if !a.hasClient.Get() || a.snapshot.Get().Err != "" {
			return s.Palette.Danger
		}
		if a.clusterSwitching.Get() || a.watch.connecting.Get() {
			return s.Palette.Warning
		}
		return s.Palette.Success
	}

	anchor := ui.Button("").
		Label(func() string {
			cur := a.t("ctx.noCluster")
			if a.hasClient.Get() {
				if c := a.kubeContext.Get(); c != "" {
					cur = c
				} else {
					cur = "default"
				}
			}
			return a.t("ctx.switcherTitle") + ": " + cur
		}).
		HasPopup(ui.PopupDialog).
		Expanded(a.ctxPickerOpen).
		Ref(&a.ctxSwitcherEl).
		Style(s.MinWidth(60), s.Shrink(1)).
		Tooltip(a.t("topbar.switchCtxTip")).
		OnClick(func() {
			next := !a.ctxPickerOpen.Peek()
			if next {
				a.ctxPickerSearch.Set("")
			}
			a.ctxPickerOpen.Set(next)
		}).
		Children(func() {
			ui.Row().Style(s.Align(s.Center), s.Gap(6), s.MinWidth(0)).Children(func() {
				ui.Box().AccessHidden(true).Style(s.Dynamic(func() s.Attr {
					return s.Of(s.Size(7, 7), s.Radius(4), s.Background(statusColorFn()), s.NoShrink(true))
				}))
				ui.Text(func() string {
					if !a.hasClient.Get() {
						return a.t("ctx.noCluster")
					}
					if c := a.kubeContext.Get(); c != "" {
						return c
					}
					return "default"
				}).Style(s.FontSize(12), s.FontWeight(s.Semibold), s.SingleLine(true), s.MinWidth(0), s.MaxWidth(175)).TooltipTruncated()
				ui.Show(func() bool { return a.activeClusterProvider() != "" }, func() {
					subtlePill(a.activeClusterProvider, nil)
				})
				ui.Show(func() bool { return len(*a.contextsList.Get()) > 1 }, func() {
					ui.Badge(func() string { return fmt.Sprintf("%d", len(*a.contextsList.Get())) })
				})
				ui.Icon(iconChevronDown).AccessHidden(true).Style(s.Size(12, 12), s.TextColor(s.Palette.TextMuted), s.NoShrink(true))
			})
		})

	ui.Popover(anchor, a.ctxPickerOpen, func(panel ui.Element) {
		panel.Label(a.t("ctx.switcherTitle")).Style(
			s.Width(380),
			s.MaxWidth(s.Percent(94)),
			s.Padding(10),
			s.Gap(8),
			s.Radius(10),
			s.Background(s.Palette.Surface),
			s.BorderWidth(1),
			s.BorderColor(s.Palette.Border),
		)

		ui.Column().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
			// Popover header
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(6)).Children(func() {
				ui.Text(a.t("ctx.switcherTitle")).Role(ui.RoleHeading).Level(2).Style(stHeadTxt, s.Grow(1))
				ui.Badge(func() string { return fmt.Sprintf("%d", len(*a.contextsList.Get())) })
				ui.Show(func() bool { return strings.TrimSpace(a.snapshot.Get().ServerVersion) != "" }, func() {
					subtlePill(func() string { return a.snapshot.Get().ServerVersion }, nil).Tooltip(a.t("ctx.versionTip"))
				})
				inspIconButton(iconRefresh, a.t("ctx.reloadShort"), a.t("ctx.reload"), a.RescanKubeconfigs)
			})

			// Filter box when there are multiple contexts (> 3)
			ui.Show(func() bool { return len(*a.contextsList.Get()) > 3 }, func() {
				a.searchField(a.ctxPickerSearch, a.t("ctx.filterPh"), a.t("a11y.filterContexts"), s.Width(s.Fill))
			})

			filteredContexts := func() []kube.ContextInfo {
				all := *a.contextsList.Get()
				q := strings.ToLower(strings.TrimSpace(a.ctxPickerSearch.Get()))
				if q == "" {
					return all
				}
				var out []kube.ContextInfo
				for _, cx := range all {
					if strings.Contains(strings.ToLower(cx.Name), q) ||
						strings.Contains(strings.ToLower(cx.Cluster), q) ||
						strings.Contains(strings.ToLower(cx.Server), q) ||
						strings.Contains(strings.ToLower(cx.Namespace), q) ||
						strings.Contains(strings.ToLower(cx.SourceFile), q) {
						out = append(out, cx)
					}
				}
				return out
			}

			multiFiles := func() bool {
				seen := map[string]bool{}
				for _, cx := range *a.contextsList.Get() {
					if cx.SourceFile != "" {
						seen[cx.SourceFile] = true
					}
				}
				return len(seen) > 1
			}

			ui.Show(func() bool { return len(filteredContexts()) > 0 }, func() {
				ui.ScrollView().Style(s.Width(s.Fill), s.MaxHeight(300)).Children(func() {
					ui.Column().
						Role(ui.RoleListBox).
						Label(a.t("ctx.switcherTitle")).
						FocusGroup(ui.Vertical).
						Style(s.Width(s.Fill), s.Gap(3)).
						Children(func() {
							ui.For(filteredContexts, func(cx kube.ContextInfo) string { return cx.Name }, func(cx kube.ContextInfo) {
								isCur := func() bool { return a.kubeContext.Get() == cx.Name }
								choose := func() { a.SwitchToContext(cx.Name) }
								ui.Row().
									Role(ui.RoleOption).
									Focusable().
									AccessSelected(isCur).
									Style(s.Dynamic(func() s.Attr {
										if isCur() {
											return s.Of(stNavAct, s.Padding(7, 10))
										}
										return s.Of(stNavItem, s.Padding(7, 10))
									})).
									OnClick(choose).
									OnKey(onActivateKey(choose)).
									Children(func() {
										ui.Column().Style(s.Grow(1), s.Gap(2)).Children(func() {
											ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(6)).Children(func() {
												ui.Text(cx.Name).Style(s.FontSize(13), s.FontWeight(s.Semibold), s.SingleLine(true), s.MinWidth(0), s.Shrink(1)).TooltipTruncated()
												rowProvider := func() string {
													if isCur() {
														return a.activeClusterProvider()
													}
													return kube.DetectContextProvider(cx)
												}
												ui.Show(func() bool { return rowProvider() != "" }, func() {
													subtlePill(rowProvider, isCur)
												})
												ui.Spacer()
												if cx.Namespace != "" {
													ui.Text(a.tf("ctx.defaultNS", cx.Namespace)).Style(s.FontSize(10), s.SingleLine(true), s.Dynamic(func() s.Attr {
														if isCur() {
															return s.TextColor(s.Palette.AccentText)
														}
														return s.TextColor(s.Palette.TextMuted)
													}))
												}
											})
											subText := func() string {
												sub := cx.Server
												if multiFiles() && cx.SourceFile != "" {
													if sub != "" {
														sub += " · " + filepath.Base(cx.SourceFile)
													} else {
														sub = filepath.Base(cx.SourceFile)
													}
												}
												return sub
											}
											ui.Show(func() bool { return subText() != "" }, func() {
												ui.Text(subText).Style(stMono, s.FontSize(11), s.SingleLine(true), s.Dynamic(func() s.Attr {
													if isCur() {
														return s.TextColor(s.Palette.AccentText)
													}
													return s.TextColor(s.Palette.TextMuted)
												})).TooltipTruncated()
											})
										})
										ui.Show(isCur, func() {
											ui.Icon(iconCheck).AccessHidden(true).Style(s.Size(15, 15), s.TextColor(s.Palette.AccentText), s.NoShrink(true))
										})
									})
							})
						})
				})
			}, func() {
				ui.Column().Style(s.Width(s.Fill), s.Padding(16, 8), s.Align(s.Center), s.Gap(4)).Children(func() {
					ui.Text(func() string {
						if len(*a.contextsList.Get()) == 0 {
							return a.t("ctx.noCluster")
						}
						return a.t("ctx.noMatch")
					}).Style(stMuted)
				})
			})

			ui.Divider()

			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(6)).Children(func() {
				ui.Button("").Label(a.t("ctx.openFile")).OnClick(a.OpenKubeconfigFileDialog).Children(func() {
					ui.Row().Style(s.Align(s.Center), s.Gap(5)).Children(func() {
						ui.Icon(iconFolderOpen).AccessHidden(true).Style(s.Size(13, 13))
						ui.Text(a.t("ctx.openFile")).Style(s.FontSize(12), s.SingleLine(true))
					})
				})
				ui.Button("").Label(a.t("ctx.pasteYAML")).OnClick(a.openPasteKubeconfigModal).Children(func() {
					ui.Row().Style(s.Align(s.Center), s.Gap(5)).Children(func() {
						ui.Icon(iconClipboard).AccessHidden(true).Style(s.Size(13, 13))
						ui.Text(a.t("ctx.pasteYAML")).Style(s.FontSize(12), s.SingleLine(true))
					})
				})
			})
		})
	})
}

// noClusterView renders a clean onboarding screen when no kubeconfig or context is available.
func (a *App) noClusterView() {
	card := func() {
		ui.Column().Style(
			s.Width(520),
			s.MaxWidth(s.Fill),
			s.Padding(28, 30),
			s.Gap(14),
			s.Align(s.Center),
			s.Radius(12),
			s.Background(s.Palette.Surface),
			s.BorderWidth(1),
			s.BorderColor(s.Palette.Border),
		).Children(func() {
			ui.Image(iconBrand).AccessHidden(true).Style(s.Size(44, 44))
			ui.Text(a.t("onboard.title")).Role(ui.RoleHeading).Level(1).Style(s.FontSize(18), s.FontWeight(s.Bold))
			ui.Text(a.t("onboard.sub")).Style(stMuted)

			ui.Show(func() bool { return strings.TrimSpace(a.kubeconfigErr.Get()) != "" }, func() {
				ui.Row().Role(ui.RoleAlert).Style(s.Width(s.Fill), s.Padding(8, 12), s.Radius(6), s.Background(s.Palette.Background), s.BorderWidth(1), s.BorderColor(s.Palette.Border)).Children(func() {
					ui.Text(a.kubeconfigErr).Style(stMono, s.FontSize(11), s.TextColor(s.Palette.Warning))
				})
			})

			ui.Row().Style(s.Gap(8), s.Wrap(true), s.Justify(s.Center), s.Padding(4, 0, 0, 0)).Children(func() {
				ui.PrimaryButton("").Label(a.t("onboard.openFile")).OnClick(a.OpenKubeconfigFileDialog).Children(func() {
					ui.Row().Style(s.Align(s.Center), s.Gap(6)).Children(func() {
						ui.Icon(iconFolderOpen).AccessHidden(true).Style(s.Size(14, 14))
						ui.Text(a.t("onboard.openFile")).Style(s.SingleLine(true))
					})
				})
				ui.Button("").Label(a.t("onboard.pasteYAML")).OnClick(a.openPasteKubeconfigModal).Children(func() {
					ui.Row().Style(s.Align(s.Center), s.Gap(6)).Children(func() {
						ui.Icon(iconClipboard).AccessHidden(true).Style(s.Size(14, 14))
						ui.Text(a.t("onboard.pasteYAML")).Style(s.SingleLine(true))
					})
				})
				ui.Button(a.t("onboard.rescan")).OnClick(a.RescanKubeconfigs)
			})

			defPath := kube.DefaultKubeconfigPath()
			if defPath != "" {
				ui.Text(a.tf("onboard.defaultPaths", defPath)).Style(stSmallMute, stMono, s.SingleLine(true)).TooltipTruncated()
			}
		})
	}

	// Short viewports (e.g. a phone in landscape) cannot fit the onboarding
	// card vertically; let it scroll instead of clipping the action buttons.
	ui.Show(func() bool {
		h := a.viewportSize().Height
		return h > 0 && h < 560
	}, func() {
		ui.ScrollView().Style(s.Width(s.Fill), s.Grow(1)).Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.Align(s.Center), s.Padding(16, 16)).Children(card)
		})
	}, func() {
		ui.Column().Style(
			s.Width(s.Fill),
			s.Grow(1),
			s.Align(s.Center),
			s.Justify(s.Center),
			s.Padding(28),
		).Children(card)
	})
}

// clusterConnectingView renders a calm loading state while switching clusters or waiting for the first batch of resources.
func (a *App) clusterConnectingView() {
	connectingLabel := func() string {
		ctxName := a.kubeContext.Get()
		if ctxName == "" {
			ctxName = "cluster"
		}
		return a.tf("loading.connectingCluster", ctxName)
	}
	ui.Column().Role(ui.RoleStatus).Busy(true).Style(
		s.Width(s.Fill),
		s.Grow(1),
		s.Align(s.Center),
		s.Justify(s.Center),
		s.Padding(28),
		s.Gap(10),
		s.Radius(8),
		s.Background(s.Palette.Surface),
		s.BorderWidth(1),
		s.BorderColor(s.Palette.Border),
	).Children(func() {
		ui.Spinner().Label(connectingLabel).Style(s.Size(26, 26))
		ui.Text(connectingLabel).Role(ui.RoleHeading).Level(1).Style(s.FontSize(15), s.FontWeight(s.Semibold))
		ui.Show(func() bool { return a.activeServer.Get() != "" }, func() {
			ui.Text(a.activeServer).Style(stMono, stMuted)
		})
		ui.Text(func() string {
			sn := a.snapshot.Get()
			if sn.Syncing && sn.SyncTotal > 0 {
				return a.tf("loading.syncProgress", sn.SyncDone, sn.SyncTotal)
			}
			return a.t("loading.fetchingResources")
		}).Style(stSmallMute)
	})
}

func (a *App) clusterErrorView() {
	ui.Column().Style(
		s.Width(s.Fill),
		s.Grow(1),
		s.Align(s.Center),
		s.Justify(s.Center),
		s.Padding(28),
	).Children(func() {
		ui.Column().Role(ui.RoleAlert).Style(
			s.Width(600),
			s.MaxWidth(s.Fill),
			s.Padding(24, 26),
			s.Gap(12),
			s.Align(s.Center),
			s.Radius(12),
			s.Background(s.Palette.Surface),
			s.BorderWidth(1),
			s.BorderColor(s.Palette.Border),
		).Children(func() {
			ui.Icon(iconWarning).AccessHidden(true).Style(s.Size(30, 30), s.TextColor(s.Palette.Danger))
			ui.Text(a.t("error.clusterUnreachableTitle")).Role(ui.RoleHeading).Level(1).Style(s.FontSize(18), s.FontWeight(s.Bold), s.TextAlign(s.Center))
			ui.Text(a.tf("error.clusterUnreachableSub", brand.Name)).Style(stMuted, s.MaxWidth(460), s.TextAlign(s.Center))
			ui.Show(func() bool { return a.activeServer.Get() != "" }, func() {
				ui.Text(a.activeServer).Style(stMono, stSmallMute, s.SingleLine(true), s.MaxWidth(460), s.TextAlign(s.Center)).TooltipTruncated()
			})
			ui.Column().Style(s.Width(s.Fill), s.Padding(10, 12), s.Radius(6), s.Background(s.Palette.Background), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Gap(6)).Children(func() {
				ui.Text(a.t("error.errorDetailsTitle")).Style(stHeadTxt, s.TextAlign(s.Start))
				ui.Text(func() string { return a.snapshot.Get().Err }).Style(stMono, s.FontSize(11), s.TextColor(s.Palette.Danger), s.MaxLines(4), s.BreakAll(true), s.MinWidth(0)).TooltipTruncated()
			})
			ui.PrimaryButton(a.t("common.retry")).Disabled(func() bool { return a.loading.Get() }).OnClick(a.Refresh).Style(s.NoShrink(true))
		})
	})
}

// pasteKubeconfigDialogView renders a modal allowing users to paste a kubeconfig YAML directly into the application.
func (a *App) pasteKubeconfigDialogView() {
	ui.Watch(a.dialogs.kcPaste.open.Get, func(open, wasOpen bool) {
		if wasOpen && !open {
			clearEditorBuffer(a.dialogs.kcPaste.editor, langYAML)
		}
	})
	a.responsiveDialog(a.dialogs.kcPaste.open, 680, s.Of(a.responsiveDialogPadding(18, 20), s.Gap(12), s.Overflow(s.Clip)), func(panel ui.Element) {
		ui.Column().Style(s.Width(s.Fill), s.Gap(10), s.Grow(1), s.MinHeight(0)).Children(func() {
			titleEl := ui.Text(a.t("dlg.kc.title")).Role(ui.RoleHeading).Level(1).Style(s.FontSize(16), s.FontWeight(s.Bold))
			panel.LabelledBy(titleEl)
			ui.Text(a.t("dlg.kc.sub")).Style(stMuted)

			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(10)).Children(func() {
				nameLbl := ui.Text(a.t("dlg.kc.fileName")).Style(s.FontSize(12), s.FontWeight(s.Semibold))
				ui.TextInput(a.dialogs.kcPaste.name).Placeholder(a.t("dlg.kc.fileNamePh")).LabelledBy(nameLbl).Style(s.Grow(1))
			})

			editor.View(a.dialogs.kcPaste.editor).Style(stEditorBox, s.Basis(300), s.MinHeight(120), s.Grow(1), s.Shrink(1))

			ui.Show(func() bool { return a.dialogs.kcPaste.err.Get() != "" }, func() {
				ui.Text(a.dialogs.kcPaste.err).Role(ui.RoleAlert).Style(s.TextColor(s.Palette.Danger), s.FontSize(12))
			})

			ui.Row().Style(s.Width(s.Fill), s.Justify(s.End), s.Gap(8)).Children(func() {
				ui.Button(a.t("common.cancel")).OnClick(func() { a.dialogs.kcPaste.open.Set(false) })
				ui.PrimaryButton(a.t("dlg.kc.importConnect")).OnClick(func() {
					raw := a.dialogs.kcPaste.editor.Buffer.String()
					name := a.dialogs.kcPaste.name.Peek()
					if err := a.ImportKubeconfigYAML(name, raw); err != nil {
						a.dialogs.kcPaste.err.Set(err.Error())
						return
					}
					a.dialogs.kcPaste.err.Set("")
					a.dialogs.kcPaste.open.Set(false)
				})
			})
		})
	})
}

func (a *App) cancelPendingRefresh() {
	a.refreshMu.Lock()
	cancel := a.refreshCancel
	a.refreshCancel = nil
	a.refreshMu.Unlock()
	if cancel != nil {
		cancel()
	}
}

func (a *App) Refresh() {
	if a.client == nil {
		return
	}
	a.invalidateRBAC()
	a.cancelPendingRefresh()

	gen := a.contextGen.Load()
	client := a.client
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	a.refreshMu.Lock()
	a.refreshCancel = cancel
	a.refreshMu.Unlock()

	a.postUI(func() {
		if a.contextGen.Load() == gen {
			a.loading.Set(true)
		}
	})

	// Fetch Helm releases and live CPU/Memory metrics independently in parallel so they never block core K8s resources.
	a.refreshHelmAsync()
	a.refreshMetricsAsync()

	a.safeGo("cluster-refresh", func() {
		defer func() {
			cancel()
			a.refreshMu.Lock()
			if a.refreshCancel != nil {
				a.refreshCancel = nil
			}
			a.refreshMu.Unlock()
		}()

		snap := client.FetchSnapshotProgressive(ctx, func(partial kube.ClusterSnapshot) {
			if ctx.Err() != nil || a.contextGen.Load() != gen {
				return
			}
			pCopy := partial
			a.postUI(func() {
				if a.contextGen.Load() != gen {
					return
				}
				a.snapshot.Set(&pCopy)
			})
		})

		if ctx.Err() != nil || a.contextGen.Load() != gen {
			a.postUI(func() {
				if a.contextGen.Load() == gen {
					a.loading.Set(false)
				}
			})
			return
		}

		hub := a.watch.currentHub()
		if hub != nil {
			hub.SyncSnapshot(snap)
		}

		a.postUI(func() {
			if a.contextGen.Load() != gen {
				return
			}
			if hub == nil {
				a.snapshot.Set(&snap)
			}
			a.clusterSwitching.Set(false)
			a.loading.Set(false)
			if curCRD := a.crd.active.Peek(); curCRD != nil && a.section.Peek() == sectionCRDs {
				a.loadCRDInstances(*curCRD)
			}
		})
	})
}

func (a *App) allNamespaces() []string {
	sn := a.snapshot.Get()
	rels := *a.helmUI.releases.Get()
	allLbl := a.t("ns.all")
	seen := make(map[string]bool, len(sn.Namespaces))
	for _, n := range sn.Namespaces {
		if !isAllNamespaces(n) {
			seen[n] = true
		}
	}
	for _, r := range rels {
		if !isAllNamespaces(r.Namespace) {
			seen[r.Namespace] = true
		}
	}
	nss := make([]string, 0, len(seen))
	for n := range seen {
		nss = append(nss, n)
	}
	sort.Strings(nss)
	return append([]string{allLbl}, nss...)
}
