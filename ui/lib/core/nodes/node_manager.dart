import 'dart:async';
import 'dart:convert';

import 'package:flutter/foundation.dart';
import 'package:web_socket_channel/web_socket_channel.dart';

import '../api/homeops_client.dart';
import '../models/models.dart';
import '../storage/kv_storage.dart';
import '../utils/pairing_payload.dart';

const String _sessionWebKey = 'homeops_session_v1';
const String _sessionFileName = 'session.json';

class NodeProfile {
  NodeProfile({
    required this.id,
    required this.name,
    required this.baseUrl,
    this.token = '',
    this.os = '',
    this.arch = '',
  });

  final String id;
  final String name;
  final String baseUrl;
  String token;
  String os;
  String arch;

  Map<String, dynamic> toJson() => {
        'id': id,
        'name': name,
        'baseUrl': baseUrl,
        'token': token,
        if (os.isNotEmpty) 'os': os,
        if (arch.isNotEmpty) 'arch': arch,
      };

  factory NodeProfile.fromJson(Map<String, dynamic> json) => NodeProfile(
        id: json['id']?.toString() ?? 'local',
        name: json['name']?.toString() ?? 'Local Node',
        baseUrl: json['baseUrl']?.toString() ?? NodeManager.resolveDefaultBaseUrl(),
        token: json['token']?.toString() ?? '',
        os: json['os']?.toString() ?? '',
        arch: json['arch']?.toString() ?? '',
      );
}

class NodeManager extends ChangeNotifier {
  NodeManager({
    String? Function()? readStorage,
    void Function(String)? writeStorage,
  })  : _readStorage = readStorage ?? (() => readConfigValue(_sessionWebKey, _sessionFileName)),
        _writeStorage = writeStorage ?? ((v) => writeConfigValue(_sessionWebKey, _sessionFileName, v)) {
    final local = NodeProfile(
      id: 'local',
      name: 'Local Node',
      baseUrl: resolveDefaultBaseUrl(),
    );
    _nodes.add(local);
    _activeNode = local;
    _restoreSession();
    _client = HomeopsClient(
      baseUrl: _activeNode.baseUrl,
      token: _activeNode.token,
      onUnauthorized: _handleUnauthorized,
    );
  }

  static String resolveDefaultBaseUrl() {
    const envUrl = String.fromEnvironment('HOMEOPS_API_URL');
    if (envUrl.isNotEmpty) return envUrl;
    if (kIsWeb) {
      final origin = Uri.base.origin;
      if (origin.startsWith('http://') || origin.startsWith('https://')) {
        return origin;
      }
    }
    return 'http://127.0.0.1:8080';
  }

  final List<NodeProfile> _nodes = [];
  late NodeProfile _activeNode;
  late HomeopsClient _client;

  bool loading = false;
  String? error;
  PreflightReport? preflight;
  NodeStatus? status;
  HostMetrics? metrics;
  List<AppRecord> apps = const [];
  List<CatalogApp> catalog = const [];
  List<ProviderMeta> providers = const [];
  List<PairedDevice> devices = const [];
  List<WidgetPayload> widgets = const [];
  List<BackupTarget> backupTargets = const [];
  bool lowBandwidthMode = false;
  DeployEvent? latestEvent;
  final List<({DateTime at, DeployEvent event})> recentEvents = [];
  DateTime? lastRefreshedAt;

  final String? Function() _readStorage;
  final void Function(String) _writeStorage;

  WebSocketChannel? _eventsChannel;
  StreamSubscription<dynamic>? _eventsSub;
  Timer? _refreshTimer;
  Timer? _lowBandwidthTimer;
  DateTime? _lastTokenRefreshAt;

  void _restoreSession() {
    final raw = _readStorage();
    if (raw == null || raw.isEmpty) return;
    try {
      final decoded = jsonDecode(raw);
      if (decoded is! Map) return;
      if (decoded['lowBandwidthMode'] is bool) {
        lowBandwidthMode = decoded['lowBandwidthMode'] as bool;
      }
      final rawNodes = decoded['nodes'];
      if (rawNodes is List && rawNodes.isNotEmpty) {
        final restored = <NodeProfile>[];
        for (final item in rawNodes) {
          if (item is Map) {
            final p = NodeProfile.fromJson(Map<String, dynamic>.from(item));
            if (p.baseUrl.isNotEmpty) restored.add(p);
          }
        }
        if (restored.isNotEmpty) {
          _nodes
            ..clear()
            ..addAll(restored);
          final activeId = decoded['activeNodeId']?.toString() ?? '';
          _activeNode = _nodes.where((n) => n.id == activeId).firstOrNull ?? _nodes.first;
        }
      }
    } catch (_) {}
  }

