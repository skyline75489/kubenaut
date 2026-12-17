package app

import (
	"fmt"

	"github.com/skyline75489/kubenaut/internal/brand"
	"github.com/skyline75489/kubenaut/internal/kube"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func (a *App) View() {
	a.uiCtx = ui.Current()
	// Snapshot the OS locale on the UI thread so background goroutines can
	// read it race-free via osLocaleCache in resolvedLangPeek() instead of
	// calling ui.Untrack off-thread (which raced the reactive tracker).
	a.osLocaleCache.Store(a.uiCtx.Locale())
	ui.OnCleanup(func() {
		a.FlushPreferences()
		a.closeExternalEditSession()
		a.DestroyTray()
		a.stopWatchers()
		a.stopLogStream()
		a.stopPodExecSession()
		a.pf.stopAll()
	})

	// Theme & typography reactivity (syncs UI palette, OS accessibility preferences,
	// OS titlebar chrome, code editors, diff viewer, and running Ghostty Pod exec shell).
	ui.Effect(func() {
		_ = a.themeMode.Get()
		_ = a.themePreset.Get()
		_ = a.accentColor.Get()
		_ = a.uiDensity.Get()
		_ = a.editorFontSize.Get()
		_ = a.termFontSize.Get()
		if a.uiCtx != nil {
			_ = a.uiCtx.Preferences()
		}
		a.applyActiveTheme()
	})

	// Interface scale / zoom reactivity (native GPU-sharp scaling via ui.Context.SetZoom).
	ui.Effect(func() {
		_ = a.uiScale.Get()
		a.applyUIScale()
	})

	// Sync MyGo built-in widget locale & localized dropdown sentinels when language changes.
	ui.Watch(a.language.Get, func(lang, _ string) {
		a.languageLabel.Set(languageLabelForID(lang))
		a.applyActiveLocale()
	})
	ui.Watch(a.activeLangKey, func(_, _ string) {
		if isAllNamespaces(a.namespace.Peek()) {
			a.namespace.Set(a.t("ns.all"))
		}
		if isAllRepos(a.helmUI.repoFilter.Peek()) {
			a.helmUI.repoFilter.Set(a.t("helm.repos.all"))
		}
		if isAllRouteTypes(a.gwRouteKind.Peek()) {
			a.gwRouteKind.Set(a.t("gw.routes.all"))
		}
		a.externalEditorLabel.Set(a.editorLabelForID(a.externalEditor.Peek()))
		a.refreshTray()
	})

	// Follow live OS Light/Dark flips when in Auto mode so code editors stay in sync.
	ui.Watch(a.uiCtx.Theme, func(cur, prev *ui.Theme) {
		if prev != nil && cur != nil && cur.Dark != prev.Dark {
			a.syncEditorThemesOnly(cur.Dark)
		}
	})

	// Persist preferences automatically (debounced) whenever any setting changes.
	prefsEffectMounted := false
	ui.Effect(func() {
		_ = a.themeMode.Get()
		_ = a.themePreset.Get()
		_ = a.accentColor.Get()
		_ = a.uiDensity.Get()
		_ = a.uiScale.Get()
		_ = a.language.Get()
		_ = a.sidebarWidth.Get()
		_ = a.inspectorHeight.Get()
		_ = a.editorFontSize.Get()
		_ = a.termFontSize.Get()
		_ = a.externalEditor.Get()
		_ = a.customEditorCmd.Get()
		_ = a.insp.wrap.Get()
		_ = a.insp.clean.Get()
		_ = a.helmUI.diffLayout.Get()
		_ = a.helmUI.diffExpand.Get()
		_ = a.exec.shell.Get()
		_ = a.autoRefresh.Get()
		_ = a.restoreLastCtx.Get()
		_ = a.minimizeToTray.Get()
		_ = a.kubeContext.Get()
		_ = a.kubeconfigPaths.Get()
		_ = a.namespace.Get()
		_ = a.logs.tail.Get()
		_ = a.logs.timestamps.Get()
		_ = a.logs.follow.Get()
		_ = a.pf.modalAutoOpen.Get()
		_ = a.readOnly.Get()
		_ = a.protectedContexts.Get()
		if !prefsEffectMounted {
			prefsEffectMounted = true
			return
		}
		a.scheduleSavePreferences()
	})

	// Live Kubernetes Watch API toggle reactivity
	ui.Watch(a.autoRefresh.Get, func(live, prev bool) {
		if a.client == nil {
			return
		}
		if live {
			a.startWatchers()
		} else if prev {
			a.stopWatchers()
		}
	})

	// Close nav drawer when viewport expands (e.g. rotating tablet from portrait to landscape)
	ui.Watch(a.layoutSizeClass, func(class, _ layoutClass) {
		if class == layoutExpanded && a.navDrawerOpen.Peek() {
			a.navDrawerOpen.Set(false)
		}
	})

	// Clear drill-down return state when user manually removes the smart filter token.
	ui.Watch(a.search.Get, func(cur, _ string) {
		if ret := a.drillReturn.Peek(); ret != nil && !parseSmartQuery(cur).HasScope() {
			a.drillReturn.Set(nil)
		}
	})

	// Clean up temp file & watcher if External Editor dialog is dismissed via Escape/backdrop.
	ui.Watch(a.extEdit.open.Get, func(open, prev bool) {
		if prev && !open {
			a.closeExternalEditSession()
		}
	})

	// Reload Helm repos when entering Chart Repos section or changing filter/query
	ui.Watch(func() string {
		if a.section.Get() != sectionHelmRepos {
			return ""
		}
		return a.helmUI.repoFilter.Get() + "|" + a.helmUI.chartQuery.Get()
	}, func(k, _ string) {
		if k != "" {
			a.reloadHelmRepos()
		}
	})

	// Keyboard shortcuts
	ui.Shortcut(ui.Cmd, ui.KeyR, a.Refresh)
	ui.Shortcut(0, ui.KeyF5, a.Refresh)
	ui.Shortcut(ui.Cmd, ui.KeyF, a.focusFind)
	ui.Shortcut(ui.Cmd, ui.KeyK, func() { a.searchEl.Focus() })
	ui.Shortcut(ui.Cmd, ui.KeyComma, func() { a.prefsOpen.Set(true) })
	ui.Shortcut(ui.Cmd, ui.KeyEqual, a.zoomIn)
	ui.Shortcut(ui.Cmd|ui.Shift, ui.KeyEqual, a.zoomIn)
	ui.Shortcut(ui.Cmd, ui.KeyMinus, a.zoomOut)
	ui.Shortcut(ui.Cmd, ui.Key0, a.resetZoom)
	ui.Shortcut(0, ui.KeyF6, func() { a.cycleLandmark(1) })
	ui.Shortcut(ui.Shift, ui.KeyF6, func() { a.cycleLandmark(-1) })
	ui.Shortcut(0, ui.KeyEscape, a.closeInspector)

	// Remount UI elements on language change so every static label, column header,
	// segmented tab, and dialog switches immediately without restarting or interrupting
	// active Watch streams, Pod Exec shells, or Port Forwards.
	ui.DynamicOn(a.activeLangKey, func(_ string) {
		ui.ToastViewport(func(v ui.Element) {
			// Centered bottom toast (Android-style transient message); on touch
			// devices lift it above the home indicator / IME safe area.
			v.Style(
				s.Position(s.Absolute),
				s.Left(0),
				s.Right(0),
				s.Align(s.Center),
				s.Padding(0, 16),
				s.Dynamic(func() s.Attr {
					bottom := float32(16)
					if a.uiCtx != nil {
						bottom += a.uiCtx.SafeArea().Get().Bottom
					}
					return s.Bottom(bottom)
				}),
			)
		})

		// Confirmation Dialog (type-to-confirm capable, context-aware)
		a.confirmDialogView()

		// Feature Modals
		a.scaleDialogView()
		a.yamlEditDialogView()
		a.extEditDialogView()
		a.pasteKubeconfigDialogView()
		a.helmModalView()
		a.pfModalView()
		a.prefsDialogView()

		a.navDrawerView()

		ui.Column().Style(stRoot).Children(func() {
			a.topBarView()

			ui.Show(func() bool { return a.layoutSizeClass() == layoutExpanded }, func() {
				ui.Split(a.sidebarWidth, a.sidebarView, a.rightWorkspaceView).
					Limits(ui.SplitLimits{FirstMin: 170, FirstMax: 330, SecondMin: 360}).
					Reset(215).
					Style(s.Width(s.Fill), s.Grow(1))
			}, func() {
				ui.Box().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0)).Children(a.rightWorkspaceView)
			})
		})
	})
}

