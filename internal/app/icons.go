package app

import (
	"bytes"
	"image/color"
	"image/png"

	"github.com/egoist/mygo/ui"
)

func parseStrokeIcon(inner string) *ui.SVG {
	src := `<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.85" stroke-linecap="round" stroke-linejoin="round">` + inner + `</svg>`
	return ui.MustParseSVG([]byte(src))
}

var (
	// Brand Emblem (colored rounded badge with crisp Kubernetes/Helm steering wheel)
	iconBrand = ui.MustParseSVG([]byte(
		`<svg xmlns="http://www.w3.org/2000/svg" width="32" height="32" viewBox="0 0 32 32">` +
			`<rect x="1" y="1" width="30" height="30" rx="8" fill="#2563eb"/>` +
			`<circle cx="16" cy="16" r="8.2" fill="none" stroke="#ffffff" stroke-width="2.1"/>` +
			`<circle cx="16" cy="16" r="2.7" fill="#ffffff"/>` +
			`<line x1="16" y1="5.2" x2="16" y2="11.6" stroke="#ffffff" stroke-width="2.1" stroke-linecap="round"/>` +
			`<line x1="25.3" y1="10.6" x2="19.8" y2="13.8" stroke="#ffffff" stroke-width="2.1" stroke-linecap="round"/>` +
			`<line x1="25.3" y1="21.4" x2="19.8" y2="18.2" stroke="#ffffff" stroke-width="2.1" stroke-linecap="round"/>` +
			`<line x1="16" y1="26.8" x2="16" y2="20.4" stroke="#ffffff" stroke-width="2.1" stroke-linecap="round"/>` +
			`<line x1="6.7" y1="21.4" x2="12.2" y2="18.2" stroke="#ffffff" stroke-width="2.1" stroke-linecap="round"/>` +
			`<line x1="6.7" y1="10.6" x2="12.2" y2="13.8" stroke="#ffffff" stroke-width="2.1" stroke-linecap="round"/>` +
			`</svg>`,
	))

	// Monochrome brand silhouette for macOS menu bar template icon
	iconBrandTemplate = ui.MustParseSVG([]byte(
		`<svg xmlns="http://www.w3.org/2000/svg" width="32" height="32" viewBox="0 0 32 32" fill="none" stroke="currentColor" stroke-width="2.4" stroke-linecap="round">` +
			`<circle cx="16" cy="16" r="8.8"/>` +
			`<circle cx="16" cy="16" r="2.8" fill="currentColor" stroke="none"/>` +
			`<line x1="16" y1="4.5" x2="16" y2="11.4"/>` +
			`<line x1="26" y1="10.2" x2="20" y2="13.7"/>` +
			`<line x1="26" y1="21.8" x2="20" y2="18.3"/>` +
			`<line x1="16" y1="27.5" x2="16" y2="20.6"/>` +
			`<line x1="6" y1="21.8" x2="12" y2="18.3"/>` +
			`<line x1="6" y1="10.2" x2="12" y2="13.7"/>` +
			`</svg>`,
	))

	// Sidebar & Section monochrome icons (24x24)
	iconOverview       = parseStrokeIcon(`<rect x="3" y="3" width="7" height="7" rx="1.5"/><rect x="14" y="3" width="7" height="7" rx="1.5"/><rect x="14" y="14" width="7" height="7" rx="1.5"/><rect x="3" y="14" width="7" height="7" rx="1.5"/>`)
	iconNodes          = parseStrokeIcon(`<rect x="3" y="4" width="18" height="6" rx="1.5"/><rect x="3" y="14" width="18" height="6" rx="1.5"/><line x1="7" y1="7" x2="7.01" y2="7"/><line x1="7" y1="17" x2="7.01" y2="17"/>`)
	iconEvents         = parseStrokeIcon(`<polyline points="22 12 18 12 15 20 9 4 6 12 2 12"/>`)
	iconCRDs           = parseStrokeIcon(`<path d="M12 2L3 7l9 5 9-5-9-5z"/><path d="M3 17l9 5 9-5"/><path d="M3 12l9 5 9-5"/>`)
	iconPods           = parseStrokeIcon(`<path d="M21 8a2 2 0 0 0-1-1.73l-7-4a2 2 0 0 0-2 0l-7 4A2 2 0 0 0 3 8v8a2 2 0 0 0 1 1.73l7 4a2 2 0 0 0 2 0l7-4A2 2 0 0 0 21 16Z"/><polyline points="3.27 6.96 12 12.01 20.73 6.96"/><line x1="12" y1="22.08" x2="12" y2="12"/>`)
	iconDeployments    = parseStrokeIcon(`<rect x="3" y="3" width="8" height="8" rx="1.5"/><rect x="13" y="13" width="8" height="8" rx="1.5"/><path d="M14 7h4a2 2 0 0 1 2 2v1"/><path d="M10 17H6a2 2 0 0 1-2-2v-1"/>`)
	iconReplicaSets    = parseStrokeIcon(`<rect x="8" y="8" width="12" height="12" rx="2"/><path d="M4 16c-1.1 0-2-.9-2-2V6c0-1.1.9-2 2-2h8c1.1 0 2 .9 2 2"/>`)
	iconStatefulSets   = parseStrokeIcon(`<ellipse cx="12" cy="5" rx="8" ry="3"/><path d="M4 5v14c0 1.66 3.58 3 8 3s8-1.34 8-3V5"/><path d="M4 12c0 1.66 3.58 3 8 3s8-1.34 8-3"/>`)
	iconDaemonSets     = parseStrokeIcon(`<circle cx="12" cy="12" r="3"/><circle cx="5" cy="5" r="2"/><circle cx="19" cy="5" r="2"/><circle cx="5" cy="19" r="2"/><circle cx="19" cy="19" r="2"/><line x1="6.7" y1="6.7" x2="9.8" y2="9.8"/><line x1="17.3" y1="6.7" x2="14.2" y2="9.8"/><line x1="6.7" y1="17.3" x2="9.8" y2="14.2"/><line x1="17.3" y1="17.3" x2="14.2" y2="14.2"/>`)
	iconJobs           = parseStrokeIcon(`<circle cx="12" cy="12" r="9"/><polygon points="10 8 16 12 10 16 10 8"/>`)
	iconCronJobs       = parseStrokeIcon(`<circle cx="12" cy="12" r="9"/><polyline points="12 7 12 12 15.5 14"/>`)
	iconHPAs           = parseStrokeIcon(`<polyline points="22 7 13.5 15.5 8.5 10.5 2 17"/><polyline points="16 7 22 7 22 13"/>`)
	iconPDBs           = parseStrokeIcon(`<path d="M12 22s8-4 8-10V5l-8-3-8 3v7c0 6 8 10 8 10z"/><polyline points="9 12 11 14 15 10"/>`)
	iconServices       = parseStrokeIcon(`<circle cx="12" cy="12" r="9"/><line x1="3" y1="12" x2="21" y2="12"/><path d="M12 3a14 14 0 0 1 0 18"/><path d="M12 3a14 14 0 0 0 0 18"/>`)
	iconIngresses      = parseStrokeIcon(`<path d="M15 3h6v6"/><path d="M10 14L21 3"/><path d="M18 13v6a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2V8a2 2 0 0 1 2-2h6"/>`)
	iconGateways       = parseStrokeIcon(`<rect x="3" y="4" width="5" height="16" rx="1.5"/><path d="M8 12h4"/><path d="M12 12c2 0 2-6 5-6h4"/><path d="M12 12c2 0 2 6 5 6h4"/><polyline points="18 3 21 6 18 9"/><polyline points="18 15 21 18 18 21"/>`)
	iconPortForwards   = parseStrokeIcon(`<polyline points="17 2 21 6 17 10"/><line x1="3" y1="6" x2="21" y2="6"/><polyline points="7 22 3 18 7 14"/><line x1="21" y1="18" x2="3" y2="18"/>`)
	iconPVCs           = parseStrokeIcon(`<rect x="3" y="5" width="18" height="14" rx="2"/><line x1="3" y1="13" x2="21" y2="13"/><line x1="7" y1="16" x2="7.01" y2="16"/><line x1="11" y1="16" x2="11.01" y2="16"/>`)
	iconPVs            = parseStrokeIcon(`<ellipse cx="12" cy="6" rx="8" ry="3"/><path d="M4 6v12c0 1.66 3.58 3 8 3s8-1.34 8-3V6"/>`)
	iconStorageClasses = parseStrokeIcon(`<rect x="3" y="4" width="18" height="5" rx="1.5"/><rect x="3" y="10" width="18" height="5" rx="1.5"/><rect x="3" y="16" width="18" height="5" rx="1.5"/>`)
	iconConfigMaps     = parseStrokeIcon(`<line x1="4" y1="6" x2="20" y2="6"/><line x1="4" y1="12" x2="20" y2="12"/><line x1="4" y1="18" x2="20" y2="18"/><circle cx="9" cy="6" r="2" fill="currentColor"/><circle cx="15" cy="12" r="2" fill="currentColor"/><circle cx="11" cy="18" r="2" fill="currentColor"/>`)
	iconSecrets        = parseStrokeIcon(`<rect x="4" y="11" width="16" height="10" rx="2"/><path d="M8 11V7a4 4 0 0 1 8 0v4"/><circle cx="12" cy="16" r="1"/>`)
	iconHelmReleases   = parseStrokeIcon(`<circle cx="12" cy="12" r="6"/><circle cx="12" cy="12" r="2"/><line x1="12" y1="2" x2="12" y2="6"/><line x1="12" y1="18" x2="12" y2="22"/><line x1="2" y1="12" x2="6" y2="12"/><line x1="18" y1="12" x2="22" y2="12"/><line x1="4.9" y1="4.9" x2="7.8" y2="7.8"/><line x1="16.2" y1="16.2" x2="19.1" y2="19.1"/><line x1="19.1" y1="4.9" x2="16.2" y2="7.8"/><line x1="7.8" y1="16.2" x2="4.9" y2="19.1"/>`)
	iconHelmRepos      = parseStrokeIcon(`<path d="M4 19.5A2.5 2.5 0 0 1 6.5 17H20"/><path d="M6.5 2H20v20H6.5A2.5 2.5 0 0 1 4 19.5v-15A2.5 2.5 0 0 1 6.5 2z"/>`)

	// Action & Status icons
	iconRefresh     = parseStrokeIcon(`<polyline points="23 4 23 10 17 10"/><path d="M20.49 15a9 9 0 1 1-2.12-9.36L23 10"/>`)
	iconSettings    = parseStrokeIcon(`<circle cx="12" cy="12" r="3"/><path d="M19.4 15a1.65 1.65 0 0 0 .33 1.82l.06.06a2 2 0 1 1-2.83 2.83l-.06-.06a1.65 1.65 0 0 0-1.82-.33 1.65 1.65 0 0 0-1 1.51V21a2 2 0 1 1-4 0v-.09a1.65 1.65 0 0 0-1-1.51 1.65 1.65 0 0 0-1.82.33l-.06.06a2 2 0 1 1-2.83-2.83l.06-.06a1.65 1.65 0 0 0 .33-1.82 1.65 1.65 0 0 0-1.51-1H3a2 2 0 1 1 0-4h.09a1.65 1.65 0 0 0 1.51-1 1.65 1.65 0 0 0-.33-1.82l-.06-.06a2 2 0 1 1 2.83-2.83l.06.06a1.65 1.65 0 0 0 1.82.33h.01a1.65 1.65 0 0 0 1-1.51V3a2 2 0 1 1 4 0v.09a1.65 1.65 0 0 0 1 1.51h.01a1.65 1.65 0 0 0 1.82-.33l.06-.06a2 2 0 1 1 2.83 2.83l-.06.06a1.65 1.65 0 0 0-.33 1.82v.01a1.65 1.65 0 0 0 1.51 1H21a2 2 0 1 1 0 4h-.09a1.65 1.65 0 0 0-1.51 1z"/>`)
	iconCheck       = parseStrokeIcon(`<circle cx="12" cy="12" r="9"/><polyline points="8.5 12.5 11 15 16 9.5"/>`)
	iconWarning     = parseStrokeIcon(`<path d="M10.29 3.86L1.82 18a2 2 0 0 0 1.71 3h16.94a2 2 0 0 0 1.71-3L13.71 3.86a2 2 0 0 0-3.42 0z"/><line x1="12" y1="9" x2="12" y2="13"/><line x1="12" y1="17" x2="12.01" y2="17"/>`)
	iconFilter      = parseStrokeIcon(`<polygon points="22 3 2 3 10 12.46 10 19 14 21 14 12.46 22 3"/>`)
	iconSearch      = parseStrokeIcon(`<circle cx="11" cy="11" r="7"/><line x1="20" y1="20" x2="16.2" y2="16.2"/>`)
	iconMenu        = parseStrokeIcon("<line x1=\"4\" y1=\"6\" x2=\"20\" y2=\"6\"/><line x1=\"4\" y1=\"12\" x2=\"20\" y2=\"18\"/><line x1=\"4\" y1=\"18\" x2=\"20\" y2=\"18\"/>")
	iconCopy        = parseStrokeIcon(`<rect x="9" y="9" width="11" height="11" rx="2"/><path d="M5 15H4a2 2 0 0 1-2-2V4a2 2 0 0 1 2-2h9a2 2 0 0 1 2 2v1"/>`)
	iconMore        = parseStrokeIcon(`<circle cx="5" cy="12" r="1.5" fill="currentColor"/><circle cx="12" cy="12" r="1.5" fill="currentColor"/><circle cx="19" cy="12" r="1.5" fill="currentColor"/>`)
	iconSliders     = parseStrokeIcon(`<line x1="4" y1="7" x2="20" y2="7"/><line x1="4" y1="17" x2="20" y2="17"/><circle cx="9" cy="7" r="2"/><circle cx="15" cy="17" r="2"/>`)
	iconClose       = parseStrokeIcon(`<line x1="18" y1="6" x2="6" y2="18"/><line x1="6" y1="6" x2="18" y2="18"/>`)
	iconChevronDown = parseStrokeIcon(`<polyline points="6 9 12 15 18 9"/>`)
	iconChevronUp   = parseStrokeIcon(`<polyline points="18 15 12 9 6 15"/>`)
	iconFolderOpen  = parseStrokeIcon(`<path d="M22 19a2 2 0 0 1-2 2H4a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h5l2 3h9a2 2 0 0 1 2 2z"/>`)
	iconClipboard   = parseStrokeIcon(`<rect x="8" y="2" width="8" height="4" rx="1"/><path d="M16 4h2a2 2 0 0 1 2 2v14a2 2 0 0 1-2 2H6a2 2 0 0 1-2-2V6a2 2 0 0 1 2-2h2"/>`)
	iconPalette     = parseStrokeIcon(`<circle cx="13.5" cy="6.5" r="0.8" fill="currentColor"/><circle cx="17.5" cy="10.5" r="0.8" fill="currentColor"/><circle cx="8.5" cy="7.5" r="0.8" fill="currentColor"/><circle cx="6.5" cy="12.5" r="0.8" fill="currentColor"/><path d="M12 2C6.5 2 2 6.5 2 12s4.5 10 10 10c.93 0 1.5-.67 1.5-1.5 0-.39-.15-.74-.39-1.01-.23-.26-.38-.61-.38-.99 0-.83.67-1.5 1.5-1.5H16c3.31 0 6-2.69 6-6 0-4.96-4.49-9-10-9z"/>`)
	iconTerminal    = parseStrokeIcon(`<polyline points="4 17 10 11 4 5"/><line x1="12" y1="19" x2="20" y2="19"/>`)
	iconInfo        = parseStrokeIcon(`<circle cx="12" cy="12" r="9"/><line x1="12" y1="16" x2="12" y2="12"/><line x1="12" y1="8" x2="12.01" y2="8"/>`)
	iconDownload    = parseStrokeIcon(`<path d="M21 15v4a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2v-4"/><polyline points="7 10 12 15 17 10"/><line x1="12" y1="15" x2="12" y2="3"/>`)
)

