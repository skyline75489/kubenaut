package app

import (
	"fmt"
	"strings"
	"time"

	"github.com/skyline75489/kubenaut/internal/kube"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const (
	EmbeddedTitleBarHeight = 46

	// Minimum and default first-startup logical window dimensions (DIPs).
	// Default size stays slightly larger than the minimum needed so the app fits
	// comfortably even on 13-14" laptops with 125%-150% display scaling.
	MinWindowWidth      = 880
	MinWindowHeight     = 540
	DefaultWindowWidth  = 1040
	DefaultWindowHeight = 650
)

// WindowBounds holds initial and minimum logical window dimensions (DIPs).
type WindowBounds struct {
	Width     int
	Height    int
	MinWidth  int
	MinHeight int
}

// InitialWindowBounds computes a first-startup window size slightly larger than
// the minimum needed while clamping cleanly inside the display's visible WorkArea
// (excluding taskbars, Dock, and menu bars).
func InitialWindowBounds(workW, workH int) WindowBounds {
	b := WindowBounds{
		Width:     DefaultWindowWidth,
		Height:    DefaultWindowHeight,
		MinWidth:  MinWindowWidth,
		MinHeight: MinWindowHeight,
	}
	if workW <= 0 || workH <= 0 {
		return b
	}
	const margin = 48
	maxW := workW - margin
	if maxW < 480 {
		maxW = workW
	}
	maxH := workH - margin
	if maxH < 360 {
		maxH = workH
	}
	if b.Width > maxW {
		b.Width = maxW
	}
	if b.Height > maxH {
		b.Height = maxH
	}
	if b.MinWidth > b.Width {
		b.MinWidth = b.Width
	}
	if b.MinHeight > b.Height {
		b.MinHeight = b.Height
	}
	return b
}

const (
	sectionOverview = iota
	sectionNodes
	sectionEvents
	sectionCRDs
	sectionPods
	sectionDeployments
	sectionReplicaSets
	sectionStatefulSets
	sectionDaemonSets
	sectionJobs
	sectionCronJobs
	sectionHPAs
	sectionPDBs
	sectionServices
	sectionIngresses
	sectionGateways
	sectionPortForwards
	sectionPVCs
	sectionPVs
	sectionStorageClasses
	sectionConfigMaps
	sectionSecrets
	sectionHelmReleases
	sectionHelmRepos
)

var (
	stRoot       = s.Of(s.Width(s.Fill), s.Height(s.Fill), s.Background(s.Palette.Background))
	stTopBar     = s.Of(s.Width(s.Fill), s.Padding(8, 14), s.Gap(10), s.Align(s.Center), s.Background(s.Palette.Surface), s.BorderWidth(0, 0, 1, 0), s.BorderColor(s.Palette.Border))
	stSidebar    = s.Of(s.Width(s.Fill), s.Height(s.Fill), s.Background(s.Palette.Surface), s.BorderWidth(0, 1, 0, 0), s.BorderColor(s.Palette.Border))
	stMain       = s.Of(s.Width(s.Fill), s.Height(s.Fill), s.Padding(12, 16), s.Gap(10))
	stNavItem    = s.Of(s.Width(s.Fill), s.Padding(6, 10), s.Gap(8), s.Align(s.Center), s.Radius(7), s.Cursor(s.CursorPointer), s.Hover(s.Background(s.Palette.SurfaceHover)))
	stNavAct     = s.Of(s.Width(s.Fill), s.Padding(6, 10), s.Gap(8), s.Align(s.Center), s.Radius(7), s.Cursor(s.CursorPointer), s.Background(s.Palette.Accent), s.TextColor(s.Palette.AccentText))
	stCard       = s.Of(s.Grow(1), s.MinWidth(145), s.Padding(12, 14), s.Gap(4), s.Radius(8), s.Background(s.Palette.Surface), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Cursor(s.CursorPointer), s.Hover(s.Background(s.Palette.SurfaceHover)))
	stPanelCard  = s.Of(s.Width(s.Fill), s.Padding(12, 14), s.Gap(8), s.Radius(8), s.Background(s.Palette.Surface), s.BorderWidth(1), s.BorderColor(s.Palette.Border))
	stMuted      = s.Of(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
	stSmallMute  = s.Of(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
	stHeadTxt    = s.Of(s.FontSize(10), s.FontWeight(s.Bold), s.LetterSpacing(0.6), s.TextColor(s.Palette.TextMuted))
	stTitle      = s.Of(s.FontSize(15), s.FontWeight(s.Bold))
	stSecTitle   = s.Of(s.FontSize(16), s.FontWeight(s.Bold))
	stMono       = s.Of(s.Font("SF Mono, Menlo, Cascadia Mono, Consolas, JetBrains Mono, monospace"), s.FontSize(12))
	stDrawer     = s.Of(s.Width(s.Fill), s.Height(s.Fill), s.Padding(6, 12), s.Gap(6), s.Background(s.Palette.Surface), s.BorderWidth(1, 0, 0, 0), s.BorderColor(s.Palette.Border))
	stInspSubBar = s.Of(s.Width(s.Fill), s.Align(s.Center), s.Gap(6), s.Padding(4, 8), s.Radius(6), s.Background(s.Palette.Background), s.BorderWidth(1), s.BorderColor(s.Palette.Border))
	stIconBtn    = s.Of(s.Size(28, 28), s.Padding(0), s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true))
	stCodeBox    = s.Of(s.Width(s.Fill), s.Grow(1), s.Background(s.Palette.Background), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Radius(6), s.Padding(10))
	stModal      = s.Of(s.Width(640), s.MaxWidth(s.Percent(94)), s.MaxHeight(s.Percent(92)), s.Padding(18, 20), s.Gap(12), s.Radius(10), s.Background(s.Palette.Surface), s.BorderWidth(1), s.BorderColor(s.Palette.Border))
)

// searchField renders a native-styled search box whose leading search icon and
// trailing clear button live in dedicated flex slots outside the TextInput box.
// This guarantees long or horizontally scrolled filter text clips cleanly
// between the two icons and never paints over either icon.
func (a *App) searchField(query *ui.Signal[string], placeholder, label string, boxAttrs ...s.Attr) ui.Element {
	var inputEl ui.Element
	ui.Row().
		Style(
			s.Align(s.Center),
			s.MinHeight(28),
			s.Gap(5),
			s.Padding(0, 6, 0, 8),
			s.Radius(6),
			s.Overflow(s.Clip),
			s.Background(s.Palette.Surface),
			s.BorderWidth(1),
			s.BorderColor(s.Palette.Border),
			s.Hover(s.BorderColor(s.Palette.BorderStrong)),
			s.FocusWithin(s.BorderColor(s.Palette.Accent)),
			s.Of(boxAttrs...),
		).
		Children(func() {
			ui.Icon(iconSearch).
				AccessHidden(true).
				Style(s.Size(13, 13), s.TextColor(s.Palette.TextMuted), s.NoShrink(true)).
				OnClick(func() { inputEl.Focus() })

			inputEl = ui.TextInput(query).
				Search().
				Placeholder(placeholder).
				Label(label).
				FocusRing(false).
				Style(
					s.Grow(1),
					s.MinWidth(0),
					s.MinHeight(0),
					s.Background(s.Palette.Surface),
					s.BorderWidth(0),
					s.Radius(0),
					s.Padding(5, 2),
				).
				OnKey(func(e ui.KeyEvent) bool {
					if e.Key == ui.KeyEscape && e.Mods == 0 && query.Peek() != "" {
						query.Set("")
						return true
					}
					return false
				})

			ui.Show(func() bool { return query.Get() != "" }, func() {
				ui.Box().
					Role(ui.RoleButton).
					Label(a.t("insp.clear")).
					TabStop(false).
					Style(
						s.Size(16, 16),
						s.Radius(8),
						s.Align(s.Center),
						s.Justify(s.Center),
						s.NoShrink(true),
						s.Cursor(s.CursorPointer),
						s.Background(s.Palette.SurfaceHover),
						s.Hover(s.Background(s.Palette.BorderStrong)),
					).
					OnClick(func() {
						query.Set("")
						inputEl.Focus()
					}).
					Children(func() {
						ui.Icon(iconClose).AccessHidden(true).Style(s.Size(10, 10), s.TextColor(s.Palette.TextMuted))
					})
			})
		})
	return inputEl
}

// cellText renders a single-line table cell that truncates with "…" instead of wrapping
// and shows the full text in a native tooltip when truncated.
func cellText(val string, attrs ...s.Attr) ui.Element {
	return ui.Text(val).Style(s.SingleLine(true), s.Of(attrs...)).TooltipTruncated()
}

func cellTextDyn(fn func() string, attrs ...s.Attr) ui.Element {
	return ui.Text(fn).Style(s.SingleLine(true), s.Of(attrs...)).TooltipTruncated()
}

// statusPill renders a compact single-line status badge with a colored dot and
// soft theme-resolved tinted background (plus a crisp border in OS High Contrast mode).
func statusPill(label string, col s.Color) {
	ui.Row().Style(s.Dynamic(func() s.Attr {
		bg := s.Palette.SurfaceHover
		borderW := float32(0)
		if c := ui.Current(); c != nil {
			if th := c.Theme(); th != nil {
				bg = th.Resolve(col).Alpha(0.14)
			}
			if c.Preferences().HighContrast {
				borderW = 1
			}
		}
		return s.Of(
			s.Padding(2, 8),
			s.Gap(6),
			s.Align(s.Center),
			s.Radius(999),
			s.Background(bg),
			s.BorderWidth(borderW),
			s.BorderColor(col),
			s.MaxWidth(s.Fill),
		)
	})).Children(func() {
		ui.Box().AccessHidden(true).Style(s.Size(7, 7), s.Radius(4), s.Background(col), s.NoShrink(true))
		ui.Text(label).Style(s.FontSize(12), s.FontWeight(s.Semibold), s.TextColor(col), s.SingleLine(true)).TooltipTruncated()
	})
}

func statusCell(status string) {
	statusPill(status, statusColor(status))
}

// subtlePill renders a quiet, low-contrast metadata pill (used for auto-detected
// cluster provider hints, server version hints, ConfigMap format/size badges,
// etc.) and returns the element so callers may chain extra attributes like
// .Tooltip(...).
func subtlePill(labelFn func() string, invertedFn func() bool) ui.Element {
	return ui.Text(labelFn).Style(s.Dynamic(func() s.Attr {
		base := s.Of(
			s.Padding(1, 6),
			s.Radius(999),
			s.FontSize(10),
			s.FontWeight(s.Medium),
			s.SingleLine(true),
			s.NoShrink(true),
		)
		if invertedFn != nil && invertedFn() {
			return s.Of(base, s.TextColor(s.Palette.AccentText), s.BorderWidth(1), s.BorderColor(s.Palette.AccentText))
		}
		return s.Of(base, s.TextColor(s.Palette.TextMuted), s.Background(s.Palette.SurfaceHover), s.BorderWidth(1), s.BorderColor(s.Palette.Border))
	}))
}

func sectionHeader(sec int, title string, shownFn, totalFn func() int, right ...func()) {
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8), s.Wrap(true)).Children(func() {
		ui.Row().Style(s.Align(s.Center), s.Gap(8), s.Grow(1), s.MinWidth(140)).Children(func() {
			ui.Icon(sectionIcon(sec)).AccessHidden(true).Style(s.Size(18, 18), s.TextColor(s.Palette.Accent), s.NoShrink(true))
			ui.Text(title).Role(ui.RoleHeading).Level(1).Style(stSecTitle, s.SingleLine(true), s.MinWidth(0)).TooltipTruncated()
			if shownFn != nil {
				ui.Badge(func() string {
					shown := shownFn()
					if totalFn != nil {
						total := totalFn()
						if shown != total {
							return fmt.Sprintf("%d / %d", shown, total)
						}
					}
					return fmt.Sprintf("%d", shown)
				})
			}
		})
		if len(right) > 0 {
			ui.Row().Style(s.Align(s.Center), s.Gap(8), s.Wrap(true)).Children(func() {
				for _, fn := range right {
					if fn != nil {
						fn()
					}
				}
			})
		}
	})
}

