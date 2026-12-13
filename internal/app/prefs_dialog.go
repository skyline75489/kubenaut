package app

import (
	"fmt"

	"github.com/skyline75489/kubenaut/internal/brand"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func (a *App) prefsDialogView() {
	ui.Dialog(a.prefsOpen, func(panel ui.Element) {
		panel.Style(stModal, s.Width(700))

		// Header
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(10)).Children(func() {
			titleEl := ui.Text(a.t("prefs.title")).Role(ui.RoleHeading).Level(1).Style(stTitle)
			panel.LabelledBy(titleEl)
			ui.Badge(ui.ShortcutText(ui.Cmd, ui.KeyComma)).AccessHidden(true)
			ui.Spacer()
			ui.Segmented(a.prefsTab, a.t("prefs.tab.appearance"), a.t("prefs.tab.editor"), a.t("prefs.tab.cluster")).
				Label(a.t("a11y.prefsSections"))
		})

		ui.Divider()

		// Tab Body
		ui.ScrollView().Style(s.Width(s.Fill), s.Basis(360), s.MinHeight(120), s.Grow(1), s.Shrink(1)).Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.Gap(14), s.Padding(2, 4, 6, 2)).Children(func() {
				ui.Show(func() bool { return a.prefsTab.Get() == 0 }, a.prefsAppearanceTab)
				ui.Show(func() bool { return a.prefsTab.Get() == 1 }, a.prefsEditorTab)
				ui.Show(func() bool { return a.prefsTab.Get() == 2 }, a.prefsClusterTab)
			})
		})

		ui.Divider()

		// Footer
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(10)).Children(func() {
			ui.Button(a.t("prefs.resetDefaults")).OnClick(a.ResetPreferences)
			ui.Spacer()
			ui.Text(a.t("prefs.autoSaveHint")).Style(stSmallMute)
			ui.PrimaryButton(a.t("common.done")).OnClick(func() {
				a.FlushPreferences()
				a.prefsOpen.Set(false)
			})
		})
	})
}

