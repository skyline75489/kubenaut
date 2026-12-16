package app

import (
	"context"
	"fmt"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"github.com/skyline75489/kubenaut/internal/kube"
)

type inspectorState struct {
	Open          bool
	Kind          string
	APIVersion    string
	Title         string
	Namespace     string
	Name          string
	Containers    []string
	RawJSON       string
	Replicas      int
	Suspended     bool
	Unschedulable bool
	SecretType    string
	CRDTarget     *kube.CRDItem
	CRInstance    *kube.CRInstanceItem
	FallbackEvent *kube.EventItem
}

type inspectorUIState struct {
	tab             *ui.Signal[int]
	clean           *ui.Signal[bool]
	wrap            *ui.Signal[bool]
	filter          *ui.Signal[string]
	filterOpen      *ui.Signal[bool]
	actionsOpen     *ui.Signal[bool]
	logOptsOpen     *ui.Signal[bool]
	diffOptsOpen    *ui.Signal[bool]
	formatting      *ui.Signal[bool]
	formatSeq       atomic.Uint64
	rawLoading      *ui.Signal[bool]
	rawSeq          atomic.Uint64
	events          *ui.Signal[*[]kube.EventItem]
	eventsLoading   *ui.Signal[bool]
	eventsErr       *ui.Signal[string]
	eventsFilter    *ui.Signal[string]
	eventsWarnOnly  *ui.Signal[bool]
	eventsSort      *ui.Signal[ui.SortOrder]
	eventsSel       *ui.Signal[string]
	eventsSeq       atomic.Uint64
	eventsLoaded    string
	editor          *editor.State
	secretReveal    *ui.Signal[bool]
	cmSelectedKey   *ui.Signal[string]
	cmCertViewMode  *ui.Signal[int]
	cmKeyPickerOpen *ui.Signal[bool]
	cmKeySearch     *ui.Signal[string]
}

