import 'package:material_ui/material_ui.dart';

import '../../core/models/models.dart';
import '../../core/nodes/node_manager.dart';
import '../../schema_forms/schema_form_builder.dart';
import '../../theme/theme_tokens.dart';
import '../../widgets/access_mode_selector.dart';
import '../../widgets/ui_kit.dart';
import '../apps/expose_port_dialog.dart';

class CatalogScreen extends StatefulWidget {
  const CatalogScreen({
    super.key,
    required this.nodes,
    this.onDeployed,
  });

  final NodeManager nodes;
  final VoidCallback? onDeployed;

  @override
  State<CatalogScreen> createState() => _CatalogScreenState();
}

class _CatalogScreenState extends State<CatalogScreen> {
  String _query = '';
  String _category = 'all';
  bool _showIncompatible = false;
  bool _installedOnly = false;
  String _sortBy = 'default'; // default | name | category | ram
  bool _gridView = true;

  String _formatCategory(String raw) {
    switch (raw.toLowerCase()) {
      case 'all':
        return 'All';
      case 'ai':
        return 'AI';
      case 'home_automation':
        return 'Home Automation';
      default:
        return raw
            .split(RegExp(r'[_-]+'))
            .where((s) => s.isNotEmpty)
            .map((s) => s[0].toUpperCase() + s.substring(1).toLowerCase())
            .join(' ');
    }
  }

  String _formatArch(String raw) {
    final clean = raw.replaceFirst('linux/', '').toLowerCase();
    switch (clean) {
      case 'amd64':
        return 'AMD64';
      case 'arm64':
        return 'ARM64';
      case 'armv7':
        return 'ARMv7';
      default:
        return clean.toUpperCase();
    }
  }

