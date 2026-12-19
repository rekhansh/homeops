import 'dart:async';

import 'package:material_ui/material_ui.dart';

import '../../core/models/models.dart';
import '../../core/nodes/node_manager.dart';
import '../../theme/theme_tokens.dart';
import '../../widgets/ui_kit.dart';
import '../providers/provider_detail_screen.dart';

class _ChatEntry {
  const _ChatEntry({
    required this.role,
    required this.content,
    this.inspections = const [],
    this.proposedActions = const [],
    this.providerId = '',
  });

  final String role;
  final String content;
  final List<AIToolInspection> inspections;
  final List<AIProposedAction> proposedActions;
  final String providerId;
}

/// Safe, read-only-first AI Diagnostics panel with explicit confirmation gates for mutating actions.
class AIDiagnosticsPanel extends StatefulWidget {
  const AIDiagnosticsPanel({
    super.key,
    required this.nodes,
    this.initialAppId,
    this.onClose,
  });

  final NodeManager nodes;
  final String? initialAppId;
  final VoidCallback? onClose;

  @override
  State<AIDiagnosticsPanel> createState() => _AIDiagnosticsPanelState();
}

class _AIDiagnosticsPanelState extends State<AIDiagnosticsPanel> {
  final _inputCtrl = TextEditingController();
  final List<_ChatEntry> _entries = [];
  bool _sending = false;
  String? _error;
  String _selectedProviderId = '';
  List<AISkill> _skills = const [
    AISkill(id: 'host_health', name: 'Host Health', category: 'system', description: 'Host OS, arch, GPU, and runtime readiness'),
    AISkill(id: 'app_status', name: 'App Status', category: 'apps', description: 'Installed apps, status, and URLs'),
    AISkill(id: 'app_logs', name: 'App Logs', category: 'apps', description: 'Recent container logs and recovery actions'),
    AISkill(id: 'routing_audit', name: 'Routing & SSL', category: 'networking', description: 'Routing defaults, SSL depth, and path compatibility'),
    AISkill(id: 'provider_health', name: 'Providers', category: 'providers', description: 'Enabled DNS, Ingress, Tunnel, and Remote Access providers'),
    AISkill(id: 'backup_audit', name: 'Backups', category: 'backups', description: 'Backup targets and recent snapshots'),
  ];
  final Set<String> _selectedSkills = {};

  List<ProviderMeta> get _aiProviders =>
      widget.nodes.providers.where((p) => p.category == 'ai').toList();

  ProviderMeta? get _selectedProvider {
    if (_selectedProviderId.isEmpty ||
        _selectedProviderId == 'local_inspector') {
      return null;
    }
    return _aiProviders.where((p) => p.id == _selectedProviderId).firstOrNull;
  }

  @override
  void initState() {
    super.initState();
    _syncDefaultProvider();
    unawaited(_loadSkills());
  }

  Future<void> _loadSkills() async {
    try {
      final fetched = await widget.nodes.client.listAISkills();
      if (mounted && fetched.isNotEmpty) {
        setState(() => _skills = fetched);
      }
    } catch (_) {
      // Keep built-in defaults if backend is older or offline in tests.
    }
  }

  @override
  void didUpdateWidget(covariant AIDiagnosticsPanel oldWidget) {
    super.didUpdateWidget(oldWidget);
    if (_selectedProviderId.isEmpty) {
      _syncDefaultProvider();
    }
  }

  void _syncDefaultProvider() {
    final enabled = _aiProviders.where((p) => p.enabled).firstOrNull;
    if (enabled != null) {
      _selectedProviderId = enabled.id;
    } else if (_aiProviders.isNotEmpty) {
      _selectedProviderId = 'local_inspector';
    } else {
      _selectedProviderId = 'local_inspector';
    }
  }

  @override
  void dispose() {
    _inputCtrl.dispose();
    super.dispose();
  }

