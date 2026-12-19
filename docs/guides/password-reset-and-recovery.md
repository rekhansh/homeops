# Password Reset & Data Reset Guide

Because `homeops` protects Docker control, DNS API tokens, and app secrets with an **AES-256-GCM encrypted vault (`secrets.enc`)**, there is **no unauthenticated HTTP "forgot password" endpoint** exposed over the network.

All password, state, and data resets are performed **locally on the host machine** (or inside the container) using the `homeops reset` CLI or by managing `StateDir`.

---

## Quick Reset with `homeops reset` (Recommended)

Stop `homeopsd` first, preview what will be touched (dry-run), then pass `--yes` to execute:

| Goal | Command | What It Preserves |
| :--- | :--- | :--- |
| **Reset Passphrase / Auth Only** | `homeops reset --scope auth --yes` | Keeps `state.json` app list & all workload data (`compose.yaml` + volumes) |
| **Reset Control-Plane State** | `homeops reset --scope state --yes` | Removes `state.json` + `secrets.enc`; keeps workload data under `DataRoot` |
| **Full Factory Reset (All Data)** | `homeops reset --scope all-data --yes` | **Deletes everything:** `state.json`, `secrets.enc`, `ConfigDir`, and `DataRoot` |

*(Running `homeops reset` **without `--yes`** prints a safe dry-run list of exact paths without modifying anything.)*

### Docker Compose Reset Example
```bash
# 1. Stop homeopsd so it doesn't hold state in memory
docker compose -f deploy/docker/compose.yaml stop homeops

# 2. Preview, then run auth reset inside a one-off container
docker compose -f deploy/docker/compose.yaml run --rm --entrypoint /usr/local/bin/homeops homeops reset --scope auth
docker compose -f deploy/docker/compose.yaml run --rm --entrypoint /usr/local/bin/homeops homeops reset --scope auth --yes

# 3. Start homeopsd and open http://<host>:8080 to set a new passphrase
docker compose -f deploy/docker/compose.yaml up -d homeops
```

---

## Where Auth, State & Workload Files Live

| Platform | `StateDir` (`state.json`, `secrets.enc`) | Default `DataRoot` (`apps/`, `ingress/`) |
| :--- | :--- | :--- |
| **Linux / Raspberry Pi** | `~/.local/share/homeops/` (or `/var/lib/homeops/`) | `~/homeops-data/` (or `/srv/homeops/`) |
| **macOS** | `~/Library/Application Support/homeops/state/` | `~/homeops-data/` |
| **Windows** | `%LOCALAPPDATA%\homeops\state\` | `%USERPROFILE%\homeops\` |
| **Docker Compose** | `/srv/homeops/state/` *(container `/data/state/`)* | `/srv/homeops/` *(container `/data/`)* |

---

## Step-by-Step Recovery Scenarios

### Scenario 1: Forgot Admin / Vault Passphrase (Keep Apps Running)
1. Stop `homeopsd`.
2. Run `homeops reset --scope auth --yes` (or manually delete `secrets.enc` and set `"initialized": false` + `"auth": {}` in `state.json`).
3. Start `homeopsd` and open the UI (or run `homeops init`) with the **same Node Name** and **same Workload Data Root**, and enter a **new passphrase**.
4. Re-enter external provider secrets (Cloudflare, AWS Route 53, Tailscale auth key) in **Providers** so they are encrypted into the new `secrets.enc`.

### Scenario 2: Full Factory Reset (Start Completely Clean)
1. Stop all deployed app stacks first if you want their containers removed (`homeops remove <app-id>` or `docker compose down`).
2. Stop `homeopsd`.
3. Run `homeops reset --scope all-data --yes` (pass `--data-dir <path>` if you used a custom Workload Data Root).

### Scenario 3: Revoking Paired Devices / Compromised Tokens
1. **Invalidate all active JWTs immediately:** Run `homeops reset --scope auth --yes` (or remove `secrets.enc` so a new JWT signing key is generated on re-init).
2. **Revoke a single device manually:** Stop `homeopsd`, remove the matching entry from `auth.devices` in `state.json`, and restart `homeopsd`.
3. Re-pair mobile devices via a fresh QR pairing token (`POST /api/v1/auth/pairing-tokens`).

---

## Automated Headless Unlock (`Docker Compose` / `systemd`)

For headless servers that should unlock the vault automatically on boot, set `HOMEOPS_PASSPHRASE` in a `0600` environment file (never commit to Git):

```bash
HOMEOPS_PASSPHRASE="your-strong-passphrase"
```
