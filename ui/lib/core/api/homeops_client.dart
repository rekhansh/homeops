import 'dart:convert';

import 'package:http/http.dart' as http;
import 'package:web_socket_channel/web_socket_channel.dart';

import '../models/models.dart';

class ApiException implements Exception {
  ApiException(this.statusCode, this.message);
  final int statusCode;
  final String message;

  @override
  String toString() => 'ApiException($statusCode): $message';
}

class HomeopsClient {
  HomeopsClient({
    required this.baseUrl,
    this.token = '',
    this.onUnauthorized,
    http.Client? httpClient,
  }) : _http = httpClient ?? http.Client();

  String baseUrl;
  String token;
  void Function()? onUnauthorized;
  final http.Client _http;

  Uri _uri(String path) =>
      Uri.parse('${baseUrl.replaceAll(RegExp(r'/+$'), '')}/api/v1$path');

  Map<String, String> _headers({bool jsonBody = false}) => {
        if (jsonBody) 'Content-Type': 'application/json',
        if (token.isNotEmpty) 'Authorization': 'Bearer $token',
      };

  Future<Map<String, dynamic>> _request(String method, String path, {Object? body}) async {
    final uri = _uri(path);
    final encoded = body != null ? jsonEncode(body) : null;
    late http.Response res;
    switch (method) {
      case 'GET':
        res = await _http.get(uri, headers: _headers());
      case 'POST':
        res = await _http.post(uri, headers: _headers(jsonBody: body != null), body: encoded);
      case 'PUT':
        res = await _http.put(uri, headers: _headers(jsonBody: body != null), body: encoded);
      case 'PATCH':
        res = await _http.patch(uri, headers: _headers(jsonBody: body != null), body: encoded);
      case 'DELETE':
        res = await _http.delete(uri, headers: _headers());
      default:
        throw UnsupportedError('Unsupported HTTP method $method');
    }

    final decoded = res.body.isEmpty
        ? <String, dynamic>{}
        : jsonDecode(res.body) as Map<String, dynamic>;
    if (res.statusCode >= 400) {
      if (res.statusCode == 401 && token.isNotEmpty && path != '/auth/login') {
        onUnauthorized?.call();
      }
      throw ApiException(res.statusCode, decoded['error']?.toString() ?? 'HTTP ${res.statusCode}');
    }
    return decoded;
  }

  Future<PreflightReport> getPreflight() async =>
      PreflightReport.fromJson(await _request('GET', '/nodes/preflight'));

  Future<NodeStatus> getNodeStatus() async =>
      NodeStatus.fromJson(await _request('GET', '/nodes/status'));

  Future<HostMetrics> getHostMetrics() async =>
      HostMetrics.fromJson(await _request('GET', '/host/metrics'));

  Future<NodeStatus> initNode({
    required String nodeName,
    required String dataRoot,
    required String passphrase,
  }) async {
    final data = await _request('POST', '/nodes/init', body: {
      'nodeName': nodeName,
      'dataRoot': dataRoot,
      'passphrase': passphrase,
    });
    return NodeStatus.fromJson(data);
  }

  Future<String> login(String password) async {
    final data = await _request('POST', '/auth/login', body: {'password': password});
    token = data['token'] as String? ?? '';
    return token;
  }

  Future<String> refreshToken() async {
    final data = await _request('POST', '/auth/refresh');
    final next = data['token'] as String? ?? '';
    if (next.isNotEmpty) {
      token = next;
    }
    return token;
  }

  Future<String> createPairingToken({int ttlSeconds = 120}) async {
    final ticket = await createPairingTicket(ttlSeconds: ttlSeconds);
    return ticket.pairingToken;
  }

  Future<PairingTicket> createPairingTicket({int ttlSeconds = 120, String? baseUrl}) async {
    final cleanBase = (baseUrl ?? this.baseUrl).trim();
    final data = await _request('POST', '/auth/pairing-tokens', body: {
      'scope': 'operator',
      'ttlSeconds': ttlSeconds,
      if (cleanBase.isNotEmpty) 'baseUrl': cleanBase,
    });
    return PairingTicket.fromJson(data);
  }

