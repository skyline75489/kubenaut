package app

import (
	"log"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/skyline75489/kubenaut/internal/brand"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/preferences"
)

type prefPersistence struct {
	mu          sync.Mutex
	store       PrefStore
	loading     bool
	timer       *time.Timer
	lastSaveErr string
}

func (p *prefPersistence) location() string {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.store == nil {
		return ""
	}
	return p.store.Location()
}

const (
	prefStorageKey = brand.PrefStorageKey

	minUIScale     = 80.0
	maxUIScale     = 150.0
	defaultUIScale = 100.0
	uiScaleStep    = 5.0
)

var uiScaleShortcutSteps = []float64{80, 90, 100, 110, 125, 140, 150}

func normalizeUIScale(v float64) float64 {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < minUIScale || v > maxUIScale {
		return defaultUIScale
	}
	return math.Round(v)
}

// UserPreferences holds all persisted application settings.
type UserPreferences struct {
	// Appearance & Language
	ThemeMode   int     `json:"themeMode"`   // 0 = Auto, 1 = Light, 2 = Dark
	ThemePreset string  `json:"themePreset"` // preset ID from themePresets
	AccentColor string  `json:"accentColor"` // "" (theme default) or accent preset ID
	UIDensity   int     `json:"uiDensity"`   // 0 = Compact, 1 = Comfortable, 2 = Spacious
	UIScale     float64 `json:"uiScale"`     // Interface zoom percentage: 80..150 (100 = 1.0x)
	Language    string  `json:"language"`    // "auto", "en", "zh-CN"

	// Layout
	SidebarWidth    float32 `json:"sidebarWidth"`
	InspectorHeight float32 `json:"inspectorHeight"`

	// Editor & Terminal
	EditorFontSize   float64 `json:"editorFontSize"`
	TerminalFontSize float64 `json:"terminalFontSize"`
	ExternalEditor   string  `json:"externalEditor"`
	CustomEditorCmd  string  `json:"customEditorCmd"`
	SoftWrapDefault  bool    `json:"softWrapDefault"`
	HideManaged      bool    `json:"hideManaged"`
	HelmDiffLayout   int     `json:"helmDiffLayout"` // 0 = Split, 1 = Unified
	HelmDiffExpand   bool    `json:"helmDiffExpand"`
	DefaultShell     string  `json:"defaultShell"`

	// Cluster & Logs
	KubeconfigPaths    []string `json:"kubeconfigPaths,omitempty"`
	WatchEnabled       bool     `json:"watchEnabled"`
	RestoreLastContext bool     `json:"restoreLastContext"`
	MinimizeToTray     bool     `json:"minimizeToTray"`
	LastContext        string   `json:"lastContext"`
	LastNamespace      string   `json:"lastNamespace"`
	PodLogTail         string   `json:"podLogTail"`
	PodLogTimestamps   bool     `json:"podLogTimestamps"`
	PodLogFollow       bool     `json:"podLogFollow"`
	PortForwardOpen    bool     `json:"portForwardOpen"`

	// Safety & Mutations
	ReadOnlyMode      bool   `json:"readOnlyMode"`
	ProtectedContexts string `json:"protectedContexts"`
}

var (
	validTailOptions  = []string{"100", "200", "500", "2000"}
	validShellOptions = []string{"Auto (bash/sh)", "/bin/bash", "/bin/sh", "/bin/ash", "pwsh", "cmd.exe"}
)

func DefaultPreferences() UserPreferences {
	return UserPreferences{
		ThemeMode:          0,
		ThemePreset:        "default",
		AccentColor:        "",
		UIDensity:          1,
		UIScale:            defaultUIScale,
		Language:           langAuto,
		SidebarWidth:       215,
		InspectorHeight:    270,
		EditorFontSize:     12.5,
		TerminalFontSize:   13,
		ExternalEditor:     "builtin",
		CustomEditorCmd:    "",
		SoftWrapDefault:    false,
		HideManaged:        true,
		HelmDiffLayout:     0,
		HelmDiffExpand:     false,
		DefaultShell:       "Auto (bash/sh)",
		WatchEnabled:       true,
		RestoreLastContext: true,
		MinimizeToTray:     false,
		LastContext:        "",
		LastNamespace:      "All Namespaces",
		PodLogTail:         "200",
		PodLogTimestamps:   false,
		PodLogFollow:       false,
		PortForwardOpen:    true,
		ReadOnlyMode:       false,
		ProtectedContexts:  "",
	}
}

