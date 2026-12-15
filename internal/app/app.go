package app

import (
	"context"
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
func (a *App) AutoRefreshEnabled() bool { return a.autoRefresh.Peek() }
func (a *App) ActiveWatchesCount() int  { return a.snapshot.Peek().ActiveWatches }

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
