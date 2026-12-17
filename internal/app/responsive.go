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

// modalInsetsAttr computes modal inset attributes as a plain s.Attr (no Dynamic wrapper).
// Callers that are already inside a s.Dynamic/Show tracking context should use this to
// avoid nesting s.Dynamic inside s.Dynamic.
func (a *App) modalInsetsAttr() s.Attr {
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
}

// responsiveDialog renders a dialog that is fullscreen on Compact viewports and a
// centered modal on Medium/Expanded viewports. It applies backdrop/panel styles
// (DialogBase does not) and keeps all reactive reads inside Dynamic callbacks.
func (a *App) responsiveDialog(open *ui.Signal[bool], desiredWidth float32, extraPanel s.Attr, body func(panel ui.Element)) {
	ui.DialogBase(open, func(backdrop, panel ui.Element) {
		backdrop.Style(s.Dynamic(func() s.Attr {
			if a.layoutSizeClass() == layoutCompact {
				return s.Of(s.Align(s.Stretch), s.Justify(s.Start), s.Background(s.Palette.Surface))
			}
			return s.Of(s.Align(s.Center), s.Justify(s.Center), s.Background(s.RGBA(0, 0, 0, 0.45)))
		}))
		panel.Style(s.Dynamic(func() s.Attr {
			if a.layoutSizeClass() == layoutCompact {
				return s.Of(
					s.Width(s.Fill),
					s.Height(s.Fill),
					s.MaxWidth(s.Fill),
					s.MaxHeight(s.Fill),
					s.Grow(1),
					s.Radius(0),
					s.BorderWidth(0),
					s.Shadow(s.BoxShadow{}),
					s.Background(s.Palette.Surface),
				)
			}
			return s.Of(stModal, s.Width(clampModalWidth(desiredWidth, a.viewportSize().Width)), a.modalInsetsAttr())
		}), extraPanel)
		body(panel)
	})
}

func (a *App) responsiveDialogPadding(vPad, hPad float32) s.Attr {
	return s.Dynamic(func() s.Attr {
		if a.layoutSizeClass() == layoutCompact {
			in := a.safeAreaInsets()
			return s.Padding(in.Top+vPad, in.Right+hPad, in.Bottom+vPad, in.Left+hPad)
		}
		return s.Padding(vPad, hPad)
	})
}

func (a *App) topBarIconBtnStyle() s.Attr {
	if isMobileOS() {
		return s.Of(stIconBtn, s.Size(40, 40))
	}
	return stIconBtn
}

func (a *App) safeAreaInsets() ui.Insets {
	if a.uiCtx == nil {
		return ui.Insets{}
	}
	return a.uiCtx.SafeArea().Get()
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
