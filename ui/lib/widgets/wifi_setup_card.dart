import 'dart:async';

import 'package:material_ui/material_ui.dart';

import '../core/api/homeops_client.dart';
import '../core/utils/setup_commands.dart';
import '../theme/theme_tokens.dart';
import 'ui_kit.dart';

/// Shared Wi-Fi / LAN readiness, firewall, and bind setup card used in both
/// Access & Routing (node-level) and App Detail (app-level).
class WifiSetupCard extends StatefulWidget {
  const WifiSetupCard({
    super.key,
    required this.client,
    this.authenticated = true,
    this.appId,
    this.port,
    this.title = 'Wi-Fi IP & Port Setup',
    this.ruleName = 'HomeOps Wi-Fi',
    this.copyAddLabel = 'Copy Windows Firewall Rule',
    this.showRemoveCopy = false,
    this.wifiStatus,
    this.checking = false,
    this.onRefresh,
  });

  final HomeopsClient client;
  final bool authenticated;
  final String? appId;
  final int? port;
  final String title;
  final String ruleName;
  final String copyAddLabel;
  final bool showRemoveCopy;
  final Map<String, dynamic>? wifiStatus;
  final bool checking;
  final VoidCallback? onRefresh;

  @override
  State<WifiSetupCard> createState() => _WifiSetupCardState();
}

class _WifiSetupCardState extends State<WifiSetupCard> {
  Map<String, dynamic>? _localStatus;
  bool _localChecking = false;
  bool _showManual = false;

  bool get _isManaged => widget.onRefresh != null;
  Map<String, dynamic>? get _status => _isManaged ? widget.wifiStatus : _localStatus;
  bool get _checking => _isManaged ? widget.checking : _localChecking;

  @override
  void initState() {
    super.initState();
    if (!_isManaged && widget.authenticated) {
      unawaited(_refreshLocal());
    }
  }

  Future<void> _refreshLocal() async {
    if (_localChecking) return;
    setState(() => _localChecking = true);
    try {
      final res = await widget.client.getWifiStatus(
        appId: widget.appId,
        port: widget.port,
      );
      if (mounted) {
        setState(() {
          _localStatus = res;
          _localChecking = false;
        });
      }
    } catch (_) {
      if (mounted) setState(() => _localChecking = false);
    }
  }

  void _triggerRefresh() {
    if (_isManaged) {
      widget.onRefresh!();
    } else {
      unawaited(_refreshLocal());
    }
  }