func (a *App) prefsAppearanceTab() {
	// Language selector
	ui.Column().Style(stPanelCard).Children(func() {
		ui.Text(a.t("prefs.languageHead")).Role(ui.RoleHeading).Level(2).Style(stHeadTxt)
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(12)).Children(func() {
			var langLbl, langSub ui.Element
			ui.Column().Style(s.Grow(1), s.Gap(2)).Children(func() {
				langLbl = ui.Text(a.t("prefs.languageLabel")).Style(s.FontSize(13), s.FontWeight(s.Medium))
				langSub = ui.Text(a.t("prefs.languageSub")).Style(stSmallMute)
			})
			langLabels := make([]string, len(languageOptions))
			for i, o := range languageOptions {
				langLabels[i] = o.Label
			}
			ui.Select(a.languageLabel, langLabels).
				LabelledBy(langLbl).
				DescribedBy(langSub).
				Style(s.Width(220)).
				OnChange(func() {
					a.language.Set(languageIDForLabel(a.languageLabel.Peek()))
				})
		})
	})

	// Interface & Font Scale (native GPU-sharp UI zoom)
	ui.Column().Style(stPanelCard).Children(func() {
		ui.Text(a.t("prefs.scaleHead")).Role(ui.RoleHeading).Level(2).Style(stHeadTxt)
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(10)).Children(func() {
			var scaleLbl, scaleSub ui.Element
			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
				scaleLbl = ui.Text(a.t("prefs.scaleLabel")).Style(s.FontSize(13), s.FontWeight(s.Medium))
				scaleSub = ui.Text(a.tf(
					"prefs.scaleSub",
					ui.ShortcutText(ui.Cmd, ui.KeyEqual),
					ui.ShortcutText(ui.Cmd, ui.KeyMinus),
					ui.ShortcutText(ui.Cmd, ui.Key0),
				)).Style(stSmallMute)
			})
			ui.Text(func() string {
				return fmt.Sprintf("%.0f%%", normalizeUIScale(a.uiScale.Get()))
			}).Style(stMono, stSmallMute, s.Width(44), s.TextAlign(s.End), s.NoShrink(true))
			ui.Stepper(a.uiScale, minUIScale, maxUIScale, uiScaleStep).
				LabelledBy(scaleLbl).
				DescribedBy(scaleSub)
			ui.Button(a.t("prefs.scaleReset")).
				Label(a.t("a11y.uiScaleReset")).
				Disabled(func() bool { return normalizeUIScale(a.uiScale.Get()) == defaultUIScale }).
				Style(s.NoShrink(true)).
				OnClick(func() { a.uiScale.Set(defaultUIScale) })
		})
	})

	// Mode & Density row (strictly equal 50/50 split across all locales)
	ui.Row().Style(s.Width(s.Fill), s.Gap(12), s.Align(s.Stretch)).Children(func() {
		halfCard := s.Of(stPanelCard, s.Width(s.Auto), s.Basis(0), s.Grow(1), s.MinWidth(0))
		ui.Column().Style(halfCard).Children(func() {
			modeHead := ui.Text(a.t("prefs.modeHead")).Role(ui.RoleHeading).Level(2).Style(stHeadTxt)
			modeSeg := ui.Segmented(a.themeMode, a.t("prefs.modeAuto"), a.t("prefs.modeLight"), a.t("prefs.modeDark")).FillEqually()
			modeSub := ui.Text(a.t("prefs.modeSub")).Style(stSmallMute)
			modeSeg.LabelledBy(modeHead).DescribedBy(modeSub)
		})

		ui.Column().Style(halfCard).Children(func() {
			densHead := ui.Text(a.t("prefs.densityHead")).Role(ui.RoleHeading).Level(2).Style(stHeadTxt)
			densSeg := ui.Segmented(a.uiDensity, a.t("prefs.densityCompact"), a.t("prefs.densityComfortable"), a.t("prefs.densitySpacious")).FillEqually()
			densSub := ui.Text(a.t("prefs.densitySub")).Style(stSmallMute)
			densSeg.LabelledBy(densHead).DescribedBy(densSub)
		})
	})

	// Color Theme Swatch Grid (2 columns)
	ui.Column().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
		var themeHead, themeSub ui.Element
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
			themeHead = ui.Text(a.t("prefs.colorThemeHead")).Role(ui.RoleHeading).Level(2).Style(stHeadTxt)
			themeSub = ui.Text(a.t("prefs.colorThemeSub")).Style(stSmallMute)
		})

		ui.Column().
			Role(ui.RoleRadioGroup).
			LabelledBy(themeHead).
			DescribedBy(themeSub).
			FocusGroup(ui.Horizontal | ui.Vertical).
			Style(s.Width(s.Fill), s.Gap(8)).
			Children(func() {
				for i := 0; i < len(themePresets); i += 2 {
					left := themePresets[i]
					hasRight := i+1 < len(themePresets)
					var right ThemePreset
					if hasRight {
						right = themePresets[i+1]
					}
					ui.Row().Style(s.Width(s.Fill), s.Gap(10)).Children(func() {
						a.themePresetCard(left)
						if hasRight {
							a.themePresetCard(right)
						} else {
							ui.Spacer()
						}
					})
				}
			})
	})

	// Accent Color Override
	ui.Column().Style(stPanelCard).Children(func() {
		accentHead := ui.Text(a.t("prefs.accentHead")).Role(ui.RoleHeading).Level(2).Style(stHeadTxt)
		ui.Row().
			Role(ui.RoleRadioGroup).
			LabelledBy(accentHead).
			FocusGroup(ui.Horizontal | ui.Vertical).
			Style(s.Width(s.Fill), s.Gap(6), s.Wrap(true)).
			Children(func() {
				for _, ap := range accentPresets {
					preset := ap
					label := preset.Name
					if preset.ID == "" {
						label = a.t("prefs.accentDefault")
					}
					isSel := func() bool { return a.accentColor.Get() == preset.ID }
					choose := func() { a.accentColor.Set(preset.ID) }
					ui.Row().
						Role(ui.RoleRadio).
						Focusable().
						Checked(isSel).
						Style(s.Dynamic(func() s.Attr {
							selected := isSel()
							borderCol := s.Palette.Border
							borderW := float32(1)
							bg := s.Palette.Background
							if selected {
								borderCol = s.Palette.Accent
								borderW = 2
								bg = s.Palette.SurfaceHover
							}
							return s.Of(
								s.Padding(5, 9),
								s.Gap(6),
								s.Align(s.Center),
								s.Radius(6),
								s.Background(bg),
								s.BorderWidth(borderW),
								s.BorderColor(borderCol),
								s.Cursor(s.CursorPointer),
								s.Hover(s.Background(s.Palette.SurfaceHover)),
							)
						})).
						OnClick(choose).
						OnKey(onActivateKey(choose)).
						Children(func() {
							if preset.Color.IsSet() {
								ui.Box().AccessHidden(true).Style(s.Size(12, 12), s.Radius(6), s.Background(preset.Color))
							}
							ui.Text(label).Style(s.FontSize(12), s.FontWeight(s.Medium), s.SingleLine(true))
						})
				}
			})
	})
}

