package app

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/terminal"
	"github.com/egoist/mygo/ui"
)

const podLogScrollbackBytes = 4 * 1024 * 1024 // 4 MB native Ghostty scrollback ring buffer

// readOnlyLogConn is a no-op io.ReadWriteCloser passed to terminal.New so the
// log viewer never spawns a local shell and silently discards user keystrokes.
type readOnlyLogConn struct {
	closed    chan struct{}
	closeOnce sync.Once
}

func newReadOnlyLogConn() *readOnlyLogConn {
	return &readOnlyLogConn{closed: make(chan struct{})}
}

func (c *readOnlyLogConn) Read(_ []byte) (int, error) {
	<-c.closed
	return 0, io.EOF
}

func (c *readOnlyLogConn) Write(p []byte) (int, error) {
	return len(p), nil
}

func (c *readOnlyLogConn) Close() error {
	c.closeOnce.Do(func() { close(c.closed) })
	return nil
}

// normalizeLogChunkForVT prepares raw Kubernetes container log bytes for Ghostty:
//   - Converts bare LF ('\n' not preceded by '\r') into CRLF ("\r\n") so lines
//     never staircase without a PTY's ONLCR layer.
//   - Strips destructive terminal control sequences from untrusted container logs
//     (alt-screen switch, clear screen/scrollback, full terminal reset, cursor show)
//     while preserving ANSI SGR colors/styles and OSC 8 hyperlinks.
func normalizeLogChunkForVT(chunk []byte, prevCR *bool) []byte {
	if len(chunk) == 0 {
		return nil
	}
	wasCR := false
	if prevCR != nil {
		wasCR = *prevCR
	}
	out := make([]byte, 0, len(chunk)+bytes.Count(chunk, []byte{'\n'}))
	for i := 0; i < len(chunk); {
		b := chunk[i]
		if b == 0x1b && i+1 < len(chunk) {
			next := chunk[i+1]
			// Strip ESC c (RIS full terminal reset)
			if next == 'c' {
				i += 2
				wasCR = false
				continue
			}
			// Inspect CSI sequences: ESC [ ... <final>
			if next == '[' {
				end := i + 2
				for end < len(chunk) && chunk[end] >= 0x20 && chunk[end] <= 0x3f {
					end++
				}
				if end < len(chunk) && chunk[end] >= 0x40 && chunk[end] <= 0x7e {
					final := chunk[end]
					params := chunk[i+2 : end]
					if isBlockedLogCSI(params, final) {
						i = end + 1
						wasCR = false
						continue
					}
				}
			}
		}
		if b == '\n' && !wasCR {
			out = append(out, '\r', '\n')
			wasCR = false
			i++
			continue
		}
		out = append(out, b)
		wasCR = b == '\r'
		i++
	}
	if prevCR != nil {
		*prevCR = wasCR
	}
	return out
}

func isBlockedLogCSI(params []byte, final byte) bool {
	switch final {
	case 'J':
		// Block ED2 / ED3 (clear entire screen / scrollback)
		return bytes.Equal(params, []byte("2")) || bytes.Equal(params, []byte("3"))
	case 'h', 'l':
		// Block alt-screen toggles and cursor-show from untrusted container output
		return bytes.Equal(params, []byte("?1049")) ||
			bytes.Equal(params, []byte("?1047")) ||
			bytes.Equal(params, []byte("?47")) ||
			(final == 'h' && bytes.Equal(params, []byte("?25")))
	}
	return false
}

func (a *App) currentTerminalThemes() (*terminal.Theme, *terminal.Theme) {
	bundle := resolveThemeBundle(a.themePreset.Peek(), a.accentColor.Peek(), a.uiDensity.Peek())
	termLight, termDark := bundle.lightTerm, bundle.darkTerm
	switch a.themeMode.Peek() {
	case 1:
		termDark = bundle.lightTerm
	case 2:
		termLight = bundle.darkTerm
	}
	return termLight, termDark
}

func (a *App) closeLogTerminal() {
	a.logTermMu.Lock()
	term := a.logTerm
	conn := a.logTermConn
	a.logTerm = nil
	a.logTermConn = nil
	a.logTermMu.Unlock()

	if conn != nil {
		_ = conn.Close()
	}
	if term != nil {
		_ = term.Close()
	}
	a.logTermID.Set(0)
	a.podLogFindStatus.Set(terminal.SearchStatus{})
}

