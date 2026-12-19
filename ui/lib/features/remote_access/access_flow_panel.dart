import 'package:material_ui/material_ui.dart';

import '../../core/models/models.dart';
import '../../core/nodes/node_manager.dart';
import '../../theme/theme_tokens.dart';
import '../../widgets/access_flow_graph.dart';
import '../../widgets/access_mode_selector.dart';
import '../../widgets/ui_kit.dart';

/// Computes the realistic endpoint URL preview matching the backend reconciler's
/// access mode, DNS, reverse proxy, and certificate rules.
String buildTrafficSampleUrl({
  required String accessChoice,
  required String dnsChoice,
  required String proxyChoice,
  required String certChoice,
  bool certRequiresDns = false,
  bool pathRouting = false,
  String dnsBaseDomain = '',
  String nodeName = 'homelab-node',
}) {
  final cleanDomain = dnsBaseDomain.trim().replaceAll(RegExp(r'\.+$'), '');
  final cleanNode = nodeName.trim().isEmpty
      ? 'homelab-node'
      : nodeName.trim().toLowerCase().replaceAll(RegExp(r'[^a-z0-9-]'), '-');
  final isRemoteAccess =
      accessChoice != 'lan_only' && accessChoice != 'wifi_lan' && accessChoice != 'none';
  final requiresDns = certRequiresDns || certChoice == 'acme_dns01';

  if (proxyChoice == 'direct_port') {
    if (isRemoteAccess) {
      return accessChoice == 'tailscale'
          ? 'http://<tailscale-ip>:8080'
          : 'http://<$accessChoice-ip>:8080';
    }
    if (accessChoice == 'wifi_lan') {
      return 'http://<lan-ip>:8080';
    }
    return 'http://<node-ip>:8080';
  }

  final hasTls = certChoice != 'none';
  final scheme = hasTls ? 'https' : 'http';

  if (pathRouting) {
    if (cleanDomain.isNotEmpty) {
      return '$scheme://$cleanDomain/app';
    }
    if (isRemoteAccess) {
      return accessChoice == 'tailscale'
          ? '$scheme://$cleanNode.<tailnet>.ts.net/app'
          : '$scheme://$cleanNode.<$accessChoice>/app';
    }
    return '$scheme://home.arpa/app';
  }

  if (dnsChoice != 'none') {
    if (cleanDomain.isNotEmpty) {
      return '$scheme://app.$cleanDomain';
    }
    if (requiresDns) {
      return 'Set baseDomain in $dnsChoice for public HTTPS';
    }
    return isRemoteAccess
        ? (accessChoice == 'tailscale'
            ? '$scheme://$cleanNode.<tailnet>.ts.net (or set baseDomain)'
            : '$scheme://$cleanNode.<$accessChoice> (or set baseDomain)')
        : '$scheme://app.<base-domain>';
  }

  if (isRemoteAccess) {
    return accessChoice == 'tailscale'
        ? '$scheme://$cleanNode.<tailnet>.ts.net'
        : '$scheme://$cleanNode.<$accessChoice>';
  }
  if (requiresDns) {
    return certChoice == 'acme_dns01'
        ? 'ACME DNS-01 requires a DNS provider in Step 2'
        : '$certChoice requires a DNS provider in Step 2';
  }
  return '$scheme://app.home.arpa';
}

class AccessFlowPanel extends StatefulWidget {
  const AccessFlowPanel({
    super.key,
    required this.nodes,
    this.healthCache = const {},
    this.onOpenConnections,
  });

  final NodeManager nodes;
  final Map<String, Map<String, dynamic>> healthCache;
  final VoidCallback? onOpenConnections;

  @override
  State<AccessFlowPanel> createState() => _AccessFlowPanelState();
}

class _AccessFlowPanelState extends State<AccessFlowPanel> {
  bool _userCustomizedStages = false;
  bool _detectingIp = false;
  final TextEditingController _publicIpCtrl = TextEditingController();
  final TextEditingController _baseDomainCtrl = TextEditingController();

  String _accessChoice = 'lan_only';
  String _dnsChoice = 'none';
  String _proxyChoice = 'direct_port';
  String _certChoice = 'none';
  String _routeStyle = 'subdomain';
  String _selectedPreset = '';

