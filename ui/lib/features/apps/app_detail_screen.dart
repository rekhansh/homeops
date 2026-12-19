import 'dart:async';
import 'dart:convert';

import 'package:material_ui/material_ui.dart';
import 'package:web_socket_channel/web_socket_channel.dart';

import '../../core/models/models.dart';
import '../../core/nodes/node_manager.dart';
import '../../core/utils/setup_commands.dart';
import '../../theme/theme_tokens.dart';
import '../../widgets/local_hosts_card.dart';
import '../../widgets/access_flow_graph.dart';
import '../../widgets/access_mode_selector.dart';
import '../../widgets/ui_kit.dart';
import '../../widgets/wifi_setup_card.dart';

class AppDetailScreen extends StatefulWidget {
  const AppDetailScreen({
    super.key,
    required this.nodes,
    required this.app,
    this.initialTab = 0,
  });
  final NodeManager nodes;
  final AppRecord app;
  final int initialTab;

  @override
  State<AppDetailScreen> createState() => _AppDetailScreenState();
}

class _AppDetailScreenState extends State<AppDetailScreen> {
  final List<String> _logs = [];
  WebSocketChannel? _channel;
  StreamSubscription<dynamic>? _sub;

  AppDetail? _detail;
  late AppRecord _record;
  late String _accessMode;
  late String _dnsProviderId;
  late String _certProviderId;
  late String _ingressOverride;
  late String _routeStyle; // direct_port | subdomain | path
  late TextEditingController _subdomainCtrl;
  late TextEditingController _pathPrefixCtrl;
  late TextEditingController _baseDomainCtrl;
  late TextEditingController _composeCtrl;
  late TextEditingController _hostPortCtrl;
  final Map<String, TextEditingController> _envCtrls = {};
  String _logFilter = '';
  bool _busy = false;
  bool _deleteOldDns = true;
  bool _composeDirty = false;
  bool _logsConnected = false;
  String? _logsError;
  bool? _ingressHealthy;
  String _ingressMessage = '';
  String _ingressProviderId = '';
  String _ingressDisplayName = 'Reverse Proxy';
  Map<String, dynamic>? _wifiStatus;
  bool _checkingWifi = false;
  Map<String, dynamic>? _hostsStatus;
  bool _hostsBusy = false;

  @override
  void initState() {
    super.initState();
    _record = widget.app;
    _accessMode = _record.accessMode;
    _dnsProviderId = _record.dnsProviderId;
    _certProviderId = _record.certProviderId;
    _ingressOverride = _record.ingressProviderId;
    _routeStyle = _inferRouteStyle(
      _record.accessMode,
      _record.ingressProviderId,
      _record.pathPrefix,
      _record.baseDomain,
    );
    _subdomainCtrl = TextEditingController(text: _record.subdomain);
    _pathPrefixCtrl = TextEditingController(text: _record.pathPrefix);
    _baseDomainCtrl = TextEditingController(text: _record.baseDomain);
    _composeCtrl = TextEditingController(text: _record.composeYml);
    _hostPortCtrl = TextEditingController(
      text: _record.hostPort > 0 ? '${_record.hostPort}' : '',
    );
    _syncEnvControllers(_record.env);
    _connectLogs(notify: false);
    unawaited(_loadDetail());
    unawaited(_checkIngressHealth());
    unawaited(_refreshWifiStatus());
    unawaited(_refreshHostsStatus());
  }

  String _currentLocalArpaHost() {
    final sub = _subdomainCtrl.text.trim().isNotEmpty ? _subdomainCtrl.text.trim() : _record.id;
    return '$sub.home.arpa';
  }

  Future<void> _refreshHostsStatus([String? hostname]) async {
    final host = hostname ?? _currentLocalArpaHost();
    try {
      final res = await widget.nodes.client.getHostsEntry(host);
      if (!mounted) return;
      setState(() => _hostsStatus = res);
    } catch (_) {}
  }

  Future<void> _mutateHostsEntry(String action, {String ip = '127.0.0.1'}) async {
    final host = _currentLocalArpaHost();
    setState(() => _hostsBusy = true);
    try {
      final res = await widget.nodes.client.updateHostsEntry(
        action: action,
        hostname: host,
        ip: ip,
        appId: _record.id,
      );
      if (!mounted) return;
      setState(() => _hostsStatus = res);
      ScaffoldMessenger.of(context).showSnackBar(
        SnackBar(
          content: Text(
            action == 'remove'
                ? 'Removed $host from hosts file'
                : 'Added $ip $host to hosts file',
          ),
        ),
      );
    } catch (e) {
      if (mounted) {
        showErrorSnackBar(context, 'Hosts update failed', e);
      }
    } finally {
      if (mounted) setState(() => _hostsBusy = false);
    }
  }

  Future<void> _refreshWifiStatus() async {
    if (_checkingWifi) return;
    _checkingWifi = true;
    try {
      final res = await widget.nodes.client.getWifiStatus(
        appId: _record.id,
        port: _record.hostPort,
      );
      if (!mounted) return;
      setState(() {
        _wifiStatus = res;
        _checkingWifi = false;
      });
    } catch (_) {
      if (mounted) {
        setState(() => _checkingWifi = false);
      }
    }
  }

  ProviderMeta? _activeIngressProvider() {
    final preferredId = widget.nodes.status?.routing.ingressId ?? '';
    final enabled = widget.nodes.enabledProvidersIn('ingress');
    if (preferredId.isNotEmpty) {
      final match = enabled.where((p) => p.id == preferredId).firstOrNull;
      if (match != null) return match;
    }
    if (enabled.isNotEmpty) return enabled.first;
    final all = widget.nodes.providers.where((p) => p.category == 'ingress').toList();
    if (preferredId.isNotEmpty) {
      final match = all.where((p) => p.id == preferredId).firstOrNull;
      if (match != null) return match;
    }
    return all.isNotEmpty ? all.first : null;
  }

  Future<void> _checkIngressHealth() async {
    final provider = _activeIngressProvider();
    if (provider == null) return;
    try {
      final res = await widget.nodes.client.verifyProvider('ingress', provider.id);
      if (!mounted) return;
      final state = res['state']?.toString().toLowerCase() ?? '';
      setState(() {
        _ingressProviderId = provider.id;
        _ingressDisplayName = provider.displayName;
        _ingressHealthy = state == 'healthy';
        _ingressMessage = res['message']?.toString() ?? '';
      });
    } catch (_) {}
  }

  void _syncEnvControllers(Map<String, String> env) {
    for (final entry in env.entries) {
      if (entry.key == 'APP_DATA_DIR') continue;
      _envCtrls.putIfAbsent(entry.key, () => TextEditingController(text: entry.value));
    }
  }

