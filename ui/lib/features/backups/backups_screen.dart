import 'dart:async';

import 'package:material_ui/material_ui.dart';

import '../../core/models/models.dart';
import '../../core/nodes/node_manager.dart';
import '../../theme/theme_tokens.dart';
import '../../widgets/ui_kit.dart';
import 'add_backup_target_screen.dart';

class BackupsScreen extends StatefulWidget {
  const BackupsScreen({super.key, required this.nodes});

  final NodeManager nodes;

  @override
  State<BackupsScreen> createState() => _BackupsScreenState();
}

class _BackupsScreenState extends State<BackupsScreen> {
  String _selectedAppId = '';
  String _selectedTargetId = '';
  List<BackupSnapshot> _snapshots = const [];
  bool _loadingSnapshots = false;
  bool _busy = false;

  @override
  void initState() {
    super.initState();
    _syncSelections();
    unawaited(_loadSnapshots());
  }

  @override
  void didUpdateWidget(covariant BackupsScreen oldWidget) {
    super.didUpdateWidget(oldWidget);
    _syncSelections();
  }

  void _syncSelections() {
    if (_selectedAppId.isEmpty && widget.nodes.apps.isNotEmpty) {
      _selectedAppId = widget.nodes.apps.first.id;
    }
    if (_selectedTargetId.isEmpty && widget.nodes.backupTargets.isNotEmpty) {
      _selectedTargetId = widget.nodes.backupTargets.first.id;
    }
  }

  Future<void> _loadSnapshots() async {
    if (_selectedAppId.isEmpty || !widget.nodes.isAuthenticated) return;
    setState(() => _loadingSnapshots = true);
    try {
      final list = await widget.nodes.client.listAppSnapshots(
        _selectedAppId,
        targetId: _selectedTargetId.isEmpty ? null : _selectedTargetId,
      );
      if (mounted) setState(() => _snapshots = list);
    } catch (_) {
    } finally {
      if (mounted) setState(() => _loadingSnapshots = false);
    }
  }

  Future<void> _runSnapshot() async {
    if (_selectedAppId.isEmpty) return;
    setState(() => _busy = true);
    try {
      final snap = await widget.nodes.client.snapshotApp(
        _selectedAppId,
        targetId: _selectedTargetId.isEmpty ? null : _selectedTargetId,
      );
      await widget.nodes.refreshBackupTargets();
      await _loadSnapshots();
      if (mounted) {
        ScaffoldMessenger.of(context).showSnackBar(
          SnackBar(content: Text('Snapshot ${snap.id} saved for $_selectedAppId')),
        );
      }
    } catch (e) {
      if (mounted) showErrorSnackBar(context, 'Snapshot failed', e);
    } finally {
      if (mounted) setState(() => _busy = false);
    }
  }

  Future<void> _restoreSnapshot(BackupSnapshot snap) async {
    final destCtrl = TextEditingController();
    final confirmed = await showDialog<bool>(
      context: context,
      builder: (ctx) => AlertDialog(
        title: Text('Restore ${snap.appId} (${snap.id})?'),
        content: ResponsiveDialogBody(
          maxWidth: 440,
          child: Column(
            mainAxisSize: MainAxisSize.min,
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: [
              const Text(
                'Restores files from this snapshot. Leave destination blank to restore in-place and restart the app stack.',
              ),
              const SizedBox(height: 12),
              TextField(
                controller: destCtrl,
                decoration: const InputDecoration(
                  labelText: 'Custom Destination Path (optional)',
                  hintText: 'Leave blank for default app data directory',
                  isDense: true,
                ),
              ),
            ],
          ),
        ),
        actions: [
          TextButton(onPressed: () => Navigator.pop(ctx, false), child: const Text('Cancel')),
          FilledButton(onPressed: () => Navigator.pop(ctx, true), child: const Text('Restore')),
        ],
      ),
    );
    if (confirmed != true || !mounted) return;
    setState(() => _busy = true);
    try {
      await widget.nodes.client.restoreBackup(
        appId: snap.appId,
        snapshotId: snap.id,
        targetId: snap.targetId.isNotEmpty ? snap.targetId : _selectedTargetId,
        destPath: destCtrl.text.trim(),
      );
      await widget.nodes.refreshAll();
      if (mounted) {
        ScaffoldMessenger.of(context).showSnackBar(
          SnackBar(content: Text('Restored ${snap.appId} from ${snap.id}')),
        );
      }
    } catch (e) {
      if (mounted) showErrorSnackBar(context, 'Restore failed', e);
    } finally {
      if (mounted) setState(() => _busy = false);
    }
  }

  Future<void> _openAddTargetPage() async {
    final added = await Navigator.of(context).push<bool>(
      MaterialPageRoute(
        builder: (_) => AddBackupTargetScreen(nodes: widget.nodes),
      ),
    );
    if (added == true && mounted) {
      setState(_syncSelections);
    }
  }

