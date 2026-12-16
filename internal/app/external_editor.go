package app

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/skyline75489/kubenaut/internal/brand"
)

type extEditState struct {
	mu       sync.Mutex
	sess     *externalEditorSession
	open     *ui.Signal[bool]
	title    *ui.Signal[string]
	editor   *ui.Signal[string]
	file     *ui.Signal[string]
	modified *ui.Signal[bool]
	err      *ui.Signal[string]
}

func newExtEditState() extEditState {
	return extEditState{
		open:     ui.NewSignal(false),
		title:    ui.NewSignal(""),
		editor:   ui.NewSignal(""),
		file:     ui.NewSignal(""),
		modified: ui.NewSignal(false),
		err:      ui.NewSignal(""),
	}
}

// ExternalEditorOption describes an available YAML editor (built-in, auto-detected, or custom).
type ExternalEditorOption struct {
	ID       string
	Name     string
	Command  string
	Args     []string
	Detected bool
}

func (o ExternalEditorOption) DisplayLabel() string {
	if o.ID == "builtin" || o.ID == "custom" {
		return o.Name
	}
	return o.Name + " (Detected)"
}

type externalEditorSession struct {
	Title        string
	EditorName   string
	FilePath     string
	OriginalYAML string
	OnApply      func(edited string) error
	OnFallback   func(current string)
	CancelWatch  context.CancelFunc
}

func lookupFirstExecutable(pathNames []string, fallbackPaths []string) string {
	for _, name := range pathNames {
		if p, err := exec.LookPath(name); err == nil && p != "" {
			return p
		}
	}
	for _, p := range fallbackPaths {
		if p == "" {
			continue
		}
		if info, err := os.Stat(p); err == nil && !info.IsDir() {
			return p
		}
	}
	return ""
}

func existsDir(path string) bool {
	if path == "" {
		return false
	}
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}