  Future<void> _loadDetail() async {
    try {
      final d = await widget.nodes.client.getAppDetail(_record.id);
      if (!mounted) return;
      setState(() {
        _detail = d;
        _record = d.record;
        _accessMode = d.record.accessMode;
        _dnsProviderId = d.record.dnsProviderId;
        _certProviderId = d.record.certProviderId;
        _ingressOverride = d.record.ingressProviderId;
        _routeStyle = _inferRouteStyle(
          d.record.accessMode,
          d.record.ingressProviderId,
          d.record.pathPrefix,
          d.record.baseDomain,
        );
        _subdomainCtrl.text = d.record.subdomain;
        _pathPrefixCtrl.text = d.record.pathPrefix;
        _baseDomainCtrl.text = d.record.baseDomain;
        if (!_composeDirty) {
          _composeCtrl.text = d.record.composeYml;
          _hostPortCtrl.text = d.record.hostPort > 0 ? '${d.record.hostPort}' : '';
        }
        _syncEnvControllers(d.record.env);
      });
    } catch (_) {}
  }

  void _connectLogs({bool notify = true}) {
    _sub?.cancel();
    _channel?.sink.close();
    _logsConnected = true;
    _logsError = null;
    if (notify && mounted) {
      setState(() {});
    }
    _channel = widget.nodes.client.connectLogs(
      widget.app.id,
      tail: widget.nodes.recommendedLogTail,
    );
    _sub = _channel!.stream.listen(
      (raw) {
        if (!mounted) return;
        try {
          final decoded = jsonDecode(raw.toString()) as Map<String, dynamic>;
          setState(() => _logs.add(decoded['line']?.toString() ?? raw.toString()));
        } catch (_) {
          setState(() => _logs.add(raw.toString()));
        }
      },
      onError: (e) {
        if (!mounted) return;
        setState(() {
          _logsConnected = false;
          _logsError = e.toString();
        });
      },
      onDone: () {
        if (!mounted) return;
        setState(() => _logsConnected = false);
      },
    );
  }

  void _copyDebugSnapshot() {
    final endpoints = resolveAppEndpoints(_record, widget.nodes.activeNode.baseUrl);
    final buf = StringBuffer()
      ..writeln('App ID: ${_record.id}')
      ..writeln('Name: ${_record.name}')
      ..writeln('Status: ${_record.status}')
      ..writeln('Access Mode: ${formatAccessMode(_record.accessMode)} (${_record.accessMode})')
      ..writeln('Launch URL: ${endpoints.primaryUrl.isEmpty ? "-" : endpoints.primaryUrl}')
      ..writeln('Configured Route URL: ${endpoints.routeUrl.isEmpty ? "-" : endpoints.routeUrl}')
      ..writeln('Direct URL: ${endpoints.directUrl.isEmpty ? "-" : endpoints.directUrl}')
      ..writeln('Host Port: ${_record.hostPort}')
      ..writeln('Last Error: ${_record.lastError.isEmpty ? "none" : _record.lastError}');
    if (_detail != null && _detail!.containers.isNotEmpty) {
      buf.writeln('Containers:');
      for (final c in _detail!.containers) {
        buf.writeln('  - ${c.name} (${c.image}): state=${c.state} health=${c.health}');
      }
    }
    if (_logs.isNotEmpty) {
      final tail = _logs.length > 40 ? _logs.sublist(_logs.length - 40) : _logs;
      buf.writeln('Recent Logs (${tail.length}):');
      buf.writeln(tail.join('\n'));
    }
    copyToClipboard(context, buf.toString(), message: 'Copied debug snapshot to clipboard');
  }

  Future<void> _runAction(String action) async {
    setState(() => _busy = true);
    try {
      await widget.nodes.client.appAction(_record.id, action);
      await widget.nodes.refreshAll();
      await _loadDetail();
      await _refreshWifiStatus();
      if (mounted) {
        ScaffoldMessenger.of(context).showSnackBar(
          SnackBar(content: Text('${_record.id}: $action completed')),
        );
      }
    } catch (e) {
      if (mounted) {
        showErrorSnackBar(context, '$action failed', e);
      }
    } finally {
      if (mounted) setState(() => _busy = false);
    }
  }

  Future<void> _addEnvVarDialog() async {
    final keyCtrl = TextEditingController();
    final valCtrl = TextEditingController();
    await showDialog<void>(
      context: context,
      builder: (ctx) => AlertDialog(
        title: const Text('Add Environment Variable'),
        content: Column(
          mainAxisSize: MainAxisSize.min,
          children: [
            TextField(controller: keyCtrl, decoration: const InputDecoration(labelText: 'Key (e.g. TZ)')),
            const SizedBox(height: 10),
            TextField(controller: valCtrl, decoration: const InputDecoration(labelText: 'Value')),
          ],
        ),
        actions: [
          TextButton(onPressed: () => Navigator.pop(ctx), child: const Text('Cancel')),
          FilledButton(
            onPressed: () {
              final k = keyCtrl.text.trim();
              if (k.isEmpty) return;
              Navigator.pop(ctx);
              setState(() {
                _envCtrls[k] = TextEditingController(text: valCtrl.text);
              });
            },
            child: const Text('Add'),
          ),
        ],
      ),
    );
  }

  @override
  void dispose() {
    _sub?.cancel();
    _channel?.sink.close();
    _subdomainCtrl.dispose();
    _pathPrefixCtrl.dispose();
    _baseDomainCtrl.dispose();
    _composeCtrl.dispose();
    _hostPortCtrl.dispose();
    for (final c in _envCtrls.values) {
      c.dispose();
    }
    super.dispose();
  }

  String _inferRouteStyle(
    String accessMode,
    String ingressId,
    String pathPrefix,
    String baseDomain,
  ) {
    final defaultIngress = widget.nodes.status?.routing.ingressId ?? '';
    final defaultStyle = widget.nodes.status?.routing.defaultRouteStyle ?? '';
    if (pathPrefix.trim().isNotEmpty) return 'path';
    if (ingressId == 'none' || (ingressId.isEmpty && defaultIngress == 'none' && accessMode == 'tailscale_private')) {
      return 'direct_port';
    }
    if (accessMode == 'tailscale_private' &&
        ingressId.isEmpty &&
        defaultStyle == 'direct_port' &&
        baseDomain.trim().isEmpty) {
      return 'direct_port';
    }
    if (defaultStyle == 'path' && accessMode != 'no_domain' && accessMode != 'wifi_lan') {
      return 'path';
    }
    return 'subdomain';
  }

  String _normalizedPathPrefix() {
    final clean = _pathPrefixCtrl.text.trim().replaceAll(RegExp(r'^/+|/+$'), '');
    return clean.isEmpty ? '' : '/$clean';
  }

