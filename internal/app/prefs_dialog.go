package app

import (
	"fmt"

	"github.com/skyline75489/kubenaut/internal/brand"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const (
	prefsTabGeneral = iota
	prefsTabAppearance
	prefsTabCluster
	prefsTabEditor
	prefsTabAbout
	prefsTabCount
)

type prefsNavSection struct {
	id    int
	key   string
	icon  *ui.SVG
	label string
}

func (a *App) prefsSections() []prefsNavSection {
	return []prefsNavSection{
		{id: prefsTabGeneral, key: "general", icon: iconSettings, label: a.t("prefs.tab.general")},
		{id: prefsTabAppearance, key: "appearance", icon: iconPalette, label: a.t("prefs.tab.appearance")},
		{id: prefsTabCluster, key: "cluster", icon: iconNodes, label: a.t("prefs.tab.cluster")},
		{id: prefsTabEditor, key: "editor", icon: iconTerminal, label: a.t("prefs.tab.editor")},
		{id: prefsTabAbout, key: "about", icon: iconInfo, label: a.t("prefs.tab.about")},
	}
}

// prefsSettingRow lays out a setting's label/description beside its control on
// Medium/Expanded viewports, preserving the desktop and tablet layout. On
// Compact (< 600 DIP) viewports the control stacks below the label column so
// fixed-width selects, steppers, and segmented controls never squeeze the
// description text into a one-character-wide column.
func (a *App) prefsSettingRow(wideGap float32, labelFn, controlFn func()) {
	ui.Show(func() bool { return a.layoutSizeClass() == layoutCompact }, func() {
		ui.Column().Style(s.Width(s.Fill), s.MinWidth(0), s.Gap(8)).Children(func() {
			labelFn()
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8), s.Wrap(true)).Children(controlFn)
		})
	}, func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(wideGap)).Children(func() {
			labelFn()
			controlFn()
		})
	})
}