// DetectExternalEditors discovers common code and text editors installed on the current OS.
func DetectExternalEditors() []ExternalEditorOption {
	opts := []ExternalEditorOption{
		{ID: "builtin", Name: "Built-in Editor", Detected: true},
	}

	addIfFound := func(id, name string, pathNames, fallbacks, args []string) {
		if bin := lookupFirstExecutable(pathNames, fallbacks); bin != "" {
			opts = append(opts, ExternalEditorOption{
				ID:       id,
				Name:     name,
				Command:  bin,
				Args:     args,
				Detected: true,
			})
		}
	}

	switch runtime.GOOS {
	case "windows":
		localApp := os.Getenv("LOCALAPPDATA")
		progFiles := os.Getenv("ProgramFiles")
		progFiles86 := os.Getenv("ProgramFiles(x86)")
		winDir := os.Getenv("WINDIR")
		if winDir == "" {
			winDir = `C:\Windows`
		}

		addIfFound("vscode", "Visual Studio Code",
			[]string{"code.cmd", "code"},
			[]string{
				filepath.Join(localApp, "Programs", "Microsoft VS Code", "bin", "code.cmd"),
				filepath.Join(progFiles, "Microsoft VS Code", "bin", "code.cmd"),
				filepath.Join(localApp, "Programs", "Microsoft VS Code", "Code.exe"),
				filepath.Join(progFiles, "Microsoft VS Code", "Code.exe"),
			},
			[]string{"--wait"},
		)
		addIfFound("vscode-insiders", "VS Code Insiders",
			[]string{"code-insiders.cmd", "code-insiders"},
			[]string{
				filepath.Join(localApp, "Programs", "Microsoft VS Code Insiders", "bin", "code-insiders.cmd"),
				filepath.Join(progFiles, "Microsoft VS Code Insiders", "bin", "code-insiders.cmd"),
			},
			[]string{"--wait"},
		)
		addIfFound("zed", "Zed",
			[]string{"zed.exe", "zed.cmd", "zed"},
			[]string{
				filepath.Join(localApp, "Programs", "Zed", "bin", "zed.exe"),
				filepath.Join(localApp, "Programs", "Zed", "Zed.exe"),
				filepath.Join(localApp, "Zed", "bin", "zed.exe"),
				filepath.Join(localApp, "Zed", "Zed.exe"),
			},
			[]string{"--wait"},
		)
		addIfFound("cursor", "Cursor",
			[]string{"cursor.cmd", "cursor"},
			[]string{
				filepath.Join(localApp, "Programs", "cursor", "resources", "app", "bin", "cursor.cmd"),
				filepath.Join(localApp, "Programs", "cursor", "Cursor.exe"),
			},
			[]string{"--wait"},
		)
		addIfFound("windsurf", "Windsurf",
			[]string{"windsurf.cmd", "windsurf"},
			[]string{
				filepath.Join(localApp, "Programs", "Windsurf", "bin", "windsurf.cmd"),
				filepath.Join(localApp, "Programs", "Windsurf", "Windsurf.exe"),
			},
			[]string{"--wait"},
		)
		addIfFound("sublime", "Sublime Text",
			[]string{"subl.exe", "subl"},
			[]string{
				filepath.Join(progFiles, "Sublime Text", "subl.exe"),
				filepath.Join(progFiles, "Sublime Text 3", "subl.exe"),
			},
			[]string{"--wait"},
		)
		addIfFound("notepad++", "Notepad++",
			[]string{"notepad++.exe", "notepad++"},
			[]string{
				filepath.Join(progFiles, "Notepad++", "notepad++.exe"),
				filepath.Join(progFiles86, "Notepad++", "notepad++.exe"),
			},
			[]string{"-multiInst", "-notabbar", "-nosession"},
		)
		addIfFound("notepad", "Notepad",
			[]string{"notepad.exe", "notepad"},
			[]string{filepath.Join(winDir, "System32", "notepad.exe")},
			nil,
		)

	case "darwin":
		home, _ := os.UserHomeDir()
		userApps := filepath.Join(home, "Applications")

		addIfFound("vscode", "Visual Studio Code",
			[]string{"code"},
			[]string{
				"/Applications/Visual Studio Code.app/Contents/Resources/app/bin/code",
				filepath.Join(userApps, "Visual Studio Code.app/Contents/Resources/app/bin/code"),
				"/opt/homebrew/bin/code",
				"/usr/local/bin/code",
			},
			[]string{"--wait"},
		)
		addIfFound("vscode-insiders", "VS Code Insiders",
			[]string{"code-insiders"},
			[]string{
				"/Applications/Visual Studio Code - Insiders.app/Contents/Resources/app/bin/code",
				"/opt/homebrew/bin/code-insiders",
				"/usr/local/bin/code-insiders",
			},
			[]string{"--wait"},
		)
		addIfFound("zed", "Zed",
			[]string{"zed"},
			[]string{
				"/Applications/Zed.app/Contents/MacOS/cli",
				filepath.Join(userApps, "Zed.app/Contents/MacOS/cli"),
				"/opt/homebrew/bin/zed",
				"/usr/local/bin/zed",
			},
			[]string{"--wait"},
		)
		addIfFound("cursor", "Cursor",
			[]string{"cursor"},
			[]string{
				"/Applications/Cursor.app/Contents/Resources/app/bin/cursor",
				filepath.Join(userApps, "Cursor.app/Contents/Resources/app/bin/cursor"),
				"/opt/homebrew/bin/cursor",
				"/usr/local/bin/cursor",
			},
			[]string{"--wait"},
		)
		addIfFound("windsurf", "Windsurf",
			[]string{"windsurf"},
			[]string{
				"/Applications/Windsurf.app/Contents/Resources/app/bin/windsurf",
				"/opt/homebrew/bin/windsurf",
				"/usr/local/bin/windsurf",
			},
			[]string{"--wait"},
		)
		addIfFound("sublime", "Sublime Text",
			[]string{"subl"},
			[]string{
				"/Applications/Sublime Text.app/Contents/SharedSupport/bin/subl",
				"/opt/homebrew/bin/subl",
				"/usr/local/bin/subl",
			},
			[]string{"--wait"},
		)
		if openBin := lookupFirstExecutable([]string{"open"}, []string{"/usr/bin/open"}); openBin != "" {
			if existsDir("/System/Applications/TextEdit.app") || existsDir("/Applications/TextEdit.app") {
				opts = append(opts, ExternalEditorOption{
					ID:       "textedit",
					Name:     "TextEdit",
					Command:  openBin,
					Args:     []string{"-W", "-e"},
					Detected: true,
				})
			}
		}

	default: // Linux & others
		addIfFound("vscode", "Visual Studio Code", []string{"code"}, nil, []string{"--wait"})
		addIfFound("vscode-insiders", "VS Code Insiders", []string{"code-insiders"}, nil, []string{"--wait"})
		addIfFound("zed", "Zed", []string{"zed", "zeditor"}, nil, []string{"--wait"})
		addIfFound("cursor", "Cursor", []string{"cursor"}, nil, []string{"--wait"})
		addIfFound("windsurf", "Windsurf", []string{"windsurf"}, nil, []string{"--wait"})
		addIfFound("sublime", "Sublime Text", []string{"subl"}, nil, []string{"--wait"})
		addIfFound("kate", "Kate", []string{"kate"}, nil, []string{"--block"})
		addIfFound("gedit", "GNOME Text Editor (gedit)", []string{"gedit"}, nil, []string{"--wait"})
		addIfFound("gnome-text-editor", "GNOME Text Editor", []string{"gnome-text-editor"}, nil, nil)
	}

	opts = append(opts, ExternalEditorOption{
		ID:       "custom",
		Name:     "Custom Command…",
		Detected: true,
	})
	return opts
}

