import 'package:material_ui/material_ui.dart';

import '../../core/models/models.dart';
import '../../core/nodes/node_manager.dart';
import '../../theme/theme_tokens.dart';
import '../../widgets/ui_kit.dart';
import 'widget_registry.dart';

class DashboardWidgetsGrid extends StatefulWidget {
  const DashboardWidgetsGrid({
    super.key,
    required this.nodes,
    this.onNavigate,
  });

  final NodeManager nodes;
  final ValueChanged<int>? onNavigate;

  @override
  State<DashboardWidgetsGrid> createState() => _DashboardWidgetsGridState();
}

class _DashboardWidgetsGridState extends State<DashboardWidgetsGrid> {
  bool _customizing = false;

  int _spanColumns(String span, int totalCols) {
    if (totalCols <= 1) return 1;
    if (totalCols == 2) {
      return span == '4x1' ? 2 : 1;
    }
    // 12-column desktop grid
    switch (span) {
      case '4x1':
        return 12;
      case '2x1':
      case '2x2':
        return 6;
      default:
        return 3;
    }
  }

  Future<void> _moveWidget(List<WidgetPayload> list, int idx, int delta) async {
    final targetIdx = idx + delta;
    if (targetIdx < 0 || targetIdx >= list.length) return;
    final a = list[idx].toSpec();
    final b = list[targetIdx].toSpec();
    try {
      await widget.nodes.saveWidget(a.copyWith(order: b.order == a.order ? targetIdx + 1 : b.order));
      await widget.nodes.saveWidget(b.copyWith(order: a.order == b.order ? idx + 1 : a.order));
    } catch (e) {
      if (mounted) showErrorSnackBar(context, 'Reorder failed', e);
    }
  }

  Future<void> _cycleSpan(WidgetPayload w) async {
    final nextSpan = switch (w.span) {
      '1x1' => '2x1',
      '2x1' => '4x1',
      _ => '1x1',
    };
    try {
      await widget.nodes.saveWidget(w.toSpec().copyWith(span: nextSpan));
    } catch (e) {
      if (mounted) showErrorSnackBar(context, 'Resize failed', e);
    }
  }

  Future<void> _deleteOrResetWidget(WidgetPayload w) async {
    try {
      await widget.nodes.deleteWidget(w.id);
    } catch (e) {
      if (mounted) showErrorSnackBar(context, 'Delete failed', e);
    }
  }

