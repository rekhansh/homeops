import 'dart:async';

import 'package:material_ui/material_ui.dart';
import 'package:flutter/services.dart';

import '../../core/models/models.dart';
import '../../core/nodes/node_manager.dart';
import '../../theme/theme_engine.dart';
import '../../theme/theme_tokens.dart';
import '../../widgets/brand_icons.dart';
import '../../widgets/qr_pairing_dialog.dart';
import '../../widgets/ui_kit.dart';
import '../ai/ai_drawer.dart';
import '../apps/app_detail_screen.dart';
import '../apps/apps_screen.dart';
import '../backups/backups_screen.dart';
import '../catalog/catalog_screen.dart';
import '../dashboard/dashboard_screen.dart';
import '../help/help_screen.dart';
import '../logs/logs_screen.dart';
import '../providers/providers_screen.dart';
import '../remote_access/remote_access_screen.dart';
import '../settings/settings_screen.dart';

class _NavItem {
  const _NavItem({
    required this.index,
    required this.section,
    required this.label,
    this.mobileLabel,
    required this.icon,
    required this.selectedIcon,
  });

  final int index;
  final String section;
  final String label;
  final String? mobileLabel;
  final IconData icon;
  final IconData selectedIcon;
}

class AppShell extends StatefulWidget {
  const AppShell({
    super.key,
    required this.nodes,
    required this.themeEngine,
  });

  final NodeManager nodes;
  final ThemeEngine themeEngine;

  @override
  State<AppShell> createState() => _AppShellState();
}

class _AppShellState extends State<AppShell> {
  int _selectedIndex = 0;
  bool _collapsed = false;
  bool _aiDrawerOpen = false;

  static const _navItems = [
    _NavItem(
      index: 0,
      section: 'OVERVIEW',
      label: 'Dashboard',
      icon: Icons.dashboard_outlined,
      selectedIcon: Icons.dashboard_rounded,
    ),
    _NavItem(
      index: 1,
      section: 'WORKLOADS',
      label: 'Apps',
      icon: Icons.apps_outlined,
      selectedIcon: Icons.apps_rounded,
    ),
    _NavItem(
      index: 2,
      section: 'WORKLOADS',
      label: 'Catalog',
      icon: Icons.storefront_outlined,
      selectedIcon: Icons.storefront_rounded,
    ),
    _NavItem(
      index: 3,
      section: 'INFRASTRUCTURE',
      label: 'Integrations',
      icon: Icons.hub_outlined,
      selectedIcon: Icons.hub_rounded,
    ),
    _NavItem(
      index: 4,
      section: 'INFRASTRUCTURE',
      label: 'Access & Routing',
      mobileLabel: 'Access',
      icon: Icons.vpn_lock_outlined,
      selectedIcon: Icons.vpn_lock_rounded,
    ),
    _NavItem(
      index: 7,
      section: 'INFRASTRUCTURE',
      label: 'Backups',
      icon: Icons.backup_outlined,
      selectedIcon: Icons.backup_rounded,
    ),
    _NavItem(
      index: 8,
      section: 'SYSTEM',
      label: 'Logs',
      icon: Icons.receipt_long_outlined,
      selectedIcon: Icons.receipt_long_rounded,
    ),
    _NavItem(
      index: 5,
      section: 'SYSTEM',
      label: 'Settings',
      icon: Icons.tune_outlined,
      selectedIcon: Icons.tune_rounded,
    ),
    _NavItem(
      index: 6,
      section: 'SYSTEM',
      label: 'Help & Setup',
      mobileLabel: 'Help',
      icon: Icons.help_outline,
      selectedIcon: Icons.help_rounded,
    ),
  ];

  void _navigateTo(int index) {
    setState(() => _selectedIndex = index);
  }

  Future<void> _openAddNodeDialog() async {
    final nameCtrl = TextEditingController();
    final urlCtrl = TextEditingController(text: 'http://');
    final pairCtrl = TextEditingController();
    await showDialog<void>(
      context: context,
      builder: (ctx) => AlertDialog(
        title: const Text('Add Remote Node'),
        content: ResponsiveDialogBody(
          maxWidth: 420,
          child: Column(
            mainAxisSize: MainAxisSize.min,
            children: [
              TextField(
                controller: nameCtrl,
                decoration: const InputDecoration(labelText: 'Node Name (e.g. rpi-lab)'),
              ),
              const SizedBox(height: 12),
              TextField(
                controller: urlCtrl,
                decoration: const InputDecoration(
                  labelText: 'HomeOps URL (e.g. http://100.64.0.10:8080)',
                ),
              ),
              const SizedBox(height: 12),
              TextField(
                controller: pairCtrl,
                decoration: const InputDecoration(
                  labelText: 'Pairing Token (optional)',
                  hintText: 'Leave blank to sign in with password',
                ),
              ),
            ],
          ),
        ),
        actions: [
          TextButton.icon(
            onPressed: () {
              Navigator.pop(ctx);
              unawaited(showPairPayloadImportDialog(context, widget.nodes));
            },
            icon: const Icon(Icons.qr_code_scanner, size: 16),
            label: const Text('Import QR Link'),
          ),
          TextButton(onPressed: () => Navigator.pop(ctx), child: const Text('Cancel')),
          FilledButton(
            onPressed: () async {
              final pairTok = pairCtrl.text.trim();
              if (pairTok.startsWith('homeops://') || pairTok.startsWith('{')) {
                Navigator.pop(ctx);
                try {
                  await widget.nodes.pairFromPayload(
                    pairTok,
                    fallbackName: nameCtrl.text.trim(),
                    fallbackUrl: urlCtrl.text.trim(),
                  );
                } catch (e) {
                  if (mounted) {
                    showErrorSnackBar(context, 'Pairing failed', e);
                  }
                }
                return;
              }
              final url = urlCtrl.text.trim();
              if (url.isEmpty) return;
              final name = nameCtrl.text.trim().isEmpty ? 'Remote Node' : nameCtrl.text.trim();
              Navigator.pop(ctx);
              if (pairTok.isNotEmpty) {
                try {
                  await widget.nodes.pairAndAddNode(name, url, pairTok);
                } catch (e) {
                  if (mounted) {
                    showErrorSnackBar(context, 'Pairing failed', e);
                  }
                }
              } else {
                widget.nodes.addAndSelectNode(name, url);
              }
            },
            child: const Text('Add Node'),
          ),
        ],
      ),
    );
  }