func sectionIcon(sec int) *ui.SVG {
	switch sec {
	case sectionOverview:
		return iconOverview
	case sectionNodes:
		return iconNodes
	case sectionEvents:
		return iconEvents
	case sectionCRDs:
		return iconCRDs
	case sectionPods:
		return iconPods
	case sectionDeployments:
		return iconDeployments
	case sectionReplicaSets:
		return iconReplicaSets
	case sectionStatefulSets:
		return iconStatefulSets
	case sectionDaemonSets:
		return iconDaemonSets
	case sectionJobs:
		return iconJobs
	case sectionCronJobs:
		return iconCronJobs
	case sectionHPAs:
		return iconHPAs
	case sectionPDBs:
		return iconPDBs
	case sectionServices:
		return iconServices
	case sectionIngresses:
		return iconIngresses
	case sectionGateways:
		return iconGateways
	case sectionPortForwards:
		return iconPortForwards
	case sectionPVCs:
		return iconPVCs
	case sectionPVs:
		return iconPVs
	case sectionStorageClasses:
		return iconStorageClasses
	case sectionConfigMaps:
		return iconConfigMaps
	case sectionSecrets:
		return iconSecrets
	case sectionHelmReleases:
		return iconHelmReleases
	case sectionHelmRepos:
		return iconHelmRepos
	default:
		return iconOverview
	}
}

