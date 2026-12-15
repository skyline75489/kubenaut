package app

import (
	"fmt"
	"strings"
	"time"

	"github.com/skyline75489/kubenaut/internal/kube"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// cmAllKeysSentinel is an internal non-localized sentinel stored in a.insp.cmSelectedKey
// when the user chooses to view all ConfigMap keys together. Storing a sentinel
// instead of the localized "All keys (N)" string ensures language switches and
// live Watch key-count changes never lose the user's selection.
const cmAllKeysSentinel = "\x00all"

type cmEntriesSnap struct {
	raw     string
	entries []kube.ConfigMapEntry
}

type cmCertSnap struct {
	key   string
	val   string
	certs []kube.TLSCertInfo
}

type cmInspectorState struct {
	entriesMemo *ui.Memo[*cmEntriesSnap]
	certsMemo   *ui.Memo[*cmCertSnap]
	a           *App
}

func (a *App) newCMInspectorState() *cmInspectorState {
	st := &cmInspectorState{a: a}
	st.entriesMemo = ui.NewMemoFunc(func() *cmEntriesSnap {
		ins := a.inspector.Get()
		if !ins.Open || ins.Kind != "ConfigMap" || ins.RawJSON == "" {
			return &cmEntriesSnap{}
		}
		return &cmEntriesSnap{
			raw:     ins.RawJSON,
			entries: kube.ExtractConfigMapEntries(ins.RawJSON),
		}
	}, func(x, y *cmEntriesSnap) bool {
		return x != nil && y != nil && x.raw == y.raw && len(x.entries) == len(y.entries)
	})

	// Keep cmSelectedKey aligned to a valid key whenever a ConfigMap's data loads or changes.
	ui.Effect(func() {
		entries := st.entriesMemo.Get().entries
		if len(entries) == 0 {
			if a.insp.cmSelectedKey.Peek() != "" {
				a.insp.cmSelectedKey.Set("")
			}
			return
		}
		cur := a.insp.cmSelectedKey.Peek()
		if cur == cmAllKeysSentinel && len(entries) > 1 {
			return
		}
		for _, e := range entries {
			if e.Key == cur {
				return
			}
		}
		a.insp.cmSelectedKey.Set(entries[0].Key)
		a.insp.cmCertViewMode.Set(0)
	})

	st.certsMemo = ui.NewMemoFunc(func() *cmCertSnap {
		ins := a.inspector.Get()
		if !ins.Open || ins.Kind != "ConfigMap" || activeInspectorTabKind(ins, a.insp.tab.Get()) != tabKindData {
			return &cmCertSnap{}
		}
		entry := st.activeEntry()
		if entry == nil || entry.Binary || !kube.IsCertificateKeyName(entry.Key) {
			return &cmCertSnap{}
		}
		// Best-effort X.509 parsing: silently returns empty on non-cert PEMs (keys/CSRs/invalid).
		certs, err := kube.ParsePEMCertificates(entry.Key, []byte(entry.Value), time.Now())
		if err != nil || len(certs) == 0 {
			return &cmCertSnap{key: entry.Key, val: entry.Value}
		}
		return &cmCertSnap{key: entry.Key, val: entry.Value, certs: certs}
	}, func(x, y *cmCertSnap) bool {
		return x != nil && y != nil && x.key == y.key && x.val == y.val && len(x.certs) == len(y.certs)
	})

	return st
}

func (st *cmInspectorState) activeEntry() *kube.ConfigMapEntry {
	entries := st.entriesMemo.Get().entries
	if len(entries) == 0 {
		return nil
	}
	sel := st.a.insp.cmSelectedKey.Get()
	if len(entries) > 1 && sel == cmAllKeysSentinel {
		return nil
	}
	for i := range entries {
		if entries[i].Key == sel {
			return &entries[i]
		}
	}
	return &entries[0]
}

func (st *cmInspectorState) isCertCardView() bool {
	ins := st.a.inspector.Get()
	if !ins.Open || ins.Kind != "ConfigMap" || activeInspectorTabKind(ins, st.a.insp.tab.Get()) != tabKindData {
		return false
	}
	return len(st.certsMemo.Get().certs) > 0 && st.a.insp.cmCertViewMode.Get() == 0
}

func (st *cmInspectorState) displayLabel() string {
	entries := st.entriesMemo.Get().entries
	sel := st.a.insp.cmSelectedKey.Get()
	if sel == cmAllKeysSentinel {
		return st.a.tf("insp.cm.allKeys", len(entries))
	}
	return sel
}

func (a *App) inspectorConfigMapBar(cm *cmInspectorState) {
	ui.Show(func() bool {
		ins := a.inspector.Get()
		return ins.Kind == "ConfigMap" && activeInspectorTabKind(ins, a.insp.tab.Get()) == tabKindData && len(cm.entriesMemo.Get().entries) > 0
	}, func() {
		ui.Row().Style(stInspSubBar).Children(func() {
			ui.Text(a.t("insp.cm.key")).Style(stSmallMute, s.NoShrink(true))

			selectCMKey := func(k string) {
				a.insp.cmSelectedKey.Set(k)
				a.insp.cmCertViewMode.Set(0)
				a.insp.cmKeyPickerOpen.Set(false)
				a.insp.editor.ScrollTo(0)
			}

			keyAnchor := ui.Button("").
				Label(func() string {
					return a.t("a11y.cmKeySelect") + ": " + cm.displayLabel()
				}).
				HasPopup(ui.PopupListBox).
				Expanded(a.insp.cmKeyPickerOpen).
				Style(s.MinWidth(140), s.MaxWidth(320), s.Shrink(1)).
				OnClick(func() {
					next := !a.insp.cmKeyPickerOpen.Peek()
					if next {
						a.insp.cmKeySearch.Set("")
					}
					a.insp.cmKeyPickerOpen.Set(next)
				}).
				Children(func() {
					ui.Row().Style(s.Align(s.Center), s.Gap(6), s.MinWidth(0)).Children(func() {
						ui.Text(cm.displayLabel).Style(s.FontSize(12), s.FontWeight(s.Medium), s.SingleLine(true), s.MinWidth(0), s.Grow(1)).TooltipTruncated()
						ui.Show(func() bool { return len(cm.entriesMemo.Get().entries) > 1 }, func() {
							ui.Badge(func() string { return fmt.Sprintf("%d", len(cm.entriesMemo.Get().entries)) })
						})
						ui.Icon(iconChevronDown).AccessHidden(true).Style(s.Size(12, 12), s.TextColor(s.Palette.TextMuted), s.NoShrink(true))
					})
				})

			ui.Popover(keyAnchor, a.insp.cmKeyPickerOpen, func(panel ui.Element) {
				panel.Label(a.t("a11y.cmKeySelect")).Style(
					s.Width(340),
					s.MaxWidth(s.Percent(90)),
					s.Padding(8),
					s.Gap(6),
					s.Radius(10),
					s.Background(s.Palette.Surface),
					s.BorderWidth(1),
					s.BorderColor(s.Palette.Border),
				)

				ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
					// Search box when ConfigMap has many keys (> 8)
					ui.Show(func() bool { return len(cm.entriesMemo.Get().entries) > 8 }, func() {
						a.searchField(a.insp.cmKeySearch, a.t("insp.cm.filterPh"), a.t("a11y.cmKeySelect"), s.Width(s.Fill))
					})

					filteredEntries := func() []kube.ConfigMapEntry {
						all := cm.entriesMemo.Get().entries
						q := strings.ToLower(strings.TrimSpace(a.insp.cmKeySearch.Get()))
						if q == "" {
							return all
						}
						out := make([]kube.ConfigMapEntry, 0, min(len(all), 32))
						for _, e := range all {
							if strings.Contains(strings.ToLower(e.Key), q) {
								out = append(out, e)
							}
						}
						return out
					}

					// Pinned "All keys (N)" option when >1 key and search is empty
					ui.Show(func() bool {
						return len(cm.entriesMemo.Get().entries) > 1 && strings.TrimSpace(a.insp.cmKeySearch.Get()) == ""
					}, func() {
						allLbl := func() string { return a.tf("insp.cm.allKeys", len(cm.entriesMemo.Get().entries)) }
						isAll := func() bool { return a.insp.cmSelectedKey.Get() == cmAllKeysSentinel }
						chooseAll := func() { selectCMKey(cmAllKeysSentinel) }
						ui.Row().
							Role(ui.RoleOption).
							Focusable().
							AccessSelected(isAll).
							Style(s.Dynamic(func() s.Attr {
								if isAll() {
									return s.Of(stNavAct, s.Padding(6, 8))
								}
								return s.Of(stNavItem, s.Padding(6, 8))
							})).
							OnClick(chooseAll).
							OnKey(onActivateKey(chooseAll)).
							Children(func() {
								ui.Text(allLbl).Style(s.FontSize(12), s.FontWeight(s.Medium), s.SingleLine(true), s.Grow(1))
								ui.Show(isAll, func() {
									ui.Icon(iconCheck).AccessHidden(true).Style(s.Size(14, 14), s.TextColor(s.Palette.AccentText), s.NoShrink(true))
								})
							})
					})

					ui.Show(func() bool { return len(filteredEntries()) > 0 }, func() {
						ui.ScrollView().Style(s.Width(s.Fill), s.MaxHeight(280)).Children(func() {
							ui.Column().
								Role(ui.RoleListBox).
								Label(a.t("a11y.cmKeySelect")).
								FocusGroup(ui.Vertical).
								Style(s.Width(s.Fill), s.Gap(2)).
								Children(func() {
									ui.For(filteredEntries, func(e kube.ConfigMapEntry) string { return e.Key }, func(e kube.ConfigMapEntry) {
										keyName := e.Key
										isSel := func() bool { return a.insp.cmSelectedKey.Get() == keyName }
										choose := func() { selectCMKey(keyName) }
										hint := formatByteSize(e.Size)
										if e.Binary {
											hint = "bin · " + hint
										} else if kube.IsCertificateKeyName(e.Key) {
											hint = "PEM · " + hint
										} else if _, lbl := detectDataLanguage(e.Key, ""); lbl != "" {
											hint = lbl + " · " + hint
										}
										ui.Row().
											Role(ui.RoleOption).
											Focusable().
											AccessSelected(isSel).
											Style(s.Dynamic(func() s.Attr {
												if isSel() {
													return s.Of(stNavAct, s.Padding(6, 8))
												}
												return s.Of(stNavItem, s.Padding(6, 8))
											})).
											OnClick(choose).
											OnKey(onActivateKey(choose)).
											Children(func() {
												ui.Text(keyName).Style(s.FontSize(12), s.SingleLine(true), s.MinWidth(0), s.Grow(1)).TooltipTruncated()
												ui.Text(hint).Style(s.FontSize(10), s.SingleLine(true), s.NoShrink(true), s.Dynamic(func() s.Attr {
													if isSel() {
														return s.TextColor(s.Palette.AccentText)
													}
													return s.TextColor(s.Palette.TextMuted)
												}))
												ui.Show(isSel, func() {
													ui.Icon(iconCheck).AccessHidden(true).Style(s.Size(14, 14), s.TextColor(s.Palette.AccentText), s.NoShrink(true))
												})
											})
									})
								})
						})
					}, func() {
						ui.Column().Style(s.Width(s.Fill), s.Padding(12, 8), s.Align(s.Center)).Children(func() {
							ui.Text(a.t("insp.cm.noMatch")).Style(stMuted)
						})
					})
				})
			})

			// Subtle detected format / size tip
			metaTip := func() string {
				e := cm.activeEntry()
				if e == nil {
					return ""
				}
				if certs := cm.certsMemo.Get().certs; len(certs) > 0 {
					return a.tf("insp.cm.certCount", len(certs))
				}
				if e.Binary {
					return a.tf("insp.cm.binaryNote", formatByteSize(e.Size))
				}
				_, langLabel := detectDataLanguage(e.Key, e.Value)
				sz := formatByteSize(e.Size)
				if langLabel != "" {
					return langLabel + " · " + sz
				}
				return sz
			}
			ui.Show(func() bool { return metaTip() != "" }, func() {
				subtlePill(metaTip, nil)
			})

			ui.Spacer()

			// Best-effort Certificate / Raw PEM toggle when a .pem/.crt key parses as X.509
			ui.Show(func() bool { return len(cm.certsMemo.Get().certs) > 0 }, func() {
				ui.Segmented(a.insp.cmCertViewMode, a.t("insp.cm.viewCert"), a.t("insp.cm.viewRaw"))
			})
		})
	})
}
