# Code Signing & Release Verification Policy

This document explains how official **Kubenaut** release artifacts are built, who is authorized to approve releases, how Kubenaut handles network privacy, and how users can verify any downloaded binary or installer.

## Build Origin

All official Kubenaut releases are built exclusively from source on GitHub-hosted Actions runners via [`.github/workflows/release.yml`](.github/workflows/release.yml) and published directly to [GitHub Releases](https://github.com/skyline75489/kubenaut/releases). No release binaries are built on personal developer machines.

## Team Roles

Kubenaut is maintained by [@skyline75489](https://github.com/skyline75489), who serves as author, reviewer, and release approver:

- **Authors / Committers**: [@skyline75489](https://github.com/skyline75489) and external open-source contributors submitting pull requests.
- **Reviewers**: [@skyline75489](https://github.com/skyline75489) reviews all external pull requests prior to merge.
- **Approvers**: [@skyline75489](https://github.com/skyline75489) manually initiates and approves every official release tag.

Multi-factor authentication (MFA) is enforced on maintainer repository access.

## Release Artifacts & Verification

Every official release publishes:

- **Windows**: NSIS installer (`kubenaut-setup-<version>-<arch>.exe`) and portable archive (`kubenaut_<version>_windows_<arch>.zip`) for `amd64` and `arm64`.
- **Linux**: Debian/Ubuntu `.deb`, Fedora/RHEL/openSUSE `.rpm`, and portable `.tar.gz` packages for `amd64` and `arm64`.
- **macOS**: Archives (`kubenaut_<version>_darwin_<arch>.tar.gz`) for `arm64` and `amd64`.
- **Integrity & Provenance**: `checksums.txt` (SHA-256) and cryptographically signed **SLSA v1.0 Build Provenance Attestations** issued via Sigstore and stored in GitHub's Attestations API.

> **Current OS code-signing status:** Windows Authenticode and macOS Apple Developer notarization certificates are not yet active. Until OS-level code signing is enabled, Windows SmartScreen or macOS Gatekeeper may display an unverified-publisher prompt on first launch. Always verify downloads using the SLSA provenance attestation and SHA-256 checksums below.

### Verifying a Download

1. **Verify SLSA Build Provenance** (confirms the exact file was built by GitHub Actions from `skyline75489/kubenaut` without tampering):

   ```bash
   gh attestation verify <downloaded-file> --repo skyline75489/kubenaut
   ```

2. **Verify SHA-256 Checksum**:

   ```bash
   sha256sum --check --ignore-missing checksums.txt
   ```

   On Windows PowerShell:

   ```powershell
   Get-FileHash .\kubenaut-setup-<version>-amd64.exe -Algorithm SHA256
   ```

## Privacy Policy

This program will not transfer any information to other networked systems unless specifically requested or configured by the user.

Specifically, Kubenaut collects no telemetry, analytics, or crash reports. Network connections are made only to:

- Kubernetes API servers explicitly configured in the user's kubeconfig files (or imported by the user).
- Helm chart repositories (HTTP/OCI) explicitly added or queried by the user.
- External URLs explicitly opened by the user (for example, opening a local port-forward address or clicking repository links in *Preferences → About*).

## License & Source

Kubenaut is open source under the [Apache License 2.0](LICENSE) with no proprietary components. The complete source code and release pipeline are publicly auditable at <https://github.com/skyline75489/kubenaut>.
