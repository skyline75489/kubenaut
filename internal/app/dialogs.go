package app

import (
	"context"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/skyline75489/kubenaut/internal/helm"
	"github.com/skyline75489/kubenaut/internal/kube"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

type confirmState struct {
	Title         string
	Message       string
	ActionLabel   string
	Destructive   bool
	RequireText   string
	ContextName   string
	ContextServer string
	Protected     bool
	OnConfirm     func()
}

type confirmDialogState struct {
	open  *ui.Signal[bool]
	data  *confirmState
	input *ui.Signal[string]
}

type scaleDialogState struct {
	open      *ui.Signal[bool]
	kind      *ui.Signal[string]
	ns        *ui.Signal[string]
	name      *ui.Signal[string]
	replicas  *ui.Signal[float64]
	ctxName   string
	ctxServer string
}

type yamlEditDialogState struct {
	open      *ui.Signal[bool]
	wrap      *ui.Signal[bool]
	err       *ui.Signal[string]
	editor    *editor.State
	ctxName   string
	ctxServer string
}

type kcPasteDialogState struct {
	open   *ui.Signal[bool]
	name   *ui.Signal[string]
	err    *ui.Signal[string]
	editor *editor.State
}

type helmModalDialogState struct {
	open         *ui.Signal[bool]
	isUpgrade    *ui.Signal[bool]
	name         *ui.Signal[string]
	ns           *ui.Signal[string]
	chart        *ui.Signal[string]
	repoURL      *ui.Signal[string]
	version      *ui.Signal[string]
	createNS     *ui.Signal[bool]
	reuseVals    *ui.Signal[bool]
	resetVals    *ui.Signal[bool]
	wrap         *ui.Signal[bool]
	err          *ui.Signal[string]
	valuesEditor *editor.State
	ctxName      string
	ctxServer    string
}

type dialogStates struct {
	confirm   confirmDialogState
	scale     scaleDialogState
	yamlEdit  yamlEditDialogState
	kcPaste   kcPasteDialogState
	helmModal helmModalDialogState
}

func newDialogStates() dialogStates {
	return dialogStates{
		confirm: confirmDialogState{
			open:  ui.NewSignal(false),
			data:  &confirmState{Title: "Confirm", ActionLabel: "Confirm"},
			input: ui.NewSignal[string](""),
		},
		scale: scaleDialogState{
			open:     ui.NewSignal(false),
			kind:     ui.NewSignal("Deployment"),
			ns:       ui.NewSignal(""),
			name:     ui.NewSignal(""),
			replicas: ui.NewSignal[float64](1),
		},
		yamlEdit: yamlEditDialogState{
			open:   ui.NewSignal(false),
			wrap:   ui.NewSignal(false),
			err:    ui.NewSignal(""),
			editor: newWritableYAMLEditor("# Paste or edit a Kubernetes resource manifest (YAML)..."),
		},
		kcPaste: kcPasteDialogState{
			open:   ui.NewSignal(false),
			name:   ui.NewSignal("imported-cluster"),
			err:    ui.NewSignal(""),
			editor: newWritableYAMLEditor("# Paste kubeconfig YAML here..."),
		},
		helmModal: helmModalDialogState{
			open:         ui.NewSignal(false),
			isUpgrade:    ui.NewSignal(false),
			name:         ui.NewSignal(""),
			ns:           ui.NewSignal("default"),
			chart:        ui.NewSignal(""),
			repoURL:      ui.NewSignal(""),
			version:      ui.NewSignal(""),
			createNS:     ui.NewSignal(true),
			reuseVals:    ui.NewSignal(false),
			resetVals:    ui.NewSignal(false),
			wrap:         ui.NewSignal(false),
			err:          ui.NewSignal(""),
			valuesEditor: newWritableYAMLEditor("# Custom values.yaml overrides"),
		},
	}
}

func suggestLocalPort(remote int) int {
	if remote <= 0 {
		return 8080
	}
	if remote < 1024 {
		switch remote {
		case 80:
			return 8080
		case 443:
			return 8443
		default:
			return remote + 10000
		}
	}
	return remote
}

func (a *App) openInstallChartModal(prefillChart, prefillVersion, prefillRepoURL string) {
	if a.client == nil {
		return
	}
	if a.blockIfReadOnly(a.t("menu.installChartRef")) {
		return
	}
	ns := a.namespace.Peek()
	if isAllNamespaces(ns) {
		ns = "default"
	}
	relName := ""
	if prefillChart != "" {
		parts := strings.Split(prefillChart, "/")
		relName = parts[len(parts)-1]
	}
	a.dialogs.helmModal.isUpgrade.Set(false)
	a.dialogs.helmModal.name.Set(relName)
	a.dialogs.helmModal.ns.Set(ns)
	a.dialogs.helmModal.chart.Set(prefillChart)
	a.dialogs.helmModal.repoURL.Set(prefillRepoURL)
	a.dialogs.helmModal.version.Set(prefillVersion)
	a.dialogs.helmModal.createNS.Set(true)
	a.dialogs.helmModal.reuseVals.Set(false)
	a.dialogs.helmModal.resetVals.Set(false)
	a.dialogs.helmModal.valuesEditor.Buffer.Reset("# Custom values.yaml overrides\n")
	a.dialogs.helmModal.valuesEditor.ScrollTo(0)
	a.dialogs.helmModal.valuesEditor.SoftWrap = a.dialogs.helmModal.wrap.Peek()
	a.dialogs.helmModal.valuesEditor.Refresh()
	a.dialogs.helmModal.err.Set("")
	a.dialogs.helmModal.ctxName = a.kubeContext.Peek()
	a.dialogs.helmModal.ctxServer = a.activeServer.Peek()
	a.dialogs.helmModal.open.Set(true)
}

func (a *App) openUpgradeReleaseModal(ns, name, currentValuesYAML string) {
	if a.client == nil {
		return
	}
	if a.blockIfReadOnly(a.t("menu.upgradeHelm")) {
		return
	}
	a.dialogs.helmModal.isUpgrade.Set(true)
	a.dialogs.helmModal.name.Set(name)
	a.dialogs.helmModal.ns.Set(ns)
	a.dialogs.helmModal.chart.Set("")
	a.dialogs.helmModal.repoURL.Set("")
	a.dialogs.helmModal.version.Set("")
	a.dialogs.helmModal.reuseVals.Set(false)
	a.dialogs.helmModal.resetVals.Set(false)
	if strings.TrimSpace(currentValuesYAML) == "" || strings.TrimSpace(currentValuesYAML) == "{}" {
		currentValuesYAML = "# Edit release values (leave Chart empty to upgrade values on the current chart)\n"
	}
	a.dialogs.helmModal.valuesEditor.Buffer.Reset(currentValuesYAML)
	a.dialogs.helmModal.valuesEditor.ScrollTo(0)
	a.dialogs.helmModal.valuesEditor.SoftWrap = a.dialogs.helmModal.wrap.Peek()
	a.dialogs.helmModal.valuesEditor.Refresh()
	a.dialogs.helmModal.err.Set("")
	a.dialogs.helmModal.ctxName = a.kubeContext.Peek()
	a.dialogs.helmModal.ctxServer = a.activeServer.Peek()
	a.dialogs.helmModal.open.Set(true)
}

func (a *App) openBuiltinYAMLModal(yamlText string) {
	a.dialogs.yamlEdit.ctxName = a.kubeContext.Peek()
	a.dialogs.yamlEdit.ctxServer = a.activeServer.Peek()
	a.dialogs.yamlEdit.editor.Buffer.Reset(yamlText)
	a.dialogs.yamlEdit.editor.ScrollTo(0)
	a.dialogs.yamlEdit.editor.SoftWrap = a.dialogs.yamlEdit.wrap.Peek()
	a.dialogs.yamlEdit.editor.Refresh()
	a.dialogs.yamlEdit.err.Set("")
	a.dialogs.yamlEdit.open.Set(true)
}

func (a *App) applyEditedYAML(edited string) error {
	if a.client == nil {
		return fmt.Errorf("%s", a.t("dlg.pf.errNoCluster"))
	}
	if a.blockIfReadOnly(a.t("common.editApply")) {
		return fmt.Errorf("%s", a.tf("toast.readOnlyBlocked", a.t("common.editApply")))
	}
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	defer cancel()
	if err := a.client.ApplyYAMLDryRun(ctx, edited); err != nil {
		return fmt.Errorf("%s: %w", a.t("apply.dryRunFailed"), err)
	}
	if err := a.client.ApplyYAML(ctx, edited); err != nil {
		return err
	}
	a.toast(a.t("toast.appliedYAML"))
	a.Refresh()
	return nil
}

func (a *App) openEditYAMLModal(rawJSON string) {
	if a.client == nil {
		return
	}
	if a.blockIfReadOnly(a.t("common.editApply")) {
		return
	}
	cleanYAML := kube.JSONToYAML(rawJSON, true)
	selID := a.externalEditor.Peek()
	if selID != "" && selID != "builtin" && a.client != nil {
		opt := a.findSelectedEditorOption(selID)
		title, fileHint := extractResourceHintFromJSON(rawJSON)
		a.launchExternalEditor(opt, title, fileHint, cleanYAML, a.applyEditedYAML, a.openBuiltinYAMLModal)
		return
	}
	a.openBuiltinYAMLModal(cleanYAML)
}

func (a *App) openEditYAMLForResource(apiVersion, kind, ns, name, rawJSON string) {
	if rawJSON != "" {
		a.openEditYAMLModal(rawJSON)
		return
	}
	if a.client == nil {
		return
	}
	cli := a.client
	gen := a.contextGen.Load()
	a.safeGo("fetch-resource-yaml", func() {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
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
			a.openEditYAMLModal(raw)
		})
	})
}