func (a *App) themePresetCard(preset ThemePreset) {
	activeSpec := func() uiPaletteSpec {
		mode := a.themeMode.Get()
		if mode == 1 {
			return preset.Light
		}
		if mode == 2 {
			return preset.Dark
		}
		if a.uiCtx != nil && a.uiCtx.Theme().Dark {
			return preset.Dark
		}
		return preset.Light
	}

	isSel := func() bool { return a.themePreset.Get() == preset.ID }
	choose := func() { a.themePreset.Set(preset.ID) }

	ui.Row().
		Role(ui.RoleRadio).
		Focusable().
		Checked(isSel).
		Style(s.Dynamic(func() s.Attr {
			selected := isSel()
			borderCol := s.Palette.Border
			borderW := float32(1)
			bg := s.Palette.Surface
			if selected {
				borderCol = s.Palette.Accent
				borderW = 2
				bg = s.Palette.SurfaceHover
			}
			return s.Of(
				s.Basis(0),
				s.Grow(1),
				s.MinWidth(0),
				s.Padding(10, 12),
				s.Gap(10),
				s.Align(s.Center),
				s.Radius(8),
				s.Background(bg),
				s.BorderWidth(borderW),
				s.BorderColor(borderCol),
				s.Cursor(s.CursorPointer),
				s.Hover(s.Background(s.Palette.SurfaceHover)),
			)
		})).
		OnClick(choose).
		OnKey(onActivateKey(choose)).
		Children(func() {
			// Mini visual palette preview
			ui.Row().AccessHidden(true).Style(s.Dynamic(func() s.Attr {
				sp := activeSpec()
				return s.Of(
					s.Padding(5, 6),
					s.Gap(4),
					s.Align(s.Center),
					s.Radius(6),
					s.Background(s.Hex(sp.bg)),
					s.BorderWidth(1),
					s.BorderColor(s.Hex(sp.border)),
					s.NoShrink(true),
				)
			})).Children(func() {
				swatch := func(colorFn func(uiPaletteSpec) string) {
					ui.Box().Style(s.Dynamic(func() s.Attr {
						return s.Of(s.Size(11, 18), s.Radius(3), s.Background(s.Hex(colorFn(activeSpec()))))
					}))
				}
				swatch(func(sp uiPaletteSpec) string { return sp.surface })
				swatch(func(sp uiPaletteSpec) string { return sp.accent })
				swatch(func(sp uiPaletteSpec) string { return sp.success })
				swatch(func(sp uiPaletteSpec) string { return sp.warning })
				swatch(func(sp uiPaletteSpec) string { return sp.danger })
			})

			ui.Column().Style(s.Grow(1), s.Gap(2)).Children(func() {
				ui.Text(preset.Name).Style(s.FontSize(13), s.FontWeight(s.Semibold), s.SingleLine(true))
				ui.Text(preset.Subtitle).Style(stSmallMute, s.SingleLine(true)).TooltipTruncated()
			})

			ui.Show(isSel, func() {
				ui.Badge(a.t("prefs.active"))
			})
		})
}

