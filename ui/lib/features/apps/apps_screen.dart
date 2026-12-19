import 'package:material_ui/material_ui.dart';

import '../../core/models/models.dart';
import '../../core/nodes/node_manager.dart';
import '../../theme/theme_tokens.dart';
import '../../widgets/ui_kit.dart';
import 'app_detail_screen.dart';
import 'expose_port_dialog.dart';

class AppsScreen extends StatefulWidget {
  const AppsScreen({
    super.key,
    required this.nodes,
    this.onOpenCatalog,
  });
  final NodeManager nodes;
  final VoidCallback? onOpenCatalog;

  @override
  State<AppsScreen> createState() => _AppsScreenState();
}

class _AppsScreenState extends State<AppsScreen> {
  String _statusFilter = 'all';
  bool _gridView = false;

  Future<void> _changeAccessMode(BuildContext context, AppRecord app, String mode) async {
    if (mode == app.accessMode) return;
    if (mode == 'public') {
      final confirmed = await confirmPublicExposureDialog(
        context,
        app.name.isNotEmpty ? app.name : app.id,
      );
      if (!confirmed || !context.mounted) return;
    }
    try {
      await widget.nodes.client.patchApp(app.id, accessMode: mode);
      await widget.nodes.refreshAll();
      if (context.mounted) {
        ScaffoldMessenger.of(context).showSnackBar(
          SnackBar(content: Text('Access updated to ${formatAccessMode(mode)}')),
        );
      }
    } catch (e) {
      if (context.mounted) {
        showErrorSnackBar(context, 'Failed to update access', e);
      }
    }
  }

  Future<void> _runAction(BuildContext context, AppRecord app, String action) async {
    try {
      await widget.nodes.client.appAction(app.id, action);
      await widget.nodes.refreshAll();
    } catch (e) {
      if (context.mounted) {
        showErrorSnackBar(context, '$action failed', e);
      }
    }
  }

