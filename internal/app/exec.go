package app

import (
	"context"
	"sync"

	"github.com/egoist/mygo/plugins/terminal"
	"github.com/egoist/mygo/ui"
	"github.com/skyline75489/kubenaut/internal/kube"
)

type execState struct {
	mu        sync.Mutex
	term      *terminal.Terminal
	conn      *kube.PodExecConn
	sessionID *ui.Signal[int]
	shell     *ui.Signal[string]
	status    *ui.Signal[string]
	err       *ui.Signal[string]
}

func newExecState() execState {
	return execState{
		sessionID: ui.NewSignal(0),
		shell:     ui.NewSignal("Auto (bash/sh)"),
		status:    ui.NewSignal("Idle"),
		err:       ui.NewSignal(""),
	}
}

func (e *execState) currentTerm() *terminal.Terminal {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.term
}

func (a *App) stopPodExecSession() {
	a.exec.mu.Lock()
	term := a.exec.term
	conn := a.exec.conn
	a.exec.term = nil
	a.exec.conn = nil
	a.exec.mu.Unlock()

	if conn != nil {
		// Best-effort cleanup; the session is already being discarded.
		_ = conn.Close()
	}
	if term != nil {
		term.Close()
	}
	a.exec.sessionID.Set(0)
	a.exec.status.Set("Idle")
	a.exec.err.Set("")
}

func (a *App) findPodItem(snap *kube.ClusterSnapshot, ns, name string) (kube.PodItem, bool) {
	if snap == nil {
		return kube.PodItem{}, false
	}
	for _, p := range snap.Pods {
		if p.Namespace == ns && p.Name == name {
			return p, true
		}
	}
	return kube.PodItem{}, false
}

// inspectedPodShellReason returns an empty string when the inspected Pod is running
// (or not present in the cached snapshot), or a localized rejection message otherwise.
func (a *App) inspectedPodShellReason(ins *inspectorState, snap *kube.ClusterSnapshot) string {
	if ins == nil || ins.Kind != "Pod" {
		return ""
	}
	p, ok := a.findPodItem(snap, ins.Namespace, ins.Name)
	if !ok {
		return ""
	}
	if !p.CanExec() {
		st := p.Status
		if st == "" {
			st = "Unknown"
		}
		return a.tf("insp.shellPodNotRunning", st)
	}
	return ""
}

func (a *App) startPodExecSession() {
	a.stopPodExecSession()
	ins := a.inspector.Peek()
	if !ins.Open || ins.Kind != "Pod" {
		return
	}
	if reason := a.inspectedPodShellReason(ins, a.snapshot.Peek()); reason != "" {
		a.exec.status.Set(a.t("insp.shellUnavailable"))
		a.exec.err.Set(reason)
		a.toast(reason)
		return
	}
	if a.client == nil {
		a.exec.err.Set("No Kubernetes cluster connected.")
		a.exec.status.Set("Error")
		return
	}
	ns := ins.Namespace
	pod := ins.Name
	container := a.logs.container.Peek()
	shellProf := a.exec.shell.Peek()

	a.exec.err.Set("")
	a.exec.status.Set("Connecting...")

	a.safeGo("pod-exec", func() {
		if err := terminal.Load(); err != nil {
			a.postUI(func() {
				a.exec.status.Set("Error")
				a.exec.err.Set("Terminal initialization error: " + err.Error())
			})
			return
		}

		conn, err := kube.StartPodExec(context.Background(), a.client, ns, pod, container, shellProf, func(exitErr error) {
			a.postUI(func() {
				if exitErr != nil {
					a.exec.status.Set("Exited (" + exitErr.Error() + ")")
				} else {
					a.exec.status.Set("Disconnected")
				}
			})
		})
		if err != nil {
			a.postUI(func() {
				a.exec.status.Set("Error")
				a.exec.err.Set("Exec connection failed: " + err.Error())
			})
			return
		}

		bundle := resolveThemeBundle(a.themePreset.Peek(), a.accentColor.Peek(), a.uiDensity.Peek())
		termLight, termDark := bundle.lightTerm, bundle.darkTerm
		switch a.themeMode.Peek() {
		case 1:
			termDark = bundle.lightTerm
		case 2:
			termLight = bundle.darkTerm
		}
		term, err := terminal.New(terminal.Options{
			Conn:      conn,
			Theme:     termLight,
			DarkTheme: termDark,
			Font: terminal.Font{
				Family: "SF Mono, Menlo, Cascadia Mono, Consolas, JetBrains Mono, monospace",
				Size:   float32(a.termFontSize.Peek()),
			},
			Padding: terminal.Padding{X: 10, Y: 6},
			OnCopy: func(_ string, by terminal.CopySource) {
				if by != terminal.CopyProgram {
					a.toast("Copied terminal selection")
				}
			},
		})
		if err != nil {
			// Best-effort cleanup of the half-initialized exec connection.
			_ = conn.Close()
			a.postUI(func() {
				a.exec.status.Set("Error")
				a.exec.err.Set("Terminal init failed: " + err.Error())
			})
			return
		}

		a.postUI(func() {
			curIns := a.inspector.Peek()
			if !curIns.Open || curIns.Kind != "Pod" || curIns.Namespace != ns || curIns.Name != pod {
				term.Close()
				// Best-effort cleanup when the inspector moved on while connecting.
				_ = conn.Close()
				return
			}
			a.exec.mu.Lock()
			a.exec.term = term
			a.exec.conn = conn
			a.exec.mu.Unlock()
			a.exec.status.Set("Connected")
			a.exec.sessionID.Update(func(v int) int { return v + 1 })
		})
	})
}