func (a *App) prefsEditorTab() {
	ui.Effect(func() {
		id := a.externalEditor.Get()
		_ = a.detectedEditors.Get()
		want := a.editorLabelForID(id)
		if a.externalEditorLabel.Peek() != want {
			a.externalEditorLabel.Set(want)
		}
	})

	ui.Column().Style(stPanelCard).Children(func() {
		ui.Text(a.t("prefs.yamlEditorHead")).Role(ui.RoleHeading).Level(2).Style(stHeadTxt)

		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
			var edLbl, edSub ui.Element
			ui.Column().Style(s.Grow(1), s.Gap(2)).Children(func() {
				edLbl = ui.Text(a.t("prefs.yamlEditorLabel")).Style(s.FontSize(13), s.FontWeight(s.Medium))
				edSub = ui.Text(a.t("prefs.yamlEditorSub")).Style(stSmallMute)
			})
			ui.Select(a.externalEditorLabel, a.editorSelectOptions).
				LabelledBy(edLbl).
				DescribedBy(edSub).
				Style(s.Width(220)).
				OnChange(func() {
					a.externalEditor.Set(a.editorIDForLabel(a.externalEditorLabel.Peek()))
				})
			ui.Button(a.t("prefs.rescan")).OnClick(func() {
				a.rescanExternalEditors()
				detected := 0
				for _, opt := range *a.detectedEditors.Peek() {
					if opt.ID != "builtin" && opt.ID != "custom" {
						detected++
					}
				}
				a.toast(a.tf("toast.detectedEditors", detected))
			})
		})

		ui.Show(func() bool { return a.externalEditor.Get() == "custom" }, func() {
			ui.Field(a.t("prefs.customCmdLabel"), func() {
				ui.TextInput(a.customEditorCmd).
					Placeholder(`e.g. code --wait {file} or "C:\Program Files\Sublime Text\subl.exe" --wait`).
					Style(s.Width(s.Fill), stMono)
			})
		})

		ui.Text(func() string {
			id := a.externalEditor.Get()
			_ = a.detectedEditors.Get()
			opt := a.findSelectedEditorOption(id)
			return a.formatEditorPreviewLoc(opt, a.customEditorCmd.Get())
		}).Style(stSmallMute, stMono, s.SingleLine(true)).TooltipTruncated()
	})

	ui.Column().Style(stPanelCard).Children(func() {
		ui.Text(a.t("prefs.typographyHead")).Role(ui.RoleHeading).Level(2).Style(stHeadTxt)

		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(12)).Children(func() {
			var efLbl, efSub ui.Element
			ui.Column().Style(s.Grow(1), s.Gap(2)).Children(func() {
				efLbl = ui.Text(a.t("prefs.editorFontLabel")).Style(s.FontSize(13), s.FontWeight(s.Medium))
				efSub = ui.Text(a.t("prefs.editorFontSub")).Style(stSmallMute)
			})
			ui.Text(func() string {
				return fmt.Sprintf("%.1f px", a.editorFontSize.Get())
			}).Style(stMono, stSmallMute, s.Width(52), s.TextAlign(s.End))
			ui.Stepper(a.editorFontSize, 10, 20, 0.5).LabelledBy(efLbl).DescribedBy(efSub)
		})

		ui.Divider()

		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(12)).Children(func() {
			var tfLbl, tfSub ui.Element
			ui.Column().Style(s.Grow(1), s.Gap(2)).Children(func() {
				tfLbl = ui.Text(a.t("prefs.termFontLabel")).Style(s.FontSize(13), s.FontWeight(s.Medium))
				tfSub = ui.Text(a.t("prefs.termFontSub")).Style(stSmallMute)
			})
			ui.Text(func() string {
				return fmt.Sprintf("%.0f px", a.termFontSize.Get())
			}).Style(stMono, stSmallMute, s.Width(52), s.TextAlign(s.End))
			ui.Stepper(a.termFontSize, 10, 20, 1).LabelledBy(tfLbl).DescribedBy(tfSub)
		})
	})

	ui.Column().Style(stPanelCard).Children(func() {
		ui.Text(a.t("prefs.yamlDefaultsHead")).Role(ui.RoleHeading).Level(2).Style(stHeadTxt)

		ui.Checkbox(a.inspWrap, a.t("prefs.softWrap")).OnChange(func() {
			w := a.inspWrap.Peek()
			a.yamlEditWrap.Set(w)
			a.helmModalWrap.Set(w)
			a.yamlEditor.SoftWrap = w
			a.yamlEditor.Refresh()
			a.helmValuesEditor.SoftWrap = w
			a.helmValuesEditor.Refresh()
		})

		ui.Checkbox(a.inspClean, a.t("prefs.hideManaged"))
		ui.Checkbox(a.helmDiffExpand, a.t("prefs.expandDiff"))

		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(12)).Children(func() {
			diffLbl := ui.Text(a.t("prefs.diffLayout")).Style(s.FontSize(13), s.FontWeight(s.Medium), s.Grow(1))
			ui.Segmented(a.helmDiffLayout, a.t("prefs.diffSplit"), a.t("prefs.diffUnified")).LabelledBy(diffLbl)
		})
	})

	ui.Column().Style(stPanelCard).Children(func() {
		ui.Text(a.t("prefs.podShellHead")).Role(ui.RoleHeading).Level(2).Style(stHeadTxt)
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(12)).Children(func() {
			var shLbl, shSub ui.Element
			ui.Column().Style(s.Grow(1), s.Gap(2)).Children(func() {
				shLbl = ui.Text(a.t("prefs.shellProfileLabel")).Style(s.FontSize(13), s.FontWeight(s.Medium))
				shSub = ui.Text(a.t("prefs.shellProfileSub")).Style(stSmallMute)
			})
			ui.Select(a.execShell, validShellOptions).LabelledBy(shLbl).DescribedBy(shSub).Style(s.Width(170))
		})
	})
}