  Future<void> _send([String? preset]) async {
    final text = (preset ?? _inputCtrl.text).trim();
    if (text.isEmpty || _sending) return;
    if (preset == null) _inputCtrl.clear();

    setState(() {
      _entries.add(_ChatEntry(role: 'user', content: text));
      _sending = true;
      _error = null;
    });

    try {
      final history = _entries
          .map((e) => {'role': e.role, 'content': e.content})
          .toList();
      final resp = await widget.nodes.client.aiChat(
        appId: widget.initialAppId,
        providerId:
            _selectedProviderId.isNotEmpty ? _selectedProviderId : null,
        skills: _selectedSkills.isNotEmpty ? _selectedSkills.toList() : null,
        messages: history,
      );
      if (!mounted) return;
      setState(() {
        _entries.add(
          _ChatEntry(
            role: 'assistant',
            content: resp.reply,
            inspections: resp.inspections,
            proposedActions: resp.proposedActions,
            providerId: resp.providerId,
          ),
        );
      });
    } catch (e) {
      if (mounted) setState(() => _error = e.toString());
    } finally {
      if (mounted) setState(() => _sending = false);
    }
  }

  Future<void> _confirmAndExecute(AIProposedAction proposal) async {
    final confirmed = await showDialog<bool>(
      context: context,
      builder: (ctx) => AlertDialog(
        title: Text(proposal.confirmLabel),
        content: Text(
          'Execute "${proposal.action}" on ${proposal.appId}?\n\nReason: ${proposal.reason}',
        ),
        actions: [
          TextButton(onPressed: () => Navigator.pop(ctx, false), child: const Text('Cancel')),
          FilledButton(onPressed: () => Navigator.pop(ctx, true), child: const Text('Confirm & Execute')),
        ],
      ),
    );
    if (confirmed != true || !mounted) return;

    try {
      await widget.nodes.client.aiExecute(
        appId: proposal.appId,
        action: proposal.action,
        confirmed: true,
      );
      await widget.nodes.refreshAll();
      if (mounted) {
        ScaffoldMessenger.of(context).showSnackBar(
          SnackBar(content: Text('Executed ${proposal.action} on ${proposal.appId}')),
        );
      }
    } catch (e) {
      if (mounted) showErrorSnackBar(context, 'Action failed', e);
    }
  }

