Map<String, dynamic> _asMap(dynamic value) =>
    value is Map ? Map<String, dynamic>.from(value) : const {};

class PreflightCheck {
  const PreflightCheck({
    required this.name,
    required this.status,
    required this.detail,
    this.remediation = '',
  });

  final String name;
  final String status;
  final String detail;
  final String remediation;

  factory PreflightCheck.fromJson(Map<String, dynamic> json) => PreflightCheck(
        name: json['name'] as String? ?? '',
        status: json['status'] as String? ?? 'warn',
        detail: json['detail'] as String? ?? '',
        remediation: json['remediation'] as String? ?? '',
      );
}

class PreflightReport {
  const PreflightReport({
    required this.os,
    required this.arch,
    required this.inContainer,
    required this.runtimeReady,
    required this.checks,
    this.gpuVendors = const [],
  });

  final String os;
  final String arch;
  final bool inContainer;
  final bool runtimeReady;
  final List<PreflightCheck> checks;
  final List<String> gpuVendors;

  factory PreflightReport.fromJson(Map<String, dynamic> json) {
    final rawChecks = (json['checks'] as List<dynamic>? ?? const []);
    return PreflightReport(
      os: json['os'] as String? ?? '',
      arch: json['arch'] as String? ?? '',
      inContainer: json['inContainer'] as bool? ?? false,
      runtimeReady: json['runtimeReady'] as bool? ?? false,
      gpuVendors: (json['gpuVendors'] as List<dynamic>? ?? const [])
          .map((e) => e.toString())
          .toList(),
      checks: rawChecks
          .map((e) => PreflightCheck.fromJson(_asMap(e)))
          .toList(),
    );
  }
}

class RoutingDefaults {
  const RoutingDefaults({
    this.defaultAccessMode = 'lan_only',
    this.remoteAccessId = '',
    this.dnsProviderId = '',
    this.ingressId = '',
    this.privateCertId = '',
    this.publicCertId = '',
    this.defaultBaseDomain = '',
    this.defaultRouteStyle = '',
    this.publicIp = '',
  });

  final String defaultAccessMode;
  final String remoteAccessId;
  final String dnsProviderId;
  final String ingressId;
  final String privateCertId;
  final String publicCertId;
  final String defaultBaseDomain;
  final String defaultRouteStyle;
  final String publicIp;

  factory RoutingDefaults.fromJson(Map<String, dynamic> json) => RoutingDefaults(
        defaultAccessMode: json['defaultAccessMode'] as String? ?? 'lan_only',
        remoteAccessId: json['remoteAccessId'] as String? ?? '',
        dnsProviderId: json['dnsProviderId'] as String? ?? '',
        ingressId: json['ingressId'] as String? ?? '',
        privateCertId: json['privateCertId'] as String? ?? '',
        publicCertId: json['publicCertId'] as String? ?? '',
        defaultBaseDomain: json['defaultBaseDomain'] as String? ?? '',
        defaultRouteStyle: json['defaultRouteStyle'] as String? ?? '',
        publicIp: json['publicIp'] as String? ?? '',
      );

  Map<String, dynamic> toJson() => {
        'defaultAccessMode': defaultAccessMode,
        'remoteAccessId': remoteAccessId,
        'dnsProviderId': dnsProviderId,
        'ingressId': ingressId,
        'privateCertId': privateCertId,
        'publicCertId': publicCertId,
        'defaultBaseDomain': defaultBaseDomain,
        'defaultRouteStyle': defaultRouteStyle,
        'publicIp': publicIp,
      };
}

class NodeStatus {
  const NodeStatus({
    required this.initialized,
    required this.nodeName,
    required this.os,
    required this.arch,
    required this.dataRoot,
    required this.configDir,
    required this.stateDir,
    this.routing = const RoutingDefaults(),
  });

  final bool initialized;
  final String nodeName;
  final String os;
  final String arch;
  final String dataRoot;
  final String configDir;
  final String stateDir;
  final RoutingDefaults routing;

  factory NodeStatus.fromJson(Map<String, dynamic> json) => NodeStatus(
        initialized: json['initialized'] as bool? ?? false,
        nodeName: json['nodeName'] as String? ?? '',
        os: json['os'] as String? ?? '',
        arch: json['arch'] as String? ?? '',
        dataRoot: json['dataRoot'] as String? ?? '',
        configDir: json['configDir'] as String? ?? '',
        stateDir: json['stateDir'] as String? ?? '',
        routing: json['routing'] is Map
            ? RoutingDefaults.fromJson(_asMap(json['routing']))
            : const RoutingDefaults(),
      );
}

