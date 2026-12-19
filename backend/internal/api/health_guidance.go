package api

import (
	"runtime"
	"strings"

	"github.com/homeops-dev/homeops/internal/providers/spi"
)

// enrichHealthStatus populates OS-aware nextSteps, copyableCommand, and statusCode
// when a provider has not already supplied them.
func enrichHealthStatus(hostOS string, cat spi.ProviderCategory, id string, h spi.HealthStatus) spi.HealthStatus {
	if h.State == spi.HealthHealthy {
		if h.StatusCode == "" {
			h.StatusCode = "ready"
		}
		return h
	}

	osName := strings.ToLower(strings.TrimSpace(hostOS))
	if osName == "" {
		osName = runtime.GOOS
	}
	isWin := strings.Contains(osName, "windows")
	isMac := strings.Contains(osName, "darwin") || strings.Contains(osName, "mac")

	lower := strings.ToLower(h.Message)

	switch {
	case strings.Contains(lower, "not found") ||
		strings.Contains(lower, "not installed") ||
		strings.Contains(lower, "executable file not found"):
		if h.StatusCode == "" {
			h.StatusCode = "not_installed"
		}
		if len(h.NextSteps) == 0 {
			h.NextSteps = []string{
				"Install " + id + " on the HomeOps host, or set a custom binary path in Advanced settings.",
				"Click Check status once installed.",
			}
		}
		if h.CopyableCommand == "" {
			h.CopyableCommand, h.CopyableLabel = osInstallHint(id, isWin, isMac)
		}
	case strings.Contains(lower, "connection refused") ||
		strings.Contains(lower, "actively refused") ||
		strings.Contains(lower, "unreachable") ||
		strings.Contains(lower, "not running") ||
		strings.Contains(lower, "service is stopped") ||
		strings.Contains(lower, "daemon is not running") ||
		strings.Contains(lower, "tailscaled"):
		if h.StatusCode == "" {
			h.StatusCode = "service_stopped"
		}
		if len(h.NextSteps) == 0 {
			if id == "tailscale" {
				h.NextSteps = []string{
					"Click Start Tailscale to launch the host service and app.",
					"If HomeOps runs in a container or lacks permission, run the start command on the host and click Check status.",
				}
			} else if id == "caddy" {
				h.NextSteps = []string{
					"Click Start Caddy to launch the local proxy, or deploy the Caddy app from the Catalog.",
					"Verify the Admin API URL in Settings, then click Check status.",
				}
			} else {
				h.NextSteps = []string{
					"Start the service on the HomeOps host.",
					"Verify the endpoint or socket path in Settings, then click Check status.",
				}
			}
		}
		if h.CopyableCommand == "" {
			h.CopyableCommand, h.CopyableLabel = osStartHint(id, isWin, isMac)
		}
	case strings.Contains(lower, "needs approval"):
		if h.StatusCode == "" {
			h.StatusCode = "approval_needed"
		}
		if len(h.NextSteps) == 0 {
			h.NextSteps = []string{
				"Open Review device approval and approve this HomeOps host in your tailnet admin console.",
				"HomeOps will automatically detect approval and connect.",
			}
		}
	case strings.Contains(lower, "needs sign-in"):
		if h.StatusCode == "" {
			h.StatusCode = "needs_auth"
		}
		if len(h.NextSteps) == 0 {
			h.NextSteps = []string{
				"Click Connect (up) to generate a sign-in link, then open it to authenticate this host.",
				"For headless hosts, you can paste an Auth Key in Connection & Credentials and click Save.",
			}
		}
	case strings.Contains(lower, "not configured") ||
		strings.Contains(lower, "missing") ||
		strings.Contains(lower, "required"):
		if h.StatusCode == "" {
			h.StatusCode = "not_configured"
		}
		if len(h.NextSteps) == 0 {
			h.NextSteps = categoryUnconfiguredSteps(cat, id)
		}
	}

	return h
}

func osLabel(isWin, isMac bool, action string) string {
	if isWin {
		return "Windows " + action
	}
	if isMac {
		return "macOS " + action
	}
	return "Linux " + action
}