func (p UserPreferences) Normalize() UserPreferences {
	def := DefaultPreferences()
	if p.ThemeMode < 0 || p.ThemeMode > 2 {
		p.ThemeMode = def.ThemeMode
	}
	p.ThemePreset = findThemePreset(p.ThemePreset).ID
	p.AccentColor = findAccentPreset(p.AccentColor).ID
	if p.UIDensity < 0 || p.UIDensity > 2 {
		p.UIDensity = def.UIDensity
	}
	p.UIScale = normalizeUIScale(p.UIScale)
	p.Language = normalizeLanguagePref(p.Language)
	if p.SidebarWidth < 180 || p.SidebarWidth > 330 {
		p.SidebarWidth = def.SidebarWidth
	}
	if p.InspectorHeight < 170 || p.InspectorHeight > 700 {
		p.InspectorHeight = def.InspectorHeight
	}
	if p.EditorFontSize < 10 || p.EditorFontSize > 20 {
		p.EditorFontSize = def.EditorFontSize
	}
	if p.TerminalFontSize < 10 || p.TerminalFontSize > 20 {
		p.TerminalFontSize = def.TerminalFontSize
	}
	if p.ExternalEditor == "" {
		p.ExternalEditor = "builtin"
	}
	if p.HelmDiffLayout < 0 || p.HelmDiffLayout > 1 {
		p.HelmDiffLayout = def.HelmDiffLayout
	}
	if !slices.Contains(validShellOptions, p.DefaultShell) {
		p.DefaultShell = def.DefaultShell
	}
	if !slices.Contains(validTailOptions, p.PodLogTail) {
		p.PodLogTail = def.PodLogTail
	}
	if p.LastNamespace == "" {
		p.LastNamespace = "All Namespaces"
	}
	if len(p.KubeconfigPaths) > 0 {
		seen := make(map[string]bool, len(p.KubeconfigPaths))
		clean := make([]string, 0, len(p.KubeconfigPaths))
		for _, kp := range p.KubeconfigPaths {
			kp = strings.TrimSpace(kp)
			if kp == "" {
				continue
			}
			kp = filepath.Clean(kp)
			key := strings.ToLower(kp)
			if !seen[key] {
				seen[key] = true
				clean = append(clean, kp)
			}
		}
		p.KubeconfigPaths = clean
	}
	return p
}

// PrefStore abstracts preference persistence so tests remain isolated from disk.
type PrefStore interface {
	Load() (UserPreferences, bool)
	Save(UserPreferences) error
	Reset() error
	Location() string
}

// MyGoPrefStore persists preferences via github.com/egoist/mygo/plugins/preferences.
type MyGoPrefStore struct{}

func NewMyGoPrefStore() *MyGoPrefStore { return &MyGoPrefStore{} }

func (s *MyGoPrefStore) Load() (UserPreferences, bool) {
	p := DefaultPreferences()
	if !preferences.Get(prefStorageKey, &p) {
		return p, false
	}
	return p.Normalize(), true
}

func (s *MyGoPrefStore) Save(p UserPreferences) error {
	return preferences.Set(prefStorageKey, p.Normalize())
}

func (s *MyGoPrefStore) Reset() error {
	return preferences.Delete(prefStorageKey)
}

func (s *MyGoPrefStore) Location() string {
	dir, err := mygo.App.Path(mygo.PathUserData)
	if err != nil {
		dir = os.TempDir()
	}
	return filepath.Join(dir, "preferences.json")
}

// MemoryPrefStore keeps preferences in memory for deterministic unit and UI tests.
type MemoryPrefStore struct {
	mu   sync.Mutex
	has  bool
	data UserPreferences
}

func NewMemoryPrefStore(initial *UserPreferences) *MemoryPrefStore {
	st := &MemoryPrefStore{}
	if initial != nil {
		st.data = initial.Normalize()
		st.has = true
	}
	return st
}

func (m *MemoryPrefStore) Load() (UserPreferences, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if !m.has {
		return DefaultPreferences(), false
	}
	return m.data.Normalize(), true
}

func (m *MemoryPrefStore) Save(p UserPreferences) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.data = p.Normalize()
	m.has = true
	return nil
}

func (m *MemoryPrefStore) Reset() error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.has = false
	m.data = DefaultPreferences()
	return nil
}

func (m *MemoryPrefStore) Location() string { return "(in-memory test store)" }

// BindPreferences loads persisted settings from store and enables automatic saving.
func (a *App) BindPreferences(store PrefStore) {
	if store == nil {
		return
	}
	a.pref.mu.Lock()
	a.pref.store = store
	a.pref.loading = true
	a.pref.mu.Unlock()

	p, ok := store.Load()
	if !ok {
		p = DefaultPreferences()
	}
	p = p.Normalize()
	a.applyPreferencesToSignals(p, true)

	a.pref.mu.Lock()
	a.pref.loading = false
	a.pref.mu.Unlock()
}