func (a *App) prefsDialogView() {
	isNarrowPrefs := func() bool {
		w := a.viewportSize().Width
		return w > 0 && w < 760
	}
	isCompact := func() bool { return a.layoutSizeClass() == layoutCompact }

	a.responsiveDialog(a.prefsOpen, 760, s.Of(s.Padding(0), s.Gap(0), s.Overflow(s.Clip)), func(panel ui.Element) {
		sections := a.prefsSections()
		renderSectionBody := func() {
			ui.ScrollView().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0)).Children(func() {
				ui.Column().Style(s.Width(s.Fill), s.Gap(12), s.Padding(14, 18, 16, 20)).Children(func() {
					ui.Show(func() bool { return a.prefsTab.Get() == prefsTabGeneral }, a.prefsGeneralTab)
					ui.Show(func() bool { return a.prefsTab.Get() == prefsTabAppearance }, a.prefsAppearanceTab)
					ui.Show(func() bool { return a.prefsTab.Get() == prefsTabCluster }, a.prefsClusterTab)
					ui.Show(func() bool { return a.prefsTab.Get() == prefsTabEditor }, a.prefsEditorTab)
					ui.Show(func() bool { return a.prefsTab.Get() == prefsTabAbout }, a.prefsAboutTab)
				})
			})
		}

		// Main body: stacked header + tab strip when < 760 DIPs; exact 2-column split when >= 760 DIPs.
		ui.Show(isNarrowPrefs, func() {
			ui.Column().Style(
				s.Width(s.Fill),
				s.Dynamic(func() s.Attr {
					if isCompact() {
						return s.Of(s.Width(s.Fill), s.MinHeight(0), s.Grow(1), s.Shrink(1))
					}
					return s.Of(s.Width(s.Fill), s.Basis(440), s.MinHeight(160), s.Grow(1), s.Shrink(1))
				}),
			).Children(func() {
				ui.Column().Style(
					s.Width(s.Fill),
					s.NoShrink(true),
					s.Dynamic(func() s.Attr {
						if isCompact() {
							in := a.safeAreaInsets()
							return s.Of(s.Padding(in.Top+10, in.Right+14, 10, in.Left+14))
						}
						return s.Of(s.Padding(12, 14, 10, 14))
					}),
					s.Gap(8),
					s.Background(s.Palette.Background),
					s.BorderWidth(0, 0, 1, 0),
					s.BorderColor(s.Palette.Border),
				).Children(func() {
					ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
						titleEl := ui.Text(a.t("prefs.title")).
							Role(ui.RoleHeading).
							Level(1).
							Style(stTitle, s.SingleLine(true), s.Grow(1), s.MinWidth(0))
						panel.LabelledBy(titleEl)
						ui.Show(isCompact, func() {
							ui.Button("").
								Label(a.t("common.close")).
								Tooltip(a.t("common.close")).
								Style(s.Dynamic(func() s.Attr {
									if isMobileOS() {
										return s.Of(s.Size(40, 40), s.Padding(0), s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true))
									}
									return s.Of(s.Size(32, 32), s.Padding(0), s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true))
								})).
								OnClick(func() {
									a.FlushPreferences()
									a.prefsOpen.Set(false)
								}).
								Children(func() {
									ui.Icon(iconClose).AccessHidden(true).Style(s.Size(16, 16))
								})
						})
					})

					ui.Row().
						Role(ui.RoleListBox).
						Label(a.t("a11y.prefsSections")).
						FocusGroup(ui.Horizontal).
						Style(s.Width(s.Fill), s.Gap(4), s.Wrap(true)).
						Children(func() {
							for _, sec := range sections {
								item := sec
								isActive := func() bool { return a.prefsTab.Get() == item.id }
								choose := func() { a.prefsTab.Set(item.id) }
								ui.Row().
									Role(ui.RoleOption).
									Focusable().
									Selected(isActive).
									Style(s.Dynamic(func() s.Attr {
										padH := float32(10)
										padV := float32(6)
										minH := float32(0)
										if isCompact() && isMobileOS() {
											padH = 12
											padV = 9
											minH = 40
										}
										base := stNavItem
										if isActive() {
											base = stNavAct
										}
										attrs := []s.Attr{base, s.Width(s.Auto), s.Padding(padV, padH)}
										if minH > 0 {
											attrs = append(attrs, s.MinHeight(minH))
										}
										return s.Of(attrs...)
									})).
									OnClick(choose).
									OnKey(onActivateKey(choose)).
									Children(func() {
										ui.Icon(item.icon).AccessHidden(true).Style(s.Size(14, 14), s.NoShrink(true), s.Dynamic(func() s.Attr {
											if isActive() {
												return s.TextColor(s.Palette.AccentText)
											}
											return s.TextColor(s.Palette.TextMuted)
										}))
										ui.Text(item.label).Style(s.FontSize(12), s.FontWeight(s.Medium), s.SingleLine(true))
									})
							}
						})
				})

				renderSectionBody()
			})
		}, func() {
			// Wide viewport: exact existing 2-column split (left sidebar + right scrollable section content)
			ui.Row().Style(s.Width(s.Fill), s.Basis(440), s.MinHeight(220), s.Grow(1), s.Shrink(1)).Children(func() {
				// Left Sidebar Navigation
				ui.Column().Style(
					s.Width(174),
					s.Height(s.Fill),
					s.NoShrink(true),
					s.Padding(14, 10, 12, 10),
					s.Gap(10),
					s.Background(s.Palette.Background),
					s.BorderWidth(0, 1, 0, 0),
					s.BorderColor(s.Palette.Border),
				).Children(func() {
					titleEl := ui.Text(a.t("prefs.title")).
						Role(ui.RoleHeading).
						Level(1).
						Style(stTitle, s.Padding(0, 8), s.SingleLine(true))
					panel.LabelledBy(titleEl)

					ui.Column().
						Role(ui.RoleListBox).
						Label(a.t("a11y.prefsSections")).
						FocusGroup(ui.Vertical).
						Style(s.Width(s.Fill), s.Grow(1), s.Gap(3)).
						Children(func() {
							for _, sec := range sections {
								item := sec
								isActive := func() bool { return a.prefsTab.Get() == item.id }
								choose := func() { a.prefsTab.Set(item.id) }
								ui.Row().
									Role(ui.RoleOption).
									Focusable().
									Selected(isActive).
									Style(s.Dynamic(func() s.Attr {
										if isActive() {
											return stNavAct
										}
										return stNavItem
									})).
									OnClick(choose).
									OnKey(onActivateKey(choose)).
									Children(func() {
										ui.Icon(item.icon).AccessHidden(true).Style(s.Size(15, 15), s.NoShrink(true), s.Dynamic(func() s.Attr {
											if isActive() {
												return s.TextColor(s.Palette.AccentText)
											}
											return s.TextColor(s.Palette.TextMuted)
										}))
										ui.Text(item.label).Style(s.Grow(1), s.FontSize(13), s.FontWeight(s.Medium), s.SingleLine(true))
									})
							}
						})
				})

				// Right Section Pane
				ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Height(s.Fill)).Children(func() {
					// Active Section Header
					ui.Row().Style(
						s.Width(s.Fill),
						s.Align(s.Center),
						s.Gap(8),
						s.Padding(13, 20, 11, 20),
						s.BorderWidth(0, 0, 1, 0),
						s.BorderColor(s.Palette.Border),
						s.NoShrink(true),
					).Children(func() {
						ui.Text(func() string {
							idx := a.prefsTab.Get()
							if idx >= 0 && idx < len(sections) {
								return sections[idx].label
							}
							return sections[0].label
						}).Role(ui.RoleHeading).Level(2).Style(s.FontSize(14), s.FontWeight(s.Semibold), s.SingleLine(true))
					})

					renderSectionBody()
				})
			})
		})

		// Bottom Footer Bar
		ui.Row().Style(
			s.Width(s.Fill),
			s.Align(s.Center),
			s.Gap(10),
			s.Dynamic(func() s.Attr {
				if isCompact() {
					in := a.safeAreaInsets()
					return s.Of(s.Padding(12, in.Right+16, in.Bottom+12, in.Left+16))
				}
				return s.Of(s.Padding(12, 18))
			}),
			s.BorderWidth(1, 0, 0, 0),
			s.BorderColor(s.Palette.Border),
			s.NoShrink(true),
		).Children(func() {
			ui.Button(a.t("prefs.resetDefaults")).OnClick(a.ResetPreferences)
			ui.Spacer()
			ui.Show(func() bool { return !isNarrowPrefs() }, func() {
				ui.Text(a.t("prefs.autoSaveHint")).Style(stSmallMute, s.SingleLine(true), s.MinWidth(0), s.Shrink(1))
			})
			ui.PrimaryButton(a.t("common.done")).OnClick(func() {
				a.FlushPreferences()
				a.prefsOpen.Set(false)
			})
		})
	})
}

