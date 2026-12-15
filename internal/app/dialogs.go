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
	ns := a.namespace.Peek()
	if isAllNamespaces(ns) {
		ns = "default"
	}
	relName := ""
	if prefillChart != "" {
		parts := strings.Split(prefillChart, "/")
		relName = parts[len(parts)-1]
	}
	a.helmModalIsUpgrade.Set(false)
	a.helmModalName.Set(relName)
	a.helmModalNS.Set(ns)
	a.helmModalChart.Set(prefillChart)
	a.helmModalRepoURL.Set(prefillRepoURL)
	a.helmModalVersion.Set(prefillVersion)
	a.helmModalCreateNS.Set(true)
	a.helmModalReuseVals.Set(false)
	a.helmModalResetVals.Set(false)
	a.helmValuesEditor.Buffer.Reset("# Custom values.yaml overrides\n")
	a.helmValuesEditor.ScrollTo(0)
	a.helmValuesEditor.SoftWrap = a.helmModalWrap.Peek()
	a.helmValuesEditor.Refresh()
	a.helmModalErr.Set("")
	a.helmModalOpen.Set(true)
}

func (a *App) openUpgradeReleaseModal(ns, name, currentValuesYAML string) {
	a.helmModalIsUpgrade.Set(true)
	a.helmModalName.Set(name)
	a.helmModalNS.Set(ns)
	a.helmModalChart.Set("")
	a.helmModalRepoURL.Set("")
	a.helmModalVersion.Set("")
	a.helmModalReuseVals.Set(false)
	a.helmModalResetVals.Set(false)
	if strings.TrimSpace(currentValuesYAML) == "" || strings.TrimSpace(currentValuesYAML) == "{}" {
		currentValuesYAML = "# Edit release values (leave Chart empty to upgrade values on the current chart)\n"
	}
	a.helmValuesEditor.Buffer.Reset(currentValuesYAML)
	a.helmValuesEditor.ScrollTo(0)
	a.helmValuesEditor.SoftWrap = a.helmModalWrap.Peek()
	a.helmValuesEditor.Refresh()
	a.helmModalErr.Set("")
	a.helmModalOpen.Set(true)
}

func (a *App) openBuiltinYAMLModal(yamlText string) {
	a.yamlEditor.Buffer.Reset(yamlText)
	a.yamlEditor.ScrollTo(0)
	a.yamlEditor.SoftWrap = a.yamlEditWrap.Peek()
	a.yamlEditor.Refresh()
	a.yamlEditErr.Set("")
	a.yamlEditOpen.Set(true)
}

func (a *App) applyEditedYAML(edited string) error {
	if a.client == nil {
		return fmt.Errorf("%s", a.t("dlg.pf.errNoCluster"))
	}
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	defer cancel()
	if err := a.client.ApplyYAML(ctx, edited); err != nil {
		return err
	}
	a.toast(a.t("toast.appliedYAML"))
	a.Refresh()
	return nil
}

func (a *App) openEditYAMLModal(rawJSON string) {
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
	go func() {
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
	}()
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
	go func() {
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
	}()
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
	selID := a.externalEditor.Peek()
	if selID != "" && selID != "builtin" && a.client != nil {
		opt := a.findSelectedEditorOption(selID)
		a.launchExternalEditor(opt, "YAML", "new-manifest", templateYAML, a.applyEditedYAML, a.openBuiltinYAMLModal)
		return
	}
	a.openBuiltinYAMLModal(templateYAML)
}

func (a *App) openScaleModal(kind, ns, name string, currentReplicas int) {
	a.scaleKind.Set(kind)
	a.scaleNS.Set(ns)
	a.scaleName.Set(name)
	a.scaleReplicas.Set(float64(currentReplicas))
	a.scaleOpen.Set(true)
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
	a.askConfirm(
		a.tf("dlg.delete.title", kind, target),
		a.t("dlg.delete.msg"),
		a.tf("dlg.delete.action", kind),
		true,
		func() {
			if a.client == nil {
				return
			}
			go func() {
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
			}()
		},
	)
}