func (a *App) openEditYAMLForCRInstance(cr kube.CRInstanceItem) {
	if cr.RawJSON != "" {
		a.openEditYAMLModal(cr.RawJSON)
		return
	}
	if a.client == nil {
		return
	}
	cli := a.client
	gen := a.contextGen.Load()
	crCopy := cr
	a.safeGo("fetch-cr-instance-yaml", func() {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		raw, err := cli.FetchCRInstanceJSON(ctx, crCopy)
		a.postUI(func() {
			if a.contextGen.Load() != gen {
				return
			}
			if err != nil {
				a.toast(err.Error())
				return
			}
			a.openEditYAMLModal(raw)
		})
	})
}

func (a *App) openEditYAMLForInspector() {
	ins := a.inspector.Peek()
	if !ins.Open {
		return
	}
	if ins.RawJSON != "" {
		a.openEditYAMLModal(ins.RawJSON)
		return
	}
	if ins.CRInstance != nil {
		a.openEditYAMLForCRInstance(*ins.CRInstance)
		return
	}
	a.openEditYAMLForResource(ins.APIVersion, ins.Kind, ins.Namespace, ins.Name, "")
}

func (a *App) openNewYAMLModal(templateYAML string) {
	if a.blockIfReadOnly(a.t("overview.applyYAML")) {
		return
	}
	a.dialogs.yamlEdit.ctxName = a.kubeContext.Peek()
	a.dialogs.yamlEdit.ctxServer = a.activeServer.Peek()
	selID := a.externalEditor.Peek()
	if selID != "" && selID != "builtin" && a.client != nil {
		opt := a.findSelectedEditorOption(selID)
		a.launchExternalEditor(opt, "YAML", "new-manifest", templateYAML, a.applyEditedYAML, a.openBuiltinYAMLModal)
		return
	}
	a.openBuiltinYAMLModal(templateYAML)
}

func (a *App) openScaleModal(kind, ns, name string, currentReplicas int) {
	if a.blockIfReadOnly(a.t("menu.scaleReplicas")) {
		return
	}
	a.dialogs.scale.kind.Set(kind)
	a.dialogs.scale.ns.Set(ns)
	a.dialogs.scale.name.Set(name)
	a.dialogs.scale.replicas.Set(float64(currentReplicas))
	a.dialogs.scale.ctxName = a.kubeContext.Peek()
	a.dialogs.scale.ctxServer = a.activeServer.Peek()
	a.dialogs.scale.open.Set(true)
}

