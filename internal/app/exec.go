package app

import (
	"context"

	"github.com/egoist/mygo/plugins/terminal"
	"github.com/skyline75489/kubenaut/internal/kube"
)

func (a *App) stopPodExecSession() {
	a.execMu.Lock()
	term := a.execTerm
	conn := a.execConn
	a.execTerm = nil
	a.execConn = nil
	a.execMu.Unlock()

	if conn != nil {
		_ = conn.Close()
	}
	if term != nil {
		term.Close()
	}
	a.execSessionID.Set(0)
	a.execStatus.Set("Idle")
	a.execErr.Set("")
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
		a.execStatus.Set(a.t("insp.shellUnavailable"))
		a.execErr.Set(reason)
		a.toast(reason)
		return
	}
	if a.client == nil {
		a.execErr.Set("No Kubernetes cluster connected.")
		a.execStatus.Set("Error")
		return
	}
	ns := ins.Namespace
	pod := ins.Name
	container := a.podContainer.Peek()
	shellProf := a.execShell.Peek()

	a.execErr.Set("")
	a.execStatus.Set("Connecting...")

	go func() {
		if err := terminal.Load(); err != nil {
			a.postUI(func() {
				a.execStatus.Set("Error")
				a.execErr.Set("Terminal initialization error: " + err.Error())
			})
			return
		}

		conn, err := kube.StartPodExec(context.Background(), a.client, ns, pod, container, shellProf, func(exitErr error) {
			a.postUI(func() {
				if exitErr != nil {
					a.execStatus.Set("Exited (" + exitErr.Error() + ")")
				} else {
					a.execStatus.Set("Disconnected")
				}
			})
		})
		if err != nil {
			a.postUI(func() {
				a.execStatus.Set("Error")
				a.execErr.Set("Exec connection failed: " + err.Error())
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
			_ = conn.Close()
			a.postUI(func() {
				a.execStatus.Set("Error")
				a.execErr.Set("Terminal init failed: " + err.Error())
			})
			return
		}

		a.postUI(func() {
			curIns := a.inspector.Peek()
			if !curIns.Open || curIns.Kind != "Pod" || curIns.Namespace != ns || curIns.Name != pod {
				term.Close()
				_ = conn.Close()
				return
			}
			a.execMu.Lock()
			a.execTerm = term
			a.execConn = conn
			a.execMu.Unlock()
			a.execStatus.Set("Connected")
			a.execSessionID.Update(func(v int) int { return v + 1 })
		})
	}()
}
