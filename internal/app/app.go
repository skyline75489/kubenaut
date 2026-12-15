package app

import (
	"context"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/skyline75489/kubenaut/internal/helm"
	"github.com/skyline75489/kubenaut/internal/kube"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/terminal"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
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

type confirmState struct {
	Title       string
	Message     string
	ActionLabel string
	Destructive bool
	OnConfirm   func()
}

type App struct {
	client             *kube.Client
	helm               *helm.Client
	explicitKubeconfig string
	uiCtx              *ui.Context
	hasWindow          bool

	// Layout & global UI state
	sidebarWidth    *ui.Signal[float32]
	inspectorHeight *ui.Signal[float32]
	section         *ui.Signal[int]
	hasClient       *ui.Signal[bool]
	kubeContext     *ui.Signal[string]
	activeServer    *ui.Signal[string]
	contextsList    *ui.Signal[*[]kube.ContextInfo]
	kubeconfigPaths *ui.Signal[*[]string]
	kubeconfigErr   *ui.Signal[string]
	ctxPickerOpen   *ui.Signal[bool]
	ctxPickerSearch *ui.Signal[string]
	clusterSwitching *ui.Signal[bool]
	namespace       *ui.Signal[string]
	search          *ui.Signal[string]
	drillReturn     *ui.Signal[*drillReturnState]
	filterCache     *smartFilterIndex
	autoRefresh     *ui.Signal[bool]
	themeMode           *ui.Signal[int]    // 0 = System, 1 = Light, 2 = Dark
	themePreset         *ui.Signal[string] // preset ID from themePresets
	accentColor         *ui.Signal[string]  // "" (theme default) or accent preset ID
	uiDensity           *ui.Signal[int]     // 0 = Compact, 1 = Comfortable, 2 = Spacious
	uiScale             *ui.Signal[float64] // Interface scale percentage: 80..150 (100 = 1.0x)
	language            *ui.Signal[string]  // "auto", "en", "zh-CN"
	languageLabel       *ui.Signal[string]
	editorFontSize      *ui.Signal[float64]
	termFontSize        *ui.Signal[float64]
	externalEditor      *ui.Signal[string] // "builtin", "vscode", "zed", "notepad", "textedit", "custom", ...
	externalEditorLabel *ui.Signal[string] // display label bound to Preferences dropdown
	customEditorCmd     *ui.Signal[string]
	detectedEditors     *ui.Signal[*[]ExternalEditorOption]
	restoreLastCtx      *ui.Signal[bool]
	minimizeToTray      *ui.Signal[bool]
	prefsOpen           *ui.Signal[bool]
	prefsTab            *ui.Signal[int]
	searchEl            ui.Element
	podLogFindEl        ui.Element
	topBarEl            ui.Element
	ctxSwitcherEl       ui.Element
	sidebarEl           ui.Element
	sidebarNavEls       [sectionCount]ui.Element
	mainHostEl          ui.Element
	inspectorEl         ui.Element

	// External editor non-blocking session dialog (e.g. Windows 11 tabbed Notepad)
	extEditMu       sync.Mutex
	extEditSess     *externalEditorSession
	extEditOpen     *ui.Signal[bool]
	extEditTitle    *ui.Signal[string]
	extEditEditor   *ui.Signal[string]
	extEditFile     *ui.Signal[string]
	extEditModified *ui.Signal[bool]
	extEditErr      *ui.Signal[string]

	// Preference persistence
	prefMu      sync.Mutex
	prefStore   PrefStore
	prefLoading bool
	prefTimer   *time.Timer

	// Native System Tray & Window handle (desktop runtime only)
	trayMu       sync.Mutex
	tray         *mygo.Tray
	mainWin      *mygo.Window
	trayAttached atomic.Bool
	quitting     atomic.Bool

	// Cluster & Helm data
	snapshot        *ui.Signal[*kube.ClusterSnapshot]
	metrics         *ui.Signal[*kube.MetricsSnapshot]
	metricsMu       sync.Mutex
	metricsFetching bool
	helmReleases    *ui.Signal[*[]helm.ReleaseItem]
	helmListLoading *ui.Signal[bool]
	helmErr         *ui.Signal[string]
	loading         *ui.Signal[bool]
	watchConnecting *ui.Signal[bool]
	opBusy          *ui.Signal[bool]
	contextGen      atomic.Uint64
	refreshMu       sync.Mutex
	refreshCancel   context.CancelFunc
	crdInstSeq      atomic.Uint64
	helmDetailSeq   atomic.Uint64

	// Table sort & selection signals
	nodeSort *ui.Signal[ui.SortOrder]
	nodeSel  *ui.Signal[string]
	podSort  *ui.Signal[ui.SortOrder]
	podSel   *ui.Signal[string]
	depSort  *ui.Signal[ui.SortOrder]
	depSel   *ui.Signal[string]
	rsSort   *ui.Signal[ui.SortOrder]
	rsSel    *ui.Signal[string]
	stsSort  *ui.Signal[ui.SortOrder]
	stsSel   *ui.Signal[string]
	dsSort   *ui.Signal[ui.SortOrder]
	dsSel    *ui.Signal[string]
	jobSort  *ui.Signal[ui.SortOrder]
	jobSel   *ui.Signal[string]
	cjSort   *ui.Signal[ui.SortOrder]
	cjSel    *ui.Signal[string]
	hpaSort  *ui.Signal[ui.SortOrder]
	hpaSel   *ui.Signal[string]
	pdbSort  *ui.Signal[ui.SortOrder]
	pdbSel   *ui.Signal[string]
	svcSort  *ui.Signal[ui.SortOrder]
	svcSel   *ui.Signal[string]
	ingSort     *ui.Signal[ui.SortOrder]
	ingSel      *ui.Signal[string]
	gwTab       *ui.Signal[int]
	gwRouteKind *ui.Signal[string]
	gwSort      *ui.Signal[ui.SortOrder]
	gwSel       *ui.Signal[string]
	gwRouteSort *ui.Signal[ui.SortOrder]
	gwRouteSel  *ui.Signal[string]
	gwClassSort *ui.Signal[ui.SortOrder]
	gwClassSel  *ui.Signal[string]
	pvcSort     *ui.Signal[ui.SortOrder]
	pvcSel   *ui.Signal[string]
	pvSort   *ui.Signal[ui.SortOrder]
	pvSel    *ui.Signal[string]
	scSort   *ui.Signal[ui.SortOrder]
	scSel    *ui.Signal[string]
	cmSort   *ui.Signal[ui.SortOrder]
	cmSel    *ui.Signal[string]
	secSort  *ui.Signal[ui.SortOrder]
	secSel   *ui.Signal[string]
	crdSort  *ui.Signal[ui.SortOrder]
	crdSel   *ui.Signal[string]
	evtSort  *ui.Signal[ui.SortOrder]
	evtSel   *ui.Signal[string]
	helmSort *ui.Signal[ui.SortOrder]
	helmSel  *ui.Signal[string]

	// Dynamic CRD Instance Browser state
	activeCRD      *ui.Signal[*kube.CRDItem]
	crdInstances   *ui.Signal[*[]kube.CRInstanceItem]
	crdInstLoading *ui.Signal[bool]
	crdInstErr     *ui.Signal[string]
	crdInstSort    *ui.Signal[ui.SortOrder]
	crdInstSel     *ui.Signal[string]

	// Inspector state
	inspector       *ui.Signal[*inspectorState]
	inspTab         *ui.Signal[int]
	inspClean       *ui.Signal[bool]
	inspWrap        *ui.Signal[bool]
	inspFilter      *ui.Signal[string]
	inspFilterOpen   *ui.Signal[bool]
	inspActionsOpen  *ui.Signal[bool]
	inspLogOptsOpen  *ui.Signal[bool]
	inspDiffOptsOpen *ui.Signal[bool]
	inspFormatting     *ui.Signal[bool]
	inspFormatSeq      atomic.Uint64
	inspRawLoading     *ui.Signal[bool]
	inspRawSeq         atomic.Uint64
	inspEvents         *ui.Signal[*[]kube.EventItem]
	inspEventsLoading  *ui.Signal[bool]
	inspEventsErr      *ui.Signal[string]
	inspEventsFilter   *ui.Signal[string]
	inspEventsWarnOnly *ui.Signal[bool]
	inspEventsSort     *ui.Signal[ui.SortOrder]
	inspEventsSel      *ui.Signal[string]
	inspEventsSeq      atomic.Uint64
	inspEventsLoaded   string
	inspEditor         *editor.State
	secretReveal     *ui.Signal[bool]
	cmSelectedKey    *ui.Signal[string]
	cmCertViewMode   *ui.Signal[int]
	cmKeyPickerOpen  *ui.Signal[bool]
	cmKeySearch      *ui.Signal[string]
	podContainer     *ui.Signal[string]
	podTail          *ui.Signal[string]
	podPrevLogs      *ui.Signal[bool]
	podTimestamps    *ui.Signal[bool]
	podFollow        *ui.Signal[bool]
	podStreamLive    *ui.Signal[bool]
	podLogsLoading   *ui.Signal[bool]
	podLogsLoaded    string
	podLogs          *ui.Signal[string]
	podLogFind       *ui.Signal[string]
	podLogFindStatus *ui.Signal[terminal.SearchStatus]
	logTermMu        sync.Mutex
	logTerm          *terminal.Terminal
	logTermConn      *readOnlyLogConn
	logTermID        *ui.Signal[int]
	logStreamMu     sync.Mutex
	logStreamCancel context.CancelFunc
	logStreamSeq    uint64

	// Interactive Pod Exec Shell (mygo/plugins/terminal)
	execMu        sync.Mutex
	execTerm      *terminal.Terminal
	execConn      *kube.PodExecConn
	execSessionID *ui.Signal[int]
	execShell     *ui.Signal[string]
	execStatus    *ui.Signal[string]
	execErr       *ui.Signal[string]

	// Local Port-Forwarding Manager & Modal
	pfManager       *kube.PortForwardManager
	portForwards    *ui.Signal[*[]kube.PortForwardItem]
	pfSort          *ui.Signal[ui.SortOrder]
	pfSel           *ui.Signal[string]
	pfPendingOpenMu sync.Mutex
	pfPendingOpen   map[string]bool
	pfModalOpen     *ui.Signal[bool]
	pfModalKind     *ui.Signal[string]
	pfModalNS       *ui.Signal[string]
	pfModalName     *ui.Signal[string]
	pfModalPorts    *ui.Signal[*[]int]
	pfModalRemote   *ui.Signal[float64]
	pfModalLocal    *ui.Signal[float64]
	pfModalAutoOpen *ui.Signal[bool]
	pfModalErr      *ui.Signal[string]

	// Live Kubernetes Watch Informer Hub
	watchMu       sync.Mutex
	watchCancel   context.CancelFunc
	watchHub      *kube.WatchHub
	helmRefreshMu sync.Mutex
	helmFetching  bool

	// Helm Release Inspector state
	helmDetail      *ui.Signal[*helm.ReleaseDetail]
	helmLoading     *ui.Signal[bool]
	helmHistLoading *ui.Signal[bool]
	helmHistSeq     atomic.Uint64
	helmHistLoaded  string
	helmInspTab     *ui.Signal[int]
	helmDiffRev     *ui.Signal[int]
	helmDiffMode    *ui.Signal[int]
	helmDiffLayout  *ui.Signal[int] // 0 = Split, 1 = Unified
	helmDiffExpand  *ui.Signal[bool]
	helmDiffHunkIdx *ui.Signal[int]
	helmEditor      *editor.State
	helmDiffEditor  *editor.DiffState

	// Helm Repositories & Chart Browser state
	helmRepos       *ui.Signal[*[]helm.RepoItem]
	helmCharts      *ui.Signal[*[]helm.ChartItem]
	helmRepoFilter  *ui.Signal[string]
	helmChartQuery  *ui.Signal[string]
	helmChartSort   *ui.Signal[ui.SortOrder]
	helmChartSel    *ui.Signal[string]
	newRepoName     *ui.Signal[string]
	newRepoURL      *ui.Signal[string]
	helmRepoLoading *ui.Signal[bool]

	// Confirmation AlertDialog
	confirmOpen *ui.Signal[bool]
	confirmData *confirmState

	// Scale Workload Dialog
	scaleOpen     *ui.Signal[bool]
	scaleKind     *ui.Signal[string]
	scaleNS       *ui.Signal[string]
	scaleName     *ui.Signal[string]
	scaleReplicas *ui.Signal[float64]

	// Edit & Apply YAML Dialog
	yamlEditOpen *ui.Signal[bool]
	yamlEditWrap *ui.Signal[bool]
	yamlEditErr  *ui.Signal[string]
	yamlEditor   *editor.State

	// Paste / Import Kubeconfig Modal
	kcPasteOpen           *ui.Signal[bool]
	kcPasteName           *ui.Signal[string]
	kcPasteErr            *ui.Signal[string]
	kubeconfigPasteEditor *editor.State

	// Helm Install / Upgrade Dialog
	helmModalOpen      *ui.Signal[bool]
	helmModalIsUpgrade *ui.Signal[bool]
	helmModalName      *ui.Signal[string]
	helmModalNS        *ui.Signal[string]
	helmModalChart     *ui.Signal[string]
	helmModalRepoURL   *ui.Signal[string]
	helmModalVersion   *ui.Signal[string]
	helmModalCreateNS  *ui.Signal[bool]
	helmModalReuseVals *ui.Signal[bool]
	helmModalResetVals *ui.Signal[bool]
	helmModalWrap      *ui.Signal[bool]
	helmModalErr       *ui.Signal[string]
	helmValuesEditor   *editor.State
}

func New(client *kube.Client, helmClient *helm.Client) *App {
	if client != nil && helmClient != nil {
		helmClient.SetRestConfigProvider(client.RestConfig)
	}
	emptyRels := []helm.ReleaseItem{}
	emptyRepos := []helm.RepoItem{}
	emptyCharts := []helm.ChartItem{}
	emptyCRDInst := []kube.CRInstanceItem{}
	emptyInspEvts := []kube.EventItem{}
	emptyPFs := []kube.PortForwardItem{}
	emptyPorts := []int{}
	emptyCtxs := []kube.ContextInfo{}
	emptyKCPaths := []string{}
	detectedEds := DetectExternalEditors()

	a := &App{
		client:           client,
		helm:             helmClient,
		sidebarWidth:     ui.NewSignal[float32](215),
		inspectorHeight:  ui.NewSignal[float32](270),
		section:          ui.NewSignal(sectionOverview),
		hasClient:        ui.NewSignal(client != nil),
		kubeContext:      ui.NewSignal(""),
		activeServer:     ui.NewSignal(""),
		contextsList:     ui.NewSignal(&emptyCtxs),
		kubeconfigPaths:  ui.NewSignal(&emptyKCPaths),
		kubeconfigErr:    ui.NewSignal(""),
		ctxPickerOpen:    ui.NewSignal(false),
		ctxPickerSearch:  ui.NewSignal(""),
		clusterSwitching: ui.NewSignal(false),
		namespace:        ui.NewSignal("All Namespaces"),
		search:          ui.NewSignal(""),
		drillReturn:     ui.NewSignal[*drillReturnState](nil),
		autoRefresh:     ui.NewSignal(true),
		themeMode:           ui.NewSignal(0),
		themePreset:         ui.NewSignal("default"),
		accentColor:         ui.NewSignal(""),
		uiDensity:           ui.NewSignal(1),
		uiScale:             ui.NewSignal[float64](defaultUIScale),
		language:            ui.NewSignal(langAuto),
		languageLabel:       ui.NewSignal(languageLabelForID(langAuto)),
		editorFontSize:      ui.NewSignal[float64](12.5),
		termFontSize:        ui.NewSignal[float64](13),
		externalEditor:      ui.NewSignal("builtin"),
		externalEditorLabel: ui.NewSignal("Built-in Editor"),
		customEditorCmd:     ui.NewSignal(""),
		detectedEditors:     ui.NewSignal(&detectedEds),
		restoreLastCtx:      ui.NewSignal(true),
		minimizeToTray:      ui.NewSignal(false),
		prefsOpen:           ui.NewSignal(false),
		prefsTab:            ui.NewSignal(0),

		extEditOpen:     ui.NewSignal(false),
		extEditTitle:    ui.NewSignal(""),
		extEditEditor:   ui.NewSignal(""),
		extEditFile:     ui.NewSignal(""),
		extEditModified: ui.NewSignal(false),
		extEditErr:      ui.NewSignal(""),

		snapshot:        ui.NewSignal(&kube.ClusterSnapshot{Namespaces: []string{"All Namespaces"}}),
		metrics:         ui.NewSignal(&kube.MetricsSnapshot{}),
		helmReleases:    ui.NewSignal(&emptyRels),
		helmListLoading: ui.NewSignal(false),
		helmErr:         ui.NewSignal(""),
		loading:         ui.NewSignal(false),
		watchConnecting: ui.NewSignal(false),
		opBusy:          ui.NewSignal(false),

		nodeSort: ui.NewSignal(ui.SortOrder{Column: "name"}),
		nodeSel:  ui.NewSignal(""),
		podSort:  ui.NewSignal(ui.SortOrder{Column: "name"}),
		podSel:   ui.NewSignal(""),
		depSort:  ui.NewSignal(ui.SortOrder{Column: "name"}),
		depSel:   ui.NewSignal(""),
		rsSort:   ui.NewSignal(ui.SortOrder{Column: "name"}),
		rsSel:    ui.NewSignal(""),
		stsSort:  ui.NewSignal(ui.SortOrder{Column: "name"}),
		stsSel:   ui.NewSignal(""),
		dsSort:   ui.NewSignal(ui.SortOrder{Column: "name"}),
		dsSel:    ui.NewSignal(""),
		jobSort:  ui.NewSignal(ui.SortOrder{Column: "name"}),
		jobSel:   ui.NewSignal(""),
		cjSort:   ui.NewSignal(ui.SortOrder{Column: "name"}),
		cjSel:    ui.NewSignal(""),
		hpaSort:  ui.NewSignal(ui.SortOrder{Column: "name"}),
		hpaSel:   ui.NewSignal(""),
		pdbSort:  ui.NewSignal(ui.SortOrder{Column: "name"}),
		pdbSel:   ui.NewSignal(""),
		svcSort:  ui.NewSignal(ui.SortOrder{Column: "name"}),
		svcSel:   ui.NewSignal(""),
		ingSort:     ui.NewSignal(ui.SortOrder{Column: "name"}),
		ingSel:      ui.NewSignal(""),
		gwTab:       ui.NewSignal(0),
		gwRouteKind: ui.NewSignal(allRouteTypesCanonical),
		gwSort:      ui.NewSignal(ui.SortOrder{Column: "name"}),
		gwSel:       ui.NewSignal(""),
		gwRouteSort: ui.NewSignal(ui.SortOrder{Column: "name"}),
		gwRouteSel:  ui.NewSignal(""),
		gwClassSort: ui.NewSignal(ui.SortOrder{Column: "name"}),
		gwClassSel:  ui.NewSignal(""),
		pvcSort:     ui.NewSignal(ui.SortOrder{Column: "name"}),
		pvcSel:   ui.NewSignal(""),
		pvSort:   ui.NewSignal(ui.SortOrder{Column: "name"}),
		pvSel:    ui.NewSignal(""),
		scSort:   ui.NewSignal(ui.SortOrder{Column: "name"}),
		scSel:    ui.NewSignal(""),
		cmSort:   ui.NewSignal(ui.SortOrder{Column: "name"}),
		cmSel:    ui.NewSignal(""),
		secSort:  ui.NewSignal(ui.SortOrder{Column: "name"}),
		secSel:   ui.NewSignal(""),
		crdSort:  ui.NewSignal(ui.SortOrder{Column: "kind"}),
		crdSel:   ui.NewSignal(""),
		evtSort:  ui.NewSignal(ui.SortOrder{Column: "age"}),
		evtSel:   ui.NewSignal(""),
		helmSort: ui.NewSignal(ui.SortOrder{Column: "name"}),
		helmSel:  ui.NewSignal(""),

		activeCRD:      ui.NewSignal[*kube.CRDItem](nil),
		crdInstances:   ui.NewSignal(&emptyCRDInst),
		crdInstLoading: ui.NewSignal(false),
		crdInstErr:     ui.NewSignal(""),
		crdInstSort:    ui.NewSignal(ui.SortOrder{Column: "name"}),
		crdInstSel:     ui.NewSignal(""),

		inspector:        ui.NewSignal(&inspectorState{}),
		inspTab:          ui.NewSignal(0),
		inspClean:        ui.NewSignal(true),
		inspWrap:         ui.NewSignal(false),
		inspFilter:       ui.NewSignal(""),
		inspFilterOpen:   ui.NewSignal(false),
		inspActionsOpen:  ui.NewSignal(false),
		inspLogOptsOpen:  ui.NewSignal(false),
		inspDiffOptsOpen: ui.NewSignal(false),
		inspFormatting:     ui.NewSignal(false),
		inspRawLoading:     ui.NewSignal(false),
		inspEvents:         ui.NewSignal(&emptyInspEvts),
		inspEventsLoading:  ui.NewSignal(false),
		inspEventsErr:      ui.NewSignal(""),
		inspEventsFilter:   ui.NewSignal(""),
		inspEventsWarnOnly: ui.NewSignal(false),
		inspEventsSort:     ui.NewSignal(ui.SortOrder{Column: "age"}),
		inspEventsSel:      ui.NewSignal(""),
		inspEditor:         newReadOnlyCodeEditor(langYAML, false),
		secretReveal:     ui.NewSignal(false),
		cmSelectedKey:    ui.NewSignal(""),
		cmCertViewMode:   ui.NewSignal(0),
		cmKeyPickerOpen:  ui.NewSignal(false),
		cmKeySearch:      ui.NewSignal(""),
		podContainer:     ui.NewSignal(""),
		podTail:          ui.NewSignal("200"),
		podPrevLogs:      ui.NewSignal(false),
		podTimestamps:    ui.NewSignal(false),
		podFollow:        ui.NewSignal(false),
		podStreamLive:    ui.NewSignal(false),
		podLogsLoading:   ui.NewSignal(false),
		podLogs:          ui.NewSignal(""),
		podLogFind:       ui.NewSignal(""),
		podLogFindStatus: ui.NewSignal(terminal.SearchStatus{}),
		logTermID:        ui.NewSignal(0),

		execSessionID: ui.NewSignal(0),
		execShell:     ui.NewSignal("Auto (bash/sh)"),
		execStatus:    ui.NewSignal("Idle"),
		execErr:       ui.NewSignal(""),

		portForwards:    ui.NewSignal(&emptyPFs),
		pfSort:          ui.NewSignal(ui.SortOrder{Column: "local"}),
		pfSel:           ui.NewSignal(""),
		pfPendingOpen:   make(map[string]bool),
		pfModalOpen:     ui.NewSignal(false),
		pfModalKind:     ui.NewSignal("Service"),
		pfModalNS:       ui.NewSignal("default"),
		pfModalName:     ui.NewSignal(""),
		pfModalPorts:    ui.NewSignal(&emptyPorts),
		pfModalRemote:   ui.NewSignal[float64](80),
		pfModalLocal:    ui.NewSignal[float64](8080),
		pfModalAutoOpen: ui.NewSignal(true),
		pfModalErr:      ui.NewSignal(""),

		helmDetail:      ui.NewSignal[*helm.ReleaseDetail](nil),
		helmLoading:     ui.NewSignal(false),
		helmHistLoading: ui.NewSignal(false),
		helmInspTab:     ui.NewSignal(0),
		helmDiffRev:     ui.NewSignal(0),
		helmDiffMode:    ui.NewSignal(0),
		helmDiffLayout:  ui.NewSignal(0),
		helmDiffExpand:  ui.NewSignal(false),
		helmDiffHunkIdx: ui.NewSignal(0),
		helmEditor:      newReadOnlyCodeEditor(langYAML, false),
		helmDiffEditor:  newYAMLDiffState(),

		helmRepos:       ui.NewSignal(&emptyRepos),
		helmCharts:      ui.NewSignal(&emptyCharts),
		helmRepoFilter:  ui.NewSignal("All Repositories"),
		helmChartQuery:  ui.NewSignal(""),
		helmChartSort:   ui.NewSignal(ui.SortOrder{Column: "chart"}),
		helmChartSel:    ui.NewSignal(""),
		newRepoName:     ui.NewSignal(""),
		newRepoURL:      ui.NewSignal(""),
		helmRepoLoading: ui.NewSignal(false),

		confirmOpen: ui.NewSignal(false),
		confirmData: &confirmState{Title: "Confirm", ActionLabel: "Confirm"},

		scaleOpen:     ui.NewSignal(false),
		scaleKind:     ui.NewSignal("Deployment"),
		scaleNS:       ui.NewSignal(""),
		scaleName:     ui.NewSignal(""),
		scaleReplicas: ui.NewSignal[float64](1),

		yamlEditOpen: ui.NewSignal(false),
		yamlEditWrap: ui.NewSignal(false),
		yamlEditErr:  ui.NewSignal(""),
		yamlEditor:   newWritableYAMLEditor("# Paste or edit a Kubernetes resource manifest (YAML)..."),

		kcPasteOpen:           ui.NewSignal(false),
		kcPasteName:           ui.NewSignal("imported-cluster"),
		kcPasteErr:            ui.NewSignal(""),
		kubeconfigPasteEditor: newWritableYAMLEditor("# Paste kubeconfig YAML here..."),

		helmModalOpen:      ui.NewSignal(false),
		helmModalIsUpgrade: ui.NewSignal(false),
		helmModalName:      ui.NewSignal(""),
		helmModalNS:        ui.NewSignal("default"),
		helmModalChart:     ui.NewSignal(""),
		helmModalRepoURL:   ui.NewSignal(""),
		helmModalVersion:   ui.NewSignal(""),
		helmModalCreateNS:  ui.NewSignal(true),
		helmModalReuseVals: ui.NewSignal(false),
		helmModalResetVals: ui.NewSignal(false),
		helmModalWrap:      ui.NewSignal(false),
		helmModalErr:       ui.NewSignal(""),
		helmValuesEditor:   newWritableYAMLEditor("# Custom values.yaml overrides"),
	}

	a.pfManager = kube.NewPortForwardManager(func(list []kube.PortForwardItem) {
		var openURL string
		a.pfPendingOpenMu.Lock()
		for _, pf := range list {
			if pf.Status == "Active" && pf.LocalPort > 0 && a.pfPendingOpen[pf.ID] {
				delete(a.pfPendingOpen, pf.ID)
				openURL = pf.LocalURL()
			} else if pf.Status == "Error" {
				delete(a.pfPendingOpen, pf.ID)
			}
		}
		a.pfPendingOpenMu.Unlock()

		a.postUI(func() {
			cp := append([]kube.PortForwardItem(nil), list...)
			a.portForwards.Set(&cp)
			a.refreshTray()
			if openURL != "" && a.uiCtx != nil {
				a.uiCtx.OpenURL(openURL)
			}
		})
	})

	a.syncClientSignals()
	return a
}

func (a *App) SetHasWindow(v bool)             { a.hasWindow = v }
func (a *App) SetExplicitKubeconfig(p string)  { a.explicitKubeconfig = strings.TrimSpace(p) }
func (a *App) SetInitialKubeconfigError(e error) {
	if e != nil {
		a.kubeconfigErr.Set(e.Error())
	}
}
func (a *App) AutoRefreshEnabled() bool        { return a.autoRefresh.Peek() }
func (a *App) ActiveWatchesCount() int         { return a.snapshot.Peek().ActiveWatches }

func (a *App) applyUIScale() {
	if a.uiCtx == nil {
		return
	}
	pct := normalizeUIScale(a.uiScale.Peek())
	a.uiCtx.SetZoom(float32(pct / 100.0))
}

func (a *App) setUIScale(pct float64, showToast bool) {
	if pct < minUIScale {
		pct = minUIScale
	}
	if pct > maxUIScale {
		pct = maxUIScale
	}
	pct = normalizeUIScale(pct)
	if a.uiScale.Peek() == pct {
		return
	}
	a.uiScale.Set(pct)
	a.applyUIScale()
	msg := a.tf("toast.uiScale", int(math.Round(pct)))
	a.announce(msg)
	if showToast && !a.prefsOpen.Peek() {
		a.toast(msg)
	}
}

func (a *App) zoomIn() {
	cur := normalizeUIScale(a.uiScale.Peek())
	for _, step := range uiScaleShortcutSteps {
		if step > cur+0.1 {
			a.setUIScale(step, true)
			return
		}
	}
	a.setUIScale(maxUIScale, true)
}

func (a *App) zoomOut() {
	cur := normalizeUIScale(a.uiScale.Peek())
	for i := len(uiScaleShortcutSteps) - 1; i >= 0; i-- {
		if uiScaleShortcutSteps[i] < cur-0.1 {
			a.setUIScale(uiScaleShortcutSteps[i], true)
			return
		}
	}
	a.setUIScale(minUIScale, true)
}

func (a *App) resetZoom() {
	a.setUIScale(defaultUIScale, true)
}

func (a *App) applyEditorFontSize(size float32) {
	if size < 10 {
		size = 12.5
	}
	for _, st := range []*editor.State{a.inspEditor, a.helmEditor, a.yamlEditor, a.helmValuesEditor, a.kubeconfigPasteEditor} {
		if st != nil && st.Font.Size != size {
			st.Font.Size = size
			st.Refresh()
		}
	}
	if a.helmDiffEditor != nil && a.helmDiffEditor.Font.Size != size {
		a.helmDiffEditor.Font.Size = size
		a.helmDiffEditor.Refresh()
	}
}

func (a *App) syncEditorThemesOnly(dark bool) {
	bundle := resolveThemeBundle(a.themePreset.Peek(), a.accentColor.Peek(), a.uiDensity.Peek())
	edTheme := bundle.lightEd
	if dark {
		edTheme = bundle.darkEd
	}
	size := float32(a.editorFontSize.Peek())
	for _, st := range []*editor.State{a.inspEditor, a.helmEditor, a.yamlEditor, a.helmValuesEditor, a.kubeconfigPasteEditor} {
		if st != nil {
			st.Theme = edTheme
			st.Font.Size = size
			st.Refresh()
		}
	}
	if a.helmDiffEditor != nil {
		a.helmDiffEditor.Theme = edTheme
		a.helmDiffEditor.Font.Size = size
		a.helmDiffEditor.Refresh()
	}
}

func (a *App) applyActiveTheme() {
	mode := a.themeMode.Peek()
	var prefs ui.Preferences
	if a.uiCtx != nil {
		prefs = ui.Untrack(a.uiCtx.Preferences)
	}
	bundle := resolveThemeBundleWithPrefs(a.themePreset.Peek(), a.accentColor.Peek(), a.uiDensity.Peek(), prefs)

	if a.uiCtx != nil {
		switch mode {
		case 1:
			a.uiCtx.SetTheme(bundle.lightUI)
			if a.hasWindow {
				mygo.Theme.SetSource(mygo.ThemeLight)
			}
		case 2:
			a.uiCtx.SetTheme(bundle.darkUI)
			if a.hasWindow {
				mygo.Theme.SetSource(mygo.ThemeDark)
			}
		default:
			a.uiCtx.SetThemes(bundle.lightUI, bundle.darkUI)
			if a.hasWindow {
				mygo.Theme.SetSource(mygo.ThemeSystem)
			}
		}
	}

	effectiveDark := mode == 2
	if mode == 0 && a.uiCtx != nil {
		if cur := ui.Untrack(a.uiCtx.Theme); cur != nil {
			effectiveDark = cur.Dark
		}
	}
	a.syncEditorThemesOnly(effectiveDark)

	a.execMu.Lock()
	execTerm := a.execTerm
	a.execMu.Unlock()
	a.logTermMu.Lock()
	logTerm := a.logTerm
	a.logTermMu.Unlock()
	if execTerm != nil || logTerm != nil {
		termLight, termDark := bundle.lightTerm, bundle.darkTerm
		switch mode {
		case 1:
			termDark = bundle.lightTerm
		case 2:
			termLight = bundle.darkTerm
		}
		font := terminal.Font{
			Family: "SF Mono, Menlo, Cascadia Mono, Consolas, JetBrains Mono, monospace",
			Size:   float32(a.termFontSize.Peek()),
		}
		if execTerm != nil {
			execTerm.SetTheme(termLight, termDark)
			execTerm.SetFont(font)
		}
		if logTerm != nil {
			logTerm.SetTheme(termLight, termDark)
			logTerm.SetFont(font)
		}
	}
}

func (a *App) allNamespaces() []string {
	sn := a.snapshot.Get()
	rels := *a.helmReleases.Get()
	allLbl := a.t("ns.all")
	seen := make(map[string]bool, len(sn.Namespaces))
	for _, n := range sn.Namespaces {
		if !isAllNamespaces(n) {
			seen[n] = true
		}
	}
	for _, r := range rels {
		if !isAllNamespaces(r.Namespace) {
			seen[r.Namespace] = true
		}
	}
	nss := make([]string, 0, len(seen))
	for n := range seen {
		nss = append(nss, n)
	}
	sort.Strings(nss)
	return append([]string{allLbl}, nss...)
}

func (a *App) postUI(fn func()) {
	if a.uiCtx != nil {
		a.uiCtx.Post(fn)
		return
	}
	mygo.RunOnMain(fn)
}

func (a *App) toast(msg string) {
	a.postUI(func() {
		if a.uiCtx != nil {
			a.uiCtx.Toast(msg)
		}
	})
}

func (a *App) copyText(text, label string) {
	if a.uiCtx != nil {
		a.uiCtx.WriteClipboard(text)
		a.uiCtx.Toast(a.tf("common.copied", label))
	}
}

func (a *App) askConfirm(title, message, actionLabel string, destructive bool, fn func()) {
	a.confirmData = &confirmState{
		Title:       title,
		Message:     message,
		ActionLabel: actionLabel,
		Destructive: destructive,
		OnConfirm:   fn,
	}
	a.confirmOpen.Set(true)
}

func (a *App) refreshHelmAsync() {
	if a.helm == nil || a.client == nil {
		return
	}
	gen := a.contextGen.Load()
	hc := a.helm
	a.helmRefreshMu.Lock()
	if a.helmFetching {
		a.helmRefreshMu.Unlock()
		return
	}
	a.helmFetching = true
	a.helmRefreshMu.Unlock()

	a.postUI(func() {
		if a.contextGen.Load() == gen {
			a.helmListLoading.Set(true)
		}
	})

	go func() {
		defer func() {
			a.helmRefreshMu.Lock()
			a.helmFetching = false
			a.helmRefreshMu.Unlock()
		}()
		rels, err := hc.ListReleases("")
		a.postUI(func() {
			if a.contextGen.Load() != gen {
				return
			}
			a.helmListLoading.Set(false)
			if err != nil {
				a.helmErr.Set(err.Error())
				return
			}
			a.helmErr.Set("")
			a.helmReleases.Set(&rels)
		})
	}()
}

func (a *App) startWatchers() {
	if a.client == nil {
		return
	}
	a.stopWatchers()

	gen := a.contextGen.Load()
	client := a.client
	ctx, cancel := context.WithCancel(context.Background())
	hub := kube.NewWatchHub(
		client,
		func(snap *kube.ClusterSnapshot) {
			a.postUI(func() {
				if a.contextGen.Load() != gen {
					return
				}
				a.snapshot.Set(snap)
				if !snap.Syncing || snap.SyncDone > 0 || snap.Err != "" {
					a.clusterSwitching.Set(false)
				}
				if !snap.Syncing || snap.Err != "" {
					a.watchConnecting.Set(false)
				}
			})
		},
		func(kind, ns, name, rawJSON string) {
			a.postUI(func() {
				if a.contextGen.Load() != gen {
					return
				}
				ins := a.inspector.Peek()
				if ins.Open && ins.Kind == kind && ins.Namespace == ns && ins.Name == name {
					if ins.RawJSON == rawJSON {
						return
					}
					upd := *ins
					upd.RawJSON = rawJSON
					if kind == "Node" {
						upd.Unschedulable = kube.IsNodeUnschedulable(rawJSON)
					}
					a.inspector.Set(&upd)
				}
			})
		},
		a.refreshHelmAsync,
	)

	ins := a.inspector.Peek()
	if ins.Open && ins.Kind != "HelmRelease" {
		hub.SetInspectedTarget(ins.Kind, ins.Namespace, ins.Name)
	} else {
		hub.SetInspectedTarget("", "", "")
	}

	a.watchMu.Lock()
	a.watchCancel = cancel
	a.watchHub = hub
	a.watchMu.Unlock()

	a.postUI(func() {
		if a.contextGen.Load() == gen {
			a.watchConnecting.Set(true)
		}
	})
	go hub.Run(ctx)
	go a.runMetricsPoller(ctx, gen)
}

func (a *App) refreshMetricsAsync() {
	if a.client == nil {
		return
	}
	gen := a.contextGen.Load()
	client := a.client
	a.metricsMu.Lock()
	if a.metricsFetching {
		a.metricsMu.Unlock()
		return
	}
	a.metricsFetching = true
	a.metricsMu.Unlock()

	go func() {
		defer func() {
			a.metricsMu.Lock()
			a.metricsFetching = false
			a.metricsMu.Unlock()
		}()
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		m := client.FetchMetrics(ctx)
		if ctx.Err() != nil || a.contextGen.Load() != gen {
			return
		}
		mCopy := m
		a.postUI(func() {
			if a.contextGen.Load() != gen {
				return
			}
			a.metrics.Set(&mCopy)
		})
	}()
}

// runMetricsPoller refreshes CPU/Memory metrics every 15s only when live watch is
// enabled, metrics-server is supported, and the user is on a metrics-consuming view
// (Overview, Nodes, or Pods), avoiding any background overhead on large clusters.
func (a *App) runMetricsPoller(ctx context.Context, gen uint64) {
	a.refreshMetricsAsync()
	ticker := time.NewTicker(15 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if a.contextGen.Load() != gen || !a.autoRefresh.Peek() {
				continue
			}
			if cur := a.metrics.Peek(); cur != nil && cur.Unsupported {
				continue
			}
			sec := a.section.Peek()
			if sec != sectionOverview && sec != sectionNodes && sec != sectionPods {
				continue
			}
			a.refreshMetricsAsync()
		}
	}
}