  @override
  void initState() {
    super.initState();
    _syncStageChoices();
  }

  @override
  void didUpdateWidget(covariant AccessFlowPanel oldWidget) {
    super.didUpdateWidget(oldWidget);
    if (!_userCustomizedStages) {
      _syncStageChoices();
    }
  }

  @override
  void dispose() {
    _publicIpCtrl.dispose();
    _baseDomainCtrl.dispose();
    super.dispose();
  }

  List<ProviderMeta> _providersIn(String category) =>
      widget.nodes.providers.where((p) => p.category == category).toList();

  ProviderMeta? _findProvider(String category, String id) {
    for (final p in widget.nodes.providers) {
      if (p.category == category && p.id == id) return p;
    }
    return null;
  }

  String _pickDefaultChoice(String category, String fallback) {
    final list = _providersIn(category);
    for (final p in list) {
      if (p.enabled) return p.id;
    }
    if (list.isNotEmpty) return list.first.id;
    return fallback;
  }

  void _syncStageChoices() {
    final routing = widget.nodes.status?.routing;
    final hasAccessOverride = routing != null && routing.remoteAccessId.isNotEmpty;
    final hasDnsOverride = routing != null && routing.dnsProviderId.isNotEmpty;
    final hasIngressOverride = routing != null && routing.ingressId.isNotEmpty;

    if (routing?.defaultAccessMode == 'wifi_lan') {
      _accessChoice = 'wifi_lan';
    } else {
      _accessChoice = hasAccessOverride
          ? routing.remoteAccessId
          : _pickDefaultChoice('remote_access', 'lan_only');
    }
    _dnsChoice = hasDnsOverride
        ? routing.dnsProviderId
        : _pickDefaultChoice('dns', 'none');
    _proxyChoice = hasIngressOverride
        ? routing.ingressId
        : _pickDefaultChoice('ingress', 'direct_port');

    if (_proxyChoice == 'direct_port') {
      _certChoice = 'none';
    } else if (routing != null && routing.defaultAccessMode == 'public' && routing.publicCertId.isNotEmpty) {
      _certChoice = routing.publicCertId;
    } else if (routing != null && routing.privateCertId.isNotEmpty) {
      _certChoice = routing.privateCertId;
    } else {
      _certChoice = _pickDefaultChoice('cert', 'none');
    }
    if ((routing?.publicIp ?? '').isNotEmpty && _publicIpCtrl.text.isEmpty) {
      _publicIpCtrl.text = routing!.publicIp;
    }
    if ((routing?.defaultBaseDomain ?? '').isNotEmpty && _baseDomainCtrl.text.isEmpty) {
      _baseDomainCtrl.text = routing!.defaultBaseDomain;
    }
    if ((routing?.defaultRouteStyle ?? '').isNotEmpty) {
      _routeStyle = routing!.defaultRouteStyle;
    } else if (_proxyChoice == 'direct_port') {
      _routeStyle = 'direct_port';
    } else {
      _routeStyle = 'subdomain';
    }
  }

  Future<void> _detectPublicIp() async {
    setState(() => _detectingIp = true);
    try {
      final ip = await widget.nodes.client.detectPublicIp();
      if (!mounted) return;
      if (ip.isNotEmpty) {
        _publicIpCtrl.text = ip;
        ScaffoldMessenger.of(context).showSnackBar(
          SnackBar(content: Text('Detected public IP: $ip — click Save as Node Default to apply')),
        );
      }
    } catch (e) {
      if (mounted) showErrorSnackBar(context, 'Public IP detection failed', e);
    } finally {
      if (mounted) setState(() => _detectingIp = false);
    }
  }

  String? _pickCertIdByRole({required bool publicTls}) {
    final certs = _providersIn('cert');
    if (certs.isEmpty) return null;
    bool matches(ProviderMeta p) => publicTls
        ? (p.supportsPublicTls || p.id == 'acme_dns01')
        : (p.hasCapability('lan_tls') || p.id == 'local_ca' || p.supportsPrivateTls);
    final enabledMatch = certs.where((p) => p.enabled && matches(p)).firstOrNull;
    if (enabledMatch != null) return enabledMatch.id;
    return certs.where(matches).firstOrNull?.id;
  }