func (a *App) prefsGeneralTab() {
	// Language selector
	ui.Column().Style(stPanelCard).Children(func() {
		ui.Text(a.t("prefs.languageHead")).Role(ui.RoleHeading).Level(3).Style(stHeadTxt)
		var langLbl, langSub ui.Element
		a.prefsSettingRow(12, func() {
			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
				langLbl = ui.Text(a.t("prefs.languageLabel")).Style(s.FontSize(13), s.FontWeight(s.Medium))
				langSub = ui.Text(a.t("prefs.languageSub")).Style(stSmallMute)
			})
		}, func() {
			langLabels := make([]string, len(languageOptions))
			for i, o := range languageOptions {
				langLabels[i] = o.Label
			}
			ui.Select(a.languageLabel, langLabels).
				LabelledBy(langLbl).
				DescribedBy(langSub).
				Style(s.Width(205), s.NoShrink(true)).
				OnChange(func() {
					a.language.Set(languageIDForLabel(a.languageLabel.Peek()))
				})
		})
	})

	// Window & System Tray lifecycle
	if supportsSystemTray() {
		ui.Column().Style(stPanelCard).Children(func() {
			ui.Text(a.t("prefs.windowTrayHead")).Role(ui.RoleHeading).Level(3).Style(stHeadTxt)
			ui.Column().Style(s.Width(s.Fill), s.Gap(2)).Children(func() {
				minCb := ui.Checkbox(a.minimizeToTray, a.t("prefs.minimizeToTray"))
				minSub := ui.Text(a.tf("prefs.minimizeToTraySub", brand.Name)).Style(stSmallMute, s.Padding(0, 0, 0, 24))
				minCb.DescribedBy(minSub)
			})
		})
	}

	// Startup & Session restore
	ui.Column().Style(stPanelCard).Children(func() {
		ui.Text(a.t("prefs.startupSessionHead")).Role(ui.RoleHeading).Level(3).Style(stHeadTxt)
		ui.Checkbox(a.restoreLastCtx, a.t("prefs.restoreLastCtx"))
	})

	// Configuration storage path
	ui.Column().Style(stPanelCard).Children(func() {
		ui.Text(a.t("prefs.storageHead")).Role(ui.RoleHeading).Level(3).Style(stHeadTxt)
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
			loc := a.pref.location()
			if loc == "" {
				loc = "(persistence disabled)"
			}
			ui.Text(loc).Style(stSmallMute, stMono, s.Grow(1), s.MinWidth(0), s.SingleLine(true)).TooltipTruncated()
			ui.Button(a.t("common.copyPath")).Style(s.NoShrink(true)).OnClick(func() {
				a.copyText(loc, "preferences path")
			})
		})
	})
}