func (a *App) openPortForwardModalWithPorts(kind, ns, name string, ports []int) {
	if ns == "" {
		selNS := a.namespace.Peek()
		if !isAllNamespaces(selNS) {
			ns = selNS
		} else {
			ns = "default"
		}
	}
	remote := 80
	if len(ports) > 0 {
		remote = ports[0]
	}
	a.pf.modalKind.Set(kind)
	a.pf.modalNS.Set(ns)
	a.pf.modalName.Set(name)
	a.pf.modalPorts.Set(&ports)
	a.pf.modalRemote.Set(float64(remote))
	a.pf.modalLocal.Set(float64(suggestLocalPort(remote)))
	a.pf.modalErr.Set("")
	a.pf.modalOpen.Set(true)
}

func (a *App) openPortForwardModal(kind, ns, name, rawJSON string) {
	a.openPortForwardModalWithPorts(kind, ns, name, kube.ExtractTargetPorts(rawJSON))
}

func (a *App) openPortForwardForResource(kind, ns, name, rawJSON string) {
	var ports []int
	sn := a.snapshot.Peek()
	switch kind {
	case "Pod":
		for _, p := range sn.Pods {
			if p.Namespace == ns && p.Name == name {
				ports = p.TargetPorts()
				break
			}
		}
	case "Service":
		for _, sv := range sn.Services {
			if sv.Namespace == ns && sv.Name == name {
				ports = sv.TargetPorts()
				break
			}
		}
	}
	if len(ports) == 0 && rawJSON != "" {
		ports = kube.ExtractTargetPorts(rawJSON)
	}
	a.openPortForwardModalWithPorts(kind, ns, name, ports)
}

func (a *App) confirmDeleteResource(kind, ns, name string) {
	a.confirmDeleteResourceWithVersion("", kind, ns, name)
}

func (a *App) confirmDeleteResourceWithVersion(apiVersion, kind, ns, name string) {
	target := name
	if ns != "" {
		target = ns + "/" + name
	}
	a.askConfirmFor(kind, target,
		a.tf("dlg.delete.title", kind, target),
		a.t("dlg.delete.msg"),
		a.tf("dlg.delete.action", kind),
		true,
		func() {
			if a.client == nil {
				return
			}
			a.safeGo("delete-resource", func() {
				ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
				defer cancel()
				if err := a.client.DeleteResourceByAPIVersion(ctx, apiVersion, kind, ns, name); err != nil {
					a.toast("Delete failed: " + err.Error())
					return
				}
				a.postUI(func() {
					ins := a.inspector.Peek()
					if ins.Open && ins.Kind == kind && ins.Namespace == ns && ins.Name == name {
						a.closeInspector()
					}
				})
				a.toast(a.tf("toast.deleted", kind, target))
				a.Refresh()
			})
		},
	)
}

func (a *App) confirmDeleteCRDInstance(inst kube.CRInstanceItem) {
	target := inst.Name
	if inst.Namespace != "" {
		target = inst.Namespace + "/" + inst.Name
	}
	a.askConfirmFor(inst.Kind, target,
		a.tf("dlg.delete.title", inst.Kind, target),
		a.t("dlg.delete.crMsg"),
		a.tf("dlg.delete.action", inst.Kind),
		true,
		func() {
			if a.client == nil {
				return
			}
			a.safeGo("delete-crd-instance", func() {
				ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
				defer cancel()
				if err := a.client.DeleteCRDInstance(ctx, inst); err != nil {
					a.toast("Delete failed: " + err.Error())
					return
				}
				a.postUI(func() {
					ins := a.inspector.Peek()
					if ins.Open && ins.CRInstance != nil && ins.CRInstance.Key == inst.Key {
						a.closeInspector()
					}
					if curCRD := a.crd.active.Peek(); curCRD != nil {
						a.loadCRDInstances(*curCRD)
					}
				})
				a.toast(a.tf("toast.deleted", inst.Kind, target))
			})
		},
	)
}

func (a *App) confirmRestartWorkload(kind, ns, name string) {
	a.askConfirm(
		a.tf("dlg.restart.title", kind, ns, name),
		a.t("dlg.restart.msg"),
		a.t("dlg.restart.action"),
		true,
		func() {
			if a.client == nil {
				return
			}
			a.safeGo("restart-workload", func() {
				ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
				defer cancel()
				if err := a.client.RestartWorkload(ctx, kind, ns, name); err != nil {
					a.toast("Restart failed: " + err.Error())
					return
				}
				a.toast(a.tf("toast.restarted", kind, ns, name))
				a.Refresh()
			})
		},
	)
}

func (a *App) confirmCordonNode(nodeName string) {
	a.askConfirm(
		a.tf("dlg.cordon.title", nodeName),
		a.t("dlg.cordon.msg"),
		a.t("dlg.cordon.action"),
		true,
		func() {
			a.setNodeUnschedulableAction(nodeName, true)
		},
	)
}

func (a *App) confirmUncordonNode(nodeName string) {
	a.askConfirm(
		a.tf("dlg.uncordon.title", nodeName),
		a.t("dlg.uncordon.msg"),
		a.t("dlg.uncordon.action"),
		false,
		func() {
			a.setNodeUnschedulableAction(nodeName, false)
		},
	)
}

func (a *App) setNodeUnschedulableAction(nodeName string, unschedulable bool) {
	if a.client == nil {
		return
	}
	a.safeGo("cordon-node", func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := a.client.SetNodeUnschedulable(ctx, nodeName, unschedulable); err != nil {
			if unschedulable {
				a.toast("Cordon node failed: " + err.Error())
			} else {
				a.toast("Uncordon node failed: " + err.Error())
			}
			return
		}
		a.postUI(func() {
			ins := a.inspector.Peek()
			if ins.Open && ins.Kind == "Node" && ins.Name == nodeName {
				upd := *ins
				upd.Unschedulable = unschedulable
				a.inspector.Set(&upd)
			}
		})
		if unschedulable {
			a.toast(a.tf("toast.cordoned", nodeName))
		} else {
			a.toast(a.tf("toast.uncordoned", nodeName))
		}
		a.Refresh()
	})
}

func (a *App) triggerCronJobAction(ns, name string) {
	if a.client == nil {
		return
	}
	if a.blockIfReadOnly(a.t("menu.triggerJob")) {
		return
	}
	a.safeGo("trigger-cronjob", func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		jobName, err := a.client.TriggerCronJob(ctx, ns, name)
		if err != nil {
			a.toast("Trigger CronJob failed: " + err.Error())
			return
		}
		a.toast(a.tf("toast.createdJob", ns, jobName))
		a.Refresh()
	})
}

