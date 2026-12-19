import 'package:material_ui/material_ui.dart';
import 'package:flutter/services.dart';

import '../../core/models/models.dart';
import '../../core/nodes/node_manager.dart';
import '../../widgets/ui_kit.dart';

/// Opens a dialog to expose a custom service running on a local PC port through HomeOps.
Future<AppRecord?> showExposeLocalPortDialog(
  BuildContext context,
  NodeManager nodes,
) {
  return showDialog<AppRecord>(
    context: context,
    builder: (ctx) => _ExposeLocalPortDialog(nodes: nodes),
  );
}

class _ExposeLocalPortDialog extends StatefulWidget {
  const _ExposeLocalPortDialog({required this.nodes});

  final NodeManager nodes;

  @override
  State<_ExposeLocalPortDialog> createState() => _ExposeLocalPortDialogState();
}

class _ExposeLocalPortDialogState extends State<_ExposeLocalPortDialog> {
  final _formKey = GlobalKey<FormState>();
  final _portCtrl = TextEditingController();
  final _nameCtrl = TextEditingController();
  final _idCtrl = TextEditingController();
  final _subdomainCtrl = TextEditingController();
  final _pathPrefixCtrl = TextEditingController();

  late String _accessMode;
  bool _idEdited = false;
  bool _submitting = false;

  static const _modes = [
    'lan_only',
    'wifi_lan',
    'tailscale_private',
    'public',
    'no_domain',
  ];

  @override
  void initState() {
    super.initState();
    final def = widget.nodes.status?.routing.defaultAccessMode ?? '';
    _accessMode = _modes.contains(def) ? def : 'lan_only';
  }

  @override
  void dispose() {
    _portCtrl.dispose();
    _nameCtrl.dispose();
    _idCtrl.dispose();
    _subdomainCtrl.dispose();
    _pathPrefixCtrl.dispose();
    super.dispose();
  }

  String _slugify(String raw) {
    final lower = raw.trim().toLowerCase();
    final buf = StringBuffer();
    var lastDash = false;
    for (final code in lower.codeUnits) {
      final isAlphaNum =
          (code >= 97 && code <= 122) || (code >= 48 && code <= 57);
      if (isAlphaNum) {
        buf.writeCharCode(code);
        lastDash = false;
      } else if (!lastDash && buf.isNotEmpty) {
        buf.write('-');
        lastDash = true;
      }
    }
    return buf.toString().replaceAll(RegExp(r'^-+|-+$'), '');
  }

  void _syncAutoId() {
    if (_idEdited) return;
    final fromName = _slugify(_nameCtrl.text);
    if (fromName.isNotEmpty) {
      _idCtrl.text = fromName;
    } else if (_portCtrl.text.trim().isNotEmpty) {
      _idCtrl.text = 'port-${_portCtrl.text.trim()}';
    } else {
      _idCtrl.text = '';
    }
  }

  Future<void> _submit() async {
    if (!(_formKey.currentState?.validate() ?? false)) return;
    final port = int.parse(_portCtrl.text.trim());
    final name = _nameCtrl.text.trim();
    final appId = _idCtrl.text.trim();
    final displayName = name.isNotEmpty
        ? name
        : (appId.isNotEmpty ? appId : 'Port $port');

    if (_accessMode == 'public') {
      final confirmed = await confirmPublicExposureDialog(context, displayName);
      if (!confirmed || !mounted) return;
    }

    setState(() => _submitting = true);
    try {
      final created = await widget.nodes.client.deployApp(
        sourceType: 'host_port',
        hostPort: port,
        name: displayName,
        appId: appId.isNotEmpty ? appId : null,
        accessMode: _accessMode,
        subdomain: _subdomainCtrl.text.trim(),
        pathPrefix: _pathPrefixCtrl.text.trim(),
      );
      await widget.nodes.refreshAll();
      if (!mounted) return;
      Navigator.of(context).pop(created);
      ScaffoldMessenger.of(context).showSnackBar(
        SnackBar(
          content: Text(
            created.url.isNotEmpty
                ? 'Exposed port $port at ${created.url}'
                : 'Exposed local port $port as ${created.id}',
          ),
        ),
      );
    } catch (e) {
      if (!mounted) return;
      setState(() => _submitting = false);
      showErrorSnackBar(context, 'Failed to expose local port', e);
    }
  }