func (a *App) topBarView() {
	bar := ui.Current().TitleBar()
	isExpanded := func() bool { return a.layoutSizeClass() == layoutExpanded }
	isCompact := func() bool { return a.layoutSizeClass() == layoutCompact }

	ui.Row().
		Role(ui.RoleBanner).
		Label(a.t("a11y.topBar")).
		Ref(&a.topBarEl).
		DragWindow().
		Style(stTopBar, s.Dynamic(func() s.Attr {
			b := bar.Get()
			minH := float32(EmbeddedTitleBarHeight)
			if isMobileOS() {
				minH = 52
			}
			return s.Of(
				s.Height(max(b.Height, minH)),
				s.NoShrink(true),
				s.Padding(0, b.Right+12, 0, b.Left+14),
			)
		})).
		Children(func() {
			// Hamburger menu button: only show when not expanded
			ui.Show(func() bool { return !isExpanded() }, func() {
				ui.Button("").
					Label(a.t("topbar.menu")).
					Tooltip(a.t("topbar.menu")).
					Style(a.topBarIconBtnStyle()).
					OnClick(func() { a.navDrawerOpen.Set(!a.navDrawerOpen.Peek()) }).
					Children(func() {
						ui.Icon(iconMenu).AccessHidden(true).Style(s.Size(16, 16))
					})
			})

			// Brand row: expanded = brand + name; medium = brand icon only; compact = omitted
			ui.Show(func() bool { return !isCompact() }, func() {
				ui.Row().Style(s.Align(s.Center), s.Gap(8), s.NoShrink(true)).Children(func() {
					ui.Image(iconBrand).AccessHidden(true).Style(s.Size(22, 22), s.NoShrink(true))
					ui.Show(isExpanded, func() {
						ui.Text(brand.Name).Style(stTitle, s.SingleLine(true))
					})
				})
			})

			a.contextSwitcherView()

			// Read-only mode badge
			ui.Show(a.readOnly.Get, func() {
				statusPill(a.t("prefs.readOnly"), s.Palette.Warning)
			})

			// Protected context pill
			ui.Show(func() bool {
				return matchContextPatterns(a.protectedContexts.Get(), a.kubeContext.Get())
			}, func() {
				statusPill(a.t("ctx.protected"), s.Palette.Warning)
			})

			ui.Show(func() bool { return isExpanded() && a.activeServer.Get() != "" }, func() {
				ui.Text(a.activeServer).Style(stSmallMute, s.SingleLine(true), s.MinWidth(0), s.Shrink(1), s.MaxWidth(170)).TooltipTruncated()
			})

			ui.Spacer()

			ui.Show(func() bool { return len(*a.pf.items.Get()) > 0 }, func() {
				activePFCount := func() int {
					active := 0
					for _, pf := range *a.pf.items.Get() {
						if pf.Status == "Active" {
							active++
						}
					}
					return active
				}
				ui.Button(func() string {
					return fmt.Sprintf("⇄ %d", activePFCount())
				}).Label(func() string {
					return a.tf("a11y.portForwardsBtn", activePFCount())
				}).Style(s.NoShrink(true)).OnClick(func() {
					a.selectSection(sectionPortForwards)
				}).Tooltip(a.t("topbar.forwardsTip"))
			})

			ui.Show(func() bool { return !isCompact() }, func() {
				ui.Select(a.namespace, a.allNamespaces).
					Label(a.t("a11y.namespaceFilter")).
					Style(s.Width(145), s.MinWidth(85), s.Shrink(1)).
					Tooltip(a.t("topbar.filterNSTip"))

				a.searchField(
					a.search,
					a.tf("topbar.searchPh", ui.ShortcutText(ui.Cmd, ui.KeyK)),
					a.t("a11y.searchResources"),
					s.Width(195), s.MinWidth(95), s.Shrink(1),
				).
					Tooltip(a.t("topbar.searchTip")).
					KeyShortcuts(ui.Cmd, ui.KeyK).
					KeyShortcuts(ui.Cmd, ui.KeyF).
					Ref(&a.searchEl)
			}, func() {
				// Compact: show search/filter toggle button instead of inline select+search
				ui.Button("").
					Label(a.t("topbar.toggleSearch")).
					Tooltip(a.t("topbar.toggleSearch")).
					Style(a.topBarIconBtnStyle()).
					OnClick(func() { a.compactSearchOpen.Set(!a.compactSearchOpen.Peek()) }).
					Children(func() {
						ui.Icon(iconSearch).AccessHidden(true).Style(s.Size(16, 16))
					})
			})

			ui.Button("").
				Label(a.t("common.refresh")).
				Tooltip(a.tf("topbar.refreshTip", ui.ShortcutText(ui.Cmd, ui.KeyR))).
				KeyShortcuts(ui.Cmd, ui.KeyR).
				KeyShortcuts(0, ui.KeyF5).
				Busy(a.loading).
				Style(a.topBarIconBtnStyle()).
				OnClick(a.Refresh).
				Children(func() {
					ui.Show(a.loading.Get, func() {
						ui.Spinner().AccessHidden(true).Style(s.Size(14, 14))
					}, func() {
						ui.Icon(iconRefresh).AccessHidden(true).Style(s.Size(14, 14))
					})
				})

			ui.Button("").
				Label(a.t("topbar.settings")).
				Tooltip(a.tf("topbar.settingsTip", ui.ShortcutText(ui.Cmd, ui.KeyComma))).
				KeyShortcuts(ui.Cmd, ui.KeyComma).
				Style(a.topBarIconBtnStyle()).
				OnClick(func() {
					a.prefsOpen.Set(true)
				}).
				Children(func() {
					ui.Icon(iconSettings).AccessHidden(true).Style(s.Size(15, 15))
				})
		})

	// Compact filter bar: only show below the top bar when compact and (search open or has text)
	ui.Show(func() bool {
		return isCompact() && (a.compactSearchOpen.Get() || a.search.Get() != "")
	}, func() {
		ui.Row().Style(
			s.Width(s.Fill),
			s.Padding(6, 12),
			s.Gap(8),
			s.Align(s.Center),
			s.Background(s.Palette.Surface),
			s.BorderWidth(0, 0, 1, 0),
			s.BorderColor(s.Palette.Border),
			s.NoShrink(true),
		).Children(func() {
			ui.Select(a.namespace, a.allNamespaces).
				Label(a.t("a11y.namespaceFilter")).
				Style(s.Width(130), s.MinWidth(90), s.Shrink(1))
			a.searchField(
				a.search,
				a.tf("topbar.searchPh", ui.ShortcutText(ui.Cmd, ui.KeyK)),
				a.t("a11y.searchResources"),
				s.Grow(1), s.MinWidth(0),
			).Ref(&a.searchEl)
		})
	})
}