  @override
  Widget build(BuildContext context) {
    final palette = Theme.of(context).extension<HomeopsPalette>();
    final targets = widget.nodes.backupTargets;
    final apps = widget.nodes.apps;

    final targetsCard = Card(
      child: Padding(
        padding: const EdgeInsets.all(20),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: [
            Row(
              children: [
                Expanded(
                  child: Text(
                    'Backup Targets (Restic)',
                    style: Theme.of(context).textTheme.titleMedium?.copyWith(fontWeight: FontWeight.w600),
                  ),
                ),
                FilledButton.icon(
                  onPressed: _openAddTargetPage,
                  icon: const Icon(Icons.add, size: 17),
                  label: const Text('Add Target'),
                ),
              ],
            ),
            const SizedBox(height: 12),
            if (targets.isEmpty)
              Text(
                'No backup targets configured yet. Add a local disk, S3, Backblaze B2, or SFTP repository.',
                style: TextStyle(fontSize: 13, color: palette?.muted),
              )
            else
              ...targets.map((t) {
                final loc = t.bucket.isNotEmpty
                    ? '${t.kind}://${t.bucket}${t.path.isNotEmpty ? '/${t.path}' : ''}'
                    : (t.path.isNotEmpty ? t.path : t.repository);
                final sched = t.intervalHours > 0 ? 'Every ${t.intervalHours}h' : 'Manual';
                return Padding(
                  padding: const EdgeInsets.only(bottom: 10),
                  child: Container(
                    padding: const EdgeInsets.all(12),
                    decoration: BoxDecoration(
                      color: palette?.elevated,
                      borderRadius: BorderRadius.circular(10),
                      border: Border.all(color: palette?.border ?? Theme.of(context).dividerColor),
                    ),
                    child: Row(
                      children: [
                        const Icon(Icons.storage_outlined, size: 20),
                        const SizedBox(width: 12),
                        Expanded(
                          child: Column(
                            crossAxisAlignment: CrossAxisAlignment.start,
                            children: [
                              Text(t.name, style: const TextStyle(fontWeight: FontWeight.w600, fontSize: 13.5)),
                              Text(
                                '$loc • $sched',
                                overflow: TextOverflow.ellipsis,
                                style: TextStyle(fontSize: 12, color: palette?.muted),
                              ),
                            ],
                          ),
                        ),
                        if (t.lastStatus.isNotEmpty)
                          Padding(
                            padding: const EdgeInsets.only(right: 8),
                            child: StatusPill.fromStatus(t.lastStatus == 'ok' ? 'healthy' : t.lastStatus),
                          ),
                        IconButton(
                          tooltip: 'Remove target',
                          icon: const Icon(Icons.delete_outline, size: 18),
                          onPressed: () => widget.nodes.deleteBackupTarget(t.id),
                        ),
                      ],
                    ),
                  ),
                );
              }),
          ],
        ),
      ),
    );

    final snapshotsCard = Card(
      child: Padding(
        padding: const EdgeInsets.all(20),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: [
            Wrap(
              spacing: 10,
              runSpacing: 10,
              alignment: WrapAlignment.spaceBetween,
              crossAxisAlignment: WrapCrossAlignment.center,
              children: [
                Text(
                  'Snapshots & Disaster Recovery',
                  style: Theme.of(context).textTheme.titleMedium?.copyWith(fontWeight: FontWeight.w600),
                ),
                Wrap(
                  spacing: 8,
                  runSpacing: 8,
                  children: [
                    if (apps.isNotEmpty)
                      SizedBox(
                        width: 190,
                        child: DropdownButtonFormField<String>(
                          key: ValueKey('bk-app-$_selectedAppId'),
                          initialValue: _selectedAppId,
                          isDense: true,
                          decoration: const InputDecoration(labelText: 'App', isDense: true),
                          items: apps
                              .map((a) => DropdownMenuItem(value: a.id, child: Text(a.name.isNotEmpty ? a.name : a.id)))
                              .toList(),
                          onChanged: (v) {
                            if (v != null) {
                              setState(() => _selectedAppId = v);
                              unawaited(_loadSnapshots());
                            }
                          },
                        ),
                      ),
                    FilledButton.tonalIcon(
                      onPressed: (_busy || _selectedAppId.isEmpty || targets.isEmpty) ? null : _runSnapshot,
                      icon: const Icon(Icons.backup_outlined, size: 17),
                      label: const Text('Snapshot Now'),
                    ),
                  ],
                ),
              ],
            ),
            const SizedBox(height: 14),
            if (_loadingSnapshots)
              const Padding(
                padding: EdgeInsets.symmetric(vertical: 18),
                child: Center(child: CircularProgressIndicator()),
              )
            else if (_snapshots.isEmpty)
              Text(
                apps.isEmpty
                    ? 'Deploy an app first to create backup snapshots.'
                    : 'No snapshots recorded yet for $_selectedAppId.',
                style: TextStyle(fontSize: 13, color: palette?.muted),
              )
            else
              ..._snapshots.map((snap) {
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
                        const Icon(Icons.history, size: 18),
                        const SizedBox(width: 10),
                        Expanded(
                          child: Column(
                            crossAxisAlignment: CrossAxisAlignment.start,
                            children: [
                              Text(
                                '${snap.appId} • ${snap.id}',
                                style: const TextStyle(fontWeight: FontWeight.w600, fontSize: 13),
                              ),
                              Text(
                                'Target: ${snap.targetId.isEmpty ? 'default' : snap.targetId} • ${snap.sizeBytes} bytes',
                                style: TextStyle(fontSize: 11.5, color: palette?.muted),
                              ),
                            ],
                          ),
                        ),
                        OutlinedButton.icon(
                          onPressed: _busy ? null : () => _restoreSnapshot(snap),
                          icon: const Icon(Icons.restore, size: 16),
                          label: const Text('Restore'),
                        ),
                      ],
                    ),
                  ),
                );
              }),
          ],
        ),
      ),
    );

    return RefreshIndicator(
      onRefresh: () async {
        await widget.nodes.refreshBackupTargets();
        await _loadSnapshots();
      },
      child: SingleChildScrollView(
        physics: const AlwaysScrollableScrollPhysics(),
        padding: responsivePagePadding(context),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: [
            const SectionHeader(
              title: 'Backups & Alerts',
              subtitle: 'Encrypted Restic snapshots with pre-backup DB hooks and 1-click restore',
            ),
            const SizedBox(height: 18),
            targetsCard,
            const SizedBox(height: 16),
            snapshotsCard,
          ],
        ),
      ),
    );
  }
}