  Future<String> pairWithToken(
    String pairingToken,
    String deviceName, {
    String? platform,
  }) async {
    final data = await _request('POST', '/auth/pair', body: {
      'pairingToken': pairingToken,
      'deviceName': deviceName,
      if (platform != null && platform.isNotEmpty) 'platform': platform,
    });
    token = data['token'] as String? ?? '';
    return token;
  }

  Future<List<PairedDevice>> listDevices() async {
    final data = await _request('GET', '/auth/devices');
    return (data['devices'] as List<dynamic>? ?? const [])
        .map((e) => PairedDevice.fromJson(Map<String, dynamic>.from(e as Map)))
        .toList();
  }

  Future<void> revokeDevice(String id) async {
    await _request('DELETE', '/auth/devices/$id');
  }

  Future<List<WidgetSpec>> listWidgetSpecs() async {
    final data = await _request('GET', '/widgets');
    return (data['widgets'] as List<dynamic>? ?? const [])
        .map((e) => WidgetSpec.fromJson(Map<String, dynamic>.from(e as Map)))
        .toList();
  }

  Future<WidgetSpec> saveWidget(WidgetSpec spec) async {
    final data = await _request('PUT', '/widgets/${spec.id}', body: spec.toJson());
    return WidgetSpec.fromJson(data);
  }

  Future<void> deleteWidget(String id) async {
    await _request('DELETE', '/widgets/$id');
  }

  Future<List<WidgetPayload>> getWidgetsData({bool includeDisabled = false}) async {
    final query = includeDisabled ? '?includeDisabled=true' : '';
    final data = await _request('GET', '/widgets/data$query');
    return (data['widgets'] as List<dynamic>? ?? const [])
        .map((e) => WidgetPayload.fromJson(Map<String, dynamic>.from(e as Map)))
        .toList();
  }

  Future<List<ProviderMeta>> listProviders() async {
    final data = await _request('GET', '/providers');
    return (data['providers'] as List<dynamic>? ?? const [])
        .map((e) => ProviderMeta.fromJson(e as Map<String, dynamic>))
        .toList();
  }

  Future<Map<String, dynamic>> configureProvider(
    String category,
    String id,
    Map<String, dynamic> settings, {
    bool enabled = true,
  }) =>
      _request('PUT', '/providers/$category/$id', body: {
        'enabled': enabled,
        'settings': settings,
      });

  Future<Map<String, dynamic>> verifyProvider(String category, String id) =>
      _request('POST', '/providers/$category/$id/verify');

  Future<RoutingDefaults> getRoutingDefaults() async =>
      RoutingDefaults.fromJson(await _request('GET', '/routing/defaults'));

  Future<RoutingDefaults> updateRoutingDefaults(RoutingDefaults defaults) async =>
      RoutingDefaults.fromJson(await _request('PUT', '/routing/defaults', body: defaults.toJson()));

  Future<List<String>> listDNSZones({String? providerId}) async {
    final query = (providerId != null && providerId.isNotEmpty)
        ? '?providerId=${Uri.encodeQueryComponent(providerId)}'
        : '';
    final data = await _request('GET', '/dns/zones$query');
    return (data['zones'] as List<dynamic>? ?? const [])
        .map((z) => (z as Map<String, dynamic>)['name']?.toString() ?? '')
        .where((name) => name.isNotEmpty)
        .toList();
  }

  Future<Map<String, dynamic>> connectNetwork({String? providerId}) {
    final query = (providerId != null && providerId.isNotEmpty)
        ? '?providerId=${Uri.encodeQueryComponent(providerId)}'
        : '';
    return _request('POST', '/network/connect$query');
  }

  Future<Map<String, dynamic>> disconnectNetwork({String? providerId}) {
    final query = (providerId != null && providerId.isNotEmpty)
        ? '?providerId=${Uri.encodeQueryComponent(providerId)}'
        : '';
    return _request('POST', '/network/disconnect$query');
  }

