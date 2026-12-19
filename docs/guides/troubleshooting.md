# Troubleshooting Guide

Common setup and runtime issues with exact fixes across Windows, macOS, Linux, Docker, and Tailscale.

---

## 1. Container Runtime Not Detected (`container_runtime` Preflight Failed)

* **Cause:** Docker Engine, Docker Desktop, or Podman is stopped, or `docker.sock` is not mounted when running `homeopsd` in a container.
* **Fix:**
  * **Windows / macOS:** Launch **Docker Desktop** (or **Podman** / OrbStack) and click **Re-check** on Dashboard.
  * **Linux:** Start Docker and ensure the user running `homeopsd` can access `/var/run/docker.sock`:
    ```bash
    sudo systemctl enable --now docker
    sudo usermod -aG docker $USER
    ```
  * **Container mode:** Mount `-v /var/run/docker.sock:/var/run/docker.sock` and set `HOMEOPS_HOST_DATA_DIR` matching your `/data` mount.

---

## 2. Direct Port Works on `localhost`, But `https://<app>.home.arpa` Doesn't Open

* **Cause:** Browser cannot resolve `*.home.arpa` or Caddy is not running on ports `80/443`.
* **Fix:**
  1. Open **App Detail → Access & Route** → check **Local DNS / Hosts Entry** and click **Add to Hosts** (or copy the Administrator PowerShell / `sudo` command to add `127.0.0.1 <app>.home.arpa` to your hosts file).
  2. Start Caddy against HomeOps's generated config:
     ```powershell
     caddy run --config "<dataRoot>\ingress\Caddyfile"
     ```
  3. Trust HomeOps's Local CA certificate if you want green-padlock HTTPS (see [Local CA & TLS Guide](local-ca-and-tls.md)), or switch the app to **Direct Port** (`no_domain`).

---

## 3. Wi-Fi Devices Cannot Open `http://<lan-ip>:<port>`

* **Cause:** Container bound only `127.0.0.1`, Windows Firewall blocks the port, or `homeopsd` is bound to `127.0.0.1:8080`.
* **Fix:**
  1. Switch the app's access mode to **Wi-Fi / LAN** (`wifi_lan`) and save—HomeOps automatically starts its LAN TCP bridge if needed.
  2. In **App Detail → Access & Route → Wi-Fi IP & Port Setup**, click **Test Wi-Fi Port**.
  3. Click **Add Firewall Rule** in the UI (or run the shown command in **PowerShell as Administrator** to allow both `Private` and `Public` profiles):
     ```powershell
     New-NetFirewallRule -DisplayName "HomeOps WiFi <app>" -Direction Inbound -Protocol TCP -LocalPort <port>,8080 -Action Allow -Profile Private,Public
     ```
  4. If opening HomeOps itself (`:8080`) over Wi-Fi (rather than Tailscale), start `homeopsd` with `$env:HOMEOPS_ADDR = "0.0.0.0:8080"`. *(App access and HomeOps UI access are intentionally kept separate so you can expose individual apps without exposing the HomeOps control plane.)*
  5. **AP / Client Isolation:** If the port is listening locally and allowed in Windows Firewall but another device still gets `No route to host` or timeouts, your coworking/public Wi-Fi or phone hotspot likely has AP/client isolation enabled. Use **Tailscale Private** mode, a home router without isolation, or **Windows Mobile Hotspot** on the host laptop.

---

## 4. Tailscale Access From Phone Shows `Tailnet Port Closed` or Unreachable

* **Fix:**
  1. Confirm Tailscale is logged in and **Online** on both host (`tailscale status`) and phone.
  2. In HomeOps → **Providers**, verify **Enable Tailscale Access** is enabled (`HomeOps Reachable on Tailnet` shows green).
  3. Allow TCP `8080` (and `443` if using Caddy HTTPS subdomains) in your host firewall.
  4. If using private domain names (`https://app.<baseDomain>`), confirm Caddy is running (`caddy run ...`) and Cloudflare / Route 53 **Test Health** succeeds.

---

## 5. Asked to Unlock Again After `homeopsd` Restarts

* **Cause:** By design, `<stateDir>/secrets.enc` starts locked on daemon restart so credentials stay encrypted at rest until an admin passphrase unlocks it (or `HOMEOPS_PASSPHRASE` is set for headless unattended servers). Active running sessions refresh automatically every 6 hours and default to a 7-day (`168h`) TTL.
* **Fix:**
  * Sign in with your admin passphrase on the Unlock screen (this unlocks both the JWT signing key and provider secrets).
  * For headless Linux/NAS servers where you want auto-unlock across reboots, pass `HOMEOPS_PASSPHRASE` via systemd environment or your container `.env` file.
  * To adjust session duration, edit **Session TTL (Hours)** under **Providers → Show System → Local Admin & Device Tokens**.

---

## 6. App Shows Error Even Though Containers Are Running

* **Fix:**
  * Click **Refresh** in **Apps** or **App Detail** (HomeOps automatically clears stale `LastError` once live runtime reports the stack healthy/running).
  * Or click the **`×` (Clear error)** button directly on the error banner to dismiss an old failure after manual recovery.
  * For container creation errors (`statfs` / bad path / bad image tag), inspect **Live Logs** and fix the image/volume mapping under **Env & Compose → Compose YAML & Image Version**.

---

## 7. App Fails Before Containers Start (Inspecting System & Audit Logs)

* **Cause:** Image pull errors, port conflicts, GPU device mapping errors, or Compose validation failures occur before a container exists, so per-app **Live Logs** may be empty.
* **Fix:**
  1. Click the **Diagnostics & Event Log** (bug icon) in the top bar.
  2. Check **System & Audit Logs** (filter by **System** for `homeopsd` orchestrator/runtime failures and full Compose `stderr`, or **Audit** for mutating user/AI actions).

---

## 8. Backup Target Fails: `restic: executable file not found`

* **Cause:** The `restic` CLI is not installed on the `homeopsd` host or not in `PATH`.
* **Fix:**
  * **Windows:** `winget install restic.restic` (or `choco install restic`), then open a new terminal and restart `homeopsd`.
  * **macOS:** `brew install restic`
  * **Debian / Ubuntu:** `sudo apt-get install -y restic`
  3. Use **Copy Report** to copy host preflight, app errors, live events, and persisted logs together when debugging or filing an issue.
