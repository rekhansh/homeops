# Access Modes & Networking Guide

HomeOps supports **5 access modes** that can be set as your **Node Default** (in **Access & Routing → Default App Access**) and customized per app (in **Apps → Access Dropdown** or **App Detail → Access & Route**).

> [!NOTE]
> **HomeOps Control Plane vs. App Access (Intentionally Separate):**
> Access to **HomeOps itself** (`homeopsd :8080`, configured under **Access & Routing → HomeOps Access**) is intentionally kept separate from **App Access** (**Default App Access** and per-app routing). This lets you expose only selected apps publicly or to specific networks (for example, making one app `Public HTTPS` and another `Wi-Fi / LAN`) while keeping the HomeOps control plane locked down to localhost, Wi-Fi, or Tailscale.

---

## Mode Comparison

| Mode | Slug | Example URL | Requires Domain? | Requires Caddy? | Reachable From |
| :--- | :--- | :--- | :---: | :---: | :--- |
| **Direct Port** | `no_domain` | `http://localhost:8082` | No | No | Host machine only (or host IP if bound) |
| **Wi-Fi / LAN** | `wifi_lan` | `http://192.168.1.11:8082` | No | No | Devices on the same home/office Wi-Fi / LAN |
| **LAN HTTPS** | `lan_only` | `https://files.home.arpa` | Optional (`home.arpa` fallback) | Yes | Home LAN devices with DNS or `hosts` entry |
| **Tailscale Private** | `tailscale_private` | `https://files.home.example.com` or `http://pc.tailnet.ts.net:8080` | Optional (Cloudflare / Route 53 or MagicDNS) | Yes for HTTPS subdomains | Tailscale devices only (`100.64.0.0/10` + LAN) |
| **Public HTTPS** | `public` | `https://status.example.com` | Yes | Yes + Router `:443` forward | Anyone on the public internet |

---

## 1. Direct Port (`no_domain`)
Best for quick local testing on the host PC.
* Uses `http://localhost:<hostPort>` in the Dashboard/Apps launcher when managing locally.
* Works immediately with zero Caddy, DNS, or hosts setup.

## 2. Wi-Fi / LAN (`wifi_lan`)
Best for opening an app from phones, tablets, or other laptops on the same Wi-Fi without setting up a domain or TLS.
* HomeOps detects your active non-loopback LAN IPv4 address (e.g., `192.168.1.11`).
* **Automatic LAN Bridge:** If your container runtime binds only `127.0.0.1:<port>` (common with Podman on Windows), HomeOps starts a built-in TCP forwarder (`<lan-ip>:<port> → 127.0.0.1:<port>`) automatically.
* **Built-in Readiness Check:** Inside **App Detail → Access & Route**, use **Wi-Fi / LAN Readiness → Test Wi-Fi Port** to check:
  * Whether localhost port is listening
  * Whether the LAN IP port is reachable
  * Copyable Windows Firewall allow/remove PowerShell commands (`Private` and `Public` network profiles).

## 3. LAN HTTPS (`lan_only`)
Best when you want clean HTTPS hostnames on your home network (`https://files.home.arpa` or `https://files.<local-domain>`).
* Caddy restricts ingress strictly to private LAN ranges (`10.0.0.0/8`, `172.16.0.0/12`, `192.168.0.0/16`, `127.0.0.0/8`, `::1`, `fc00::/7`, `fe80::/10`).
* **Resolving `.home.arpa` hostnames:**
  * Without a local DNS server (like Pi-hole or AdGuard Home), devices won't automatically resolve `*.home.arpa`.
  * In **App Detail → Access & Route**, the **Local DNS / Hosts Entry** card lets you:
    * Inspect whether the host is already in `C:\Windows\System32\drivers\etc\hosts` (or `/etc/hosts`).
    * Click **Add to Hosts** / **Remove from Hosts** directly, or copy ready-to-run Admin PowerShell / `sudo` commands.
  * For trusted green-padlock HTTPS without browser warnings, trust HomeOps's Local CA certificate—see [Local CA & TLS Guide](local-ca-and-tls.md).
  * *Fallback:* If Caddy/`*.home.arpa` is not set up on the host yet, HomeOps's Dashboard/Apps launcher automatically falls back to your reachable direct port (`http://localhost:<port>`) while still keeping the `.home.arpa` route copyable.

## 4. Tailscale Private (`tailscale_private`)
Best default for reaching HomeOps and private apps from anywhere safely over WireGuard.
* **With a custom domain (Cloudflare / Route 53 + ACME DNS-01 + Caddy):**
  * Points `<sub.baseDomain>` DNS `A` record to your **Tailscale IP (`100.x.y.z`)**.
  * Issues valid Let's Encrypt TLS certificates via DNS-01 without opening router ports.
  * Caddy enforces `@private` (`100.64.0.0/10` + LAN) and returns `403` to public clients.
* **HomeOps itself over Tailscale:** Enable Tailscale access in **Providers → HomeOps Tailscale Access** to reach the HomeOps UI/API on `http://<magicdns-hostname>:8080`.
* See the dedicated walkthrough: [Tailscale Private Access, Custom Domains & Selective Public Apps](tailscale-and-domain-access.md).

## 5. Public HTTPS (`public`)
Best when you want **specific** apps (for example a status page or public service) accessible on the internet while keeping everything else private.
* **Option A — Cloudflare Tunnel (`cloudflared`, no Public IP or port forwarding needed):**
  1. Enable **Cloudflare DNS** and **Cloudflare Tunnel (`cloudflared`)** with `accountId`, `tunnelId`, and `apiToken`.
  2. HomeOps creates a proxied `*.cfargotunnel.com` CNAME and syncs the tunnel ingress rule automatically.
  3. *Free Universal SSL note:* Cloudflare Free Universal SSL covers `*.example.com` (1 subdomain level). For a prefix on the free plan, use `homeops-<app>.example.com` rather than `<app>.homeops.example.com`.
* **Option B — Direct Reverse Proxy (Caddy / Traefik + Public IPv4):**
  1. Enable **Cloudflare** or **Route 53** DNS with `baseDomain` set.
  2. Configure **ACME DNS-01** with your email.
  3. Set (or auto-detect) **Public IPv4** under **Access & Routing → Default App Access**.
  4. Run **Caddy** (native or Catalog container) on ports `80/443`, plus router TCP `443` port-forwarded to your host LAN IP.
* Switching an app to **Public HTTPS** shows a confirmation warning before opening external traffic. Keep **Node Default** set to `Tailscale Private` and only promote selected apps to `Public HTTPS`.

---

## Route Styles & App Compatibility

For domain-capable modes (`lan_only`, `tailscale_private`, `public`), each app can choose a **Route Style** in **App Detail → Access & Route**:
* **Direct Port (No Caddy):** (`tailscale_private` only) Uses `http://<mesh-host>:<port>` with no reverse proxy.
* **DNS Name (Subdomain):** Routes `<subdomain>.<baseDomain>` (recommended for all web apps).
* **URL Path (`/app`):** Routes `<baseDomain>/<path>` (for example `https://homeops.example.com/vault`).
  * **Caddy** strips `/<path>` using `handle_path`, while **Cloudflare Tunnel** and **Traefik** forward the full path to the upstream app.
  * Catalog apps whose UI requires root `/` declare `supportsPathRouting: false` (shown as **Subdomain Only** in the Catalog and disabled in **App Detail → Access & Route**).
* **Optional old DNS cleanup:** When changing an app's route hostname, you can toggle **Delete old DNS record when route hostname changes** before saving.
