import 'dart:async';

import 'package:material_ui/material_ui.dart';

import '../../core/models/models.dart';
import '../../core/nodes/node_manager.dart';
import '../../theme/theme_tokens.dart';
import '../../widgets/ui_kit.dart';
import '../remote_access/tailscale_status.dart';
import 'integration_status.dart';
import 'provider_detail_screen.dart';

export '../remote_access/access_flow_panel.dart' show buildTrafficSampleUrl;

class ProvidersScreen extends StatefulWidget {
  const ProvidersScreen({
    super.key,
    required this.nodes,
    this.onOpenRemoteAccess,
    this.onOpenAccessFlow,
    this.onOpenBackups,
    this.onOpenAI,
    this.initialTab = 0,
  });

  final NodeManager nodes;
  final VoidCallback? onOpenRemoteAccess;
  final VoidCallback? onOpenAccessFlow;
  final VoidCallback? onOpenBackups;
  final VoidCallback? onOpenAI;
  final int initialTab;

  @override
  State<ProvidersScreen> createState() => _ProvidersScreenState();
}

class _ProvidersScreenState extends State<ProvidersScreen> {
  final Map<String, Map<String, dynamic>> _healthCache = {};
  final Set<String> _checkingIds = {};
  String _integrationFilter = 'all'; // all | network | ai | backups | system
  String _searchQuery = '';
  bool _configuredOnly = false;
  bool _hideSystem = false;
  bool _checkingAll = false;
  bool _gridView = true;

  static const Set<String> _systemCategories = {
    'runtime',
    'catalog',
    'auth',
    'secret_store',
  };

  static const Set<String> _networkCategories = {
    'remote_access',
    'dns',
    'ingress',
    'cert',
  };

  static const Set<String> _backupAlertCategories = {
    'backup',
    'notifier',
  };

  @override
  void initState() {
    super.initState();
    if (widget.nodes.isAuthenticated && widget.nodes.providers.isNotEmpty) {
      unawaited(_checkAllHealth());
    }
  }

  @override
  void didUpdateWidget(covariant ProvidersScreen oldWidget) {
    super.didUpdateWidget(oldWidget);
    if (widget.nodes.isAuthenticated &&
        widget.nodes.providers.isNotEmpty &&
        _healthCache.isEmpty &&
        !_checkingAll) {
      unawaited(_checkAllHealth());
    }
  }

  Future<void> _checkSingleHealth(ProviderMeta p) async {
    final key = '${p.category}/${p.id}';
    if (_checkingIds.contains(key)) return;
    setState(() => _checkingIds.add(key));
    try {
      final res = await widget.nodes.client.verifyProvider(p.category, p.id);
      if (mounted) {
        setState(() {
          _healthCache[key] = res;
          _checkingIds.remove(key);
        });
      }
    } catch (e) {
      if (mounted) {
        setState(() {
          _healthCache[key] = {'state': 'warn', 'message': e.toString()};
          _checkingIds.remove(key);
        });
      }
    }
  }

  String _configuredSummary(ProviderMeta p) {
    final domain = p.configuredSettings['baseDomain']?.toString() ?? '';
    if (domain.isNotEmpty) return domain;
    final model = p.configuredSettings['model']?.toString() ?? '';
    if (model.isNotEmpty) return 'Model: $model';
    final endpoint = p.configuredSettings['endpoint']?.toString() ??
        p.configuredSettings['url']?.toString() ??
        '';
    if (endpoint.isNotEmpty) return endpoint;
    if (p.configuredSecrets.isNotEmpty) {
      final count = p.configuredSecrets.length;
      return '$count secret${count == 1 ? '' : 's'} saved';
    }
    return '';
  }