class HostMetrics {
  const HostMetrics({
    required this.uptimeSec,
    required this.goroutines,
    required this.memAllocMB,
    required this.totalApps,
    required this.runningApps,
  });

  final int uptimeSec;
  final int goroutines;
  final double memAllocMB;
  final int totalApps;
  final int runningApps;

  factory HostMetrics.fromJson(Map<String, dynamic> json) => HostMetrics(
        uptimeSec: (json['uptimeSec'] as num?)?.toInt() ?? 0,
        goroutines: (json['goroutines'] as num?)?.toInt() ?? 0,
        memAllocMB: (json['memAllocMB'] as num?)?.toDouble() ?? 0.0,
        totalApps: (json['totalApps'] as num?)?.toInt() ?? 0,
        runningApps: (json['runningApps'] as num?)?.toInt() ?? 0,
      );
}

class ProviderMeta {
  const ProviderMeta({
    required this.id,
    required this.category,
    required this.displayName,
    required this.version,
    required this.description,
    required this.capabilities,
    required this.configSchema,
    this.enabled = false,
    this.configuredSettings = const {},
    this.configuredSecrets = const [],
  });

  final String id;
  final String category;
  final String displayName;
  final String version;
  final String description;
  final List<String> capabilities;
  final Map<String, dynamic> configSchema;
  final bool enabled;
  final Map<String, dynamic> configuredSettings;
  final List<String> configuredSecrets;

  bool hasCapability(String capability) => capabilities.contains(capability);
  bool get supportsPublicTls => hasCapability('public_tls') || hasCapability('dns01');
  bool get supportsPrivateTls => hasCapability('lan_tls') || !hasCapability('dns01');

  factory ProviderMeta.fromJson(Map<String, dynamic> json) => ProviderMeta(
        id: json['id'] as String? ?? '',
        category: json['category'] as String? ?? '',
        displayName: json['displayName'] as String? ?? '',
        version: json['version'] as String? ?? '',
        description: json['description'] as String? ?? '',
        capabilities: (json['capabilities'] as List<dynamic>? ?? const [])
            .map((e) => e.toString())
            .toList(),
        configSchema: _asMap(json['configSchema']),
        enabled: json['enabled'] as bool? ?? false,
        configuredSettings: _asMap(json['configuredSettings']),
        configuredSecrets:
            (json['configuredSecrets'] as List<dynamic>? ?? const [])
                .map((e) => e.toString())
                .toList(),
      );
}

class AppRequirements {
  const AppRequirements({
    this.minRamMb = 0,
    this.gpu = 'none',
    this.gpuVendors = const [],
  });

  final int minRamMb;
  final String gpu;
  final List<String> gpuVendors;

  bool get supportsGpu => gpu == 'optional' || gpu == 'required';

  factory AppRequirements.fromJson(Map<String, dynamic> json) => AppRequirements(
        minRamMb: (json['minRamMb'] as num?)?.toInt() ?? 0,
        gpu: json['gpu'] as String? ?? 'none',
        gpuVendors: (json['gpuVendors'] as List<dynamic>? ?? const [])
            .map((e) => e.toString())
            .toList(),
      );
}

class CatalogApp {
  const CatalogApp({
    required this.id,
    required this.name,
    required this.version,
    required this.tagline,
    required this.category,
    required this.architectures,
    required this.compatible,
    this.defaultPort = 0,
    this.defaultSubdomain = '',
    this.supportsPathRouting = true,
    this.requirements,
    this.configSchema = const {},
  });

  final String id;
  final String name;
  final String version;
  final String tagline;
  final String category;
  final List<String> architectures;
  final bool compatible;
  final int defaultPort;
  final String defaultSubdomain;
  final bool supportsPathRouting;
  final AppRequirements? requirements;
  final Map<String, dynamic> configSchema;

