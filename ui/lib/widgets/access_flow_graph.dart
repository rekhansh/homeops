import 'package:material_ui/material_ui.dart';

import '../core/models/models.dart';
import '../core/nodes/node_manager.dart';
import '../features/providers/provider_detail_screen.dart';
import '../theme/theme_tokens.dart';
import 'ui_kit.dart';

/// Reusable visual request pipeline: Client -> Access -> DNS -> Proxy -> TLS -> Target.
///
/// Clicking any integration node opens its [ProviderDetailScreen] directly.
class AccessFlowGraph extends StatelessWidget {
  const AccessFlowGraph({
    super.key,
    required this.nodes,
    required this.accessId,
    required this.dnsId,
    required this.proxyId,
    required this.certId,
    this.targetLabel = 'Apps',
    this.targetIcon = Icons.apps,
    this.healthCache = const {},
    this.stageOptions,
    this.onSelectStage,
    this.onProviderUpdated,
  });

  final NodeManager nodes;
  final String accessId;
  final String dnsId;
  final String proxyId;
  final String certId;
  final String targetLabel;
  final IconData targetIcon;
  final Map<String, Map<String, dynamic>> healthCache;
  final Map<String, List<({String id, String label})>>? stageOptions;
  final void Function(String category, String id)? onSelectStage;
  final VoidCallback? onProviderUpdated;

  /// Builds an [AccessFlowGraph] from a high-level access mode and node routing defaults.
  factory AccessFlowGraph.fromAccessMode({
    Key? key,
    required NodeManager nodes,
    required String accessMode,
    String routeStyle = '',
    String dnsOverride = '',
    String ingressOverride = '',
    String certOverride = '',
    String targetLabel = 'Apps',
    IconData targetIcon = Icons.apps,
    Map<String, Map<String, dynamic>> healthCache = const {},
    Map<String, List<({String id, String label})>>? stageOptions,
    void Function(String category, String id)? onSelectStage,
    VoidCallback? onProviderUpdated,
  }) {
    final routing = nodes.status?.routing;
    String pickEnabled(String cat, String preferred, String fallback) {
      if (preferred.isNotEmpty) return preferred;
      final list = nodes.providers.where((p) => p.category == cat).toList();
      final enabled = list.where((p) => p.enabled).firstOrNull;
      if (enabled != null) return enabled.id;
      return list.isNotEmpty ? list.first.id : fallback;
    }

    late final String accessId;
    late final String dnsId;
    late final String proxyId;
    late final String certId;

    final isDirect = routeStyle == 'direct_port' || ingressOverride == 'none';
    switch (accessMode) {
      case 'tailscale_private':
        accessId = pickEnabled(
            'remote_access', routing?.remoteAccessId ?? '', 'tailscale');
        dnsId = dnsOverride.isNotEmpty ? dnsOverride : 'none';
        proxyId = isDirect
            ? 'direct_port'
            : pickEnabled(
                'ingress',
                ingressOverride.isNotEmpty
                    ? ingressOverride
                    : (routing?.ingressId ?? ''),
                'direct_port');
        certId = proxyId == 'direct_port'
            ? 'none'
            : pickEnabled(
                'cert',
                certOverride.isNotEmpty
                    ? certOverride
                    : (routing?.privateCertId ?? ''),
                'local_ca');
      case 'wifi_lan':
        accessId = 'wifi_lan';
        dnsId = 'none';
        proxyId = 'direct_port';
        certId = 'none';
      case 'public':
        accessId = 'lan_only';
        dnsId = pickEnabled(
            'dns',
            dnsOverride.isNotEmpty
                ? dnsOverride
                : (routing?.dnsProviderId ?? ''),
            'none');
        proxyId = isDirect
            ? 'direct_port'
            : pickEnabled(
                'ingress',
                ingressOverride.isNotEmpty
                    ? ingressOverride
                    : (routing?.ingressId ?? ''),
                'caddy');
        certId = (proxyId == 'direct_port' || proxyId == 'cloudflared')
            ? 'none'
            : pickEnabled(
                'cert',
                certOverride.isNotEmpty
                    ? certOverride
                    : (routing?.publicCertId ?? ''),
                'acme_dns01');
      case 'no_domain':
        accessId = 'lan_only';
        dnsId = 'none';
        proxyId = 'direct_port';
        certId = 'none';
      default: // lan_only
        accessId = 'lan_only';
        dnsId = dnsOverride.isNotEmpty ? dnsOverride : 'none';
        proxyId = isDirect
            ? 'direct_port'
            : pickEnabled(
                'ingress',
                ingressOverride.isNotEmpty
                    ? ingressOverride
                    : (routing?.ingressId ?? ''),
                'caddy');
        certId = proxyId == 'direct_port'
            ? 'none'
            : pickEnabled(
                'cert',
                certOverride.isNotEmpty
                    ? certOverride
                    : (routing?.privateCertId ?? ''),
                'local_ca');
    }

    return AccessFlowGraph(
      key: key,
      nodes: nodes,
      accessId: accessId,
      dnsId: dnsId,
      proxyId: proxyId,
      certId: certId,
      targetLabel: targetLabel,
      targetIcon: targetIcon,
      healthCache: healthCache,
      stageOptions: stageOptions,
      onSelectStage: onSelectStage,
      onProviderUpdated: onProviderUpdated,
    );
  }

