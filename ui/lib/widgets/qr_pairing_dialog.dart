import 'dart:async';

import 'package:material_ui/material_ui.dart';
import 'package:flutter/services.dart';

import '../core/models/models.dart';
import '../core/nodes/node_manager.dart';
import '../core/utils/pairing_payload.dart';
import '../theme/theme_tokens.dart';
import 'qr_code_widget.dart';
import 'ui_kit.dart';

/// Displays a live 2-minute scannable QR code and copyable pairing link for mobile/remote devices.
Future<void> showPairDeviceDialog(BuildContext context, NodeManager nodes) async {
  await showDialog<void>(
    context: context,
    builder: (ctx) => _PairDeviceDialog(nodes: nodes),
  );
}

class _PairDeviceDialog extends StatefulWidget {
  const _PairDeviceDialog({required this.nodes});
  final NodeManager nodes;

  @override
  State<_PairDeviceDialog> createState() => _PairDeviceDialogState();
}

class _PairDeviceDialogState extends State<_PairDeviceDialog> {
  PairingTicket? _ticket;
  String _preferredUrl = '';
  String _wifiUrl = '';
  String? _error;
  bool _loading = true;
  int _remainingSec = 0;
  Timer? _countdown;

  @override
  void initState() {
    super.initState();
    unawaited(_generateTicket());
  }

  @override
  void dispose() {
    _countdown?.cancel();
    super.dispose();
  }

  Future<void> _generateTicket() async {
    _countdown?.cancel();
    setState(() {
      _loading = true;
      _error = null;
    });
    try {
      final remoteFut = widget.nodes.client.getRemoteAccessStatus().catchError((_) => <String, dynamic>{});
      final wifiFut = widget.nodes.client.getWifiStatus().catchError((_) => <String, dynamic>{});
      final netResults = await Future.wait([remoteFut, wifiFut]);
      final remote = netResults[0];
      final wifi = netResults[1];

      final remoteUrl = (remote['daemonReachable'] == true && (remote['daemonUrl']?.toString().isNotEmpty ?? false))
          ? remote['daemonUrl'].toString()
          : '';
      final wifiUrl = (wifi['daemonWifiUrl']?.toString().isNotEmpty ?? false)
          ? wifi['daemonWifiUrl'].toString()
          : '';
      final preferredUrl = remoteUrl.isNotEmpty
          ? remoteUrl
          : (wifiUrl.isNotEmpty ? wifiUrl : widget.nodes.activeNode.baseUrl);

      final ticket = await widget.nodes.client.createPairingTicket(baseUrl: preferredUrl);
      if (!mounted) return;
      setState(() {
        _ticket = ticket;
        _preferredUrl = preferredUrl;
        _wifiUrl = remoteUrl.isNotEmpty ? wifiUrl : '';
        _remainingSec = ticket.expiresInSec;
        _loading = false;
      });
      _countdown = Timer.periodic(const Duration(seconds: 1), (t) {
        if (!mounted) {
          t.cancel();
          return;
        }
        if (_remainingSec <= 1) {
          t.cancel();
          setState(() => _remainingSec = 0);
        } else {
          setState(() => _remainingSec--);
        }
      });
    } catch (e) {
      if (!mounted) return;
      setState(() {
        _error = e.toString();
        _loading = false;
      });
    }
  }

  String _qrString(PairingTicket ticket) {
    if (ticket.qrPayload.isNotEmpty) return ticket.qrPayload;
    return PairingPayload.encodeUri(
      baseUrl: _preferredUrl.isNotEmpty ? _preferredUrl : widget.nodes.activeNode.baseUrl,
      token: ticket.pairingToken,
      nodeName: widget.nodes.status?.nodeName ?? widget.nodes.activeNode.name,
    );
  }