  factory CatalogApp.fromJson(Map<String, dynamic> json) => CatalogApp(
        id: json['id'] as String? ?? '',
        name: json['name'] as String? ?? '',
        version: json['version'] as String? ?? '',
        tagline: json['tagline'] as String? ?? '',
        category: json['category'] as String? ?? '',
        architectures: (json['architectures'] as List<dynamic>? ?? const [])
            .map((e) => e.toString())
            .toList(),
        compatible: json['compatible'] as bool? ?? true,
        defaultPort: (json['defaultPort'] as num?)?.toInt() ?? 0,
        defaultSubdomain: json['defaultSubdomain'] as String? ?? '',
        supportsPathRouting: json['supportsPathRouting'] as bool? ?? true,
        requirements: json['requirements'] is Map
            ? AppRequirements.fromJson(_asMap(json['requirements']))
            : null,
        configSchema: _asMap(json['configSchema']),
      );
}

class AppRecord {
  const AppRecord({
    required this.id,
    required this.name,
    required this.version,
    required this.accessMode,
    required this.subdomain,
    required this.url,
    required this.status,
    required this.lastError,
    this.sourceType = '',
    this.catalogId = '',
    this.pathPrefix = '',
    this.baseDomain = '',
    this.dnsProviderId = '',
    this.certProviderId = '',
    this.ingressProviderId = '',
    this.hostPort = 0,
    this.composeYml = '',
    this.previousCompose = '',
    this.customCompose = false,
    this.supportsPathRouting = true,
    this.env = const {},
  });

  final String id;
  final String name;
  final String version;
  final String accessMode;
  final String subdomain;
  final String url;
  final String status;
  final String lastError;
  final String sourceType;
  final String catalogId;
  final String pathPrefix;
  final String baseDomain;
  final String dnsProviderId;
  final String certProviderId;
  final String ingressProviderId;
  final int hostPort;
  final String composeYml;
  final String previousCompose;
  final bool customCompose;
  final bool supportsPathRouting;
  final Map<String, String> env;

  bool get isHostPort => sourceType == 'host_port';

  factory AppRecord.fromJson(Map<String, dynamic> json) {
    final rawEnv = _asMap(json['env']);
    return AppRecord(
      id: json['id'] as String? ?? '',
      name: json['name'] as String? ?? '',
      version: json['version'] as String? ?? '',
      accessMode: json['accessMode'] as String? ?? 'lan_only',
      subdomain: json['subdomain'] as String? ?? '',
      url: json['url'] as String? ?? '',
      status: json['status'] as String? ?? 'unknown',
      lastError: json['lastError'] as String? ?? '',
      sourceType: json['sourceType'] as String? ?? '',
      catalogId: json['catalogId'] as String? ?? '',
      pathPrefix: json['pathPrefix'] as String? ?? '',
      baseDomain: json['baseDomain'] as String? ?? '',
      dnsProviderId: json['dnsProviderId'] as String? ?? '',
      certProviderId: json['certProviderId'] as String? ?? '',
      ingressProviderId: json['ingressProviderId'] as String? ?? '',
      hostPort: (json['hostPort'] as num?)?.toInt() ?? 0,
      composeYml: json['composeYml'] as String? ?? '',
      previousCompose: json['previousCompose'] as String? ?? '',
      customCompose: json['customCompose'] as bool? ?? false,
      supportsPathRouting: json['supportsPathRouting'] as bool? ?? true,
      env: rawEnv.map((k, v) => MapEntry(k, v.toString())),
    );
  }
}

class ContainerInfo {
  const ContainerInfo({
    required this.name,
    required this.image,
    required this.state,
    required this.health,
  });

  final String name;
  final String image;
  final String state;
  final String health;

  factory ContainerInfo.fromJson(Map<String, dynamic> json) => ContainerInfo(
        name: json['Name'] as String? ?? json['name'] as String? ?? '',
        image: json['Image'] as String? ?? json['image'] as String? ?? '',
        state: json['State'] as String? ?? json['state'] as String? ?? '',
        health: json['Health'] as String? ?? json['health'] as String? ?? '',
      );
}

class AppDetail {
  const AppDetail({
    required this.record,
    required this.containers,
    required this.cpuPercent,
    required this.memoryMB,
  });

  final AppRecord record;
  final List<ContainerInfo> containers;
  final double cpuPercent;
  final double memoryMB;

  factory AppDetail.fromJson(Map<String, dynamic> json) {
    final live = _asMap(json['live']);
    final stats = _asMap(json['stats']);
    final rawContainers = (live['Containers'] as List<dynamic>? ??
        live['containers'] as List<dynamic>? ??
        const []);
    return AppDetail(
      record: AppRecord.fromJson(_asMap(json['record'])),
      containers: rawContainers
          .map((e) => ContainerInfo.fromJson(_asMap(e)))
          .toList(),
      cpuPercent: (stats['CPUPercent'] as num?)?.toDouble() ??
          (stats['cpuPercent'] as num?)?.toDouble() ??
          0.0,
      memoryMB: (stats['MemoryMB'] as num?)?.toDouble() ??
          (stats['memoryMB'] as num?)?.toDouble() ??
          0.0,
    );
  }
}

