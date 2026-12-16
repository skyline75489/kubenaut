package app

import (
	"fmt"
	"strings"

	"github.com/skyline75489/kubenaut/internal/kube"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type overviewStats struct {
	nodesTotal    int
	nodesReady    int
	nodesCPUCap   int64 // total node CPU capacity (millicores)
	nodesMemCap   int64 // total node Memory capacity (bytes)
	podsTotal     int
	podsRunning   int
	podsUnhealthy int
	unhealthyPods []kube.PodItem
	depsTotal     int
	stssTotal     int
	dssTotal      int
	workloadsWarn bool
	pvcsTotal     int
	pvcsBound     int
	pvcsPending   int
	helmTotal     int
	helmDeployed  int
	helmFailed    int
	warnCount     int
	recentWarns   []kube.EventItem
}

func isHealthyPodStatus(status string) bool {
	return strings.EqualFold(status, "Running") ||
		strings.EqualFold(status, "Succeeded") ||
		strings.EqualFold(status, "Completed")
}

func (a *App) overviewView() {
	// Compute all Overview card metrics and attention feeds in ONE single pass per
	// (snapshot, namespace, helmReleases) change instead of scanning Pods/Events 4-5x.
	stats := ui.NewMemoFunc(func() *overviewStats {
		sn := a.snapshot.Get()
		selNS := a.namespace.Get()
		allNS := isAllNamespaces(selNS)
		rels := *a.helmUI.releases.Get()

		matchNS := func(ns string) bool {
			return allNS || ns == "" || ns == selNS
		}

		st := &overviewStats{
			nodesTotal: len(sn.Nodes),
		}
		for _, n := range sn.Nodes {
			if strings.HasPrefix(n.Status, "Ready") {
				st.nodesReady++
			}
			st.nodesCPUCap += kube.ParseCPUQuantity(n.CPU)
			st.nodesMemCap += kube.ParseMemoryQuantity(n.Memory)
		}
		for _, p := range sn.Pods {
			if !matchNS(p.Namespace) {
				continue
			}
			st.podsTotal++
			if isHealthyPodStatus(p.Status) {
				st.podsRunning++
			} else {
				st.podsUnhealthy++
				if len(st.unhealthyPods) < 8 {
					st.unhealthyPods = append(st.unhealthyPods, p)
				}
			}
		}
		for _, d := range sn.Deployments {
			if !matchNS(d.Namespace) {
				continue
			}
			st.depsTotal++
			if d.ReadyReplicas < d.DesiredReplicas {
				st.workloadsWarn = true
			}
		}
		for _, sts := range sn.StatefulSets {
			if !matchNS(sts.Namespace) {
				continue
			}
			st.stssTotal++
			if sts.ReadyReplicas < sts.DesiredReplicas {
				st.workloadsWarn = true
			}
		}
		for _, ds := range sn.DaemonSets {
			if !matchNS(ds.Namespace) {
				continue
			}
			st.dssTotal++
		}
		for _, pvc := range sn.PVCs {
			if !matchNS(pvc.Namespace) {
				continue
			}
			st.pvcsTotal++
			if pvc.Status == "Bound" {
				st.pvcsBound++
			} else {
				st.pvcsPending++
			}
		}
		for _, r := range rels {
			if !matchNS(r.Namespace) {
				continue
			}
			st.helmTotal++
			switch r.Status {
			case "deployed":
				st.helmDeployed++
			case "failed":
				st.helmFailed++
			}
		}
		for _, ev := range sn.Events {
			if matchNS(ev.Namespace) && strings.EqualFold(ev.Type, "Warning") {
				st.warnCount++
				if len(st.recentWarns) < 10 {
					st.recentWarns = append(st.recentWarns, ev)
				}
			}
		}
		return st
	}, func(_, _ *overviewStats) bool { return false })

	sectionHeader(sectionOverview, a.t("overview.title"), nil, nil, func() {
		applyDis := func() bool {
			dis, _ := a.actionDisabledReason("patch", "", "configmaps", "", "")
			return dis
		}
		applyTip := func() string {
			_, reason := a.actionDisabledReason("patch", "", "configmaps", "", "")
			return reason
		}
		ui.Button(a.t("overview.applyYAML")).Disabled(applyDis).Tooltip(applyTip).OnClick(func() {
			a.openNewYAMLModal("apiVersion: v1\nkind: ConfigMap\nmetadata:\n  name: example-config\n  namespace: default\ndata:\n  key: value\n")
		})
		installDis := func() bool {
			dis, _ := a.actionDisabledReason("create", "", "secrets", "", "")
			return dis
		}
		installTip := func() string {
			_, reason := a.actionDisabledReason("create", "", "secrets", "", "")
			return reason
		}
		ui.PrimaryButton(a.t("overview.installHelm")).Disabled(installDis).Tooltip(installTip).OnClick(func() {
			a.openInstallChartModal("", "", "")
		})
	})

	ui.Row().Role(ui.RoleRegion).Label(a.t("a11y.clusterSummary")).Style(s.Width(s.Fill), s.Gap(10), s.Wrap(true)).Children(func() {
		metricCard := func(title string, targetSection int, mainVal func(*overviewStats) string, subVal func(*overviewStats) string, subColor func(*overviewStats) s.Color) {
			activate := func() { a.selectSection(targetSection) }
			ui.Column().
				Role(ui.RoleButton).
				Focusable().
				Style(stCard).
				OnClick(activate).
				OnKey(onActivateKey(activate)).
				Children(func() {
					ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(6)).Children(func() {
						ui.Text(title).Style(stHeadTxt, s.Grow(1))
						ui.Icon(sectionIcon(targetSection)).AccessHidden(true).Style(s.Size(14, 14), s.TextColor(s.Palette.TextMuted), s.NoShrink(true))
					})
					ui.Text(func() string { return mainVal(stats.Get()) }).Style(s.FontSize(22), s.FontWeight(s.Bold))
					ui.Row().Style(s.Align(s.Center), s.Gap(6)).Children(func() {
						ui.Box().AccessHidden(true).Style(s.Dynamic(func() s.Attr {
							return s.Of(s.Size(6, 6), s.Radius(3), s.Background(subColor(stats.Get())), s.NoShrink(true))
						}))
						ui.Text(func() string { return subVal(stats.Get()) }).Style(s.FontSize(11), s.SingleLine(true), s.TextColor(func() s.Color {
							return subColor(stats.Get())
						})).TooltipTruncated()
					})
				})
		}

		metricCard(a.t("overview.card.nodes"), sectionNodes,
			func(st *overviewStats) string { return fmt.Sprintf("%d", st.nodesTotal) },
			func(st *overviewStats) string { return a.tf("overview.card.nodesReady", st.nodesReady) },
			func(st *overviewStats) s.Color {
				if st.nodesReady < st.nodesTotal {
					return s.Palette.Warning
				}
				return s.Palette.Success
			},
		)

		ui.Show(func() bool {
			m := a.metrics.Get()
			return m != nil && m.Available && len(m.Nodes) > 0
		}, func() {
			metricCard(a.t("overview.card.cpuUsage"), sectionNodes,
				func(st *overviewStats) string {
					m := a.metrics.Get()
					if m == nil || !m.Available {
						return "-"
					}
					if st.nodesCPUCap > 0 {
						pct := int((m.TotalCPU * 100) / st.nodesCPUCap)
						return fmt.Sprintf("%d%%", pct)
					}
					return kube.FormatCPUMilli(m.TotalCPU)
				},
				func(st *overviewStats) string {
					m := a.metrics.Get()
					if m == nil || !m.Available {
						return ""
					}
					if st.nodesCPUCap > 0 {
						return fmt.Sprintf("%s / %s", kube.FormatCPUMilli(m.TotalCPU), kube.FormatCPUMilli(st.nodesCPUCap))
					}
					return kube.FormatCPUMilli(m.TotalCPU)
				},
				func(st *overviewStats) s.Color {
					m := a.metrics.Get()
					if m != nil && st.nodesCPUCap > 0 {
						pct := (m.TotalCPU * 100) / st.nodesCPUCap
						if pct >= 85 {
							return s.Palette.Danger
						}
						if pct >= 70 {
							return s.Palette.Warning
						}
					}
					return s.Palette.Success
				},
			)
			metricCard(a.t("overview.card.memUsage"), sectionNodes,
				func(st *overviewStats) string {
					m := a.metrics.Get()
					if m == nil || !m.Available {
						return "-"
					}
					if st.nodesMemCap > 0 {
						pct := int((m.TotalMem * 100) / st.nodesMemCap)
						return fmt.Sprintf("%d%%", pct)
					}
					return kube.FormatMemoryBytes(m.TotalMem)
				},
				func(st *overviewStats) string {
					m := a.metrics.Get()
					if m == nil || !m.Available {
						return ""
					}
					if st.nodesMemCap > 0 {
						return fmt.Sprintf("%s / %s", kube.FormatMemoryBytes(m.TotalMem), kube.FormatMemoryBytes(st.nodesMemCap))
					}
					return kube.FormatMemoryBytes(m.TotalMem)
				},
				func(st *overviewStats) s.Color {
					m := a.metrics.Get()
					if m != nil && st.nodesMemCap > 0 {
						pct := (m.TotalMem * 100) / st.nodesMemCap
						if pct >= 85 {
							return s.Palette.Danger
						}
						if pct >= 70 {
							return s.Palette.Warning
						}
					}
					return s.Palette.Success
				},
			)
		})

		metricCard(a.t("overview.card.pods"), sectionPods,
			func(st *overviewStats) string { return fmt.Sprintf("%d", st.podsTotal) },
			func(st *overviewStats) string {
				if st.podsUnhealthy > 0 {
					return a.tf("overview.card.podsAttn", st.podsRunning, st.podsUnhealthy)
				}
				return a.tf("overview.card.podsRunning", st.podsRunning)
			},
			func(st *overviewStats) s.Color {
				if st.podsUnhealthy > 0 {
					return s.Palette.Warning
				}
				return s.Palette.Success
			},
		)

		metricCard(a.t("overview.card.workloads"), sectionDeployments,
			func(st *overviewStats) string { return fmt.Sprintf("%d", st.depsTotal+st.stssTotal+st.dssTotal) },
			func(st *overviewStats) string {
				return a.tf("overview.card.workloadsSub", st.depsTotal, st.stssTotal, st.dssTotal)
			},
			func(st *overviewStats) s.Color {
				if st.workloadsWarn {
					return s.Palette.Warning
				}
				return s.Palette.Success
			},
		)

		metricCard(a.t("overview.card.storage"), sectionPVCs,
			func(st *overviewStats) string { return fmt.Sprintf("%d", st.pvcsTotal) },
			func(st *overviewStats) string {
				if st.pvcsPending > 0 {
					return a.tf("overview.card.pvcPending", st.pvcsBound, st.pvcsPending)
				}
				return a.tf("overview.card.pvcBound", st.pvcsBound)
			},
			func(st *overviewStats) s.Color {
				if st.pvcsPending > 0 {
					return s.Palette.Warning
				}
				return s.Palette.Success
			},
		)

		metricCard(a.t("overview.card.helm"), sectionHelmReleases,
			func(st *overviewStats) string { return fmt.Sprintf("%d", st.helmTotal) },
			func(st *overviewStats) string {
				if st.helmFailed > 0 {
					return a.tf("overview.card.helmFailed", st.helmDeployed, st.helmFailed)
				}
				return a.tf("overview.card.helmDeployed", st.helmDeployed)
			},
			func(st *overviewStats) s.Color {
				if st.helmFailed > 0 {
					return s.Palette.Danger
				}
				return s.Palette.Success
			},
		)

		metricCard(a.t("overview.card.warnings"), sectionEvents,
			func(st *overviewStats) string { return fmt.Sprintf("%d", st.warnCount) },
			func(_ *overviewStats) string { return a.t("overview.card.warningsSub") },
			func(st *overviewStats) s.Color {
				if st.warnCount > 0 {
					return s.Palette.Warning
				}
				return s.Palette.TextMuted
			},
		)
	})

	ui.ScrollView().Style(s.Width(s.Fill), s.Grow(1)).PullToRefresh(a.loading, a.Refresh).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.Gap(12)).Children(func() {
			ui.Column().Style(stPanelCard).Children(func() {
				ui.Text(a.t("overview.podsAttention")).Role(ui.RoleHeading).Level(2).Style(s.FontSize(13), s.FontWeight(s.Semibold))
				ui.Show(func() bool { return len(stats.Get().unhealthyPods) > 0 }, func() {
					ui.Column().FocusGroup(ui.Vertical).Style(s.Width(s.Fill), s.Gap(2)).Children(func() {
						ui.For(func() []kube.PodItem { return stats.Get().unhealthyPods }, func(p kube.PodItem) string { return p.Namespace + "/" + p.Name }, func(p kube.PodItem) {
							openPod := func() {
								a.openInspector("Pod", p.Namespace, p.Name, p.RawJSON, p.ContainerList(), 0)
							}
							ui.Row().
								Role(ui.RoleButton).
								Focusable().
								Style(stNavItem).
								OnClick(openPod).
								OnKey(onActivateKey(openPod)).
								Children(func() {
									ui.Icon(iconPods).AccessHidden(true).Style(s.Size(14, 14), s.TextColor(s.Palette.TextMuted), s.NoShrink(true))
									ui.Text(p.Namespace+"/"+p.Name).Style(s.Grow(1), s.FontWeight(s.Medium), s.SingleLine(true)).TooltipTruncated()
									statusCell(p.Status)
									ui.Text(a.tf("overview.podsRestarts", p.Restarts)).Style(stSmallMute, s.SingleLine(true))
									ui.Text(p.Age).Style(stSmallMute, s.SingleLine(true))
								})
						})
					})
				}, func() {
					ui.Row().Style(s.Align(s.Center), s.Gap(8), s.Padding(4, 2)).Children(func() {
						ui.Icon(iconCheck).AccessHidden(true).Style(s.Size(16, 16), s.TextColor(s.Palette.Success), s.NoShrink(true))
						ui.Text(a.t("overview.podsAllHealthy")).Style(stMuted)
					})
				})
			})

			ui.Column().Style(stPanelCard).Children(func() {
				ui.Text(a.t("overview.recentWarnings")).Role(ui.RoleHeading).Level(2).Style(s.FontSize(13), s.FontWeight(s.Semibold))
				ui.Show(func() bool { return len(stats.Get().recentWarns) > 0 }, func() {
					ui.Column().FocusGroup(ui.Vertical).Style(s.Width(s.Fill), s.Gap(2)).Children(func() {
						ui.For(func() []kube.EventItem { return stats.Get().recentWarns }, func(ev kube.EventItem) string { return ev.Key }, func(ev kube.EventItem) {
							openEvt := func() {
								a.openEventInspector(ev)
							}
							ui.Row().
								Role(ui.RoleButton).
								Focusable().
								Style(stNavItem).
								OnClick(openEvt).
								OnKey(onActivateKey(openEvt)).
								Children(func() {
									ui.Icon(iconWarning).AccessHidden(true).Style(s.Size(14, 14), s.TextColor(s.Palette.Warning), s.NoShrink(true))
									ui.Text(ev.Reason).Style(s.Width(130), s.TextColor(s.Palette.Warning), s.FontWeight(s.Semibold), s.SingleLine(true)).TooltipTruncated()
									ui.Text(ev.Namespace+"/"+ev.Object).Style(s.Width(210), stSmallMute, s.SingleLine(true)).TooltipTruncated()
									ui.Text(ev.Message).Style(s.Grow(1), stMuted, s.SingleLine(true)).TooltipTruncated()
									ui.Text(ev.Age).Style(s.Width(50), stSmallMute, s.TextAlign(s.End), s.SingleLine(true))
								})
						})
					})
				}, func() {
					ui.Row().Style(s.Align(s.Center), s.Gap(8), s.Padding(4, 2)).Children(func() {
						ui.Icon(iconCheck).AccessHidden(true).Style(s.Size(16, 16), s.TextColor(s.Palette.Success), s.NoShrink(true))
						ui.Text(a.t("overview.noWarnings")).Style(stMuted)
					})
				})
			})
		})
	})
}