func (a *App) hasActiveFilter(clusterScoped bool) bool {
	if strings.TrimSpace(a.search.Get()) != "" {
		return true
	}
	if !clusterScoped {
		if !isAllNamespaces(a.namespace.Get()) {
			return true
		}
	}
	return false
}

func (a *App) emptyStateView(icon *ui.SVG, resourcePlural, emptySubtitle string, clusterScoped bool, ctaLabel string, onCTA func()) {
	ui.Column().Style(
		s.Width(s.Fill),
		s.Grow(1),
		s.Align(s.Center),
		s.Justify(s.Center),
		s.Padding(28),
		s.Gap(10),
		s.Radius(8),
		s.Background(s.Palette.Surface),
		s.BorderWidth(1),
		s.BorderColor(s.Palette.Border),
	).Children(func() {
		ui.Show(func() bool { return a.snapshot.Get().Syncing && !a.hasActiveFilter(clusterScoped) }, func() {
			ui.Column().Role(ui.RoleStatus).Busy(true).Style(s.Align(s.Center), s.Gap(10)).Children(func() {
				ui.Spinner().Label(a.tf("loading.resource", resourcePlural)).Style(s.Size(22, 22))
				ui.Text(a.tf("loading.resource", resourcePlural)).Style(s.FontSize(14), s.FontWeight(s.Semibold))
				ui.Text(func() string {
					sn := a.snapshot.Get()
					if sn.SyncTotal > 0 {
						return a.tf("loading.syncProgress", sn.SyncDone, sn.SyncTotal)
					}
					return a.t("loading.fetchingResources")
				}).Style(stMuted)
			})
		}, func() {
			ui.Show(func() bool { return a.hasActiveFilter(clusterScoped) }, func() {
				ui.Box().AccessHidden(true).Style(s.Size(44, 44), s.Radius(22), s.Background(s.Palette.SurfaceHover), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
					ui.Icon(iconFilter).Style(s.Size(20, 20), s.TextColor(s.Palette.TextMuted))
				})
				ui.Text(a.tf("empty.noMatching", resourcePlural)).Role(ui.RoleHeading).Level(2).Style(s.FontSize(15), s.FontWeight(s.Semibold))
				ui.Text(a.t("empty.filterHint")).Style(stMuted)
				ui.Row().Style(s.Gap(8), s.Padding(4, 0, 0, 0)).Children(func() {
					ui.Show(func() bool { return strings.TrimSpace(a.search.Get()) != "" }, func() {
						ui.Button(a.t("empty.clearSearch")).OnClick(func() { a.search.Set("") })
					})
					ui.Show(func() bool {
						if clusterScoped {
							return false
						}
						return !isAllNamespaces(a.namespace.Get())
					}, func() {
						ui.PrimaryButton(a.t("empty.showAllNS")).OnClick(func() { a.namespace.Set(a.t("ns.all")) })
					})
				})
			}, func() {
				ui.Box().AccessHidden(true).Style(s.Size(44, 44), s.Radius(22), s.Background(s.Palette.SurfaceHover), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
					ui.Icon(icon).Style(s.Size(20, 20), s.TextColor(s.Palette.TextMuted))
				})
				ui.Text(a.tf("empty.notFound", resourcePlural)).Role(ui.RoleHeading).Level(2).Style(s.FontSize(15), s.FontWeight(s.Semibold))
				ui.Text(emptySubtitle).Style(stMuted)
				if ctaLabel != "" && onCTA != nil {
					ui.PrimaryButton(ctaLabel).OnClick(onCTA)
				}
			})
		})
	})
}