  void _persistSession() {
    try {
      final payload = jsonEncode({
        'activeNodeId': _activeNode.id,
        'lowBandwidthMode': lowBandwidthMode,
        'nodes': _nodes.map((n) => n.toJson()).toList(),
      });
      _writeStorage(payload);
    } catch (_) {}
  }

  void _handleUnauthorized() {
    if (_client.token.isEmpty && _activeNode.token.isEmpty) return;
    _client.token = '';
    _activeNode.token = '';
    _lastTokenRefreshAt = null;
    _stopRefreshTimer();
    _closeEvents();
    error = 'Session expired or node locked — please unlock again.';
    _persistSession();
    notifyListeners();
  }

  void _startRefreshTimer() {
    _refreshTimer ??= Timer.periodic(const Duration(hours: 6), (_) {
      unawaited(_refreshSessionTokenIfNeeded(force: true));
    });
  }

  void _stopRefreshTimer() {
    _refreshTimer?.cancel();
    _refreshTimer = null;
  }

  Future<void> _refreshSessionTokenIfNeeded({bool force = false}) async {
    if (!isAuthenticated) return;
    final last = _lastTokenRefreshAt;
    if (!force && last != null && DateTime.now().difference(last) < const Duration(hours: 6)) {
      return;
    }
    try {
      final next = await _client.refreshToken();
      if (next.isNotEmpty) {
        _activeNode.token = next;
        _lastTokenRefreshAt = DateTime.now();
        _persistSession();
      }
    } catch (_) {}
  }

  List<NodeProfile> get nodes => List.unmodifiable(_nodes);
  NodeProfile get activeNode => _activeNode;
  HomeopsClient get client => _client;
  bool get isAuthenticated => _client.token.isNotEmpty;
  String get osPathSep => (status?.os == 'windows' || preflight?.os == 'windows') ? r'\' : '/';

  int get issueCount =>
      (error != null && error!.isNotEmpty ? 1 : 0) +
      apps.where((a) => a.lastError.isNotEmpty || a.status == 'error' || a.status == 'failed').length +
      ((preflight != null && !preflight!.runtimeReady) ? 1 : 0);

  List<ProviderMeta> enabledProvidersIn(String category) =>
      providers.where((p) => p.category == category && p.enabled).toList();

  String domainForDnsProvider(String id) {
    for (final p in providers) {
      if (p.category == 'dns' && p.id == id && p.enabled) {
        final bd = p.configuredSettings['baseDomain']?.toString() ?? '';
        if (bd.isNotEmpty) return bd;
      }
    }
    return '';
  }

  String get activeBaseDomain {
    final defDns = status?.routing.dnsProviderId ?? '';
    if (defDns.isNotEmpty) {
      final bd = domainForDnsProvider(defDns);
      if (bd.isNotEmpty) return bd;
    }
    for (final p in providers) {
      if (p.category == 'dns' && p.enabled) {
        final bd = p.configuredSettings['baseDomain']?.toString() ?? '';
        if (bd.isNotEmpty) return bd;
      }
    }
    return '';
  }

  Future<void> saveRoutingDefaults(RoutingDefaults defaults) async {
    final saved = await _client.updateRoutingDefaults(defaults);
    if (status != null) {
      status = NodeStatus(
        initialized: status!.initialized,
        nodeName: status!.nodeName,
        os: status!.os,
        arch: status!.arch,
        dataRoot: status!.dataRoot,
        configDir: status!.configDir,
        stateDir: status!.stateDir,
        routing: saved,
      );
      notifyListeners();
    }
  }

  Duration get pollingInterval =>
      lowBandwidthMode ? const Duration(seconds: 30) : const Duration(seconds: 5);

  int get recommendedLogTail => lowBandwidthMode ? 50 : 200;

