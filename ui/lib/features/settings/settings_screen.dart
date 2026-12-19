import 'package:material_ui/material_ui.dart';

import '../../core/models/models.dart';
import '../../core/nodes/node_manager.dart';
import '../../theme/theme_engine.dart';
import '../../theme/theme_tokens.dart';
import '../../widgets/qr_pairing_dialog.dart';
import '../../widgets/ui_kit.dart';

class SettingsScreen extends StatelessWidget {
  const SettingsScreen({
    super.key,
    required this.nodes,
    required this.themeEngine,
  });

  final NodeManager nodes;
  final ThemeEngine themeEngine;

  Future<void> _openPairDeviceModal(BuildContext context) async {
    await showPairDeviceDialog(context, nodes);
    await nodes.refreshDevices();
  }

  Future<void> _confirmRevokeDevice(BuildContext context, PairedDevice dev) async {
    final confirmed = await showDialog<bool>(
      context: context,
      builder: (ctx) => AlertDialog(
        title: const Text('Revoke Paired Device?'),
        content: Text(
          'Device "${dev.name}" (${dev.id}) will immediately lose access to this node and must re-pair to reconnect.',
        ),
        actions: [
          TextButton(onPressed: () => Navigator.pop(ctx, false), child: const Text('Cancel')),
          FilledButton(
            style: FilledButton.styleFrom(backgroundColor: Theme.of(ctx).colorScheme.error),
            onPressed: () => Navigator.pop(ctx, true),
            child: const Text('Revoke Access'),
          ),
        ],
      ),
    );
    if (confirmed != true || !context.mounted) return;
    try {
      await nodes.revokeDevice(dev.id);
      if (context.mounted) {
        ScaffoldMessenger.of(context).showSnackBar(
          SnackBar(content: Text('Revoked ${dev.name}')),
        );
      }
    } catch (e) {
      if (context.mounted) {
        showErrorSnackBar(context, 'Failed to revoke device', e);
      }
    }
  }

  Future<void> _openThemeJsonModal(BuildContext context) async {
    final ctrl = TextEditingController(text: themeEngine.exportJson());
    await showDialog<void>(
      context: context,
      builder: (ctx) => AlertDialog(
        title: const Text('Import / Export theme.json'),
        content: ResponsiveDialogBody(
          maxWidth: 520,
          child: TextField(
            controller: ctrl,
            maxLines: 14,
            style: TextStyle(
              fontFamily: Theme.of(context).extension<HomeopsPalette>()?.monoFont ?? 'Roboto Mono',
              fontFamilyFallback: const ['Roboto Mono', 'Consolas', 'Courier New', 'monospace'],
              fontSize: 12,
            ),
          ),
        ),
        actions: [
          OutlinedButton.icon(
            onPressed: () => copyToClipboard(ctx, ctrl.text, message: 'Theme JSON copied'),
            icon: const Icon(Icons.copy, size: 16),
            label: const Text('Copy JSON'),
          ),
          TextButton(onPressed: () => Navigator.pop(ctx), child: const Text('Close')),
          FilledButton(
            onPressed: () {
              try {
                themeEngine.importJson(ctrl.text);
                Navigator.pop(ctx);
              } catch (e) {
                showErrorSnackBar(ctx, 'Invalid theme.json', e);
              }
            },
            child: const Text('Apply JSON'),
          ),
        ],
      ),
    );
  }