  Future<Map<String, dynamic>> logoutNetwork({String? providerId}) {
    final query = (providerId != null && providerId.isNotEmpty)
        ? '?providerId=${Uri.encodeQueryComponent(providerId)}'
        : '';
    return _request('POST', '/network/logout$query');
  }

  Future<Map<String, dynamic>> startRemoteAccessService({String? providerId}) {
    final query = (providerId != null && providerId.isNotEmpty)
        ? '?providerId=${Uri.encodeQueryComponent(providerId)}'
        : '';
    return _request('POST', '/network/start$query');
  }

  Future<Map<String, dynamic>> startIngressService({String providerId = 'caddy'}) {
    return _request('POST', '/ingress/${Uri.encodeComponent(providerId)}/start');
  }

  Future<String> detectPublicIp() async {
    final data = await _request('GET', '/network/public-ip');
    return data['publicIp'] as String? ?? '';
  }

  Future<Map<String, dynamic>> getWifiStatus({int? port, String? appId}) {
    final params = <String>[
      if (port != null && port > 0) 'port=$port',
      if (appId != null && appId.isNotEmpty) 'appId=${Uri.encodeQueryComponent(appId)}',
    ];
    final query = params.isEmpty ? '' : '?${params.join('&')}';
    return _request('GET', '/network/wifi-status$query');
  }

  Future<Map<String, dynamic>> getRemoteAccessStatus({String? providerId}) {
    final query = (providerId != null && providerId.isNotEmpty)
        ? '?providerId=${Uri.encodeQueryComponent(providerId)}'
        : '';
    return _request('GET', '/network/remote-access-status$query');
  }

  Future<Map<String, dynamic>> getNetworkPeers({String? providerId}) {
    final query = (providerId != null && providerId.isNotEmpty)
        ? '?providerId=${Uri.encodeQueryComponent(providerId)}'
        : '';
    return _request('GET', '/network/peers$query');
  }

  Future<Map<String, dynamic>> getTailscaleStatus() =>
      getRemoteAccessStatus(providerId: 'tailscale');

  Future<Map<String, dynamic>> getHostsEntry(String hostname) =>
      _request('GET', '/network/hosts?hostname=${Uri.encodeQueryComponent(hostname)}');

  Future<Map<String, dynamic>> updateHostsEntry({
    required String action,
    required String hostname,
    String ip = '127.0.0.1',
    String appId = '',
  }) =>
      _request('POST', '/network/hosts', body: {
        'action': action,
        'hostname': hostname,
        'ip': ip,
        'appId': appId,
      });

  Future<String> getTrustRootPEM({String? providerId}) async {
    final query = (providerId != null && providerId.isNotEmpty)
        ? '?providerId=${Uri.encodeQueryComponent(providerId)}'
        : '';
    final res = await _http.get(_uri('/certs/trust-root$query'), headers: _headers());
    if (res.statusCode >= 400) {
      throw ApiException(res.statusCode, res.body);
    }
    return res.body;
  }

  Future<List<CatalogApp>> listCatalog() async {
    final data = await _request('GET', '/catalog/apps');
    return (data['apps'] as List<dynamic>? ?? const [])
        .map((e) => CatalogApp.fromJson(e as Map<String, dynamic>))
        .toList();
  }

  Future<List<AppRecord>> listApps() async {
    final data = await _request('GET', '/apps');
    return (data['apps'] as List<dynamic>? ?? const [])
        .map((e) => AppRecord.fromJson(e as Map<String, dynamic>))
        .toList();
  }

  Future<AppDetail> getAppDetail(String id) async =>
      AppDetail.fromJson(await _request('GET', '/apps/$id'));

