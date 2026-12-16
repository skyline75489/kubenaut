package app

import (
	"github.com/egoist/mygo/ui"
)

const sectionCount = sectionHelmRepos + 1

// onActivateKey returns a KeyEvent handler that invokes fn when Enter or Space is
// pressed without command/control/alt modifiers, making custom interactive rows,
// cards, and radio tiles fully usable from the keyboard.
func onActivateKey(fn func()) func(ui.KeyEvent) bool {
	return func(e ui.KeyEvent) bool {
		if fn == nil || e.Repeat || e.Mods&(ui.Ctrl|ui.Alt|ui.Super) != 0 {
			return false
		}
		if e.Key == ui.KeyEnter || e.Key == ui.KeySpace {
			fn()
			return true
		}
		return false
	}
}

// announce asks screen readers to announce a status update that does not move focus.
// Must be called on the UI thread (no-op before the view mounts).
func (a *App) announce(msg string) {
	if msg == "" || a.uiCtx == nil {
		return
	}
	a.uiCtx.Announce(msg)
}

// currentSectionTitle returns the localized heading for the currently selected section.
func (a *App) currentSectionTitle() string {
	if a.snapshot.Get().Err != "" && a.section.Get() != sectionHelmRepos {
		return a.t("error.clusterUnreachableTitle")
	}
	switch a.section.Get() {
	case sectionOverview:
		return a.t("overview.title")
	case sectionNodes:
		return a.t("sec.nodes")
	case sectionEvents:
		return a.t("sec.events")
	case sectionCRDs:
		if c := a.crd.active.Get(); c != nil {
			return c.Kind
		}
		return a.t("sec.crds")
	case sectionPods:
		return a.t("sec.pods")
	case sectionDeployments:
		return a.t("sec.deployments")
	case sectionStatefulSets:
		return a.t("sec.statefulsets")
	case sectionDaemonSets:
		return a.t("sec.daemonsets")
	case sectionJobs:
		return a.t("sec.jobs")
	case sectionCronJobs:
		return a.t("sec.cronjobs")
	case sectionServices:
		return a.t("sec.services")
	case sectionIngresses:
		return a.t("sec.ingresses")
	case sectionGateways:
		return a.t("sec.gateways")
	case sectionPortForwards:
		return a.t("sec.portForwards")
	case sectionPVCs:
		return a.t("sec.pvcs")
	case sectionConfigMaps:
		return a.t("sec.configmaps")
	case sectionSecrets:
		return a.t("sec.secrets")
	case sectionHelmReleases:
		return a.t("sec.helmReleases")
	case sectionHelmRepos:
		return a.t("sec.helmRepos")
	default:
		return a.t("overview.title")
	}
}

// selectSection switches the active sidebar section, closes any open Inspector
// panel so the detail drawer always matches the current resource view, clears
// stale table selections, and announces the change to assistive technology.
func (a *App) selectSection(id int) {
	if a.section.Peek() == id {
		if id == sectionCRDs && a.crd.active.Peek() != nil {
			a.closeInspector()
			a.clearTableSelections()
			a.clearActiveCRD()
			a.announce(ui.Untrack(a.currentSectionTitle))
		}
		return
	}
	if a.crd.active.Peek() != nil && id != sectionCRDs {
		a.clearActiveCRD()
	}
	a.closeInspector()
	a.clearTableSelections()
	a.section.Set(id)
	a.announce(ui.Untrack(a.currentSectionTitle))
}

// cycleLandmark moves keyboard focus across major window regions (Top Bar, Sidebar,
// Main Content, and Inspector when open) via F6 / Shift+F6.
func (a *App) cycleLandmark(delta int) {
	type landmark struct {
		container ui.Element
		target    ui.Element
		label     string
	}

	sec := a.section.Peek()
	var navTarget ui.Element
	if sec >= 0 && sec < len(a.sidebarNavEls) {
		navTarget = a.sidebarNavEls[sec]
	}
	if !navTarget.Valid() {
		navTarget = a.sidebarEl
	}

	topTarget := a.ctxSwitcherEl
	if !topTarget.Valid() {
		topTarget = a.searchEl
	}

	panes := []landmark{
		{container: a.topBarEl, target: topTarget, label: a.t("a11y.topBar")},
		{container: a.sidebarEl, target: navTarget, label: a.t("a11y.sidebarNav")},
		{container: a.mainHostEl, target: a.mainHostEl, label: ui.Untrack(a.currentSectionTitle)},
	}
	if a.inspector.Peek().Open && a.inspectorEl.Valid() {
		panes = append(panes, landmark{
			container: a.inspectorEl,
			target:    a.inspectorEl,
			label:     a.inspector.Peek().Title,
		})
	}

	cur := -1
	for i, p := range panes {
		if p.container.Valid() && ui.Untrack(p.container.FocusWithin) {
			cur = i
			break
		}
	}

	next := 0
	if cur >= 0 {
		next = (cur + delta + len(panes)) % len(panes)
	} else if delta < 0 {
		next = len(panes) - 1
	}

	if panes[next].target.Valid() {
		panes[next].target.Focus()
		a.announce(panes[next].label)
	}
}