  String _pickDefaultIngressId() {
    final ingresses = _providersIn('ingress');
    if (ingresses.isEmpty) return 'direct_port';
    return ingresses.where((p) => p.enabled).firstOrNull?.id ?? ingresses.first.id;
  }

  bool _certRequiresDns(String certId) {
    if (certId == 'none') return false;
    final p = _findProvider('cert', certId);
    if (p != null) return p.hasCapability('dns01');
    return certId == 'acme_dns01';
  }

  void _applyCombination(String preset) {
    final remoteId = _pickDefaultChoice('remote_access', '');
    final dnsList = _providersIn('dns');
    final firstDns = dnsList.isNotEmpty ? dnsList.first.id : 'none';
    final activeDns = dnsList.where((d) => d.enabled).firstOrNull?.id ?? firstDns;
    final defaultIngress = _pickDefaultIngressId();
    final publicCert = _pickCertIdByRole(publicTls: true);
    final privateCert = _pickCertIdByRole(publicTls: false);
    final defaultCert = privateCert ?? publicCert ?? 'none';

    setState(() {
      _userCustomizedStages = true;
      _selectedPreset = preset;
      switch (preset) {
        case 'tailscale_private':
          _accessChoice = remoteId.isNotEmpty ? remoteId : 'lan_only';
          _dnsChoice = 'none';
          final hasDomain = _baseDomainCtrl.text.trim().isNotEmpty;
          if (!hasDomain && defaultIngress == 'direct_port') {
            _proxyChoice = 'direct_port';
            _certChoice = 'none';
            _routeStyle = 'direct_port';
          } else {
            _proxyChoice = defaultIngress;
            _certChoice = _proxyChoice == 'direct_port' ? 'none' : defaultCert;
            _routeStyle = _proxyChoice == 'direct_port'
                ? 'direct_port'
                : (_routeStyle == 'path' ? 'path' : 'subdomain');
          }
        case 'lan_only':
          _accessChoice = 'lan_only';
          _dnsChoice = 'none';
          _proxyChoice = defaultIngress;
          _certChoice = _proxyChoice == 'direct_port' ? 'none' : defaultCert;
          _routeStyle = _proxyChoice == 'direct_port'
              ? 'direct_port'
              : (_routeStyle == 'path' ? 'path' : 'subdomain');
        case 'public':
          _accessChoice = 'lan_only';
          _dnsChoice = activeDns;
          _proxyChoice = defaultIngress;
          _certChoice = _proxyChoice == 'direct_port' ? 'none' : (publicCert ?? defaultCert);
          _routeStyle = _proxyChoice == 'direct_port'
              ? 'direct_port'
              : (_routeStyle == 'path' ? 'path' : 'subdomain');
        case 'wifi_lan':
          _accessChoice = 'wifi_lan';
          _dnsChoice = 'none';
          _proxyChoice = 'direct_port';
          _certChoice = 'none';
          _routeStyle = 'direct_port';
        case 'no_domain':
          _accessChoice = 'lan_only';
          _dnsChoice = 'none';
          _proxyChoice = 'direct_port';
          _certChoice = 'none';
          _routeStyle = 'direct_port';
      }
    });
  }

  String _activeCombination() {
    if (_accessChoice == 'wifi_lan') return 'wifi_lan';
    if (_accessChoice != 'lan_only') return 'tailscale_private';
    if (_proxyChoice == 'direct_port') return 'no_domain';
    if (_certChoice == 'none') return 'custom';
    final certMeta = _findProvider('cert', _certChoice);
    final isPublicCert = certMeta?.supportsPublicTls ?? (_certChoice == 'acme_dns01');
    final isPrivateCert = certMeta?.hasCapability('lan_tls') ?? (_certChoice == 'local_ca');
    if (_dnsChoice != 'none' && isPublicCert) return 'public';
    if (_dnsChoice == 'none' && isPrivateCert) return 'lan_only';
    return 'custom';
  }