  Future<void> _checkAllHealth() async {
    if (_checkingAll || widget.nodes.providers.isEmpty) return;
    final keys = widget.nodes.providers.map((p) => '${p.category}/${p.id}').toSet();
    setState(() {
      _checkingAll = true;
      _checkingIds.addAll(keys);
    });
    try {
      await Future.wait(
        widget.nodes.providers.map((p) async {
          final key = '${p.category}/${p.id}';
          try {
            final res = await widget.nodes.client.verifyProvider(p.category, p.id);
            if (mounted) {
              setState(() {
                _healthCache[key] = res;
                _checkingIds.remove(key);
              });
            }
          } catch (e) {
            if (mounted) {
              setState(() {
                _healthCache[key] = {'state': 'warn', 'message': e.toString()};
                _checkingIds.remove(key);
              });
            }
          }
        }),
      );
    } finally {
      if (mounted) {
        setState(() {
          _checkingAll = false;
          _checkingIds.clear();
        });
      }
    }
  }

  String _categoryLabel(String category) {
    switch (category) {
      case 'remote_access':
        return 'Access & Mesh';
      case 'dns':
        return 'DNS Domain';
      case 'ingress':
        return 'Reverse Proxy';
      case 'cert':
        return 'HTTPS Certificates';
      case 'runtime':
        return 'Container Runtime';
      case 'catalog':
        return 'App Catalog';
      case 'auth':
        return 'Auth & Pairing';
      case 'secret_store':
        return 'Secret Vault';
      case 'ai':
        return 'AI Diagnostics';
      case 'backup':
        return 'Backups';
      case 'notifier':
        return 'Alert Channel';
      default:
        return category;
    }
  }

  String _formatCapability(String cap) {
    switch (cap.toLowerCase()) {
      case 'records.upsert':
        return 'Auto DNS';
      case 'acme.dns01':
        return 'Wildcard TLS';
      case 'proxy.route':
        return 'HTTPS Proxy';
      case 'mesh_vpn':
      case 'mesh_ip':
        return 'Mesh IP';
      case 'magic_dns':
        return 'MagicDNS';
      case 'peer_discovery':
        return 'Peer Discovery';
      case 'serve':
        return 'HTTPS Serve';
      case 'multi_arch':
        return 'Multi-Arch';
      case 'compose_templates':
        return 'Compose Stacks';
      default:
        return cap
            .replaceAll('.', ' ')
            .split(RegExp(r'[_\s]+'))
            .where((s) => s.isNotEmpty)
            .map((s) => s[0].toUpperCase() + s.substring(1))
            .join(' ');
    }
  }

  String _cardSummaryText(ProviderMeta p, Map<String, dynamic>? health) {
    final msg = health?['message']?.toString() ?? '';
    final state = health?['state']?.toString() ?? '';
    if (msg.isEmpty) return p.description;
    if (state == 'healthy') return msg;
    final lower = msg.toLowerCase();
    if (lower.contains('dial tcp') || lower.contains('connectex')) {
      return '${p.displayName} is not reachable on the host. Open to start or configure.';
    }
    return msg;
  }

  Widget _buildStatusBadge(ProviderMeta p, String key) {
    final isChecking = _checkingIds.contains(key);
    if (isChecking) {
      return StatusPill.checking();
    }
    final health = _healthCache[key];
    final stateStr = health?['state']?.toString() ?? '';
    final msg = health?['message']?.toString() ?? '';
    if (p.id == 'tailscale' && stateStr.isNotEmpty) {
      final ts = TailscaleStatusInfo.fromHealth(
        healthState: stateStr,
        healthMessage: msg,
      );
      return StatusPill(label: ts.label, kind: ts.statusKind);
    }
    if (stateStr.isNotEmpty) {
      final info = IntegrationStatusInfo.fromProvider(
        provider: p,
        healthState: stateStr,
        healthMessage: msg,
        enabled: p.enabled || _systemCategories.contains(p.category),
        checking: false,
        isSystemProvider: _systemCategories.contains(p.category),
      );
      return StatusPill(label: info.label, kind: info.statusKind);
    }
    if (p.enabled) {
      return const StatusPill(label: 'Configured', kind: 'info', icon: Icons.circle);
    }
    return const StatusPill(label: 'Needs setup', kind: 'neutral');
  }