func (a *App) prefsAppearanceTab() {
	// Interface & Font Scale (native GPU-sharp UI zoom)
	ui.Column().Style(stPanelCard).Children(func() {
		ui.Text(a.t("prefs.scaleHead")).Role(ui.RoleHeading).Level(3).Style(stHeadTxt)
		var scaleLbl, scaleSub ui.Element
		a.prefsSettingRow(10, func() {
			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
				scaleLbl = ui.Text(a.t("prefs.scaleLabel")).Style(s.FontSize(13), s.FontWeight(s.Medium))
				scaleSub = ui.Text(a.tf(
					"prefs.scaleSub",
					ui.ShortcutText(ui.Cmd, ui.KeyEqual),
					ui.ShortcutText(ui.Cmd, ui.KeyMinus),
					ui.ShortcutText(ui.Cmd, ui.Key0),
				)).Style(stSmallMute)
			})
		}, func() {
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

	// Appearance Mode & UI Density (full-width rows so segmented labels never truncate)
	ui.Column().Style(stPanelCard, s.Gap(10)).Children(func() {
		ui.Text(a.t("prefs.modeDensityHead")).Role(ui.RoleHeading).Level(3).Style(stHeadTxt)

		var modeLbl, modeSub ui.Element
		a.prefsSettingRow(12, func() {
			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
				modeLbl = ui.Text(a.t("prefs.modeLabel")).Style(s.FontSize(13), s.FontWeight(s.Medium))
				modeSub = ui.Text(a.t("prefs.modeSub")).Style(stSmallMute)
			})
		}, func() {
			ui.Segmented(a.themeMode, a.t("prefs.modeAuto"), a.t("prefs.modeLight"), a.t("prefs.modeDark")).
				LabelledBy(modeLbl).
				DescribedBy(modeSub).
				Style(s.NoShrink(true))
		})

		ui.Divider()

		var densLbl, densSub ui.Element
		a.prefsSettingRow(12, func() {
			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
				densLbl = ui.Text(a.t("prefs.densityLabel")).Style(s.FontSize(13), s.FontWeight(s.Medium))
				densSub = ui.Text(a.t("prefs.densitySub")).Style(stSmallMute)
			})
		}, func() {
			ui.Segmented(a.uiDensity, a.t("prefs.densityCompact"), a.t("prefs.densityComfortable"), a.t("prefs.densitySpacious")).
				LabelledBy(densLbl).
				DescribedBy(densSub).
				Style(s.NoShrink(true))
		})
	})

	// Color Theme Swatch Grid (2 columns)
	ui.Column().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
		var themeHead, themeSub ui.Element
		ui.Column().Style(s.Width(s.Fill), s.Gap(2)).Children(func() {
			themeHead = ui.Text(a.t("prefs.colorThemeHead")).Role(ui.RoleHeading).Level(3).Style(stHeadTxt)
			themeSub = ui.Text(a.t("prefs.colorThemeSub")).Style(stSmallMute)
		})

		ui.Column().
			Role(ui.RoleRadioGroup).
			LabelledBy(themeHead).
			DescribedBy(themeSub).
			FocusGroup(ui.Horizontal|ui.Vertical).
			Style(s.Width(s.Fill), s.Gap(8)).
			Children(func() {
				ui.Show(func() bool { return a.layoutSizeClass() == layoutCompact }, func() {
					for _, preset := range themePresets {
						p := preset
						a.themePresetCard(p)
					}
				}, func() {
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
	})

	// Accent Color Override
	ui.Column().Style(stPanelCard).Children(func() {
		accentHead := ui.Text(a.t("prefs.accentHead")).Role(ui.RoleHeading).Level(3).Style(stHeadTxt)
		ui.Row().
			Role(ui.RoleRadioGroup).
			LabelledBy(accentHead).
			FocusGroup(ui.Horizontal|ui.Vertical).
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
			layoutAttr := s.Of(s.Basis(0), s.Grow(1), s.MinWidth(0))
			if a.layoutSizeClass() == layoutCompact {
				layoutAttr = s.Of(s.Width(s.Fill), s.MinWidth(0), s.NoShrink(true))
			}
			return s.Of(
				layoutAttr,
				s.Padding(9, 10),
				s.Gap(9),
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
					s.Padding(4, 5),
					s.Gap(3),
					s.Align(s.Center),
					s.Radius(5),
					s.Background(s.Hex(sp.bg)),
					s.BorderWidth(1),
					s.BorderColor(s.Hex(sp.border)),
					s.NoShrink(true),
				)
			})).Children(func() {
				swatch := func(colorFn func(uiPaletteSpec) string) {
					ui.Box().Style(s.Dynamic(func() s.Attr {
						return s.Of(s.Size(9, 16), s.Radius(2), s.Background(s.Hex(colorFn(activeSpec()))))
					}))
				}
				swatch(func(sp uiPaletteSpec) string { return sp.surface })
				swatch(func(sp uiPaletteSpec) string { return sp.accent })
				swatch(func(sp uiPaletteSpec) string { return sp.success })
				swatch(func(sp uiPaletteSpec) string { return sp.warning })
				swatch(func(sp uiPaletteSpec) string { return sp.danger })
			})

			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
				ui.Text(preset.Name).Style(s.FontSize(13), s.FontWeight(s.Semibold), s.SingleLine(true)).TooltipTruncated()
				ui.Text(preset.Subtitle).Style(stSmallMute, s.SingleLine(true)).TooltipTruncated()
			})

			ui.Show(isSel, func() {
				ui.Badge(a.t("prefs.active"))
			})
		})
}