// splitCommandArgs splits a command string into argv tokens while preserving
// quoted paths (including Windows backslashes like "C:\Program Files\ed.exe").
func splitCommandArgs(cmdline string) []string {
	var (
		args  []string
		cur   strings.Builder
		quote rune
		inTok bool
	)
	for _, r := range cmdline {
		switch {
		case quote != 0:
			if r == quote {
				quote = 0
			} else {
				cur.WriteRune(r)
			}
		case r == '"' || r == '\'':
			quote = r
			inTok = true
		case r == ' ' || r == '\t' || r == '\n' || r == '\r':
			if inTok {
				args = append(args, cur.String())
				cur.Reset()
				inTok = false
			}
		default:
			cur.WriteRune(r)
			inTok = true
		}
	}
	if inTok {
		args = append(args, cur.String())
	}
	return args
}

// BuildExternalEditorCommand resolves the executable and argument list for launching an editor on filePath.
func BuildExternalEditorCommand(opt ExternalEditorOption, customCmd, filePath string) (string, []string, error) {
	if opt.ID == "builtin" {
		return "", nil, fmt.Errorf("built-in editor selected")
	}
	if opt.ID == "custom" {
		parts := splitCommandArgs(strings.TrimSpace(customCmd))
		if len(parts) == 0 {
			return "", nil, fmt.Errorf("custom editor command is empty — configure it in Settings")
		}
		bin := parts[0]
		rawArgs := parts[1:]
		replaced := false
		args := make([]string, 0, len(rawArgs)+1)
		for _, a := range rawArgs {
			if strings.Contains(a, "{file}") {
				args = append(args, strings.ReplaceAll(a, "{file}", filePath))
				replaced = true
			} else {
				args = append(args, a)
			}
		}
		if !replaced {
			args = append(args, filePath)
		}
		return bin, args, nil
	}
	if opt.Command == "" {
		return "", nil, fmt.Errorf("editor %q is not installed or could not be found on this system", opt.Name)
	}
	args := make([]string, 0, len(opt.Args)+1)
	args = append(args, opt.Args...)
	args = append(args, filePath)
	return opt.Command, args, nil
}

func formatEditorPreview(opt ExternalEditorOption, customCmd string) string {
	switch opt.ID {
	case "builtin":
		return "Built-in syntax-highlighted YAML editor"
	case "custom":
		trimmed := strings.TrimSpace(customCmd)
		if trimmed == "" {
			return "Enter a command above (e.g. code --wait {file} or \"C:\\Path\\editor.exe\" --wait)"
		}
		if strings.Contains(trimmed, "{file}") {
			return trimmed
		}
		return trimmed + " {file}"
	default:
		if opt.Command == "" {
			return "Not currently detected on this machine (click Re-scan or choose another editor)"
		}
		cmd := opt.Command
		if strings.Contains(cmd, " ") {
			cmd = `"` + cmd + `"`
		}
		parts := append([]string{cmd}, opt.Args...)
		parts = append(parts, "{file}")
		return strings.Join(parts, " ")
	}
}

