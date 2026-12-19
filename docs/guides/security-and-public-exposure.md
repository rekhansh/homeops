# Security & Public Exposure Hardening

HomeOps separates **Control Plane Access** (`homeopsd :8080`) from **Per-App Access** (`no_domain`, `wifi_lan`, `lan_only`, `tailscale_private`, `public`) so you can expose individual apps publicly while keeping administration private.

---

## 1. Built-In HTTP Hardening (`homeopsd`)

`homeopsd` enforces these protections automatically:

* **Login Rate Limiting:** `POST /api/v1/auth/login` tracks failed attempts per client IP (`10` failures within a `5m` window) and returns `429 Too Many Requests` with a `Retry-After` header. Failed logins are recorded in the audit log.
  * When `homeopsd` runs behind a local reverse proxy or tunnel (`127.0.0.1` / `::1`), `CF-Connecting-IP` and `X-Forwarded-For` are used to identify the real client IP. Direct non-loopback peers cannot spoof those headers.
* **Security Response Headers:** All responses include:
  * `X-Content-Type-Options: nosniff`
  * `X-Frame-Options: SAMEORIGIN`
  * `Referrer-Policy: strict-origin-when-cross-origin`
* **Strict CORS Origin Checking:** Only exact `localhost` / `127.0.0.1` origins or origins explicitly listed in `HOMEOPS_CORS_ORIGINS` are allowed.
* **Encrypted Secrets Vault:** Provider API tokens, tunnel tokens, and generated app secrets are encrypted at rest with Argon2id + AES-256-GCM (`secrets.enc`) and never returned in API responses.

---

## 2. Hardening the HomeOps Control Plane (`homeopsd`)

1. **Keep `homeopsd` off raw public HTTP:**
   * Never port-forward `:8080` directly to the public internet.
   * For remote administration, use **Tailscale** (`http://<magicdns-host>:8080`), **Caddy** with HTTPS + IP allowlist, or **Cloudflare Tunnel** gated by **Cloudflare Access** (email OTP / OIDC).
2. **Lock down `HOMEOPS_CORS_ORIGINS`:**
   * If you host the UI on a custom domain, set `HOMEOPS_CORS_ORIGINS=https://ops.example.com` instead of `*`.
3. **Use a strong vault passphrase & OIDC (optional):**
   * Use **OpenID Connect (OIDC)** in **Integrations → Auth** if you want SSO/MFA in front of HomeOps.
   * See [Password Reset & Vault Recovery](password-reset-and-recovery.md) for credential rotation.

---

## 3. Hardening Publicly Exposed Apps (`public`)

1. **Keep Node Default private:**
   * Set **Access & Routing → Default App Access** to `Tailscale Private` or `LAN HTTPS`, and promote only specific apps (e.g., Uptime Kuma status page) to **Public HTTPS**.
2. **Prefer Cloudflare Tunnel (`cloudflared`) over router port forwarding:**
   * Avoids opening ports `80`/`443` on your home router or exposing your home IPv4 address.
   * Remember that Cloudflare Free Universal SSL covers `*.example.com` (1 subdomain level), so use `homeops-<app>.example.com` rather than `<app>.homeops.example.com`.
3. **Secure first-run apps before exposing them:**
   * Apps with initial web setup wizards (such as AdGuard Home, Portainer, Syncthing, or Uptime Kuma) should be initialized locally (`Direct Port`, `Wi-Fi / LAN`, or `Tailscale Private`) with an admin account/password **before** switching them to `Public HTTPS`.
4. **Enable backups & alerts:**
   * Configure **Restic** backups and **Discord / ntfy** notifications so failed logins, container crashes, or backup failures alert you immediately.

---

## Related Docs

* [Access Modes & Networking](access-modes.md)
* [Cloudflare Tunnel (`cloudflared`)](../integrations/cloudflared.md)
* [CLI & Environment Variables](cli-and-env-reference.md)
* [Password Reset & Vault Recovery](password-reset-and-recovery.md)
