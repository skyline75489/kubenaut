package app

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/skyline75489/kubenaut/internal/kube"

	"github.com/egoist/mygo/ui"
)

// fetchStateRawJSON returns the full JSON document for the inspected resource,
// reusing ins.RawJSON when already present, otherwise fetching from the API server.
// For Events it falls back to synthesizing JSON from the cached FallbackEvent.
func (a *App) fetchStateRawJSON(ctx context.Context, ins *inspectorState) (string, error) {
	if ins.RawJSON != "" {
		return ins.RawJSON, nil
	}
	if ins.Kind == "Event" {
		if a.client != nil && ins.FallbackEvent != nil && ins.FallbackEvent.Name != "" {
			if raw, err := a.client.FetchResourceJSON(ctx, "", "Event", ins.Namespace, ins.FallbackEvent.Name); err == nil && raw != "" {
				return raw, nil
			}
		}
		if ins.FallbackEvent != nil {
			return kube.SynthesizeEventJSON(*ins.FallbackEvent), nil
		}
	}
	if a.client == nil {
		return "", fmt.Errorf("%s", a.t("dlg.pf.errNoCluster"))
	}
	if ins.CRInstance != nil {
		return a.client.FetchCRInstanceJSON(ctx, *ins.CRInstance)
	}
	return a.client.FetchResourceJSON(ctx, ins.APIVersion, ins.Kind, ins.Namespace, ins.Name)
}

// loadInspectorRawJSON lazily fetches the inspected Kubernetes resource's full JSON
// document from the API server only when a YAML, JSON, or Data tab needs it.
func (a *App) loadInspectorRawJSON() {
	ins := a.inspector.Peek()
	if !ins.Open || ins.Kind == "HelmRelease" || ins.RawJSON != "" {
		return
	}
	if a.client == nil && ins.FallbackEvent == nil {
		return
	}
	if ins.Kind == "Event" && a.client == nil && ins.FallbackEvent != nil {
		upd := *ins
		upd.RawJSON = kube.SynthesizeEventJSON(*ins.FallbackEvent)
		a.inspector.Set(&upd)
		return
	}

	gen := a.contextGen.Load()
	seq := a.inspRawSeq.Add(1)
	snapIns := *ins
	a.inspRawLoading.Set(true)

	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		raw, err := a.fetchStateRawJSON(ctx, &snapIns)
		a.postUI(func() {
			if a.contextGen.Load() != gen || a.inspRawSeq.Load() != seq {
				return
			}
			a.inspRawLoading.Set(false)
			cur := a.inspector.Peek()
			if !cur.Open || cur.Kind != snapIns.Kind || cur.Namespace != snapIns.Namespace || cur.Name != snapIns.Name {
				return
			}
			if err != nil {
				syncEditorBuffer(a.inspEditor, "# Error loading resource manifest: "+err.Error()+"\n", nil, true)
				return
			}
			if cur.RawJSON == raw {
				return
			}
			prevKind := activeInspectorTabKind(cur, a.inspTab.Peek())
			upd := *cur
			upd.RawJSON = raw
			if cur.Kind == "Node" {
				upd.Unschedulable = kube.IsNodeUnschedulable(raw)
			}
			if cur.Kind == "Secret" && upd.SecretType == "" {
				upd.SecretType = kube.ExtractSecretType(raw)
			}
			a.inspector.Set(&upd)
			if newIdx := inspectorTabIndex(&upd, prevKind); newIdx >= 0 && newIdx != a.inspTab.Peek() {
				a.inspTab.Set(newIdx)
			}
		})
	}()
}

func (a *App) openEventInspector(ev kube.EventItem) {
	evCopy := ev
	a.openInspectorState(inspectorState{
		Kind:          "Event",
		Namespace:     ev.Namespace,
		Name:          ev.Object,
		RawJSON:       ev.RawJSON,
		FallbackEvent: &evCopy,
	})
}