  ProviderMeta? _findProvider(String category, String id) {
    for (final p in nodes.providers) {
      if (p.category == category && p.id == id) return p;
    }
    return null;
  }

  bool _stageReady(String id, String cat) {
    if (id == 'none' ||
        id == 'direct_port' ||
        id == 'wifi_lan' ||
        id == 'lan_only') {
      return true;
    }
    final provider = _findProvider(cat, id);
    final healthState =
        healthCache['$cat/$id']?['state']?.toString().toLowerCase();
    return healthState == 'healthy' ||
        (healthState == null && (provider?.enabled ?? false));
  }

  @override
  Widget build(BuildContext context) {
    final palette = Theme.of(context).extension<HomeopsPalette>();
    final accessReady = _stageReady(accessId, 'remote_access');
    final dnsReady = _stageReady(dnsId, 'dns');
    final proxyReady = _stageReady(proxyId, 'ingress');
    final certReady = _stageReady(certId, 'cert');

    return SingleChildScrollView(
      scrollDirection: Axis.horizontal,
      child: Row(
        crossAxisAlignment: CrossAxisAlignment.center,
        children: [
          _endpointNode(context, palette, Icons.devices, 'Client'),
          _flowConnector(palette, true, muted: false),
          _flowNode(
            context,
            palette,
            accessId,
            'remote_access',
            'LAN',
            stageTitle: 'Access',
          ),
          _flowConnector(
            palette,
            accessReady,
            muted: accessId == 'lan_only' || accessId == 'wifi_lan',
          ),
          _flowNode(
            context,
            palette,
            dnsId,
            'dns',
            'No DNS',
            stageTitle: 'DNS',
          ),
          _flowConnector(palette, dnsReady, muted: dnsId == 'none'),
          _flowNode(
            context,
            palette,
            proxyId,
            'ingress',
            'Direct Port',
            stageTitle: 'Proxy',
          ),
          _flowConnector(palette, proxyReady, muted: proxyId == 'direct_port'),
          _flowNode(
            context,
            palette,
            certId,
            'cert',
            'HTTP',
            stageTitle: 'TLS',
          ),
          _flowConnector(palette, certReady, muted: certId == 'none'),
          _endpointNode(context, palette, targetIcon, targetLabel),
        ],
      ),
    );
  }

  Widget _endpointNode(
    BuildContext context,
    HomeopsPalette? palette,
    IconData icon,
    String label,
  ) {
    return Container(
      padding: const EdgeInsets.symmetric(horizontal: 10, vertical: 8),
      decoration: BoxDecoration(
        color: palette?.elevated ??
            Theme.of(context).colorScheme.surfaceContainerHighest,
        borderRadius: BorderRadius.circular(10),
        border: Border.all(
          color: (palette?.border ?? Theme.of(context).dividerColor)
              .withValues(alpha: 0.7),
        ),
      ),
      child: Column(
        mainAxisSize: MainAxisSize.min,
        children: [
          Icon(icon, size: 16, color: palette?.muted),
          const SizedBox(height: 3),
          Text(
            label,
            style: TextStyle(
              fontSize: 10.5,
              fontWeight: FontWeight.w600,
              color: palette?.muted,
            ),
          ),
        ],
      ),
    );
  }

  Widget _flowConnector(
    HomeopsPalette? palette,
    bool ready, {
    required bool muted,
  }) {
    final color = muted
        ? (palette?.muted ?? Colors.grey).withValues(alpha: 0.45)
        : (ready
            ? (palette?.healthy ?? Colors.green)
            : (palette?.warning ?? Colors.amber));
    return Padding(
      padding: const EdgeInsets.symmetric(horizontal: 2),
      child: Row(
        mainAxisSize: MainAxisSize.min,
        children: [
          Container(width: 14, height: 2, color: color),
          Icon(Icons.arrow_right, size: 16, color: color),
        ],
      ),
    );
  }

