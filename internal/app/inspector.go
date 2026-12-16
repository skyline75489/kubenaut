package app

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/skyline75489/kubenaut/internal/helm"
	"github.com/skyline75489/kubenaut/internal/kube"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

type inspectorTabKind int

const (
	tabKindNone inspectorTabKind = iota
	tabKindYAML
	tabKindLogs
	tabKindShell
	tabKindContainers
	tabKindData
	tabKindCert
	tabKindEvents
)

const (
	// Universal YAML tab index across all Kubernetes resources.
	inspTabYAML = 0

	// Pod-specific tabs: YAML · Logs · Shell · Containers · Events
	podTabLogs       = 1
	podTabShell      = 2
	podTabContainers = 3

	// Secret / ConfigMap-specific tabs:
	// - Regular Secret / ConfigMap: YAML · Data · Events
	// - TLS Secret (kubernetes.io/tls): YAML · Data · Certificate · Events
	dataTabIndex    = 1
	tlsCertTabIndex = 2
)

func isTLSSecretInspector(ins *inspectorState) bool {
	return ins != nil && ins.Kind == "Secret" && ins.SecretType == "kubernetes.io/tls"
}

// inspectorTabs is the single source of truth for the ordered tab list of any
// inspected Kubernetes resource.
func inspectorTabs(ins *inspectorState) []inspectorTabKind {
	if ins == nil || ins.Kind == "" || ins.Kind == "HelmRelease" {
		return nil
	}
	switch ins.Kind {
	case "Pod":
		return []inspectorTabKind{tabKindYAML, tabKindLogs, tabKindShell, tabKindContainers, tabKindEvents}
	case "Secret":
		if isTLSSecretInspector(ins) {
			return []inspectorTabKind{tabKindYAML, tabKindData, tabKindCert, tabKindEvents}
		}
		return []inspectorTabKind{tabKindYAML, tabKindData, tabKindEvents}
	case "ConfigMap":
		return []inspectorTabKind{tabKindYAML, tabKindData, tabKindEvents}
	case "Event":
		return []inspectorTabKind{tabKindYAML}
	default:
		return []inspectorTabKind{tabKindYAML, tabKindEvents}
	}
}

func activeInspectorTabKind(ins *inspectorState, idx int) inspectorTabKind {
	tabs := inspectorTabs(ins)
	if idx < 0 || idx >= len(tabs) {
		return tabKindNone
	}
	return tabs[idx]
}

func inspectorTabIndex(ins *inspectorState, want inspectorTabKind) int {
	for i, k := range inspectorTabs(ins) {
		if k == want {
			return i
		}
	}
	return -1
}

func hasCustomInspectorTabs(kind string) bool {
	return kind == "Pod" || kind == "Secret" || kind == "ConfigMap"
}

func hasInspectorEventsTab(ins *inspectorState) bool {
	return inspectorTabIndex(ins, tabKindEvents) >= 0
}

func isYAMLInspectorTab(kind string, tab int) bool {
	return kind != "" && kind != "HelmRelease" && tab == inspTabYAML
}

func isCodeEditorTab(ins *inspectorState, tab int) bool {
	k := activeInspectorTabKind(ins, tab)
	return k == tabKindYAML || k == tabKindData
}

func isDeletableKind(kind string) bool {
	switch kind {
	case "Pod", "Deployment", "ReplicaSet", "StatefulSet", "DaemonSet", "Job", "CronJob",
		"HorizontalPodAutoscaler", "HPA", "PodDisruptionBudget", "PDB",
		"Service", "Ingress",
		"Gateway", "GatewayClass", "HTTPRoute", "GRPCRoute", "TLSRoute", "TCPRoute", "UDPRoute",
		"PVC", "PersistentVolumeClaim", "PV", "PersistentVolume", "StorageClass",
		"ConfigMap", "Secret":
		return true
	}
	return false
}

func inspIconButton(icon *ui.SVG, label, tip string, onClick func()) ui.Element {
	return ui.Button("").Label(label).Tooltip(tip).Style(stIconBtn).OnClick(onClick).Children(func() {
		ui.Icon(icon).AccessHidden(true).Style(s.Size(14, 14))
	})
}

func (a *App) inspectorFilterBar() {
	ui.Row().Style(stInspSubBar, a.compactWrap()).Children(func() {
		ui.Icon(iconFilter).AccessHidden(true).Style(s.Size(13, 13), s.TextColor(s.Palette.TextMuted), s.NoShrink(true))
		a.searchField(a.insp.filter, a.t("insp.filterLinesPh"), a.t("a11y.filterLines"), s.Grow(1), s.MaxWidth(300))
		ui.Spacer()
		inspIconButton(iconClose, a.t("common.close"), a.t("common.close"), func() {
			a.insp.filter.Set("")
			a.insp.filterOpen.Set(false)
		})
	})
}

func (a *App) inspectorView() {
	ui.Column().
		Role(ui.RoleComplementary).
		Label(func() string { return a.inspector.Get().Title }).
		TabStop(false).
		Ref(&a.inspectorEl).
		Style(stDrawer).
		Children(func() {
			ui.Show(func() bool { return a.inspector.Get().Kind == "HelmRelease" },
				a.helmInspectorBody,
				a.kubeInspectorBody,
			)
		})
}

func formatInspectorDoc(kind string, tab int, rawJSON string, clean, reveal bool, query, cmKey string) (string, *editor.Language) {
	var (
		raw  string
		lang *editor.Language
	)
	switch {
	case tab == inspTabYAML:
		raw = kube.JSONToYAML(rawJSON, clean)
		lang = langYAML
	case kind == "Secret" && tab == dataTabIndex:
		raw = kube.FormatSecretData(rawJSON, reveal)
	case kind == "ConfigMap" && tab == dataTabIndex:
		entries := kube.ExtractConfigMapEntries(rawJSON)
		var matched *kube.ConfigMapEntry
		if cmKey != "" {
			for i := range entries {
				if entries[i].Key == cmKey {
					matched = &entries[i]
					break
				}
			}
		}
		if matched != nil {
			if matched.Binary {
				raw = fmt.Sprintf("<binaryData: %s (%d bytes)>\n\n%s", formatByteSize(matched.Size), matched.Size, matched.Value)
			} else {
				raw = matched.Value
				var langLabel string
				lang, langLabel = detectDataLanguage(matched.Key, matched.Value)
				_ = langLabel // display label is not shown in the inspector data view
			}
		} else {
			raw = kube.FormatConfigMapData(rawJSON)
		}
	default:
		return "", nil
	}
	if strings.TrimSpace(query) != "" {
		return filterLines(raw, query), nil
	}
	return raw, lang
}