  ({String url, String warning, String effectiveDomain}) _routePreviewInfo(AppEndpoints endpoints) {
    final baseOverride = _baseDomainCtrl.text.trim();
    final effectiveDomain = baseOverride.isNotEmpty
        ? baseOverride
        : (_dnsProviderId == 'none'
            ? ''
            : (_dnsProviderId.isNotEmpty
                ? widget.nodes.domainForDnsProvider(_dnsProviderId)
                : widget.nodes.activeBaseDomain));
    final sub = _subdomainCtrl.text.trim().isNotEmpty ? _subdomainCtrl.text.trim() : _record.id;
    final path = _routeStyle == 'path'
        ? (_normalizedPathPrefix().isNotEmpty ? _normalizedPathPrefix() : '/${_record.id}')
        : '';
    final directFallback = endpoints.directUrl.isNotEmpty
        ? endpoints.directUrl
        : 'http://<host-ip>:${_record.hostPort > 0 ? _record.hostPort : 80}';
    final scheme = _certProviderId == 'none' ? 'http' : 'https';

    switch (_accessMode) {
      case 'no_domain':
        return (url: directFallback, warning: '', effectiveDomain: '');
      case 'wifi_lan':
        final wifiUrl = _wifiStatus?['wifiUrl']?.toString() ?? '';
        final preview = wifiUrl.isNotEmpty
            ? wifiUrl
            : (_record.url.startsWith('http://') &&
                    !_record.url.contains('127.0.0.1') &&
                    !_record.url.contains('localhost')
                ? _record.url
                : 'http://<wifi-lan-ip>:${_record.hostPort > 0 ? _record.hostPort : 80}');
        final lanReady = _wifiStatus?['lanReachable'] == true;
        final warning = (_wifiStatus != null && !lanReady)
            ? 'Wi-Fi IP port is not listening yet — click Save Access & Route to activate the automatic Wi-Fi LAN bridge, and allow port ${_record.hostPort} in Windows Firewall.'
            : '';
        return (url: preview, warning: warning, effectiveDomain: '');
      case 'tailscale_private':
        final hasRemote = widget.nodes.enabledProvidersIn('remote_access').isNotEmpty;
        if (_routeStyle == 'direct_port' && effectiveDomain.isEmpty) {
          final p = _record.hostPort > 0 ? _record.hostPort : 80;
          final warning = hasRemote
              ? ''
              : 'No Remote Access provider is enabled yet. Enable one on the Remote Access page.';
          return (url: 'http://<mesh-host>:$p', warning: warning, effectiveDomain: '');
        }
        final url = path.isNotEmpty
            ? (effectiveDomain.isNotEmpty
                ? '$scheme://$effectiveDomain$path'
                : '$scheme://<mesh-host>$path')
            : (effectiveDomain.isNotEmpty
                ? '$scheme://$sub.$effectiveDomain'
                : '$scheme://<node>.<tailnet>.ts.net');
        final warning = hasRemote
            ? ''
            : 'No Remote Access provider is enabled yet. Enable one on the Remote Access page.';
        return (url: url, warning: warning, effectiveDomain: effectiveDomain);
      case 'public':
        final pubIp = widget.nodes.status?.routing.publicIp ?? '';
        final hasDns = _dnsProviderId == 'none'
            ? false
            : (_dnsProviderId.isNotEmpty || widget.nodes.enabledProvidersIn('dns').isNotEmpty);
        if (effectiveDomain.isEmpty) {
          return (
            url: 'Configure a DNS Base Domain below (or in Providers)',
            warning: 'Public HTTPS requires a configured domain (Cloudflare / Route 53).',
            effectiveDomain: '',
          );
        }
        final activeIngress = _ingressOverride.isNotEmpty
            ? _ingressOverride
            : (widget.nodes.status?.routing.ingressId ?? '');
        final activeDns = _dnsProviderId == 'none'
            ? ''
            : (_dnsProviderId.isNotEmpty
                ? _dnsProviderId
                : (widget.nodes.status?.routing.dnsProviderId ?? ''));
        final isPublicTunnel = activeIngress == 'cloudflared';
        final isCloudflare = isPublicTunnel || activeDns == 'cloudflare';
        final fqdnParts = effectiveDomain.split('.').where((s) => s.isNotEmpty).toList();
        var warning = '';
        if (!isPublicTunnel && hasDns && pubIp.isEmpty) {
          warning = 'Public IPv4 is not set yet in Access & Routing → Default App Access (needed to create the public DNS A record).';
        } else if (isPublicTunnel && path.isNotEmpty) {
          warning = 'Cloudflare Tunnel forwards $path without stripping it — apps without base-path support (e.g. Uptime Kuma) will return 404. Use a 1-level subdomain instead.';
        } else if (isCloudflare && scheme == 'https' && path.isEmpty && fqdnParts.length >= 3) {
          final rootHint = fqdnParts.sublist(fqdnParts.length - 2).join('.');
          final prefixHint = fqdnParts.sublist(0, fqdnParts.length - 2).join('-');
          warning = 'Cloudflare Free Universal SSL only covers *.$rootHint (1 subdomain level), so https://$sub.$effectiveDomain requires paid Advanced Certificate Manager. For free HTTPS, set Base Domain to $rootHint and Subdomain to $prefixHint-$sub.';
        }
        return (
          url: path.isNotEmpty ? '$scheme://$effectiveDomain$path' : '$scheme://$sub.$effectiveDomain',
          warning: warning,
          effectiveDomain: effectiveDomain,
        );
      case 'lan_only':
      default:
        final dom = effectiveDomain.isNotEmpty ? effectiveDomain : 'home.arpa';
        final warning = effectiveDomain.isEmpty && endpoints.directUrl.isNotEmpty
            ? 'Domain $dom requires Caddy + local DNS; direct port (${endpoints.directUrl}) always remains reachable locally.'
            : '';
        return (
          url: path.isNotEmpty ? '$scheme://$dom$path' : '$scheme://$sub.$dom',
          warning: warning,
          effectiveDomain: effectiveDomain,
        );
    }
  }

  Future<void> _saveRouteSettings() async {
    if (_accessMode == 'public' && _record.accessMode != 'public') {
      final confirmed = await confirmPublicExposureDialog(
        context,
        _record.name.isNotEmpty ? _record.name : _record.id,
        confirmLabel: 'Expose Publicly',
      );
      if (!confirmed || !mounted) return;
    }

    final nextIngress = _routeStyle == 'direct_port'
        ? 'none'
        : (_ingressOverride == 'none' ? '' : _ingressOverride);
    final nextPath = _routeStyle == 'path'
        ? (_normalizedPathPrefix().isNotEmpty ? _normalizedPathPrefix() : '/${_record.id}')
        : '';

    int? nextHostPort;
    if (_record.isHostPort) {
      final parsedPort = int.tryParse(_hostPortCtrl.text.trim());
      if (parsedPort == null || parsedPort < 1 || parsedPort > 65535) {
        ScaffoldMessenger.of(context).showSnackBar(
          const SnackBar(content: Text('Local Port must be between 1 and 65535')),
        );
        return;
      }
      nextHostPort = parsedPort;
    }

    setState(() => _busy = true);
    try {
      await widget.nodes.client.patchApp(
        _record.id,
        accessMode: _accessMode,
        subdomain: _subdomainCtrl.text.trim(),
        pathPrefix: nextPath,
        baseDomain: _baseDomainCtrl.text.trim(),
        dnsProviderId: _dnsProviderId,
        certProviderId: _certProviderId,
        ingressProviderId: nextIngress,
        hostPort: nextHostPort,
        cleanupOldDns: _deleteOldDns,
      );
      await widget.nodes.refreshAll();
      await _loadDetail();
      await _refreshWifiStatus();
      if (mounted) {
        ScaffoldMessenger.of(context).showSnackBar(
          SnackBar(content: Text('Access & route updated (${formatAccessMode(_accessMode)})')),
        );
      }
    } catch (e) {
      if (mounted) {
        showErrorSnackBar(context, 'Route update failed', e);
      }
    } finally {
      if (mounted) setState(() => _busy = false);
    }
  }