func applySortDir(cmpVal int, desc bool) int {
	if desc {
		return -cmpVal
	}
	return cmpVal
}

const vimChordWindow = 500 * time.Millisecond

// bindTableVimKeys attaches always-on Vim-style row navigation to a ui.Table's
// focusable row list: j/k (down/up), gg/G (top/bottom), Ctrl+d/Ctrl+u
// (half-page down/up), and optionally `/` to focus a search input.
// Because the handler is attached to tb.Rows, it only fires while the table has
// keyboard focus and never interferes with search inputs, editors, modals, or
// the interactive Pod terminal.
func bindTableVimKeys[T any, K comparable](
	tb *ui.TableElement[T, K],
	itemsFn func() []T,
	keyFn func(T) K,
	sel *ui.Signal[K],
	onSlash func(),
) {
	if tb == nil || tb.Rows == nil {
		return
	}
	var zero K
	var lastG time.Time

	findSelected := func(items []T) int {
		cur := sel.Peek()
		if cur == zero {
			return -1
		}
		for i, it := range items {
			if keyFn(it) == cur {
				return i
			}
		}
		return -1
	}

	selectAt := func(items []T, idx int) {
		if len(items) == 0 {
			return
		}
		if idx < 0 {
			idx = 0
		} else if idx >= len(items) {
			idx = len(items) - 1
		}
		sel.Set(keyFn(items[idx]))
		if tb.Rows.Valid() {
			tb.Rows.ScrollTo(idx, 0)
		}
	}

	halfPage := func() int {
		if tb.Rows.Valid() {
			first, last := tb.Rows.Visible()
			if vis := last - first + 1; vis > 1 {
				return max(1, vis/2)
			}
		}
		return 10
	}

	tb.Rows.OnKey(func(e ui.KeyEvent) bool {
		if e.Mods == 0 && e.Key == ui.KeyG {
			now := time.Now()
			if !lastG.IsZero() && now.Sub(lastG) <= vimChordWindow {
				lastG = time.Time{}
				items := ui.Untrack(itemsFn)
				selectAt(items, 0)
			} else {
				lastG = now
			}
			return true
		}
		lastG = time.Time{}

		switch {
		case e.Mods == 0 && e.Key == ui.KeyJ:
			items := ui.Untrack(itemsFn)
			if len(items) == 0 {
				return true
			}
			idx := findSelected(items)
			if idx < 0 {
				selectAt(items, 0)
			} else {
				selectAt(items, idx+1)
			}
			return true

		case e.Mods == 0 && e.Key == ui.KeyK:
			items := ui.Untrack(itemsFn)
			if len(items) == 0 {
				return true
			}
			idx := findSelected(items)
			if idx < 0 {
				selectAt(items, 0)
			} else {
				selectAt(items, idx-1)
			}
			return true

		case e.Mods == ui.Shift && e.Key == ui.KeyG:
			items := ui.Untrack(itemsFn)
			selectAt(items, len(items)-1)
			return true

		case e.Mods == ui.Ctrl && e.Key == ui.KeyD:
			items := ui.Untrack(itemsFn)
			if len(items) == 0 {
				return true
			}
			idx := findSelected(items)
			if idx < 0 {
				selectAt(items, 0)
			} else {
				selectAt(items, idx+halfPage())
			}
			return true

		case e.Mods == ui.Ctrl && e.Key == ui.KeyU:
			items := ui.Untrack(itemsFn)
			if len(items) == 0 {
				return true
			}
			idx := findSelected(items)
			if idx < 0 {
				selectAt(items, 0)
			} else {
				selectAt(items, idx-halfPage())
			}
			return true

		case e.Mods == 0 && e.Key == ui.KeySlash && onSlash != nil:
			onSlash()
			return true
		}

		// Suppress mygo/ui's built-in table type-ahead on plain letters/digits so unbound
		// keys (e.g. a, o, d) don't unexpectedly jump selection while Vim navigation is active.
		// All navigation keys (arrows, Home/End, PageUp/Down, Enter, Tab, Escape) and
		// Cmd/Ctrl/Alt shortcuts still pass through untouched.
		if e.Mods&^ui.Shift == 0 && ((e.Key >= ui.KeyA && e.Key <= ui.KeyZ) || (e.Key >= ui.Key0 && e.Key <= ui.Key9)) {
			return true
		}
		return false
	})
}