func (a *App) stopWatchers() {
	a.watchMu.Lock()
	cancel := a.watchCancel
	a.watchCancel = nil
	a.watchHub = nil
	a.watchMu.Unlock()

	if cancel != nil {
		cancel()
		a.postUI(func() { a.watchConnecting.Set(false) })
	}
}

func (a *App) cancelPendingRefresh() {
	a.refreshMu.Lock()
	cancel := a.refreshCancel
	a.refreshCancel = nil
	a.refreshMu.Unlock()
	if cancel != nil {
		cancel()
	}
}

func (a *App) stopLogStream() {
	a.logStreamMu.Lock()
	cancel := a.logStreamCancel
	a.logStreamCancel = nil
	a.logStreamSeq++
	stopSeq := a.logStreamSeq
	a.logStreamMu.Unlock()

	if cancel != nil {
		cancel()
		a.postUI(func() {
			a.logStreamMu.Lock()
			same := a.logStreamSeq == stopSeq
			a.logStreamMu.Unlock()
			if same {
				a.podStreamLive.Set(false)
				a.podLogsLoading.Set(false)
			}
		})
	}
}

func (a *App) stopPodExecSession() {
	a.execMu.Lock()
	term := a.execTerm
	conn := a.execConn
	a.execTerm = nil
	a.execConn = nil
	a.execMu.Unlock()

	if conn != nil {
		_ = conn.Close()
	}
	if term != nil {
		term.Close()
	}
	a.execSessionID.Set(0)
	a.execStatus.Set("Idle")
	a.execErr.Set("")
}

