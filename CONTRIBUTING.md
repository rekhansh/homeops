# Contributing to homeops

Thank you for helping build **homeops**! Whether you are adding a new infrastructure provider, submitting a 1-click catalog app, designing a theme pack, or improving docs, this guide explains how to contribute cleanly.

---

## Ways to Contribute

1. **Add an App to the Catalog (No Go/Dart needed):**
   * Follow [App Catalog Spec](docs/specs/app-catalog-spec.md) to add `catalog/apps/<app-id>/manifest.yaml` and `compose.template.yaml`.
   * Include accurate architecture tags (`linux/amd64`, `linux/arm64`) and health checks.
2. **Add a Dashboard Widget or Theme Pack (No Go/Dart needed):**
   * See [Theming & Widgets](docs/ui/theming-and-widgets.md) for `widget.yaml` and `theme.json` formats.
3. **Add a Go Provider (`DNS`, `Runtime`, `RemoteAccess`, `Backup`, `Notifier`, `AI`, etc.):**
   * Follow Tier 1 in [Extensibility Guide](docs/development/extensibility-guide.md) and [Providers & Interfaces](docs/architecture/providers-and-interfaces.md).
   * Keep `CGO_ENABLED=0` compatibility and include a JSON Schema (`ConfigSchema`) so the Flutter UI auto-generates settings forms.
4. **Contribute to the Flutter UI or Go Core:**
   * Keep UI changes strictly decoupled from orchestration logic (communicate only via [API Contract](docs/specs/api-contract.md)).

---

## Architecture Guardrails for Pull Requests

* **Cross-OS first:** Avoid OS-specific assumptions outside `backend/internal/platform/`. Test path handling on Linux, macOS, Windows, and container mode (`HOMEOPS_HOST_DATA_DIR`).
* **No provider-to-provider imports:** Only the orchestration engine coordinates providers.
* **Never log secrets:** Use `SecretReader` and mark secret fields with `"format": "secret"` in provider schemas.
* **No lock-in:** Deployed apps must always produce readable, standard `compose.yaml` + `.env` files.

---

## Pull Request Checklist

* [ ] Documentation updated if interfaces, API contracts, or specs changed
* [ ] Unit/contract tests added (`go test ./...` / `flutter test`)
* [ ] Multi-OS build compatibility preserved (`CGO_ENABLED=0`)
* [ ] Referenced issues linked in the PR description

---

## Useful Docs

* [Project Roadmap](docs/development/roadmap.md)
* [CI/CD & Releases](docs/development/ci-cd-and-releases.md)
* [Repository Structure](docs/development/repo-structure.md)