func (a *App) confirmDeleteCRDInstance(inst kube.CRInstanceItem) {
	target := inst.Name
	if inst.Namespace != "" {
		target = inst.Namespace + "/" + inst.Name
	}
	a.askConfirm(
		a.tf("dlg.delete.title", inst.Kind, target),
		a.t("dlg.delete.crMsg"),
		a.tf("dlg.delete.action", inst.Kind),
		true,
		func() {
			if a.client == nil {
				return
			}
			go func() {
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
			}()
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
			go func() {
				ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
				defer cancel()
				if err := a.client.RestartWorkload(ctx, kind, ns, name); err != nil {
					a.toast("Restart failed: " + err.Error())
					return
				}
				a.toast(a.tf("toast.restarted", kind, ns, name))
				a.Refresh()
			}()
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
	go func() {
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
	}()
}

func (a *App) triggerCronJobAction(ns, name string) {
	if a.client == nil {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		jobName, err := a.client.TriggerCronJob(ctx, ns, name)
		if err != nil {
			a.toast("Trigger CronJob failed: " + err.Error())
			return
		}
		a.toast(a.tf("toast.createdJob", ns, jobName))
		a.Refresh()
	}()
}

func (a *App) toggleCronJobSuspend(ns, name string, suspend bool) {
	if a.client == nil {
		return
	}
	go func() {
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
	}()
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
			go func() {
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
			}()
		},
	)
}

func (a *App) confirmUninstallHelm(ns, name string) {
	a.askConfirm(
		a.tf("dlg.helmUninstall.title", ns, name),
		a.t("dlg.helmUninstall.msg"),
		a.t("dlg.helmUninstall.action"),
		true,
		func() {
			if a.helm == nil {
				return
			}
			go func() {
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
			}()
		},
	)
}

