package app

import (
	"context"
	"time"

	"github.com/skyline75489/kubenaut/internal/kube"

	"github.com/egoist/mygo/ui"
)

// copyText writes text to the clipboard and shows a brief toast.
func (a *App) copyText(text, label string) {
	if a.uiCtx != nil {
		a.uiCtx.WriteClipboard(text)
		a.uiCtx.Toast(a.tf("common.copied", label))
	}
}

// copyNameMenuItem adds a "Copy Name" context menu item for a resource,
// using the localized common.copyName label. Use this instead of repeating
// m.Item(a.t("common.copyName")).OnClick(...) at every call site.
func (a *App) copyNameMenuItem(m *ui.Menu, kind, name string) {
	m.Item(a.t("common.copyName")).OnClick(func() { a.copyText(name, kind) })
}

func (a *App) copyResourceYAML(apiVersion, kind, ns, name, rawJSON string) {
	if rawJSON != "" {
		a.copyText(kube.JSONToYAML(rawJSON, true), "YAML")
		return
	}
	if a.client == nil {
		return
	}
	cli := a.client
	gen := a.contextGen.Load()
	a.safeGo("copy-resource-yaml", func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		raw, err := cli.FetchResourceJSON(ctx, apiVersion, kind, ns, name)
		a.postUI(func() {
			if a.contextGen.Load() != gen {
				return
			}
			if err != nil {
				a.toast(err.Error())
				return
			}
			a.copyText(kube.JSONToYAML(raw, true), "YAML")
		})
	})
}

func (a *App) copyResourceJSON(apiVersion, kind, ns, name, rawJSON string) {
	if rawJSON != "" {
		a.copyText(kube.PrettyJSON(rawJSON), "JSON")
		return
	}
	if a.client == nil {
		return
	}
	cli := a.client
	gen := a.contextGen.Load()
	a.safeGo("copy-resource-json", func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		raw, err := cli.FetchResourceJSON(ctx, apiVersion, kind, ns, name)
		a.postUI(func() {
			if a.contextGen.Load() != gen {
				return
			}
			if err != nil {
				a.toast(err.Error())
				return
			}
			a.copyText(kube.PrettyJSON(raw), "JSON")
		})
	})
}

func (a *App) copyCRInstanceJSON(it kube.CRInstanceItem) {
	if it.RawJSON != "" {
		a.copyText(kube.PrettyJSON(it.RawJSON), "JSON")
		return
	}
	if a.client == nil {
		return
	}
	cli := a.client
	gen := a.contextGen.Load()
	a.safeGo("copy-cr-json", func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		raw, err := cli.FetchCRInstanceJSON(ctx, it)
		a.postUI(func() {
			if a.contextGen.Load() != gen {
				return
			}
			if err != nil {
				a.toast(err.Error())
				return
			}
			a.copyText(kube.PrettyJSON(raw), "JSON")
		})
	})
}

func (a *App) copyEventJSON(ev kube.EventItem) {
	if ev.RawJSON != "" {
		a.copyText(kube.PrettyJSON(ev.RawJSON), "Event JSON")
		return
	}
	evCopy := ev
	cli := a.client
	gen := a.contextGen.Load()
	a.safeGo("copy-event-json", func() {
		raw := ""
		if cli != nil && evCopy.Name != "" {
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			r, err := cli.FetchResourceJSON(ctx, "v1", "Event", evCopy.Namespace, evCopy.Name)
			cancel()
			if err == nil && r != "" {
				raw = r
			}
			// If the live fetch fails, fall back to the locally synthesized event
			// below so the user can still copy what the table showed.
		}
		if raw == "" {
			raw = kube.SynthesizeEventJSON(evCopy)
		}
		a.postUI(func() {
			if a.contextGen.Load() != gen {
				return
			}
			a.copyText(kube.PrettyJSON(raw), "Event JSON")
		})
	})
}

func (a *App) copyInspectorJSON() {
	ins := a.inspector.Peek()
	if !ins.Open || ins.Kind == "" || ins.Kind == "HelmRelease" {
		return
	}
	if ins.RawJSON != "" {
		a.copyText(kube.PrettyJSON(ins.RawJSON), "JSON")
		return
	}
	if ins.CRInstance != nil {
		a.copyCRInstanceJSON(*ins.CRInstance)
		return
	}
	if ins.Kind == "Event" && ins.FallbackEvent != nil {
		a.copyEventJSON(*ins.FallbackEvent)
		return
	}
	a.copyResourceJSON(ins.APIVersion, ins.Kind, ins.Namespace, ins.Name, ins.RawJSON)
}

func (a *App) copyEventYAML(ev kube.EventItem, clean bool) {
	if ev.RawJSON != "" {
		a.copyText(kube.JSONToYAML(ev.RawJSON, clean), "Event YAML")
		return
	}
	evCopy := ev
	cli := a.client
	gen := a.contextGen.Load()
	a.safeGo("copy-event-yaml", func() {
		raw := ""
		if cli != nil && evCopy.Name != "" {
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			r, err := cli.FetchResourceJSON(ctx, "", "Event", evCopy.Namespace, evCopy.Name)
			cancel()
			if err == nil {
				raw = r
			}
			// Fall back to the locally synthesized event when the live fetch fails.
		}
		if raw == "" {
			raw = kube.SynthesizeEventJSON(evCopy)
		}
		a.postUI(func() {
			if a.contextGen.Load() != gen {
				return
			}
			a.copyText(kube.JSONToYAML(raw, clean), "Event YAML")
		})
	})
}