  @override
  Widget build(BuildContext context) {
    return AlertDialog(
      title: const Row(
        children: [
          Icon(Icons.lan_outlined, size: 22),
          SizedBox(width: 10),
          Text('Expose Local Port'),
        ],
      ),
      content: SizedBox(
        width: 480,
        child: Form(
          key: _formKey,
          child: SingleChildScrollView(
            child: Column(
              mainAxisSize: MainAxisSize.min,
              crossAxisAlignment: CrossAxisAlignment.stretch,
              children: [
                Text(
                  'Route a custom app or dev server already running on a port on this PC through HomeOps (Wi-Fi LAN, Tailscale, Caddy HTTPS, or Public DNS).',
                  style: Theme.of(context).textTheme.bodySmall,
                ),
                const SizedBox(height: 16),
                Row(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    SizedBox(
                      width: 150,
                      child: TextFormField(
                        controller: _portCtrl,
                        autofocus: true,
                        keyboardType: TextInputType.number,
                        inputFormatters: [
                          FilteringTextInputFormatter.digitsOnly,
                        ],
                        decoration: const InputDecoration(
                          labelText: 'Local Port *',
                          hintText: '3000',
                        ),
                        onChanged: (_) => _syncAutoId(),
                        validator: (v) {
                          final p = int.tryParse((v ?? '').trim());
                          if (p == null || p < 1 || p > 65535) {
                            return '1 – 65535';
                          }
                          return null;
                        },
                      ),
                    ),
                    const SizedBox(width: 12),
                    Expanded(
                      child: TextFormField(
                        controller: _nameCtrl,
                        decoration: const InputDecoration(
                          labelText: 'App Name',
                          hintText: 'My Custom App',
                        ),
                        onChanged: (_) => _syncAutoId(),
                      ),
                    ),
                  ],
                ),
                const SizedBox(height: 12),
                TextFormField(
                  controller: _idCtrl,
                  decoration: const InputDecoration(
                    labelText: 'App ID (slug)',
                    hintText: 'my-custom-app',
                  ),
                  onChanged: (_) => _idEdited = true,
                ),
                const SizedBox(height: 12),
                DropdownButtonFormField<String>(
                  initialValue: _accessMode,
                  decoration: const InputDecoration(labelText: 'Access Mode'),
                  items: _modes
                      .map((m) {
                        final (label, icon) = accessModeMeta(m);
                        return DropdownMenuItem(
                          value: m,
                          child: Row(
                            children: [
                              Icon(icon, size: 16),
                              const SizedBox(width: 8),
                              Text(label),
                            ],
                          ),
                        );
                      })
                      .toList(),
                  onChanged: _submitting
                      ? null
                      : (v) {
                          if (v != null) setState(() => _accessMode = v);
                        },
                ),
                if (_accessMode != 'no_domain' && _accessMode != 'wifi_lan') ...[
                  const SizedBox(height: 12),
                  Row(
                    children: [
                      Expanded(
                        child: TextFormField(
                          controller: _subdomainCtrl,
                          decoration: const InputDecoration(
                            labelText: 'Subdomain (optional)',
                            hintText: 'defaults to App ID',
                          ),
                        ),
                      ),
                      const SizedBox(width: 12),
                      Expanded(
                        child: TextFormField(
                          controller: _pathPrefixCtrl,
                          decoration: const InputDecoration(
                            labelText: 'Path Prefix (optional)',
                            hintText: '/myapp',
                          ),
                        ),
                      ),
                    ],
                  ),
                ],
              ],
            ),
          ),
        ),
      ),
      actions: [
        TextButton(
          onPressed: _submitting ? null : () => Navigator.of(context).pop(),
          child: const Text('Cancel'),
        ),
        FilledButton.icon(
          onPressed: _submitting ? null : _submit,
          icon: _submitting
              ? const SizedBox(
                  width: 16,
                  height: 16,
                  child: CircularProgressIndicator(strokeWidth: 2),
                )
              : const Icon(Icons.public_outlined, size: 18),
          label: const Text('Expose Port'),
        ),
      ],
    );
  }
}
