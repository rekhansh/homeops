import 'dart:convert';

import 'package:material_ui/material_ui.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:http/http.dart' as http;
import 'package:http/testing.dart';

import 'package:homeops_ui/core/api/homeops_client.dart';
import 'package:homeops_ui/core/models/models.dart';
import 'package:homeops_ui/core/nodes/node_manager.dart';
import 'package:homeops_ui/core/utils/pairing_payload.dart';
import 'package:homeops_ui/features/apps/apps_screen.dart';
import 'package:homeops_ui/features/dashboard/dashboard_widgets_grid.dart';
import 'package:homeops_ui/features/settings/settings_screen.dart';
import 'package:homeops_ui/features/shell/app_shell.dart';
import 'package:homeops_ui/theme/theme_engine.dart';
import 'package:homeops_ui/widgets/qr_code_widget.dart';

NodeManager _phase4NodeManager() {
  String? saved;
  final nm = NodeManager(
    readStorage: () => saved,
    writeStorage: (v) => saved = v,
  );
  nm.status = const NodeStatus(
    initialized: true,
    nodeName: 'rpi-node',
    os: 'linux',
    arch: 'arm64',
    dataRoot: '/srv/homeops',
    configDir: '/etc/homeops',
    stateDir: '/var/lib/homeops',
  );
  nm.apps = const [
    AppRecord(
      id: 'vaultwarden',
      name: 'Vaultwarden',
      version: '1.32.0',
      accessMode: 'tailscale_private',
      subdomain: 'vault',
      url: 'https://vault.home.example.com',
      status: 'running',
      lastError: '',
    ),
  ];
  nm.devices = [
    PairedDevice(
      id: 'dev_abc123',
      name: 'Pixel 9 Pro',
      scope: 'operator',
      platform: 'android',
      createdAt: DateTime.utc(2026, 12, 4),
    ),
  ];
  nm.widgets = const [
    WidgetPayload(
      id: 'host-resources',
      title: 'Host & Daemon Gauges',
      type: 'gauge_row',
      span: '2x1',
      order: 1,
      enabled: true,
      builtin: true,
      status: 'ok',
      fields: [
        WidgetFieldValue(label: 'Daemon Heap', value: '18.4 / 64.0 MB', ratio: 0.29),
      ],
    ),
    WidgetPayload(
      id: 'daemon-history',
      title: 'Daemon Memory Trend',
      type: 'sparkline_chart',
      span: '2x1',
      order: 2,
      enabled: true,
      builtin: true,
      status: 'ok',
      series: [12.0, 15.2, 14.8, 18.4],
      fields: [WidgetFieldValue(label: 'Current Heap', value: '18.4 MB')],
    ),
    WidgetPayload(
      id: 'pinned-services',
      title: 'Managed Workloads',
      type: 'service_list',
      span: '2x1',
      order: 3,
      enabled: true,
      builtin: true,
      status: 'ok',
      items: [
        {'id': 'vaultwarden', 'name': 'Vaultwarden', 'status': 'running'},
      ],
    ),
    WidgetPayload(
      id: 'tailnet-peers',
      title: 'Mesh & Tailscale Peers',
      type: 'peer_list',
      span: '2x1',
      order: 4,
      enabled: true,
      builtin: true,
      status: 'ok',
      fields: [WidgetFieldValue(label: 'Peers Online', value: '1 / 1')],
      items: [
        {'id': 'p1', 'hostname': 'phone.ts.net', 'ip': '100.64.0.8', 'online': true},
      ],
    ),
    WidgetPayload(
      id: 'adguard-summary',
      title: 'AdGuard Home',
      type: 'stat_card',
      span: '1x1',
      order: 5,
      enabled: true,
      builtin: false,
      status: 'ok',
      source: WidgetSourceSpec(kind: 'http_json', url: 'http://127.0.0.1:3000/control/stats'),
      fields: [WidgetFieldValue(label: 'Queries', value: '1240')],
    ),
    WidgetPayload(
      id: 'quick-actions',
      title: 'Quick Control Actions',
      type: 'action_bar',
      span: '4x1',
      order: 6,
      enabled: true,
      builtin: true,
      status: 'ok',
    ),
  ];
  return nm;
}

