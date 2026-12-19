import 'package:material_ui/material_ui.dart';

/// Renders an editable Flutter form dynamically from a provider's JSON Schema.
class SchemaFormBuilder extends StatefulWidget {
  const SchemaFormBuilder({
    super.key,
    required this.schema,
    this.initialValues = const {},
    this.savedSecrets = const {},
    this.includeKeys,
    required this.onChanged,
  });

  final Map<String, dynamic> schema;
  final Map<String, dynamic> initialValues;
  final Set<String> savedSecrets;
  final Set<String>? includeKeys;
  final ValueChanged<Map<String, dynamic>> onChanged;

  @override
  State<SchemaFormBuilder> createState() => _SchemaFormBuilderState();
}

class _SchemaFormBuilderState extends State<SchemaFormBuilder> {
  late Map<String, dynamic> _values;
  final Set<String> _revealedSecrets = {};

  @override
  void initState() {
    super.initState();
    _values = widget.includeKeys == null
        ? Map<String, dynamic>.from(widget.initialValues)
        : Map<String, dynamic>.fromEntries(
            widget.initialValues.entries
                .where((e) => widget.includeKeys!.contains(e.key)),
          );
    final props = (widget.schema['properties'] as Map<String, dynamic>?) ?? const {};
    for (final entry in props.entries) {
      if (widget.includeKeys != null &&
          !widget.includeKeys!.contains(entry.key)) {
        continue;
      }
      final spec = entry.value as Map<String, dynamic>? ?? const {};
      if (!_values.containsKey(entry.key) && spec.containsKey('default')) {
        _values[entry.key] = spec['default'];
      }
    }
  }

  void _setValue(String key, dynamic val) {
    setState(() => _values[key] = val);
    widget.onChanged(Map<String, dynamic>.from(_values));
  }

  @override
  Widget build(BuildContext context) {
    final rawProps =
        (widget.schema['properties'] as Map<String, dynamic>?) ?? const {};
    final props = widget.includeKeys == null
        ? rawProps
        : Map<String, dynamic>.fromEntries(
            rawProps.entries.where((e) => widget.includeKeys!.contains(e.key)),
          );
    final requiredKeys = ((widget.schema['required'] as List<dynamic>?) ?? const [])
        .map((e) => e.toString())
        .toSet();

    if (props.isEmpty) {
      return const Text('No configuration fields required.');
    }

    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: props.entries.map((entry) {
        final key = entry.key;
        final spec = entry.value as Map<String, dynamic>? ?? const {};
        final title = spec['title']?.toString() ?? key;
        final type = spec['type']?.toString() ?? 'string';
        final format = spec['format']?.toString() ?? '';
        final enumVals = (spec['enum'] as List<dynamic>?)?.map((e) => e.toString()).toList();
        final isRequired = requiredKeys.contains(key);

        if (type == 'boolean') {
          return SwitchListTile(
            contentPadding: EdgeInsets.zero,
            title: Text(title),
            value: (_values[key] as bool?) ?? false,
            onChanged: (v) => _setValue(key, v),
          );
        }

        if (enumVals != null && enumVals.isNotEmpty) {
          final current = _values[key]?.toString() ?? enumVals.first;
          return Padding(
            padding: const EdgeInsets.only(bottom: 12),
            child: DropdownButtonFormField<String>(
              initialValue: enumVals.contains(current) ? current : enumVals.first,
              decoration: InputDecoration(labelText: isRequired ? '$title *' : title),
              items: enumVals
                  .map((v) => DropdownMenuItem(value: v, child: Text(v)))
                  .toList(),
              onChanged: (v) {
                if (v != null) _setValue(key, v);
              },
            ),
          );
        }

        final isSecret = format == 'secret' || format == 'password';
        final hasSavedSecret = isSecret && widget.savedSecrets.contains(key);
        final revealed = _revealedSecrets.contains(key);
        return Padding(
          padding: const EdgeInsets.only(bottom: 12),
          child: TextFormField(
            initialValue: _values[key]?.toString() ?? '',
            obscureText: isSecret && !revealed,
            keyboardType: type == 'integer' ? TextInputType.number : TextInputType.text,
            decoration: InputDecoration(
              labelText: isRequired && !hasSavedSecret ? '$title *' : title,
              hintText: hasSavedSecret ? 'Saved in vault (leave blank to keep)' : null,
              suffixIcon: isSecret
                  ? IconButton(
                      icon: Icon(revealed ? Icons.visibility_off : Icons.visibility),
                      onPressed: () => setState(() {
                        if (revealed) {
                          _revealedSecrets.remove(key);
                        } else {
                          _revealedSecrets.add(key);
                        }
                      }),
                    )
                  : null,
            ),
            validator: (val) {
              if (isRequired && !hasSavedSecret && (val == null || val.trim().isEmpty)) {
                return '$title is required';
              }
              return null;
            },
            onChanged: (val) {
              if (type == 'integer') {
                _setValue(key, int.tryParse(val) ?? val);
              } else {
                _setValue(key, val);
              }
            },
          ),
        );
      }).toList(),
    );
  }
}
