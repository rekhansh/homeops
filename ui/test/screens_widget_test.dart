import 'package:material_ui/material_ui.dart';
import 'package:flutter_test/flutter_test.dart';

import 'package:homeops_ui/core/models/models.dart';
import 'package:homeops_ui/core/nodes/node_manager.dart';
import 'package:homeops_ui/core/utils/external_url.dart';
import 'package:homeops_ui/features/apps/app_detail_screen.dart';
import 'package:homeops_ui/features/apps/apps_screen.dart';
import 'package:homeops_ui/features/catalog/catalog_screen.dart';
import 'package:homeops_ui/features/dashboard/dashboard_screen.dart';
import 'package:homeops_ui/features/help/help_screen.dart';
import 'package:homeops_ui/features/onboarding/onboarding_screen.dart';
import 'package:homeops_ui/features/providers/provider_detail_screen.dart';
import 'package:homeops_ui/features/providers/providers_screen.dart';
import 'package:homeops_ui/features/remote_access/remote_access_screen.dart';
import 'package:homeops_ui/features/settings/settings_screen.dart';
import 'package:homeops_ui/features/shell/app_shell.dart';
import 'package:homeops_ui/theme/theme_engine.dart';
import 'package:homeops_ui/widgets/ui_kit.dart';

NodeManager _seededNodeManager({bool initialized = true}) {
  final nm = NodeManager();
  nm.preflight = const PreflightReport(
    os: 'linux',
    arch: 'arm64',
    inContainer: false,
    runtimeReady: true,
    checks: [
      PreflightCheck(
          name: 'container_runtime', status: 'pass', detail: 'Docker ready')
    ],
  );
  nm.status = NodeStatus(
    initialized: initialized,
    nodeName: 'rpi-lab',
    os: 'linux',
    arch: 'arm64',
    dataRoot: '/srv/homeops',
    configDir: '/etc/homeops',
    stateDir: '/var/lib/homeops',
  );
  nm.metrics = const HostMetrics(
    uptimeSec: 120,
    goroutines: 12,
    memAllocMB: 18.4,
    totalApps: 1,
    runningApps: 1,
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
  nm.catalog = const [
    CatalogApp(
      id: 'uptime-kuma',
      name: 'Uptime Kuma',
      version: '1.23.16',
      tagline: 'Self-hosted monitoring',
      category: 'monitoring',
      architectures: ['linux/arm64'],
      compatible: true,
    ),
    CatalogApp(
      id: 'amd64-only-app',
      name: 'AMD64 Tool',
      version: '1.0.0',
      tagline: 'Requires x86_64',
      category: 'productivity',
      architectures: ['linux/amd64'],
      compatible: false,
    ),
  ];
  nm.providers = const [
    ProviderMeta(
      id: 'cloudflare',
      category: 'dns',
      displayName: 'Cloudflare DNS',
      version: '0.1.0',
      description: 'DNS & ACME DNS-01',
      capabilities: ['records.upsert'],
      configSchema: {
        'type': 'object',
        'properties': {
          'apiToken': {
            'type': 'string',
            'title': 'API Token',
            'format': 'secret'
          }
        }
      },
    ),
    ProviderMeta(
      id: 'encrypted_file',
      category: 'secret_store',
      displayName: 'Encrypted Vault File',
      version: '0.1.0',
      description: 'Internal vault',
      capabilities: ['portable'],
      configSchema: {'type': 'object'},
    ),
  ];
  return nm;
}

void main() {
  testWidgets(
      'Tailscale setup guidance changes for missing CLI and sign-in state',
      (tester) async {
    final nm = _seededNodeManager();
    const tailscale = ProviderMeta(
      id: 'tailscale',
      category: 'remote_access',
      displayName: 'Tailscale',
      version: '0.1.0',
      description: 'Private mesh access',
      capabilities: ['mesh_vpn'],
      configSchema: {'type': 'object'},
    );

    await tester.pumpWidget(
      MaterialApp(
        home: ProviderDetailScreen(
          key: const ValueKey('tailscale-not-installed'),
          nodes: nm,
          provider: tailscale,
          initialHealth: const {
            'state': 'unhealthy',
            'message': 'tailscale CLI not found in PATH',
          },
        ),
      ),
    );
    expect(find.text('Not installed'), findsOneWidget);
    expect(find.text('Download Tailscale'), findsOneWidget);
    expect(find.text('Connect Tailscale'), findsNothing);

    await tester.pumpWidget(
      MaterialApp(
        home: ProviderDetailScreen(
          key: const ValueKey('tailscale-needs-sign-in'),
          nodes: nm,
          provider: tailscale,
          initialHealth: const {
            'state': 'degraded',
            'message': 'Tailscale needs sign-in',
          },
        ),
      ),
    );
    expect(find.text('Sign-in needed'), findsOneWidget);
    expect(find.text('Connect (up)'), findsOneWidget);
    expect(find.text('Disconnect (down)'), findsNothing);
    expect(find.text('Log out'), findsNothing);

    await tester.pumpWidget(
      MaterialApp(
        home: ProviderDetailScreen(
          key: const ValueKey('tailscale-disconnected'),
          nodes: nm,
          provider: tailscale,
          initialHealth: const {
            'state': 'degraded',
            'message': 'Tailscale is stopped or has no active connection',
          },
        ),
      ),
    );
    expect(find.text('Disconnected'), findsOneWidget);
    expect(find.text('Connect (up)'), findsOneWidget);
    expect(find.text('Disconnect (down)'), findsNothing);
    expect(find.text('Log out'), findsOneWidget);

    await tester.pumpWidget(
      MaterialApp(
        home: ProviderDetailScreen(
          key: const ValueKey('tailscale-connected'),
          nodes: nm,
          provider: tailscale,
          initialHealth: const {
            'state': 'healthy',
            'message': 'connected (homeops / 100.64.0.10)',
          },
        ),
      ),
    );
    expect(find.text('Connected'), findsOneWidget);
    expect(find.text('Connect (up)'), findsNothing);
    expect(find.text('Disconnect (down)'), findsOneWidget);
    expect(find.text('Log out'), findsOneWidget);

    await tester.pumpWidget(
      MaterialApp(
        home: ProviderDetailScreen(
          key: const ValueKey('tailscale-service-stopped'),
          nodes: nm,
          provider: tailscale,
          initialHealth: const {
            'state': 'unhealthy',
            'message':
                'cannot connect to local tailscaled; service is not running',
          },
        ),
      ),
    );
    expect(find.text('Service not running'), findsOneWidget);
    expect(find.text('Start Tailscale'), findsOneWidget);
    expect(find.text('Tailscale setup help'), findsOneWidget);

    await tester.pumpWidget(
      MaterialApp(
        home: ProviderDetailScreen(
          key: const ValueKey('tailscale-approval-needed'),
          nodes: nm,
          provider: tailscale,
          initialHealth: const {
            'state': 'degraded',
            'message':
                'Tailscale device needs approval in the tailnet admin console',
          },
        ),
      ),
    );
    expect(find.text('Approval needed'), findsOneWidget);
    expect(find.text('Review device approval'), findsOneWidget);
  });

  testWidgets('Provider detail stacks its overview cleanly on a phone',
      (tester) async {
    tester.view.physicalSize = const Size(390, 844);
    tester.view.devicePixelRatio = 1;
    const tailscale = ProviderMeta(
      id: 'tailscale',
      category: 'remote_access',
      displayName: 'Tailscale',
      version: '0.1.0',
      description: 'Private mesh access',
      capabilities: ['mesh_vpn'],
      configSchema: {'type': 'object'},
    );

    await tester.pumpWidget(
      MaterialApp(
        home: ProviderDetailScreen(
          nodes: _seededNodeManager(),
          provider: tailscale,
          initialHealth: const {
            'state': 'degraded',
            'message': 'Tailscale needs sign-in',
          },
        ),
      ),
    );

    expect(find.text('Tailscale'), findsOneWidget);
    expect(find.text('Tailscale setup'), findsOneWidget);
    expect(find.text('Tailscale Peers (0)'), findsOneWidget);
    expect(find.text('Tailscale Settings'), findsOneWidget);
    expect(tester.takeException(), isNull);
    tester.view.resetPhysicalSize();
    tester.view.resetDevicePixelRatio();
  });

  testWidgets('OnboardingScreen switches between HomeOps init and unlock modes',
      (tester) async {
    final uninit = _seededNodeManager(initialized: false);
    await tester.pumpWidget(MaterialApp(home: OnboardingScreen(nodes: uninit)));
    expect(find.text('Welcome to HomeOps'), findsOneWidget);
    expect(find.text('Initialize Node'), findsOneWidget);
    expect(find.text('Host Preflight (linux/arm64)'), findsOneWidget);

    final init = _seededNodeManager(initialized: true);
    await tester.pumpWidget(MaterialApp(home: OnboardingScreen(nodes: init)));
    expect(find.text('Unlock HomeOps'), findsOneWidget);
    expect(find.text('Unlock Control Plane'), findsOneWidget);
  });

  testWidgets(
      'AppShell adapts between collapsible Desktop Sidebar and Mobile NavigationBar',
      (tester) async {
    final nm = _seededNodeManager();
    final themes = ThemeEngine();

    tester.view.physicalSize = const Size(1200, 800);
    tester.view.devicePixelRatio = 1.0;
    await tester.pumpWidget(MaterialApp(
        theme: themes.themeData,
        home: AppShell(nodes: nm, themeEngine: themes)));
    expect(find.text('HomeOps'), findsOneWidget);
    expect(find.text('OVERVIEW'), findsOneWidget);
    expect(find.text('Collapse Sidebar'), findsOneWidget);
    expect(find.byType(NavigationBar), findsNothing);

    await tester.tap(find.text('Collapse Sidebar'));
    await tester.pumpAndSettle();
    expect(find.text('OVERVIEW'), findsNothing);

    tester.view.physicalSize = const Size(500, 800);
    await tester.pumpWidget(MaterialApp(
        theme: themes.themeData,
        home: AppShell(nodes: nm, themeEngine: themes)));
    expect(find.byType(NavigationBar), findsOneWidget);
    await tester.tap(find.byIcon(Icons.menu));
    await tester.pumpAndSettle();
    expect(find.byType(Drawer), findsOneWidget);
    expect(find.text('Access & Routing'), findsOneWidget);
    expect(find.text('Help & Setup'), findsOneWidget);
    expect(find.text('Add Node'), findsOneWidget);
    Navigator.pop(tester.element(find.byType(Drawer)));
    await tester.pumpAndSettle();
    addTearDown(() => tester.view.resetPhysicalSize());
  });

  testWidgets(
      'Dashboard, Catalog, Apps, Providers, and Settings render cleanly',
      (tester) async {
    final nm = _seededNodeManager();
    final themes = ThemeEngine();

    await tester.pumpWidget(MaterialApp(
        theme: themes.themeData,
        home: Scaffold(body: DashboardScreen(nodes: nm))));
    expect(find.text('rpi-lab'), findsWidgets);
    expect(find.text('1 / 1'), findsOneWidget);

    await tester.pumpWidget(MaterialApp(
        theme: themes.themeData,
        home: Scaffold(body: CatalogScreen(nodes: nm))));
    expect(find.text('Uptime Kuma'), findsOneWidget);
    expect(find.text('Monitoring'), findsWidgets);
    expect(find.text('AMD64 Tool'), findsNothing);
    await tester.tap(find.text('All Categories'));
    await tester.pumpAndSettle();
    await tester.tap(find.text('Show Unsupported (1)'));
    await tester.pumpAndSettle();
    expect(find.text('AMD64 Tool'), findsOneWidget);
    await tester.tap(find.text('Deploy').first);
    await tester.pumpAndSettle();
    expect(find.text('Deploy Uptime Kuma'), findsOneWidget);
    expect(find.text('Who can access this app?'), findsOneWidget);
    expect(find.text('Private Mesh VPN'), findsOneWidget);
    await tester.tap(find.text('Cancel'));
    await tester.pumpAndSettle();

    await tester.pumpWidget(MaterialApp(
        theme: themes.themeData, home: Scaffold(body: AppsScreen(nodes: nm))));
    expect(find.text('Vaultwarden'), findsOneWidget);
    expect(find.text('Private Mesh VPN'), findsOneWidget);
    expect(find.text('https://vault.home.example.com'), findsOneWidget);
    expect(find.text('Inspect'), findsOneWidget);

    await tester.pumpWidget(MaterialApp(
        theme: themes.themeData,
        home: Scaffold(body: ProvidersScreen(nodes: nm))));
    expect(find.text('Integrations'), findsOneWidget);
    expect(find.text('All (2)'), findsOneWidget);
    expect(find.text('Network & TLS (1)'), findsOneWidget);
    expect(find.text('Filters'), findsOneWidget);
    expect(find.text('Cloudflare DNS'), findsOneWidget);
    expect(find.text('Encrypted Vault File'), findsOneWidget);
    expect(find.text('Check Health'), findsOneWidget);

    await tester.tap(find.text('Filters'));
    await tester.pumpAndSettle();
    expect(find.text('System Engines (1)'), findsOneWidget);
    expect(find.text('Hide System (1)'), findsOneWidget);
    expect(find.textContaining('Active Only ('), findsOneWidget);
    await tester.tap(find.text('Hide System (1)'));
    await tester.pumpAndSettle();
    expect(find.text('Encrypted Vault File'), findsNothing);
    await tester.tap(find.text('Filters (1)'));
    await tester.pumpAndSettle();
    await tester.tap(find.text('Hide System (1)'));
    await tester.pumpAndSettle();
    expect(find.text('Encrypted Vault File'), findsOneWidget);

    await tester.tap(find.text('Network & TLS (1)'));
    await tester.pump();
    expect(find.text('Encrypted Vault File'), findsNothing);
    await tester.tap(find.text('All (2)'));
    await tester.pump();

    await tester.ensureVisible(find.text('Configure').first);
    await tester.tap(find.text('Configure').first);
    await tester.pumpAndSettle();
    expect(find.text('Cloudflare DNS'), findsOneWidget);
    expect(find.text('Check status'), findsOneWidget);
    await tester.tap(find.byTooltip('Back'));
    await tester.pumpAndSettle();

    // Default Access Flow now lives in Access & Routing (RemoteAccessScreen).
    await tester.pumpWidget(
      MaterialApp(
        theme: themes.themeData,
        home: Scaffold(body: RemoteAccessScreen(nodes: nm, initialTab: 1)),
      ),
    );
    expect(find.text('Access & Routing'), findsOneWidget);
    expect(find.text('Default App Access'), findsOneWidget);
    expect(find.text('1. Choose Default Access Mode'), findsOneWidget);
    expect(find.text('Private Mesh VPN'), findsOneWidget);
    expect(find.text('2. Preview & Save Node Default'), findsOneWidget);
    expect(find.text('Save as Node Default'), findsOneWidget);
    expect(find.byTooltip('Auto-Detect IP'), findsNothing);

    await tester.tap(find.text('Public HTTPS'));
    await tester.pump();
    expect(find.byTooltip('Auto-Detect IP'), findsOneWidget);

    // Switching quick preset to Local Domain HTTPS hides Public IP input and updates override to No DNS.
    await tester.ensureVisible(find.text('Local Domain HTTPS'));
    await tester.tap(find.text('Local Domain HTTPS'));
    await tester.pump();
    expect(find.byTooltip('Auto-Detect IP'), findsNothing);
    expect(find.text('http://<node-ip>:8080'), findsWidgets);

    // Selecting Wi-Fi IP & Port keeps Default App Access focused on app routing defaults.
    await tester.ensureVisible(find.text('Wi-Fi IP & Port'));
    await tester.tap(find.text('Wi-Fi IP & Port'));
    await tester.pump();
    expect(find.text('Wi-Fi IP & Port Setup'), findsNothing);
    await tester.ensureVisible(find.text('No DNS'));
    await tester.tap(find.text('No DNS'));
    await tester.pumpAndSettle();
    expect(find.text('None (Use IP or MagicDNS)'), findsOneWidget);
    await tester.tap(find.text('None (Use IP or MagicDNS)'));
    await tester.pumpAndSettle();

    final tsNm = _seededNodeManager()
      ..providers = [
        ...nm.providers,
        const ProviderMeta(
          id: 'tailscale',
          category: 'remote_access',
          displayName: 'Tailscale',
          version: '0.1.0',
          description: 'WireGuard mesh VPN',
          capabilities: ['mesh_vpn', 'magic_dns'],
          configSchema: {},
        ),
      ];
    await tester.pumpWidget(
      MaterialApp(
        theme: themes.themeData,
        home: Scaffold(
            body: ProvidersScreen(nodes: tsNm, onOpenAccessFlow: () {})),
      ),
    );
    expect(find.text('Integrations'), findsOneWidget);
    expect(find.text('Access & Routing'), findsNothing);
    expect(find.text('HomeOps Tailscale Access'), findsNothing);

    await tester.pumpWidget(MaterialApp(
        theme: themes.themeData,
        home: Scaffold(body: RemoteAccessScreen(nodes: tsNm))));
    await tester.ensureVisible(find.text('Private Mesh VPN'));
    await tester.tap(find.text('Private Mesh VPN'));
    await tester.pump();
    expect(find.text('Direct Port (No Caddy)'), findsOneWidget);
    await tester.tap(find.text('HomeOps Access'));
    await tester.pump();
    expect(find.text('Where to Open HomeOps UI'), findsOneWidget);
    expect(find.text('HomeOps Tailscale Access'), findsOneWidget);
    expect(find.text('Allow HomeOps over Tailscale'), findsOneWidget);
    expect(
        find.textContaining(
            'Check whether Tailscale is installed, running, and signed in'),
        findsOneWidget);
    expect(find.text('Connect (up)'), findsOneWidget);
    expect(find.text('Disconnect (down)'), findsNothing);
    expect(find.text('Log out'), findsNothing);
    expect(find.text('Check Connection'), findsOneWidget);
    expect(find.text('Manage Tailscale (Peers & Settings)'), findsOneWidget);
    await tester.tap(find.text('Wi-Fi / LAN'));
    await tester.pump();
    expect(find.text('Wi-Fi IP & Port Setup'), findsOneWidget);
    expect(find.text('Add Firewall Rule'), findsOneWidget);
    await tester.tap(find.text('Local Domain / Public HTTPS'));
    await tester.pump();
    expect(find.text('HomeOps Local Domain & Public HTTPS'), findsOneWidget);
    expect(find.text('Local DNS / Hosts Entry'), findsOneWidget);
    expect(find.text('Add Firewall Rule'), findsOneWidget);
    await tester.tap(find.text('Private Mesh VPN'));
    await tester.pump();
    await tester.tap(find.text('Manage Tailscale (Peers & Settings)'));
    await tester.pumpAndSettle();
    expect(find.text('Tailscale'), findsOneWidget);
    expect(find.text('Tailscale Peers (0)'), findsOneWidget);
    expect(find.text('Tailscale Settings'), findsOneWidget);
    await tester.tap(find.byTooltip('Back'));
    await tester.pumpAndSettle();

    final wgNm = _seededNodeManager()
      ..providers = [
        ...nm.providers,
        const ProviderMeta(
          id: 'wireguard',
          category: 'remote_access',
          displayName: 'WireGuard Mesh',
          version: '0.1.0',
          description: 'Self-hosted WireGuard mesh',
          capabilities: ['mesh_vpn'],
          configSchema: {},
        ),
      ];
    await tester.pumpWidget(MaterialApp(
        theme: themes.themeData,
        home: Scaffold(
            body: RemoteAccessScreen(
                key: const ValueKey('wg-access'),
                nodes: wgNm,
                initialTab: 0))));
    expect(find.text('HomeOps WireGuard Mesh Access'), findsOneWidget);
    expect(find.text('Enable WireGuard Mesh Access'), findsOneWidget);

    final customStackNm = _seededNodeManager()
      ..providers = [
        ...nm.providers,
        const ProviderMeta(
          id: 'traefik',
          category: 'ingress',
          displayName: 'Traefik Proxy',
          version: '3.0.0',
          description: 'Dynamic reverse proxy',
          capabilities: ['reverse_proxy'],
          configSchema: {},
          enabled: true,
        ),
        const ProviderMeta(
          id: 'step_ca',
          category: 'cert',
          displayName: 'Smallstep CA',
          version: '0.26.0',
          description: 'Internal ACME CA',
          capabilities: ['lan_tls', 'trust_root_export'],
          configSchema: {
            'type': 'object',
            'properties': {
              'caUrl': {'type': 'string', 'title': 'CA URL'},
            },
          },
          enabled: true,
        ),
        const ProviderMeta(
          id: 'zerossl',
          category: 'cert',
          displayName: 'ZeroSSL ACME',
          version: '1.0.0',
          description: 'Public DNS-01 CA',
          capabilities: ['public_tls', 'dns01'],
          configSchema: {},
        ),
      ];
    await tester.pumpWidget(MaterialApp(
        theme: themes.themeData,
        home: Scaffold(body: ProvidersScreen(nodes: customStackNm))));
    expect(find.text('Traefik Proxy'), findsOneWidget);
    expect(find.text('Smallstep CA'), findsOneWidget);
    expect(find.text('ZeroSSL ACME'), findsOneWidget);
    await tester.ensureVisible(find.text('Configure').last);
    await tester.tap(find.text('Configure').last);
    await tester.pumpAndSettle();
    expect(find.text('Smallstep CA'), findsOneWidget);
    expect(find.text('Copy Root CA (.crt)'), findsOneWidget);
    await tester.tap(find.byTooltip('Back'));
    await tester.pumpAndSettle();
    await tester.pumpWidget(MaterialApp(
        theme: themes.themeData,
        home: Scaffold(
            body: RemoteAccessScreen(nodes: customStackNm, initialTab: 1))));
    await tester.ensureVisible(find.text('Local Domain HTTPS'));
    await tester.tap(find.text('Local Domain HTTPS'));
    await tester.pump();
    expect(find.text('https://app.home.arpa'), findsWidgets);
    expect(find.text('Default DNS Base Domain (optional)'), findsOneWidget);
    expect(find.text('URL Path (/app)'), findsOneWidget);

    final loadingNm = NodeManager()..loading = true;
    await tester.pumpWidget(MaterialApp(
        theme: themes.themeData,
        home: Scaffold(body: CatalogScreen(nodes: loadingNm))));
    expect(find.text('Loading catalog apps...'), findsOneWidget);
    expect(find.text('No matching apps'), findsNothing);

    await tester.pumpWidget(MaterialApp(
        theme: themes.themeData,
        home: Scaffold(body: ProvidersScreen(nodes: loadingNm))));
    expect(find.text('Loading integrations...'), findsOneWidget);
    expect(find.text('No providers in this category'), findsNothing);

    await tester.pumpWidget(MaterialApp(
        theme: themes.themeData,
        home: Scaffold(body: DashboardScreen(nodes: loadingNm))));
    expect(find.text('Loading node dashboard & containers...'), findsOneWidget);
    expect(find.text('Getting Started Checklist'), findsNothing);

    await tester.pumpWidget(MaterialApp(
        theme: themes.themeData,
        home: Scaffold(body: SettingsScreen(nodes: nm, themeEngine: themes))));
    expect(find.text('Pair Device'), findsOneWidget);
    expect(find.textContaining('Live Font Preview'), findsOneWidget);
    await tester.tap(find.text('Daylight Clean'));
    await tester.pump();
    expect(themes.active.id, 'daylight-clean');

    final emptyNm = _seededNodeManager();
    emptyNm.apps = const [];
    emptyNm.preflight = const PreflightReport(
      os: 'windows',
      arch: 'amd64',
      inContainer: false,
      runtimeReady: false,
      checks: [
        PreflightCheck(
          name: 'container_runtime',
          status: 'fail',
          detail: 'No Docker or Podman socket/CLI detected',
          remediation:
              'Install and start Docker Desktop (or run homeops inside WSL2 with Docker Engine).',
        ),
      ],
    );
    await tester.pumpWidget(MaterialApp(
        theme: themes.themeData,
        home: Scaffold(body: DashboardScreen(nodes: emptyNm))));
    expect(find.text('Getting Started Checklist'), findsOneWidget);
    expect(find.text('1. Container runtime not detected'), findsOneWidget);
    expect(find.text('1. Container runtime detected'), findsNothing);
    expect(find.text('Re-check'), findsOneWidget);

    // Compact mobile viewport check across AppShell and all screens.
    tester.view.physicalSize = const Size(360, 780);
    tester.view.devicePixelRatio = 1.0;
    addTearDown(() => tester.view.resetPhysicalSize());
    for (final screen in [
      DashboardScreen(nodes: nm),
      AppsScreen(nodes: nm),
      CatalogScreen(nodes: nm),
      ProvidersScreen(nodes: nm),
      SettingsScreen(nodes: nm, themeEngine: themes),
    ]) {
      await tester.pumpWidget(
          MaterialApp(theme: themes.themeData, home: Scaffold(body: screen)));
      await tester.pump();
      expect(tester.takeException(), isNull,
          reason: 'Unexpected exception in ${screen.runtimeType}');
    }
  });

  test(
      'buildTrafficSampleUrl matches backend reconciler routing across all combinations',
      () {
    expect(
      buildTrafficSampleUrl(
        accessChoice: 'lan_only',
        dnsChoice: 'none',
        proxyChoice: 'direct_port',
        certChoice: 'none',
      ),
      'http://<node-ip>:8080',
    );
    expect(
      buildTrafficSampleUrl(
        accessChoice: 'tailscale',
        dnsChoice: 'none',
        proxyChoice: 'direct_port',
        certChoice: 'none',
      ),
      'http://<tailscale-ip>:8080',
    );
    expect(
      buildTrafficSampleUrl(
        accessChoice: 'lan_only',
        dnsChoice: 'none',
        proxyChoice: 'caddy',
        certChoice: 'none',
      ),
      'http://app.home.arpa',
    );
    expect(
      buildTrafficSampleUrl(
        accessChoice: 'lan_only',
        dnsChoice: 'none',
        proxyChoice: 'caddy',
        certChoice: 'local_ca',
      ),
      'https://app.home.arpa',
    );
    expect(
      buildTrafficSampleUrl(
        accessChoice: 'tailscale',
        dnsChoice: 'none',
        proxyChoice: 'caddy',
        certChoice: 'local_ca',
        nodeName: 'rpi-lab',
      ),
      'https://rpi-lab.<tailnet>.ts.net',
    );
    expect(
      buildTrafficSampleUrl(
        accessChoice: 'tailscale',
        dnsChoice: 'cloudflare',
        proxyChoice: 'caddy',
        certChoice: 'local_ca',
        dnsBaseDomain: 'home.example.com',
      ),
      'https://app.home.example.com',
    );
    expect(
      buildTrafficSampleUrl(
        accessChoice: 'lan_only',
        dnsChoice: 'cloudflare',
        proxyChoice: 'caddy',
        certChoice: 'acme_dns01',
        dnsBaseDomain: '',
      ),
      'Set baseDomain in cloudflare for public HTTPS',
    );
    expect(
      buildTrafficSampleUrl(
        accessChoice: 'lan_only',
        dnsChoice: 'none',
        proxyChoice: 'caddy',
        certChoice: 'acme_dns01',
      ),
      'ACME DNS-01 requires a DNS provider in Step 2',
    );
    expect(
      buildTrafficSampleUrl(
        accessChoice: 'lan_only',
        dnsChoice: 'none',
        proxyChoice: 'traefik',
        certChoice: 'zerossl',
        certRequiresDns: true,
      ),
      'zerossl requires a DNS provider in Step 2',
    );
    expect(
      buildTrafficSampleUrl(
        accessChoice: 'lan_only',
        dnsChoice: 'route53',
        proxyChoice: 'caddy',
        certChoice: 'acme_dns01',
        dnsBaseDomain: 'lab.example.org.',
      ),
      'https://app.lab.example.org',
    );
    expect(
      buildTrafficSampleUrl(
        accessChoice: 'lan_only',
        dnsChoice: 'route53',
        proxyChoice: 'caddy',
        certChoice: 'acme_dns01',
        pathRouting: true,
        dnsBaseDomain: 'lab.example.org.',
      ),
      'https://lab.example.org/app',
    );
  });

  testWidgets('Error banners and node paths provide Copy actions',
      (tester) async {
    final themes = ThemeEngine();
    final nm = _seededNodeManager();
    nm.apps = const [
      AppRecord(
        id: 'filebrowser',
        name: 'File Browser',
        version: '2.32.0',
        accessMode: 'lan_http',
        subdomain: '',
        url: '',
        hostPort: 8081,
        status: 'error',
        lastError:
            'container create: statfs /mnt/c/Users/test/srv: no such file or directory',
      ),
    ];

    await tester.pumpWidget(MaterialApp(
        theme: themes.themeData, home: Scaffold(body: AppsScreen(nodes: nm))));
    expect(find.textContaining('statfs /mnt/c/Users/test/srv'), findsOneWidget);
    final copyErrBtn = find.byTooltip('Copy error');
    expect(copyErrBtn, findsOneWidget);
    expect(find.byTooltip('Clear error'), findsOneWidget);
    await tester.tap(copyErrBtn);
    await tester.pump();
    expect(find.text('Error copied to clipboard'), findsOneWidget);

    await tester.pumpWidget(MaterialApp(
        theme: themes.themeData,
        home: Scaffold(body: DashboardScreen(nodes: nm))));
    expect(find.byTooltip('Copy data root path'), findsOneWidget);

    await tester.pumpWidget(MaterialApp(
        theme: themes.themeData,
        home: Scaffold(body: SettingsScreen(nodes: nm, themeEngine: themes))));
    expect(find.byTooltip('Copy Config path'), findsOneWidget);
    expect(find.byTooltip('Copy State path'), findsOneWidget);
    expect(find.byTooltip('Copy Data Root path'), findsOneWidget);
  });

  testWidgets(
      'Dashboard formats accessMode, resolves reachable Launch URL, and AppShell shows Diagnostics',
      (tester) async {
    final themes = ThemeEngine();
    final nm = _seededNodeManager();
    nm.apps = const [
      AppRecord(
        id: 'filebrowser',
        name: 'File Browser',
        version: '2.31.2',
        accessMode: 'lan_only',
        subdomain: 'files',
        url: 'https://files.home.arpa',
        hostPort: 8082,
        status: 'running',
        lastError: '',
      ),
    ];

    String? launchedUrl;
    debugExternalUrlLauncherOverride = (url) async {
      launchedUrl = url;
      return true;
    };
    addTearDown(() => debugExternalUrlLauncherOverride = null);

    expect(formatAccessMode('lan_only'), 'Local Domain HTTPS');
    expect(formatAccessMode('tailscale_private'), 'Private Mesh VPN');
    expect(formatAccessMode('no_domain'), 'Localhost / Direct Port');
    expect(formatAccessMode('public'), 'Public HTTPS');

    final directEndpoints = resolveAppEndpoints(
      const AppRecord(
        id: 'filebrowser',
        name: 'File Browser',
        version: '2.31.2',
        accessMode: 'no_domain',
        subdomain: 'files',
        url: 'http://192.168.1.11:8082',
        hostPort: 8082,
        status: 'running',
        lastError: '',
      ),
      'http://127.0.0.1:8080',
    );
    expect(directEndpoints.primaryUrl, 'http://localhost:8082');

    await tester.pumpWidget(MaterialApp(
        theme: themes.themeData,
        home: Scaffold(body: DashboardScreen(nodes: nm))));
    expect(find.textContaining('lan_only'), findsNothing);
    expect(find.text('File Browser'), findsOneWidget);
    expect(find.text('http://localhost:8082'), findsOneWidget);
    expect(find.byType(AppIconBadge), findsWidgets);
    await tester.tap(find.text('File Browser'));
    await tester.pump();
    expect(launchedUrl, 'http://localhost:8082');

    nm.apps = const [
      AppRecord(
          id: 'filebrowser',
          name: 'File Browser',
          version: '2.31.2',
          accessMode: 'no_domain',
          subdomain: 'files',
          url: '',
          hostPort: 8082,
          status: 'running',
          lastError: ''),
      AppRecord(
          id: 'uptime-kuma',
          name: 'Uptime Kuma',
          version: '1.23.16',
          accessMode: 'no_domain',
          subdomain: 'status',
          url: '',
          hostPort: 3001,
          status: 'running',
          lastError: ''),
      AppRecord(
          id: 'vaultwarden',
          name: 'Vaultwarden',
          version: '1.32.0',
          accessMode: 'lan_only',
          subdomain: 'vault',
          url: '',
          hostPort: 8083,
          status: 'running',
          lastError: ''),
      AppRecord(
          id: 'homepage',
          name: 'Homepage',
          version: '0.9.0',
          accessMode: 'no_domain',
          subdomain: 'home',
          url: '',
          hostPort: 3000,
          status: 'running',
          lastError: ''),
    ];
    await tester.pumpWidget(MaterialApp(
        theme: themes.themeData,
        home: Scaffold(body: DashboardScreen(nodes: nm))));
    expect(find.widgetWithText(TextField, 'Quick jump...'), findsOneWidget);
    await tester.enterText(find.byType(TextField), 'kuma');
    await tester.pump();
    expect(find.text('Uptime Kuma'), findsOneWidget);
    expect(find.text('File Browser'), findsNothing);

    tester.view.physicalSize = const Size(1440, 900);
    tester.view.devicePixelRatio = 1.0;
    addTearDown(tester.view.resetPhysicalSize);

    nm.apps = const [
      AppRecord(
        id: 'filebrowser',
        name: 'File Browser',
        version: '2.31.2',
        accessMode: 'lan_only',
        subdomain: 'files',
        url: '',
        hostPort: 8082,
        status: 'error',
        lastError: 'compose error',
      ),
    ];

    await tester.pumpWidget(MaterialApp(
        theme: themes.themeData,
        home: AppShell(nodes: nm, themeEngine: themes)));
    await tester.tap(find.byTooltip('Diagnostics & Event Log'));
    await tester.pumpAndSettle();
    expect(find.text('Node Diagnostics & Event Log'), findsOneWidget);
    expect(find.text('Copy Report'), findsOneWidget);
    expect(find.byTooltip('Open Live Logs'), findsOneWidget);
    await tester.tap(find.text('Close'));
    await tester.pumpAndSettle();

    await tester.pumpWidget(
      MaterialApp(
        theme: themes.themeData,
        home: AppDetailScreen(
          nodes: nm,
          initialTab: 2,
          app: const AppRecord(
            id: 'uptime-kuma',
            name: 'Uptime Kuma',
            catalogId: 'uptime-kuma',
            version: '1.23.16',
            accessMode: 'lan_only',
            subdomain: 'status',
            url: '',
            hostPort: 3001,
            status: 'running',
            lastError: '',
            composeYml:
                'services:\n  uptime-kuma:\n    image: louislam/uptime-kuma:1\n',
          ),
        ),
      ),
    );
    expect(find.text('1. Who can access this app?'), findsOneWidget);
    expect(find.text('Localhost / Direct Port'), findsOneWidget);
    expect(find.text('Wi-Fi IP & Port'), findsOneWidget);
    expect(find.text('Private Mesh VPN'), findsOneWidget);
    expect(find.text('Public HTTPS'), findsOneWidget);
    expect(find.text('DNS Name (Subdomain)'), findsOneWidget);
    expect(find.text('URL Path (/app)'), findsOneWidget);
    expect(find.text('DNS Base Domain (optional)'), findsOneWidget);
    expect(find.text('Resulting URL (Local Domain HTTPS)'), findsOneWidget);
    expect(find.text('Local DNS / Hosts Entry'), findsOneWidget);
    expect(find.text('Add to Hosts'), findsOneWidget);
    expect(find.text('Manual CLI'), findsOneWidget);
    await tester.tap(find.text('Manual CLI'));
    await tester.pump();
    expect(find.text('Copy Add Command'), findsOneWidget);
    expect(find.text('Copy Remove Command'), findsOneWidget);
    await tester.tap(find.text('Localhost / Direct Port'));
    await tester.pump();
    expect(
        find.text('Resulting URL (Localhost / Direct Port)'), findsOneWidget);
    expect(find.text('http://localhost:3001'), findsOneWidget);

    await tester.tap(find.text('Wi-Fi IP & Port'));
    await tester.pump();
    expect(find.text('Resulting URL (Wi-Fi IP & Port)'), findsOneWidget);
    expect(find.text('Wi-Fi IP & Port Readiness'), findsOneWidget);
    expect(find.text('Add Firewall Rule'), findsOneWidget);
    expect(find.text('Test Wi-Fi Port'), findsOneWidget);
    expect(find.text('Manual CLI'), findsOneWidget);
    await tester.tap(find.text('Manual CLI'));
    await tester.pump();
    expect(find.text('Copy Add Firewall Rule'), findsOneWidget);
    expect(find.text('Copy Remove Rule'), findsOneWidget);
    expect(formatAccessMode('wifi_lan'), 'Wi-Fi IP & Port');
    expect(
      resolveAppEndpoints(
        const AppRecord(
          id: 'filebrowser',
          name: 'File Browser',
          version: '2.31.2',
          accessMode: 'wifi_lan',
          subdomain: '',
          url: 'http://192.168.1.11:8082',
          hostPort: 8082,
          status: 'running',
          lastError: '',
        ),
        'http://127.0.0.1:8080',
      ).primaryUrl,
      'http://192.168.1.11:8082',
    );

    await tester.pumpWidget(
      MaterialApp(
        theme: themes.themeData,
        home: AppDetailScreen(
          key: const ValueKey('app-detail-compose'),
          nodes: nm,
          initialTab: 3,
          app: const AppRecord(
            id: 'uptime-kuma',
            name: 'Uptime Kuma',
            catalogId: 'uptime-kuma',
            version: '1.23.16',
            accessMode: 'lan_only',
            subdomain: 'status',
            url: '',
            hostPort: 3001,
            status: 'running',
            lastError: '',
            composeYml:
                'services:\n  uptime-kuma:\n    image: louislam/uptime-kuma:1\n',
          ),
        ),
      ),
    );
    expect(find.text('Compose YAML & Image Version'), findsOneWidget);
    expect(find.text('Apply Compose YAML'), findsOneWidget);
    expect(find.text('Reset to Catalog'), findsOneWidget);
    expect(find.textContaining('louislam/uptime-kuma:1'), findsOneWidget);
  });

  testWidgets(
      'ProvidersScreen renders full provider stack cleanly on mobile and desktop without overflow',
      (tester) async {
    final themes = ThemeEngine();
    final nm = _seededNodeManager()
      ..providers = [
        const ProviderMeta(
          id: 'tailscale',
          category: 'remote_access',
          displayName: 'Tailscale',
          version: '0.1.0',
          description:
              'Zero-config WireGuard mesh VPN for private remote and mobile access.',
          capabilities: ['mesh_ip', 'magic_dns', 'peer_discovery', 'serve'],
          configSchema: {
            'type': 'object',
            'properties': {
              'binary': {'type': 'string', 'title': 'Tailscale Binary'}
            },
          },
          enabled: true,
        ),
        const ProviderMeta(
          id: 'cloudflare',
          category: 'dns',
          displayName: 'Cloudflare DNS',
          version: '0.1.0',
          description:
              'Cloudflare DNS automation for ACME DNS-01 and domain routing.',
          capabilities: ['records.upsert', 'acme.dns01'],
          configSchema: {},
          enabled: true,
          configuredSettings: {'baseDomain': 'home.example.com'},
        ),
        const ProviderMeta(
          id: 'caddy',
          category: 'ingress',
          displayName: 'Caddy Reverse Proxy',
          version: '0.1.0',
          description: 'Local reverse proxy routing app domains cleanly.',
          capabilities: ['proxy.route'],
          configSchema: {},
          enabled: true,
        ),
        const ProviderMeta(
          id: 'local_ca',
          category: 'cert',
          displayName: 'Local Internal CA',
          version: '0.1.0',
          description:
              'Issues ECDSA TLS certificates signed by a local Root CA.',
          capabilities: ['lan_tls', 'trust_root_export'],
          configSchema: {},
          enabled: true,
        ),
        const ProviderMeta(
          id: 'docker_compose',
          category: 'runtime',
          displayName: 'Docker / Podman Compose',
          version: '0.1.0',
          description: 'Manages app workloads via Docker Compose.',
          capabilities: ['compose'],
          configSchema: {},
          enabled: true,
        ),
      ];

    for (final size in [const Size(1280, 900), const Size(390, 844)]) {
      tester.view.physicalSize = size;
      tester.view.devicePixelRatio = 1.0;
      addTearDown(tester.view.resetPhysicalSize);
      await tester.pumpWidget(MaterialApp(
          theme: themes.themeData,
          home: Scaffold(body: ProvidersScreen(nodes: nm))));
      await tester.pump();
      expect(find.text('Integrations'), findsOneWidget);
      expect(tester.takeException(), isNull);

      await tester.pumpWidget(MaterialApp(
          theme: themes.themeData,
          home: Scaffold(body: RemoteAccessScreen(nodes: nm))));
      await tester.pump();
      expect(find.text('1. Choose Default Access Mode'), findsOneWidget);
      await tester.tap(find.text('HomeOps Access'));
      await tester.pump();
      expect(find.text('HomeOps Tailscale Access'), findsOneWidget);
      expect(tester.takeException(), isNull);

      await tester.pumpWidget(MaterialApp(
          theme: themes.themeData,
          home: Scaffold(body: HelpScreen(nodes: nm, onNavigate: (_) {}))));
      await tester.pump();
      expect(find.text('Help & Setup Guide'), findsOneWidget);
      expect(find.text('1. Container Runtime Setup (Docker / Podman)'),
          findsOneWidget);
      expect(find.text('2. Choosing an Access Mode'), findsOneWidget);
      expect(tester.takeException(), isNull);
    }
  });
}
