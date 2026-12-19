import 'dart:async';

import 'package:material_ui/material_ui.dart';

import '../../core/models/models.dart';
import '../../core/nodes/node_manager.dart';
import '../../schema_forms/schema_form_builder.dart';
import '../../theme/theme_tokens.dart';
import '../../widgets/provider_setup_card.dart';
import '../../widgets/ui_kit.dart';
import '../remote_access/tailscale_status.dart';
import 'integration_status.dart';

/// Dedicated detail & configuration page for a single integration/provider,
/// opened from the Integrations grid or from HomeOps Access.
class ProviderDetailScreen extends StatefulWidget {
  const ProviderDetailScreen({
    super.key,
    required this.nodes,
    required this.provider,
    this.initialHealth,
    this.onHealthUpdated,
  });

  final NodeManager nodes;
  final ProviderMeta provider;
  final Map<String, dynamic>? initialHealth;
  final void Function(Map<String, dynamic> health)? onHealthUpdated;

  @override
  State<ProviderDetailScreen> createState() => _ProviderDetailScreenState();
}

class _ProviderDetailScreenState extends State<ProviderDetailScreen> {
  final _formKey = GlobalKey<FormState>();
  late bool _enabled;
  late Map<String, dynamic> _formValues;
  bool _saving = false;
  bool _checking = false;
  bool _connecting = false;
  bool _startingService = false;
  bool _loadingPeers = false;
  Map<String, dynamic>? _health;
  List<String> _fetchedZones = const [];
  List<Map<String, dynamic>> _peers = const [];
  String _peersError = '';
  String _authUrl = '';
  Timer? _pollTimer;
  int _pollTicks = 0;

  static const Set<String> _systemCategories = {
    'runtime',
    'catalog',
    'auth',
    'secret_store',
  };

  bool get _isSystemProvider =>
      _systemCategories.contains(widget.provider.category);

  @override
  void initState() {
    super.initState();
    _enabled = widget.provider.enabled ||
        (widget.provider.configuredSettings.isEmpty &&
            widget.provider.configuredSecrets.isEmpty);
    _formValues = Map<String, dynamic>.from(widget.provider.configuredSettings);
    _health = widget.initialHealth;
    if (widget.nodes.isAuthenticated) {
      if (widget.provider.category == 'remote_access') {
        unawaited(_loadPeers());
      }
      if (_health == null) unawaited(_testHealth());
    }
  }

  @override
  void dispose() {
    _pollTimer?.cancel();
    super.dispose();
  }

  void _syncPolling(String healthState, String healthMessage) {
    final ts = widget.provider.id == 'tailscale'
        ? TailscaleStatusInfo.fromHealth(
            healthState: healthState,
            healthMessage: healthMessage,
            checking: _checking,
          )
        : null;
    final shouldPoll = widget.provider.category == 'remote_access' &&
        healthState != 'healthy' &&
        (_authUrl.isNotEmpty ||
            ts?.state == TailscaleConnectionState.approvalNeeded);
    if (!shouldPoll) {
      _pollTimer?.cancel();
      _pollTimer = null;
      _pollTicks = 0;
      return;
    }
    if (_pollTimer != null) return;
    _pollTicks = 0;
    _pollTimer = Timer.periodic(const Duration(seconds: 4), (_) {
      if (!mounted || _pollTicks >= 30) {
        _pollTimer?.cancel();
        _pollTimer = null;
        return;
      }
      _pollTicks++;
      unawaited(_testHealth(silent: true));
      if (widget.provider.category == 'remote_access') {
        unawaited(_loadPeers());
      }
    });
  }

  Future<void> _testHealth({bool silent = false}) async {
    if (_checking) return;
    setState(() => _checking = true);
    try {
      final res = await widget.nodes.client.verifyProvider(
        widget.provider.category,
        widget.provider.id,
      );
      if (!mounted) return;
      final state = res['state']?.toString() ?? '';
      final msg = res['message']?.toString() ?? '';
      setState(() {
        _health = res;
        _checking = false;
        if (state == 'healthy') _authUrl = '';
      });
      _syncPolling(state, msg);
      widget.onHealthUpdated?.call(res);
    } catch (e) {
      if (!mounted) return;
      setState(() => _checking = false);
      if (!silent) showErrorSnackBar(context, 'Health check failed', e);
    }
  }