  Future<void> _openMobileNodeSwitcherSheet() async {
    await showModalBottomSheet<void>(
      context: context,
      showDragHandle: true,
      builder: (ctx) => AnimatedBuilder(
        animation: widget.nodes,
        builder: (ctx, _) {
          final palette = Theme.of(ctx).extension<HomeopsPalette>();
          final primary = Theme.of(ctx).colorScheme.primary;
          return SafeArea(
            child: Padding(
              padding: const EdgeInsets.fromLTRB(16, 4, 16, 16),
              child: Column(
                mainAxisSize: MainAxisSize.min,
                crossAxisAlignment: CrossAxisAlignment.stretch,
                children: [
                  Row(
                    children: [
                      const Expanded(
                        child: Text(
                          'Switch or Pair Node',
                          style: TextStyle(fontSize: 16, fontWeight: FontWeight.w700),
                        ),
                      ),
                      TextButton.icon(
                        onPressed: () {
                          Navigator.pop(ctx);
                          unawaited(showPairPayloadImportDialog(context, widget.nodes));
                        },
                        icon: const Icon(Icons.qr_code_scanner, size: 17),
                        label: const Text('Pair QR'),
                      ),
                      TextButton.icon(
                        onPressed: () {
                          Navigator.pop(ctx);
                          unawaited(_openAddNodeDialog());
                        },
                        icon: const Icon(Icons.add, size: 17),
                        label: const Text('Add'),
                      ),
                    ],
                  ),
                  const SizedBox(height: 8),
                  for (final n in widget.nodes.nodes)
                    Padding(
                      padding: const EdgeInsets.only(bottom: 8),
                      child: ListTile(
                        shape: RoundedRectangleBorder(
                          borderRadius: BorderRadius.circular(12),
                          side: BorderSide(
                            color: n == widget.nodes.activeNode
                                ? primary
                                : (palette?.border ?? Theme.of(ctx).dividerColor),
                          ),
                        ),
                        tileColor: palette?.elevated,
                        leading: Icon(
                          n == widget.nodes.activeNode ? Icons.check_circle : Icons.dns_outlined,
                          color: n == widget.nodes.activeNode ? (palette?.healthy ?? Colors.green) : palette?.muted,
                        ),
                        title: Text(n.name, style: const TextStyle(fontWeight: FontWeight.w600)),
                        subtitle: Text(
                          '${n.os.isNotEmpty ? '${n.os}/${n.arch} • ' : ''}${n.baseUrl}',
                          maxLines: 1,
                          overflow: TextOverflow.ellipsis,
                        ),
                        trailing: widget.nodes.nodes.length > 1
                            ? IconButton(
                                icon: const Icon(Icons.delete_outline, size: 18),
                                onPressed: () => widget.nodes.removeNode(n),
                              )
                            : null,
                        onTap: () {
                          Navigator.pop(ctx);
                          widget.nodes.selectNode(n);
                        },
                      ),
                    ),
                  SwitchListTile(
                    contentPadding: EdgeInsets.zero,
                    title: const Text('Low-Bandwidth Polling Mode', style: TextStyle(fontSize: 13.5, fontWeight: FontWeight.w600)),
                    subtitle: Text(
                      'Polls every 30s instead of live WebSocket streaming',
                      style: TextStyle(fontSize: 12, color: palette?.muted),
                    ),
                    value: widget.nodes.lowBandwidthMode,
                    onChanged: widget.nodes.setLowBandwidthMode,
                  ),
                ],
              ),
            ),
          );
        },
      ),
    );
  }

