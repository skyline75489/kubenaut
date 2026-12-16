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

func (a *App) replicaSetsView() {
	cols := []ui.TableColumn{
		{Title: a.t("col.namespace"), ID: "ns", Width: 125, MinWidth: 80, Sortable: true},
		{Title: a.t("col.name"), ID: "name", Width: 0, MinWidth: 160, Sortable: true},
		{Title: a.t("col.ready"), ID: "ready", Width: 80, MinWidth: 60, Align: s.Center, Sortable: true},
		{Title: a.t("col.current"), ID: "current", Width: 75, MinWidth: 58, Align: s.End, Sortable: true},
		{Title: a.t("col.desired"), ID: "desired", Width: 75, MinWidth: 58, Align: s.End, Sortable: true},
		{Title: a.t("col.owner"), ID: "owner", Width: 170, MinWidth: 100, Sortable: true},
		{Title: a.t("col.age"), ID: "age", Width: 65, MinWidth: 50, Align: s.End, Sortable: true},
	}

	itemsFn := memoViewItems(func() (resourceViewKey, func() []kube.ReplicaSetItem) {
		sn := a.snapshot.Get()
		idx := a.filterIndex(sn)
		ord := a.tables.replicaSets.sort.Get()
		return makeResourceViewKey(sn, sn.Gens.ReplicaSets, idx, ord), func() []kube.ReplicaSetItem {
			out := make([]kube.ReplicaSetItem, 0, len(sn.ReplicaSets))
			for _, rs := range sn.ReplicaSets {
				if idx.matchReplicaSet(rs) {
					out = append(out, rs)
				}
			}
			slices.SortFunc(out, func(x, y kube.ReplicaSetItem) int {
				var c int
				switch ord.Column {
				case "ns":
					c = cmp.Compare(x.Namespace, y.Namespace)
				case "ready":
					c = cmp.Compare(x.ReadyReplicas, y.ReadyReplicas)
				case "current":
					c = cmp.Compare(x.CurrentReplicas, y.CurrentReplicas)
				case "desired":
					c = cmp.Compare(x.DesiredReplicas, y.DesiredReplicas)
				case "owner":
					c = cmp.Compare(x.OwnerName, y.OwnerName)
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

	sectionHeader(sectionReplicaSets, a.t("sec.replicasets"),
		func() int { return len(itemsFn()) },
		func() int { return len(a.snapshot.Get().ReplicaSets) },
	)

	ui.Watch(a.tables.replicaSets.sel.Get, func(sel, _ string) {
		if sel == "" {
			return
		}
		selNS, selName, _ := strings.Cut(sel, "/")
		for _, rs := range a.snapshot.Peek().ReplicaSets {
			if rs.Namespace == selNS && rs.Name == selName {
				a.openInspector("ReplicaSet", rs.Namespace, rs.Name, rs.RawJSON, nil, rs.DesiredReplicas)
				break
			}
		}
	})

	ui.Show(func() bool { return len(itemsFn()) > 0 }, func() {
		keyFn := func(rs kube.ReplicaSetItem) string { return rs.Namespace + "/" + rs.Name }
		tb := ui.Table(itemsFn, keyFn, cols, func(rs kube.ReplicaSetItem, col int) {
			switch col {
			case 0:
				cellText(rs.Namespace, stMuted)
			case 1:
				cellText(rs.Name, s.FontWeight(s.Medium))
			case 2:
				if rs.DesiredReplicas > 0 && rs.ReadyReplicas < rs.DesiredReplicas {
					statusPill(rs.Ready, s.Palette.Warning)
				} else {
					cellText(rs.Ready, stMono)
				}
			case 3:
				cellText(fmt.Sprintf("%d", rs.CurrentReplicas), stMono)
			case 4:
				cellText(fmt.Sprintf("%d", rs.DesiredReplicas), stMono)
			case 5:
				owner := "-"
				if rs.OwnerName != "" {
					if rs.OwnerKind != "" {
						owner = rs.OwnerKind + "/" + rs.OwnerName
					} else {
						owner = rs.OwnerName
					}
				}
				cellText(owner, stMuted)
			case 6:
				cellText(rs.Age, stMuted)
			}
		}).Label(a.t("sec.replicasets")).RowLabel(func(rs kube.ReplicaSetItem) string {
			return fmt.Sprintf("%s/%s, %s", rs.Namespace, rs.Name, rs.Ready)
		}).RoundRows().Sort(a.tables.replicaSets.sort).Select(a.tables.replicaSets.sel).CellMenu(func(m *ui.Menu, rs kube.ReplicaSetItem, _ int) {
			m.Item(a.t("menu.scale")).OnClick(func() { a.openScaleModal("ReplicaSet", rs.Namespace, rs.Name, rs.DesiredReplicas) })
			m.Item(a.t("common.editApply")).OnClick(func() { a.openEditYAMLForResource("apps/v1", "ReplicaSet", rs.Namespace, rs.Name, rs.RawJSON) })
			m.Separator()
			a.copyNameMenuItem(m, "ReplicaSet", rs.Name)
			m.Item(a.t("common.copyYAML")).OnClick(func() { a.copyResourceYAML("apps/v1", "ReplicaSet", rs.Namespace, rs.Name, rs.RawJSON) })
			m.Item(a.t("common.copyJSON")).OnClick(func() { a.copyResourceJSON("apps/v1", "ReplicaSet", rs.Namespace, rs.Name, rs.RawJSON) })
			m.Separator()
			m.Item(a.t("common.delete")).Danger().OnClick(func() { a.confirmDeleteResource("ReplicaSet", rs.Namespace, rs.Name) })
		}).Style(s.Width(s.Fill), s.Grow(1))
		keepSelectedRowVisible(a, tb, itemsFn, keyFn, a.tables.replicaSets.sel)
	}, func() {
		a.emptyStateView(iconReplicaSets, a.t("sec.replicasets"), a.t("empty.replicasets"), true, a.t("common.refresh"), a.Refresh)
	})
}

func (a *App) hpaReplicaStatus(h kube.HPAItem) (label string, col s.Color, tip string) {
	desired := h.DesiredReplicas
	if desired == 0 && h.Replicas > 0 && h.ScalingError == "" {
		desired = h.Replicas
	}
	progressing := desired > 0 && h.Replicas != desired
	maxed := h.ScalingLimited || (h.MaxReplicas > 0 && (h.Replicas >= h.MaxReplicas || desired >= h.MaxReplicas))

	if progressing {
		label = fmt.Sprintf("%d → %d", h.Replicas, desired)
	} else {
		label = fmt.Sprintf("%d", h.Replicas)
	}

	switch {
	case h.ScalingError != "":
		return label, s.Palette.Danger, a.tf("hpa.status.error", h.ScalingError)
	case h.Replicas == 0 && desired > 0:
		return label, s.Palette.Danger, a.tf("hpa.status.scaling", h.Replicas, desired, h.MinReplicas, h.MaxReplicas)
	case maxed:
		return label, s.Palette.Warning, a.tf("hpa.status.maxed", h.Replicas, h.MaxReplicas)
	case progressing:
		return label, s.Palette.Accent, a.tf("hpa.status.scaling", h.Replicas, desired, h.MinReplicas, h.MaxReplicas)
	default:
		return label, s.Palette.Success, a.tf("hpa.status.ready", h.Replicas, h.MinReplicas, h.MaxReplicas)
	}
}

func (a *App) hpasView() {
	cols := []ui.TableColumn{
		{Title: a.t("col.namespace"), ID: "ns", Width: 125, MinWidth: 80, Sortable: true},
		{Title: a.t("col.name"), ID: "name", Width: 175, MinWidth: 110, Sortable: true},
		{Title: a.t("col.target"), ID: "target", Width: 180, MinWidth: 110, Sortable: true},
		{Title: a.t("col.minMax"), ID: "minmax", Width: 85, MinWidth: 68, Align: s.Center, Sortable: true},
		{Title: a.t("col.replicas"), ID: "replicas", Width: 96, MinWidth: 72, Align: s.Center, Sortable: true},
		{Title: a.t("col.metrics"), ID: "targets", Width: 0, MinWidth: 140, Sortable: true},
		{Title: a.t("col.age"), ID: "age", Width: 65, MinWidth: 50, Align: s.End, Sortable: true},
	}

	itemsFn := memoViewItems(func() (resourceViewKey, func() []kube.HPAItem) {
		sn := a.snapshot.Get()
		idx := a.filterIndex(sn)
		ord := a.tables.hpas.sort.Get()
		return makeResourceViewKey(sn, sn.Gens.HPAs, idx, ord), func() []kube.HPAItem {
			out := make([]kube.HPAItem, 0, len(sn.HPAs))
			for _, h := range sn.HPAs {
				if idx.matchHPA(h) {
					out = append(out, h)
				}
			}
			slices.SortFunc(out, func(x, y kube.HPAItem) int {
				var c int
				switch ord.Column {
				case "ns":
					c = cmp.Compare(x.Namespace, y.Namespace)
				case "target":
					c = cmp.Compare(x.Target, y.Target)
				case "minmax":
					c = cmp.Compare(x.MaxReplicas, y.MaxReplicas)
				case "replicas":
					c = cmp.Compare(x.Replicas, y.Replicas)
				case "targets":
					c = cmp.Compare(x.Targets, y.Targets)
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

	sectionHeader(sectionHPAs, a.t("sec.hpas"),
		func() int { return len(itemsFn()) },
		func() int { return len(a.snapshot.Get().HPAs) },
	)

	ui.Watch(a.tables.hpas.sel.Get, func(sel, _ string) {
		if sel == "" {
			return
		}
		selNS, selName, _ := strings.Cut(sel, "/")
		for _, h := range a.snapshot.Peek().HPAs {
			if h.Namespace == selNS && h.Name == selName {
				a.openInspectorState(inspectorState{
					APIVersion: "autoscaling/v2",
					Kind:       "HorizontalPodAutoscaler",
					Namespace:  h.Namespace,
					Name:       h.Name,
					RawJSON:    h.RawJSON,
					Replicas:   h.Replicas,
				})
				break
			}
		}
	})

	ui.Show(func() bool { return len(itemsFn()) > 0 }, func() {
		keyFn := func(h kube.HPAItem) string { return h.Namespace + "/" + h.Name }
		tb := ui.Table(itemsFn, keyFn, cols, func(h kube.HPAItem, col int) {
			switch cols[col].ID {
			case "ns":
				cellText(h.Namespace, stMuted)
			case "name":
				cellText(h.Name, s.FontWeight(s.Medium))
			case "target":
				cellText(h.Target, stMono)
			case "minmax":
				cellText(fmt.Sprintf("%d / %d", h.MinReplicas, h.MaxReplicas), stMono)
			case "replicas":
				label, colVal, tip := a.hpaReplicaStatus(h)
				ui.Box().Tooltip(tip).Children(func() {
					statusPill(label, colVal)
				})
			case "targets":
				cellText(h.Targets, stMono)
			case "age":
				cellText(h.Age, stMuted)
			}
		}).Label(a.t("sec.hpas")).RowLabel(func(h kube.HPAItem) string {
			return fmt.Sprintf("%s/%s, %s", h.Namespace, h.Name, h.Target)
		}).RoundRows().Sort(a.tables.hpas.sort).Select(a.tables.hpas.sel).CellMenu(func(m *ui.Menu, h kube.HPAItem, _ int) {
			m.Item(a.t("common.editApply")).OnClick(func() {
				a.openEditYAMLForResource("autoscaling/v2", "HorizontalPodAutoscaler", h.Namespace, h.Name, h.RawJSON)
			})
			m.Separator()
			a.copyNameMenuItem(m, "HPA", h.Name)
			m.Item(a.t("common.copyYAML")).OnClick(func() {
				a.copyResourceYAML("autoscaling/v2", "HorizontalPodAutoscaler", h.Namespace, h.Name, h.RawJSON)
			})
			m.Item(a.t("common.copyJSON")).OnClick(func() {
				a.copyResourceJSON("autoscaling/v2", "HorizontalPodAutoscaler", h.Namespace, h.Name, h.RawJSON)
			})
			m.Separator()
			m.Item(a.t("common.delete")).Danger().OnClick(func() {
				a.confirmDeleteResourceWithVersion("autoscaling/v2", "HorizontalPodAutoscaler", h.Namespace, h.Name)
			})
		}).Style(s.Width(s.Fill), s.Grow(1))
		keepSelectedRowVisible(a, tb, itemsFn, keyFn, a.tables.hpas.sel)
	}, func() {
		a.emptyStateView(iconHPAs, a.t("sec.hpas"), a.t("empty.hpas"), true, a.t("common.refresh"), a.Refresh)
	})
}

func (a *App) pdbHealthyStatus(p kube.PDBItem) (label string, col s.Color, hasPill bool, tip string) {
	label = fmt.Sprintf("%d / %d", p.CurrentHealthy, p.DesiredHealthy)
	switch {
	case p.ExpectedPods == 0 && p.DesiredHealthy == 0:
		return label, s.Palette.TextMuted, false, a.t("pdb.status.noPods")
	case p.CurrentHealthy < p.DesiredHealthy:
		return label, s.Palette.Danger, true, a.tf("pdb.status.unhealthy", p.CurrentHealthy, p.DesiredHealthy, p.ExpectedPods)
	case p.AllowedDisruptions == 0:
		return label, s.Palette.Warning, true, a.tf("pdb.status.atLimit", p.CurrentHealthy, p.DesiredHealthy, p.ExpectedPods)
	default:
		return label, s.Palette.Success, true, a.tf("pdb.status.healthy", p.CurrentHealthy, p.DesiredHealthy, p.AllowedDisruptions)
	}
}

func (a *App) pdbsView() {
	cols := []ui.TableColumn{
		{Title: a.t("col.namespace"), ID: "ns", Width: 125, MinWidth: 80, Sortable: true},
		{Title: a.t("col.name"), ID: "name", Width: 0, MinWidth: 150, Sortable: true},
		{Title: a.t("col.minAvail"), ID: "minavail", Width: 95, MinWidth: 75, Align: s.End, Sortable: true},
		{Title: a.t("col.maxUnavail"), ID: "maxunavail", Width: 105, MinWidth: 80, Align: s.End, Sortable: true},
		{Title: a.t("col.allowed"), ID: "allowed", Width: 85, MinWidth: 68, Align: s.End, Sortable: true},
		{Title: a.t("col.healthy"), ID: "healthy", Width: 95, MinWidth: 75, Align: s.Center, Sortable: true},
		{Title: a.t("col.age"), ID: "age", Width: 65, MinWidth: 50, Align: s.End, Sortable: true},
	}

	itemsFn := memoViewItems(func() (resourceViewKey, func() []kube.PDBItem) {
		sn := a.snapshot.Get()
		idx := a.filterIndex(sn)
		ord := a.tables.pdbs.sort.Get()
		return makeResourceViewKey(sn, sn.Gens.PDBs, idx, ord), func() []kube.PDBItem {
			out := make([]kube.PDBItem, 0, len(sn.PDBs))
			for _, p := range sn.PDBs {
				if idx.matchPDB(p) {
					out = append(out, p)
				}
			}
			slices.SortFunc(out, func(x, y kube.PDBItem) int {
				var c int
				switch ord.Column {
				case "ns":
					c = cmp.Compare(x.Namespace, y.Namespace)
				case "minavail":
					c = cmp.Compare(x.MinAvailable, y.MinAvailable)
				case "maxunavail":
					c = cmp.Compare(x.MaxUnavailable, y.MaxUnavailable)
				case "allowed":
					c = cmp.Compare(x.AllowedDisruptions, y.AllowedDisruptions)
				case "healthy":
					c = cmp.Compare(x.CurrentHealthy, y.CurrentHealthy)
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

	sectionHeader(sectionPDBs, a.t("sec.pdbs"),
		func() int { return len(itemsFn()) },
		func() int { return len(a.snapshot.Get().PDBs) },
	)

	ui.Watch(a.tables.pdbs.sel.Get, func(sel, _ string) {
		if sel == "" {
			return
		}
		selNS, selName, _ := strings.Cut(sel, "/")
		for _, p := range a.snapshot.Peek().PDBs {
			if p.Namespace == selNS && p.Name == selName {
				a.openInspectorState(inspectorState{
					APIVersion: "policy/v1",
					Kind:       "PodDisruptionBudget",
					Namespace:  p.Namespace,
					Name:       p.Name,
					RawJSON:    p.RawJSON,
				})
				break
			}
		}
	})

	ui.Show(func() bool { return len(itemsFn()) > 0 }, func() {
		keyFn := func(p kube.PDBItem) string { return p.Namespace + "/" + p.Name }
		tb := ui.Table(itemsFn, keyFn, cols, func(p kube.PDBItem, col int) {
			switch cols[col].ID {
			case "ns":
				cellText(p.Namespace, stMuted)
			case "name":
				cellText(p.Name, s.FontWeight(s.Medium))
			case "minavail":
				cellText(p.MinAvailable, stMono)
			case "maxunavail":
				cellText(p.MaxUnavailable, stMono)
			case "allowed":
				cellText(fmt.Sprintf("%d", p.AllowedDisruptions), stMono)
			case "healthy":
				label, colVal, hasPill, tip := a.pdbHealthyStatus(p)
				if hasPill {
					ui.Box().Tooltip(tip).Children(func() {
						statusPill(label, colVal)
					})
				} else {
					ui.Text(label).Style(s.SingleLine(true), stMono, s.TextColor(s.Palette.TextMuted)).Tooltip(tip)
				}
			case "age":
				cellText(p.Age, stMuted)
			}
		}).Label(a.t("sec.pdbs")).RowLabel(func(p kube.PDBItem) string {
			return fmt.Sprintf("%s/%s, allowed %d", p.Namespace, p.Name, p.AllowedDisruptions)
		}).RoundRows().Sort(a.tables.pdbs.sort).Select(a.tables.pdbs.sel).CellMenu(func(m *ui.Menu, p kube.PDBItem, _ int) {
			m.Item(a.t("common.editApply")).OnClick(func() { a.openEditYAMLForResource("policy/v1", "PodDisruptionBudget", p.Namespace, p.Name, p.RawJSON) })
			m.Separator()
			a.copyNameMenuItem(m, "PDB", p.Name)
			m.Item(a.t("common.copyYAML")).OnClick(func() { a.copyResourceYAML("policy/v1", "PodDisruptionBudget", p.Namespace, p.Name, p.RawJSON) })
			m.Item(a.t("common.copyJSON")).OnClick(func() { a.copyResourceJSON("policy/v1", "PodDisruptionBudget", p.Namespace, p.Name, p.RawJSON) })
			m.Separator()
			m.Item(a.t("common.delete")).Danger().OnClick(func() { a.confirmDeleteResourceWithVersion("policy/v1", "PodDisruptionBudget", p.Namespace, p.Name) })
		}).Style(s.Width(s.Fill), s.Grow(1))
		keepSelectedRowVisible(a, tb, itemsFn, keyFn, a.tables.pdbs.sel)
	}, func() {
		a.emptyStateView(iconPDBs, a.t("sec.pdbs"), a.t("empty.pdbs"), true, a.t("common.refresh"), a.Refresh)
	})
}

func (a *App) pvsView() {
	cols := []ui.TableColumn{
		{Title: a.t("col.name"), ID: "name", Width: 0, MinWidth: 160, Sortable: true},
		{Title: a.t("col.status"), ID: "status", Width: 105, MinWidth: 80, Sortable: true},
		{Title: a.t("col.capacity"), ID: "cap", Width: 85, MinWidth: 65, Align: s.End, Sortable: true},
		{Title: a.t("col.accessModes"), ID: "modes", Width: 95, MinWidth: 70, Sortable: true},
		{Title: a.t("col.reclaim"), ID: "reclaim", Width: 85, MinWidth: 68, Sortable: true},
		{Title: a.t("col.storageClass"), ID: "sc", Width: 135, MinWidth: 90, Sortable: true},
		{Title: a.t("col.claim"), ID: "claim", Width: 185, MinWidth: 110, Sortable: true},
		{Title: a.t("col.age"), ID: "age", Width: 65, MinWidth: 50, Align: s.End, Sortable: true},
	}

	itemsFn := memoViewItems(func() (resourceViewKey, func() []kube.PVItem) {
		sn := a.snapshot.Get()
		idx := a.filterIndex(sn)
		ord := a.tables.pvs.sort.Get()
		return makeResourceViewKey(sn, sn.Gens.PVs, idx, ord), func() []kube.PVItem {
			out := make([]kube.PVItem, 0, len(sn.PVs))
			for _, pv := range sn.PVs {
				if idx.matchPV(pv) {
					out = append(out, pv)
				}
			}
			slices.SortFunc(out, func(x, y kube.PVItem) int {
				var c int
				switch ord.Column {
				case "status":
					c = cmp.Compare(x.Status, y.Status)
				case "cap":
					c = cmp.Compare(kube.ParseMemoryQuantity(x.Capacity), kube.ParseMemoryQuantity(y.Capacity))
				case "modes":
					c = cmp.Compare(x.AccessModes, y.AccessModes)
				case "reclaim":
					c = cmp.Compare(x.ReclaimPolicy, y.ReclaimPolicy)
				case "sc":
					c = cmp.Compare(x.StorageClass, y.StorageClass)
				case "claim":
					c = cmp.Compare(x.Claim, y.Claim)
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

	sectionHeader(sectionPVs, a.t("sec.pvs"),
		func() int { return len(itemsFn()) },
		func() int { return len(a.snapshot.Get().PVs) },
	)

	ui.Watch(a.tables.pvs.sel.Get, func(sel, _ string) {
		if sel == "" {
			return
		}
		for _, pv := range a.snapshot.Peek().PVs {
			if pv.Name == sel {
				a.openInspectorState(inspectorState{
					APIVersion: "v1",
					Kind:       "PersistentVolume",
					Name:       pv.Name,
					RawJSON:    pv.RawJSON,
				})
				break
			}
		}
	})

	ui.Show(func() bool { return len(itemsFn()) > 0 }, func() {
		keyFn := func(pv kube.PVItem) string { return pv.Name }
		tb := ui.Table(itemsFn, keyFn, cols, func(pv kube.PVItem, col int) {
			switch col {
			case 0:
				cellText(pv.Name, s.FontWeight(s.Medium))
			case 1:
				statusCell(pv.Status)
			case 2:
				cellText(pv.Capacity, stMono)
			case 3:
				cellText(pv.AccessModes, stMono)
			case 4:
				cellText(pv.ReclaimPolicy, stMuted)
			case 5:
				cellText(pv.StorageClass, stMuted)
			case 6:
				cellText(pv.Claim, stMono)
			case 7:
				cellText(pv.Age, stMuted)
			}
		}).Label(a.t("sec.pvs")).RowLabel(func(pv kube.PVItem) string {
			return fmt.Sprintf("%s, %s, %s", pv.Name, pv.Status, pv.Capacity)
		}).RoundRows().Sort(a.tables.pvs.sort).Select(a.tables.pvs.sel).CellMenu(func(m *ui.Menu, pv kube.PVItem, _ int) {
			m.Item(a.t("common.editApply")).OnClick(func() { a.openEditYAMLForResource("v1", "PersistentVolume", "", pv.Name, pv.RawJSON) })
			m.Separator()
			a.copyNameMenuItem(m, "PersistentVolume", pv.Name)
			m.Item(a.t("common.copyYAML")).OnClick(func() { a.copyResourceYAML("v1", "PersistentVolume", "", pv.Name, pv.RawJSON) })
			m.Item(a.t("common.copyJSON")).OnClick(func() { a.copyResourceJSON("v1", "PersistentVolume", "", pv.Name, pv.RawJSON) })
			m.Separator()
			m.Item(a.t("common.delete")).Danger().OnClick(func() { a.confirmDeleteResourceWithVersion("v1", "PersistentVolume", "", pv.Name) })
		}).Style(s.Width(s.Fill), s.Grow(1))
		keepSelectedRowVisible(a, tb, itemsFn, keyFn, a.tables.pvs.sel)
	}, func() {
		a.emptyStateView(iconPVs, a.t("sec.pvs"), a.t("empty.pvs"), true, a.t("common.refresh"), a.Refresh)
	})
}

func (a *App) storageClassesView() {
	cols := []ui.TableColumn{
		{Title: a.t("col.name"), ID: "name", Width: 185, MinWidth: 115, Sortable: true},
		{Title: a.t("col.provisioner"), ID: "prov", Width: 0, MinWidth: 160, Sortable: true},
		{Title: a.t("col.reclaim"), ID: "reclaim", Width: 95, MinWidth: 72, Sortable: true},
		{Title: a.t("col.bindingMode"), ID: "binding", Width: 165, MinWidth: 110, Sortable: true},
		{Title: a.t("col.expand"), ID: "expand", Width: 75, MinWidth: 60, Align: s.Center, Sortable: true},
		{Title: a.t("col.default"), ID: "def", Width: 75, MinWidth: 60, Align: s.Center, Sortable: true},
		{Title: a.t("col.age"), ID: "age", Width: 65, MinWidth: 50, Align: s.End, Sortable: true},
	}

	itemsFn := memoViewItems(func() (resourceViewKey, func() []kube.StorageClassItem) {
		sn := a.snapshot.Get()
		idx := a.filterIndex(sn)
		ord := a.tables.storageClasses.sort.Get()
		return makeResourceViewKey(sn, sn.Gens.StorageClasses, idx, ord), func() []kube.StorageClassItem {
			out := make([]kube.StorageClassItem, 0, len(sn.StorageClasses))
			for _, sc := range sn.StorageClasses {
				if idx.matchStorageClass(sc) {
					out = append(out, sc)
				}
			}
			slices.SortFunc(out, func(x, y kube.StorageClassItem) int {
				var c int
				switch ord.Column {
				case "prov":
					c = cmp.Compare(x.Provisioner, y.Provisioner)
				case "reclaim":
					c = cmp.Compare(x.ReclaimPolicy, y.ReclaimPolicy)
				case "binding":
					c = cmp.Compare(x.VolumeBindingMode, y.VolumeBindingMode)
				case "expand":
					if x.AllowVolumeExpansion != y.AllowVolumeExpansion {
						if x.AllowVolumeExpansion {
							c = 1
						} else {
							c = -1
						}
					}
				case "def":
					if x.IsDefault != y.IsDefault {
						if x.IsDefault {
							c = 1
						} else {
							c = -1
						}
					}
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

	sectionHeader(sectionStorageClasses, a.t("sec.storageclasses"),
		func() int { return len(itemsFn()) },
		func() int { return len(a.snapshot.Get().StorageClasses) },
	)

	ui.Watch(a.tables.storageClasses.sel.Get, func(sel, _ string) {
		if sel == "" {
			return
		}
		for _, sc := range a.snapshot.Peek().StorageClasses {
			if sc.Name == sel {
				a.openInspectorState(inspectorState{
					APIVersion: "storage.k8s.io/v1",
					Kind:       "StorageClass",
					Name:       sc.Name,
					RawJSON:    sc.RawJSON,
				})
				break
			}
		}
	})

	ui.Show(func() bool { return len(itemsFn()) > 0 }, func() {
		keyFn := func(sc kube.StorageClassItem) string { return sc.Name }
		tb := ui.Table(itemsFn, keyFn, cols, func(sc kube.StorageClassItem, col int) {
			switch col {
			case 0:
				cellText(sc.Name, s.FontWeight(s.Medium))
			case 1:
				cellText(sc.Provisioner, stMono)
			case 2:
				cellText(sc.ReclaimPolicy, stMuted)
			case 3:
				cellText(sc.VolumeBindingMode, stMuted)
			case 4:
				if sc.AllowVolumeExpansion {
					cellText(a.t("common.yes"), stMono)
				} else {
					cellText(a.t("common.no"), stMuted)
				}
			case 5:
				if sc.IsDefault {
					statusPill(a.t("col.default"), s.Palette.Success)
				} else {
					cellText("-", stMuted)
				}
			case 6:
				cellText(sc.Age, stMuted)
			}
		}).Label(a.t("sec.storageclasses")).RowLabel(func(sc kube.StorageClassItem) string {
			return fmt.Sprintf("%s, %s", sc.Name, sc.Provisioner)
		}).RoundRows().Sort(a.tables.storageClasses.sort).Select(a.tables.storageClasses.sel).CellMenu(func(m *ui.Menu, sc kube.StorageClassItem, _ int) {
			m.Item(a.t("common.editApply")).OnClick(func() { a.openEditYAMLForResource("storage.k8s.io/v1", "StorageClass", "", sc.Name, sc.RawJSON) })
			m.Separator()
			a.copyNameMenuItem(m, "StorageClass", sc.Name)
			m.Item(a.t("common.copyYAML")).OnClick(func() { a.copyResourceYAML("storage.k8s.io/v1", "StorageClass", "", sc.Name, sc.RawJSON) })
			m.Item(a.t("common.copyJSON")).OnClick(func() { a.copyResourceJSON("storage.k8s.io/v1", "StorageClass", "", sc.Name, sc.RawJSON) })
			m.Separator()
			m.Item(a.t("common.delete")).Danger().OnClick(func() { a.confirmDeleteResourceWithVersion("storage.k8s.io/v1", "StorageClass", "", sc.Name) })
		}).Style(s.Width(s.Fill), s.Grow(1))
		keepSelectedRowVisible(a, tb, itemsFn, keyFn, a.tables.storageClasses.sel)
	}, func() {
		a.emptyStateView(iconStorageClasses, a.t("sec.storageclasses"), a.t("empty.storageclasses"), true, a.t("common.refresh"), a.Refresh)
	})
}