  @override
  Widget build(BuildContext context) {
    final palette = Theme.of(context).extension<HomeopsPalette>();
    final primary = Theme.of(context).colorScheme.primary;

    return Padding(
      padding: responsivePagePadding(context),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          SectionHeader(
            title: 'Integrations',
            subtitle: 'Connect, configure, and health-check your infrastructure, AI, backup, and alert integrations',
            trailing: Wrap(
              spacing: 8,
              runSpacing: 8,
              crossAxisAlignment: WrapCrossAlignment.center,
              children: [
                ConstrainedBox(
                  constraints: BoxConstraints(
                    maxWidth: MediaQuery.sizeOf(context).width < 680 ? 180 : 220,
                  ),
                  child: TextField(
                    decoration: const InputDecoration(
                      hintText: 'Search providers...',
                      prefixIcon: Icon(Icons.search, size: 17),
                      isDense: true,
                      contentPadding:
                          EdgeInsets.symmetric(horizontal: 10, vertical: 8),
                    ),
                    onChanged: (v) => setState(() => _searchQuery = v),
                  ),
                ),
                OutlinedButton.icon(
                  onPressed: _checkingAll ? null : _checkAllHealth,
                  icon: _checkingAll
                      ? const SizedBox(
                          width: 14,
                          height: 14,
                          child: CircularProgressIndicator(strokeWidth: 2),
                        )
                      : const Icon(Icons.health_and_safety_outlined, size: 17),
                  label: Text(_checkingAll ? 'Checking...' : 'Check Health'),
                ),
              ],
            ),
          ),
          if (widget.nodes.loading && widget.nodes.providers.isNotEmpty) ...[
            const SizedBox(height: 8),
            const LinearProgressIndicator(minHeight: 2),
          ],
          const SizedBox(height: 10),
          Expanded(
            child: widget.nodes.loading && widget.nodes.providers.isEmpty
                ? const LoadingStateGrid(
                    message: 'Loading integrations...',
                    maxCrossAxisExtent: 460,
                    mainAxisExtent: 182,
                  )
                : SingleChildScrollView(
                    child: _buildIntegrationsTab(context, palette, primary),
                  ),
          ),
        ],
      ),
    );
  }

  Widget _buildIntegrationsTab(
    BuildContext context,
    HomeopsPalette? palette,
    Color primary,
  ) {
    final allProviders = widget.nodes.providers;
    final networkProviders =
        allProviders.where((p) => _networkCategories.contains(p.category)).toList();
    final aiProviders =
        allProviders.where((p) => p.category == 'ai').toList();
    final backupAlertProviders =
        allProviders.where((p) => _backupAlertCategories.contains(p.category)).toList();
    final systemProviders =
        allProviders.where((p) => _systemCategories.contains(p.category)).toList();

    final baseVisible = switch (_integrationFilter) {
      'network' => networkProviders,
      'ai' => aiProviders,
      'backups' => backupAlertProviders,
      'system' => systemProviders,
      _ => allProviders,
    };

    final q = _searchQuery.trim().toLowerCase();
    final visible = baseVisible.where((p) {
      if (_hideSystem && _systemCategories.contains(p.category)) return false;
      if (_configuredOnly && !p.enabled && p.configuredSettings.isEmpty) return false;
      if (q.isEmpty) return true;
      return p.displayName.toLowerCase().contains(q) ||
          p.id.toLowerCase().contains(q) ||
          p.category.toLowerCase().contains(q) ||
          p.description.toLowerCase().contains(q);
    }).toList();

    final configuredCount = allProviders.where((p) => p.enabled || p.configuredSettings.isNotEmpty).length;
    final healthyCount = _healthCache.values.where((h) => h['state']?.toString().toLowerCase() == 'healthy').length;
    final issueCount = _healthCache.values.where((h) {
      final st = h['state']?.toString().toLowerCase() ?? '';
      return st == 'degraded' || st == 'unhealthy' || st == 'error';
    }).length;

    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        Row(
          children: [
            Expanded(
              child: SingleChildScrollView(
                scrollDirection: Axis.horizontal,
                child: Row(
                  children: [
                    ChoiceChip(
                      label: Text('All (${allProviders.length})'),
                      selected: _integrationFilter == 'all',
                      onSelected: (_) =>
                          setState(() => _integrationFilter = 'all'),
                    ),
                    const SizedBox(width: 6),
                    ChoiceChip(
                      label: Text('Network & TLS (${networkProviders.length})'),
                      selected: _integrationFilter == 'network',
                      onSelected: (_) =>
                          setState(() => _integrationFilter = 'network'),
                    ),
                    if (aiProviders.isNotEmpty) ...[
                      const SizedBox(width: 6),
                      ChoiceChip(
                        label: Text('AI & Diagnostics (${aiProviders.length})'),
                        selected: _integrationFilter == 'ai',
                        onSelected: (_) =>
                            setState(() => _integrationFilter = 'ai'),
                      ),
                    ],
                    if (backupAlertProviders.isNotEmpty) ...[
                      const SizedBox(width: 6),
                      ChoiceChip(
                        label: Text(
                            'Backups & Alerts (${backupAlertProviders.length})'),
                        selected: _integrationFilter == 'backups',
                        onSelected: (_) =>
                            setState(() => _integrationFilter = 'backups'),
                      ),
                    ],
                    if (_integrationFilter == 'system') ...[
                      const SizedBox(width: 6),
                      ChoiceChip(
                        label: Text('System Engines (${systemProviders.length})'),
                        selected: true,
                        onSelected: (_) =>
                            setState(() => _integrationFilter = 'all'),
                      ),
                    ],
                  ],
                ),
              ),
            ),
            const SizedBox(width: 8),
            PopupMenuButton<String>(
              tooltip: 'More filters',
              onSelected: (val) {
                switch (val) {
                  case 'system':
                    setState(() {
                      _integrationFilter =
                          _integrationFilter == 'system' ? 'all' : 'system';
                      _hideSystem = false;
                    });
                  case 'hide_system':
                    setState(() {
                      _hideSystem = !_hideSystem;
                      if (_hideSystem && _integrationFilter == 'system') {
                        _integrationFilter = 'all';
                      }
                    });
                  case 'configured':
                    setState(() => _configuredOnly = !_configuredOnly);
                }
              },
              itemBuilder: (_) => [
                PopupMenuItem<String>(
                  value: 'system',
                  child: Row(
                    children: [
                      Icon(
                        _integrationFilter == 'system'
                            ? Icons.check
                            : Icons.circle_outlined,
                        size: 16,
                      ),
                      const SizedBox(width: 8),
                      Flexible(
                        child: Text(
                          'System Engines (${systemProviders.length})',
                          overflow: TextOverflow.ellipsis,
                        ),
                      ),
                    ],
                  ),
                ),
                if (systemProviders.isNotEmpty)
                  PopupMenuItem<String>(
                    value: 'hide_system',
                    child: Row(
                      children: [
                        Icon(
                          _hideSystem
                              ? Icons.check_box
                              : Icons.check_box_outline_blank,
                          size: 16,
                        ),
                        const SizedBox(width: 8),
                        Flexible(
                          child: Text(
                            'Hide System (${systemProviders.length})',
                            overflow: TextOverflow.ellipsis,
                          ),
                        ),
                      ],
                    ),
                  ),
                PopupMenuItem<String>(
                  value: 'configured',
                  child: Row(
                    children: [
                      Icon(
                        _configuredOnly
                            ? Icons.check_box
                            : Icons.check_box_outline_blank,
                        size: 16,
                      ),
                      const SizedBox(width: 8),
                      Flexible(
                        child: Text(
                          'Active Only ($configuredCount)',
                          overflow: TextOverflow.ellipsis,
                        ),
                      ),
                    ],
                  ),
                ),
              ],
              child: Chip(
                avatar: const Icon(Icons.filter_list, size: 16),
                label: Text(
                  (_hideSystem || _configuredOnly || _integrationFilter == 'system')
                      ? 'Filters (${(_hideSystem ? 1 : 0) + (_configuredOnly ? 1 : 0) + (_integrationFilter == 'system' ? 1 : 0)})'
                      : 'Filters',
                ),
              ),
            ),
            const SizedBox(width: 8),
            ViewModeToggle(
              isGrid: _gridView,
              onChanged: (v) => setState(() => _gridView = v),
            ),
          ],
        ),
        const SizedBox(height: 8),
        Text(
          [
            'Showing ${visible.length} of ${allProviders.length}',
            '$configuredCount Active',
            if (_healthCache.isNotEmpty) '$healthyCount Healthy',
            if (issueCount > 0) '$issueCount Attention',
          ].join(' • '),
          style: TextStyle(
            fontSize: 12,
            color: palette?.muted,
            fontWeight: FontWeight.w500,
          ),
        ),
        const SizedBox(height: 10),
        if (visible.isEmpty)
          EmptyStateCard(
            icon: Icons.extension_outlined,
            title: 'No matching integrations',
            message: 'Try clearing the search query or switching category filters.',
            action: (_searchQuery.isNotEmpty || _configuredOnly || _integrationFilter != 'all')
                ? OutlinedButton(
                    onPressed: () => setState(() {
                      _searchQuery = '';
                      _configuredOnly = false;
                      _integrationFilter = 'all';
                    }),
                    child: const Text('Reset Filters'),
                  )
                : null,
          )
        else
          LayoutBuilder(
            builder: (context, constraints) {
              if (!_gridView || constraints.maxWidth < 600) {
                return Column(
                  children: visible
                      .map((p) => _buildCompactIntegrationTile(context, palette, p))
                      .toList(),
                );
              }
              final cols = constraints.maxWidth >= 980 ? 3 : 2;
              const spacing = 14.0;
              final cardWidth = (constraints.maxWidth - spacing * (cols - 1)) / cols;
              return Wrap(
                spacing: spacing,
                runSpacing: spacing,
                children: visible
                    .map(
                      (p) => SizedBox(
                        width: cardWidth,
                        child: _buildDesktopIntegrationCard(context, palette, primary, p),
                      ),
                    )
                    .toList(),
              );
            },
          ),
      ],
    );
  }

  Widget _buildCompactIntegrationTile(
    BuildContext context,
    HomeopsPalette? palette,
    ProviderMeta p,
  ) {
    final key = '${p.category}/${p.id}';
    final health = _healthCache[key];
    final props = (p.configSchema['properties'] as Map<String, dynamic>?) ?? const {};
    return Padding(
      padding: const EdgeInsets.only(bottom: 10),
      child: Card(
        child: InkWell(
          borderRadius: BorderRadius.circular(14),
          onTap: () => _configure(context, p),
          child: Padding(
            padding: const EdgeInsets.all(14),
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Row(
                  children: [
                    ProviderIconBadge(providerId: p.id, category: p.category, size: 34),
                    const SizedBox(width: 12),
                    Expanded(
                      child: Column(
                        crossAxisAlignment: CrossAxisAlignment.start,
                        children: [
                          Text(
                            p.displayName,
                            overflow: TextOverflow.ellipsis,
                            style: const TextStyle(fontWeight: FontWeight.w600, fontSize: 14.5),
                          ),
                          Text(
                            '${_categoryLabel(p.category)}${_systemCategories.contains(p.category) ? ' • System' : ''}',
                            style: TextStyle(fontSize: 12, color: palette?.muted),
                          ),
                        ],
                      ),
                    ),
                    _buildStatusBadge(p, key),
                  ],
                ),
                const SizedBox(height: 8),
                Text(
                  _cardSummaryText(p, health),
                  maxLines: 2,
                  overflow: TextOverflow.ellipsis,
                  style: TextStyle(fontSize: 12, color: palette?.muted),
                ),
                const SizedBox(height: 10),
                Row(
                  mainAxisAlignment: MainAxisAlignment.end,
                  children: [
                    FilledButton.tonal(
                      onPressed: () => _configure(context, p),
                      child: Text(props.isEmpty ? 'Inspect' : 'Configure'),
                    ),
                  ],
                ),
              ],
            ),
          ),
        ),
      ),
    );
  }

  Widget _buildDesktopIntegrationCard(
    BuildContext context,
    HomeopsPalette? palette,
    Color primary,
    ProviderMeta p,
  ) {
    final key = '${p.category}/${p.id}';
    final isChecking = _checkingIds.contains(key);
    final health = _healthCache[key];
    final props = (p.configSchema['properties'] as Map<String, dynamic>?) ?? const {};
    final domainSetting = _configuredSummary(p);

    return SectionCard(
      footer: Row(
        children: [
          Expanded(
            child: Text(
              p.capabilities.take(2).map(_formatCapability).join(' • '),
              overflow: TextOverflow.ellipsis,
              style: TextStyle(fontSize: 11, fontWeight: FontWeight.w500, color: palette?.muted),
            ),
          ),
          IconButton(
            tooltip: 'Test health',
            visualDensity: VisualDensity.compact,
            onPressed: isChecking ? null : () => _checkSingleHealth(p),
            icon: isChecking
                ? const SizedBox(
                    width: 14,
                    height: 14,
                    child: CircularProgressIndicator(strokeWidth: 2),
                  )
                : const Icon(Icons.health_and_safety_outlined, size: 17),
          ),
          FilledButton.tonalIcon(
            onPressed: () => _configure(context, p),
            icon: Icon(props.isEmpty ? Icons.info_outline : Icons.tune, size: 15),
            label: Text(props.isEmpty ? 'Inspect' : 'Configure'),
          ),
        ],
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        mainAxisSize: MainAxisSize.min,
        children: [
          Row(
            children: [
              ProviderIconBadge(providerId: p.id, category: p.category, size: 40),
                const SizedBox(width: 12),
                Expanded(
                  child: Column(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: [
                      Text(
                        p.displayName,
                        overflow: TextOverflow.ellipsis,
                        style: const TextStyle(fontWeight: FontWeight.w700, fontSize: 14.5),
                      ),
                      Text(
                        '${_categoryLabel(p.category)}${p.version.isNotEmpty ? ' • v${p.version}' : ''}${_systemCategories.contains(p.category) ? ' • System' : ''}',
                        overflow: TextOverflow.ellipsis,
                        style: TextStyle(fontSize: 11.5, color: palette?.muted),
                      ),
                    ],
                  ),
                ),
                const SizedBox(width: 6),
                _buildStatusBadge(p, key),
              ],
            ),
            const SizedBox(height: 10),
            SizedBox(
              height: 40,
              child: Text(
                isChecking
                    ? 'Checking integration status...'
                    : _cardSummaryText(p, health),
                maxLines: 2,
                overflow: TextOverflow.ellipsis,
                style: TextStyle(fontSize: 12.5, color: palette?.muted, height: 1.38),
              ),
            ),
            if (domainSetting.isNotEmpty) ...[
              const SizedBox(height: 6),
              Container(
                padding: const EdgeInsets.symmetric(horizontal: 8, vertical: 3),
                decoration: BoxDecoration(
                  color: primary.withValues(alpha: 0.10),
                  borderRadius: BorderRadius.circular(6),
                ),
                child: Text(
                  domainSetting,
                  overflow: TextOverflow.ellipsis,
                  style: TextStyle(fontSize: 11.5, fontWeight: FontWeight.w600, color: primary),
                ),
              ),
            ],
        ],
      ),
    );
  }

  Future<void> _configure(BuildContext context, ProviderMeta p) async {
    await Navigator.of(context).push<void>(
      MaterialPageRoute(
        builder: (_) => ProviderDetailScreen(
          nodes: widget.nodes,
          provider: p,
          initialHealth: _healthCache['${p.category}/${p.id}'],
          onHealthUpdated: (health) {
            if (mounted && health.isNotEmpty) {
              setState(() => _healthCache['${p.category}/${p.id}'] = health);
            }
          },
        ),
      ),
    );
  }
}