func allAppIcons() []*ui.SVG {
	return []*ui.SVG{
		iconBrand, iconBrandTemplate,
		iconOverview, iconNodes, iconEvents, iconCRDs,
		iconPods, iconDeployments, iconReplicaSets, iconStatefulSets, iconDaemonSets, iconJobs, iconCronJobs, iconHPAs, iconPDBs,
		iconServices, iconIngresses, iconGateways, iconPortForwards, iconPVCs, iconPVs, iconStorageClasses,
		iconConfigMaps, iconSecrets, iconHelmReleases, iconHelmRepos,
		iconRefresh, iconSettings, iconCheck, iconWarning, iconFilter,
		iconSearch, iconMenu, iconCopy, iconMore, iconSliders, iconClose,
		iconChevronDown, iconChevronUp, iconFolderOpen, iconClipboard,
		iconPalette, iconTerminal, iconInfo, iconDownload,
	}
}

// BrandIconPNG rasterizes the brand emblem SVG to PNG bytes for window/Dock/tray icons.
func BrandIconPNG(size int) []byte {
	return svgToPNG(iconBrand, size, color.NRGBA{255, 255, 255, 255})
}

// TrayIconPNG rasterizes the system tray icon (monochrome template on macOS, color emblem elsewhere).
func TrayIconPNG(size int, template bool) []byte {
	if template {
		return svgToPNG(iconBrandTemplate, size, color.NRGBA{0, 0, 0, 255})
	}
	return svgToPNG(iconBrand, size, color.NRGBA{255, 255, 255, 255})
}

func svgToPNG(sv *ui.SVG, size int, current color.Color) []byte {
	if sv == nil || size <= 0 {
		return nil
	}
	img := sv.Image(size, size, current)
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return nil
	}
	return buf.Bytes()
}
