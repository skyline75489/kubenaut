package app

import (
	"sync"

	"github.com/egoist/mygo/ui"
	"github.com/skyline75489/kubenaut/internal/kube"
)

type portForwardState struct {
	manager       *kube.PortForwardManager
	items         *ui.Signal[*[]kube.PortForwardItem]
	pendingOpenMu sync.Mutex
	pendingOpen   map[string]bool
	modalOpen     *ui.Signal[bool]
	modalKind     *ui.Signal[string]
	modalNS       *ui.Signal[string]
	modalName     *ui.Signal[string]
	modalPorts    *ui.Signal[*[]int]
	modalRemote   *ui.Signal[float64]
	modalLocal    *ui.Signal[float64]
	modalAutoOpen *ui.Signal[bool]
	modalErr      *ui.Signal[string]
}

func newPortForwardState() portForwardState {
	emptyPFs := []kube.PortForwardItem{}
	emptyPorts := []int{}
	return portForwardState{
		items:         ui.NewSignal(&emptyPFs),
		pendingOpen:   make(map[string]bool),
		modalOpen:     ui.NewSignal(false),
		modalKind:     ui.NewSignal("Service"),
		modalNS:       ui.NewSignal("default"),
		modalName:     ui.NewSignal(""),
		modalPorts:    ui.NewSignal(&emptyPorts),
		modalRemote:   ui.NewSignal[float64](80),
		modalLocal:    ui.NewSignal[float64](8080),
		modalAutoOpen: ui.NewSignal(true),
		modalErr:      ui.NewSignal(""),
	}
}

func (p *portForwardState) stopAll() {
	if p.manager != nil {
		p.manager.StopAll()
	}
}

func (p *portForwardState) stop(id string) {
	if p.manager != nil {
		p.manager.Stop(id)
	}
}