  Future<AppRecord> deployApp({
    String? catalogId,
    String? appId,
    String? name,
    String? sourceType,
    String? composeYaml,
    String accessMode = 'lan_only',
    String? subdomain,
    String? pathPrefix,
    String? baseDomain,
    String? dnsProviderId,
    String? certProviderId,
    String? ingressProviderId,
    int? hostPort,
    bool enableGpu = false,
    Map<String, String>? env,
  }) async {
    final data = await _request('POST', '/apps', body: {
      if (catalogId != null) 'catalogId': catalogId,
      if (appId != null && appId.isNotEmpty) 'appId': appId,
      if (name != null && name.isNotEmpty) 'name': name,
      if (sourceType != null && sourceType.isNotEmpty) 'sourceType': sourceType,
      if (composeYaml != null && composeYaml.isNotEmpty) 'composeYaml': composeYaml,
      'accessMode': accessMode,
      if (subdomain != null && subdomain.isNotEmpty) 'subdomain': subdomain,
      if (pathPrefix != null && pathPrefix.isNotEmpty) 'pathPrefix': pathPrefix,
      if (baseDomain != null && baseDomain.isNotEmpty) 'baseDomain': baseDomain,
      if (dnsProviderId != null && dnsProviderId.isNotEmpty) 'dnsProviderId': dnsProviderId,
      if (certProviderId != null && certProviderId.isNotEmpty) 'certProviderId': certProviderId,
      if (ingressProviderId != null && ingressProviderId.isNotEmpty) 'ingressProviderId': ingressProviderId,
      if (hostPort != null && hostPort > 0) 'hostPort': hostPort,
      if (enableGpu) 'enableGpu': true,
      if (env != null && env.isNotEmpty) 'env': env,
    });
    return AppRecord.fromJson(data);
  }

  Future<AppRecord> patchApp(
    String id, {
    String? name,
    String? accessMode,
    String? subdomain,
    String? pathPrefix,
    String? baseDomain,
    String? dnsProviderId,
    String? certProviderId,
    String? ingressProviderId,
    int? hostPort,
    Map<String, String>? env,
    String? composeYaml,
    bool resetCompose = false,
    bool? cleanupOldDns,
  }) async {
    final data = await _request('PATCH', '/apps/$id', body: {
      if (name != null) 'name': name,
      if (accessMode != null) 'accessMode': accessMode,
      if (subdomain != null) 'subdomain': subdomain,
      if (pathPrefix != null) 'pathPrefix': pathPrefix,
      if (baseDomain != null && baseDomain.isNotEmpty) 'baseDomain': baseDomain,
      if (dnsProviderId != null) 'dnsProviderId': dnsProviderId,
      if (certProviderId != null) 'certProviderId': certProviderId,
      if (ingressProviderId != null) 'ingressProviderId': ingressProviderId,
      if (hostPort != null && hostPort > 0) 'hostPort': hostPort,
      if (env != null) 'env': env,
      if (composeYaml != null) 'composeYaml': composeYaml,
      if (resetCompose) 'resetCompose': true,
      if (cleanupOldDns != null) 'cleanupOldDns': cleanupOldDns,
    });
    return AppRecord.fromJson(data);
  }

  Future<AppRecord> appAction(String id, String action) async {
    final data = await _request('POST', '/apps/$id/actions', body: {'action': action});
    return AppRecord.fromJson(data);
  }

  Future<void> deleteApp(String id, {bool purgeData = false}) async {
    await _request('DELETE', '/apps/$id?purgeData=$purgeData');
  }

  Future<List<BackupTarget>> listBackupTargets() async {
    final data = await _request('GET', '/backups/targets');
    return (data['targets'] as List<dynamic>? ?? const [])
        .map((e) => BackupTarget.fromJson(Map<String, dynamic>.from(e as Map)))
        .toList();
  }