func (a *App) findPodItem(snap *kube.ClusterSnapshot, ns, name string) (kube.PodItem, bool) {
	if snap == nil {
		return kube.PodItem{}, false
	}
	for _, p := range snap.Pods {
		if p.Namespace == ns && p.Name == name {
			return p, true
		}
	}
	return kube.PodItem{}, false
}

// inspectedPodShellReason returns an empty string when the inspected Pod is running
// (or not present in the cached snapshot), or a localized rejection message otherwise.
func (a *App) inspectedPodShellReason(ins *inspectorState, snap *kube.ClusterSnapshot) string {
	if ins == nil || ins.Kind != "Pod" {
		return ""
	}
	p, ok := a.findPodItem(snap, ins.Namespace, ins.Name)
	if !ok {
		return ""
	}
	if !p.CanExec() {
		st := p.Status
		if st == "" {
			st = "Unknown"
		}
		return a.tf("insp.shellPodNotRunning", st)
	}
	return ""
}

func (a *App) startPodExecSession() {
	a.stopPodExecSession()
	ins := a.inspector.Peek()
	if !ins.Open || ins.Kind != "Pod" {
		return
	}
	if reason := a.inspectedPodShellReason(ins, a.snapshot.Peek()); reason != "" {
		a.execStatus.Set(a.t("insp.shellUnavailable"))
		a.execErr.Set(reason)
		a.toast(reason)
		return
	}
	if a.client == nil {
		a.execErr.Set("No Kubernetes cluster connected.")
		a.execStatus.Set("Error")
		return
	}
	ns := ins.Namespace
	pod := ins.Name
	container := a.podContainer.Peek()
	shellProf := a.execShell.Peek()

	a.execErr.Set("")
	a.execStatus.Set("Connecting...")

	go func() {
		if err := terminal.Load(); err != nil {
			a.postUI(func() {
				a.execStatus.Set("Error")
				a.execErr.Set("Terminal initialization error: " + err.Error())
			})
			return
		}

		conn, err := kube.StartPodExec(context.Background(), a.client, ns, pod, container, shellProf, func(exitErr error) {
			a.postUI(func() {
				if exitErr != nil {
					a.execStatus.Set("Exited (" + exitErr.Error() + ")")
				} else {
					a.execStatus.Set("Disconnected")
				}
			})
		})
		if err != nil {
			a.postUI(func() {
				a.execStatus.Set("Error")
				a.execErr.Set("Exec connection failed: " + err.Error())
			})
			return
		}

		bundle := resolveThemeBundle(a.themePreset.Peek(), a.accentColor.Peek(), a.uiDensity.Peek())
		termLight, termDark := bundle.lightTerm, bundle.darkTerm
		switch a.themeMode.Peek() {
		case 1:
			termDark = bundle.lightTerm
		case 2:
			termLight = bundle.darkTerm
		}
		term, err := terminal.New(terminal.Options{
			Conn:      conn,
			Theme:     termLight,
			DarkTheme: termDark,
			Font: terminal.Font{
				Family: "SF Mono, Menlo, Cascadia Mono, Consolas, JetBrains Mono, monospace",
				Size:   float32(a.termFontSize.Peek()),
			},
			Padding: terminal.Padding{X: 10, Y: 6},
			OnCopy: func(_ string, by terminal.CopySource) {
				if by != terminal.CopyProgram {
					a.toast("Copied terminal selection")
				}
			},
		})
		if err != nil {
			_ = conn.Close()
			a.postUI(func() {
				a.execStatus.Set("Error")
				a.execErr.Set("Terminal init failed: " + err.Error())
			})
			return
		}

		a.postUI(func() {
			curIns := a.inspector.Peek()
			if !curIns.Open || curIns.Kind != "Pod" || curIns.Namespace != ns || curIns.Name != pod {
				term.Close()
				_ = conn.Close()
				return
			}
			a.execMu.Lock()
			a.execTerm = term
			a.execConn = conn
			a.execMu.Unlock()
			a.execStatus.Set("Connected")
			a.execSessionID.Update(func(v int) int { return v + 1 })
		})
	}()
}

