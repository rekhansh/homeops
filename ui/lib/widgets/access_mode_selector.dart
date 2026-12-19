import 'package:material_ui/material_ui.dart';

import '../theme/theme_tokens.dart';

class AccessModeOption {
  const AccessModeOption({
    required this.id,
    required this.title,
    required this.description,
    required this.example,
    required this.icon,
    this.isWarning = false,
  });

  final String id;
  final String title;
  final String description;
  final String example;
  final IconData icon;
  final bool isWarning;
}

const List<AccessModeOption> kAccessModeOptions = [
  AccessModeOption(
    id: 'no_domain',
    title: 'Localhost / Direct Port',
    description: 'Host port only with zero proxy, LAN bridge, or DNS setup.',
    example: 'http://<node-ip>:8080',
    icon: Icons.bolt_outlined,
  ),
  AccessModeOption(
    id: 'wifi_lan',
    title: 'Wi-Fi IP & Port',
    description:
        'Open on phones & laptops on your Wi-Fi via http://<lan-ip>:<port> (auto-bridges Podman).',
    example: 'http://192.168.x.x:8080',
    icon: Icons.wifi_tethering,
  ),
  AccessModeOption(
    id: 'lan_only',
    title: 'Local Domain HTTPS',
    description:
        'Local *.home.arpa HTTPS via Reverse Proxy + Local CA; external IPs get 403.',
    example: 'https://app.home.arpa',
    icon: Icons.lan_outlined,
  ),
  AccessModeOption(
    id: 'tailscale_private',
    title: 'Private Mesh VPN',
    description:
        'Private to your VPN/mesh devices (direct port without Caddy, or DNS/path via proxy).',
    example: 'http://<mesh-host>:8080',
    icon: Icons.vpn_lock_outlined,
  ),
  AccessModeOption(
    id: 'public',
    title: 'Public HTTPS',
    description:
        'Exposed to the internet with ACME TLS. Requires DNS domain & Public IP.',
    example: 'https://app.<your-domain>',
    icon: Icons.public,
    isWarning: true,
  ),
];

/// Compact, space-efficient access mode chip selector with hover/tap info tooltips.
class AccessModeSelector extends StatelessWidget {
  const AccessModeSelector({
    super.key,
    required this.selectedId,
    required this.onSelected,
    this.showSelectedDescription = true,
  });

  final String selectedId;
  final ValueChanged<String> onSelected;
  final bool showSelectedDescription;

  @override
  Widget build(BuildContext context) {
    final palette = Theme.of(context).extension<HomeopsPalette>();
    final primary = Theme.of(context).colorScheme.primary;
    final selectedOpt =
        kAccessModeOptions.where((o) => o.id == selectedId).firstOrNull;

    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        Wrap(
          spacing: 8,
          runSpacing: 8,
          children: [
            for (final opt in kAccessModeOptions)
              Tooltip(
                message: '${opt.description}\nExample: ${opt.example}',
                waitDuration: const Duration(milliseconds: 250),
                child: ChoiceChip(
                  avatar: Icon(
                    opt.icon,
                    size: 16,
                    color: opt.isWarning && selectedId == opt.id
                        ? (palette?.warning ?? Colors.amber)
                        : null,
                  ),
                  label: Row(
                    mainAxisSize: MainAxisSize.min,
                    children: [
                      Flexible(
                        child: Text(
                          opt.title,
                          overflow: TextOverflow.ellipsis,
                        ),
                      ),
                      const SizedBox(width: 4),
                      Icon(
                        Icons.info_outline,
                        size: 13.5,
                        color: palette?.muted,
                      ),
                    ],
                  ),
                  selected: selectedId == opt.id,
                  selectedColor: opt.isWarning
                      ? (palette?.warning ?? Colors.amber).withValues(alpha: 0.18)
                      : primary.withValues(alpha: 0.16),
                  onSelected: (_) => onSelected(opt.id),
                ),
              ),
          ],
        ),
        if (showSelectedDescription && selectedOpt != null) ...[
          const SizedBox(height: 8),
          Text(
            '${selectedOpt.description} (${selectedOpt.example})',
            style: TextStyle(fontSize: 12, color: palette?.muted),
          ),
        ],
      ],
    );
  }
}

/// Reusable notice shown when an app does not support URL path routing (`/app`).
class RouteSupportNote extends StatelessWidget {
  const RouteSupportNote({
    super.key,
    required this.appName,
    required this.supportsPathRouting,
  });

  final String appName;
  final bool supportsPathRouting;

  @override
  Widget build(BuildContext context) {
    if (supportsPathRouting) return const SizedBox.shrink();
    final palette = Theme.of(context).extension<HomeopsPalette>();
    return Text(
      '$appName does not support URL path routing (its UI requires root /). Use DNS Name (Subdomain) instead.',
      style: TextStyle(
        fontSize: 12,
        color: palette?.warning ?? Colors.amber,
      ),
    );
  }
}