func (a *App) kubeInspectorBody() {
	ui.Watch(a.logs.find.Get, func(q, _ string) {
		a.searchPodLogs(q)
	})
	ui.Watch(a.logs.text.Get, func(_, _ string) {
		if a.logs.currentTerm() == nil {
			if q := a.logs.find.Peek(); q != "" {
				a.searchPodLogs(q)
			}
		}
	})

	cm := a.newCMInspectorState()

	type inspFmtKey struct {
		kind    string
		tab     int
		rawJSON string
		clean   bool
		reveal  bool
		query   string
		cmKey   string
	}
	var lastFmtKey inspFmtKey
	var hasLastFmt bool

	ui.Effect(func() {
		ins := a.inspector.Get()
		tab := a.insp.tab.Get()
		clean := a.insp.clean.Get()
		reveal := a.insp.secretReveal.Get()
		query := a.insp.filter.Get()
		wrap := a.insp.wrap.Get()
		cmKey := ""
		if ins.Kind == "ConfigMap" && activeInspectorTabKind(ins, tab) == tabKindData {
			if e := cm.activeEntry(); e != nil {
				cmKey = e.Key
			}
		}
		if !ins.Open || ins.Kind == "HelmRelease" || !isCodeEditorTab(ins, tab) {
			a.insp.formatting.Set(false)
			lastFmtKey = inspFmtKey{}
			hasLastFmt = false
			return
		}
		if ins.RawJSON == "" {
			a.insp.formatting.Set(false)
			lastFmtKey = inspFmtKey{}
			hasLastFmt = false
			return
		}
		fk := inspFmtKey{
			kind:    ins.Kind,
			tab:     tab,
			rawJSON: ins.RawJSON,
			clean:   clean,
			reveal:  reveal,
			query:   query,
			cmKey:   cmKey,
		}
		if hasLastFmt && lastFmtKey == fk {
			if a.insp.editor.SoftWrap != wrap {
				a.insp.editor.SoftWrap = wrap
				a.insp.editor.Refresh()
			}
			return
		}
		lastFmtKey = fk
		hasLastFmt = true
		seq := a.insp.formatSeq.Add(1)
		if len(ins.RawJSON) <= 32*1024 {
			a.insp.formatting.Set(false)
			text, lang := formatInspectorDoc(ins.Kind, tab, ins.RawJSON, clean, reveal, query, cmKey)
			syncEditorBuffer(a.insp.editor, text, lang, wrap)
			return
		}
		a.insp.formatting.Set(true)
		kind, rawJSON := ins.Kind, ins.RawJSON
		a.safeGo("inspector-format", func() {
			text, lang := formatInspectorDoc(kind, tab, rawJSON, clean, reveal, query, cmKey)
			a.postUI(func() {
				if a.insp.formatSeq.Load() != seq {
					return
				}
				syncEditorBuffer(a.insp.editor, text, lang, a.insp.wrap.Peek())
				a.insp.formatting.Set(false)
			})
		})
	})

	ui.Watch(a.insp.tab.Get, func(_, _ int) {
		a.insp.editor.ScrollTo(0)
	})

	// Lazily load/stream Pod logs only when entering the Pod Logs tab.
	ui.Watch(func() string {
		ins := a.inspector.Get()
		if !ins.Open || ins.Kind != "Pod" || a.insp.tab.Get() != podTabLogs {
			return ""
		}
		return ins.Namespace + "|" + ins.Name
	}, func(podKey, _ string) {
		if podKey != "" && a.logs.loaded != podKey {
			a.logs.loaded = podKey
			a.loadPodLogs()
		}
	})

	// Lazily query resource-scoped Events from the API server the first time the
	// user enters the Events tab for a resource (merging with live Watch events).
	ui.Watch(func() string {
		ins := a.inspector.Get()
		if !ins.Open || activeInspectorTabKind(ins, a.insp.tab.Get()) != tabKindEvents {
			return ""
		}
		return ins.Kind + "|" + ins.Namespace + "|" + ins.Name
	}, func(resKey, _ string) {
		if resKey != "" && a.insp.eventsLoaded != resKey {
			a.loadInspectorEvents()
		}
	})

	type resEvAllKey struct {
		open   bool
		kind   string
		ns     string
		name   string
		snap   *kube.ClusterSnapshot
		evtGen uint64
		apiPtr *[]kube.EventItem
	}
	resourceEventsAll := memoViewItems(func() (resEvAllKey, func() []kube.EventItem) {
		ins := a.inspector.Get()
		sn := a.snapshot.Get()
		apiEvts := a.insp.events.Get()
		var keySnap *kube.ClusterSnapshot
		if sn.Gens.Events == 0 {
			keySnap = sn
		}
		k := resEvAllKey{
			open:   ins.Open,
			kind:   ins.Kind,
			ns:     ins.Namespace,
			name:   ins.Name,
			snap:   keySnap,
			evtGen: sn.Gens.Events,
			apiPtr: apiEvts,
		}
		return k, func() []kube.EventItem {
			if !ins.Open || !hasInspectorEventsTab(ins) {
				return nil
			}
			var live []kube.EventItem
			for _, ev := range sn.Events {
				if kube.EventMatchesResource(ev, ins.Kind, ins.Namespace, ins.Name) {
					live = append(live, ev)
				}
			}
			return kube.MergeResourceEvents(live, *apiEvts)
		}
	})

	resourceWarningCount := ui.NewMemo(func() int {
		n := 0
		for _, ev := range resourceEventsAll() {
			if strings.EqualFold(ev.Type, "Warning") {
				n++
			}
		}
		return n
	}).Get

	type resEvFiltKey struct {
		allPtr   *kube.EventItem
		allLen   int
		warnOnly bool
		query    string
		ord      ui.SortOrder
	}
	filteredResourceEvents := memoViewItems(func() (resEvFiltKey, func() []kube.EventItem) {
		all := resourceEventsAll()
		warnOnly := a.insp.eventsWarnOnly.Get()
		rawQ := a.insp.eventsFilter.Get()
		ord := a.insp.eventsSort.Get()
		var allPtr *kube.EventItem
		if len(all) > 0 {
			allPtr = &all[0]
		}
		k := resEvFiltKey{
			allPtr:   allPtr,
			allLen:   len(all),
			warnOnly: warnOnly,
			query:    rawQ,
			ord:      ord,
		}
		return k, func() []kube.EventItem {
			q := strings.ToLower(strings.TrimSpace(rawQ))
			out := make([]kube.EventItem, 0, len(all))
			for _, ev := range all {
				if warnOnly && !strings.EqualFold(ev.Type, "Warning") {
					continue
				}
				if q != "" &&
					!containsFold(ev.Type, q) &&
					!containsFold(ev.Reason, q) &&
					!containsFold(ev.Source, q) &&
					!containsFold(ev.Message, q) {
					continue
				}
				out = append(out, ev)
			}
			slices.SortFunc(out, func(x, y kube.EventItem) int {
				var c int
				switch ord.Column {
				case "type":
					c = cmp.Compare(x.Type, y.Type)
				case "reason":
					c = cmp.Compare(x.Reason, y.Reason)
				case "count":
					c = cmp.Compare(x.Count, y.Count)
				case "source":
					c = cmp.Compare(x.Source, y.Source)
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

	// Compact single-row header: Title + Tabs on the left, Icon Tools + Actions Menu + Close on the right.
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(6), a.compactWrap()).Children(func() {
		ui.Text(func() string { return a.inspector.Get().Title }).
			Role(ui.RoleHeading).Level(2).
			Style(s.FontSize(13), s.FontWeight(s.Bold), s.MaxWidth(240), s.SingleLine(true)).
			TooltipTruncated()

		ui.Show(func() bool { return a.inspector.Get().Kind == "Pod" }, func() {
			ui.Segmented(a.insp.tab, a.t("insp.tab.yaml"), a.t("insp.tab.logs"), a.t("insp.tab.shell"), a.t("insp.tab.containers"), a.t("insp.tab.events")).
				Label(a.t("a11y.inspectorTabs"))
		})

		ui.Show(func() bool {
			ins := a.inspector.Get()
			return ins.Kind == "Secret" && !isTLSSecretInspector(ins)
		}, func() {
			ui.Segmented(a.insp.tab, a.t("insp.tab.yaml"), a.t("insp.tab.data"), a.t("insp.tab.events")).
				Label(a.t("a11y.inspectorTabs"))
			ui.Show(func() bool { return a.insp.tab.Get() == dataTabIndex }, func() {
				ui.Switch(a.insp.secretReveal, a.t("insp.revealValues"))
			})
		})

		ui.Show(func() bool { return isTLSSecretInspector(a.inspector.Get()) }, func() {
			ui.Segmented(a.insp.tab, a.t("insp.tab.yaml"), a.t("insp.tab.data"), a.t("insp.tab.cert"), a.t("insp.tab.events")).
				Label(a.t("a11y.inspectorTabs"))
			ui.Show(func() bool { return a.insp.tab.Get() == dataTabIndex }, func() {
				ui.Switch(a.insp.secretReveal, a.t("insp.revealValues"))
			})
		})

		ui.Show(func() bool { return a.inspector.Get().Kind == "ConfigMap" }, func() {
			ui.Segmented(a.insp.tab, a.t("insp.tab.yaml"), a.t("insp.tab.data"), a.t("insp.tab.events")).
				Label(a.t("a11y.inspectorTabs"))
		})

		ui.Show(func() bool {
			return !hasCustomInspectorTabs(a.inspector.Get().Kind) && a.inspector.Get().Kind != "Event"
		}, func() {
			ui.Segmented(a.insp.tab, a.t("insp.tab.yaml"), a.t("insp.tab.events")).
				Label(a.t("a11y.inspectorTabs"))
		})

		ui.Show(func() bool {
			ins := a.inspector.Get()
			return hasInspectorEventsTab(ins) && activeInspectorTabKind(ins, a.insp.tab.Get()) != tabKindEvents && resourceWarningCount() > 0
		}, func() {
			ui.Button(func() string {
				return a.tf("insp.events.warnChip", resourceWarningCount())
			}).
				Tooltip(a.t("insp.events.warnChipTip")).
				Style(s.Dynamic(func() s.Attr {
					bg := s.Palette.SurfaceHover
					if c := ui.Current(); c != nil {
						if th := c.Theme(); th != nil {
							bg = th.Resolve(s.Palette.Warning).Alpha(0.16)
						}
					}
					return s.Of(
						s.Padding(2, 8),
						s.Radius(999),
						s.FontSize(11),
						s.FontWeight(s.Semibold),
						s.TextColor(s.Palette.Warning),
						s.Background(bg),
						s.BorderWidth(1),
						s.BorderColor(s.Palette.Warning),
						s.NoShrink(true),
					)
				})).
				OnClick(func() {
					if idx := inspectorTabIndex(a.inspector.Peek(), tabKindEvents); idx >= 0 {
						a.insp.tab.Set(idx)
					}
				})
		})

		ui.Spacer()

		// At most one signature primary action stays directly on the header bar;
		// all other operations and view toggles collapse cleanly into the Actions menu.
		ui.Show(func() bool { return a.inspector.Get().Kind == "Node" }, func() {
			ui.Button(func() string {
				if a.inspector.Get().Unschedulable {
					return a.t("insp.uncordon")
				}
				return a.t("insp.cordon")
			}).Style(s.NoShrink(true)).OnClick(func() {
				ins := a.inspector.Peek()
				if ins.Unschedulable {
					a.confirmUncordonNode(ins.Name)
				} else {
					a.confirmCordonNode(ins.Name)
				}
			})
		})

		ui.Show(func() bool { return a.inspector.Get().CRDTarget != nil }, func() {
			ui.PrimaryButton(a.t("insp.browseInstances")).Style(s.NoShrink(true)).OnClick(func() {
				if target := a.inspector.Peek().CRDTarget; target != nil {
					a.browseCRD(*target)
				}
			})
		})

		ui.Show(func() bool { return a.inspector.Get().Kind == "Gateway" }, func() {
			ui.Button(a.t("insp.viewRoutes")).Style(s.NoShrink(true)).OnClick(func() {
				a.viewGatewayRoutes(a.inspector.Peek().Name)
			})
		})

		ui.Show(func() bool {
			return isCodeEditorTab(a.inspector.Get(), a.insp.tab.Get()) && !cm.isCertCardView()
		}, func() {
			inspIconButton(iconSearch, a.t("common.find"), a.t("insp.findTip"), func() {
				a.insp.editor.Run(editor.Find)
			})
		})

		ui.Show(func() bool {
			return !(a.inspector.Get().Kind == "Pod" && a.insp.tab.Get() == podTabShell)
		}, func() {
			inspIconButton(iconCopy, a.t("common.copy"), a.t("common.copy"), func() {
				ins := a.inspector.Peek()
				tab := a.insp.tab.Peek()
				switch activeInspectorTabKind(ins, tab) {
				case tabKindLogs:
					a.copyText(a.getPodLogsText(), "Pod logs")
				case tabKindEvents:
					a.copyText(formatEventsForCopy(ui.Untrack(filteredResourceEvents)), "Events")
				case tabKindCert:
					certs, _ := kube.ParseTLSSecretCertificates(ins.RawJSON, time.Now())
					a.copyText(formatTLSCertsForCopy(certs), "TLS Certificate")
				case tabKindContainers:
					ctrs := kube.ParsePodContainers(ins.RawJSON)
					var pm kube.PodMetric
					hasM := false
					if m := a.metrics.Peek(); m != nil && m.Available {
						if p, ok := m.Pods[ins.Namespace+"/"+ins.Name]; ok {
							pm, hasM = p, true
						}
					}
					a.copyText(formatContainersForCopy(ctrs, pm, hasM), "Containers")
				case tabKindData:
					if ui.Untrack(cm.isCertCardView) {
						certs := ui.Untrack(func() []kube.TLSCertInfo { return cm.certsMemo.Get().certs })
						a.copyText(formatTLSCertsForCopy(certs), "Certificate")
					} else {
						a.copyText(a.insp.editor.Buffer.String(), "Data")
					}
				default:
					a.copyText(a.insp.editor.Buffer.String(), "YAML")
				}
			})
		})

		ui.Button("").
			Label(a.t("insp.actions")).
			Tooltip(a.t("insp.actionsTip")).
			Style(stIconBtn).
			Children(func() {
				ui.Icon(iconMore).AccessHidden(true).Style(s.Size(14, 14))
			}).
			PopoverMenuButton(func(m *ui.Menu) {
				ins := a.inspector.Get()
				tab := a.insp.tab.Get()
				hasTop := false

				switch ins.Kind {
				case "Pod", "Service":
					m.Item(a.t("menu.portForward")).OnClick(func() {
						cur := a.inspector.Peek()
						a.openPortForwardForResource(cur.Kind, cur.Namespace, cur.Name, cur.RawJSON)
					})
					hasTop = true
				case "Deployment", "StatefulSet":
					cur := a.inspector.Peek()
					gvr := "deployments"
					if ins.Kind == "StatefulSet" {
						gvr = "statefulsets"
					}
					dis, reason := a.actionDisabledReason("patch", "apps", gvr, cur.Namespace, cur.Name)
					m.Item(a.t("insp.scale")).Disabled(dis).Tooltip(reason).OnClick(func() {
						a.openScaleModal(cur.Kind, cur.Namespace, cur.Name, cur.Replicas)
					})
					m.Item(a.t("insp.restart")).Disabled(dis).Tooltip(reason).OnClick(func() {
						a.confirmRestartWorkload(cur.Kind, cur.Namespace, cur.Name)
					})
					hasTop = true
				case "ReplicaSet":
					cur := a.inspector.Peek()
					dis, reason := a.actionDisabledReason("patch", "apps", "replicasets", cur.Namespace, cur.Name)
					m.Item(a.t("insp.scale")).Disabled(dis).Tooltip(reason).OnClick(func() {
						a.openScaleModal(cur.Kind, cur.Namespace, cur.Name, cur.Replicas)
					})
					hasTop = true
				case "DaemonSet":
					cur := a.inspector.Peek()
					dis, reason := a.actionDisabledReason("patch", "apps", "daemonsets", cur.Namespace, cur.Name)
					m.Item(a.t("insp.restart")).Disabled(dis).Tooltip(reason).OnClick(func() {
						a.confirmRestartWorkload(cur.Kind, cur.Namespace, cur.Name)
					})
					hasTop = true
				case "CronJob":
					cur := a.inspector.Peek()
					dis, reason := a.actionDisabledReason("create", "batch", "jobs", cur.Namespace, "")
					m.Item(a.t("menu.triggerJob")).Disabled(dis).Tooltip(reason).OnClick(func() {
						a.triggerCronJobAction(cur.Namespace, cur.Name)
					})
					suspendLbl := a.t("insp.suspend")
					if ins.Suspended {
						suspendLbl = a.t("insp.resume")
					}
					dis2, reason2 := a.actionDisabledReason("patch", "batch", "cronjobs", cur.Namespace, cur.Name)
					m.Item(suspendLbl).Disabled(dis2).Tooltip(reason2).OnClick(func() {
						cur := a.inspector.Peek()
						a.toggleCronJobSuspend(cur.Namespace, cur.Name, !cur.Suspended)
					})
					hasTop = true
				case "Node":
					cur := a.inspector.Peek()
					dis, reason := a.actionDisabledReason("patch", "", "nodes", "", cur.Name)
					cordonLbl := a.t("insp.cordon")
					if ins.Unschedulable {
						cordonLbl = a.t("insp.uncordon")
					}
					m.Item(cordonLbl).Disabled(dis).Tooltip(reason).OnClick(func() {
						cur := a.inspector.Peek()
						if cur.Unschedulable {
							a.confirmUncordonNode(cur.Name)
						} else {
							a.confirmCordonNode(cur.Name)
						}
					})
					hasTop = true
				case "Gateway":
					m.Item(a.t("menu.viewRoutes")).OnClick(func() {
						a.viewGatewayRoutes(a.inspector.Peek().Name)
					})
					hasTop = true
				}
				if ins.CRDTarget != nil {
					m.Item(a.t("insp.browseInstances")).OnClick(func() {
						if target := a.inspector.Peek().CRDTarget; target != nil {
							a.browseCRD(*target)
						}
					})
					hasTop = true
				}
				if ins.Kind != "" && ins.Kind != "Event" && ins.Kind != "HelmRelease" && (ins.RawJSON != "" || a.client != nil) {
					cur := a.inspector.Peek()
					grp, res := rbacGroupResource(cur.APIVersion, cur.Kind)
					if cur.CRInstance != nil {
						grp, res = cur.CRInstance.Group, cur.CRInstance.Plural
					}
					dis, reason := a.actionDisabledReason("patch", grp, res, cur.Namespace, cur.Name)
					m.Item(a.t("common.editYAML")).Disabled(dis).Tooltip(reason).OnClick(func() {
						a.openEditYAMLForInspector()
					})
					hasTop = true
				}
				if ins.Kind != "" && ins.Kind != "HelmRelease" && (ins.RawJSON != "" || ins.FallbackEvent != nil || a.client != nil) {
					m.Item(a.t("common.copyJSON")).OnClick(func() {
						a.copyInspectorJSON()
					})
					hasTop = true
				}

				if isCodeEditorTab(ins, tab) {
					if hasTop {
						m.Separator()
					}
					if isYAMLInspectorTab(ins.Kind, tab) {
						m.Item(a.t("insp.hideManaged")).
							Checked(a.insp.clean.Get()).
							OnClick(func() { a.insp.clean.Set(!a.insp.clean.Peek()) })
					}
					m.Item(a.t("common.wrap")).
						Checked(a.insp.wrap.Get()).
						OnClick(func() { a.insp.wrap.Set(!a.insp.wrap.Peek()) })
					filterActive := a.insp.filterOpen.Get() || strings.TrimSpace(a.insp.filter.Get()) != ""
					m.Item(a.t("insp.filterLines")).
						Checked(filterActive).
						OnClick(func() {
							if a.insp.filterOpen.Peek() || strings.TrimSpace(a.insp.filter.Peek()) != "" {
								a.insp.filter.Set("")
								a.insp.filterOpen.Set(false)
							} else {
								a.insp.filterOpen.Set(true)
							}
						})
					hasTop = true
				}

				if isDeletableKind(ins.Kind) || ins.CRInstance != nil {
					if hasTop {
						m.Separator()
					}
					cur := a.inspector.Peek()
					grp, res := rbacGroupResource(cur.APIVersion, cur.Kind)
					if cur.CRInstance != nil {
						grp, res = cur.CRInstance.Group, cur.CRInstance.Plural
					}
					dis, reason := a.actionDisabledReason("delete", grp, res, cur.Namespace, cur.Name)
					m.Item(a.t("common.delete")).Danger().Disabled(dis).Tooltip(reason).OnClick(func() {
						cur := a.inspector.Peek()
						if cur.CRInstance != nil {
							a.confirmDeleteCRDInstance(*cur.CRInstance)
						} else {
							a.confirmDeleteResourceWithVersion(cur.APIVersion, cur.Kind, cur.Namespace, cur.Name)
						}
					})
				}
			}, ui.PopoverMenuButtonOptions{
				Placement: ui.Placement{Align: s.End},
				Open:      a.insp.actionsOpen,
			})

		inspIconButton(iconClose, a.t("common.close"), a.t("insp.closeTip"), a.closeInspector).
			KeyShortcuts(0, ui.KeyEscape)
	})

	// Contextual slim sub-bar for Pod Logs
	ui.Show(func() bool { return a.inspector.Get().Kind == "Pod" && a.insp.tab.Get() == podTabLogs }, func() {
		ui.Row().Style(stInspSubBar, a.compactWrap()).Children(func() {
			ui.Show(func() bool { return len(a.inspector.Get().Containers) > 1 }, func() {
				ui.Select(a.logs.container, func() []string {
					return a.inspector.Get().Containers
				}).Label(a.t("a11y.container")).Style(s.Width(130)).OnChange(a.loadPodLogs)
			})
			ui.Switch(a.logs.follow, a.t("insp.follow")).
				Disabled(a.logs.prev).
				OnChange(func() {
					if a.logs.follow.Peek() {
						a.loadPodLogs()
					} else {
						a.stopLogStream()
						a.logs.streamLive.Set(false)
					}
				})
			ui.Show(a.logs.streamLive.Get, func() {
				ui.Badge(a.t("insp.live"))
			})
			a.searchField(a.logs.find, a.t("insp.findLogsPh"), a.t("insp.findLogsPh"), s.Width(185)).
				KeyShortcuts(ui.Cmd, ui.KeyF).
				Ref(&a.logs.findEl).
				OnKey(func(e ui.KeyEvent) bool {
					if e.Key != ui.KeyEnter || a.logs.find.Peek() == "" {
						return false
					}
					if e.Mods == ui.Shift {
						a.searchPodLogsPrev()
						return true
					}
					if e.Mods == 0 {
						a.searchPodLogsNext()
						return true
					}
					return false
				})
			ui.Show(func() bool { return a.logs.find.Get() != "" }, func() {
				ui.Badge(func() string {
					st := a.logs.findStatus.Get()
					if st.Total == 0 {
						return "0 / 0"
					}
					return fmt.Sprintf("%d / %d", st.Selected, st.Total)
				})
				inspIconButton(iconChevronUp, a.t("insp.findPrev"), a.t("insp.findPrev"), a.searchPodLogsPrev)
				inspIconButton(iconChevronDown, a.t("insp.findNext"), a.t("insp.findNext"), a.searchPodLogsNext)
			})

			ui.Spacer()

			inspIconButton(iconDownload, a.t("insp.saveLogs"), a.t("insp.saveLogsTip"), a.savePodLogsToFile)
			inspIconButton(iconRefresh, a.t("insp.reload"), a.t("insp.reload"), a.loadPodLogs)

			ui.Button("").
				Label(a.t("insp.options")).
				Tooltip(a.t("insp.logOptionsTip")).
				Style(stIconBtn).
				Children(func() {
					ui.Icon(iconSliders).AccessHidden(true).Style(s.Size(14, 14))
				}).
				PopoverMenuButton(func(m *ui.Menu) {
					curTail := a.logs.tail.Get()
					m.Submenu(fmt.Sprintf("%s (%s)", a.t("insp.tailLines"), curTail), func(sub *ui.Menu) {
						for _, opt := range validTailOptions {
							tailVal := opt
							sub.Item(tailVal).Radio(curTail == tailVal).OnClick(func() {
								a.logs.tail.Set(tailVal)
								a.loadPodLogs()
							})
						}
					})
					m.Item(a.t("insp.timestamps")).
						Checked(a.logs.timestamps.Get()).
						OnClick(func() {
							a.logs.timestamps.Set(!a.logs.timestamps.Peek())
							a.loadPodLogs()
						})
					m.Item(a.t("insp.previous")).
						Checked(a.logs.prev.Get()).
						OnClick(func() {
							next := !a.logs.prev.Peek()
							a.logs.prev.Set(next)
							if next && a.logs.follow.Peek() {
								a.logs.follow.Set(false)
							}
							a.loadPodLogs()
						})
					m.Separator()
					m.Item(a.t("insp.saveLogs")).OnClick(a.savePodLogsToFile)
					m.Item(a.t("insp.reload")).OnClick(a.loadPodLogs)
					m.Item(a.t("insp.clear")).OnClick(a.clearPodLogs)
				}, ui.PopoverMenuButtonOptions{
					Placement: ui.Placement{Align: s.End},
					Open:      a.insp.logOptsOpen,
				})
		})
	})

	shellBlockedReason := func() string {
		return a.inspectedPodShellReason(a.inspector.Get(), a.snapshot.Get())
	}
	shellDisabled := func() bool {
		return shellBlockedReason() != ""
	}

	// Contextual slim sub-bar for Pod Shell
	ui.Show(func() bool { return a.inspector.Get().Kind == "Pod" && a.insp.tab.Get() == podTabShell }, func() {
		ui.Row().Style(stInspSubBar, a.compactWrap()).Children(func() {
			ui.Show(func() bool { return len(a.inspector.Get().Containers) > 1 }, func() {
				ui.Select(a.logs.container, func() []string {
					return a.inspector.Get().Containers
				}).Label(a.t("a11y.container")).Style(s.Width(130)).OnChange(func() {
					if a.exec.sessionID.Peek() > 0 {
						a.startPodExecSession()
					}
				})
			})
			ui.Select(a.exec.shell, validShellOptions).Label(a.t("a11y.shell")).Style(s.Width(135))
			ui.Badge(func() string {
				if a.exec.sessionID.Get() == 0 && shellDisabled() {
					return a.t("insp.shellUnavailable")
				}
				return a.exec.status.Get()
			}).Role(ui.RoleStatus)
			ui.Spacer()
			ui.PrimaryButton(func() string {
				if a.exec.sessionID.Get() > 0 {
					return a.t("insp.reconnect")
				}
				return a.t("insp.connectShell")
			}).Disabled(shellDisabled).OnClick(a.startPodExecSession)
			ui.Show(func() bool { return a.exec.sessionID.Get() > 0 }, func() {
				ui.Button(a.t("insp.disconnect")).OnClick(a.stopPodExecSession)
			})
		})
	})

	// Contextual slim sub-bar for ConfigMap Data key selector
	a.inspectorConfigMapBar(cm)

	// Optional line-filter bar on code editor tabs (only visible when toggled on)
	ui.Show(func() bool {
		return isCodeEditorTab(a.inspector.Get(), a.insp.tab.Get()) &&
			!cm.isCertCardView() &&
			(a.insp.filterOpen.Get() || strings.TrimSpace(a.insp.filter.Get()) != "")
	}, a.inspectorFilterBar)

	// Main inspector content area
	ui.Show(func() bool { return activeInspectorTabKind(a.inspector.Get(), a.insp.tab.Get()) == tabKindEvents }, func() {
		a.inspectorEventsTab(resourceEventsAll, filteredResourceEvents)
	}, func() {
		ui.Show(func() bool { return activeInspectorTabKind(a.inspector.Get(), a.insp.tab.Get()) == tabKindContainers }, func() {
			a.inspectorPodContainersTab()
		}, func() {
			ui.Show(func() bool { return activeInspectorTabKind(a.inspector.Get(), a.insp.tab.Get()) == tabKindCert }, func() {
				a.inspectorTLSCertTab()
			}, func() {
				ui.Show(func() bool { return a.inspector.Get().Kind == "Pod" && a.insp.tab.Get() == podTabShell }, func() {
					ui.DynamicOn(a.exec.sessionID.Get, func(sid int) {
						term := a.exec.currentTerm()

						if sid > 0 && term != nil {
							vtView(term).
								Style(s.Width(s.Fill), s.Grow(1), s.Radius(6), s.BorderWidth(1), s.BorderColor(s.Palette.Border)).
								AutoFocus()
							return
						}

						ui.Column().Style(stCodeBox, s.Align(s.Center), s.Justify(s.Center), s.Gap(10)).Children(func() {
							ui.Text(a.t("insp.shellHeading")).Role(ui.RoleHeading).Level(3).Style(s.FontWeight(s.Semibold))
							ui.Show(func() bool { return a.exec.err.Get() != "" }, func() {
								ui.Text(a.exec.err).Role(ui.RoleAlert).Style(s.TextColor(s.Palette.Danger), s.FontSize(12))
							}, func() {
								ui.Show(shellDisabled, func() {
									ui.Text(shellBlockedReason).Role(ui.RoleAlert).Style(s.TextColor(s.Palette.Warning), s.FontSize(12))
								}, func() {
									ui.Text(a.t("insp.shellHint")).Style(stMuted)
								})
							})
							ui.PrimaryButton(a.t("insp.connectShell")).Disabled(shellDisabled).OnClick(a.startPodExecSession)
						})
					})
				}, func() {
					ui.Show(func() bool { return a.inspector.Get().Kind == "Pod" && a.insp.tab.Get() == podTabLogs }, func() {
						ui.Show(a.logs.loading.Get, func() {
							ui.Column().Role(ui.RoleStatus).Busy(true).Style(stCodeBox, s.Align(s.Center), s.Justify(s.Center), s.Gap(8)).Children(func() {
								ui.Spinner().Label(a.t("loading.podLogs")).Style(s.Size(20, 20))
								ui.Text(a.t("loading.podLogs")).Style(stMuted)
							})
						}, func() {
							ui.Box().Role(ui.RoleLog).Label(a.t("a11y.podLogs")).Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0)).Children(func() {
								ui.DynamicOn(a.logs.termID.Get, func(lid int) {
									logTerm := a.logs.currentTerm()
									if lid > 0 && logTerm != nil {
										vtView(logTerm).
											Style(s.Width(s.Fill), s.Height(s.Fill), s.Radius(6), s.BorderWidth(1), s.BorderColor(s.Palette.Border))
										return
									}
									ui.ScrollView().FollowEnd().Style(stCodeBox).Children(func() {
										ui.Text(a.logs.text).Style(stMono).Selectable().PreserveSpaces()
									})
								})
							})
						})
					}, func() {
						ui.Show(cm.isCertCardView, func() {
							a.renderTLSCertCards(func() []kube.TLSCertInfo { return cm.certsMemo.Get().certs })
						}, func() {
							ui.Show(func() bool { return a.insp.formatting.Get() || a.insp.rawLoading.Get() }, func() {
								ui.Column().Role(ui.RoleStatus).Busy(true).Style(stCodeBox, s.Align(s.Center), s.Justify(s.Center), s.Gap(8)).Children(func() {
									ui.Spinner().Label(a.t("loading.formatting")).Style(s.Size(20, 20))
									ui.Text(a.t("loading.formatting")).Style(stMuted)
								})
							}, func() {
								editor.View(a.insp.editor).Style(stEditorBox, s.Grow(1))
							})
						})
					})
				})
			})
		})
	})
}

func formatEventsForCopy(evts []kube.EventItem) string {
	if len(evts) == 0 {
		return "(no events)"
	}
	var sb strings.Builder
	sb.WriteString("TYPE\tREASON\tAGE\tCOUNT\tSOURCE\tMESSAGE\n")
	for _, ev := range evts {
		src := ev.Source
		if src == "" {
			src = "-"
		}
		fmt.Fprintf(&sb, "%s\t%s\t%s\t%d\t%s\t%s\n", ev.Type, ev.Reason, ev.Age, ev.Count, src, ev.Message)
	}
	return sb.String()
}

func (a *App) inspectorEventsTab(allFn, itemsFn func() []kube.EventItem) {
	// Contextual slim sub-bar for Resource Events
	ui.Row().Style(stInspSubBar, a.compactWrap()).Children(func() {
		ui.Badge(func() string {
			shown := len(itemsFn())
			total := len(allFn())
			if shown != total {
				return fmt.Sprintf("%d / %d", shown, total)
			}
			return fmt.Sprintf("%d", shown)
		})
		ui.Switch(a.insp.eventsWarnOnly, a.t("insp.events.warningsOnly"))
		a.searchField(a.insp.eventsFilter, a.t("insp.events.filterPh"), a.t("a11y.filterLines"), s.Width(205))
		ui.Spacer()
		ui.Button("").
			Label(a.t("insp.events.reload")).
			Tooltip(a.t("insp.events.reload")).
			Busy(a.insp.eventsLoading).
			Style(stIconBtn).
			OnClick(a.loadInspectorEvents).
			Children(func() {
				ui.Show(a.insp.eventsLoading.Get, func() {
					ui.Spinner().AccessHidden(true).Style(s.Size(14, 14))
				}, func() {
					ui.Icon(iconRefresh).AccessHidden(true).Style(s.Size(14, 14))
				})
			})
	})

	ui.Show(func() bool { return a.insp.eventsErr.Get() != "" }, func() {
		ui.Text(a.insp.eventsErr).Role(ui.RoleAlert).Style(s.TextColor(s.Palette.Danger), s.FontSize(12))
	})

	cols := []ui.TableColumn{
		{Title: a.t("col.type"), ID: "type", Width: 108, MinWidth: 85, Sortable: true},
		{Title: a.t("col.reason"), ID: "reason", Width: 145, MinWidth: 95, Sortable: true},
		{Title: a.t("col.count"), ID: "count", Width: 62, MinWidth: 48, Align: s.End, Sortable: true},
		{Title: a.t("col.source"), ID: "source", Width: 145, MinWidth: 90, Sortable: true},
		{Title: a.t("col.message"), ID: "msg", Width: 0, MinWidth: 180, Sortable: true},
		{Title: a.t("col.age"), ID: "age", Width: 65, MinWidth: 50, Align: s.End, Sortable: true},
	}

	ui.Show(func() bool { return len(itemsFn()) > 0 }, func() {
		keyFn := func(ev kube.EventItem) string { return ev.Key }
		tb := ui.Table(itemsFn, keyFn, cols, func(ev kube.EventItem, col int) {
			switch col {
			case 0:
				statusCell(ev.Type)
			case 1:
				if strings.EqualFold(ev.Type, "Warning") {
					cellText(ev.Reason, s.FontWeight(s.Semibold), s.TextColor(s.Palette.Warning))
				} else {
					cellText(ev.Reason, s.FontWeight(s.Medium))
				}
			case 2:
				cellText(fmt.Sprintf("%d", ev.Count), stMono)
			case 3:
				src := ev.Source
				if src == "" {
					src = "-"
				}
				cellText(src, stSmallMute)
			case 4:
				cellText(ev.Message)
			case 5:
				cellText(ev.Age, stMuted)
			}
		}).Label(a.t("a11y.resourceEvents")).RowLabel(func(ev kube.EventItem) string {
			return fmt.Sprintf("%s %s (%dx, %s): %s", ev.Type, ev.Reason, ev.Count, ev.Age, ev.Message)
		}).RoundRows().Sort(a.insp.eventsSort).Select(a.insp.eventsSel).CellMenu(func(m *ui.Menu, ev kube.EventItem, _ int) {
			m.Item(a.t("insp.events.copyMsg")).OnClick(func() {
				a.copyText(ev.Message, "Event message")
			})
			m.Item(a.t("insp.events.copyYAML")).OnClick(func() {
				a.copyEventYAML(ev, a.insp.clean.Peek())
			})
			m.Item(a.t("common.copyJSON")).OnClick(func() {
				a.copyEventJSON(ev)
			})
		}).Style(s.Width(s.Fill), s.Grow(1))
		bindTableVimKeys(tb, itemsFn, keyFn, a.insp.eventsSel, nil)
	}, func() {
		ui.Show(a.insp.eventsLoading.Get, func() {
			ui.Column().Role(ui.RoleStatus).Busy(true).Style(stCodeBox, s.Align(s.Center), s.Justify(s.Center), s.Gap(8)).Children(func() {
				ui.Spinner().Label(a.t("insp.events.loading")).Style(s.Size(20, 20))
				ui.Text(a.t("insp.events.loading")).Style(stMuted)
			})
		}, func() {
			hasFilter := func() bool {
				return a.insp.eventsWarnOnly.Get() || strings.TrimSpace(a.insp.eventsFilter.Get()) != ""
			}
			ui.Column().Style(stCodeBox, s.Align(s.Center), s.Justify(s.Center), s.Gap(8)).Children(func() {
				ui.Icon(iconEvents).AccessHidden(true).Style(s.Size(22, 22), s.TextColor(s.Palette.TextMuted))
				ui.Text(func() string {
					if hasFilter() {
						return a.t("insp.events.emptyFiltered")
					}
					return a.t("insp.events.empty")
				}).Style(stMuted)
				ui.Show(hasFilter, func() {
					ui.Button(a.t("insp.events.clearFilter")).OnClick(func() {
						a.insp.eventsWarnOnly.Set(false)
						a.insp.eventsFilter.Set("")
					})
				})
			})
		})
	})
}

func (a *App) helmInspectorBody() {
	activeHelmDoc := func() (string, *editor.Language, bool) {
		det := a.helmUI.detail.Get()
		if det == nil {
			return a.t("insp.helm.loadingShort"), nil, true
		}
		var (
			raw         string
			lang        *editor.Language
			defaultWrap bool
		)
		switch a.helmUI.inspTab.Get() {
		case 0:
			var sb strings.Builder
			fmt.Fprintf(&sb, "Release:      %s/%s\n", det.Namespace, det.Name)
			fmt.Fprintf(&sb, "Revision:     %d\n", det.Revision)
			fmt.Fprintf(&sb, "Status:       %s\n", det.Status)
			fmt.Fprintf(&sb, "Chart:        %s-%s (AppVersion: %s)\n", det.ChartName, det.ChartVersion, det.AppVersion)
			fmt.Fprintf(&sb, "Last Updated: %s\n", det.Updated)
			fmt.Fprintf(&sb, "Description:  %s\n", det.Description)
			if strings.TrimSpace(det.Notes) != "" {
				sb.WriteString("\n--- NOTES ---\n")
				sb.WriteString(det.Notes)
			}
			raw = sb.String()
			defaultWrap = true
		case 1:
			raw = det.UserValuesYAML
			lang = langYAML
		case 2:
			raw = det.ComputedValuesYAML
			lang = langYAML
		default:
			raw = det.ManifestYAML
			lang = langYAML
		}
		q := a.insp.filter.Get()
		if strings.TrimSpace(q) != "" {
			return filterLines(raw, q), nil, defaultWrap
		}
		return raw, lang, defaultWrap
	}

	resolveHelmDiff := func(det *helm.ReleaseDetail, selRev, mode int) (oldText, newText string, target *helm.RevisionItem) {
		if det == nil {
			return "", "", nil
		}
		for i := range det.History {
			if det.History[i].Revision == selRev {
				target = &det.History[i]
				break
			}
		}
		if target == nil {
			return "", "", nil
		}
		if mode == 0 {
			return target.UserValuesYAML, det.UserValuesYAML, target
		}
		return target.ManifestYAML, det.ManifestYAML, target
	}

	ui.Effect(func() {
		if a.inspector.Get().Kind != "HelmRelease" {
			return
		}
		tab := a.helmUI.inspTab.Get()
		if tab < 4 {
			text, lang, defaultWrap := activeHelmDoc()
			syncEditorBuffer(a.helmUI.editor, text, lang, defaultWrap || a.insp.wrap.Get())
			return
		}
		det := a.helmUI.detail.Get()
		selRev := a.helmUI.diffRev.Get()
		mode := a.helmUI.diffMode.Get()
		expand := a.helmUI.diffExpand.Get()
		wrap := a.insp.wrap.Get()
		oldText, newText, target := resolveHelmDiff(det, selRev, mode)
		if target == nil {
			syncDiffBuffers(a.helmUI.diffEditor, "", "", langYAML, true, wrap)
			return
		}
		syncDiffBuffers(a.helmUI.diffEditor, oldText, newText, langYAML, expand, wrap)
		a.helmUI.diffHunkIdx.Set(0)
	})

	ui.Watch(a.helmUI.inspTab.Get, func(_, _ int) {
		a.helmUI.editor.ScrollTo(0)
	})

	// Lazily load Helm revision history only when entering the History & Diff tab.
	ui.Watch(func() string {
		ins := a.inspector.Get()
		det := a.helmUI.detail.Get()
		if !ins.Open || ins.Kind != "HelmRelease" || a.helmUI.inspTab.Get() != 4 || det == nil || len(det.History) > 0 {
			return ""
		}
		return det.Namespace + "/" + det.Name
	}, func(relKey, _ string) {
		if relKey != "" {
			a.loadHelmHistory()
		}
	})

	// Compact single-row Helm inspector header
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(6)).Children(func() {
		ui.Text(func() string { return a.inspector.Get().Title }).
			Role(ui.RoleHeading).Level(2).
			Style(s.FontSize(13), s.FontWeight(s.Bold), s.MaxWidth(210), s.SingleLine(true)).
			TooltipTruncated()
		ui.Badge(func() string {
			det := a.helmUI.detail.Get()
			if det == nil {
				return "..."
			}
			return fmt.Sprintf("r%d · %s", det.Revision, det.Status)
		})

		ui.Segmented(a.helmUI.inspTab,
			a.t("insp.helm.notesInfo"),
			a.t("insp.helm.valuesUser"),
			a.t("insp.helm.valuesAll"),
			a.t("insp.helm.manifest"),
			a.t("insp.helm.historyDiff"),
		).Label(a.t("a11y.inspectorTabs"))

		ui.Spacer()

		ui.Show(func() bool { return a.helmUI.inspTab.Get() < 4 }, func() {
			inspIconButton(iconSearch, a.t("common.find"), a.t("insp.findTip"), func() {
				a.helmUI.editor.Run(editor.Find)
			})
			inspIconButton(iconCopy, a.t("common.copy"), a.t("common.copy"), func() {
				a.copyText(a.helmUI.editor.Buffer.String(), "Helm")
			})
		})

		ui.Button("").
			Label(a.t("insp.actions")).
			Tooltip(a.t("insp.actionsTip")).
			Style(stIconBtn).
			Children(func() {
				ui.Icon(iconMore).AccessHidden(true).Style(s.Size(14, 14))
			}).
			PopoverMenuButton(func(m *ui.Menu) {
				ins := a.inspector.Peek()
				dis, reason := a.actionDisabledReason("update", "", "secrets", ins.Namespace, "")
				m.Item(a.t("insp.helm.upgrade")).Disabled(dis).Tooltip(reason).OnClick(func() {
					vals := ""
					if det := a.helmUI.detail.Peek(); det != nil {
						vals = det.UserValuesYAML
					}
					a.openUpgradeReleaseModal(ins.Namespace, ins.Name, vals)
				})
				if a.helmUI.inspTab.Get() < 4 {
					m.Separator()
					m.Item(a.t("common.wrap")).
						Checked(a.insp.wrap.Get()).
						OnClick(func() { a.insp.wrap.Set(!a.insp.wrap.Peek()) })
					filterActive := a.insp.filterOpen.Get() || strings.TrimSpace(a.insp.filter.Get()) != ""
					m.Item(a.t("insp.filterLines")).
						Checked(filterActive).
						OnClick(func() {
							if a.insp.filterOpen.Peek() || strings.TrimSpace(a.insp.filter.Peek()) != "" {
								a.insp.filter.Set("")
								a.insp.filterOpen.Set(false)
							} else {
								a.insp.filterOpen.Set(true)
							}
						})
				}
				m.Separator()
				dis2, reason2 := a.actionDisabledReason("delete", "", "secrets", ins.Namespace, "")
				m.Item(a.t("insp.helm.uninstall")).Danger().Disabled(dis2).Tooltip(reason2).OnClick(func() {
					a.confirmUninstallHelm(ins.Namespace, ins.Name)
				})
			}, ui.PopoverMenuButtonOptions{
				Placement: ui.Placement{Align: s.End},
				Open:      a.insp.actionsOpen,
			})

		inspIconButton(iconClose, a.t("common.close"), a.t("insp.closeTip"), a.closeInspector).
			KeyShortcuts(0, ui.KeyEscape)
	})

	// Optional line-filter bar for Helm text tabs
	ui.Show(func() bool {
		return a.helmUI.inspTab.Get() < 4 && (a.insp.filterOpen.Get() || strings.TrimSpace(a.insp.filter.Get()) != "")
	}, a.inspectorFilterBar)

	ui.Show(func() bool {
		return a.helmUI.loading.Get() || (a.helmUI.inspTab.Get() == 4 && a.helmUI.histLoading.Get())
	}, func() {
		ui.Row().Role(ui.RoleStatus).Busy(true).Style(s.Padding(12), s.Gap(8), s.Align(s.Center)).Children(func() {
			ui.Spinner().Label(a.t("insp.helm.loading")).Style(s.Size(16, 16))
			ui.Text(a.t("insp.helm.loading")).Style(stMuted)
		})
	}, func() {
		ui.Show(func() bool { return a.helmUI.inspTab.Get() == 4 }, func() {
			ui.Row().Style(s.Width(s.Fill), s.Grow(1), s.Gap(8)).Children(func() {
				ui.ScrollView().Style(s.Width(235), s.Height(s.Fill), s.Background(s.Palette.Background), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Radius(6), s.Padding(6)).Children(func() {
					ui.Column().
						Role(ui.RoleListBox).
						Label(a.t("a11y.helmRevisions")).
						FocusGroup(ui.Vertical).
						Style(s.Width(s.Fill), s.Gap(4)).
						Children(func() {
							ui.For(func() []helm.RevisionItem {
								det := a.helmUI.detail.Get()
								if det == nil {
									return nil
								}
								return det.History
							}, func(rv helm.RevisionItem) int { return rv.Revision }, func(rv helm.RevisionItem) {
								isSel := func() bool { return a.helmUI.diffRev.Get() == rv.Revision }
								selectRev := func() { a.helmUI.diffRev.Set(rv.Revision) }
								ui.Row().Style(s.Dynamic(func() s.Attr {
									if isSel() {
										return stNavAct
									}
									return stNavItem
								})).Children(func() {
									ui.Column().
										Role(ui.RoleOption).
										Focusable().
										AccessSelected(isSel).
										Style(s.Grow(1), s.Gap(2), s.Cursor(s.CursorPointer)).
										OnClick(selectRev).
										OnKey(onActivateKey(selectRev)).
										Children(func() {
											ui.Text(a.tf("insp.helm.revRow", rv.Revision, rv.Status)).Style(s.FontSize(12), s.FontWeight(s.Semibold), s.SingleLine(true))
											ui.Text(rv.Chart+" · "+rv.Description).Style(s.FontSize(11), s.SingleLine(true)).TooltipTruncated()
										})
									ui.Button(a.t("insp.helm.rollback")).
										Label(a.tf("a11y.rollbackRev", rv.Revision)).
										Style(s.TextColor(s.Palette.Text), s.NoShrink(true)).
										Disabled(func() bool {
											ins := a.inspector.Peek()
											dis, _ := a.actionDisabledReason("update", "", "secrets", ins.Namespace, "")
											return dis
										}).
										OnClick(func() {
											ins := a.inspector.Peek()
											a.confirmRollbackHelm(ins.Namespace, ins.Name, rv.Revision)
										})
								})
							})
						})
				})

				ui.Column().Style(s.Grow(1), s.Height(s.Fill), s.Gap(6)).Children(func() {
					ui.Row().Style(stInspSubBar, a.compactWrap()).Children(func() {
						ui.Segmented(a.helmUI.diffMode, a.t("insp.helm.diffValues"), a.t("insp.helm.diffManifest")).
							Label(a.t("a11y.diffTarget"))
						ui.Segmented(a.helmUI.diffLayout, a.t("insp.helm.split"), a.t("insp.helm.unified")).
							Label(a.t("a11y.diffLayout"))

						ui.Text(func() string {
							det := a.helmUI.detail.Get()
							if det == nil {
								return ""
							}
							return a.tf("insp.helm.revCompare", a.helmUI.diffRev.Get(), det.Revision)
						}).Style(stSmallMute, s.SingleLine(true))

						ui.Badge(func() string {
							if a.helmUI.diffEditor.Comparing() {
								return a.t("insp.helm.comparing")
							}
							added, deleted := a.helmUI.diffEditor.Stats()
							if added == 0 && deleted == 0 {
								return a.t("insp.helm.identical")
							}
							return fmt.Sprintf("+%d  -%d", added, deleted)
						})

						ui.Spacer()

						ui.Button(a.t("insp.helm.prevHunk")).
							Label(a.t("insp.helm.prevHunkTip")).
							Style(stIconBtn).
							Disabled(func() bool { return len(a.helmUI.diffEditor.Hunks()) == 0 }).
							OnClick(func() {
								hunks := a.helmUI.diffEditor.Hunks()
								if len(hunks) == 0 {
									return
								}
								idx := a.helmUI.diffHunkIdx.Peek() - 1
								if idx < 0 {
									idx = len(hunks) - 1
								}
								a.helmUI.diffHunkIdx.Set(idx)
								a.helmUI.diffEditor.GoToHunk(idx)
							}).Tooltip(a.t("insp.helm.prevHunkTip"))

						ui.Button(a.t("insp.helm.nextHunk")).
							Label(a.t("insp.helm.nextHunkTip")).
							Style(stIconBtn).
							Disabled(func() bool { return len(a.helmUI.diffEditor.Hunks()) == 0 }).
							OnClick(func() {
								hunks := a.helmUI.diffEditor.Hunks()
								if len(hunks) == 0 {
									return
								}
								idx := (a.helmUI.diffHunkIdx.Peek() + 1) % len(hunks)
								a.helmUI.diffHunkIdx.Set(idx)
								a.helmUI.diffEditor.GoToHunk(idx)
							}).Tooltip(a.t("insp.helm.nextHunkTip"))

						inspIconButton(iconSearch, a.t("common.find"), a.t("insp.findTip"), func() {
							a.helmUI.diffEditor.Run(editor.Find)
						})

						ui.Button("").
							Label(a.t("insp.options")).
							Tooltip(a.t("insp.diffOptionsTip")).
							Style(stIconBtn).
							Children(func() {
								ui.Icon(iconMore).AccessHidden(true).Style(s.Size(14, 14))
							}).
							PopoverMenuButton(func(m *ui.Menu) {
								m.Item(a.t("insp.helm.expandAll")).
									Checked(a.helmUI.diffExpand.Get()).
									OnClick(func() { a.helmUI.diffExpand.Set(!a.helmUI.diffExpand.Peek()) })
								m.Item(a.t("common.wrap")).
									Checked(a.insp.wrap.Get()).
									OnClick(func() { a.insp.wrap.Set(!a.insp.wrap.Peek()) })
								m.Separator()
								m.Item(a.t("insp.helm.copyPatch")).OnClick(func() {
									det := a.helmUI.detail.Peek()
									selRev := a.helmUI.diffRev.Peek()
									mode := a.helmUI.diffMode.Peek()
									oldText, newText, target := resolveHelmDiff(det, selRev, mode)
									if target == nil || det == nil {
										return
									}
									suffix := "values.yaml"
									if mode != 0 {
										suffix = "manifest.yaml"
									}
									patch := helm.UnifiedDiff(
										fmt.Sprintf("revision-%d %s", target.Revision, suffix),
										fmt.Sprintf("revision-%d %s", det.Revision, suffix),
										oldText,
										newText,
									)
									a.copyText(patch, "diff patch")
								})
							}, ui.PopoverMenuButtonOptions{
								Placement: ui.Placement{Align: s.End},
								Open:      a.insp.diffOptsOpen,
							})
					})

					ui.DynamicOn(a.helmUI.diffLayout.Get, func(layout int) {
						if layout == 1 {
							a.helmUI.diffEditor.Layout = editor.DiffUnified
						} else {
							a.helmUI.diffEditor.Layout = editor.DiffSplit
						}
						editor.DiffView(a.helmUI.diffEditor).Style(stEditorBox, s.Grow(1))
					})
				})
			})
		}, func() {
			editor.View(a.helmUI.editor).Style(stEditorBox, s.Grow(1))
		})
	})
}