func (a *App) Refresh() {
	if a.client == nil {
		return
	}
	a.cancelPendingRefresh()

	gen := a.contextGen.Load()
	client := a.client
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	a.refreshMu.Lock()
	a.refreshCancel = cancel
	a.refreshMu.Unlock()

	a.postUI(func() {
		if a.contextGen.Load() == gen {
			a.loading.Set(true)
		}
	})

	// Fetch Helm releases and live CPU/Memory metrics independently in parallel so they never block core K8s resources.
	a.refreshHelmAsync()
	a.refreshMetricsAsync()

	go func() {
		defer func() {
			cancel()
			a.refreshMu.Lock()
			if a.refreshCancel != nil {
				a.refreshCancel = nil
			}
			a.refreshMu.Unlock()
		}()

		snap := client.FetchSnapshotProgressive(ctx, func(partial kube.ClusterSnapshot) {
			if ctx.Err() != nil || a.contextGen.Load() != gen {
				return
			}
			pCopy := partial
			a.postUI(func() {
				if a.contextGen.Load() != gen {
					return
				}
				a.snapshot.Set(&pCopy)
				a.clusterSwitching.Set(false)
			})
		})

		if ctx.Err() != nil || a.contextGen.Load() != gen {
			a.postUI(func() {
				if a.contextGen.Load() == gen {
					a.loading.Set(false)
				}
			})
			return
		}

		a.watchMu.Lock()
		hub := a.watchHub
		a.watchMu.Unlock()
		if hub != nil {
			hub.SyncSnapshot(snap)
		}

		a.postUI(func() {
			if a.contextGen.Load() != gen {
				return
			}
			if hub == nil {
				a.snapshot.Set(&snap)
			}
			a.clusterSwitching.Set(false)
			a.loading.Set(false)
			if curCRD := a.activeCRD.Peek(); curCRD != nil && a.section.Peek() == sectionCRDs {
				a.loadCRDInstances(*curCRD)
			}
		})
	}()
}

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

