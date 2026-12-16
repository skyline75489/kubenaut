package app

import (
	"context"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/skyline75489/kubenaut/internal/helm"
	"github.com/skyline75489/kubenaut/internal/kube"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

type App struct {
	client             *kube.Client
	helm               *helm.Client
	explicitKubeconfig string
	uiCtx              *ui.Context
	hasWindow          bool

	// osLocaleCache holds the OS locale string ("") observed on the UI thread.
	// It lets resolvedLangPeek() answer from background goroutines without
	// calling ui.Untrack (which mutates the reactive tracker) or touching
	// reactive state off the UI thread — both of which race with concurrent
	// callers. Updated on the UI thread inside resolvedLang() and View().
	osLocaleCache atomic.Value // string

	// Layout & global UI state
	sidebarWidth        *ui.Signal[float32]
	inspectorHeight     *ui.Signal[float32]
	section             *ui.Signal[int]
	hasClient           *ui.Signal[bool]
	kubeContext         *ui.Signal[string]
	activeServer        *ui.Signal[string]
	readOnly            *ui.Signal[bool]
	protectedContexts   *ui.Signal[string]
	contextsList        *ui.Signal[*[]kube.ContextInfo]
	kubeconfigPaths     *ui.Signal[*[]string]
	kubeconfigErr       *ui.Signal[string]
	ctxPickerOpen       *ui.Signal[bool]
	ctxPickerSearch     *ui.Signal[string]
	clusterSwitching    *ui.Signal[bool]
	namespace           *ui.Signal[string]
	search              *ui.Signal[string]
	drillReturn         *ui.Signal[*drillReturnState]
	filterCache         *smartFilterIndex
	autoRefresh         *ui.Signal[bool]
	themeMode           *ui.Signal[int]     // 0 = System, 1 = Light, 2 = Dark
	themePreset         *ui.Signal[string]  // preset ID from themePresets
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
	navDrawerOpen       *ui.Signal[bool]
	compactSearchOpen   *ui.Signal[bool]
	searchEl            ui.Element
	topBarEl            ui.Element
	ctxSwitcherEl       ui.Element
	sidebarEl           ui.Element
	sidebarNavEls       [sectionCount]ui.Element
	mainHostEl          ui.Element
	inspectorEl         ui.Element

	// External editor non-blocking session dialog (e.g. Windows 11 tabbed Notepad)
	extEdit extEditState

	// Preference persistence
	pref prefPersistence

	// Crash notification hook (tests can intercept the toast text).
	crashHook func(string)

	// Native System Tray & Window handle (desktop runtime only)
	sysTray trayState

	// Cluster & Helm data
	snapshot           *ui.Signal[*kube.ClusterSnapshot]
	metrics            *ui.Signal[*kube.MetricsSnapshot]
	metricsMu          sync.Mutex
	metricsFetching    bool
	metricsFetchingGen uint64
	loading            *ui.Signal[bool]
	opBusy             *ui.Signal[bool]
	contextGen         atomic.Uint64
	rbac               rbacCache
	refreshMu          sync.Mutex
	refreshCancel      context.CancelFunc

	// Table sort & selection signals
	tables      tableStates
	gwTab       *ui.Signal[int]
	gwRouteKind *ui.Signal[string]

	// Dynamic CRD Instance Browser state
	crd crdState

	// Inspector state
	inspector *ui.Signal[*inspectorState]
	insp      inspectorUIState

	// Pod Logs viewer & live stream
	logs podLogState

	// Interactive Pod Exec Shell (mygo/plugins/terminal)
	exec execState

	// Local Port-Forwarding Manager & Modal
	pf portForwardState

	// Live Kubernetes Watch Informer Hub
	watch watchState

	// Helm Releases, Inspector, Diff & Chart Repositories
	helmUI helmUIState

	// Modal dialogs (Confirm, Scale, YAML Edit, Kubeconfig Import, Helm Install/Upgrade)
	dialogs dialogStates
}

func New(client *kube.Client, helmClient *helm.Client) *App {
	if client != nil && helmClient != nil {
		helmClient.SetRestConfigProvider(client.RestConfig)
	}
	emptyCtxs := []kube.ContextInfo{}
	emptyKCPaths := []string{}
	detectedEds := DetectExternalEditors()

	a := &App{
		client:              client,
		helm:                helmClient,
		sidebarWidth:        ui.NewSignal[float32](215),
		inspectorHeight:     ui.NewSignal[float32](270),
		section:             ui.NewSignal(sectionOverview),
		hasClient:           ui.NewSignal(client != nil),
		kubeContext:         ui.NewSignal(""),
		activeServer:        ui.NewSignal(""),
		readOnly:            ui.NewSignal(false),
		protectedContexts:   ui.NewSignal(""),
		contextsList:        ui.NewSignal(&emptyCtxs),
		kubeconfigPaths:     ui.NewSignal(&emptyKCPaths),
		kubeconfigErr:       ui.NewSignal(""),
		ctxPickerOpen:       ui.NewSignal(false),
		ctxPickerSearch:     ui.NewSignal(""),
		clusterSwitching:    ui.NewSignal(false),
		navDrawerOpen:       ui.NewSignal(false),
		compactSearchOpen:   ui.NewSignal(false),
		namespace:           ui.NewSignal("All Namespaces"),
		search:              ui.NewSignal(""),
		drillReturn:         ui.NewSignal[*drillReturnState](nil),
		autoRefresh:         ui.NewSignal(true),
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

		extEdit: newExtEditState(),

		snapshot: ui.NewSignal(&kube.ClusterSnapshot{Namespaces: []string{"All Namespaces"}}),
		metrics:  ui.NewSignal(&kube.MetricsSnapshot{}),
		loading:  ui.NewSignal(false),
		watch:    newWatchState(),
		opBusy:   ui.NewSignal(false),

		tables:      newTableStates(),
		gwTab:       ui.NewSignal(0),
		gwRouteKind: ui.NewSignal(allRouteTypesCanonical),

		crd: newCRDState(),

		inspector: ui.NewSignal(&inspectorState{}),
		insp:      newInspectorUIState(),
		logs:      newPodLogState(),

		exec: newExecState(),

		pf: newPortForwardState(),

		helmUI: newHelmUIState(),

		dialogs: newDialogStates(),
		rbac:    newRBACCache(),
	}

	a.pf.manager = kube.NewPortForwardManager(func(list []kube.PortForwardItem) {
		var openURL string
		a.pf.pendingOpenMu.Lock()
		for _, pf := range list {
			if pf.Status == "Active" && pf.LocalPort > 0 && a.pf.pendingOpen[pf.ID] {
				delete(a.pf.pendingOpen, pf.ID)
				openURL = pf.LocalURL()
			} else if pf.Status == "Error" {
				delete(a.pf.pendingOpen, pf.ID)
			}
		}
		a.pf.pendingOpenMu.Unlock()

		a.postUI(func() {
			cp := append([]kube.PortForwardItem(nil), list...)
			a.pf.items.Set(&cp)
			a.refreshTray()
			if openURL != "" && a.uiCtx != nil {
				a.uiCtx.OpenURL(openURL)
			}
		})
	})

	a.syncClientSignals()
	return a
}

func (a *App) SetHasWindow(v bool)            { a.hasWindow = v }
func (a *App) SetExplicitKubeconfig(p string) { a.explicitKubeconfig = strings.TrimSpace(p) }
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
	if a.uiCtx == nil && !a.hasWindow {
		return
	}
	a.postUI(func() {
		if a.uiCtx != nil {
			a.uiCtx.Toast(msg)
		}
	})
}

func (a *App) askConfirm(title, message, actionLabel string, destructive bool, fn func()) {
	a.askConfirmFor("", "", title, message, actionLabel, destructive, fn)
}