  Future<void> _loadPeers() async {
    if (_loadingPeers) return;
    setState(() {
      _loadingPeers = true;
      _peersError = '';
    });
    try {
      final res = await widget.nodes.client.getNetworkPeers(
        providerId: widget.provider.id,
      );
      final rawPeers = res['peers'];
      final list = rawPeers is List
          ? rawPeers.whereType<Map<String, dynamic>>().toList()
          : const <Map<String, dynamic>>[];
      if (mounted) {
        setState(() {
          _peers = list;
          _loadingPeers = false;
        });
      }
    } catch (e) {
      if (mounted) {
        setState(() {
          _peers = const [];
          _peersError = e.toString();
          _loadingPeers = false;
        });
      }
    }
  }

  Future<void> _connectRemoteAccess() async {
    if (_connecting) return;
    setState(() {
      _connecting = true;
      _authUrl = '';
    });
    try {
      final result = await widget.nodes.client.connectNetwork(
        providerId: widget.provider.id,
      );
      final authUrl = result['authUrl']?.toString() ?? '';
      if (!mounted) return;
      setState(() => _authUrl = authUrl);
      if (authUrl.isNotEmpty) {
        ScaffoldMessenger.of(context).showSnackBar(
          const SnackBar(
            content: Text(
                'Sign-in link ready. Choose Open sign-in page to continue.'),
          ),
        );
      } else if (result['online'] == true) {
        ScaffoldMessenger.of(context).showSnackBar(
          SnackBar(
              content: Text('${widget.provider.displayName} is connected.')),
        );
      } else {
        showErrorSnackBar(
          context,
          'Could not connect ${widget.provider.displayName}',
          'No sign-in link was returned. Check that the provider is running on the HomeOps host.',
        );
      }
      await _testHealth();
      await _loadPeers();
    } catch (e) {
      if (mounted) {
        showErrorSnackBar(context, 'Connect failed', e);
        await _testHealth();
        await _loadPeers();
      }
    } finally {
      if (mounted) setState(() => _connecting = false);
    }
  }

  Future<void> _startServiceThenConnect() async {
    if (_startingService) return;
    setState(() => _startingService = true);
    var started = false;
    try {
      await widget.nodes.client.startRemoteAccessService(
        providerId: widget.provider.id,
      );
      started = true;
    } catch (e) {
      if (mounted) showErrorSnackBar(context, 'Could not start Tailscale', e);
    } finally {
      if (mounted) setState(() => _startingService = false);
    }
    if (started && mounted) await _connectRemoteAccess();
  }