func (a *App) reloadHelmRepos() {
	if a.helm == nil {
		return
	}
	repoFilter := a.helmRepoFilter.Peek()
	if isAllRepos(repoFilter) {
		repoFilter = allReposCanonical
	}
	query := a.helmChartQuery.Peek()
	go func() {
		repos, charts, _ := a.helm.ListReposAndSearchCharts(repoFilter, query, 400)
		a.postUI(func() {
			a.helmRepos.Set(&repos)
			a.helmCharts.Set(&charts)
		})
	}()
}

func (a *App) loadPodLogs() {
	a.stopLogStream()
	if a.client == nil {
		return
	}
	ins := a.inspector.Peek()
	if !ins.Open || ins.Kind != "Pod" {
		return
	}
	container := a.podContainer.Peek()
	tail, err := strconv.Atoi(a.podTail.Peek())
	if err != nil || tail <= 0 {
		tail = 200
	}
	prev := a.podPrevLogs.Peek()
	timestamps := a.podTimestamps.Peek()
	follow := a.podFollow.Peek() && !prev

	a.logStreamMu.Lock()
	a.logStreamSeq++
	seq := a.logStreamSeq
	var streamCtx context.Context
	if follow {
		var cancel context.CancelFunc
		streamCtx, cancel = context.WithCancel(context.Background())
		a.logStreamCancel = cancel
	}
	a.logStreamMu.Unlock()

	gen := a.contextGen.Load()
	client := a.client
	isCurrentSeq := func() bool {
		a.logStreamMu.Lock()
		defer a.logStreamMu.Unlock()
		return a.logStreamSeq == seq && a.contextGen.Load() == gen
	}

	if follow {
		a.podLogs.Set("")
		a.podLogsLoading.Set(true)
		a.podStreamLive.Set(true)
		go func() {
			logTerm := a.resetLogTerminal()
			if !isCurrentSeq() {
				if logTerm != nil {
					a.postUI(a.closeLogTerminal)
				}
				return
			}
			firstChunk := true
			prevCR := false
			err := client.StreamPodLogs(streamCtx, ins.Namespace, ins.Name, container, tail, false, timestamps, func(chunk string) {
				if !isCurrentSeq() {
					return
				}
				if logTerm != nil {
					if norm := normalizeLogChunkForVT([]byte(chunk), &prevCR); len(norm) > 0 {
						logTerm.Feed(norm)
					}
					if firstChunk {
						firstChunk = false
						a.postUI(func() {
							if isCurrentSeq() {
								a.podLogsLoading.Set(false)
							}
						})
					}
					return
				}
				a.postUI(func() {
					if !isCurrentSeq() {
						return
					}
					if firstChunk {
						firstChunk = false
						a.podLogsLoading.Set(false)
						a.podLogs.Set(kube.AppendRollingLog("", chunk, kube.MaxStreamingLogBytes))
						return
					}
					a.podLogs.Set(kube.AppendRollingLog(a.podLogs.Peek(), chunk, kube.MaxStreamingLogBytes))
				})
			})
			if logTerm != nil && isCurrentSeq() {
				if err != nil {
					if firstChunk {
						logTerm.Feed(normalizeLogChunkForVT([]byte("Error streaming logs: "+err.Error()+"\n"), &prevCR))
					} else {
						logTerm.Feed(normalizeLogChunkForVT([]byte("\n[stream ended: "+err.Error()+"]\n"), &prevCR))
					}
				} else if firstChunk {
					logTerm.Feed([]byte("(no log output)\r\n"))
				}
			}
			a.postUI(func() {
				if !isCurrentSeq() {
					return
				}
				a.podLogsLoading.Set(false)
				a.podStreamLive.Set(false)
				if logTerm == nil {
					if err != nil {
						if firstChunk {
							a.podLogs.Set("Error streaming logs: " + err.Error())
						} else {
							a.podLogs.Set(kube.AppendRollingLog(a.podLogs.Peek(), "\n[stream ended: "+err.Error()+"]\n", kube.MaxStreamingLogBytes))
						}
					} else if firstChunk {
						a.podLogs.Set("(no log output)")
					}
				}
			})
		}()
		return
	}

	a.podLogs.Set("")
	a.podLogsLoading.Set(true)
	go func() {
		logTerm := a.resetLogTerminal()
		if !isCurrentSeq() {
			if logTerm != nil {
				a.postUI(a.closeLogTerminal)
			}
			return
		}
		ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
		defer cancel()
		logs, err := client.FetchPodLogsWithOpts(ctx, ins.Namespace, ins.Name, container, tail, prev, timestamps)
		if !isCurrentSeq() {
			return
		}
		text := logs
		if err != nil {
			text = "Error fetching logs: " + err.Error()
		} else if strings.TrimSpace(logs) == "" {
			text = "(no log output)"
		}
		if logTerm != nil {
			prevCR := false
			logTerm.Feed(normalizeLogChunkForVT([]byte(text), &prevCR))
			a.postUI(func() {
				if isCurrentSeq() {
					a.podLogsLoading.Set(false)
				}
			})
			return
		}
		a.postUI(func() {
			if isCurrentSeq() {
				a.podLogsLoading.Set(false)
				a.podLogs.Set(text)
			}
		})
	}()
}