func (a *App) toggleCronJobSuspend(ns, name string, suspend bool) {
	if a.client == nil {
		return
	}
	if a.blockIfReadOnly(a.t("menu.resumeCJ")) {
		return
	}
	a.safeGo("toggle-cronjob-suspend", func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := a.client.SetCronJobSuspend(ctx, ns, name, suspend); err != nil {
			a.toast("Update CronJob failed: " + err.Error())
			return
		}
		a.postUI(func() {
			ins := a.inspector.Peek()
			if ins.Open && ins.Kind == "CronJob" && ins.Namespace == ns && ins.Name == name {
				upd := *ins
				upd.Suspended = suspend
				a.inspector.Set(&upd)
			}
		})
		if suspend {
			a.toast(a.tf("toast.suspendedCJ", ns, name))
		} else {
			a.toast(a.tf("toast.resumedCJ", ns, name))
		}
		a.Refresh()
	})
}

func (a *App) confirmRollbackHelm(ns, name string, rev int) {
	a.askConfirm(
		a.tf("dlg.helmRollback.title", ns, name, rev),
		a.t("dlg.helmRollback.msg"),
		a.tf("dlg.helmRollback.action", rev),
		true,
		func() {
			if a.helm == nil {
				return
			}
			a.safeGo("helm-rollback", func() {
				if err := a.helm.RollbackRelease(ns, name, rev); err != nil {
					a.toast("Helm rollback failed: " + err.Error())
					return
				}
				a.toast(a.tf("toast.helmRolledBack", ns, name, rev))
				a.Refresh()
				a.postUI(func() {
					ins := a.inspector.Peek()
					if ins.Open && ins.Kind == "HelmRelease" && ins.Namespace == ns && ins.Name == name {
						a.loadHelmDetail(ns, name)
					}
				})
			})
		},
	)
}

func (a *App) confirmUninstallHelm(ns, name string) {
	a.askConfirmFor("HelmRelease", name,
		a.tf("dlg.helmUninstall.title", ns, name),
		a.t("dlg.helmUninstall.msg"),
		a.t("dlg.helmUninstall.action"),
		true,
		func() {
			if a.helm == nil {
				return
			}
			a.safeGo("helm-uninstall", func() {
				if err := a.helm.UninstallRelease(ns, name, false); err != nil {
					a.toast("Helm uninstall failed: " + err.Error())
					return
				}
				a.postUI(func() {
					ins := a.inspector.Peek()
					if ins.Open && ins.Kind == "HelmRelease" && ins.Namespace == ns && ins.Name == name {
						a.closeInspector()
					}
				})
				a.toast(a.tf("toast.helmUninstalled", ns, name))
				a.Refresh()
			})
		},
	)
}

// askConfirmFor opens the type-to-confirm capable confirmation dialog. kind and
// targetName drive the type-to-confirm gating (see computeConfirmRequireText).
// It blocks when read-only mode is active.
func (a *App) askConfirmFor(kind, targetName, title, message, actionLabel string, destructive bool, fn func()) {
	if a.blockIfReadOnly(actionLabel) {
		return
	}
	ctxName := a.kubeContext.Peek()
	srv := a.activeServer.Peek()
	_, protected := a.contextBannerInfo(ctxName, srv)
	requireText := a.computeConfirmRequireText(kind, targetName, ctxName, destructive)

	a.dialogs.confirm.data = &confirmState{
		Title:         title,
		Message:       message,
		ActionLabel:   actionLabel,
		Destructive:   destructive,
		RequireText:   requireText,
		ContextName:   ctxName,
		ContextServer: srv,
		Protected:     protected,
		OnConfirm:     fn,
	}
	a.dialogs.confirm.input.Set("")
	a.dialogs.confirm.open.Set(true)
}

// contextBannerView renders a compact single-line context + server banner for
// mutation dialogs, adding an amber protected-context badge when matched.
func (a *App) contextBannerView(ctxName, server string) {
	banner, protected := a.contextBannerInfo(ctxName, server)
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
		ui.Text(banner).Style(stSmallMute, stMono, s.SingleLine(true), s.Grow(1)).TooltipTruncated()
		if protected {
			statusPill(a.t("ctx.protected"), s.Palette.Warning)
		}
	})
}

// confirmDialogView renders the type-to-confirm capable confirmation dialog,
// replacing ui.AlertDialog. The Confirm button is disabled until the user types
// the required text (when RequireText is non-empty).
func (a *App) confirmDialogView() {
	ui.Show(a.dialogs.confirm.open, func() {
		data := a.dialogs.confirm.data
		ui.Dialog(a.dialogs.confirm.open, func(panel ui.Element) {
			panel.Style(stModal, a.responsiveModalWidth(440), a.modalInsets())
			titleEl := ui.Text(data.Title).Role(ui.RoleHeading).Level(1).Style(stTitle)
			panel.LabelledBy(titleEl)

			a.contextBannerView(data.ContextName, data.ContextServer)

			ui.Text(data.Message).Style(stMuted)

			// Type-to-confirm prompt
			if data.RequireText != "" {
				ui.Text(a.tf("confirm.requireText", data.RequireText)).Style(stSmallMute)
				ui.TextInput(a.dialogs.confirm.input).
					Placeholder(a.t("confirm.placeholder")).
					Style(s.Width(s.Fill))
			}

			confirmDisabled := func() bool {
				if data.RequireText != "" {
					return strings.TrimSpace(a.dialogs.confirm.input.Get()) != data.RequireText
				}
				return false
			}

			ui.Row().Style(s.Width(s.Fill), s.Justify(s.End), s.Gap(8)).Children(func() {
				ui.Button(a.t("common.cancel")).OnClick(func() { a.dialogs.confirm.open.Set(false) })
				var confirmBtn ui.Element
				if data.Destructive {
					// Match ui.AlertDialog: keep destructive actions off the
					// accent-filled PrimaryButton so Danger text stays legible
					// on a neutral surface across every theme.
					confirmBtn = ui.Button(data.ActionLabel).Style(s.TextColor(s.Palette.Danger), s.FontWeight(s.Semibold))
				} else {
					confirmBtn = ui.PrimaryButton(data.ActionLabel)
				}
				confirmBtn.
					Disabled(confirmDisabled).
					OnClick(func() {
						if confirmDisabled() {
							return
						}
						a.dialogs.confirm.open.Set(false)
						if data.OnConfirm != nil {
							data.OnConfirm()
						}
					})
			})
		})
	})
}