// keepSelectedRowVisible scrolls tb minimally so the selected row stays visible
// whenever selection changes, the bottom Inspector opens/resizes, or the table's
// height shrinks — preventing the clicked item from being hidden behind the
// detail panel. It also attaches Vim-style list navigation to the table.
func keepSelectedRowVisible[T any, K comparable](
	a *App,
	tb *ui.TableElement[T, K],
	itemsFn func() []T,
	keyFn func(T) K,
	sel *ui.Signal[K],
) {
	if tb == nil || tb.Rows == nil {
		return
	}
	bindTableVimKeys(tb, itemsFn, keyFn, sel, func() {
		a.searchEl.Focus()
	})
	var zero K
	scrollSelected := func() {
		cur := sel.Peek()
		if cur == zero || !tb.Rows.Valid() {
			return
		}
		items := ui.Untrack(itemsFn)
		for i, it := range items {
			if keyFn(it) == cur {
				tb.Rows.ScrollTo(i, 0)
				return
			}
		}
	}

	type trigger struct {
		sel      K
		inspOpen bool
		inspH    float32
	}
	ui.Watch(func() trigger {
		return trigger{
			sel:      sel.Get(),
			inspOpen: a.inspector.Get().Open,
			inspH:    a.inspectorHeight.Get(),
		}
	}, func(cur, _ trigger) {
		if cur.sel == zero {
			return
		}
		scrollSelected()
	})

	sizeReader := tb.Size()
	ui.Watch(sizeReader.Get, func(cur, prev ui.Size) {
		if cur.Height > 0 && prev.Height > 0 && cur.Height < prev.Height && sel.Peek() != zero {
			scrollSelected()
		}
	})
}

