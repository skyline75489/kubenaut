package app

import (
	"fmt"
	"strings"
	"time"

	"github.com/skyline75489/kubenaut/internal/kube"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func formatTLSCertsForCopy(certs []kube.TLSCertInfo) string {
	if len(certs) == 0 {
		return "(no certificates)"
	}
	var sb strings.Builder
	for i, c := range certs {
		if i > 0 {
			sb.WriteString("\n")
		}
		fmt.Fprintf(&sb, "[%s #%d] %s (%s)\n", c.SourceKey, c.ChainIndex+1, c.Subject, c.Status)
		fmt.Fprintf(&sb, "Issuer:      %s\n", c.Issuer)
		if len(c.DNSNames) > 0 || len(c.IPAddresses) > 0 {
			sans := append(append([]string(nil), c.DNSNames...), c.IPAddresses...)
			fmt.Fprintf(&sb, "SANs:        %s\n", strings.Join(sans, ", "))
		}
		fmt.Fprintf(&sb, "Validity:    %s -> %s (%dd)\n", c.NotBefore.Format("2006-01-02 15:04 UTC"), c.NotAfter.Format("2006-01-02 15:04 UTC"), c.DaysRemaining)
		fmt.Fprintf(&sb, "Key:         %s (%s)\n", c.KeyAlgorithm, c.SignatureAlg)
		fmt.Fprintf(&sb, "Serial:      %s\n", c.SerialNumber)
		fmt.Fprintf(&sb, "SHA-256:     %s\n", c.FingerprintSHA256)
	}
	return sb.String()
}

func (a *App) inspectorTLSCertTab() {
	type certParseResult struct {
		raw   string
		certs []kube.TLSCertInfo
		err   string
	}
	parsed := ui.NewMemoFunc(func() *certParseResult {
		raw := a.inspector.Get().RawJSON
		if strings.TrimSpace(raw) == "" {
			return &certParseResult{}
		}
		certs, err := kube.ParseTLSSecretCertificates(raw, time.Now())
		res := &certParseResult{raw: raw, certs: certs}
		if err != nil {
			res.err = err.Error()
		}
		return res
	}, func(a, b *certParseResult) bool {
		return a != nil && b != nil && a.raw == b.raw && a.err == b.err && len(a.certs) == len(b.certs)
	})

	ui.Show(func() bool { return a.insp.rawLoading.Get() && a.inspector.Get().RawJSON == "" }, func() {
		ui.Column().Role(ui.RoleStatus).Busy(true).Style(stCodeBox, s.Align(s.Center), s.Justify(s.Center), s.Gap(8)).Children(func() {
			ui.Spinner().Label(a.t("loading.formatting")).Style(s.Size(20, 20))
			ui.Text(a.t("loading.formatting")).Style(stMuted)
		})
	}, func() {
		ui.Show(func() bool { return parsed.Get().err != "" }, func() {
			ui.Column().Style(stCodeBox, s.Align(s.Center), s.Justify(s.Center), s.Gap(8)).Children(func() {
				ui.Icon(iconWarning).AccessHidden(true).Style(s.Size(20, 20), s.TextColor(s.Palette.Danger))
				ui.Text(func() string { return a.tf("insp.cert.parseErr", parsed.Get().err) }).
					Role(ui.RoleAlert).Style(s.TextColor(s.Palette.Danger), s.FontSize(12))
			})
		}, func() {
			ui.Show(func() bool { return len(parsed.Get().certs) > 0 }, func() {
				a.renderTLSCertCards(func() []kube.TLSCertInfo { return parsed.Get().certs })
			}, func() {
				ui.Column().Style(stCodeBox, s.Align(s.Center), s.Justify(s.Center), s.Gap(8)).Children(func() {
					ui.Icon(iconSecrets).AccessHidden(true).Style(s.Size(22, 22), s.TextColor(s.Palette.TextMuted))
					ui.Text(a.t("insp.cert.empty")).Style(stMuted)
				})
			})
		})
	})
}

func (a *App) renderTLSCertCards(certsFn func() []kube.TLSCertInfo) {
	ui.ScrollView().Style(s.Width(s.Fill), s.Grow(1)).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.Gap(8), s.Padding(2, 0)).Children(func() {
			ui.For(certsFn,
				func(c kube.TLSCertInfo) string {
					return fmt.Sprintf("%s:%d:%s", c.SourceKey, c.ChainIndex, c.FingerprintSHA256)
				},
				func(c kube.TLSCertInfo) {
					statusCol := s.Palette.Success
					statusLabel := a.tf("insp.cert.validDays", c.DaysRemaining)
					switch c.Status {
					case "Expired":
						statusCol = s.Palette.Danger
						ago := -c.DaysRemaining
						if ago < 0 {
							ago = 0
						}
						statusLabel = a.tf("insp.cert.expiredDays", ago)
					case "Expiring Soon":
						statusCol = s.Palette.Warning
						statusLabel = a.tf("insp.cert.expiringDays", c.DaysRemaining)
					case "Not Yet Valid":
						statusCol = s.Palette.Warning
						statusLabel = a.t("insp.cert.notYetValid")
					}

					roleLabel := a.t("insp.cert.roleLeaf")
					if c.IsCA {
						if c.SelfSigned {
							roleLabel = a.t("insp.cert.roleRootCA")
						} else {
							roleLabel = a.t("insp.cert.roleIntermediate")
						}
					} else if c.ChainIndex > 0 {
						roleLabel = a.t("insp.cert.roleIntermediate")
					}

					metaRow := func(label, val string) {
						ui.Row().Style(s.Width(s.Fill), s.Align(s.Start), s.Gap(10)).Children(func() {
							ui.Text(label).Style(stSmallMute, s.Width(108), s.NoShrink(true))
							ui.Text(val).Selectable().Style(stMono, s.FontSize(11.5), s.Grow(1))
						})
					}

					ui.Column().Style(stPanelCard, s.Gap(6)).Children(func() {
						ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
							ui.Badge(fmt.Sprintf("%s · %s", roleLabel, c.SourceKey))
							ui.Text(c.Subject).Selectable().Style(s.FontSize(13), s.FontWeight(s.Semibold), s.SingleLine(true), s.Grow(1)).TooltipTruncated()
							statusPill(statusLabel, statusCol)
							fp := c.FingerprintSHA256
							inspIconButton(iconCopy, a.t("insp.cert.copyFingerprint"), a.t("insp.cert.copyFingerprint"), func() {
								a.copyText(fp, "SHA-256 Fingerprint")
							})
						})

						issuerVal := c.Issuer
						if c.SelfSigned {
							issuerVal += " (" + a.t("insp.cert.selfSigned") + ")"
						}
						metaRow(a.t("insp.cert.issuer"), issuerVal)

						sans := append(append([]string(nil), c.DNSNames...), c.IPAddresses...)
						if len(sans) > 0 {
							metaRow(a.t("insp.cert.sans"), strings.Join(sans, ", "))
						}
						metaRow(a.t("insp.cert.validity"), fmt.Sprintf("%s  →  %s",
							c.NotBefore.Format("2006-01-02 15:04 UTC"),
							c.NotAfter.Format("2006-01-02 15:04 UTC"),
						))
						metaRow(a.t("insp.cert.keyAlg"), fmt.Sprintf("%s · %s", c.KeyAlgorithm, c.SignatureAlg))
						metaRow(a.t("insp.cert.serial"), c.SerialNumber)
						metaRow(a.t("insp.cert.sha256"), c.FingerprintSHA256)
					})
				},
			)
		})
	})
}
