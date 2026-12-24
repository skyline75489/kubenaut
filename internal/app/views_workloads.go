package app

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	"github.com/skyline75489/kubenaut/internal/kube"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func (a *App) nodesView() {
	baseCols := []ui.TableColumn{
		{Title: a.t("col.name"), ID: "name", Width: 170, MinWidth: 100, Sortable: true},
		{Title: a.t("col.status"), ID: "status", Width: 130, MinWidth: 95, Sortable: true},
		{Title: a.t("col.roles"), ID: "roles", Width: 145, MinWidth: 90, Sortable: true},
		{Title: a.t("col.cpu"), ID: "cpu", Width: 155, MinWidth: 105, Align: s.End, Sortable: true},
		{Title: a.t("col.memory"), ID: "mem", Width: 185, MinWidth: 125, Align: s.End, Sortable: true},
		{Title: a.t("col.version"), ID: "version", Width: 135, MinWidth: 90, Sortable: true},
		{Title: a.t("col.internalIP"), ID: "ip", Width: 125, MinWidth: 90, Sortable: true},
		{Title: a.t("col.osImage"), ID: "os", Width: 0, MinWidth: 120, Sortable: true},
		{Title: a.t("col.age"), ID: "age", Width: 65, MinWidth: 50, Align: s.End, Sortable: true},
	}
	gpuCols := []ui.TableColumn{
		baseCols[0], baseCols[1], baseCols[2], baseCols[3], baseCols[4],
		{Title: a.t("col.gpu"), ID: "gpu", Width: 68, MinWidth: 50, Align: s.End, Sortable: true},
		baseCols[5], baseCols[6], baseCols[7], baseCols[8],
	}
	hasGPU := ui.NewMemo(func() bool {
		for _, n := range a.snapshot.Get().Nodes {
			if n.GPUCount > 0 {
				return true
			}
		}
		return false
	})

	type nodeViewKey struct {
		base    resourceViewKey
		metrics *kube.MetricsSnapshot
	}
	itemsFn := memoViewItems(func() (nodeViewKey, func() []kube.NodeItem) {
		sn := a.snapshot.Get()
		idx := a.filterIndex(sn)
		ord := a.tables.nodes.sort.Get()
		var ms *kube.MetricsSnapshot
		if ord.Column == "cpu" || ord.Column == "mem" {
			ms = a.metrics.Get()
		}
		return nodeViewKey{base: makeResourceViewKey(sn, sn.Gens.Nodes, idx, ord), metrics: ms}, func() []kube.NodeItem {
			out := make([]kube.NodeItem, 0, len(sn.Nodes))
			for _, n := range sn.Nodes {
				if idx.matchNode(n) {
					out = append(out, n)
				}
			}
			slices.SortFunc(out, func(x, y kube.NodeItem) int {
				var c int
				switch ord.Column {
				case "status":
					c = cmp.Compare(x.Status, y.Status)
				case "roles":
					c = cmp.Compare(x.Roles, y.Roles)
				case "cpu":
					if ms != nil && ms.Available {
						c = cmp.Compare(ms.Nodes[x.Name].CPUMilli, ms.Nodes[y.Name].CPUMilli)
					} else {
						c = cmp.Compare(kube.ParseCPUQuantity(x.CPU), kube.ParseCPUQuantity(y.CPU))
					}
				case "mem":
					if ms != nil && ms.Available {
						c = cmp.Compare(ms.Nodes[x.Name].MemBytes, ms.Nodes[y.Name].MemBytes)
					} else {
						c = cmp.Compare(kube.ParseMemoryQuantity(x.Memory), kube.ParseMemoryQuantity(y.Memory))
					}
				case "gpu":
					c = cmp.Compare(x.GPUCount, y.GPUCount)
				case "version":
					c = cmp.Compare(x.Version, y.Version)
				case "ip":
					c = cmp.Compare(x.InternalIP, y.InternalIP)
				case "os":
					c = cmp.Compare(x.OSImage, y.OSImage)
				case "age":
					c = y.CreatedAt.Compare(x.CreatedAt)
				default:
					c = cmp.Compare(x.Name, y.Name)
				}
				return applySortDir(c, ord.Descending)
			})
			return out
		}
	})

	sectionHeader(sectionNodes, a.t("sec.nodes"),
		func() int { return len(itemsFn()) },
		func() int { return len(a.snapshot.Get().Nodes) },
	)

	ui.Watch(a.tables.nodes.sel.Get, func(sel, _ string) {
		if sel == "" {
			return
		}
		for _, n := range a.snapshot.Peek().Nodes {
			if n.Name == sel {
				a.openInspectorState(inspectorState{
					Kind:          "Node",
					Name:          n.Name,
					RawJSON:       n.RawJSON,
					Unschedulable: n.Unschedulable,
				})
				break
			}
		}
	})

	ui.Show(func() bool { return len(itemsFn()) > 0 }, func() {
		keyFn := func(n kube.NodeItem) string { return n.Name }
		ui.DynamicOn(hasGPU.Get, func(showGPU bool) {
			cols := baseCols
			if showGPU {
				cols = gpuCols
			}
			tb := ui.Table(itemsFn, keyFn, cols, func(n kube.NodeItem, col int) {
				switch cols[col].ID {
				case "name":
					cellText(n.Name, s.FontWeight(s.Medium))
				case "status":
					statusCell(n.Status)
				case "roles":
					cellText(n.Roles, stMuted)
				case "cpu", "mem":
					nodeName, colID := n.Name, cols[col].ID
					capacity := n.CPU
					parse := kube.ParseCPUQuantity
					format := kube.FormatCPUMilli
					if colID == "mem" {
						capacity = n.Memory
						parse = kube.ParseMemoryQuantity
						format = kube.FormatMemoryBytes
					}
					readMetric := func() (int64, string, bool) {
						if m := a.metrics.Get(); m != nil && m.Available {
							if nm, ok := m.Nodes[nodeName]; ok {
								if colID == "cpu" {
									return nm.CPUMilli, nm.CPUDisplay, true
								}
								return nm.MemBytes, nm.MemDisplay, true
							}
						}
						return 0, "", false
					}
					value := func() string {
						usage, display, available := readMetric()
						return formatNodeResource(usage, parse(capacity), display, capacity, available, format)
					}
					ui.Text(value).Style(s.SingleLine(true), stMono).Tooltip(func() string {
						if _, _, available := readMetric(); !available {
							return a.t("node.metricsUnavailable")
						}
						return value()
					})
				case "gpu":
					if n.GPUCount > 0 {
						el := ui.Text(fmt.Sprintf("%d", n.GPUCount)).Style(s.SingleLine(true), stMono)
						if n.GPUDetail != "" {
							el.Tooltip(n.GPUDetail)
						}
					} else {
						cellText("-", stMuted)
					}
				case "version":
					cellText(n.Version, stMuted)
				case "ip":
					cellText(n.InternalIP, stMono)
				case "os":
					cellText(n.OSImage, stMuted)
				case "age":
					cellText(n.Age, stMuted)
				}
			}).Label(a.t("sec.nodes")).RowLabel(func(n kube.NodeItem) string {
				return fmt.Sprintf("%s, %s, %s", n.Name, n.Status, n.Roles)
			}).RoundRows().Sort(a.tables.nodes.sort).Select(a.tables.nodes.sel).OnActivate(func(n kube.NodeItem) {
				a.drillDownFilter("node", "", n.Name, sectionPods)
			}).CellMenu(func(m *ui.Menu, n kube.NodeItem, _ int) {
				m.Item(a.t("menu.showNodeResources")).OnClick(func() {
					a.drillDownFilter("node", "", n.Name, sectionPods)
				})
				m.Separator()
				if n.Unschedulable {
					m.Item(a.t("menu.uncordonNode")).OnClick(func() {
						a.confirmUncordonNode(n.Name)
					})
				} else {
					m.Item(a.t("menu.cordonNode")).OnClick(func() {
						a.confirmCordonNode(n.Name)
					})
				}
				m.Item(a.t("common.editApply")).OnClick(func() { a.openEditYAMLForResource("", "Node", "", n.Name, n.RawJSON) })
				m.Separator()
				m.Item(a.t("menu.copyNodeName")).OnClick(func() { a.copyText(n.Name, "Node") })
				m.Item(a.t("common.copyYAML")).OnClick(func() { a.copyResourceYAML("", "Node", "", n.Name, n.RawJSON) })
				m.Item(a.t("common.copyJSON")).OnClick(func() { a.copyResourceJSON("", "Node", "", n.Name, n.RawJSON) })
			}).Style(s.Width(s.Fill), s.Grow(1))
			keepSelectedRowVisible(a, tb, itemsFn, keyFn, a.tables.nodes.sel)
		})
	}, func() {
		a.emptyStateView(iconNodes, a.t("sec.nodes"), a.t("empty.nodes"), true, a.t("common.refresh"), a.Refresh)
	})
}