  Future<BackupTarget> saveBackupTarget({
    String? id,
    required String name,
    required String kind,
    String path = '',
    String bucket = '',
    String endpoint = '',
    String host = '',
    String user = '',
    int intervalHours = 0,
    bool enabled = true,
    String resticPassword = '',
    String accessKeyId = '',
    String secretAccessKey = '',
    bool skipInit = false,
  }) async {
    final data = await _request('POST', '/backups/targets', body: {
      if (id != null && id.isNotEmpty) 'id': id,
      'name': name,
      'kind': kind,
      if (path.isNotEmpty) 'path': path,
      if (bucket.isNotEmpty) 'bucket': bucket,
      if (endpoint.isNotEmpty) 'endpoint': endpoint,
      if (host.isNotEmpty) 'host': host,
      if (user.isNotEmpty) 'user': user,
      'intervalHours': intervalHours,
      'enabled': enabled,
      if (resticPassword.isNotEmpty) 'resticPassword': resticPassword,
      if (accessKeyId.isNotEmpty) 'accessKeyId': accessKeyId,
      if (secretAccessKey.isNotEmpty) 'secretAccessKey': secretAccessKey,
      if (skipInit) 'skipInit': true,
    });
    return BackupTarget.fromJson(data);
  }

  Future<void> deleteBackupTarget(String id) async {
    await _request('DELETE', '/backups/targets/$id');
  }

  Future<BackupSnapshot> snapshotApp(String appId, {String? targetId}) async {
    final data = await _request('POST', '/backups/apps/$appId/snapshot', body: {
      if (targetId != null && targetId.isNotEmpty) 'targetId': targetId,
    });
    return BackupSnapshot.fromJson(data);
  }

  Future<List<BackupSnapshot>> listAppSnapshots(String appId, {String? targetId}) async {
    final query = (targetId != null && targetId.isNotEmpty)
        ? '?targetId=${Uri.encodeQueryComponent(targetId)}'
        : '';
    final data = await _request('GET', '/backups/apps/$appId/snapshots$query');
    return (data['snapshots'] as List<dynamic>? ?? const [])
        .map((e) => BackupSnapshot.fromJson(Map<String, dynamic>.from(e as Map)))
        .toList();
  }

  Future<Map<String, dynamic>> restoreBackup({
    required String appId,
    required String snapshotId,
    String? targetId,
    String? destPath,
  }) =>
      _request('POST', '/backups/restore', body: {
        'appId': appId,
        'snapshotId': snapshotId,
        if (targetId != null && targetId.isNotEmpty) 'targetId': targetId,
        if (destPath != null && destPath.isNotEmpty) 'destPath': destPath,
      });

  Future<void> sendTestAlert({
    String title = 'HomeOps Test Alert',
    String body = 'Notification channel verification succeeded.',
    String severity = 'info',
  }) async {
    await _request('POST', '/alerts/test', body: {
      'title': title,
      'body': body,
      'severity': severity,
    });
  }

  Future<List<AISkill>> listAISkills() async {
    final data = await _request('GET', '/ai/skills');
    return (data['skills'] as List<dynamic>? ?? const [])
        .map((e) => AISkill.fromJson(Map<String, dynamic>.from(e as Map)))
        .toList();
  }

  Future<AIChatResponse> aiChat({
    String? appId,
    String? providerId,
    List<String>? skills,
    required List<Map<String, String>> messages,
  }) async {
    final data = await _request('POST', '/ai/chat', body: {
      if (appId != null && appId.isNotEmpty) 'appId': appId,
      if (providerId != null && providerId.isNotEmpty) 'providerId': providerId,
      if (skills != null && skills.isNotEmpty) 'skills': skills,
      'messages': messages,
    });
    return AIChatResponse.fromJson(data);
  }

  Future<AppRecord> aiExecute({
    required String appId,
    required String action,
    required bool confirmed,
  }) async {
    final data = await _request('POST', '/ai/execute', body: {
      'appId': appId,
      'action': action,
      'confirmed': confirmed,
    });
    return AppRecord.fromJson(data);
  }

  Future<List<ExternalCatalogSource>> listCatalogSources() async {
    final data = await _request('GET', '/catalog/sources');
    return (data['sources'] as List<dynamic>? ?? const [])
        .map((e) => ExternalCatalogSource.fromJson(Map<String, dynamic>.from(e as Map)))
        .toList();
  }

  Future<ExternalCatalogSource> addCatalogSource({
    required String name,
    required String url,
    String branch = 'main',
  }) async {
    final data = await _request('POST', '/catalog/sources', body: {
      'name': name,
      'url': url,
      'branch': branch,
    });
    return ExternalCatalogSource.fromJson(data);
  }