func (a *App) prefsClusterTab() {
	// Kubeconfig sources
	ui.Column().Style(stPanelCard).Children(func() {
		a.prefsSettingRow(8, func() {
			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
				ui.Text(a.t("prefs.kubeconfigsHead")).Role(ui.RoleHeading).Level(3).Style(stHeadTxt)
				ui.Text(a.t("prefs.kubeconfigsSub")).Style(stSmallMute)
			})
		}, func() {
			ui.Button(a.t("ctx.reloadShort")).Style(s.NoShrink(true)).OnClick(a.RescanKubeconfigs)
			ui.Button(a.t("prefs.addKubeconfig")).Style(s.NoShrink(true)).OnClick(a.OpenKubeconfigFileDialog)
		})

		ui.Show(func() bool { return len(*a.kubeconfigPaths.Get()) > 0 }, func() {
			ui.Column().Style(s.Width(s.Fill), s.Gap(4)).Children(func() {
				ui.For(func() []string { return *a.kubeconfigPaths.Get() }, func(p string) string { return p }, func(p string) {
					pathVal := p
					ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
						ui.Text(pathVal).Style(stMono, stSmallMute, s.Grow(1), s.MinWidth(0), s.SingleLine(true)).TooltipTruncated()
						ui.Button(a.t("prefs.remove")).
							Label(a.tf("a11y.removeKubeconfig", pathVal)).
							Style(s.NoShrink(true)).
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

	// Real-time Watch sync & Port Forwarding
	ui.Column().Style(stPanelCard).Children(func() {
		ui.Text(a.t("prefs.syncPFHead")).Role(ui.RoleHeading).Level(3).Style(stHeadTxt)
		ui.Checkbox(a.autoRefresh, a.t("prefs.watchOnStartup"))
		ui.Checkbox(a.pf.modalAutoOpen, a.t("prefs.autoOpenPF"))
	})

	// Pod Logs defaults
	ui.Column().Style(stPanelCard).Children(func() {
		ui.Text(a.t("prefs.logDefaultsHead")).Role(ui.RoleHeading).Level(3).Style(stHeadTxt)

		var tailLbl, tailSub ui.Element
		a.prefsSettingRow(12, func() {
			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
				tailLbl = ui.Text(a.t("prefs.tailLinesLabel")).Style(s.FontSize(13), s.FontWeight(s.Medium))
				tailSub = ui.Text(a.t("prefs.tailLinesSub")).Style(stSmallMute)
			})
		}, func() {
			ui.Select(a.logs.tail, validTailOptions).LabelledBy(tailLbl).DescribedBy(tailSub).Style(s.Width(100), s.NoShrink(true))
		})

		ui.Checkbox(a.logs.timestamps, a.t("prefs.logTimestamps"))
		ui.Checkbox(a.logs.follow, a.t("prefs.logFollow"))
	})

	// Safety & Mutations
	ui.Column().Style(stPanelCard).Children(func() {
		ui.Text(a.t("prefs.safetyHead")).Role(ui.RoleHeading).Level(3).Style(stHeadTxt)
		ui.Text(a.t("prefs.safetySub")).Style(stSmallMute)

		// Read-only mode: checkbox, then its description stacked beneath it
		// (mirrors General -> Minimize to Tray). Never a long description
		// beside a checkbox in a centered row, which wraps awkwardly.
		roCb := ui.Checkbox(a.readOnly, a.t("prefs.readOnly"))
		roSub := ui.Text(a.t("prefs.readOnlySub")).Style(stSmallMute, s.Padding(0, 0, 0, 24))
		roCb.DescribedBy(roSub)

		// Protected contexts: label + description stacked, then a full-width
		// input on its own row. Never a s.Width(s.Fill) input inside a Row
		// that also holds a s.Grow(1) column: that combination triggers a
		// circular width measurement in mygo's layout that collapses the
		// whole scrollable tab content into a single-character column.
		protLbl := ui.Text(a.t("prefs.protectedContexts")).Style(s.FontSize(13), s.FontWeight(s.Medium))
		protSub := ui.Text(a.t("prefs.protectedContextsSub")).Style(stSmallMute)
		ui.TextInput(a.protectedContexts).
			Placeholder(`prod, *-cluster`).
			LabelledBy(protLbl).DescribedBy(protSub).
			Style(s.Width(s.Fill), stMono)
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

	// YAML Editor selection + built-in editor font size
	ui.Column().Style(stPanelCard, s.Gap(10)).Children(func() {
		ui.Text(a.t("prefs.yamlEditorHead")).Role(ui.RoleHeading).Level(3).Style(stHeadTxt)

		if supportsExternalEditors() {
			var edLbl, edSub ui.Element
			a.prefsSettingRow(8, func() {
				ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
					edLbl = ui.Text(a.t("prefs.yamlEditorLabel")).Style(s.FontSize(13), s.FontWeight(s.Medium))
					edSub = ui.Text(a.t("prefs.yamlEditorSub")).Style(stSmallMute)
				})
			}, func() {
				ui.Select(a.externalEditorLabel, a.editorSelectOptions).
					LabelledBy(edLbl).
					DescribedBy(edSub).
					Style(s.Width(190), s.Shrink(1)).
					OnChange(func() {
						a.externalEditor.Set(a.editorIDForLabel(a.externalEditorLabel.Peek()))
					})
				ui.Button(a.t("prefs.rescan")).Style(s.NoShrink(true)).OnClick(func() {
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

			ui.Divider()
		}

		var efLbl, efSub ui.Element
		a.prefsSettingRow(12, func() {
			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
				efLbl = ui.Text(a.t("prefs.editorFontLabel")).Style(s.FontSize(13), s.FontWeight(s.Medium))
				efSub = ui.Text(a.t("prefs.editorFontSub")).Style(stSmallMute)
			})
		}, func() {
			ui.Text(func() string {
				return fmt.Sprintf("%.1f px", a.editorFontSize.Get())
			}).Style(stMono, stSmallMute, s.Width(52), s.TextAlign(s.End), s.NoShrink(true))
			ui.Stepper(a.editorFontSize, 10, 20, 0.5).LabelledBy(efLbl).DescribedBy(efSub)
		})
	})

	// YAML & Helm Diff Defaults
	ui.Column().Style(stPanelCard).Children(func() {
		ui.Text(a.t("prefs.yamlDefaultsHead")).Role(ui.RoleHeading).Level(3).Style(stHeadTxt)

		ui.Checkbox(a.insp.wrap, a.t("prefs.softWrap")).OnChange(func() {
			w := a.insp.wrap.Peek()
			a.dialogs.yamlEdit.wrap.Set(w)
			a.dialogs.helmModal.wrap.Set(w)
			a.dialogs.yamlEdit.editor.SoftWrap = w
			a.dialogs.yamlEdit.editor.Refresh()
			a.dialogs.helmModal.valuesEditor.SoftWrap = w
			a.dialogs.helmModal.valuesEditor.Refresh()
		})

		ui.Checkbox(a.insp.clean, a.t("prefs.hideManaged"))
		ui.Checkbox(a.helmUI.diffExpand, a.t("prefs.expandDiff"))

		var diffLbl ui.Element
		a.prefsSettingRow(12, func() {
			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
				diffLbl = ui.Text(a.t("prefs.diffLayout")).Style(s.FontSize(13), s.FontWeight(s.Medium))
			})
		}, func() {
			ui.Segmented(a.helmUI.diffLayout, a.t("prefs.diffSplit"), a.t("prefs.diffUnified")).LabelledBy(diffLbl).Style(s.NoShrink(true))
		})
	})

	// Container Shell profile + Terminal font size
	if supportsInteractiveTerminal() {
		ui.Column().Style(stPanelCard, s.Gap(10)).Children(func() {
			ui.Text(a.t("prefs.podShellHead")).Role(ui.RoleHeading).Level(3).Style(stHeadTxt)
			var shLbl, shSub ui.Element
			a.prefsSettingRow(12, func() {
				ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
					shLbl = ui.Text(a.t("prefs.shellProfileLabel")).Style(s.FontSize(13), s.FontWeight(s.Medium))
					shSub = ui.Text(a.t("prefs.shellProfileSub")).Style(stSmallMute)
				})
			}, func() {
				ui.Select(a.exec.shell, validShellOptions).LabelledBy(shLbl).DescribedBy(shSub).Style(s.Width(170), s.NoShrink(true))
			})

			ui.Divider()

			var tfLbl, tfSub ui.Element
			a.prefsSettingRow(12, func() {
				ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
					tfLbl = ui.Text(a.t("prefs.termFontLabel")).Style(s.FontSize(13), s.FontWeight(s.Medium))
					tfSub = ui.Text(a.t("prefs.termFontSub")).Style(stSmallMute)
				})
			}, func() {
				ui.Text(func() string {
					return fmt.Sprintf("%.0f px", a.termFontSize.Get())
				}).Style(stMono, stSmallMute, s.Width(52), s.TextAlign(s.End), s.NoShrink(true))
				ui.Stepper(a.termFontSize, 10, 20, 1).LabelledBy(tfLbl).DescribedBy(tfSub)
			})
		})
	}
}