  Future<void> _openDiagnosticsDialog() async {
    String logKind = ''; // '' = all, 'system', 'audit'
    List<SystemLogEntry> persistedLogs = const [];
    bool loadingLogs = true;
    bool startedLoad = false;

    Future<void> fetchLogs(StateSetter setModalState) async {
      try {
        final list = await widget.nodes.client.listSystemLogs(
          kind: logKind.isEmpty ? null : logKind,
          limit: 100,
        );
        if (mounted) {
          setModalState(() {
            persistedLogs = list;
            loadingLogs = false;
          });
        }
      } catch (_) {
        if (mounted) {
          setModalState(() => loadingLogs = false);
        }
      }
    }

    await showDialog<void>(
      context: context,
      builder: (ctx) => StatefulBuilder(
        builder: (ctx, setModalState) {
          if (!startedLoad) {
            startedLoad = true;
            unawaited(fetchLogs(setModalState));
          }
          final st = widget.nodes.status;
          final pf = widget.nodes.preflight;
          final badChecks = pf == null
              ? const <dynamic>[]
              : pf.checks.where((c) => c.status != 'pass').toList();
          final failedApps = widget.nodes.apps
              .where((a) => a.lastError.isNotEmpty || a.status == 'error' || a.status == 'failed')
              .toList();
          final events = widget.nodes.recentEvents;

          String formatTimestamp(DateTime dt) {
            final hh = dt.hour.toString().padLeft(2, '0');
            final mm = dt.minute.toString().padLeft(2, '0');
            final ss = dt.second.toString().padLeft(2, '0');
            return '$hh:$mm:$ss';
          }

          String buildReport() {
            final buf = StringBuffer()
              ..writeln('Node: ${st?.nodeName ?? widget.nodes.activeNode.name}')
              ..writeln('API URL: ${widget.nodes.activeNode.baseUrl}')
              ..writeln('Platform: ${st?.os ?? pf?.os ?? "-"}/${st?.arch ?? pf?.arch ?? "-"}')
              ..writeln('Runtime Ready: ${pf?.runtimeReady ?? "unknown"}');
            if (widget.nodes.error != null) {
              buf.writeln('Node Error: ${widget.nodes.error}');
            }
            for (final c in badChecks) {
              buf.writeln('Preflight [${c.status}] ${c.name}: ${c.detail}');
            }
            for (final a in failedApps) {
              buf.writeln('App Error [${a.id}] (${a.status}): ${a.lastError}');
            }
            if (events.isNotEmpty) {
              buf.writeln('Recent Events (${events.length}):');
              for (final e in events) {
                buf.writeln('  ${formatTimestamp(e.at)} [${e.event.appId}] ${e.event.step} (${e.event.status}): ${e.event.message}');
              }
            }
            if (persistedLogs.isNotEmpty) {
              buf.writeln('System & Audit Logs (${persistedLogs.length}):');
              for (final l in persistedLogs) {
                final ts = l.createdAt != null ? formatTimestamp(l.createdAt!.toLocal()) : '--:--:--';
                buf.writeln('  $ts [${l.kind}/${l.level}] ${l.source}${l.appId.isNotEmpty ? ' (${l.appId})' : ''}: ${l.message}${l.detail.isNotEmpty ? ' — ${l.detail}' : ''}');
              }
            }
            return buf.toString();
          }

          return AlertDialog(
            title: Row(
              children: [
                const Icon(Icons.bug_report_outlined, size: 20),
                const SizedBox(width: 8),
                const Expanded(child: Text('Node Diagnostics & Event Log')),
                StatusPill(
                  label: widget.nodes.issueCount == 0
                      ? 'Healthy'
                      : '${widget.nodes.issueCount} issue${widget.nodes.issueCount == 1 ? '' : 's'}',
                  kind: widget.nodes.issueCount == 0 ? 'healthy' : 'warning',
                ),
              ],
            ),
            content: ResponsiveDialogBody(
              maxWidth: 620,
              child: SingleChildScrollView(
                child: Column(
                  mainAxisSize: MainAxisSize.min,
                  crossAxisAlignment: CrossAxisAlignment.stretch,
                  children: [
                    Row(
                      children: [
                        Expanded(
                          child: SelectableText(
                            'API Endpoint: ${widget.nodes.activeNode.baseUrl} • ${st?.os ?? pf?.os ?? ''}/${st?.arch ?? pf?.arch ?? ''}',
                            style: const TextStyle(fontSize: 12.5),
                          ),
                        ),
                        IconButton(
                          tooltip: 'Copy API endpoint',
                          visualDensity: VisualDensity.compact,
                          icon: const Icon(Icons.copy, size: 15),
                          onPressed: () => copyToClipboard(
                            ctx,
                            widget.nodes.activeNode.baseUrl,
                            message: 'API URL copied',
                          ),
                        ),
                      ],
                    ),
                    if (widget.nodes.error != null) ...[
                      const SizedBox(height: 10),
                      CopyableErrorBanner(message: widget.nodes.error!),
                    ],
                    if (badChecks.isNotEmpty) ...[
                      const SizedBox(height: 12),
                      Text('Preflight Warnings', style: Theme.of(ctx).textTheme.titleSmall),
                      const SizedBox(height: 6),
                      for (final c in badChecks)
                        Padding(
                          padding: const EdgeInsets.only(bottom: 6),
                          child: CopyableErrorBanner(
                            message: '${c.name} (${c.status}): ${c.detail}${c.remediation.isNotEmpty ? '\n${c.remediation}' : ''}',
                          ),
                        ),
                    ],
                    if (failedApps.isNotEmpty) ...[
                      const SizedBox(height: 12),
                      Text('App Errors', style: Theme.of(ctx).textTheme.titleSmall),
                      const SizedBox(height: 6),
                      for (final app in failedApps)
                        Padding(
                          padding: const EdgeInsets.only(bottom: 8),
                          child: CopyableErrorBanner(
                            message: '[${app.id}] ${app.lastError.isNotEmpty ? app.lastError : app.status}',
                            trailing: IconButton(
                              tooltip: 'Open Live Logs',
                              visualDensity: VisualDensity.compact,
                              icon: const Icon(Icons.terminal, size: 17),
                              onPressed: () {
                                Navigator.pop(ctx);
                                Navigator.push(
                                  context,
                                  MaterialPageRoute<void>(
                                    builder: (_) => AppDetailScreen(
                                      nodes: widget.nodes,
                                      app: app,
                                      initialTab: 1,
                                    ),
                                  ),
                                );
                              },
                            ),
                          ),
                        ),
                    ],
                    const SizedBox(height: 12),
                    Row(
                      mainAxisAlignment: MainAxisAlignment.spaceBetween,
                      children: [
                        Text('Live Event Stream (${events.length})', style: Theme.of(ctx).textTheme.titleSmall),
                        if (events.isNotEmpty)
                          TextButton.icon(
                            onPressed: () {
                              widget.nodes.clearEvents();
                              setModalState(() {});
                            },
                            icon: const Icon(Icons.clear_all, size: 16),
                            label: const Text('Clear'),
                          ),
                      ],
                    ),
                    const SizedBox(height: 6),
                    Container(
                      constraints: const BoxConstraints(maxHeight: 220),
                      padding: const EdgeInsets.all(10),
                      decoration: BoxDecoration(
                        color: const Color(0xFF05070B),
                        borderRadius: BorderRadius.circular(8),
                        border: Border.all(color: Theme.of(ctx).dividerColor),
                      ),
                      child: events.isEmpty
                          ? const Text(
                              'No deploy or lifecycle events recorded yet in this session.',
                              style: TextStyle(fontSize: 12, color: Colors.grey),
                            )
                          : ListView.builder(
                              shrinkWrap: true,
                              itemCount: events.length,
                              itemBuilder: (_, i) {
                                final e = events[i];
                                return Padding(
                                  padding: const EdgeInsets.only(bottom: 4),
                                  child: SelectableText(
                                    '${formatTimestamp(e.at)}  [${e.event.appId}] ${e.event.step} (${e.event.status}): ${e.event.message}',
                                    style: const TextStyle(
                                      fontSize: 11.5,
                                      fontFamily: 'monospace',
                                      color: Color(0xFFCBD5E1),
                                    ),
                                  ),
                                );
                              },
                            ),
                    ),
                    const SizedBox(height: 14),
                    Row(
                      children: [
                        Expanded(
                          child: Text(
                            'System & Audit Logs (${persistedLogs.length})',
                            style: Theme.of(ctx).textTheme.titleSmall,
                          ),
                        ),
                        for (final opt in const [
                          ('', 'All'),
                          ('system', 'System'),
                          ('audit', 'Audit'),
                        ])
                          Padding(
                            padding: const EdgeInsets.only(left: 4),
                            child: ChoiceChip(
                              label: Text(opt.$2, style: const TextStyle(fontSize: 11.5)),
                              selected: logKind == opt.$1,
                              visualDensity: VisualDensity.compact,
                              onSelected: (_) {
                                setModalState(() {
                                  logKind = opt.$1;
                                  loadingLogs = true;
                                });
                                unawaited(fetchLogs(setModalState));
                              },
                            ),
                          ),
                        if (persistedLogs.isNotEmpty)
                          IconButton(
                            tooltip: 'Clear persisted logs',
                            visualDensity: VisualDensity.compact,
                            icon: const Icon(Icons.delete_sweep_outlined, size: 17),
                            onPressed: () async {
                              try {
                                await widget.nodes.client.clearSystemLogs(
                                  kind: logKind.isEmpty ? null : logKind,
                                );
                              } catch (_) {}
                              await fetchLogs(setModalState);
                            },
                          ),
                      ],
                    ),
                    const SizedBox(height: 6),
                    Container(
                      constraints: const BoxConstraints(maxHeight: 200),
                      padding: const EdgeInsets.all(10),
                      decoration: BoxDecoration(
                        color: const Color(0xFF05070B),
                        borderRadius: BorderRadius.circular(8),
                        border: Border.all(color: Theme.of(ctx).dividerColor),
                      ),
                      child: loadingLogs
                          ? const Center(child: SizedBox(width: 18, height: 18, child: CircularProgressIndicator(strokeWidth: 2)))
                          : persistedLogs.isEmpty
                              ? const Text(
                                  'No persisted system or audit logs recorded yet.',
                                  style: TextStyle(fontSize: 12, color: Colors.grey),
                                )
                              : ListView.builder(
                                  shrinkWrap: true,
                                  itemCount: persistedLogs.length,
                                  itemBuilder: (_, i) {
                                    final l = persistedLogs[i];
                                    final ts = l.createdAt != null ? formatTimestamp(l.createdAt!.toLocal()) : '--:--:--';
                                    final color = l.level == 'error'
                                        ? const Color(0xFFFCA5A5)
                                        : (l.kind == 'audit' ? const Color(0xFF93C5FD) : const Color(0xFFCBD5E1));
                                    return Padding(
                                      padding: const EdgeInsets.only(bottom: 4),
                                      child: SelectableText(
                                        '$ts  [${l.kind}/${l.level}] ${l.source}${l.appId.isNotEmpty ? ' (${l.appId})' : ''}: ${l.message}${l.detail.isNotEmpty ? '\n    ${l.detail}' : ''}',
                                        style: TextStyle(
                                          fontSize: 11.5,
                                          fontFamily: 'monospace',
                                          color: color,
                                        ),
                                      ),
                                    );
                                  },
                                ),
                    ),
                  ],
                ),
              ),
            ),
            actions: [
              OutlinedButton.icon(
                onPressed: () => copyToClipboard(
                  ctx,
                  buildReport(),
                  message: 'Diagnostics report copied',
                ),
                icon: const Icon(Icons.copy, size: 16),
                label: const Text('Copy Report'),
              ),
              OutlinedButton.icon(
                onPressed: () async {
                  await widget.nodes.refreshAll();
                  await fetchLogs(setModalState);
                },
                icon: const Icon(Icons.refresh, size: 16),
                label: const Text('Re-check'),
              ),
              FilledButton(
                onPressed: () => Navigator.pop(ctx),
                child: const Text('Close'),
              ),
            ],
          );
        },
      ),
    );
  }

