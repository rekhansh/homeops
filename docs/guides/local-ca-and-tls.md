# Local CA & TLS Certificates Guide

HomeOps includes two built-in TLS certificate providers so every route—whether offline on LAN or on a real public domain—can use HTTPS.

---

## Option 1: ACME DNS-01 (`acme_dns01`) — Recommended When You Own a Domain

Uses Let's Encrypt (or any ACME v2 directory) with DNS-01 TXT validation through **Cloudflare** or **AWS Route 53**.
* **Trusted by every browser & phone automatically**—no manual certificate import needed.
* **Works even for private Tailscale & LAN apps** because domain ownership is verified via DNS TXT records, never requiring inbound HTTP port 80 from the internet.
* Configure under **Providers → Step 4 (HTTPS Certificates) → ACME DNS-01**:
  * **ACME Account Email:** Required for certificate registration & expiry notices.
  * **ACME Directory URL:** Defaults to `https://acme-v02.api.letsencrypt.org/directory`.

---

## Option 2: Local Internal CA (`local_ca`) — Offline / `.home.arpa` HTTPS

When using `.home.arpa` or local-only domains without external DNS, HomeOps generates an ECDSA P-256 Root CA inside `<dataRoot>/ingress/certs/` and signs leaf certificates for each app automatically.

Because browsers do not trust self-generated CAs by default, import the Root CA certificate once on each client device you use.

### Export Your Local Root CA

In HomeOps:
1. Go to **Providers → Step 4 (HTTPS Certificates) → Local Internal CA → Configure**.
2. Click **Copy Root CA (.crt)** (or call `GET /api/v1/certs/trust-root`) and save it as `homeops-root-ca.crt`.

### Trust on Each OS / Device

* **Windows (Desktop / Chrome / Edge):**
  1. Double-click `homeops-root-ca.crt` → **Install Certificate...**
  2. Choose **Local Machine** (or Current User) → **Place all certificates in the following store** → **Trusted Root Certification Authorities** → **Finish**.
* **macOS:**
  ```bash
  sudo security add-trusted-cert -d -r trustRoot -k /Library/Keychains/System.keychain homeops-root-ca.crt
  ```
* **Ubuntu / Debian Linux:**
  ```bash
  sudo cp homeops-root-ca.crt /usr/local/share/ca-certificates/homeops-root-ca.crt
  sudo update-ca-certificates
  ```
  *(Firefox maintains its own store—import via **Settings → Privacy & Security → Certificates → View Certificates → Authorities → Import**.)*
* **iOS / iPadOS:**
  1. AirDrop or open `homeops-root-ca.crt` in Safari → **Allow** profile download.
  2. **Settings → General → VPN & Device Management** → install the profile.
  3. **Settings → General → About → Certificate Trust Settings** → toggle **Enable Full Trust for Root Certificates** ON.
* **Android:**
  * **Settings → Security & Privacy → More security settings → Encryption & credentials → Install a certificate → CA certificate** → select `homeops-root-ca.crt`.