func statusColor(status string) s.Color {
	st := strings.ToLower(status)
	switch {
	case st == "ready" || st == "running" || st == "succeeded" || st == "completed" || st == "complete" || st == "normal" || st == "deployed" || st == "active" || st == "bound" || st == "available" || st == "synced" || st == "programmed" || st == "accepted":
		return s.Palette.Success
	case strings.Contains(st, "pending") || st == "containercreating" || st == "warning" || st == "terminating" || st == "superseded" || st == "uninstalling" || st == "suspended" || st == "unknown" || st == "addressnotassigned" || st == "listenersnotready" || strings.Contains(st, "schedulingdisabled") || st == "-":
		return s.Palette.Warning
	default:
		return s.Palette.Danger
	}
}

type resourceViewKey struct {
	snap *kube.ClusterSnapshot // nil when gen > 0 && !scoped
	gen  uint64
	ns   string
	raw  string
	ord  ui.SortOrder
}

func makeResourceViewKey(sn *kube.ClusterSnapshot, gen uint64, idx *smartFilterIndex, ord ui.SortOrder) resourceViewKey {
	var keySnap *kube.ClusterSnapshot
	if gen == 0 || idx.q.HasScope() {
		keySnap = sn
	}
	return resourceViewKey{
		snap: keySnap,
		gen:  gen,
		ns:   idx.ns,
		raw:  idx.raw,
		ord:  ord,
	}
}

