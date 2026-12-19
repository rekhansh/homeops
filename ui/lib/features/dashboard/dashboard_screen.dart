import 'package:material_ui/material_ui.dart';

import '../../core/models/models.dart';
import '../../core/nodes/node_manager.dart';
import '../../theme/theme_tokens.dart';
import '../../widgets/ui_kit.dart';
import '../apps/app_detail_screen.dart';
import 'dashboard_widgets_grid.dart';

class DashboardScreen extends StatefulWidget {
  const DashboardScreen({
    super.key,
    required this.nodes,
    this.onNavigate,
  });

  final NodeManager nodes;
  final ValueChanged<int>? onNavigate;

  @override
  State<DashboardScreen> createState() => _DashboardScreenState();
}

class _DashboardScreenState extends State<DashboardScreen> {
  final _filterCtrl = TextEditingController();
  String _query = '';

  @override
  void dispose() {
    _filterCtrl.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    final nodes = widget.nodes;
    final onNavigate = widget.onNavigate;
    final status = nodes.status;
    final metrics = nodes.metrics;
    final palette = Theme.of(context).extension<HomeopsPalette>();
    final hasDomain = nodes.activeBaseDomain.isNotEmpty;
    final preflight = nodes.preflight;
    final preflightLoaded = preflight != null;
    final runtimeReady = preflight?.runtimeReady ?? false;
    final runtimeCheck = preflight?.checks.where((c) => c.name == 'container_runtime').firstOrNull;
    final isInitialLoading =
        nodes.loading && nodes.apps.isEmpty && (nodes.metrics == null || nodes.lastRefreshedAt == null);

    if (isInitialLoading) {
      return Padding(
        padding: responsivePagePadding(context),
        child: const Column(
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: [
            SectionHeader(
              title: 'Dashboard',
              subtitle: 'Syncing node status, containers, and telemetry...',
            ),
            SizedBox(height: 16),
            Expanded(
              child: LoadingStateGrid(
                message: 'Loading node dashboard & containers...',
                maxCrossAxisExtent: 340,
                mainAxisExtent: 150,
              ),
            ),
          ],
        ),
      );
    }

    return RefreshIndicator(
      onRefresh: nodes.refreshAll,
      child: SingleChildScrollView(
        physics: const AlwaysScrollableScrollPhysics(),
        padding: responsivePagePadding(context),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: [
          Card(
            child: Padding(
              padding: const EdgeInsets.all(20),
              child: Wrap(
                spacing: 16,
                runSpacing: 12,
                alignment: WrapAlignment.spaceBetween,
                crossAxisAlignment: WrapCrossAlignment.center,
                children: [
                  Column(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: [
                      Row(
                        mainAxisSize: MainAxisSize.min,
                        children: [
                          Text(
                            status?.nodeName ?? 'Unknown Node',
                            style: Theme.of(context).textTheme.titleLarge?.copyWith(fontWeight: FontWeight.w700),
                          ),
                          const SizedBox(width: 10),
                          StatusPill.fromStatus('online'),
                        ],
                      ),
                      const SizedBox(height: 6),
                      Wrap(
                        spacing: 4,
                        crossAxisAlignment: WrapCrossAlignment.center,
                        children: [
                          SelectableText(
                            '${status?.os ?? ''}/${status?.arch ?? ''} • Data Root: ${status?.dataRoot ?? ''}',
                            style: Theme.of(context).textTheme.bodySmall?.copyWith(color: palette?.muted),
                          ),
                          if ((status?.dataRoot ?? '').isNotEmpty)
                            InlineIconButton(
                              tooltip: 'Copy data root path',
                              icon: Icons.copy,
                              size: 14,
                              onPressed: () => copyToClipboard(
                                context,
                                status!.dataRoot,
                                message: 'Data root copied',
                              ),
                            ),
                        ],
                      ),
                    ],
                  ),
                  Wrap(
                    spacing: 8,
                    runSpacing: 8,
                    children: [
                      FilledButton.icon(
                        onPressed: onNavigate == null ? null : () => onNavigate(2),
                        icon: const Icon(Icons.add, size: 18),
                        label: const Text('Deploy App'),
                      ),
                      OutlinedButton.icon(
                        onPressed: onNavigate == null ? null : () => onNavigate(3),
                        icon: const Icon(Icons.hub_outlined, size: 18),
                        label: const Text('Providers'),
                      ),
                    ],
                  ),
                ],
              ),
            ),
          ),
          const SizedBox(height: 16),
          LayoutBuilder(
            builder: (context, constraints) {
              final cols = constraints.maxWidth >= 960
                  ? 4
                  : constraints.maxWidth >= 580
                      ? 2
                      : 1;
              final cardWidth = (constraints.maxWidth - (16 * (cols - 1))) / cols;
              return Wrap(
                spacing: 16,
                runSpacing: 16,
                children: [
                  _StatCard(
                    width: cardWidth,
                    title: 'Node Identity',
                    value: status?.nodeName ?? 'Unknown',
                    subtitle: '${status?.os ?? ''}/${status?.arch ?? ''}',
                    icon: Icons.dns_outlined,
                    onTap: onNavigate == null ? null : () => onNavigate(5),
                  ),
                  _StatCard(
                    width: cardWidth,
                    title: 'Workloads',
                    value: '${metrics?.runningApps ?? 0} / ${metrics?.totalApps ?? nodes.apps.length}',
                    subtitle: 'Running container stacks',
                    icon: Icons.apps,
                    onTap: onNavigate == null ? null : () => onNavigate(1),
                  ),
                  _StatCard(
                    width: cardWidth,
                    title: 'Daemon Memory',
                    value: '${(metrics?.memAllocMB ?? 0).toStringAsFixed(1)} MB',
                    subtitle: 'Uptime ${metrics?.uptimeSec ?? 0}s • ${metrics?.goroutines ?? 0} routines',
                    icon: Icons.memory,
                  ),
                  _StatCard(
                    width: cardWidth,
                    title: 'Domain & Routing',
                    value: hasDomain ? nodes.activeBaseDomain : 'LAN / Local',
                    subtitle: hasDomain ? 'Configured DNS base domain' : 'No domain configured yet',
                    icon: Icons.public,
                    onTap: onNavigate == null ? null : () => onNavigate(3),
                  ),
                ],
              );
            },
          ),
          const SizedBox(height: 16),
          if (nodes.apps.isEmpty)
            Card(
              child: Padding(
                padding: const EdgeInsets.all(20),
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    Text(
                      'Getting Started Checklist',
                      style: Theme.of(context).textTheme.titleMedium?.copyWith(fontWeight: FontWeight.w600),
                    ),
                    const SizedBox(height: 10),
                    _ChecklistRow(
                      icon: Icon(
                        runtimeReady
                            ? Icons.check_circle
                            : (preflightLoaded ? Icons.warning_amber_rounded : Icons.hourglass_empty),
                        color: runtimeReady
                            ? (palette?.healthy ?? Colors.green)
                            : (preflightLoaded ? (palette?.warning ?? Colors.amber) : palette?.muted),
                      ),
                      title: runtimeReady
                          ? '1. Container runtime detected'
                          : (preflightLoaded
                              ? '1. Container runtime not detected'
                              : '1. Checking container runtime...'),
                      subtitle: runtimeReady
                          ? (runtimeCheck?.detail.isNotEmpty == true
                              ? runtimeCheck!.detail
                              : 'Docker / Compose is ready to deploy workloads.')
                          : (preflightLoaded
                              ? (runtimeCheck?.remediation.isNotEmpty == true
                                  ? runtimeCheck!.remediation
                                  : 'Install and start Docker Desktop or Podman before deploying apps.')
                              : 'Run preflight check to verify Docker or Podman availability.'),
                      action: !runtimeReady
                          ? Wrap(
                              spacing: 8,
                              runSpacing: 6,
                              children: [
                                if (onNavigate != null)
                                  OutlinedButton(
                                    onPressed: () => onNavigate(6),
                                    child: const Text('Setup Guide'),
                                  ),
                                OutlinedButton(
                                  onPressed: nodes.refreshAll,
                                  child: const Text('Re-check'),
                                ),
                              ],
                            )
                          : null,
                    ),
                    const SizedBox(height: 10),
                    _ChecklistRow(
                      icon: Icon(
                        hasDomain ? Icons.check_circle : Icons.radio_button_unchecked,
                        color: hasDomain ? (palette?.healthy ?? Colors.green) : palette?.muted,
                      ),
                      title: '2. Optional: Connect Tailscale & DNS domain',
                      subtitle: 'Enable private tailnet HTTPS or Cloudflare/Route 53 automation.',
                      action: OutlinedButton(
                        onPressed: onNavigate == null ? null : () => onNavigate(4),
                        child: const Text('Configure'),
                      ),
                    ),
                    const SizedBox(height: 10),
                    _ChecklistRow(
                      icon: Icon(Icons.radio_button_unchecked, color: palette?.muted),
                      title: '3. Deploy your first self-hosted app',
                      subtitle: 'Start with Uptime Kuma, Vaultwarden, or import a Compose YAML.',
                      action: FilledButton(
                        onPressed: onNavigate == null ? null : () => onNavigate(2),
                        child: const Text('Open Catalog'),
                      ),
                    ),
                  ],
                ),
              ),
            )
          else ...[
            Builder(
              builder: (context) {
                final q = _query.trim().toLowerCase();
                final visibleApps = (q.isEmpty
                        ? nodes.apps
                        : nodes.apps.where((a) {
                            final name = a.name.toLowerCase();
                            final id = a.id.toLowerCase();
                            final url = a.url.toLowerCase();
                            return name.contains(q) || id.contains(q) || url.contains(q);
                          }).toList())
                    .take(12)
                    .toList();

                return Column(
                  crossAxisAlignment: CrossAxisAlignment.stretch,
                  children: [
                    Wrap(
                      spacing: 12,
                      runSpacing: 8,
                      alignment: WrapAlignment.spaceBetween,
                      crossAxisAlignment: WrapCrossAlignment.center,
                      children: [
                        Text(
                          'Active Workloads',
                          style: Theme.of(context).textTheme.titleMedium?.copyWith(fontWeight: FontWeight.w600),
                        ),
                        Row(
                          mainAxisSize: MainAxisSize.min,
                          children: [
                            if (nodes.apps.length >= 4) ...[
                              SizedBox(
                                width: 220,
                                child: TextField(
                                  controller: _filterCtrl,
                                  onChanged: (v) => setState(() => _query = v),
                                  onSubmitted: (_) {
                                    if (visibleApps.isEmpty) return;
                                    final ep = resolveAppEndpoints(
                                      visibleApps.first,
                                      nodes.activeNode.baseUrl,
                                    );
                                    if (ep.hasLaunchableUrl) {
                                      openAppUrl(context, ep.primaryUrl);
                                    }
                                  },
                                  decoration: InputDecoration(
                                    hintText: 'Quick jump...',
                                    isDense: true,
                                    prefixIcon: const Icon(Icons.search, size: 17),
                                    suffixIcon: _query.isEmpty
                                        ? null
                                        : IconButton(
                                            tooltip: 'Clear filter',
                                            icon: const Icon(Icons.close, size: 15),
                                            onPressed: () {
                                              _filterCtrl.clear();
                                              setState(() => _query = '');
                                            },
                                          ),
                                    contentPadding: const EdgeInsets.symmetric(horizontal: 10, vertical: 8),
                                    border: OutlineInputBorder(borderRadius: BorderRadius.circular(8)),
                                  ),
                                ),
                              ),
                              const SizedBox(width: 8),
                            ],
                            TextButton(
                              onPressed: onNavigate == null ? null : () => onNavigate(1),
                              child: Text('View All (${nodes.apps.length})'),
                            ),
                          ],
                        ),
                      ],
                    ),
                    const SizedBox(height: 10),
                    if (visibleApps.isEmpty)
                      Card(
                        child: Padding(
                          padding: const EdgeInsets.all(16),
                          child: Text(
                            'No apps matching "$_query".',
                            style: TextStyle(color: palette?.muted),
                          ),
                        ),
                      )
                    else
                      LayoutBuilder(
                        builder: (context, constraints) {
                          final columns = constraints.maxWidth >= 1160
                              ? 4
                              : (constraints.maxWidth >= 820 ? 3 : (constraints.maxWidth >= 520 ? 2 : 1));
                          const spacing = 12.0;
                          final cardWidth = (constraints.maxWidth - spacing * (columns - 1)) / columns;
                          return Wrap(
                            spacing: spacing,
                            runSpacing: spacing,
                            children: visibleApps.map((app) {
                              return SizedBox(
                                width: cardWidth,
                                child: _DashboardWorkloadCard(
                                  app: app,
                                  nodes: nodes,
                                  palette: palette,
                                ),
                              );
                            }).toList(),
                          );
                        },
                      ),
                  ],
                );
              },
            ),
          ],
          if (nodes.widgets.isNotEmpty) ...[
            const SizedBox(height: 18),
            DashboardWidgetsGrid(nodes: nodes, onNavigate: onNavigate),
          ],
        ],
      ),
    ),
    );
  }
}

