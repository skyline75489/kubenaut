//go:build (!android && !ios) || (android && (amd64 || arm64)) || (ios && arm64)

package app

import (
	"io"

	"github.com/egoist/mygo/plugins/terminal"
	"github.com/egoist/mygo/ui"
)

type (
	vtTerminal     = terminal.Terminal
	vtTheme        = terminal.Theme
	vtSearchStatus = terminal.SearchStatus
)

func vtLoad() error {
	return terminal.Load()
}

func vtView(term *vtTerminal) ui.Element {
	return terminal.View(term)
}

func vtApplyAppearance(term *vtTerminal, light, dark *vtTheme, family string, size float32) {
	if term == nil {
		return
	}
	term.SetTheme(light, dark)
	term.SetFont(terminal.Font{
		Family: family,
		Size:   size,
	})
}

func vtNewExecTerminal(conn io.ReadWriteCloser, light, dark *vtTheme, fontSize float32, onUserCopy func()) (*vtTerminal, error) {
	return terminal.New(terminal.Options{
		Conn:      conn,
		Theme:     light,
		DarkTheme: dark,
		Font: terminal.Font{
			Family: "SF Mono, Menlo, Cascadia Mono, Consolas, JetBrains Mono, monospace",
			Size:   fontSize,
		},
		Padding: terminal.Padding{X: 10, Y: 6},
		OnCopy: func(_ string, by terminal.CopySource) {
			if by != terminal.CopyProgram && onUserCopy != nil {
				onUserCopy()
			}
		},
	})
}

func vtNewLogTerminal(
	conn io.ReadWriteCloser,
	light, dark *vtTheme,
	scrollback int,
	fontSize float32,
	onUserCopy func(),
	onKey func(ui.Modifiers, ui.Key) bool,
	onSearch func(vtSearchStatus),
) (*vtTerminal, error) {
	return terminal.New(terminal.Options{
		Conn:             conn,
		Theme:            light,
		DarkTheme:        dark,
		Scrollback:       scrollback,
		NoClipboardWrite: true,
		ClipboardRead:    terminal.ClipboardDeny,
		CursorPainter:    func(*ui.Painter, terminal.CursorPaint) {},
		Font: terminal.Font{
			Family: "SF Mono, Menlo, Cascadia Mono, Consolas, JetBrains Mono, monospace",
			Size:   fontSize,
		},
		Padding: terminal.Padding{X: 10, Y: 6},
		OnCopy: func(_ string, by terminal.CopySource) {
			if by != terminal.CopyProgram && onUserCopy != nil {
				onUserCopy()
			}
		},
		OnKey:    onKey,
		OnSearch: onSearch,
	})
}

func buildTerminalTheme(ghosttyName string, uiTheme *ui.Theme) *vtTheme {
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