func (a *App) loadHelmDetail(ns, name string) {
	if a.helm == nil {
		return
	}
	gen := a.contextGen.Load()
	seq := a.helmDetailSeq.Add(1)
	a.helmHistSeq.Add(1)
	a.helmHistLoaded = ""
	a.helmHistLoading.Set(false)
	hc := a.helm
	a.helmLoading.Set(true)
	a.helmDetail.Set(nil)
	go func() {
		detail, err := hc.GetReleaseLatestDetail(ns, name)
		a.postUI(func() {
			if a.contextGen.Load() != gen || a.helmDetailSeq.Load() != seq {
				return
			}
			a.helmLoading.Set(false)
			if err != nil {
				a.helmDetail.Set(&helm.ReleaseDetail{
					Name:      name,
					Namespace: ns,
					Status:    "error",
					Notes:     "Error loading release details: " + err.Error(),
				})
				return
			}
			a.helmDiffRev.Set(0)
			a.helmDetail.Set(detail)
			if a.helmInspTab.Peek() == 4 {
				a.loadHelmHistory()
			}
		})
	}()
}

// loadHelmHistory lazily fetches revision history for the inspected Helm release
// the first time the user enters the History & Diff tab.
func (a *App) loadHelmHistory() {
	if a.helm == nil {
		return
	}
	ins := a.inspector.Peek()
	det := a.helmDetail.Peek()
	if !ins.Open || ins.Kind != "HelmRelease" || det == nil || det.Status == "error" || len(det.History) > 0 {
		return
	}
	key := det.Namespace + "/" + det.Name
	if a.helmHistLoaded == key {
		return
	}
	a.helmHistLoaded = key
	gen := a.contextGen.Load()
	detSeq := a.helmDetailSeq.Load()
	seq := a.helmHistSeq.Add(1)
	hc := a.helm
	ns, name := det.Namespace, det.Name

	a.helmHistLoading.Set(true)
	go func() {
		revs, err := hc.GetReleaseHistory(ns, name, 20)
		a.postUI(func() {
			if a.contextGen.Load() != gen || a.helmDetailSeq.Load() != detSeq || a.helmHistSeq.Load() != seq {
				return
			}
			a.helmHistLoading.Set(false)
			if err != nil || len(revs) == 0 {
				return
			}
			cur := a.helmDetail.Peek()
			if cur == nil || cur.Namespace != ns || cur.Name != name {
				return
			}
			upd := *cur
			upd.History = revs
			diffRev := 0
			for _, rv := range revs {
				if rv.Revision != upd.Revision {
					diffRev = rv.Revision
					break
				}
			}
			if diffRev == 0 {
				diffRev = revs[0].Revision
			}
			a.helmDiffRev.Set(diffRev)
			a.helmDetail.Set(&upd)
		})
	}()
}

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

