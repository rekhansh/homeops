# Tailscale Private Access, Custom Domains & Selective Public Apps

This guide explains how to:
1. Access the **HomeOps control plane** and private apps securely from your phone over **Tailscale VPN** with zero public port exposure.
2. Connect a **custom domain** (Cloudflare or AWS Route 53) and **automatic HTTPS certificates** (Let's Encrypt via ACME DNS-01 + Caddy).
3. Keep HomeOps and sensitive apps **private on Tailscale** while selectively exposing **specific apps** as **Public HTTPS**.

---

## Architecture Overview

```text
Phone (Tailscale On) ──► Tailscale WireGuard ──► http://<magicdns-host>:8080  (HomeOps UI / API)
                                              └──► https://app.<domain>        (Private Caddy route: 100.64.0.0/10 + LAN only)

Public Internet      ──► Router :443 Forward  ──► Caddy (:443)
                                              ├──► status.<domain>  (Public HTTPS -> allowed)
                                              └──► vault.<domain>   (Tailscale Private -> 403 Forbidden)
```

---

## Step 1 — Set Up Tailscale VPN (Host & Phone)

1. **Install and sign into Tailscale** on both the HomeOps host and your phone (iOS/Android) using the **same account**. On the host, open the Tailscale app and make sure it says connected. If HomeOps reports that the service is stopped, choose **Start Tailscale** on the access page. If HomeOps lacks permission to start it, start the service on the host manually.
2. Open HomeOps → **Access & Routing** → **HomeOps Access**:
   * Choose **Allow HomeOps over Tailscale**. In the **HomeOps Tailscale Access** card, use **Connect (up)** to connect or sign in. If a sign-in link appears, choose **Open sign-in page** and finish signing in.
   * **Disconnect (down)** temporarily disconnects this host but keeps its Tailscale login. **Log out** expires the login; connecting again may require sign-in. Logging out does not stop or uninstall the Tailscale service.
   * In **Manage Tailscale (Peers & Settings)**, keep **Allow Remote Management over Tailscale** (`exposeDaemon`) enabled.
3. Click **Check Connection**:
   * HomeOps automatically bridges `<tailscale-ip>:8080 → 127.0.0.1:8080` whenever Tailscale is online and `exposeDaemon` is enabled—no `HOMEOPS_ADDR=0.0.0.0:8080` restart required and no Wi-Fi/public `:8080` exposure.
   * Confirm pills show **`Tailscale Online`** and **`HomeOps Reachable on Tailnet`**.
4. To use Tailscale as the default way to reach apps, open **Default App Access**, choose **Tailscale Private**, then **Save as Node Default**.
5. **Open HomeOps on your phone:**
   * Copy the displayed **Phone URL** (`http://<magicdns-hostname>:8080` or `http://<tailscale-ip>:8080`) and open it in your phone browser, or pair another HomeOps client via **Settings → Connected Nodes → Pair Device** (which automatically prefers your reachable Tailscale URL).
   * *(Optional HTTPS without `:8080`)*: If you are not running Caddy on `:443`, you can expose HTTPS on your tailnet with `tailscale serve --bg http://127.0.0.1:8080`.

---

## Step 2 — Set Up a Domain & Automatic HTTPS (Cloudflare + ACME + Caddy)

Setting up a real domain gives apps trusted `https://<app>.<domain>` URLs both inside Tailscale and (optionally) on the public internet.

1. **Prepare a DNS Zone** on **Cloudflare** (recommended) or **AWS Route 53** (for example `example.com` or `home.example.com`).
2. **Create a Cloudflare API Token** (Cloudflare Dashboard → *My Profile → API Tokens → Create Token*):
   * Permissions: **`Zone : Read`** and **`DNS : Edit`** for the target zone.
3. **Configure DNS Provider in HomeOps:**
   * Go to **Providers → Stage 2 (DNS Domain) → Cloudflare DNS → Configure**.
   * Enter your **API Token** and **Default Base Domain** (e.g. `home.example.com`), click **Test Health**, then **Save & Apply**.
   * You can also click **Fetch Zones** inside the modal to select your domain directly.
4. **Configure TLS Certificates:**
   * Go to **Providers → Stage 4 (HTTPS Certificates) → ACME DNS-01 → Configure**.
   * Enter your **ACME Account Email** and click **Save & Apply**.
   * *Why DNS-01?* Let's Encrypt validates TXT records via Cloudflare API, so you get valid TLS certificates even for **private** `tailscale_private` apps with no public ports open.
5. **Start Caddy Reverse Proxy:**
   * Ensure `caddy` is installed on the host and run it against the Caddyfile managed by HomeOps:
     ```powershell
     caddy run --config "<your-data-root>\ingress\Caddyfile"
     ```
   * Allow inbound TCP **`443`** and **`80`** in your host firewall (`New-NetFirewallRule` on Windows).
   * Click **Check Health** in **Providers** to confirm Caddy reports healthy (`Caddy admin API active` on `:2019`).

---

## Step 3 — Combine Both: Private Default + Selective Public App

1. **Set Tailscale Private as your Node Default:**
   * In **Providers → How Traffic Connects**, select **Tailscale Private** and verify the flow shows:
     `Tailscale → Cloudflare → Caddy → ACME DNS-01`
   * Click **Save as Node Default**.
   * Deployed apps in `tailscale_private` mode receive:
     * A DNS `A` record `<sub.baseDomain>` pointing to your **Tailscale IP (`100.x.y.z`)**
     * An ACME DNS-01 HTTPS certificate
     * A Caddy allowlist restricting access to `100.64.0.0/10` and private LAN CIDRs (`403` to public clients)

2. **Expose Only Specific Apps Publicly (`Public HTTPS`):**
   * In **Providers → How Traffic Connects**, click **Auto-Detect IP** (or enter your home WAN IPv4) and click **Save as Node Default** while keeping **Tailscale Private** selected as the default mode.
   * On your home router, forward external TCP **`443` → `<host-lan-ip>:443`**. *(Do **not** forward `:8080` so the HomeOps control plane remains private.)*
   * Open only the specific app you want public → **Access & Route** → choose **`Public HTTPS`** → confirm the public exposure warning → click **Save Access & Route**.
   * That app gets an A record pointing to your public IP and an open Caddy `reverse_proxy` block, while HomeOps (`:8080`) and all other apps remain private to Tailscale.

---

## Quick Troubleshooting

| Symptom | What to Check |
| :--- | :--- |
| **Tailscale is not installed** | Install it on the HomeOps host using the **Download Tailscale** link in the setup card. |
| **Tailscale service is stopped** | Choose **Start Tailscale** in HomeOps. Starting a host service may require administrator permission; if the request is denied, start Tailscale on the host manually. HomeOps running in a container cannot start a host service. |
| **Tailscale needs sign-in** | Choose **Connect (up)** and finish the sign-in flow. HomeOps opens the returned sign-in link when available. |
| **Tailscale device needs approval** | Choose **Review device approval** and approve the HomeOps host in the tailnet admin console. |
| **Tailscale is disconnected** | Choose **Connect (up)** to reconnect without signing out. **Log out** expires the host's Tailscale login; signing in again will be required. |
| **Tailscale is connected** | **Disconnect (down)** temporarily disconnects while keeping the login. **Log out** disconnects and expires the login. |
| **Tailscale action failed** | Open HomeOps **Logs → System**. Connect, service start, disconnect, and logout outcomes are persisted there; sign-in URLs and auth keys are redacted. |
| **Tailscale is not connected** | Check the status-specific guidance in HomeOps. The phone must also have Tailscale installed and signed into the same account. |
| **`HomeOps Reachable on Tailnet` says `Tailnet Port Closed`** | Verify Tailscale is connected on the HomeOps host, choose **Allow HomeOps over Tailscale**, and allow TCP `8080` in your host firewall. |
| **`Caddy Admin API offline (:2019)`** | Start Caddy using `caddy run --config "<dataRoot>\ingress\Caddyfile"`. App domain routes are written to `Caddyfile` immediately, but Caddy must be running to serve ports `80/443`. |
| **Private app domain shows browser cert warning** | Confirm **ACME DNS-01** has your email saved, **Cloudflare DNS** passes **Test Health**, and Caddy was reloaded after deploying/updating the app. |
| **Public app unreachable from cellular/external network** | Confirm **Public IPv4** matches your router WAN IP, router TCP `443` forwards to `<host-lan-ip>:443`, host firewall allows TCP `443`, and the app itself is set to `Public HTTPS`. |