class DeployEvent {
  const DeployEvent({
    required this.type,
    required this.appId,
    required this.step,
    required this.status,
    required this.message,
  });

  final String type;
  final String appId;
  final String step;
  final String status;
  final String message;

  factory DeployEvent.fromJson(Map<String, dynamic> json) => DeployEvent(
        type: json['type'] as String? ?? '',
        appId: json['appId'] as String? ?? '',
        step: json['step'] as String? ?? '',
        status: json['status'] as String? ?? '',
        message: json['message'] as String? ?? '',
      );
}

class PairingTicket {
  const PairingTicket({
    required this.pairingToken,
    required this.expiresInSec,
    this.nodeName = '',
    this.qrPayload = '',
    this.expiresAt,
  });

  final String pairingToken;
  final int expiresInSec;
  final String nodeName;
  final String qrPayload;
  final DateTime? expiresAt;

  factory PairingTicket.fromJson(Map<String, dynamic> json) => PairingTicket(
        pairingToken: json['pairingToken'] as String? ?? '',
        expiresInSec: (json['expiresInSec'] as num?)?.toInt() ?? 120,
        nodeName: json['nodeName'] as String? ?? '',
        qrPayload: json['qrPayload'] as String? ?? '',
        expiresAt: json['expiresAt'] != null ? DateTime.tryParse(json['expiresAt'].toString()) : null,
      );
}

class PairedDevice {
  const PairedDevice({
    required this.id,
    required this.name,
    required this.scope,
    this.platform = '',
    this.createdAt,
    this.lastSeenAt,
  });

  final String id;
  final String name;
  final String scope;
  final String platform;
  final DateTime? createdAt;
  final DateTime? lastSeenAt;

  factory PairedDevice.fromJson(Map<String, dynamic> json) => PairedDevice(
        id: json['id'] as String? ?? '',
        name: json['name'] as String? ?? '',
        scope: json['scope'] as String? ?? 'operator',
        platform: json['platform'] as String? ?? '',
        createdAt: json['createdAt'] != null ? DateTime.tryParse(json['createdAt'].toString()) : null,
        lastSeenAt: json['lastSeenAt'] != null ? DateTime.tryParse(json['lastSeenAt'].toString()) : null,
      );
}

class WidgetSourceSpec {
  const WidgetSourceSpec({
    required this.kind,
    this.url = '',
    this.authSecretRef = '',
    this.query = '',
    this.appId = '',
  });

  final String kind;
  final String url;
  final String authSecretRef;
  final String query;
  final String appId;

  factory WidgetSourceSpec.fromJson(Map<String, dynamic> json) => WidgetSourceSpec(
        kind: json['kind'] as String? ?? 'system_metric',
        url: json['url'] as String? ?? '',
        authSecretRef: json['authSecretRef'] as String? ?? '',
        query: json['query'] as String? ?? '',
        appId: json['appId'] as String? ?? '',
      );

  Map<String, dynamic> toJson() => {
        'kind': kind,
        if (url.isNotEmpty) 'url': url,
        if (authSecretRef.isNotEmpty) 'authSecretRef': authSecretRef,
        if (query.isNotEmpty) 'query': query,
        if (appId.isNotEmpty) 'appId': appId,
      };
}

class WidgetFieldSpec {
  const WidgetFieldSpec({
    required this.label,
    this.jsonPath = '',
    this.metric = '',
    this.format = 'number',
    this.unit = '',
  });

  final String label;
  final String jsonPath;
  final String metric;
  final String format;
  final String unit;

  factory WidgetFieldSpec.fromJson(Map<String, dynamic> json) => WidgetFieldSpec(
        label: json['label'] as String? ?? '',
        jsonPath: json['jsonPath'] as String? ?? '',
        metric: json['metric'] as String? ?? '',
        format: json['format'] as String? ?? 'number',
        unit: json['unit'] as String? ?? '',
      );

  Map<String, dynamic> toJson() => {
        'label': label,
        if (jsonPath.isNotEmpty) 'jsonPath': jsonPath,
        if (metric.isNotEmpty) 'metric': metric,
        if (format.isNotEmpty) 'format': format,
        if (unit.isNotEmpty) 'unit': unit,
      };
}