func (a *App) navDrawerView() {
	ui.Show(a.navDrawerOpen, func() {
		ui.Overlay(func() {
			ui.Box().
				Modal().
				OverlayShortcut(0, ui.KeyEscape, func() { a.navDrawerOpen.Set(false) }).
				OnClick(func() { a.navDrawerOpen.Set(false) }).
				Style(
					s.Position(s.Absolute),
					s.Left(0), s.Top(0), s.Right(0), s.Bottom(0),
					s.Background(s.RGBA(0, 0, 0, 0.4)),
				).
				Children(func() {
					ui.Box().
						OnClick(func() {}).
						Style(
							s.Position(s.Absolute),
							s.Left(0), s.Top(0), s.Bottom(0),
							s.Width(272),
							s.Background(s.Palette.Surface),
							// Keep the subtle elevation shadow on desktop; skip the
							// large blurred shadow on mobile GPUs where it makes
							// drawers and modals scroll at single-digit FPS.
							s.Dynamic(func() s.Attr {
								if isMobileOS() {
									return s.Shadow(s.BoxShadow{})
								}
								return s.Shadow(s.BoxShadow{Blur: 16, Color: s.RGBA(0, 0, 0, 0.25)})
							}),
							// Keep drawer content clear of the Android status bar,
							// cutout, and gesture/home indicator while the surface
							// itself still paints edge-to-edge.
							s.Dynamic(func() s.Attr {
								in := a.uiCtx.SafeArea().Get()
								return s.Padding(in.Top, 0, in.Bottom, 0)
							}),
						).
						Children(a.sidebarView)
				})
		})
	})
}

