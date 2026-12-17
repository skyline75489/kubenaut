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

// modalInsets keeps dialogs centered inside the safe area (status bar, cutout,
// on-screen keyboard, home indicator) on mobile while leaving desktop inset
// behavior unchanged (92% max height, no margins).
func (a *App) modalInsets() s.Attr {
	return s.Dynamic(func() s.Attr {
		clearShadow := func(attrs ...s.Attr) s.Attr {
			if isMobileOS() {
				// Large blurred panel shadows are prohibitively slow on older
				// mobile GPUs; use a flat surface while keeping desktop elevation.
				attrs = append(attrs, s.Shadow(s.BoxShadow{}))
			}
			return s.Of(attrs...)
		}
		if a.uiCtx == nil {
			return clearShadow(s.MaxHeight(s.Percent(92)))
		}
		in := a.uiCtx.SafeArea().Get()
		if in.Top == 0 && in.Bottom == 0 {
			return clearShadow(s.MaxHeight(s.Percent(92)))
		}
		h := a.viewportSize().Height
		if h <= 0 {
			return clearShadow(s.MaxHeight(s.Percent(92)))
		}
		avail := h - in.Top - in.Bottom - 48
		if avail < 160 {
			avail = 160
		}
		return clearShadow(
			s.MaxHeight(avail),
			s.MarginTop(in.Top),
			s.MarginBottom(in.Bottom),
		)
	})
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