func (a *App) pfModalView() {
	ui.Dialog(a.pf.modalOpen, func(panel ui.Element) {
		panel.Style(stModal, a.responsiveModalWidth(480), a.modalInsets())
		titleEl := ui.Text(a.t("dlg.pf.title")).Role(ui.RoleHeading).Level(1).Style(stTitle)
		panel.LabelledBy(titleEl)
		ui.Text(a.t("dlg.pf.sub")).Style(stMuted)

		ui.Show(func() bool { return a.pf.modalErr.Get() != "" }, func() {
			ui.Text(a.pf.modalErr).Role(ui.RoleAlert).Style(s.TextColor(s.Palette.Danger), s.FontSize(12))
		})

		ui.Row().Style(s.Width(s.Fill), s.Gap(10)).Children(func() {
			ui.Field(a.t("dlg.pf.targetKind"), func() {
				ui.Select(a.pf.modalKind, []string{"Service", "Pod"}).Style(s.Width(s.Fill))
			}).Style(s.Width(130))

			ui.Field(a.t("dlg.pf.namespace"), func() {
				ui.TextInput(a.pf.modalNS).Placeholder("default").Style(s.Width(s.Fill))
			}).Style(s.Width(140))

			ui.Field(a.t("dlg.pf.targetName"), func() {
				ui.TextInput(a.pf.modalName).Placeholder("my-service").Style(s.Width(s.Fill))
			}).Style(s.Grow(1))
		})

		ui.Show(func() bool { return len(*a.pf.modalPorts.Get()) > 0 }, func() {
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(6), s.Wrap(true)).Children(func() {
				ui.Text(a.t("dlg.pf.detected")).Style(stSmallMute)
				ui.For(func() []int { return *a.pf.modalPorts.Get() }, func(pt int) int { return pt }, func(pt int) {
					ui.Button(fmt.Sprintf(":%d", pt)).Label(a.tf("a11y.usePort", pt)).OnClick(func() {
						a.pf.modalRemote.Set(float64(pt))
						a.pf.modalLocal.Set(float64(suggestLocalPort(pt)))
					})
				})
			})
		})

		ui.Row().Style(s.Width(s.Fill), s.Gap(10)).Children(func() {
			ui.Field(a.t("dlg.pf.remotePort"), func() {
				ui.NumberInput(a.pf.modalRemote, 1, 65535, 1).Style(s.Width(s.Fill))
			}).Style(s.Grow(1))

			ui.Field(a.t("dlg.pf.localPort"), func() {
				ui.NumberInput(a.pf.modalLocal, 0, 65535, 1).Style(s.Width(s.Fill))
			}).Style(s.Grow(1))
		})

		ui.Checkbox(a.pf.modalAutoOpen, a.t("dlg.pf.autoOpen"))

		ui.Row().Style(s.Width(s.Fill), s.Justify(s.End), s.Gap(8)).Children(func() {
			ui.Button(a.t("common.cancel")).OnClick(func() { a.pf.modalOpen.Set(false) })
			ui.PrimaryButton(a.t("dlg.pf.start")).OnClick(func() {
				if a.pf.manager == nil || a.client == nil {
					a.pf.modalErr.Set(a.t("dlg.pf.errNoCluster"))
					return
				}
				kind := a.pf.modalKind.Peek()
				ns := strings.TrimSpace(a.pf.modalNS.Peek())
				name := strings.TrimSpace(a.pf.modalName.Peek())
				if name == "" {
					a.pf.modalErr.Set(a.t("dlg.pf.errNoName"))
					return
				}
				remPort := int(a.pf.modalRemote.Peek())
				locPort := int(a.pf.modalLocal.Peek())
				autoOpen := a.pf.modalAutoOpen.Peek()

				id, err := a.pf.manager.Start(a.client, kind, ns, name, locPort, remPort)
				if err != nil {
					a.pf.modalErr.Set(err.Error())
					return
				}
				if autoOpen {
					a.pf.pendingOpenMu.Lock()
					a.pf.pendingOpen[id] = true
					a.pf.pendingOpenMu.Unlock()
				}
				a.pf.modalOpen.Set(false)
				a.selectSection(sectionPortForwards)
				a.toast(a.tf("toast.startingPF", kind, ns, name))
			})
		})
	})
}

func (a *App) scaleDialogView() {
	ui.Dialog(a.dialogs.scale.open, func(panel ui.Element) {
		panel.Style(stModal, a.responsiveModalWidth(390), a.modalInsets())
		titleEl := ui.Text(func() string {
			return a.tf("dlg.scale.title", a.dialogs.scale.kind.Get(), a.dialogs.scale.ns.Get(), a.dialogs.scale.name.Get())
		}).Role(ui.RoleHeading).Level(1).Style(stTitle)
		panel.LabelledBy(titleEl)
		a.contextBannerView(a.dialogs.scale.ctxName, a.dialogs.scale.ctxServer)
		ui.Field(a.t("dlg.scale.replicas"), func() {
			ui.Stepper(a.dialogs.scale.replicas, 0, 200, 1)
		})
		ui.Row().Style(s.Width(s.Fill), s.Justify(s.End), s.Gap(8)).Children(func() {
			ui.Button(a.t("common.cancel")).OnClick(func() { a.dialogs.scale.open.Set(false) })
			ui.PrimaryButton(a.t("dlg.scale.action")).OnClick(func() {
				kind := a.dialogs.scale.kind.Peek()
				ns := a.dialogs.scale.ns.Peek()
				name := a.dialogs.scale.name.Peek()
				reps := int(a.dialogs.scale.replicas.Peek())
				a.dialogs.scale.open.Set(false)
				a.safeGo("scale-workload", func() {
					ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
					defer cancel()
					if err := a.client.ScaleWorkload(ctx, kind, ns, name, reps); err != nil {
						a.toast("Scale failed: " + err.Error())
						return
					}
					a.toast(a.tf("toast.scaled", kind, ns, name, reps))
					a.Refresh()
				})
			})
		})
	})
}