// formatNodeResource shows utilization as a percentage of node capacity while
// retaining the raw usage/capacity. Capacity alone is shown when metrics are unavailable.
func formatNodeResource(usage, capacity int64, usageDisplay, capacityDisplay string, available bool, format func(int64) string) string {
	if !available {
		return capacityDisplay
	}
	if usageDisplay == "" {
		usageDisplay = format(usage)
	}
	if capacityDisplay == "" {
		return usageDisplay
	}
	if capacity <= 0 {
		return usageDisplay + " / " + capacityDisplay
	}
	pct := int64(float64(usage) / float64(capacity) * 100)
	return fmt.Sprintf("%d%% (%s / %s)", pct, usageDisplay, capacityDisplay)
}

func formatPodResourceCRL(cur, req, lim int64, hasCur bool, fmtVal func(int64) string) string {
	if !hasCur && req <= 0 && lim <= 0 {
		return "-"
	}
	if hasCur && req <= 0 && lim <= 0 {
		return fmtVal(cur)
	}
	cStr := "-"
	if hasCur {
		cStr = fmtVal(cur)
	}
	rStr := "-"
	if req > 0 {
		rStr = fmtVal(req)
	}
	lStr := "-"
	if lim > 0 {
		lStr = fmtVal(lim)
	}
	return cStr + "/" + rStr + "/" + lStr
}

func podResourceThresholdColor(cur, lim int64, hasCur bool) (s.Color, bool) {
	if !hasCur || lim <= 0 || cur <= 0 {
		return s.Color{}, false
	}
	pct := (cur * 100) / lim
	switch {
	case pct >= 95:
		return s.Palette.Danger, true
	case pct >= 80:
		return s.Palette.Warning, true
	default:
		return s.Color{}, false
	}
}

func (a *App) formatPodResourceTooltip(title string, cur, req, lim int64, hasCur bool, fmtVal func(int64) string) string {
	curStr := a.t("pod.res.unset")
	if hasCur {
		curStr = fmtVal(cur)
		if lim > 0 {
			pct := (cur * 100) / lim
			curStr += " " + a.tf("pod.res.ofLimit", pct)
		}
	}
	reqStr := a.t("pod.res.unset")
	if req > 0 {
		reqStr = fmtVal(req)
	}
	limStr := a.t("pod.res.unset")
	if lim > 0 {
		limStr = fmtVal(lim)
	}
	return fmt.Sprintf("%s\n%s: %s\n%s: %s\n%s: %s",
		title,
		a.t("pod.res.current"), curStr,
		a.t("pod.res.request"), reqStr,
		a.t("pod.res.limit"), limStr,
	)
}

