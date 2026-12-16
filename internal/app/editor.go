package app

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui/editor"
)

var (
	codeEditorFont = editor.Font{
		Family: "SF Mono, Menlo, Cascadia Mono, Consolas, JetBrains Mono, monospace",
		Size:   12.5,
	}

	langYAML = editor.LanguageFor("manifest.yaml")

	stEditorBox = s.Of(
		s.Width(s.Fill),
		s.Radius(6),
		s.BorderWidth(1),
		s.BorderColor(s.Palette.Border),
	)
)

func newReadOnlyCodeEditor(lang *editor.Language, softWrap bool) *editor.State {
	buf := editor.NewBuffer("")
	buf.SetLanguage(lang)
	return &editor.State{
		Buffer:          buf,
		Font:            codeEditorFont,
		LineHeight:      1.45,
		TabSize:         2,
		Indent:          editor.IndentSpaces,
		SoftWrap:        softWrap,
		GutterDigits:    3,
		ReadOnly:        true,
		NoScrollPastEnd: true,
	}
}

func newWritableYAMLEditor(placeholder string) *editor.State {
	buf := editor.NewBuffer("")
	buf.SetLanguage(langYAML)
	return &editor.State{
		Buffer:          buf,
		Font:            codeEditorFont,
		LineHeight:      1.45,
		TabSize:         2,
		Indent:          editor.IndentSpaces,
		GutterDigits:    3,
		NoScrollPastEnd: true,
		Placeholder:     placeholder,
	}
}

func newYAMLDiffState() *editor.DiffState {
	oldBuf := editor.NewBuffer("")
	oldBuf.SetLanguage(langYAML)
	newBuf := editor.NewBuffer("")
	newBuf.SetLanguage(langYAML)
	return &editor.DiffState{
		Old:          oldBuf,
		New:          newBuf,
		Layout:       editor.DiffSplit,
		Inline:       editor.DiffInlineWordAlt,
		Indicators:   editor.DiffBars,
		ContextLines: 3,
		Font:         codeEditorFont,
		LineHeight:   1.45,
		TabSize:      2,
	}
}

// syncEditorBuffer updates a read-only editor's language, text, and soft-wrap
// without disturbing scroll or selection when the content is unchanged.
func syncEditorBuffer(st *editor.State, text string, lang *editor.Language, softWrap bool) {
	changed := false
	if st.Buffer == nil {
		st.Buffer = editor.NewBuffer("")
		changed = true
	}
	if st.Buffer.Language() != lang {
		st.Buffer.SetLanguage(lang)
		changed = true
	}
	if st.Buffer.String() != text {
		st.Buffer.Reset(text)
		changed = true
	}
	if st.SoftWrap != softWrap {
		st.SoftWrap = softWrap
		changed = true
	}
	if changed {
		st.Refresh()
	}
}

// syncDiffBuffers updates a DiffState's Old and New YAML buffers and options.
func syncDiffBuffers(d *editor.DiffState, oldText, newText string, lang *editor.Language, expandUnchanged, wrap bool) {
	changed := false
	if d.Old == nil {
		d.Old = editor.NewBuffer("")
		changed = true
	}
	if d.New == nil {
		d.New = editor.NewBuffer("")
		changed = true
	}
	if d.Old.Language() != lang {
		d.Old.SetLanguage(lang)
		changed = true
	}
	if d.New.Language() != lang {
		d.New.SetLanguage(lang)
		changed = true
	}
	if d.Old.String() != oldText {
		d.Old.Reset(oldText)
		changed = true
	}
	if d.New.String() != newText {
		d.New.Reset(newText)
		changed = true
	}
	// When old and new are identical, expand unchanged lines so the viewer shows
	// the document instead of collapsing everything behind a single fold bar.
	effectiveExpand := expandUnchanged || oldText == newText
	if d.ExpandUnchanged != effectiveExpand {
		d.ExpandUnchanged = effectiveExpand
		changed = true
	}
	if d.Wrap != wrap {
		d.Wrap = wrap
		changed = true
	}
	if changed {
		d.Refresh()
	}
}

func formatEditorStatus(st *editor.State, langLabel string) string {
	// Reactive dependency: reading Version subscribes the caller to editor changes.
	_ = st.Version()
	pos := st.CursorPos()
	lines := st.Buffer.LineCount()
	return fmt.Sprintf("Ln %d, Col %d · %d lines · %s", pos.Line+1, pos.Col+1, lines, langLabel)
}