  Future<ExternalCatalogSource> syncCatalogSource(String id) async {
    final data = await _request('POST', '/catalog/sources/$id/sync');
    return ExternalCatalogSource.fromJson(data);
  }

  Future<void> deleteCatalogSource(String id) async {
    await _request('DELETE', '/catalog/sources/$id');
  }

  Future<List<ExternalPlugin>> listPlugins() async {
    final data = await _request('GET', '/plugins');
    return (data['plugins'] as List<dynamic>? ?? const [])
        .map((e) => ExternalPlugin.fromJson(Map<String, dynamic>.from(e as Map)))
        .toList();
  }

  Future<ExternalPlugin> registerPlugin({
    required String name,
    required String kind,
    String url = '',
    String command = '',
    List<String> events = const [],
    String secret = '',
    bool enabled = true,
  }) async {
    final data = await _request('POST', '/plugins', body: {
      'name': name,
      'kind': kind,
      if (url.isNotEmpty) 'url': url,
      if (command.isNotEmpty) 'command': command,
      if (events.isNotEmpty) 'events': events,
      if (secret.isNotEmpty) 'secret': secret,
      'enabled': enabled,
    });
    return ExternalPlugin.fromJson(data);
  }

  Future<ExternalPlugin> pingPlugin(String id) async {
    final data = await _request('POST', '/plugins/$id/ping');
    return ExternalPlugin.fromJson(data);
  }

  Future<void> deletePlugin(String id) async {
    await _request('DELETE', '/plugins/$id');
  }

  Future<List<SystemLogEntry>> listSystemLogs({
    String? kind,
    String? level,
    String? appId,
    int limit = 150,
  }) async {
    final params = <String, String>{
      if (kind != null && kind.isNotEmpty) 'kind': kind,
      if (level != null && level.isNotEmpty) 'level': level,
      if (appId != null && appId.isNotEmpty) 'appId': appId,
      'limit': '$limit',
    };
    final path = Uri(path: '/system/logs', queryParameters: params).toString();
    final data = await _request('GET', path);
    return (data['logs'] as List<dynamic>? ?? const [])
        .map((e) => SystemLogEntry.fromJson(Map<String, dynamic>.from(e as Map)))
        .toList();
  }

  Future<void> clearSystemLogs({String? kind}) async {
    final path = (kind != null && kind.isNotEmpty)
        ? Uri(path: '/system/logs', queryParameters: {'kind': kind}).toString()
        : '/system/logs';
    await _request('DELETE', path);
  }

  Future<bool> checkFirewallRule({String name = 'HomeOps Wi-Fi'}) async {
    final path = Uri(path: '/network/firewall', queryParameters: {'name': name}).toString();
    final data = await _request('GET', path);
    return data['exists'] == true;
  }

  Future<Map<String, dynamic>> applyFirewallRule({
    List<int> ports = const [8080],
    String name = 'HomeOps Wi-Fi',
  }) =>
      _request('POST', '/network/firewall', body: {
        'ports': ports,
        'name': name,
      });

  Future<Map<String, dynamic>> removeFirewallRule({
    List<int> ports = const [8080],
    String name = 'HomeOps Wi-Fi',
  }) =>
      _request('DELETE', '/network/firewall', body: {
        'ports': ports,
        'name': name,
      });

  WebSocketChannel connectEvents() {
    final wsUri = _uri('/events').replace(
      scheme: baseUrl.startsWith('https') ? 'wss' : 'ws',
      queryParameters: {if (token.isNotEmpty) 'token': token},
    );
    return WebSocketChannel.connect(wsUri);
  }

  WebSocketChannel connectLogs(String appId, {int tail = 100}) {
    final wsUri = _uri('/apps/$appId/logs/stream').replace(
      scheme: baseUrl.startsWith('https') ? 'wss' : 'ws',
      queryParameters: {
        'tail': '$tail',
        if (token.isNotEmpty) 'token': token,
      },
    );
    return WebSocketChannel.connect(wsUri);
  }
}