func osInstallHint(id string, isWin, isMac bool) (string, string) {
	label := osLabel(isWin, isMac, "install command")
	switch id {
	case "tailscale":
		if isWin {
			return "winget install Tailscale.Tailscale", label
		}
		if isMac {
			return "brew install --cask tailscale", label
		}
		return "curl -fsSL https://tailscale.com/install.sh | sh", label
	case "caddy":
		if isWin {
			return "winget install CaddyServer.Caddy", label
		}
		if isMac {
			return "brew install caddy", label
		}
		return "sudo apt install -y caddy", label
	case "cloudflared":
		if isWin {
			return "winget install Cloudflare.cloudflared", label
		}
		if isMac {
			return "brew install cloudflared", label
		}
		return "sudo apt install -y cloudflared", label
	case "restic":
		if isWin {
			return "winget install restic.restic", label
		}
		if isMac {
			return "brew install restic", label
		}
		return "sudo apt install -y restic", label
	case "wireguard":
		if isWin {
			return "winget install WireGuard.WireGuard", label
		}
		if isMac {
			return "brew install wireguard-tools", label
		}
		return "sudo apt install -y wireguard-tools", label
	case "docker_compose":
		if isWin {
			return "winget install Docker.DockerDesktop", label
		}
		if isMac {
			return "brew install --cask docker", label
		}
		return "curl -fsSL https://get.docker.com | sh", label
	case "ollama":
		if isWin {
			return "winget install Ollama.Ollama", label
		}
		if isMac {
			return "brew install ollama", label
		}
		return "curl -fsSL https://ollama.com/install.sh | sh", label
	default:
		return "", ""
	}
}

func osStartHint(id string, isWin, isMac bool) (string, string) {
	label := osLabel(isWin, isMac, "start command")
	switch id {
	case "tailscale":
		if isWin {
			return "sc start Tailscale", label
		}
		if isMac {
			return "open -a Tailscale", label
		}
		return "sudo systemctl start tailscaled", label
	case "caddy":
		if isWin {
			return `caddy run --config C:\Users\%USERNAME%\homeops\ingress\Caddyfile`, label
		}
		if isMac {
			return "brew services start caddy", label
		}
		return "sudo systemctl start caddy", label
	case "cloudflared":
		return "cloudflared tunnel --no-autoupdate run --token <TUNNEL_TOKEN>", label
	case "ollama":
		return "ollama serve", label
	case "docker_compose":
		if isWin {
			return "Start Docker Desktop or Podman", label
		}
		if isMac {
			return "open -a Docker", label
		}
		return "sudo systemctl start docker", label
	default:
		return "", ""
	}
}

func categoryUnconfiguredSteps(cat spi.ProviderCategory, id string) []string {
	switch cat {
	case spi.CategoryDNS:
		return []string{
			"Enter your DNS API token in Connection & Credentials below (with DNS edit permissions).",
			"Click Save, then click Fetch Zones to pick your Base Domain.",
		}
	case spi.CategoryAI:
		if id == "ollama" {
			return []string{
				"Ensure Ollama is running on the host (or enter its endpoint URL below).",
				"Enter the model name (e.g. llama3.2) and click Save.",
			}
		}
		return []string{
			"Paste your API key in Connection & Credentials below.",
			"Choose a model in Options & Behavior, then click Save.",
		}
	case spi.CategoryNotifier:
		return []string{
			"Enter your webhook URL or notification topic below.",
			"Click Save, then click Send Test Alert to verify delivery.",
		}
	case spi.CategoryBackup:
		return []string{
			"Set your backup repository path/URL and encryption password below.",
			"Click Save to verify repository access.",
		}
	case spi.CategoryAuth:
		return []string{
			"Enter your OIDC Issuer URL, Client ID, and Client Secret below.",
			"Click Save to verify discovery metadata.",
		}
	default:
		return []string{
			"Fill in the required fields in Settings below.",
			"Click Save to apply and verify.",
		}
	}
}
