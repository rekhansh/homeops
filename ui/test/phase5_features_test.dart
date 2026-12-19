import 'dart:convert';

import 'package:material_ui/material_ui.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:http/http.dart' as http;
import 'package:http/testing.dart';

import 'package:homeops_ui/core/api/homeops_client.dart';
import 'package:homeops_ui/core/models/models.dart';
import 'package:homeops_ui/core/nodes/node_manager.dart';
import 'package:homeops_ui/features/backups/backups_screen.dart';
import 'package:homeops_ui/features/catalog/catalog_screen.dart';
import 'package:homeops_ui/features/shell/app_shell.dart';
import 'package:homeops_ui/theme/theme_engine.dart';

NodeManager _phase5NodeManager() {
  String? saved;
  final nm = NodeManager(
    readStorage: () => saved,
    writeStorage: (v) => saved = v,
  );
  nm.preflight = const PreflightReport(
    os: 'linux',
    arch: 'amd64',
    inContainer: false,
    runtimeReady: true,
    gpuVendors: ['intel_quicksync'],
    checks: [PreflightCheck(name: 'container_runtime', status: 'pass', detail: 'Docker ready')],
  );
  nm.status = const NodeStatus(
    initialized: true,
    nodeName: 'lab-main',
    os: 'linux',
    arch: 'amd64',
    dataRoot: '/srv/homeops',
    configDir: '/etc/homeops',
    stateDir: '/var/lib/homeops',
  );
  nm.apps = const [
    AppRecord(
      id: 'jellyfin',
      name: 'Jellyfin',
      version: '10.10.3',
      accessMode: 'lan_only',
      subdomain: 'media',
      url: 'https://media.home.arpa',
      status: 'running',
      lastError: '',
    ),
  ];
  nm.catalog = const [
    CatalogApp(
      id: 'jellyfin',
      name: 'Jellyfin',
      version: '10.10.3',
      tagline: 'Media server with hardware transcoding',
      category: 'media',
      architectures: ['linux/amd64', 'linux/arm64'],
      compatible: true,
      defaultPort: 8096,
      defaultSubdomain: 'media',
      requirements: AppRequirements(
        minRamMb: 512,
        gpu: 'optional',
        gpuVendors: ['intel_quicksync', 'nvidia'],
      ),
    ),
  ];
  nm.backupTargets = [
    const BackupTarget(
      id: 'nas-local',
      name: 'NAS Local',
      providerId: 'restic',
      kind: 'local-disk',
      path: '/mnt/backups/homeops',
      intervalHours: 24,
      enabled: true,
      lastStatus: 'ok',
    ),
  ];
  return nm;
}

