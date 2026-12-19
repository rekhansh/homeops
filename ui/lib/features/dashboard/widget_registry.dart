import 'dart:async';
import 'dart:math' as math;

import 'package:material_ui/material_ui.dart';

import '../../core/models/models.dart';
import '../../core/nodes/node_manager.dart';
import '../../theme/theme_tokens.dart';
import '../../widgets/qr_pairing_dialog.dart';
import '../../widgets/ui_kit.dart';

typedef DashboardWidgetBuilder = Widget Function(
  BuildContext context,
  WidgetPayload payload,
  NodeManager nodes,
  ValueChanged<int>? onNavigate,
);

/// Maps declarative widget `type` identifiers to Flutter widget builders.
class WidgetRegistry {
  WidgetRegistry._() {
    register('stat_card', _buildStatCard);
    register('gauge_row', _buildGaugeRow);
    register('sparkline_chart', _buildSparklineChart);
    register('service_list', _buildServiceList);
    register('peer_list', _buildPeerList);
    register('action_bar', _buildActionBar);
  }

  static final WidgetRegistry instance = WidgetRegistry._();

  final Map<String, DashboardWidgetBuilder> _builders = {};

  void register(String type, DashboardWidgetBuilder builder) {
    _builders[type] = builder;
  }

  bool supports(String type) => _builders.containsKey(type);

  Widget build(
    BuildContext context,
    WidgetPayload payload,
    NodeManager nodes, {
    ValueChanged<int>? onNavigate,
  }) {
    final builder = _builders[payload.type] ?? _buildStatCard;
    return builder(context, payload, nodes, onNavigate);
  }
}

Widget _widgetShell(
  BuildContext context,
  WidgetPayload payload,
  Widget body, {
  IconData icon = Icons.widgets_outlined,
}) {
  final palette = Theme.of(context).extension<HomeopsPalette>();
  final statusKind = switch (payload.status) {
    'error' => 'error',
    'degraded' => 'warning',
    _ => 'healthy',
  };

  return Card(
    child: Padding(
      padding: const EdgeInsets.all(16),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          Row(
            children: [
              Icon(icon, size: 17, color: Theme.of(context).colorScheme.primary),
              const SizedBox(width: 8),
              Expanded(
                child: Text(
                  payload.title,
                  overflow: TextOverflow.ellipsis,
                  style: Theme.of(context).textTheme.titleSmall?.copyWith(fontWeight: FontWeight.w700),
                ),
              ),
              if (payload.status != 'ok')
                StatusPill(label: payload.status, kind: statusKind)
              else
                Text(
                  payload.source.kind,
                  style: TextStyle(fontSize: 10.5, color: palette?.muted),
                ),
            ],
          ),
          const SizedBox(height: 12),
          if (payload.status == 'error' && payload.error.isNotEmpty)
            CopyableErrorBanner(message: payload.error)
          else
            body,
        ],
      ),
    ),
  );
}

Widget _buildStatCard(
  BuildContext context,
  WidgetPayload payload,
  NodeManager nodes,
  ValueChanged<int>? onNavigate,
) {
  final palette = Theme.of(context).extension<HomeopsPalette>();
  return _widgetShell(
    context,
    payload,
    payload.fields.isEmpty
        ? Text('No metrics reported yet.', style: TextStyle(fontSize: 12.5, color: palette?.muted))
        : Wrap(
            spacing: 16,
            runSpacing: 10,
            children: payload.fields.map((f) {
              return SizedBox(
                width: 140,
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    Text(f.label, style: TextStyle(fontSize: 11.5, color: palette?.muted)),
                    const SizedBox(height: 2),
                    Text(
                      f.value,
                      overflow: TextOverflow.ellipsis,
                      style: const TextStyle(
                        fontSize: 18,
                        fontWeight: FontWeight.w700,
                        fontFeatures: [FontFeature.tabularFigures()],
                      ),
                    ),
                  ],
                ),
              );
            }).toList(),
          ),
    icon: Icons.analytics_outlined,
  );
}

Widget _buildGaugeRow(
  BuildContext context,
  WidgetPayload payload,
  NodeManager nodes,
  ValueChanged<int>? onNavigate,
) {
  final palette = Theme.of(context).extension<HomeopsPalette>();
  final primary = Theme.of(context).colorScheme.primary;
  return _widgetShell(
    context,
    payload,
    Column(
      children: payload.fields.map((f) {
        final ratio = f.ratio.clamp(0.0, 1.0);
        final barColor = ratio >= 0.85
            ? (palette?.error ?? Colors.red)
            : (ratio >= 0.65 ? (palette?.warning ?? Colors.amber) : primary);
        return Padding(
          padding: const EdgeInsets.only(bottom: 10),
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: [
              Row(
                mainAxisAlignment: MainAxisAlignment.spaceBetween,
                children: [
                  Text(f.label, style: TextStyle(fontSize: 12, color: palette?.muted)),
                  Text(
                    f.value,
                    style: const TextStyle(
                      fontSize: 12.5,
                      fontWeight: FontWeight.w600,
                      fontFeatures: [FontFeature.tabularFigures()],
                    ),
                  ),
                ],
              ),
              const SizedBox(height: 5),
              ClipRRect(
                borderRadius: BorderRadius.circular(999),
                child: LinearProgressIndicator(
                  value: ratio,
                  minHeight: 6,
                  color: barColor,
                  backgroundColor: palette?.elevated,
                ),
              ),
            ],
          ),
        );
      }).toList(),
    ),
    icon: Icons.speed_outlined,
  );
}

