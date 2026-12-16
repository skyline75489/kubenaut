package app

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const (
	compactMaxWidth float32 = 600 // < 600: Compact (phones, split-screen)
	mediumMaxWidth  float32 = 900 // 600..899: Medium (portrait tablets, narrow windows)
	// >= 900: Expanded (desktop, landscape tablets)
)

type layoutClass uint8

const (
	layoutCompact layoutClass = iota
	layoutMedium
	layoutExpanded
)

func classifyViewportWidth(w float32) layoutClass {
	if w <= 0 || w >= mediumMaxWidth {
		return layoutExpanded
	}
	if w >= compactMaxWidth {
		return layoutMedium
	}
	return layoutCompact
}

func clampModalWidth(desired, viewportWidth float32) float32 {
	if viewportWidth <= 0 || viewportWidth >= desired+32 {
		return desired
	}
	avail := viewportWidth - 24
	if avail < 260 {
		avail = 260
	}
	if avail > desired {
		return desired
	}
	return avail
}

func (a *App) viewportSize() ui.Size {
	// Guard against nil uiCtx to prevent panics in tests that don't create a window.
	if a.uiCtx != nil {
		return a.uiCtx.Size().Get()
	}
	return ui.Size{}
}

func (a *App) layoutSizeClass() layoutClass {
	return classifyViewportWidth(a.viewportSize().Width)
}

func (a *App) responsiveModalWidth(desired float32) s.Attr {
	return s.Dynamic(func() s.Attr { return s.Width(clampModalWidth(desired, a.viewportSize().Width)) })
}

// compactWrap enables flex wrapping on toolbars/headers only on Compact (< 600 DIP)
// viewports, leaving Medium and Expanded single-row layouts untouched.
func (a *App) compactWrap() s.Attr {
	return s.Dynamic(func() s.Attr {
		if a.layoutSizeClass() == layoutCompact {
			return s.Wrap(true)
		}
		return s.Of()
	})
}