  Future<void> _saveCurrentAsDefault() async {
    final combo = _activeCombination();
    final mode = combo == 'custom'
        ? (_accessChoice == 'wifi_lan'
            ? 'wifi_lan'
            : (_accessChoice != 'lan_only'
                ? 'tailscale_private'
                : (_proxyChoice == 'direct_port' ? 'no_domain' : 'lan_only')))
        : combo;
    final preferredPrivateCert = _pickCertIdByRole(publicTls: false);
    final preferredPublicCert = _pickCertIdByRole(publicTls: true);
    final certMeta = _findProvider('cert', _certChoice);
    final isPublicSelected = certMeta?.supportsPublicTls ?? (_certChoice == 'acme_dns01');
    final isPrivateSelected = certMeta?.hasCapability('lan_tls') ?? (_certChoice == 'local_ca');
    final defaults = RoutingDefaults(
      defaultAccessMode: mode,
      remoteAccessId: _accessChoice == 'wifi_lan' ? '' : _accessChoice,
      dnsProviderId: _dnsChoice,
      ingressId: _proxyChoice,
      privateCertId: isPublicSelected ? (preferredPrivateCert ?? _certChoice) : _certChoice,
      publicCertId: isPrivateSelected ? (preferredPublicCert ?? _certChoice) : _certChoice,
      defaultBaseDomain: _baseDomainCtrl.text.trim(),
      defaultRouteStyle: _proxyChoice == 'direct_port' ? 'direct_port' : _routeStyle,
      publicIp: _publicIpCtrl.text.trim(),
    );
    try {
      await widget.nodes.saveRoutingDefaults(defaults);
      if (mounted) {
        setState(() => _userCustomizedStages = false);
        ScaffoldMessenger.of(context).showSnackBar(
          SnackBar(content: Text('Saved node routing defaults (${formatAccessMode(mode)})')),
        );
      }
    } catch (e) {
      if (mounted) showErrorSnackBar(context, 'Save defaults failed', e);
    }
  }

