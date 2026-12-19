import 'package:material_ui/material_ui.dart';

import '../../core/nodes/node_manager.dart';
import '../../theme/theme_tokens.dart';
import '../../widgets/ui_kit.dart';

/// Full-page form for adding and initializing a Restic backup target
/// (Local Disk, S3 / MinIO / Cloudflare R2, Backblaze B2, or SFTP).
class AddBackupTargetScreen extends StatefulWidget {
  const AddBackupTargetScreen({
    super.key,
    required this.nodes,
  });

  final NodeManager nodes;

  @override
  State<AddBackupTargetScreen> createState() => _AddBackupTargetScreenState();
}

class _AddBackupTargetScreenState extends State<AddBackupTargetScreen> {
  final _nameCtrl = TextEditingController();
  final _pathCtrl = TextEditingController();
  final _bucketCtrl = TextEditingController();
  final _endpointCtrl = TextEditingController();
  final _hostCtrl = TextEditingController();
  final _userCtrl = TextEditingController();
  final _passCtrl = TextEditingController();
  final _akCtrl = TextEditingController();
  final _skCtrl = TextEditingController();

  String _kind = 'local-disk';
  int _intervalHours = 24;
  bool _saving = false;

  @override
  void dispose() {
    _nameCtrl.dispose();
    _pathCtrl.dispose();
    _bucketCtrl.dispose();
    _endpointCtrl.dispose();
    _hostCtrl.dispose();
    _userCtrl.dispose();
    _passCtrl.dispose();
    _akCtrl.dispose();
    _skCtrl.dispose();
    super.dispose();
  }

  Future<void> _save() async {
    final name = _nameCtrl.text.trim();
    if (name.isEmpty) {
      ScaffoldMessenger.of(context).showSnackBar(
        const SnackBar(content: Text('Please enter a target name')),
      );
      return;
    }
    if (_saving) return;
    setState(() => _saving = true);
    try {
      await widget.nodes.client.saveBackupTarget(
        name: name,
        kind: _kind,
        path: _pathCtrl.text.trim(),
        bucket: _bucketCtrl.text.trim(),
        endpoint: _endpointCtrl.text.trim(),
        host: _hostCtrl.text.trim(),
        user: _userCtrl.text.trim(),
        intervalHours: _intervalHours,
        resticPassword: _passCtrl.text,
        accessKeyId: _akCtrl.text.trim(),
        secretAccessKey: _skCtrl.text.trim(),
      );
      await widget.nodes.refreshBackupTargets();
      if (!mounted) return;
      ScaffoldMessenger.of(context).showSnackBar(
        SnackBar(content: Text('Added backup target "$name"')),
      );
      Navigator.of(context).pop(true);
    } catch (e) {
      if (mounted) {
        setState(() => _saving = false);
        showErrorSnackBar(context, 'Failed to add target', e);
      }
    }
  }