class _DashboardWorkloadCard extends StatelessWidget {
  const _DashboardWorkloadCard({
    required this.app,
    required this.nodes,
    required this.palette,
  });

  final AppRecord app;
  final NodeManager nodes;
  final HomeopsPalette? palette;

  Color _statusDotColor() {
    switch (app.status.toLowerCase()) {
      case 'running':
      case 'healthy':
        return palette?.healthy ?? Colors.green;
      case 'error':
      case 'failed':
        return palette?.error ?? Colors.red;
      case 'deploying':
      case 'starting':
      case 'restarting':
        return palette?.warning ?? Colors.amber;
      default:
        return palette?.muted ?? Colors.grey;
    }
  }

  @override
  Widget build(BuildContext context) {
    final endpoints = resolveAppEndpoints(app, nodes.activeNode.baseUrl);
    final displayName = app.name.isNotEmpty ? app.name : app.id;
    final hasUrl = endpoints.hasLaunchableUrl;
    final subtitle = hasUrl ? endpoints.primaryUrl : 'Not published — click to inspect';
    final statusTip = app.lastError.isNotEmpty ? '${app.status}: ${app.lastError}' : app.status;

    return Card(
      clipBehavior: Clip.antiAlias,
      child: InkWell(
        onTap: hasUrl
            ? () => openAppUrl(context, endpoints.primaryUrl)
            : () => Navigator.push(
                  context,
                  MaterialPageRoute<void>(
                    builder: (_) => AppDetailScreen(nodes: nodes, app: app),
                  ),
                ),
        child: Tooltip(
          message: hasUrl ? 'Launch ${endpoints.primaryUrl}' : 'Inspect $displayName',
          child: Padding(
            padding: const EdgeInsets.symmetric(horizontal: 14, vertical: 12),
            child: Row(
              children: [
                AppIconBadge(appId: app.id, size: 40),
                const SizedBox(width: 12),
                Expanded(
                  child: Column(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    mainAxisSize: MainAxisSize.min,
                    children: [
                      Row(
                        children: [
                          Flexible(
                            child: Text(
                              displayName,
                              maxLines: 1,
                              overflow: TextOverflow.ellipsis,
                              style: const TextStyle(fontWeight: FontWeight.w600, fontSize: 14.5),
                            ),
                          ),
                          const SizedBox(width: 6),
                          Tooltip(
                            message: statusTip,
                            child: Container(
                              width: 8,
                              height: 8,
                              decoration: BoxDecoration(
                                shape: BoxShape.circle,
                                color: _statusDotColor(),
                              ),
                            ),
                          ),
                        ],
                      ),
                      const SizedBox(height: 2),
                      Text(
                        subtitle,
                        maxLines: 1,
                        overflow: TextOverflow.ellipsis,
                        style: TextStyle(
                          fontSize: 12,
                          fontFamily: hasUrl ? (palette?.monoFont ?? 'monospace') : null,
                          color: palette?.muted,
                        ),
                      ),
                    ],
                  ),
                ),
                const SizedBox(width: 8),
                Icon(
                  hasUrl ? Icons.open_in_new : Icons.chevron_right,
                  size: 16,
                  color: palette?.muted,
                ),
              ],
            ),
          ),
        ),
      ),
    );
  }
}