// clearEditorBuffer releases retained text, syntax tokens, and undo state when an
// editor panel or modal is closed.
func clearEditorBuffer(st *editor.State, keepLang *editor.Language) {
	if st == nil || st.Buffer == nil {
		return
	}
	if st.Buffer.String() == "" && st.Buffer.Language() == keepLang {
		return
	}
	st.Buffer.SetLanguage(keepLang)
	st.Buffer.Reset("")
	st.ScrollTo(0)
	st.Refresh()
}

// clearDiffBuffers releases retained Old/New diff documents and computed diff hunks.
func clearDiffBuffers(d *editor.DiffState) {
	if d == nil {
		return
	}
	changed := false
	if d.Old != nil && (d.Old.String() != "" || d.Old.Language() != nil) {
		d.Old.SetLanguage(nil)
		d.Old.Reset("")
		changed = true
	}
	if d.New != nil && (d.New.String() != "" || d.New.Language() != nil) {
		d.New.SetLanguage(nil)
		d.New.Reset("")
		changed = true
	}
	if changed {
		d.Refresh()
	}
}

// detectDataLanguage resolves a syntax-highlighting language and concise display badge
// (e.g. "JSON", "YAML", "TOML", "Shell") for a ConfigMap/Secret data key based on its
// file extension, falling back to lightweight JSON content sniffing when extensionless.
func detectDataLanguage(key, value string) (*editor.Language, string) {
	ext := strings.ToLower(filepath.Ext(strings.TrimSpace(key)))
	switch ext {
	case ".json", ".jsonc":
		if l := editor.LanguageFor("data.json"); l != nil {
			return l, "JSON"
		}
	case ".yaml", ".yml":
		if langYAML != nil {
			return langYAML, "YAML"
		}
	case ".toml":
		if l := editor.LanguageFor("data.toml"); l != nil {
			return l, "TOML"
		}
	case ".xml", ".svg":
		if l := editor.LanguageFor("data.xml"); l != nil {
			return l, "XML"
		}
	case ".html", ".htm":
		if l := editor.LanguageFor("data.html"); l != nil {
			return l, "HTML"
		}
	case ".css":
		if l := editor.LanguageFor("data.css"); l != nil {
			return l, "CSS"
		}
	case ".sh", ".bash", ".zsh":
		if l := editor.LanguageFor("data.sh"); l != nil {
			return l, "Shell"
		}
	case ".py":
		if l := editor.LanguageFor("data.py"); l != nil {
			return l, "Python"
		}
	case ".js", ".mjs", ".cjs":
		if l := editor.LanguageFor("data.js"); l != nil {
			return l, "JavaScript"
		}
	case ".ts", ".mts":
		if l := editor.LanguageFor("data.ts"); l != nil {
			return l, "TypeScript"
		}
	case ".go":
		if l := editor.LanguageFor("data.go"); l != nil {
			return l, "Go"
		}
	case ".sql":
		if l := editor.LanguageFor("data.sql"); l != nil {
			return l, "SQL"
		}
	case ".md", ".markdown":
		if l := editor.LanguageFor("data.md"); l != nil {
			return l, "Markdown"
		}
	case ".ini", ".conf", ".cfg", ".properties", ".env":
		if l := editor.LanguageFor(key); l != nil {
			return l, strings.ToUpper(strings.TrimPrefix(ext, "."))
		}
		if l := editor.LanguageFor("data.ini"); l != nil {
			return l, "INI"
		}
	}

	if l := editor.LanguageFor(key); l != nil {
		label := strings.ToUpper(strings.TrimPrefix(ext, "."))
		return l, label
	}

	// Lightweight JSON content sniff for extensionless keys (e.g. "config").
	trimmed := strings.TrimSpace(value)
	if len(trimmed) >= 2 && (trimmed[0] == '{' || trimmed[0] == '[') && json.Valid([]byte(trimmed)) {
		if l := editor.LanguageFor("data.json"); l != nil {
			return l, "JSON"
		}
	}
	return nil, ""
}

func formatByteSize(n int) string {
	switch {
	case n < 1024:
		return fmt.Sprintf("%d B", n)
	case n < 1024*1024:
		return fmt.Sprintf("%.1f KB", float64(n)/1024)
	default:
		return fmt.Sprintf("%.1f MB", float64(n)/(1024*1024))
	}
}
