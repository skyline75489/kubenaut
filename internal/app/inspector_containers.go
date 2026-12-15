package app

import (
	"fmt"
	"strings"

	"github.com/skyline75489/kubenaut/internal/kube"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func formatContainersForCopy(ctrs []kube.PodContainerInfo, pm kube.PodMetric, hasMetrics bool) string {
	if len(ctrs) == 0 {
		return "(no containers)"
	}
	var sb strings.Builder
	for i, c := range ctrs {
		if i > 0 {
			sb.WriteString("\n")
		}
		var curCPU, curMem int64
		var hasCur bool
		if hasMetrics && pm.Containers != nil {
			if cm, ok := pm.Containers[c.Name]; ok {
				curCPU, curMem, hasCur = cm.CPUMilli, cm.MemBytes, true
			}
		}
		cpuStr := formatPodResourceCRL(curCPU, c.CPUReqMillis, c.CPULimMillis, hasCur, kube.FormatCPUMilliCompact)
		memStr := formatPodResourceCRL(curMem, c.MemReqBytes, c.MemLimBytes, hasCur, kube.FormatMemoryBytesCompact)
		kindTag := ""
		if c.Kind != "" && c.Kind != "Container" {
			kindTag = " [" + c.Kind + "]"
		}
		fmt.Fprintf(&sb, "%s%s  state=%s  ready=%v  restarts=%d  cpu=%s  mem=%s",
			c.Name, kindTag, c.State, c.Ready, c.Restarts, cpuStr, memStr)
		if c.GPUDisplay != "" {
			fmt.Fprintf(&sb, "  gpu=%s", c.GPUDisplay)
		}
		if c.Ports != "" && c.Ports != "-" {
			fmt.Fprintf(&sb, "  ports=%s", c.Ports)
		}
		fmt.Fprintf(&sb, "  image=%s", c.Image)
	}
	return sb.String()
}

func (a *App) inspectorPodContainersTab() {
	type ctrsSnap struct {
		raw   string
		items []kube.PodContainerInfo
	}
	parsed := ui.NewMemoFunc(func() *ctrsSnap {
		raw := a.inspector.Get().RawJSON
		if strings.TrimSpace(raw) == "" {
			return &ctrsSnap{}
		}
		return &ctrsSnap{
			raw:   raw,
			items: kube.ParsePodContainers(raw),
		}
	}, func(x, y *ctrsSnap) bool {
		return x != nil && y != nil && x.raw == y.raw && len(x.items) == len(y.items)
	})

	itemsFn := func() []kube.PodContainerInfo { return parsed.Get().items }
	hasGPU := ui.NewMemo(func() bool {
		for _, c := range parsed.Get().items {
			if c.GPUCount > 0 || c.DRAClaimCount > 0 {
				return true
			}
		}
		return false
	})

	baseCols := []ui.TableColumn{
		{Title: a.t("col.name"), ID: "name", Width: 160, MinWidth: 100},
		{Title: a.t("col.state"), ID: "state", Width: 135, MinWidth: 90},
		{Title: a.t("col.ready"), ID: "ready", Width: 58, MinWidth: 48, Align: s.Center},
		{Title: a.t("col.restarts"), ID: "restarts", Width: 68, MinWidth: 52, Align: s.End},
		{Title: a.t("col.cpu"), ID: "cpu", Width: 112, MinWidth: 72, Align: s.End},
		{Title: a.t("col.memory"), ID: "mem", Width: 128, MinWidth: 80, Align: s.End},
		{Title: a.t("col.ports"), ID: "ports", Width: 110, MinWidth: 65},
		{Title: a.t("col.image"), ID: "image", Width: 0, MinWidth: 160},
	}
	gpuCols := []ui.TableColumn{
		baseCols[0], baseCols[1], baseCols[2], baseCols[3], baseCols[4], baseCols[5],
		{Title: a.t("col.gpu"), ID: "gpu", Width: 72, MinWidth: 52, Align: s.End},
		baseCols[6], baseCols[7],
	}

	ui.Show(func() bool { return a.insp.rawLoading.Get() && a.inspector.Get().RawJSON == "" }, func() {
		ui.Column().Role(ui.RoleStatus).Busy(true).Style(stCodeBox, s.Align(s.Center), s.Justify(s.Center), s.Gap(8)).Children(func() {
			ui.Spinner().Label(a.t("loading.formatting")).Style(s.Size(20, 20))
			ui.Text(a.t("loading.formatting")).Style(stMuted)
		})
	}, func() {
		ui.Show(func() bool { return len(itemsFn()) > 0 }, func() {
			keyFn := func(c kube.PodContainerInfo) string { return c.Kind + ":" + c.Name }
			ui.DynamicOn(hasGPU.Get, func(showGPU bool) {
				cols := baseCols
				if showGPU {
					cols = gpuCols
				}
				ui.Table(itemsFn, keyFn, cols, func(c kube.PodContainerInfo, col int) {
					ctrName := c.Name
					curMetric := func() (kube.ContainerMetric, bool) {
						ins := a.inspector.Get()
						if m := a.metrics.Get(); m != nil && m.Available {
							if pm, ok := m.Pods[ins.Namespace+"/"+ins.Name]; ok && pm.Containers != nil {
								if cm, ok := pm.Containers[ctrName]; ok {
									return cm, true
								}
							}
						}
						return kube.ContainerMetric{}, false
					}
					switch cols[col].ID {
					case "name":
						if c.Kind != "" && c.Kind != "Container" {
							ui.Row().Style(s.Align(s.Center), s.Gap(6), s.MinWidth(0)).Children(func() {
								ui.Text(c.Name).Style(s.FontWeight(s.Medium), s.SingleLine(true), s.MinWidth(0), s.Shrink(1)).TooltipTruncated()
								kindLbl := c.Kind
								subtlePill(func() string { return kindLbl }, nil)
							})
						} else {
							cellText(c.Name, s.FontWeight(s.Medium))
						}
					case "state":
						if c.StateDetail != "" {
							ui.Box().Tooltip(c.StateDetail).Children(func() {
								statusCell(c.State)
							})
						} else {
							statusCell(c.State)
						}
					case "ready":
						if c.Ready {
							cellText("✓", s.TextColor(s.Palette.Success), s.FontWeight(s.Semibold))
						} else {
							cellText("—", stMuted)
						}
					case "restarts":
						cellText(fmt.Sprintf("%d", c.Restarts), stMono)
					case "cpu":
						cpuReq, cpuLim := c.CPUReqMillis, c.CPULimMillis
						ui.Text(func() string {
							cm, hasCur := curMetric()
							return formatPodResourceCRL(cm.CPUMilli, cpuReq, cpuLim, hasCur, kube.FormatCPUMilliCompact)
						}).Style(s.SingleLine(true), stMono, s.Dynamic(func() s.Attr {
							cm, hasCur := curMetric()
							if col, ok := podResourceThresholdColor(cm.CPUMilli, cpuLim, hasCur); ok {
								return s.TextColor(col)
							}
							return s.Of()
						})).Tooltip(func() string {
							cm, hasCur := curMetric()
							return a.formatPodResourceTooltip(a.t("pod.res.cpuTitle"), cm.CPUMilli, cpuReq, cpuLim, hasCur, kube.FormatCPUMilli)
						})
					case "mem":
						memReq, memLim := c.MemReqBytes, c.MemLimBytes
						ui.Text(func() string {
							cm, hasCur := curMetric()
							return formatPodResourceCRL(cm.MemBytes, memReq, memLim, hasCur, kube.FormatMemoryBytesCompact)
						}).Style(s.SingleLine(true), stMono, s.Dynamic(func() s.Attr {
							cm, hasCur := curMetric()
							if col, ok := podResourceThresholdColor(cm.MemBytes, memLim, hasCur); ok {
								return s.TextColor(col)
							}
							return s.Of()
						})).Tooltip(func() string {
							cm, hasCur := curMetric()
							return a.formatPodResourceTooltip(a.t("pod.res.memTitle"), cm.MemBytes, memReq, memLim, hasCur, kube.FormatMemoryBytes)
						})
					case "gpu":
						if c.GPUDisplay != "" {
							el := ui.Text(c.GPUDisplay).Style(s.SingleLine(true), stMono)
							if c.GPUDetail != "" {
								el.Tooltip(c.GPUDetail)
							}
						} else {
							cellText("-", stMuted)
						}
					case "ports":
						cellText(c.Ports, stMono)
					case "image":
						cellText(c.Image, stMono, s.TextColor(s.Palette.TextMuted))
					}
				}).Label(a.t("insp.tab.containers")).RowLabel(func(c kube.PodContainerInfo) string {
					return fmt.Sprintf("%s (%s), %s, %s", c.Name, c.Kind, c.State, c.Image)
				}).RoundRows().CellMenu(func(m *ui.Menu, c kube.PodContainerInfo, _ int) {
					m.Item(a.t("menu.viewLogs")).OnClick(func() {
						a.logs.container.Set(c.Name)
						a.insp.tab.Set(podTabLogs)
						a.loadPodLogs()
					})
					m.Separator()
					m.Item(a.t("menu.copyContainerName")).OnClick(func() { a.copyText(c.Name, "Container") })
					m.Item(a.t("menu.copyImage")).OnClick(func() { a.copyText(c.Image, "Image") })
				}).Style(s.Width(s.Fill), s.Grow(1))
			})
		}, func() {
			ui.Column().Style(stCodeBox, s.Align(s.Center), s.Justify(s.Center), s.Gap(8)).Children(func() {
				ui.Icon(iconPods).AccessHidden(true).Style(s.Size(22, 22), s.TextColor(s.Palette.TextMuted))
				ui.Text(a.t("insp.ctr.empty")).Style(stMuted)
			})
		})
	})
}