func (a *App) podsView() {
	baseCols := []ui.TableColumn{
		{Title: a.t("col.namespace"), ID: "ns", Width: 125, MinWidth: 80, Sortable: true},
		{Title: a.t("col.name"), ID: "name", Width: 0, MinWidth: 150, Sortable: true},
		{Title: a.t("col.status"), ID: "status", Width: 145, MinWidth: 95, Sortable: true},
		{Title: a.t("col.ready"), ID: "ready", Width: 65, MinWidth: 52, Align: s.Center, Sortable: true},
		{Title: a.t("col.restarts"), ID: "restarts", Width: 75, MinWidth: 60, Align: s.End, Sortable: true},
		{Title: a.t("col.cpu"), ID: "cpu", Width: 112, MinWidth: 72, Align: s.End, Sortable: true},
		{Title: a.t("col.memory"), ID: "mem", Width: 128, MinWidth: 80, Align: s.End, Sortable: true},
		{Title: a.t("col.node"), ID: "node", Width: 125, MinWidth: 80, Sortable: true},
		{Title: a.t("col.podIP"), ID: "ip", Width: 115, MinWidth: 85, Sortable: true},
		{Title: a.t("col.age"), ID: "age", Width: 65, MinWidth: 50, Align: s.End, Sortable: true},
	}
	gpuCols := []ui.TableColumn{
		baseCols[0], baseCols[1], baseCols[2], baseCols[3], baseCols[4], baseCols[5], baseCols[6],
		{Title: a.t("col.gpu"), ID: "gpu", Width: 72, MinWidth: 52, Align: s.End, Sortable: true},
		baseCols[7], baseCols[8], baseCols[9],
	}
	hasGPU := ui.NewMemo(func() bool {
		sn := a.snapshot.Get()
		for _, n := range sn.Nodes {
			if n.GPUCount > 0 {
				return true
			}
		}
		for _, p := range sn.Pods {
			if p.GPUCount > 0 || p.DRAClaimCount > 0 {
				return true
			}
		}
		return false
	})

	type podViewKey struct {
		base    resourceViewKey
		metrics *kube.MetricsSnapshot
	}
	itemsFn := memoViewItems(func() (podViewKey, func() []kube.PodItem) {
		sn := a.snapshot.Get()
		idx := a.filterIndex(sn)
		ord := a.tables.pods.sort.Get()
		var ms *kube.MetricsSnapshot
		if ord.Column == "cpu" || ord.Column == "mem" {
			ms = a.metrics.Get()
		}
		return podViewKey{base: makeResourceViewKey(sn, sn.Gens.Pods, idx, ord), metrics: ms}, func() []kube.PodItem {
			var out []kube.PodItem
			if idx.q.HasScope() {
				if len(idx.q.Terms) == 0 {
					out = make([]kube.PodItem, len(idx.scopedPods))
					copy(out, idx.scopedPods)
				} else {
					out = make([]kube.PodItem, 0, len(idx.scopedPods))
					for _, p := range idx.scopedPods {
						if matchesTerms(idx.q.Terms, p.Name, p.Namespace, p.Status, p.NodeName, p.PodIP) {
							out = append(out, p)
						}
					}
				}
			} else {
				out = make([]kube.PodItem, 0, len(sn.Pods))
				for _, p := range sn.Pods {
					if idx.matchPod(p) {
						out = append(out, p)
					}
				}
			}
			slices.SortFunc(out, func(x, y kube.PodItem) int {
				var c int
				switch ord.Column {
				case "ns":
					c = cmp.Compare(x.Namespace, y.Namespace)
				case "status":
					c = cmp.Compare(x.Status, y.Status)
				case "ready":
					c = cmp.Compare(x.ReadyCount, y.ReadyCount)
				case "restarts":
					c = cmp.Compare(x.Restarts, y.Restarts)
				case "cpu":
					if ms != nil && ms.Available {
						c = cmp.Compare(ms.Pods[x.Namespace+"/"+x.Name].CPUMilli, ms.Pods[y.Namespace+"/"+y.Name].CPUMilli)
					}
					if c == 0 {
						c = cmp.Compare(x.CPULimMillis, y.CPULimMillis)
					}
					if c == 0 {
						c = cmp.Compare(x.CPUReqMillis, y.CPUReqMillis)
					}
				case "mem":
					if ms != nil && ms.Available {
						c = cmp.Compare(ms.Pods[x.Namespace+"/"+x.Name].MemBytes, ms.Pods[y.Namespace+"/"+y.Name].MemBytes)
					}
					if c == 0 {
						c = cmp.Compare(x.MemLimBytes, y.MemLimBytes)
					}
					if c == 0 {
						c = cmp.Compare(x.MemReqBytes, y.MemReqBytes)
					}
				case "gpu":
					if c = cmp.Compare(x.GPUCount, y.GPUCount); c == 0 {
						c = cmp.Compare(x.DRAClaimCount, y.DRAClaimCount)
					}
				case "node":
					c = cmp.Compare(x.NodeName, y.NodeName)
				case "ip":
					c = cmp.Compare(x.PodIP, y.PodIP)
				case "age":
					c = y.CreatedAt.Compare(x.CreatedAt)
				default:
					c = cmp.Compare(x.Name, y.Name)
				}
				if c == 0 {
					if c = cmp.Compare(x.Namespace, y.Namespace); c == 0 {
						c = cmp.Compare(x.Name, y.Name)
					}
				}
				return applySortDir(c, ord.Descending)
			})
			return out
		}
	})

	sectionHeader(sectionPods, a.t("sec.pods"),
		func() int { return len(itemsFn()) },
		func() int { return len(a.snapshot.Get().Pods) },
	)

	ui.Watch(a.tables.pods.sel.Get, func(sel, _ string) {
		if sel == "" {
			return
		}
		selNS, selName, _ := strings.Cut(sel, "/")
		for _, p := range a.snapshot.Peek().Pods {
			if p.Namespace == selNS && p.Name == selName {
				a.openInspector("Pod", p.Namespace, p.Name, p.RawJSON, p.ContainerList(), 0)
				break
			}
		}
	})

	ui.Show(func() bool { return len(itemsFn()) > 0 }, func() {
		keyFn := func(p kube.PodItem) string { return p.Namespace + "/" + p.Name }
		ui.DynamicOn(hasGPU.Get, func(showGPU bool) {
			cols := baseCols
			if showGPU {
				cols = gpuCols
			}
			tb := ui.Table(itemsFn, keyFn, cols, func(p kube.PodItem, col int) {
				switch cols[col].ID {
				case "ns":
					cellText(p.Namespace, stMuted)
				case "name":
					cellText(p.Name, s.FontWeight(s.Medium))
				case "status":
					statusCell(p.Status)
				case "ready":
					cellText(p.Ready, stMono)
				case "restarts":
					cellText(fmt.Sprintf("%d", p.Restarts), stMono)
				case "cpu":
					podKey := p.Namespace + "/" + p.Name
					cpuReq, cpuLim := p.CPUReqMillis, p.CPULimMillis
					curCPU := func() (int64, bool) {
						if m := a.metrics.Get(); m != nil && m.Available {
							if pm, ok := m.Pods[podKey]; ok {
								return pm.CPUMilli, true
							}
						}
						return 0, false
					}
					ui.Text(func() string {
						cur, hasCur := curCPU()
						return formatPodResourceCRL(cur, cpuReq, cpuLim, hasCur, kube.FormatCPUMilliCompact)
					}).Style(s.SingleLine(true), stMono, s.Dynamic(func() s.Attr {
						cur, hasCur := curCPU()
						if col, ok := podResourceThresholdColor(cur, cpuLim, hasCur); ok {
							return s.TextColor(col)
						}
						return s.Of()
					})).Tooltip(func() string {
						cur, hasCur := curCPU()
						return a.formatPodResourceTooltip(a.t("pod.res.cpuTitle"), cur, cpuReq, cpuLim, hasCur, kube.FormatCPUMilli)
					})
				case "mem":
					podKey := p.Namespace + "/" + p.Name
					memReq, memLim := p.MemReqBytes, p.MemLimBytes
					curMem := func() (int64, bool) {
						if m := a.metrics.Get(); m != nil && m.Available {
							if pm, ok := m.Pods[podKey]; ok {
								return pm.MemBytes, true
							}
						}
						return 0, false
					}
					ui.Text(func() string {
						cur, hasCur := curMem()
						return formatPodResourceCRL(cur, memReq, memLim, hasCur, kube.FormatMemoryBytesCompact)
					}).Style(s.SingleLine(true), stMono, s.Dynamic(func() s.Attr {
						cur, hasCur := curMem()
						if col, ok := podResourceThresholdColor(cur, memLim, hasCur); ok {
							return s.TextColor(col)
						}
						return s.Of()
					})).Tooltip(func() string {
						cur, hasCur := curMem()
						return a.formatPodResourceTooltip(a.t("pod.res.memTitle"), cur, memReq, memLim, hasCur, kube.FormatMemoryBytes)
					})
				case "gpu":
					if p.GPUDisplay != "" {
						el := ui.Text(p.GPUDisplay).Style(s.SingleLine(true), stMono)
						if p.GPUDetail != "" {
							el.Tooltip(p.GPUDetail)
						}
					} else {
						cellText("-", stMuted)
					}
				case "node":
					cellText(p.NodeName, stMuted)
				case "ip":
					cellText(p.PodIP, stMono)
				case "age":
					cellText(p.Age, stMuted)
				}
			}).Label(a.t("sec.pods")).RowLabel(func(p kube.PodItem) string {
				return fmt.Sprintf("%s/%s, %s, %s", p.Namespace, p.Name, p.Status, p.Ready)
			}).RoundRows().Sort(a.tables.pods.sort).Select(a.tables.pods.sel).CellMenu(func(m *ui.Menu, p kube.PodItem, _ int) {
				m.Item(a.t("menu.viewLogs")).OnClick(func() {
					a.openInspector("Pod", p.Namespace, p.Name, p.RawJSON, p.ContainerList(), 0)
					a.insp.tab.Set(podTabLogs)
				})
				openShellItem := m.Item(a.t("menu.openShell"))
				if !supportsInteractiveTerminal() {
					openShellItem.Disabled(true).Tooltip(a.t("insp.shellUnsupportedPlatform"))
				} else if !p.CanExec() {
					st := p.Status
					if st == "" {
						st = "Unknown"
					}
					openShellItem.Disabled(true).Tooltip(a.tf("insp.shellPodNotRunning", st))
				} else {
					openShellItem.OnClick(func() {
						a.openInspector("Pod", p.Namespace, p.Name, p.RawJSON, p.ContainerList(), 0)
						a.insp.tab.Set(podTabShell)
						a.startPodExecSession()
					})
				}
				m.Item(a.t("menu.portForward")).OnClick(func() {
					a.openPortForwardModalWithPorts("Pod", p.Namespace, p.Name, p.TargetPorts())
				})
				m.Item(a.t("menu.viewYAML")).OnClick(func() {
					a.openInspector("Pod", p.Namespace, p.Name, p.RawJSON, p.ContainerList(), 0)
					a.insp.tab.Set(inspTabYAML)
				})
				m.Item(a.t("common.editApply")).OnClick(func() {
					a.openEditYAMLForResource("", "Pod", p.Namespace, p.Name, p.RawJSON)
				})
				m.Separator()
				m.Item(a.t("menu.copyPodName")).OnClick(func() { a.copyText(p.Name, "Pod") })
				if p.NodeName != "" {
					m.Item(a.t("menu.copyNodeName")).OnClick(func() { a.copyText(p.NodeName, "Node") })
				}
				m.Item(a.t("common.copyYAML")).OnClick(func() { a.copyResourceYAML("", "Pod", p.Namespace, p.Name, p.RawJSON) })
				m.Item(a.t("common.copyJSON")).OnClick(func() { a.copyResourceJSON("", "Pod", p.Namespace, p.Name, p.RawJSON) })
				m.Separator()
				m.Item(a.t("menu.deletePod")).Danger().OnClick(func() {
					a.confirmDeleteResource("Pod", p.Namespace, p.Name)
				})
			}).Style(s.Width(s.Fill), s.Grow(1))
			keepSelectedRowVisible(a, tb, itemsFn, keyFn, a.tables.pods.sel)
		})
	}, func() {
		a.emptyStateView(iconPods, a.t("sec.pods"), a.t("empty.pods"), false, "", nil)
	})
}