Widget _buildSparklineChart(
  BuildContext context,
  WidgetPayload payload,
  NodeManager nodes,
  ValueChanged<int>? onNavigate,
) {
  final palette = Theme.of(context).extension<HomeopsPalette>();
  final primary = Theme.of(context).colorScheme.primary;
  final series = payload.series;
  final current = payload.fields.isNotEmpty
      ? payload.fields.first.value
      : (series.isNotEmpty ? series.last.toStringAsFixed(1) : '-');
  final minVal = series.isEmpty ? 0.0 : series.reduce(math.min);
  final maxVal = series.isEmpty ? 0.0 : series.reduce(math.max);

  return _widgetShell(
    context,
    payload,
    Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        Row(
          children: [
            Expanded(
              child: Text(
                current,
                overflow: TextOverflow.ellipsis,
                style: const TextStyle(
                  fontSize: 20,
                  fontWeight: FontWeight.w700,
                  fontFeatures: [FontFeature.tabularFigures()],
                ),
              ),
            ),
            if (series.isNotEmpty) ...[
              const SizedBox(width: 8),
              Flexible(
                child: Text(
                  'min ${minVal.toStringAsFixed(1)} • max ${maxVal.toStringAsFixed(1)}',
                  overflow: TextOverflow.ellipsis,
                  textAlign: TextAlign.right,
                  style: TextStyle(fontSize: 11.5, color: palette?.muted),
                ),
              ),
            ],
          ],
        ),
        const SizedBox(height: 12),
        SizedBox(
          height: 64,
          child: series.isEmpty
              ? Center(
                  child: Text('Collecting samples...', style: TextStyle(fontSize: 12, color: palette?.muted)),
                )
              : CustomPaint(
                  painter: _SparklinePainter(series: series, color: primary),
                ),
        ),
      ],
    ),
    icon: Icons.show_chart,
  );
}

class _SparklinePainter extends CustomPainter {
  const _SparklinePainter({required this.series, required this.color});
  final List<double> series;
  final Color color;

  @override
  void paint(Canvas canvas, Size size) {
    if (series.isEmpty) return;
    final minVal = series.reduce(math.min);
    final maxVal = series.reduce(math.max);
    final span = (maxVal - minVal).abs() < 0.001 ? 1.0 : (maxVal - minVal);

    final path = Path();
    final fillPath = Path();
    for (int i = 0; i < series.length; i++) {
      final x = series.length == 1 ? size.width / 2 : (i / (series.length - 1)) * size.width;
      final norm = (series[i] - minVal) / span;
      final y = size.height - 6 - norm * (size.height - 12);
      if (i == 0) {
        path.moveTo(x, y);
        fillPath.moveTo(x, size.height);
        fillPath.lineTo(x, y);
      } else {
        path.lineTo(x, y);
        fillPath.lineTo(x, y);
      }
    }
    fillPath.lineTo(size.width, size.height);
    fillPath.close();

    canvas.drawPath(
      fillPath,
      Paint()
        ..color = color.withValues(alpha: 0.14)
        ..style = PaintingStyle.fill,
    );
    canvas.drawPath(
      path,
      Paint()
        ..color = color
        ..strokeWidth = 2.0
        ..style = PaintingStyle.stroke
        ..strokeCap = StrokeCap.round
        ..strokeJoin = StrokeJoin.round,
    );
  }

  @override
  bool shouldRepaint(covariant _SparklinePainter oldDelegate) =>
      oldDelegate.series != series || oldDelegate.color != color;
}

