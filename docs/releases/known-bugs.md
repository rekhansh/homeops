# Known Bugs & Limitations

This page tracks known issues, platform-specific limitations, and current workarounds in HomeOps.

> Found a new bug? Please report it via the [GitHub Bug Report template](https://github.com/rekhansh/homeops/issues/new?template=bug_report.yml).

---

## 1. Platform & Runtime Limitations

### Docker Container Mode: Missing `HOMEOPS_HOST_DATA_DIR`
* **Symptom:** Sibling containers deployed by `homeopsd` fail to mount volumes or mount empty directories when HomeOps itself runs inside Docker.
* **Cause:** Sibling containers are spawned by the host Docker daemon, which resolves bind-mount paths relative to the **host** filesystem, not the container's `/data` path.
* **Workaround:** Always set `HOMEOPS_IN_CONTAINER=true` and `HOMEOPS_HOST_DATA_DIR=/absolute/host/path` in `deploy/docker/compose.yaml`.

### Windows: Docker Desktop Named Pipe & Firewall Prompts
* **Symptom:** `homeops preflight` reports Docker unreachable on Windows, or LAN/mobile clients cannot reach `:8080`.
* **Cause:** Docker Desktop is stopped, or Windows Defender Firewall blocks inbound TCP `:8080` on a Public network profile.
* **Workaround:** Ensure Docker Desktop is running (`\\.\pipe\docker_engine` available) and set the active network profile to **Private** (or allow `homeopsd.exe` on TCP `8080`). See [Troubleshooting](../guides/troubleshooting.md).

### `.home.arpa` LAN HTTPS Resolution
* **Symptom:** `https://<app>.home.arpa` does not resolve from phones or other LAN devices.
* **Cause:** `.home.arpa` requires either local DNS/split-DNS (e.g., AdGuard Home / Pi-hole / router DNS rewrite) or hosts-file entries on client devices.
* **Workaround:** Add a wildcard rewrite `*.home.arpa -> <homelab-lan-ip>` in your local DNS server, or use **Tailscale Private** mode with MagicDNS.

---

## 2. Integration-Specific Known Issues

### External CLI Dependencies (`restic`, `wg`, `cloudflared`, `tailscale`)
* **Issue:** Providers that wrap external host CLIs (`restic`, `wireguard`, `cloudflared`, `tailscale`) report `Degraded` in `HealthCheck` if the corresponding binary is not installed on the host `PATH` (or inside the container).
* **Workaround:** Install the required CLI on the host OS, or use the official container mode / sidecar setup.

### WireGuard (`wireguard`) Privilege Requirements
* **Issue:** `wg show <interface>` may fail with permission denied when `homeopsd` runs as an unprivileged user on Linux.
* **Workaround:** Grant `CAP_NET_ADMIN` to the `homeopsd` service or configure sudoers for `wg show`.

### Podman Rootless Privileged Ports
* **Issue:** Binding ports `< 1024` (e.g. `80`, `443`) directly in rootless Podman fails by default on Linux.
* **Workaround:** Use high host ports behind Caddy/Traefik, or lower `net.ipv4.ip_unprivileged_port_start=80` via `sysctl`.

---

## 3. UI & Mobile Packaging Limitations

### iOS Release Signing
* **Issue:** CI (`ui-ci.yml`) currently validates an **unsigned** iOS build (`flutter build ios --no-codesign`) because Apple Developer signing certificates are not configured in public CI.
* **Workaround:** Build and sign locally with Xcode or use the **Embedded Web UI** (`http://<tailscale-ip>:8080`) on iOS/iPadOS until TestFlight distribution is enabled.

### Android APK Signing
* **Issue:** CI runs `flutter build apk --debug` as a smoke check; signed release APKs/AABs require a release keystore.
* **Workaround:** Use the debug APK or Embedded Web UI until signed mobile releases are published.

---

## Related Docs

* [Troubleshooting Guide](../guides/troubleshooting.md)
* [Release Plan](release-plan.md)
* [OS & Integration Compatibility Matrix](../compatibility/matrix.md)