  Future<void> _openCommandPalette() async {
    String query = '';
    await showDialog<void>(
      context: context,
      builder: (ctx) => StatefulBuilder(
        builder: (ctx, setModalState) {
          final q = query.toLowerCase();
          final navMatches = _navItems
              .where((i) => i.label.toLowerCase().contains(q) || i.section.toLowerCase().contains(q))
              .toList();
          final appMatches = widget.nodes.apps
              .where((a) => a.name.toLowerCase().contains(q) || a.id.toLowerCase().contains(q))
              .toList();
          final catMatches = widget.nodes.catalog
              .where((c) => c.name.toLowerCase().contains(q) || c.id.toLowerCase().contains(q))
              .toList();

          return Dialog(
            child: ResponsiveDialogBody(
              maxWidth: 520,
              child: Padding(
                padding: const EdgeInsets.all(16),
                child: Column(
                  mainAxisSize: MainAxisSize.min,
                  children: [
                    TextField(
                      autofocus: true,
                      decoration: const InputDecoration(
                        hintText: 'Jump to page, installed app, or catalog template...',
                        prefixIcon: Icon(Icons.search),
                      ),
                      onChanged: (v) => setModalState(() => query = v.trim()),
                    ),
                    const SizedBox(height: 12),
                    ConstrainedBox(
                      constraints: const BoxConstraints(maxHeight: 340),
                      child: ListView(
                        shrinkWrap: true,
                        children: [
                          ListTile(
                            dense: true,
                            leading: const Icon(Icons.bug_report_outlined, size: 18),
                            title: const Text('Open Diagnostics & Event Log'),
                            subtitle: Text('${widget.nodes.issueCount} active issue(s)'),
                            onTap: () {
                              Navigator.pop(ctx);
                              unawaited(_openDiagnosticsDialog());
                            },
                          ),
                          for (final item in navMatches)
                            ListTile(
                              dense: true,
                              leading: Icon(item.selectedIcon, size: 18),
                              title: Text('Go to ${item.label}'),
                              subtitle: Text(item.section),
                              onTap: () {
                                Navigator.pop(ctx);
                                _navigateTo(item.index);
                              },
                            ),
                          for (final app in appMatches) ...[
                            ListTile(
                              dense: true,
                              leading: const Icon(Icons.tune, size: 18),
                              title: Text('Inspect ${app.name.isNotEmpty ? app.name : app.id}'),
                              subtitle: Text('Installed • ${app.status}'),
                              onTap: () {
                                Navigator.pop(ctx);
                                Navigator.push(
                                  context,
                                  MaterialPageRoute<void>(
                                    builder: (_) => AppDetailScreen(nodes: widget.nodes, app: app),
                                  ),
                                );
                              },
                            ),
                            ListTile(
                              dense: true,
                              leading: const Icon(Icons.terminal, size: 18),
                              title: Text('Logs: ${app.name.isNotEmpty ? app.name : app.id}'),
                              subtitle: const Text('Open Live Logs tab'),
                              onTap: () {
                                Navigator.pop(ctx);
                                Navigator.push(
                                  context,
                                  MaterialPageRoute<void>(
                                    builder: (_) => AppDetailScreen(
                                      nodes: widget.nodes,
                                      app: app,
                                      initialTab: 1,
                                    ),
                                  ),
                                );
                              },
                            ),
                          ],
                          for (final cat in catMatches)
                            ListTile(
                              dense: true,
                              leading: const Icon(Icons.storefront_outlined, size: 18),
                              title: Text('Catalog: ${cat.name}'),
                              subtitle: Text(cat.tagline, maxLines: 1, overflow: TextOverflow.ellipsis),
                              onTap: () {
                                Navigator.pop(ctx);
                                _navigateTo(2);
                              },
                            ),
                        ],
                      ),
                    ),
                  ],
                ),
              ),
            ),
          );
        },
      ),
    );
  }