func (a *App) sidebarView() {
	ui.Column().
		Role(ui.RoleNavigation).
		Label(a.t("a11y.sidebarNav")).
		Ref(&a.sidebarEl).
		Style(stSidebar).
		Children(func() {
			ui.ScrollView().Style(s.Width(s.Fill), s.Grow(1), s.Padding(8, 10)).Children(func() {
				ui.Column().
					Role(ui.RoleListBox).
					Label(a.t("a11y.sections")).
					FocusGroup(ui.Vertical).
					Style(s.Width(s.Fill), s.Gap(2)).
					Children(func() {
						navBtn := func(id int, label string, countFn func() int) {
							isActive := func() bool { return a.section.Get() == id }
							activate := func() { a.selectSection(id); a.navDrawerOpen.Set(false) }
							ui.Row().
								Role(ui.RoleOption).
								Focusable().
								AccessSelected(isActive).
								Ref(&a.sidebarNavEls[id]).
								Style(s.Dynamic(func() s.Attr {
									if isMobileOS() {
										// Larger touch target for finger input on phones/tablets.
										if isActive() {
											return s.Of(stNavAct, s.MinHeight(48), s.Padding(10, 12))
										}
										return s.Of(stNavItem, s.MinHeight(48), s.Padding(10, 12))
									}
									if isActive() {
										return stNavAct
									}
									return stNavItem
								})).
								OnClick(activate).
								OnKey(onActivateKey(activate)).
								Children(func() {
									ui.Icon(sectionIcon(id)).AccessHidden(true).Style(s.Size(15, 15), s.NoShrink(true), s.Dynamic(func() s.Attr {
										if isActive() {
											return s.TextColor(s.Palette.AccentText)
										}
										return s.TextColor(s.Palette.TextMuted)
									}))
									ui.Text(label).Style(s.Grow(1), s.FontSize(13), s.FontWeight(s.Medium), s.SingleLine(true))
									if countFn != nil {
										ui.Show(func() bool { return a.snapshot.Get().Err == "" }, func() {
											ui.Badge(func() string {
												return fmt.Sprintf("%d", countFn())
											})
										})
									}
								})
						}
						snapCount := func(fn func(*kube.ClusterSnapshot, *smartFilterIndex) int) func() int {
							return func() int {
								sn := a.snapshot.Get()
								return fn(sn, a.filterIndex(sn))
							}
						}

						ui.Text(a.t("nav.group.cluster")).Role(ui.RoleHeading).Level(2).Style(s.Of(stHeadTxt, s.Padding(4, 10, 2, 10)))
						navBtn(sectionOverview, a.t("nav.overview"), nil)
						navBtn(sectionNodes, a.t("nav.nodes"), snapCount(func(sn *kube.ClusterSnapshot, idx *smartFilterIndex) int {
							if !idx.q.HasScope() {
								return len(sn.Nodes)
							}
							cnt := 0
							for _, n := range sn.Nodes {
								if idx.matchNode(n) {
									cnt++
								}
							}
							return cnt
						}))
						navBtn(sectionEvents, a.t("nav.events"), snapCount(func(sn *kube.ClusterSnapshot, idx *smartFilterIndex) int {
							if !idx.q.HasScope() {
								if idx.ns == "" {
									return len(sn.Events)
								}
								cnt := 0
								for _, ev := range sn.Events {
									if idx.matchesNS(ev.Namespace) {
										cnt++
									}
								}
								return cnt
							}
							cnt := 0
							for _, ev := range sn.Events {
								if idx.matchEvent(ev) {
									cnt++
								}
							}
							return cnt
						}))
						navBtn(sectionCRDs, a.t("nav.crds"), func() int { return len(a.snapshot.Get().CRDs) })

						ui.Text(a.t("nav.group.workloads")).Role(ui.RoleHeading).Level(2).Style(s.Of(stHeadTxt, s.Padding(10, 10, 2, 10)))
						navBtn(sectionPods, a.t("nav.pods"), snapCount(func(sn *kube.ClusterSnapshot, idx *smartFilterIndex) int {
							if !idx.q.HasScope() {
								if idx.ns == "" {
									return len(sn.Pods)
								}
								cnt := 0
								for _, p := range sn.Pods {
									if idx.matchesNS(p.Namespace) {
										cnt++
									}
								}
								return cnt
							}
							if len(idx.q.Terms) == 0 {
								return len(idx.scopedPods)
							}
							cnt := 0
							for _, p := range idx.scopedPods {
								if matchesTerms(idx.q.Terms, p.Name, p.Namespace, p.Status, p.NodeName, p.PodIP) {
									cnt++
								}
							}
							return cnt
						}))
						navBtn(sectionDeployments, a.t("nav.deployments"), snapCount(func(sn *kube.ClusterSnapshot, idx *smartFilterIndex) int {
							if !idx.q.HasScope() {
								if idx.ns == "" {
									return len(sn.Deployments)
								}
								cnt := 0
								for _, d := range sn.Deployments {
									if idx.matchesNS(d.Namespace) {
										cnt++
									}
								}
								return cnt
							}
							cnt := 0
							for _, d := range sn.Deployments {
								if idx.matchDeployment(d) {
									cnt++
								}
							}
							return cnt
						}))
						navBtn(sectionReplicaSets, a.t("nav.replicasets"), snapCount(func(sn *kube.ClusterSnapshot, idx *smartFilterIndex) int {
							if !idx.q.HasScope() {
								if idx.ns == "" {
									return len(sn.ReplicaSets)
								}
								cnt := 0
								for _, rs := range sn.ReplicaSets {
									if idx.matchesNS(rs.Namespace) {
										cnt++
									}
								}
								return cnt
							}
							cnt := 0
							for _, rs := range sn.ReplicaSets {
								if idx.matchReplicaSet(rs) {
									cnt++
								}
							}
							return cnt
						}))
						navBtn(sectionStatefulSets, a.t("nav.statefulsets"), snapCount(func(sn *kube.ClusterSnapshot, idx *smartFilterIndex) int {
							if !idx.q.HasScope() {
								if idx.ns == "" {
									return len(sn.StatefulSets)
								}
								cnt := 0
								for _, st := range sn.StatefulSets {
									if idx.matchesNS(st.Namespace) {
										cnt++
									}
								}
								return cnt
							}
							cnt := 0
							for _, st := range sn.StatefulSets {
								if idx.matchStatefulSet(st) {
									cnt++
								}
							}
							return cnt
						}))
						navBtn(sectionDaemonSets, a.t("nav.daemonsets"), snapCount(func(sn *kube.ClusterSnapshot, idx *smartFilterIndex) int {
							if !idx.q.HasScope() {
								if idx.ns == "" {
									return len(sn.DaemonSets)
								}
								cnt := 0
								for _, ds := range sn.DaemonSets {
									if idx.matchesNS(ds.Namespace) {
										cnt++
									}
								}
								return cnt
							}
							cnt := 0
							for _, ds := range sn.DaemonSets {
								if idx.matchDaemonSet(ds) {
									cnt++
								}
							}
							return cnt
						}))
						navBtn(sectionJobs, a.t("nav.jobs"), snapCount(func(sn *kube.ClusterSnapshot, idx *smartFilterIndex) int {
							if !idx.q.HasScope() {
								if idx.ns == "" {
									return len(sn.Jobs)
								}
								cnt := 0
								for _, j := range sn.Jobs {
									if idx.matchesNS(j.Namespace) {
										cnt++
									}
								}
								return cnt
							}
							cnt := 0
							for _, j := range sn.Jobs {
								if idx.matchJob(j) {
									cnt++
								}
							}
							return cnt
						}))
						navBtn(sectionCronJobs, a.t("nav.cronjobs"), snapCount(func(sn *kube.ClusterSnapshot, idx *smartFilterIndex) int {
							if !idx.q.HasScope() {
								if idx.ns == "" {
									return len(sn.CronJobs)
								}
								cnt := 0
								for _, cj := range sn.CronJobs {
									if idx.matchesNS(cj.Namespace) {
										cnt++
									}
								}
								return cnt
							}
							cnt := 0
							for _, cj := range sn.CronJobs {
								if idx.matchCronJob(cj) {
									cnt++
								}
							}
							return cnt
						}))
						navBtn(sectionHPAs, a.t("nav.hpas"), snapCount(func(sn *kube.ClusterSnapshot, idx *smartFilterIndex) int {
							if !idx.q.HasScope() {
								if idx.ns == "" {
									return len(sn.HPAs)
								}
								cnt := 0
								for _, h := range sn.HPAs {
									if idx.matchesNS(h.Namespace) {
										cnt++
									}
								}
								return cnt
							}
							cnt := 0
							for _, h := range sn.HPAs {
								if idx.matchHPA(h) {
									cnt++
								}
							}
							return cnt
						}))
						navBtn(sectionPDBs, a.t("nav.pdbs"), snapCount(func(sn *kube.ClusterSnapshot, idx *smartFilterIndex) int {
							if !idx.q.HasScope() {
								if idx.ns == "" {
									return len(sn.PDBs)
								}
								cnt := 0
								for _, p := range sn.PDBs {
									if idx.matchesNS(p.Namespace) {
										cnt++
									}
								}
								return cnt
							}
							cnt := 0
							for _, p := range sn.PDBs {
								if idx.matchPDB(p) {
									cnt++
								}
							}
							return cnt
						}))

						ui.Text(a.t("nav.group.netStorage")).Role(ui.RoleHeading).Level(2).Style(s.Of(stHeadTxt, s.Padding(10, 10, 2, 10)))
						navBtn(sectionServices, a.t("nav.services"), snapCount(func(sn *kube.ClusterSnapshot, idx *smartFilterIndex) int {
							if !idx.q.HasScope() {
								if idx.ns == "" {
									return len(sn.Services)
								}
								cnt := 0
								for _, sv := range sn.Services {
									if idx.matchesNS(sv.Namespace) {
										cnt++
									}
								}
								return cnt
							}
							cnt := 0
							for _, sv := range sn.Services {
								if idx.matchService(sv) {
									cnt++
								}
							}
							return cnt
						}))
						navBtn(sectionIngresses, a.t("nav.ingresses"), snapCount(func(sn *kube.ClusterSnapshot, idx *smartFilterIndex) int {
							if !idx.q.HasScope() {
								if idx.ns == "" {
									return len(sn.Ingresses)
								}
								cnt := 0
								for _, ing := range sn.Ingresses {
									if idx.matchesNS(ing.Namespace) {
										cnt++
									}
								}
								return cnt
							}
							cnt := 0
							for _, ing := range sn.Ingresses {
								if idx.matchIngress(ing) {
									cnt++
								}
							}
							return cnt
						}))
						navBtn(sectionGateways, a.t("nav.gateways"), snapCount(func(sn *kube.ClusterSnapshot, idx *smartFilterIndex) int {
							if !idx.q.HasScope() {
								if idx.ns == "" {
									return len(sn.Gateways)
								}
								cnt := 0
								for _, gw := range sn.Gateways {
									if idx.matchesNS(gw.Namespace) {
										cnt++
									}
								}
								return cnt
							}
							cnt := 0
							for _, gw := range sn.Gateways {
								if idx.matchGateway(gw) {
									cnt++
								}
							}
							return cnt
						}))
						navBtn(sectionPortForwards, a.t("nav.portForwards"), func() int {
							pfs := *a.pf.items.Get()
							sn := a.snapshot.Get()
							idx := a.filterIndex(sn)
							if !idx.q.HasScope() {
								return len(pfs)
							}
							cnt := 0
							for _, pf := range pfs {
								if idx.matchPortForward(pf) {
									cnt++
								}
							}
							return cnt
						})
						navBtn(sectionPVCs, a.t("nav.pvcs"), snapCount(func(sn *kube.ClusterSnapshot, idx *smartFilterIndex) int {
							if !idx.q.HasScope() {
								if idx.ns == "" {
									return len(sn.PVCs)
								}
								cnt := 0
								for _, pvc := range sn.PVCs {
									if idx.matchesNS(pvc.Namespace) {
										cnt++
									}
								}
								return cnt
							}
							cnt := 0
							for _, pvc := range sn.PVCs {
								if idx.matchPVC(pvc) {
									cnt++
								}
							}
							return cnt
						}))
						navBtn(sectionPVs, a.t("nav.pvs"), snapCount(func(sn *kube.ClusterSnapshot, idx *smartFilterIndex) int {
							if !idx.q.HasScope() {
								return len(sn.PVs)
							}
							cnt := 0
							for _, pv := range sn.PVs {
								if idx.matchPV(pv) {
									cnt++
								}
							}
							return cnt
						}))
						navBtn(sectionStorageClasses, a.t("nav.storageclasses"), snapCount(func(sn *kube.ClusterSnapshot, idx *smartFilterIndex) int {
							if !idx.q.HasScope() {
								return len(sn.StorageClasses)
							}
							return 0
						}))

						ui.Text(a.t("nav.group.config")).Role(ui.RoleHeading).Level(2).Style(s.Of(stHeadTxt, s.Padding(10, 10, 2, 10)))
						navBtn(sectionConfigMaps, a.t("nav.configmaps"), snapCount(func(sn *kube.ClusterSnapshot, idx *smartFilterIndex) int {
							if !idx.q.HasScope() {
								if idx.ns == "" {
									return len(sn.ConfigMaps)
								}
								cnt := 0
								for _, cm := range sn.ConfigMaps {
									if idx.matchesNS(cm.Namespace) {
										cnt++
									}
								}
								return cnt
							}
							cnt := 0
							for _, cm := range sn.ConfigMaps {
								if idx.matchConfigMap(cm) {
									cnt++
								}
							}
							return cnt
						}))
						navBtn(sectionSecrets, a.t("nav.secrets"), snapCount(func(sn *kube.ClusterSnapshot, idx *smartFilterIndex) int {
							if !idx.q.HasScope() {
								if idx.ns == "" {
									return len(sn.Secrets)
								}
								cnt := 0
								for _, sec := range sn.Secrets {
									if idx.matchesNS(sec.Namespace) {
										cnt++
									}
								}
								return cnt
							}
							cnt := 0
							for _, sec := range sn.Secrets {
								if idx.matchSecret(sec) {
									cnt++
								}
							}
							return cnt
						}))

						ui.Text(a.t("nav.group.helm")).Role(ui.RoleHeading).Level(2).Style(s.Of(stHeadTxt, s.Padding(10, 10, 2, 10)))
						navBtn(sectionHelmReleases, a.t("nav.helmReleases"), func() int {
							rels := *a.helmUI.releases.Get()
							sn := a.snapshot.Get()
							idx := a.filterIndex(sn)
							if !idx.q.HasScope() {
								if idx.ns == "" {
									return len(rels)
								}
								cnt := 0
								for _, r := range rels {
									if idx.matchesNS(r.Namespace) {
										cnt++
									}
								}
								return cnt
							}
							cnt := 0
							for _, r := range rels {
								if idx.matchHelmRelease(r) {
									cnt++
								}
							}
							return cnt
						})
						navBtn(sectionHelmRepos, a.t("nav.helmRepos"), nil)
					})
			})

			ui.Divider()
			statusDotColor := func() s.Color {
				sn := a.snapshot.Get()
				if !a.hasClient.Get() || sn.Err != "" {
					return s.Palette.Danger
				}
				if sn.PartialErr != "" {
					return s.Palette.Warning
				}
				if a.watch.connecting.Get() || sn.Syncing {
					return s.Palette.TextMuted
				}
				if a.autoRefresh.Get() && sn.ActiveWatches > 0 {
					return s.Palette.Success
				}
				if !a.autoRefresh.Get() {
					return s.Palette.Warning
				}
				return s.Palette.TextMuted
			}
			watchStatusText := func() string {
				if !a.hasClient.Get() {
					return a.t("status.noKubeconfig")
				}
				sn := a.snapshot.Get()
				if sn.Syncing && sn.SyncTotal > 0 {
					return a.tf("status.syncing", sn.SyncDone, sn.SyncTotal)
				}
				if a.watch.connecting.Get() {
					return a.t("status.connecting")
				}
				if sn.Err != "" {
					return a.t("status.disconnected")
				}
				if sn.PartialErr != "" {
					return a.t("status.partialSync")
				}
				if sn.FetchedAt.IsZero() {
					return a.t("status.connecting")
				}
				if a.autoRefresh.Get() && sn.ActiveWatches > 0 {
					return a.t("status.watching")
				}
				if !a.autoRefresh.Get() {
					return a.t("status.watchPaused")
				}
				return a.t("status.connected")
			}
			watchTooltip := func() string {
				desc := a.tf("topbar.watchTip", ui.ShortcutText(ui.Cmd, ui.KeyR))
				st := watchStatusText()
				sn := a.snapshot.Get()
				if sn.PartialErr != "" && sn.Err == "" {
					ctxName := a.kubeContext.Get()
					if ctxName == "" {
						ctxName = "default"
					}
					st = a.tf("status.partialDetail", ctxName, sn.PartialErr)
				} else if a.hasClient.Get() && !sn.Syncing && !a.watch.connecting.Get() && sn.Err == "" && sn.PartialErr == "" && !sn.FetchedAt.IsZero() {
					ts := sn.FetchedAt.Format("15:04:05")
					if a.autoRefresh.Get() && sn.ActiveWatches > 0 {
						st = a.tf("status.watchingDetail", sn.ActiveWatches, ts)
					} else {
						st = st + " · " + a.tf("status.lastUpdateDetail", ts)
					}
				}
				if a.autoRefresh.Get() {
					return a.tf("topbar.watchTipOn", st, desc)
				}
				return a.tf("topbar.watchTipOff", st, desc)
			}
			ui.Row().Style(s.Width(s.Fill), s.Padding(8, 12), s.Gap(7), s.Align(s.Center)).Tooltip(watchTooltip).Children(func() {
				ui.Box().AccessHidden(true).Style(s.Size(12, 12), s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true)).Children(func() {
					ui.Show(func() bool { return a.watch.connecting.Get() || a.snapshot.Get().Syncing }, func() {
						ui.Spinner().Style(s.Size(12, 12))
					}, func() {
						ui.Box().Style(s.Dynamic(func() s.Attr {
							return s.Of(s.Size(8, 8), s.Radius(4), s.Background(statusDotColor()), s.NoShrink(true))
						}))
					})
				})
				statusEl := ui.Text(watchStatusText).Role(ui.RoleStatus).Style(s.Grow(1), s.FontSize(11), s.SingleLine(true), s.TextColor(statusDotColor))
				ui.Switch(a.autoRefresh, "").
					Label(a.t("topbar.watch")).
					DescribedBy(statusEl).
					Tooltip(watchTooltip).
					OnChange(func() {
						if a.autoRefresh.Peek() {
							a.announce(a.t("a11y.watchEnabled"))
						} else {
							a.announce(a.t("a11y.watchPaused"))
						}
					}).
					Style(s.NoShrink(true))
			})
		})
}

