package app

import (
	"fmt"

	"github.com/egoist/mygo/plugins/terminal"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

type uiPaletteSpec struct {
	dark       bool
	bg         string
	surface    string
	surfHover  string
	surfPress  string
	border     string
	text       string
	textMuted  string
	accent     string
	danger     string
	warning    string
	success    string
	kw         string
	prop       string
	str        string
	num        string
	comment    string
	typ        string
	fn         string
	added      string
	deleted    string
	modified   string
}

// ThemePreset defines a cohesive Light + Dark theme family covering the native UI,
// syntax-highlighted code editor & diff viewer, and Ghostty Pod exec terminal.
type ThemePreset struct {
	ID           string
	Name         string
	Subtitle     string
	Light        uiPaletteSpec
	Dark         uiPaletteSpec
	GhosttyLight string
	GhosttyDark  string
}

type AccentPreset struct {
	ID    string
	Name  string
	Hex   string
	Color s.Color
}

var accentPresets = []AccentPreset{
	{ID: "", Name: "Theme Default"},
	{ID: "blue", Name: "Blue", Hex: "#3b82f6", Color: s.Hex("#3b82f6")},
	{ID: "indigo", Name: "Indigo", Hex: "#6366f1", Color: s.Hex("#6366f1")},
	{ID: "violet", Name: "Violet", Hex: "#8b5cf6", Color: s.Hex("#8b5cf6")},
	{ID: "emerald", Name: "Emerald", Hex: "#10b981", Color: s.Hex("#10b981")},
	{ID: "teal", Name: "Teal", Hex: "#14b8a6", Color: s.Hex("#14b8a6")},
	{ID: "amber", Name: "Amber", Hex: "#f59e0b", Color: s.Hex("#f59e0b")},
	{ID: "orange", Name: "Orange", Hex: "#f97316", Color: s.Hex("#f97316")},
	{ID: "rose", Name: "Rose", Hex: "#f43f5e", Color: s.Hex("#f43f5e")},
}

var themePresets = []ThemePreset{
	{
		ID:           "default",
		Name:         "System Default",
		Subtitle:     "Zinc Light & Dark",
		GhosttyLight: "GitHub Light Default",
		GhosttyDark:  "GitHub Dark Default",
		Light: uiPaletteSpec{
			dark: false, bg: "#ffffff", surface: "#f4f4f5", surfHover: "#e9e9ec", surfPress: "#dddde1",
			border: "#d9d9de", text: "#18181b", textMuted: "#71717a", accent: "#2563eb",
			danger: "#dc2626", warning: "#d97706", success: "#16a34a",
		},
		Dark: uiPaletteSpec{
			dark: true, bg: "#18181b", surface: "#27272a", surfHover: "#323236", surfPress: "#3c3c41",
			border: "#3f3f46", text: "#f4f4f5", textMuted: "#a1a1aa", accent: "#3b82f6",
			danger: "#ef4444", warning: "#f59e0b", success: "#22c55e",
		},
	},
	{
		ID:           "catppuccin",
		Name:         "Catppuccin",
		Subtitle:     "Latte & Mocha",
		GhosttyLight: "Catppuccin Latte",
		GhosttyDark:  "Catppuccin Mocha",
		Light: uiPaletteSpec{
			dark: false, bg: "#eff1f5", surface: "#e6e9ef", surfHover: "#dce0e8", surfPress: "#ccd0da",
			border: "#bcc0cc", text: "#4c4f69", textMuted: "#6c6f85", accent: "#8839ef",
			danger: "#d20f39", warning: "#df8e1d", success: "#40a02b",
			kw: "#8839ef", prop: "#1e66f5", str: "#40a02b", num: "#fe640b", comment: "#8c8fa1", typ: "#df8e1d", fn: "#1e66f5",
			added: "#40a02b", deleted: "#d20f39", modified: "#1e66f5",
		},
		Dark: uiPaletteSpec{
			dark: true, bg: "#1e1e2e", surface: "#181825", surfHover: "#313244", surfPress: "#45475a",
			border: "#313244", text: "#cdd6f4", textMuted: "#a6adc8", accent: "#cba6f7",
			danger: "#f38ba8", warning: "#f9e2af", success: "#a6e3a1",
			kw: "#cba6f7", prop: "#89b4fa", str: "#a6e3a1", num: "#fab387", comment: "#6c7086", typ: "#f9e2af", fn: "#89dceb",
			added: "#a6e3a1", deleted: "#f38ba8", modified: "#89b4fa",
		},
	},
	{
		ID:           "tokyonight",
		Name:         "Tokyo Night",
		Subtitle:     "Day & Night",
		GhosttyLight: "TokyoNight Day",
		GhosttyDark:  "TokyoNight Night",
		Light: uiPaletteSpec{
			dark: false, bg: "#e1e2e7", surface: "#d5d6db", surfHover: "#c8cacf", surfPress: "#b7b9c0",
			border: "#b4b5b9", text: "#343b58", textMuted: "#6172b0", accent: "#2e7de9",
			danger: "#f52a65", warning: "#8c6c3e", success: "#587539",
			kw: "#9854f1", prop: "#2e7de9", str: "#587539", num: "#b15c00", comment: "#848cb5", typ: "#007197", fn: "#2e7de9",
			added: "#387068", deleted: "#c47981", modified: "#2e7de9",
		},
		Dark: uiPaletteSpec{
			dark: true, bg: "#1a1b26", surface: "#16161e", surfHover: "#24283b", surfPress: "#2f3549",
			border: "#292e42", text: "#c0caf5", textMuted: "#7982a9", accent: "#7aa2f7",
			danger: "#f7768e", warning: "#e0af68", success: "#9ece6a",
			kw: "#bb9af7", prop: "#7aa2f7", str: "#9ece6a", num: "#ff9e64", comment: "#565f89", typ: "#2ac3de", fn: "#7dcfff",
			added: "#9ece6a", deleted: "#f7768e", modified: "#7aa2f7",
		},
	},
	{
		ID:           "nord",
		Name:         "Nord",
		Subtitle:     "Snow Storm & Polar Night",
		GhosttyLight: "Nord Light",
		GhosttyDark:  "Nord",
		Light: uiPaletteSpec{
			dark: false, bg: "#eceff4", surface: "#e5e9f0", surfHover: "#d8dee9", surfPress: "#cbd3e1",
			border: "#c4cddc", text: "#2e3440", textMuted: "#4c566a", accent: "#5e81ac",
			danger: "#bf616a", warning: "#d08770", success: "#6f9660",
			kw: "#5e81ac", prop: "#3f6d9b", str: "#6f9660", num: "#b48ead", comment: "#7b88a1", typ: "#5e81ac", fn: "#528999",
			added: "#6f9660", deleted: "#bf616a", modified: "#5e81ac",
		},
		Dark: uiPaletteSpec{
			dark: true, bg: "#2e3440", surface: "#272c36", surfHover: "#3b4252", surfPress: "#434c5e",
			border: "#434c5e", text: "#eceff4", textMuted: "#9aa5b8", accent: "#88c0d0",
			danger: "#bf616a", warning: "#ebcb8b", success: "#a3be8c",
			kw: "#81a1c1", prop: "#88c0d0", str: "#a3be8c", num: "#b48ead", comment: "#616e88", typ: "#8fbcbb", fn: "#88c0d0",
			added: "#a3be8c", deleted: "#bf616a", modified: "#81a1c1",
		},
	},
	{
		ID:           "rosepine",
		Name:         "Rosé Pine",
		Subtitle:     "Dawn & Main",
		GhosttyLight: "Rose Pine Dawn",
		GhosttyDark:  "Rose Pine",
		Light: uiPaletteSpec{
			dark: false, bg: "#faf4ed", surface: "#fffaf3", surfHover: "#f2e9e1", surfPress: "#dfdad9",
			border: "#dfdad9", text: "#575279", textMuted: "#797593", accent: "#907aa9",
			danger: "#b4637a", warning: "#ea9d34", success: "#286983",
			kw: "#286983", prop: "#56949f", str: "#ea9d34", num: "#907aa9", comment: "#9893a5", typ: "#d7827e", fn: "#b4637a",
			added: "#286983", deleted: "#b4637a", modified: "#907aa9",
		},
		Dark: uiPaletteSpec{
			dark: true, bg: "#191724", surface: "#1f1d2e", surfHover: "#26233a", surfPress: "#393552",
			border: "#26233a", text: "#e0def4", textMuted: "#908caa", accent: "#c4a7e7",
			danger: "#eb6f92", warning: "#f6c177", success: "#9ccfd8",
			kw: "#31748f", prop: "#9ccfd8", str: "#f6c177", num: "#c4a7e7", comment: "#6e6a86", typ: "#ebbcba", fn: "#eb6f92",
			added: "#9ccfd8", deleted: "#eb6f92", modified: "#c4a7e7",
		},
	},
	{
		ID:           "gruvbox",
		Name:         "Gruvbox",
		Subtitle:     "Warm Retro Light & Dark",
		GhosttyLight: "Gruvbox Light",
		GhosttyDark:  "Gruvbox Dark",
		Light: uiPaletteSpec{
			dark: false, bg: "#fbf1c7", surface: "#f2e5bc", surfHover: "#ebdbb2", surfPress: "#d5c4a1",
			border: "#d5c4a1", text: "#3c3836", textMuted: "#665c54", accent: "#af3a03",
			danger: "#9d0006", warning: "#b57614", success: "#79740e",
			kw: "#9d0006", prop: "#076678", str: "#79740e", num: "#8f3f71", comment: "#928374", typ: "#b57614", fn: "#427b58",
			added: "#79740e", deleted: "#9d0006", modified: "#076678",
		},
		Dark: uiPaletteSpec{
			dark: true, bg: "#282828", surface: "#1d2021", surfHover: "#3c3836", surfPress: "#504945",
			border: "#3c3836", text: "#ebdbb2", textMuted: "#a89984", accent: "#fe8019",
			danger: "#fb4934", warning: "#fabd2f", success: "#b8bb26",
			kw: "#fb4934", prop: "#83a598", str: "#b8bb26", num: "#d3869b", comment: "#928374", typ: "#fabd2f", fn: "#8ec07c",
			added: "#b8bb26", deleted: "#fb4934", modified: "#83a598",
		},
	},
	{
		ID:           "github",
		Name:         "GitHub",
		Subtitle:     "Primer Light & Dark",
		GhosttyLight: "GitHub Light Default",
		GhosttyDark:  "GitHub Dark Default",
		Light: uiPaletteSpec{
			dark: false, bg: "#ffffff", surface: "#f6f8fa", surfHover: "#eaeef2", surfPress: "#d0d7de",
			border: "#d0d7de", text: "#1f2328", textMuted: "#656d76", accent: "#0969da",
			danger: "#cf222e", warning: "#9a6700", success: "#1a7f37",
			kw: "#cf222e", prop: "#0550ae", str: "#0a3069", num: "#0550ae", comment: "#6e7781", typ: "#953800", fn: "#8250df",
			added: "#1a7f37", deleted: "#cf222e", modified: "#0969da",
		},
		Dark: uiPaletteSpec{
			dark: true, bg: "#0d1117", surface: "#161b22", surfHover: "#21262d", surfPress: "#30363d",
			border: "#30363d", text: "#e6edf3", textMuted: "#8b949e", accent: "#2f81f7",
			danger: "#f85149", warning: "#d29922", success: "#3fb950",
			kw: "#ff7b72", prop: "#79c0ff", str: "#a5d6ff", num: "#79c0ff", comment: "#8b949e", typ: "#ffa657", fn: "#d2a8ff",
			added: "#3fb950", deleted: "#f85149", modified: "#58a6ff",
		},
	},
	{
		ID:           "dracula",
		Name:         "Dracula",
		Subtitle:     "Alucard Light & Dracula Dark",
		GhosttyLight: "Atom One Light",
		GhosttyDark:  "Dracula",
		Light: uiPaletteSpec{
			dark: false, bg: "#fffbeb", surface: "#f5f1e1", surfHover: "#ebe5d0", surfPress: "#ded6bc",
			border: "#d6ceb5", text: "#1f1f1f", textMuted: "#6c664b", accent: "#644ac9",
			danger: "#cb3a2a", warning: "#a34d14", success: "#14710a",
			kw: "#a3144d", prop: "#036a96", str: "#14710a", num: "#644ac9", comment: "#6c664b", typ: "#a34d14", fn: "#644ac9",
			added: "#14710a", deleted: "#cb3a2a", modified: "#644ac9",
		},
		Dark: uiPaletteSpec{
			dark: true, bg: "#282a36", surface: "#21222c", surfHover: "#343746", surfPress: "#44475a",
			border: "#44475a", text: "#f8f8f2", textMuted: "#9ea9d0", accent: "#bd93f9",
			danger: "#ff5555", warning: "#ffb86c", success: "#50fa7b",
			kw: "#ff79c6", prop: "#8be9fd", str: "#f1fa8c", num: "#bd93f9", comment: "#6272a4", typ: "#ffb86c", fn: "#50fa7b",
			added: "#50fa7b", deleted: "#ff5555", modified: "#bd93f9",
		},
	},
	{
		ID:           "solarized",
		Name:         "Solarized",
		Subtitle:     "Precision Light & Dark",
		GhosttyLight: "Atom One Light",
		GhosttyDark:  "Solarized Dark Higher Contrast",
		Light: uiPaletteSpec{
			dark: false, bg: "#fdf6e3", surface: "#eee8d5", surfHover: "#e4ddc7", surfPress: "#d8d0b8",
			border: "#d5ccb0", text: "#455a61", textMuted: "#657b83", accent: "#268bd2",
			danger: "#dc322f", warning: "#b58900", success: "#859900",
			kw: "#859900", prop: "#268bd2", str: "#2aa198", num: "#d33682", comment: "#93a1a1", typ: "#b58900", fn: "#268bd2",
			added: "#859900", deleted: "#dc322f", modified: "#268bd2",
		},
		Dark: uiPaletteSpec{
			dark: true, bg: "#002b36", surface: "#073642", surfHover: "#0d4351", surfPress: "#155160",
			border: "#184d5b", text: "#eee8d5", textMuted: "#93a1a1", accent: "#2aa198",
			danger: "#dc322f", warning: "#b58900", success: "#859900",
			kw: "#859900", prop: "#268bd2", str: "#2aa198", num: "#d33682", comment: "#586e75", typ: "#b58900", fn: "#268bd2",
			added: "#859900", deleted: "#dc322f", modified: "#268bd2",
		},
	},
	{
		ID:           "onedark",
		Name:         "One Dark Pro",
		Subtitle:     "Atom One Light & Dark",
		GhosttyLight: "Atom One Light",
		GhosttyDark:  "Atom One Dark",
		Light: uiPaletteSpec{
			dark: false, bg: "#fafafa", surface: "#f0f0f1", surfHover: "#e5e5e6", surfPress: "#d7d7d9",
			border: "#d3d4d6", text: "#383a42", textMuted: "#696c77", accent: "#4078f2",
			danger: "#e45649", warning: "#c18401", success: "#50a14f",
			kw: "#a626a4", prop: "#4078f2", str: "#50a14f", num: "#986801", comment: "#a0a1a7", typ: "#c18401", fn: "#0184bc",
			added: "#50a14f", deleted: "#e45649", modified: "#4078f2",
		},
		Dark: uiPaletteSpec{
			dark: true, bg: "#282c34", surface: "#21252b", surfHover: "#2c313a", surfPress: "#353b45",
			border: "#3b4048", text: "#d7dae0", textMuted: "#8b929e", accent: "#61afef",
			danger: "#e06c75", warning: "#e5c07b", success: "#98c379",
			kw: "#c678dd", prop: "#61afef", str: "#98c379", num: "#d19a66", comment: "#5c6370", typ: "#e5c07b", fn: "#56b6c2",
			added: "#98c379", deleted: "#e06c75", modified: "#61afef",
		},
	},
}

func findThemePreset(id string) ThemePreset {
	for _, p := range themePresets {
		if p.ID == id {
			return p
		}
	}
	return themePresets[0]
}

func findAccentPreset(id string) AccentPreset {
	for _, a := range accentPresets {
		if a.ID == id {
			return a
		}
	}
	return accentPresets[0]
}

func densitySpacing(density int) float32 {
	switch density {
	case 0:
		return 3
	case 2:
		return 5
	default:
		return 4
	}
}

func buildUITheme(spec uiPaletteSpec, accentOverride s.Color, density int, prefs ui.Preferences) *ui.Theme {
	var base *ui.Theme
	if spec.dark {
		base = ui.DarkTheme()
	} else {
		base = ui.LightTheme()
	}
	t := *base
	t.Dark = spec.dark
	t.Background = s.Hex(spec.bg)
	t.Surface = s.Hex(spec.surface)
	t.SurfaceHover = s.Hex(spec.surfHover)
	t.SurfacePressed = s.Hex(spec.surfPress)
	t.Border = s.Hex(spec.border)
	t.Text = s.Hex(spec.text)
	t.TextMuted = s.Hex(spec.textMuted)
	t.Danger = s.Hex(spec.danger)
	t.Warning = s.Hex(spec.warning)
	t.Success = s.Hex(spec.success)
	t.Spacing = densitySpacing(density)

	acc := s.Hex(spec.accent)
	if accentOverride.IsSet() {
		acc = accentOverride
	}
	built := t.WithAccent(acc)
	// Honor OS accessibility preferences (HighContrast borders/muted text/focus ring
	// and TextScale font scaling) while preserving the user's chosen theme accent.
	a11yPrefs := prefs
	a11yPrefs.Accent = s.Color{}
	return built.WithPreferences(a11yPrefs)
}

func buildEditorTheme(uiTheme *ui.Theme, spec uiPaletteSpec) *editor.Theme {
	ct := editor.DefaultTheme(uiTheme)
	setTok := func(k editor.TokenKind, hex string) {
		if hex != "" {
			ct.Tokens[k].Color = s.Hex(hex)
		}
	}
	setTok(editor.TokenKeyword, spec.kw)
	setTok(editor.TokenOperator, spec.kw)
	setTok(editor.TokenProperty, spec.prop)
	setTok(editor.TokenAttribute, spec.prop)
	setTok(editor.TokenHeading, spec.prop)
	setTok(editor.TokenString, spec.str)
	setTok(editor.TokenRegexp, spec.str)
	setTok(editor.TokenTag, spec.str)
	setTok(editor.TokenNumber, spec.num)
	setTok(editor.TokenConstant, spec.num)
	setTok(editor.TokenComment, spec.comment)
	setTok(editor.TokenType, spec.typ)
	setTok(editor.TokenFunction, spec.fn)
	setTok(editor.TokenMeta, spec.fn)
	setTok(editor.TokenLink, spec.fn)
	setTok(editor.TokenCode, spec.str)
	if spec.added != "" {
		ct.Added = s.Hex(spec.added)
		ct.Tokens[editor.TokenInserted].Color = s.Hex(spec.added)
	}
	if spec.deleted != "" {
		ct.Deleted = s.Hex(spec.deleted)
		ct.Tokens[editor.TokenDeleted].Color = s.Hex(spec.deleted)
	}
	if spec.modified != "" {
		ct.Modified = s.Hex(spec.modified)
	}
	return ct
}

func buildTerminalTheme(ghosttyName string, uiTheme *ui.Theme) *terminal.Theme {
	if ghosttyName != "" {
		if th, err := terminal.GhosttyTheme(ghosttyName); err == nil && th != nil {
			// Blend terminal background cleanly with the window's editor background
			th.Background = uiTheme.Background
			return th
		}
	}
	var base *terminal.Theme
	if uiTheme.Dark {
		base = terminal.DarkTheme()
	} else {
		base = terminal.LightTheme()
	}
	cp := *base
	cp.Background = uiTheme.Background
	cp.Foreground = uiTheme.Text
	cp.Cursor = uiTheme.Accent
	return &cp
}

type resolvedThemeBundle struct {
	preset    ThemePreset
	lightUI   *ui.Theme
	darkUI    *ui.Theme
	lightEd   *editor.Theme
	darkEd    *editor.Theme
	lightTerm *terminal.Theme
	darkTerm  *terminal.Theme
}

func resolveThemeBundle(presetID, accentID string, density int) resolvedThemeBundle {
	return resolveThemeBundleWithPrefs(presetID, accentID, density, ui.Preferences{})
}

func resolveThemeBundleWithPrefs(presetID, accentID string, density int, prefs ui.Preferences) resolvedThemeBundle {
	p := findThemePreset(presetID)
	acc := findAccentPreset(accentID).Color
	lightUI := buildUITheme(p.Light, acc, density, prefs)
	darkUI := buildUITheme(p.Dark, acc, density, prefs)
	return resolvedThemeBundle{
		preset:    p,
		lightUI:   lightUI,
		darkUI:    darkUI,
		lightEd:   buildEditorTheme(lightUI, p.Light),
		darkEd:    buildEditorTheme(darkUI, p.Dark),
		lightTerm: buildTerminalTheme(p.GhosttyLight, lightUI),
		darkTerm:  buildTerminalTheme(p.GhosttyDark, darkUI),
	}
}

// windowBackgroundCSS returns a native CSS color / light-dark() expression for
// mygo.WindowOptions.BackgroundColor so the window matches the saved theme before frame 1.
func windowBackgroundCSS(presetID string, mode int) string {
	p := findThemePreset(presetID)
	switch mode {
	case 1:
		return p.Light.bg
	case 2:
		return p.Dark.bg
	default:
		return fmt.Sprintf("light-dark(%s, %s)", p.Light.bg, p.Dark.bg)
	}
}
