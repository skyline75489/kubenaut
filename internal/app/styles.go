package app

import (
	"fmt"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const EmbeddedTitleBarHeight = 46

const (
	sectionOverview = iota
	sectionNodes
	sectionEvents
	sectionCRDs
	sectionPods
	sectionDeployments
	sectionStatefulSets
	sectionDaemonSets
	sectionJobs
	sectionCronJobs
	sectionServices
	sectionIngresses
	sectionGateways
	sectionPortForwards
	sectionPVCs
	sectionConfigMaps
	sectionSecrets
	sectionHelmReleases
	sectionHelmRepos
)

var (
	stRoot      = s.Of(s.Width(s.Fill), s.Height(s.Fill), s.Background(s.Palette.Background))
	stTopBar    = s.Of(s.Width(s.Fill), s.Padding(8, 14), s.Gap(10), s.Align(s.Center), s.Background(s.Palette.Surface), s.BorderWidth(0, 0, 1, 0), s.BorderColor(s.Palette.Border))
	stSidebar   = s.Of(s.Width(s.Fill), s.Height(s.Fill), s.Background(s.Palette.Surface), s.BorderWidth(0, 1, 0, 0), s.BorderColor(s.Palette.Border))
	stMain      = s.Of(s.Width(s.Fill), s.Height(s.Fill), s.Padding(12, 16), s.Gap(10))
	stNavItem   = s.Of(s.Width(s.Fill), s.Padding(6, 10), s.Gap(8), s.Align(s.Center), s.Radius(7), s.Cursor(s.CursorPointer), s.Hover(s.Background(s.Palette.SurfaceHover)))
	stNavAct    = s.Of(s.Width(s.Fill), s.Padding(6, 10), s.Gap(8), s.Align(s.Center), s.Radius(7), s.Cursor(s.CursorPointer), s.Background(s.Palette.Accent), s.TextColor(s.Palette.AccentText))
	stCard      = s.Of(s.Grow(1), s.MinWidth(145), s.Padding(12, 14), s.Gap(4), s.Radius(8), s.Background(s.Palette.Surface), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Cursor(s.CursorPointer), s.Hover(s.Background(s.Palette.SurfaceHover)))
	stPanelCard = s.Of(s.Width(s.Fill), s.Padding(12, 14), s.Gap(8), s.Radius(8), s.Background(s.Palette.Surface), s.BorderWidth(1), s.BorderColor(s.Palette.Border))
	stMuted     = s.Of(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
	stSmallMute = s.Of(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
	stHeadTxt   = s.Of(s.FontSize(10), s.FontWeight(s.Bold), s.LetterSpacing(0.6), s.TextColor(s.Palette.TextMuted))
	stTitle     = s.Of(s.FontSize(15), s.FontWeight(s.Bold))
	stSecTitle  = s.Of(s.FontSize(16), s.FontWeight(s.Bold))
	stMono      = s.Of(s.Font("SF Mono, Menlo, Cascadia Mono, Consolas, JetBrains Mono, monospace"), s.FontSize(12))
	stDrawer     = s.Of(s.Width(s.Fill), s.Height(s.Fill), s.Padding(6, 12), s.Gap(6), s.Background(s.Palette.Surface), s.BorderWidth(1, 0, 0, 0), s.BorderColor(s.Palette.Border))
	stInspSubBar = s.Of(s.Width(s.Fill), s.Align(s.Center), s.Gap(6), s.Padding(4, 8), s.Radius(6), s.Background(s.Palette.Background), s.BorderWidth(1), s.BorderColor(s.Palette.Border))
	stIconBtn    = s.Of(s.Size(28, 28), s.Padding(0), s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true))
	stCodeBox    = s.Of(s.Width(s.Fill), s.Grow(1), s.Background(s.Palette.Background), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Radius(6), s.Padding(10))
	stModal     = s.Of(s.Width(640), s.MaxWidth(760), s.Padding(18, 20), s.Gap(12), s.Radius(10), s.Background(s.Palette.Surface), s.BorderWidth(1), s.BorderColor(s.Palette.Border))
)

// cellText renders a single-line table cell that truncates with "…" instead of wrapping
// and shows the full text in a native tooltip when truncated.
func cellText(val string, attrs ...s.Attr) ui.Element {
	return ui.Text(val).Style(s.SingleLine(true), s.Of(attrs...)).TooltipTruncated()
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

func filterLines(text, query string) string {
	q := strings.ToLower(strings.TrimSpace(query))
	if q == "" {
		return text
	}
	lines := strings.Split(text, "\n")
	var matched []string
	for i, line := range lines {
		if strings.Contains(strings.ToLower(line), q) {
			matched = append(matched, fmt.Sprintf("%4d | %s", i+1, line))
		}
	}
	if len(matched) == 0 {
		return fmt.Sprintf("(no lines matching %q)", query)
	}
	return strings.Join(matched, "\n")
}
