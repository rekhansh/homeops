# Installation & First-Time Setup Guide

This guide walks you through installing **homeops**, running first-time node setup, connecting Tailscale and DNS (optional), and deploying your first self-hosted app.

---

## Choose Your Installation Method

| Method | Best For | Requirements |
| :--- | :--- | :--- |
| **1. Docker Compose** *(Recommended for servers/NAS)* | Linux servers, Raspberry Pi, TrueNAS SCALE, Unraid, Synology | Docker + Docker Compose v2 |
| **2. Native Binary** | Windows, macOS, Linux, Raspberry Pi without containerizing `homeopsd` | Docker / Podman running on the host |
| **3. Flutter Desktop App** | Native GUI on Windows, macOS, or Linux managing local or remote nodes | Running `homeopsd` node (local or over Tailscale) |

---

## Method 1: Docker Compose (Linux, Raspberry Pi, NAS)

1. Create a folder for `homeops` data (for example `/srv/homeops`) and copy [`deploy/docker/compose.yaml`](../../deploy/docker/compose.yaml):

   ```yaml
   services:
     homeops:
       image: ghcr.io/rekhansh/homeops:latest
       container_name: homeops
       restart: unless-stopped
       ports:
         - "8080:8080"
       environment:
         - HOMEOPS_IN_CONTAINER=true
         - HOMEOPS_ADDR=0.0.0.0:8080
         - HOMEOPS_DATA_DIR=/data
         - HOMEOPS_HOST_DATA_DIR=/srv/homeops   # Match your host volume path below
       volumes:
         - /var/run/docker.sock:/var/run/docker.sock
         - /srv/homeops:/data
   ```

2. Start `homeops`:
   ```bash
   docker compose up -d
   ```
3. Open **`http://<your-server-ip>:8080`** in any browser to launch the Flutter Web onboarding wizard.

> [!IMPORTANT]
> Always keep `HOMEOPS_HOST_DATA_DIR` matching the left-hand side of your `/data` volume mount so sibling app containers (`Vaultwarden`, `Immich`, etc.) mount persistent folders on the host cleanly.

---

## Method 2: Native Binary (Windows, macOS, Linux, Raspberry Pi)

1. Download the archive for your OS/architecture from **GitHub Releases** (or build from source via [Running & Testing from Source](running-and-testing.md)).
2. Extract `homeopsd` and `homeops` onto your `PATH`.
3. Run preflight checks to verify Docker/Podman and Tailscale detection:
   ```bash
   homeops preflight
   ```
4. Start the daemon:
   ```bash
   homeopsd
   ```
5. Open **`http://127.0.0.1:8080`** in your browser (or launch the Flutter Desktop app).

---

## First-Time Onboarding Walkthrough

1. **Preflight Check:** Confirm your OS/architecture (`amd64` or `arm64`) and container runtime status are green.
2. **Initialize Node:**
   * **Node Name:** e.g., `desk-lab` or `rpi-home`
   * **Workload Data Root:** Where app `compose.yaml` files and persistent volumes live (e.g., `/srv/homeops` or `D:\homeops`).
   * **Admin & Vault Passphrase:** Used to encrypt your AES-256-GCM secret vault (`secrets.enc`) and sign in to the control plane.
3. **Optional — Connect Remote Access (`Tailscale`):**
   * Go to **Providers → Tailscale → Configure** (or run `tailscale up` on the host) and click **Verify**.
   * This unlocks private `tailscale_private` app routing and mobile management without opening router ports.
4. **Optional — Connect a Domain (`Cloudflare` or `AWS Route 53`):**
   * Go to **Providers → Cloudflare DNS** (or **AWS Route 53**) → enter your API token/keys → click **Save & Apply** and **Verify**.
   * Set your **Default Base Domain** (e.g., `home.example.com`).
5. **Deploy Your First App:**
   * Open **Catalog** → pick **Uptime Kuma** or **Vaultwarden** → choose your access mode (`LAN Only`, `Tailscale Private`, `Public`, or `No Domain`) → click **Deploy**.

---

## CLI Quick Reference

```bash
# Authenticate and save a session token
export HOMEOPS_TOKEN=$(homeops login --password "your-passphrase")

# Browse catalog & deploy an app
homeops catalog
homeops deploy uptime-kuma --access lan_only

# Import your own docker-compose.yml
homeops import-compose --name my-app --file ./docker-compose.yml

# Manage running apps
homeops apps
homeops restart uptime-kuma
homeops update uptime-kuma
homeops rollback uptime-kuma
homeops remove uptime-kuma           # Add --purge to delete data directory

# Inspect providers, DNS zones, and Tailscale peers
homeops providers
homeops provider-verify dns cloudflare
homeops dns-zones
homeops network-peers
```

---

## Troubleshooting

* **Container runtime not detected (`homeops preflight` fails):**
  * **Linux/RPi:** Ensure Docker or Podman is running and your user has permission to access `/var/run/docker.sock`.
  * **macOS:** Start Docker Desktop, OrbStack, or Colima.
  * **Windows:** Start Docker Desktop (or run inside WSL2).
* **Self-signed / Local CA browser warnings in `lan_only` mode:**
  * Download the Local Root CA certificate from `GET /api/v1/certs/trust-root` (or **Theme & Node** settings) and trust it on your client device.
* **No domain yet?**
  * Select **`No Domain (Port Only)`** or **`LAN Only`** when deploying—every app still deploys as standard `compose.yaml` + `.env` files on your Workload Data Root.
* **Forgot your admin / vault passphrase?**
  * See the [Password Reset & Vault Recovery Guide](password-reset-and-recovery.md).