  @override
  Widget build(BuildContext context) {
    final palette = Theme.of(context).extension<HomeopsPalette>();
    final installedIds = widget.nodes.apps.map((a) => a.id).toSet();

    final incompatibleCount = widget.nodes.catalog.where((a) => !a.compatible).length;
    final visibleBase = _showIncompatible
        ? widget.nodes.catalog
        : widget.nodes.catalog.where((a) => a.compatible).toList();

    final categories = <String>{'all', ...visibleBase.map((c) => c.category)};
    final categoryCounts = <String, int>{'all': visibleBase.length};
    for (final item in visibleBase) {
      categoryCounts[item.category] = (categoryCounts[item.category] ?? 0) + 1;
    }

    final filtered = visibleBase.where((app) {
      if (_category != 'all' && app.category != _category) return false;
      if (_installedOnly && !installedIds.contains(app.id)) return false;
      if (_query.isNotEmpty) {
        final q = _query.toLowerCase();
        return app.name.toLowerCase().contains(q) ||
            app.id.toLowerCase().contains(q) ||
            app.category.toLowerCase().contains(q) ||
            app.tagline.toLowerCase().contains(q);
      }
      return true;
    }).toList();

    if (_sortBy != 'default') {
      filtered.sort((a, b) {
        switch (_sortBy) {
          case 'category':
            final c = a.category.compareTo(b.category);
            return c != 0 ? c : a.name.toLowerCase().compareTo(b.name.toLowerCase());
          case 'ram':
            final ar = a.requirements?.minRamMb ?? 0;
            final br = b.requirements?.minRamMb ?? 0;
            return ar != br ? ar.compareTo(br) : a.name.toLowerCase().compareTo(b.name.toLowerCase());
          case 'name':
            return a.name.toLowerCase().compareTo(b.name.toLowerCase());
          default:
            return 0;
        }
      });
    }

    return Padding(
      padding: responsivePagePadding(context),
      child: CustomScrollView(
        slivers: [
          SliverToBoxAdapter(
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.stretch,
              children: [
                SectionHeader(
                  title: 'App Catalog',
                  subtitle:
                      'Curated stacks compatible with your host architecture, or import your own Compose file',
                  trailing: Wrap(
                    spacing: 8,
                    runSpacing: 8,
                    crossAxisAlignment: WrapCrossAlignment.center,
                    children: [
                      OutlinedButton.icon(
                        onPressed: () => _openGitCatalogsModal(context),
                        icon: const Icon(Icons.source_outlined, size: 16),
                        label: const Text('Git Catalogs'),
                      ),
                      OutlinedButton.icon(
                        onPressed: () => _openComposeImport(context),
                        icon: const Icon(Icons.upload_file, size: 16),
                        label: const Text('Import Compose YAML'),
                      ),
                      OutlinedButton.icon(
                        onPressed: () =>
                            showExposeLocalPortDialog(context, widget.nodes),
                        icon: const Icon(Icons.lan_outlined, size: 16),
                        label: const Text('Expose Local Port'),
                      ),
                    ],
                  ),
                ),
                if (widget.nodes.loading && widget.nodes.catalog.isNotEmpty) ...[
                  const SizedBox(height: 8),
                  const LinearProgressIndicator(minHeight: 2),
                ],
                const SizedBox(height: 10),
                Builder(
                  builder: (context) {
                    const preferredQuick = ['monitoring', 'media', 'ai', 'automation'];
                    final quickCats = <String>['all'];
                    for (final p in preferredQuick) {
                      if (categories.contains(p) && quickCats.length < 4) {
                        quickCats.add(p);
                      }
                    }
                    for (final c in categories) {
                      if (!quickCats.contains(c) && quickCats.length < 4) {
                        quickCats.add(c);
                      }
                    }
                    if (!quickCats.contains(_category) && _category != 'all') {
                      quickCats.add(_category);
                    }
                    return SingleChildScrollView(
                      scrollDirection: Axis.horizontal,
                      child: Row(
                        children: [
                          for (final cat in quickCats) ...[
                            ChoiceChip(
                              label: Text(
                                  '${_formatCategory(cat)} (${categoryCounts[cat] ?? 0})'),
                              selected: _category == cat,
                              onSelected: (_) => setState(() => _category = cat),
                            ),
                            const SizedBox(width: 6),
                          ],
                          if (installedIds.isNotEmpty) ...[
                            FilterChip(
                              label: Text('Installed (${installedIds.length})'),
                              selected: _installedOnly,
                              onSelected: (v) =>
                                  setState(() => _installedOnly = v),
                            ),
                            const SizedBox(width: 6),
                          ],
                          PopupMenuButton<String>(
                            tooltip: 'All categories & filters',
                            onSelected: (val) {
                              if (val == '__unsupported__') {
                                setState(() =>
                                    _showIncompatible = !_showIncompatible);
                              } else {
                                setState(() => _category = val);
                              }
                            },
                            itemBuilder: (_) => [
                              for (final cat in categories)
                                PopupMenuItem<String>(
                                  value: cat,
                                  child: Row(
                                    children: [
                                      Icon(
                                        _category == cat
                                            ? Icons.check
                                            : Icons.circle_outlined,
                                        size: 15,
                                        color: _category == cat
                                            ? Theme.of(context)
                                                .colorScheme
                                                .primary
                                            : palette?.muted,
                                      ),
                                      const SizedBox(width: 8),
                                      Flexible(
                                        child: Text(
                                          '${_formatCategory(cat)} (${categoryCounts[cat] ?? 0})',
                                          overflow: TextOverflow.ellipsis,
                                        ),
                                      ),
                                    ],
                                  ),
                                ),
                              if (incompatibleCount > 0) ...[
                                const PopupMenuDivider(),
                                PopupMenuItem<String>(
                                  value: '__unsupported__',
                                  child: Row(
                                    children: [
                                      Icon(
                                        _showIncompatible
                                            ? Icons.check_box
                                            : Icons.check_box_outline_blank,
                                        size: 16,
                                      ),
                                      const SizedBox(width: 8),
                                      Flexible(
                                        child: Text(
                                          'Show Unsupported ($incompatibleCount)',
                                          overflow: TextOverflow.ellipsis,
                                        ),
                                      ),
                                    ],
                                  ),
                                ),
                              ],
                            ],
                            child: Chip(
                              avatar: const Icon(Icons.filter_list, size: 16),
                              label: Text(
                                _showIncompatible
                                    ? 'Filter (1)'
                                    : 'All Categories',
                              ),
                            ),
                          ),
                        ],
                      ),
                    );
                  },
                ),
                const SizedBox(height: 8),
                LayoutBuilder(
                  builder: (context, constraints) {
                    final searchField = SizedBox(
                      width: constraints.maxWidth < 600 ? 150 : 220,
                      child: TextField(
                        decoration: const InputDecoration(
                          hintText: 'Search catalog...',
                          prefixIcon: Icon(Icons.search, size: 17),
                          isDense: true,
                          contentPadding: EdgeInsets.symmetric(
                              horizontal: 10, vertical: 8),
                        ),
                        onChanged: (v) => setState(() => _query = v.trim()),
                      ),
                    );
                    final sortDropdown = DropdownButtonHideUnderline(
                      child: DropdownButton<String>(
                        value: _sortBy,
                        isDense: true,
                        style: TextStyle(
                            fontSize: 12,
                            color: palette?.muted,
                            fontWeight: FontWeight.w600),
                        items: const [
                          DropdownMenuItem(
                              value: 'default', child: Text('Sort: Featured')),
                          DropdownMenuItem(
                              value: 'name', child: Text('Sort: Name (A–Z)')),
                          DropdownMenuItem(
                              value: 'category', child: Text('Sort: Category')),
                          DropdownMenuItem(
                              value: 'ram', child: Text('Sort: Memory')),
                        ],
                        onChanged: (v) {
                          if (v != null) setState(() => _sortBy = v);
                        },
                      ),
                    );
                    final toggle = ViewModeToggle(
                      isGrid: _gridView,
                      onChanged: (v) => setState(() => _gridView = v),
                    );
                    if (constraints.maxWidth < 600) {
                      return Wrap(
                        spacing: 8,
                        runSpacing: 8,
                        crossAxisAlignment: WrapCrossAlignment.center,
                        alignment: WrapAlignment.spaceBetween,
                        children: [
                          searchField,
                          sortDropdown,
                          toggle,
                        ],
                      );
                    }
                    return Row(
                      children: [
                        searchField,
                        const SizedBox(width: 12),
                        Expanded(
                          child: Text(
                            'Showing ${filtered.length} of ${visibleBase.length} stacks',
                            overflow: TextOverflow.ellipsis,
                            style: TextStyle(
                                fontSize: 12,
                                color: palette?.muted,
                                fontWeight: FontWeight.w500),
                          ),
                        ),
                        sortDropdown,
                        const SizedBox(width: 8),
                        toggle,
                      ],
                    );
                  },
                ),
          const SizedBox(height: 12),
              ],
            ),
          ),
          if (widget.nodes.loading && widget.nodes.catalog.isEmpty)
            const SliverToBoxAdapter(
              child: SizedBox(
                height: 360,
                child: LoadingStateGrid(
                  message: 'Loading catalog apps...',
                  maxCrossAxisExtent: 390,
                  mainAxisExtent: 256,
                ),
              ),
            )
          else if (filtered.isEmpty)
            SliverToBoxAdapter(
              child: EmptyStateCard(
                icon: Icons.search_off,
                title: 'No matching apps',
                message: 'Try clearing the search query or switching category filters.',
                action: (_query.isNotEmpty || _category != 'all' || _installedOnly)
                    ? OutlinedButton(
                        onPressed: () => setState(() {
                          _query = '';
                          _category = 'all';
                          _installedOnly = false;
                        }),
                        child: const Text('Clear Filters'),
                      )
                    : null,
              ),
            )
          else if (!_gridView)
            SliverList.separated(
              itemCount: filtered.length,
              separatorBuilder: (_, __) => const SizedBox(height: 10),
              itemBuilder: (context, index) {
                              final app = filtered[index];
                              final isInstalled = installedIds.contains(app.id);
                              return Card(
                                child: Padding(
                                  padding: const EdgeInsets.symmetric(horizontal: 16, vertical: 12),
                                  child: Row(
                                    children: [
                                      AppIconBadge(
                                        appId: app.id,
                                        category: app.category,
                                        size: 38,
                                      ),
                                      const SizedBox(width: 12),
                                      Expanded(
                                        child: Column(
                                          crossAxisAlignment: CrossAxisAlignment.start,
                                          children: [
                                            Wrap(
                                              spacing: 8,
                                              runSpacing: 4,
                                              crossAxisAlignment: WrapCrossAlignment.center,
                                              children: [
                                                Text(
                                                  app.name,
                                                  style: const TextStyle(fontWeight: FontWeight.w700, fontSize: 14.5),
                                                ),
                                                Text(
                                                  '${_formatCategory(app.category)} • v${app.version}',
                                                  style: TextStyle(fontSize: 12, color: palette?.muted),
                                                ),
                                                if (!app.compatible)
                                                  const StatusPill(label: 'Unsupported', kind: 'warning')
                                                else if (isInstalled)
                                                  const StatusPill(label: 'Installed', kind: 'healthy', icon: Icons.circle),
                                              ],
                                            ),
                                            const SizedBox(height: 4),
                                            Text(
                                              app.tagline,
                                              maxLines: 1,
                                              overflow: TextOverflow.ellipsis,
                                              style: TextStyle(fontSize: 12.5, color: palette?.muted),
                                            ),
                                          ],
                                        ),
                                      ),
                                      const SizedBox(width: 12),
                                      FilledButton.icon(
                                        onPressed: app.compatible ? () => _openDeployDialog(context, app) : null,
                                        icon: Icon(isInstalled ? Icons.replay : Icons.rocket_launch_outlined, size: 15),
                                        label: Text(isInstalled ? 'Deploy Again' : 'Deploy'),
                                      ),
                                    ],
                                  ),
                                ),
                              );
                            },
                          )
          else
            SliverGrid.builder(
                        gridDelegate: const SliverGridDelegateWithMaxCrossAxisExtent(
                          maxCrossAxisExtent: 390,
                          mainAxisExtent: 256,
                          crossAxisSpacing: 16,
                          mainAxisSpacing: 16,
                        ),
                        itemCount: filtered.length,
                        itemBuilder: (context, index) {
                          final app = filtered[index];
                          final isInstalled = installedIds.contains(app.id);
                          final req = app.requirements;
                          return Card(
                            clipBehavior: Clip.antiAlias,
                            child: Padding(
                              padding: const EdgeInsets.all(18),
                              child: Column(
                                crossAxisAlignment: CrossAxisAlignment.start,
                                children: [
                                  Row(
                                    crossAxisAlignment: CrossAxisAlignment.start,
                                    children: [
                                      AppIconBadge(
                                        appId: app.id,
                                        category: app.category,
                                        size: 44,
                                      ),
                                      const SizedBox(width: 12),
                                      Expanded(
                                        child: Column(
                                          crossAxisAlignment: CrossAxisAlignment.start,
                                          children: [
                                            Text(
                                              app.name,
                                              overflow: TextOverflow.ellipsis,
                                              style: Theme.of(context)
                                                  .textTheme
                                                  .titleMedium
                                                  ?.copyWith(fontWeight: FontWeight.w700),
                                            ),
                                            const SizedBox(height: 2),
                                            Text(
                                              '${_formatCategory(app.category)} • v${app.version}',
                                              overflow: TextOverflow.ellipsis,
                                              style: TextStyle(fontSize: 12, color: palette?.muted),
                                            ),
                                          ],
                                        ),
                                      ),
                                      const SizedBox(width: 6),
                                      if (!app.compatible)
                                        const StatusPill(label: 'Unsupported', kind: 'warning')
                                      else if (isInstalled)
                                        const StatusPill(label: 'Installed', kind: 'healthy', icon: Icons.circle)
                                      else
                                        StatusPill(label: _formatCategory(app.category), kind: 'info'),
                                    ],
                                  ),
                                  const SizedBox(height: 12),
                                  Expanded(
                                    child: Text(
                                      app.tagline,
                                      maxLines: 3,
                                      overflow: TextOverflow.ellipsis,
                                      style: TextStyle(fontSize: 13, color: palette?.muted, height: 1.4),
                                    ),
                                  ),
                                  const SizedBox(height: 8),
                                  Wrap(
                                    spacing: 6,
                                    runSpacing: 4,
                                    children: [
                                      if (app.defaultPort > 0)
                                        StatusPill(label: ':${app.defaultPort}', kind: 'neutral'),
                                      if (!app.supportsPathRouting && app.defaultPort > 0)
                                        const StatusPill(label: 'Subdomain Only', kind: 'warning'),
                                      if (req != null && req.supportsGpu)
                                        StatusPill(
                                          label: req.gpu == 'required' ? 'GPU Required' : 'GPU Ready',
                                          kind: 'info',
                                        ),
                                      if (req != null && req.minRamMb >= 256)
                                        StatusPill(
                                          label: req.minRamMb >= 1024
                                              ? '${(req.minRamMb / 1024).toStringAsFixed(req.minRamMb % 1024 == 0 ? 0 : 1)} GB+ RAM'
                                              : '${req.minRamMb} MB+ RAM',
                                          kind: 'neutral',
                                        ),
                                    ],
                                  ),
                                  const SizedBox(height: 10),
                                  Container(
                                    padding: const EdgeInsets.only(top: 10),
                                    decoration: BoxDecoration(
                                      border: Border(
                                        top: BorderSide(color: palette?.border ?? Theme.of(context).dividerColor),
                                      ),
                                    ),
                                    child: Row(
                                      mainAxisAlignment: MainAxisAlignment.spaceBetween,
                                      children: [
                                        Expanded(
                                          child: Text(
                                            app.architectures.map(_formatArch).join(' • '),
                                            overflow: TextOverflow.ellipsis,
                                            style: TextStyle(fontSize: 11, fontWeight: FontWeight.w600, color: palette?.muted),
                                          ),
                                        ),
                                        const SizedBox(width: 8),
                                        FilledButton.icon(
                                          onPressed: app.compatible ? () => _openDeployDialog(context, app) : null,
                                          icon: Icon(isInstalled ? Icons.replay : Icons.rocket_launch_outlined, size: 15),
                                          label: Text(isInstalled ? 'Deploy Again' : 'Deploy'),
                                        ),
                                      ],
                                    ),
                                  ),
                                ],
                              ),
                            ),
                          );
                        },
                      ),
        ],
      ),
    );
  }

  String _previewHint(String subdomain, String mode, int port, {String? dnsId}) {
    final sub = subdomain.isEmpty ? 'app' : subdomain;
    final baseDomain = (dnsId != null && dnsId.isNotEmpty)
        ? (dnsId == 'none' ? '' : widget.nodes.domainForDnsProvider(dnsId))
        : widget.nodes.activeBaseDomain;
    final dom = baseDomain.isNotEmpty ? baseDomain : 'home.arpa';
    switch (mode) {
      case 'tailscale_private':
        return baseDomain.isNotEmpty
            ? 'Private Mesh VPN HTTPS: https://$sub.$baseDomain'
            : 'Private Mesh VPN: direct port or MagicDNS URL across your mesh devices';
      case 'public':
        return baseDomain.isNotEmpty
            ? 'Public HTTPS route: https://$sub.$baseDomain'
            : 'Requires a configured DNS base domain in Providers';
      case 'wifi_lan':
        return 'Wi-Fi / LAN access: http://<lan-ip>:${port > 0 ? port : 80} (auto-bridged for phones & laptops on your Wi-Fi)';
      case 'no_domain':
        final direct = resolveAppEndpoints(
          AppRecord(
            id: 'preview',
            name: 'preview',
            version: '',
            accessMode: 'no_domain',
            subdomain: '',
            url: '',
            hostPort: port > 0 ? port : 80,
            status: '',
            lastError: '',
          ),
          widget.nodes.activeNode.baseUrl,
        ).directUrl;
        return 'Direct port access: ${direct.isNotEmpty ? direct : 'http://localhost:${port > 0 ? port : 80}'} (works immediately, no proxy/DNS required)';
      default:
        return 'LAN HTTPS route: https://$sub.$dom (requires Caddy + local DNS; Direct Port works without proxy)';
    }
  }

  Future<void> _openDeployDialog(BuildContext context, CatalogApp app) async {
    final defaultSub = app.defaultSubdomain.isNotEmpty ? app.defaultSubdomain : app.id;
    final idCtrl = TextEditingController(text: app.id);
    final subCtrl = TextEditingController(text: defaultSub);
    final defaultMode = widget.nodes.status?.routing.defaultAccessMode ?? '';
    String accessMode = defaultMode.isNotEmpty
        ? defaultMode
        : (widget.nodes.activeBaseDomain.isNotEmpty ? 'lan_only' : 'no_domain');
    String dnsOverride = '';
    String certOverride = '';
    String targetNodeId = widget.nodes.activeNode.id;
    bool enableGpu = app.requirements?.gpu == 'required' ||
        (app.requirements?.supportsGpu == true && (widget.nodes.preflight?.gpuVendors.isNotEmpty ?? false));
    Map<String, dynamic> envValues = {};

    final enabledDns = widget.nodes.enabledProvidersIn('dns');
    final enabledCerts = widget.nodes.enabledProvidersIn('cert');
    final showOverrides = enabledDns.length > 1 || enabledCerts.length > 1;

    await showDialog<void>(
      context: context,
      builder: (ctx) => StatefulBuilder(
        builder: (ctx, setModalState) => AlertDialog(
          title: Text('Deploy ${app.name}'),
          content: ResponsiveDialogBody(
            maxWidth: 480,
            child: SingleChildScrollView(
              child: Column(
                mainAxisSize: MainAxisSize.min,
                crossAxisAlignment: CrossAxisAlignment.stretch,
                children: [
                  if (widget.nodes.nodes.length > 1) ...[
                    DropdownButtonFormField<String>(
                      key: ValueKey('target-$targetNodeId'),
                      initialValue: targetNodeId,
                      decoration: const InputDecoration(labelText: 'Target Node', isDense: true),
                      items: widget.nodes.nodes
                          .map(
                            (n) => DropdownMenuItem(
                              value: n.id,
                              child: Text('${n.name} (${n.baseUrl.replaceFirst(RegExp(r'^https?://'), '')})'),
                            ),
                          )
                          .toList(),
                      onChanged: (v) {
                        if (v != null) setModalState(() => targetNodeId = v);
                      },
                    ),
                    const SizedBox(height: 12),
                  ],
                  TextField(
                    controller: idCtrl,
                    decoration: const InputDecoration(labelText: 'App ID'),
                  ),
                  const SizedBox(height: 12),
                  if (accessMode != 'no_domain' && accessMode != 'wifi_lan') ...[
                    TextField(
                      controller: subCtrl,
                      decoration: const InputDecoration(labelText: 'Subdomain'),
                      onChanged: (_) => setModalState(() {}),
                    ),
                    const SizedBox(height: 14),
                  ],
                  Text(
                    'Who can access this app?',
                    style: Theme.of(ctx).textTheme.labelLarge,
                  ),
                  const SizedBox(height: 8),
                  AccessModeSelector(
                    selectedId: accessMode,
                    showSelectedDescription: false,
                    onSelected: (id) => setModalState(() => accessMode = id),
                  ),
                  const SizedBox(height: 10),
                  Container(
                    padding: const EdgeInsets.symmetric(horizontal: 10, vertical: 8),
                    decoration: BoxDecoration(
                      color: accessMode == 'public'
                          ? Theme.of(ctx).colorScheme.error.withValues(alpha: 0.08)
                          : Theme.of(ctx).colorScheme.primary.withValues(alpha: 0.08),
                      borderRadius: BorderRadius.circular(8),
                    ),
                    child: Text(
                      _previewHint(subCtrl.text.trim(), accessMode, app.defaultPort, dnsId: dnsOverride),
                      style: Theme.of(ctx).textTheme.bodySmall,
                    ),
                  ),
                  if (!app.supportsPathRouting && app.defaultPort > 0) ...[
                    const SizedBox(height: 8),
                    RouteSupportNote(
                      appName: app.name,
                      supportsPathRouting: app.supportsPathRouting,
                    ),
                  ],
                  if (showOverrides) ...[
                    const SizedBox(height: 10),
                    ExpansionTile(
                      tilePadding: EdgeInsets.zero,
                      title: const Text('Custom DNS / Cert Provider (optional)', style: TextStyle(fontSize: 13.5)),
                      children: [
                        if (enabledDns.isNotEmpty) ...[
                          DropdownButtonFormField<String>(
                            initialValue: dnsOverride,
                            decoration: const InputDecoration(labelText: 'DNS Provider', isDense: true),
                            items: [
                              const DropdownMenuItem(value: '', child: Text('Use Node Default')),
                              const DropdownMenuItem(value: 'none', child: Text('No External DNS')),
                              ...enabledDns.map(
                                (p) => DropdownMenuItem(value: p.id, child: Text(p.displayName)),
                              ),
                            ],
                            onChanged: (v) {
                              if (v != null) setModalState(() => dnsOverride = v);
                            },
                          ),
                          const SizedBox(height: 10),
                        ],
                        if (enabledCerts.isNotEmpty)
                          DropdownButtonFormField<String>(
                            initialValue: certOverride,
                            decoration: const InputDecoration(labelText: 'TLS Certificate Provider', isDense: true),
                            items: [
                              const DropdownMenuItem(value: '', child: Text('Auto (based on access mode)')),
                              const DropdownMenuItem(value: 'none', child: Text('Disable TLS (HTTP only)')),
                              ...enabledCerts.map(
                                (p) => DropdownMenuItem(value: p.id, child: Text(p.displayName)),
                              ),
                            ],
                            onChanged: (v) {
                              if (v != null) setModalState(() => certOverride = v);
                            },
                          ),
                      ],
                    ),
                  ],
                  if (app.requirements?.supportsGpu == true) ...[
                    const SizedBox(height: 8),
                    Row(
                      children: [
                        Expanded(
                          child: Row(
                            children: [
                              const Flexible(
                                child: Text(
                                  'GPU Hardware Acceleration',
                                  style: TextStyle(fontSize: 13.5),
                                  overflow: TextOverflow.ellipsis,
                                ),
                              ),
                              const SizedBox(width: 6),
                              Tooltip(
                                message: (widget.nodes.preflight?.gpuVendors.isNotEmpty ?? false)
                                    ? 'Detected host GPU: ${widget.nodes.preflight!.gpuVendors.join(', ')}'
                                    : 'No host GPU detected — will inject /dev/dri or NVIDIA preset if enabled',
                                child: const Icon(Icons.info_outline, size: 15),
                              ),
                            ],
                          ),
                        ),
                        Switch(
                          value: enableGpu,
                          onChanged: (v) => setModalState(() => enableGpu = v),
                        ),
                      ],
                    ),
                  ],
                  if ((app.configSchema['properties'] as Map<String, dynamic>? ?? const {}).isNotEmpty) ...[
                    const SizedBox(height: 12),
                    ExpansionTile(
                      tilePadding: EdgeInsets.zero,
                      title: const Text('Port & Environment Settings', style: TextStyle(fontSize: 14)),
                      children: [
                        Padding(
                          padding: const EdgeInsets.only(top: 8),
                          child: SchemaFormBuilder(
                            schema: app.configSchema,
                            onChanged: (vals) => envValues = vals,
                          ),
                        ),
                      ],
                    ),
                  ],
                ],
              ),
            ),
          ),
          actions: [
            TextButton(onPressed: () => Navigator.pop(ctx), child: const Text('Cancel')),
            FilledButton(
              onPressed: () async {
                Navigator.pop(ctx);
                final envStr = envValues.map((k, v) => MapEntry(k, v.toString()));
                final targetNode = widget.nodes.nodes.where((n) => n.id == targetNodeId).firstOrNull ??
                    widget.nodes.activeNode;
                final targetClient = widget.nodes.clientForNode(targetNode);
                try {
                  await targetClient.deployApp(
                    catalogId: app.id,
                    appId: idCtrl.text.trim(),
                    subdomain: subCtrl.text.trim(),
                    accessMode: accessMode,
                    dnsProviderId: dnsOverride.isEmpty ? null : dnsOverride,
                    certProviderId: certOverride.isEmpty ? null : certOverride,
                    enableGpu: enableGpu,
                    env: envStr,
                  );
                  if (targetNode.id == widget.nodes.activeNode.id) {
                    await widget.nodes.refreshAll();
                    widget.onDeployed?.call();
                  } else if (context.mounted) {
                    ScaffoldMessenger.of(context).showSnackBar(
                      SnackBar(
                        content: Text('Deployed ${app.name} to ${targetNode.name}'),
                        action: SnackBarAction(
                          label: 'Switch Node',
                          onPressed: () {
                            widget.nodes.selectNode(targetNode);
                            widget.onDeployed?.call();
                          },
                        ),
                      ),
                    );
                  }
                } catch (e) {
                  if (context.mounted) {
                    showErrorSnackBar(context, 'Deploy failed', e);
                  }
                }
              },
              child: const Text('Deploy'),
            ),
          ],
        ),
      ),
    );
  }

  Future<void> _openGitCatalogsModal(BuildContext context) async {
    final nameCtrl = TextEditingController();
    final urlCtrl = TextEditingController();
    final branchCtrl = TextEditingController(text: 'main');
    List<ExternalCatalogSource> sources = const [];
    bool loading = true;
    String? err;

    Future<void> load(StateSetter setModalState) async {
      try {
        final list = await widget.nodes.client.listCatalogSources();
        setModalState(() {
          sources = list;
          loading = false;
          err = null;
        });
      } catch (e) {
        setModalState(() {
          loading = false;
          err = e.toString();
        });
      }
    }

    await showDialog<void>(
      context: context,
      builder: (ctx) => StatefulBuilder(
        builder: (ctx, setModalState) {
          if (loading && sources.isEmpty && err == null) {
            load(setModalState);
          }
          return AlertDialog(
            title: const Text('External Git Catalogs'),
            content: ResponsiveDialogBody(
              maxWidth: 500,
              child: SingleChildScrollView(
                child: Column(
                  mainAxisSize: MainAxisSize.min,
                  crossAxisAlignment: CrossAxisAlignment.stretch,
                  children: [
                    TextField(
                      controller: nameCtrl,
                      decoration: const InputDecoration(labelText: 'Catalog Name', isDense: true),
                    ),
                    const SizedBox(height: 8),
                    Row(
                      children: [
                        Expanded(
                          flex: 3,
                          child: TextField(
                            controller: urlCtrl,
                            decoration: const InputDecoration(
                              labelText: 'Git Repository URL',
                              hintText: 'https://github.com/org/homeops-catalog.git',
                              isDense: true,
                            ),
                          ),
                        ),
                        const SizedBox(width: 8),
                        Expanded(
                          child: TextField(
                            controller: branchCtrl,
                            decoration: const InputDecoration(labelText: 'Branch', isDense: true),
                          ),
                        ),
                      ],
                    ),
                    const SizedBox(height: 10),
                    Align(
                      alignment: Alignment.centerRight,
                      child: FilledButton.tonalIcon(
                        onPressed: () async {
                          if (urlCtrl.text.trim().isEmpty) return;
                          setModalState(() => loading = true);
                          try {
                            await widget.nodes.client.addCatalogSource(
                              name: nameCtrl.text.trim(),
                              url: urlCtrl.text.trim(),
                              branch: branchCtrl.text.trim().isEmpty ? 'main' : branchCtrl.text.trim(),
                            );
                            nameCtrl.clear();
                            urlCtrl.clear();
                            await widget.nodes.refreshAll();
                            await load(setModalState);
                          } catch (e) {
                            setModalState(() {
                              loading = false;
                              err = e.toString();
                            });
                          }
                        },
                        icon: const Icon(Icons.sync, size: 16),
                        label: const Text('Add & Sync'),
                      ),
                    ),
                    if (err != null) ...[
                      const SizedBox(height: 8),
                      CopyableErrorBanner(message: err!),
                    ],
                    const Divider(height: 20),
                    if (loading)
                      const Center(child: CircularProgressIndicator())
                    else if (sources.isEmpty)
                      const Text('No external Git catalogs added yet.', style: TextStyle(fontSize: 12.5))
                    else
                      for (final src in sources)
                        ListTile(
                          dense: true,
                          contentPadding: EdgeInsets.zero,
                          title: Text('${src.name} (${src.appCount} apps)'),
                          subtitle: Text(src.url, maxLines: 1, overflow: TextOverflow.ellipsis),
                          trailing: Row(
                            mainAxisSize: MainAxisSize.min,
                            children: [
                              IconButton(
                                tooltip: 'Sync now',
                                icon: const Icon(Icons.refresh, size: 18),
                                onPressed: () async {
                                  await widget.nodes.client.syncCatalogSource(src.id);
                                  await widget.nodes.refreshAll();
                                  await load(setModalState);
                                },
                              ),
                              IconButton(
                                tooltip: 'Remove',
                                icon: const Icon(Icons.delete_outline, size: 18),
                                onPressed: () async {
                                  await widget.nodes.client.deleteCatalogSource(src.id);
                                  await widget.nodes.refreshAll();
                                  await load(setModalState);
                                },
                              ),
                            ],
                          ),
                        ),
                  ],
                ),
              ),
            ),
            actions: [
              FilledButton(onPressed: () => Navigator.pop(ctx), child: const Text('Close')),
            ],
          );
        },
      ),
    );
  }

  Future<void> _openComposeImport(BuildContext context) async {
    final idCtrl = TextEditingController();
    final yamlCtrl = TextEditingController();

    await showDialog<void>(
      context: context,
      builder: (ctx) => AlertDialog(
        title: const Text('Import docker-compose.yml'),
        content: ResponsiveDialogBody(
          maxWidth: 480,
          child: SingleChildScrollView(
            child: Column(
              mainAxisSize: MainAxisSize.min,
              children: [
                TextField(
                  controller: idCtrl,
                  decoration: const InputDecoration(labelText: 'App ID'),
                ),
                const SizedBox(height: 12),
                TextField(
                  controller: yamlCtrl,
                  maxLines: 8,
                  decoration: const InputDecoration(labelText: 'Compose YAML'),
                ),
              ],
            ),
          ),
        ),
        actions: [
          TextButton(onPressed: () => Navigator.pop(ctx), child: const Text('Cancel')),
          FilledButton(
            onPressed: () async {
              Navigator.pop(ctx);
              try {
                await widget.nodes.client.deployApp(
                  appId: idCtrl.text.trim(),
                  composeYaml: yamlCtrl.text,
                );
                await widget.nodes.refreshAll();
                widget.onDeployed?.call();
              } catch (e) {
                if (context.mounted) {
                  showErrorSnackBar(context, 'Import failed', e);
                }
              }
            },
            child: const Text('Deploy Stack'),
          ),
        ],
      ),
    );
  }
}