func (a *App) prefsClusterTab() {
	ui.Column().Style(stPanelCard).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
			ui.Column().Style(s.Grow(1), s.Gap(2)).Children(func() {
				ui.Text(a.t("prefs.kubeconfigsHead")).Role(ui.RoleHeading).Level(2).Style(stHeadTxt)
				ui.Text(a.t("prefs.kubeconfigsSub")).Style(stSmallMute)
			})
			ui.Button(a.t("ctx.reloadShort")).OnClick(a.RescanKubeconfigs)
			ui.Button(a.t("prefs.addKubeconfig")).OnClick(a.OpenKubeconfigFileDialog)
		})

		ui.Show(func() bool { return len(*a.kubeconfigPaths.Get()) > 0 }, func() {
			ui.Column().Style(s.Width(s.Fill), s.Gap(4)).Children(func() {
				ui.For(func() []string { return *a.kubeconfigPaths.Get() }, func(p string) string { return p }, func(p string) {
					pathVal := p
					ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
						ui.Text(pathVal).Style(stMono, stSmallMute, s.Grow(1), s.SingleLine(true)).TooltipTruncated()
						ui.Button(a.t("prefs.remove")).
							Label(a.tf("a11y.removeKubeconfig", pathVal)).
							OnClick(func() {
								a.RemoveKubeconfigFile(pathVal)
							})
					})
				})
			})
		}, func() {
			ui.Text(a.t("prefs.noExtraKC")).Style(stSmallMute)
		})
	})

	ui.Column().Style(stPanelCard).Children(func() {
		ui.Text(a.t("prefs.startupHead")).Role(ui.RoleHeading).Level(2).Style(stHeadTxt)
		ui.Checkbox(a.autoRefresh, a.t("prefs.watchOnStartup"))
		ui.Checkbox(a.restoreLastCtx, a.t("prefs.restoreLastCtx"))
		ui.Checkbox(a.pfModalAutoOpen, a.t("prefs.autoOpenPF"))
		ui.Column().Style(s.Width(s.Fill), s.Gap(2)).Children(func() {
			minCb := ui.Checkbox(a.minimizeToTray, a.t("prefs.minimizeToTray"))
			minSub := ui.Text(a.tf("prefs.minimizeToTraySub", brand.Name)).Style(stSmallMute, s.Padding(0, 0, 0, 24))
			minCb.DescribedBy(minSub)
		})
	})

	ui.Column().Style(stPanelCard).Children(func() {
		ui.Text(a.t("prefs.logDefaultsHead")).Role(ui.RoleHeading).Level(2).Style(stHeadTxt)

		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(12)).Children(func() {
			var tailLbl, tailSub ui.Element
			ui.Column().Style(s.Grow(1), s.Gap(2)).Children(func() {
				tailLbl = ui.Text(a.t("prefs.tailLinesLabel")).Style(s.FontSize(13), s.FontWeight(s.Medium))
				tailSub = ui.Text(a.t("prefs.tailLinesSub")).Style(stSmallMute)
			})
			ui.Select(a.podTail, validTailOptions).LabelledBy(tailLbl).DescribedBy(tailSub).Style(s.Width(100))
		})

		ui.Checkbox(a.podTimestamps, a.t("prefs.logTimestamps"))
		ui.Checkbox(a.podFollow, a.t("prefs.logFollow"))
	})

	ui.Column().Style(stPanelCard).Children(func() {
		ui.Text(a.t("prefs.storageHead")).Role(ui.RoleHeading).Level(2).Style(stHeadTxt)
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
			loc := "(persistence disabled)"
			a.prefMu.Lock()
			if a.prefStore != nil {
				loc = a.prefStore.Location()
			}
			a.prefMu.Unlock()
			ui.Text(loc).Style(stSmallMute, stMono, s.Grow(1), s.SingleLine(true)).TooltipTruncated()
			ui.Button(a.t("common.copyPath")).OnClick(func() {
				a.copyText(loc, "preferences path")
			})
		})
	})
}