// memoViewItems wraps a view's filter+sort pipeline in a reactive Memo so
// sectionHeader, ui.Show, ui.Table, and keepSelectedRowVisible share a single
// computation per change instead of re-filtering and re-sorting 3-4 times.
// When fn returns the same comparable key (for example, a Watch tick updated
// Events while viewing Pods, leaving sn.Gens.Pods unchanged), the cached sorted
// slice is reused with zero work and downstream Table/Show/Header bindings do
// not re-run at all.
func memoViewItems[T any, K comparable](fn func() (K, func() []T)) func() []T {
	type box struct {
		key   K
		items []T
		valid bool
	}
	var last box
	m := ui.NewMemoFunc(func() box {
		k, compute := fn()
		if last.valid && last.key == k {
			return last
		}
		last = box{key: k, items: compute(), valid: true}
		return last
	}, func(a, b box) bool {
		return a.valid && b.valid && a.key == b.key
	})
	return func() []T {
		return m.Get().items
	}
}

func filterLines(text, query string) string {
	q := strings.ToLower(strings.TrimSpace(query))
	if q == "" {
		return text
	}
	var sb strings.Builder
	matchedCount := 0
	rest := text
	lineNum := 1
	for {
		var line string
		nl := strings.IndexByte(rest, '\n')
		if nl >= 0 {
			line = rest[:nl]
			rest = rest[nl+1:]
		} else {
			line = rest
		}
		if containsFold(line, q) {
			if matchedCount > 0 {
				sb.WriteByte('\n')
			}
			fmt.Fprintf(&sb, "%4d | %s", lineNum, line)
			matchedCount++
		}
		if nl < 0 {
			break
		}
		lineNum++
	}
	if matchedCount == 0 {
		return fmt.Sprintf("(no lines matching %q)", query)
	}
	return sb.String()
}