  @override
  Widget build(BuildContext context) {
    final palette = Theme.of(context).extension<HomeopsPalette>();
    final primary = Theme.of(context).colorScheme.primary;
    final activeCombo = _activeCombination();

    final accessOptions = <({String id, String label})>[
      for (final p in _providersIn('remote_access')) (id: p.id, label: p.displayName),
      (id: 'wifi_lan', label: 'Wi-Fi / LAN (Same Network)'),
      (id: 'lan_only', label: 'LAN Only (Local Network)'),
    ];
    final dnsOptions = <({String id, String label})>[
      for (final p in _providersIn('dns')) (id: p.id, label: p.displayName),
      (id: 'none', label: 'None (Use IP or MagicDNS)'),
    ];
    final proxyOptions = <({String id, String label})>[
      for (final p in _providersIn('ingress')) (id: p.id, label: p.displayName),
      (id: 'direct_port', label: 'Direct Port (Skip Proxy)'),
    ];
    final certOptions = <({String id, String label})>[
      for (final p in _providersIn('cert')) (id: p.id, label: p.displayName),
      (id: 'none', label: 'None (HTTP Only)'),
    ];

    final selectedDnsProvider = _dnsChoice == 'none' ? null : _findProvider('dns', _dnsChoice);
    final selectedDnsDomain = _baseDomainCtrl.text.trim().isNotEmpty
        ? _baseDomainCtrl.text.trim()
        : (selectedDnsProvider?.configuredSettings['baseDomain']?.toString() ?? '');
    final effectiveCert = _proxyChoice == 'direct_port' ? 'none' : _certChoice;
    final sampleUrl = buildTrafficSampleUrl(
      accessChoice: _accessChoice,
      dnsChoice: _dnsChoice,
      proxyChoice: _proxyChoice,
      certChoice: effectiveCert,
      certRequiresDns: _certRequiresDns(effectiveCert),
      pathRouting: _proxyChoice != 'direct_port' && _routeStyle == 'path',
      dnsBaseDomain: selectedDnsDomain,
      nodeName: widget.nodes.status?.nodeName ?? widget.nodes.activeNode.name,
    );

    final showPublicIpInput = _proxyChoice != 'cloudflared' &&
        (activeCombo == 'public' || _selectedPreset == 'public');

    Widget buildPresetSection() {
      return Card(
        child: Padding(
          padding: const EdgeInsets.all(16),
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              const Text(
                '1. Choose Default Access Mode',
                style: TextStyle(fontSize: 15, fontWeight: FontWeight.w700),
              ),
              const SizedBox(height: 4),
              Text(
                'New apps inherit this access mode unless overridden per app.',
                style: TextStyle(fontSize: 12.5, color: palette?.muted),
              ),
              const SizedBox(height: 12),
              AccessModeSelector(
                selectedId: activeCombo,
                onSelected: _applyCombination,
              ),
            ],
          ),
        ),
      );
    }

    Widget buildPreviewAndOverrides() {
      return Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          Card(
            child: Padding(
              padding: const EdgeInsets.all(16),
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  const Text(
                    '2. Preview & Save Node Default',
                    style: TextStyle(fontSize: 15, fontWeight: FontWeight.w700),
                  ),
                  const SizedBox(height: 10),
                  Container(
                    width: double.infinity,
                    padding: const EdgeInsets.symmetric(horizontal: 12, vertical: 10),
                    decoration: BoxDecoration(
                      color: primary.withValues(alpha: 0.1),
                      borderRadius: BorderRadius.circular(8),
                      border: Border.all(color: primary.withValues(alpha: 0.3)),
                    ),
                    child: Text(
                      sampleUrl,
                      style: TextStyle(
                        fontSize: 12.5,
                        fontFamily: palette?.monoFont,
                        fontWeight: FontWeight.w600,
                        color: primary,
                      ),
                    ),
                  ),
                  const SizedBox(height: 10),
                  AccessFlowGraph(
                    nodes: widget.nodes,
                    accessId: _accessChoice,
                    dnsId: _dnsChoice,
                    proxyId: _proxyChoice,
                    certId: effectiveCert,
                    healthCache: widget.healthCache,
                    stageOptions: {
                      'remote_access': accessOptions,
                      'dns': dnsOptions,
                      'ingress': proxyOptions,
                      'cert': _proxyChoice == 'direct_port'
                          ? const [(id: 'none', label: 'None (HTTP Only)')]
                          : certOptions,
                    },
                    onSelectStage: (cat, v) => setState(() {
                      _userCustomizedStages = true;
                      switch (cat) {
                        case 'remote_access':
                          _accessChoice = v;
                        case 'dns':
                          _dnsChoice = v;
                        case 'ingress':
                          _proxyChoice = v;
                          if (_proxyChoice == 'direct_port') {
                            _certChoice = 'none';
                          } else if (_certChoice == 'none') {
                            _certChoice = _pickDefaultChoice('cert', 'none');
                          }
                        case 'cert':
                          _certChoice = v;
                      }
                    }),
                    onProviderUpdated: () {
                      if (mounted) setState(() {});
                    },
                  ),
                  if (activeCombo == 'tailscale_private' || _proxyChoice != 'direct_port') ...[
                    const SizedBox(height: 12),
                    Wrap(
                      spacing: 8,
                      runSpacing: 8,
                      crossAxisAlignment: WrapCrossAlignment.center,
                      children: [
                        if (activeCombo == 'tailscale_private')
                          ChoiceChip(
                            label: const Text('Direct Port (No Caddy)'),
                            selected: _proxyChoice == 'direct_port',
                            onSelected: (_) => setState(() {
                              _userCustomizedStages = true;
                              _proxyChoice = 'direct_port';
                              _certChoice = 'none';
                              _routeStyle = 'direct_port';
                            }),
                          ),
                        ChoiceChip(
                          label: const Text('DNS Name (Subdomain)'),
                          selected: _proxyChoice != 'direct_port' && _routeStyle == 'subdomain',
                          onSelected: (_) => setState(() {
                            _userCustomizedStages = true;
                            if (_proxyChoice == 'direct_port') {
                              _proxyChoice = _pickDefaultIngressId();
                              if (_certChoice == 'none') {
                                _certChoice = _pickDefaultChoice('cert', 'none');
                              }
                            }
                            _routeStyle = 'subdomain';
                          }),
                        ),
                        ChoiceChip(
                          label: const Text('URL Path (/app)'),
                          selected: _proxyChoice != 'direct_port' && _routeStyle == 'path',
                          onSelected: (_) => setState(() {
                            _userCustomizedStages = true;
                            if (_proxyChoice == 'direct_port') {
                              _proxyChoice = _pickDefaultIngressId();
                              if (_certChoice == 'none') {
                                _certChoice = _pickDefaultChoice('cert', 'none');
                              }
                            }
                            _routeStyle = 'path';
                          }),
                        ),
                      ],
                    ),
                  ],
                  if (_proxyChoice != 'direct_port') ...[
                    const SizedBox(height: 12),
                    TextField(
                      controller: _baseDomainCtrl,
                      onChanged: (_) => setState(() {}),
                      style: const TextStyle(fontSize: 13.5),
                      decoration: const InputDecoration(
                        labelText: 'Default DNS Base Domain (optional)',
                        hintText: 'e.g. home.arpa or lab.yourdomain.com',
                        isDense: true,
                      ),
                    ),
                  ],
                  if (showPublicIpInput) ...[
                    const SizedBox(height: 12),
                    TextField(
                      controller: _publicIpCtrl,
                      style: const TextStyle(fontSize: 13.5),
                      decoration: InputDecoration(
                        labelText: 'Public IPv4 (Public HTTPS)',
                        hintText: 'e.g. 203.0.113.10',
                        isDense: true,
                        suffixIcon: IconButton(
                          tooltip: 'Auto-Detect IP',
                          onPressed: _detectingIp ? null : _detectPublicIp,
                          icon: _detectingIp
                              ? const SizedBox(
                                  width: 16,
                                  height: 16,
                                  child: CircularProgressIndicator(strokeWidth: 2),
                                )
                              : const Icon(Icons.my_location, size: 18),
                        ),
                      ),
                    ),
                  ],
                  if (activeCombo == 'public') ...[
                    const SizedBox(height: 12),
                    _buildPublicReadinessCard(context, palette, primary, effectiveCert),
                  ],
                  const SizedBox(height: 14),
                  SizedBox(
                    width: double.infinity,
                    child: FilledButton.icon(
                      onPressed: _saveCurrentAsDefault,
                      icon: const Icon(Icons.bookmark_added_outlined, size: 17),
                      label: const Text('Save as Node Default'),
                    ),
                  ),
                ],
              ),
            ),
          ),
        ],
      );
    }

    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        buildPresetSection(),
        const SizedBox(height: 14),
        buildPreviewAndOverrides(),
      ],
    );
  }

  Widget _buildPublicReadinessCard(
    BuildContext context,
    HomeopsPalette? palette,
    Color primary,
    String effectiveCert,
  ) {
    final dnsReady = _dnsChoice != 'none' && (_findProvider('dns', _dnsChoice)?.enabled ?? false);
    final proxyReady = _proxyChoice != 'direct_port' && (_findProvider('ingress', _proxyChoice)?.enabled ?? false);
    final certReady = effectiveCert != 'none' && (_findProvider('cert', effectiveCert)?.enabled ?? false);
    return ElevatedPanel(
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Row(
            children: [
              Icon(Icons.public, size: 16, color: primary),
              const SizedBox(width: 6),
              const Expanded(
                child: Text(
                  'App Public HTTPS Providers',
                  style: TextStyle(fontSize: 13, fontWeight: FontWeight.w700),
                ),
              ),
            ],
          ),
          const SizedBox(height: 8),
          Wrap(
            spacing: 8,
            runSpacing: 6,
            children: [
              StatusPill(label: dnsReady ? 'DNS Ready' : 'Configure DNS', kind: dnsReady ? 'healthy' : 'warning'),
              StatusPill(label: proxyReady ? 'Proxy Ready' : 'Configure Proxy', kind: proxyReady ? 'healthy' : 'warning'),
              StatusPill(label: certReady ? 'TLS Ready' : 'Configure TLS', kind: certReady ? 'healthy' : 'warning'),
            ],
          ),
        ],
      ),
    );
  }
}