func (a *App) yamlEditDialogView() {
	ui.Watch(a.dialogs.yamlEdit.open.Get, func(open, wasOpen bool) {
		if wasOpen && !open {
			clearEditorBuffer(a.dialogs.yamlEdit.editor, langYAML)
		}
	})
	a.responsiveDialog(a.dialogs.yamlEdit.open, 720, s.Of(a.responsiveDialogPadding(18, 20), s.Gap(12), s.Overflow(s.Clip)), func(panel ui.Element) {
		ui.Column().Style(s.Width(s.Fill), s.Gap(10), s.Grow(1), s.MinHeight(0)).Children(func() {
			titleEl := ui.Text(a.t("dlg.yaml.title")).Role(ui.RoleHeading).Level(1).Style(stTitle)
			panel.LabelledBy(titleEl)
			a.contextBannerView(a.dialogs.yamlEdit.ctxName, a.dialogs.yamlEdit.ctxServer)
			ui.Text(a.t("dlg.yaml.sub")).Style(stMuted)

			ui.Show(func() bool { return a.dialogs.yamlEdit.err.Get() != "" }, func() {
				ui.Text(a.dialogs.yamlEdit.err).Role(ui.RoleAlert).Style(s.TextColor(s.Palette.Danger), s.FontSize(12))
			})

			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
				ui.Text(a.t("dlg.yaml.manifest")).Style(stHeadTxt)
				ui.Spacer()
				ui.Show(func() bool {
					_ = a.detectedEditors.Get()
					_ = a.externalEditor.Get()
					_ = a.customEditorCmd.Get()
					_, ok := a.firstDetectedExternalEditor()
					return ok
				}, func() {
					ui.Button(func() string {
						_ = a.detectedEditors.Get()
						_ = a.externalEditor.Get()
						_ = a.customEditorCmd.Get()
						if opt, ok := a.firstDetectedExternalEditor(); ok {
							return a.tf("dlg.yaml.openIn", opt.Name)
						}
						return a.t("dlg.yaml.openExt")
					}).Disabled(a.opBusy).OnClick(func() {
						opt, ok := a.firstDetectedExternalEditor()
						if !ok {
							return
						}
						cur := a.dialogs.yamlEdit.editor.Buffer.String()
						a.dialogs.yamlEdit.open.Set(false)
						a.launchExternalEditor(opt, "YAML", "manifest", cur, a.applyEditedYAML, a.openBuiltinYAMLModal)
					}).Tooltip(a.t("dlg.yaml.openExtTip"))
				})
				ui.Checkbox(a.dialogs.yamlEdit.wrap, a.t("common.wrap")).OnChange(func() {
					a.dialogs.yamlEdit.editor.SoftWrap = a.dialogs.yamlEdit.wrap.Peek()
					a.dialogs.yamlEdit.editor.Refresh()
				})
				ui.Button(a.t("dlg.yaml.findReplace")).OnClick(func() {
					a.dialogs.yamlEdit.editor.Run(editor.FindReplace)
				})
				ui.Button(a.t("dlg.yaml.foldAll")).OnClick(func() {
					a.dialogs.yamlEdit.editor.Run(editor.FoldAll)
				})
				ui.Button(a.t("dlg.yaml.unfoldAll")).OnClick(func() {
					a.dialogs.yamlEdit.editor.Run(editor.UnfoldAll)
				})
			})

			editor.View(a.dialogs.yamlEdit.editor).Style(stEditorBox, s.Basis(330), s.MinHeight(120), s.Grow(1), s.Shrink(1)).AutoFocus()

			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
				ui.Text(func() string { return formatEditorStatus(a.dialogs.yamlEdit.editor, "YAML") }).Style(stSmallMute, stMono)
				ui.Spacer()
				ui.Button(a.t("common.cancel")).Disabled(a.opBusy).OnClick(func() { a.dialogs.yamlEdit.open.Set(false) })
				ui.PrimaryButton(func() string {
					if a.opBusy.Get() {
						return a.t("common.applying")
					}
					return a.t("dlg.yaml.apply")
				}).Disabled(a.opBusy).OnClick(func() {
					if a.client == nil {
						return
					}
					if a.blockIfReadOnly(a.t("common.editApply")) {
						return
					}
					raw := a.dialogs.yamlEdit.editor.Buffer.String()
					a.opBusy.Set(true)
					a.dialogs.yamlEdit.err.Set("")
					a.safeGo("apply-yaml", func() {
						ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
						defer cancel()
						if err := a.client.ApplyYAMLDryRun(ctx, raw); err != nil {
							a.postUI(func() {
								a.opBusy.Set(false)
								a.dialogs.yamlEdit.err.Set(a.tf("apply.dryRunFailed", err.Error()))
							})
							return
						}
						err := a.client.ApplyYAML(ctx, raw)
						a.postUI(func() {
							a.opBusy.Set(false)
							if err != nil {
								a.dialogs.yamlEdit.err.Set(err.Error())
								return
							}
							a.dialogs.yamlEdit.open.Set(false)
							a.toast(a.t("toast.appliedYAML"))
							a.Refresh()
						})
					})
				})
			})
		})
	})
}

