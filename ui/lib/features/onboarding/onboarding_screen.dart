import 'package:material_ui/material_ui.dart';

import '../../core/nodes/node_manager.dart';
import '../../theme/theme_tokens.dart';
import '../../widgets/brand_icons.dart';
import '../../widgets/qr_pairing_dialog.dart';
import '../../widgets/ui_kit.dart';

class OnboardingScreen extends StatefulWidget {
  const OnboardingScreen({super.key, required this.nodes});
  final NodeManager nodes;

  @override
  State<OnboardingScreen> createState() => _OnboardingScreenState();
}

class _OnboardingScreenState extends State<OnboardingScreen> {
  final _nodeNameCtrl = TextEditingController(text: 'homelab-node');
  final _dataRootCtrl = TextEditingController();
  final _passCtrl = TextEditingController();
  final _urlCtrl = TextEditingController();
  final _pairTokenCtrl = TextEditingController();
  bool _submitting = false;
  bool _obscurePass = true;
  bool _showEndpointEditor = false;
  String? _localError;

  @override
  void initState() {
    super.initState();
    _urlCtrl.text = widget.nodes.activeNode.baseUrl;
    _syncDefaultDataRoot();
  }

  @override
  void didUpdateWidget(covariant OnboardingScreen oldWidget) {
    super.didUpdateWidget(oldWidget);
    _syncDefaultDataRoot();
  }

  void _syncDefaultDataRoot() {
    final incoming = widget.nodes.status?.dataRoot ?? '';
    if (_dataRootCtrl.text.isEmpty && incoming.isNotEmpty) {
      _dataRootCtrl.text = incoming;
    }
  }

  @override
  void dispose() {
    _nodeNameCtrl.dispose();
    _dataRootCtrl.dispose();
    _passCtrl.dispose();
    _urlCtrl.dispose();
    _pairTokenCtrl.dispose();
    super.dispose();
  }

  Future<void> _submitInit() async {
    setState(() {
      _submitting = true;
      _localError = null;
    });
    try {
      await widget.nodes.initializeNode(
        _nodeNameCtrl.text.trim(),
        _dataRootCtrl.text.trim(),
        _passCtrl.text,
      );
    } catch (e) {
      setState(() => _localError = e.toString());
    } finally {
      if (mounted) setState(() => _submitting = false);
    }
  }

  Future<void> _submitLogin() async {
    setState(() {
      _submitting = true;
      _localError = null;
    });
    try {
      await widget.nodes.signIn(_passCtrl.text);
    } catch (e) {
      setState(() => _localError = e.toString());
    } finally {
      if (mounted) setState(() => _submitting = false);
    }
  }

  Future<void> _connectRemote() async {
    final pairTok = _pairTokenCtrl.text.trim();
    if (pairTok.startsWith('homeops://') || pairTok.startsWith('{')) {
      try {
        await widget.nodes.pairFromPayload(
          pairTok,
          fallbackUrl: _urlCtrl.text.trim(),
        );
      } catch (e) {
        setState(() => _localError = e.toString());
      }
      return;
    }
    final url = _urlCtrl.text.trim();
    if (url.isEmpty) return;
    if (pairTok.isNotEmpty) {
      try {
        await widget.nodes.pairAndAddNode('Remote Node', url, pairTok);
      } catch (e) {
        setState(() => _localError = e.toString());
      }
      return;
    }
    widget.nodes.addAndSelectNode('Remote Node', url);
  }

