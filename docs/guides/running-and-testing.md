# Running & Testing from Source (Developer Guide)

This guide explains how to run the Go backend, Flutter UI, embedded Flutter Web build, and automated test suites locally.

---

## Prerequisites

* **Go `1.23+`** (pure Go `CGO_ENABLED=0` — zero C toolchain required)
* **Flutter `3.24+`** (only required if running or building the `ui/` app or embedding Flutter Web)
* **Docker / Docker Compose v2** (optional for unit tests; required for live container deployment)
* **Task** *(optional)* — task runner for [`Taskfile.yml`](../../Taskfile.yml)

---

## 1. Run the Backend (`homeopsd` + CLI)

```bash
cd backend

# Check host readiness
go run ./cmd/homeops preflight

# Start the control-plane API daemon on http://127.0.0.1:8080
go run ./cmd/homeopsd
```

> [!NOTE]
> **Windows Application Control:** If Windows blocks `go run` executables spawned from `%TEMP%`, build directly into `bin/` instead:
> ```powershell
> go -C backend build -o ..\bin\homeopsd.exe ./cmd/homeopsd
> go -C backend build -o ..\bin\homeops.exe ./cmd/homeops
> .\bin\homeopsd.exe
> ```

---

## 2. Run the Flutter UI (`ui/`)

`homeops` uses **Flutter as its single UI** across Windows, macOS, Linux, iOS, Android, and Web.

### Option A: Native Desktop Client
Start `homeopsd` first (Step 1), then in a second terminal:

```bash
cd ui

# One-time setup to generate platform runner folders (windows, macos, or linux)
flutter create --platforms=windows .

flutter pub get
flutter run -d windows
```
*(Swap `windows` with `macos` or `linux` as needed.)*

### Option B: Flutter Web Dev Mode (Hot Reload)
Start `homeopsd` on `:8080`, then run:

```bash
cd ui
flutter create --platforms=web .
flutter pub get
flutter run -d chrome --dart-define=HOMEOPS_API_URL=http://127.0.0.1:8080
```

### Option C: Embed Flutter Web Inside `homeopsd`
To serve the compiled Flutter Web bundle directly from `homeopsd` at `http://127.0.0.1:8080`:

```bash
# Using Taskfile
task ui:embed

# Or manually:
cd ui && flutter create --platforms=web . && flutter pub get && flutter build web --release && cd ..
rm -rf backend/internal/webui/dist/*
cp -r ui/build/web/* backend/internal/webui/dist/
```
Then restart `homeopsd` and open **http://127.0.0.1:8080**.

---

## 3. Build Multi-Arch Docker Image Locally

[`deploy/docker/Dockerfile`](../../deploy/docker/Dockerfile) automatically compiles both the **Flutter Web UI** and the **Go binaries** inside multi-stage builds:

```bash
docker build -f deploy/docker/Dockerfile -t homeops:dev .
docker compose -f deploy/docker/compose.yaml up -d
```

---

## 4. Run Automated Tests

### Go Backend Tests
```bash
cd backend
go vet ./...
go test -race -v ./...
```
*(On Windows without `-race`, run `go test -v ./...`.)*

### Flutter UI Static Analysis & Tests
```bash
cd ui
flutter pub get
flutter analyze
flutter test
```

### Cross-Compilation Verification (`CGO_ENABLED=0`)
```bash
task backend:build-all
```