func (a *App) helmModalView() {
	ui.Watch(a.dialogs.helmModal.open.Get, func(open, wasOpen bool) {
		if wasOpen && !open {
			clearEditorBuffer(a.dialogs.helmModal.valuesEditor, langYAML)
		}
	})
	a.responsiveDialog(a.dialogs.helmModal.open, 700, s.Of(a.responsiveDialogPadding(18, 20), s.Gap(12), s.Overflow(s.Clip)), func(panel ui.Element) {
		ui.Column().Style(s.Width(s.Fill), s.Gap(10), s.Grow(1), s.MinHeight(0)).Children(func() {
			titleEl := ui.Text(func() string {
				if a.dialogs.helmModal.isUpgrade.Get() {
					return a.t("dlg.helm.upgradeTitle")
				}
				return a.t("dlg.helm.installTitle")
			}).Role(ui.RoleHeading).Level(1).Style(stTitle)
			panel.LabelledBy(titleEl)
			a.contextBannerView(a.dialogs.helmModal.ctxName, a.dialogs.helmModal.ctxServer)

			ui.Show(func() bool { return a.dialogs.helmModal.err.Get() != "" }, func() {
				ui.Text(a.dialogs.helmModal.err).Role(ui.RoleAlert).Style(s.TextColor(s.Palette.Danger), s.FontSize(12))
			})

			ui.Row().Style(s.Width(s.Fill), s.Gap(10)).Children(func() {
				ui.Field(a.t("dlg.helm.releaseName"), func() {
					ui.TextInput(a.dialogs.helmModal.name).
						Placeholder("my-release").
						ReadOnly(a.dialogs.helmModal.isUpgrade).
						Style(s.Width(s.Fill))
				}).Style(s.Grow(1))

				ui.Field(a.t("dlg.helm.namespace"), func() {
					ui.TextInput(a.dialogs.helmModal.ns).
						Placeholder("default").
						ReadOnly(a.dialogs.helmModal.isUpgrade).
						Style(s.Width(s.Fill))
				}).Style(s.Grow(1))
			})

			ui.Row().Style(s.Width(s.Fill), s.Gap(10)).Children(func() {
				ui.Field(a.t("dlg.helm.chartLabel"), func() {
					ui.TextInput(a.dialogs.helmModal.chart).
						Placeholder(func() string {
							if a.dialogs.helmModal.isUpgrade.Get() {
								return a.t("dlg.helm.chartUpgPh")
							}
							return a.t("dlg.helm.chartInstPh")
						}).
						Style(s.Width(s.Fill))
				}).Style(s.Grow(2))

				ui.Field(a.t("dlg.helm.versionLabel"), func() {
					ui.TextInput(a.dialogs.helmModal.version).Placeholder(a.t("dlg.helm.versionPh")).Style(s.Width(s.Fill))
				}).Style(s.Grow(1))
			})

			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(12)).Children(func() {
				ui.TextInput(a.dialogs.helmModal.repoURL).Placeholder(a.t("dlg.helm.repoURLPh")).Label(a.t("dlg.helm.repoURLPh")).Style(s.Grow(1))

				ui.Show(func() bool { return !a.dialogs.helmModal.isUpgrade.Get() }, func() {
					ui.Checkbox(a.dialogs.helmModal.createNS, a.t("dlg.helm.createNS"))
				}, func() {
					ui.Checkbox(a.dialogs.helmModal.reuseVals, a.t("dlg.helm.reuseVals"))
					ui.Checkbox(a.dialogs.helmModal.resetVals, a.t("dlg.helm.resetVals"))
				})

				ui.Button(a.t("dlg.helm.loadDefaults")).Disabled(a.opBusy).OnClick(func() {
					if a.helm == nil {
						return
					}
					chartRef := strings.TrimSpace(a.dialogs.helmModal.chart.Peek())
					if chartRef == "" {
						a.dialogs.helmModal.err.Set(a.t("dlg.helm.errNoChart"))
						return
					}
					repoURL := a.dialogs.helmModal.repoURL.Peek()
					ver := a.dialogs.helmModal.version.Peek()
					a.opBusy.Set(true)
					a.dialogs.helmModal.err.Set("")
					a.safeGo("helm-load-default-values", func() {
						vals, err := a.helm.LoadChartDefaultValues(chartRef, repoURL, ver)
						a.postUI(func() {
							a.opBusy.Set(false)
							if err != nil {
								a.dialogs.helmModal.err.Set("Load values error: " + err.Error())
								return
							}
							a.dialogs.helmModal.valuesEditor.Buffer.Reset(vals)
							a.dialogs.helmModal.valuesEditor.ScrollTo(0)
							a.dialogs.helmModal.valuesEditor.Refresh()
						})
					})
				})
			})

			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
				ui.Text(a.t("dlg.helm.valuesLabel")).Style(stHeadTxt)
				ui.Spacer()
				ui.Show(func() bool {
					_ = a.detectedEditors.Get()
					_ = a.externalEditor.Get()
					_ = a.customEditorCmd.Get()
					_, ok := a.firstDetectedExternalEditor()
					return ok
				}, func() {
					ui.Button(func() string {
						_ = a.detectedEditors.Get()
						_ = a.externalEditor.Get()
						_ = a.customEditorCmd.Get()
						if opt, ok := a.firstDetectedExternalEditor(); ok {
							return a.tf("dlg.helm.editIn", opt.Name)
						}
						return a.t("dlg.helm.editExt")
					}).Disabled(a.opBusy).OnClick(func() {
						opt, ok := a.firstDetectedExternalEditor()
						if !ok {
							return
						}
						cur := a.dialogs.helmModal.valuesEditor.Buffer.String()
						relName := strings.TrimSpace(a.dialogs.helmModal.name.Peek())
						if relName == "" {
							relName = "helm-values"
						}
						a.launchExternalEditor(opt, "Helm Values ("+relName+")", "helm-values-"+relName, cur, func(edited string) error {
							a.postUI(func() {
								a.dialogs.helmModal.valuesEditor.Buffer.Reset(edited)
								a.dialogs.helmModal.valuesEditor.ScrollTo(0)
								a.dialogs.helmModal.valuesEditor.Refresh()
								a.toast(a.tf("toast.loadedHelmVals", opt.Name))
							})
							return nil
						}, nil)
					}).Tooltip(a.t("dlg.helm.editExtTip"))
				})
				ui.Checkbox(a.dialogs.helmModal.wrap, a.t("common.wrap")).OnChange(func() {
					a.dialogs.helmModal.valuesEditor.SoftWrap = a.dialogs.helmModal.wrap.Peek()
					a.dialogs.helmModal.valuesEditor.Refresh()
				})
				ui.Button(a.t("common.find")).OnClick(func() {
					a.dialogs.helmModal.valuesEditor.Run(editor.Find)
				}).Tooltip(a.t("insp.findTip"))
			})

			editor.View(a.dialogs.helmModal.valuesEditor).Style(stEditorBox, s.Basis(240), s.MinHeight(120), s.Grow(1), s.Shrink(1))

			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
				ui.Text(func() string { return formatEditorStatus(a.dialogs.helmModal.valuesEditor, "YAML") }).Style(stSmallMute, stMono)
				ui.Spacer()
				ui.Button(a.t("common.cancel")).Disabled(a.opBusy).OnClick(func() {
					a.dialogs.helmModal.open.Set(false)
				})
				ui.PrimaryButton(func() string {
					if a.opBusy.Get() {
						return a.t("common.working")
					}
					if a.dialogs.helmModal.isUpgrade.Get() {
						return a.t("dlg.helm.upgradeAction")
					}
					return a.t("dlg.helm.installAction")
				}).Disabled(a.opBusy).OnClick(a.submitHelmModal)
			})
		})
	})
}