class WidgetSpec {
  const WidgetSpec({
    required this.id,
    required this.title,
    required this.type,
    this.span = '1x1',
    this.order = 0,
    this.enabled = true,
    this.builtin = false,
    this.refreshIntervalSec = 15,
    this.source = const WidgetSourceSpec(kind: 'system_metric'),
    this.fields = const [],
  });

  final String id;
  final String title;
  final String type;
  final String span;
  final int order;
  final bool enabled;
  final bool builtin;
  final int refreshIntervalSec;
  final WidgetSourceSpec source;
  final List<WidgetFieldSpec> fields;

  WidgetSpec copyWith({
    String? title,
    String? type,
    String? span,
    int? order,
    bool? enabled,
    WidgetSourceSpec? source,
    List<WidgetFieldSpec>? fields,
  }) =>
      WidgetSpec(
        id: id,
        title: title ?? this.title,
        type: type ?? this.type,
        span: span ?? this.span,
        order: order ?? this.order,
        enabled: enabled ?? this.enabled,
        builtin: builtin,
        refreshIntervalSec: refreshIntervalSec,
        source: source ?? this.source,
        fields: fields ?? this.fields,
      );

  factory WidgetSpec.fromJson(Map<String, dynamic> json) => WidgetSpec(
        id: json['id'] as String? ?? '',
        title: json['title'] as String? ?? '',
        type: json['type'] as String? ?? 'stat_card',
        span: json['span'] as String? ?? '1x1',
        order: (json['order'] as num?)?.toInt() ?? 0,
        enabled: json['enabled'] as bool? ?? true,
        builtin: json['builtin'] as bool? ?? false,
        refreshIntervalSec: (json['refreshIntervalSec'] as num?)?.toInt() ?? 15,
        source: json['source'] is Map
            ? WidgetSourceSpec.fromJson(_asMap(json['source']))
            : const WidgetSourceSpec(kind: 'system_metric'),
        fields: (json['fields'] as List<dynamic>? ?? const [])
            .map((e) => WidgetFieldSpec.fromJson(_asMap(e)))
            .toList(),
      );

  Map<String, dynamic> toJson() => {
        'id': id,
        'title': title,
        'type': type,
        'span': span,
        'order': order,
        'enabled': enabled,
        'refreshIntervalSec': refreshIntervalSec,
        'source': source.toJson(),
        if (fields.isNotEmpty) 'fields': fields.map((f) => f.toJson()).toList(),
      };
}

class WidgetFieldValue {
  const WidgetFieldValue({
    required this.label,
    required this.value,
    this.ratio = 0.0,
    this.unit = '',
    this.format = '',
  });

  final String label;
  final String value;
  final double ratio;
  final String unit;
  final String format;

  factory WidgetFieldValue.fromJson(Map<String, dynamic> json) => WidgetFieldValue(
        label: json['label'] as String? ?? '',
        value: json['value']?.toString() ?? '',
        ratio: (json['ratio'] as num?)?.toDouble() ?? 0.0,
        unit: json['unit'] as String? ?? '',
        format: json['format'] as String? ?? '',
      );
}

class WidgetPayload {
  const WidgetPayload({
    required this.id,
    required this.title,
    required this.type,
    required this.span,
    required this.order,
    required this.enabled,
    required this.builtin,
    required this.status,
    this.error = '',
    this.source = const WidgetSourceSpec(kind: 'system_metric'),
    this.fields = const [],
    this.series = const [],
    this.items = const [],
  });

  final String id;
  final String title;
  final String type;
  final String span;
  final int order;
  final bool enabled;
  final bool builtin;
  final String status;
  final String error;
  final WidgetSourceSpec source;
  final List<WidgetFieldValue> fields;
  final List<double> series;
  final List<Map<String, dynamic>> items;

  WidgetSpec toSpec() => WidgetSpec(
        id: id,
        title: title,
        type: type,
        span: span,
        order: order,
        enabled: enabled,
        builtin: builtin,
        source: source,
      );