func (a *App) openInspectorState(st inspectorState) {
	a.stopLogStream()
	a.stopPodExecSession()
	a.inspRawSeq.Add(1)
	a.inspFormatSeq.Add(1)
	a.helmDetailSeq.Add(1)
	a.helmHistSeq.Add(1)
	a.inspRawLoading.Set(false)
	a.inspFormatting.Set(false)
	a.helmHistLoading.Set(false)
	a.helmHistLoaded = ""

	st.Open = true
	if st.Kind == "Secret" && st.SecretType == "" && st.RawJSON != "" {
		st.SecretType = kube.ExtractSecretType(st.RawJSON)
	}
	if st.Title == "" {
		st.Title = st.Kind + ": " + st.Name
		if st.Namespace != "" {
			st.Title = fmt.Sprintf("%s: %s/%s", st.Kind, st.Namespace, st.Name)
		}
	}
	if st.Kind == "HelmRelease" {
		a.syncWatchInspectedTarget("", "", "")
		a.podLogs.Set("")
		clearEditorBuffer(a.inspEditor, nil)
	} else {
		a.syncWatchInspectedTarget(st.Kind, st.Namespace, st.Name)
		a.helmDetail.Set(nil)
		clearEditorBuffer(a.helmEditor, nil)
		clearDiffBuffers(a.helmDiffEditor)
		if st.Kind != "Pod" {
			a.podLogs.Set("")
		}
		if st.RawJSON == "" {
			clearEditorBuffer(a.inspEditor, nil)
		}
	}

	a.inspFilter.Set("")
	a.inspFilterOpen.Set(false)
	a.inspActionsOpen.Set(false)
	a.inspLogOptsOpen.Set(false)
	a.inspDiffOptsOpen.Set(false)
	a.inspEventsSeq.Add(1)
	a.inspEventsLoaded = ""
	a.podLogsLoaded = ""
	a.podLogFind.Set("")
	a.closeLogTerminal()
	emptyEvts := []kube.EventItem{}
	a.inspEvents.Set(&emptyEvts)
	a.inspEventsLoading.Set(false)
	a.inspEventsErr.Set("")
	a.inspEventsFilter.Set("")
	a.inspEventsWarnOnly.Set(false)
	a.inspEventsSel.Set("")
	a.inspTab.Set(0)
	a.secretReveal.Set(false)
	a.cmSelectedKey.Set("")
	a.cmCertViewMode.Set(0)
	a.cmKeyPickerOpen.Set(false)
	a.cmKeySearch.Set("")
	firstCtr := ""
	if len(st.Containers) > 0 {
		firstCtr = st.Containers[0]
	}
	a.podContainer.Set(firstCtr)
	a.podPrevLogs.Set(false)
	a.inspEditor.ScrollTo(0)
	a.helmEditor.ScrollTo(0)
	a.helmDiffHunkIdx.Set(0)
	a.inspector.Set(&st)
	a.announce(a.tf("a11y.inspectorOpened", st.Title))

	if st.Kind == "HelmRelease" {
		a.helmInspTab.Set(0)
		a.loadHelmDetail(st.Namespace, st.Name)
	} else if st.RawJSON == "" {
		a.loadInspectorRawJSON()
	}
}

func (a *App) openInspector(kind, ns, name, rawJSON string, containers []string, replicas int) {
	a.openInspectorState(inspectorState{
		Kind:       kind,
		Namespace:  ns,
		Name:       name,
		Containers: containers,
		RawJSON:    rawJSON,
		Replicas:   replicas,
	})
}

// tableSelections returns every table selection signal so clearTableSelections
// stays correct when new resource views are added.
func (a *App) tableSelections() []*ui.Signal[string] {
	return []*ui.Signal[string]{
		a.nodeSel, a.podSel, a.depSel, a.rsSel, a.stsSel, a.dsSel,
		a.jobSel, a.cjSel, a.hpaSel, a.pdbSel, a.svcSel, a.ingSel,
		a.gwSel, a.gwRouteSel, a.gwClassSel, a.pfSel, a.pvcSel, a.pvSel,
		a.scSel, a.cmSel, a.secSel, a.crdSel, a.crdInstSel, a.evtSel,
		a.helmSel, a.helmChartSel,
	}
}

