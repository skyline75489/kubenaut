package app

import (
	"github.com/egoist/mygo/ui"
)

type tableState struct {
	sort *ui.Signal[ui.SortOrder]
	sel  *ui.Signal[string]
}

func newTableState(defaultCol string) tableState {
	return tableState{
		sort: ui.NewSignal(ui.SortOrder{Column: defaultCol}),
		sel:  ui.NewSignal(""),
	}
}

type tableStates struct {
	nodes          tableState
	pods           tableState
	deployments    tableState
	replicaSets    tableState
	statefulSets   tableState
	daemonSets     tableState
	jobs           tableState
	cronJobs       tableState
	hpas           tableState
	pdbs           tableState
	services       tableState
	ingresses      tableState
	gateways       tableState
	gwRoutes       tableState
	gwClasses      tableState
	portForwards   tableState
	pvcs           tableState
	pvs            tableState
	storageClasses tableState
	configMaps     tableState
	secrets        tableState
	crds           tableState
	crdInstances   tableState
	events         tableState
	helmReleases   tableState
	helmCharts     tableState
}

func newTableStates() tableStates {
	return tableStates{
		nodes:          newTableState("name"),
		pods:           newTableState("name"),
		deployments:    newTableState("name"),
		replicaSets:    newTableState("name"),
		statefulSets:   newTableState("name"),
		daemonSets:     newTableState("name"),
		jobs:           newTableState("name"),
		cronJobs:       newTableState("name"),
		hpas:           newTableState("name"),
		pdbs:           newTableState("name"),
		services:       newTableState("name"),
		ingresses:      newTableState("name"),
		gateways:       newTableState("name"),
		gwRoutes:       newTableState("name"),
		gwClasses:      newTableState("name"),
		portForwards:   newTableState("local"),
		pvcs:           newTableState("name"),
		pvs:            newTableState("name"),
		storageClasses: newTableState("name"),
		configMaps:     newTableState("name"),
		secrets:        newTableState("name"),
		crds:           newTableState("kind"),
		crdInstances:   newTableState("name"),
		events:         newTableState("age"),
		helmReleases:   newTableState("name"),
		helmCharts:     newTableState("chart"),
	}
}

func (t *tableStates) clearSelections() {
	for _, ts := range []*tableState{
		&t.nodes, &t.pods, &t.deployments, &t.replicaSets,
		&t.statefulSets, &t.daemonSets, &t.jobs, &t.cronJobs,
		&t.hpas, &t.pdbs, &t.services, &t.ingresses,
		&t.gateways, &t.gwRoutes, &t.gwClasses, &t.portForwards,
		&t.pvcs, &t.pvs, &t.storageClasses, &t.configMaps,
		&t.secrets, &t.crds, &t.crdInstances, &t.events,
		&t.helmReleases, &t.helmCharts,
	} {
		ts.sel.Set("")
	}
}