  Widget _flowNode(
    BuildContext context,
    HomeopsPalette? palette,
    String id,
    String cat,
    String fallbackText, {
    required String stageTitle,
  }) {
    final isOff = id == 'none' || id == 'direct_port';
    final isLocalMode = id == 'wifi_lan' || id == 'lan_only';
    final provider = (isOff || isLocalMode) ? null : _findProvider(cat, id);
    final isReady = _stageReady(id, cat);
    final label = isOff
        ? fallbackText
        : (id == 'wifi_lan'
            ? 'Wi-Fi'
            : (id == 'lan_only' ? 'LAN' : (provider?.displayName ?? id)));
    final borderColor = isOff
        ? (palette?.border ?? Theme.of(context).dividerColor)
            .withValues(alpha: 0.5)
        : (isReady
                ? (palette?.healthy ?? Colors.green)
                : (palette?.warning ?? Colors.amber))
            .withValues(alpha: 0.55);

    final options = stageOptions?[cat];
    final canSelect = onSelectStage != null && options != null && options.isNotEmpty;

    Future<void> openProviderConfig() async {
      if (provider == null) return;
      await Navigator.of(context).push<void>(
        MaterialPageRoute(
          builder: (_) => ProviderDetailScreen(
            nodes: nodes,
            provider: provider,
            initialHealth: healthCache['$cat/$id'],
          ),
        ),
      );
      onProviderUpdated?.call();
    }

    final nodeBody = Container(
      padding: const EdgeInsets.symmetric(horizontal: 10, vertical: 7),
      decoration: BoxDecoration(
        color: palette?.elevated ??
            Theme.of(context).colorScheme.surfaceContainerHighest,
        borderRadius: BorderRadius.circular(10),
        border: Border.all(color: borderColor),
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        mainAxisSize: MainAxisSize.min,
        children: [
          Padding(
            padding: const EdgeInsets.only(bottom: 3),
            child: Row(
              mainAxisSize: MainAxisSize.min,
              children: [
                Text(
                  stageTitle.toUpperCase(),
                  style: TextStyle(
                    fontSize: 9.5,
                    letterSpacing: 0.5,
                    fontWeight: FontWeight.w700,
                    color: palette?.muted,
                  ),
                ),
                if (canSelect) ...[
                  const SizedBox(width: 2),
                  Icon(Icons.arrow_drop_down, size: 13, color: palette?.muted),
                ],
              ],
            ),
          ),
          Row(
            mainAxisSize: MainAxisSize.min,
            children: [
              ProviderIconBadge(providerId: id, category: cat, size: 16),
              const SizedBox(width: 6),
              Text(
                label,
                style: TextStyle(
                  fontSize: 11.5,
                  fontWeight: FontWeight.w600,
                  color: isOff ? palette?.muted : null,
                ),
              ),
              if (!isOff && !isLocalMode) ...[
                const SizedBox(width: 5),
                Icon(
                  isReady ? Icons.check_circle : Icons.warning_amber_rounded,
                  size: 13,
                  color: isReady
                      ? (palette?.healthy ?? Colors.green)
                      : (palette?.warning ?? Colors.amber),
                ),
              ],
              if (canSelect && provider != null) ...[
                const SizedBox(width: 6),
                Tooltip(
                  message: 'Configure ${provider.displayName}',
                  child: InkWell(
                    borderRadius: BorderRadius.circular(6),
                    onTap: openProviderConfig,
                    child: Padding(
                      padding: const EdgeInsets.all(2),
                      child: Icon(
                        Icons.tune,
                        size: 13,
                        color: palette?.muted,
                      ),
                    ),
                  ),
                ),
              ],
            ],
          ),
        ],
      ),
    );

    if (canSelect) {
      return Tooltip(
        message: 'Change $stageTitle provider',
        child: PopupMenuButton<String>(
          padding: EdgeInsets.zero,
          tooltip: '',
          initialValue: id,
          onSelected: (val) => onSelectStage!(cat, val),
          itemBuilder: (_) => [
            for (final opt in options)
              PopupMenuItem<String>(
                value: opt.id,
                child: Row(
                  children: [
                    Icon(
                      opt.id == id ? Icons.check : Icons.circle_outlined,
                      size: 15,
                      color: opt.id == id
                          ? Theme.of(context).colorScheme.primary
                          : palette?.muted,
                    ),
                    const SizedBox(width: 8),
                    Flexible(
                      child: Text(
                        opt.label,
                        overflow: TextOverflow.ellipsis,
                      ),
                    ),
                  ],
                ),
              ),
          ],
          child: nodeBody,
        ),
      );
    }

    return Tooltip(
      message: provider != null
          ? 'Click to configure ${provider.displayName}'
          : label,
      child: InkWell(
        borderRadius: BorderRadius.circular(10),
        onTap: provider == null ? null : openProviderConfig,
        child: nodeBody,
      ),
    );
  }
}