func (a *App) pfModalView() {
	ui.Dialog(a.pf.modalOpen, func(panel ui.Element) {
		panel.Style(stModal, s.Width(480))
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
	ui.Dialog(a.scaleOpen, func(panel ui.Element) {
		panel.Style(stModal, s.Width(390))
		titleEl := ui.Text(func() string {
			return a.tf("dlg.scale.title", a.scaleKind.Get(), a.scaleNS.Get(), a.scaleName.Get())
		}).Role(ui.RoleHeading).Level(1).Style(stTitle)
		panel.LabelledBy(titleEl)
		ui.Field(a.t("dlg.scale.replicas"), func() {
			ui.Stepper(a.scaleReplicas, 0, 200, 1)
		})
		ui.Row().Style(s.Width(s.Fill), s.Justify(s.End), s.Gap(8)).Children(func() {
			ui.Button(a.t("common.cancel")).OnClick(func() { a.scaleOpen.Set(false) })
			ui.PrimaryButton(a.t("dlg.scale.action")).OnClick(func() {
				kind := a.scaleKind.Peek()
				ns := a.scaleNS.Peek()
				name := a.scaleName.Peek()
				reps := int(a.scaleReplicas.Peek())
				a.scaleOpen.Set(false)
				go func() {
					ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
					defer cancel()
					if err := a.client.ScaleWorkload(ctx, kind, ns, name, reps); err != nil {
						a.toast("Scale failed: " + err.Error())
						return
					}
					a.toast(a.tf("toast.scaled", kind, ns, name, reps))
					a.Refresh()
				}()
			})
		})
	})
}

func (a *App) yamlEditDialogView() {
	ui.Watch(a.yamlEditOpen.Get, func(open, wasOpen bool) {
		if wasOpen && !open {
			clearEditorBuffer(a.yamlEditor, langYAML)
		}
	})
	ui.Dialog(a.yamlEditOpen, func(panel ui.Element) {
		panel.Style(stModal, s.Width(800))
		titleEl := ui.Text(a.t("dlg.yaml.title")).Role(ui.RoleHeading).Level(1).Style(stTitle)
		panel.LabelledBy(titleEl)
		ui.Text(a.t("dlg.yaml.sub")).Style(stMuted)

		ui.Show(func() bool { return a.yamlEditErr.Get() != "" }, func() {
			ui.Text(a.yamlEditErr).Role(ui.RoleAlert).Style(s.TextColor(s.Palette.Danger), s.FontSize(12))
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
					cur := a.yamlEditor.Buffer.String()
					a.yamlEditOpen.Set(false)
					a.launchExternalEditor(opt, "YAML", "manifest", cur, a.applyEditedYAML, a.openBuiltinYAMLModal)
				}).Tooltip(a.t("dlg.yaml.openExtTip"))
			})
			ui.Checkbox(a.yamlEditWrap, a.t("common.wrap")).OnChange(func() {
				a.yamlEditor.SoftWrap = a.yamlEditWrap.Peek()
				a.yamlEditor.Refresh()
			})
			ui.Button(a.t("dlg.yaml.findReplace")).OnClick(func() {
				a.yamlEditor.Run(editor.FindReplace)
			})
			ui.Button(a.t("dlg.yaml.foldAll")).OnClick(func() {
				a.yamlEditor.Run(editor.FoldAll)
			})
			ui.Button(a.t("dlg.yaml.unfoldAll")).OnClick(func() {
				a.yamlEditor.Run(editor.UnfoldAll)
			})
		})

		editor.View(a.yamlEditor).Style(stEditorBox, s.Basis(330), s.MinHeight(120), s.Grow(1), s.Shrink(1)).AutoFocus()

		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
			ui.Text(func() string { return formatEditorStatus(a.yamlEditor, "YAML") }).Style(stSmallMute, stMono)
			ui.Spacer()
			ui.Button(a.t("common.cancel")).Disabled(a.opBusy).OnClick(func() { a.yamlEditOpen.Set(false) })
			ui.PrimaryButton(func() string {
				if a.opBusy.Get() {
					return a.t("common.applying")
				}
				return a.t("dlg.yaml.apply")
			}).Disabled(a.opBusy).OnClick(func() {
				if a.client == nil {
					return
				}
				raw := a.yamlEditor.Buffer.String()
				a.opBusy.Set(true)
				a.yamlEditErr.Set("")
				go func() {
					ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
					defer cancel()
					err := a.client.ApplyYAML(ctx, raw)
					a.postUI(func() {
						a.opBusy.Set(false)
						if err != nil {
							a.yamlEditErr.Set(err.Error())
							return
						}
						a.yamlEditOpen.Set(false)
						a.toast(a.t("toast.appliedYAML"))
						a.Refresh()
					})
				}()
			})
		})
	})
}