void main() {
  test('PairingPayload encodes and parses URI, JSON, and raw token formats', () {
    final uri = PairingPayload.encodeUri(
      baseUrl: 'http://100.64.0.10:8080/',
      token: 'tok-xyz',
      nodeName: 'rpi-node',
    );
    expect(uri.startsWith('homeops://pair?'), isTrue);

    final parsedUri = PairingPayload.parse(uri);
    expect(parsedUri, isNotNull);
    expect(parsedUri!.url, 'http://100.64.0.10:8080');
    expect(parsedUri.token, 'tok-xyz');
    expect(parsedUri.nodeName, 'rpi-node');

    final parsedJson = PairingPayload.parse(
      '{"url":"https://lab.ts.net","pairingToken":"tok-json","name":"gpu-box"}',
    );
    expect(parsedJson, isNotNull);
    expect(parsedJson!.url, 'https://lab.ts.net');
    expect(parsedJson.token, 'tok-json');
    expect(parsedJson.nodeName, 'gpu-box');

    final parsedRaw = PairingPayload.parse('raw-single-token');
    expect(parsedRaw, isNotNull);
    expect(parsedRaw!.token, 'raw-single-token');
    expect(parsedRaw.hasUrl, isFalse);
  });

  test('QrMatrix encodes payloads into valid ISO QR dimensions with finder patterns', () {
    final small = QrMatrix.encode('homeops://pair?url=http://10.0.0.2:8080&token=abc');
    expect(small.size, greaterThanOrEqualTo(25));
    // Top-left finder pattern center (3,3) must be dark.
    expect(small.isDark(3, 3), isTrue);
    // Top-right finder pattern center must be dark.
    expect(small.isDark(3, small.size - 4), isTrue);
    // Bottom-left finder pattern center must be dark.
    expect(small.isDark(small.size - 4, 3), isTrue);
  });

  test('HomeopsClient device management and widget endpoints work with MockClient', () async {
    final calls = <String>[];
    final mock = MockClient((req) async {
      calls.add('${req.method} ${req.url.path}');
      switch ('${req.method} ${req.url.path}') {
        case 'POST /api/v1/auth/pairing-tokens':
          return http.Response(
            jsonEncode({
              'pairingToken': 'pt-1',
              'expiresInSec': 120,
              'nodeName': 'rpi-node',
              'qrPayload': 'homeops://pair?url=http%3A%2F%2F100.64.0.5%3A8080&token=pt-1&name=rpi-node',
            }),
            200,
          );
        case 'GET /api/v1/auth/devices':
          return http.Response(
            jsonEncode({
              'devices': [
                {'id': 'dev_1', 'name': 'iPhone', 'scope': 'operator', 'platform': 'ios'},
              ],
            }),
            200,
          );
        case 'DELETE /api/v1/auth/devices/dev_1':
          return http.Response(jsonEncode({'revoked': true, 'id': 'dev_1'}), 200);
        case 'GET /api/v1/widgets/data':
          return http.Response(
            jsonEncode({
              'widgets': [
                {
                  'id': 'host-resources',
                  'title': 'Host Gauges',
                  'type': 'gauge_row',
                  'span': '2x1',
                  'order': 1,
                  'enabled': true,
                  'builtin': true,
                  'status': 'ok',
                  'fields': [
                    {'label': 'Heap', 'value': '18 MB', 'ratio': 0.3},
                  ],
                },
              ],
            }),
            200,
          );
        case 'PUT /api/v1/widgets/adguard':
          return http.Response(req.body, 200);
        default:
          return http.Response('{}', 200);
      }
    });

    final client = HomeopsClient(baseUrl: 'http://localhost:8080', token: 'jwt', httpClient: mock);
    final ticket = await client.createPairingTicket();
    expect(ticket.pairingToken, 'pt-1');
    expect(ticket.qrPayload, contains('homeops://pair?'));

    final devs = await client.listDevices();
    expect(devs.single.name, 'iPhone');
    expect(devs.single.platform, 'ios');

    await client.revokeDevice('dev_1');
    final widgets = await client.getWidgetsData();
    expect(widgets.single.id, 'host-resources');
    expect(widgets.single.fields.single.ratio, 0.3);

    await client.saveWidget(
      const WidgetSpec(
        id: 'adguard',
        title: 'AdGuard',
        type: 'stat_card',
        source: WidgetSourceSpec(kind: 'http_json', url: 'http://127.0.0.1:3000/stats'),
      ),
    );
    expect(calls, contains('DELETE /api/v1/auth/devices/dev_1'));
    expect(calls, contains('PUT /api/v1/widgets/adguard'));
  });

  test('NodeManager low-bandwidth mode persists and throttles polling & log tail', () {
    String? stored;
    final nm = NodeManager(
      readStorage: () => stored,
      writeStorage: (v) => stored = v,
    );
    expect(nm.lowBandwidthMode, isFalse);
    expect(nm.pollingInterval, const Duration(seconds: 5));
    expect(nm.recommendedLogTail, 200);

    nm.setLowBandwidthMode(true);
    expect(nm.lowBandwidthMode, isTrue);
    expect(nm.pollingInterval, const Duration(seconds: 30));
    expect(nm.recommendedLogTail, 50);
    expect(stored, contains('"lowBandwidthMode":true'));

    final restored = NodeManager(readStorage: () => stored, writeStorage: (v) => stored = v);
    expect(restored.lowBandwidthMode, isTrue);
  });

  testWidgets('DashboardWidgetsGrid renders all 6 widget types on desktop and mobile', (tester) async {
    final nm = _phase4NodeManager();
    final te = ThemeEngine();

    for (final size in const [Size(1280, 900), Size(390, 844)]) {
      tester.view.physicalSize = size;
      tester.view.devicePixelRatio = 1.0;
      addTearDown(tester.view.resetPhysicalSize);

      await tester.pumpWidget(
        MaterialApp(
          theme: te.themeData,
          home: Scaffold(
            body: SingleChildScrollView(
              padding: const EdgeInsets.all(16),
              child: DashboardWidgetsGrid(nodes: nm),
            ),
          ),
        ),
      );
      await tester.pumpAndSettle();

      expect(find.text('Host & Daemon Gauges'), findsOneWidget);
      expect(find.text('Daemon Memory Trend'), findsOneWidget);
      expect(find.text('Managed Workloads'), findsOneWidget);
      expect(find.text('Mesh & Tailscale Peers'), findsOneWidget);
      expect(find.text('AdGuard Home'), findsOneWidget);
      expect(find.text('Quick Control Actions'), findsOneWidget);
      expect(tester.takeException(), isNull);
    }
  });

  testWidgets('Mobile AppShell node switcher, quick actions, and Settings devices render cleanly', (tester) async {
    final nm = _phase4NodeManager();
    nm.activeNode.token = 'jwt-token';
    nm.addAndSelectNode('gpu-box', 'http://100.64.0.20:8080', token: 'jwt-2');
    nm.selectNode(nm.nodes.first);
    final te = ThemeEngine();

    tester.view.physicalSize = const Size(390, 844);
    tester.view.devicePixelRatio = 1.0;
    addTearDown(tester.view.resetPhysicalSize);

    await tester.pumpWidget(
      MaterialApp(
        theme: te.themeData,
        home: AppShell(nodes: nm, themeEngine: te),
      ),
    );
    await tester.pumpAndSettle();

    // Tap mobile node switcher chip in AppBar.
    await tester.tap(find.text('rpi-node • Dashboard'));
    await tester.pumpAndSettle();
    expect(find.text('Switch or Pair Node'), findsOneWidget);
    expect(find.text('gpu-box'), findsOneWidget);
    Navigator.pop(tester.element(find.text('Switch or Pair Node')));
    await tester.pumpAndSettle();

    // Verify mobile Apps quick actions (Stop, Restart, Logs).
    await tester.pumpWidget(
      MaterialApp(
        theme: te.themeData,
        home: Scaffold(body: AppsScreen(nodes: nm)),
      ),
    );
    await tester.pumpAndSettle();
    expect(find.text('Stop'), findsOneWidget);
    expect(find.text('Restart'), findsOneWidget);
    expect(find.text('Logs'), findsOneWidget);

    // Verify Settings paired devices & low-bandwidth toggle + QR code widget.
    await tester.pumpWidget(
      MaterialApp(
        theme: te.themeData,
        home: Scaffold(
          body: Column(
            children: [
              const QrCodeWidget(data: 'homeops://pair?url=http://100.64.0.5:8080&token=abc', size: 120),
              Expanded(child: SettingsScreen(nodes: nm, themeEngine: te)),
            ],
          ),
        ),
      ),
    );
    await tester.pumpAndSettle();
    expect(find.text('Pixel 9 Pro'), findsOneWidget);
    expect(find.text('Revoke'), findsOneWidget);
    expect(find.text('Low-Bandwidth Polling Mode'), findsOneWidget);
    expect(tester.takeException(), isNull);
  });
}
