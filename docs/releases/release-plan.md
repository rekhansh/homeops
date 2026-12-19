# Release Plan & Milestones

This document outlines HomeOps's release channels, artifact targets, and milestone plan toward `v1.0.0`.

---

## 1. Release Channels & Versioning

HomeOps follows **Semantic Versioning (`vMAJOR.MINOR.PATCH`)**:

| Channel | Tag Format | Purpose |
| :--- | :--- | :--- |
| **Alpha / Preview** | `v0.x.y-alpha.N` | Early feature validation, cross-platform builds, and community feedback. |
| **Release Candidate** | `v0.x.y-rc.N` | Feature-frozen builds undergoing live E2E hardware & integration verification. |
| **Stable** | `v1.0.0+` | Production-ready releases with verified E2E matrix, signed artifacts, and SBOMs. |

---

## 2. Release Artifact Targets

Automated via `.github/workflows/release.yml` and `.goreleaser.yaml`:

| Target | Artifacts | Distribution |
| :--- | :--- | :--- |
| **Backend CLI & Daemon** (`homeops`, `homeopsd`) | Static binaries (`CGO_ENABLED=0`) for `linux/amd64`, `linux/arm64`, `linux/armv7`, `darwin/arm64`, `darwin/amd64`, `windows/amd64`, `windows/arm64` + SHA256 checksums | GitHub Releases |
| **Container Image** | Multi-arch image (`linux/amd64`, `linux/arm64`) with embedded Flutter Web UI | `ghcr.io/rekhansh/homeops` |
| **Flutter Desktop** | Windows installer/zip, macOS `.dmg`, Linux AppImage / `.deb` | GitHub Releases |
| **Flutter Mobile** | Android `.apk` (and planned `.aab` + iOS TestFlight) | GitHub Releases / App Stores (planned) |

---

## 3. Milestone Roadmap

### Milestone 1: `v0.1.0-alpha` — Core Control Plane & Docs Launch *(Current)*
* [x] Phases 0–6 core backend, SPI providers, and Flutter Desktop/Web UI implemented.
* [x] CI pipelines active (`backend-ci.yml`, `ui-ci.yml`, `catalog-validate.yml`, `docs-lint.yml`, `docs-site.yml`).
* [x] Landing page + per-integration docs + compatibility matrix published on GitHub Pages.
* [ ] Tag first public `v0.1.0-alpha` release with GoReleaser + GHCR image.

### Milestone 2: `v0.2.0-beta` — Live E2E Hardware & Provider Verification
* [ ] Complete live E2E verification on Raspberry Pi (`arm64`), Ubuntu (`amd64`), Windows 11, macOS, and TrueNAS/Unraid Docker mode.
* [ ] Promote `Unit-Tested` providers (`podman`, `wireguard`, `traefik`, `cloudflared`, `restic`, `oidc`, `ntfy`, `discord`) to **Tested & Working** in the [Compatibility Matrix](../compatibility/matrix.md).
* [ ] Publish signed Android APK release builds.

### Milestone 3: `v1.0.0` — General Availability
* [ ] Signed desktop installers (Windows Authenticode / macOS notarization) and Cosign + SLSA/SBOM supply-chain attestation.
* [ ] Expanded DNS & Notifier providers (see [Pending & Planned Integrations](../integrations/planned.md)).
* [ ] Upgrade & migration stability guarantees across `homeops.db` and `secrets.enc`.

---

## Related Docs

* [Project Roadmap](../development/roadmap.md)
* [CI/CD & Releases](../development/ci-cd-and-releases.md)
* [Known Bugs & Limitations](known-bugs.md)
