# GitHub CI/CD, Releases & Open-Source Packaging

`homeops` uses **GitHub Actions** and **GitHub Container Registry (`ghcr.io`)** to build, test, and distribute cross-platform binaries, container images, desktop apps, and mobile packages automatically from tags and pull requests.

---

## 1. GitHub Actions Workflows (`.github/workflows/`)

| Workflow File | Trigger | Responsibilities |
| :--- | :--- | :--- |
| `backend-ci.yml` | PRs & `main` (`backend/**`, `contracts/**`) | `go test -race ./...`, `go vet`, linter (`golangci-lint`), and `CGO_ENABLED=0` cross-build verification (`linux/amd64`, `linux/arm64`, `darwin/arm64`, `windows/amd64`) |
| `ui-ci.yml` | PRs & `main` (`ui/**`, `contracts/**`) | `flutter analyze`, `flutter test`, desktop build smoke checks (Linux/macOS/Windows runners) |
| `catalog-validate.yml` | PRs (`catalog/**`) | Validates every `manifest.yaml` against JSON Schema, verifies `compose.template.yaml` syntax, and checks multi-arch image tags |
| `docs-lint.yml` | PRs (`docs/**`, `*.md`) | Checks broken relative markdown links and formatting |
| `release.yml` | Git tag `v*.*.*` | Runs full release matrix: GoReleaser, GHCR multi-arch container images, Flutter desktop/mobile installers, checksums, and GitHub Release notes |

---

## 2. Release Artifacts & Distribution Matrix

Every tagged release (`vX.Y.Z`) publishes reproducible artifacts onto **GitHub Releases** and **GHCR**:

### A. Go Binaries & Installers (via GoReleaser — `.goreleaser.yaml`)
* `homeops_<version>_linux_amd64.tar.gz` / `.deb` / `.rpm`
* `homeops_<version>_linux_arm64.tar.gz` / `.deb` (Raspberry Pi 4/5 & ARM64 servers)
* `homeops_<version>_linux_armv7.tar.gz`
* `homeops_<version>_darwin_arm64.tar.gz` & `darwin_amd64.tar.gz` (plus optional Homebrew tap formula update)
* `homeops_<version>_windows_amd64.zip` & `windows_arm64.zip`
* `checksums.txt` (SHA-256) + Cosign signature & SBOM (`syft` / `cyclonedx`, Phase 6)

### B. Multi-Arch Container Images (`ghcr.io/<org>/homeops`)
Built with `docker/setup-qemu-action` + `docker/build-push-action`:
* Platforms: `linux/amd64`, `linux/arm64`, `linux/arm/v7`
* Tags: `vX.Y.Z`, `vX.Y`, `latest` (for stable releases) and `edge` (from `main`)
* Bundles `homeopsd`, `homeops` CLI, and the embedded **Flutter Web** build (`flutter build web`).

### C. Flutter Desktop & Mobile Clients (GitHub Matrix Runners)
* **Windows (`windows-latest`):** Portable `.zip` + installer (`.exe` / MSIX), optionally bundling `homeopsd.exe` for 1-click single-PC setup.
* **macOS (`macos-latest`):** Universal `.dmg` / `.app` bundle (signed/notarized when Apple Developer secrets are configured).
* **Linux (`ubuntu-latest`):** `.AppImage` and `.deb` / `.tar.gz`.
* **Android (`ubuntu-latest`):** `.apk` (direct sideload for homelab users) + `.aab`.
* **iOS (`macos-latest`):** CI build validation + TestFlight / IPA export when signing secrets are present.

---

## 3. Open-Source Repository Standards

To keep `homeops` welcoming for contributors and safe for self-hosters:
* **License:** Permissive open-source license (`Apache-2.0` or `MIT` — defined in root `LICENSE`).
* **Community Health Files:**
  * `CONTRIBUTING.md` — local dev setup, provider/catalog PR guide, testing rules.
  * `SECURITY.md` — responsible vulnerability disclosure policy (critical for a daemon managing Docker, DNS tokens, and Tailscale).
  * `CODE_OF_CONDUCT.md` — community behavior expectations.
  * `.github/ISSUE_TEMPLATE/` (`bug_report.yml`, `feature_request.yml`, `app_request.yml`) & `PULL_REQUEST_TEMPLATE.md`.
* **Dependabot / Renovate:** `.github/dependabot.yml` to keep Go modules, Flutter dependencies, GitHub Actions, and catalog image pins up to date.