  void setLowBandwidthMode(bool enabled) {
    if (lowBandwidthMode == enabled) return;
    lowBandwidthMode = enabled;
    _persistSession();
    if (enabled) {
      _closeEvents();
      _startLowBandwidthPoller();
    } else {
      _stopLowBandwidthPoller();
      if (isAuthenticated) _connectEvents();
    }
    notifyListeners();
  }

  void _startLowBandwidthPoller() {
    _lowBandwidthTimer?.cancel();
    if (!lowBandwidthMode || !isAuthenticated) return;
    _lowBandwidthTimer = Timer.periodic(pollingInterval, (_) {
      if (!loading) unawaited(refreshAll());
    });
  }

  void _stopLowBandwidthPoller() {
    _lowBandwidthTimer?.cancel();
    _lowBandwidthTimer = null;
  }

  HomeopsClient clientForNode(NodeProfile node) {
    if (node.id == _activeNode.id) return _client;
    return HomeopsClient(baseUrl: node.baseUrl, token: node.token);
  }

  Future<void> pairAndAddNode(
    String name,
    String baseUrl,
    String pairingToken, {
    String? platform,
  }) async {
    final tempClient = HomeopsClient(baseUrl: baseUrl);
    final tok = await tempClient.pairWithToken(
      pairingToken,
      name,
      platform: platform ?? defaultTargetPlatform.name,
    );
    addAndSelectNode(name, baseUrl, token: tok);
  }

  Future<void> pairFromPayload(
    String rawPayload, {
    String? fallbackName,
    String? fallbackUrl,
    String? deviceName,
  }) async {
    final parsed = PairingPayload.parse(rawPayload);
    if (parsed == null) {
      throw const FormatException('Invalid pairing QR payload or token');
    }
    final url = parsed.hasUrl ? parsed.url : (fallbackUrl ?? '').trim();
    if (url.isEmpty) {
      throw const FormatException('Node URL is missing from pairing payload');
    }
    final nodeName = parsed.nodeName.isNotEmpty
        ? parsed.nodeName
        : ((fallbackName ?? '').trim().isNotEmpty ? fallbackName!.trim() : 'Remote Node');
    final devName = (deviceName ?? '').trim().isNotEmpty
        ? deviceName!.trim()
        : (kIsWeb ? 'Web Controller' : 'HomeOps ${defaultTargetPlatform.name}');
    final tempClient = HomeopsClient(baseUrl: url);
    final tok = await tempClient.pairWithToken(
      parsed.token,
      devName,
      platform: kIsWeb ? 'web' : defaultTargetPlatform.name,
    );
    addAndSelectNode(nodeName, url, token: tok);
  }

  void addAndSelectNode(String name, String baseUrl, {String token = ''}) {
    final profile = NodeProfile(
      id: DateTime.now().millisecondsSinceEpoch.toString(),
      name: name,
      baseUrl: baseUrl,
      token: token,
    );
    _nodes.add(profile);
    selectNode(profile);
    _persistSession();
  }

  void removeNode(NodeProfile node) {
    if (_nodes.length <= 1) return;
    _nodes.remove(node);
    if (_activeNode == node) {
      selectNode(_nodes.first);
    } else {
      notifyListeners();
    }
    _persistSession();
  }

  void dismissLatestEvent() {
    latestEvent = null;
    notifyListeners();
  }

  void clearEvents() {
    recentEvents.clear();
    latestEvent = null;
    notifyListeners();
  }

  void selectNode(NodeProfile node) {
    _activeNode = node;
    _client = HomeopsClient(
      baseUrl: node.baseUrl,
      token: node.token,
      onUnauthorized: _handleUnauthorized,
    );
    _lastTokenRefreshAt = null;
    _closeEvents();
    _persistSession();
    unawaited(refreshAll());
  }

