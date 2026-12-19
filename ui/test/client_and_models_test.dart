import 'dart:convert';

import 'package:flutter_test/flutter_test.dart';
import 'package:http/http.dart' as http;
import 'package:http/testing.dart';

import 'package:homeops_ui/core/api/homeops_client.dart';
import 'package:homeops_ui/core/models/models.dart';
import 'package:homeops_ui/core/nodes/node_manager.dart';

void main() {
  test('Models parse JSON payloads cleanly', () {
    final preflight = PreflightReport.fromJson(const {
      'os': 'linux',
      'arch': 'arm64',
      'inContainer': true,
      'runtimeReady': true,
      'checks': [
        {'name': 'container_runtime', 'status': 'pass', 'detail': 'docker ok'}
      ],
    });
    expect(preflight.os, 'linux');
    expect(preflight.checks.single.status, 'pass');

    final app = AppRecord.fromJson(const {
      'id': 'vaultwarden',
      'name': 'Vaultwarden',
      'version': '1.32.0',
      'accessMode': 'tailscale_private',
      'subdomain': 'vault',
      'url': 'https://vault.home.example.com',
      'status': 'running',
    });
    expect(app.url, 'https://vault.home.example.com');

    final ev = DeployEvent.fromJson(const {
      'type': 'deploy.progress',
      'appId': 'vaultwarden',
      'step': 'running',
      'status': 'completed',
      'message': 'ready',
    });
    expect(ev.step, 'running');

    final provider = ProviderMeta.fromJson(const {
      'id': 'cloudflare',
      'category': 'dns',
      'displayName': 'Cloudflare DNS',
      'version': '1.0.0',
      'description': 'Manage DNS records',
      'capabilities': ['records.upsert'],
      'configSchema': {},
      'enabled': true,
      'configuredSettings': {'domain': 'home.example.com'},
      'configuredSecrets': ['apiToken'],
    });
    expect(provider.enabled, isTrue);
    expect(provider.configuredSettings['domain'], 'home.example.com');
    expect(provider.configuredSecrets, ['apiToken']);

    final detail = AppDetail.fromJson(const {
      'record': {
        'id': 'vaultwarden',
        'name': 'Vaultwarden',
        'version': '1.32.0',
        'accessMode': 'tailscale_private',
        'subdomain': 'vault',
        'baseDomain': 'corp.internal',
        'dnsProviderId': 'route53',
        'certProviderId': 'local_ca',
        'url': 'https://vault.home.example.com',
        'status': 'running',
        'hostPort': 8222,
        'env': {'SIGNUPS_ALLOWED': 'false'},
      },
      'live': {
        'Containers': [
          {'Name': 'vaultwarden-web', 'Image': 'vaultwarden/server:1.32.0', 'State': 'running', 'Health': 'healthy'}
        ],
      },
      'stats': {
        'CPUPercent': 1.5,
        'MemoryMB': 42.2,
      },
    });
    expect(detail.record.hostPort, 8222);
    expect(detail.record.baseDomain, 'corp.internal');
    expect(detail.record.dnsProviderId, 'route53');
    expect(detail.record.certProviderId, 'local_ca');
    expect(detail.record.env['SIGNUPS_ALLOWED'], 'false');
    expect(detail.containers.single.name, 'vaultwarden-web');
    expect(detail.cpuPercent, 1.5);
    expect(detail.memoryMB, 42.2);

    final status = NodeStatus.fromJson(const {
      'initialized': true,
      'nodeName': 'desk-lab',
      'routing': {
        'defaultAccessMode': 'tailscale_private',
        'dnsProviderId': 'route53',
        'privateCertId': 'local_ca',
      },
    });
    expect(status.routing.defaultAccessMode, 'tailscale_private');
    expect(status.routing.dnsProviderId, 'route53');
  });

  test('HomeopsClient executes full REST lifecycle and throws ApiException on errors', () async {
    final mock = MockClient((req) async {
      switch ('${req.method} ${req.url.path}') {
        case 'GET /api/v1/nodes/preflight':
          return http.Response(
            jsonEncode({'os': 'windows', 'arch': 'amd64', 'inContainer': false, 'runtimeReady': true, 'checks': []}),
            200,
          );
        case 'POST /api/v1/nodes/init':
          return http.Response(
            jsonEncode({
              'initialized': true,
              'nodeName': 'desk-lab',
              'os': 'windows',
              'arch': 'amd64',
              'dataRoot': 'D:\\homeops',
              'configDir': 'cfg',
              'stateDir': 'st',
            }),
            200,
          );
        case 'POST /api/v1/auth/login':
          return http.Response(jsonEncode({'token': 'jwt-abc'}), 200);
        case 'GET /api/v1/catalog/apps':
          return http.Response(
            jsonEncode({
              'apps': [
                {'id': 'vaultwarden', 'name': 'Vaultwarden', 'version': '1.32.0', 'tagline': 'Passwords', 'category': 'security', 'architectures': ['linux/amd64'], 'compatible': true}
              ]
            }),
            200,
          );
        case 'POST /api/v1/apps':
          expect(req.headers['Authorization'], 'Bearer jwt-abc');
          return http.Response(jsonEncode({'id': 'vaultwarden', 'name': 'Vaultwarden', 'status': 'running', 'accessMode': 'lan_only'}), 201);
        case 'PATCH /api/v1/apps/vaultwarden':
          return http.Response(jsonEncode({'id': 'vaultwarden', 'accessMode': 'tailscale_private', 'status': 'running'}), 200);
        case 'POST /api/v1/apps/vaultwarden/actions':
          return http.Response(jsonEncode({'id': 'vaultwarden', 'status': 'running'}), 200);
        case 'DELETE /api/v1/apps/vaultwarden':
          return http.Response(jsonEncode({'deleted': 'vaultwarden'}), 200);
        default:
          return http.Response(jsonEncode({'error': 'unauthorized'}), 401);
      }
    });

    final client = HomeopsClient(baseUrl: 'http://127.0.0.1:8080', httpClient: mock);
    final pre = await client.getPreflight();
    expect(pre.runtimeReady, isTrue);

    final status = await client.initNode(nodeName: 'desk-lab', dataRoot: 'D:\\homeops', passphrase: 'secret');
    expect(status.initialized, isTrue);

    final tok = await client.login('secret');
    expect(tok, 'jwt-abc');

    final cat = await client.listCatalog();
    expect(cat.single.id, 'vaultwarden');

    final deployed = await client.deployApp(catalogId: 'vaultwarden');
    expect(deployed.status, 'running');

    final patched = await client.patchApp('vaultwarden', accessMode: 'tailscale_private');
    expect(patched.accessMode, 'tailscale_private');

    await client.appAction('vaultwarden', 'restart');
    await client.deleteApp('vaultwarden', purgeData: true);

    expect(
      () => client.listApps(),
      throwsA(isA<ApiException>().having((e) => e.statusCode, 'statusCode', 401)),
    );
  });

  test('NodeManager defaults to localhost on non-web and clears token on signOut', () {
    expect(NodeManager.resolveDefaultBaseUrl(), 'http://127.0.0.1:8080');
    final nm = NodeManager();
    nm.activeNode.token = 'tok';
    nm.client.token = 'tok';
    expect(nm.isAuthenticated, isTrue);
    nm.signOut();
    expect(nm.isAuthenticated, isFalse);
  });

  test('NodeManager persists session across reloads and triggers unauthorized callback on 401', () async {
    String? savedSession;
    final nm = NodeManager(
      readStorage: () => savedSession,
      writeStorage: (v) => savedSession = v,
    );
    nm.addAndSelectNode('Home Lab', 'http://192.168.1.50:8080', token: 'persisted-jwt');
    expect(savedSession, isNotNull);

    final restored = NodeManager(
      readStorage: () => savedSession,
      writeStorage: (v) => savedSession = v,
    );
    expect(restored.activeNode.name, 'Home Lab');
    expect(restored.activeNode.token, 'persisted-jwt');
    expect(restored.isAuthenticated, isTrue);

    bool unauthorizedCalled = false;
    final mock = MockClient((req) async => http.Response(jsonEncode({'error': 'expired'}), 401));
    final cli = HomeopsClient(
      baseUrl: 'http://192.168.1.50:8080',
      token: 'stale-jwt',
      httpClient: mock,
      onUnauthorized: () => unauthorizedCalled = true,
    );
    await expectLater(cli.listApps(), throwsA(isA<ApiException>()));
    expect(unauthorizedCalled, isTrue);
  });
}