func (a *App) copyResourceYAML(apiVersion, kind, ns, name, rawJSON string) {
	if rawJSON != "" {
		a.copyText(kube.JSONToYAML(rawJSON, true), "YAML")
		return
	}
	if a.client == nil {
		return
	}
	cli := a.client
	gen := a.contextGen.Load()
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		raw, err := cli.FetchResourceJSON(ctx, apiVersion, kind, ns, name)
		a.postUI(func() {
			if a.contextGen.Load() != gen {
				return
			}
			if err != nil {
				a.toast(err.Error())
				return
			}
			a.copyText(kube.JSONToYAML(raw, true), "YAML")
		})
	}()
}

func (a *App) copyResourceJSON(apiVersion, kind, ns, name, rawJSON string) {
	if rawJSON != "" {
		a.copyText(kube.PrettyJSON(rawJSON), "JSON")
		return
	}
	if a.client == nil {
		return
	}
	cli := a.client
	gen := a.contextGen.Load()
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		raw, err := cli.FetchResourceJSON(ctx, apiVersion, kind, ns, name)
		a.postUI(func() {
			if a.contextGen.Load() != gen {
				return
			}
			if err != nil {
				a.toast(err.Error())
				return
			}
			a.copyText(kube.PrettyJSON(raw), "JSON")
		})
	}()
}

