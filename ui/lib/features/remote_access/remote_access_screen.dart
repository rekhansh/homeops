import 'dart:async';

import 'package:material_ui/material_ui.dart';

import '../../core/models/models.dart';
import '../../core/nodes/node_manager.dart';
import '../../theme/theme_tokens.dart';
import '../../widgets/access_flow_graph.dart';
import '../../widgets/local_hosts_card.dart';
import '../../widgets/ui_kit.dart';
import '../../widgets/wifi_setup_card.dart';
import '../providers/provider_detail_screen.dart';
import 'access_flow_panel.dart';
import 'tailscale_status.dart';

class RemoteAccessScreen extends StatefulWidget {
  const RemoteAccessScreen({
    super.key,
    required this.nodes,
    this.onOpenProviders,
    this.initialTab = 1,
  });

  final NodeManager nodes;
  final VoidCallback? onOpenProviders;
  final int initialTab;

  @override
  State<RemoteAccessScreen> createState() => _RemoteAccessScreenState();
}

class _RemoteAccessScreenState extends State<RemoteAccessScreen> {
  late int _selectedTab;
  String _homeopsMode = 'mesh';
  String _selectedId = '';
  bool _busy = false;
  bool _startingService = false;
  bool _loadingPeers = false;
  bool _wifiChecking = false;
  Map<String, dynamic>? _status;
  Map<String, dynamic>? _health;
  Map<String, dynamic>? _wifiStatus;
  List<Map<String, dynamic>> _peers = const [];
  String _peersError = '';
  String _authUrl = '';
  bool _hostsBusy = false;
  Map<String, dynamic>? _hostsStatus;

  List<ProviderMeta> get _remoteProviders => widget.nodes.providers
      .where((p) => p.category == 'remote_access')
      .toList();

  ProviderMeta? get _activeProvider {
    final list = _remoteProviders;
    if (list.isEmpty) return null;
    if (_selectedId.isNotEmpty) {
      final match = list.where((p) => p.id == _selectedId).firstOrNull;
      if (match != null) return match;
    }
    final routingId = widget.nodes.status?.routing.remoteAccessId ?? '';
    if (routingId.isNotEmpty) {
      final match = list.where((p) => p.id == routingId).firstOrNull;
      if (match != null) return match;
    }
    return list.where((p) => p.enabled).firstOrNull ?? list.first;
  }

  void _syncSelectionAndForm() {
    final provider = _activeProvider;
    if (provider == null) return;
    if (_selectedId != provider.id) {
      _selectedId = provider.id;
    }
  }

  @override
  void initState() {
    super.initState();
    _selectedTab = widget.initialTab.clamp(0, 1);
    _syncSelectionAndForm();
    if (widget.nodes.isAuthenticated) {
      if (_activeProvider != null) {
        unawaited(_refreshAll());
      }
      unawaited(_refreshWifiStatus());
      unawaited(_refreshHostsStatus());
    }
  }

  Future<void> _refreshWifiStatus() async {
    if (_wifiChecking) return;
    setState(() => _wifiChecking = true);
    try {
      final res = await widget.nodes.client.getWifiStatus();
      if (mounted) {
        setState(() {
          _wifiStatus = res;
          _wifiChecking = false;
        });
      }
    } catch (_) {
      if (mounted) setState(() => _wifiChecking = false);
    }
  }

  String _homeopsHostname() {
    final dom = (widget.nodes.status?.routing.defaultBaseDomain ?? '').trim();
    return 'homeops.${dom.isNotEmpty ? dom : 'home.arpa'}';
  }

  Future<void> _refreshHostsStatus() async {
    try {
      final res = await widget.nodes.client.getHostsEntry(_homeopsHostname());
      if (mounted) setState(() => _hostsStatus = res);
    } catch (_) {}
  }