func extractResourceHintFromJSON(rawJSON string) (title, fileHint string) {
	var meta struct {
		Kind     string `json:"kind"`
		Metadata struct {
			Name      string `json:"name"`
			Namespace string `json:"namespace"`
		} `json:"metadata"`
	}
	if err := json.Unmarshal([]byte(rawJSON), &meta); err != nil {
		// The resource hint is cosmetic; fall back to the generic "Resource" title
		// when the caller supplied partial or non-JSON content.
		meta.Kind = ""
	}
	kind := meta.Kind
	if kind == "" {
		kind = "Resource"
	}
	name := meta.Metadata.Name
	ns := meta.Metadata.Namespace
	if ns != "" && name != "" {
		title = fmt.Sprintf("%s %s/%s", kind, ns, name)
		fileHint = fmt.Sprintf("%s-%s-%s", kind, ns, name)
	} else if name != "" {
		title = fmt.Sprintf("%s %s", kind, name)
		fileHint = fmt.Sprintf("%s-%s", kind, name)
	} else {
		title = "Kubernetes YAML"
		fileHint = "manifest"
	}
	return title, sanitizeFileHint(fileHint)
}

func sanitizeFileHint(s string) string {
	var sb strings.Builder
	for _, r := range s {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '-' || r == '_' || r == '.' {
			sb.WriteRune(r)
		} else {
			sb.WriteByte('-')
		}
	}
	out := strings.Trim(sb.String(), "-.")
	if out == "" {
		return "manifest"
	}
	if len(out) > 64 {
		out = out[:64]
	}
	return out
}

func normalizeLineEndings(s string) string {
	return strings.ReplaceAll(s, "\r\n", "\n")
}

func (a *App) findSelectedEditorOption(id string) ExternalEditorOption {
	for _, opt := range *a.detectedEditors.Peek() {
		if opt.ID == id {
			return opt
		}
	}
	if id == "" || id == "builtin" {
		return ExternalEditorOption{ID: "builtin", Name: "Built-in Editor", Detected: true}
	}
	if id == "custom" {
		return ExternalEditorOption{ID: "custom", Name: "Custom Command…", Detected: true}
	}
	return ExternalEditorOption{ID: id, Name: id, Detected: false}
}

func (a *App) firstDetectedExternalEditor() (ExternalEditorOption, bool) {
	sel := a.findSelectedEditorOption(a.externalEditor.Peek())
	if sel.ID != "builtin" && (sel.ID != "custom" || strings.TrimSpace(a.customEditorCmd.Peek()) != "") && sel.Detected {
		return sel, true
	}
	for _, opt := range *a.detectedEditors.Peek() {
		if opt.ID != "builtin" && opt.ID != "custom" && opt.Detected && opt.Command != "" {
			return opt, true
		}
	}
	if strings.TrimSpace(a.customEditorCmd.Peek()) != "" {
		return ExternalEditorOption{ID: "custom", Name: "Custom Command…", Detected: true}, true
	}
	return ExternalEditorOption{}, false
}

func (a *App) rescanExternalEditors() {
	list := DetectExternalEditors()
	a.detectedEditors.Set(&list)
	a.externalEditorLabel.Set(a.editorLabelForID(a.externalEditor.Peek()))
}

func (a *App) editorDisplayLabel(opt ExternalEditorOption) string {
	switch opt.ID {
	case "builtin":
		return a.t("ed.builtin")
	case "custom":
		return a.t("ed.custom")
	default:
		return opt.Name + a.t("ed.detectedSuffix")
	}
}

