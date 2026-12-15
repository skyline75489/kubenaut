package app

import (
	"github.com/egoist/mygo"
)

func (a *App) postUI(fn func()) {
	if a.uiCtx != nil {
		a.uiCtx.Post(fn)
		return
	}
	mygo.RunOnMain(fn)
}

func (a *App) toast(msg string) {
	a.postUI(func() {
		if a.uiCtx != nil {
			a.uiCtx.Toast(msg)
		}
	})
}

func (a *App) askConfirm(title, message, actionLabel string, destructive bool, fn func()) {
	a.confirmData = &confirmState{
		Title:       title,
		Message:     message,
		ActionLabel: actionLabel,
		Destructive: destructive,
		OnConfirm:   fn,
	}
	a.confirmOpen.Set(true)
}