  @override
  Widget build(BuildContext context) {
    final palette = Theme.of(context).extension<HomeopsPalette>();
    final primary = Theme.of(context).colorScheme.primary;

    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        Container(
          height: 56,
          padding: const EdgeInsets.symmetric(horizontal: 16),
          decoration: BoxDecoration(
            border: Border(bottom: BorderSide(color: palette?.border ?? Theme.of(context).dividerColor)),
          ),
          child: Row(
            children: [
              Icon(Icons.auto_awesome, size: 18, color: primary),
              const SizedBox(width: 8),
              const Expanded(
                child: Text(
                  'AI Diagnostics',
                  style: TextStyle(fontWeight: FontWeight.w700, fontSize: 15),
                ),
              ),
              if (widget.onClose != null)
                IconButton(
                  tooltip: 'Close AI drawer',
                  icon: const Icon(Icons.close, size: 18),
                  onPressed: widget.onClose,
                ),
            ],
          ),
        ),
        _buildProviderSelectorBar(context, palette),
        _buildSkillsBar(context, palette),
        Expanded(
          child: _entries.isEmpty
              ? ListView(
                  padding: const EdgeInsets.all(16),
                  children: [
                    Text(
                      'Ask about unhealthy containers, logs, or host readiness. Diagnostics use read-only tools first and never mutate services without your confirmation.',
                      style: TextStyle(fontSize: 12.5, color: palette?.muted, height: 1.4),
                    ),
                    const SizedBox(height: 14),
                    Wrap(
                      spacing: 8,
                      runSpacing: 8,
                      children: [
                        for (final prompt in [
                          if (widget.initialAppId != null) 'Why is ${widget.initialAppId} unhealthy?',
                          'Check unhealthy apps and recent logs',
                          'Audit routing, Cloudflare SSL, and providers',
                          'Run a full audit across host, apps, routing, and backups',
                        ])
                          ActionChip(
                            label: ConstrainedBox(
                              constraints: const BoxConstraints(maxWidth: 270),
                              child: Text(
                                prompt,
                                style: const TextStyle(fontSize: 12),
                                softWrap: true,
                              ),
                            ),
                            onPressed: () => unawaited(_send(prompt)),
                          ),
                      ],
                    ),
                  ],
                )
              : ListView.separated(
                  padding: const EdgeInsets.all(14),
                  itemCount: _entries.length,
                  separatorBuilder: (_, __) => const SizedBox(height: 10),
                  itemBuilder: (context, i) {
                    final e = _entries[i];
                    final isUser = e.role == 'user';
                    return Container(
                      padding: const EdgeInsets.all(12),
                      decoration: BoxDecoration(
                        color: isUser
                            ? primary.withValues(alpha: 0.12)
                            : (palette?.elevated ?? Theme.of(context).colorScheme.secondary),
                        borderRadius: BorderRadius.circular(12),
                        border: Border.all(color: palette?.border ?? Theme.of(context).dividerColor),
                      ),
                      child: Column(
                        crossAxisAlignment: CrossAxisAlignment.start,
                        children: [
                          Row(
                            children: [
                              Text(
                                isUser ? 'You' : 'HomeOps AI (${e.providerId})',
                                style: TextStyle(fontSize: 11, fontWeight: FontWeight.w700, color: palette?.muted),
                              ),
                            ],
                          ),
                          const SizedBox(height: 6),
                          SelectableText(e.content, style: const TextStyle(fontSize: 13, height: 1.4)),
                          if (e.inspections.isNotEmpty) ...[
                            const SizedBox(height: 8),
                            Wrap(
                              spacing: 6,
                              runSpacing: 6,
                              children: e.inspections
                                  .map(
                                    (ins) => StatusPill(
                                      label: ins.target.isNotEmpty ? '${ins.tool}: ${ins.target}' : ins.tool,
                                      kind: 'info',
                                    ),
                                  )
                                  .toList(),
                            ),
                          ],
                          if (e.proposedActions.isNotEmpty) ...[
                            const SizedBox(height: 10),
                            for (final act in e.proposedActions)
                              Padding(
                                padding: const EdgeInsets.only(top: 6),
                                child: OutlinedButton.icon(
                                  onPressed: () => _confirmAndExecute(act),
                                  icon: const Icon(Icons.play_circle_outline, size: 16),
                                  label: Text(act.confirmLabel),
                                ),
                              ),
                          ],
                        ],
                      ),
                    );
                  },
                ),
        ),
        if (_error != null)
          Padding(
            padding: const EdgeInsets.fromLTRB(12, 0, 12, 8),
            child: CopyableErrorBanner(message: _error!),
          ),
        Padding(
          padding: const EdgeInsets.all(12),
          child: Row(
            children: [
              Expanded(
                child: TextField(
                  controller: _inputCtrl,
                  onSubmitted: (_) => unawaited(_send()),
                  decoration: const InputDecoration(
                    hintText: 'Ask diagnostics...',
                    isDense: true,
                  ),
                ),
              ),
              const SizedBox(width: 8),
              IconButton.filled(
                onPressed: _sending ? null : () => unawaited(_send()),
                icon: _sending
                    ? const SizedBox(width: 16, height: 16, child: CircularProgressIndicator(strokeWidth: 2))
                    : const Icon(Icons.send, size: 18),
              ),
            ],
          ),
        ),
      ],
    );
  }

  Widget _buildSkillsBar(
    BuildContext context,
    HomeopsPalette? palette,
  ) {
    return Container(
      width: double.infinity,
      padding: const EdgeInsets.fromLTRB(12, 6, 12, 8),
      decoration: BoxDecoration(
        border: Border(
          bottom: BorderSide(
            color: palette?.border ?? Theme.of(context).dividerColor,
          ),
        ),
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Row(
            children: [
              Expanded(
                child: Text(
                  _selectedSkills.isEmpty
                      ? 'Skills: Auto (combines based on prompt)'
                      : 'Skills: ${_selectedSkills.length} combined',
                  overflow: TextOverflow.ellipsis,
                  style: TextStyle(
                    fontSize: 11,
                    fontWeight: FontWeight.w600,
                    color: palette?.muted,
                  ),
                ),
              ),
              if (_selectedSkills.isNotEmpty)
                TextButton(
                  style: TextButton.styleFrom(
                    visualDensity: VisualDensity.compact,
                    padding: const EdgeInsets.symmetric(horizontal: 6),
                    minimumSize: Size.zero,
                  ),
                  onPressed: () => setState(() => _selectedSkills.clear()),
                  child: const Text('Auto', style: TextStyle(fontSize: 11)),
                ),
            ],
          ),
          const SizedBox(height: 4),
          SingleChildScrollView(
            scrollDirection: Axis.horizontal,
            child: Row(
              children: [
                for (final sk in _skills)
                  Padding(
                    padding: const EdgeInsets.only(right: 6),
                    child: Tooltip(
                      message: sk.description,
                      child: FilterChip(
                        label: Text(sk.name, style: const TextStyle(fontSize: 11)),
                        selected: _selectedSkills.contains(sk.id),
                        visualDensity: VisualDensity.compact,
                        materialTapTargetSize: MaterialTapTargetSize.shrinkWrap,
                        onSelected: (selected) => setState(() {
                          if (selected) {
                            _selectedSkills.add(sk.id);
                          } else {
                            _selectedSkills.remove(sk.id);
                          }
                        }),
                      ),
                    ),
                  ),
              ],
            ),
          ),
        ],
      ),
    );
  }

  Widget _buildProviderSelectorBar(
    BuildContext context,
    HomeopsPalette? palette,
  ) {
    final providers = _aiProviders;
    final currentId = providers.any((p) => p.id == _selectedProviderId)
        ? _selectedProviderId
        : 'local_inspector';
    final selected = _selectedProvider;
    final needsSetup = selected != null &&
        !selected.enabled &&
        selected.configuredSecrets.isEmpty &&
        selected.configuredSettings.isEmpty;

    return Container(
      padding: const EdgeInsets.fromLTRB(12, 8, 12, 8),
      decoration: BoxDecoration(
        border: Border(
          bottom: BorderSide(
            color: palette?.border ?? Theme.of(context).dividerColor,
          ),
        ),
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          Row(
            children: [
              Text(
                'Model / AI:',
                style: TextStyle(
                  fontSize: 12,
                  fontWeight: FontWeight.w600,
                  color: palette?.muted,
                ),
              ),
              const SizedBox(width: 8),
              Expanded(
                child: DropdownButtonFormField<String>(
                  initialValue: currentId,
                  isExpanded: true,
                  isDense: true,
                  decoration: const InputDecoration(
                    isDense: true,
                    contentPadding:
                        EdgeInsets.symmetric(horizontal: 10, vertical: 8),
                  ),
                  items: [
                    const DropdownMenuItem(
                      value: 'local_inspector',
                      child: Text(
                        'Local Inspector (Offline)',
                        overflow: TextOverflow.ellipsis,
                        style: TextStyle(fontSize: 12.5),
                      ),
                    ),
                    for (final p in providers)
                      DropdownMenuItem(
                        value: p.id,
                        child: Text(
                          p.enabled
                              ? '${p.displayName} (Active)'
                              : p.displayName,
                          overflow: TextOverflow.ellipsis,
                          style: const TextStyle(fontSize: 12.5),
                        ),
                      ),
                  ],
                  onChanged: _sending
                      ? null
                      : (val) {
                          if (val == null) return;
                          setState(() => _selectedProviderId = val);
                        },
                ),
              ),
              if (selected != null) ...[
                const SizedBox(width: 6),
                IconButton(
                  tooltip: 'Configure ${selected.displayName}',
                  visualDensity: VisualDensity.compact,
                  onPressed: () async {
                    await Navigator.of(context).push<void>(
                      MaterialPageRoute(
                        builder: (_) => ProviderDetailScreen(
                          nodes: widget.nodes,
                          provider: selected,
                        ),
                      ),
                    );
                    if (mounted) setState(() {});
                  },
                  icon: const Icon(Icons.tune, size: 17),
                ),
              ],
            ],
          ),
          if (needsSetup) ...[
            const SizedBox(height: 6),
            Row(
              children: [
                Icon(Icons.info_outline,
                    size: 14, color: palette?.warning ?? Colors.amber),
                const SizedBox(width: 6),
                Expanded(
                  child: Text(
                    '${selected.displayName} is not configured yet. Configure it or switch to Local Inspector.',
                    style: TextStyle(
                      fontSize: 11.5,
                      color: palette?.warning ?? Colors.amber,
                    ),
                  ),
                ),
              ],
            ),
          ],
        ],
      ),
    );
  }
}