func (a *App) formatEditorPreviewLoc(opt ExternalEditorOption, customCmd string) string {
	switch opt.ID {
	case "builtin":
		return a.t("ed.previewBuiltin")
	case "custom":
		trimmed := strings.TrimSpace(customCmd)
		if trimmed == "" {
			return a.t("ed.previewCustomPh")
		}
		if strings.Contains(trimmed, "{file}") {
			return trimmed
		}
		return trimmed + " {file}"
	default:
		if opt.Command == "" {
			return a.t("ed.previewNotFound")
		}
		cmd := opt.Command
		if strings.Contains(cmd, " ") {
			cmd = `"` + cmd + `"`
		}
		parts := append([]string{cmd}, opt.Args...)
		parts = append(parts, "{file}")
		return strings.Join(parts, " ")
	}
}

func (a *App) editorLabelForID(id string) string {
	for _, opt := range *a.detectedEditors.Peek() {
		if opt.ID == id {
			return a.editorDisplayLabel(opt)
		}
	}
	if id == "" || id == "builtin" {
		return a.t("ed.builtin")
	}
	if id == "custom" {
		return a.t("ed.custom")
	}
	return id + a.t("ed.notFoundSuffix")
}

func (a *App) editorIDForLabel(label string) string {
	for _, opt := range *a.detectedEditors.Peek() {
		if a.editorDisplayLabel(opt) == label || opt.DisplayLabel() == label {
			return opt.ID
		}
	}
	if label == a.t("ed.custom") || label == "Custom Command…" {
		return "custom"
	}
	if suf := a.t("ed.notFoundSuffix"); strings.HasSuffix(label, suf) {
		return strings.TrimSuffix(label, suf)
	}
	if strings.HasSuffix(label, " (Not Found)") {
		return strings.TrimSuffix(label, " (Not Found)")
	}
	return "builtin"
}

func (a *App) editorSelectOptions() []string {
	eds := *a.detectedEditors.Get()
	opts := make([]string, 0, len(eds)+1)
	curID := a.externalEditor.Get()
	foundCur := false
	for _, opt := range eds {
		opts = append(opts, a.editorDisplayLabel(opt))
		if opt.ID == curID {
			foundCur = true
		}
	}
	if !foundCur && curID != "" && curID != "builtin" && curID != "custom" {
		opts = append(opts, curID+a.t("ed.notFoundSuffix"))
	}
	return opts
}

func (a *App) closeExternalEditSession() {
	a.extEdit.mu.Lock()
	sess := a.extEdit.sess
	a.extEdit.sess = nil
	a.extEdit.mu.Unlock()

	if sess != nil {
		if sess.CancelWatch != nil {
			sess.CancelWatch()
		}
		if sess.FilePath != "" {
			// Best-effort temp file cleanup; the edit session is already closing.
			_ = os.Remove(sess.FilePath)
		}
	}
	a.extEdit.open.Set(false)
	a.extEdit.modified.Set(false)
	a.extEdit.err.Set("")
}

