package app

import (
	"context"
	"time"

	"github.com/skyline75489/kubenaut/internal/kube"
)

func (a *App) loadCRDInstances(crd kube.CRDItem) {
	if a.client == nil {
		return
	}
	gen := a.contextGen.Load()
	seq := a.crdInstSeq.Add(1)
	client := a.client
	a.crdInstLoading.Set(true)
	a.crdInstErr.Set("")
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
		defer cancel()
		items, err := client.FetchCRDInstances(ctx, crd)
		a.postUI(func() {
			if a.contextGen.Load() != gen || a.crdInstSeq.Load() != seq {
				return
			}
			a.crdInstLoading.Set(false)
			if err != nil {
				a.crdInstErr.Set(err.Error())
				empty := []kube.CRInstanceItem{}
				a.crdInstances.Set(&empty)
				return
			}
			a.crdInstances.Set(&items)
		})
	}()
}

func (a *App) syncWatchInspectedTarget(kind, ns, name string) {
	a.watchMu.Lock()
	hub := a.watchHub
	a.watchMu.Unlock()
	if hub != nil {
		hub.SetInspectedTarget(kind, ns, name)
	}
}

func (a *App) clearActiveCRD() {
	a.crdInstSeq.Add(1)
	a.activeCRD.Set(nil)
	empty := []kube.CRInstanceItem{}
	a.crdInstances.Set(&empty)
	a.crdInstLoading.Set(false)
	a.crdInstErr.Set("")
}

func (a *App) browseCRD(crd kube.CRDItem) {
	copyCRD := crd
	a.closeInspector()
	a.clearTableSelections()
	a.activeCRD.Set(&copyCRD)
	a.section.Set(sectionCRDs)
	a.loadCRDInstances(copyCRD)
}

func (a *App) viewGatewayRoutes(gwName string) {
	a.gwRouteKind.Set(a.t("gw.routes.all"))
	a.drillDownFilter("gateway", "", gwName, sectionGateways)
	a.gwTab.Set(1)
}