  Future<void> _runTailscaleLifecycleAction({required bool logout}) async {
    if (_connecting) return;
    if (logout) {
      final confirmed = await showDialog<bool>(
        context: context,
        builder: (context) => AlertDialog(
          title: const Text('Log out of Tailscale?'),
          content: const Text(
            'This disconnects this HomeOps host and expires its Tailscale login. '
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

    setState(() => _connecting = true);
    try {
      if (logout) {
        await widget.nodes.client.logoutNetwork(providerId: widget.provider.id);
      } else {
        await widget.nodes.client
            .disconnectNetwork(providerId: widget.provider.id);
      }
      if (!mounted) return;
      ScaffoldMessenger.of(context).showSnackBar(
        SnackBar(
          content: Text(
            logout
                ? 'Tailscale logged out on the HomeOps host.'
                : 'Tailscale disconnected.',
          ),
        ),
      );
      await _testHealth();
      await _loadPeers();
    } catch (e) {
      if (mounted) {
        showErrorSnackBar(
          context,
          logout ? 'Tailscale logout failed' : 'Tailscale disconnect failed',
          e,
        );
      }
    } finally {
      if (mounted) setState(() => _connecting = false);
    }
  }

  Widget _connectTailscaleButton() => FilledButton.icon(
        onPressed: _connecting ? null : _connectRemoteAccess,
        icon: _connecting
            ? const SizedBox(
                width: 16,
                height: 16,
                child: CircularProgressIndicator(strokeWidth: 2),
              )
            : const Icon(Icons.link, size: 16),
        label: Text(_connecting ? 'Connecting...' : 'Connect (up)'),
      );

  Widget _disconnectTailscaleButton() => OutlinedButton.icon(
        onPressed: _connecting
            ? null
            : () => _runTailscaleLifecycleAction(logout: false),
        icon: const Icon(Icons.link_off, size: 16),
        label: const Text('Disconnect (down)'),
      );

  Widget _logoutTailscaleButton() => TextButton.icon(
        onPressed: _connecting
            ? null
            : () => _runTailscaleLifecycleAction(logout: true),
        icon: const Icon(Icons.logout, size: 16),
        label: const Text('Log out'),
      );

  Future<void> _save() async {
    final shouldValidate = _isSystemProvider || _enabled;
    if ((shouldValidate && !(_formKey.currentState?.validate() ?? true)) ||
        _saving) {
      return;
    }
    setState(() => _saving = true);
    try {
      final p = widget.provider;
      final res = await widget.nodes.client.configureProvider(
        p.category,
        p.id,
        _formValues,
        enabled: _isSystemProvider ? true : _enabled,
      );
      final health = res['health'] as Map<String, dynamic>? ??
          await widget.nodes.client.verifyProvider(p.category, p.id);
      await widget.nodes.refreshAll();
      if (!mounted) return;
      setState(() {
        _health = health;
        _saving = false;
      });
      widget.onHealthUpdated?.call(health);
      ScaffoldMessenger.of(context).showSnackBar(
        SnackBar(
          content: Text(
            'Saved ${p.displayName} (${health['message'] ?? health['state'] ?? 'ok'})',
          ),
        ),
      );
    } catch (e) {
      if (mounted) {
        setState(() => _saving = false);
        showErrorSnackBar(
            context, 'Failed to save ${widget.provider.displayName}', e);
      }
    }
  }

  Widget _buildProviderSummary(
    BuildContext context,
    ProviderMeta provider,
    String healthState,
    String healthMessage,
  ) {
    final category = provider.category
        .replaceAll('_', ' ')
        .split(' ')
        .map((part) => part.isEmpty
            ? part
            : '${part[0].toUpperCase()}${part.substring(1)}')
        .join(' ');
    final status = _checking
        ? const StatusPill(label: 'Checking...', kind: 'info', loading: true)
        : !_enabled
            ? const StatusPill(label: 'Disabled', kind: 'neutral')
            : healthState == 'healthy'
                ? const StatusPill(label: 'Healthy', kind: 'healthy')
                : healthState.isNotEmpty
                    ? StatusPill.fromStatus(healthState)
                    : const StatusPill(label: 'Needs check', kind: 'neutral');

    return SectionCard(
      padding: const EdgeInsets.all(16),
      child: LayoutBuilder(
        builder: (context, constraints) {
          final identity = Row(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              ProviderIconBadge(
                providerId: provider.id,
                category: provider.category,
                size: 48,
              ),
              const SizedBox(width: 14),
              Expanded(
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    Text(
                      provider.description.isEmpty
                          ? '${provider.displayName} integration'
                          : provider.description,
                      style: Theme.of(context).textTheme.bodyLarge,
                    ),
                    if (provider.capabilities.isNotEmpty)
                      const SizedBox(height: 10)
                    else
                      const SizedBox(height: 8),
                    Wrap(
                      spacing: 8,
                      runSpacing: 8,
                      children: [
                        StatusPill(
                          label: category,
                          kind: 'neutral',
                          icon: Icons.category_outlined,
                        ),
                        StatusPill(
                          label: 'Version ${provider.version}',
                          kind: 'neutral',
                          icon: Icons.sell_outlined,
                        ),
                        if (_isSystemProvider)
                          const StatusPill(
                            label: 'Core integration',
                            kind: 'info',
                            icon: Icons.lock_outline,
                          ),
                      ],
                    ),
                  ],
                ),
              ),
            ],
          );

          if (constraints.maxWidth < 620) {
            return Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                identity,
                if (provider.category != 'remote_access') ...[
                  const SizedBox(height: 14),
                  status,
                ],
              ],
            );
          }

          return Row(
            children: [
              Expanded(child: identity),
              if (provider.category != 'remote_access') ...[
                const SizedBox(width: 16),
                status,
              ],
            ],
          );
        },
      ),
    );
  }

  Widget _buildRemoteAccessOverview(
    BuildContext context,
    HomeopsPalette? palette,
    String healthState,
    String healthMessage,
  ) {
    return LayoutBuilder(
      builder: (context, constraints) {
        final setup = _buildRemoteAccessSetupCard(
          context,
          healthState,
          healthMessage,
        );
        final peers = _buildRemoteAccessPeersCard(context, palette);
        if (constraints.maxWidth < 860) {
          return Column(
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: [
              setup,
              const SizedBox(height: 14),
              peers,
            ],
          );
        }
        return Row(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Expanded(flex: 6, child: setup),
            const SizedBox(width: 14),
            Expanded(flex: 5, child: peers),
          ],
        );
      },
    );
  }

  @override
  Widget build(BuildContext context) {
    final p = widget.provider;
    final palette = Theme.of(context).extension<HomeopsPalette>();
    final healthState = _health?['state']?.toString() ?? '';
    final healthMsg = _health?['message']?.toString() ?? '';

    return Scaffold(
      appBar: AppBar(
        title: Text(p.displayName),
      ),
      body: SingleChildScrollView(
        padding: responsivePagePadding(context),
        child: Center(
          child: ConstrainedBox(
            constraints: const BoxConstraints(maxWidth: 1240),
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.stretch,
              children: [
                _buildProviderSummary(context, p, healthState, healthMsg),
                const SizedBox(height: 16),
                if (p.category == 'remote_access') ...[
                  _buildRemoteAccessOverview(
                    context,
                    palette,
                    healthState,
                    healthMsg,
                  ),
                  const SizedBox(height: 16),
                ] else ...[
                  _buildGeneralSetupCard(
                    context,
                    p,
                    healthState,
                    healthMsg,
                  ),
                  const SizedBox(height: 16),
                ],
                SectionCard(
                  title: '${p.displayName} Settings',
                  subtitle: _isSystemProvider
                      ? 'Core system integration — always active.'
                      : 'Configure credentials, options, and activation.',
                  trailing: _isSystemProvider
                      ? null
                      : Row(
                          mainAxisSize: MainAxisSize.min,
                          children: [
                            Text(
                              _enabled ? 'Enabled' : 'Disabled',
                              style: TextStyle(
                                fontSize: 12.5,
                                fontWeight: FontWeight.w600,
                                color: palette?.muted,
                              ),
                            ),
                            const SizedBox(width: 6),
                            Switch(
                              value: _enabled,
                              onChanged: (v) => setState(() => _enabled = v),
                            ),
                          ],
                        ),
                  child: Form(
                    key: _formKey,
                    child: Column(
                      crossAxisAlignment: CrossAxisAlignment.stretch,
                      children: [
                        _buildGroupedSettingsForm(context, palette, p),
                        if (p.category == 'dns') ...[
                          const SizedBox(height: 10),
                          Row(
                            children: [
                              OutlinedButton.icon(
                                onPressed: () async {
                                  final messenger =
                                      ScaffoldMessenger.of(context);
                                  try {
                                    final zones = await widget.nodes.client
                                        .listDNSZones(providerId: p.id);
                                    if (mounted) {
                                      setState(() => _fetchedZones = zones);
                                    }
                                  } catch (e) {
                                    if (mounted) {
                                      messenger.showSnackBar(
                                        SnackBar(
                                          content: Text(
                                            'Save credentials first or check token: $e',
                                          ),
                                        ),
                                      );
                                    }
                                  }
                                },
                                icon: const Icon(Icons.public, size: 16),
                                label: const Text('Fetch Zones'),
                              ),
                            ],
                          ),
                          if (_fetchedZones.isNotEmpty) ...[
                            const SizedBox(height: 10),
                            DropdownButtonFormField<String>(
                              isExpanded: true,
                              initialValue: _fetchedZones.contains(
                                      _formValues['baseDomain']?.toString())
                                  ? _formValues['baseDomain'].toString()
                                  : _fetchedZones.first,
                              decoration: const InputDecoration(
                                labelText: 'Pick Base Domain from Zones',
                                isDense: true,
                              ),
                              items: _fetchedZones
                                  .map((z) => DropdownMenuItem(
                                      value: z,
                                      child: Text(z,
                                          overflow: TextOverflow.ellipsis)))
                                  .toList(),
                              onChanged: (z) {
                                if (z != null) {
                                  setState(() => _formValues['baseDomain'] = z);
                                }
                              },
                            ),
                          ],
                        ],
                        const SizedBox(height: 14),
                        Row(
                          mainAxisAlignment: MainAxisAlignment.end,
                          children: [
                            FilledButton.icon(
                              onPressed: _saving ? null : _save,
                              icon: _saving
                                  ? const SizedBox(
                                      width: 14,
                                      height: 14,
                                      child: CircularProgressIndicator(
                                          strokeWidth: 2),
                                    )
                                  : const Icon(Icons.save_outlined, size: 16),
                              label: const Text('Save'),
                            ),
                          ],
                        ),
                      ],
                    ),
                  ),
                ),
              ],
            ),
          ),
        ),
      ),
    );
  }

  Widget _buildRemoteAccessSetupCard(
    BuildContext context,
    String healthState,
    String healthMessage,
  ) {
    final p = widget.provider;
    final isTailscale = p.id == 'tailscale';
    final tsStatus = TailscaleStatusInfo.fromHealth(
      healthState: healthState,
      healthMessage: healthMessage,
      checking: _checking,
      hostOs: widget.nodes.status?.os ?? '',
      health: _health,
    );

    final info = !isTailscale
        ? IntegrationStatusInfo.fromProvider(
            provider: p,
            healthState: healthState,
            healthMessage: healthMessage,
            enabled: _enabled,
            checking: _checking,
            isSystemProvider: _isSystemProvider,
            hostOs: widget.nodes.status?.os ?? '',
            health: _health,
          )
        : null;

    late final String status;
    late final String statusKind;
    late final String guidance;
    if (isTailscale) {
      status = tsStatus.label;
      statusKind = tsStatus.statusKind;
      guidance = tsStatus.message;
    } else {
      status = info!.label;
      statusKind = info.statusKind;
      guidance = info.message;
    }

    final actions = <Widget>[];
    if (isTailscale) {
      switch (tsStatus.state) {
        case TailscaleConnectionState.notInstalled:
          actions.add(
            FilledButton.icon(
              onPressed: () =>
                  openAppUrl(context, 'https://tailscale.com/download'),
              icon: const Icon(Icons.download_outlined, size: 16),
              label: const Text('Download Tailscale'),
            ),
          );
          break;
        case TailscaleConnectionState.serviceStopped:
          actions.add(
            FilledButton.icon(
              onPressed: _startingService ? null : _startServiceThenConnect,
              icon: _startingService
                  ? const SizedBox(
                      width: 16,
                      height: 16,
                      child: CircularProgressIndicator(strokeWidth: 2),
                    )
                  : const Icon(Icons.play_arrow, size: 16),
              label: Text(_startingService
                  ? 'Starting Tailscale...'
                  : 'Start Tailscale'),
            ),
          );
          actions.add(
            TextButton.icon(
              onPressed: () =>
                  openAppUrl(context, 'https://tailscale.com/download'),
              icon: const Icon(Icons.help_outline, size: 16),
              label: const Text('Tailscale setup help'),
            ),
          );
          break;
        case TailscaleConnectionState.approvalNeeded:
          actions.add(
            FilledButton.icon(
              onPressed: () => openAppUrl(
                context,
                'https://login.tailscale.com/admin/machines',
              ),
              icon: const Icon(Icons.open_in_new, size: 16),
              label: const Text('Review device approval'),
            ),
          );
          break;
        case TailscaleConnectionState.needsSignIn:
        case TailscaleConnectionState.disconnected:
        case TailscaleConnectionState.unknown:
          actions.add(_connectTailscaleButton());
          if (tsStatus.showLogout) {
            actions.add(_logoutTailscaleButton());
          }
          break;
        case TailscaleConnectionState.connected:
          actions.add(_disconnectTailscaleButton());
          actions.add(_logoutTailscaleButton());
          break;
      }
    } else if (healthState != 'healthy' &&
        info?.label != 'Not installed' &&
        info?.label != 'Disabled') {
      actions.add(
        FilledButton.icon(
          onPressed: _connecting ? null : _connectRemoteAccess,
          icon: _connecting
              ? const SizedBox(
                  width: 16,
                  height: 16,
                  child: CircularProgressIndicator(strokeWidth: 2),
                )
              : const Icon(Icons.link, size: 16),
          label: Text(
            _connecting ? 'Connecting...' : 'Connect ${p.displayName}',
          ),
        ),
      );
    }
    actions.add(
      OutlinedButton.icon(
        onPressed: _checking ? null : _testHealth,
        icon: _checking
            ? const SizedBox(
                width: 14,
                height: 14,
                child: CircularProgressIndicator(strokeWidth: 2),
              )
            : const Icon(Icons.refresh, size: 16),
        label: const Text('Check status'),
      ),
    );

    Widget? signInDetails;
    if (_authUrl.isNotEmpty) {
      signInDetails = Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          SelectableText('Sign-in link: $_authUrl'),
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
                  message: '${p.displayName} sign-in link copied',
                ),
                icon: const Icon(Icons.copy, size: 16),
                label: const Text('Copy link'),
              ),
            ],
          ),
          if (_pollTimer != null)
            const Padding(
              padding: EdgeInsets.only(top: 4),
              child: Text(
                'Waiting for sign-in completion (auto-checking)...',
                style: TextStyle(fontSize: 12, fontStyle: FontStyle.italic),
              ),
            ),
        ],
      );
    } else if (isTailscale &&
        tsStatus.state == TailscaleConnectionState.approvalNeeded &&
        _pollTimer != null) {
      signInDetails = const Text(
        'Waiting for tailnet admin approval (auto-checking)...',
        style: TextStyle(fontSize: 12, fontStyle: FontStyle.italic),
      );
    }

    return ProviderSetupCard(
      title: '${p.displayName} setup',
      status: status,
      statusKind: statusKind,
      message: guidance,
      nextSteps: isTailscale ? tsStatus.nextSteps : (info?.nextSteps ?? const []),
      copyableCommand:
          isTailscale ? tsStatus.copyableCommand : (info?.copyableCommand ?? ''),
      copyableLabel:
          isTailscale ? tsStatus.copyableLabel : (info?.copyableLabel ?? ''),
      actions: actions,
      details: signInDetails,
    );
  }

  Widget _buildGeneralSetupCard(
    BuildContext context,
    ProviderMeta p,
    String healthState,
    String healthMessage,
  ) {
    final info = IntegrationStatusInfo.fromProvider(
      provider: p,
      healthState: healthState,
      healthMessage: healthMessage,
      enabled: _enabled,
      checking: _checking,
      isSystemProvider: _isSystemProvider,
      hostOs: widget.nodes.status?.os ?? '',
      health: _health,
    );

    final actions = <Widget>[
      if ((p.id == 'caddy' || p.id == 'cloudflared') &&
          info.label == 'Service not running')
        FilledButton.icon(
          onPressed: _startingService
              ? null
              : () async {
                  setState(() => _startingService = true);
                  try {
                    await widget.nodes.client
                        .startIngressService(providerId: p.id);
                    await _testHealth();
                  } catch (e) {
                    if (context.mounted) {
                      showErrorSnackBar(
                          context, 'Could not start ${p.displayName}', e);
                    }
                  } finally {
                    if (mounted) setState(() => _startingService = false);
                  }
                },
          icon: _startingService
              ? const SizedBox(
                  width: 14,
                  height: 14,
                  child: CircularProgressIndicator(strokeWidth: 2),
                )
              : const Icon(Icons.play_arrow, size: 16),
          label: Text(_startingService
              ? 'Starting ${p.displayName}...'
              : 'Start ${p.displayName}'),
        ),
      OutlinedButton.icon(
        onPressed: _checking ? null : _testHealth,
        icon: _checking
            ? const SizedBox(
                width: 14,
                height: 14,
                child: CircularProgressIndicator(strokeWidth: 2),
              )
            : const Icon(Icons.refresh, size: 16),
        label: const Text('Check status'),
      ),
    ];

    if (p.category == 'notifier' &&
        _enabled &&
        IntegrationStatusInfo.isConfigured(p)) {
      actions.add(
        OutlinedButton.icon(
          onPressed: () async {
            final messenger = ScaffoldMessenger.of(context);
            try {
              await widget.nodes.client.sendTestAlert();
              if (mounted) {
                messenger.showSnackBar(
                  const SnackBar(
                    content: Text('Test alert sent to enabled notifiers'),
                  ),
                );
              }
            } catch (e) {
              if (mounted) {
                messenger.showSnackBar(
                  SnackBar(
                    content: Text(
                        'Test alert failed (save & enable provider first): $e'),
                  ),
                );
              }
            }
          },
          icon: const Icon(Icons.notifications_active_outlined, size: 16),
          label: const Text('Send Test Alert'),
        ),
      );
    }

    if (p.category == 'cert' &&
        (p.hasCapability('trust_root_export') || p.id == 'local_ca')) {
      actions.add(
        OutlinedButton.icon(
          onPressed: () async {
            final messenger = ScaffoldMessenger.of(context);
            try {
              final pem =
                  await widget.nodes.client.getTrustRootPEM(providerId: p.id);
              if (context.mounted) {
                copyToClipboard(
                  context,
                  pem,
                  message: 'Copied ${p.displayName} Root CA PEM to clipboard',
                );
              }
            } catch (e) {
              if (mounted) {
                messenger.showSnackBar(
                  SnackBar(content: Text('Fetch Root CA failed: $e')),
                );
              }
            }
          },
          icon: const Icon(Icons.verified_user_outlined, size: 16),
          label: const Text('Copy Root CA (.crt)'),
        ),
      );
    }

    return ProviderSetupCard(
      title: '${p.displayName} status & next steps',
      status: info.label,
      statusKind: info.statusKind,
      message: info.message,
      nextSteps: info.nextSteps,
      copyableCommand: info.copyableCommand,
      copyableLabel: info.copyableLabel,
      actions: actions,
    );
  }

  Widget _buildGroupedSettingsForm(
    BuildContext context,
    HomeopsPalette? palette,
    ProviderMeta p,
  ) {
    final props =
        (p.configSchema['properties'] as Map<String, dynamic>?) ?? const {};
    if (props.isEmpty) {
      return const Text('No configuration fields required.');
    }

    final connectionKeys = <String>{};
    final advancedKeys = <String>{};
    final optionKeys = <String>{};

    for (final entry in props.entries) {
      final key = entry.key;
      final lower = key.toLowerCase();
      final spec = entry.value as Map<String, dynamic>? ?? const {};
      final format = spec['format']?.toString() ?? '';

      if (lower == 'binary' ||
          lower.contains('socket') ||
          lower.contains('host') && lower.contains('docker') ||
          lower.contains('configpath') ||
          lower.contains('datadir') ||
          lower.contains('timeout') ||
          lower.contains('ca_cert')) {
        advancedKeys.add(key);
      } else if (format == 'secret' ||
          format == 'password' ||
          lower.contains('key') ||
          lower.contains('token') ||
          lower.contains('secret') ||
          lower.contains('password') ||
          lower.contains('url') ||
          lower.contains('endpoint') ||
          lower.contains('issuer') ||
          lower.contains('clientid') ||
          lower.contains('webhook') ||
          lower.contains('topic') ||
          lower.contains('repo')) {
        connectionKeys.add(key);
      } else {
        optionKeys.add(key);
      }
    }

    // If only one bucket has fields and there are no advanced fields, render directly.
    if (advancedKeys.isEmpty &&
        (connectionKeys.isEmpty || optionKeys.isEmpty)) {
      return SchemaFormBuilder(
        schema: p.configSchema,
        initialValues: _formValues,
        savedSecrets: p.configuredSecrets.toSet(),
        onChanged: (vals) => _formValues.addAll(vals),
      );
    }

    Widget sectionTitle(String text) => Padding(
          padding: const EdgeInsets.only(top: 6, bottom: 8),
          child: Text(
            text,
            style: TextStyle(
              fontSize: 12.5,
              fontWeight: FontWeight.w700,
              color: palette?.muted,
            ),
          ),
        );

    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        if (connectionKeys.isNotEmpty) ...[
          sectionTitle('Connection & Credentials'),
          SchemaFormBuilder(
            schema: p.configSchema,
            initialValues: _formValues,
            savedSecrets: p.configuredSecrets.toSet(),
            includeKeys: connectionKeys,
            onChanged: (vals) => _formValues.addAll(vals),
          ),
        ],
        if (optionKeys.isNotEmpty) ...[
          sectionTitle('Options & Behavior'),
          SchemaFormBuilder(
            schema: p.configSchema,
            initialValues: _formValues,
            savedSecrets: p.configuredSecrets.toSet(),
            includeKeys: optionKeys,
            onChanged: (vals) => _formValues.addAll(vals),
          ),
        ],
        if (advancedKeys.isNotEmpty)
          Theme(
            data: Theme.of(context).copyWith(dividerColor: Colors.transparent),
            child: ExpansionTile(
              tilePadding: EdgeInsets.zero,
              childrenPadding: const EdgeInsets.only(top: 4),
              title: Text(
                'Advanced / Host Overrides',
                style: TextStyle(
                  fontSize: 13,
                  fontWeight: FontWeight.w600,
                  color: palette?.muted,
                ),
              ),
              children: [
                SchemaFormBuilder(
                  schema: p.configSchema,
                  initialValues: _formValues,
                  savedSecrets: p.configuredSecrets.toSet(),
                  includeKeys: advancedKeys,
                  onChanged: (vals) => _formValues.addAll(vals),
                ),
              ],
            ),
          ),
      ],
    );
  }

  Widget _buildRemoteAccessPeersCard(
    BuildContext context,
    HomeopsPalette? palette,
  ) {
    final p = widget.provider;
    return SectionCard(
      title: '${p.displayName} Peers (${_peers.length})',
      subtitle:
          'Connect this node to the mesh network and inspect reachable devices.',
      trailing: IconButton(
        tooltip: 'Refresh peers',
        onPressed: _loadingPeers ? null : _loadPeers,
        icon: _loadingPeers
            ? const SizedBox(
                width: 16,
                height: 16,
                child: CircularProgressIndicator(strokeWidth: 2),
              )
            : const Icon(Icons.refresh, size: 18),
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          const SizedBox(height: 12),
          if (_peersError.isNotEmpty)
            Text(
              _peersError,
              style: TextStyle(
                  color: palette?.warning ?? Colors.amber, fontSize: 12.5),
            )
          else if (_peers.isEmpty)
            Text(
              'No peers reported yet. Connect ${p.displayName} on this host and another device to see them here.',
              style: TextStyle(color: palette?.muted, fontSize: 12.5),
            )
          else
            Column(
              children: [
                for (final peer in _peers)
                  Padding(
                    padding: const EdgeInsets.only(bottom: 8),
                    child: ElevatedPanel(
                      padding: const EdgeInsets.symmetric(
                          horizontal: 12, vertical: 10),
                      child: Row(
                        children: [
                          Icon(
                            peer['online'] == true
                                ? Icons.devices
                                : Icons.devices_other,
                            size: 16,
                            color: peer['online'] == true
                                ? (palette?.healthy ?? Colors.green)
                                : palette?.muted,
                          ),
                          const SizedBox(width: 10),
                          Expanded(
                            child: Column(
                              crossAxisAlignment: CrossAxisAlignment.start,
                              children: [
                                Text(
                                  peer['name']?.toString() ??
                                      peer['hostname']?.toString() ??
                                      'Peer',
                                  style: const TextStyle(
                                      fontWeight: FontWeight.w600,
                                      fontSize: 13),
                                ),
                                if ((peer['ip']?.toString() ?? '').isNotEmpty)
                                  Text(
                                    '${peer['ip']}${(peer['os']?.toString() ?? '').isNotEmpty ? ' • ${peer['os']}' : ''}',
                                    style: TextStyle(
                                        fontSize: 11.5, color: palette?.muted),
                                  ),
                              ],
                            ),
                          ),
                          StatusPill(
                            label:
                                peer['online'] == true ? 'Online' : 'Offline',
                            kind: peer['online'] == true ? 'healthy' : 'info',
                          ),
                        ],
                      ),
                    ),
                  ),
              ],
            ),
        ],
      ),
    );
  }
}