  @override
  Widget build(BuildContext context) {
    final palette = Theme.of(context).extension<HomeopsPalette>();
    const kinds = <({String id, String label, IconData icon})>[
      (id: 'local-disk', label: 'Local Disk / NAS', icon: Icons.storage_outlined),
      (id: 's3', label: 'S3 / MinIO / R2', icon: Icons.cloud_outlined),
      (id: 'b2', label: 'Backblaze B2', icon: Icons.cloud_queue_outlined),
      (id: 'sftp', label: 'SFTP Server', icon: Icons.dns_outlined),
    ];

    return Scaffold(
      appBar: AppBar(
        title: const Text('Add Restic Backup Target'),
      ),
      body: SingleChildScrollView(
        padding: const EdgeInsets.all(20),
        child: Center(
          child: ConstrainedBox(
            constraints: const BoxConstraints(maxWidth: 760),
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.stretch,
              children: [
                SectionCard(
                  title: '1. Choose Storage Provider',
                  subtitle: 'Pick where Restic should store encrypted, deduplicated app snapshots.',
                  child: Wrap(
                    spacing: 8,
                    runSpacing: 8,
                    children: [
                      for (final k in kinds)
                        ChoiceChip(
                          avatar: Icon(k.icon, size: 16),
                          label: Text(k.label),
                          selected: _kind == k.id,
                          onSelected: (_) => setState(() => _kind = k.id),
                        ),
                    ],
                  ),
                ),
                const SizedBox(height: 14),
                SectionCard(
                  title: '2. Target Configuration & Schedule',
                  subtitle: 'Credentials are stored encrypted in the HomeOps vault.',
                  child: Column(
                    crossAxisAlignment: CrossAxisAlignment.stretch,
                    children: [
                      TextField(
                        controller: _nameCtrl,
                        decoration: const InputDecoration(
                          labelText: 'Target Name (e.g. NAS Local or Cloudflare R2)',
                          isDense: true,
                        ),
                      ),
                      const SizedBox(height: 12),
                      if (_kind == 's3' || _kind == 'b2') ...[
                        TextField(
                          controller: _bucketCtrl,
                          decoration: const InputDecoration(
                            labelText: 'Bucket Name',
                            isDense: true,
                          ),
                        ),
                        const SizedBox(height: 12),
                      ],
                      if (_kind == 's3') ...[
                        TextField(
                          controller: _endpointCtrl,
                          decoration: const InputDecoration(
                            labelText: 'Endpoint (optional for AWS S3)',
                            hintText: 's3.us-west-2.amazonaws.com or minio.local:9000',
                            isDense: true,
                          ),
                        ),
                        const SizedBox(height: 12),
                      ],
                      if (_kind == 'sftp') ...[
                        Row(
                          children: [
                            Expanded(
                              child: TextField(
                                controller: _userCtrl,
                                decoration: const InputDecoration(labelText: 'SSH User', isDense: true),
                              ),
                            ),
                            const SizedBox(width: 12),
                            Expanded(
                              child: TextField(
                                controller: _hostCtrl,
                                decoration: const InputDecoration(labelText: 'SFTP Host', isDense: true),
                              ),
                            ),
                          ],
                        ),
                        const SizedBox(height: 12),
                      ],
                      TextField(
                        controller: _pathCtrl,
                        decoration: InputDecoration(
                          labelText: _kind == 'local-disk'
                              ? 'Backup Directory Path'
                              : 'Subpath / Prefix (optional)',
                          hintText: _kind == 'local-disk' ? '/mnt/backups/homeops' : 'homeops',
                          isDense: true,
                        ),
                      ),
                      if (_kind == 'local-disk' &&
                          (widget.nodes.status?.dataRoot ?? '').isNotEmpty) ...[
                        const SizedBox(height: 6),
                        Align(
                          alignment: Alignment.centerLeft,
                          child: ActionChip(
                            avatar: const Icon(Icons.folder_outlined, size: 15),
                            label: Text('Use ${widget.nodes.status!.dataRoot}/backups'),
                            onPressed: () {
                              final root = widget.nodes.status!.dataRoot.replaceAll(RegExp(r'[/\\]+$'), '');
                              final sep = widget.nodes.status?.os == 'windows' ? r'\' : '/';
                              _pathCtrl.text = '$root${sep}backups';
                            },
                          ),
                        ),
                      ],
                      const SizedBox(height: 12),
                      DropdownButtonFormField<int>(
                        initialValue: _intervalHours,
                        decoration: const InputDecoration(
                          labelText: 'Automatic Schedule',
                          isDense: true,
                        ),
                        items: const [
                          DropdownMenuItem(value: 0, child: Text('Manual only')),
                          DropdownMenuItem(value: 6, child: Text('Every 6 hours')),
                          DropdownMenuItem(value: 24, child: Text('Daily (24 hours)')),
                          DropdownMenuItem(value: 168, child: Text('Weekly (7 days)')),
                        ],
                        onChanged: (v) {
                          if (v != null) setState(() => _intervalHours = v);
                        },
                      ),
                      const SizedBox(height: 12),
                      TextField(
                        controller: _passCtrl,
                        obscureText: true,
                        decoration: const InputDecoration(
                          labelText: 'Restic Encryption Password',
                          isDense: true,
                        ),
                      ),
                      if (_kind == 's3' || _kind == 'b2') ...[
                        const SizedBox(height: 12),
                        TextField(
                          controller: _akCtrl,
                          decoration: InputDecoration(
                            labelText: _kind == 'b2' ? 'B2 Key ID' : 'Access Key ID',
                            isDense: true,
                          ),
                        ),
                        const SizedBox(height: 12),
                        TextField(
                          controller: _skCtrl,
                          obscureText: true,
                          decoration: InputDecoration(
                            labelText: _kind == 'b2' ? 'B2 Application Key' : 'Secret Access Key',
                            isDense: true,
                          ),
                        ),
                      ],
                      const SizedBox(height: 16),
                      Text(
                        'HomeOps will initialize the Restic repository if it does not exist yet. Requires the restic CLI on the host (Windows: winget install restic.restic • macOS: brew install restic • Linux: sudo apt install restic).',
                        style: TextStyle(fontSize: 12, color: palette?.muted),
                      ),
                      const SizedBox(height: 14),
                      Row(
                        mainAxisAlignment: MainAxisAlignment.end,
                        children: [
                          TextButton(
                            onPressed: _saving ? null : () => Navigator.of(context).pop(false),
                            child: const Text('Cancel'),
                          ),
                          const SizedBox(width: 8),
                          FilledButton.icon(
                            onPressed: _saving ? null : _save,
                            icon: _saving
                                ? const SizedBox(
                                    width: 14,
                                    height: 14,
                                    child: CircularProgressIndicator(strokeWidth: 2),
                                  )
                                : const Icon(Icons.save_outlined, size: 16),
                            label: const Text('Save & Init Repo'),
                          ),
                        ],
                      ),
                    ],
                  ),
                ),
              ],
            ),
          ),
        ),
      ),
    );
  }
}
