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

func (a *App) servicesView() {
	cols := []ui.TableColumn{
		{Title: a.t("col.namespace"), ID: "ns", Width: 135, MinWidth: 85, Sortable: true},
		{Title: a.t("col.name"), ID: "name", Width: 190, MinWidth: 110, Sortable: true},
		{Title: a.t("col.type"), ID: "type", Width: 115, MinWidth: 85, Sortable: true},
		{Title: a.t("col.clusterIP"), ID: "cip", Width: 130, MinWidth: 95, Sortable: true},
		{Title: a.t("col.externalIP"), ID: "eip", Width: 140, MinWidth: 95, Sortable: true},
		{Title: a.t("col.ports"), ID: "ports", Width: 0, MinWidth: 120, Sortable: true},
		{Title: a.t("col.age"), ID: "age", Width: 70, MinWidth: 55, Align: s.End, Sortable: true},
	}

	itemsFn := memoViewItems(func() (resourceViewKey, func() []kube.ServiceItem) {
		sn := a.snapshot.Get()
		idx := a.filterIndex(sn)
		ord := a.tables.services.sort.Get()
		return makeResourceViewKey(sn, sn.Gens.Services, idx, ord), func() []kube.ServiceItem {
			out := make([]kube.ServiceItem, 0, len(sn.Services))
			for _, sv := range sn.Services {
				if idx.matchService(sv) {
					out = append(out, sv)
				}
			}
			slices.SortFunc(out, func(x, y kube.ServiceItem) int {
				var c int
				switch ord.Column {
				case "ns":
					c = cmp.Compare(x.Namespace, y.Namespace)
				case "type":
					c = cmp.Compare(x.Type, y.Type)
				case "cip":
					c = cmp.Compare(x.ClusterIP, y.ClusterIP)
				case "eip":
					c = cmp.Compare(x.ExternalIP, y.ExternalIP)
				case "ports":
					c = cmp.Compare(x.Ports, y.Ports)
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

	sectionHeader(sectionServices, a.t("sec.services"),
		func() int { return len(itemsFn()) },
		func() int { return len(a.snapshot.Get().Services) },
	)

	ui.Watch(a.tables.services.sel.Get, func(sel, _ string) {
		if sel == "" {
			return
		}
		selNS, selName, _ := strings.Cut(sel, "/")
		for _, sv := range a.snapshot.Peek().Services {
			if sv.Namespace == selNS && sv.Name == selName {
				a.openInspector("Service", sv.Namespace, sv.Name, sv.RawJSON, nil, 0)
				break
			}
		}
	})

	ui.Show(func() bool { return len(itemsFn()) > 0 }, func() {
		keyFn := func(sv kube.ServiceItem) string { return sv.Namespace + "/" + sv.Name }
		tb := ui.Table(itemsFn, keyFn, cols, func(sv kube.ServiceItem, col int) {
			switch col {
			case 0:
				cellText(sv.Namespace, stMuted)
			case 1:
				cellText(sv.Name, s.FontWeight(s.Medium))
			case 2:
				cellText(sv.Type, stMuted)
			case 3:
				cellText(sv.ClusterIP, stMono)
			case 4:
				cellText(sv.ExternalIP, stMono)
			case 5:
				cellText(sv.Ports, stMono)
			case 6:
				cellText(sv.Age, stMuted)
			}
		}).Label(a.t("sec.services")).RowLabel(func(sv kube.ServiceItem) string {
			return fmt.Sprintf("%s/%s, %s, %s", sv.Namespace, sv.Name, sv.Type, sv.Ports)
		}).RoundRows().Sort(a.tables.services.sort).Select(a.tables.services.sel).OnActivate(func(sv kube.ServiceItem) {
			a.drillDownFilter("service", sv.Namespace, sv.Name, sectionPods)
		}).CellMenu(func(m *ui.Menu, sv kube.ServiceItem, _ int) {
			m.Item(a.t("menu.showBackendPods")).OnClick(func() {
				a.drillDownFilter("service", sv.Namespace, sv.Name, sectionPods)
			})
			m.Separator()
			m.Item(a.t("menu.portForward")).OnClick(func() {
				a.openPortForwardModalWithPorts("Service", sv.Namespace, sv.Name, sv.TargetPorts())
			})
			m.Item(a.t("common.editApply")).OnClick(func() { a.openEditYAMLForResource("", "Service", sv.Namespace, sv.Name, sv.RawJSON) })
			m.Separator()
			m.Item(a.t("menu.copySvcName")).OnClick(func() { a.copyText(sv.Name, "Service") })
			m.Item(a.t("common.copyJSON")).OnClick(func() { a.copyResourceJSON("", "Service", sv.Namespace, sv.Name, sv.RawJSON) })
			m.Item(a.t("menu.deleteSvc")).Danger().OnClick(func() {
				a.confirmDeleteResource("Service", sv.Namespace, sv.Name)
			})
		}).Style(s.Width(s.Fill), s.Grow(1))
		keepSelectedRowVisible(a, tb, itemsFn, keyFn, a.tables.services.sel)
	}, func() {
		a.emptyStateView(iconServices, a.t("sec.services"), a.t("empty.services"), false, "", nil)
	})
}

func (a *App) ingressesView() {
	cols := []ui.TableColumn{
		{Title: a.t("col.namespace"), ID: "ns", Width: 135, MinWidth: 85, Sortable: true},
		{Title: a.t("col.name"), ID: "name", Width: 185, MinWidth: 110, Sortable: true},
		{Title: a.t("col.class"), ID: "class", Width: 115, MinWidth: 80, Sortable: true},
		{Title: a.t("col.hosts"), ID: "hosts", Width: 0, MinWidth: 150, Sortable: true},
		{Title: a.t("col.address"), ID: "addr", Width: 150, MinWidth: 95, Sortable: true},
		{Title: a.t("col.ports"), ID: "ports", Width: 90, MinWidth: 65, Sortable: true},
		{Title: a.t("col.age"), ID: "age", Width: 70, MinWidth: 55, Align: s.End, Sortable: true},
	}

	itemsFn := memoViewItems(func() (resourceViewKey, func() []kube.IngressItem) {
		sn := a.snapshot.Get()
		idx := a.filterIndex(sn)
		ord := a.tables.ingresses.sort.Get()
		return makeResourceViewKey(sn, sn.Gens.Ingresses, idx, ord), func() []kube.IngressItem {
			out := make([]kube.IngressItem, 0, len(sn.Ingresses))
			for _, ing := range sn.Ingresses {
				if idx.matchIngress(ing) {
					out = append(out, ing)
				}
			}
			slices.SortFunc(out, func(x, y kube.IngressItem) int {
				var c int
				switch ord.Column {
				case "ns":
					c = cmp.Compare(x.Namespace, y.Namespace)
				case "class":
					c = cmp.Compare(x.Class, y.Class)
				case "hosts":
					c = cmp.Compare(x.Hosts, y.Hosts)
				case "addr":
					c = cmp.Compare(x.Address, y.Address)
				case "ports":
					c = cmp.Compare(x.Ports, y.Ports)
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

	sectionHeader(sectionIngresses, a.t("sec.ingresses"),
		func() int { return len(itemsFn()) },
		func() int { return len(a.snapshot.Get().Ingresses) },
	)

	ui.Watch(a.tables.ingresses.sel.Get, func(sel, _ string) {
		if sel == "" {
			return
		}
		selNS, selName, _ := strings.Cut(sel, "/")
		for _, ing := range a.snapshot.Peek().Ingresses {
			if ing.Namespace == selNS && ing.Name == selName {
				a.openInspector("Ingress", ing.Namespace, ing.Name, ing.RawJSON, nil, 0)
				break
			}
		}
	})

	ui.Show(func() bool { return len(itemsFn()) > 0 }, func() {
		keyFn := func(ing kube.IngressItem) string { return ing.Namespace + "/" + ing.Name }
		tb := ui.Table(itemsFn, keyFn, cols, func(ing kube.IngressItem, col int) {
			switch col {
			case 0:
				cellText(ing.Namespace, stMuted)
			case 1:
				cellText(ing.Name, s.FontWeight(s.Medium))
			case 2:
				cellText(ing.Class, stMuted)
			case 3:
				cellText(ing.Hosts, stMono)
			case 4:
				cellText(ing.Address, stMono)
			case 5:
				cellText(ing.Ports, stMono)
			case 6:
				cellText(ing.Age, stMuted)
			}
		}).Label(a.t("sec.ingresses")).RowLabel(func(ing kube.IngressItem) string {
			return fmt.Sprintf("%s/%s, %s", ing.Namespace, ing.Name, ing.Hosts)
		}).RoundRows().Sort(a.tables.ingresses.sort).Select(a.tables.ingresses.sel).OnActivate(func(ing kube.IngressItem) {
			a.drillDownFilter("ingress", ing.Namespace, ing.Name, sectionServices)
		}).CellMenu(func(m *ui.Menu, ing kube.IngressItem, _ int) {
			m.Item(a.t("menu.showBackendSvcs")).OnClick(func() {
				a.drillDownFilter("ingress", ing.Namespace, ing.Name, sectionServices)
			})
			m.Separator()
			m.Item(a.t("common.editApply")).OnClick(func() { a.openEditYAMLForResource("", "Ingress", ing.Namespace, ing.Name, ing.RawJSON) })
			m.Separator()
			m.Item(a.t("menu.copyHosts")).OnClick(func() { a.copyText(ing.Hosts, "Hosts") })
			m.Item(a.t("common.copyJSON")).OnClick(func() { a.copyResourceJSON("", "Ingress", ing.Namespace, ing.Name, ing.RawJSON) })
			m.Item(a.t("menu.deleteIng")).Danger().OnClick(func() {
				a.confirmDeleteResource("Ingress", ing.Namespace, ing.Name)
			})
		}).Style(s.Width(s.Fill), s.Grow(1))
		keepSelectedRowVisible(a, tb, itemsFn, keyFn, a.tables.ingresses.sel)
	}, func() {
		a.emptyStateView(iconIngresses, a.t("sec.ingresses"), a.t("empty.ingresses"), false, "", nil)
	})
}

func (a *App) activeNamespaceOrDefault() string {
	ns := a.namespace.Peek()
	if isAllNamespaces(ns) {
		return "default"
	}
	return ns
}

func (a *App) gatewaysView() {
	gwCols := []ui.TableColumn{
		{Title: a.t("col.namespace"), ID: "ns", Width: 130, MinWidth: 85, Sortable: true},
		{Title: a.t("col.name"), ID: "name", Width: 175, MinWidth: 110, Sortable: true},
		{Title: a.t("col.class"), ID: "class", Width: 125, MinWidth: 80, Sortable: true},
		{Title: a.t("col.listeners"), ID: "listeners", Width: 0, MinWidth: 150, Sortable: true},
		{Title: a.t("col.addresses"), ID: "addr", Width: 145, MinWidth: 95, Sortable: true},
		{Title: a.t("col.routes"), ID: "routes", Width: 72, MinWidth: 55, Align: s.End, Sortable: true},
		{Title: a.t("col.status"), ID: "status", Width: 125, MinWidth: 90, Sortable: true},
		{Title: a.t("col.age"), ID: "age", Width: 70, MinWidth: 55, Align: s.End, Sortable: true},
	}

	routeCols := []ui.TableColumn{
		{Title: a.t("col.namespace"), ID: "ns", Width: 125, MinWidth: 80, Sortable: true},
		{Title: a.t("col.name"), ID: "name", Width: 170, MinWidth: 105, Sortable: true},
		{Title: a.t("col.type"), ID: "kind", Width: 100, MinWidth: 80, Sortable: true},
		{Title: a.t("col.gateways"), ID: "parents", Width: 150, MinWidth: 95, Sortable: true},
		{Title: a.t("col.hostnames"), ID: "hosts", Width: 0, MinWidth: 135, Sortable: true},
		{Title: a.t("col.backends"), ID: "backends", Width: 165, MinWidth: 105, Sortable: true},
		{Title: a.t("col.status"), ID: "status", Width: 125, MinWidth: 90, Sortable: true},
		{Title: a.t("col.age"), ID: "age", Width: 70, MinWidth: 55, Align: s.End, Sortable: true},
	}

	classCols := []ui.TableColumn{
		{Title: a.t("col.name"), ID: "name", Width: 185, MinWidth: 110, Sortable: true},
		{Title: a.t("col.controller"), ID: "controller", Width: 0, MinWidth: 180, Sortable: true},
		{Title: a.t("col.description"), ID: "desc", Width: 230, MinWidth: 120, Sortable: true},
		{Title: a.t("col.status"), ID: "status", Width: 125, MinWidth: 90, Sortable: true},
		{Title: a.t("col.age"), ID: "age", Width: 70, MinWidth: 55, Align: s.End, Sortable: true},
	}

	gwItemsFn := memoViewItems(func() (resourceViewKey, func() []kube.GatewayItem) {
		sn := a.snapshot.Get()
		idx := a.filterIndex(sn)
		ord := a.tables.gateways.sort.Get()
		return makeResourceViewKey(sn, sn.Gens.Gateways, idx, ord), func() []kube.GatewayItem {
			out := make([]kube.GatewayItem, 0, len(sn.Gateways))
			for _, gw := range sn.Gateways {
				if idx.matchGateway(gw) {
					out = append(out, gw)
				}
			}
			slices.SortFunc(out, func(x, y kube.GatewayItem) int {
				var c int
				switch ord.Column {
				case "ns":
					c = cmp.Compare(x.Namespace, y.Namespace)
				case "class":
					c = cmp.Compare(x.Class, y.Class)
				case "listeners":
					c = cmp.Compare(x.Listeners, y.Listeners)
				case "addr":
					c = cmp.Compare(x.Addresses, y.Addresses)
				case "routes":
					c = cmp.Compare(x.AttachedRoutes, y.AttachedRoutes)
				case "status":
					c = cmp.Compare(x.Status, y.Status)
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

	type gwRouteKey struct {
		base resourceViewKey
		kind string
	}
	routeItemsFn := memoViewItems(func() (gwRouteKey, func() []kube.GatewayRouteItem) {
		sn := a.snapshot.Get()
		idx := a.filterIndex(sn)
		selKind := a.gwRouteKind.Get()
		ord := a.tables.gwRoutes.sort.Get()
		k := gwRouteKey{
			base: makeResourceViewKey(sn, sn.Gens.GatewayRoutes, idx, ord),
			kind: selKind,
		}
		return k, func() []kube.GatewayRouteItem {
			out := make([]kube.GatewayRouteItem, 0, len(sn.GatewayRoutes))
			for _, rt := range sn.GatewayRoutes {
				if !isAllRouteTypes(selKind) && rt.Kind != selKind {
					continue
				}
				if idx.matchGatewayRoute(rt) {
					out = append(out, rt)
				}
			}
			slices.SortFunc(out, func(x, y kube.GatewayRouteItem) int {
				var c int
				switch ord.Column {
				case "ns":
					c = cmp.Compare(x.Namespace, y.Namespace)
				case "kind":
					c = cmp.Compare(x.Kind, y.Kind)
				case "parents":
					c = cmp.Compare(x.ParentRefs, y.ParentRefs)
				case "hosts":
					c = cmp.Compare(x.Hostnames, y.Hostnames)
				case "backends":
					c = cmp.Compare(x.Backends, y.Backends)
				case "status":
					c = cmp.Compare(x.Status, y.Status)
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

	classItemsFn := memoViewItems(func() (resourceViewKey, func() []kube.GatewayClassItem) {
		sn := a.snapshot.Get()
		idx := a.filterIndex(sn)
		ord := a.tables.gwClasses.sort.Get()
		return makeResourceViewKey(sn, sn.Gens.GatewayClasses, idx, ord), func() []kube.GatewayClassItem {
			out := make([]kube.GatewayClassItem, 0, len(sn.GatewayClasses))
			for _, gc := range sn.GatewayClasses {
				if idx.matchGatewayClass(gc) {
					out = append(out, gc)
				}
			}
			slices.SortFunc(out, func(x, y kube.GatewayClassItem) int {
				var c int
				switch ord.Column {
				case "controller":
					c = cmp.Compare(x.Controller, y.Controller)
				case "desc":
					c = cmp.Compare(x.Description, y.Description)
				case "status":
					c = cmp.Compare(x.Status, y.Status)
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

	hasGatewayAPI := func() bool {
		sn := a.snapshot.Get()
		return sn.GatewayAPIInstalled || len(sn.Gateways) > 0 || len(sn.GatewayRoutes) > 0 || len(sn.GatewayClasses) > 0
	}

	sectionHeader(sectionGateways, a.t("sec.gateways"),
		func() int {
			switch a.gwTab.Get() {
			case 1:
				return len(routeItemsFn())
			case 2:
				return len(classItemsFn())
			default:
				return len(gwItemsFn())
			}
		},
		func() int {
			sn := a.snapshot.Get()
			switch a.gwTab.Get() {
			case 1:
				return len(sn.GatewayRoutes)
			case 2:
				return len(sn.GatewayClasses)
			default:
				return len(sn.Gateways)
			}
		},
		func() {
			ui.Show(func() bool { return a.gwTab.Get() == 1 }, func() {
				ui.Select(a.gwRouteKind, func() []string {
					return []string{a.t("gw.routes.all"), "HTTPRoute", "GRPCRoute", "TLSRoute", "TCPRoute", "UDPRoute"}
				}).Label(a.t("gw.routes.filterTip")).Style(s.Width(148)).Tooltip(a.t("gw.routes.filterTip"))
			})
			ui.Segmented(a.gwTab, a.t("gw.tab.gateways"), a.t("gw.tab.routes"), a.t("gw.tab.classes")).
				Label(a.t("a11y.gatewayView"))
		},
	)

	ui.Watch(a.gwTab.Get, func(cur, prev int) {
		if cur != prev {
			a.closeInspector()
			a.clearTableSelections()
		}
	})

	ui.Watch(a.tables.gateways.sel.Get, func(sel, _ string) {
		if sel == "" {
			return
		}
		selNS, selName, _ := strings.Cut(sel, "/")
		for _, gw := range a.snapshot.Peek().Gateways {
			if gw.Namespace == selNS && gw.Name == selName {
				a.openInspectorState(inspectorState{
					Kind:       "Gateway",
					APIVersion: gw.APIVersion,
					Namespace:  gw.Namespace,
					Name:       gw.Name,
					RawJSON:    gw.RawJSON,
				})
				break
			}
		}
	})

	ui.Watch(a.tables.gwRoutes.sel.Get, func(sel, _ string) {
		if sel == "" {
			return
		}
		for _, rt := range a.snapshot.Peek().GatewayRoutes {
			if rt.Key == sel {
				a.openInspectorState(inspectorState{
					Kind:       rt.Kind,
					APIVersion: rt.APIVersion,
					Namespace:  rt.Namespace,
					Name:       rt.Name,
					RawJSON:    rt.RawJSON,
				})
				break
			}
		}
	})

	ui.Watch(a.tables.gwClasses.sel.Get, func(sel, _ string) {
		if sel == "" {
			return
		}
		for _, gc := range a.snapshot.Peek().GatewayClasses {
			if gc.Name == sel {
				a.openInspectorState(inspectorState{
					Kind:       "GatewayClass",
					APIVersion: gc.APIVersion,
					Name:       gc.Name,
					RawJSON:    gc.RawJSON,
				})
				break
			}
		}
	})

	createGatewayYAML := func() {
		ns := a.activeNamespaceOrDefault()
		cls := "example-class"
		if classes := a.snapshot.Peek().GatewayClasses; len(classes) > 0 {
			cls = classes[0].Name
		}
		a.openNewYAMLModal(fmt.Sprintf(
			"apiVersion: gateway.networking.k8s.io/v1\nkind: Gateway\nmetadata:\n  name: example-gateway\n  namespace: %s\nspec:\n  gatewayClassName: %s\n  listeners:\n    - name: http\n      protocol: HTTP\n      port: 80\n",
			ns, cls,
		))
	}

	createHTTPRouteYAML := func() {
		ns := a.activeNamespaceOrDefault()
		gwName := "example-gateway"
		if gws := a.snapshot.Peek().Gateways; len(gws) > 0 {
			gwName = gws[0].Name
		}
		a.openNewYAMLModal(fmt.Sprintf(
			"apiVersion: gateway.networking.k8s.io/v1\nkind: HTTPRoute\nmetadata:\n  name: example-route\n  namespace: %s\nspec:\n  parentRefs:\n    - name: %s\n  hostnames:\n    - app.example.com\n  rules:\n    - matches:\n        - path:\n            type: PathPrefix\n            value: /\n      backendRefs:\n        - name: example-service\n          port: 80\n",
			ns, gwName,
		))
	}

	createGatewayClassYAML := func() {
		a.openNewYAMLModal("apiVersion: gateway.networking.k8s.io/v1\nkind: GatewayClass\nmetadata:\n  name: example-class\nspec:\n  controllerName: example.com/gateway-controller\n")
	}

	ui.Show(hasGatewayAPI, func() {
		// Tab 0: Gateways
		ui.Show(func() bool { return a.gwTab.Get() == 0 }, func() {
			ui.Show(func() bool { return len(gwItemsFn()) > 0 }, func() {
				keyFn := func(gw kube.GatewayItem) string { return gw.Namespace + "/" + gw.Name }
				tb := ui.Table(gwItemsFn, keyFn, gwCols, func(gw kube.GatewayItem, col int) {
					switch col {
					case 0:
						cellText(gw.Namespace, stMuted)
					case 1:
						cellText(gw.Name, s.FontWeight(s.Medium))
					case 2:
						cellText(gw.Class, stMuted)
					case 3:
						cellText(gw.Listeners, stMono)
					case 4:
						cellText(gw.Addresses, stMono)
					case 5:
						cellText(fmt.Sprintf("%d", gw.AttachedRoutes), stMono)
					case 6:
						statusCell(gw.Status)
					case 7:
						cellText(gw.Age, stMuted)
					}
				}).Label(a.t("sec.gateways")).RowLabel(func(gw kube.GatewayItem) string {
					return fmt.Sprintf("%s/%s, %s, %s", gw.Namespace, gw.Name, gw.Status, gw.Class)
				}).RoundRows().Sort(a.tables.gateways.sort).Select(a.tables.gateways.sel).OnActivate(func(gw kube.GatewayItem) {
					a.viewGatewayRoutes(gw.Name)
				}).CellMenu(func(m *ui.Menu, gw kube.GatewayItem, _ int) {
					m.Item(a.t("menu.viewRoutes")).OnClick(func() { a.viewGatewayRoutes(gw.Name) })
					m.Item(a.t("common.editApply")).OnClick(func() { a.openEditYAMLForResource(gw.APIVersion, "Gateway", gw.Namespace, gw.Name, gw.RawJSON) })
					m.Separator()
					m.Item(a.t("menu.copyAddresses")).
						Disabled(gw.Addresses == "" || gw.Addresses == "<pending>").
						OnClick(func() { a.copyText(gw.Addresses, "Addresses") })
					m.Item(a.t("menu.copyGatewayName")).OnClick(func() { a.copyText(gw.Name, "Gateway") })
					m.Item(a.t("common.copyJSON")).OnClick(func() { a.copyResourceJSON(gw.APIVersion, "Gateway", gw.Namespace, gw.Name, gw.RawJSON) })
					m.Item(a.t("menu.deleteGateway")).Danger().OnClick(func() {
						a.confirmDeleteResourceWithVersion(gw.APIVersion, "Gateway", gw.Namespace, gw.Name)
					})
				}).Style(s.Width(s.Fill), s.Grow(1))
				keepSelectedRowVisible(a, tb, gwItemsFn, keyFn, a.tables.gateways.sel)
			}, func() {
				a.emptyStateView(iconGateways, a.t("sec.gateways"), a.t("empty.gateways"), false, a.t("btn.createGateway"), createGatewayYAML)
			})
		})

		// Tab 1: Gateway Routes (HTTPRoute, GRPCRoute, TLSRoute, TCPRoute, UDPRoute)
		ui.Show(func() bool { return a.gwTab.Get() == 1 }, func() {
			ui.Show(func() bool { return len(routeItemsFn()) > 0 }, func() {
				keyFn := func(rt kube.GatewayRouteItem) string { return rt.Key }
				tb := ui.Table(routeItemsFn, keyFn, routeCols, func(rt kube.GatewayRouteItem, col int) {
					switch col {
					case 0:
						cellText(rt.Namespace, stMuted)
					case 1:
						cellText(rt.Name, s.FontWeight(s.Medium))
					case 2:
						cellText(rt.Kind, stMono, stMuted)
					case 3:
						cellText(rt.ParentRefs, stMono)
					case 4:
						cellText(rt.Hostnames, stMono)
					case 5:
						cellText(rt.Backends, stMono)
					case 6:
						statusCell(rt.Status)
					case 7:
						cellText(rt.Age, stMuted)
					}
				}).Label(a.t("sec.gatewayRoutes")).RowLabel(func(rt kube.GatewayRouteItem) string {
					return fmt.Sprintf("%s %s/%s, %s", rt.Kind, rt.Namespace, rt.Name, rt.Status)
				}).RoundRows().Sort(a.tables.gwRoutes.sort).Select(a.tables.gwRoutes.sel).CellMenu(func(m *ui.Menu, rt kube.GatewayRouteItem, _ int) {
					m.Item(a.t("common.editApply")).OnClick(func() { a.openEditYAMLForResource(rt.APIVersion, rt.Kind, rt.Namespace, rt.Name, rt.RawJSON) })
					m.Separator()
					m.Item(a.t("menu.copyHostnames")).
						Disabled(rt.Hostnames == "" || rt.Hostnames == "-").
						OnClick(func() { a.copyText(rt.Hostnames, "Hostnames") })
					m.Item(a.t("menu.copyRouteName")).OnClick(func() { a.copyText(rt.Name, rt.Kind) })
					m.Item(a.t("common.copyJSON")).OnClick(func() { a.copyResourceJSON(rt.APIVersion, rt.Kind, rt.Namespace, rt.Name, rt.RawJSON) })
					m.Item(a.tf("menu.deleteKind", rt.Kind)).Danger().OnClick(func() {
						a.confirmDeleteResourceWithVersion(rt.APIVersion, rt.Kind, rt.Namespace, rt.Name)
					})
				}).Style(s.Width(s.Fill), s.Grow(1))
				keepSelectedRowVisible(a, tb, routeItemsFn, keyFn, a.tables.gwRoutes.sel)
			}, func() {
				ui.Show(func() bool {
					return !isAllRouteTypes(a.gwRouteKind.Get()) && !a.hasActiveFilter(false) && len(a.snapshot.Get().GatewayRoutes) > 0
				}, func() {
					a.emptyStateView(iconGateways, a.t("sec.gatewayRoutes"), a.t("empty.filterHint"), false, a.t("gw.routes.all"), func() {
						a.gwRouteKind.Set(a.t("gw.routes.all"))
					})
				}, func() {
					a.emptyStateView(iconGateways, a.t("sec.gatewayRoutes"), a.t("empty.gatewayRoutes"), false, a.t("btn.createHTTPRoute"), createHTTPRouteYAML)
				})
			})
		})

		// Tab 2: GatewayClasses (cluster-scoped)
		ui.Show(func() bool { return a.gwTab.Get() == 2 }, func() {
			ui.Show(func() bool { return len(classItemsFn()) > 0 }, func() {
				keyFn := func(gc kube.GatewayClassItem) string { return gc.Name }
				tb := ui.Table(classItemsFn, keyFn, classCols, func(gc kube.GatewayClassItem, col int) {
					switch col {
					case 0:
						cellText(gc.Name, s.FontWeight(s.Medium))
					case 1:
						cellText(gc.Controller, stMono)
					case 2:
						cellText(gc.Description, stMuted)
					case 3:
						statusCell(gc.Status)
					case 4:
						cellText(gc.Age, stMuted)
					}
				}).Label(a.t("sec.gatewayClasses")).RowLabel(func(gc kube.GatewayClassItem) string {
					return fmt.Sprintf("%s, %s, %s", gc.Name, gc.Status, gc.Controller)
				}).RoundRows().Sort(a.tables.gwClasses.sort).Select(a.tables.gwClasses.sel).OnActivate(func(gc kube.GatewayClassItem) {
					a.drillDownGatewayClass(gc.Name)
				}).CellMenu(func(m *ui.Menu, gc kube.GatewayClassItem, _ int) {
					m.Item(a.t("menu.showGateways")).OnClick(func() {
						a.drillDownGatewayClass(gc.Name)
					})
					m.Separator()
					m.Item(a.t("common.editApply")).OnClick(func() { a.openEditYAMLForResource(gc.APIVersion, "GatewayClass", "", gc.Name, gc.RawJSON) })
					m.Separator()
					m.Item(a.t("menu.copyController")).OnClick(func() { a.copyText(gc.Controller, "Controller") })
					m.Item(a.t("common.copyJSON")).OnClick(func() { a.copyResourceJSON(gc.APIVersion, "GatewayClass", "", gc.Name, gc.RawJSON) })
					m.Item(a.t("menu.deleteGatewayClass")).Danger().OnClick(func() {
						a.confirmDeleteResourceWithVersion(gc.APIVersion, "GatewayClass", "", gc.Name)
					})
				}).Style(s.Width(s.Fill), s.Grow(1))
				keepSelectedRowVisible(a, tb, classItemsFn, keyFn, a.tables.gwClasses.sel)
			}, func() {
				a.emptyStateView(iconGateways, a.t("sec.gatewayClasses"), a.t("empty.gatewayClasses"), true, a.t("btn.createGatewayClass"), createGatewayClassYAML)
			})
		})
	}, func() {
		ui.Column().Style(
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
			ui.Show(func() bool { return a.snapshot.Get().Syncing }, func() {
				ui.Column().Role(ui.RoleStatus).Busy(true).Style(s.Align(s.Center), s.Gap(10)).Children(func() {
					ui.Spinner().Label(a.tf("loading.resource", a.t("sec.gateways"))).Style(s.Size(22, 22))
					ui.Text(a.tf("loading.resource", a.t("sec.gateways"))).Style(s.FontSize(14), s.FontWeight(s.Semibold))
					ui.Text(func() string {
						sn := a.snapshot.Get()
						if sn.SyncTotal > 0 {
							return a.tf("loading.syncProgress", sn.SyncDone, sn.SyncTotal)
						}
						return a.t("loading.fetchingResources")
					}).Style(stMuted)
				})
			}, func() {
				ui.Box().AccessHidden(true).Style(s.Size(44, 44), s.Radius(22), s.Background(s.Palette.SurfaceHover), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
					ui.Icon(iconGateways).Style(s.Size(20, 20), s.TextColor(s.Palette.TextMuted))
				})
				ui.Text(a.t("empty.gwNotInstalledTitle")).Role(ui.RoleHeading).Level(2).Style(s.FontSize(15), s.FontWeight(s.Semibold))
				ui.Text(a.t("empty.gwNotInstalledSub")).Style(stMuted)
			})
		})
	})
}

func (a *App) portForwardsView() {
	cols := []ui.TableColumn{
		{Title: a.t("col.localAddr"), ID: "local", Width: 155, MinWidth: 110, Sortable: true},
		{Title: a.t("col.remotePort"), ID: "remote", Width: 100, MinWidth: 75, Align: s.End, Sortable: true},
		{Title: a.t("col.namespace"), ID: "ns", Width: 135, MinWidth: 85, Sortable: true},
		{Title: a.t("col.target"), ID: "target", Width: 260, MinWidth: 150, Sortable: true},
		{Title: a.t("col.status"), ID: "status", Width: 120, MinWidth: 90, Sortable: true},
		{Title: a.t("col.urlDetails"), ID: "info", Width: 0, MinWidth: 160, Sortable: true},
	}

	type pfViewKey struct {
		pfs  *[]kube.PortForwardItem
		snap *kube.ClusterSnapshot
		ns   string
		raw  string
		ord  ui.SortOrder
	}
	itemsFn := memoViewItems(func() (pfViewKey, func() []kube.PortForwardItem) {
		sn := a.snapshot.Get()
		idx := a.filterIndex(sn)
		pfsPtr := a.pf.items.Get()
		ord := a.tables.portForwards.sort.Get()
		var keySnap *kube.ClusterSnapshot
		if idx.q.HasScope() {
			keySnap = sn
		}
		k := pfViewKey{pfs: pfsPtr, snap: keySnap, ns: idx.ns, raw: idx.raw, ord: ord}
		return k, func() []kube.PortForwardItem {
			pfs := *pfsPtr
			out := make([]kube.PortForwardItem, 0, len(pfs))
			for _, pf := range pfs {
				if idx.matchPortForward(pf) {
					out = append(out, pf)
				}
			}
			slices.SortFunc(out, func(x, y kube.PortForwardItem) int {
				var c int
				switch ord.Column {
				case "local":
					c = cmp.Compare(x.LocalPort, y.LocalPort)
				case "remote":
					c = cmp.Compare(x.RemotePort, y.RemotePort)
				case "ns":
					c = cmp.Compare(x.Namespace, y.Namespace)
				case "target":
					c = cmp.Compare(x.TargetDisplay(), y.TargetDisplay())
				case "status":
					c = cmp.Compare(x.Status, y.Status)
				default:
					c = x.StartedAt.Compare(y.StartedAt)
				}
				return applySortDir(c, ord.Descending)
			})
			return out
		}
	})

	sectionHeader(sectionPortForwards, a.t("sec.portForwards"),
		func() int { return len(itemsFn()) },
		func() int { return len(*a.pf.items.Get()) },
		func() {
			ui.Button(a.t("btn.openSelectedBrowser")).
				Disabled(func() bool {
					sel := a.tables.portForwards.sel.Get()
					for _, pf := range *a.pf.items.Get() {
						if pf.ID == sel && pf.Status == "Active" && pf.LocalPort > 0 {
							return false
						}
					}
					return true
				}).
				OnClick(func() {
					sel := a.tables.portForwards.sel.Peek()
					for _, pf := range *a.pf.items.Peek() {
						if pf.ID == sel && pf.LocalURL() != "" && a.uiCtx != nil {
							a.uiCtx.OpenURL(pf.LocalURL())
							break
						}
					}
				})
			ui.Button(a.t("btn.stopSelected")).
				Disabled(func() bool { return a.tables.portForwards.sel.Get() == "" }).
				OnClick(func() {
					sel := a.tables.portForwards.sel.Peek()
					if sel != "" && a.pf.manager != nil {
						a.pf.stop(sel)
						a.tables.portForwards.sel.Set("")
					}
				})
			ui.Button(a.t("btn.stopAll")).
				Disabled(func() bool { return len(*a.pf.items.Get()) == 0 }).
				OnClick(func() {
					if a.pf.manager != nil {
						a.pf.stopAll()
						a.tables.portForwards.sel.Set("")
						a.toast(a.t("toast.stoppedAllPF"))
					}
				})
			ui.PrimaryButton(a.t("btn.newPortForward")).OnClick(func() {
				a.openPortForwardModal("Service", "", "", "")
			})
		},
	)

	ui.Show(func() bool { return len(itemsFn()) > 0 }, func() {
		keyFn := func(pf kube.PortForwardItem) string { return pf.ID }
		tb := ui.Table(itemsFn, keyFn, cols, func(pf kube.PortForwardItem, col int) {
			switch col {
			case 0:
				cellText(pf.LocalAddress(), stMono, s.FontWeight(s.Semibold))
			case 1:
				cellText(fmt.Sprintf("%d", pf.RemotePort), stMono)
			case 2:
				cellText(pf.Namespace, stMuted)
			case 3:
				cellText(pf.TargetDisplay(), s.FontWeight(s.Medium))
			case 4:
				colr := s.Palette.Warning
				if pf.Status == "Active" {
					colr = s.Palette.Success
				} else if pf.Status == "Error" {
					colr = s.Palette.Danger
				}
				statusPill(pf.Status, colr)
			case 5:
				if pf.ErrorMsg != "" {
					cellText(pf.ErrorMsg, s.TextColor(s.Palette.Danger), s.FontSize(12))
				} else {
					cellText(pf.LocalURL(), stMono, stMuted)
				}
			}
		}).Label(a.t("sec.portForwards")).RowLabel(func(pf kube.PortForwardItem) string {
			return fmt.Sprintf("127.0.0.1:%d to %s %s/%s:%d, %s", pf.LocalPort, pf.TargetKind, pf.Namespace, pf.TargetName, pf.RemotePort, pf.Status)
		}).RoundRows().Sort(a.tables.portForwards.sort).Select(a.tables.portForwards.sel).OnActivate(func(pf kube.PortForwardItem) {
			if pf.Status == "Active" && pf.LocalURL() != "" && a.uiCtx != nil {
				a.uiCtx.OpenURL(pf.LocalURL())
			}
		}).CellMenu(func(m *ui.Menu, pf kube.PortForwardItem, _ int) {
			m.Item(a.tf("menu.openInBrowser", pf.LocalURL())).
				Disabled(pf.Status != "Active" || pf.LocalPort <= 0).
				OnClick(func() {
					if a.uiCtx != nil && pf.LocalURL() != "" {
						a.uiCtx.OpenURL(pf.LocalURL())
					}
				})
			m.Item(a.t("menu.copyLocalURL")).
				Disabled(pf.LocalPort <= 0).
				OnClick(func() { a.copyText(pf.LocalURL(), "URL") })
			m.Separator()
			m.Item(a.t("menu.stopPF")).Danger().OnClick(func() {
				a.pf.stop(pf.ID)
			})
		}).Style(s.Width(s.Fill), s.Grow(1))
		keepSelectedRowVisible(a, tb, itemsFn, keyFn, a.tables.portForwards.sel)
	}, func() {
		a.emptyStateView(iconPortForwards, a.t("nav.portForwards"),
			a.t("empty.portForwards"),
			false, a.t("btn.newPortForward"), func() {
				a.openPortForwardModal("Service", "", "", "")
			})
	})
}

func (a *App) pvcsView() {
	cols := []ui.TableColumn{
		{Title: a.t("col.namespace"), ID: "ns", Width: 135, MinWidth: 85, Sortable: true},
		{Title: a.t("col.name"), ID: "name", Width: 200, MinWidth: 120, Sortable: true},
		{Title: a.t("col.status"), ID: "status", Width: 115, MinWidth: 85, Sortable: true},
		{Title: a.t("col.capacity"), ID: "cap", Width: 95, MinWidth: 70, Align: s.End, Sortable: true},
		{Title: a.t("col.accessModes"), ID: "modes", Width: 110, MinWidth: 80, Sortable: true},
		{Title: a.t("col.storageClass"), ID: "sc", Width: 145, MinWidth: 95, Sortable: true},
		{Title: a.t("col.volume"), ID: "vol", Width: 0, MinWidth: 130, Sortable: true},
		{Title: a.t("col.age"), ID: "age", Width: 70, MinWidth: 55, Align: s.End, Sortable: true},
	}

	itemsFn := memoViewItems(func() (resourceViewKey, func() []kube.PVCItem) {
		sn := a.snapshot.Get()
		idx := a.filterIndex(sn)
		ord := a.tables.pvcs.sort.Get()
		return makeResourceViewKey(sn, sn.Gens.PVCs, idx, ord), func() []kube.PVCItem {
			out := make([]kube.PVCItem, 0, len(sn.PVCs))
			for _, pvc := range sn.PVCs {
				if idx.matchPVC(pvc) {
					out = append(out, pvc)
				}
			}
			slices.SortFunc(out, func(x, y kube.PVCItem) int {
				var c int
				switch ord.Column {
				case "ns":
					c = cmp.Compare(x.Namespace, y.Namespace)
				case "status":
					c = cmp.Compare(x.Status, y.Status)
				case "cap":
					c = cmp.Compare(x.Capacity, y.Capacity)
				case "modes":
					c = cmp.Compare(x.AccessModes, y.AccessModes)
				case "sc":
					c = cmp.Compare(x.StorageClass, y.StorageClass)
				case "vol":
					c = cmp.Compare(x.Volume, y.Volume)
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

	sectionHeader(sectionPVCs, a.t("sec.pvcs"),
		func() int { return len(itemsFn()) },
		func() int { return len(a.snapshot.Get().PVCs) },
	)

	ui.Watch(a.tables.pvcs.sel.Get, func(sel, _ string) {
		if sel == "" {
			return
		}
		selNS, selName, _ := strings.Cut(sel, "/")
		for _, pvc := range a.snapshot.Peek().PVCs {
			if pvc.Namespace == selNS && pvc.Name == selName {
				a.openInspector("PVC", pvc.Namespace, pvc.Name, pvc.RawJSON, nil, 0)
				break
			}
		}
	})

	ui.Show(func() bool { return len(itemsFn()) > 0 }, func() {
		keyFn := func(pvc kube.PVCItem) string { return pvc.Namespace + "/" + pvc.Name }
		tb := ui.Table(itemsFn, keyFn, cols, func(pvc kube.PVCItem, col int) {
			switch col {
			case 0:
				cellText(pvc.Namespace, stMuted)
			case 1:
				cellText(pvc.Name, s.FontWeight(s.Medium))
			case 2:
				statusCell(pvc.Status)
			case 3:
				cellText(pvc.Capacity, stMono)
			case 4:
				cellText(pvc.AccessModes, stMono)
			case 5:
				cellText(pvc.StorageClass, stMuted)
			case 6:
				cellText(pvc.Volume, stMono)
			case 7:
				cellText(pvc.Age, stMuted)
			}
		}).Label(a.t("sec.pvcs")).RowLabel(func(pvc kube.PVCItem) string {
			return fmt.Sprintf("%s/%s, %s, %s", pvc.Namespace, pvc.Name, pvc.Status, pvc.Capacity)
		}).RoundRows().Sort(a.tables.pvcs.sort).Select(a.tables.pvcs.sel).OnActivate(func(pvc kube.PVCItem) {
			a.drillDownFilter("pvc", pvc.Namespace, pvc.Name, sectionPods)
		}).CellMenu(func(m *ui.Menu, pvc kube.PVCItem, _ int) {
			m.Item(a.t("menu.showUsingPods")).OnClick(func() {
				a.drillDownFilter("pvc", pvc.Namespace, pvc.Name, sectionPods)
			})
			m.Separator()
			m.Item(a.t("common.editApply")).OnClick(func() { a.openEditYAMLForResource("", "PVC", pvc.Namespace, pvc.Name, pvc.RawJSON) })
			m.Separator()
			m.Item(a.t("menu.copyPVCName")).OnClick(func() { a.copyText(pvc.Name, "PVC") })
			m.Item(a.t("common.copyJSON")).OnClick(func() { a.copyResourceJSON("", "PVC", pvc.Namespace, pvc.Name, pvc.RawJSON) })
			m.Item(a.t("menu.deletePVC")).Danger().OnClick(func() {
				a.confirmDeleteResource("PVC", pvc.Namespace, pvc.Name)
			})
		}).Style(s.Width(s.Fill), s.Grow(1))
		keepSelectedRowVisible(a, tb, itemsFn, keyFn, a.tables.pvcs.sel)
	}, func() {
		a.emptyStateView(iconPVCs, a.t("sec.pvcs"), a.t("empty.pvcs"), false, "", nil)
	})
}

func (a *App) configMapsView() {
	createCM := func() {
		ns := a.namespace.Peek()
		if isAllNamespaces(ns) {
			ns = "default"
		}
		a.openNewYAMLModal(fmt.Sprintf("apiVersion: v1\nkind: ConfigMap\nmetadata:\n  name: my-config\n  namespace: %s\ndata:\n  app.properties: |\n    env=production\n", ns))
	}

	cols := []ui.TableColumn{
		{Title: a.t("col.namespace"), ID: "ns", Width: 140, MinWidth: 85, Sortable: true},
		{Title: a.t("col.name"), ID: "name", Width: 230, MinWidth: 130, Sortable: true},
		{Title: a.t("col.dataKeys"), ID: "count", Width: 85, MinWidth: 65, Align: s.End, Sortable: true},
		{Title: a.t("col.keyNames"), ID: "keys", Width: 0, MinWidth: 180, Sortable: true},
		{Title: a.t("col.age"), ID: "age", Width: 70, MinWidth: 55, Align: s.End, Sortable: true},
	}

	itemsFn := memoViewItems(func() (resourceViewKey, func() []kube.ConfigMapItem) {
		sn := a.snapshot.Get()
		idx := a.filterIndex(sn)
		ord := a.tables.configMaps.sort.Get()
		return makeResourceViewKey(sn, sn.Gens.ConfigMaps, idx, ord), func() []kube.ConfigMapItem {
			out := make([]kube.ConfigMapItem, 0, len(sn.ConfigMaps))
			for _, cm := range sn.ConfigMaps {
				if idx.matchConfigMap(cm) {
					out = append(out, cm)
				}
			}
			slices.SortFunc(out, func(x, y kube.ConfigMapItem) int {
				var c int
				switch ord.Column {
				case "ns":
					c = cmp.Compare(x.Namespace, y.Namespace)
				case "count":
					c = cmp.Compare(x.KeysCount, y.KeysCount)
				case "keys":
					c = cmp.Compare(x.KeysPreview, y.KeysPreview)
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

	sectionHeader(sectionConfigMaps, a.t("sec.configmaps"),
		func() int { return len(itemsFn()) },
		func() int { return len(a.snapshot.Get().ConfigMaps) },
		func() {
			ui.Button(a.t("btn.createCM")).OnClick(createCM)
		},
	)

	ui.Watch(a.tables.configMaps.sel.Get, func(sel, _ string) {
		if sel == "" {
			return
		}
		selNS, selName, _ := strings.Cut(sel, "/")
		for _, cm := range a.snapshot.Peek().ConfigMaps {
			if cm.Namespace == selNS && cm.Name == selName {
				a.openInspector("ConfigMap", cm.Namespace, cm.Name, cm.RawJSON, nil, 0)
				break
			}
		}
	})

	ui.Show(func() bool { return len(itemsFn()) > 0 }, func() {
		keyFn := func(cm kube.ConfigMapItem) string { return cm.Namespace + "/" + cm.Name }
		tb := ui.Table(itemsFn, keyFn, cols, func(cm kube.ConfigMapItem, col int) {
			switch col {
			case 0:
				cellText(cm.Namespace, stMuted)
			case 1:
				cellText(cm.Name, s.FontWeight(s.Medium))
			case 2:
				cellText(fmt.Sprintf("%d", cm.KeysCount), stMono)
			case 3:
				cellText(cm.KeysPreview, stMono, stMuted)
			case 4:
				cellText(cm.Age, stMuted)
			}
		}).Label(a.t("sec.configmaps")).RowLabel(func(cm kube.ConfigMapItem) string {
			return fmt.Sprintf("%s/%s, %d keys", cm.Namespace, cm.Name, cm.KeysCount)
		}).RoundRows().Sort(a.tables.configMaps.sort).Select(a.tables.configMaps.sel).OnActivate(func(cm kube.ConfigMapItem) {
			a.drillDownFilter("configmap", cm.Namespace, cm.Name, sectionPods)
		}).CellMenu(func(m *ui.Menu, cm kube.ConfigMapItem, _ int) {
			m.Item(a.t("menu.showUsingPods")).OnClick(func() {
				a.drillDownFilter("configmap", cm.Namespace, cm.Name, sectionPods)
			})
			m.Separator()
			m.Item(a.t("common.editApply")).OnClick(func() { a.openEditYAMLForResource("", "ConfigMap", cm.Namespace, cm.Name, cm.RawJSON) })
			m.Separator()
			a.copyNameMenuItem(m, "ConfigMap", cm.Name)
			m.Item(a.t("common.copyJSON")).OnClick(func() { a.copyResourceJSON("", "ConfigMap", cm.Namespace, cm.Name, cm.RawJSON) })
			m.Item(a.t("menu.deleteCM")).Danger().OnClick(func() {
				a.confirmDeleteResource("ConfigMap", cm.Namespace, cm.Name)
			})
		}).Style(s.Width(s.Fill), s.Grow(1))
		keepSelectedRowVisible(a, tb, itemsFn, keyFn, a.tables.configMaps.sel)
	}, func() {
		a.emptyStateView(iconConfigMaps, a.t("sec.configmaps"), a.t("empty.configmaps"), false, a.t("btn.createCM"), createCM)
	})
}

func (a *App) secretsView() {
	createSec := func() {
		ns := a.namespace.Peek()
		if isAllNamespaces(ns) {
			ns = "default"
		}
		a.openNewYAMLModal(fmt.Sprintf("apiVersion: v1\nkind: Secret\nmetadata:\n  name: my-secret\n  namespace: %s\ntype: Opaque\nstringData:\n  username: admin\n  password: change-me\n", ns))
	}

	cols := []ui.TableColumn{
		{Title: a.t("col.namespace"), ID: "ns", Width: 135, MinWidth: 85, Sortable: true},
		{Title: a.t("col.name"), ID: "name", Width: 230, MinWidth: 130, Sortable: true},
		{Title: a.t("col.type"), ID: "type", Width: 200, MinWidth: 110, Sortable: true},
		{Title: a.t("col.keys"), ID: "count", Width: 65, MinWidth: 50, Align: s.End, Sortable: true},
		{Title: a.t("col.keyNames"), ID: "keys", Width: 0, MinWidth: 150, Sortable: true},
		{Title: a.t("col.age"), ID: "age", Width: 70, MinWidth: 55, Align: s.End, Sortable: true},
	}

	itemsFn := memoViewItems(func() (resourceViewKey, func() []kube.SecretItem) {
		sn := a.snapshot.Get()
		idx := a.filterIndex(sn)
		ord := a.tables.secrets.sort.Get()
		return makeResourceViewKey(sn, sn.Gens.Secrets, idx, ord), func() []kube.SecretItem {
			out := make([]kube.SecretItem, 0, len(sn.Secrets))
			for _, sec := range sn.Secrets {
				if idx.matchSecret(sec) {
					out = append(out, sec)
				}
			}
			slices.SortFunc(out, func(x, y kube.SecretItem) int {
				var c int
				switch ord.Column {
				case "ns":
					c = cmp.Compare(x.Namespace, y.Namespace)
				case "type":
					c = cmp.Compare(x.Type, y.Type)
				case "count":
					c = cmp.Compare(x.KeysCount, y.KeysCount)
				case "keys":
					c = cmp.Compare(x.KeysPreview, y.KeysPreview)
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

	sectionHeader(sectionSecrets, a.t("sec.secrets"),
		func() int { return len(itemsFn()) },
		func() int { return len(a.snapshot.Get().Secrets) },
		func() {
			ui.Text(a.t("hint.secretsMasked")).Style(stSmallMute)
			ui.Button(a.t("btn.createSecret")).OnClick(createSec)
		},
	)

	ui.Watch(a.tables.secrets.sel.Get, func(sel, _ string) {
		if sel == "" {
			return
		}
		selNS, selName, _ := strings.Cut(sel, "/")
		for _, sec := range a.snapshot.Peek().Secrets {
			if sec.Namespace == selNS && sec.Name == selName {
				a.openInspectorState(inspectorState{
					Kind:       "Secret",
					Namespace:  sec.Namespace,
					Name:       sec.Name,
					RawJSON:    sec.RawJSON,
					SecretType: sec.Type,
				})
				break
			}
		}
	})

	ui.Show(func() bool { return len(itemsFn()) > 0 }, func() {
		keyFn := func(sec kube.SecretItem) string { return sec.Namespace + "/" + sec.Name }
		tb := ui.Table(itemsFn, keyFn, cols, func(sec kube.SecretItem, col int) {
			switch col {
			case 0:
				cellText(sec.Namespace, stMuted)
			case 1:
				cellText(sec.Name, s.FontWeight(s.Medium))
			case 2:
				cellText(sec.Type, stMuted)
			case 3:
				cellText(fmt.Sprintf("%d", sec.KeysCount), stMono)
			case 4:
				cellText(sec.KeysPreview, stMono, stMuted)
			case 5:
				cellText(sec.Age, stMuted)
			}
		}).Label(a.t("sec.secrets")).RowLabel(func(sec kube.SecretItem) string {
			return fmt.Sprintf("%s/%s, %s, %d keys", sec.Namespace, sec.Name, sec.Type, sec.KeysCount)
		}).RoundRows().Sort(a.tables.secrets.sort).Select(a.tables.secrets.sel).OnActivate(func(sec kube.SecretItem) {
			a.drillDownFilter("secret", sec.Namespace, sec.Name, sectionPods)
		}).CellMenu(func(m *ui.Menu, sec kube.SecretItem, _ int) {
			m.Item(a.t("menu.showUsingPods")).OnClick(func() {
				a.drillDownFilter("secret", sec.Namespace, sec.Name, sectionPods)
			})
			m.Separator()
			m.Item(a.t("menu.revealSecret")).OnClick(func() {
				a.openInspectorState(inspectorState{
					Kind:       "Secret",
					Namespace:  sec.Namespace,
					Name:       sec.Name,
					RawJSON:    sec.RawJSON,
					SecretType: sec.Type,
				})
				a.insp.tab.Set(dataTabIndex)
				a.insp.secretReveal.Set(true)
			})
			if sec.Type == "kubernetes.io/tls" {
				m.Item(a.t("menu.inspectTLSCert")).OnClick(func() {
					a.openInspectorState(inspectorState{
						Kind:       "Secret",
						Namespace:  sec.Namespace,
						Name:       sec.Name,
						RawJSON:    sec.RawJSON,
						SecretType: sec.Type,
					})
					a.insp.tab.Set(tlsCertTabIndex)
				})
			}
			m.Item(a.t("common.editApply")).OnClick(func() { a.openEditYAMLForResource("", "Secret", sec.Namespace, sec.Name, sec.RawJSON) })
			m.Separator()
			m.Item(a.t("menu.copySecretName")).OnClick(func() { a.copyText(sec.Name, "Secret") })
			m.Item(a.t("common.copyJSON")).OnClick(func() { a.copyResourceJSON("", "Secret", sec.Namespace, sec.Name, sec.RawJSON) })
			m.Item(a.t("menu.deleteSecret")).Danger().OnClick(func() {
				a.confirmDeleteResource("Secret", sec.Namespace, sec.Name)
			})
		}).Style(s.Width(s.Fill), s.Grow(1))
		keepSelectedRowVisible(a, tb, itemsFn, keyFn, a.tables.secrets.sel)
	}, func() {
		a.emptyStateView(iconSecrets, a.t("sec.secrets"), a.t("empty.secrets"), false, a.t("btn.createSecret"), createSec)
	})
}

func (a *App) crdsView() {
	ui.Show(func() bool { return a.crd.active.Get() != nil }, a.crdInstancesView, a.crdDefinitionsView)
}

func (a *App) crdDefinitionsView() {
	cols := []ui.TableColumn{
		{Title: a.t("col.kind"), ID: "kind", Width: 185, MinWidth: 110, Sortable: true},
		{Title: a.t("col.group"), ID: "group", Width: 220, MinWidth: 130, Sortable: true},
		{Title: a.t("col.version"), ID: "ver", Width: 85, MinWidth: 65, Sortable: true},
		{Title: a.t("col.scope"), ID: "scope", Width: 105, MinWidth: 80, Sortable: true},
		{Title: a.t("col.crdName"), ID: "name", Width: 0, MinWidth: 180, Sortable: true},
		{Title: a.t("col.age"), ID: "age", Width: 70, MinWidth: 55, Align: s.End, Sortable: true},
	}

	itemsFn := memoViewItems(func() (resourceViewKey, func() []kube.CRDItem) {
		sn := a.snapshot.Get()
		idx := a.filterIndex(sn)
		ord := a.tables.crds.sort.Get()
		return makeResourceViewKey(sn, sn.Gens.CRDs, idx, ord), func() []kube.CRDItem {
			terms := idx.q.Terms
			if idx.q.HasScope() {
				terms = append([]string{strings.ToLower(idx.q.ScopeValue)}, terms...)
			}
			out := make([]kube.CRDItem, 0, len(sn.CRDs))
			for _, crd := range sn.CRDs {
				if matchesTerms(terms, crd.Kind, crd.Group, crd.Name, crd.Scope, crd.Version) {
					out = append(out, crd)
				}
			}
			slices.SortFunc(out, func(x, y kube.CRDItem) int {
				var c int
				switch ord.Column {
				case "group":
					c = cmp.Compare(x.Group, y.Group)
				case "ver":
					c = cmp.Compare(x.Version, y.Version)
				case "scope":
					c = cmp.Compare(x.Scope, y.Scope)
				case "name":
					c = cmp.Compare(x.Name, y.Name)
				case "age":
					c = y.CreatedAt.Compare(x.CreatedAt)
				default:
					c = cmp.Compare(x.Kind, y.Kind)
				}
				return applySortDir(c, ord.Descending)
			})
			return out
		}
	})

	sectionHeader(sectionCRDs, a.t("sec.crds"),
		func() int { return len(itemsFn()) },
		func() int { return len(a.snapshot.Get().CRDs) },
		func() {
			ui.Text(a.t("hint.crdBrowse")).Style(stSmallMute)
			ui.PrimaryButton(a.t("btn.browseSelectedCRD")).
				Disabled(func() bool { return a.tables.crds.sel.Get() == "" }).
				OnClick(func() {
					sel := a.tables.crds.sel.Peek()
					for _, crd := range a.snapshot.Peek().CRDs {
						if crd.Name == sel {
							a.browseCRD(crd)
							break
						}
					}
				})
		},
	)

	ui.Watch(a.tables.crds.sel.Get, func(sel, _ string) {
		if sel == "" {
			return
		}
		for _, crd := range a.snapshot.Peek().CRDs {
			if crd.Name == sel {
				copyCRD := crd
				a.openInspectorState(inspectorState{
					Kind:      "CRD",
					Name:      crd.Name,
					RawJSON:   crd.RawJSON,
					CRDTarget: &copyCRD,
				})
				break
			}
		}
	})

	ui.Show(func() bool { return len(itemsFn()) > 0 }, func() {
		keyFn := func(crd kube.CRDItem) string { return crd.Name }
		tb := ui.Table(itemsFn, keyFn, cols, func(crd kube.CRDItem, col int) {
			switch col {
			case 0:
				cellText(crd.Kind, s.FontWeight(s.Semibold))
			case 1:
				cellText(crd.Group, stMono)
			case 2:
				cellText(crd.Version, stMono)
			case 3:
				cellText(crd.Scope, stMuted)
			case 4:
				cellText(crd.Name, stMuted)
			case 5:
				cellText(crd.Age, stMuted)
			}
		}).Label(a.t("sec.crds")).RowLabel(func(crd kube.CRDItem) string {
			return fmt.Sprintf("%s (%s/%s, %s)", crd.Kind, crd.Group, crd.Version, crd.Scope)
		}).RoundRows().Sort(a.tables.crds.sort).Select(a.tables.crds.sel).OnActivate(func(crd kube.CRDItem) {
			a.browseCRD(crd)
		}).CellMenu(func(m *ui.Menu, crd kube.CRDItem, _ int) {
			m.Item(a.tf("menu.browseInstances", crd.Kind)).OnClick(func() {
				a.browseCRD(crd)
			})
			m.Separator()
			m.Item(a.t("menu.copyCRDName")).OnClick(func() { a.copyText(crd.Name, "CRD") })
			m.Item(a.t("common.copyJSON")).OnClick(func() { a.copyResourceJSON("", "CRD", "", crd.Name, crd.RawJSON) })
		}).Style(s.Width(s.Fill), s.Grow(1))
		keepSelectedRowVisible(a, tb, itemsFn, keyFn, a.tables.crds.sel)
	}, func() {
		a.emptyStateView(iconCRDs, a.t("sec.crds"), a.t("empty.crds"), true, "", nil)
	})
}

func (a *App) crdInstancesView() {
	createInst := func() {
		c := a.crd.active.Peek()
		if c == nil {
			return
		}
		nsLine := ""
		if !strings.EqualFold(c.Scope, "Cluster") {
			ns := a.namespace.Peek()
			if isAllNamespaces(ns) {
				ns = "default"
			}
			nsLine = fmt.Sprintf("  namespace: %s\n", ns)
		}
		tmpl := fmt.Sprintf("apiVersion: %s/%s\nkind: %s\nmetadata:\n  name: example-%s\n%sspec: {}\n",
			c.Group, c.Version, c.Kind, strings.ToLower(c.Kind), nsLine)
		a.openNewYAMLModal(tmpl)
	}

	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8), s.Wrap(true)).Children(func() {
		ui.Row().Style(s.Align(s.Center), s.Gap(8), s.Grow(1), s.MinWidth(220)).Children(func() {
			ui.Button(a.t("btn.allCRDs")).Style(s.NoShrink(true)).OnClick(func() {
				a.clearActiveCRD()
				a.closeInspector()
				a.clearTableSelections()
			})

			ui.Icon(iconCRDs).AccessHidden(true).Style(s.Size(17, 17), s.TextColor(s.Palette.Accent), s.NoShrink(true))

			ui.Text(func() string {
				c := a.crd.active.Get()
				if c == nil {
					return ""
				}
				return c.Kind
			}).Role(ui.RoleHeading).Level(1).Style(stSecTitle, s.SingleLine(true), s.MinWidth(0)).TooltipTruncated()

			ui.Row().Style(
				s.Padding(2, 8),
				s.Radius(999),
				s.Background(s.Palette.SurfaceHover),
				s.Align(s.Center),
				s.MinWidth(0),
				s.Shrink(1),
			).Children(func() {
				ui.Text(func() string {
					c := a.crd.active.Get()
					if c == nil {
						return ""
					}
					return fmt.Sprintf("%s/%s · %s", c.Group, c.Version, c.Scope)
				}).Style(stSmallMute, stMono, s.SingleLine(true), s.MinWidth(0)).TooltipTruncated()
			})

			ui.Show(a.crd.loading.Get, func() {
				ui.Spinner().Label(a.t("a11y.loading")).Style(s.Size(15, 15), s.NoShrink(true))
			})
		})

		ui.Row().Style(s.Align(s.Center), s.Gap(8), s.Wrap(true)).Children(func() {
			ui.Button(a.t("btn.refreshInstances")).Style(s.NoShrink(true)).OnClick(func() {
				if c := a.crd.active.Peek(); c != nil {
					a.loadCRDInstances(*c)
				}
			})

			ui.PrimaryButton(a.t("btn.createInstanceYAML")).Style(s.NoShrink(true)).OnClick(createInst)
		})
	})

	ui.Show(func() bool { return a.crd.err.Get() != "" }, func() {
		ui.Text(func() string { return a.tf("err.fetchCR", a.crd.err.Get()) }).
			Role(ui.RoleAlert).
			Style(s.TextColor(s.Palette.Danger), s.FontSize(12))
	})

	cols := []ui.TableColumn{
		{Title: a.t("col.namespace"), ID: "ns", Width: 145, MinWidth: 85, Sortable: true},
		{Title: a.t("col.name"), ID: "name", Width: 0, MinWidth: 180, Sortable: true},
		{Title: a.t("col.statusReady"), ID: "status", Width: 165, MinWidth: 105, Sortable: true},
		{Title: a.t("col.age"), ID: "age", Width: 80, MinWidth: 55, Align: s.End, Sortable: true},
	}

	type crInstKey struct {
		ptr *[]kube.CRInstanceItem
		ns  string
		raw string
		ord ui.SortOrder
	}
	itemsFn := memoViewItems(func() (crInstKey, func() []kube.CRInstanceItem) {
		instPtr := a.crd.instances.Get()
		selNS := a.namespace.Get()
		raw := a.search.Get()
		ord := a.tables.crdInstances.sort.Get()
		k := crInstKey{ptr: instPtr, ns: selNS, raw: raw, ord: ord}
		return k, func() []kube.CRInstanceItem {
			allNS := isAllNamespaces(selNS)
			q := parseSmartQuery(raw)
			terms := q.Terms
			if q.HasScope() {
				terms = append([]string{strings.ToLower(q.ScopeValue)}, terms...)
			}
			src := *instPtr
			out := make([]kube.CRInstanceItem, 0, len(src))
			for _, it := range src {
				if (allNS || it.Namespace == "" || it.Namespace == selNS) && matchesTerms(terms, it.Name, it.Namespace, it.Status) {
					out = append(out, it)
				}
			}
			slices.SortFunc(out, func(x, y kube.CRInstanceItem) int {
				var c int
				switch ord.Column {
				case "ns":
					c = cmp.Compare(x.Namespace, y.Namespace)
				case "status":
					c = cmp.Compare(x.Status, y.Status)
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

	ui.Watch(a.tables.crdInstances.sel.Get, func(sel, _ string) {
		if sel == "" {
			return
		}
		for _, it := range *a.crd.instances.Peek() {
			if it.Key == sel {
				copyIt := it
				a.openInspectorState(inspectorState{
					Kind:       it.Kind,
					Namespace:  it.Namespace,
					Name:       it.Name,
					RawJSON:    it.RawJSON,
					CRInstance: &copyIt,
				})
				break
			}
		}
	})

	ui.Show(func() bool { return len(itemsFn()) > 0 }, func() {
		keyFn := func(it kube.CRInstanceItem) string { return it.Key }
		tb := ui.Table(itemsFn, keyFn, cols, func(it kube.CRInstanceItem, col int) {
			switch col {
			case 0:
				ns := it.Namespace
				if ns == "" {
					ns = a.t("common.cluster")
				}
				cellText(ns, stMuted)
			case 1:
				cellText(it.Name, s.FontWeight(s.Medium))
			case 2:
				statusCell(it.Status)
			case 3:
				cellText(it.Age, stMuted)
			}
		}).Label(a.t("sec.crdInstances")).RowLabel(func(it kube.CRInstanceItem) string {
			if it.Namespace != "" {
				return fmt.Sprintf("%s/%s, %s", it.Namespace, it.Name, it.Status)
			}
			return fmt.Sprintf("%s, %s", it.Name, it.Status)
		}).RoundRows().Sort(a.tables.crdInstances.sort).Select(a.tables.crdInstances.sel).CellMenu(func(m *ui.Menu, it kube.CRInstanceItem, _ int) {
			m.Item(a.t("common.editApply")).OnClick(func() { a.openEditYAMLForCRInstance(it) })
			m.Separator()
			a.copyNameMenuItem(m, it.Kind, it.Name)
			m.Item(a.t("common.copyJSON")).OnClick(func() { a.copyCRInstanceJSON(it) })
			m.Item(a.tf("menu.deleteKind", it.Kind)).Danger().OnClick(func() {
				a.confirmDeleteCRDInstance(it)
			})
		}).Style(s.Width(s.Fill), s.Grow(1))
		keepSelectedRowVisible(a, tb, itemsFn, keyFn, a.tables.crdInstances.sel)
	}, func() {
		ui.Show(a.crd.loading.Get, func() {
			ui.Column().Role(ui.RoleStatus).Busy(true).Style(
				s.Width(s.Fill), s.Grow(1), s.Align(s.Center), s.Justify(s.Center),
				s.Padding(28), s.Gap(10), s.Radius(8),
				s.Background(s.Palette.Surface), s.BorderWidth(1), s.BorderColor(s.Palette.Border),
			).Children(func() {
				ui.Spinner().Label(a.tf("loading.resource", a.t("sec.crdInstances"))).Style(s.Size(22, 22))
				ui.Text(a.tf("loading.resource", a.t("sec.crdInstances"))).Style(s.FontSize(14), s.FontWeight(s.Semibold))
			})
		}, func() {
			a.emptyStateView(iconCRDs, a.t("sec.crdInstances"), a.t("empty.crdInstances"), false, a.t("btn.createInstanceYAML"), createInst)
		})
	})
}