func newInspectorUIState() inspectorUIState {
	emptyEvts := []kube.EventItem{}
	return inspectorUIState{
		tab:             ui.NewSignal(0),
		clean:           ui.NewSignal(true),
		wrap:            ui.NewSignal(false),
		filter:          ui.NewSignal(""),
		filterOpen:      ui.NewSignal(false),
		actionsOpen:     ui.NewSignal(false),
		logOptsOpen:     ui.NewSignal(false),
		diffOptsOpen:    ui.NewSignal(false),
		formatting:      ui.NewSignal(false),
		rawLoading:      ui.NewSignal(false),
		events:          ui.NewSignal(&emptyEvts),
		eventsLoading:   ui.NewSignal(false),
		eventsErr:       ui.NewSignal(""),
		eventsFilter:    ui.NewSignal(""),
		eventsWarnOnly:  ui.NewSignal(false),
		eventsSort:      ui.NewSignal(ui.SortOrder{Column: "age"}),
		eventsSel:       ui.NewSignal(""),
		editor:          newReadOnlyCodeEditor(langYAML, false),
		secretReveal:    ui.NewSignal(false),
		cmSelectedKey:   ui.NewSignal(""),
		cmCertViewMode:  ui.NewSignal(0),
		cmKeyPickerOpen: ui.NewSignal(false),
		cmKeySearch:     ui.NewSignal(""),
	}
}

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
			// Fall back to the cached event below when the live lookup fails or
			// the event has been pruned from the API server.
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
	seq := a.insp.rawSeq.Add(1)
	snapIns := *ins
	a.insp.rawLoading.Set(true)

	a.safeGo("inspector-raw-json", func() {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		raw, err := a.fetchStateRawJSON(ctx, &snapIns)
		a.postUI(func() {
			if a.contextGen.Load() != gen || a.insp.rawSeq.Load() != seq {
				return
			}
			a.insp.rawLoading.Set(false)
			cur := a.inspector.Peek()
			if !cur.Open || cur.Kind != snapIns.Kind || cur.Namespace != snapIns.Namespace || cur.Name != snapIns.Name {
				return
			}
			if err != nil {
				syncEditorBuffer(a.insp.editor, "# Error loading resource manifest: "+err.Error()+"\n", nil, true)
				return
			}
			if cur.RawJSON == raw {
				return
			}
			prevKind := activeInspectorTabKind(cur, a.insp.tab.Peek())
			upd := *cur
			upd.RawJSON = raw
			if cur.Kind == "Node" {
				upd.Unschedulable = kube.IsNodeUnschedulable(raw)
			}
			if cur.Kind == "Secret" && upd.SecretType == "" {
				upd.SecretType = kube.ExtractSecretType(raw)
			}
			a.inspector.Set(&upd)
			if newIdx := inspectorTabIndex(&upd, prevKind); newIdx >= 0 && newIdx != a.insp.tab.Peek() {
				a.insp.tab.Set(newIdx)
			}
		})
	})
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
	a.insp.rawSeq.Add(1)
	a.insp.formatSeq.Add(1)
	a.helmUI.detailSeq.Add(1)
	a.helmUI.histSeq.Add(1)
	a.insp.rawLoading.Set(false)
	a.insp.formatting.Set(false)
	a.helmUI.histLoading.Set(false)
	a.helmUI.histLoaded = ""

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
		a.logs.text.Set("")
		clearEditorBuffer(a.insp.editor, nil)
	} else {
		a.syncWatchInspectedTarget(st.Kind, st.Namespace, st.Name)
		a.helmUI.detail.Set(nil)
		clearEditorBuffer(a.helmUI.editor, nil)
		clearDiffBuffers(a.helmUI.diffEditor)
		if st.Kind != "Pod" {
			a.logs.text.Set("")
		}
		if st.RawJSON == "" {
			clearEditorBuffer(a.insp.editor, nil)
		}
	}

	a.insp.filter.Set("")
	a.insp.filterOpen.Set(false)
	a.insp.actionsOpen.Set(false)
	a.insp.logOptsOpen.Set(false)
	a.insp.diffOptsOpen.Set(false)
	a.insp.eventsSeq.Add(1)
	a.insp.eventsLoaded = ""
	a.logs.loaded = ""
	a.logs.find.Set("")
	a.closeLogTerminal()
	emptyEvts := []kube.EventItem{}
	a.insp.events.Set(&emptyEvts)
	a.insp.eventsLoading.Set(false)
	a.insp.eventsErr.Set("")
	a.insp.eventsFilter.Set("")
	a.insp.eventsWarnOnly.Set(false)
	a.insp.eventsSel.Set("")
	a.insp.tab.Set(0)
	a.insp.secretReveal.Set(false)
	a.insp.cmSelectedKey.Set("")
	a.insp.cmCertViewMode.Set(0)
	a.insp.cmKeyPickerOpen.Set(false)
	a.insp.cmKeySearch.Set("")
	firstCtr := ""
	if len(st.Containers) > 0 {
		firstCtr = st.Containers[0]
	}
	a.logs.container.Set(firstCtr)
	a.logs.prev.Set(false)
	a.insp.editor.ScrollTo(0)
	a.helmUI.editor.ScrollTo(0)
	a.helmUI.diffHunkIdx.Set(0)
	a.inspector.Set(&st)
	a.announce(a.tf("a11y.inspectorOpened", st.Title))

	if st.Kind == "HelmRelease" {
		a.helmUI.inspTab.Set(0)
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

func (a *App) clearTableSelections() {
	a.tables.clearSelections()
}

func (a *App) closeInspector() {
	a.stopLogStream()
	a.stopPodExecSession()
	a.insp.rawSeq.Add(1)
	a.insp.formatSeq.Add(1)
	a.helmUI.detailSeq.Add(1)
	a.helmUI.histSeq.Add(1)
	a.insp.eventsSeq.Add(1)
	a.syncWatchInspectedTarget("", "", "")
	wasOpen := a.inspector.Peek().Open
	if wasOpen {
		a.inspector.Set(&inspectorState{})
	}
	a.insp.rawLoading.Set(false)
	a.insp.formatting.Set(false)
	a.helmUI.loading.Set(false)
	a.helmUI.histLoading.Set(false)
	a.helmUI.histLoaded = ""
	a.logs.text.Set("")
	a.logs.loaded = ""
	a.logs.find.Set("")
	a.closeLogTerminal()
	a.helmUI.detail.Set(nil)
	clearEditorBuffer(a.insp.editor, nil)
	clearEditorBuffer(a.helmUI.editor, nil)
	clearDiffBuffers(a.helmUI.diffEditor)
	if wasOpen {
		a.insp.filterOpen.Set(false)
		a.insp.actionsOpen.Set(false)
		a.insp.logOptsOpen.Set(false)
		a.insp.diffOptsOpen.Set(false)
		a.insp.eventsLoaded = ""
		emptyEvts := []kube.EventItem{}
		a.insp.events.Set(&emptyEvts)
		a.insp.eventsLoading.Set(false)
		a.insp.eventsErr.Set("")
		a.insp.eventsFilter.Set("")
		a.insp.eventsWarnOnly.Set(false)
		a.insp.eventsSel.Set("")
		a.insp.secretReveal.Set(false)
		a.insp.cmSelectedKey.Set("")
		a.insp.cmCertViewMode.Set(0)
		a.insp.cmKeyPickerOpen.Set(false)
		a.insp.cmKeySearch.Set("")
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
	a.insp.eventsLoaded = resKey
	seq := a.insp.eventsSeq.Add(1)
	gen := a.contextGen.Load()
	cli := a.client
	kind, ns, name := ins.Kind, ins.Namespace, ins.Name

	a.insp.eventsLoading.Set(true)
	a.insp.eventsErr.Set("")

	a.safeGo("inspector-events", func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		evts, err := cli.FetchResourceEvents(ctx, kind, ns, name)
		a.postUI(func() {
			if a.contextGen.Load() != gen || a.insp.eventsSeq.Load() != seq {
				return
			}
			a.insp.eventsLoading.Set(false)
			if err != nil {
				a.insp.eventsErr.Set(err.Error())
				return
			}
			a.insp.events.Set(&evts)
		})
	})
}