func (a *App) rightWorkspaceView() {
	hostEl := ui.Column().Style(s.Position(s.Relative), s.Width(s.Fill), s.Height(s.Fill), s.MinHeight(0))
	hostSize := hostEl.Size()
	useFullInspector := func() bool { return a.layoutSizeClass() == layoutCompact }
	clampInspector := func(h, totalH float32) float32 {
		const (
			minTop  float32 = 140
			minInsp float32 = 170
			maxInsp float32 = 700
		)
		if totalH > 0 && totalH <= minTop+minInsp+6 {
			capH := max(float32(120), totalH*0.5)
			if h > capH {
				return capH
			}
			if h < 120 {
				return 120
			}
			return h
		}
		maxAllowed := maxInsp
		if totalH > minTop+minInsp+6 {
			if avail := totalH - minTop - 6; avail < maxAllowed {
				maxAllowed = avail
			}
		}
		if h < minInsp {
			h = minInsp
		}
		if h > maxAllowed {
			h = maxAllowed
		}
		return h
	}

	hostEl.Children(func() {
		// Keep mainSectionHost permanently mounted across Inspector open/close so
		// resource tables preserve scroll offsets, column layouts, and keyboard focus.
		ui.Box().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(140), s.Overflow(s.Clip)).Children(a.mainSectionHost)

		ui.Show(func() bool { return a.inspector.Get().Open }, func() {
			ui.Show(useFullInspector, func() {
				// Compact (< 600 DIPs): full-height inspector over the workspace while
				// keeping mainSectionHost mounted so table scroll/selection stays intact.
				ui.Box().Style(
					s.Position(s.Absolute),
					s.Left(0), s.Top(0), s.Right(0), s.Bottom(0),
					s.Background(s.Palette.Surface),
					s.Overflow(s.Clip),
				).Children(a.inspectorView)
			}, func() {
				var (
					dragging bool
					startY   float32
					startH   float32
				)
				hovered := ui.NewSignal(false)
				dragActive := ui.NewSignal(false)

				ui.Box().
					Role(ui.RoleSplitter).
					Label(a.t("a11y.inspectorDivider")).
					Focusable().
					Style(s.Dynamic(func() s.Attr {
						col := s.Palette.Border
						if hovered.Get() || dragActive.Get() {
							col = s.Palette.Accent
						}
						return s.Of(
							s.Width(s.Fill),
							s.Height(5),
							s.NoShrink(true),
							s.Cursor(s.CursorResizeRow),
							s.Background(s.Palette.Surface),
							s.BorderWidth(1, 0, 0, 0),
							s.BorderColor(col),
						)
					})).
					OnHover(func(in bool) { hovered.Set(in) }).
					OnPointer(func(e ui.PointerEvent) {
						switch e.Kind {
						case ui.PointerPress:
							if e.Button != 0 {
								return
							}
							if e.Clicks >= 2 {
								a.inspectorHeight.Set(clampInspector(270, ui.Untrack(hostSize.Get).Height))
								return
							}
							dragging = true
							startY = e.Window.Y
							startH = a.inspectorHeight.Peek()
							dragActive.Set(true)
						case ui.PointerMove:
							if !dragging {
								return
							}
							dy := startY - e.Window.Y
							a.inspectorHeight.Set(clampInspector(startH+dy, ui.Untrack(hostSize.Get).Height))
						case ui.PointerRelease, ui.PointerCancel:
							dragging = false
							dragActive.Set(false)
						}
					}).
					OnKey(func(e ui.KeyEvent) bool {
						const step float32 = 24
						totalH := ui.Untrack(hostSize.Get).Height
						switch e.Key {
						case ui.KeyUp:
							a.inspectorHeight.Set(clampInspector(a.inspectorHeight.Peek()+step, totalH))
							return true
						case ui.KeyDown:
							a.inspectorHeight.Set(clampInspector(a.inspectorHeight.Peek()-step, totalH))
							return true
						case ui.KeyHome:
							a.inspectorHeight.Set(clampInspector(700, totalH))
							return true
						case ui.KeyEnd:
							a.inspectorHeight.Set(clampInspector(170, totalH))
							return true
						}
						return false
					})

				ui.Box().Style(s.Dynamic(func() s.Attr {
					h := clampInspector(a.inspectorHeight.Get(), hostSize.Get().Height)
					return s.Of(s.Width(s.Fill), s.Height(h), s.NoShrink(true), s.Overflow(s.Clip))
				})).Children(a.inspectorView)
			})
		})
	})
}

