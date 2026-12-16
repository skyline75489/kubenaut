package app

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	"github.com/skyline75489/kubenaut/internal/helm"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func (a *App) helmReleasesView() {
	cols := []ui.TableColumn{
		{Title: a.t("col.namespace"), ID: "ns", Width: 115, MinWidth: 80, Sortable: true},
		{Title: a.t("col.release"), ID: "name", Width: 170, MinWidth: 115, Sortable: true},
		{Title: a.t("col.revision"), ID: "rev", Width: 75, MinWidth: 60, Align: s.End, Sortable: true},
		{Title: a.t("col.status"), ID: "status", Width: 115, MinWidth: 90, Sortable: true},
		{Title: a.t("col.chart"), ID: "chart", Width: 185, MinWidth: 120, Sortable: true},
		{Title: a.t("col.appVersion"), ID: "appver", Width: 108, MinWidth: 80, Sortable: true},
		{Title: a.t("col.description"), ID: "desc", Width: 0, MinWidth: 120, Sortable: true},
		{Title: a.t("col.age"), ID: "age", Width: 65, MinWidth: 50, Align: s.End, Sortable: true},
	}

	type helmRelKey struct {
		rels *[]helm.ReleaseItem
		ns   string
		raw  string
		ord  ui.SortOrder
	}
	itemsFn := memoViewItems(func() (helmRelKey, func() []helm.ReleaseItem) {
		sn := a.snapshot.Get()
		idx := a.filterIndex(sn)
		relsPtr := a.helmUI.releases.Get()
		ord := a.tables.helmReleases.sort.Get()
		k := helmRelKey{rels: relsPtr, ns: idx.ns, raw: idx.raw, ord: ord}
		return k, func() []helm.ReleaseItem {
			rels := *relsPtr
			out := make([]helm.ReleaseItem, 0, len(rels))
			for _, r := range rels {
				if idx.matchHelmRelease(r) {
					out = append(out, r)
				}
			}
			slices.SortFunc(out, func(x, y helm.ReleaseItem) int {
				var c int
				switch ord.Column {
				case "ns":
					c = cmp.Compare(x.Namespace, y.Namespace)
				case "rev":
					c = cmp.Compare(x.Revision, y.Revision)
				case "status":
					c = cmp.Compare(x.Status, y.Status)
				case "chart":
					c = cmp.Compare(x.Chart, y.Chart)
				case "appver":
					c = cmp.Compare(x.AppVersion, y.AppVersion)
				case "desc":
					c = cmp.Compare(x.Description, y.Description)
				case "age":
					c = y.UpdatedAt.Compare(x.UpdatedAt)
				default:
					c = cmp.Compare(x.Name, y.Name)
				}
				return applySortDir(c, ord.Descending)
			})
			return out
		}
	})

	sectionHeader(sectionHelmReleases, a.t("sec.helmReleases"),
		func() int { return len(itemsFn()) },
		func() int { return len(*a.helmUI.releases.Get()) },
		func() {
			ui.Button(a.t("btn.browseChartRepos")).OnClick(func() {
				a.selectSection(sectionHelmRepos)
			})
			ui.PrimaryButton(a.t("btn.installChart")).OnClick(func() {
				a.openInstallChartModal("", "", "")
			})
		},
	)

	ui.Show(func() bool { return a.helmUI.err.Get() != "" }, func() {
		ui.Text(func() string { return a.tf("warn.helm", a.helmUI.err.Get()) }).
			Role(ui.RoleAlert).
			Style(s.TextColor(s.Palette.Warning), s.FontSize(12))
	})

	ui.Watch(a.tables.helmReleases.sel.Get, func(sel, _ string) {
		if sel == "" {
			return
		}
		selNS, selName, _ := strings.Cut(sel, "/")
		for _, r := range *a.helmUI.releases.Peek() {
			if r.Namespace == selNS && r.Name == selName {
				a.openInspector("HelmRelease", r.Namespace, r.Name, "", nil, 0)
				break
			}
		}
	})

	ui.Show(func() bool { return len(itemsFn()) > 0 }, func() {
		keyFn := func(r helm.ReleaseItem) string { return r.Namespace + "/" + r.Name }
		tb := ui.Table(itemsFn, keyFn, cols, func(r helm.ReleaseItem, col int) {
			switch col {
			case 0:
				cellText(r.Namespace, stMuted)
			case 1:
				cellText(r.Name, s.FontWeight(s.Medium))
			case 2:
				cellText(fmt.Sprintf("%d", r.Revision), stMono)
			case 3:
				statusCell(r.Status)
			case 4:
				cellText(r.Chart, stMono)
			case 5:
				cellText(r.AppVersion, stMuted)
			case 6:
				cellText(r.Description, stMuted)
			case 7:
				cellText(r.Age, stMuted)
			}
		}).Label(a.t("sec.helmReleases")).RowLabel(func(r helm.ReleaseItem) string {
			return fmt.Sprintf("%s/%s, rev %d, %s, %s", r.Namespace, r.Name, r.Revision, r.Status, r.Chart)
		}).RoundRows().Sort(a.tables.helmReleases.sort).Select(a.tables.helmReleases.sel).OnActivate(func(r helm.ReleaseItem) {
			a.drillDownFilter("helm", r.Namespace, r.Name, sectionPods)
		}).CellMenu(func(m *ui.Menu, r helm.ReleaseItem, _ int) {
			m.Item(a.t("menu.showReleaseRes")).OnClick(func() {
				a.drillDownFilter("helm", r.Namespace, r.Name, sectionPods)
			})
			m.Separator()
			dis, reason := a.actionDisabledReason("update", "", "secrets", r.Namespace, "")
			m.Item(a.t("menu.upgradeHelm")).Disabled(dis).Tooltip(reason).OnClick(func() {
				a.toast(a.t("loading.helmValues"))
				gen := a.contextGen.Load()
				hc := a.helm
				a.safeGo("helm-release-values", func() {
					vals := ""
					var loadErr error
					if hc != nil {
						v, err := hc.GetReleaseUserValues(r.Namespace, r.Name)
						if err != nil {
							loadErr = err
						} else {
							vals = v
						}
					}
					a.postUI(func() {
						if a.contextGen.Load() != gen {
							return
						}
						if loadErr != nil {
							a.toast(a.tf("toast.helmValuesLoadFailed", loadErr.Error()))
						}
						a.openUpgradeReleaseModal(r.Namespace, r.Name, vals)
					})
				})
			})
			if r.Revision > 1 {
				prevRev := r.Revision - 1
				dis, reason := a.actionDisabledReason("update", "", "secrets", r.Namespace, "")
				m.Item(a.tf("menu.rollbackHelm", prevRev)).Disabled(dis).Tooltip(reason).OnClick(func() {
					a.confirmRollbackHelm(r.Namespace, r.Name, prevRev)
				})
			}
			m.Separator()
			m.Item(a.t("menu.copyRelName")).OnClick(func() { a.copyText(r.Name, "Release") })
			disDel, reasonDel := a.actionDisabledReason("delete", "", "secrets", r.Namespace, "")
			m.Item(a.t("menu.uninstallHelm")).Danger().Disabled(disDel).Tooltip(reasonDel).OnClick(func() {
				a.confirmUninstallHelm(r.Namespace, r.Name)
			})
		}).Style(s.Width(s.Fill), s.Grow(1))
		keepSelectedRowVisible(a, tb, itemsFn, keyFn, a.tables.helmReleases.sel)
	}, func() {
		ui.Show(a.helmUI.listLoading.Get, func() {
			ui.Column().Role(ui.RoleStatus).Busy(true).Style(
				s.Width(s.Fill), s.Grow(1), s.Align(s.Center), s.Justify(s.Center),
				s.Padding(28), s.Gap(10), s.Radius(8),
				s.Background(s.Palette.Surface), s.BorderWidth(1), s.BorderColor(s.Palette.Border),
			).Children(func() {
				ui.Spinner().Label(a.tf("loading.resource", a.t("sec.helmReleases"))).Style(s.Size(22, 22))
				ui.Text(a.tf("loading.resource", a.t("sec.helmReleases"))).Style(s.FontSize(14), s.FontWeight(s.Semibold))
			})
		}, func() {
			a.emptyStateView(iconHelmReleases, a.t("sec.helmReleases"), a.t("empty.helmReleases"), false, a.t("btn.installChart"), func() {
				a.openInstallChartModal("", "", "")
			})
		})
	})
}