func (a *App) deploymentsView() {
	cols := []ui.TableColumn{
		{Title: a.t("col.namespace"), ID: "ns", Width: 140, MinWidth: 85, Sortable: true},
		{Title: a.t("col.name"), ID: "name", Width: 0, MinWidth: 160, Sortable: true},
		{Title: a.t("col.ready"), ID: "ready", Width: 90, MinWidth: 65, Align: s.Center, Sortable: true},
		{Title: a.t("col.upToDate"), ID: "uptodate", Width: 100, MinWidth: 75, Align: s.End, Sortable: true},
		{Title: a.t("col.available"), ID: "available", Width: 95, MinWidth: 75, Align: s.End, Sortable: true},
		{Title: a.t("col.age"), ID: "age", Width: 75, MinWidth: 55, Align: s.End, Sortable: true},
	}

	itemsFn := memoViewItems(func() (resourceViewKey, func() []kube.DeploymentItem) {
		sn := a.snapshot.Get()
		idx := a.filterIndex(sn)
		ord := a.tables.deployments.sort.Get()
		return makeResourceViewKey(sn, sn.Gens.Deployments, idx, ord), func() []kube.DeploymentItem {
			out := make([]kube.DeploymentItem, 0, len(sn.Deployments))
			for _, d := range sn.Deployments {
				if idx.matchDeployment(d) {
					out = append(out, d)
				}
			}
			slices.SortFunc(out, func(x, y kube.DeploymentItem) int {
				var c int
				switch ord.Column {
				case "ns":
					c = cmp.Compare(x.Namespace, y.Namespace)
				case "ready":
					c = cmp.Compare(x.ReadyReplicas, y.ReadyReplicas)
				case "uptodate":
					c = cmp.Compare(x.UpToDate, y.UpToDate)
				case "available":
					c = cmp.Compare(x.Available, y.Available)
				case "age":
					c = y.CreatedAt.Compare(x.CreatedAt)
				default:
					c = cmp.Compare(x.Name, y.Name)
				}
				return applySortDir(c, ord.Descending)
			})
			return out
		}
	})

	sectionHeader(sectionDeployments, a.t("sec.deployments"),
		func() int { return len(itemsFn()) },
		func() int { return len(a.snapshot.Get().Deployments) },
	)

	ui.Watch(a.tables.deployments.sel.Get, func(sel, _ string) {
		if sel == "" {
			return
		}
		selNS, selName, _ := strings.Cut(sel, "/")
		for _, d := range a.snapshot.Peek().Deployments {
			if d.Namespace == selNS && d.Name == selName {
				a.openInspector("Deployment", d.Namespace, d.Name, d.RawJSON, nil, d.DesiredReplicas)
				break
			}
		}
	})

	ui.Show(func() bool { return len(itemsFn()) > 0 }, func() {
		keyFn := func(d kube.DeploymentItem) string { return d.Namespace + "/" + d.Name }
		tb := ui.Table(itemsFn, keyFn, cols, func(d kube.DeploymentItem, col int) {
			switch col {
			case 0:
				cellText(d.Namespace, stMuted)
			case 1:
				cellText(d.Name, s.FontWeight(s.Medium))
			case 2:
				colr := s.Palette.Success
				if d.ReadyReplicas < d.DesiredReplicas {
					colr = s.Palette.Warning
				}
				cellText(d.Ready, stMono, s.TextColor(colr), s.FontWeight(s.Semibold))
			case 3:
				cellText(fmt.Sprintf("%d", d.UpToDate), stMono)
			case 4:
				cellText(fmt.Sprintf("%d", d.Available), stMono)
			case 5:
				cellText(d.Age, stMuted)
			}
		}).Label(a.t("sec.deployments")).RowLabel(func(d kube.DeploymentItem) string {
			return fmt.Sprintf("%s/%s, %s", d.Namespace, d.Name, d.Ready)
		}).RoundRows().Sort(a.tables.deployments.sort).Select(a.tables.deployments.sel).OnActivate(func(d kube.DeploymentItem) {
			a.drillDownFilter("deployment", d.Namespace, d.Name, sectionPods)
		}).CellMenu(func(m *ui.Menu, d kube.DeploymentItem, _ int) {
			m.Item(a.t("menu.showPods")).OnClick(func() {
				a.drillDownFilter("deployment", d.Namespace, d.Name, sectionPods)
			})
			m.Separator()
			m.Item(a.t("menu.scaleReplicas")).OnClick(func() {
				a.openScaleModal("Deployment", d.Namespace, d.Name, d.DesiredReplicas)
			})
			m.Item(a.t("menu.rolloutRestart")).OnClick(func() {
				a.confirmRestartWorkload("Deployment", d.Namespace, d.Name)
			})
			m.Item(a.t("common.editApply")).OnClick(func() {
				a.openEditYAMLForResource("", "Deployment", d.Namespace, d.Name, d.RawJSON)
			})
			m.Separator()
			a.copyNameMenuItem(m, "Deployment", d.Name)
			m.Item(a.t("common.copyJSON")).OnClick(func() { a.copyResourceJSON("", "Deployment", d.Namespace, d.Name, d.RawJSON) })
			m.Item(a.t("menu.deleteDeploy")).Danger().OnClick(func() {
				a.confirmDeleteResource("Deployment", d.Namespace, d.Name)
			})
		}).Style(s.Width(s.Fill), s.Grow(1))
		keepSelectedRowVisible(a, tb, itemsFn, keyFn, a.tables.deployments.sel)
	}, func() {
		a.emptyStateView(iconDeployments, a.t("sec.deployments"), a.t("empty.deployments"), false, "", nil)
	})
}