  @override
  Widget build(BuildContext context) {
    final palette = Theme.of(context).extension<HomeopsPalette>();
    final ticket = _ticket;
    final qrData = ticket == null ? '' : _qrString(ticket);
    final expired = ticket != null && _remainingSec <= 0;

    return AlertDialog(
      title: const Row(
        children: [
          Icon(Icons.qr_code_2, size: 22),
          SizedBox(width: 8),
          Expanded(child: Text('Pair Mobile or Remote Device')),
        ],
      ),
      content: ResponsiveDialogBody(
        maxWidth: 440,
        child: _loading
            ? const Padding(
                padding: EdgeInsets.symmetric(vertical: 28),
                child: Center(child: CircularProgressIndicator()),
              )
            : _error != null
                ? CopyableErrorBanner(message: 'Failed to generate pairing token: $_error')
                : Column(
                    mainAxisSize: MainAxisSize.min,
                    crossAxisAlignment: CrossAxisAlignment.center,
                    children: [
                      Text(
                        'Scan this QR code from HomeOps Mobile over Tailscale or LAN, or copy the pairing link.',
                        textAlign: TextAlign.center,
                        style: TextStyle(fontSize: 12.5, color: palette?.muted),
                      ),
                      const SizedBox(height: 14),
                      Stack(
                        alignment: Alignment.center,
                        children: [
                          Opacity(
                            opacity: expired ? 0.22 : 1.0,
                            child: QrCodeWidget(data: qrData, size: 196),
                          ),
                          if (expired)
                            Container(
                              padding: const EdgeInsets.symmetric(horizontal: 14, vertical: 8),
                              decoration: BoxDecoration(
                                color: Theme.of(context).colorScheme.surface,
                                borderRadius: BorderRadius.circular(10),
                                border: Border.all(color: palette?.warning ?? Colors.amber),
                              ),
                              child: const Text(
                                'Code Expired',
                                style: TextStyle(fontWeight: FontWeight.w700),
                              ),
                            ),
                        ],
                      ),
                      const SizedBox(height: 10),
                      StatusPill(
                        label: expired ? 'Expired' : 'Expires in ${_remainingSec}s',
                        kind: expired ? 'warning' : 'healthy',
                      ),
                      const SizedBox(height: 12),
                      Container(
                        width: double.infinity,
                        padding: const EdgeInsets.all(10),
                        decoration: BoxDecoration(
                          color: palette?.elevated ?? Theme.of(context).colorScheme.secondary,
                          borderRadius: BorderRadius.circular(8),
                          border: Border.all(color: palette?.border ?? Theme.of(context).dividerColor),
                        ),
                        child: Column(
                          crossAxisAlignment: CrossAxisAlignment.start,
                          children: [
                            Text(
                              'Node URL: ${_preferredUrl.isNotEmpty ? _preferredUrl : widget.nodes.activeNode.baseUrl}',
                              style: TextStyle(fontSize: 11.5, color: palette?.muted),
                            ),
                            if (_wifiUrl.isNotEmpty) ...[
                              const SizedBox(height: 2),
                              Text(
                                'Wi-Fi URL: $_wifiUrl',
                                style: TextStyle(fontSize: 11, color: palette?.muted),
                              ),
                            ],
                            const SizedBox(height: 4),
                            SelectableText(
                              ticket!.pairingToken,
                              style: TextStyle(
                                fontFamily: palette?.monoFont ?? 'Roboto Mono',
                                fontSize: 12,
                              ),
                            ),
                          ],
                        ),
                      ),
                    ],
                  ),
      ),
      actions: [
        if (ticket != null)
          OutlinedButton.icon(
            onPressed: _generateTicket,
            icon: const Icon(Icons.refresh, size: 16),
            label: const Text('Regenerate'),
          ),
        if (ticket != null && !expired)
          OutlinedButton.icon(
            onPressed: () => copyToClipboard(ctxOrSelf(context), qrData, message: 'Pairing link copied'),
            icon: const Icon(Icons.link, size: 16),
            label: const Text('Copy Link'),
          ),
        if (ticket != null && !expired)
          OutlinedButton.icon(
            onPressed: () => copyToClipboard(ctxOrSelf(context), ticket.pairingToken, message: 'Token copied'),
            icon: const Icon(Icons.copy, size: 16),
            label: const Text('Copy Token'),
          ),
        FilledButton(onPressed: () => Navigator.pop(context), child: const Text('Done')),
      ],
    );
  }