Widget _buildServiceList(
  BuildContext context,
  WidgetPayload payload,
  NodeManager nodes,
  ValueChanged<int>? onNavigate,
) {
  final palette = Theme.of(context).extension<HomeopsPalette>();
  if (payload.items.isEmpty) {
    return _widgetShell(
      context,
      payload,
      Row(
        mainAxisAlignment: MainAxisAlignment.spaceBetween,
        children: [
          Text('No workloads deployed yet.', style: TextStyle(fontSize: 12.5, color: palette?.muted)),
          if (onNavigate != null)
            TextButton(onPressed: () => onNavigate(2), child: const Text('Open Catalog')),
        ],
      ),
      icon: Icons.apps_outlined,
    );
  }

  return _widgetShell(
    context,
    payload,
    Column(
      children: payload.items.take(5).map((item) {
        final id = item['id']?.toString() ?? '';
        final name = item['name']?.toString() ?? id;
        final status = item['status']?.toString() ?? 'unknown';
        final running = status.toLowerCase() == 'running';
        return Padding(
          padding: const EdgeInsets.only(bottom: 8),
          child: Row(
            children: [
              AppIconBadge(appId: id, size: 28),
              const SizedBox(width: 10),
              Expanded(
                child: Text(name, overflow: TextOverflow.ellipsis, style: const TextStyle(fontWeight: FontWeight.w600, fontSize: 13)),
              ),
              StatusPill.fromStatus(status),
              const SizedBox(width: 6),
              IconButton(
                tooltip: running ? 'Restart $name' : 'Start $name',
                visualDensity: VisualDensity.compact,
                icon: Icon(running ? Icons.refresh : Icons.play_arrow, size: 17),
                onPressed: id.isEmpty
                    ? null
                    : () async {
                        try {
                          await nodes.client.appAction(id, running ? 'restart' : 'start');
                          await nodes.refreshAll();
                        } catch (e) {
                          if (context.mounted) showErrorSnackBar(context, 'Action failed', e);
                        }
                      },
              ),
            ],
          ),
        );
      }).toList(),
    ),
    icon: Icons.apps_outlined,
  );
}

Widget _buildPeerList(
  BuildContext context,
  WidgetPayload payload,
  NodeManager nodes,
  ValueChanged<int>? onNavigate,
) {
  final palette = Theme.of(context).extension<HomeopsPalette>();
  return _widgetShell(
    context,
    payload,
    Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        if (payload.fields.isNotEmpty)
          Wrap(
            spacing: 12,
            runSpacing: 6,
            children: payload.fields
                .map((f) => Text('${f.label}: ${f.value}', style: TextStyle(fontSize: 12, color: palette?.muted)))
                .toList(),
          ),
        if (payload.items.isEmpty) ...[
          const SizedBox(height: 8),
          Row(
            mainAxisAlignment: MainAxisAlignment.spaceBetween,
            children: [
              Text('No mesh peers detected.', style: TextStyle(fontSize: 12.5, color: palette?.muted)),
              if (onNavigate != null)
                TextButton(onPressed: () => onNavigate(3), child: const Text('Configure')),
            ],
          ),
        ] else ...[
          const SizedBox(height: 8),
          for (final peer in payload.items.take(5))
            Padding(
              padding: const EdgeInsets.only(bottom: 6),
              child: Row(
                children: [
                  Icon(
                    Icons.circle,
                    size: 8,
                    color: peer['online'] == true ? (palette?.healthy ?? Colors.green) : palette?.muted,
                  ),
                  const SizedBox(width: 8),
                  Expanded(
                    child: Text(
                      peer['hostname']?.toString() ?? peer['id']?.toString() ?? '',
                      overflow: TextOverflow.ellipsis,
                      style: const TextStyle(fontSize: 13, fontWeight: FontWeight.w500),
                    ),
                  ),
                  if ((peer['ip']?.toString() ?? '').isNotEmpty)
                    InkWell(
                      onTap: () => copyToClipboard(context, peer['ip'].toString(), message: 'Peer IP copied'),
                      child: Text(
                        peer['ip'].toString(),
                        style: TextStyle(fontSize: 11.5, fontFamily: palette?.monoFont, color: palette?.muted),
                      ),
                    ),
                ],
              ),
            ),
        ],
      ],
    ),
    icon: Icons.hub_outlined,
  );
}

Widget _buildActionBar(
  BuildContext context,
  WidgetPayload payload,
  NodeManager nodes,
  ValueChanged<int>? onNavigate,
) {
  return _widgetShell(
    context,
    payload,
    Wrap(
      spacing: 10,
      runSpacing: 10,
      children: [
        FilledButton.tonalIcon(
          onPressed: nodes.loading ? null : nodes.refreshAll,
          icon: const Icon(Icons.refresh, size: 17),
          label: const Text('Refresh Node'),
        ),
        if (onNavigate != null)
          FilledButton.tonalIcon(
            onPressed: () => onNavigate(2),
            icon: const Icon(Icons.add_box_outlined, size: 17),
            label: const Text('Deploy App'),
          ),
        FilledButton.tonalIcon(
          onPressed: () => unawaited(showPairDeviceDialog(context, nodes)),
          icon: const Icon(Icons.qr_code_2, size: 17),
          label: const Text('Pair Mobile QR'),
        ),
        if (onNavigate != null)
          OutlinedButton.icon(
            onPressed: () => onNavigate(3),
            icon: const Icon(Icons.hub_outlined, size: 17),
            label: const Text('Providers & Mesh'),
          ),
      ],
    ),
    icon: Icons.bolt,
  );
}