  @override
  Widget build(BuildContext context) {
    final palette = Theme.of(context).extension<HomeopsPalette>();
    final primary = Theme.of(context).colorScheme.primary;
    final ws = _status;
    final lanIp = ws?['lanIp']?.toString() ?? '';
    final wifiUrl = ws?['wifiUrl']?.toString() ?? '';
    final localOk = ws?['localReachable'] == true;
    final lanOk = ws?['lanReachable'] == true;
    final bridgeActive = ws?['bridgeActive'] == true;
    final daemonWifiReady = ws?['daemonWifiReady'] == true;
    final daemonAddr = ws?['daemonAddr']?.toString() ?? '127.0.0.1:8080';
    final daemonWifiUrl = ws?['daemonWifiUrl']?.toString() ?? '';

    final port = (widget.port != null && widget.port! > 0) ? widget.port! : 8080;
    final ports = (widget.appId != null && widget.port != null && widget.port! > 0)
        ? <int>[widget.port!]
        : const <int>[8080];
    final fwAddCmd = widget.appId != null
        ? PlatformSetupCommands.firewallAddCommand(appId: widget.appId!, ports: ports)
        : 'New-NetFirewallRule -DisplayName "${widget.ruleName}" -Direction Inbound -Protocol TCP -LocalPort ${ports.join(',')} -Action Allow -Profile Private,Public';
    final fwRemoveCmd = widget.appId != null
        ? PlatformSetupCommands.firewallRemoveCommand(widget.appId!)
        : 'Remove-NetFirewallRule -DisplayName "${widget.ruleName}"';

    return ElevatedPanel(
      padding: const EdgeInsets.all(14),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Wrap(
            spacing: 8,
            runSpacing: 8,
            alignment: WrapAlignment.spaceBetween,
            crossAxisAlignment: WrapCrossAlignment.center,
            children: [
              Row(
                mainAxisSize: MainAxisSize.min,
                children: [
                  Icon(
                    widget.appId != null ? Icons.wifi : Icons.wifi_tethering,
                    size: 17,
                    color: primary,
                  ),
                  const SizedBox(width: 8),
                  Flexible(
                    child: Text(
                      widget.title,
                      overflow: TextOverflow.ellipsis,
                      style: const TextStyle(fontWeight: FontWeight.w700, fontSize: 13.5),
                    ),
                  ),
                ],
              ),
              if (widget.appId != null)
                OutlinedButton.icon(
                  onPressed: _checking ? null : _triggerRefresh,
                  icon: _checking
                      ? const SizedBox(
                          width: 13,
                          height: 13,
                          child: CircularProgressIndicator(strokeWidth: 2),
                        )
                      : const Icon(Icons.network_check, size: 15),
                  label: const Text('Test Wi-Fi Port'),
                )
              else
                IconButton(
                  tooltip: 'Check Wi-Fi Status',
                  visualDensity: VisualDensity.compact,
                  onPressed: _checking ? null : _triggerRefresh,
                  icon: _checking
                      ? const SizedBox(
                          width: 14,
                          height: 14,
                          child: CircularProgressIndicator(strokeWidth: 2),
                        )
                      : const Icon(Icons.refresh, size: 16),
                ),
            ],
          ),
          if (widget.appId != null) ...[
            const SizedBox(height: 10),
            Wrap(
              spacing: 8,
              runSpacing: 8,
              children: [
                StatusPill(
                  label: localOk ? 'Localhost :$port Ready' : 'Localhost :$port Closed',
                  kind: localOk ? 'healthy' : 'warning',
                ),
                StatusPill(
                  label: lanOk ? 'Wi-Fi $lanIp:$port Ready' : 'Wi-Fi IP Not Listening',
                  kind: lanOk ? 'healthy' : 'warning',
                ),
                if (bridgeActive) const StatusPill(label: 'LAN Bridge Active', kind: 'info'),
              ],
            ),
            if (wifiUrl.isNotEmpty) ...[
              const SizedBox(height: 10),
              Row(
                children: [
                  Expanded(
                    child: SelectableText(
                      'Phone / Laptop URL: $wifiUrl',
                      style: TextStyle(fontSize: 12.5, fontFamily: palette?.monoFont ?? 'monospace'),
                    ),
                  ),
                  InlineIconButton(
                    tooltip: 'Copy Wi-Fi URL',
                    icon: Icons.copy,
                    onPressed: () => copyToClipboard(context, wifiUrl, message: 'Copied $wifiUrl'),
                  ),
                ],
              ),
            ],
            const SizedBox(height: 6),
            Text(
              'Where to run: open PowerShell as Administrator if Wi-Fi devices cannot reach port $port (allows Private & Public Wi-Fi profiles):',
              style: TextStyle(fontSize: 12, color: palette?.muted),
            ),
          ] else ...[
            const SizedBox(height: 8),
            Wrap(
              spacing: 8,
              runSpacing: 8,
              children: [
                StatusPill(
                  label: daemonWifiReady ? 'HomeOps UI on Wi-Fi' : 'HomeOps UI Localhost-Only',
                  kind: daemonWifiReady ? 'healthy' : 'warning',
                ),
                if (lanIp.isNotEmpty) StatusPill(label: 'LAN IP $lanIp', kind: 'info'),
              ],
            ),
            const SizedBox(height: 6),
            Text(
              daemonWifiUrl.isNotEmpty
                  ? 'HomeOps UI Wi-Fi URL: $daemonWifiUrl'
                  : 'Bind HomeOps UI to 0.0.0.0:8080 and allow port 8080 in Windows Firewall to reach HomeOps from other devices.',
              style: TextStyle(fontSize: 12, color: palette?.muted),
            ),
            if (ws != null && !daemonWifiReady) ...[
              const SizedBox(height: 6),
              Text(
                'homeopsd is bound to $daemonAddr. To reach the HomeOps UI from phones/laptops over Wi-Fi, set HOMEOPS_ADDR=0.0.0.0:8080.',
                style: TextStyle(fontSize: 11.5, color: palette?.warning ?? Colors.amber),
              ),
            ],
          ],
          const SizedBox(height: 8),
          Wrap(
            spacing: 8,
            runSpacing: 6,
            crossAxisAlignment: WrapCrossAlignment.center,
            children: [
              ApplyFirewallRuleButton(
                client: widget.client,
                ports: ports,
                ruleName: widget.ruleName,
                onApplied: _triggerRefresh,
              ),
              TextButton.icon(
                onPressed: () => setState(() => _showManual = !_showManual),
                icon: Icon(_showManual ? Icons.expand_less : Icons.terminal, size: 15),
                label: Text(_showManual ? 'Hide CLI' : 'Manual CLI'),
              ),
            ],
          ),
          const SizedBox(height: 6),
          Text(
            'Tip: If the port is ready and allowed in Firewall but another device still cannot connect, the Wi-Fi network or phone hotspot may have AP/client isolation enabled—use Tailscale Private or Windows Mobile Hotspot.',
            style: TextStyle(fontSize: 11.5, color: palette?.muted),
          ),
          if (_showManual) ...[
            const SizedBox(height: 8),
            Wrap(
              spacing: 8,
              runSpacing: 6,
              children: [
                OutlinedButton.icon(
                  onPressed: () => copyToClipboard(
                    context,
                    fwAddCmd,
                    message: 'Copied Windows Firewall Add command',
                  ),
                  icon: const Icon(Icons.copy, size: 14),
                  label: Text(widget.copyAddLabel),
                ),
                if (widget.showRemoveCopy)
                  OutlinedButton.icon(
                    onPressed: () => copyToClipboard(
                      context,
                      fwRemoveCmd,
                      message: 'Copied Windows Firewall Remove command',
                    ),
                    icon: const Icon(Icons.delete_outline, size: 15),
                    label: const Text('Copy Remove Rule'),
                  ),
                if (widget.appId == null && !daemonWifiReady && daemonWifiUrl.isNotEmpty)
                  OutlinedButton.icon(
                    onPressed: () => copyToClipboard(
                      context,
                      r'$env:HOMEOPS_ADDR = "0.0.0.0:8080"',
                      message: 'Copied HOMEOPS_ADDR=0.0.0.0:8080',
                    ),
                    icon: const Icon(Icons.copy, size: 15),
                    label: Text('Copy HomeOps Wi-Fi Bind ($daemonWifiUrl)'),
                  ),
              ],
            ),
          ],
        ],
      ),
    );
  }
}
