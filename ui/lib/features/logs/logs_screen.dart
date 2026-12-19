import 'dart:async';

import 'package:material_ui/material_ui.dart';

import '../../core/models/models.dart';
import '../../core/nodes/node_manager.dart';
import '../../theme/theme_tokens.dart';
import '../../widgets/ui_kit.dart';

class LogsScreen extends StatefulWidget {
  const LogsScreen({super.key, required this.nodes});

  final NodeManager nodes;

  @override
  State<LogsScreen> createState() => _LogsScreenState();
}

class _LogsScreenState extends State<LogsScreen> {
  String _tab = 'all'; // all | system | audit | events
  String _level = ''; // '' | error
  String _query = '';
  bool _loading = true;
  String? _error;
  List<SystemLogEntry> _logs = const [];

  @override
  void initState() {
    super.initState();
    unawaited(_load());
  }

  Future<void> _load() async {
    setState(() {
      _loading = true;
      _error = null;
    });
    try {
      final kind = (_tab == 'system' || _tab == 'audit') ? _tab : null;
      final list = await widget.nodes.client.listSystemLogs(
        kind: kind,
        level: _level.isEmpty ? null : _level,
        limit: 250,
      );
      if (!mounted) return;
      setState(() {
        _logs = list;
        _loading = false;
      });
    } catch (e) {
      if (!mounted) return;
      setState(() {
        _loading = false;
        _error = e.toString();
      });
    }
  }

  Future<void> _clear() async {
    if (_tab == 'events') {
      widget.nodes.clearEvents();
      setState(() {});
      return;
    }
    final kind = (_tab == 'system' || _tab == 'audit') ? _tab : null;
    try {
      await widget.nodes.client.clearSystemLogs(kind: kind);
      await _load();
    } catch (e) {
      if (mounted) showErrorSnackBar(context, 'Failed to clear logs', e);
    }
  }

  String _formatTs(DateTime? dt) {
    if (dt == null) return '--:--:--';
    final l = dt.toLocal();
    final hh = l.hour.toString().padLeft(2, '0');
    final mm = l.minute.toString().padLeft(2, '0');
    final ss = l.second.toString().padLeft(2, '0');
    return '$hh:$mm:$ss';
  }