  factory WidgetPayload.fromJson(Map<String, dynamic> json) => WidgetPayload(
        id: json['id'] as String? ?? '',
        title: json['title'] as String? ?? '',
        type: json['type'] as String? ?? 'stat_card',
        span: json['span'] as String? ?? '1x1',
        order: (json['order'] as num?)?.toInt() ?? 0,
        enabled: json['enabled'] as bool? ?? true,
        builtin: json['builtin'] as bool? ?? false,
        status: json['status'] as String? ?? 'ok',
        error: json['error'] as String? ?? '',
        source: json['source'] is Map
            ? WidgetSourceSpec.fromJson(_asMap(json['source']))
            : const WidgetSourceSpec(kind: 'system_metric'),
        fields: (json['fields'] as List<dynamic>? ?? const [])
            .map((e) => WidgetFieldValue.fromJson(_asMap(e)))
            .toList(),
        series: (json['series'] as List<dynamic>? ?? const [])
            .map((e) => (e as num?)?.toDouble() ?? 0.0)
            .toList(),
        items: (json['items'] as List<dynamic>? ?? const [])
            .map((e) => _asMap(e))
            .toList(),
      );
}

class BackupTarget {
  const BackupTarget({
    required this.id,
    required this.name,
    required this.providerId,
    required this.kind,
    this.repository = '',
    this.path = '',
    this.bucket = '',
    this.endpoint = '',
    this.host = '',
    this.user = '',
    this.intervalHours = 0,
    this.enabled = true,
    this.lastStatus = '',
    this.lastError = '',
    this.lastRunAt,
  });

  final String id;
  final String name;
  final String providerId;
  final String kind;
  final String repository;
  final String path;
  final String bucket;
  final String endpoint;
  final String host;
  final String user;
  final int intervalHours;
  final bool enabled;
  final String lastStatus;
  final String lastError;
  final DateTime? lastRunAt;

  factory BackupTarget.fromJson(Map<String, dynamic> json) => BackupTarget(
        id: json['id'] as String? ?? '',
        name: json['name'] as String? ?? '',
        providerId: json['providerId'] as String? ?? 'restic',
        kind: json['kind'] as String? ?? 'local-disk',
        repository: json['repository'] as String? ?? '',
        path: json['path'] as String? ?? '',
        bucket: json['bucket'] as String? ?? '',
        endpoint: json['endpoint'] as String? ?? '',
        host: json['host'] as String? ?? '',
        user: json['user'] as String? ?? '',
        intervalHours: (json['intervalHours'] as num?)?.toInt() ?? 0,
        enabled: json['enabled'] as bool? ?? true,
        lastStatus: json['lastStatus'] as String? ?? '',
        lastError: json['lastError'] as String? ?? '',
        lastRunAt: json['lastRunAt'] != null ? DateTime.tryParse(json['lastRunAt'].toString()) : null,
      );
}

class BackupSnapshot {
  const BackupSnapshot({
    required this.id,
    required this.appId,
    required this.targetId,
    this.sizeBytes = 0,
    this.createdAt,
  });

  final String id;
  final String appId;
  final String targetId;
  final int sizeBytes;
  final DateTime? createdAt;

  factory BackupSnapshot.fromJson(Map<String, dynamic> json) => BackupSnapshot(
        id: json['id'] as String? ?? '',
        appId: json['appId'] as String? ?? '',
        targetId: json['targetId'] as String? ?? '',
        sizeBytes: (json['sizeBytes'] as num?)?.toInt() ?? 0,
        createdAt: json['createdAt'] != null ? DateTime.tryParse(json['createdAt'].toString()) : null,
      );
}

class AIToolInspection {
  const AIToolInspection({required this.tool, this.target = '', required this.summary});
  final String tool;
  final String target;
  final String summary;

  factory AIToolInspection.fromJson(Map<String, dynamic> json) => AIToolInspection(
        tool: json['tool'] as String? ?? '',
        target: json['target'] as String? ?? '',
        summary: json['summary'] as String? ?? '',
      );
}

class AIProposedAction {
  const AIProposedAction({
    required this.id,
    required this.appId,
    required this.action,
    required this.reason,
    required this.confirmLabel,
  });

  final String id;
  final String appId;
  final String action;
  final String reason;
  final String confirmLabel;

  factory AIProposedAction.fromJson(Map<String, dynamic> json) => AIProposedAction(
        id: json['id'] as String? ?? '',
        appId: json['appId'] as String? ?? '',
        action: json['action'] as String? ?? '',
        reason: json['reason'] as String? ?? '',
        confirmLabel: json['confirmLabel'] as String? ?? 'Confirm',
      );
}

class AISkill {
  const AISkill({
    required this.id,
    required this.name,
    required this.category,
    required this.description,
  });