class _ChecklistRow extends StatelessWidget {
  const _ChecklistRow({
    required this.icon,
    required this.title,
    required this.subtitle,
    this.action,
  });

  final Widget icon;
  final String title;
  final String subtitle;
  final Widget? action;

  @override
  Widget build(BuildContext context) {
    final palette = Theme.of(context).extension<HomeopsPalette>();
    final content = Row(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        Padding(padding: const EdgeInsets.only(top: 2), child: icon),
        const SizedBox(width: 12),
        Expanded(
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Text(title, style: const TextStyle(fontWeight: FontWeight.w600, fontSize: 14)),
              const SizedBox(height: 2),
              Text(subtitle, style: TextStyle(fontSize: 12.5, color: palette?.muted)),
            ],
          ),
        ),
      ],
    );

    if (action == null) return content;

    return LayoutBuilder(
      builder: (context, constraints) {
        if (constraints.maxWidth < 560) {
          return Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              content,
              const SizedBox(height: 8),
              Align(alignment: Alignment.centerRight, child: action!),
            ],
          );
        }
        return Row(
          children: [
            Expanded(child: content),
            const SizedBox(width: 12),
            action!,
          ],
        );
      },
    );
  }
}

class _StatCard extends StatelessWidget {
  const _StatCard({
    required this.width,
    required this.title,
    required this.value,
    required this.subtitle,
    required this.icon,
    this.onTap,
  });