  @override
  Widget build(BuildContext context) {
    final palette = Theme.of(context).extension<HomeopsPalette>();
    final visibleLogs = _logFilter.isEmpty
        ? _logs
        : _logs.where((l) => l.toLowerCase().contains(_logFilter.toLowerCase())).toList();

    final endpoints = resolveAppEndpoints(_record, widget.nodes.activeNode.baseUrl);
    final routePreview = _routePreviewInfo(endpoints);

    return DefaultTabController(
      length: 4,
      initialIndex: widget.initialTab.clamp(0, 3),
      child: Scaffold(
        appBar: AppBar(
          title: Text(_record.name.isNotEmpty ? _record.name : _record.id),
          actions: [
            if (endpoints.hasLaunchableUrl)
              Padding(
                padding: const EdgeInsets.only(right: 4),
                child: FilledButton.tonalIcon(
                  onPressed: () => openAppUrl(context, endpoints.primaryUrl),
                  icon: const Icon(Icons.open_in_new, size: 16),
                  label: const Text('Launch'),
                ),
              ),
            IconButton(
              tooltip: 'Copy Debug Snapshot',
              onPressed: _copyDebugSnapshot,
              icon: const Icon(Icons.bug_report_outlined),
            ),
            IconButton(
              tooltip: 'Refresh status & stats',
              onPressed: _loadDetail,
              icon: const Icon(Icons.refresh),
            ),
          ],
          bottom: TabBar(
            isScrollable: MediaQuery.sizeOf(context).width < 600,
            tabs: const [
              Tab(text: 'Overview'),
              Tab(text: 'Live Logs'),
              Tab(text: 'Access & Route'),
              Tab(text: 'Env & Compose'),
            ],
          ),
        ),
        body: TabBarView(
          children: [
            // Tab 1: Overview, Stats, Containers & Controls
            ListView(
              padding: const EdgeInsets.all(20),
              children: [
                Card(
                  child: Padding(
                    padding: const EdgeInsets.all(18),
                    child: Column(
                      crossAxisAlignment: CrossAxisAlignment.start,
                      children: [
                        Row(
                          children: [
                            AppIconBadge(appId: _record.id, size: 44),
                            const SizedBox(width: 12),
                            Expanded(
                              child: Column(
                                crossAxisAlignment: CrossAxisAlignment.start,
                                children: [
                                  Text(
                                    _record.name.isNotEmpty ? _record.name : _record.id,
                                    style: Theme.of(context).textTheme.titleMedium?.copyWith(fontWeight: FontWeight.w700),
                                  ),
                                  const SizedBox(height: 2),
                                  Text(
                                    _record.isHostPort
                                        ? 'Local Port • ${_record.hostPort}'
                                        : 'Version ${_record.version}${_record.hostPort > 0 ? ' • Port ${_record.hostPort}' : ''}',
                                    style: TextStyle(fontSize: 12, color: palette?.muted),
                                  ),
                                ],
                              ),
                            ),
                            StatusPill.fromStatus(_record.status),
                          ],
                        ),
                        const SizedBox(height: 12),
                        Text('Access Mode: ${formatAccessMode(_record.accessMode)}'),
                        if (endpoints.hasLaunchableUrl) ...[
                          const SizedBox(height: 8),
                          Row(
                            children: [
                              Expanded(
                                child: SelectableText(
                                  'Endpoint: ${endpoints.primaryUrl}',
                                  style: TextStyle(fontFamily: palette?.monoFont, fontSize: 13),
                                ),
                              ),
                              IconButton(
                                tooltip: 'Open in browser',
                                icon: const Icon(Icons.open_in_new, size: 17),
                                onPressed: () => openAppUrl(context, endpoints.primaryUrl),
                              ),
                              IconButton(
                                tooltip: 'Copy URL',
                                icon: const Icon(Icons.copy, size: 17),
                                onPressed: () => copyToClipboard(
                                  context,
                                  endpoints.primaryUrl,
                                  message: 'Copied ${endpoints.primaryUrl}',
                                ),
                              ),
                            ],
                          ),
                        ],
                        if (endpoints.isLocalArpaFallback && endpoints.routeUrl.isNotEmpty) ...[
                          const SizedBox(height: 4),
                          Row(
                            children: [
                              Expanded(
                                child: SelectableText(
                                  'Proxy Route: ${endpoints.routeUrl} (requires local Caddy + *.home.arpa DNS)',
                                  style: TextStyle(fontSize: 12, color: palette?.muted),
                                ),
                              ),
                              IconButton(
                                tooltip: 'Copy proxy route',
                                icon: const Icon(Icons.copy, size: 15),
                                onPressed: () => copyToClipboard(
                                  context,
                                  endpoints.routeUrl,
                                  message: 'Copied ${endpoints.routeUrl}',
                                ),
                              ),
                            ],
                          ),
                        ],
                        if (_detail != null) ...[
                          const SizedBox(height: 10),
                          Text(
                            'CPU: ${_detail!.cpuPercent.toStringAsFixed(1)}% • Memory: ${_detail!.memoryMB.toStringAsFixed(1)} MB',
                            style: TextStyle(color: palette?.muted, fontSize: 13),
                          ),
                        ],
                        if (_record.lastError.isNotEmpty) ...[
                          const SizedBox(height: 12),
                          CopyableErrorBanner(
                            message: _record.lastError,
                            onDismiss: _busy ? null : () => _runAction('clear_error'),
                          ),
                        ],
                      ],
                    ),
                  ),
                ),
                const SizedBox(height: 16),
                Wrap(
                  spacing: 10,
                  runSpacing: 10,
                  children: [
                    FilledButton.tonal(
                      onPressed: _busy ? null : () => _runAction('start'),
                      child: const Text('Start'),
                    ),
                    FilledButton.tonal(
                      onPressed: _busy ? null : () => _runAction('stop'),
                      child: const Text('Stop'),
                    ),
                    FilledButton.tonal(
                      onPressed: _busy ? null : () => _runAction('restart'),
                      child: const Text('Restart'),
                    ),
                    if (!_record.isHostPort) ...[
                      FilledButton.tonal(
                        onPressed: _busy ? null : () => _runAction('update'),
                        child: const Text('Update'),
                      ),
                      FilledButton.tonal(
                        onPressed: _busy ? null : () => _runAction('rollback'),
                        child: const Text('Rollback'),
                      ),
                    ],
                  ],
                ),
                if (_detail != null && _detail!.containers.isNotEmpty) ...[
                  const SizedBox(height: 20),
                  Card(
                    child: Padding(
                      padding: const EdgeInsets.all(18),
                      child: Column(
                        crossAxisAlignment: CrossAxisAlignment.start,
                        children: [
                          Text('Containers', style: Theme.of(context).textTheme.titleMedium),
                          const SizedBox(height: 10),
                          ..._detail!.containers.map(
                            (c) => ListTile(
                              contentPadding: EdgeInsets.zero,
                              leading: StatusPill.fromStatus(c.state),
                              title: Text(c.name),
                              subtitle: Text(c.image),
                              trailing: c.health.isNotEmpty ? StatusPill.fromStatus(c.health) : null,
                            ),
                          ),
                        ],
                      ),
                    ),
                  ),
                ],
              ],
            ),

            // Tab 2: Live Logs
            Padding(
              padding: const EdgeInsets.all(20),
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.stretch,
                children: [
                  Wrap(
                    spacing: 8,
                    runSpacing: 8,
                    crossAxisAlignment: WrapCrossAlignment.center,
                    children: [
                      SizedBox(
                        width: 240,
                        child: TextField(
                          decoration: const InputDecoration(
                            hintText: 'Filter log lines...',
                            prefixIcon: Icon(Icons.search, size: 18),
                            isDense: true,
                          ),
                          onChanged: (v) => setState(() => _logFilter = v.trim()),
                        ),
                      ),
                      StatusPill(
                        label: _logsConnected ? 'Stream live' : 'Stream closed',
                        kind: _logsConnected ? 'healthy' : 'warning',
                      ),
                      OutlinedButton.icon(
                        onPressed: _connectLogs,
                        icon: const Icon(Icons.sync, size: 16),
                        label: const Text('Reconnect'),
                      ),
                      OutlinedButton.icon(
                        onPressed: visibleLogs.isEmpty
                            ? null
                            : () => copyToClipboard(
                                  context,
                                  visibleLogs.join('\n'),
                                  message: 'Logs copied to clipboard',
                                ),
                        icon: const Icon(Icons.copy, size: 16),
                        label: const Text('Copy Logs'),
                      ),
                      OutlinedButton.icon(
                        onPressed: () => setState(() => _logs.clear()),
                        icon: const Icon(Icons.clear_all, size: 18),
                        label: const Text('Clear'),
                      ),
                    ],
                  ),
                  if (_logsError != null) ...[
                    const SizedBox(height: 10),
                    CopyableErrorBanner(message: 'Log stream error: $_logsError'),
                  ],
                  const SizedBox(height: 12),
                  Expanded(
                    child: Container(
                      padding: const EdgeInsets.all(14),
                      decoration: BoxDecoration(
                        color: const Color(0xFF05070B),
                        borderRadius: BorderRadius.circular(10),
                        border: Border.all(color: Theme.of(context).dividerColor),
                      ),
                      child: visibleLogs.isEmpty
                          ? const Text('Waiting for log output...', style: TextStyle(color: Colors.grey))
                          : ListView.builder(
                              itemCount: visibleLogs.length,
                              itemBuilder: (_, i) => SelectableText(
                                visibleLogs[i],
                                style: TextStyle(
                                  fontFamily: palette?.monoFont ?? 'monospace',
                                  fontFamilyFallback: const ['Consolas', 'Courier New', 'monospace'],
                                  fontSize: 12,
                                  color: const Color(0xFFCBD5E1),
                                ),
                              ),
                            ),
                    ),
                  ),
                ],
              ),
            ),

            // Tab 3: Access & Route
            ListView(
              padding: const EdgeInsets.all(20),
              children: [
                Card(
                  child: Padding(
                    padding: const EdgeInsets.all(18),
                    child: Column(
                      crossAxisAlignment: CrossAxisAlignment.stretch,
                      children: [
                        Text(
                          '1. Who can access this app?',
                          style: Theme.of(context).textTheme.titleMedium,
                        ),
                        const SizedBox(height: 4),
                        Text(
                          'Choose exposure per app while keeping the rest of your homelab private.',
                          style: TextStyle(fontSize: 12.5, color: palette?.muted),
                        ),
                        const SizedBox(height: 12),
                        AccessModeSelector(
                          selectedId: _accessMode,
                          onSelected: (id) => setState(() {
                            _accessMode = id;
                            if (_accessMode != 'tailscale_private' &&
                                _routeStyle == 'direct_port') {
                              _routeStyle = 'subdomain';
                              _ingressOverride = '';
                            }
                          }),
                        ),
                        const SizedBox(height: 20),
                        Text(
                          '2. Address & Endpoint Preview',
                          style: Theme.of(context).textTheme.titleMedium,
                        ),
                        const SizedBox(height: 10),
                        Container(
                          padding: const EdgeInsets.all(14),
                          decoration: BoxDecoration(
                            color: (_accessMode == 'public'
                                    ? (palette?.warning ?? Colors.amber)
                                    : Theme.of(context).colorScheme.primary)
                                .withValues(alpha: 0.08),
                            borderRadius: BorderRadius.circular(10),
                            border: Border.all(
                              color: (_accessMode == 'public'
                                      ? (palette?.warning ?? Colors.amber)
                                      : Theme.of(context).colorScheme.primary)
                                  .withValues(alpha: 0.3),
                            ),
                          ),
                          child: Column(
                            crossAxisAlignment: CrossAxisAlignment.start,
                            children: [
                              Text(
                                'Resulting URL (${formatAccessMode(_accessMode)})',
                                style: TextStyle(fontSize: 11.5, color: palette?.muted, fontWeight: FontWeight.w600),
                              ),
                              const SizedBox(height: 4),
                              SelectableText(
                                routePreview.url,
                                style: TextStyle(
                                  fontFamily: palette?.monoFont ?? 'monospace',
                                  fontSize: 13.5,
                                  fontWeight: FontWeight.w700,
                                  color: _accessMode == 'public'
                                      ? (palette?.warning ?? Colors.amber)
                                      : Theme.of(context).colorScheme.primary,
                                ),
                              ),
                              const SizedBox(height: 10),
                              AccessFlowGraph.fromAccessMode(
                                nodes: widget.nodes,
                                accessMode: _accessMode,
                                routeStyle: _routeStyle,
                                dnsOverride: _dnsProviderId,
                                ingressOverride: _ingressOverride,
                                certOverride: _certProviderId,
                                targetLabel: _record.name,
                                stageOptions: {
                                  'dns': [
                                    const (id: '', label: 'Use Node Default'),
                                    const (id: 'none', label: 'No External DNS'),
                                    for (final p in widget.nodes.providers.where((p) => p.category == 'dns'))
                                      (id: p.id, label: p.displayName),
                                  ],
                                  'ingress': [
                                    const (id: '', label: 'Use Node Default'),
                                    const (id: 'none', label: 'Direct Port (Skip Proxy)'),
                                    for (final p in widget.nodes.providers.where((p) => p.category == 'ingress'))
                                      (id: p.id, label: p.displayName),
                                  ],
                                  'cert': [
                                    const (id: '', label: 'Auto (based on access mode)'),
                                    const (id: 'none', label: 'Disable TLS (HTTP only)'),
                                    for (final p in widget.nodes.providers.where((p) => p.category == 'cert'))
                                      (id: p.id, label: p.displayName),
                                  ],
                                },
                                onSelectStage: (cat, val) => setState(() {
                                  switch (cat) {
                                    case 'dns':
                                      _dnsProviderId = val;
                                    case 'ingress':
                                      _ingressOverride = val;
                                      if (val == 'none') {
                                        _routeStyle = 'direct_port';
                                      } else if (_routeStyle == 'direct_port') {
                                        _routeStyle = 'subdomain';
                                      }
                                    case 'cert':
                                      _certProviderId = val;
                                  }
                                }),
                                onProviderUpdated: () {
                                  if (mounted) unawaited(_loadDetail());
                                },
                              ),
                              if (routePreview.warning.isNotEmpty) ...[
                                const SizedBox(height: 6),
                                Text(
                                  routePreview.warning,
                                  style: TextStyle(fontSize: 12, color: palette?.muted),
                                ),
                              ],
                              if (_accessMode != 'no_domain' &&
                                  _accessMode != 'wifi_lan' &&
                                  _routeStyle != 'direct_port' &&
                                  _ingressHealthy == false) ...[
                                const SizedBox(height: 10),
                                Container(
                                  padding: const EdgeInsets.all(10),
                                  decoration: BoxDecoration(
                                    color: (palette?.warning ?? Colors.amber).withValues(alpha: 0.12),
                                    borderRadius: BorderRadius.circular(8),
                                    border: Border.all(
                                      color: (palette?.warning ?? Colors.amber).withValues(alpha: 0.35),
                                    ),
                                  ),
                                  child: Column(
                                    crossAxisAlignment: CrossAxisAlignment.start,
                                    children: [
                                      Text(
                                        '$_ingressDisplayName is not running on this node',
                                        style: TextStyle(
                                          fontSize: 12.5,
                                          fontWeight: FontWeight.w700,
                                          color: palette?.warning ?? Colors.amber,
                                        ),
                                      ),
                                      const SizedBox(height: 4),
                                      Text(
                                        _ingressMessage.isNotEmpty
                                            ? '$_ingressMessage\nWithout $_ingressDisplayName running on ports 80/443 and local DNS/hosts setup, domain URLs will not open in your browser.'
                                            : 'Without $_ingressDisplayName running on ports 80/443 and local DNS/hosts setup, domain URLs will not open in your browser.',
                                        style: TextStyle(fontSize: 12, color: palette?.muted),
                                      ),
                                      const SizedBox(height: 8),
                                      Wrap(
                                        spacing: 8,
                                        runSpacing: 6,
                                        children: [
                                          if (endpoints.directUrl.isNotEmpty)
                                            FilledButton.tonalIcon(
                                              onPressed: () => setState(() => _accessMode = 'no_domain'),
                                              icon: const Icon(Icons.lan_outlined, size: 15),
                                              label: Text('Use Direct Port (${endpoints.directUrl})'),
                                            ),
                                          if (_ingressProviderId == 'caddy' &&
                                              (widget.nodes.status?.dataRoot ?? '').isNotEmpty)
                                            OutlinedButton.icon(
                                              onPressed: () {
                                                copyToClipboard(
                                                  context,
                                                  PlatformSetupCommands.caddyRunCommand(
                                                    dataRoot: widget.nodes.status!.dataRoot,
                                                    isWindows: widget.nodes.osPathSep == r'\',
                                                  ),
                                                  message: 'Copied Caddy run command',
                                                );
                                              },
                                              icon: const Icon(Icons.copy, size: 15),
                                              label: const Text('Copy Caddy Command'),
                                            ),
                                        ],
                                      ),
                                    ],
                                  ),
                                ),
                              ],
                              if (_accessMode == 'lan_only' && routePreview.effectiveDomain.isEmpty) ...[
                                const SizedBox(height: 10),
                                _buildHostsHelpCard(context, palette),
                              ],
                            ],
                          ),
                        ),
                        if (_record.isHostPort) ...[
                          const SizedBox(height: 12),
                          TextField(
                            controller: _hostPortCtrl,
                            keyboardType: TextInputType.number,
                            decoration: const InputDecoration(
                              labelText: 'Local Host Port',
                              hintText: '3000',
                              helperText: 'HomeOps proxies 127.0.0.1:<port> on this PC to the configured route.',
                            ),
                          ),
                        ],
                        if (_accessMode == 'wifi_lan') ...[
                          const SizedBox(height: 12),
                          _buildWifiAccessCard(context, palette),
                        ],
                        if (_accessMode != 'no_domain' && _accessMode != 'wifi_lan') ...[
                          const SizedBox(height: 14),
                          Wrap(
                            spacing: 8,
                            runSpacing: 8,
                            crossAxisAlignment: WrapCrossAlignment.center,
                            children: [
                              const Text(
                                'Route Style:',
                                style: TextStyle(fontSize: 13, fontWeight: FontWeight.w600),
                              ),
                              if (_accessMode == 'tailscale_private')
                                ChoiceChip(
                                  label: const Text('Direct Port (No Caddy)'),
                                  selected: _routeStyle == 'direct_port',
                                  onSelected: (_) => setState(() {
                                    _routeStyle = 'direct_port';
                                    _ingressOverride = 'none';
                                  }),
                                ),
                              ChoiceChip(
                                label: const Text('DNS Name (Subdomain)'),
                                selected: _routeStyle == 'subdomain',
                                onSelected: (_) => setState(() {
                                  _routeStyle = 'subdomain';
                                  if (_ingressOverride == 'none') _ingressOverride = '';
                                }),
                              ),
                              ChoiceChip(
                                label: Text(
                                  _record.supportsPathRouting
                                      ? 'URL Path (/app)'
                                      : 'URL Path (Not Supported)',
                                ),
                                selected: _routeStyle == 'path',
                                onSelected: _record.supportsPathRouting
                                    ? (_) => setState(() {
                                          _routeStyle = 'path';
                                          if (_ingressOverride == 'none') _ingressOverride = '';
                                          if (_pathPrefixCtrl.text.trim().isEmpty) {
                                            _pathPrefixCtrl.text = '/${_record.id}';
                                          }
                                        })
                                    : null,
                              ),
                            ],
                          ),
                          if (!_record.supportsPathRouting) ...[
                            const SizedBox(height: 8),
                            RouteSupportNote(
                              appName: _record.name.isNotEmpty ? _record.name : _record.id,
                              supportsPathRouting: _record.supportsPathRouting,
                            ),
                          ],
                          if (_routeStyle == 'subdomain') ...[
                            const SizedBox(height: 12),
                            TextField(
                              controller: _subdomainCtrl,
                              onChanged: (_) => setState(() {}),
                              decoration: InputDecoration(
                                labelText: 'Subdomain',
                                hintText: _record.id,
                                suffixText: '.${routePreview.effectiveDomain.isNotEmpty ? routePreview.effectiveDomain : (_accessMode == 'tailscale_private' ? '<mesh-host>' : 'home.arpa')}',
                              ),
                            ),
                          ] else if (_routeStyle == 'path') ...[
                            const SizedBox(height: 12),
                            TextField(
                              controller: _pathPrefixCtrl,
                              onChanged: (_) => setState(() {}),
                              decoration: InputDecoration(
                                labelText: 'URL Path Prefix',
                                hintText: _record.id,
                                prefixText: () {
                                  final domain = routePreview.effectiveDomain.isNotEmpty
                                      ? routePreview.effectiveDomain
                                      : (_accessMode == 'tailscale_private' ? '<mesh-host>' : 'home.arpa');
                                  return _pathPrefixCtrl.text.trimLeft().startsWith('/')
                                      ? domain
                                      : '$domain/';
                                }(),
                              ),
                            ),
                          ],
                          if (_routeStyle != 'direct_port') ...[
                            const SizedBox(height: 10),
                            TextField(
                              controller: _baseDomainCtrl,
                              onChanged: (_) => setState(() {}),
                              decoration: const InputDecoration(
                                labelText: 'DNS Base Domain (optional)',
                                hintText: 'e.g. home.arpa or lab.yourdomain.com',
                                isDense: true,
                              ),
                            ),
                          ],
                          const SizedBox(height: 10),
                          ExpansionTile(
                            tilePadding: EdgeInsets.zero,
                            title: const Text(
                              'Advanced: DNS, Proxy & TLS Overrides',
                              style: TextStyle(fontSize: 13.5, fontWeight: FontWeight.w600),
                            ),
                            subtitle: Text(
                              'Active default domain: ${widget.nodes.activeBaseDomain.isNotEmpty ? widget.nodes.activeBaseDomain : 'None (local)'}',
                              style: TextStyle(fontSize: 12, color: palette?.muted),
                            ),
                            children: [
                              const SizedBox(height: 6),
                              DropdownButtonFormField<String>(
                                initialValue: (_ingressOverride == '' ||
                                        _ingressOverride == 'none' ||
                                        widget.nodes.providers.any((p) =>
                                            p.category == 'ingress' && p.id == _ingressOverride))
                                    ? _ingressOverride
                                    : '',
                                decoration: const InputDecoration(labelText: 'Reverse Proxy / Tunnel', isDense: true),
                                items: [
                                  const DropdownMenuItem(value: '', child: Text('Use Node Default')),
                                  const DropdownMenuItem(value: 'none', child: Text('Direct Port (Skip Proxy)')),
                                  ...widget.nodes.providers
                                      .where((p) => p.category == 'ingress')
                                      .map((p) => DropdownMenuItem(value: p.id, child: Text(p.displayName))),
                                ],
                                onChanged: (v) {
                                  if (v != null) {
                                    setState(() {
                                      _ingressOverride = v;
                                      if (v == 'none') {
                                        _routeStyle = 'direct_port';
                                      } else if (_routeStyle == 'direct_port') {
                                        _routeStyle = 'subdomain';
                                      }
                                    });
                                  }
                                },
                              ),
                              const SizedBox(height: 10),
                              DropdownButtonFormField<String>(
                                initialValue: (_dnsProviderId == '' ||
                                        _dnsProviderId == 'none' ||
                                        widget.nodes.enabledProvidersIn('dns').any((p) => p.id == _dnsProviderId))
                                    ? _dnsProviderId
                                    : '',
                                decoration: const InputDecoration(labelText: 'DNS Provider', isDense: true),
                                items: [
                                  const DropdownMenuItem(value: '', child: Text('Use Node Default')),
                                  const DropdownMenuItem(value: 'none', child: Text('No External DNS')),
                                  ...widget.nodes.enabledProvidersIn('dns').map(
                                        (p) => DropdownMenuItem(value: p.id, child: Text(p.displayName)),
                                      ),
                                ],
                                onChanged: (v) {
                                  if (v != null) setState(() => _dnsProviderId = v);
                                },
                              ),
                              const SizedBox(height: 10),
                              DropdownButtonFormField<String>(
                                initialValue: (_certProviderId == '' ||
                                        _certProviderId == 'none' ||
                                        widget.nodes.enabledProvidersIn('cert').any((p) => p.id == _certProviderId))
                                    ? _certProviderId
                                    : '',
                                decoration: const InputDecoration(labelText: 'TLS Certificate Provider', isDense: true),
                                items: [
                                  const DropdownMenuItem(value: '', child: Text('Auto (based on access mode)')),
                                  const DropdownMenuItem(value: 'none', child: Text('Disable TLS (HTTP only)')),
                                  ...widget.nodes.enabledProvidersIn('cert').map(
                                        (p) => DropdownMenuItem(value: p.id, child: Text(p.displayName)),
                                      ),
                                ],
                                onChanged: (v) {
                                  if (v != null) setState(() => _certProviderId = v);
                                },
                              ),
                              const SizedBox(height: 8),
                            ],
                          ),
                        ],
                        if (_accessMode != 'no_domain' &&
                            _accessMode != 'wifi_lan') ...[
                          const SizedBox(height: 12),
                          CheckboxListTile(
                            value: _deleteOldDns,
                            onChanged: _busy
                                ? null
                                : (v) => setState(
                                    () => _deleteOldDns = v ?? true),
                            dense: true,
                            contentPadding: EdgeInsets.zero,
                            controlAffinity: ListTileControlAffinity.leading,
                            title: const Text(
                              'Delete old DNS record when route hostname changes',
                              style: TextStyle(fontSize: 13),
                            ),
                          ),
                        ],
                        const SizedBox(height: 16),
                        Align(
                          alignment: Alignment.centerRight,
                          child: FilledButton.icon(
                            onPressed: _busy ? null : _saveRouteSettings,
                            icon: const Icon(Icons.check, size: 17),
                            label: const Text('Save Access & Route'),
                          ),
                        ),
                      ],
                    ),
                  ),
                ),
              ],
            ),

            // Tab 4: Env & Compose
            if (_record.isHostPort)
              ListView(
                padding: const EdgeInsets.all(20),
                children: [
                  Card(
                    child: Padding(
                      padding: const EdgeInsets.all(18),
                      child: Column(
                        crossAxisAlignment: CrossAxisAlignment.start,
                        children: [
                          Row(
                            children: [
                              const Icon(Icons.lan_outlined, size: 20),
                              const SizedBox(width: 8),
                              Text(
                                'Local Host Port Service',
                                style: Theme.of(context).textTheme.titleMedium,
                              ),
                            ],
                          ),
                          const SizedBox(height: 8),
                          Text(
                            'This entry exposes a custom process running on 127.0.0.1:${_record.hostPort} on this PC. '
                            'It is not managed by Docker Compose, so environment variables and Compose YAML do not apply. '
                            'You can change the upstream port or routing mode in the Access & Route tab.',
                            style: TextStyle(fontSize: 13, color: palette?.muted),
                          ),
                        ],
                      ),
                    ),
                  ),
                ],
              )
            else
              ListView(
              padding: const EdgeInsets.all(20),
              children: [
                Card(
                  child: Padding(
                    padding: const EdgeInsets.all(18),
                    child: Column(
                      crossAxisAlignment: CrossAxisAlignment.stretch,
                      children: [
                        Wrap(
                          spacing: 10,
                          runSpacing: 8,
                          alignment: WrapAlignment.spaceBetween,
                          crossAxisAlignment: WrapCrossAlignment.center,
                          children: [
                            Text('Environment Variables', style: Theme.of(context).textTheme.titleMedium),
                            OutlinedButton.icon(
                              onPressed: _addEnvVarDialog,
                              icon: const Icon(Icons.add, size: 16),
                              label: const Text('Add Variable'),
                            ),
                          ],
                        ),
                        const SizedBox(height: 10),
                        if (_envCtrls.isEmpty)
                          Text('No custom environment variables configured.', style: TextStyle(color: palette?.muted))
                        else
                          ..._envCtrls.entries.map(
                            (entry) => Padding(
                              padding: const EdgeInsets.only(bottom: 10),
                              child: TextField(
                                controller: entry.value,
                                decoration: InputDecoration(labelText: entry.key),
                              ),
                            ),
                          ),
                        const SizedBox(height: 14),
                        Align(
                          alignment: Alignment.centerRight,
                          child: FilledButton(
                            onPressed: _busy
                                ? null
                                : () async {
                                    setState(() => _busy = true);
                                    try {
                                      final updatedEnv = _envCtrls.map((k, c) => MapEntry(k, c.text));
                                      await widget.nodes.client.patchApp(
                                        _record.id,
                                        env: updatedEnv,
                                      );
                                      await widget.nodes.refreshAll();
                                      await _loadDetail();
                                      if (context.mounted) {
                                        ScaffoldMessenger.of(context).showSnackBar(
                                          const SnackBar(content: Text('Environment variables updated')),
                                        );
                                      }
                                    } catch (e) {
                                      if (context.mounted) {
                                        showErrorSnackBar(context, 'Update failed', e);
                                      }
                                    } finally {
                                      if (mounted) setState(() => _busy = false);
                                    }
                                  },
                            child: const Text('Apply Environment'),
                          ),
                        ),
                      ],
                    ),
                  ),
                ),
                const SizedBox(height: 16),
                Card(
                  child: Padding(
                    padding: const EdgeInsets.all(18),
                    child: Column(
                      crossAxisAlignment: CrossAxisAlignment.stretch,
                      children: [
                        Wrap(
                          spacing: 8,
                          runSpacing: 8,
                          alignment: WrapAlignment.spaceBetween,
                          crossAxisAlignment: WrapCrossAlignment.center,
                          children: [
                            Wrap(
                              spacing: 8,
                              crossAxisAlignment: WrapCrossAlignment.center,
                              children: [
                                Text(
                                  'Compose YAML & Image Version',
                                  style: Theme.of(context).textTheme.titleMedium,
                                ),
                                if (_record.customCompose)
                                  const StatusPill(label: 'Customized', kind: 'info'),
                              ],
                            ),
                            OutlinedButton.icon(
                              onPressed: () => copyToClipboard(
                                context,
                                _composeCtrl.text,
                                message: 'Compose YAML copied',
                              ),
                              icon: const Icon(Icons.copy, size: 16),
                              label: const Text('Copy YAML'),
                            ),
                          ],
                        ),
                        const SizedBox(height: 6),
                        Text(
                          'Edit image tags (for example :1 → :2), ports, or environment mappings. HomeOps backs up the previous YAML for rollback, pulls images, and applies changes safely.',
                          style: TextStyle(fontSize: 12.5, color: palette?.muted),
                        ),
                        const SizedBox(height: 12),
                        TextField(
                          controller: _composeCtrl,
                          minLines: 8,
                          maxLines: 16,
                          onChanged: (_) {
                            if (!_composeDirty) {
                              setState(() => _composeDirty = true);
                            }
                          },
                          style: TextStyle(
                            fontFamily: palette?.monoFont ?? 'monospace',
                            fontFamilyFallback: const ['JetBrains Mono', 'Cascadia Code', 'Consolas', 'monospace'],
                            fontSize: 12.5,
                          ),
                          decoration: const InputDecoration(
                            labelText: 'compose.yaml',
                            alignLabelWithHint: true,
                          ),
                        ),
                        const SizedBox(height: 12),
                        Wrap(
                          spacing: 8,
                          runSpacing: 8,
                          alignment: WrapAlignment.end,
                          children: [
                            if (_record.catalogId.isNotEmpty)
                              OutlinedButton.icon(
                                onPressed: _busy
                                    ? null
                                    : () async {
                                        setState(() => _busy = true);
                                        try {
                                          final updated = await widget.nodes.client.patchApp(
                                            _record.id,
                                            resetCompose: true,
                                          );
                                          setState(() {
                                            _record = updated;
                                            _composeDirty = false;
                                            _composeCtrl.text = updated.composeYml;
                                          });
                                          await widget.nodes.refreshAll();
                                          await _loadDetail();
                                          if (context.mounted) {
                                            ScaffoldMessenger.of(context).showSnackBar(
                                              const SnackBar(content: Text('Reset to catalog Compose template')),
                                            );
                                          }
                                        } catch (e) {
                                          if (context.mounted) {
                                            showErrorSnackBar(context, 'Reset failed', e);
                                          }
                                        } finally {
                                          if (mounted) setState(() => _busy = false);
                                        }
                                      },
                                icon: const Icon(Icons.restore, size: 16),
                                label: const Text('Reset to Catalog'),
                              ),
                            FilledButton.icon(
                              onPressed: _busy
                                  ? null
                                  : () async {
                                      setState(() => _busy = true);
                                      try {
                                        final updated = await widget.nodes.client.patchApp(
                                          _record.id,
                                          composeYaml: _composeCtrl.text,
                                        );
                                        setState(() {
                                          _record = updated;
                                          _composeDirty = false;
                                          _composeCtrl.text = updated.composeYml;
                                        });
                                        await widget.nodes.refreshAll();
                                        await _loadDetail();
                                        if (context.mounted) {
                                          ScaffoldMessenger.of(context).showSnackBar(
                                            const SnackBar(content: Text('Compose YAML applied & containers updated')),
                                          );
                                        }
                                      } catch (e) {
                                        if (context.mounted) {
                                          showErrorSnackBar(context, 'Compose apply failed', e);
                                        }
                                      } finally {
                                        if (mounted) setState(() => _busy = false);
                                      }
                                    },
                              icon: const Icon(Icons.system_update_alt, size: 16),
                              label: const Text('Apply Compose YAML'),
                            ),
                          ],
                        ),
                      ],
                    ),
                  ),
                ),
              ],
            ),
          ],
        ),
      ),
    );
  }

  Widget _buildWifiAccessCard(BuildContext context, HomeopsPalette? palette) {
    final port = _record.hostPort > 0 ? _record.hostPort : 80;
    return WifiSetupCard(
      client: widget.nodes.client,
      authenticated: widget.nodes.isAuthenticated,
      appId: _record.id,
      port: port,
      title: 'Wi-Fi IP & Port Readiness',
      ruleName: 'HomeOps WiFi ${widget.app.id}',
      copyAddLabel: 'Copy Add Firewall Rule',
      showRemoveCopy: true,
      wifiStatus: _wifiStatus,
      checking: _checkingWifi,
      onRefresh: _refreshWifiStatus,
    );
  }

  Widget _buildHostsHelpCard(BuildContext context, HomeopsPalette? palette) {
    final isWin = (widget.nodes.status?.os == 'windows' || widget.nodes.preflight?.os == 'windows');
    return LocalHostsCard(
      hostname: _currentLocalArpaHost(),
      isWindows: isWin,
      appId: _record.id,
      hostsStatus: _hostsStatus,
      hostsBusy: _hostsBusy,
      onMutate: _mutateHostsEntry,
    );
  }
}
