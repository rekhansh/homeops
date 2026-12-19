import 'package:material_ui/material_ui.dart';

import '../theme/theme_tokens.dart';
import 'ui_kit.dart';

class ProviderSetupCard extends StatelessWidget {
  const ProviderSetupCard({
    super.key,
    required this.title,
    required this.status,
    required this.statusKind,
    required this.message,
    this.nextSteps = const [],
    this.copyableCommand = '',
    this.copyableLabel = '',
    this.actions = const [],
    this.details,
  });

  final String title;
  final String status;
  final String statusKind;
  final String message;
  final List<String> nextSteps;
  final String copyableCommand;
  final String copyableLabel;
  final List<Widget> actions;
  final Widget? details;

  @override
  Widget build(BuildContext context) {
    final palette = Theme.of(context).extension<HomeopsPalette>();
    return SectionCard(
      title: title,
      trailing: StatusPill(label: status, kind: statusKind),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Text(message),
          if (statusKind != 'healthy' && nextSteps.isNotEmpty) ...[
            const SizedBox(height: 10),
            Container(
              padding: const EdgeInsets.all(10),
              decoration: BoxDecoration(
                color: palette?.elevated ??
                    Theme.of(context).colorScheme.surfaceContainerHighest,
                borderRadius: BorderRadius.circular(10),
                border: Border.all(
                  color: palette?.border ?? Theme.of(context).dividerColor,
                ),
              ),
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  Text(
                    'Next steps',
                    style: TextStyle(
                      fontSize: 12,
                      fontWeight: FontWeight.w700,
                      color: palette?.muted,
                    ),
                  ),
                  const SizedBox(height: 6),
                  for (var i = 0; i < nextSteps.length; i++)
                    Padding(
                      padding: EdgeInsets.only(
                          bottom: i == nextSteps.length - 1 ? 0 : 4),
                      child: Row(
                        crossAxisAlignment: CrossAxisAlignment.start,
                        children: [
                          Text(
                            '${i + 1}. ',
                            style: TextStyle(
                              fontSize: 12.5,
                              fontWeight: FontWeight.w600,
                              color: palette?.muted,
                            ),
                          ),
                          Expanded(
                            child: Text(
                              nextSteps[i],
                              style: const TextStyle(fontSize: 12.5),
                            ),
                          ),
                        ],
                      ),
                    ),
                ],
              ),
            ),
          ],
          if (copyableCommand.isNotEmpty) ...[
            const SizedBox(height: 10),
            Container(
              padding: const EdgeInsets.symmetric(horizontal: 10, vertical: 8),
              decoration: BoxDecoration(
                color: palette?.elevated ??
                    Theme.of(context).colorScheme.surfaceContainerHighest,
                borderRadius: BorderRadius.circular(8),
                border: Border.all(
                  color: palette?.border ?? Theme.of(context).dividerColor,
                ),
              ),
              child: Row(
                children: [
                  Expanded(
                    child: Column(
                      crossAxisAlignment: CrossAxisAlignment.start,
                      children: [
                        if (copyableLabel.isNotEmpty)
                          Text(
                            copyableLabel,
                            style: TextStyle(
                              fontSize: 11,
                              fontWeight: FontWeight.w600,
                              color: palette?.muted,
                            ),
                          ),
                        SelectableText(
                          copyableCommand,
                          style: const TextStyle(
                            fontFamily: 'monospace',
                            fontSize: 12,
                          ),
                        ),
                      ],
                    ),
                  ),
                  IconButton(
                    tooltip: 'Copy command',
                    visualDensity: VisualDensity.compact,
                    onPressed: () => copyToClipboard(
                      context,
                      copyableCommand,
                      message: 'Command copied to clipboard',
                    ),
                    icon: const Icon(Icons.copy, size: 16),
                  ),
                ],
              ),
            ),
          ],
          if (details != null) ...[
            const SizedBox(height: 10),
            details!,
          ],
          if (actions.isNotEmpty) ...[
            const SizedBox(height: 10),
            Wrap(spacing: 8, runSpacing: 8, children: actions),
          ],
        ],
      ),
    );
  }
}