func (a *App) statefulSetsView() {
	cols := []ui.TableColumn{
		{Title: a.t("col.namespace"), ID: "ns", Width: 145, MinWidth: 85, Sortable: true},
		{Title: a.t("col.name"), ID: "name", Width: 0, MinWidth: 160, Sortable: true},
		{Title: a.t("col.ready"), ID: "ready", Width: 100, MinWidth: 70, Align: s.Center, Sortable: true},
		{Title: a.t("col.desired"), ID: "desired", Width: 90, MinWidth: 65, Align: s.End, Sortable: true},
		{Title: a.t("col.age"), ID: "age", Width: 75, MinWidth: 55, Align: s.End, Sortable: true},
	}

	itemsFn := memoViewItems(func() (resourceViewKey, func() []kube.StatefulSetItem) {
		sn := a.snapshot.Get()
		idx := a.filterIndex(sn)
		ord := a.tables.statefulSets.sort.Get()
		return makeResourceViewKey(sn, sn.Gens.StatefulSets, idx, ord), func() []kube.StatefulSetItem {
			out := make([]kube.StatefulSetItem, 0, len(sn.StatefulSets))
			for _, st := range sn.StatefulSets {
				if idx.matchStatefulSet(st) {
					out = append(out, st)
				}
			}
			slices.SortFunc(out, func(x, y kube.StatefulSetItem) int {
				var c int
				switch ord.Column {
				case "ns":
					c = cmp.Compare(x.Namespace, y.Namespace)
				case "ready":
					c = cmp.Compare(x.ReadyReplicas, y.ReadyReplicas)
				case "desired":
					c = cmp.Compare(x.DesiredReplicas, y.DesiredReplicas)
				case "age":
					c = y.CreatedAt.Compare(x.CreatedAt)
				default:
					c = cmp.Compare(x.Name, y.Name)
				}
				return applySortDir(c, ord.Descending)
			})
			return out
		}
	})

	sectionHeader(sectionStatefulSets, a.t("sec.statefulsets"),
		func() int { return len(itemsFn()) },
		func() int { return len(a.snapshot.Get().StatefulSets) },
	)

	ui.Watch(a.tables.statefulSets.sel.Get, func(sel, _ string) {
		if sel == "" {
			return
		}
		selNS, selName, _ := strings.Cut(sel, "/")
		for _, st := range a.snapshot.Peek().StatefulSets {
			if st.Namespace == selNS && st.Name == selName {
				a.openInspector("StatefulSet", st.Namespace, st.Name, st.RawJSON, nil, st.DesiredReplicas)
				break
			}
		}
	})

	ui.Show(func() bool { return len(itemsFn()) > 0 }, func() {
		keyFn := func(st kube.StatefulSetItem) string { return st.Namespace + "/" + st.Name }
		tb := ui.Table(itemsFn, keyFn, cols, func(st kube.StatefulSetItem, col int) {
			switch col {
			case 0:
				cellText(st.Namespace, stMuted)
			case 1:
				cellText(st.Name, s.FontWeight(s.Medium))
			case 2:
				colr := s.Palette.Success
				if st.ReadyReplicas < st.DesiredReplicas {
					colr = s.Palette.Warning
				}
				cellText(st.Ready, stMono, s.TextColor(colr), s.FontWeight(s.Semibold))
			case 3:
				cellText(fmt.Sprintf("%d", st.DesiredReplicas), stMono)
			case 4:
				cellText(st.Age, stMuted)
			}
		}).Label(a.t("sec.statefulsets")).RowLabel(func(st kube.StatefulSetItem) string {
			return fmt.Sprintf("%s/%s, %s", st.Namespace, st.Name, st.Ready)
		}).RoundRows().Sort(a.tables.statefulSets.sort).Select(a.tables.statefulSets.sel).OnActivate(func(st kube.StatefulSetItem) {
			a.drillDownFilter("statefulset", st.Namespace, st.Name, sectionPods)
		}).CellMenu(func(m *ui.Menu, st kube.StatefulSetItem, _ int) {
			m.Item(a.t("menu.showPods")).OnClick(func() {
				a.drillDownFilter("statefulset", st.Namespace, st.Name, sectionPods)
			})
			m.Separator()
			m.Item(a.t("menu.scaleReplicas")).OnClick(func() {
				a.openScaleModal("StatefulSet", st.Namespace, st.Name, st.DesiredReplicas)
			})
			m.Item(a.t("menu.rolloutRestart")).OnClick(func() {
				a.confirmRestartWorkload("StatefulSet", st.Namespace, st.Name)
			})
			m.Item(a.t("common.editApply")).OnClick(func() {
				a.openEditYAMLForResource("", "StatefulSet", st.Namespace, st.Name, st.RawJSON)
			})
			m.Separator()
			a.copyNameMenuItem(m, "StatefulSet", st.Name)
			m.Item(a.t("common.copyJSON")).OnClick(func() { a.copyResourceJSON("", "StatefulSet", st.Namespace, st.Name, st.RawJSON) })
			m.Item(a.t("menu.deleteSTS")).Danger().OnClick(func() {
				a.confirmDeleteResource("StatefulSet", st.Namespace, st.Name)
			})
		}).Style(s.Width(s.Fill), s.Grow(1))
		keepSelectedRowVisible(a, tb, itemsFn, keyFn, a.tables.statefulSets.sel)
	}, func() {
		a.emptyStateView(iconStatefulSets, a.t("sec.statefulsets"), a.t("empty.statefulsets"), false, "", nil)
	})
}