func (a *App) extEditDialogView() {
	ui.Dialog(a.extEdit.open, func(panel ui.Element) {
		panel.Style(stModal, a.responsiveModalWidth(540), a.modalInsets())

		titleEl := ui.Text(func() string {
			return a.tf("dlg.ext.title", a.extEdit.title.Get(), a.extEdit.editor.Get())
		}).Role(ui.RoleHeading).Level(1).Style(stTitle)
		panel.LabelledBy(titleEl)

		ui.Text(a.t("dlg.ext.sub")).Style(stMuted)

		ui.Row().Style(stPanelCard, s.Align(s.Center), s.Gap(8)).Children(func() {
			ui.Text(a.extEdit.file).Style(stSmallMute, stMono, s.Grow(1), s.SingleLine(true)).TooltipTruncated()
			ui.Button(a.t("common.copyPath")).OnClick(func() {
				a.copyText(a.extEdit.file.Peek(), "YAML path")
			})
		})

		ui.Row().Role(ui.RoleStatus).Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
			ui.Show(a.extEdit.modified.Get, func() {
				statusPill(a.t("dlg.ext.modified"), s.Palette.Success)
			}, func() {
				statusPill(a.t("dlg.ext.waiting"), s.Palette.Warning)
			})
		})

		ui.Show(func() bool { return a.extEdit.err.Get() != "" }, func() {
			ui.Text(a.extEdit.err).Role(ui.RoleAlert).Style(s.TextColor(s.Palette.Danger), s.FontSize(12))
		})

		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
			ui.Button(a.t("dlg.ext.builtinBtn")).Disabled(a.opBusy).OnClick(func() {
				a.extEdit.mu.Lock()
				sess := a.extEdit.sess
				a.extEdit.mu.Unlock()
				if sess == nil {
					a.closeExternalEditSession()
					return
				}
				cur := sess.OriginalYAML
				if data, err := os.ReadFile(sess.FilePath); err == nil {
					cur = string(data)
				}
				// If the temp file vanished, fall back to the original YAML so the
				// user still lands in the built-in editor with valid content.
				fb := sess.OnFallback
				a.closeExternalEditSession()
				if fb != nil {
					fb(cur)
				}
			})
			ui.Spacer()
			ui.Button(a.t("common.cancel")).Disabled(a.opBusy).OnClick(a.closeExternalEditSession)
			ui.PrimaryButton(func() string {
				if a.opBusy.Get() {
					return a.t("common.applying")
				}
				return a.t("dlg.ext.applyBtn")
			}).Disabled(a.opBusy).OnClick(func() {
				a.extEdit.mu.Lock()
				sess := a.extEdit.sess
				a.extEdit.mu.Unlock()
				if sess == nil {
					a.closeExternalEditSession()
					return
				}
				data, err := os.ReadFile(sess.FilePath)
				if err != nil {
					a.extEdit.err.Set("Could not read file: " + err.Error())
					return
				}
				edited := string(data)
				if normalizeLineEndings(edited) == normalizeLineEndings(sess.OriginalYAML) {
					a.extEdit.err.Set(a.t("dlg.ext.noChanges"))
					return
				}
				a.opBusy.Set(true)
				a.extEdit.err.Set("")
				onApply := sess.OnApply
				a.safeGo("external-editor-apply", func() {
					err := onApply(edited)
					a.postUI(func() {
						a.opBusy.Set(false)
						if err != nil {
							a.extEdit.err.Set(err.Error())
							return
						}
						a.closeExternalEditSession()
					})
				})
			})
		})
	})
}

func (a *App) submitHelmModal() {
	if a.helm == nil {
		return
	}
	actionLabel := a.t("menu.installChartRef")
	if a.dialogs.helmModal.isUpgrade.Peek() {
		actionLabel = a.t("menu.upgradeHelm")
	}
	if a.blockIfReadOnly(actionLabel) {
		return
	}
	isUpg := a.dialogs.helmModal.isUpgrade.Peek()
	name := a.dialogs.helmModal.name.Peek()
	ns := a.dialogs.helmModal.ns.Peek()
	chartRef := a.dialogs.helmModal.chart.Peek()
	repoURL := a.dialogs.helmModal.repoURL.Peek()
	ver := a.dialogs.helmModal.version.Peek()
	vals := a.dialogs.helmModal.valuesEditor.Buffer.String()
	createNS := a.dialogs.helmModal.createNS.Peek()
	reuseVals := a.dialogs.helmModal.reuseVals.Peek()
	resetVals := a.dialogs.helmModal.resetVals.Peek()

	a.opBusy.Set(true)
	a.dialogs.helmModal.err.Set("")

	a.safeGo("helm-install-upgrade", func() {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
		defer cancel()

		var (
			res *helm.ReleaseItem
			err error
		)
		if isUpg {
			res, err = a.helm.UpgradeRelease(ctx, helm.UpgradeOptions{
				ReleaseName: name,
				Namespace:   ns,
				ChartRef:    chartRef,
				RepoURL:     repoURL,
				Version:     ver,
				ValuesYAML:  vals,
				ReuseValues: reuseVals,
				ResetValues: resetVals,
			})
		} else {
			res, err = a.helm.InstallRelease(ctx, helm.InstallOptions{
				ReleaseName:     name,
				Namespace:       ns,
				ChartRef:        chartRef,
				RepoURL:         repoURL,
				Version:         ver,
				ValuesYAML:      vals,
				CreateNamespace: createNS,
			})
		}

		a.postUI(func() {
			a.opBusy.Set(false)
			if err != nil {
				a.dialogs.helmModal.err.Set(err.Error())
				return
			}
			a.dialogs.helmModal.open.Set(false)
			a.selectSection(sectionHelmReleases)
			if res != nil {
				if isUpg {
					a.toast(a.tf("toast.helmUpgraded", res.Namespace, res.Name, res.Revision))
				} else {
					a.toast(a.tf("toast.helmInstalled", res.Namespace, res.Name, res.Revision))
				}
				a.openInspector("HelmRelease", res.Namespace, res.Name, "", nil, 0)
			}
			a.Refresh()
		})
	})
}