func (a *App) helmModalView() {
	ui.Watch(a.helmModalOpen.Get, func(open, wasOpen bool) {
		if wasOpen && !open {
			clearEditorBuffer(a.helmValuesEditor, langYAML)
		}
	})
	ui.Dialog(a.helmModalOpen, func(panel ui.Element) {
		panel.Style(stModal, s.Width(760))

		titleEl := ui.Text(func() string {
			if a.helmModalIsUpgrade.Get() {
				return a.t("dlg.helm.upgradeTitle")
			}
			return a.t("dlg.helm.installTitle")
		}).Role(ui.RoleHeading).Level(1).Style(stTitle)
		panel.LabelledBy(titleEl)

		ui.Show(func() bool { return a.helmModalErr.Get() != "" }, func() {
			ui.Text(a.helmModalErr).Role(ui.RoleAlert).Style(s.TextColor(s.Palette.Danger), s.FontSize(12))
		})

		ui.Row().Style(s.Width(s.Fill), s.Gap(10)).Children(func() {
			ui.Field(a.t("dlg.helm.releaseName"), func() {
				ui.TextInput(a.helmModalName).
					Placeholder("my-release").
					ReadOnly(a.helmModalIsUpgrade).
					Style(s.Width(s.Fill))
			}).Style(s.Grow(1))

			ui.Field(a.t("dlg.helm.namespace"), func() {
				ui.TextInput(a.helmModalNS).
					Placeholder("default").
					ReadOnly(a.helmModalIsUpgrade).
					Style(s.Width(s.Fill))
			}).Style(s.Grow(1))
		})

		ui.Row().Style(s.Width(s.Fill), s.Gap(10)).Children(func() {
			ui.Field(a.t("dlg.helm.chartLabel"), func() {
				ui.TextInput(a.helmModalChart).
					Placeholder(func() string {
						if a.helmModalIsUpgrade.Get() {
							return a.t("dlg.helm.chartUpgPh")
						}
						return a.t("dlg.helm.chartInstPh")
					}).
					Style(s.Width(s.Fill))
			}).Style(s.Grow(2))

			ui.Field(a.t("dlg.helm.versionLabel"), func() {
				ui.TextInput(a.helmModalVersion).Placeholder(a.t("dlg.helm.versionPh")).Style(s.Width(s.Fill))
			}).Style(s.Grow(1))
		})

		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(12)).Children(func() {
			ui.TextInput(a.helmModalRepoURL).Placeholder(a.t("dlg.helm.repoURLPh")).Label(a.t("dlg.helm.repoURLPh")).Style(s.Grow(1))

			ui.Show(func() bool { return !a.helmModalIsUpgrade.Get() }, func() {
				ui.Checkbox(a.helmModalCreateNS, a.t("dlg.helm.createNS"))
			}, func() {
				ui.Checkbox(a.helmModalReuseVals, a.t("dlg.helm.reuseVals"))
				ui.Checkbox(a.helmModalResetVals, a.t("dlg.helm.resetVals"))
			})

			ui.Button(a.t("dlg.helm.loadDefaults")).Disabled(a.opBusy).OnClick(func() {
				if a.helm == nil {
					return
				}
				chartRef := strings.TrimSpace(a.helmModalChart.Peek())
				if chartRef == "" {
					a.helmModalErr.Set(a.t("dlg.helm.errNoChart"))
					return
				}
				repoURL := a.helmModalRepoURL.Peek()
				ver := a.helmModalVersion.Peek()
				a.opBusy.Set(true)
				a.helmModalErr.Set("")
				go func() {
					vals, err := a.helm.LoadChartDefaultValues(chartRef, repoURL, ver)
					a.postUI(func() {
						a.opBusy.Set(false)
						if err != nil {
							a.helmModalErr.Set("Load values error: " + err.Error())
							return
						}
						a.helmValuesEditor.Buffer.Reset(vals)
						a.helmValuesEditor.ScrollTo(0)
						a.helmValuesEditor.Refresh()
					})
				}()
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
					cur := a.helmValuesEditor.Buffer.String()
					relName := strings.TrimSpace(a.helmModalName.Peek())
					if relName == "" {
						relName = "helm-values"
					}
					a.launchExternalEditor(opt, "Helm Values ("+relName+")", "helm-values-"+relName, cur, func(edited string) error {
						a.postUI(func() {
							a.helmValuesEditor.Buffer.Reset(edited)
							a.helmValuesEditor.ScrollTo(0)
							a.helmValuesEditor.Refresh()
							a.toast(a.tf("toast.loadedHelmVals", opt.Name))
						})
						return nil
					}, nil)
				}).Tooltip(a.t("dlg.helm.editExtTip"))
			})
			ui.Checkbox(a.helmModalWrap, a.t("common.wrap")).OnChange(func() {
				a.helmValuesEditor.SoftWrap = a.helmModalWrap.Peek()
				a.helmValuesEditor.Refresh()
			})
			ui.Button(a.t("common.find")).OnClick(func() {
				a.helmValuesEditor.Run(editor.Find)
			}).Tooltip(a.t("insp.findTip"))
		})

		editor.View(a.helmValuesEditor).Style(stEditorBox, s.Basis(240), s.MinHeight(100), s.Grow(1), s.Shrink(1))

		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
			ui.Text(func() string { return formatEditorStatus(a.helmValuesEditor, "YAML") }).Style(stSmallMute, stMono)
			ui.Spacer()
			ui.Button(a.t("common.cancel")).Disabled(a.opBusy).OnClick(func() {
				a.helmModalOpen.Set(false)
			})
			ui.PrimaryButton(func() string {
				if a.opBusy.Get() {
					return a.t("common.working")
				}
				if a.helmModalIsUpgrade.Get() {
					return a.t("dlg.helm.upgradeAction")
				}
				return a.t("dlg.helm.installAction")
			}).Disabled(a.opBusy).OnClick(a.submitHelmModal)
		})
	})
}