func (a *App) helmReposView() {
	sectionHeader(sectionHelmRepos, a.t("sec.helmRepos"),
		func() int { return len(*a.helmUI.charts.Get()) },
		nil,
		func() {
			ui.MenuButton(a.t("btn.quickAddRepo"), func(m *ui.Menu) {
				presets := []struct{ name, url string }{
					{"bitnami", "https://charts.bitnami.com/bitnami"},
					{"prometheus-community", "https://prometheus-community.github.io/helm-charts"},
					{"grafana", "https://grafana.github.io/helm-charts"},
					{"jetstack", "https://charts.jetstack.io"},
				}
				for _, pr := range presets {
					p := pr
					m.Item(p.name + " (" + p.url + ")").OnClick(func() {
						a.helmUI.newRepoName.Set(p.name)
						a.helmUI.newRepoURL.Set(p.url)
					})
				}
			})
			ui.Button(func() string {
				if a.helmUI.repoLoading.Get() {
					return a.t("btn.updatingIndexes")
				}
				return a.t("btn.updateAllIndexes")
			}).Disabled(a.helmUI.repoLoading).OnClick(func() {
				if a.helm == nil {
					return
				}
				a.helmUI.repoLoading.Set(true)
				a.safeGo("helm-update-repos", func() {
					err := a.helm.UpdateAllRepos()
					a.postUI(func() {
						a.helmUI.repoLoading.Set(false)
						if err != nil {
							a.toast("Repo update error: " + err.Error())
						} else {
							a.toast(a.t("toast.helmReposUpdated"))
						}
						a.reloadHelmRepos()
					})
				})
			})
			ui.PrimaryButton(a.t("btn.installFromOCI")).OnClick(func() {
				a.openInstallChartModal("", "", "")
			})
		},
	)

	ui.Row().Role(ui.RoleForm).Label(a.t("helm.addRepo")).Style(stPanelCard, s.Align(s.Center), s.Gap(8)).Children(func() {
		ui.Text(a.t("helm.addRepo")).Style(s.FontWeight(s.Semibold), s.FontSize(12))
		ui.TextInput(a.helmUI.newRepoName).Placeholder(a.t("helm.repoNamePh")).Label(a.t("a11y.repoName")).Style(s.Width(160))
		ui.TextInput(a.helmUI.newRepoURL).Placeholder(a.t("helm.repoURLPh")).Label(a.t("a11y.repoURL")).Style(s.Grow(1))
		ui.PrimaryButton(a.t("helm.addFetchIndex")).Disabled(a.helmUI.repoLoading).OnClick(func() {
			if a.helm == nil {
				return
			}
			name := strings.TrimSpace(a.helmUI.newRepoName.Peek())
			repoURL := strings.TrimSpace(a.helmUI.newRepoURL.Peek())
			if name == "" || repoURL == "" {
				a.toast("Enter both repository name and URL")
				return
			}
			a.helmUI.repoLoading.Set(true)
			a.safeGo("helm-add-repo", func() {
				err := a.helm.AddOrUpdateRepo(name, repoURL)
				a.postUI(func() {
					a.helmUI.repoLoading.Set(false)
					if err != nil {
						a.toast("Add repo failed: " + err.Error())
						return
					}
					a.helmUI.newRepoName.Set("")
					a.helmUI.newRepoURL.Set("")
					a.toast(a.tf("toast.helmRepoAdded", name))
					a.reloadHelmRepos()
				})
			})
		})
	})

	ui.Show(func() bool { return a.helmUI.repoErr.Get() != "" }, func() {
		ui.Text(func() string { return a.tf("warn.helm", a.helmUI.repoErr.Get()) }).
			Role(ui.RoleAlert).
			Style(s.TextColor(s.Palette.Warning), s.FontSize(12))
	})

	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8), s.Wrap(true)).Children(func() {
		ui.Select(a.helmUI.repoFilter, func() []string {
			opts := []string{a.t("helm.repos.all")}
			for _, rp := range *a.helmUI.repos.Get() {
				opts = append(opts, rp.Name)
			}
			return opts
		}).Label(a.t("a11y.repoFilter")).Style(s.Width(190))

		a.searchField(a.helmUI.chartQuery, a.t("helm.searchChartsPh"), a.t("a11y.searchCharts"), s.Width(280))

		ui.Button(a.t("helm.installSelected")).
			Disabled(func() bool { return a.tables.helmCharts.sel.Get() == "" }).
			OnClick(func() {
				sel := a.tables.helmCharts.sel.Peek()
				ver := ""
				for _, ch := range *a.helmUI.charts.Peek() {
					if ch.Ref == sel {
						ver = ch.Version
						break
					}
				}
				if sel != "" {
					a.openInstallChartModal(sel, ver, "")
				}
			})

		ui.Spacer()
		ui.For(func() []helm.RepoItem { return *a.helmUI.repos.Get() }, func(r helm.RepoItem) string { return r.Name }, func(r helm.RepoItem) {
			filterRepo := func() { a.helmUI.repoFilter.Set(r.Name) }
			ui.Row().
				Role(ui.RoleButton).
				Focusable().
				Label(a.tf("a11y.filterByRepoChip", r.Name, r.ChartCount)).
				Style(s.Padding(4, 8), s.Gap(6), s.Align(s.Center), s.Radius(6), s.Background(s.Palette.Surface), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Cursor(s.CursorPointer), s.Hover(s.Background(s.Palette.SurfaceHover))).
				OnClick(filterRepo).
				OnKey(onActivateKey(filterRepo)).
				ContextMenu(func(m *ui.Menu) {
					m.Item(a.tf("menu.filterByRepo", r.Name)).OnClick(filterRepo)
					m.Item(a.t("menu.copyURL")).OnClick(func() { a.copyText(r.URL, "URL") })
					m.Separator()
					m.Item(a.t("menu.removeRepo")).Danger().OnClick(func() {
						if err := a.helm.RemoveRepo(r.Name); err != nil {
							a.toast(a.tf("toast.helmRepoRemoveFailed", r.Name, err.Error()))
							return
						}
						if a.helmUI.repoFilter.Peek() == r.Name {
							a.helmUI.repoFilter.Set(a.t("helm.repos.all"))
						}
						a.toast(a.tf("toast.helmRepoRemoved", r.Name))
						a.reloadHelmRepos()
					})
				}).Children(func() {
				ui.Text(r.Name).Style(s.FontSize(12), s.FontWeight(s.Medium))
				ui.Badge(fmt.Sprintf("%d", r.ChartCount))
			})
		})
	})

	cols := []ui.TableColumn{
		{Title: a.t("col.chart"), ID: "chart", Width: 230, MinWidth: 140, Sortable: true},
		{Title: a.t("col.latestVersion"), ID: "ver", Width: 120, MinWidth: 90, Sortable: true},
		{Title: a.t("col.appVersion"), ID: "appver", Width: 120, MinWidth: 90, Sortable: true},
		{Title: a.t("col.description"), ID: "desc", Width: 0, MinWidth: 200, Sortable: true},
	}

	type chartKey struct {
		ptr *[]helm.ChartItem
		ord ui.SortOrder
	}
	chartItemsFn := memoViewItems(func() (chartKey, func() []helm.ChartItem) {
		ptr := a.helmUI.charts.Get()
		ord := a.tables.helmCharts.sort.Get()
		return chartKey{ptr: ptr, ord: ord}, func() []helm.ChartItem {
			src := *ptr
			out := make([]helm.ChartItem, len(src))
			copy(out, src)
			slices.SortFunc(out, func(x, y helm.ChartItem) int {
				var c int
				switch ord.Column {
				case "ver":
					c = cmp.Compare(x.Version, y.Version)
				case "appver":
					c = cmp.Compare(x.AppVersion, y.AppVersion)
				case "desc":
					c = cmp.Compare(x.Description, y.Description)
				default:
					c = cmp.Compare(x.Ref, y.Ref)
				}
				return applySortDir(c, ord.Descending)
			})
			return out
		}
	})

	ui.Show(func() bool { return len(*a.helmUI.charts.Get()) > 0 }, func() {
		keyFn := func(ch helm.ChartItem) string { return ch.Ref }
		tb := ui.Table(chartItemsFn, keyFn, cols, func(ch helm.ChartItem, col int) {
			switch col {
			case 0:
				cellText(ch.Ref, s.FontWeight(s.Semibold), stMono)
			case 1:
				cellText(ch.Version, stMono)
			case 2:
				cellText(ch.AppVersion, stMuted)
			case 3:
				cellText(ch.Description, stMuted)
			}
		}).Label(a.t("sec.helmRepos")).RowLabel(func(ch helm.ChartItem) string {
			return fmt.Sprintf("%s, v%s", ch.Ref, ch.Version)
		}).RoundRows().Sort(a.tables.helmCharts.sort).Select(a.tables.helmCharts.sel).OnActivate(func(ch helm.ChartItem) {
			a.openInstallChartModal(ch.Ref, ch.Version, "")
		}).CellMenu(func(m *ui.Menu, ch helm.ChartItem, _ int) {
			m.Item(a.tf("menu.installChartRef", ch.Ref)).OnClick(func() {
				a.openInstallChartModal(ch.Ref, ch.Version, "")
			})
			m.Item(a.t("menu.copyChartRef")).OnClick(func() {
				a.copyText(ch.Ref, "Chart")
			})
		}).Style(s.Width(s.Fill), s.Grow(1))
		keepSelectedRowVisible(a, tb, chartItemsFn, keyFn, a.tables.helmCharts.sel)
	}, func() {
		ui.Column().Style(
			s.Width(s.Fill), s.Grow(1), s.Align(s.Center), s.Justify(s.Center),
			s.Padding(28), s.Gap(10), s.Radius(8),
			s.Background(s.Palette.Surface), s.BorderWidth(1), s.BorderColor(s.Palette.Border),
		).Children(func() {
			ui.Box().AccessHidden(true).Style(s.Size(44, 44), s.Radius(22), s.Background(s.Palette.SurfaceHover), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
				ui.Icon(iconHelmRepos).Style(s.Size(20, 20), s.TextColor(s.Palette.TextMuted))
			})
			ui.Text(a.t("empty.helmChartsTitle")).Role(ui.RoleHeading).Level(2).Style(s.FontSize(15), s.FontWeight(s.Semibold))
			ui.Text(a.t("empty.helmChartsSub")).Style(stMuted)
			ui.PrimaryButton(a.t("btn.installFromOCI")).OnClick(func() {
				a.openInstallChartModal("", "", "")
			})
		})
	})
}