func (a *App) daemonSetsView() {
	cols := []ui.TableColumn{
		{Title: a.t("col.namespace"), ID: "ns", Width: 140, MinWidth: 85, Sortable: true},
		{Title: a.t("col.name"), ID: "name", Width: 210, MinWidth: 120, Sortable: true},
		{Title: a.t("col.desired"), ID: "desired", Width: 75, MinWidth: 55, Align: s.End, Sortable: true},
		{Title: a.t("col.current"), ID: "current", Width: 75, MinWidth: 55, Align: s.End, Sortable: true},
		{Title: a.t("col.ready"), ID: "ready", Width: 75, MinWidth: 55, Align: s.End, Sortable: true},
		{Title: a.t("col.available"), ID: "avail", Width: 80, MinWidth: 60, Align: s.End, Sortable: true},
		{Title: a.t("col.nodeSelector"), ID: "sel", Width: 0, MinWidth: 130, Sortable: true},
		{Title: a.t("col.age"), ID: "age", Width: 70, MinWidth: 55, Align: s.End, Sortable: true},
	}

	itemsFn := memoViewItems(func() (resourceViewKey, func() []kube.DaemonSetItem) {
		sn := a.snapshot.Get()
		idx := a.filterIndex(sn)
		ord := a.tables.daemonSets.sort.Get()
		return makeResourceViewKey(sn, sn.Gens.DaemonSets, idx, ord), func() []kube.DaemonSetItem {
			out := make([]kube.DaemonSetItem, 0, len(sn.DaemonSets))
			for _, ds := range sn.DaemonSets {
				if idx.matchDaemonSet(ds) {
					out = append(out, ds)
				}
			}
			slices.SortFunc(out, func(x, y kube.DaemonSetItem) int {
				var c int
				switch ord.Column {
				case "ns":
					c = cmp.Compare(x.Namespace, y.Namespace)
				case "desired":
					c = cmp.Compare(x.Desired, y.Desired)
				case "current":
					c = cmp.Compare(x.Current, y.Current)
				case "ready":
					c = cmp.Compare(x.Ready, y.Ready)
				case "avail":
					c = cmp.Compare(x.Available, y.Available)
				case "sel":
					c = cmp.Compare(x.NodeSelector, y.NodeSelector)
				case "age":
					c = y.CreatedAt.Compare(x.CreatedAt)
				default:
					c = cmp.Compare(x.Name, y.Name)
				}
				return applySortDir(c, ord.Descending)
			})
			return out
		}
	})

	sectionHeader(sectionDaemonSets, a.t("sec.daemonsets"),
		func() int { return len(itemsFn()) },
		func() int { return len(a.snapshot.Get().DaemonSets) },
	)

	ui.Watch(a.tables.daemonSets.sel.Get, func(sel, _ string) {
		if sel == "" {
			return
		}
		selNS, selName, _ := strings.Cut(sel, "/")
		for _, ds := range a.snapshot.Peek().DaemonSets {
			if ds.Namespace == selNS && ds.Name == selName {
				a.openInspector("DaemonSet", ds.Namespace, ds.Name, ds.RawJSON, nil, 0)
				break
			}
		}
	})

	ui.Show(func() bool { return len(itemsFn()) > 0 }, func() {
		keyFn := func(ds kube.DaemonSetItem) string { return ds.Namespace + "/" + ds.Name }
		tb := ui.Table(itemsFn, keyFn, cols, func(ds kube.DaemonSetItem, col int) {
			switch col {
			case 0:
				cellText(ds.Namespace, stMuted)
			case 1:
				cellText(ds.Name, s.FontWeight(s.Medium))
			case 2:
				cellText(fmt.Sprintf("%d", ds.Desired), stMono)
			case 3:
				cellText(fmt.Sprintf("%d", ds.Current), stMono)
			case 4:
				colr := s.Palette.Success
				if ds.Ready < ds.Desired {
					colr = s.Palette.Warning
				}
				cellText(fmt.Sprintf("%d", ds.Ready), stMono, s.TextColor(colr), s.FontWeight(s.Semibold))
			case 5:
				cellText(fmt.Sprintf("%d", ds.Available), stMono)
			case 6:
				cellText(ds.NodeSelector, stMuted)
			case 7:
				cellText(ds.Age, stMuted)
			}
		}).Label(a.t("sec.daemonsets")).RowLabel(func(ds kube.DaemonSetItem) string {
			return fmt.Sprintf("%s/%s, %d/%d", ds.Namespace, ds.Name, ds.Ready, ds.Desired)
		}).RoundRows().Sort(a.tables.daemonSets.sort).Select(a.tables.daemonSets.sel).OnActivate(func(ds kube.DaemonSetItem) {
			a.drillDownFilter("daemonset", ds.Namespace, ds.Name, sectionPods)
		}).CellMenu(func(m *ui.Menu, ds kube.DaemonSetItem, _ int) {
			m.Item(a.t("menu.showPods")).OnClick(func() {
				a.drillDownFilter("daemonset", ds.Namespace, ds.Name, sectionPods)
			})
			m.Separator()
			m.Item(a.t("menu.rolloutRestart")).OnClick(func() {
				a.confirmRestartWorkload("DaemonSet", ds.Namespace, ds.Name)
			})
			m.Item(a.t("common.editApply")).OnClick(func() { a.openEditYAMLForResource("", "DaemonSet", ds.Namespace, ds.Name, ds.RawJSON) })
			m.Separator()
			a.copyNameMenuItem(m, "DaemonSet", ds.Name)
			m.Item(a.t("common.copyJSON")).OnClick(func() { a.copyResourceJSON("", "DaemonSet", ds.Namespace, ds.Name, ds.RawJSON) })
			m.Item(a.t("menu.deleteDS")).Danger().OnClick(func() {
				a.confirmDeleteResource("DaemonSet", ds.Namespace, ds.Name)
			})
		}).Style(s.Width(s.Fill), s.Grow(1))
		keepSelectedRowVisible(a, tb, itemsFn, keyFn, a.tables.daemonSets.sel)
	}, func() {
		a.emptyStateView(iconDaemonSets, a.t("sec.daemonsets"), a.t("empty.daemonsets"), false, "", nil)
	})
}

