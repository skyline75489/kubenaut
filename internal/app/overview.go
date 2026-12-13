package app

import (
	"fmt"
	"strings"

	"github.com/skyline75489/kubenaut/internal/kube"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func (a *App) overviewView() {
	sectionHeader(sectionOverview, a.t("overview.title"), nil, nil, func() {
		ui.Button(a.t("overview.applyYAML")).OnClick(func() {
			a.openNewYAMLModal("apiVersion: v1\nkind: ConfigMap\nmetadata:\n  name: example-config\n  namespace: default\ndata:\n  key: value\n")
		})
		ui.PrimaryButton(a.t("overview.installHelm")).OnClick(func() {
			a.openInstallChartModal("", "", "")
		})
	})

	ui.Row().Role(ui.RoleRegion).Label(a.t("a11y.clusterSummary")).Style(s.Width(s.Fill), s.Gap(10), s.Wrap(true)).Children(func() {
		metricCard := func(title string, targetSection int, mainVal func(*kube.ClusterSnapshot) string, subVal func(*kube.ClusterSnapshot) string, subColor func(*kube.ClusterSnapshot) s.Color) {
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
					ui.Text(func() string { return mainVal(a.snapshot.Get()) }).Style(s.FontSize(22), s.FontWeight(s.Bold))
					ui.Row().Style(s.Align(s.Center), s.Gap(6)).Children(func() {
						ui.Box().AccessHidden(true).Style(s.Dynamic(func() s.Attr {
							return s.Of(s.Size(6, 6), s.Radius(3), s.Background(subColor(a.snapshot.Get())), s.NoShrink(true))
						}))
						ui.Text(func() string { return subVal(a.snapshot.Get()) }).Style(s.FontSize(11), s.SingleLine(true), s.TextColor(func() s.Color {
							return subColor(a.snapshot.Get())
						})).TooltipTruncated()
					})
				})
		}

		metricCard(a.t("overview.card.nodes"), sectionNodes,
			func(sn *kube.ClusterSnapshot) string { return fmt.Sprintf("%d", len(sn.Nodes)) },
			func(sn *kube.ClusterSnapshot) string {
				ready := 0
				for _, n := range sn.Nodes {
					if strings.HasPrefix(n.Status, "Ready") {
						ready++
					}
				}
				return a.tf("overview.card.nodesReady", ready)
			},
			func(sn *kube.ClusterSnapshot) s.Color {
				for _, n := range sn.Nodes {
					if !strings.HasPrefix(n.Status, "Ready") {
						return s.Palette.Warning
					}
				}
				return s.Palette.Success
			},
		)

		metricCard(a.t("overview.card.pods"), sectionPods,
			func(sn *kube.ClusterSnapshot) string {
				cnt := 0
				for _, p := range sn.Pods {
					if a.matchesNS(p.Namespace) {
						cnt++
					}
				}
				return fmt.Sprintf("%d", cnt)
			},
			func(sn *kube.ClusterSnapshot) string {
				running, unhealthy := 0, 0
				for _, p := range sn.Pods {
					if !a.matchesNS(p.Namespace) {
						continue
					}
					st := strings.ToLower(p.Status)
					if st == "running" || st == "succeeded" || st == "completed" {
						running++
					} else {
						unhealthy++
					}
				}
				if unhealthy > 0 {
					return a.tf("overview.card.podsAttn", running, unhealthy)
				}
				return a.tf("overview.card.podsRunning", running)
			},
			func(sn *kube.ClusterSnapshot) s.Color {
				for _, p := range sn.Pods {
					if !a.matchesNS(p.Namespace) {
						continue
					}
					st := strings.ToLower(p.Status)
					if st != "running" && st != "succeeded" && st != "completed" {
						return s.Palette.Warning
					}
				}
				return s.Palette.Success
			},
		)

		metricCard(a.t("overview.card.workloads"), sectionDeployments,
			func(sn *kube.ClusterSnapshot) string {
				cnt := 0
				for _, d := range sn.Deployments {
					if a.matchesNS(d.Namespace) {
						cnt++
					}
				}
				for _, st := range sn.StatefulSets {
					if a.matchesNS(st.Namespace) {
						cnt++
					}
				}
				for _, ds := range sn.DaemonSets {
					if a.matchesNS(ds.Namespace) {
						cnt++
					}
				}
				return fmt.Sprintf("%d", cnt)
			},
			func(sn *kube.ClusterSnapshot) string {
				deps, stss, dss := 0, 0, 0
				for _, d := range sn.Deployments {
					if a.matchesNS(d.Namespace) {
						deps++
					}
				}
				for _, st := range sn.StatefulSets {
					if a.matchesNS(st.Namespace) {
						stss++
					}
				}
				for _, ds := range sn.DaemonSets {
					if a.matchesNS(ds.Namespace) {
						dss++
					}
				}
				return a.tf("overview.card.workloadsSub", deps, stss, dss)
			},
			func(sn *kube.ClusterSnapshot) s.Color {
				for _, d := range sn.Deployments {
					if a.matchesNS(d.Namespace) && d.ReadyReplicas < d.DesiredReplicas {
						return s.Palette.Warning
					}
				}
				for _, st := range sn.StatefulSets {
					if a.matchesNS(st.Namespace) && st.ReadyReplicas < st.DesiredReplicas {
						return s.Palette.Warning
					}
				}
				return s.Palette.Success
			},
		)

		metricCard(a.t("overview.card.storage"), sectionPVCs,
			func(sn *kube.ClusterSnapshot) string {
				cnt := 0
				for _, pvc := range sn.PVCs {
					if a.matchesNS(pvc.Namespace) {
						cnt++
					}
				}
				return fmt.Sprintf("%d", cnt)
			},
			func(sn *kube.ClusterSnapshot) string {
				bound, pending := 0, 0
				for _, pvc := range sn.PVCs {
					if !a.matchesNS(pvc.Namespace) {
						continue
					}
					if pvc.Status == "Bound" {
						bound++
					} else {
						pending++
					}
				}
				if pending > 0 {
					return a.tf("overview.card.pvcPending", bound, pending)
				}
				return a.tf("overview.card.pvcBound", bound)
			},
			func(sn *kube.ClusterSnapshot) s.Color {
				for _, pvc := range sn.PVCs {
					if a.matchesNS(pvc.Namespace) && pvc.Status != "Bound" {
						return s.Palette.Warning
					}
				}
				return s.Palette.Success
			},
		)

		// Helm Releases Card
		openHelmReleases := func() { a.selectSection(sectionHelmReleases) }
		ui.Column().
			Role(ui.RoleButton).
			Focusable().
			Style(stCard).
			OnClick(openHelmReleases).
			OnKey(onActivateKey(openHelmReleases)).
			Children(func() {
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(6)).Children(func() {
					ui.Text(a.t("overview.card.helm")).Style(stHeadTxt, s.Grow(1))
					ui.Icon(sectionIcon(sectionHelmReleases)).AccessHidden(true).Style(s.Size(14, 14), s.TextColor(s.Palette.TextMuted), s.NoShrink(true))
				})
				ui.Text(func() string {
					cnt := 0
					for _, r := range *a.helmReleases.Get() {
						if a.matchesNS(r.Namespace) {
							cnt++
						}
					}
					return fmt.Sprintf("%d", cnt)
				}).Style(s.FontSize(22), s.FontWeight(s.Bold))
				helmSubCol := func() s.Color {
					for _, r := range *a.helmReleases.Get() {
						if a.matchesNS(r.Namespace) && r.Status == "failed" {
							return s.Palette.Danger
						}
					}
					return s.Palette.Success
				}
				ui.Row().Style(s.Align(s.Center), s.Gap(6)).Children(func() {
					ui.Box().AccessHidden(true).Style(s.Dynamic(func() s.Attr {
						return s.Of(s.Size(6, 6), s.Radius(3), s.Background(helmSubCol()), s.NoShrink(true))
					}))
					ui.Text(func() string {
						deployed, failed := 0, 0
						for _, r := range *a.helmReleases.Get() {
							if !a.matchesNS(r.Namespace) {
								continue
							}
							if r.Status == "deployed" {
								deployed++
							} else if r.Status == "failed" {
								failed++
							}
						}
						if failed > 0 {
							return a.tf("overview.card.helmFailed", deployed, failed)
						}
						return a.tf("overview.card.helmDeployed", deployed)
					}).Style(s.FontSize(11), s.SingleLine(true), s.TextColor(helmSubCol)).TooltipTruncated()
				})
			})

		metricCard(a.t("overview.card.warnings"), sectionEvents,
			func(sn *kube.ClusterSnapshot) string {
				warn := 0
				for _, ev := range sn.Events {
					if a.matchesNS(ev.Namespace) && strings.EqualFold(ev.Type, "Warning") {
						warn++
					}
				}
				return fmt.Sprintf("%d", warn)
			},
			func(_ *kube.ClusterSnapshot) string { return a.t("overview.card.warningsSub") },
			func(sn *kube.ClusterSnapshot) s.Color {
				for _, ev := range sn.Events {
					if a.matchesNS(ev.Namespace) && strings.EqualFold(ev.Type, "Warning") {
						return s.Palette.Warning
					}
				}
				return s.Palette.TextMuted
			},
		)
	})

	ui.ScrollView().Style(s.Width(s.Fill), s.Grow(1)).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.Gap(12)).Children(func() {
			ui.Column().Style(stPanelCard).Children(func() {
				ui.Text(a.t("overview.podsAttention")).Role(ui.RoleHeading).Level(2).Style(s.FontSize(13), s.FontWeight(s.Semibold))
				ui.Show(func() bool {
					for _, p := range a.snapshot.Get().Pods {
						if a.matchesNS(p.Namespace) {
							st := strings.ToLower(p.Status)
							if st != "running" && st != "succeeded" && st != "completed" {
								return true
							}
						}
					}
					return false
				}, func() {
					ui.Column().FocusGroup(ui.Vertical).Style(s.Width(s.Fill), s.Gap(2)).Children(func() {
						ui.For(func() []kube.PodItem {
							var out []kube.PodItem
							for _, p := range a.snapshot.Get().Pods {
								if !a.matchesNS(p.Namespace) {
									continue
								}
								st := strings.ToLower(p.Status)
								if st != "running" && st != "succeeded" && st != "completed" {
									out = append(out, p)
									if len(out) >= 8 {
										break
									}
								}
							}
							return out
						}, func(p kube.PodItem) string { return p.Namespace + "/" + p.Name }, func(p kube.PodItem) {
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
									ui.Text(p.Namespace + "/" + p.Name).Style(s.Grow(1), s.FontWeight(s.Medium), s.SingleLine(true)).TooltipTruncated()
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
				ui.Show(func() bool {
					for _, ev := range a.snapshot.Get().Events {
						if a.matchesNS(ev.Namespace) && strings.EqualFold(ev.Type, "Warning") {
							return true
						}
					}
					return false
				}, func() {
					ui.Column().FocusGroup(ui.Vertical).Style(s.Width(s.Fill), s.Gap(2)).Children(func() {
						ui.For(func() []kube.EventItem {
							var out []kube.EventItem
							for _, ev := range a.snapshot.Get().Events {
								if a.matchesNS(ev.Namespace) && strings.EqualFold(ev.Type, "Warning") {
									out = append(out, ev)
									if len(out) >= 10 {
										break
									}
								}
							}
							return out
						}, func(ev kube.EventItem) string { return ev.Key }, func(ev kube.EventItem) {
							openEvt := func() {
								a.openInspector("Event", ev.Namespace, ev.Object, ev.RawJSON, nil, 0)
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
									ui.Text(ev.Namespace + "/" + ev.Object).Style(s.Width(210), stSmallMute, s.SingleLine(true)).TooltipTruncated()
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
