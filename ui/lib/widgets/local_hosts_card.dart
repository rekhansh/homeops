import 'package:material_ui/material_ui.dart';

import '../core/utils/setup_commands.dart';
import '../theme/theme_tokens.dart';
import 'ui_kit.dart';

/// Shared Local DNS / Hosts Entry & Local Domain HTTPS helper card used in both
/// App Detail (`lan_only`) and Access & Routing (`Local Domain HTTPS`).
class LocalHostsCard extends StatefulWidget {
  const LocalHostsCard({
    super.key,
    required this.hostname,
    required this.isWindows,
    this.appId,
    this.hostsStatus,
    this.hostsBusy = false,
    this.onMutate,
  });

  final String hostname;
  final bool isWindows;
  final String? appId;
  final Map<String, dynamic>? hostsStatus;
  final bool hostsBusy;
  final ValueChanged<String>? onMutate; // 'add' | 'remove'

  @override
  State<LocalHostsCard> createState() => _LocalHostsCardState();
}

class _LocalHostsCardState extends State<LocalHostsCard> {
  bool _showManual = false;

  @override
  Widget build(BuildContext context) {
    final palette = Theme.of(context).extension<HomeopsPalette>();
    final hostsPath = (widget.hostsStatus?['hostsPath']?.toString().isNotEmpty ?? false)
        ? widget.hostsStatus!['hostsPath'].toString()
        : PlatformSetupCommands.defaultHostsPath(isWindows: widget.isWindows);
    final exists = widget.hostsStatus?['exists'] == true;
    final mappedIp = widget.hostsStatus?['ip']?.toString() ?? '';
    final effectiveId = (widget.appId == null || widget.appId!.isEmpty) ? 'app' : widget.appId!;
    final line = PlatformSetupCommands.hostsLine(ip: '127.0.0.1', hostname: widget.hostname, appId: effectiveId);
    final addCmd = PlatformSetupCommands.hostsAddCommand(isWindows: widget.isWindows, hostsPath: hostsPath, line: line);
    final removeCmd = PlatformSetupCommands.hostsRemoveCommand(
      isWindows: widget.isWindows,
      hostsPath: hostsPath,
      hostname: widget.hostname,
      appId: effectiveId,
    );

    return ElevatedPanel(
      borderRadius: 8,
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Wrap(
            spacing: 8,
            runSpacing: 6,
            alignment: WrapAlignment.spaceBetween,
            crossAxisAlignment: WrapCrossAlignment.center,
            children: [
              const Text(
                'Local DNS / Hosts Entry',
                style: TextStyle(fontSize: 12.5, fontWeight: FontWeight.w700),
              ),
              if (widget.hostsStatus != null)
                StatusPill(
                  label: exists ? 'In hosts ($mappedIp)' : 'Not in hosts file',
                  kind: exists ? 'healthy' : 'warning',
                ),
            ],
          ),
          const SizedBox(height: 6),
          Row(
            children: [
              Expanded(
                child: SelectableText(
                  'Line: $line',
                  style: TextStyle(
                    fontSize: 11.5,
                    fontFamily: palette?.monoFont ?? 'monospace',
                    color: palette?.muted,
                  ),
                ),
              ),
              InlineIconButton(
                tooltip: 'Copy hosts line',
                icon: Icons.copy,
                size: 14,
                onPressed: () => copyToClipboard(context, line, message: 'Copied hosts line'),
              ),
            ],
          ),
          const SizedBox(height: 8),
          Wrap(
            spacing: 8,
            runSpacing: 6,
            crossAxisAlignment: WrapCrossAlignment.center,
            children: [
              if (widget.onMutate != null)
                exists
                    ? OutlinedButton.icon(
                        onPressed: widget.hostsBusy ? null : () => widget.onMutate!('remove'),
                        icon: const Icon(Icons.remove_circle_outline, size: 15),
                        label: const Text('Remove from Hosts'),
                      )
                    : FilledButton.tonalIcon(
                        onPressed: widget.hostsBusy ? null : () => widget.onMutate!('add'),
                        icon: const Icon(Icons.add_circle_outline, size: 15),
                        label: const Text('Add to Hosts'),
                      ),
              TextButton.icon(
                onPressed: () => setState(() => _showManual = !_showManual),
                icon: Icon(_showManual ? Icons.expand_less : Icons.terminal, size: 15),
                label: Text(_showManual ? 'Hide CLI' : 'Manual CLI'),
              ),
            ],
          ),
          if (_showManual) ...[
            const SizedBox(height: 8),
            Text(
              'Hosts file: $hostsPath (${widget.isWindows ? 'Run as Administrator' : 'Requires sudo/root'})',
              style: TextStyle(fontSize: 11.5, color: palette?.muted),
            ),
            const SizedBox(height: 6),
            Wrap(
              spacing: 8,
              runSpacing: 6,
              children: [
                OutlinedButton.icon(
                  onPressed: () => copyToClipboard(
                    context,
                    addCmd,
                    message: 'Copied Add command (run in ${widget.isWindows ? 'Admin PowerShell' : 'sudo terminal'})',
                  ),
                  icon: const Icon(Icons.copy, size: 14),
                  label: const Text('Copy Add Command'),
                ),
                OutlinedButton.icon(
                  onPressed: () => copyToClipboard(
                    context,
                    removeCmd,
                    message: 'Copied Remove command (run in ${widget.isWindows ? 'Admin PowerShell' : 'sudo terminal'})',
                  ),
                  icon: const Icon(Icons.copy, size: 14),
                  label: const Text('Copy Remove Command'),
                ),
              ],
            ),
          ],
        ],
      ),
    );
  }
}