  final double width;
  final String title;
  final String value;
  final String subtitle;
  final IconData icon;
  final VoidCallback? onTap;

  @override
  Widget build(BuildContext context) {
    final palette = Theme.of(context).extension<HomeopsPalette>();
    return SizedBox(
      width: width,
      child: Card(
        clipBehavior: Clip.antiAlias,
        child: InkWell(
          onTap: onTap,
          child: Padding(
            padding: const EdgeInsets.all(18),
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Row(
                  mainAxisAlignment: MainAxisAlignment.spaceBetween,
                  children: [
                    Expanded(
                      child: Text(
                        title,
                        overflow: TextOverflow.ellipsis,
                        style: Theme.of(context).textTheme.labelMedium?.copyWith(color: palette?.muted),
                      ),
                    ),
                    const SizedBox(width: 8),
                    Icon(icon, size: 18, color: Theme.of(context).colorScheme.primary),
                  ],
                ),
                const SizedBox(height: 12),
                Text(
                  value,
                  overflow: TextOverflow.ellipsis,
                  style: Theme.of(context).textTheme.headlineSmall?.copyWith(
                    fontWeight: FontWeight.w700,
                    fontFeatures: const [FontFeature.tabularFigures()],
                  ),
                ),
                const SizedBox(height: 4),
                Text(
                  subtitle,
                  overflow: TextOverflow.ellipsis,
                  style: Theme.of(context).textTheme.bodySmall?.copyWith(color: palette?.muted),
                ),
              ],
            ),
          ),
        ),
      ),
    );
  }
}