  @override
  Widget build(BuildContext context) {
    _syncDefaultDataRoot();
    final status = widget.nodes.status;
    final preflight = widget.nodes.preflight;
    final initialized = status?.initialized ?? false;
    final palette = Theme.of(context).extension<HomeopsPalette>();
    final primary = Theme.of(context).colorScheme.primary;
    final errText = _localError ?? widget.nodes.error;

    return Scaffold(
      body: Center(
        child: SingleChildScrollView(
          padding: responsivePagePadding(context),
          child: ConstrainedBox(
            constraints: BoxConstraints(maxWidth: initialized ? 440 : 880),
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.stretch,
              children: [
                Column(
                  children: [
                    HomeopsAppIcon(
                      size: 52,
                      backgroundColor: palette?.elevated ?? const Color(0xFF1C2436),
                      foregroundColor: primary,
                    ),
                    const SizedBox(height: 14),
                    Text(
                      initialized ? 'Unlock HomeOps' : 'Welcome to HomeOps',
                      textAlign: TextAlign.center,
                      style: Theme.of(context).textTheme.headlineSmall?.copyWith(
                            fontWeight: FontWeight.w700,
                            letterSpacing: -0.4,
                          ),
                    ),
                    const SizedBox(height: 6),
                    Text(
                      initialized
                          ? 'Enter your vault passphrase to manage ${status?.nodeName.isNotEmpty == true ? status!.nodeName : widget.nodes.activeNode.name}'
                          : 'Set up your homelab node, storage root, and encrypted vault.',
                      textAlign: TextAlign.center,
                      style: Theme.of(context).textTheme.bodySmall?.copyWith(color: palette?.muted),
                    ),
                  ],
                ),
                const SizedBox(height: 22),

                if (errText != null) ...[
                  CopyableErrorBanner(
                    message: errText,
                    trailing: IconButton(
                      visualDensity: VisualDensity.compact,
                      tooltip: 'Retry connection',
                      icon: const Icon(Icons.refresh, size: 18),
                      onPressed: widget.nodes.refreshAll,
                    ),
                  ),
                  const SizedBox(height: 16),
                ],

                if (initialized)
                  _buildAuthCard(context, palette, preflight, initialized: true)
                else
                  LayoutBuilder(
                    builder: (context, constraints) {
                      final isWide = constraints.maxWidth >= 720;
                      final preflightCard = _buildPreflightCard(context, preflight, palette);
                      final formCard = _buildAuthCard(context, palette, preflight, initialized: false);
                      if (isWide) {
                        return Row(
                          crossAxisAlignment: CrossAxisAlignment.start,
                          children: [
                            if (preflight != null) ...[
                              Expanded(flex: 5, child: preflightCard),
                              const SizedBox(width: 16),
                            ],
                            Expanded(flex: 6, child: formCard),
                          ],
                        );
                      }
                      return Column(
                        children: [
                          if (preflight != null) ...[
                            preflightCard,
                            const SizedBox(height: 16),
                          ],
                          formCard,
                        ],
                      );
                    },
                  ),

                const SizedBox(height: 14),
                Center(
                  child: Wrap(
                    spacing: 8,
                    crossAxisAlignment: WrapCrossAlignment.center,
                    children: [
                      Text(
                        widget.nodes.activeNode.baseUrl,
                        style: TextStyle(fontSize: 12, color: palette?.muted),
                      ),
                      TextButton(
                        onPressed: () => setState(() => _showEndpointEditor = !_showEndpointEditor),
                        child: Text(_showEndpointEditor ? 'Hide Server' : 'Switch Server'),
                      ),
                      TextButton.icon(
                        onPressed: () => showPairPayloadImportDialog(
                          context,
                          widget.nodes,
                          fallbackUrl: _urlCtrl.text.trim(),
                        ),
                        icon: const Icon(Icons.qr_code_scanner, size: 16),
                        label: const Text('Pair via QR / Link'),
                      ),
                    ],
                  ),
                ),
                if (_showEndpointEditor) ...[
                  const SizedBox(height: 8),
                  Card(
                    child: Padding(
                      padding: const EdgeInsets.all(14),
                      child: Column(
                        children: [
                          TextField(
                            controller: _urlCtrl,
                            decoration: const InputDecoration(
                              labelText: 'Node URL',
                              hintText: 'http://127.0.0.1:8080',
                              isDense: true,
                            ),
                          ),
                          const SizedBox(height: 10),
                          LayoutBuilder(
                            builder: (context, constraints) {
                              final narrow = constraints.maxWidth < 460;
                              final field = TextField(
                                controller: _pairTokenCtrl,
                                decoration: const InputDecoration(
                                  labelText: 'Pairing Token (optional)',
                                  hintText: 'Leave blank to sign in with password',
                                  isDense: true,
                                ),
                              );
                              final btn = FilledButton.tonal(
                                onPressed: _connectRemote,
                                child: const Text('Connect'),
                              );
                              if (narrow) {
                                return Column(
                                  crossAxisAlignment: CrossAxisAlignment.stretch,
                                  children: [field, const SizedBox(height: 10), btn],
                                );
                              }
                              return Row(
                                children: [
                                  Expanded(child: field),
                                  const SizedBox(width: 10),
                                  btn,
                                ],
                              );
                            },
                          ),
                        ],
                      ),
                    ),
                  ),
                ],
              ],
            ),
          ),
        ),
      ),
    );
  }

  Widget _buildPreflightCard(
    BuildContext context,
    dynamic preflight,
    HomeopsPalette? palette,
  ) {
    if (preflight == null) return const SizedBox.shrink();
    return Card(
      child: Padding(
        padding: const EdgeInsets.all(20),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Row(
              mainAxisAlignment: MainAxisAlignment.spaceBetween,
              children: [
                Expanded(
                  child: Text(
                    'Host Preflight (${preflight.os}/${preflight.arch})',
                    overflow: TextOverflow.ellipsis,
                    style: Theme.of(context).textTheme.titleMedium?.copyWith(fontWeight: FontWeight.w600),
                  ),
                ),
                const SizedBox(width: 8),
                StatusPill.fromStatus(preflight.runtimeReady ? 'pass' : 'warn'),
              ],
            ),
            const SizedBox(height: 12),
            ...preflight.checks.map<Widget>(
              (c) => Padding(
                padding: const EdgeInsets.only(bottom: 10),
                child: Row(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    Padding(
                      padding: const EdgeInsets.only(top: 2),
                      child: Icon(
                        c.status == 'pass'
                            ? Icons.check_circle
                            : c.status == 'warn'
                                ? Icons.warning_amber_rounded
                                : Icons.error,
                        size: 16,
                        color: c.status == 'pass'
                            ? (palette?.healthy ?? Colors.green)
                            : c.status == 'warn'
                                ? (palette?.warning ?? Colors.amber)
                                : Theme.of(context).colorScheme.error,
                      ),
                    ),
                    const SizedBox(width: 10),
                    Expanded(
                      child: Column(
                        crossAxisAlignment: CrossAxisAlignment.start,
                        children: [
                          Text(c.name, style: const TextStyle(fontWeight: FontWeight.w600, fontSize: 13)),
                          Text(
                            c.remediation.isNotEmpty ? '${c.detail}\n${c.remediation}' : c.detail,
                            style: TextStyle(fontSize: 12, color: palette?.muted),
                          ),
                        ],
                      ),
                    ),
                  ],
                ),
              ),
            ),
          ],
        ),
      ),
    );
  }

  Widget _buildAuthCard(
    BuildContext context,
    HomeopsPalette? palette,
    dynamic preflight, {
    required bool initialized,
  }) {
    final runtimeMissing = !initialized && preflight != null && !preflight.runtimeReady;
    return Card(
      child: Padding(
        padding: const EdgeInsets.all(22),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: [
            if (runtimeMissing) ...[
              Container(
                padding: const EdgeInsets.all(10),
                margin: const EdgeInsets.only(bottom: 12),
                decoration: BoxDecoration(
                  color: (palette?.warning ?? Colors.amber).withValues(alpha: 0.12),
                  borderRadius: BorderRadius.circular(8),
                ),
                child: const Text(
                  'Container runtime not detected yet. You can still initialize this node, then start Docker before deploying apps.',
                  style: TextStyle(fontSize: 12),
                ),
              ),
            ],
            if (!initialized) ...[
              TextField(
                controller: _nodeNameCtrl,
                decoration: const InputDecoration(
                  labelText: 'Node Name',
                  prefixIcon: Icon(Icons.dns_outlined, size: 18),
                ),
              ),
              const SizedBox(height: 12),
              TextField(
                controller: _dataRootCtrl,
                decoration: const InputDecoration(
                  labelText: 'Workload Data Root',
                  prefixIcon: Icon(Icons.folder_outlined, size: 18),
                ),
              ),
              const SizedBox(height: 12),
            ],
            TextField(
              controller: _passCtrl,
              obscureText: _obscurePass,
              decoration: InputDecoration(
                labelText: 'Admin & Vault Passphrase',
                prefixIcon: const Icon(Icons.lock_outline, size: 18),
                suffixIcon: IconButton(
                  icon: Icon(_obscurePass ? Icons.visibility_outlined : Icons.visibility_off_outlined, size: 18),
                  onPressed: () => setState(() => _obscurePass = !_obscurePass),
                ),
              ),
              onSubmitted: (_) => initialized ? _submitLogin() : _submitInit(),
            ),
            const SizedBox(height: 18),
            FilledButton(
              onPressed: _submitting ? null : (initialized ? _submitLogin : _submitInit),
              child: Padding(
                padding: const EdgeInsets.symmetric(vertical: 4),
                child: Text(
                  _submitting
                      ? 'Working...'
                      : (initialized ? 'Unlock Control Plane' : 'Initialize Node'),
                ),
              ),
            ),
          ],
        ),
      ),
    );
  }
}
