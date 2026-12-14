package app

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/skyline75489/kubenaut/internal/helm"
	"github.com/skyline75489/kubenaut/internal/kube"

	"github.com/egoist/mygo/plugins/terminal"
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
	tabKindData
	tabKindCert
	tabKindEvents
)

const (
	// Universal YAML tab index across all Kubernetes resources.
	inspTabYAML = 0

	// Pod-specific tabs: YAML · Logs · Shell · Events
	podTabLogs  = 1
	podTabShell = 2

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
		return []inspectorTabKind{tabKindYAML, tabKindLogs, tabKindShell, tabKindEvents}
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
	ui.Row().Style(stInspSubBar).Children(func() {
		ui.Icon(iconFilter).AccessHidden(true).Style(s.Size(13, 13), s.TextColor(s.Palette.TextMuted), s.NoShrink(true))
		a.searchField(a.inspFilter, a.t("insp.filterLinesPh"), a.t("a11y.filterLines"), s.Grow(1), s.MaxWidth(300))
		ui.Spacer()
		inspIconButton(iconClose, a.t("common.close"), a.t("common.close"), func() {
			a.inspFilter.Set("")
			a.inspFilterOpen.Set(false)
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
				lang, _ = detectDataLanguage(matched.Key, matched.Value)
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
	ui.Watch(a.podLogFind.Get, func(q, _ string) {
		a.searchPodLogs(q)
	})

	type cmEntriesSnap struct {
		raw     string
		entries []kube.ConfigMapEntry
	}
	cmEntriesMemo := ui.NewMemoFunc(func() *cmEntriesSnap {
		ins := a.inspector.Get()
		if !ins.Open || ins.Kind != "ConfigMap" || ins.RawJSON == "" {
			return &cmEntriesSnap{}
		}
		return &cmEntriesSnap{
			raw:     ins.RawJSON,
			entries: kube.ExtractConfigMapEntries(ins.RawJSON),
		}
	}, func(x, y *cmEntriesSnap) bool {
		return x != nil && y != nil && x.raw == y.raw && len(x.entries) == len(y.entries)
	})

	cmAllKeysLabel := func(entries []kube.ConfigMapEntry) string {
		return a.tf("insp.cm.allKeys", len(entries))
	}

	// Keep cmSelectedKey aligned to a valid key whenever a ConfigMap's data loads or changes.
	ui.Effect(func() {
		entries := cmEntriesMemo.Get().entries
		if len(entries) == 0 {
			if a.cmSelectedKey.Peek() != "" {
				a.cmSelectedKey.Set("")
			}
			return
		}
		cur := a.cmSelectedKey.Peek()
		allLbl := cmAllKeysLabel(entries)
		if cur == allLbl && len(entries) > 1 {
			return
		}
		for _, e := range entries {
			if e.Key == cur {
				return
			}
		}
		a.cmSelectedKey.Set(entries[0].Key)
		a.cmCertViewMode.Set(0)
	})

	activeCMEntry := func() *kube.ConfigMapEntry {
		entries := cmEntriesMemo.Get().entries
		if len(entries) == 0 {
			return nil
		}
		sel := a.cmSelectedKey.Get()
		if len(entries) > 1 && sel == cmAllKeysLabel(entries) {
			return nil
		}
		for i := range entries {
			if entries[i].Key == sel {
				return &entries[i]
			}
		}
		return &entries[0]
	}

	type cmCertSnap struct {
		key   string
		val   string
		certs []kube.TLSCertInfo
	}
	cmCertsMemo := ui.NewMemoFunc(func() *cmCertSnap {
		ins := a.inspector.Get()
		if !ins.Open || ins.Kind != "ConfigMap" || activeInspectorTabKind(ins, a.inspTab.Get()) != tabKindData {
			return &cmCertSnap{}
		}
		entry := activeCMEntry()
		if entry == nil || entry.Binary || !kube.IsCertificateKeyName(entry.Key) {
			return &cmCertSnap{}
		}
		// Best-effort X.509 parsing: silently returns empty on non-cert PEMs (keys/CSRs/invalid).
		certs, err := kube.ParsePEMCertificates(entry.Key, []byte(entry.Value), time.Now())
		if err != nil || len(certs) == 0 {
			return &cmCertSnap{key: entry.Key, val: entry.Value}
		}
		return &cmCertSnap{key: entry.Key, val: entry.Value, certs: certs}
	}, func(x, y *cmCertSnap) bool {
		return x != nil && y != nil && x.key == y.key && x.val == y.val && len(x.certs) == len(y.certs)
	})

	isCMCertCardView := func() bool {
		ins := a.inspector.Get()
		if !ins.Open || ins.Kind != "ConfigMap" || activeInspectorTabKind(ins, a.inspTab.Get()) != tabKindData {
			return false
		}
		return len(cmCertsMemo.Get().certs) > 0 && a.cmCertViewMode.Get() == 0
	}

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
		tab := a.inspTab.Get()
		clean := a.inspClean.Get()
		reveal := a.secretReveal.Get()
		query := a.inspFilter.Get()
		wrap := a.inspWrap.Get()
		cmKey := ""
		if ins.Kind == "ConfigMap" && activeInspectorTabKind(ins, tab) == tabKindData {
			if e := activeCMEntry(); e != nil {
				cmKey = e.Key
			}
		}
		if !ins.Open || ins.Kind == "HelmRelease" || !isCodeEditorTab(ins, tab) {
			a.inspFormatting.Set(false)
			lastFmtKey = inspFmtKey{}
			hasLastFmt = false
			return
		}
		if ins.RawJSON == "" {
			a.inspFormatting.Set(false)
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
			if a.inspEditor.SoftWrap != wrap {
				a.inspEditor.SoftWrap = wrap
				a.inspEditor.Refresh()
			}
			return
		}
		lastFmtKey = fk
		hasLastFmt = true
		seq := a.inspFormatSeq.Add(1)
		if len(ins.RawJSON) <= 32*1024 {
			a.inspFormatting.Set(false)
			text, lang := formatInspectorDoc(ins.Kind, tab, ins.RawJSON, clean, reveal, query, cmKey)
			syncEditorBuffer(a.inspEditor, text, lang, wrap)
			return
		}
		a.inspFormatting.Set(true)
		kind, rawJSON := ins.Kind, ins.RawJSON
		go func() {
			text, lang := formatInspectorDoc(kind, tab, rawJSON, clean, reveal, query, cmKey)
			a.postUI(func() {
				if a.inspFormatSeq.Load() != seq {
					return
				}
				syncEditorBuffer(a.inspEditor, text, lang, a.inspWrap.Peek())
				a.inspFormatting.Set(false)
			})
		}()
	})

	ui.Watch(a.inspTab.Get, func(_, _ int) {
		a.inspEditor.ScrollTo(0)
	})

	// Lazily load/stream Pod logs only when entering the Pod Logs tab.
	ui.Watch(func() string {
		ins := a.inspector.Get()
		if !ins.Open || ins.Kind != "Pod" || a.inspTab.Get() != podTabLogs {
			return ""
		}
		return ins.Namespace + "|" + ins.Name
	}, func(podKey, _ string) {
		if podKey != "" && a.podLogsLoaded != podKey {
			a.podLogsLoaded = podKey
			a.loadPodLogs()
		}
	})

	// Lazily query resource-scoped Events from the API server the first time the
	// user enters the Events tab for a resource (merging with live Watch events).
	ui.Watch(func() string {
		ins := a.inspector.Get()
		if !ins.Open || activeInspectorTabKind(ins, a.inspTab.Get()) != tabKindEvents {
			return ""
		}
		return ins.Kind + "|" + ins.Namespace + "|" + ins.Name
	}, func(resKey, _ string) {
		if resKey != "" && a.inspEventsLoaded != resKey {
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
		apiEvts := a.inspEvents.Get()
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
		warnOnly := a.inspEventsWarnOnly.Get()
		rawQ := a.inspEventsFilter.Get()
		ord := a.inspEventsSort.Get()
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
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(6)).Children(func() {
		ui.Text(func() string { return a.inspector.Get().Title }).
			Role(ui.RoleHeading).Level(2).
			Style(s.FontSize(13), s.FontWeight(s.Bold), s.MaxWidth(240), s.SingleLine(true)).
			TooltipTruncated()

		ui.Show(func() bool { return a.inspector.Get().Kind == "Pod" }, func() {
			ui.Segmented(a.inspTab, a.t("insp.tab.yaml"), a.t("insp.tab.logs"), a.t("insp.tab.shell"), a.t("insp.tab.events")).
				Label(a.t("a11y.inspectorTabs"))
		})

		ui.Show(func() bool {
			ins := a.inspector.Get()
			return ins.Kind == "Secret" && !isTLSSecretInspector(ins)
		}, func() {
			ui.Segmented(a.inspTab, a.t("insp.tab.yaml"), a.t("insp.tab.data"), a.t("insp.tab.events")).
				Label(a.t("a11y.inspectorTabs"))
			ui.Show(func() bool { return a.inspTab.Get() == dataTabIndex }, func() {
				ui.Switch(a.secretReveal, a.t("insp.revealValues"))
			})
		})

		ui.Show(func() bool { return isTLSSecretInspector(a.inspector.Get()) }, func() {
			ui.Segmented(a.inspTab, a.t("insp.tab.yaml"), a.t("insp.tab.data"), a.t("insp.tab.cert"), a.t("insp.tab.events")).
				Label(a.t("a11y.inspectorTabs"))
			ui.Show(func() bool { return a.inspTab.Get() == dataTabIndex }, func() {
				ui.Switch(a.secretReveal, a.t("insp.revealValues"))
			})
		})

		ui.Show(func() bool { return a.inspector.Get().Kind == "ConfigMap" }, func() {
			ui.Segmented(a.inspTab, a.t("insp.tab.yaml"), a.t("insp.tab.data"), a.t("insp.tab.events")).
				Label(a.t("a11y.inspectorTabs"))
		})

		ui.Show(func() bool { return !hasCustomInspectorTabs(a.inspector.Get().Kind) && a.inspector.Get().Kind != "Event" }, func() {
			ui.Segmented(a.inspTab, a.t("insp.tab.yaml"), a.t("insp.tab.events")).
				Label(a.t("a11y.inspectorTabs"))
		})

		ui.Show(func() bool {
			ins := a.inspector.Get()
			return hasInspectorEventsTab(ins) && activeInspectorTabKind(ins, a.inspTab.Get()) != tabKindEvents && resourceWarningCount() > 0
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
						a.inspTab.Set(idx)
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
			return isCodeEditorTab(a.inspector.Get(), a.inspTab.Get()) && !isCMCertCardView()
		}, func() {
			inspIconButton(iconSearch, a.t("common.find"), a.t("insp.findTip"), func() {
				a.inspEditor.Run(editor.Find)
			})
		})

		ui.Show(func() bool {
			return !(a.inspector.Get().Kind == "Pod" && a.inspTab.Get() == podTabShell)
		}, func() {
			inspIconButton(iconCopy, a.t("common.copy"), a.t("common.copy"), func() {
				ins := a.inspector.Peek()
				tab := a.inspTab.Peek()
				switch activeInspectorTabKind(ins, tab) {
				case tabKindLogs:
					a.copyText(a.getPodLogsText(), "Pod logs")
				case tabKindEvents:
					a.copyText(formatEventsForCopy(ui.Untrack(filteredResourceEvents)), "Events")
				case tabKindCert:
					certs, _ := kube.ParseTLSSecretCertificates(ins.RawJSON, time.Now())
					a.copyText(formatTLSCertsForCopy(certs), "TLS Certificate")
				case tabKindData:
					if ui.Untrack(isCMCertCardView) {
						certs := ui.Untrack(func() []kube.TLSCertInfo { return cmCertsMemo.Get().certs })
						a.copyText(formatTLSCertsForCopy(certs), "Certificate")
					} else {
						a.copyText(a.inspEditor.Buffer.String(), "Data")
					}
				default:
					a.copyText(a.inspEditor.Buffer.String(), "YAML")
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
				tab := a.inspTab.Get()
				hasTop := false

				switch ins.Kind {
				case "Pod", "Service":
					m.Item(a.t("menu.portForward")).OnClick(func() {
						cur := a.inspector.Peek()
						a.openPortForwardForResource(cur.Kind, cur.Namespace, cur.Name, cur.RawJSON)
					})
					hasTop = true
				case "Deployment", "StatefulSet":
					m.Item(a.t("insp.scale")).OnClick(func() {
						cur := a.inspector.Peek()
						a.openScaleModal(cur.Kind, cur.Namespace, cur.Name, cur.Replicas)
					})
					m.Item(a.t("insp.restart")).OnClick(func() {
						cur := a.inspector.Peek()
						a.confirmRestartWorkload(cur.Kind, cur.Namespace, cur.Name)
					})
					hasTop = true
				case "ReplicaSet":
					m.Item(a.t("insp.scale")).OnClick(func() {
						cur := a.inspector.Peek()
						a.openScaleModal(cur.Kind, cur.Namespace, cur.Name, cur.Replicas)
					})
					hasTop = true
				case "DaemonSet":
					m.Item(a.t("insp.restart")).OnClick(func() {
						cur := a.inspector.Peek()
						a.confirmRestartWorkload(cur.Kind, cur.Namespace, cur.Name)
					})
					hasTop = true
				case "CronJob":
					m.Item(a.t("menu.triggerJob")).OnClick(func() {
						cur := a.inspector.Peek()
						a.triggerCronJobAction(cur.Namespace, cur.Name)
					})
					suspendLbl := a.t("insp.suspend")
					if ins.Suspended {
						suspendLbl = a.t("insp.resume")
					}
					m.Item(suspendLbl).OnClick(func() {
						cur := a.inspector.Peek()
						a.toggleCronJobSuspend(cur.Namespace, cur.Name, !cur.Suspended)
					})
					hasTop = true
				case "Node":
					cordonLbl := a.t("insp.cordon")
					if ins.Unschedulable {
						cordonLbl = a.t("insp.uncordon")
					}
					m.Item(cordonLbl).OnClick(func() {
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
					m.Item(a.t("common.editYAML")).OnClick(func() {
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
							Checked(a.inspClean.Get()).
							OnClick(func() { a.inspClean.Set(!a.inspClean.Peek()) })
					}
					m.Item(a.t("common.wrap")).
						Checked(a.inspWrap.Get()).
						OnClick(func() { a.inspWrap.Set(!a.inspWrap.Peek()) })
					filterActive := a.inspFilterOpen.Get() || strings.TrimSpace(a.inspFilter.Get()) != ""
					m.Item(a.t("insp.filterLines")).
						Checked(filterActive).
						OnClick(func() {
							if a.inspFilterOpen.Peek() || strings.TrimSpace(a.inspFilter.Peek()) != "" {
								a.inspFilter.Set("")
								a.inspFilterOpen.Set(false)
							} else {
								a.inspFilterOpen.Set(true)
							}
						})
					hasTop = true
				}

				if isDeletableKind(ins.Kind) || ins.CRInstance != nil {
					if hasTop {
						m.Separator()
					}
					m.Item(a.t("common.delete")).Danger().OnClick(func() {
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
				Open:      a.inspActionsOpen,
			})

		inspIconButton(iconClose, a.t("common.close"), a.t("insp.closeTip"), a.closeInspector).
			KeyShortcuts(0, ui.KeyEscape)
	})

	// Contextual slim sub-bar for Pod Logs
	ui.Show(func() bool { return a.inspector.Get().Kind == "Pod" && a.inspTab.Get() == podTabLogs }, func() {
		ui.Row().Style(stInspSubBar).Children(func() {
			ui.Show(func() bool { return len(a.inspector.Get().Containers) > 1 }, func() {
				ui.Select(a.podContainer, func() []string {
					return a.inspector.Get().Containers
				}).Label(a.t("a11y.container")).Style(s.Width(130)).OnChange(a.loadPodLogs)
			})
			ui.Switch(a.podFollow, a.t("insp.follow")).
				Disabled(a.podPrevLogs).
				OnChange(func() {
					if a.podFollow.Peek() {
						a.loadPodLogs()
					} else {
						a.stopLogStream()
						a.podStreamLive.Set(false)
					}
				})
			ui.Show(a.podStreamLive.Get, func() {
				ui.Badge(a.t("insp.live"))
			})
			a.searchField(a.podLogFind, a.t("insp.findLogsPh"), a.t("insp.findLogsPh"), s.Width(185))
			ui.Show(func() bool { return a.podLogFind.Get() != "" }, func() {
				ui.Badge(func() string {
					st := a.podLogFindStatus.Get()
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
					curTail := a.podTail.Get()
					m.Submenu(fmt.Sprintf("%s (%s)", a.t("insp.tailLines"), curTail), func(sub *ui.Menu) {
						for _, opt := range validTailOptions {
							tailVal := opt
							sub.Item(tailVal).Radio(curTail == tailVal).OnClick(func() {
								a.podTail.Set(tailVal)
								a.loadPodLogs()
							})
						}
					})
					m.Item(a.t("insp.timestamps")).
						Checked(a.podTimestamps.Get()).
						OnClick(func() {
							a.podTimestamps.Set(!a.podTimestamps.Peek())
							a.loadPodLogs()
						})
					m.Item(a.t("insp.previous")).
						Checked(a.podPrevLogs.Get()).
						OnClick(func() {
							next := !a.podPrevLogs.Peek()
							a.podPrevLogs.Set(next)
							if next && a.podFollow.Peek() {
								a.podFollow.Set(false)
							}
							a.loadPodLogs()
						})
					m.Separator()
					m.Item(a.t("insp.saveLogs")).OnClick(a.savePodLogsToFile)
					m.Item(a.t("insp.reload")).OnClick(a.loadPodLogs)
					m.Item(a.t("insp.clear")).OnClick(a.clearPodLogs)
				}, ui.PopoverMenuButtonOptions{
					Placement: ui.Placement{Align: s.End},
					Open:      a.inspLogOptsOpen,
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
	ui.Show(func() bool { return a.inspector.Get().Kind == "Pod" && a.inspTab.Get() == podTabShell }, func() {
		ui.Row().Style(stInspSubBar).Children(func() {
			ui.Show(func() bool { return len(a.inspector.Get().Containers) > 1 }, func() {
				ui.Select(a.podContainer, func() []string {
					return a.inspector.Get().Containers
				}).Label(a.t("a11y.container")).Style(s.Width(130)).OnChange(func() {
					if a.execSessionID.Peek() > 0 {
						a.startPodExecSession()
					}
				})
			})
			ui.Select(a.execShell, validShellOptions).Label(a.t("a11y.shell")).Style(s.Width(135))
			ui.Badge(func() string {
				if a.execSessionID.Get() == 0 && shellDisabled() {
					return a.t("insp.shellUnavailable")
				}
				return a.execStatus.Get()
			}).Role(ui.RoleStatus)
			ui.Spacer()
			ui.PrimaryButton(func() string {
				if a.execSessionID.Get() > 0 {
					return a.t("insp.reconnect")
				}
				return a.t("insp.connectShell")
			}).Disabled(shellDisabled).OnClick(a.startPodExecSession)
			ui.Show(func() bool { return a.execSessionID.Get() > 0 }, func() {
				ui.Button(a.t("insp.disconnect")).OnClick(a.stopPodExecSession)
			})
		})
	})

	// Contextual slim sub-bar for ConfigMap Data key selector
	ui.Show(func() bool {
		ins := a.inspector.Get()
		return ins.Kind == "ConfigMap" && activeInspectorTabKind(ins, a.inspTab.Get()) == tabKindData && len(cmEntriesMemo.Get().entries) > 0
	}, func() {
		ui.Row().Style(stInspSubBar).Children(func() {
			ui.Text(a.t("insp.cm.key")).Style(stSmallMute, s.NoShrink(true))

			selectCMKey := func(k string) {
				a.cmSelectedKey.Set(k)
				a.cmCertViewMode.Set(0)
				a.cmKeyPickerOpen.Set(false)
				a.inspEditor.ScrollTo(0)
			}

			keyAnchor := ui.Button("").
				Label(func() string {
					return a.t("a11y.cmKeySelect") + ": " + a.cmSelectedKey.Get()
				}).
				HasPopup(ui.PopupListBox).
				Expanded(a.cmKeyPickerOpen).
				Style(s.MinWidth(140), s.MaxWidth(320), s.Shrink(1)).
				OnClick(func() {
					next := !a.cmKeyPickerOpen.Peek()
					if next {
						a.cmKeySearch.Set("")
					}
					a.cmKeyPickerOpen.Set(next)
				}).
				Children(func() {
					ui.Row().Style(s.Align(s.Center), s.Gap(6), s.MinWidth(0)).Children(func() {
						ui.Text(a.cmSelectedKey).Style(s.FontSize(12), s.FontWeight(s.Medium), s.SingleLine(true), s.MinWidth(0), s.Grow(1)).TooltipTruncated()
						ui.Show(func() bool { return len(cmEntriesMemo.Get().entries) > 1 }, func() {
							ui.Badge(func() string { return fmt.Sprintf("%d", len(cmEntriesMemo.Get().entries)) })
						})
						ui.Icon(iconChevronDown).AccessHidden(true).Style(s.Size(12, 12), s.TextColor(s.Palette.TextMuted), s.NoShrink(true))
					})
				})

			ui.Popover(keyAnchor, a.cmKeyPickerOpen, func(panel ui.Element) {
				panel.Label(a.t("a11y.cmKeySelect")).Style(
					s.Width(340),
					s.MaxWidth(s.Percent(90)),
					s.Padding(8),
					s.Gap(6),
					s.Radius(10),
					s.Background(s.Palette.Surface),
					s.BorderWidth(1),
					s.BorderColor(s.Palette.Border),
				)

				ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
					// Search box when ConfigMap has many keys (> 8)
					ui.Show(func() bool { return len(cmEntriesMemo.Get().entries) > 8 }, func() {
						a.searchField(a.cmKeySearch, a.t("insp.cm.filterPh"), a.t("a11y.cmKeySelect"), s.Width(s.Fill))
					})

					filteredEntries := func() []kube.ConfigMapEntry {
						all := cmEntriesMemo.Get().entries
						q := strings.ToLower(strings.TrimSpace(a.cmKeySearch.Get()))
						if q == "" {
							return all
						}
						out := make([]kube.ConfigMapEntry, 0, min(len(all), 32))
						for _, e := range all {
							if strings.Contains(strings.ToLower(e.Key), q) {
								out = append(out, e)
							}
						}
						return out
					}

					// Pinned "All keys (N)" option when >1 key and search is empty
					ui.Show(func() bool {
						return len(cmEntriesMemo.Get().entries) > 1 && strings.TrimSpace(a.cmKeySearch.Get()) == ""
					}, func() {
						allLbl := func() string { return cmAllKeysLabel(cmEntriesMemo.Get().entries) }
						isAll := func() bool { return a.cmSelectedKey.Get() == allLbl() }
						chooseAll := func() { selectCMKey(allLbl()) }
						ui.Row().
							Role(ui.RoleOption).
							Focusable().
							AccessSelected(isAll).
							Style(s.Dynamic(func() s.Attr {
								if isAll() {
									return s.Of(stNavAct, s.Padding(6, 8))
								}
								return s.Of(stNavItem, s.Padding(6, 8))
							})).
							OnClick(chooseAll).
							OnKey(onActivateKey(chooseAll)).
							Children(func() {
								ui.Text(allLbl).Style(s.FontSize(12), s.FontWeight(s.Medium), s.SingleLine(true), s.Grow(1))
								ui.Show(isAll, func() {
									ui.Icon(iconCheck).AccessHidden(true).Style(s.Size(14, 14), s.TextColor(s.Palette.AccentText), s.NoShrink(true))
								})
							})
					})

					ui.Show(func() bool { return len(filteredEntries()) > 0 }, func() {
						ui.ScrollView().Style(s.Width(s.Fill), s.MaxHeight(280)).Children(func() {
							ui.Column().
								Role(ui.RoleListBox).
								Label(a.t("a11y.cmKeySelect")).
								FocusGroup(ui.Vertical).
								Style(s.Width(s.Fill), s.Gap(2)).
								Children(func() {
									ui.For(filteredEntries, func(e kube.ConfigMapEntry) string { return e.Key }, func(e kube.ConfigMapEntry) {
										keyName := e.Key
										isSel := func() bool { return a.cmSelectedKey.Get() == keyName }
										choose := func() { selectCMKey(keyName) }
										hint := formatByteSize(e.Size)
										if e.Binary {
											hint = "bin · " + hint
										} else if kube.IsCertificateKeyName(e.Key) {
											hint = "PEM · " + hint
										} else if _, lbl := detectDataLanguage(e.Key, ""); lbl != "" {
											hint = lbl + " · " + hint
										}
										ui.Row().
											Role(ui.RoleOption).
											Focusable().
											AccessSelected(isSel).
											Style(s.Dynamic(func() s.Attr {
												if isSel() {
													return s.Of(stNavAct, s.Padding(6, 8))
												}
												return s.Of(stNavItem, s.Padding(6, 8))
											})).
											OnClick(choose).
											OnKey(onActivateKey(choose)).
											Children(func() {
												ui.Text(keyName).Style(s.FontSize(12), s.SingleLine(true), s.MinWidth(0), s.Grow(1)).TooltipTruncated()
												ui.Text(hint).Style(s.FontSize(10), s.SingleLine(true), s.NoShrink(true), s.Dynamic(func() s.Attr {
													if isSel() {
														return s.TextColor(s.Palette.AccentText)
													}
													return s.TextColor(s.Palette.TextMuted)
												}))
												ui.Show(isSel, func() {
													ui.Icon(iconCheck).AccessHidden(true).Style(s.Size(14, 14), s.TextColor(s.Palette.AccentText), s.NoShrink(true))
												})
											})
									})
								})
						})
					}, func() {
						ui.Column().Style(s.Width(s.Fill), s.Padding(12, 8), s.Align(s.Center)).Children(func() {
							ui.Text(a.t("insp.cm.noMatch")).Style(stMuted)
						})
					})
				})
			})

			// Subtle detected format / size tip
			metaTip := func() string {
				e := activeCMEntry()
				if e == nil {
					return ""
				}
				if certs := cmCertsMemo.Get().certs; len(certs) > 0 {
					return a.tf("insp.cm.certCount", len(certs))
				}
				if e.Binary {
					return a.tf("insp.cm.binaryNote", formatByteSize(e.Size))
				}
				_, langLabel := detectDataLanguage(e.Key, e.Value)
				sz := formatByteSize(e.Size)
				if langLabel != "" {
					return langLabel + " · " + sz
				}
				return sz
			}
			ui.Show(func() bool { return metaTip() != "" }, func() {
				providerTipPill(metaTip, nil)
			})

			ui.Spacer()

			// Best-effort Certificate / Raw PEM toggle when a .pem/.crt key parses as X.509
			ui.Show(func() bool { return len(cmCertsMemo.Get().certs) > 0 }, func() {
				ui.Segmented(a.cmCertViewMode, a.t("insp.cm.viewCert"), a.t("insp.cm.viewRaw"))
			})
		})
	})

	// Optional line-filter bar on code editor tabs (only visible when toggled on)
	ui.Show(func() bool {
		return isCodeEditorTab(a.inspector.Get(), a.inspTab.Get()) &&
			!isCMCertCardView() &&
			(a.inspFilterOpen.Get() || strings.TrimSpace(a.inspFilter.Get()) != "")
	}, a.inspectorFilterBar)

	// Main inspector content area
	ui.Show(func() bool { return activeInspectorTabKind(a.inspector.Get(), a.inspTab.Get()) == tabKindEvents }, func() {
		a.inspectorEventsTab(resourceEventsAll, filteredResourceEvents)
	}, func() {
		ui.Show(func() bool { return activeInspectorTabKind(a.inspector.Get(), a.inspTab.Get()) == tabKindCert }, func() {
			a.inspectorTLSCertTab()
		}, func() {
			ui.Show(func() bool { return a.inspector.Get().Kind == "Pod" && a.inspTab.Get() == podTabShell }, func() {
			ui.DynamicOn(a.execSessionID.Get, func(sid int) {
				a.execMu.Lock()
				term := a.execTerm
				a.execMu.Unlock()

				if sid > 0 && term != nil {
					terminal.View(term).
						Style(s.Width(s.Fill), s.Grow(1), s.Radius(6), s.BorderWidth(1), s.BorderColor(s.Palette.Border)).
						AutoFocus()
					return
				}

				ui.Column().Style(stCodeBox, s.Align(s.Center), s.Justify(s.Center), s.Gap(10)).Children(func() {
					ui.Text(a.t("insp.shellHeading")).Role(ui.RoleHeading).Level(3).Style(s.FontWeight(s.Semibold))
					ui.Show(func() bool { return a.execErr.Get() != "" }, func() {
						ui.Text(a.execErr).Role(ui.RoleAlert).Style(s.TextColor(s.Palette.Danger), s.FontSize(12))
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
			ui.Show(func() bool { return a.inspector.Get().Kind == "Pod" && a.inspTab.Get() == podTabLogs }, func() {
				ui.Show(a.podLogsLoading.Get, func() {
					ui.Column().Role(ui.RoleStatus).Busy(true).Style(stCodeBox, s.Align(s.Center), s.Justify(s.Center), s.Gap(8)).Children(func() {
						ui.Spinner().Label(a.t("loading.podLogs")).Style(s.Size(20, 20))
						ui.Text(a.t("loading.podLogs")).Style(stMuted)
					})
				}, func() {
					ui.Box().Role(ui.RoleLog).Label(a.t("a11y.podLogs")).Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0)).Children(func() {
						ui.DynamicOn(a.logTermID.Get, func(lid int) {
							a.logTermMu.Lock()
							logTerm := a.logTerm
							a.logTermMu.Unlock()
							if lid > 0 && logTerm != nil {
								terminal.View(logTerm).
									Style(s.Width(s.Fill), s.Height(s.Fill), s.Radius(6), s.BorderWidth(1), s.BorderColor(s.Palette.Border))
								return
							}
							ui.ScrollView().FollowEnd().Style(stCodeBox).Children(func() {
								ui.Text(a.podLogs).Style(stMono).Selectable().PreserveSpaces()
							})
						})
					})
				})
			}, func() {
				ui.Show(isCMCertCardView, func() {
					a.renderTLSCertCards(func() []kube.TLSCertInfo { return cmCertsMemo.Get().certs })
				}, func() {
					ui.Show(func() bool { return a.inspFormatting.Get() || a.inspRawLoading.Get() }, func() {
						ui.Column().Role(ui.RoleStatus).Busy(true).Style(stCodeBox, s.Align(s.Center), s.Justify(s.Center), s.Gap(8)).Children(func() {
							ui.Spinner().Label(a.t("loading.formatting")).Style(s.Size(20, 20))
							ui.Text(a.t("loading.formatting")).Style(stMuted)
						})
					}, func() {
						editor.View(a.inspEditor).Style(stEditorBox, s.Grow(1))
					})
				})
			})
		})
	})
	})
}

func formatTLSCertsForCopy(certs []kube.TLSCertInfo) string {
	if len(certs) == 0 {
		return "(no certificates)"
	}
	var sb strings.Builder
	for i, c := range certs {
		if i > 0 {
			sb.WriteString("\n")
		}
		fmt.Fprintf(&sb, "[%s #%d] %s (%s)\n", c.SourceKey, c.ChainIndex+1, c.Subject, c.Status)
		fmt.Fprintf(&sb, "Issuer:      %s\n", c.Issuer)
		if len(c.DNSNames) > 0 || len(c.IPAddresses) > 0 {
			sans := append(append([]string(nil), c.DNSNames...), c.IPAddresses...)
			fmt.Fprintf(&sb, "SANs:        %s\n", strings.Join(sans, ", "))
		}
		fmt.Fprintf(&sb, "Validity:    %s -> %s (%dd)\n", c.NotBefore.Format("2006-01-02 15:04 UTC"), c.NotAfter.Format("2006-01-02 15:04 UTC"), c.DaysRemaining)
		fmt.Fprintf(&sb, "Key:         %s (%s)\n", c.KeyAlgorithm, c.SignatureAlg)
		fmt.Fprintf(&sb, "Serial:      %s\n", c.SerialNumber)
		fmt.Fprintf(&sb, "SHA-256:     %s\n", c.FingerprintSHA256)
	}
	return sb.String()
}

func (a *App) inspectorTLSCertTab() {
	type certParseResult struct {
		raw   string
		certs []kube.TLSCertInfo
		err   string
	}
	parsed := ui.NewMemoFunc(func() *certParseResult {
		raw := a.inspector.Get().RawJSON
		if strings.TrimSpace(raw) == "" {
			return &certParseResult{}
		}
		certs, err := kube.ParseTLSSecretCertificates(raw, time.Now())
		res := &certParseResult{raw: raw, certs: certs}
		if err != nil {
			res.err = err.Error()
		}
		return res
	}, func(a, b *certParseResult) bool {
		return a != nil && b != nil && a.raw == b.raw && a.err == b.err && len(a.certs) == len(b.certs)
	})

	ui.Show(func() bool { return a.inspRawLoading.Get() && a.inspector.Get().RawJSON == "" }, func() {
		ui.Column().Role(ui.RoleStatus).Busy(true).Style(stCodeBox, s.Align(s.Center), s.Justify(s.Center), s.Gap(8)).Children(func() {
			ui.Spinner().Label(a.t("loading.formatting")).Style(s.Size(20, 20))
			ui.Text(a.t("loading.formatting")).Style(stMuted)
		})
	}, func() {
		ui.Show(func() bool { return parsed.Get().err != "" }, func() {
			ui.Column().Style(stCodeBox, s.Align(s.Center), s.Justify(s.Center), s.Gap(8)).Children(func() {
				ui.Icon(iconWarning).AccessHidden(true).Style(s.Size(20, 20), s.TextColor(s.Palette.Danger))
				ui.Text(func() string { return a.tf("insp.cert.parseErr", parsed.Get().err) }).
					Role(ui.RoleAlert).Style(s.TextColor(s.Palette.Danger), s.FontSize(12))
			})
		}, func() {
			ui.Show(func() bool { return len(parsed.Get().certs) > 0 }, func() {
				a.renderTLSCertCards(func() []kube.TLSCertInfo { return parsed.Get().certs })
			}, func() {
				ui.Column().Style(stCodeBox, s.Align(s.Center), s.Justify(s.Center), s.Gap(8)).Children(func() {
					ui.Icon(iconSecrets).AccessHidden(true).Style(s.Size(22, 22), s.TextColor(s.Palette.TextMuted))
					ui.Text(a.t("insp.cert.empty")).Style(stMuted)
				})
			})
		})
	})
}

func (a *App) renderTLSCertCards(certsFn func() []kube.TLSCertInfo) {
	ui.ScrollView().Style(s.Width(s.Fill), s.Grow(1)).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.Gap(8), s.Padding(2, 0)).Children(func() {
			ui.For(certsFn,
				func(c kube.TLSCertInfo) string { return fmt.Sprintf("%s:%d:%s", c.SourceKey, c.ChainIndex, c.FingerprintSHA256) },
				func(c kube.TLSCertInfo) {
					statusCol := s.Palette.Success
					statusLabel := a.tf("insp.cert.validDays", c.DaysRemaining)
					switch c.Status {
					case "Expired":
						statusCol = s.Palette.Danger
						ago := -c.DaysRemaining
						if ago < 0 {
							ago = 0
						}
						statusLabel = a.tf("insp.cert.expiredDays", ago)
					case "Expiring Soon":
						statusCol = s.Palette.Warning
						statusLabel = a.tf("insp.cert.expiringDays", c.DaysRemaining)
					case "Not Yet Valid":
						statusCol = s.Palette.Warning
						statusLabel = a.t("insp.cert.notYetValid")
					}

					roleLabel := a.t("insp.cert.roleLeaf")
					if c.IsCA {
						if c.SelfSigned {
							roleLabel = a.t("insp.cert.roleRootCA")
						} else {
							roleLabel = a.t("insp.cert.roleIntermediate")
						}
					} else if c.ChainIndex > 0 {
						roleLabel = a.t("insp.cert.roleIntermediate")
					}

					metaRow := func(label, val string) {
						ui.Row().Style(s.Width(s.Fill), s.Align(s.Start), s.Gap(10)).Children(func() {
							ui.Text(label).Style(stSmallMute, s.Width(108), s.NoShrink(true))
							ui.Text(val).Selectable().Style(stMono, s.FontSize(11.5), s.Grow(1))
						})
					}

					ui.Column().Style(stPanelCard, s.Gap(6)).Children(func() {
						ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
							ui.Badge(fmt.Sprintf("%s · %s", roleLabel, c.SourceKey))
							ui.Text(c.Subject).Selectable().Style(s.FontSize(13), s.FontWeight(s.Semibold), s.SingleLine(true), s.Grow(1)).TooltipTruncated()
							statusPill(statusLabel, statusCol)
							fp := c.FingerprintSHA256
							inspIconButton(iconCopy, a.t("insp.cert.copyFingerprint"), a.t("insp.cert.copyFingerprint"), func() {
								a.copyText(fp, "SHA-256 Fingerprint")
							})
						})

						issuerVal := c.Issuer
						if c.SelfSigned {
							issuerVal += " (" + a.t("insp.cert.selfSigned") + ")"
						}
						metaRow(a.t("insp.cert.issuer"), issuerVal)

						sans := append(append([]string(nil), c.DNSNames...), c.IPAddresses...)
						if len(sans) > 0 {
							metaRow(a.t("insp.cert.sans"), strings.Join(sans, ", "))
						}
						metaRow(a.t("insp.cert.validity"), fmt.Sprintf("%s  →  %s",
							c.NotBefore.Format("2006-01-02 15:04 UTC"),
							c.NotAfter.Format("2006-01-02 15:04 UTC"),
						))
						metaRow(a.t("insp.cert.keyAlg"), fmt.Sprintf("%s · %s", c.KeyAlgorithm, c.SignatureAlg))
						metaRow(a.t("insp.cert.serial"), c.SerialNumber)
						metaRow(a.t("insp.cert.sha256"), c.FingerprintSHA256)
					})
				},
			)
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
	ui.Row().Style(stInspSubBar).Children(func() {
		ui.Badge(func() string {
			shown := len(itemsFn())
			total := len(allFn())
			if shown != total {
				return fmt.Sprintf("%d / %d", shown, total)
			}
			return fmt.Sprintf("%d", shown)
		})
		ui.Switch(a.inspEventsWarnOnly, a.t("insp.events.warningsOnly"))
		a.searchField(a.inspEventsFilter, a.t("insp.events.filterPh"), a.t("a11y.filterLines"), s.Width(205))
		ui.Spacer()
		ui.Button("").
			Label(a.t("insp.events.reload")).
			Tooltip(a.t("insp.events.reload")).
			Busy(a.inspEventsLoading).
			Style(stIconBtn).
			OnClick(a.loadInspectorEvents).
			Children(func() {
				ui.Show(a.inspEventsLoading.Get, func() {
					ui.Spinner().AccessHidden(true).Style(s.Size(14, 14))
				}, func() {
					ui.Icon(iconRefresh).AccessHidden(true).Style(s.Size(14, 14))
				})
			})
	})

	ui.Show(func() bool { return a.inspEventsErr.Get() != "" }, func() {
		ui.Text(a.inspEventsErr).Role(ui.RoleAlert).Style(s.TextColor(s.Palette.Danger), s.FontSize(12))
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
		}).RoundRows().Sort(a.inspEventsSort).Select(a.inspEventsSel).CellMenu(func(m *ui.Menu, ev kube.EventItem, _ int) {
			m.Item(a.t("insp.events.copyMsg")).OnClick(func() {
				a.copyText(ev.Message, "Event message")
			})
			m.Item(a.t("insp.events.copyYAML")).OnClick(func() {
				a.copyEventYAML(ev, a.inspClean.Peek())
			})
			m.Item(a.t("common.copyJSON")).OnClick(func() {
				a.copyEventJSON(ev)
			})
		}).Style(s.Width(s.Fill), s.Grow(1))
		bindTableVimKeys(tb, itemsFn, keyFn, a.inspEventsSel, nil)
	}, func() {
		ui.Show(a.inspEventsLoading.Get, func() {
			ui.Column().Role(ui.RoleStatus).Busy(true).Style(stCodeBox, s.Align(s.Center), s.Justify(s.Center), s.Gap(8)).Children(func() {
				ui.Spinner().Label(a.t("insp.events.loading")).Style(s.Size(20, 20))
				ui.Text(a.t("insp.events.loading")).Style(stMuted)
			})
		}, func() {
			hasFilter := func() bool {
				return a.inspEventsWarnOnly.Get() || strings.TrimSpace(a.inspEventsFilter.Get()) != ""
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
						a.inspEventsWarnOnly.Set(false)
						a.inspEventsFilter.Set("")
					})
				})
			})
		})
	})
}

func (a *App) helmInspectorBody() {
	activeHelmDoc := func() (string, *editor.Language, bool) {
		det := a.helmDetail.Get()
		if det == nil {
			return a.t("insp.helm.loadingShort"), nil, true
		}
		var (
			raw         string
			lang        *editor.Language
			defaultWrap bool
		)
		switch a.helmInspTab.Get() {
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
		q := a.inspFilter.Get()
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
		tab := a.helmInspTab.Get()
		if tab < 4 {
			text, lang, defaultWrap := activeHelmDoc()
			syncEditorBuffer(a.helmEditor, text, lang, defaultWrap || a.inspWrap.Get())
			return
		}
		det := a.helmDetail.Get()
		selRev := a.helmDiffRev.Get()
		mode := a.helmDiffMode.Get()
		expand := a.helmDiffExpand.Get()
		wrap := a.inspWrap.Get()
		oldText, newText, target := resolveHelmDiff(det, selRev, mode)
		if target == nil {
			syncDiffBuffers(a.helmDiffEditor, "", "", langYAML, true, wrap)
			return
		}
		syncDiffBuffers(a.helmDiffEditor, oldText, newText, langYAML, expand, wrap)
		a.helmDiffHunkIdx.Set(0)
	})

	ui.Watch(a.helmInspTab.Get, func(_, _ int) {
		a.helmEditor.ScrollTo(0)
	})

	// Lazily load Helm revision history only when entering the History & Diff tab.
	ui.Watch(func() string {
		ins := a.inspector.Get()
		det := a.helmDetail.Get()
		if !ins.Open || ins.Kind != "HelmRelease" || a.helmInspTab.Get() != 4 || det == nil || len(det.History) > 0 {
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
			det := a.helmDetail.Get()
			if det == nil {
				return "..."
			}
			return fmt.Sprintf("r%d · %s", det.Revision, det.Status)
		})

		ui.Segmented(a.helmInspTab,
			a.t("insp.helm.notesInfo"),
			a.t("insp.helm.valuesUser"),
			a.t("insp.helm.valuesAll"),
			a.t("insp.helm.manifest"),
			a.t("insp.helm.historyDiff"),
		).Label(a.t("a11y.inspectorTabs"))

		ui.Spacer()

		ui.Show(func() bool { return a.helmInspTab.Get() < 4 }, func() {
			inspIconButton(iconSearch, a.t("common.find"), a.t("insp.findTip"), func() {
				a.helmEditor.Run(editor.Find)
			})
			inspIconButton(iconCopy, a.t("common.copy"), a.t("common.copy"), func() {
				a.copyText(a.helmEditor.Buffer.String(), "Helm")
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
				m.Item(a.t("insp.helm.upgrade")).OnClick(func() {
					ins := a.inspector.Peek()
					vals := ""
					if det := a.helmDetail.Peek(); det != nil {
						vals = det.UserValuesYAML
					}
					a.openUpgradeReleaseModal(ins.Namespace, ins.Name, vals)
				})
				if a.helmInspTab.Get() < 4 {
					m.Separator()
					m.Item(a.t("common.wrap")).
						Checked(a.inspWrap.Get()).
						OnClick(func() { a.inspWrap.Set(!a.inspWrap.Peek()) })
					filterActive := a.inspFilterOpen.Get() || strings.TrimSpace(a.inspFilter.Get()) != ""
					m.Item(a.t("insp.filterLines")).
						Checked(filterActive).
						OnClick(func() {
							if a.inspFilterOpen.Peek() || strings.TrimSpace(a.inspFilter.Peek()) != "" {
								a.inspFilter.Set("")
								a.inspFilterOpen.Set(false)
							} else {
								a.inspFilterOpen.Set(true)
							}
						})
				}
				m.Separator()
				m.Item(a.t("insp.helm.uninstall")).Danger().OnClick(func() {
					ins := a.inspector.Peek()
					a.confirmUninstallHelm(ins.Namespace, ins.Name)
				})
			}, ui.PopoverMenuButtonOptions{
				Placement: ui.Placement{Align: s.End},
				Open:      a.inspActionsOpen,
			})

		inspIconButton(iconClose, a.t("common.close"), a.t("insp.closeTip"), a.closeInspector).
			KeyShortcuts(0, ui.KeyEscape)
	})

	// Optional line-filter bar for Helm text tabs
	ui.Show(func() bool {
		return a.helmInspTab.Get() < 4 && (a.inspFilterOpen.Get() || strings.TrimSpace(a.inspFilter.Get()) != "")
	}, a.inspectorFilterBar)

	ui.Show(func() bool { return a.helmLoading.Get() || (a.helmInspTab.Get() == 4 && a.helmHistLoading.Get()) }, func() {
		ui.Row().Role(ui.RoleStatus).Busy(true).Style(s.Padding(12), s.Gap(8), s.Align(s.Center)).Children(func() {
			ui.Spinner().Label(a.t("insp.helm.loading")).Style(s.Size(16, 16))
			ui.Text(a.t("insp.helm.loading")).Style(stMuted)
		})
	}, func() {
		ui.Show(func() bool { return a.helmInspTab.Get() == 4 }, func() {
			ui.Row().Style(s.Width(s.Fill), s.Grow(1), s.Gap(8)).Children(func() {
				ui.ScrollView().Style(s.Width(235), s.Height(s.Fill), s.Background(s.Palette.Background), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Radius(6), s.Padding(6)).Children(func() {
					ui.Column().
						Role(ui.RoleListBox).
						Label(a.t("a11y.helmRevisions")).
						FocusGroup(ui.Vertical).
						Style(s.Width(s.Fill), s.Gap(4)).
						Children(func() {
							ui.For(func() []helm.RevisionItem {
								det := a.helmDetail.Get()
								if det == nil {
									return nil
								}
								return det.History
							}, func(rv helm.RevisionItem) int { return rv.Revision }, func(rv helm.RevisionItem) {
								isSel := func() bool { return a.helmDiffRev.Get() == rv.Revision }
								selectRev := func() { a.helmDiffRev.Set(rv.Revision) }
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
											ui.Text(rv.Chart + " · " + rv.Description).Style(s.FontSize(11), s.SingleLine(true)).TooltipTruncated()
										})
									ui.Button(a.t("insp.helm.rollback")).
										Label(a.tf("a11y.rollbackRev", rv.Revision)).
										Style(s.TextColor(s.Palette.Text), s.NoShrink(true)).
										OnClick(func() {
											ins := a.inspector.Peek()
											a.confirmRollbackHelm(ins.Namespace, ins.Name, rv.Revision)
										})
								})
							})
						})
				})

				ui.Column().Style(s.Grow(1), s.Height(s.Fill), s.Gap(6)).Children(func() {
					ui.Row().Style(stInspSubBar).Children(func() {
						ui.Segmented(a.helmDiffMode, a.t("insp.helm.diffValues"), a.t("insp.helm.diffManifest")).
							Label(a.t("a11y.diffTarget"))
						ui.Segmented(a.helmDiffLayout, a.t("insp.helm.split"), a.t("insp.helm.unified")).
							Label(a.t("a11y.diffLayout"))

						ui.Text(func() string {
							det := a.helmDetail.Get()
							if det == nil {
								return ""
							}
							return a.tf("insp.helm.revCompare", a.helmDiffRev.Get(), det.Revision)
						}).Style(stSmallMute, s.SingleLine(true))

						ui.Badge(func() string {
							if a.helmDiffEditor.Comparing() {
								return a.t("insp.helm.comparing")
							}
							added, deleted := a.helmDiffEditor.Stats()
							if added == 0 && deleted == 0 {
								return a.t("insp.helm.identical")
							}
							return fmt.Sprintf("+%d  -%d", added, deleted)
						})

						ui.Spacer()

						ui.Button(a.t("insp.helm.prevHunk")).
							Label(a.t("insp.helm.prevHunkTip")).
							Style(stIconBtn).
							Disabled(func() bool { return len(a.helmDiffEditor.Hunks()) == 0 }).
							OnClick(func() {
								hunks := a.helmDiffEditor.Hunks()
								if len(hunks) == 0 {
									return
								}
								idx := a.helmDiffHunkIdx.Peek() - 1
								if idx < 0 {
									idx = len(hunks) - 1
								}
								a.helmDiffHunkIdx.Set(idx)
								a.helmDiffEditor.GoToHunk(idx)
							}).Tooltip(a.t("insp.helm.prevHunkTip"))

						ui.Button(a.t("insp.helm.nextHunk")).
							Label(a.t("insp.helm.nextHunkTip")).
							Style(stIconBtn).
							Disabled(func() bool { return len(a.helmDiffEditor.Hunks()) == 0 }).
							OnClick(func() {
								hunks := a.helmDiffEditor.Hunks()
								if len(hunks) == 0 {
									return
								}
								idx := (a.helmDiffHunkIdx.Peek() + 1) % len(hunks)
								a.helmDiffHunkIdx.Set(idx)
								a.helmDiffEditor.GoToHunk(idx)
							}).Tooltip(a.t("insp.helm.nextHunkTip"))

						inspIconButton(iconSearch, a.t("common.find"), a.t("insp.findTip"), func() {
							a.helmDiffEditor.Run(editor.Find)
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
									Checked(a.helmDiffExpand.Get()).
									OnClick(func() { a.helmDiffExpand.Set(!a.helmDiffExpand.Peek()) })
								m.Item(a.t("common.wrap")).
									Checked(a.inspWrap.Get()).
									OnClick(func() { a.inspWrap.Set(!a.inspWrap.Peek()) })
								m.Separator()
								m.Item(a.t("insp.helm.copyPatch")).OnClick(func() {
									det := a.helmDetail.Peek()
									selRev := a.helmDiffRev.Peek()
									mode := a.helmDiffMode.Peek()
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
								Open:      a.inspDiffOptsOpen,
							})
					})

					ui.DynamicOn(a.helmDiffLayout.Get, func(layout int) {
						if layout == 1 {
							a.helmDiffEditor.Layout = editor.DiffUnified
						} else {
							a.helmDiffEditor.Layout = editor.DiffSplit
						}
						editor.DiffView(a.helmDiffEditor).Style(stEditorBox, s.Grow(1))
					})
				})
			})
		}, func() {
			editor.View(a.helmEditor).Style(stEditorBox, s.Grow(1))
		})
	})
}