func (a *App) jobsView() {
	cols := []ui.TableColumn{
		{Title: a.t("col.namespace"), ID: "ns", Width: 140, MinWidth: 85, Sortable: true},
		{Title: a.t("col.name"), ID: "name", Width: 0, MinWidth: 170, Sortable: true},
		{Title: a.t("col.status"), ID: "status", Width: 130, MinWidth: 95, Sortable: true},
		{Title: a.t("col.completions"), ID: "comp", Width: 105, MinWidth: 75, Align: s.Center, Sortable: true},
		{Title: a.t("col.duration"), ID: "dur", Width: 100, MinWidth: 70, Align: s.End, Sortable: true},
		{Title: a.t("col.age"), ID: "age", Width: 75, MinWidth: 55, Align: s.End, Sortable: true},
	}

	itemsFn := memoViewItems(func() (resourceViewKey, func() []kube.JobItem) {
		sn := a.snapshot.Get()
		idx := a.filterIndex(sn)
		ord := a.tables.jobs.sort.Get()
		return makeResourceViewKey(sn, sn.Gens.Jobs, idx, ord), func() []kube.JobItem {
			out := make([]kube.JobItem, 0, len(sn.Jobs))
			for _, j := range sn.Jobs {
				if idx.matchJob(j) {
					out = append(out, j)
				}
			}
			slices.SortFunc(out, func(x, y kube.JobItem) int {
				var c int
				switch ord.Column {
				case "ns":
					c = cmp.Compare(x.Namespace, y.Namespace)
				case "status":
					c = cmp.Compare(x.Status, y.Status)
				case "comp":
					c = cmp.Compare(x.Succeeded, y.Succeeded)
				case "dur":
					c = cmp.Compare(x.Duration, y.Duration)
				case "age":
					c = y.CreatedAt.Compare(x.CreatedAt)
				default:
					c = cmp.Compare(x.Name, y.Name)
				}
				return applySortDir(c, ord.Descending)
			})
			return out
		}
	})

	sectionHeader(sectionJobs, a.t("sec.jobs"),
		func() int { return len(itemsFn()) },
		func() int { return len(a.snapshot.Get().Jobs) },
	)

	ui.Watch(a.tables.jobs.sel.Get, func(sel, _ string) {
		if sel == "" {
			return
		}
		selNS, selName, _ := strings.Cut(sel, "/")
		for _, j := range a.snapshot.Peek().Jobs {
			if j.Namespace == selNS && j.Name == selName {
				a.openInspector("Job", j.Namespace, j.Name, j.RawJSON, nil, 0)
				break
			}
		}
	})

	ui.Show(func() bool { return len(itemsFn()) > 0 }, func() {
		keyFn := func(j kube.JobItem) string { return j.Namespace + "/" + j.Name }
		tb := ui.Table(itemsFn, keyFn, cols, func(j kube.JobItem, col int) {
			switch col {
			case 0:
				cellText(j.Namespace, stMuted)
			case 1:
				cellText(j.Name, s.FontWeight(s.Medium))
			case 2:
				statusCell(j.Status)
			case 3:
				cellText(j.Completions, stMono)
			case 4:
				cellText(j.Duration, stMono)
			case 5:
				cellText(j.Age, stMuted)
			}
		}).Label(a.t("sec.jobs")).RowLabel(func(j kube.JobItem) string {
			return fmt.Sprintf("%s/%s, %s, %s", j.Namespace, j.Name, j.Status, j.Completions)
		}).RoundRows().Sort(a.tables.jobs.sort).Select(a.tables.jobs.sel).OnActivate(func(j kube.JobItem) {
			a.drillDownFilter("job", j.Namespace, j.Name, sectionPods)
		}).CellMenu(func(m *ui.Menu, j kube.JobItem, _ int) {
			m.Item(a.t("menu.showPods")).OnClick(func() {
				a.drillDownFilter("job", j.Namespace, j.Name, sectionPods)
			})
			m.Separator()
			m.Item(a.t("common.editApply")).OnClick(func() { a.openEditYAMLForResource("", "Job", j.Namespace, j.Name, j.RawJSON) })
			m.Separator()
			m.Item(a.t("menu.copyJobName")).OnClick(func() { a.copyText(j.Name, "Job") })
			m.Item(a.t("common.copyJSON")).OnClick(func() { a.copyResourceJSON("", "Job", j.Namespace, j.Name, j.RawJSON) })
			m.Item(a.t("menu.deleteJob")).Danger().OnClick(func() {
				a.confirmDeleteResource("Job", j.Namespace, j.Name)
			})
		}).Style(s.Width(s.Fill), s.Grow(1))
		keepSelectedRowVisible(a, tb, itemsFn, keyFn, a.tables.jobs.sel)
	}, func() {
		a.emptyStateView(iconJobs, a.t("sec.jobs"), a.t("empty.jobs"), false, "", nil)
	})
}

func (a *App) cronJobsView() {
	cols := []ui.TableColumn{
		{Title: a.t("col.namespace"), ID: "ns", Width: 140, MinWidth: 85, Sortable: true},
		{Title: a.t("col.name"), ID: "name", Width: 0, MinWidth: 160, Sortable: true},
		{Title: a.t("col.schedule"), ID: "sched", Width: 145, MinWidth: 100, Sortable: true},
		{Title: a.t("col.state"), ID: "susp", Width: 118, MinWidth: 90, Sortable: true},
		{Title: a.t("col.active"), ID: "active", Width: 75, MinWidth: 55, Align: s.End, Sortable: true},
		{Title: a.t("col.lastSchedule"), ID: "last", Width: 115, MinWidth: 85, Align: s.End, Sortable: true},
		{Title: a.t("col.age"), ID: "age", Width: 75, MinWidth: 55, Align: s.End, Sortable: true},
	}

	itemsFn := memoViewItems(func() (resourceViewKey, func() []kube.CronJobItem) {
		sn := a.snapshot.Get()
		idx := a.filterIndex(sn)
		ord := a.tables.cronJobs.sort.Get()
		return makeResourceViewKey(sn, sn.Gens.CronJobs, idx, ord), func() []kube.CronJobItem {
			out := make([]kube.CronJobItem, 0, len(sn.CronJobs))
			for _, cj := range sn.CronJobs {
				if idx.matchCronJob(cj) {
					out = append(out, cj)
				}
			}
			slices.SortFunc(out, func(x, y kube.CronJobItem) int {
				var c int
				switch ord.Column {
				case "ns":
					c = cmp.Compare(x.Namespace, y.Namespace)
				case "sched":
					c = cmp.Compare(x.Schedule, y.Schedule)
				case "susp":
					if x.Suspend != y.Suspend {
						if x.Suspend {
							c = 1
						} else {
							c = -1
						}
					}
				case "active":
					c = cmp.Compare(x.Active, y.Active)
				case "last":
					c = cmp.Compare(x.LastSchedule, y.LastSchedule)
				case "age":
					c = y.CreatedAt.Compare(x.CreatedAt)
				default:
					c = cmp.Compare(x.Name, y.Name)
				}
				return applySortDir(c, ord.Descending)
			})
			return out
		}
	})

	sectionHeader(sectionCronJobs, a.t("sec.cronjobs"),
		func() int { return len(itemsFn()) },
		func() int { return len(a.snapshot.Get().CronJobs) },
	)

	ui.Watch(a.tables.cronJobs.sel.Get, func(sel, _ string) {
		if sel == "" {
			return
		}
		selNS, selName, _ := strings.Cut(sel, "/")
		for _, cj := range a.snapshot.Peek().CronJobs {
			if cj.Namespace == selNS && cj.Name == selName {
				a.openInspectorState(inspectorState{
					Kind:      "CronJob",
					Namespace: cj.Namespace,
					Name:      cj.Name,
					RawJSON:   cj.RawJSON,
					Suspended: cj.Suspend,
				})
				break
			}
		}
	})

	ui.Show(func() bool { return len(itemsFn()) > 0 }, func() {
		keyFn := func(cj kube.CronJobItem) string { return cj.Namespace + "/" + cj.Name }
		tb := ui.Table(itemsFn, keyFn, cols, func(cj kube.CronJobItem, col int) {
			switch col {
			case 0:
				cellText(cj.Namespace, stMuted)
			case 1:
				cellText(cj.Name, s.FontWeight(s.Medium))
			case 2:
				cellText(cj.Schedule, stMono)
			case 3:
				if cj.Suspend {
					statusPill(a.t("state.suspended"), s.Palette.Warning)
				} else {
					statusPill(a.t("state.active"), s.Palette.Success)
				}
			case 4:
				cellText(fmt.Sprintf("%d", cj.Active), stMono)
			case 5:
				cellText(cj.LastSchedule, stMuted)
			case 6:
				cellText(cj.Age, stMuted)
			}
		}).Label(a.t("sec.cronjobs")).RowLabel(func(cj kube.CronJobItem) string {
			return fmt.Sprintf("%s/%s, %s", cj.Namespace, cj.Name, cj.Schedule)
		}).RoundRows().Sort(a.tables.cronJobs.sort).Select(a.tables.cronJobs.sel).OnActivate(func(cj kube.CronJobItem) {
			a.drillDownFilter("cronjob", cj.Namespace, cj.Name, sectionJobs)
		}).CellMenu(func(m *ui.Menu, cj kube.CronJobItem, _ int) {
			m.Item(a.t("menu.showJobs")).OnClick(func() {
				a.drillDownFilter("cronjob", cj.Namespace, cj.Name, sectionJobs)
			})
			m.Separator()
			m.Item(a.t("menu.triggerJob")).OnClick(func() {
				a.triggerCronJobAction(cj.Namespace, cj.Name)
			})
			if cj.Suspend {
				m.Item(a.t("menu.resumeCJ")).OnClick(func() {
					a.toggleCronJobSuspend(cj.Namespace, cj.Name, false)
				})
			} else {
				m.Item(a.t("menu.suspendCJ")).OnClick(func() {
					a.toggleCronJobSuspend(cj.Namespace, cj.Name, true)
				})
			}
			m.Separator()
			m.Item(a.t("common.editApply")).OnClick(func() { a.openEditYAMLForResource("", "CronJob", cj.Namespace, cj.Name, cj.RawJSON) })
			a.copyNameMenuItem(m, "CronJob", cj.Name)
			m.Item(a.t("common.copyJSON")).OnClick(func() { a.copyResourceJSON("", "CronJob", cj.Namespace, cj.Name, cj.RawJSON) })
			m.Separator()
			m.Item(a.t("menu.deleteCJ")).Danger().OnClick(func() {
				a.confirmDeleteResource("CronJob", cj.Namespace, cj.Name)
			})
		}).Style(s.Width(s.Fill), s.Grow(1))
		keepSelectedRowVisible(a, tb, itemsFn, keyFn, a.tables.cronJobs.sel)
	}, func() {
		a.emptyStateView(iconCronJobs, a.t("sec.cronjobs"), a.t("empty.cronjobs"), false, "", nil)
	})
}