func (a *App) extEditDialogView() {
	ui.Dialog(a.extEditOpen, func(panel ui.Element) {
		panel.Style(stModal, s.Width(540))

		titleEl := ui.Text(func() string {
			return a.tf("dlg.ext.title", a.extEditTitle.Get(), a.extEditEditor.Get())
		}).Role(ui.RoleHeading).Level(1).Style(stTitle)
		panel.LabelledBy(titleEl)

		ui.Text(a.t("dlg.ext.sub")).Style(stMuted)

		ui.Row().Style(stPanelCard, s.Align(s.Center), s.Gap(8)).Children(func() {
			ui.Text(a.extEditFile).Style(stSmallMute, stMono, s.Grow(1), s.SingleLine(true)).TooltipTruncated()
			ui.Button(a.t("common.copyPath")).OnClick(func() {
				a.copyText(a.extEditFile.Peek(), "YAML path")
			})
		})

		ui.Row().Role(ui.RoleStatus).Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
			ui.Show(a.extEditModified.Get, func() {
				statusPill(a.t("dlg.ext.modified"), s.Palette.Success)
			}, func() {
				statusPill(a.t("dlg.ext.waiting"), s.Palette.Warning)
			})
		})

		ui.Show(func() bool { return a.extEditErr.Get() != "" }, func() {
			ui.Text(a.extEditErr).Role(ui.RoleAlert).Style(s.TextColor(s.Palette.Danger), s.FontSize(12))
		})

		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
			ui.Button(a.t("dlg.ext.builtinBtn")).Disabled(a.opBusy).OnClick(func() {
				a.extEditMu.Lock()
				sess := a.extEditSess
				a.extEditMu.Unlock()
				if sess == nil {
					a.closeExternalEditSession()
					return
				}
				cur := sess.OriginalYAML
				if data, err := os.ReadFile(sess.FilePath); err == nil {
					cur = string(data)
				}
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
				a.extEditMu.Lock()
				sess := a.extEditSess
				a.extEditMu.Unlock()
				if sess == nil {
					a.closeExternalEditSession()
					return
				}
				data, err := os.ReadFile(sess.FilePath)
				if err != nil {
					a.extEditErr.Set("Could not read file: " + err.Error())
					return
				}
				edited := string(data)
				if normalizeLineEndings(edited) == normalizeLineEndings(sess.OriginalYAML) {
					a.extEditErr.Set(a.t("dlg.ext.noChanges"))
					return
				}
				a.opBusy.Set(true)
				a.extEditErr.Set("")
				onApply := sess.OnApply
				go func() {
					err := onApply(edited)
					a.postUI(func() {
						a.opBusy.Set(false)
						if err != nil {
							a.extEditErr.Set(err.Error())
							return
						}
						a.closeExternalEditSession()
					})
				}()
			})
		})
	})
}

func (a *App) submitHelmModal() {
	if a.helm == nil {
		return
	}
	isUpg := a.helmModalIsUpgrade.Peek()
	name := a.helmModalName.Peek()
	ns := a.helmModalNS.Peek()
	chartRef := a.helmModalChart.Peek()
	repoURL := a.helmModalRepoURL.Peek()
	ver := a.helmModalVersion.Peek()
	vals := a.helmValuesEditor.Buffer.String()
	createNS := a.helmModalCreateNS.Peek()
	reuseVals := a.helmModalReuseVals.Peek()
	resetVals := a.helmModalResetVals.Peek()

	a.opBusy.Set(true)
	a.helmModalErr.Set("")

	go func() {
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
				a.helmModalErr.Set(err.Error())
				return
			}
			a.helmModalOpen.Set(false)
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
	}()
}
