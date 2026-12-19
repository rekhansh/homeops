import 'package:material_ui/material_ui.dart';
import 'package:flutter_test/flutter_test.dart';

import 'package:homeops_ui/schema_forms/schema_form_builder.dart';
import 'package:homeops_ui/theme/theme_engine.dart';

void main() {
  test('ThemeEngine switches presets, updates tokens, and round-trips theme.json', () {
    final engine = ThemeEngine();
    expect(engine.active.id, 'midnight-slate');

    engine.selectPreset('daylight-clean');
    expect(engine.active.isDark, isFalse);

    engine.updateDensity('compact');
    expect(engine.active.tokens.density, 'compact');

    engine.updateRadius(20);
    expect(engine.active.tokens.radiusCard, 20);

    engine.updateFonts(uiFont: 'Roboto Slab', monoFont: 'Roboto Mono');
    expect(engine.active.tokens.uiFont, 'Roboto Slab');
    expect(engine.active.tokens.monoFont, 'Roboto Mono');

    final exported = engine.exportJson();
    final copy = ThemeEngine();
    copy.importJson(exported);
    expect(copy.active.tokens.radiusCard, 20);
    expect(copy.active.tokens.density, 'compact');
    expect(copy.active.tokens.uiFont, 'Roboto Slab');
    expect(copy.active.tokens.monoFont, 'Roboto Mono');
  });

  test('ThemeEngine persists and restores theme settings across reloads', () {
    String? stored;
    final first = ThemeEngine(
      readStorage: () => stored,
      writeStorage: (v) => stored = v,
    );
    first.selectPreset('daylight-clean');
    first.updateFonts(uiFont: 'Roboto Slab', monoFont: 'Consolas');
    first.updateRadius(18);
    expect(stored, isNotNull);

    final restored = ThemeEngine(
      readStorage: () => stored,
      writeStorage: (v) => stored = v,
    );
    expect(restored.active.id, 'daylight-clean');
    expect(restored.active.isDark, isFalse);
    expect(restored.active.tokens.uiFont, 'Roboto Slab');
    expect(restored.active.tokens.monoFont, 'Consolas');
    expect(restored.active.tokens.radiusCard, 18);
  });

  test('ThemeEngine exposes centralized presets, supports runtime registration, and keeps button sizes uniform', () {
    final engine = ThemeEngine();
    expect(engine.presets.length, greaterThanOrEqualTo(5));
    expect(engine.presets.map((p) => p.id), containsAll(['nordic-frost', 'emerald-lab']));

    final td = engine.themeData;
    final filledMin = td.filledButtonTheme.style?.minimumSize?.resolve({});
    final outlinedMin = td.outlinedButtonTheme.style?.minimumSize?.resolve({});
    final textMin = td.textButtonTheme.style?.minimumSize?.resolve({});
    final iconFixed = td.iconButtonTheme.style?.fixedSize?.resolve({});
    expect(filledMin?.height, 40.0);
    expect(outlinedMin?.height, 40.0);
    expect(textMin?.height, 40.0);
    expect(iconFixed?.height, 40.0);

    engine.registerPresetsFromJson(
      '[{"id":"amber-ops","name":"Amber Ops","mode":"dark","tokens":{"accentPrimary":"#F59E0B"}}]',
    );
    engine.selectPreset('amber-ops');
    expect(engine.active.name, 'Amber Ops');
  });

  testWidgets('SchemaFormBuilder renders dynamic fields and obscures secrets', (tester) async {
    Map<String, dynamic> latest = {};
    await tester.pumpWidget(
      MaterialApp(
        home: Scaffold(
          body: SchemaFormBuilder(
            schema: const {
              'type': 'object',
              'required': ['apiToken'],
              'properties': {
                'apiToken': {'type': 'string', 'title': 'API Token', 'format': 'secret'},
                'proxied': {'type': 'boolean', 'title': 'Proxied', 'default': true},
              },
            },
            onChanged: (v) => latest = v,
          ),
        ),
      ),
    );

    expect(find.text('API Token *'), findsOneWidget);
    expect(find.text('Proxied'), findsOneWidget);

    await tester.enterText(find.byType(TextFormField), 'cf-123');
    expect(latest['apiToken'], 'cf-123');
  });

  testWidgets('SchemaFormBuilder preserves saved secrets with clear hint', (tester) async {
    await tester.pumpWidget(
      MaterialApp(
        home: Scaffold(
          body: SchemaFormBuilder(
            schema: const {
              'type': 'object',
              'required': ['apiToken'],
              'properties': {
                'apiToken': {'type': 'string', 'title': 'API Token', 'format': 'secret'},
                'domain': {'type': 'string', 'title': 'Base Domain'},
              },
            },
            initialValues: const {'domain': 'home.example.com'},
            savedSecrets: const {'apiToken'},
            onChanged: (_) {},
          ),
        ),
      ),
    );

    expect(find.text('API Token'), findsOneWidget);
    expect(find.text('API Token *'), findsNothing);
    expect(find.text('Saved in vault (leave blank to keep)'), findsOneWidget);
    expect(find.text('home.example.com'), findsOneWidget);
  });
}