  Future<void> refreshAll() async {
    loading = true;
    error = null;
    notifyListeners();
    try {
      preflight = await _client.getPreflight();
      try {
        status = await _client.getNodeStatus();
      } on ApiException catch (e) {
        if (e.statusCode == 401) {
          status = NodeStatus(
            initialized: true,
            nodeName: _activeNode.name,
            os: preflight?.os ?? '',
            arch: preflight?.arch ?? '',
            dataRoot: '',
            configDir: '',
            stateDir: '',
          );
        } else {
          rethrow;
        }
      }

      if (status != null && !status!.initialized) {
        providers = await _client.listProviders();
      } else if (isAuthenticated) {
        await _refreshSessionTokenIfNeeded();
        if (!isAuthenticated) {
          return;
        }
        if (status != null) {
          _activeNode.os = status!.os;
          _activeNode.arch = status!.arch;
        }
        final results = await Future.wait([
          _client.getHostMetrics(),
          _client.listApps(),
          _client.listCatalog(),
          _client.listProviders(),
        ]);
        metrics = results[0] as HostMetrics;
        apps = results[1] as List<AppRecord>;
        catalog = results[2] as List<CatalogApp>;
        providers = results[3] as List<ProviderMeta>;
        await Future.wait([
          refreshWidgets(),
          refreshDevices(),
          refreshBackupTargets(),
        ]);
        if (lowBandwidthMode) {
          _closeEvents();
          _startLowBandwidthPoller();
        } else {
          _stopLowBandwidthPoller();
          _connectEvents();
        }
        _startRefreshTimer();
      }
    } catch (e) {
      error = e.toString();
    } finally {
      lastRefreshedAt = DateTime.now();
      loading = false;
      notifyListeners();
    }
  }

  Future<void> signIn(String password) async {
    final tok = await _client.login(password);
    _activeNode.token = tok;
    _lastTokenRefreshAt = DateTime.now();
    _persistSession();
    await refreshAll();
  }

  Future<void> initializeNode(String name, String dataRoot, String passphrase) async {
    status = await _client.initNode(nodeName: name, dataRoot: dataRoot, passphrase: passphrase);
    await signIn(passphrase);
  }

  Future<void> refreshWidgets() async {
    if (!isAuthenticated) return;
    try {
      widgets = await _client.getWidgetsData();
    } catch (_) {}
  }

  Future<void> saveWidget(WidgetSpec spec) async {
    await _client.saveWidget(spec);
    await refreshWidgets();
    notifyListeners();
  }

  Future<void> deleteWidget(String id) async {
    await _client.deleteWidget(id);
    await refreshWidgets();
    notifyListeners();
  }

  Future<void> refreshDevices() async {
    if (!isAuthenticated) return;
    try {
      devices = await _client.listDevices();
    } catch (_) {}
  }

  Future<void> revokeDevice(String id) async {
    await _client.revokeDevice(id);
    devices = devices.where((d) => d.id != id).toList();
    notifyListeners();
  }

  Future<void> refreshBackupTargets() async {
    if (!isAuthenticated) return;
    try {
      backupTargets = await _client.listBackupTargets();
    } catch (_) {}
  }

  Future<void> deleteBackupTarget(String id) async {
    await _client.deleteBackupTarget(id);
    backupTargets = backupTargets.where((t) => t.id != id).toList();
    notifyListeners();
  }

  void signOut() {
    _client.token = '';
    _activeNode.token = '';
    _lastTokenRefreshAt = null;
    _stopRefreshTimer();
    _stopLowBandwidthPoller();
    _closeEvents();
    _persistSession();
    notifyListeners();
  }

  void _connectEvents() {
    if (_eventsChannel != null || !isAuthenticated) return;
    _eventsChannel = _client.connectEvents();
    _eventsSub = _eventsChannel!.stream.listen(
      (raw) {
        try {
          final ev = DeployEvent.fromJson(jsonDecode(raw.toString()) as Map<String, dynamic>);
          latestEvent = ev;
          recentEvents.insert(0, (at: DateTime.now(), event: ev));
          if (recentEvents.length > 50) {
            recentEvents.removeLast();
          }
          notifyListeners();
          if (ev.step == 'running' ||
              ev.step == 'deleted' ||
              ev.step == 'updated' ||
              ev.status == 'failed' ||
              ev.status == 'error') {
            unawaited(refreshAll());
          }
        } catch (_) {}
      },
      onDone: _closeEvents,
      onError: (_) => _closeEvents(),
    );
  }

  void _closeEvents() {
    _eventsSub?.cancel();
    _eventsSub = null;
    _eventsChannel?.sink.close();
    _eventsChannel = null;
  }

  @override
  void dispose() {
    _stopRefreshTimer();
    _stopLowBandwidthPoller();
    _closeEvents();
    super.dispose();
  }
}
