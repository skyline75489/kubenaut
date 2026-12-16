package app

import (
	"fmt"
	"runtime"
	"sync"
	"sync/atomic"

	"github.com/skyline75489/kubenaut/internal/brand"
	"github.com/skyline75489/kubenaut/internal/kube"

	"github.com/egoist/mygo"
)

type trayState struct {
	mu       sync.Mutex
	tray     *mygo.Tray
	mainWin  *mygo.Window
	attached atomic.Bool
	quitting atomic.Bool
}

func (t *trayState) window() *mygo.Window {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.mainWin
}

func (t *trayState) currentTray() *mygo.Tray {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.tray
}

// AttachTray creates a native OS system tray / menu-bar icon wired to the main window,
// showing cluster context status and quick access to active local TCP port-forwards.
func (a *App) AttachTray(win *mygo.Window) {
	if win == nil {
		return
	}
	isTemplate := runtime.GOOS == "darwin"
	iconSize := 64
	if isTemplate {
		iconSize = 36
	}
	iconBytes := TrayIconPNG(iconSize, isTemplate)

	a.sysTray.mu.Lock()
	a.sysTray.mainWin = win
	a.sysTray.mu.Unlock()

	tray, err := mygo.NewTray(mygo.TrayOptions{
		ID:             brand.TrayID,
		Icon:           iconBytes,
		IconIsTemplate: isTemplate,
		ToolTip:        a.trayTooltipText(),
		Menu:           a.buildTrayMenu(),
	})
	if err != nil {
		return
	}

	tray.OnClick(func() {
		a.BringWindowToFront()
	})

	a.sysTray.mu.Lock()
	a.sysTray.tray = tray
	a.sysTray.mu.Unlock()
	a.sysTray.attached.Store(true)
}

func (a *App) DestroyTray() {
	a.sysTray.attached.Store(false)
	a.sysTray.mu.Lock()
	tray := a.sysTray.tray
	a.sysTray.tray = nil
	a.sysTray.mu.Unlock()
	if tray != nil {
		tray.Destroy()
	}
}

func (a *App) MarkQuitting()  { a.sysTray.quitting.Store(true) }
func (a *App) ClearQuitting() { a.sysTray.quitting.Store(false) }

// ShouldHideOnClose reports whether closing the main window should hide it to the
// system tray instead of quitting the application (opt-in, defaults to false).
func (a *App) ShouldHideOnClose() bool {
	if a.sysTray.quitting.Load() {
		return false
	}
	return a.minimizeToTray.Peek() && a.sysTray.attached.Load()
}

func (a *App) BringWindowToFront() {
	a.bringWindowToFront()
}

func (a *App) bringWindowToFront() {
	if win := a.sysTray.window(); win != nil {
		win.Show()
		win.Restore()
		win.Focus()
	}
}

func (a *App) refreshTray() {
	tray := a.sysTray.currentTray()
	if tray == nil {
		return
	}
	tray.SetToolTip(a.trayTooltipText())
	tray.SetMenu(a.buildTrayMenu())
}

func (a *App) trayTooltipText() string {
	ctxName := a.t("tray.noContext")
	if a.client != nil {
		if c, _ := a.client.ActiveContext(); c != "" {
			ctxName = c
		}
	}
	activePFs := 0
	for _, pf := range *a.pf.items.Peek() {
		if pf.Status == "Active" {
			activePFs++
		}
	}
	if activePFs > 0 {
		return a.tf("tray.tipPF", brand.Name, ctxName, activePFs)
	}
	return fmt.Sprintf("%s · %s", brand.Name, ctxName)
}

func (a *App) buildTrayMenu() *mygo.Menu {
	ctxLabel := a.t("tray.ctxNone")
	activeCtx := ""
	if a.client != nil {
		if c, _ := a.client.ActiveContext(); c != "" {
			activeCtx = c
			ctxLabel = a.tf("tray.ctxPrefix", c)
		}
	}

	items := []*mygo.MenuItem{
		{Label: fmt.Sprintf("%s %s", brand.Name, brand.ShortVersion()), Disabled: true},
		{Label: ctxLabel, Disabled: true},
	}

	if ctxs := *a.contextsList.Peek(); len(ctxs) > 1 {
		sub := make([]*mygo.MenuItem, 0, len(ctxs))
		for _, cx := range ctxs {
			name := cx.Name
			sub = append(sub, &mygo.MenuItem{
				Label:    name,
				Subtitle: cx.Server,
				Type:     mygo.MenuItemRadio,
				Checked:  name == activeCtx,
				Click: func(*mygo.MenuItem, *mygo.Window) {
					a.postUI(func() { a.SwitchToContext(name) })
				},
			})
		}
		items = append(items, &mygo.MenuItem{
			Label:   a.t("tray.switchContext"),
			Submenu: sub,
		})
	}

	items = append(items,
		&mygo.MenuItem{Type: mygo.MenuItemSeparator},
		&mygo.MenuItem{
			Label: a.tf("tray.showWindow", brand.Name),
			Click: func(*mygo.MenuItem, *mygo.Window) {
				a.bringWindowToFront()
			},
		},
		&mygo.MenuItem{
			Label: a.t("tray.refresh"),
			Click: func(*mygo.MenuItem, *mygo.Window) {
				a.postUI(func() { a.Refresh() })
			},
		},
		&mygo.MenuItem{
			Label: a.t("tray.preferences"),
			Click: func(*mygo.MenuItem, *mygo.Window) {
				a.bringWindowToFront()
				a.postUI(func() { a.prefsOpen.Set(true) })
			},
		},
	)

	pfs := *a.pf.items.Peek()
	var active []kube.PortForwardItem
	for _, pf := range pfs {
		if pf.Status == "Active" && pf.LocalPort > 0 {
			active = append(active, pf)
		}
	}

	items = append(items, &mygo.MenuItem{Type: mygo.MenuItemSeparator})
	if len(active) == 0 {
		items = append(items, &mygo.MenuItem{
			Label:    a.t("tray.noPF"),
			Disabled: true,
		})
	} else {
		items = append(items, &mygo.MenuItem{
			Label:    a.tf("tray.activePF", len(active)),
			Disabled: true,
		})
		for _, pf := range active {
			target := pf
			items = append(items, &mygo.MenuItem{
				Label: a.tf("tray.openPF", target.LocalPort, target.Namespace, target.TargetName),
				Click: func(*mygo.MenuItem, *mygo.Window) {
					if u := target.LocalURL(); u != "" {
						if err := mygo.Shell.OpenExternal(u); err != nil {
							a.toast(a.tf("toast.openURLFailed", err.Error()))
						}
					}
				},
			})
		}
		items = append(items, &mygo.MenuItem{
			Label: a.t("tray.stopAllPF"),
			Click: func(*mygo.MenuItem, *mygo.Window) {
				a.pf.stopAll()
			},
		})
	}

	items = append(items,
		&mygo.MenuItem{Type: mygo.MenuItemSeparator},
		&mygo.MenuItem{
			Label: a.tf("tray.quit", brand.Name),
			Click: func(*mygo.MenuItem, *mygo.Window) {
				a.MarkQuitting()
				mygo.App.Quit()
			},
		},
	)

	return mygo.NewMenu(items)
}
