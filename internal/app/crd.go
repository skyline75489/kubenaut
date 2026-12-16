package app

import (
	"context"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/skyline75489/kubenaut/internal/kube"
)

type crdState struct {
	active    *ui.Signal[*kube.CRDItem]
	instances *ui.Signal[*[]kube.CRInstanceItem]
	loading   *ui.Signal[bool]
	err       *ui.Signal[string]
	seq       atomic.Uint64
}

func newCRDState() crdState {
	empty := []kube.CRInstanceItem{}
	return crdState{
		active:    ui.NewSignal[*kube.CRDItem](nil),
		instances: ui.NewSignal(&empty),
		loading:   ui.NewSignal(false),
		err:       ui.NewSignal(""),
	}
}

func (a *App) loadCRDInstances(crd kube.CRDItem) {
	if a.client == nil {
		return
	}
	gen := a.contextGen.Load()
	seq := a.crd.seq.Add(1)
	client := a.client
	a.crd.loading.Set(true)
	a.crd.err.Set("")
	a.safeGo("crd-instances", func() {
		ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
		defer cancel()
		items, err := client.FetchCRDInstances(ctx, crd)
		a.postUI(func() {
			if a.contextGen.Load() != gen || a.crd.seq.Load() != seq {
				return
			}
			a.crd.loading.Set(false)
			if err != nil {
				a.crd.err.Set(err.Error())
				empty := []kube.CRInstanceItem{}
				a.crd.instances.Set(&empty)
				return
			}
			a.crd.instances.Set(&items)
		})
	})
}

func (a *App) clearActiveCRD() {
	a.crd.seq.Add(1)
	a.crd.active.Set(nil)
	empty := []kube.CRInstanceItem{}
	a.crd.instances.Set(&empty)
	a.crd.loading.Set(false)
	a.crd.err.Set("")
}

func (a *App) browseCRD(crd kube.CRDItem) {
	copyCRD := crd
	a.closeInspector()
	a.clearTableSelections()
	a.crd.active.Set(&copyCRD)
	a.section.Set(sectionCRDs)
	a.loadCRDInstances(copyCRD)
}

func (a *App) viewGatewayRoutes(gwName string) {
	a.gwRouteKind.Set(a.t("gw.routes.all"))
	a.drillDownFilter("gateway", "", gwName, sectionGateways)
	a.gwTab.Set(1)
}