func (a *App) applyPreferencesToSignals(p UserPreferences, restoreCluster bool) {
	a.themeMode.Set(p.ThemeMode)
	a.themePreset.Set(p.ThemePreset)
	a.accentColor.Set(p.AccentColor)
	a.uiDensity.Set(p.UIDensity)
	a.uiScale.Set(p.UIScale)
	a.language.Set(p.Language)
	a.languageLabel.Set(languageLabelForID(p.Language))
	a.applyActiveLocale()

	a.sidebarWidth.Set(p.SidebarWidth)
	a.inspectorHeight.Set(p.InspectorHeight)

	a.editorFontSize.Set(p.EditorFontSize)
	a.termFontSize.Set(p.TerminalFontSize)
	a.externalEditor.Set(p.ExternalEditor)
	a.customEditorCmd.Set(p.CustomEditorCmd)
	a.externalEditorLabel.Set(a.editorLabelForID(p.ExternalEditor))
	a.insp.wrap.Set(p.SoftWrapDefault)
	a.dialogs.yamlEdit.wrap.Set(p.SoftWrapDefault)
	a.dialogs.helmModal.wrap.Set(p.SoftWrapDefault)
	a.insp.clean.Set(p.HideManaged)
	a.helmUI.diffLayout.Set(p.HelmDiffLayout)
	a.helmUI.diffExpand.Set(p.HelmDiffExpand)
	a.exec.shell.Set(p.DefaultShell)

	a.autoRefresh.Set(p.WatchEnabled)
	a.restoreLastCtx.Set(p.RestoreLastContext)
	a.minimizeToTray.Set(p.MinimizeToTray)
	a.logs.tail.Set(p.PodLogTail)
	a.logs.timestamps.Set(p.PodLogTimestamps)
	a.logs.follow.Set(p.PodLogFollow)
	a.pf.modalAutoOpen.Set(p.PortForwardOpen)
	a.readOnly.Set(p.ReadOnlyMode)
	a.protectedContexts.Set(p.ProtectedContexts)
	extraPaths := append([]string(nil), p.KubeconfigPaths...)
	a.kubeconfigPaths.Set(&extraPaths)

	if restoreCluster && len(extraPaths) > 0 && a.explicitKubeconfig == "" {
		preferred := ""
		if p.RestoreLastContext {
			preferred = p.LastContext
		}
		if err := a.reloadKubeconfigSources(extraPaths, preferred, false); err != nil {
			// reloadKubeconfigSources already records the issue in kubeconfigErr
			// for display on the onboarding view; also keep a diagnostic trail.
			log.Printf("kubenaut: restore kubeconfig sources: %v", err)
		}
	}

	if restoreCluster && p.RestoreLastContext {
		if a.client != nil && p.LastContext != "" && slices.Contains(a.client.Contexts, p.LastContext) {
			curCtx, _ := a.client.ActiveContext()
			if curCtx != p.LastContext {
				if err := a.client.SwitchContext(p.LastContext); err == nil {
					if a.helm != nil {
						a.helm.SetContext(a.client.KubeconfigEnvValue(), p.LastContext)
					}
					a.syncClientSignals()
				}
			}
		}
		if p.LastNamespace != "" {
			if isAllNamespaces(p.LastNamespace) {
				a.namespace.Set(a.t("ns.all"))
			} else {
				a.namespace.Set(p.LastNamespace)
			}
		}
	} else if isAllNamespaces(a.namespace.Peek()) {
		a.namespace.Set(a.t("ns.all"))
	}
	if isAllRepos(a.helmUI.repoFilter.Peek()) {
		a.helmUI.repoFilter.Set(a.t("helm.repos.all"))
	}

	a.applyEditorFontSize(float32(p.EditorFontSize))
}