// launchExternalEditor writes initialYAML to a temp .yaml file and opens it in opt.
// Blocking editors (--wait / -W) apply automatically on close; fast-returning GUI launchers
// (like Windows 11 tabbed Notepad) stay open in a file-watching session dialog until applied.
func (a *App) launchExternalEditor(
	opt ExternalEditorOption,
	title, fileHint, initialYAML string,
	onApply func(edited string) error,
	onFallback func(current string),
) {
	tmpFile, err := os.CreateTemp("", brand.TempFilePrefix+sanitizeFileHint(fileHint)+"-*.yaml")
	if err != nil {
		a.toast("Could not create temp file: " + err.Error())
		if onFallback != nil {
			onFallback(initialYAML)
		}
		return
	}
	filePath := tmpFile.Name()
	if _, err := tmpFile.WriteString(initialYAML); err != nil {
		// Best-effort cleanup on write failure.
		_ = tmpFile.Close()
		_ = os.Remove(filePath)
		a.toast("Could not write temp YAML: " + err.Error())
		if onFallback != nil {
			onFallback(initialYAML)
		}
		return
	}
	if err := tmpFile.Close(); err != nil {
		// Best-effort cleanup on close failure.
		_ = os.Remove(filePath)
		a.toast("Could not close temp YAML: " + err.Error())
		if onFallback != nil {
			onFallback(initialYAML)
		}
		return
	}

	bin, args, err := BuildExternalEditorCommand(opt, a.customEditorCmd.Peek(), filePath)
	if err != nil {
		// Best-effort removal of the temp file that will not be opened.
		_ = os.Remove(filePath)
		a.toast("External editor error: " + err.Error())
		if onFallback != nil {
			onFallback(initialYAML)
		}
		return
	}

	editorLabel := opt.Name
	if opt.ID == "custom" {
		editorLabel = filepath.Base(bin)
	}
	a.toast(a.tf("toast.openedInEditor", title, editorLabel))

	a.safeGo("external-editor-run", func() {
		cmd := exec.Command(bin, args...)
		configureExternalEditorCmd(cmd)

		startedAt := time.Now()
		runErr := cmd.Run()
		elapsed := time.Since(startedAt)

		if runErr != nil {
			// Best-effort temp cleanup; the editor process failure is the primary error.
			_ = os.Remove(filePath)
			a.toast(fmt.Sprintf("%s failed: %v", editorLabel, runErr))
			if onFallback != nil {
				a.postUI(func() { onFallback(initialYAML) })
			}
			return
		}

		updatedBytes, readErr := os.ReadFile(filePath)
		if readErr != nil {
			// Best-effort temp cleanup after the primary read error.
			_ = os.Remove(filePath)
			a.toast("Could not read edited YAML: " + readErr.Error())
			return
		}
		updatedYAML := string(updatedBytes)
		changed := normalizeLineEndings(updatedYAML) != normalizeLineEndings(initialYAML)

		// Single-instance GUI launchers (e.g. Windows 11 tabbed Notepad) often return
		// immediately while the file remains open in the editor. Keep the file alive
		// and watch it for saves instead of deleting it prematurely.
		if !changed && elapsed < 1500*time.Millisecond {
			a.postUI(func() {
				a.openExternalEditSessionDialog(title, editorLabel, filePath, initialYAML, onApply, onFallback)
			})
			return
		}

		// Best-effort temp cleanup; the edited contents are already in memory.
		_ = os.Remove(filePath)
		if !changed {
			a.toast(a.tf("toast.noEditorChanges", editorLabel))
			return
		}

		if err := onApply(updatedYAML); err != nil {
			a.toast("Apply failed: " + err.Error())
			if onFallback != nil {
				a.postUI(func() {
					onFallback(updatedYAML)
					a.dialogs.yamlEdit.err.Set(err.Error())
				})
			}
			return
		}
	})
}

func (a *App) openExternalEditSessionDialog(
	title, editorName, filePath, originalYAML string,
	onApply func(edited string) error,
	onFallback func(current string),
) {
	a.closeExternalEditSession()

	watchCtx, cancel := context.WithCancel(context.Background())
	sess := &externalEditorSession{
		Title:        title,
		EditorName:   editorName,
		FilePath:     filePath,
		OriginalYAML: originalYAML,
		OnApply:      onApply,
		OnFallback:   onFallback,
		CancelWatch:  cancel,
	}

	a.extEdit.mu.Lock()
	a.extEdit.sess = sess
	a.extEdit.mu.Unlock()

	a.extEdit.title.Set(title)
	a.extEdit.editor.Set(editorName)
	a.extEdit.file.Set(filePath)
	a.extEdit.modified.Set(false)
	a.extEdit.err.Set("")
	a.extEdit.open.Set(true)

	// Poll the temp file for saves so the dialog lights up as soon as the user hits Ctrl+S.
	a.safeGo("external-editor-watch", func() {
		ticker := time.NewTicker(400 * time.Millisecond)
		defer ticker.Stop()
		lastMod := false
		for {
			select {
			case <-watchCtx.Done():
				return
			case <-ticker.C:
				data, err := os.ReadFile(filePath)
				if err != nil {
					// Editors commonly replace files atomically, leaving a brief
					// gap where the path does not exist; just keep polling.
					continue
				}
				mod := normalizeLineEndings(string(data)) != normalizeLineEndings(originalYAML)
				if mod != lastMod {
					lastMod = mod
					a.postUI(func() {
						a.extEdit.mu.Lock()
						stillSame := a.extEdit.sess == sess
						a.extEdit.mu.Unlock()
						if stillSame {
							a.extEdit.modified.Set(mod)
						}
					})
				}
			}
		}
	})
}