func (a *App) eventsView() {
	cols := []ui.TableColumn{
		{Title: a.t("col.type"), ID: "type", Width: 112, MinWidth: 85, Sortable: true},
		{Title: a.t("col.reason"), ID: "reason", Width: 145, MinWidth: 95, Sortable: true},
		{Title: a.t("col.namespace"), ID: "ns", Width: 125, MinWidth: 80, Sortable: true},
		{Title: a.t("col.object"), ID: "object", Width: 210, MinWidth: 120, Sortable: true},
		{Title: a.t("col.count"), ID: "count", Width: 65, MinWidth: 50, Align: s.End, Sortable: true},
		{Title: a.t("col.message"), ID: "msg", Width: 0, MinWidth: 180, Sortable: true},
		{Title: a.t("col.age"), ID: "age", Width: 70, MinWidth: 55, Align: s.End, Sortable: true},
	}

	itemsFn := memoViewItems(func() (resourceViewKey, func() []kube.EventItem) {
		sn := a.snapshot.Get()
		idx := a.filterIndex(sn)
		ord := a.tables.events.sort.Get()
		return makeResourceViewKey(sn, sn.Gens.Events, idx, ord), func() []kube.EventItem {
			out := make([]kube.EventItem, 0, len(sn.Events))
			for _, ev := range sn.Events {
				if idx.matchEvent(ev) {
					out = append(out, ev)
				}
			}
			slices.SortFunc(out, func(x, y kube.EventItem) int {
				var c int
				switch ord.Column {
				case "type":
					c = cmp.Compare(x.Type, y.Type)
				case "reason":
					c = cmp.Compare(x.Reason, y.Reason)
				case "ns":
					c = cmp.Compare(x.Namespace, y.Namespace)
				case "object":
					c = cmp.Compare(x.Object, y.Object)
				case "count":
					c = cmp.Compare(x.Count, y.Count)
				case "msg":
					c = cmp.Compare(x.Message, y.Message)
				default:
					c = y.Timestamp.Compare(x.Timestamp)
				}
				return applySortDir(c, ord.Descending)
			})
			return out
		}
	})

	sectionHeader(sectionEvents, a.t("sec.events"),
		func() int { return len(itemsFn()) },
		func() int { return len(a.snapshot.Get().Events) },
	)

	ui.Watch(a.tables.events.sel.Get, func(sel, _ string) {
		if sel == "" {
			return
		}
		for _, ev := range a.snapshot.Peek().Events {
			if ev.Key == sel {
				a.openEventInspector(ev)
				break
			}
		}
	})

	ui.Show(func() bool { return len(itemsFn()) > 0 }, func() {
		keyFn := func(ev kube.EventItem) string { return ev.Key }
		tb := ui.Table(itemsFn, keyFn, cols, func(ev kube.EventItem, col int) {
			switch col {
			case 0:
				statusCell(ev.Type)
			case 1:
				cellText(ev.Reason, s.FontWeight(s.Medium))
			case 2:
				cellText(ev.Namespace, stMuted)
			case 3:
				cellText(ev.Object, stMuted)
			case 4:
				cellText(fmt.Sprintf("%d", ev.Count), stMono)
			case 5:
				cellText(ev.Message, stMuted)
			case 6:
				cellText(ev.Age, stMuted)
			}
		}).Label(a.t("sec.events")).RowLabel(func(ev kube.EventItem) string {
			return fmt.Sprintf("%s %s, %s/%s: %s", ev.Type, ev.Reason, ev.Namespace, ev.Object, ev.Message)
		}).RoundRows().Sort(a.tables.events.sort).Select(a.tables.events.sel).CellMenu(func(m *ui.Menu, ev kube.EventItem, _ int) {
			m.Item(a.t("menu.copyMessage")).OnClick(func() { a.copyText(ev.Message, "Event") })
			m.Item(a.t("common.copyYAML")).OnClick(func() { a.copyEventYAML(ev, true) })
			m.Item(a.t("common.copyJSON")).OnClick(func() { a.copyEventJSON(ev) })
		}).Style(s.Width(s.Fill), s.Grow(1))
		keepSelectedRowVisible(a, tb, itemsFn, keyFn, a.tables.events.sel)
	}, func() {
		a.emptyStateView(iconEvents, a.t("sec.events"), a.t("empty.events"), false, "", nil)
	})
}
