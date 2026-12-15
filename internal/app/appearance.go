package app

import (
	"math"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/terminal"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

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
	for _, st := range []*editor.State{a.insp.editor, a.helmUI.editor, a.dialogs.yamlEdit.editor, a.dialogs.helmModal.valuesEditor, a.dialogs.kcPaste.editor} {
		if st != nil && st.Font.Size != size {
			st.Font.Size = size
			st.Refresh()
		}
	}
	if a.helmUI.diffEditor != nil && a.helmUI.diffEditor.Font.Size != size {
		a.helmUI.diffEditor.Font.Size = size
		a.helmUI.diffEditor.Refresh()
	}
}

func (a *App) syncEditorThemesOnly(dark bool) {
	bundle := resolveThemeBundle(a.themePreset.Peek(), a.accentColor.Peek(), a.uiDensity.Peek())
	edTheme := bundle.lightEd
	if dark {
		edTheme = bundle.darkEd
	}
	size := float32(a.editorFontSize.Peek())
	for _, st := range []*editor.State{a.insp.editor, a.helmUI.editor, a.dialogs.yamlEdit.editor, a.dialogs.helmModal.valuesEditor, a.dialogs.kcPaste.editor} {
		if st != nil {
			st.Theme = edTheme
			st.Font.Size = size
			st.Refresh()
		}
	}
	if a.helmUI.diffEditor != nil {
		a.helmUI.diffEditor.Theme = edTheme
		a.helmUI.diffEditor.Font.Size = size
		a.helmUI.diffEditor.Refresh()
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

	execTerm := a.exec.currentTerm()
	logTerm := a.logs.currentTerm()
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