func (a *App) prefsAboutTab() {
	// Hero card with brand emblem, version badge, tagline, and quick links
	ui.Column().Style(stPanelCard, s.Gap(12)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(14)).Children(func() {
			ui.Image(iconBrand).AccessHidden(true).Style(s.Size(44, 44), s.NoShrink(true))
			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(4)).Children(func() {
				ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
					ui.Text(brand.Name).Role(ui.RoleHeading).Level(3).Style(stSecTitle)
					ui.Badge(brand.DisplayVersion())
				})
				ui.Text(a.t("prefs.aboutTagline")).Style(stMuted)
			})
		})

		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8), s.Wrap(true)).Children(func() {
			ui.Button(a.t("prefs.aboutCopy")).OnClick(func() {
				a.copyText(brand.FullVersionString(), a.t("prefs.aboutVersion"))
			})
			ui.Button(a.t("prefs.aboutCopyDiagnostics")).OnClick(func() {
				a.copyText(a.diagnosticsText(), a.t("prefs.aboutDiagnostics"))
			})
			ui.Button(a.t("prefs.aboutGitHub")).OnClick(func() {
				if a.uiCtx != nil {
					a.uiCtx.OpenURL(brand.RepoURL)
				}
			})
			ui.Button(a.t("prefs.aboutReleases")).OnClick(func() {
				if a.uiCtx != nil {
					a.uiCtx.OpenURL(brand.ReleasesURL)
				}
			})
		})
	})

	// Build metadata table
	commit := brand.CommitShort()
	if commit == "" {
		commit = "—"
	}
	built := brand.BuildTime()
	if built == "" {
		built = "—"
	}

	ui.Column().Style(stPanelCard, s.Gap(8)).Children(func() {
		ui.Text(a.t("prefs.aboutBuildHead")).Role(ui.RoleHeading).Level(3).Style(stHeadTxt)

		aboutRow := func(label, val string, mono bool) {
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(12)).Children(func() {
				ui.Text(label).Style(stMuted, s.Width(100), s.NoShrink(true))
				valStyle := s.Of(s.FontSize(12), s.Grow(1), s.MinWidth(0), s.SingleLine(true))
				if mono {
					valStyle = s.Of(stMono, s.Grow(1), s.MinWidth(0), s.SingleLine(true))
				}
				ui.Text(val).Style(valStyle).TooltipTruncated()
			})
		}

		aboutRow(a.t("prefs.aboutVersion"), brand.ShortVersion(), true)
		aboutRow(a.t("prefs.aboutCommit"), commit, true)
		aboutRow(a.t("prefs.aboutBuilt"), built, true)
		aboutRow(a.t("prefs.aboutRuntime"), brand.RuntimeInfo(), true)
		aboutRow(a.t("prefs.aboutLicense"), brand.License, false)
	})
}
