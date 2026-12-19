import 'package:material_ui/material_ui.dart';

import '../../core/nodes/node_manager.dart';
import '../../core/utils/setup_commands.dart';
import '../../theme/theme_tokens.dart';
import '../../widgets/ui_kit.dart';

class HelpScreen extends StatefulWidget {
  const HelpScreen({
    super.key,
    required this.nodes,
    this.onNavigate,
  });

  final NodeManager nodes;
  final ValueChanged<int>? onNavigate;

  @override
  State<HelpScreen> createState() => _HelpScreenState();
}

class _HelpScreenState extends State<HelpScreen> {
  String _selectedOs = 'windows';

  @override
  void initState() {
    super.initState();
    final os = (widget.nodes.status?.os ?? widget.nodes.preflight?.os ?? '').toLowerCase();
    if (os.contains('darwin') || os.contains('mac')) {
      _selectedOs = 'macos';
    } else if (os.contains('linux')) {
      _selectedOs = 'linux';
    } else {
      _selectedOs = 'windows';
    }
  }

  @override
  Widget build(BuildContext context) {
    final palette = Theme.of(context).extension<HomeopsPalette>();
    final primary = Theme.of(context).colorScheme.primary;
    final preflight = widget.nodes.preflight;
    final runtimeReady = preflight?.runtimeReady ?? false;
    final runtimeCheck = preflight?.checks.where((c) => c.name == 'container_runtime').firstOrNull;
    final dataRoot = widget.nodes.status?.dataRoot ?? '';
    final isWindows = _selectedOs == 'windows';
    final caddyCmd = dataRoot.isNotEmpty
        ? PlatformSetupCommands.caddyRunCommand(dataRoot: dataRoot, isWindows: isWindows)
        : (isWindows
            ? r'caddy run --config "C:\Users\<you>\homeops\ingress\Caddyfile"'
            : 'caddy run --config "\$HOME/homeops-data/ingress/Caddyfile"');

    return SingleChildScrollView(
      padding: responsivePagePadding(context),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          SectionHeader(
            title: 'Help & Setup Guide',
            subtitle: 'Container runtime setup, networking modes, reverse proxy, and troubleshooting',
            trailing: OutlinedButton.icon(
              onPressed: widget.nodes.loading ? null : widget.nodes.refreshAll,
              icon: const Icon(Icons.refresh, size: 17),
              label: const Text('Re-check System'),
            ),
          ),
          const SizedBox(height: 16),
          Card(
            child: Padding(
              padding: const EdgeInsets.all(18),
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  Wrap(
                    spacing: 10,
                    runSpacing: 8,
                    alignment: WrapAlignment.spaceBetween,
                    crossAxisAlignment: WrapCrossAlignment.center,
                    children: [
                      Row(
                        mainAxisSize: MainAxisSize.min,
                        children: [
                          Icon(Icons.developer_board_outlined, size: 19, color: primary),
                          const SizedBox(width: 8),
                          const Flexible(
                            child: Text(
                              '1. Container Runtime Setup (Docker / Podman)',
                              style: TextStyle(fontSize: 15.5, fontWeight: FontWeight.w700),
                            ),
                          ),
                        ],
                      ),
                      StatusPill(
                        label: runtimeReady ? 'Runtime Ready' : 'Action Needed',
                        kind: runtimeReady ? 'healthy' : 'warning',
                      ),
                    ],
                  ),
                  if (runtimeCheck != null && runtimeCheck.detail.isNotEmpty) ...[
                    const SizedBox(height: 8),
                    Text(
                      runtimeCheck.detail,
                      style: TextStyle(fontSize: 13, color: palette?.muted),
                    ),
                  ],
                  const SizedBox(height: 12),
                  Wrap(
                    spacing: 8,
                    runSpacing: 8,
                    children: [
                      for (final os in const [
                        ('windows', 'Windows'),
                        ('macos', 'macOS'),
                        ('linux', 'Linux'),
                      ])
                        ChoiceChip(
                          label: Text(os.$2),
                          selected: _selectedOs == os.$1,
                          onSelected: (_) => setState(() => _selectedOs = os.$1),
                        ),
                    ],
                  ),
                  const SizedBox(height: 12),
                  if (_selectedOs == 'windows') ...[
                    _CommandRow(
                      label: 'Install Docker Desktop (recommended)',
                      command: 'winget install Docker.DockerDesktop',
                      palette: palette,
                    ),
                    _CommandRow(
                      label: 'Or install Podman Desktop / CLI',
                      command: 'winget install RedHat.Podman',
                      palette: palette,
                    ),
                    _CommandRow(
                      label: 'Initialize Podman machine (if using Podman)',
                      command: 'podman machine init && podman machine start',
                      palette: palette,
                    ),
                    _CommandRow(
                      label: 'Verify Compose is available',
                      command: 'docker compose version',
                      palette: palette,
                    ),
                  ] else if (_selectedOs == 'macos') ...[
                    _CommandRow(
                      label: 'Install Docker Desktop (Homebrew)',
                      command: 'brew install --cask docker',
                      palette: palette,
                    ),
                    _CommandRow(
                      label: 'Or install OrbStack (lightweight)',
                      command: 'brew install --cask orbstack',
                      palette: palette,
                    ),
                    _CommandRow(
                      label: 'Verify Docker & Compose',
                      command: 'docker info && docker compose version',
                      palette: palette,
                    ),
                  ] else ...[
                    _CommandRow(
                      label: 'Install Docker Engine + Compose plugin',
                      command: 'curl -fsSL https://get.docker.com | sh && sudo usermod -aG docker \$USER',
                      palette: palette,
                    ),
                    _CommandRow(
                      label: 'Or enable rootless Podman socket',
                      command: 'sudo apt-get install -y podman podman-compose && systemctl --user enable --now podman.socket',
                      palette: palette,
                    ),
                    _CommandRow(
                      label: 'Verify container runtime',
                      command: 'docker info && docker compose version',
                      palette: palette,
                    ),
                  ],
                  const SizedBox(height: 6),
                  Text(
                    'Tip: On Windows, start Docker Desktop (or Podman Machine) first so the Docker socket is active, then click Re-check System.',
                    style: TextStyle(fontSize: 12, color: palette?.muted),
                  ),
                ],
              ),
            ),
          ),
          const SizedBox(height: 16),
          LayoutBuilder(
            builder: (context, constraints) {
              final sideBySide = constraints.maxWidth >= 860;
              final accessGuide = _buildAccessModesCard(context, palette, primary);
              final proxyAndRemote = _buildProxyAndRemoteCard(context, palette, primary, caddyCmd, isWindows);
              if (!sideBySide) {
                return Column(
                  crossAxisAlignment: CrossAxisAlignment.stretch,
                  children: [
                    accessGuide,
                    const SizedBox(height: 16),
                    proxyAndRemote,
                  ],
                );
              }
              return Row(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  Expanded(child: accessGuide),
                  const SizedBox(width: 16),
                  Expanded(child: proxyAndRemote),
                ],
              );
            },
          ),
          const SizedBox(height: 16),
          Card(
            child: Padding(
              padding: const EdgeInsets.all(18),
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  Row(
                    children: [
                      Icon(Icons.terminal, size: 18, color: primary),
                      const SizedBox(width: 8),
                      const Flexible(
                        child: Text(
                          '4. Daemon Flags, Remote Binding & Password Reset',
                          style: TextStyle(fontSize: 15, fontWeight: FontWeight.w700),
                        ),
                      ),
                    ],
                  ),
                  const SizedBox(height: 10),
                  _CommandRow(
                    label: 'Run HomeOps bound to all interfaces (LAN + VPN)',
                    command: 'homeopsd -addr 0.0.0.0:8080',
                    palette: palette,
                  ),
                  _CommandRow(
                    label: 'Reset forgotten admin passphrase',
                    command: 'homeops reset-password',
                    palette: palette,
                  ),
                  const SizedBox(height: 6),
                  Wrap(
                    spacing: 10,
                    runSpacing: 8,
                    children: [
                      if (widget.onNavigate != null) ...[
                        FilledButton.tonalIcon(
                          onPressed: () => widget.onNavigate!(3),
                          icon: const Icon(Icons.hub_outlined, size: 16),
                          label: const Text('Open Providers'),
                        ),
                        FilledButton.tonalIcon(
                          onPressed: () => widget.onNavigate!(4),
                          icon: const Icon(Icons.vpn_lock_outlined, size: 16),
                          label: const Text('Open Remote Access'),
                        ),
                        OutlinedButton.icon(
                          onPressed: () => widget.onNavigate!(5),
                          icon: const Icon(Icons.qr_code_2, size: 16),
                          label: const Text('Pair Mobile Device'),
                        ),
                      ],
                    ],
                  ),
                ],
              ),
            ),
          ),
        ],
      ),
    );
  }

  Widget _buildAccessModesCard(
    BuildContext context,
    HomeopsPalette? palette,
    Color primary,
  ) {
    const modes = [
      (
        'Direct Port',
        'Fastest local mode: http://localhost:<port>. Needs no Caddy, DNS, or certificates.',
      ),
      (
        'Wi-Fi / LAN',
        'Lets phones & laptops on your Wi-Fi open http://<lan-ip>:<port>. Allow the port in Windows Firewall if blocked.',
      ),
      (
        'Private Mesh VPN',
        'Uses Tailscale / WireGuard / Headscale. Direct Port works with zero Caddy; pick Subdomain or URL Path if you want friendly HTTPS names.',
      ),
      (
        'LAN HTTPS',
        'Friendly *.home.arpa or /path HTTPS behind Caddy + Local Internal CA. Export the Root CA (.crt) from Providers → Local Internal CA to remove browser warnings.',
      ),
      (
        'Public HTTPS',
        'Exposes an app over the internet using Cloudflare or Route 53 + ACME DNS-01. Requires a Public IPv4 and router port 80/443 forwarding.',
      ),
    ];

    return Card(
      child: Padding(
        padding: const EdgeInsets.all(18),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Row(
              children: [
                Icon(Icons.alt_route, size: 18, color: primary),
                const SizedBox(width: 8),
                const Flexible(
                  child: Text(
                    '2. Choosing an Access Mode',
                    style: TextStyle(fontSize: 15, fontWeight: FontWeight.w700),
                  ),
                ),
              ],
            ),
            const SizedBox(height: 10),
            for (final m in modes)
              Padding(
                padding: const EdgeInsets.only(bottom: 10),
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    Text(m.$1, style: const TextStyle(fontWeight: FontWeight.w700, fontSize: 13.5)),
                    const SizedBox(height: 2),
                    Text(m.$2, style: TextStyle(fontSize: 12.5, color: palette?.muted)),
                  ],
                ),
              ),
          ],
        ),
      ),
    );
  }

  Widget _buildProxyAndRemoteCard(
    BuildContext context,
    HomeopsPalette? palette,
    Color primary,
    String caddyCmd,
    bool isWindows,
  ) {
    return Card(
      child: Padding(
        padding: const EdgeInsets.all(18),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Row(
              children: [
                Icon(Icons.dns_outlined, size: 18, color: primary),
                const SizedBox(width: 8),
                const Flexible(
                  child: Text(
                    '3. Caddy Proxy, Domains & Paths',
                    style: TextStyle(fontSize: 15, fontWeight: FontWeight.w700),
                  ),
                ),
              ],
            ),
            const SizedBox(height: 10),
            Text(
              'Caddy is only needed when routing DNS names (status.home.arpa) or URL paths (domain.com/status). Direct Port and Private Mesh VPN Direct Port bypass Caddy.',
              style: TextStyle(fontSize: 12.5, color: palette?.muted),
            ),
            const SizedBox(height: 12),
            _CommandRow(
              label: 'Start Caddy with HomeOps Caddyfile',
              command: caddyCmd,
              palette: palette,
            ),
            _CommandRow(
              label: 'Local hosts file location',
              command: PlatformSetupCommands.defaultHostsPath(isWindows: isWindows),
              palette: palette,
            ),
            const SizedBox(height: 6),
            Text(
              'To connect from your phone over Tailscale: install Tailscale on both this node and your phone, open Remote Access → Enable Tailscale Access, and open the Phone URL.',
              style: TextStyle(fontSize: 12.5, color: palette?.muted),
            ),
          ],
        ),
      ),
    );
  }
}