  Future<void> _mutateHostsEntry(String action) async {
    if (_hostsBusy) return;
    setState(() => _hostsBusy = true);
    try {
      final res = await widget.nodes.client.updateHostsEntry(
        action: action,
        hostname: _homeopsHostname(),
        appId: 'homeops',
      );
      if (mounted) {
        setState(() => _hostsStatus = res);
        ScaffoldMessenger.of(context).showSnackBar(
          SnackBar(
            content: Text(
              action == 'add'
                  ? 'Added ${_homeopsHostname()} to hosts'
                  : 'Removed ${_homeopsHostname()} from hosts',
            ),
          ),
        );
      }
    } catch (e) {
      if (mounted) showErrorSnackBar(context, 'Hosts update failed', e);
    } finally {
      if (mounted) setState(() => _hostsBusy = false);
    }
  }

  @override
  void didUpdateWidget(covariant RemoteAccessScreen oldWidget) {
    super.didUpdateWidget(oldWidget);
    final prevId = _selectedId;
    _syncSelectionAndForm();
    if (widget.nodes.isAuthenticated &&
        _activeProvider != null &&
        (_status == null || prevId != _selectedId) &&
        !_busy) {
      unawaited(_refreshAll());
    }
  }

  Future<void> _refreshAll() async {
    final provider = _activeProvider;
    if (provider == null || _busy) return;
    setState(() {
      _busy = true;
      _loadingPeers = true;
    });
    try {
      final results = await Future.wait([
        widget.nodes.client.getRemoteAccessStatus(providerId: provider.id),
        widget.nodes.client.verifyProvider(provider.category, provider.id),
      ]);
      Map<String, dynamic>? peersRes;
      String peersErr = '';
      try {
        peersRes =
            await widget.nodes.client.getNetworkPeers(providerId: provider.id);
      } catch (e) {
        peersErr = e.toString();
      }
      if (!mounted) return;
      final rawPeers = (peersRes?['peers'] as List<dynamic>? ?? const []);
      setState(() {
        _status = results[0];
        _health = results[1];
        _peers = rawPeers
            .whereType<Map>()
            .map((e) => Map<String, dynamic>.from(e))
            .toList();
        _peersError = peersErr;
        _busy = false;
        _loadingPeers = false;
      });
    } catch (e) {
      if (!mounted) return;
      setState(() {
        _status = {'providerId': provider.id, 'error': e.toString()};
        _busy = false;
        _loadingPeers = false;
      });
    }
  }

  Future<void> _setAccessEnabled(ProviderMeta provider, bool enable) async {
    setState(() => _busy = true);
    try {
      final schemaProps =
          (provider.configSchema['properties'] as Map<String, dynamic>?) ??
              const {};
      final nextSettings = Map<String, dynamic>.from(provider.configuredSettings);
      if (schemaProps.containsKey('exposeDaemon')) {
        nextSettings['exposeDaemon'] = enable;
      }
      await widget.nodes.client.configureProvider(
        provider.category,
        provider.id,
        nextSettings,
        enabled: enable,
      );
      await widget.nodes.refreshAll();
      final st = await widget.nodes.client
          .getRemoteAccessStatus(providerId: provider.id);
      final health = await widget.nodes.client
          .verifyProvider(provider.category, provider.id);
      if (!mounted) return;
      setState(() {
        _status = st;
        _health = health;
        _busy = false;
      });
      ScaffoldMessenger.of(context).showSnackBar(
        SnackBar(
          content: Text(
            enable
                ? (st['daemonReachable'] == true
                    ? 'HomeOps is now accessible via ${provider.displayName} at ${st['daemonUrl']}'
                    : '${provider.displayName} Remote Access enabled — ensure your VPN/mesh client is connected.')
                : '${provider.displayName} Remote Access disabled.',
          ),
        ),
      );
    } catch (e) {
      if (mounted) {
        setState(() => _busy = false);
        showErrorSnackBar(
            context, 'Failed to update ${provider.displayName}', e);
      }
    }
  }