func (a *App) mainSectionHost() {
	ui.Column().
		Role(ui.RoleMain).
		Label(a.currentSectionTitle).
		TabStop(false).
		Ref(&a.mainHostEl).
		Style(stMain).
		Children(func() {
			ui.Show(func() bool {
				// Allow browsing offline Chart Repos even without a connected cluster;
				// all cluster views show the welcoming Connect Cluster onboarding view.
				return !a.hasClusterOrMockData() && a.section.Get() != sectionHelmRepos
			}, a.noClusterView, func() {
				ui.Show(func() bool {
					if a.section.Get() == sectionHelmRepos {
						return false
					}
					if a.clusterSwitching.Get() {
						return true
					}
					sn := a.snapshot.Get()
					return a.hasClient.Get() && !snapshotHasAnyData(sn) && (a.watch.connecting.Get() || a.loading.Get())
				}, a.clusterConnectingView, func() {
					ui.Show(func() bool {
						return a.snapshot.Get().Err != "" && a.section.Get() != sectionHelmRepos
					}, a.clusterErrorView, func() {
						a.activeFilterBannerView()

						ui.Show(func() bool { return a.section.Get() == sectionOverview }, a.overviewView)
						ui.Show(func() bool { return a.section.Get() == sectionNodes }, a.nodesView)
						ui.Show(func() bool { return a.section.Get() == sectionEvents }, a.eventsView)
						ui.Show(func() bool { return a.section.Get() == sectionCRDs }, a.crdsView)
						ui.Show(func() bool { return a.section.Get() == sectionPods }, a.podsView)
						ui.Show(func() bool { return a.section.Get() == sectionDeployments }, a.deploymentsView)
						ui.Show(func() bool { return a.section.Get() == sectionReplicaSets }, a.replicaSetsView)
						ui.Show(func() bool { return a.section.Get() == sectionStatefulSets }, a.statefulSetsView)
						ui.Show(func() bool { return a.section.Get() == sectionDaemonSets }, a.daemonSetsView)
						ui.Show(func() bool { return a.section.Get() == sectionJobs }, a.jobsView)
						ui.Show(func() bool { return a.section.Get() == sectionCronJobs }, a.cronJobsView)
						ui.Show(func() bool { return a.section.Get() == sectionHPAs }, a.hpasView)
						ui.Show(func() bool { return a.section.Get() == sectionPDBs }, a.pdbsView)
						ui.Show(func() bool { return a.section.Get() == sectionServices }, a.servicesView)
						ui.Show(func() bool { return a.section.Get() == sectionIngresses }, a.ingressesView)
						ui.Show(func() bool { return a.section.Get() == sectionGateways }, a.gatewaysView)
						ui.Show(func() bool { return a.section.Get() == sectionPortForwards }, a.portForwardsView)
						ui.Show(func() bool { return a.section.Get() == sectionPVCs }, a.pvcsView)
						ui.Show(func() bool { return a.section.Get() == sectionPVs }, a.pvsView)
						ui.Show(func() bool { return a.section.Get() == sectionStorageClasses }, a.storageClassesView)
						ui.Show(func() bool { return a.section.Get() == sectionConfigMaps }, a.configMapsView)
						ui.Show(func() bool { return a.section.Get() == sectionSecrets }, a.secretsView)
						ui.Show(func() bool { return a.section.Get() == sectionHelmReleases }, a.helmReleasesView)
						ui.Show(func() bool { return a.section.Get() == sectionHelmRepos }, a.helmReposView)
					})
				})
			})
		})
}

func (a *App) focusFind() {
	ins := a.inspector.Peek()
	if ins.Open && ins.Kind == "Pod" && a.insp.tab.Peek() == podTabLogs && a.logs.findEl.Valid() {
		a.logs.findEl.Focus()
		return
	}
	// If in compact mode and compact search is not open, open it first (safe no-op on desktop)
	if a.layoutSizeClass() == layoutCompact && !a.compactSearchOpen.Peek() {
		a.compactSearchOpen.Set(true)
	}
	a.searchEl.Focus()
}