// SnapshotPreferences collects the current UI preference values.
func (a *App) SnapshotPreferences() UserPreferences {
	lastNS := a.namespace.Peek()
	if isAllNamespaces(lastNS) {
		lastNS = allNamespacesCanonical
	}
	return UserPreferences{
		ThemeMode:          a.themeMode.Peek(),
		ThemePreset:        a.themePreset.Peek(),
		AccentColor:        a.accentColor.Peek(),
		UIDensity:          a.uiDensity.Peek(),
		UIScale:            normalizeUIScale(a.uiScale.Peek()),
		Language:           normalizeLanguagePref(a.language.Peek()),
		SidebarWidth:       a.sidebarWidth.Peek(),
		InspectorHeight:    a.inspectorHeight.Peek(),
		EditorFontSize:     a.editorFontSize.Peek(),
		TerminalFontSize:   a.termFontSize.Peek(),
		ExternalEditor:     a.externalEditor.Peek(),
		CustomEditorCmd:    a.customEditorCmd.Peek(),
		SoftWrapDefault:    a.insp.wrap.Peek(),
		HideManaged:        a.insp.clean.Peek(),
		HelmDiffLayout:     a.helmUI.diffLayout.Peek(),
		HelmDiffExpand:     a.helmUI.diffExpand.Peek(),
		DefaultShell:       a.exec.shell.Peek(),
		KubeconfigPaths:    append([]string(nil), (*a.kubeconfigPaths.Peek())...),
		WatchEnabled:       a.autoRefresh.Peek(),
		RestoreLastContext: a.restoreLastCtx.Peek(),
		MinimizeToTray:     a.minimizeToTray.Peek(),
		LastContext:        a.kubeContext.Peek(),
		LastNamespace:      lastNS,
		PodLogTail:         a.logs.tail.Peek(),
		PodLogTimestamps:   a.logs.timestamps.Peek(),
		PodLogFollow:       a.logs.follow.Peek(),
		PortForwardOpen:    a.pf.modalAutoOpen.Peek(),
		ReadOnlyMode:       a.readOnly.Peek(),
		ProtectedContexts:  a.protectedContexts.Peek(),
	}.Normalize()
}

// reportPrefsError surfaces preference persistence failures once per distinct
// error message so the debounced auto-save cannot spam toasts.
func (a *App) reportPrefsError(i18nKey string, err error) {
	if err == nil {
		return
	}
	log.Printf("kubenaut: preferences: %v", err)
	msg := a.tf(i18nKey, err.Error())
	a.pref.mu.Lock()
	same := a.pref.lastSaveErr == msg
	a.pref.lastSaveErr = msg
	a.pref.mu.Unlock()
	if same {
		return
	}
	if a.uiCtx != nil || a.hasWindow {
		a.toast(msg)
	}
}

func (a *App) clearPrefsError() {
	a.pref.mu.Lock()
	a.pref.lastSaveErr = ""
	a.pref.mu.Unlock()
}

func (a *App) scheduleSavePreferences() {
	a.pref.mu.Lock()
	if a.pref.store == nil || a.pref.loading {
		a.pref.mu.Unlock()
		return
	}
	snap := a.SnapshotPreferences()
	if a.pref.timer != nil {
		a.pref.timer.Stop()
	}
	store := a.pref.store
	a.pref.timer = time.AfterFunc(200*time.Millisecond, func() {
		a.runGuarded("preferences-save", func() {
			if err := store.Save(snap); err != nil {
				a.reportPrefsError("toast.prefsSaveFailed", err)
				return
			}
			a.clearPrefsError()
		})
	})
	a.pref.mu.Unlock()
}

// FlushPreferences immediately persists any pending preference edits.
func (a *App) FlushPreferences() {
	a.pref.mu.Lock()
	if a.pref.timer != nil {
		a.pref.timer.Stop()
		a.pref.timer = nil
	}
	store := a.pref.store
	loading := a.pref.loading
	a.pref.mu.Unlock()

	if store != nil && !loading {
		if err := store.Save(a.SnapshotPreferences()); err != nil {
			a.reportPrefsError("toast.prefsSaveFailed", err)
		} else {
			a.clearPrefsError()
		}
	}
}

// ResetPreferences restores default preferences and clears saved overrides.
func (a *App) ResetPreferences() {
	a.pref.mu.Lock()
	store := a.pref.store
	a.pref.loading = true
	if a.pref.timer != nil {
		a.pref.timer.Stop()
		a.pref.timer = nil
	}
	a.pref.mu.Unlock()

	def := DefaultPreferences()
	a.applyPreferencesToSignals(def, false)

	a.pref.mu.Lock()
	a.pref.loading = false
	a.pref.mu.Unlock()

	persistFailed := false
	if store != nil {
		if err := store.Reset(); err != nil {
			persistFailed = true
			a.reportPrefsError("toast.prefsResetFailed", err)
		} else if err := store.Save(a.SnapshotPreferences()); err != nil {
			persistFailed = true
			a.reportPrefsError("toast.prefsSaveFailed", err)
		} else {
			a.clearPrefsError()
		}
	}
	a.applyActiveTheme()
	a.applyUIScale()
	a.refreshTray()
	if !persistFailed {
		a.toast(a.t("toast.prefsReset"))
	}
}

// WindowBackgroundColor returns the native startup background matching saved preferences.
func (a *App) WindowBackgroundColor() string {
	return windowBackgroundCSS(a.themePreset.Peek(), a.themeMode.Peek())
}