  @override
  Widget build(BuildContext context) {
    final pages = [
      DashboardScreen(nodes: widget.nodes, onNavigate: _navigateTo),
      AppsScreen(nodes: widget.nodes, onOpenCatalog: () => _navigateTo(2)),
      CatalogScreen(nodes: widget.nodes, onDeployed: () => _navigateTo(1)),
      ProvidersScreen(
        nodes: widget.nodes,
        onOpenRemoteAccess: () => _navigateTo(4),
        onOpenAccessFlow: () => _navigateTo(4),
        onOpenBackups: () => _navigateTo(7),
        onOpenAI: () {
          if (MediaQuery.sizeOf(context).width >= 760) {
            setState(() => _aiDrawerOpen = true);
          } else {
            showModalBottomSheet<void>(
              context: context,
              isScrollControlled: true,
              builder: (ctx) => SizedBox(
                height: MediaQuery.sizeOf(ctx).height * 0.78,
                child: AIDiagnosticsPanel(
                  nodes: widget.nodes,
                  onClose: () => Navigator.pop(ctx),
                ),
              ),
            );
          }
        },
      ),
      RemoteAccessScreen(nodes: widget.nodes, onOpenProviders: () => _navigateTo(3)),
      SettingsScreen(nodes: widget.nodes, themeEngine: widget.themeEngine),
      HelpScreen(nodes: widget.nodes, onNavigate: _navigateTo),
      BackupsScreen(nodes: widget.nodes),
      LogsScreen(nodes: widget.nodes),
    ];
    final currentNav = _navItems.firstWhere(
      (n) => n.index == _selectedIndex,
      orElse: () => _navItems.first,
    );
    final ext = Theme.of(context).extension<HomeopsPalette>();

    return CallbackShortcuts(
      bindings: {
        const SingleActivator(LogicalKeyboardKey.keyK, control: true): _openCommandPalette,
        const SingleActivator(LogicalKeyboardKey.keyK, meta: true): _openCommandPalette,
      },
      child: Focus(
        autofocus: true,
        child: LayoutBuilder(
          builder: (context, constraints) {
            final isWide = constraints.maxWidth >= 760;

            return Scaffold(
              drawer: isWide
                  ? null
                  : _MobileDrawer(
                      nodes: widget.nodes,
                      items: _navItems,
                      selectedIndex: _selectedIndex,
                      onSelect: _navigateTo,
                      onAddNode: _openAddNodeDialog,
                      onSwitchNode: _openMobileNodeSwitcherSheet,
                      onSignOut: widget.nodes.signOut,
                    ),
              appBar: isWide
                  ? null
                  : AppBar(
                      titleSpacing: 4,
                      title: InkWell(
                        onTap: _openMobileNodeSwitcherSheet,
                        borderRadius: BorderRadius.circular(999),
                        child: Container(
                          padding: const EdgeInsets.symmetric(horizontal: 10, vertical: 6),
                          decoration: BoxDecoration(
                            color: ext?.elevated ?? Theme.of(context).colorScheme.secondary,
                            borderRadius: BorderRadius.circular(999),
                            border: Border.all(color: ext?.border ?? Theme.of(context).dividerColor),
                          ),
                          child: Row(
                            mainAxisSize: MainAxisSize.min,
                            children: [
                              Container(
                                width: 8,
                                height: 8,
                                decoration: BoxDecoration(
                                  color: widget.nodes.error == null
                                      ? (ext?.healthy ?? Colors.green)
                                      : (ext?.error ?? Colors.red),
                                  shape: BoxShape.circle,
                                ),
                              ),
                              const SizedBox(width: 8),
                              Flexible(
                                child: Text(
                                  '${widget.nodes.status?.nodeName ?? widget.nodes.activeNode.name} • ${currentNav.label}',
                                  overflow: TextOverflow.ellipsis,
                                  style: const TextStyle(fontSize: 14, fontWeight: FontWeight.w600),
                                ),
                              ),
                              const SizedBox(width: 4),
                              const Icon(Icons.unfold_more, size: 16),
                            ],
                          ),
                        ),
                      ),
                      actions: [
                        if (widget.nodes.lowBandwidthMode)
                          const Padding(
                            padding: EdgeInsets.only(right: 4),
                            child: Tooltip(
                              message: 'Low-bandwidth polling active (30s)',
                              child: Icon(Icons.data_saver_on, size: 18),
                            ),
                          ),
                        IconButton(
                          tooltip: 'AI Diagnostics',
                          visualDensity: VisualDensity.compact,
                          onPressed: () {
                            showModalBottomSheet<void>(
                              context: context,
                              isScrollControlled: true,
                              builder: (ctx) => SizedBox(
                                height: MediaQuery.sizeOf(ctx).height * 0.78,
                                child: AIDiagnosticsPanel(
                                  nodes: widget.nodes,
                                  onClose: () => Navigator.pop(ctx),
                                ),
                              ),
                            );
                          },
                          icon: const Icon(Icons.auto_awesome),
                        ),
                        IconButton(
                          tooltip: 'Diagnostics & Events',
                          visualDensity: VisualDensity.compact,
                          onPressed: _openDiagnosticsDialog,
                          icon: Badge.count(
                            count: widget.nodes.issueCount,
                            isLabelVisible: widget.nodes.issueCount > 0,
                            child: const Icon(Icons.bug_report_outlined),
                          ),
                        ),
                        IconButton(
                          tooltip: 'Quick Jump',
                          visualDensity: VisualDensity.compact,
                          onPressed: _openCommandPalette,
                          icon: const Icon(Icons.search),
                        ),
                        IconButton(
                          tooltip: 'Refresh',
                          visualDensity: VisualDensity.compact,
                          onPressed: widget.nodes.loading ? null : widget.nodes.refreshAll,
                          icon: const Icon(Icons.refresh),
                        ),
                        IconButton(
                          tooltip: 'Sign Out',
                          visualDensity: VisualDensity.compact,
                          onPressed: widget.nodes.signOut,
                          icon: const Icon(Icons.logout),
                        ),
                      ],
                    ),
              bottomNavigationBar: isWide || _selectedIndex >= 5
                  ? null
                  : NavigationBar(
                      selectedIndex: _selectedIndex,
                      onDestinationSelected: _navigateTo,
                      destinations: _navItems
                          .take(5)
                          .map(
                            (d) => NavigationDestination(
                              icon: Icon(d.icon),
                              selectedIcon: Icon(d.selectedIcon),
                              label: d.mobileLabel ?? d.label,
                            ),
                          )
                          .toList(),
                    ),
              body: Row(
                children: [
                  if (isWide)
                    _DesktopSidebar(
                      nodes: widget.nodes,
                      items: _navItems,
                      selectedIndex: _selectedIndex,
                      collapsed: _collapsed,
                      onToggleCollapse: () => setState(() => _collapsed = !_collapsed),
                      onSelect: _navigateTo,
                      onAddNode: _openAddNodeDialog,
                    ),
                  Expanded(
                    child: Column(
                      children: [
                        if (isWide)
                          _DesktopTopBar(
                            sectionTitle: currentNav.label,
                            nodeName: widget.nodes.status?.nodeName ?? widget.nodes.activeNode.name,
                            loading: widget.nodes.loading,
                            issueCount: widget.nodes.issueCount,
                            palette: ext,
                            onSearch: _openCommandPalette,
                            onDiagnostics: _openDiagnosticsDialog,
                            onToggleAI: () => setState(() => _aiDrawerOpen = !_aiDrawerOpen),
                            aiOpen: _aiDrawerOpen,
                            onRefresh: widget.nodes.refreshAll,
                            onSignOut: widget.nodes.signOut,
                          ),
                        if (widget.nodes.error != null)
                          Padding(
                            padding: const EdgeInsets.fromLTRB(24, 14, 24, 0),
                            child: CopyableErrorBanner(
                              message: widget.nodes.error!,
                              trailing: IconButton(
                                tooltip: 'Retry',
                                visualDensity: VisualDensity.compact,
                                icon: const Icon(Icons.refresh, size: 18),
                                onPressed: widget.nodes.refreshAll,
                              ),
                            ),
                          ),
                        if (widget.nodes.latestEvent != null)
                          Container(
                            width: double.infinity,
                            margin: const EdgeInsets.fromLTRB(24, 14, 24, 0),
                            padding: const EdgeInsets.symmetric(horizontal: 14, vertical: 10),
                            decoration: BoxDecoration(
                              color: ext?.elevated ?? Theme.of(context).colorScheme.secondary,
                              borderRadius: BorderRadius.circular(10),
                              border: Border.all(color: ext?.border ?? Theme.of(context).dividerColor),
                            ),
                            child: Row(
                              children: [
                                Icon(Icons.bolt, size: 18, color: Theme.of(context).colorScheme.primary),
                                const SizedBox(width: 8),
                                Expanded(
                                  child: Text(
                                    '[${widget.nodes.latestEvent!.appId}] ${widget.nodes.latestEvent!.step}: ${widget.nodes.latestEvent!.message}',
                                    style: const TextStyle(fontSize: 13),
                                  ),
                                ),
                                IconButton(
                                  visualDensity: VisualDensity.compact,
                                  icon: const Icon(Icons.close, size: 16),
                                  onPressed: widget.nodes.dismissLatestEvent,
                                ),
                              ],
                            ),
                          ),
                        Expanded(
                          child: Align(
                            alignment: Alignment.topCenter,
                            child: ConstrainedBox(
                              constraints: const BoxConstraints(maxWidth: 1280),
                              child: pages[_selectedIndex],
                            ),
                          ),
                        ),
                      ],
                    ),
                  ),
                  if (isWide && _aiDrawerOpen)
                    Container(
                      width: 360,
                      decoration: BoxDecoration(
                        color: Theme.of(context).colorScheme.surface,
                        border: Border(left: BorderSide(color: ext?.border ?? Theme.of(context).dividerColor)),
                      ),
                      child: AIDiagnosticsPanel(
                        nodes: widget.nodes,
                        onClose: () => setState(() => _aiDrawerOpen = false),
                      ),
                    ),
                ],
              ),
            );
          },
        ),
      ),
    );
  }
}

