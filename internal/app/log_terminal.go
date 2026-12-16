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

func (a *App) currentTerminalThemes() (*vtTheme, *vtTheme) {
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
	a.logs.termMu.Lock()
	term := a.logs.term
	conn := a.logs.termConn
	a.logs.term = nil
	a.logs.termConn = nil
	a.logs.termMu.Unlock()

	if conn != nil {
		// Best-effort cleanup of the log stream terminal.
		_ = conn.Close()
	}
	if term != nil {
		// Best-effort cleanup; the terminal instance is being discarded.
		_ = term.Close()
	}
	a.logs.termID.Set(0)
	a.logs.findStatus.Set(vtSearchStatus{})
}

// resetLogTerminal creates a fresh Ghostty terminal instance for Pod logs.
// Returns nil if libghostty-vt cannot be loaded (caller falls back to ui.Text).
func (a *App) resetLogTerminal() *vtTerminal {
	if err := vtLoad(); err != nil {
		a.postUI(func() { a.closeLogTerminal() })
		return nil
	}
	conn := newReadOnlyLogConn()
	termLight, termDark := a.currentTerminalThemes()
	var term *vtTerminal
	var err error
	term, err = vtNewLogTerminal(
		conn,
		termLight,
		termDark,
		podLogScrollbackBytes,
		float32(a.termFontSize.Peek()),
		func() {
			a.toast("Copied log selection")
		},
		func(mods ui.Modifiers, key ui.Key) bool {
			if mods == ui.Cmd && key == ui.KeyF && a.logs.findEl.Valid() {
				a.logs.findEl.Focus()
				return true
			}
			return false
		},
		func(st vtSearchStatus) {
			a.postUI(func() {
				if a.logs.currentTerm() == term {
					a.logs.findStatus.Set(st)
				}
			})
		},
	)
	if err != nil {
		// Best-effort cleanup when terminal initialization fails.
		_ = conn.Close()
		return nil
	}
	// Hide VT cursor so the log view looks like a clean read-only log viewer.
	term.Feed([]byte("\x1b[?25l"))

	a.logs.termMu.Lock()
	oldTerm := a.logs.term
	oldConn := a.logs.termConn
	a.logs.term = term
	a.logs.termConn = conn
	a.logs.termMu.Unlock()

	if oldConn != nil {
		// Best-effort cleanup after swapping in the new log terminal.
		_ = oldConn.Close()
	}
	if oldTerm != nil {
		// Best-effort cleanup after swapping in the new log terminal.
		_ = oldTerm.Close()
	}

	a.postUI(func() {
		if a.logs.currentTerm() != term {
			return
		}
		a.logs.termID.Update(func(v int) int { return v + 1 })
		if q := a.logs.find.Peek(); q != "" {
			term.Search(q)
		} else {
			a.logs.findStatus.Set(vtSearchStatus{})
		}
	})
	return term
}

func (a *App) clearPodLogs() {
	a.logs.text.Set("")
	if term := a.logs.currentTerm(); term != nil {
		term.ClearScrollback()
		term.ClearScreen()
		term.Feed([]byte("\x1b[H\x1b[?25l"))
		a.logs.findStatus.Set(vtSearchStatus{})
	}
}

func (a *App) getPodLogsText() string {
	if term := a.logs.currentTerm(); term != nil {
		return term.Text()
	}
	return a.logs.text.Peek()
}

func countFoldOccurrences(haystack, needle string) int {
	if needle == "" || haystack == "" {
		return 0
	}
	return strings.Count(strings.ToLower(haystack), strings.ToLower(needle))
}

func (a *App) searchPodLogs(query string) {
	term := a.logs.currentTerm()
	if term == nil {
		if query == "" {
			a.logs.findStatus.Set(vtSearchStatus{})
			return
		}
		total := countFoldOccurrences(a.logs.text.Peek(), query)
		if total == 0 {
			a.logs.findStatus.Set(vtSearchStatus{})
			return
		}
		prev := a.logs.findStatus.Peek()
		sel := prev.Selected
		if sel < 1 || sel > total {
			sel = 1
		}
		a.logs.findStatus.Set(vtSearchStatus{Selected: sel, Total: total})
		return
	}
	if query == "" {
		term.EndSearch()
		a.logs.findStatus.Set(vtSearchStatus{})
		return
	}
	term.Search(query)
}

func (a *App) searchPodLogsNext() {
	if term := a.logs.currentTerm(); term != nil {
		term.SearchNext()
		return
	}
	st := a.logs.findStatus.Peek()
	if st.Total <= 0 {
		return
	}
	st.Selected = (st.Selected % st.Total) + 1
	a.logs.findStatus.Set(st)
}

func (a *App) searchPodLogsPrev() {
	if term := a.logs.currentTerm(); term != nil {
		term.SearchPrevious()
		return
	}
	st := a.logs.findStatus.Peek()
	if st.Total <= 0 {
		return
	}
	st.Selected = ((st.Selected - 2 + st.Total) % st.Total) + 1
	a.logs.findStatus.Set(st)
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

	win := a.sysTray.window()

	fileName := defaultPodLogFilename(ins.Namespace, ins.Name, a.logs.container.Peek(), time.Now())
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
	a.safeGo("save-pod-logs", func() {
		if isMobileOS() {
			tmpFile, err := os.CreateTemp("", "kubenaut-log-*.log")
			if err != nil {
				a.postUI(func() {
					a.toast(a.tf("toast.saveLogsErr", err.Error()))
				})
				return
			}
			tmpPath := tmpFile.Name()
			defer os.Remove(tmpPath)
			if _, werr := tmpFile.WriteString(content); werr != nil {
				_ = tmpFile.Close()
				a.postUI(func() {
					a.toast(a.tf("toast.saveLogsErr", werr.Error()))
				})
				return
			}
			if cerr := tmpFile.Close(); cerr != nil {
				a.postUI(func() {
					a.toast(a.tf("toast.saveLogsErr", cerr.Error()))
				})
				return
			}
			saved, err := mygo.Dialog.SaveCopy(tmpPath, fileName)
			if err != nil {
				a.postUI(func() {
					a.toast(a.tf("toast.saveLogsErr", err.Error()))
				})
				return
			}
			if strings.TrimSpace(saved) == "" {
				return
			}
			a.postUI(func() {
				a.toast(a.tf("toast.savedLogs", fileName))
			})
			return
		}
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
	})
}