class _CommandRow extends StatelessWidget {
  const _CommandRow({
    required this.label,
    required this.command,
    required this.palette,
  });

  final String label;
  final String command;
  final HomeopsPalette? palette;

  @override
  Widget build(BuildContext context) {
    return Padding(
      padding: const EdgeInsets.only(bottom: 10),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Text(label, style: const TextStyle(fontSize: 12.5, fontWeight: FontWeight.w600)),
          const SizedBox(height: 4),
          Container(
            padding: const EdgeInsets.symmetric(horizontal: 10, vertical: 6),
            decoration: BoxDecoration(
              color: palette?.elevated ?? Theme.of(context).colorScheme.surfaceContainerHighest,
              borderRadius: BorderRadius.circular(8),
              border: Border.all(color: palette?.border ?? Theme.of(context).dividerColor),
            ),
            child: Row(
              children: [
                Expanded(
                  child: SelectableText(
                    command,
                    style: TextStyle(
                      fontSize: 12,
                      fontFamily: palette?.monoFont ?? 'monospace',
                    ),
                  ),
                ),
                InlineIconButton(
                  tooltip: 'Copy command',
                  icon: Icons.copy,
                  size: 16,
                  onPressed: () => copyToClipboard(context, command, message: 'Copied to clipboard'),
                ),
              ],
            ),
          ),
        ],
      ),
    );
  }
}