  Future<void> _openAddWidgetDialog() async {
    final idCtrl = TextEditingController();
    final titleCtrl = TextEditingController();
    final urlCtrl = TextEditingController();
    final fieldLabelCtrl = TextEditingController(text: 'Value');
    final fieldPathCtrl = TextEditingController(text: r'$.value');
    String sourceKind = 'http_json';
    String widgetType = 'stat_card';
    String span = '1x1';
    String format = 'number';

    await showDialog<void>(
      context: context,
      builder: (ctx) => StatefulBuilder(
        builder: (ctx, setModalState) => AlertDialog(
          title: const Text('Add Declarative Widget'),
          content: ResponsiveDialogBody(
            maxWidth: 460,
            child: SingleChildScrollView(
              child: Column(
                mainAxisSize: MainAxisSize.min,
                children: [
                  TextField(
                    controller: idCtrl,
                    decoration: const InputDecoration(labelText: 'Widget ID (e.g. adguard-stats)', isDense: true),
                  ),
                  const SizedBox(height: 10),
                  TextField(
                    controller: titleCtrl,
                    decoration: const InputDecoration(labelText: 'Title', isDense: true),
                  ),
                  const SizedBox(height: 10),
                  Row(
                    children: [
                      Expanded(
                        child: DropdownButtonFormField<String>(
                          initialValue: sourceKind,
                          decoration: const InputDecoration(labelText: 'Source Kind', isDense: true),
                          items: const [
                            DropdownMenuItem(value: 'http_json', child: Text('HTTP JSON')),
                            DropdownMenuItem(value: 'prometheus', child: Text('Prometheus')),
                            DropdownMenuItem(value: 'system_metric', child: Text('System Metric')),
                          ],
                          onChanged: (v) {
                            if (v != null) setModalState(() => sourceKind = v);
                          },
                        ),
                      ),
                      const SizedBox(width: 10),
                      Expanded(
                        child: DropdownButtonFormField<String>(
                          initialValue: span,
                          decoration: const InputDecoration(labelText: 'Grid Span', isDense: true),
                          items: const [
                            DropdownMenuItem(value: '1x1', child: Text('1x1')),
                            DropdownMenuItem(value: '2x1', child: Text('2x1')),
                            DropdownMenuItem(value: '4x1', child: Text('4x1')),
                          ],
                          onChanged: (v) {
                            if (v != null) setModalState(() => span = v);
                          },
                        ),
                      ),
                    ],
                  ),
                  const SizedBox(height: 10),
                  DropdownButtonFormField<String>(
                    initialValue: widgetType,
                    decoration: const InputDecoration(labelText: 'Widget Type', isDense: true),
                    items: const [
                      DropdownMenuItem(value: 'stat_card', child: Text('Stat Card')),
                      DropdownMenuItem(value: 'gauge_row', child: Text('Gauge Row')),
                    ],
                    onChanged: (v) {
                      if (v != null) setModalState(() => widgetType = v);
                    },
                  ),
                  if (sourceKind != 'system_metric') ...[
                    const SizedBox(height: 10),
                    TextField(
                      controller: urlCtrl,
                      decoration: const InputDecoration(
                        labelText: 'Endpoint URL',
                        hintText: 'http://127.0.0.1:3000/control/stats',
                        isDense: true,
                      ),
                    ),
                  ],
                  const SizedBox(height: 10),
                  Row(
                    children: [
                      Expanded(
                        child: TextField(
                          controller: fieldLabelCtrl,
                          decoration: const InputDecoration(labelText: 'Field Label', isDense: true),
                        ),
                      ),
                      const SizedBox(width: 10),
                      Expanded(
                        child: DropdownButtonFormField<String>(
                          initialValue: format,
                          decoration: const InputDecoration(labelText: 'Format', isDense: true),
                          items: const [
                            DropdownMenuItem(value: 'number', child: Text('Number')),
                            DropdownMenuItem(value: 'percent', child: Text('Percent')),
                            DropdownMenuItem(value: 'bytes', child: Text('Bytes')),
                            DropdownMenuItem(value: 'text', child: Text('Text')),
                          ],
                          onChanged: (v) {
                            if (v != null) setModalState(() => format = v);
                          },
                        ),
                      ),
                    ],
                  ),
                  const SizedBox(height: 10),
                  TextField(
                    controller: fieldPathCtrl,
                    decoration: InputDecoration(
                      labelText: sourceKind == 'http_json' ? 'JSONPath' : 'Metric Name',
                      hintText: sourceKind == 'http_json' ? r'$.num_dns_queries' : 'goroutines',
                      isDense: true,
                    ),
                  ),
                ],
              ),
            ),
          ),
          actions: [
            TextButton(onPressed: () => Navigator.pop(ctx), child: const Text('Cancel')),
            FilledButton(
              onPressed: () async {
                final id = idCtrl.text.trim();
                final title = titleCtrl.text.trim();
                if (id.isEmpty || title.isEmpty) return;
                Navigator.pop(ctx);
                final path = fieldPathCtrl.text.trim();
                final spec = WidgetSpec(
                  id: id,
                  title: title,
                  type: widgetType,
                  span: span,
                  order: widget.nodes.widgets.length + 10,
                  enabled: true,
                  source: WidgetSourceSpec(
                    kind: sourceKind,
                    url: urlCtrl.text.trim(),
                  ),
                  fields: [
                    WidgetFieldSpec(
                      label: fieldLabelCtrl.text.trim().isEmpty ? 'Value' : fieldLabelCtrl.text.trim(),
                      jsonPath: sourceKind == 'http_json' ? path : '',
                      metric: sourceKind != 'http_json' ? path : '',
                      format: format,
                    ),
                  ],
                );
                try {
                  await widget.nodes.saveWidget(spec);
                } catch (e) {
                  if (mounted) showErrorSnackBar(context, 'Save widget failed', e);
                }
              },
              child: const Text('Save Widget'),
            ),
          ],
        ),
      ),
    );
  }