  @override
  Widget build(BuildContext context) {
    final palette = Theme.of(context).extension<HomeopsPalette>();

    if (widget.nodes.loading && widget.nodes.apps.isEmpty) {
      return Padding(
        padding: responsivePagePadding(context),
        child: const LoadingStateGrid(
          message: 'Loading installed workloads...',
          maxCrossAxisExtent: 640,
          mainAxisExtent: 124,
        ),
      );
    }

    if (widget.nodes.apps.isEmpty) {
      return Padding(
        padding: responsivePagePadding(context),
        child: EmptyStateCard(
          icon: Icons.apps_outlined,
          title: 'No apps deployed yet',
          message: 'Open the Catalog tab to deploy a starter stack, import a Compose file, or expose a local port on this PC.',
          action: Wrap(
            spacing: 10,
            runSpacing: 10,
            alignment: WrapAlignment.center,
            children: [
              if (widget.onOpenCatalog != null)
                FilledButton.icon(
                  onPressed: widget.onOpenCatalog,
                  icon: const Icon(Icons.storefront_outlined, size: 18),
                  label: const Text('Browse App Catalog'),
                ),
              OutlinedButton.icon(
                onPressed: () => showExposeLocalPortDialog(context, widget.nodes),
                icon: const Icon(Icons.lan_outlined, size: 18),
                label: const Text('Expose Local Port'),
              ),
            ],
          ),
        ),
      );
    }

    final apps = widget.nodes.apps.where((a) {
      if (_statusFilter == 'all') return true;
      return a.status == _statusFilter;
    }).toList();

    return Padding(
      padding: responsivePagePadding(context),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          SectionHeader(
            title: 'Installed Apps',
            subtitle: '${widget.nodes.apps.length} managed stacks on ${widget.nodes.status?.nodeName ?? widget.nodes.activeNode.name}',
            trailing: Wrap(
              spacing: 8,
              runSpacing: 8,
              crossAxisAlignment: WrapCrossAlignment.center,
              children: [
                ...['all', 'running', 'stopped', 'failed'].map(
                  (st) => ChoiceChip(
                    label: Text(st[0].toUpperCase() + st.substring(1)),
                    selected: _statusFilter == st,
                    onSelected: (_) => setState(() => _statusFilter = st),
                  ),
                ),
                if (widget.onOpenCatalog != null)
                  FilledButton.icon(
                    onPressed: widget.onOpenCatalog,
                    icon: const Icon(Icons.add, size: 18),
                    label: const Text('Deploy App'),
                  ),
                OutlinedButton.icon(
                  onPressed: () => showExposeLocalPortDialog(context, widget.nodes),
                  icon: const Icon(Icons.lan_outlined, size: 18),
                  label: const Text('Expose Port'),
                ),
                ViewModeToggle(
                  isGrid: _gridView,
                  onChanged: (v) => setState(() => _gridView = v),
                ),
              ],
            ),
          ),
          if (widget.nodes.loading) ...[
            const SizedBox(height: 10),
            const LinearProgressIndicator(minHeight: 2),
          ],
          const SizedBox(height: 16),
          Expanded(
            child: apps.isEmpty
                ? const EmptyStateCard(
                    icon: Icons.filter_list_off,
                    title: 'No matching workloads',
                    message: 'No apps match the selected status filter.',
                  )
                : RefreshIndicator(
                    onRefresh: widget.nodes.refreshAll,
                    child: LayoutBuilder(
                      builder: (context, outerConstraints) {
                        Widget buildAppCard(AppRecord app) {
                          final isRunning = app.status == 'running';
                          final endpoints = resolveAppEndpoints(app, widget.nodes.activeNode.baseUrl);
                          final routeTarget = endpoints.primaryUrl.isNotEmpty
                              ? endpoints.primaryUrl
                              : 'No endpoint published yet';
                          final headerAndRoute = Row(
                        crossAxisAlignment: CrossAxisAlignment.start,
                        children: [
                          AppIconBadge(appId: app.id, size: 44),
                          const SizedBox(width: 14),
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
                                      app.name.isNotEmpty ? app.name : app.id,
                                      overflow: TextOverflow.ellipsis,
                                      style: const TextStyle(fontWeight: FontWeight.w700, fontSize: 15.5),
                                    ),
                                    if (app.isHostPort)
                                      Text(
                                        'Local Port',
                                        style: TextStyle(fontSize: 12, color: palette?.muted),
                                      )
                                    else if (app.version.isNotEmpty)
                                      Text(
                                        'v${app.version}',
                                        style: TextStyle(fontSize: 12, color: palette?.muted),
                                      ),
                                    StatusPill.fromStatus(app.status),
                                  ],
                                ),
                                const SizedBox(height: 6),
                                Wrap(
                                  spacing: 6,
                                  runSpacing: 4,
                                  crossAxisAlignment: WrapCrossAlignment.center,
                                  children: [
                                    PopupMenuButton<String>(
                                      tooltip: 'Quickly change who can access this app',
                                      initialValue: app.accessMode,
                                      onSelected: (mode) => _changeAccessMode(context, app, mode),
                                      itemBuilder: (_) => const [
                                        PopupMenuItem(
                                          value: 'lan_only',
                                          child: Row(
                                            children: [
                                              Icon(Icons.home_outlined, size: 17),
                                              SizedBox(width: 10),
                                              Text('LAN HTTPS (Private)'),
                                            ],
                                          ),
                                        ),
                                        PopupMenuItem(
                                          value: 'tailscale_private',
                                          child: Row(
                                            children: [
                                              Icon(Icons.vpn_lock_outlined, size: 17),
                                              SizedBox(width: 10),
                                              Text('Private Mesh VPN'),
                                            ],
                                          ),
                                        ),
                                        PopupMenuItem(
                                          value: 'no_domain',
                                          child: Row(
                                            children: [
                                              Icon(Icons.lan_outlined, size: 17),
                                              SizedBox(width: 10),
                                              Text('Direct Port (Localhost)'),
                                            ],
                                          ),
                                        ),
                                        PopupMenuItem(
                                          value: 'wifi_lan',
                                          child: Row(
                                            children: [
                                              Icon(Icons.wifi, size: 17),
                                              SizedBox(width: 10),
                                              Text('Wi-Fi / LAN (Same Network)'),
                                            ],
                                          ),
                                        ),
                                        PopupMenuItem(
                                          value: 'public',
                                          child: Row(
                                            children: [
                                              Icon(Icons.public, size: 17),
                                              SizedBox(width: 10),
                                              Text('Public HTTPS (Exposed)'),
                                            ],
                                          ),
                                        ),
                                      ],
                                      child: AccessModeBadge(mode: app.accessMode, showDropdown: true),
                                    ),
                                    Icon(Icons.arrow_forward_rounded, size: 14, color: palette?.muted),
                                    Text(
                                      routeTarget,
                                      style: TextStyle(
                                        fontSize: 12.5,
                                        fontFamily: palette?.monoFont,
                                        color: palette?.muted,
                                      ),
                                    ),
                                    if (app.hostPort > 0) ...[
                                      Icon(Icons.arrow_forward_rounded, size: 14, color: palette?.muted),
                                      Text(
                                        'Port ${app.hostPort}',
                                        style: TextStyle(fontSize: 12, color: palette?.muted),
                                      ),
                                    ],
                                    if (endpoints.isLocalArpaFallback && endpoints.routeUrl.isNotEmpty)
                                      Tooltip(
                                        message: 'Caddy proxy route (requires local Caddy + *.home.arpa DNS)',
                                        child: InkWell(
                                          onTap: () => copyToClipboard(
                                            context,
                                            endpoints.routeUrl,
                                            message: 'Copied proxy route ${endpoints.routeUrl}',
                                          ),
                                          child: Text(
                                            '(${endpoints.routeUrl})',
                                            style: TextStyle(
                                              fontSize: 11.5,
                                              color: palette?.muted,
                                              decoration: TextDecoration.underline,
                                            ),
                                          ),
                                        ),
                                      ),
                                  ],
                                ),
                              ],
                            ),
                          ),
                        ],
                      );

                      final actionsWrap = WorkloadActionRow(
                        primaryUrl: endpoints.primaryUrl,
                        isRunning: isRunning,
                        onLogs: () => Navigator.push(
                          context,
                          MaterialPageRoute<void>(
                            builder: (_) => AppDetailScreen(
                              nodes: widget.nodes,
                              app: app,
                              initialTab: 1,
                            ),
                          ),
                        ),
                        onTogglePower: () => _runAction(context, app, isRunning ? 'stop' : 'start'),
                        onRestart: () => _runAction(context, app, 'restart'),
                        onRemove: () => _confirmRemove(context, app),
                        onInspect: () => Navigator.push(
                          context,
                          MaterialPageRoute<void>(
                            builder: (_) => AppDetailScreen(nodes: widget.nodes, app: app),
                          ),
                        ),
                      );

                      return Card(
                        child: Padding(
                          padding: const EdgeInsets.all(16),
                          child: LayoutBuilder(
                            builder: (context, constraints) {
                              final mobileQuick = constraints.maxWidth < 560;
                              final narrow = constraints.maxWidth < 880;
                              return Column(
                                crossAxisAlignment: CrossAxisAlignment.start,
                                children: [
                                  if (mobileQuick) ...[
                                    headerAndRoute,
                                    const SizedBox(height: 12),
                                    Wrap(
                                      spacing: 8,
                                      runSpacing: 8,
                                      children: [
                                        FilledButton.tonalIcon(
                                          onPressed: () => _runAction(context, app, isRunning ? 'stop' : 'start'),
                                          icon: Icon(isRunning ? Icons.stop : Icons.play_arrow, size: 17),
                                          label: Text(isRunning ? 'Stop' : 'Start'),
                                        ),
                                        OutlinedButton.icon(
                                          onPressed: () => _runAction(context, app, 'restart'),
                                          icon: const Icon(Icons.refresh, size: 17),
                                          label: const Text('Restart'),
                                        ),
                                        OutlinedButton.icon(
                                          onPressed: () => Navigator.push(
                                            context,
                                            MaterialPageRoute<void>(
                                              builder: (_) => AppDetailScreen(
                                                nodes: widget.nodes,
                                                app: app,
                                                initialTab: 1,
                                              ),
                                            ),
                                          ),
                                          icon: const Icon(Icons.terminal, size: 17),
                                          label: const Text('Logs'),
                                        ),
                                        IconButton(
                                          tooltip: 'Inspect & Configure',
                                          onPressed: () => Navigator.push(
                                            context,
                                            MaterialPageRoute<void>(
                                              builder: (_) => AppDetailScreen(nodes: widget.nodes, app: app),
                                            ),
                                          ),
                                          icon: const Icon(Icons.tune, size: 19),
                                        ),
                                      ],
                                    ),
                                  ] else if (narrow) ...[
                                    headerAndRoute,
                                    const SizedBox(height: 12),
                                    Align(
                                      alignment: Alignment.centerRight,
                                      child: actionsWrap,
                                    ),
                                  ] else
                                    Row(
                                      children: [
                                        Expanded(child: headerAndRoute),
                                        const SizedBox(width: 12),
                                        actionsWrap,
                                      ],
                                    ),
                                  if (app.lastError.isNotEmpty) ...[
                                    const SizedBox(height: 10),
                                    CopyableErrorBanner(
                                      message: app.lastError,
                                      onDismiss: () => _runAction(context, app, 'clear_error'),
                                    ),
                                  ],
                                ],
                              );
                            },
                          ),
                        ),
                      );
                        }
                        if (_gridView && outerConstraints.maxWidth >= 780) {
                          const spacing = 14.0;
                          final cols = outerConstraints.maxWidth >= 1220 ? 3 : 2;
                          final cardWidth = (outerConstraints.maxWidth - spacing * (cols - 1)) / cols;
                          return SingleChildScrollView(
                            physics: const AlwaysScrollableScrollPhysics(),
                            child: Wrap(
                              spacing: spacing,
                              runSpacing: spacing,
                              children: [
                                for (final app in apps)
                                  SizedBox(width: cardWidth, child: buildAppCard(app)),
                              ],
                            ),
                          );
                        }
                        return ListView.separated(
                          physics: const AlwaysScrollableScrollPhysics(),
                          itemCount: apps.length,
                          separatorBuilder: (_, __) => const SizedBox(height: 12),
                          itemBuilder: (_, i) => buildAppCard(apps[i]),
                        );
                      },
                    ),
                ),
          ),
        ],
      ),
    );
  }

  Future<void> _confirmRemove(BuildContext context, AppRecord app) async {
    bool purgeData = false;
    await showDialog<void>(
      context: context,
      builder: (ctx) => StatefulBuilder(
        builder: (ctx, setModalState) => AlertDialog(
          title: Text('Remove ${app.name.isNotEmpty ? app.name : app.id}?'),
          content: Column(
            mainAxisSize: MainAxisSize.min,
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              const Text('Containers will be stopped and removed from HomeOps.'),
              const SizedBox(height: 10),
              CheckboxListTile(
                contentPadding: EdgeInsets.zero,
                title: const Text('Also delete persistent app data directory'),
                value: purgeData,
                onChanged: (v) => setModalState(() => purgeData = v ?? false),
              ),
            ],
          ),
          actions: [
            TextButton(onPressed: () => Navigator.pop(ctx), child: const Text('Cancel')),
            FilledButton(
              onPressed: () async {
                Navigator.pop(ctx);
                try {
                  await widget.nodes.client.deleteApp(app.id, purgeData: purgeData);
                  await widget.nodes.refreshAll();
                } catch (e) {
                  if (context.mounted) {
                    showErrorSnackBar(context, 'Remove failed', e);
                  }
                }
              },
              child: const Text('Remove'),
            ),
          ],
        ),
      ),
    );
  }
}