  @override
  Widget build(BuildContext context) {
    final tokens = themeEngine.active.tokens;
    final palette = Theme.of(context).extension<HomeopsPalette>();
    final primary = Theme.of(context).colorScheme.primary;

    final appearanceCard = Card(
      child: Padding(
        padding: const EdgeInsets.all(20),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            SizedBox(
              width: double.infinity,
              child: Wrap(
                spacing: 10,
                runSpacing: 8,
                alignment: WrapAlignment.spaceBetween,
                crossAxisAlignment: WrapCrossAlignment.center,
                children: [
                  Text(
                    'Appearance & Theme',
                    style: Theme.of(context).textTheme.titleMedium?.copyWith(fontWeight: FontWeight.w600),
                  ),
                  OutlinedButton.icon(
                    onPressed: () => _openThemeJsonModal(context),
                    icon: const Icon(Icons.code, size: 16),
                    label: const Text('theme.json'),
                  ),
                ],
              ),
            ),
            const SizedBox(height: 14),
            Wrap(
              spacing: 10,
              runSpacing: 10,
              children: themeEngine.presets.map((preset) {
                final selected = themeEngine.active.id == preset.id;
                return InkWell(
                  onTap: () => themeEngine.selectPreset(preset.id),
                  borderRadius: BorderRadius.circular(12),
                  child: Container(
                    width: 150,
                    padding: const EdgeInsets.all(12),
                    decoration: BoxDecoration(
                      color: preset.tokens.bgCanvas,
                      borderRadius: BorderRadius.circular(12),
                      border: Border.all(
                        color: selected ? primary : preset.tokens.borderSubtle,
                        width: selected ? 2 : 1,
                      ),
                    ),
                    child: Column(
                      crossAxisAlignment: CrossAxisAlignment.start,
                      children: [
                        Row(
                          children: [
                            Container(
                              width: 14,
                              height: 14,
                              decoration: BoxDecoration(
                                color: preset.tokens.accentPrimary,
                                shape: BoxShape.circle,
                              ),
                            ),
                            const SizedBox(width: 6),
                            Container(
                              width: 14,
                              height: 14,
                              decoration: BoxDecoration(
                                color: preset.tokens.bgSurface,
                                shape: BoxShape.circle,
                                border: Border.all(color: preset.tokens.borderSubtle),
                              ),
                            ),
                            const Spacer(),
                            if (selected)
                              Icon(Icons.check_circle, size: 16, color: preset.tokens.accentPrimary),
                          ],
                        ),
                        const SizedBox(height: 10),
                        Text(
                          preset.name,
                          style: TextStyle(
                            color: preset.tokens.textPrimary,
                            fontWeight: FontWeight.w600,
                            fontSize: 13,
                          ),
                        ),
                        Text(
                          preset.isDark ? 'Dark' : 'Light',
                          style: TextStyle(color: preset.tokens.textMuted, fontSize: 11),
                        ),
                      ],
                    ),
                  ),
                );
              }).toList(),
            ),
            const SizedBox(height: 20),
            Text('Accent Color', style: Theme.of(context).textTheme.labelLarge),
            const SizedBox(height: 10),
            Wrap(
              spacing: 10,
              children: const [
                Color(0xFF38BDF8),
                Color(0xFF34D399),
                Color(0xFFA78BFA),
                Color(0xFFF59E0B),
                Color(0xFFF43F5E),
              ].map((c) {
                final selected = tokens.accentPrimary.toARGB32() == c.toARGB32();
                return InkWell(
                  onTap: () => themeEngine.updateAccent(c),
                  borderRadius: BorderRadius.circular(999),
                  child: CircleAvatar(
                    backgroundColor: c,
                    radius: 15,
                    child: selected ? const Icon(Icons.check, size: 16, color: Colors.black) : null,
                  ),
                );
              }).toList(),
            ),
            const SizedBox(height: 18),
            Row(
              mainAxisAlignment: MainAxisAlignment.spaceBetween,
              children: [
                Text('Corner Radius', style: Theme.of(context).textTheme.labelLarge),
                Text('${tokens.radiusCard.round()} px', style: TextStyle(color: palette?.muted, fontSize: 12)),
              ],
            ),
            Slider(
              min: 4,
              max: 24,
              divisions: 10,
              value: tokens.radiusCard.clamp(4, 24),
              onChanged: themeEngine.updateRadius,
            ),
            const SizedBox(height: 8),
            Wrap(
              spacing: 12,
              runSpacing: 8,
              alignment: WrapAlignment.spaceBetween,
              crossAxisAlignment: WrapCrossAlignment.center,
              children: [
                Text('Layout Density', style: Theme.of(context).textTheme.labelLarge),
                SegmentedButton<String>(
                  segments: const [
                    ButtonSegment(value: 'comfortable', label: Text('Comfortable')),
                    ButtonSegment(value: 'compact', label: Text('Compact')),
                  ],
                  selected: {tokens.density},
                  onSelectionChanged: (s) => themeEngine.updateDensity(s.first),
                ),
              ],
            ),
            const SizedBox(height: 18),
            LayoutBuilder(
              builder: (context, constraints) {
                final uiDropdown = DropdownButtonFormField<String>(
                  key: ValueKey('ui-${tokens.uiFont}'),
                  isExpanded: true,
                  initialValue: ThemeEngine.availableUIFonts.contains(tokens.uiFont)
                      ? tokens.uiFont
                      : ThemeEngine.availableUIFonts.first,
                  decoration: const InputDecoration(labelText: 'UI Font', isDense: true),
                  items: ThemeEngine.availableUIFonts
                      .map((f) => DropdownMenuItem(value: f, child: Text(f, overflow: TextOverflow.ellipsis)))
                      .toList(),
                  onChanged: (v) {
                    if (v != null) themeEngine.updateFonts(uiFont: v);
                  },
                );
                final monoDropdown = DropdownButtonFormField<String>(
                  key: ValueKey('mono-${tokens.monoFont}'),
                  isExpanded: true,
                  initialValue: ThemeEngine.availableMonoFonts.contains(tokens.monoFont)
                      ? tokens.monoFont
                      : ThemeEngine.availableMonoFonts.first,
                  decoration: const InputDecoration(labelText: 'Monospace Font', isDense: true),
                  items: ThemeEngine.availableMonoFonts
                      .map((f) => DropdownMenuItem(value: f, child: Text(f, overflow: TextOverflow.ellipsis)))
                      .toList(),
                  onChanged: (v) {
                    if (v != null) themeEngine.updateFonts(monoFont: v);
                  },
                );
                if (constraints.maxWidth < 460) {
                  return Column(
                    crossAxisAlignment: CrossAxisAlignment.stretch,
                    children: [
                      uiDropdown,
                      const SizedBox(height: 12),
                      monoDropdown,
                    ],
                  );
                }
                return Row(
                  children: [
                    Expanded(child: uiDropdown),
                    const SizedBox(width: 12),
                    Expanded(child: monoDropdown),
                  ],
                );
              },
            ),
            const SizedBox(height: 12),
            Container(
              padding: const EdgeInsets.all(12),
              decoration: BoxDecoration(
                color: palette?.elevated,
                borderRadius: BorderRadius.circular(10),
                border: Border.all(color: palette?.border ?? Theme.of(context).dividerColor),
              ),
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  Text('Live Font Preview (${tokens.uiFont} / ${tokens.monoFont})',
                      style: TextStyle(fontSize: 11, color: palette?.muted)),
                  const SizedBox(height: 4),
                  const Text('HomeOps Control Plane — Manage self-hosted apps cleanly.'),
                  const SizedBox(height: 4),
                  Text(
                    'https://vault.home.example.com • 100.64.0.10:8080',
                    style: TextStyle(
                      fontFamily: tokens.monoFont,
                      fontFamilyFallback: const ['Roboto Mono', 'Consolas', 'Courier New', 'monospace'],
                      fontSize: 12,
                    ),
                  ),
                ],
              ),
            ),
          ],
        ),
      ),
    );

    final nodesAndPathsCard = Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        Card(
          child: Padding(
            padding: const EdgeInsets.all(20),
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Wrap(
                  spacing: 10,
                  runSpacing: 8,
                  alignment: WrapAlignment.spaceBetween,
                  crossAxisAlignment: WrapCrossAlignment.center,
                  children: [
                    Text(
                      'Connected Nodes',
                      style: Theme.of(context).textTheme.titleMedium?.copyWith(fontWeight: FontWeight.w600),
                    ),
                    OutlinedButton.icon(
                      onPressed: () => _openPairDeviceModal(context),
                      icon: const Icon(Icons.qr_code_2, size: 16),
                      label: const Text('Pair Device'),
                    ),
                    OutlinedButton.icon(
                      onPressed: () => showPairPayloadImportDialog(context, nodes),
                      icon: const Icon(Icons.qr_code_scanner, size: 16),
                      label: const Text('Import QR'),
                    ),
                  ],
                ),
                const SizedBox(height: 12),
                ...nodes.nodes.map((n) {
                  final active = n == nodes.activeNode;
                  return Padding(
                    padding: const EdgeInsets.only(bottom: 8),
                    child: InkWell(
                      onTap: () => nodes.selectNode(n),
                      borderRadius: BorderRadius.circular(10),
                      child: Container(
                        padding: const EdgeInsets.symmetric(horizontal: 12, vertical: 10),
                        decoration: BoxDecoration(
                          color: palette?.elevated,
                          borderRadius: BorderRadius.circular(10),
                          border: Border.all(
                            color: active ? primary : (palette?.border ?? Theme.of(context).dividerColor),
                          ),
                        ),
                        child: Row(
                          children: [
                            Icon(
                              Icons.circle,
                              size: 8,
                              color: active ? (palette?.healthy ?? Colors.green) : palette?.muted,
                            ),
                            const SizedBox(width: 10),
                            Expanded(
                              child: Column(
                                crossAxisAlignment: CrossAxisAlignment.start,
                                children: [
                                  Text(n.name, style: const TextStyle(fontWeight: FontWeight.w600, fontSize: 13.5)),
                                  Text(n.baseUrl, style: TextStyle(fontSize: 11.5, color: palette?.muted)),
                                ],
                              ),
                            ),
                            if (active) StatusPill.fromStatus('online'),
                            if (nodes.nodes.length > 1)
                              IconButton(
                                visualDensity: VisualDensity.compact,
                                icon: const Icon(Icons.delete_outline, size: 18),
                                onPressed: () => nodes.removeNode(n),
                              ),
                          ],
                        ),
                      ),
                    ),
                  );
                }),
              ],
            ),
          ),
        ),
        const SizedBox(height: 16),
        Card(
          child: Padding(
            padding: const EdgeInsets.all(20),
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Row(
                  children: [
                    Expanded(
                      child: Text(
                        'Paired Mobile & Remote Devices',
                        style: Theme.of(context).textTheme.titleMedium?.copyWith(fontWeight: FontWeight.w600),
                      ),
                    ),
                    IconButton(
                      tooltip: 'Refresh paired devices',
                      visualDensity: VisualDensity.compact,
                      onPressed: nodes.refreshDevices,
                      icon: const Icon(Icons.refresh, size: 18),
                    ),
                  ],
                ),
                const SizedBox(height: 8),
                if (nodes.devices.isEmpty)
                  Text(
                    'No remote devices paired yet. Click "Pair Device" above to display a QR code.',
                    style: TextStyle(fontSize: 12.5, color: palette?.muted),
                  )
                else
                  ...nodes.devices.map((dev) {
                    return Padding(
                      padding: const EdgeInsets.only(bottom: 8),
                      child: Container(
                        padding: const EdgeInsets.symmetric(horizontal: 12, vertical: 10),
                        decoration: BoxDecoration(
                          color: palette?.elevated,
                          borderRadius: BorderRadius.circular(10),
                          border: Border.all(color: palette?.border ?? Theme.of(context).dividerColor),
                        ),
                        child: Row(
                          children: [
                            Icon(
                              dev.platform == 'ios' || dev.platform == 'android'
                                  ? Icons.smartphone
                                  : Icons.devices,
                              size: 18,
                              color: primary,
                            ),
                            const SizedBox(width: 10),
                            Expanded(
                              child: Column(
                                crossAxisAlignment: CrossAxisAlignment.start,
                                children: [
                                  Text(dev.name, style: const TextStyle(fontWeight: FontWeight.w600, fontSize: 13)),
                                  Text(
                                    '${dev.scope}${dev.platform.isNotEmpty ? ' • ${dev.platform}' : ''} • ${dev.id}',
                                    style: TextStyle(fontSize: 11.5, color: palette?.muted),
                                  ),
                                ],
                              ),
                            ),
                            TextButton.icon(
                              onPressed: () => _confirmRevokeDevice(context, dev),
                              icon: Icon(Icons.block, size: 16, color: Theme.of(context).colorScheme.error),
                              label: Text(
                                'Revoke',
                                style: TextStyle(color: Theme.of(context).colorScheme.error),
                              ),
                            ),
                          ],
                        ),
                      ),
                    );
                  }),
                const Divider(height: 22),
                Row(
                  children: [
                    Expanded(
                      child: Row(
                        children: [
                          const Flexible(
                            child: Text(
                              'Low-Bandwidth Polling Mode',
                              style: TextStyle(fontSize: 13.5, fontWeight: FontWeight.w600),
                              overflow: TextOverflow.ellipsis,
                            ),
                          ),
                          const SizedBox(width: 6),
                          Tooltip(
                            message: 'Pauses live WebSocket event stream and polls every 30s (ideal for cellular connections).',
                            child: Icon(Icons.info_outline, size: 15, color: palette?.muted),
                          ),
                        ],
                      ),
                    ),
                    Switch(
                      value: nodes.lowBandwidthMode,
                      onChanged: nodes.setLowBandwidthMode,
                    ),
                  ],
                ),
                const Divider(height: 16),
                ListTile(
                  contentPadding: EdgeInsets.zero,
                  leading: const Icon(Icons.extension_outlined),
                  title: const Text('External Plugins & Webhooks (Tier 3)', style: TextStyle(fontSize: 13.5, fontWeight: FontWeight.w600)),
                  subtitle: Text(
                    'Manage out-of-process JSON-RPC plugins and EventBus webhooks.',
                    style: TextStyle(fontSize: 12, color: palette?.muted),
                  ),
                  trailing: OutlinedButton(
                    onPressed: () => _openPluginsModal(context),
                    child: const Text('Manage'),
                  ),
                ),
              ],
            ),
          ),
        ),
        const SizedBox(height: 16),
        Card(
          child: Padding(
            padding: const EdgeInsets.all(20),
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Text(
                  'Node Storage Paths',
                  style: Theme.of(context).textTheme.titleMedium?.copyWith(fontWeight: FontWeight.w600),
                ),
                const SizedBox(height: 12),
                _PathRow(label: 'Config', path: nodes.status?.configDir ?? '-', palette: palette),
                const SizedBox(height: 8),
                _PathRow(label: 'State', path: nodes.status?.stateDir ?? '-', palette: palette),
                const SizedBox(height: 8),
                _PathRow(label: 'Data Root', path: nodes.status?.dataRoot ?? '-', palette: palette),
              ],
            ),
          ),
        ),
      ],
    );

    return SingleChildScrollView(
      padding: responsivePagePadding(context),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          const SectionHeader(
            title: 'Settings',
            subtitle: 'Customize visual tokens, manage nodes, and inspect storage roots',
          ),
          const SizedBox(height: 18),
          LayoutBuilder(
            builder: (context, constraints) {
              if (constraints.maxWidth >= 820) {
                return Row(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    Expanded(flex: 6, child: appearanceCard),
                    const SizedBox(width: 16),
                    Expanded(flex: 5, child: nodesAndPathsCard),
                  ],
                );
              }
              return Column(
                children: [
                  appearanceCard,
                  const SizedBox(height: 16),
                  nodesAndPathsCard,
                ],
              );
            },
          ),
        ],
      ),
    );
  }

  Future<void> _openPluginsModal(BuildContext context) async {
    final nameCtrl = TextEditingController();
    final targetCtrl = TextEditingController();
    final eventsCtrl = TextEditingController(text: 'deploy.progress,backup.failed');
    final secretCtrl = TextEditingController();
    String kind = 'webhook';
    List<ExternalPlugin> plugins = const [];
    bool loading = true;
    String? err;

    Future<void> load(StateSetter setModalState) async {
      try {
        final list = await nodes.client.listPlugins();
        setModalState(() {
          plugins = list;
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
          if (loading && plugins.isEmpty && err == null) {
            load(setModalState);
          }
          return AlertDialog(
            title: const Text('Tier 3 Plugins & EventBus Webhooks'),
            content: ResponsiveDialogBody(
              maxWidth: 520,
              child: SingleChildScrollView(
                child: Column(
                  mainAxisSize: MainAxisSize.min,
                  crossAxisAlignment: CrossAxisAlignment.stretch,
                  children: [
                    Row(
                      children: [
                        Expanded(
                          flex: 2,
                          child: TextField(
                            controller: nameCtrl,
                            decoration: const InputDecoration(labelText: 'Plugin Name', isDense: true),
                          ),
                        ),
                        const SizedBox(width: 8),
                        Expanded(
                          child: DropdownButtonFormField<String>(
                            initialValue: kind,
                            decoration: const InputDecoration(labelText: 'Kind', isDense: true),
                            items: const [
                              DropdownMenuItem(value: 'webhook', child: Text('Webhook')),
                              DropdownMenuItem(value: 'process', child: Text('JSON-RPC')),
                            ],
                            onChanged: (v) {
                              if (v != null) setModalState(() => kind = v);
                            },
                          ),
                        ),
                      ],
                    ),
                    const SizedBox(height: 8),
                    TextField(
                      controller: targetCtrl,
                      decoration: InputDecoration(
                        labelText: kind == 'webhook' ? 'Webhook URL' : 'Plugin Binary Path',
                        hintText: kind == 'webhook'
                            ? 'https://hooks.example.com/homeops'
                            : '/usr/local/bin/homeops-plugin',
                        isDense: true,
                      ),
                    ),
                    const SizedBox(height: 8),
                    TextField(
                      controller: eventsCtrl,
                      decoration: const InputDecoration(
                        labelText: 'Subscribed EventBus Topics (comma-separated)',
                        isDense: true,
                      ),
                    ),
                    if (kind == 'webhook') ...[
                      const SizedBox(height: 8),
                      TextField(
                        controller: secretCtrl,
                        obscureText: true,
                        decoration: const InputDecoration(
                          labelText: 'HMAC Signing Secret (optional)',
                          isDense: true,
                        ),
                      ),
                    ],
                    const SizedBox(height: 10),
                    Align(
                      alignment: Alignment.centerRight,
                      child: FilledButton.tonalIcon(
                        onPressed: () async {
                          if (nameCtrl.text.trim().isEmpty || targetCtrl.text.trim().isEmpty) return;
                          final evs = eventsCtrl.text
                              .split(',')
                              .map((e) => e.trim())
                              .where((e) => e.isNotEmpty)
                              .toList();
                          try {
                            await nodes.client.registerPlugin(
                              name: nameCtrl.text.trim(),
                              kind: kind,
                              url: kind == 'webhook' ? targetCtrl.text.trim() : '',
                              command: kind == 'process' ? targetCtrl.text.trim() : '',
                              events: evs,
                              secret: secretCtrl.text,
                            );
                            nameCtrl.clear();
                            targetCtrl.clear();
                            secretCtrl.clear();
                            await load(setModalState);
                          } catch (e) {
                            setModalState(() => err = e.toString());
                          }
                        },
                        icon: const Icon(Icons.add, size: 16),
                        label: const Text('Register'),
                      ),
                    ),
                    if (err != null) ...[
                      const SizedBox(height: 8),
                      CopyableErrorBanner(message: err!),
                    ],
                    const Divider(height: 20),
                    if (loading)
                      const Center(child: CircularProgressIndicator())
                    else if (plugins.isEmpty)
                      const Text('No Tier 3 plugins or webhooks registered.', style: TextStyle(fontSize: 12.5))
                    else
                      for (final pl in plugins)
                        ListTile(
                          dense: true,
                          contentPadding: EdgeInsets.zero,
                          title: Text('${pl.name} (${pl.kind})'),
                          subtitle: Text(
                            pl.kind == 'webhook' ? pl.url : pl.command,
                            maxLines: 1,
                            overflow: TextOverflow.ellipsis,
                          ),
                          trailing: Row(
                            mainAxisSize: MainAxisSize.min,
                            children: [
                              if (pl.lastStatus.isNotEmpty)
                                Padding(
                                  padding: const EdgeInsets.only(right: 6),
                                  child: StatusPill.fromStatus(pl.lastStatus),
                                ),
                              IconButton(
                                tooltip: 'Ping health',
                                icon: const Icon(Icons.network_ping, size: 18),
                                onPressed: () async {
                                  try {
                                    await nodes.client.pingPlugin(pl.id);
                                  } catch (e) {
                                    setModalState(() => err = e.toString());
                                  }
                                  await load(setModalState);
                                },
                              ),
                              IconButton(
                                tooltip: 'Delete',
                                icon: const Icon(Icons.delete_outline, size: 18),
                                onPressed: () async {
                                  await nodes.client.deletePlugin(pl.id);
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
}

class _PathRow extends StatelessWidget {
  const _PathRow({
    required this.label,
    required this.path,
    required this.palette,
  });

  final String label;
  final String path;
  final HomeopsPalette? palette;

  @override
  Widget build(BuildContext context) {
    return ElevatedPanel(
      padding: const EdgeInsets.symmetric(horizontal: 12, vertical: 9),
      borderRadius: 8,
      child: Row(
        children: [
          SizedBox(
            width: 78,
            child: Text(label, style: TextStyle(fontSize: 12, color: palette?.muted, fontWeight: FontWeight.w600)),
          ),
          Expanded(
            child: SelectableText(
              path.isEmpty ? '-' : path,
              style: TextStyle(
                fontFamily: palette?.monoFont ?? 'monospace',
                fontFamilyFallback: const ['JetBrains Mono', 'Cascadia Code', 'Consolas', 'monospace'],
                fontSize: 12,
              ),
            ),
          ),
          if (path.isNotEmpty)
            IconButton(
              tooltip: 'Copy $label path',
              visualDensity: VisualDensity.compact,
              icon: const Icon(Icons.copy, size: 15),
              onPressed: () => copyToClipboard(
                context,
                path,
                message: '$label path copied',
              ),
            ),
        ],
      ),
    );
  }
}