  @override
  Widget build(BuildContext context) {
    final widgets = widget.nodes.widgets;
    if (widgets.isEmpty) return const SizedBox.shrink();

    final palette = Theme.of(context).extension<HomeopsPalette>();

    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        Wrap(
          spacing: 10,
          runSpacing: 8,
          alignment: WrapAlignment.spaceBetween,
          crossAxisAlignment: WrapCrossAlignment.center,
          children: [
            Text(
              'Telemetry & Widgets',
              style: Theme.of(context).textTheme.titleMedium?.copyWith(fontWeight: FontWeight.w600),
            ),
            Wrap(
              spacing: 8,
              children: [
                if (_customizing)
                  OutlinedButton.icon(
                    onPressed: _openAddWidgetDialog,
                    icon: const Icon(Icons.add, size: 16),
                    label: const Text('Add Widget'),
                  ),
                TextButton.icon(
                  onPressed: () => setState(() => _customizing = !_customizing),
                  icon: Icon(_customizing ? Icons.check : Icons.tune, size: 16),
                  label: Text(_customizing ? 'Done' : 'Customize'),
                ),
              ],
            ),
          ],
        ),
        const SizedBox(height: 10),
        LayoutBuilder(
          builder: (context, constraints) {
            final totalCols = constraints.maxWidth >= 960
                ? 12
                : (constraints.maxWidth >= 600 ? 2 : 1);
            const spacing = 14.0;
            final colUnit = (constraints.maxWidth - spacing * (totalCols - 1)) / totalCols;

            return Wrap(
              spacing: spacing,
              runSpacing: spacing,
              children: [
                for (int i = 0; i < widgets.length; i++)
                  SizedBox(
                    width: totalCols == 1
                        ? constraints.maxWidth
                        : colUnit * _spanColumns(widgets[i].span, totalCols) +
                            spacing * (_spanColumns(widgets[i].span, totalCols) - 1),
                    child: Column(
                      crossAxisAlignment: CrossAxisAlignment.stretch,
                      children: [
                        if (_customizing)
                          Container(
                            margin: const EdgeInsets.only(bottom: 4),
                            padding: const EdgeInsets.symmetric(horizontal: 10, vertical: 4),
                            decoration: BoxDecoration(
                              color: palette?.elevated,
                              borderRadius: BorderRadius.circular(8),
                              border: Border.all(color: palette?.border ?? Theme.of(context).dividerColor),
                            ),
                            child: Row(
                              children: [
                                Text(
                                  widgets[i].span,
                                  style: TextStyle(fontSize: 11, color: palette?.muted),
                                ),
                                const Spacer(),
                                IconButton(
                                  tooltip: 'Move earlier',
                                  visualDensity: VisualDensity.compact,
                                  icon: const Icon(Icons.arrow_upward, size: 15),
                                  onPressed: i == 0 ? null : () => _moveWidget(widgets, i, -1),
                                ),
                                IconButton(
                                  tooltip: 'Move later',
                                  visualDensity: VisualDensity.compact,
                                  icon: const Icon(Icons.arrow_downward, size: 15),
                                  onPressed: i == widgets.length - 1 ? null : () => _moveWidget(widgets, i, 1),
                                ),
                                IconButton(
                                  tooltip: 'Cycle width (${widgets[i].span})',
                                  visualDensity: VisualDensity.compact,
                                  icon: const Icon(Icons.aspect_ratio, size: 15),
                                  onPressed: () => _cycleSpan(widgets[i]),
                                ),
                                if (!widgets[i].builtin)
                                  IconButton(
                                    tooltip: 'Remove widget',
                                    visualDensity: VisualDensity.compact,
                                    icon: const Icon(Icons.delete_outline, size: 15),
                                    onPressed: () => _deleteOrResetWidget(widgets[i]),
                                  ),
                              ],
                            ),
                          ),
                        WidgetRegistry.instance.build(
                          context,
                          widgets[i],
                          widget.nodes,
                          onNavigate: widget.onNavigate,
                        ),
                      ],
                    ),
                  ),
              ],
            );
          },
        ),
      ],
    );
  }
}