func (a *App) copyCRInstanceJSON(it kube.CRInstanceItem) {
	if it.RawJSON != "" {
		a.copyText(kube.PrettyJSON(it.RawJSON), "JSON")
		return
	}
	if a.client == nil {
		return
	}
	cli := a.client
	gen := a.contextGen.Load()
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		raw, err := cli.FetchCRInstanceJSON(ctx, it)
		a.postUI(func() {
			if a.contextGen.Load() != gen {
				return
			}
			if err != nil {
				a.toast(err.Error())
				return
			}
			a.copyText(kube.PrettyJSON(raw), "JSON")
		})
	}()
}

func (a *App) copyEventJSON(ev kube.EventItem) {
	if ev.RawJSON != "" {
		a.copyText(kube.PrettyJSON(ev.RawJSON), "Event JSON")
		return
	}
	evCopy := ev
	cli := a.client
	gen := a.contextGen.Load()
	go func() {
		raw := ""
		if cli != nil && evCopy.Name != "" {
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			r, err := cli.FetchResourceJSON(ctx, "v1", "Event", evCopy.Namespace, evCopy.Name)
			cancel()
			if err == nil && r != "" {
				raw = r
			}
		}
		if raw == "" {
			raw = kube.SynthesizeEventJSON(evCopy)
		}
		a.postUI(func() {
			if a.contextGen.Load() != gen {
				return
			}
			a.copyText(kube.PrettyJSON(raw), "Event JSON")
		})
	}()
}

func (a *App) copyInspectorJSON() {
	ins := a.inspector.Peek()
	if !ins.Open || ins.Kind == "" || ins.Kind == "HelmRelease" {
		return
	}
	if ins.RawJSON != "" {
		a.copyText(kube.PrettyJSON(ins.RawJSON), "JSON")
		return
	}
	if ins.CRInstance != nil {
		a.copyCRInstanceJSON(*ins.CRInstance)
		return
	}
	if ins.Kind == "Event" && ins.FallbackEvent != nil {
		a.copyEventJSON(*ins.FallbackEvent)
		return
	}
	a.copyResourceJSON(ins.APIVersion, ins.Kind, ins.Namespace, ins.Name, ins.RawJSON)
}

func (a *App) copyEventYAML(ev kube.EventItem, clean bool) {
	if ev.RawJSON != "" {
		a.copyText(kube.JSONToYAML(ev.RawJSON, clean), "Event YAML")
		return
	}
	evCopy := ev
	cli := a.client
	gen := a.contextGen.Load()
	go func() {
		raw := ""
		if cli != nil && evCopy.Name != "" {
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			r, err := cli.FetchResourceJSON(ctx, "", "Event", evCopy.Namespace, evCopy.Name)
			cancel()
			if err == nil {
				raw = r
			}
		}
		if raw == "" {
			raw = kube.SynthesizeEventJSON(evCopy)
		}
		a.postUI(func() {
			if a.contextGen.Load() != gen {
				return
			}
			a.copyText(kube.JSONToYAML(raw, clean), "Event YAML")
		})
	}()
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

func (a *App) clearTableSelections() {
	a.nodeSel.Set("")
	a.podSel.Set("")
	a.depSel.Set("")
	a.rsSel.Set("")
	a.stsSel.Set("")
	a.dsSel.Set("")
	a.jobSel.Set("")
	a.cjSel.Set("")
	a.hpaSel.Set("")
	a.pdbSel.Set("")
	a.svcSel.Set("")
	a.ingSel.Set("")
	a.gwSel.Set("")
	a.gwRouteSel.Set("")
	a.gwClassSel.Set("")
	a.pfSel.Set("")
	a.pvcSel.Set("")
	a.pvSel.Set("")
	a.scSel.Set("")
	a.cmSel.Set("")
	a.secSel.Set("")
	a.crdSel.Set("")
	a.crdInstSel.Set("")
	a.evtSel.Set("")
	a.helmSel.Set("")
	a.helmChartSel.Set("")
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