// resetLogTerminal creates a fresh Ghostty terminal instance for Pod logs.
// Returns nil if libghostty-vt cannot be loaded (caller falls back to ui.Text).
func (a *App) resetLogTerminal() *terminal.Terminal {
	if err := terminal.Load(); err != nil {
		a.postUI(func() { a.closeLogTerminal() })
		return nil
	}
	conn := newReadOnlyLogConn()
	termLight, termDark := a.currentTerminalThemes()
	var term *terminal.Terminal
	var err error
	term, err = terminal.New(terminal.Options{
		Conn:             conn,
		Theme:            termLight,
		DarkTheme:        termDark,
		Scrollback:       podLogScrollbackBytes,
		NoClipboardWrite: true,
		ClipboardRead:    terminal.ClipboardDeny,
		CursorPainter:    func(*ui.Painter, terminal.CursorPaint) {},
		Font: terminal.Font{
			Family: "SF Mono, Menlo, Cascadia Mono, Consolas, JetBrains Mono, monospace",
			Size:   float32(a.termFontSize.Peek()),
		},
		Padding: terminal.Padding{X: 10, Y: 6},
		OnCopy: func(_ string, by terminal.CopySource) {
			if by != terminal.CopyProgram {
				a.toast("Copied log selection")
			}
		},
		OnKey: func(mods ui.Modifiers, key ui.Key) bool {
			if mods == ui.Cmd && key == ui.KeyF && a.podLogFindEl.Valid() {
				a.podLogFindEl.Focus()
				return true
			}
			return false
		},
		OnSearch: func(st terminal.SearchStatus) {
			a.postUI(func() {
				a.logTermMu.Lock()
				cur := a.logTerm
				a.logTermMu.Unlock()
				if cur == term {
					a.podLogFindStatus.Set(st)
				}
			})
		},
	})
	if err != nil {
		_ = conn.Close()
		return nil
	}
	// Hide VT cursor so the log view looks like a clean read-only log viewer.
	term.Feed([]byte("\x1b[?25l"))

	a.logTermMu.Lock()
	oldTerm := a.logTerm
	oldConn := a.logTermConn
	a.logTerm = term
	a.logTermConn = conn
	a.logTermMu.Unlock()

	if oldConn != nil {
		_ = oldConn.Close()
	}
	if oldTerm != nil {
		_ = oldTerm.Close()
	}

	a.postUI(func() {
		a.logTermMu.Lock()
		same := a.logTerm == term
		a.logTermMu.Unlock()
		if !same {
			return
		}
		a.logTermID.Update(func(v int) int { return v + 1 })
		if q := a.podLogFind.Peek(); q != "" {
			term.Search(q)
		} else {
			a.podLogFindStatus.Set(terminal.SearchStatus{})
		}
	})
	return term
}

func (a *App) clearPodLogs() {
	a.podLogs.Set("")
	a.logTermMu.Lock()
	term := a.logTerm
	a.logTermMu.Unlock()
	if term != nil {
		term.ClearScrollback()
		term.ClearScreen()
		term.Feed([]byte("\x1b[H\x1b[?25l"))
		a.podLogFindStatus.Set(terminal.SearchStatus{})
	}
}

func (a *App) getPodLogsText() string {
	a.logTermMu.Lock()
	term := a.logTerm
	a.logTermMu.Unlock()
	if term != nil {
		return term.Text()
	}
	return a.podLogs.Peek()
}

func (a *App) searchPodLogs(query string) {
	a.logTermMu.Lock()
	term := a.logTerm
	a.logTermMu.Unlock()
	if term == nil {
		return
	}
	if query == "" {
		term.EndSearch()
		a.podLogFindStatus.Set(terminal.SearchStatus{})
		return
	}
	term.Search(query)
}

func (a *App) searchPodLogsNext() {
	a.logTermMu.Lock()
	term := a.logTerm
	a.logTermMu.Unlock()
	if term != nil {
		term.SearchNext()
	}
}

func (a *App) searchPodLogsPrev() {
	a.logTermMu.Lock()
	term := a.logTerm
	a.logTermMu.Unlock()
	if term != nil {
		term.SearchPrevious()
	}
}

func defaultPodLogFilename(ns, pod, container string, now time.Time) string {
	parts := make([]string, 0, 4)
	if s := sanitizeFileHint(ns); s != "" {
		parts = append(parts, s)
	}
	if s := sanitizeFileHint(pod); s != "" {
		parts = append(parts, s)
	}
	if s := sanitizeFileHint(container); s != "" && s != sanitizeFileHint(pod) {
		parts = append(parts, s)
	}
	if len(parts) == 0 {
		parts = append(parts, "pod")
	}
	parts = append(parts, now.Format("20060102-150405"))
	return strings.Join(parts, "-") + ".log"
}

func writePodLogsFile(path, content string) error {
	if strings.TrimSpace(path) == "" {
		return fmt.Errorf("destination path is empty")
	}
	if dir := filepath.Dir(path); dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
	}
	return os.WriteFile(path, []byte(content), 0o644)
}

func (a *App) savePodLogsToFile() {
	ins := a.inspector.Peek()
	if ins.Kind != "Pod" || ins.Name == "" {
		return
	}
	content := a.getPodLogsText()
	if strings.TrimSpace(content) == "" {
		a.toast(a.t("toast.noLogsToSave"))
		return
	}

	a.trayMu.Lock()
	win := a.mainWin
	a.trayMu.Unlock()

	fileName := defaultPodLogFilename(ins.Namespace, ins.Name, a.podContainer.Peek(), time.Now())
	defaultPath := fileName
	if home, err := os.UserHomeDir(); err == nil {
		dl := filepath.Join(home, "Downloads")
		if info, serr := os.Stat(dl); serr == nil && info.IsDir() {
			defaultPath = filepath.Join(dl, fileName)
		} else {
			defaultPath = filepath.Join(home, fileName)
		}
	}

	title := a.t("insp.saveLogs")
	go func() {
		chosen, err := mygo.Dialog.Save(mygo.SaveDialogOptions{
			Parent:            win,
			Title:             title,
			DefaultPath:       defaultPath,
			CreateDirectories: true,
			Filters: []mygo.FileFilter{
				{Name: "Log Files", Extensions: []string{"log", "txt"}},
			},
		})
		if err != nil {
			a.postUI(func() {
				a.toast(a.tf("toast.saveLogsErr", err.Error()))
			})
			return
		}
		if strings.TrimSpace(chosen) == "" {
			return
		}
		if werr := writePodLogsFile(chosen, content); werr != nil {
			a.postUI(func() {
				a.toast(a.tf("toast.saveLogsErr", werr.Error()))
			})
			return
		}
		a.postUI(func() {
			a.toast(a.tf("toast.savedLogs", filepath.Base(chosen)))
		})
	}()
}