class _DesktopTopBar extends StatelessWidget {
  const _DesktopTopBar({
    required this.sectionTitle,
    required this.nodeName,
    required this.loading,
    required this.issueCount,
    required this.palette,
    required this.onSearch,
    required this.onDiagnostics,
    required this.onToggleAI,
    required this.aiOpen,
    required this.onRefresh,
    required this.onSignOut,
  });

  final String sectionTitle;
  final String nodeName;
  final bool loading;
  final int issueCount;
  final HomeopsPalette? palette;
  final VoidCallback onSearch;
  final VoidCallback onDiagnostics;
  final VoidCallback onToggleAI;
  final bool aiOpen;
  final VoidCallback onRefresh;
  final VoidCallback onSignOut;

  @override
  Widget build(BuildContext context) {
    return Container(
      height: 60,
      padding: const EdgeInsets.symmetric(horizontal: 24),
      decoration: BoxDecoration(
        color: Theme.of(context).colorScheme.surface,
        border: Border(bottom: BorderSide(color: palette?.border ?? Theme.of(context).dividerColor)),
      ),
      child: LayoutBuilder(
        builder: (context, constraints) {
          final compact = constraints.maxWidth < 720;
          return Row(
            children: [
              Expanded(
                child: Row(
                  children: [
                    Flexible(
                      child: Text(
                        nodeName,
                        overflow: TextOverflow.ellipsis,
                        style: TextStyle(color: palette?.muted, fontSize: 13, fontWeight: FontWeight.w500),
                      ),
                    ),
                    Padding(
                      padding: const EdgeInsets.symmetric(horizontal: 8),
                      child: Text('/', style: TextStyle(color: palette?.muted)),
                    ),
                    Flexible(
                      child: Text(
                        sectionTitle,
                        overflow: TextOverflow.ellipsis,
                        style: const TextStyle(fontSize: 14, fontWeight: FontWeight.w600),
                      ),
                    ),
                  ],
                ),
              ),
              const SizedBox(width: 12),
              if (compact)
                IconButton(
                  tooltip: 'Quick jump (Ctrl+K)',
                  onPressed: onSearch,
                  icon: Icon(Icons.search, size: 20, color: palette?.muted),
                )
              else
                InkWell(
                  onTap: onSearch,
                  borderRadius: BorderRadius.circular(10),
                  child: Container(
                    padding: const EdgeInsets.symmetric(horizontal: 12, vertical: 7),
                    decoration: BoxDecoration(
                      color: palette?.elevated,
                      borderRadius: BorderRadius.circular(10),
                      border: Border.all(color: palette?.border ?? Theme.of(context).dividerColor),
                    ),
                    child: Row(
                      children: [
                        Icon(Icons.search, size: 16, color: palette?.muted),
                        const SizedBox(width: 8),
                        Text('Quick jump...', style: TextStyle(color: palette?.muted, fontSize: 13)),
                        const SizedBox(width: 18),
                        Container(
                          padding: const EdgeInsets.symmetric(horizontal: 6, vertical: 2),
                          decoration: BoxDecoration(
                            color: Theme.of(context).colorScheme.surface,
                            borderRadius: BorderRadius.circular(5),
                            border: Border.all(color: palette?.border ?? Theme.of(context).dividerColor),
                          ),
                          child: Text('Ctrl+K', style: TextStyle(fontSize: 11, color: palette?.muted)),
                        ),
                      ],
                    ),
                  ),
                ),
              const SizedBox(width: 8),
          IconButton(
            tooltip: 'AI Diagnostics Assistant',
            onPressed: onToggleAI,
            icon: Icon(
              Icons.auto_awesome,
              size: 20,
              color: aiOpen ? Theme.of(context).colorScheme.primary : null,
            ),
          ),
          IconButton(
            tooltip: 'Diagnostics & Event Log',
            onPressed: onDiagnostics,
            icon: Badge.count(
              count: issueCount,
              isLabelVisible: issueCount > 0,
              child: const Icon(Icons.bug_report_outlined, size: 20),
            ),
          ),
          IconButton(
            tooltip: 'Refresh node state',
            onPressed: loading ? null : onRefresh,
            icon: loading
                ? const SizedBox(width: 18, height: 18, child: CircularProgressIndicator(strokeWidth: 2))
                : const Icon(Icons.refresh, size: 20),
          ),
              IconButton(
                tooltip: 'Lock / Sign Out',
                onPressed: onSignOut,
                icon: const Icon(Icons.logout, size: 20),
              ),
            ],
          );
        },
      ),
    );
  }
}