  Future<void> _connectProvider(ProviderMeta provider) async {
    if (_busy || _startingService) return;
    setState(() => _busy = true);
    try {
      final res =
          await widget.nodes.client.connectNetwork(providerId: provider.id);
      final authUrl = res['authUrl']?.toString() ?? '';
      if (!mounted) return;
      setState(() {
        _authUrl = authUrl;
        _busy = false;
      });
      if (authUrl.isNotEmpty) {
        ScaffoldMessenger.of(context).showSnackBar(
          const SnackBar(
            content: Text(
                'Sign-in link ready. Choose Open sign-in page to continue.'),
          ),
        );
      } else if (res['online'] == true) {
        ScaffoldMessenger.of(context).showSnackBar(
          SnackBar(content: Text('${provider.displayName} is connected.')),
        );
      } else {
        ScaffoldMessenger.of(context).showSnackBar(
          SnackBar(
            content: Text(
              '${provider.displayName} did not connect or provide a sign-in link. Make sure it is running on the HomeOps host, then try again.',
            ),
          ),
        );
      }
      await _refreshAll();
    } catch (e) {
      if (mounted) {
        setState(() => _busy = false);
        showErrorSnackBar(context, 'Connect ${provider.displayName} failed', e);
        await _refreshAll();
      }
    }
  }

  Future<void> _startTailscaleService(ProviderMeta provider) async {
    if (_startingService || _busy) return;
    setState(() => _startingService = true);
    var started = false;
    try {
      await widget.nodes.client
          .startRemoteAccessService(providerId: provider.id);
      started = true;
    } catch (e) {
      if (mounted) showErrorSnackBar(context, 'Could not start Tailscale', e);
    } finally {
      if (mounted) setState(() => _startingService = false);
    }
    if (started && mounted) await _connectProvider(provider);
  }

  Future<void> _runTailscaleLifecycleAction(
    ProviderMeta provider, {
    required bool logout,
  }) async {
    if (_busy || _startingService) return;
    if (logout) {
      final confirmed = await showDialog<bool>(
        context: context,
        builder: (context) => AlertDialog(
          title: const Text('Log out of Tailscale?'),
          content: const Text(
            'This disconnects the HomeOps host and expires its Tailscale login. '
            'You will need to sign in again before reconnecting.',
          ),
          actions: [
            TextButton(
              onPressed: () => Navigator.of(context).pop(false),
              child: const Text('Cancel'),
            ),
            FilledButton(
              onPressed: () => Navigator.of(context).pop(true),
              child: const Text('Log out'),
            ),
          ],
        ),
      );
      if (confirmed != true) return;
    }

    setState(() => _busy = true);
    try {
      if (logout) {
        await widget.nodes.client.logoutNetwork(providerId: provider.id);
      } else {
        await widget.nodes.client.disconnectNetwork(providerId: provider.id);
      }
      if (!mounted) return;
      setState(() => _busy = false);
      ScaffoldMessenger.of(context).showSnackBar(
        SnackBar(
          content: Text(
            logout
                ? 'Tailscale logged out on the HomeOps host.'
                : 'Tailscale disconnected.',
          ),
        ),
      );
      await _refreshAll();
    } catch (e) {
      if (mounted) {
        setState(() => _busy = false);
        showErrorSnackBar(
          context,
          logout ? 'Tailscale logout failed' : 'Tailscale disconnect failed',
          e,
        );
      }
    }
  }