  @override
  Widget build(BuildContext context) {
    final palette = Theme.of(context).extension<HomeopsPalette>();
    final events = widget.nodes.recentEvents;
    final q = _query.trim().toLowerCase();

    final filteredLogs = _logs.where((l) {
      if (q.isEmpty) return true;
      return l.message.toLowerCase().contains(q) ||
          l.detail.toLowerCase().contains(q) ||
          l.appId.toLowerCase().contains(q) ||
          l.source.toLowerCase().contains(q) ||
          l.action.toLowerCase().contains(q);
    }).toList();

    final filteredEvents = events.where((e) {
      if (q.isEmpty) return true;
      return e.event.appId.toLowerCase().contains(q) ||
          e.event.step.toLowerCase().contains(q) ||
          e.event.message.toLowerCase().contains(q);
    }).toList();

    String buildReport() {
      final buf = StringBuffer()
        ..writeln('Node: ${widget.nodes.status?.nodeName ?? widget.nodes.activeNode.name}')
        ..writeln('Filter: $_tab${_level.isNotEmpty ? ' ($_level)' : ''}');
      for (final l in filteredLogs) {
        buf.writeln('${_formatTs(l.createdAt)} [${l.kind}/${l.level}] ${l.source}${l.appId.isNotEmpty ? ' (${l.appId})' : ''}: ${l.message}${l.detail.isNotEmpty ? ' — ${l.detail}' : ''}');
      }
      return buf.toString();
    }

    return Padding(
      padding: responsivePagePadding(context),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          SectionHeader(
            title: 'System & Audit Logs',
            subtitle: 'Persisted control-plane errors, Compose stderr, mutating audit trail, and live events',
            trailing: Wrap(
              spacing: 8,
              runSpacing: 8,
              children: [
                ConstrainedBox(
                  constraints: BoxConstraints(
                    maxWidth: MediaQuery.sizeOf(context).width < 680 ? double.infinity : 220,
                  ),
                  child: TextField(
                    decoration: const InputDecoration(
                      hintText: 'Filter by app or error...',
                      prefixIcon: Icon(Icons.search, size: 18),
                      isDense: true,
                    ),
                    onChanged: (v) => setState(() => _query = v),
                  ),
                ),
                OutlinedButton.icon(
                  onPressed: () => copyToClipboard(context, buildReport(), message: 'Logs copied'),
                  icon: const Icon(Icons.copy, size: 16),
                  label: const Text('Copy'),
                ),
                OutlinedButton.icon(
                  onPressed: _loading ? null : _load,
                  icon: const Icon(Icons.refresh, size: 16),
                  label: const Text('Refresh'),
                ),
                OutlinedButton.icon(
                  onPressed: _clear,
                  icon: const Icon(Icons.delete_sweep_outlined, size: 16),
                  label: const Text('Clear'),
                ),
              ],
            ),
          ),
          const SizedBox(height: 12),
          Wrap(
            spacing: 8,
            runSpacing: 8,
            crossAxisAlignment: WrapCrossAlignment.center,
            children: [
              for (final opt in const [
                ('all', 'All Logs'),
                ('system', 'System'),
                ('audit', 'Audit'),
                ('events', 'Live Events'),
              ])
                ChoiceChip(
                  label: Text(opt.$2),
                  selected: _tab == opt.$1,
                  onSelected: (_) {
                    setState(() => _tab = opt.$1);
                    if (opt.$1 != 'events') unawaited(_load());
                  },
                ),
              if (_tab != 'events')
                FilterChip(
                  label: const Text('Errors Only'),
                  selected: _level == 'error',
                  onSelected: (v) {
                    setState(() => _level = v ? 'error' : '');
                    unawaited(_load());
                  },
                ),
            ],
          ),
          if (_error != null) ...[
            const SizedBox(height: 10),
            CopyableErrorBanner(message: _error!),
          ],
          const SizedBox(height: 12),
          Expanded(
            child: Container(
              padding: const EdgeInsets.all(14),
              decoration: BoxDecoration(
                color: const Color(0xFF05070B),
                borderRadius: BorderRadius.circular(12),
                border: Border.all(color: palette?.border ?? Theme.of(context).dividerColor),
              ),
              child: _tab == 'events'
                  ? (filteredEvents.isEmpty
                      ? const Center(
                          child: Text(
                            'No live events recorded yet in this session.',
                            style: TextStyle(fontSize: 13, color: Colors.grey),
                          ),
                        )
                      : ListView.builder(
                          itemCount: filteredEvents.length,
                          itemBuilder: (_, i) {
                            final e = filteredEvents[i];
                            return Padding(
                              padding: const EdgeInsets.only(bottom: 6),
                              child: SelectableText(
                                '${_formatTs(e.at)}  [${e.event.appId}] ${e.event.step} (${e.event.status}): ${e.event.message}',
                                style: const TextStyle(
                                  fontSize: 12.5,
                                  fontFamily: 'monospace',
                                  color: Color(0xFFCBD5E1),
                                ),
                              ),
                            );
                          },
                        ))
                  : (_loading
                      ? const Center(child: CircularProgressIndicator())
                      : filteredLogs.isEmpty
                          ? const Center(
                              child: Text(
                                'No persisted system or audit logs match the current filter.',
                                style: TextStyle(fontSize: 13, color: Colors.grey),
                              ),
                            )
                          : ListView.separated(
                              itemCount: filteredLogs.length,
                              separatorBuilder: (_, __) => Divider(
                                height: 12,
                                color: Colors.white.withValues(alpha: 0.06),
                              ),
                              itemBuilder: (_, i) {
                                final l = filteredLogs[i];
                                final color = l.level == 'error'
                                    ? const Color(0xFFFCA5A5)
                                    : (l.kind == 'audit'
                                        ? const Color(0xFF93C5FD)
                                        : const Color(0xFFCBD5E1));
                                return SelectableText(
                                  '${_formatTs(l.createdAt)}  [${l.kind}/${l.level}] ${l.source}'
                                  '${l.action.isNotEmpty ? ' • ${l.action}' : ''}'
                                  '${l.appId.isNotEmpty ? ' (${l.appId})' : ''}: ${l.message}'
                                  '${l.detail.isNotEmpty ? '\n    ${l.detail}' : ''}',
                                  style: TextStyle(
                                    fontSize: 12.5,
                                    fontFamily: 'monospace',
                                    color: color,
                                    height: 1.4,
                                  ),
                                );
                              },
                            )),
            ),
          ),
        ],
      ),
    );
  }
}