class _DesktopSidebar extends StatelessWidget {
  const _DesktopSidebar({
    required this.nodes,
    required this.items,
    required this.selectedIndex,
    required this.collapsed,
    required this.onToggleCollapse,
    required this.onSelect,
    required this.onAddNode,
  });

  final NodeManager nodes;
  final List<_NavItem> items;
  final int selectedIndex;
  final bool collapsed;
  final VoidCallback onToggleCollapse;
  final ValueChanged<int> onSelect;
  final VoidCallback onAddNode;

  @override
  Widget build(BuildContext context) {
    final palette = Theme.of(context).extension<HomeopsPalette>();
    final primary = Theme.of(context).colorScheme.primary;
    final width = collapsed ? 74.0 : 246.0;

    return AnimatedContainer(
      duration: const Duration(milliseconds: 180),
      width: width,
      decoration: BoxDecoration(
        color: Theme.of(context).colorScheme.surface,
        border: Border(right: BorderSide(color: palette?.border ?? Theme.of(context).dividerColor)),
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          // Brand Header (cleanly centered when collapsed, zero overflow)
          SizedBox(
            height: 60,
            child: Padding(
              padding: EdgeInsets.symmetric(horizontal: collapsed ? 0 : 18),
              child: Row(
                mainAxisAlignment: collapsed ? MainAxisAlignment.center : MainAxisAlignment.start,
                children: [
                  HomeopsAppIcon(
                    size: 30,
                    backgroundColor: palette?.elevated ?? const Color(0xFF1C2436),
                    foregroundColor: primary,
                  ),
                  if (!collapsed) ...[
                    const SizedBox(width: 10),
                    const Text(
                      'HomeOps',
                      style: TextStyle(fontWeight: FontWeight.w800, fontSize: 17, letterSpacing: -0.3),
                    ),
                  ],
                ],
              ),
            ),
          ),

          Expanded(
            child: ListView(
              padding: const EdgeInsets.symmetric(horizontal: 10, vertical: 10),
              children: _buildNavEntries(
                context: context,
                nodes: nodes,
                items: items,
                selectedIndex: selectedIndex,
                collapsed: collapsed,
                palette: palette,
                primary: primary,
                onSelect: onSelect,
              ),
            ),
          ),

          // Styled Node Switcher Card (expanded)
          if (!collapsed)
            Padding(
              padding: const EdgeInsets.fromLTRB(12, 0, 12, 8),
              child: PopupMenuButton<String>(
                tooltip: 'Switch or add node',
                offset: const Offset(0, -10),
                onSelected: (val) {
                  if (val == '__add__') {
                    onAddNode();
                  } else {
                    final match = nodes.nodes.where((n) => n.id == val);
                    if (match.isNotEmpty) nodes.selectNode(match.first);
                  }
                },
                itemBuilder: (ctx) => [
                  for (final n in nodes.nodes)
                    PopupMenuItem<String>(
                      value: n.id,
                      child: Row(
                        children: [
                          Icon(
                            n == nodes.activeNode ? Icons.check_circle : Icons.circle_outlined,
                            size: 16,
                            color: n == nodes.activeNode ? primary : palette?.muted,
                          ),
                          const SizedBox(width: 10),
                          Expanded(
                            child: Column(
                              crossAxisAlignment: CrossAxisAlignment.start,
                              children: [
                                Text(n.name, style: const TextStyle(fontWeight: FontWeight.w600, fontSize: 13)),
                                Text(n.baseUrl, style: TextStyle(fontSize: 11, color: palette?.muted)),
                              ],
                            ),
                          ),
                        ],
                      ),
                    ),
                  const PopupMenuDivider(),
                  PopupMenuItem<String>(
                    value: '__add__',
                    child: Row(
                      children: [
                        Icon(Icons.add_circle_outline, size: 16, color: primary),
                        const SizedBox(width: 10),
                        Text('Add Remote Node', style: TextStyle(color: primary, fontWeight: FontWeight.w600)),
                      ],
                    ),
                  ),
                ],
                child: Container(
                  padding: const EdgeInsets.all(11),
                  decoration: BoxDecoration(
                    color: palette?.elevated,
                    borderRadius: BorderRadius.circular(12),
                    border: Border.all(color: palette?.border ?? Theme.of(context).dividerColor),
                  ),
                  child: Row(
                    children: [
                      Container(
                        width: 8,
                        height: 8,
                        decoration: BoxDecoration(
                          color: palette?.healthy ?? Colors.green,
                          shape: BoxShape.circle,
                        ),
                      ),
                      const SizedBox(width: 10),
                      Expanded(
                        child: Column(
                          crossAxisAlignment: CrossAxisAlignment.start,
                          children: [
                            Text(
                              nodes.activeNode.name,
                              overflow: TextOverflow.ellipsis,
                              style: const TextStyle(fontWeight: FontWeight.w600, fontSize: 13),
                            ),
                            Text(
                              '${nodes.status?.os ?? 'host'}/${nodes.status?.arch ?? ''} • ${nodes.activeNode.baseUrl.replaceFirst(RegExp(r'^https?://'), '')}',
                              overflow: TextOverflow.ellipsis,
                              style: TextStyle(fontSize: 11, color: palette?.muted),
                            ),
                          ],
                        ),
                      ),
                      Icon(Icons.unfold_more, size: 16, color: palette?.muted),
                    ],
                  ),
                ),
              ),
            ),

          // Bottom Sidebar Collapse Toggle (zero overflow when expanded or collapsed)
          Container(
            decoration: BoxDecoration(
              border: Border(top: BorderSide(color: palette?.border ?? Theme.of(context).dividerColor)),
            ),
            child: InkWell(
              onTap: onToggleCollapse,
              child: SizedBox(
                height: 44,
                child: Padding(
                  padding: EdgeInsets.symmetric(horizontal: collapsed ? 0 : 16),
                  child: Row(
                    mainAxisAlignment: collapsed ? MainAxisAlignment.center : MainAxisAlignment.start,
                    children: [
                      Icon(
                        collapsed ? Icons.keyboard_double_arrow_right : Icons.keyboard_double_arrow_left,
                        size: 18,
                        color: palette?.muted,
                      ),
                      if (!collapsed) ...[
                        const SizedBox(width: 10),
                        Flexible(
                          child: Text(
                            'Collapse Sidebar',
                            overflow: TextOverflow.ellipsis,
                            style: TextStyle(fontSize: 12, fontWeight: FontWeight.w500, color: palette?.muted),
                          ),
                        ),
                      ],
                    ],
                  ),
                ),
              ),
            ),
          ),
        ],
      ),
    );
  }
}

