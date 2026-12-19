# Built-In Providers Reference

> **Looking for individual integration guides?** Browse the dedicated **[Integrations Hub](../integrations/index.md)** for per-integration documentation covering all 22+ providers (including Podman, WireGuard, Traefik, Cloudflare Tunnel, Restic, ntfy, Discord, OIDC, and AI Diagnostics), plus the **[OS & Integration Compatibility Matrix](../compatibility/matrix.md)**.

HomeOps uses a modular Go Service Provider Interface (`spi`) where every provider publishes a JSON Schema (`ConfigSchema`) consumed dynamically by the UI. Secrets marked `"format": "secret"` are stored encrypted in `<stateDir>/secrets.enc` (AES-256-GCM) and never returned in plain text over API responses.

---

## Remote Access (`remote_access`)

### Tailscale (`tailscale`)
* **Capabilities:** `mesh_ip`, `magic_dns`, `peer_discovery`, `serve`
* **Configuration Fields:**
  * `binary` *(string, default `tailscale`)* — Path or binary name for the Tailscale CLI.
  * `authKey` *(secret, optional)* — Pre-auth key for headless `tailscale up --authkey=...` servers.
  * `exposeDaemon` *(boolean, default `true`)* — Automatically bridges `<tailscale-ip>:8080 → 127.0.0.1:8080` so HomeOps itself is reachable over your tailnet.
* **Secret Key:** `providers.remote_access.tailscale.authKey`

---

## DNS Providers (`dns`)

### Cloudflare DNS (`cloudflare`)
* **Capabilities:** `dns_records`, `dns01`, `wildcard_tls`
* **Required Token Permissions:** `Zone : Read` + `DNS : Edit`
* **Configuration Fields:**
  * `apiToken` *(secret, required)* — Scoped Cloudflare API Token.
  * `baseDomain` *(string, optional)* — Default zone (e.g. `home.example.com`). Can be selected via **Fetch Zones** (`GET /api/v1/dns/zones`).
* **Secret Key:** `providers.dns.cloudflare.apiToken`

### AWS Route 53 (`route53`)
* **Capabilities:** `dns_records`, `dns01`, `wildcard_tls`
* **Configuration Fields:**
  * `accessKeyId` *(secret, required)* — IAM Access Key ID with `route53:ListHostedZones` and `route53:ChangeResourceRecordSets`.
  * `secretAccessKey` *(secret, required)* — IAM Secret Access Key.
  * `sessionToken` *(secret, optional)* — Temporary STS session token if using assumed roles.
  * `baseDomain` *(string, optional)* — Default hosted zone domain.
* **Secret Keys:** `providers.dns.route53.accessKeyId`, `providers.dns.route53.secretAccessKey`, `providers.dns.route53.sessionToken`

---

## Reverse Proxy Ingress (`ingress`)

### Caddy Reverse Proxy (`caddy`)
* **Capabilities:** `reverse_proxy`, `auto_tls`, `hot_reload`
* **Configuration Fields:**
  * `adminUrl` *(string, default `http://127.0.0.1:2019`)* — Local Caddy Admin API endpoint used to hot-reload `<dataRoot>/ingress/Caddyfile`.
* **Files Managed:** `<dataRoot>/ingress/routes.json` and `<dataRoot>/ingress/Caddyfile`.

---

## Certificate Providers (`cert`)

### ACME DNS-01 (`acme_dns01`)
* **Capabilities:** `public_tls`, `wildcard_tls`, `dns01`
* **Configuration Fields:**
  * `email` *(string, required)* — Account registration & expiry email.
  * `directoryUrl` *(string, default `https://acme-v02.api.letsencrypt.org/directory`)* — Override for Let's Encrypt staging or custom ACME servers.

### Local Internal CA (`local_ca`)
* **Capabilities:** `lan_tls`, `trust_root_export`
* **Configuration Fields:**
  * `certsDir` *(string, optional)* — Directory for the generated ECDSA P-256 Root CA and leaf certs (defaults to `<dataRoot>/ingress/certs`).

---

## System Providers (`runtime`, `catalog`, `auth`, `secret_store`)

*(Toggle **Show System** in Providers to view and inspect these built-in engines.)*

* **Docker Compose (`docker_compose`):** Orchestrates isolated Compose projects (`docker compose` / `docker-compose`) under `<dataRoot>/apps`.
* **Built-In Catalog (`builtin`):** Serves embedded starter app manifests & Compose templates.
* **Local Admin & Device Tokens (`local_token`):**
  * PBKDF2-SHA256 admin password hashing (100,000 iterations) + HS256 JWT tokens signed with a vault-stored key (`auth.jwt_signing_key`).
  * **Configuration Fields:**
    * `sessionTtlHours` *(integer, default `168` / 7 days)* — Session lifetime for web/desktop logins (clamped `1..8760` hours). Sessions also automatically refresh while active via `POST /api/v1/auth/refresh`.
  * Supports one-time pairing tokens (`POST /api/v1/auth/pairing-tokens` → `POST /api/v1/auth/pair`) issuing 365-day scoped device tokens.
* **Encrypted Vault File (`encrypted_file`):** AES-256-GCM encrypted key/value vault stored at `<stateDir>/secrets.enc`.