  BuildContext ctxOrSelf(BuildContext context) => context;
}

/// Prompts the user to paste or import a scanned `homeops://pair?...` QR payload.
Future<bool> showPairPayloadImportDialog(
  BuildContext context,
  NodeManager nodes, {
  String? fallbackUrl,
}) async {
  final payloadCtrl = TextEditingController();
  final deviceCtrl = TextEditingController();
  String? error;
  bool busy = false;
  bool paired = false;

  await showDialog<void>(
    context: context,
    builder: (ctx) => StatefulBuilder(
      builder: (ctx, setModalState) {
        final parsed = PairingPayload.parse(payloadCtrl.text);
        return AlertDialog(
          title: const Row(
            children: [
              Icon(Icons.qr_code_scanner, size: 20),
              SizedBox(width: 8),
              Expanded(child: Text('Pair via QR Link or Payload')),
            ],
          ),
          content: ResponsiveDialogBody(
            maxWidth: 440,
            child: Column(
              mainAxisSize: MainAxisSize.min,
              crossAxisAlignment: CrossAxisAlignment.stretch,
              children: [
                TextField(
                  controller: payloadCtrl,
                  maxLines: 2,
                  onChanged: (_) => setModalState(() => error = null),
                  decoration: InputDecoration(
                    labelText: 'homeops://pair?... or JSON payload',
                    hintText: 'Paste scanned QR link or token',
                    suffixIcon: IconButton(
                      tooltip: 'Paste from clipboard',
                      icon: const Icon(Icons.content_paste, size: 18),
                      onPressed: () async {
                        final clip = await Clipboard.getData(Clipboard.kTextPlain);
                        if (clip?.text != null) {
                          payloadCtrl.text = clip!.text!.trim();
                          setModalState(() => error = null);
                        }
                      },
                    ),
                  ),
                ),
                const SizedBox(height: 10),
                TextField(
                  controller: deviceCtrl,
                  decoration: const InputDecoration(
                    labelText: 'This Device Name (optional)',
                    hintText: 'e.g. Pixel 9 or Work Laptop',
                    isDense: true,
                  ),
                ),
                if (parsed != null) ...[
                  const SizedBox(height: 10),
                  Container(
                    padding: const EdgeInsets.all(10),
                    decoration: BoxDecoration(
                      color: Theme.of(ctx).colorScheme.secondary,
                      borderRadius: BorderRadius.circular(8),
                    ),
                    child: Text(
                      'Detected node: ${parsed.nodeName.isNotEmpty ? parsed.nodeName : 'Remote Node'}\nURL: ${parsed.hasUrl ? parsed.url : (fallbackUrl ?? 'not specified')}',
                      style: const TextStyle(fontSize: 12),
                    ),
                  ),
                ],
                if (error != null) ...[
                  const SizedBox(height: 10),
                  CopyableErrorBanner(message: error!),
                ],
              ],
            ),
          ),
          actions: [
            TextButton(onPressed: () => Navigator.pop(ctx), child: const Text('Cancel')),
            FilledButton.icon(
              onPressed: busy
                  ? null
                  : () async {
                      setModalState(() {
                        busy = true;
                        error = null;
                      });
                      try {
                        await nodes.pairFromPayload(
                          payloadCtrl.text,
                          fallbackUrl: fallbackUrl,
                          deviceName: deviceCtrl.text,
                        );
                        paired = true;
                        if (ctx.mounted) Navigator.pop(ctx);
                      } catch (e) {
                        if (ctx.mounted) {
                          setModalState(() {
                            busy = false;
                            error = e.toString();
                          });
                        }
                      }
                    },
              icon: busy
                  ? const SizedBox(width: 14, height: 14, child: CircularProgressIndicator(strokeWidth: 2))
                  : const Icon(Icons.link, size: 16),
              label: const Text('Pair & Connect'),
            ),
          ],
        );
      },
    ),
  );
  return paired;
}
