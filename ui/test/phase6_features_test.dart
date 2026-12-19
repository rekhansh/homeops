import 'dart:convert';

import 'package:material_ui/material_ui.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:http/http.dart' as http;
import 'package:http/testing.dart';

import 'package:homeops_ui/core/api/homeops_client.dart';
import 'package:homeops_ui/core/models/models.dart';
import 'package:homeops_ui/core/nodes/node_manager.dart';
import 'package:homeops_ui/features/ai/ai_drawer.dart';
import 'package:homeops_ui/features/catalog/catalog_screen.dart';
import 'package:homeops_ui/features/settings/settings_screen.dart';
import 'package:homeops_ui/features/shell/app_shell.dart';
import 'package:homeops_ui/theme/theme_engine.dart';

void main() {
  test('Phase 6 models parse AI responses, external Git catalogs, and Tier 3 plugins', () {
    final chat = AIChatResponse.fromJson(const {
      'reply': 'Immich DB connection refused.',
      'providerId': 'ollama',
      'inspections': [
        {'tool': 'read_app_logs', 'target': 'immich', 'summary': '20 lines'}
      ],
      'proposedActions': [
        {
          'id': 'restart-immich',
          'appId': 'immich',
          'action': 'restart',
          'reason': 'Postgres restarted',
          'confirmLabel': 'Restart immich',
        }
      ],
    });
    expect(chat.providerId, 'ollama');
    expect(chat.inspections.single.target, 'immich');
    expect(chat.proposedActions.single.action, 'restart');

    final src = ExternalCatalogSource.fromJson(const {
      'id': 'community',
      'name': 'Community',
      'url': 'https://github.com/example/catalog.git',
      'branch': 'main',
      'appCount': 4,
    });
    expect(src.appCount, 4);

    final plug = ExternalPlugin.fromJson(const {
      'id': 'audit-hook',
      'name': 'Audit Hook',
      'kind': 'webhook',
      'url': 'https://hooks.lab.internal',
      'events': ['deploy.progress'],
      'lastStatus': 'healthy',
    });
    expect(plug.kind, 'webhook');
    expect(plug.lastStatus, 'healthy');
  });

  test('HomeopsClient executes AI, external Git catalog, and Tier 3 plugin endpoints', () async {
    final calls = <String>[];
    final mock = MockClient((req) async {
      calls.add('${req.method} ${req.url.path}');
      switch ('${req.method} ${req.url.path}') {
        case 'POST /api/v1/ai/chat':
          return http.Response(
            jsonEncode({
              'reply': 'Checked logs.',
              'providerId': 'gemini',
              'inspections': [
                {'tool': 'inspect_app', 'target': 'immich', 'summary': 'failed'},
              ],
              'proposedActions': [
                {
                  'id': 'restart-immich',
                  'appId': 'immich',
                  'action': 'restart',
                  'reason': 'exit 1',
                  'confirmLabel': 'Restart immich',
                },
              ],
            }),
            200,
          );
        case 'POST /api/v1/ai/execute':
          return http.Response(jsonEncode({'id': 'immich', 'status': 'running'}), 200);
        case 'GET /api/v1/catalog/sources':
          return http.Response(
            jsonEncode({
              'sources': [
                {'id': 'comm', 'name': 'Comm', 'url': 'https://git.example/cat.git', 'appCount': 2},
              ],
            }),
            200,
          );
        case 'POST /api/v1/catalog/sources':
        case 'POST /api/v1/catalog/sources/comm/sync':
          return http.Response(
            jsonEncode({'id': 'comm', 'name': 'Comm', 'url': 'https://git.example/cat.git', 'appCount': 2}),
            200,
          );
        case 'GET /api/v1/plugins':
          return http.Response(
            jsonEncode({
              'plugins': [
                {'id': 'wh', 'name': 'WH', 'kind': 'webhook', 'url': 'https://h.local', 'lastStatus': 'healthy'},
              ],
            }),
            200,
          );
        case 'POST /api/v1/plugins':
        case 'POST /api/v1/plugins/wh/ping':
          return http.Response(
            jsonEncode({'id': 'wh', 'name': 'WH', 'kind': 'webhook', 'url': 'https://h.local', 'lastStatus': 'healthy'}),
            200,
          );
        case 'GET /api/v1/system/logs':
          return http.Response(
            jsonEncode({
              'logs': [
                {
                  'id': 'log-1',
                  'kind': 'system',
                  'level': 'error',
                  'source': 'orchestrator',
                  'appId': 'ollama-webui',
                  'message': 'compose up failed',
                  'detail': 'port 11434 in use',
                },
              ],
            }),
            200,
          );
        default:
          return http.Response('{}', 200);
      }
    });

    final client = HomeopsClient(baseUrl: 'http://localhost:8080', token: 'jwt', httpClient: mock);
    final chat = await client.aiChat(appId: 'immich', messages: [
      {'role': 'user', 'content': 'Why is immich unhealthy?'},
    ]);
    expect(chat.providerId, 'gemini');
    expect(chat.proposedActions.single.confirmLabel, 'Restart immich');

    final exec = await client.aiExecute(appId: 'immich', action: 'restart', confirmed: true);
    expect(exec.status, 'running');

    expect((await client.addCatalogSource(name: 'Comm', url: 'https://git.example/cat.git')).appCount, 2);
    expect((await client.listCatalogSources()).single.id, 'comm');
    expect((await client.syncCatalogSource('comm')).appCount, 2);
    await client.deleteCatalogSource('comm');

    expect((await client.registerPlugin(name: 'WH', kind: 'webhook', url: 'https://h.local')).id, 'wh');
    expect((await client.listPlugins()).single.lastStatus, 'healthy');
    expect((await client.pingPlugin('wh')).lastStatus, 'healthy');
    await client.deletePlugin('wh');

    final sysLogs = await client.listSystemLogs(kind: 'system');
    expect(sysLogs.single.appId, 'ollama-webui');
    await client.clearSystemLogs(kind: 'system');

    expect(calls, contains('POST /api/v1/ai/execute'));
    expect(calls, contains('POST /api/v1/catalog/sources/comm/sync'));
    expect(calls, contains('POST /api/v1/plugins/wh/ping'));
    expect(calls, contains('GET /api/v1/system/logs'));
    expect(calls, contains('DELETE /api/v1/system/logs'));
  });

  testWidgets('AI Drawer, Git Catalogs button, and Tier 3 Plugins UI render cleanly', (tester) async {
    String? saved;
    final nm = NodeManager(readStorage: () => saved, writeStorage: (v) => saved = v);
    nm.activeNode.token = 'jwt';
    nm.status = const NodeStatus(
      initialized: true,
      nodeName: 'lab',
      os: 'linux',
      arch: 'amd64',
      dataRoot: '/srv/homeops',
      configDir: '/etc/homeops',
      stateDir: '/var/lib/homeops',
    );
    final te = ThemeEngine();

    tester.view.physicalSize = const Size(1280, 900);
    tester.view.devicePixelRatio = 1.0;
    addTearDown(tester.view.resetPhysicalSize);

    // AppShell opens AI Diagnostics right drawer on Desktop.
    await tester.pumpWidget(
      MaterialApp(
        theme: te.themeData,
        home: AppShell(nodes: nm, themeEngine: te),
      ),
    );
    await tester.pumpAndSettle();
    await tester.tap(find.byIcon(Icons.auto_awesome));
    await tester.pumpAndSettle();
    expect(find.text('AI Diagnostics'), findsOneWidget);
    expect(find.byType(AIDiagnosticsPanel), findsOneWidget);
    expect(tester.takeException(), isNull);

    // Side nav Logs item opens LogsScreen cleanly.
    expect(find.text('Logs'), findsOneWidget);
    await tester.tap(find.text('Logs'));
    await tester.pumpAndSettle();
    expect(find.text('System & Audit Logs'), findsOneWidget);
    expect(tester.takeException(), isNull);

    // CatalogScreen shows Git Catalogs button.
    await tester.pumpWidget(
      MaterialApp(
        theme: te.themeData,
        home: Scaffold(body: CatalogScreen(nodes: nm)),
      ),
    );
    await tester.pumpAndSettle();
    expect(find.text('Git Catalogs'), findsOneWidget);
    expect(tester.takeException(), isNull);

    // SettingsScreen shows External Plugins & Webhooks (Tier 3).
    await tester.pumpWidget(
      MaterialApp(
        theme: te.themeData,
        home: Scaffold(body: SettingsScreen(nodes: nm, themeEngine: te)),
      ),
    );
    await tester.pumpAndSettle();
    expect(find.text('External Plugins & Webhooks (Tier 3)'), findsOneWidget);
    expect(tester.takeException(), isNull);
  });
}