void main() {
  test('Phase 5 models parse GPU requirements, backup targets, and snapshots', () {
    final preflight = PreflightReport.fromJson(const {
      'os': 'linux',
      'arch': 'amd64',
      'runtimeReady': true,
      'gpuVendors': ['nvidia', 'intel_quicksync'],
      'checks': [],
    });
    expect(preflight.gpuVendors, ['nvidia', 'intel_quicksync']);

    final catApp = CatalogApp.fromJson(const {
      'id': 'immich',
      'name': 'Immich',
      'version': '1.121.0',
      'tagline': 'Photos',
      'category': 'media',
      'architectures': ['linux/amd64', 'linux/arm64'],
      'compatible': true,
      'requirements': {
        'minRamMb': 2048,
        'gpu': 'optional',
        'gpuVendors': ['intel_quicksync', 'nvidia'],
      },
    });
    expect(catApp.requirements?.supportsGpu, isTrue);
    expect(catApp.requirements?.minRamMb, 2048);

    final target = BackupTarget.fromJson(const {
      'id': 'b2-offsite',
      'name': 'Backblaze B2',
      'providerId': 'restic',
      'kind': 'b2',
      'bucket': 'homelab-b2',
      'intervalHours': 24,
      'enabled': true,
      'lastStatus': 'ok',
    });
    expect(target.kind, 'b2');
    expect(target.bucket, 'homelab-b2');

    final snap = BackupSnapshot.fromJson(const {
      'id': 'snap_99',
      'appId': 'immich',
      'targetId': 'b2-offsite',
      'sizeBytes': 4096,
    });
    expect(snap.id, 'snap_99');
    expect(snap.sizeBytes, 4096);
  });

  test('HomeopsClient executes backup, restore, GPU deploy, and test alert APIs', () async {
    final calls = <String>[];
    String? deployBody;
    final mock = MockClient((req) async {
      calls.add('${req.method} ${req.url.path}');
      switch ('${req.method} ${req.url.path}') {
        case 'POST /api/v1/apps':
          deployBody = req.body;
          return http.Response(jsonEncode({'id': 'jellyfin', 'status': 'running'}), 201);
        case 'POST /api/v1/backups/targets':
          return http.Response(
            jsonEncode({'id': 's3-main', 'name': 'S3 Main', 'kind': 's3', 'bucket': 'bak', 'enabled': true}),
            200,
          );
        case 'GET /api/v1/backups/targets':
          return http.Response(
            jsonEncode({
              'targets': [
                {'id': 's3-main', 'name': 'S3 Main', 'kind': 's3', 'bucket': 'bak', 'enabled': true},
              ],
            }),
            200,
          );
        case 'POST /api/v1/backups/apps/jellyfin/snapshot':
          return http.Response(
            jsonEncode({'id': 'snap_1', 'appId': 'jellyfin', 'targetId': 's3-main', 'sizeBytes': 2048}),
            200,
          );
        case 'GET /api/v1/backups/apps/jellyfin/snapshots':
          return http.Response(
            jsonEncode({
              'snapshots': [
                {'id': 'snap_1', 'appId': 'jellyfin', 'targetId': 's3-main', 'sizeBytes': 2048},
              ],
            }),
            200,
          );
        case 'POST /api/v1/backups/restore':
          return http.Response(jsonEncode({'restored': true, 'appId': 'jellyfin'}), 200);
        case 'DELETE /api/v1/backups/targets/s3-main':
          return http.Response(jsonEncode({'deleted': true}), 200);
        case 'POST /api/v1/alerts/test':
          return http.Response(jsonEncode({'sent': true}), 200);
        default:
          return http.Response('{}', 200);
      }
    });

    final client = HomeopsClient(baseUrl: 'http://localhost:8080', token: 'jwt', httpClient: mock);
    await client.deployApp(catalogId: 'jellyfin', enableGpu: true);
    expect(deployBody, contains('"enableGpu":true'));

    final saved = await client.saveBackupTarget(name: 'S3 Main', kind: 's3', bucket: 'bak');
    expect(saved.id, 's3-main');
    expect((await client.listBackupTargets()).single.bucket, 'bak');
    expect((await client.snapshotApp('jellyfin', targetId: 's3-main')).id, 'snap_1');
    expect((await client.listAppSnapshots('jellyfin')).single.id, 'snap_1');
    expect((await client.restoreBackup(appId: 'jellyfin', snapshotId: 'snap_1'))['restored'], isTrue);
    await client.deleteBackupTarget('s3-main');
    await client.sendTestAlert();

    expect(calls, contains('POST /api/v1/backups/restore'));
    expect(calls, contains('POST /api/v1/alerts/test'));
  });

  testWidgets('BackupsScreen, Catalog GPU badges, and AppShell Backups nav render cleanly', (tester) async {
    final nm = _phase5NodeManager();
    nm.activeNode.token = 'jwt';
    final te = ThemeEngine();

    for (final size in const [Size(1280, 900), Size(390, 844)]) {
      tester.view.physicalSize = size;
      tester.view.devicePixelRatio = 1.0;
      addTearDown(tester.view.resetPhysicalSize);

      await tester.pumpWidget(
        MaterialApp(
          theme: te.themeData,
          home: Scaffold(body: BackupsScreen(nodes: nm)),
        ),
      );
      await tester.pumpAndSettle();

      expect(find.text('Backups & Alerts'), findsOneWidget);
      expect(find.text('NAS Local'), findsOneWidget);
      expect(find.text('Snapshot Now'), findsOneWidget);
      expect(tester.takeException(), isNull);
    }

    // Catalog GPU & RAM badges.
    await tester.pumpWidget(
      MaterialApp(
        theme: te.themeData,
        home: Scaffold(body: CatalogScreen(nodes: nm)),
      ),
    );
    await tester.pumpAndSettle();
    expect(find.text('GPU Ready'), findsOneWidget);
    expect(find.text('512 MB+ RAM'), findsOneWidget);

    // AppShell includes Backups in Desktop Sidebar.
    tester.view.physicalSize = const Size(1280, 900);
    await tester.pumpWidget(
      MaterialApp(
        theme: te.themeData,
        home: AppShell(nodes: nm, themeEngine: te),
      ),
    );
    await tester.pumpAndSettle();
    expect(find.text('Backups'), findsOneWidget);
    expect(tester.takeException(), isNull);
  });
}