class _MobileDrawer extends StatelessWidget {
  const _MobileDrawer({
    required this.nodes,
    required this.items,
    required this.selectedIndex,
    required this.onSelect,
    required this.onAddNode,
    required this.onSwitchNode,
    required this.onSignOut,
  });

  final NodeManager nodes;
  final List<_NavItem> items;
  final int selectedIndex;
  final ValueChanged<int> onSelect;
  final VoidCallback onAddNode;
  final VoidCallback onSwitchNode;
  final VoidCallback onSignOut;

  @override
  Widget build(BuildContext context) {
    final palette = Theme.of(context).extension<HomeopsPalette>();
    final primary = Theme.of(context).colorScheme.primary;
    return Drawer(
      child: SafeArea(
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: [
            Container(
              padding: const EdgeInsets.fromLTRB(16, 14, 12, 14),
              decoration: BoxDecoration(
                border: Border(
                  bottom: BorderSide(color: palette?.border ?? Theme.of(context).dividerColor),
                ),
              ),
              child: Row(
                children: [
                  HomeopsAppIcon(
                    size: 32,
                    backgroundColor: palette?.elevated ?? const Color(0xFF1C2436),
                    foregroundColor: primary,
                  ),
                  const SizedBox(width: 10),
                  Expanded(
                    child: Column(
                      crossAxisAlignment: CrossAxisAlignment.start,
                      children: [
                        const Text(
                          'HomeOps',
                          style: TextStyle(fontWeight: FontWeight.w800, fontSize: 16),
                        ),
                        Text(
                          nodes.status?.nodeName ?? nodes.activeNode.name,
                          overflow: TextOverflow.ellipsis,
                          style: TextStyle(fontSize: 12, color: palette?.muted),
                        ),
                      ],
                    ),
                  ),
                  IconButton(
                    tooltip: 'Close menu',
                    onPressed: () => Navigator.pop(context),
                    icon: const Icon(Icons.close, size: 18),
                  ),
                ],
              ),
            ),
            Expanded(
              child: ListView(
                padding: const EdgeInsets.symmetric(horizontal: 10, vertical: 10),
                children: _buildNavEntries(
                  context: context,
                  nodes: nodes,
                  items: items,
                  selectedIndex: selectedIndex,
                  collapsed: false,
                  palette: palette,
                  primary: primary,
                  onSelect: (index) {
                    Navigator.pop(context);
                    onSelect(index);
                  },
                ),
              ),
            ),
            Container(
              padding: const EdgeInsets.all(12),
              decoration: BoxDecoration(
                border: Border(
                  top: BorderSide(color: palette?.border ?? Theme.of(context).dividerColor),
                ),
              ),
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.stretch,
                children: [
                  OutlinedButton.icon(
                    onPressed: () {
                      Navigator.pop(context);
                      onSwitchNode();
                    },
                    icon: const Icon(Icons.swap_horiz, size: 17),
                    label: Text('Node: ${nodes.activeNode.name}', overflow: TextOverflow.ellipsis),
                  ),
                  const SizedBox(height: 8),
                  Row(
                    children: [
                      Expanded(
                        child: TextButton.icon(
                          onPressed: () {
                            Navigator.pop(context);
                            onAddNode();
                          },
                          icon: const Icon(Icons.add_circle_outline, size: 16),
                          label: const Text('Add Node'),
                        ),
                      ),
                      Expanded(
                        child: TextButton.icon(
                          onPressed: () {
                            Navigator.pop(context);
                            onSignOut();
                          },
                          icon: const Icon(Icons.logout, size: 16),
                          label: const Text('Sign Out'),
                        ),
                      ),
                    ],
                  ),
                ],
              ),
            ),
          ],
        ),
      ),
    );
  }
}

List<Widget> _buildNavEntries({
  required BuildContext context,
  required NodeManager nodes,
  required List<_NavItem> items,
  required int selectedIndex,
  required bool collapsed,
  required HomeopsPalette? palette,
  required Color primary,
  required ValueChanged<int> onSelect,
}) {
  final entries = <Widget>[];
  String lastSection = '';

  for (final item in items) {
    if (!collapsed && item.section != lastSection) {
      if (lastSection.isNotEmpty) {
        entries.add(const SizedBox(height: 12));
      }
      entries.add(
        Padding(
          padding: const EdgeInsets.fromLTRB(10, 4, 10, 6),
          child: Text(
            item.section,
            style: TextStyle(
              fontSize: 11,
              fontWeight: FontWeight.w700,
              letterSpacing: 0.8,
              color: palette?.muted,
            ),
          ),
        ),
      );
    }
    lastSection = item.section;

    final selected = item.index == selectedIndex;
    entries.add(
      Padding(
        padding: const EdgeInsets.only(bottom: 4),
        child: Tooltip(
          message: collapsed ? item.label : '',
          child: InkWell(
            onTap: () => onSelect(item.index),
            borderRadius: BorderRadius.circular(10),
            child: Container(
              height: 40,
              padding: EdgeInsets.symmetric(horizontal: collapsed ? 0 : 12),
              decoration: BoxDecoration(
                color: selected ? primary.withValues(alpha: 0.14) : Colors.transparent,
                borderRadius: BorderRadius.circular(10),
              ),
              child: Row(
                mainAxisAlignment: collapsed ? MainAxisAlignment.center : MainAxisAlignment.start,
                children: [
                  Icon(
                    selected ? item.selectedIcon : item.icon,
                    size: 19,
                    color: selected ? primary : palette?.muted,
                  ),
                  if (!collapsed) ...[
                    const SizedBox(width: 12),
                    Expanded(
                      child: Text(
                        item.label,
                        style: TextStyle(
                          fontSize: 13.5,
                          fontWeight: selected ? FontWeight.w600 : FontWeight.w500,
                          color: selected
                              ? Theme.of(context).colorScheme.onSurface
                              : palette?.muted,
                        ),
                      ),
                    ),
                    if (item.index == 1 && nodes.apps.isNotEmpty)
                      Container(
                        padding: const EdgeInsets.symmetric(horizontal: 7, vertical: 2),
                        decoration: BoxDecoration(
                          color: palette?.elevated,
                          borderRadius: BorderRadius.circular(999),
                        ),
                        child: Text(
                          '${nodes.apps.length}',
                          style: TextStyle(fontSize: 11, color: palette?.muted),
                        ),
                      ),
                  ],
                ],
              ),
            ),
          ),
        ),
      ),
    );
  }
  return entries;
}