  @override
  Widget build(BuildContext context) {
    final palette = Theme.of(context).extension<HomeopsPalette>();
    final primary = Theme.of(context).colorScheme.primary;
    final providers = _remoteProviders;
    final active = _activeProvider;

    return Padding(
      padding: responsivePagePadding(context),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          SectionHeader(
            title: 'Access & Routing',
            subtitle:
                'Private mesh VPN connectivity, peer status, and node default access routing',
            trailing: _selectedTab == 0
                ? OutlinedButton.icon(
                    onPressed: _busy || active == null ? null : _refreshAll,
                    icon: _busy
                        ? const SizedBox(
                            width: 14,
                            height: 14,
                            child: CircularProgressIndicator(strokeWidth: 2),
                          )
                        : const Icon(Icons.refresh, size: 18),
                    label: const Text('Check Connection'),
                  )
                : null,
          ),
          const SizedBox(height: 12),
          Align(
            alignment: Alignment.centerLeft,
            child: SegmentedButton<int>(
              showSelectedIcon: false,
              segments: const [
                ButtonSegment<int>(
                  value: 1,
                  icon: Icon(Icons.account_tree_outlined, size: 17),
                  label: Text('Default App Access'),
                ),
                ButtonSegment<int>(
                  value: 0,
                  icon: Icon(Icons.vpn_lock_outlined, size: 17),
                  label: Text('HomeOps Access'),
                ),
              ],
              selected: {_selectedTab},
              onSelectionChanged: (sel) {
                if (sel.isNotEmpty) setState(() => _selectedTab = sel.first);
              },
            ),
          ),
          const SizedBox(height: 14),
          Expanded(
            child: _selectedTab == 1
                ? SingleChildScrollView(
                    child: AccessFlowPanel(
                      nodes: widget.nodes,
                    ),
                  )
                : SingleChildScrollView(
                    child: Column(
                      crossAxisAlignment: CrossAxisAlignment.stretch,
                      children: [
                        _buildHomeOpsSummaryCard(
                            context, palette, primary, active),
                        const SizedBox(height: 14),
                        _buildHomeOpsModeSelector(context, palette, primary),
                        const SizedBox(height: 14),
                        if (_homeopsMode == 'mesh') ...[
                          if (widget.nodes.loading && providers.isEmpty)
                            const LoadingStateGrid(
                              message: 'Loading remote access providers...',
                              maxCrossAxisExtent: 460,
                              mainAxisExtent: 180,
                            )
                          else if (active == null)
                            const EmptyStateCard(
                              icon: Icons.vpn_lock_outlined,
                              title: 'No Remote Access providers available',
                              message:
                                  'Register a remote_access provider plugin on this node to manage private mesh VPN access.',
                            )
                          else ...[
                            Wrap(
                              spacing: 8,
                              runSpacing: 8,
                              children: [
                                for (final p in providers)
                                  ChoiceChip(
                                    avatar: ProviderIconBadge(
                                      providerId: p.id,
                                      category: p.category,
                                      size: 20,
                                    ),
                                    label: Text(p.enabled
                                        ? '${p.displayName} (Active)'
                                        : p.displayName),
                                    selected: active.id == p.id,
                                    onSelected: (_) {
                                      setState(() {
                                        _selectedId = p.id;
                                        _status = null;
                                        _health = null;
                                        _peers = const [];
                                        _peersError = '';
                                        _authUrl = '';
                                        _syncSelectionAndForm();
                                      });
                                      unawaited(_refreshAll());
                                    },
                                  ),
                              ],
                            ),
                            const SizedBox(height: 14),
                            _buildConnectionCard(
                                context, palette, primary, active),
                            const SizedBox(height: 12),
                            Align(
                              alignment: Alignment.centerLeft,
                              child: OutlinedButton.icon(
                                onPressed: () {
                                  Navigator.of(context).push<void>(
                                    MaterialPageRoute(
                                      builder: (_) => ProviderDetailScreen(
                                        nodes: widget.nodes,
                                        provider: active,
                                        initialHealth: _health,
                                      ),
                                    ),
                                  );
                                },
                                icon: const Icon(Icons.tune, size: 16),
                                label: Text(
                                    'Manage ${active.displayName} (Peers & Settings)'),
                              ),
                            ),
                          ],
                        ] else if (_homeopsMode == 'wifi') ...[
                          WifiSetupCard(
                            client: widget.nodes.client,
                            authenticated: widget.nodes.isAuthenticated,
                            ruleName: 'HomeOps Wi-Fi',
                            wifiStatus: _wifiStatus,
                            checking: _wifiChecking,
                            onRefresh: _refreshWifiStatus,
                          ),
                        ] else ...[
                          _buildHomeOpsDomainCard(context, palette, primary),
                        ],
                      ],
                    ),
                  ),
          ),
        ],
      ),
    );
  }

  Widget _buildConnectionCard(
    BuildContext context,
    HomeopsPalette? palette,
    Color primary,
    ProviderMeta provider,
  ) {
    final st = _status;
    final matches = (st?['providerId']?.toString() ?? '').isEmpty ||
        st?['providerId']?.toString() == provider.id;
    final online = matches && st?['online'] == true;
    final exposeEnabled = matches && st?['exposeEnabled'] == true;
    final reachable = matches && st?['daemonReachable'] == true;
    final daemonUrl = matches ? (st?['daemonUrl']?.toString() ?? '') : '';
    final overlayIp = matches ? (st?['overlayIp']?.toString() ?? '') : '';
    final overlayIpUrl = matches ? (st?['overlayIpUrl']?.toString() ?? '') : '';
    final hostname = matches ? (st?['hostname']?.toString() ?? '') : '';
    final errorText = matches ? (st?['error']?.toString() ?? '') : '';
    final hostLabel = hostname.isNotEmpty && overlayIp.isNotEmpty
        ? '$hostname ($overlayIp)'
        : (hostname.isNotEmpty ? hostname : overlayIp);
    final healthMsg = _health?['message']?.toString() ?? '';
    final healthState = _health?['state']?.toString() ?? '';
    final tsStatus = provider.id == 'tailscale'
        ? TailscaleStatusInfo.fromHealth(
            healthState: healthState,
            healthMessage: healthMsg,
            statusError: errorText,
            online: online,
            checking: _busy,
            hostOs: widget.nodes.status?.os ?? '',
            health: _health,
          )
        : null;
    final serviceStopped =
        tsStatus?.state == TailscaleConnectionState.serviceStopped;
    final cliMissing = tsStatus?.state == TailscaleConnectionState.notInstalled;

    return Card(
      child: Padding(
        padding: const EdgeInsets.all(18),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Wrap(
              spacing: 12,
              runSpacing: 10,
              alignment: WrapAlignment.spaceBetween,
              crossAxisAlignment: WrapCrossAlignment.center,
              children: [
                Row(
                  mainAxisSize: MainAxisSize.min,
                  children: [
                    ProviderIconBadge(
                        providerId: provider.id,
                        category: provider.category,
                        size: 36),
                    const SizedBox(width: 12),
                    Flexible(
                      child: Column(
                        crossAxisAlignment: CrossAxisAlignment.start,
                        children: [
                          Text(
                            'HomeOps ${provider.displayName} Access',
                            overflow: TextOverflow.ellipsis,
                            style: const TextStyle(
                                fontSize: 16, fontWeight: FontWeight.w700),
                          ),
                          Text(
                            provider.description,
                            style: TextStyle(
                                fontSize: 12.5, color: palette?.muted),
                          ),
                        ],
                      ),
                    ),
                  ],
                ),
                Wrap(
                  spacing: 8,
                  runSpacing: 8,
                  children: [
                    if (!provider.enabled || !exposeEnabled)
                      FilledButton.icon(
                        onPressed: _busy
                            ? null
                            : () => _setAccessEnabled(provider, true),
                        icon: const Icon(Icons.bolt, size: 17),
                        label: Text(
                          provider.id == 'tailscale'
                              ? 'Allow HomeOps over Tailscale'
                              : 'Enable ${provider.displayName} Access',
                        ),
                      )
                    else
                      OutlinedButton.icon(
                        onPressed: _busy
                            ? null
                            : () => _setAccessEnabled(provider, false),
                        icon: const Icon(Icons.pause_circle_outline, size: 17),
                        label: const Text('Disable Access'),
                      ),
                    if (provider.id == 'tailscale') ...[
                      if (tsStatus!.showConnect)
                        OutlinedButton.icon(
                          onPressed: _busy || _startingService
                              ? null
                              : () => _connectProvider(provider),
                          icon: _busy
                              ? const SizedBox(
                                  width: 16,
                                  height: 16,
                                  child:
                                      CircularProgressIndicator(strokeWidth: 2),
                                )
                              : const Icon(Icons.link, size: 16),
                          label: Text(_busy ? 'Connecting...' : 'Connect (up)'),
                        ),
                      if (tsStatus.showDisconnect)
                        OutlinedButton.icon(
                          onPressed: _busy || _startingService
                              ? null
                              : () => _runTailscaleLifecycleAction(provider,
                                  logout: false),
                          icon: const Icon(Icons.link_off, size: 16),
                          label: const Text('Disconnect (down)'),
                        ),
                      if (tsStatus.showLogout)
                        TextButton.icon(
                          onPressed: _busy || _startingService
                              ? null
                              : () => _runTailscaleLifecycleAction(provider,
                                  logout: true),
                          icon: const Icon(Icons.logout, size: 16),
                          label: const Text('Log out'),
                        ),
                    ] else
                      OutlinedButton.icon(
                        onPressed: _busy || _startingService
                            ? null
                            : () => _connectProvider(provider),
                        icon: _busy
                            ? const SizedBox(
                                width: 16,
                                height: 16,
                                child:
                                    CircularProgressIndicator(strokeWidth: 2),
                              )
                            : const Icon(Icons.link, size: 16),
                        label: Text(_busy
                            ? 'Connecting...'
                            : 'Connect ${provider.displayName}'),
                      ),
                  ],
                ),
              ],
            ),
            const SizedBox(height: 12),
            Wrap(
              spacing: 8,
              runSpacing: 8,
              children: [
                StatusPill(
                  label: online
                      ? '${provider.displayName} Online${hostLabel.isNotEmpty ? ': $hostLabel' : ''}'
                      : provider.id == 'tailscale'
                          ? tsStatus!.label
                          : '${provider.displayName} Offline / Signed Out',
                  kind:
                      online ? 'healthy' : (tsStatus?.statusKind ?? 'warning'),
                ),
                StatusPill(
                  label: reachable
                      ? 'HomeOps Reachable Over Mesh'
                      : (exposeEnabled
                          ? 'Mesh Port Closed'
                          : 'Remote UI Bridge Off'),
                  kind: reachable ? 'healthy' : 'neutral',
                ),
                if (healthState.isNotEmpty) StatusPill.fromStatus(healthState),
              ],
            ),
            if (healthMsg.isNotEmpty) ...[
              const SizedBox(height: 8),
              SelectableText(
                healthMsg,
                style: TextStyle(fontSize: 12.5, color: palette?.muted),
              ),
            ],
            if (errorText.isNotEmpty) ...[
              const SizedBox(height: 8),
              Text(
                errorText,
                style: TextStyle(
                    fontSize: 12, color: palette?.warning ?? Colors.amber),
              ),
            ],
            if (!online && provider.id == 'tailscale') ...[
              const SizedBox(height: 10),
              ElevatedPanel(
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    Text(
                      tsStatus!.message,
                      style: const TextStyle(fontSize: 12.5),
                    ),
                    const SizedBox(height: 6),
                    if (serviceStopped)
                      FilledButton.icon(
                        onPressed: _startingService || _busy
                            ? null
                            : () => _startTailscaleService(provider),
                        icon: _startingService
                            ? const SizedBox(
                                width: 16,
                                height: 16,
                                child:
                                    CircularProgressIndicator(strokeWidth: 2),
                              )
                            : const Icon(Icons.play_arrow, size: 16),
                        label: Text(_startingService
                            ? 'Starting Tailscale...'
                            : 'Start Tailscale'),
                      )
                    else if (cliMissing)
                      TextButton.icon(
                        onPressed: () => openAppUrl(
                            context, 'https://tailscale.com/download'),
                        icon: const Icon(Icons.open_in_new, size: 16),
                        label: const Text('Download Tailscale'),
                      )
                    else if (tsStatus.state ==
                        TailscaleConnectionState.approvalNeeded)
                      TextButton.icon(
                        onPressed: () => openAppUrl(
                          context,
                          'https://login.tailscale.com/admin/machines',
                        ),
                        icon: const Icon(Icons.open_in_new, size: 16),
                        label: const Text('Review device approval'),
                      ),
                  ],
                ),
              ),
            ],
            if (_authUrl.isNotEmpty) ...[
              const SizedBox(height: 10),
              Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  SelectableText(
                    'Finish signing in to ${provider.displayName}: $_authUrl',
                    style: const TextStyle(fontSize: 12.5),
                  ),
                  Wrap(
                    spacing: 8,
                    children: [
                      TextButton.icon(
                        onPressed: () => openAppUrl(context, _authUrl),
                        icon: const Icon(Icons.open_in_new, size: 16),
                        label: const Text('Open sign-in page'),
                      ),
                      TextButton.icon(
                        onPressed: () => copyToClipboard(
                          context,
                          _authUrl,
                          message:
                              '${provider.displayName} sign-in link copied',
                        ),
                        icon: const Icon(Icons.copy, size: 16),
                        label: const Text('Copy link'),
                      ),
                    ],
                  ),
                ],
              ),
            ],
            if (daemonUrl.isNotEmpty) ...[
              const SizedBox(height: 12),
              ElevatedPanel(
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    Row(
                      children: [
                        Expanded(
                          child: SelectableText(
                            overlayIpUrl.isNotEmpty && overlayIpUrl != daemonUrl
                                ? 'Phone URL: $daemonUrl  (IP: $overlayIpUrl)'
                                : 'Phone URL: $daemonUrl',
                            style: TextStyle(
                              fontSize: 12.5,
                              fontFamily: palette?.monoFont ?? 'monospace',
                              fontWeight: FontWeight.w600,
                            ),
                          ),
                        ),
                        InlineIconButton(
                          tooltip: 'Copy ${provider.displayName} URL',
                          icon: Icons.copy,
                          onPressed: () => copyToClipboard(context, daemonUrl,
                              message: 'Copied $daemonUrl'),
                        ),
                      ],
                    ),
                  ],
                ),
              ),
            ],
          ],
        ),
      ),
    );
  }

  Widget _buildHomeOpsSummaryCard(
    BuildContext context,
    HomeopsPalette? palette,
    Color primary,
    ProviderMeta? active,
  ) {
    final ws = _wifiStatus;
    final daemonAddr = ws?['daemonAddr']?.toString() ?? '127.0.0.1:8080';
    final daemonWifiReady = ws?['daemonWifiReady'] == true;
    final daemonWifiUrl = ws?['daemonWifiUrl']?.toString() ?? '';
    final st = _status;
    final meshReachable =
        st?['daemonReachable'] == true && st?['exposeEnabled'] == true;
    final meshUrl = st?['daemonUrl']?.toString() ?? '';

    return SectionCard(
      title: 'Where to Open HomeOps UI',
      subtitle:
          'Control plane access is kept separate from app routing so you can expose individual apps without exposing HomeOps.',
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Wrap(
            spacing: 10,
            runSpacing: 8,
            children: [
              StatusPill(
                label: 'Localhost ($daemonAddr)',
                kind: 'healthy',
              ),
              StatusPill(
                label: daemonWifiReady && daemonWifiUrl.isNotEmpty
                    ? 'Wi-Fi: $daemonWifiUrl'
                    : 'Wi-Fi: Localhost-Only',
                kind: daemonWifiReady ? 'healthy' : 'warning',
              ),
              if (active != null)
                StatusPill(
                  label: meshReachable && meshUrl.isNotEmpty
                      ? '${active.displayName}: $meshUrl'
                      : '${active.displayName}: Disabled',
                  kind: meshReachable ? 'healthy' : 'info',
                ),
            ],
          ),
          const SizedBox(height: 12),
          AccessFlowGraph.fromAccessMode(
            nodes: widget.nodes,
            accessMode: _homeopsMode == 'wifi'
                ? 'wifi_lan'
                : (_homeopsMode == 'domain' ? 'lan_only' : 'tailscale_private'),
            routeStyle: _homeopsMode == 'domain' ? 'subdomain' : 'direct_port',
            targetLabel: 'HomeOps UI',
            targetIcon: Icons.admin_panel_settings_outlined,
            healthCache: {
              if (active != null && _health != null)
                '${active.category}/${active.id}': _health!,
            },
            onProviderUpdated: () {
              if (mounted) unawaited(_refreshAll());
            },
          ),
        ],
      ),
    );
  }

  Widget _buildHomeOpsModeSelector(
    BuildContext context,
    HomeopsPalette? palette,
    Color primary,
  ) {
    const modes = <({String id, String label, IconData icon})>[
      (id: 'mesh', label: 'Private Mesh VPN', icon: Icons.vpn_lock_outlined),
      (id: 'wifi', label: 'Wi-Fi / LAN', icon: Icons.wifi),
      (id: 'domain', label: 'Local Domain / Public HTTPS', icon: Icons.public),
    ];
    return Wrap(
      spacing: 8,
      runSpacing: 8,
      children: [
        for (final m in modes)
          ChoiceChip(
            avatar: Icon(m.icon,
                size: 16,
                color: _homeopsMode == m.id ? primary : palette?.muted),
            label: Text(m.label),
            selected: _homeopsMode == m.id,
            onSelected: (_) => setState(() => _homeopsMode = m.id),
          ),
      ],
    );
  }

  Widget _buildHomeOpsDomainCard(
    BuildContext context,
    HomeopsPalette? palette,
    Color primary,
  ) {
    final isWindows = widget.nodes.status?.os == 'windows' ||
        widget.nodes.preflight?.os == 'windows';
    return SectionCard(
      title: 'HomeOps Local Domain & Public HTTPS',
      subtitle:
          'Configure a local .home.arpa hosts entry or open ports 80/443 when putting HomeOps behind Caddy.',
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          LocalHostsCard(
            hostname: _homeopsHostname(),
            isWindows: isWindows,
            appId: 'homeops',
            hostsStatus: _hostsStatus,
            hostsBusy: _hostsBusy,
            onMutate: _mutateHostsEntry,
          ),
          const SizedBox(height: 12),
          ElevatedPanel(
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Row(
                  children: [
                    Icon(Icons.public, size: 16, color: primary),
                    const SizedBox(width: 6),
                    const Expanded(
                      child: Text(
                        'HomeOps Public HTTPS (Ports 80/443)',
                        style: TextStyle(
                            fontSize: 13, fontWeight: FontWeight.w700),
                      ),
                    ),
                  ],
                ),
                const SizedBox(height: 6),
                Text(
                  'Open ports 80 and 443 in the host firewall when exposing HomeOps UI via reverse proxy.',
                  style: TextStyle(fontSize: 12, color: palette?.muted),
                ),
                const SizedBox(height: 8),
                ApplyFirewallRuleButton(
                  client: widget.nodes.client,
                  ports: const [80, 443],
                  ruleName: 'HomeOps Public HTTPS',
                ),
              ],
            ),
          ),
        ],
      ),
    );
  }
}