  final String id;
  final String name;
  final String category;
  final String description;

  factory AISkill.fromJson(Map<String, dynamic> json) => AISkill(
        id: json['id'] as String? ?? '',
        name: json['name'] as String? ?? '',
        category: json['category'] as String? ?? '',
        description: json['description'] as String? ?? '',
      );
}

class AIChatResponse {
  const AIChatResponse({
    required this.reply,
    required this.providerId,
    this.skillsUsed = const [],
    this.inspections = const [],
    this.proposedActions = const [],
  });

  final String reply;
  final String providerId;
  final List<String> skillsUsed;
  final List<AIToolInspection> inspections;
  final List<AIProposedAction> proposedActions;

  factory AIChatResponse.fromJson(Map<String, dynamic> json) => AIChatResponse(
        reply: json['reply'] as String? ?? '',
        providerId: json['providerId'] as String? ?? 'local_inspector',
        skillsUsed: (json['skillsUsed'] as List<dynamic>? ?? const [])
            .map((e) => e.toString())
            .toList(),
        inspections: (json['inspections'] as List<dynamic>? ?? const [])
            .map((e) => AIToolInspection.fromJson(_asMap(e)))
            .toList(),
        proposedActions: (json['proposedActions'] as List<dynamic>? ?? const [])
            .map((e) => AIProposedAction.fromJson(_asMap(e)))
            .toList(),
      );
}

class ExternalCatalogSource {
  const ExternalCatalogSource({
    required this.id,
    required this.name,
    required this.url,
    this.branch = 'main',
    this.enabled = true,
    this.appCount = 0,
    this.lastError = '',
  });

  final String id;
  final String name;
  final String url;
  final String branch;
  final bool enabled;
  final int appCount;
  final String lastError;

  factory ExternalCatalogSource.fromJson(Map<String, dynamic> json) => ExternalCatalogSource(
        id: json['id'] as String? ?? '',
        name: json['name'] as String? ?? '',
        url: json['url'] as String? ?? '',
        branch: json['branch'] as String? ?? 'main',
        enabled: json['enabled'] as bool? ?? true,
        appCount: (json['appCount'] as num?)?.toInt() ?? 0,
        lastError: json['lastError'] as String? ?? '',
      );
}

class ExternalPlugin {
  const ExternalPlugin({
    required this.id,
    required this.name,
    required this.kind,
    this.url = '',
    this.command = '',
    this.events = const [],
    this.enabled = true,
    this.lastStatus = '',
    this.lastError = '',
  });

  final String id;
  final String name;
  final String kind;
  final String url;
  final String command;
  final List<String> events;
  final bool enabled;
  final String lastStatus;
  final String lastError;

  factory ExternalPlugin.fromJson(Map<String, dynamic> json) => ExternalPlugin(
        id: json['id'] as String? ?? '',
        name: json['name'] as String? ?? '',
        kind: json['kind'] as String? ?? 'webhook',
        url: json['url'] as String? ?? '',
        command: json['command'] as String? ?? '',
        events: (json['events'] as List<dynamic>? ?? const []).map((e) => e.toString()).toList(),
        enabled: json['enabled'] as bool? ?? true,
        lastStatus: json['lastStatus'] as String? ?? '',
        lastError: json['lastError'] as String? ?? '',
      );
}

class SystemLogEntry {
  const SystemLogEntry({
    required this.id,
    required this.kind,
    required this.level,
    required this.source,
    this.action = '',
    this.appId = '',
    this.actor = '',
    required this.message,
    this.detail = '',
    this.createdAt,
  });

  final String id;
  final String kind;
  final String level;
  final String source;
  final String action;
  final String appId;
  final String actor;
  final String message;
  final String detail;
  final DateTime? createdAt;

  factory SystemLogEntry.fromJson(Map<String, dynamic> json) => SystemLogEntry(
        id: json['id'] as String? ?? '',
        kind: json['kind'] as String? ?? 'system',
        level: json['level'] as String? ?? 'info',
        source: json['source'] as String? ?? '',
        action: json['action'] as String? ?? '',
        appId: json['appId'] as String? ?? '',
        actor: json['actor'] as String? ?? '',
        message: json['message'] as String? ?? '',
        detail: json['detail'] as String? ?? '',
        createdAt: json['createdAt'] != null ? DateTime.tryParse(json['createdAt'].toString()) : null,
      );
}