func (a *App) clearTableSelections() {
	for _, sel := range a.tableSelections() {
		sel.Set("")
	}
}

func (a *App) closeInspector() {
	a.stopLogStream()
	a.stopPodExecSession()
	a.inspRawSeq.Add(1)
	a.inspFormatSeq.Add(1)
	a.helmDetailSeq.Add(1)
	a.helmHistSeq.Add(1)
	a.inspEventsSeq.Add(1)
	a.syncWatchInspectedTarget("", "", "")
	wasOpen := a.inspector.Peek().Open
	if wasOpen {
		a.inspector.Set(&inspectorState{})
	}
	a.inspRawLoading.Set(false)
	a.inspFormatting.Set(false)
	a.helmLoading.Set(false)
	a.helmHistLoading.Set(false)
	a.helmHistLoaded = ""
	a.podLogs.Set("")
	a.podLogsLoaded = ""
	a.podLogFind.Set("")
	a.closeLogTerminal()
	a.helmDetail.Set(nil)
	clearEditorBuffer(a.inspEditor, nil)
	clearEditorBuffer(a.helmEditor, nil)
	clearDiffBuffers(a.helmDiffEditor)
	if wasOpen {
		a.inspFilterOpen.Set(false)
		a.inspActionsOpen.Set(false)
		a.inspLogOptsOpen.Set(false)
		a.inspDiffOptsOpen.Set(false)
		a.inspEventsLoaded = ""
		emptyEvts := []kube.EventItem{}
		a.inspEvents.Set(&emptyEvts)
		a.inspEventsLoading.Set(false)
		a.inspEventsErr.Set("")
		a.inspEventsFilter.Set("")
		a.inspEventsWarnOnly.Set(false)
		a.inspEventsSel.Set("")
		a.secretReveal.Set(false)
		a.cmSelectedKey.Set("")
		a.cmCertViewMode.Set(0)
		a.cmKeyPickerOpen.Set(false)
		a.cmKeySearch.Set("")
		a.clearTableSelections()
		a.announce(a.t("a11y.inspectorClosed"))
	}
}

// loadInspectorEvents fetches events specifically targeting the currently inspected
// Kubernetes resource using a server-side fieldSelector so debugging busy clusters
// shows the full recent event history even beyond the global Watch event cap.
func (a *App) loadInspectorEvents() {
	ins := a.inspector.Peek()
	if !ins.Open || !hasInspectorEventsTab(ins) || a.client == nil {
		return
	}
	resKey := ins.Kind + "|" + ins.Namespace + "|" + ins.Name
	a.inspEventsLoaded = resKey
	seq := a.inspEventsSeq.Add(1)
	gen := a.contextGen.Load()
	cli := a.client
	kind, ns, name := ins.Kind, ins.Namespace, ins.Name

	a.inspEventsLoading.Set(true)
	a.inspEventsErr.Set("")

	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		evts, err := cli.FetchResourceEvents(ctx, kind, ns, name)
		a.postUI(func() {
			if a.contextGen.Load() != gen || a.inspEventsSeq.Load() != seq {
				return
			}
			a.inspEventsLoading.Set(false)
			if err != nil {
				a.inspEventsErr.Set(err.Error())
				return
			}
			a.inspEvents.Set(&evts)
		})
	}()
}

func (a *App) matches(ns string, fields ...string) bool {
	if !a.matchesNS(ns) {
		return false
	}
	q := parseSmartQuery(a.search.Get())
	if q.HasScope() {
		return matchesTerms(append([]string{strings.ToLower(q.ScopeValue)}, q.Terms...), fields...)
	}
	return matchesTerms(q.Terms, fields...)
}

func (a *App) matchesNS(ns string) bool {
	selNS := a.namespace.Get()
	return isAllNamespaces(selNS) || ns == "" || ns == selNS
}
