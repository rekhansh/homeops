import '../../core/models/models.dart';

/// Structured status, help text, and next-step guidance for non-Tailscale integrations.
class IntegrationStatusInfo {
  const IntegrationStatusInfo({
    required this.label,
    required this.statusKind,
    required this.message,
    this.nextSteps = const [],
    this.copyableCommand = '',
    this.copyableLabel = '',
  });

  final String label;
  final String statusKind;
  final String message;
  final List<String> nextSteps;
  final String copyableCommand;
  final String copyableLabel;

  static bool isConfigured(ProviderMeta p) =>
      p.configuredSettings.isNotEmpty || p.configuredSecrets.isNotEmpty;

  static IntegrationStatusInfo fromProvider({
    required ProviderMeta provider,
    required String healthState,
    required String healthMessage,
    required bool enabled,
    required bool checking,
    bool isSystemProvider = false,
    String hostOs = '',
    Map<String, dynamic>? health,
  }) {
    final base = _compute(
      provider: provider,
      healthState: healthState,
      healthMessage: healthMessage,
      enabled: enabled,
      checking: checking,
      isSystemProvider: isSystemProvider,
      hostOs: hostOs,
    );
    if (health == null || checking) return base;
    final apiSteps = (health['nextSteps'] as List<dynamic>?)
        ?.map((e) => e.toString())
        .where((e) => e.isNotEmpty)
        .toList();
    final apiCmd = health['copyableCommand']?.toString() ?? '';
    final apiLabel = health['copyableLabel']?.toString() ?? '';
    return IntegrationStatusInfo(
      label: base.label,
      statusKind: base.statusKind,
      message: base.message,
      nextSteps: (apiSteps != null && apiSteps.isNotEmpty)
          ? apiSteps
          : base.nextSteps,
      copyableCommand:
          apiCmd.isNotEmpty ? apiCmd : base.copyableCommand,
      copyableLabel:
          apiLabel.isNotEmpty ? apiLabel : base.copyableLabel,
    );
  }

  static IntegrationStatusInfo _compute({
    required ProviderMeta provider,
    required String healthState,
    required String healthMessage,
    required bool enabled,
    required bool checking,
    bool isSystemProvider = false,
    String hostOs = '',
  }) {
    if (checking) {
      return IntegrationStatusInfo(
        label: 'Checking',
        statusKind: 'info',
        message: 'Checking ${provider.displayName} status on the HomeOps host...',
      );
    }

    if (!enabled && !isSystemProvider) {
      return IntegrationStatusInfo(
        label: 'Disabled',
        statusKind: 'neutral',
        message:
            '${provider.displayName} is currently disabled. Enable it below and save to activate it.',
        nextSteps: const [
          'Toggle Enabled on in Settings below.',
          'Fill in any required credentials or options, then click Save.',
        ],
      );
    }

    final lowerMsg = healthMessage.toLowerCase();
    final configured = isConfigured(provider);
    final props =
        (provider.configSchema['properties'] as Map<String, dynamic>?) ??
            const {};
    final needsConfig = props.isNotEmpty && !configured && !isSystemProvider;

    if (healthState == 'healthy') {
      return IntegrationStatusInfo(
        label: _healthyLabel(provider.category),
        statusKind: 'healthy',
        message: healthMessage.isNotEmpty
            ? healthMessage
            : '${provider.displayName} is configured and healthy.',
        nextSteps: _healthyNextSteps(provider),
      );
    }

    if (lowerMsg.contains('not found') ||
        lowerMsg.contains('not installed') ||
        lowerMsg.contains('executable file not found')) {
      return IntegrationStatusInfo(
        label: 'Not installed',
        statusKind: 'warning',
        message: healthMessage.isNotEmpty
            ? healthMessage
            : '${provider.displayName} CLI or binary was not found on the HomeOps host.',
        nextSteps: [
          'Install ${provider.displayName} on the HomeOps host, or set a custom binary path in Advanced settings below.',
          'Click Check status after installing.',
        ],
        copyableCommand: _installCommandHint(provider.id, hostOs),
        copyableLabel: _osCommandLabel(hostOs, 'Install command'),
      );
    }

    if (lowerMsg.contains('connection refused') ||
        lowerMsg.contains('actively refused') ||
        lowerMsg.contains('unreachable') ||
        lowerMsg.contains('not running') ||
        lowerMsg.contains('stopped') ||
        lowerMsg.contains('daemon') ||
        lowerMsg.contains('cannot connect')) {
      return IntegrationStatusInfo(
        label: 'Service not running',
        statusKind: 'warning',
        message: healthMessage.isNotEmpty
            ? healthMessage
            : '${provider.displayName} service is not responding on the HomeOps host.',
        nextSteps: [
          'Start the ${provider.displayName} service on the HomeOps host.',
          'Verify the endpoint or socket path in Settings below, then click Check status.',
        ],
        copyableCommand: _startCommandHint(provider.id, hostOs),
        copyableLabel: _osCommandLabel(hostOs, 'Start command'),
      );
    }

    if (needsConfig ||
        lowerMsg.contains('missing') ||
        lowerMsg.contains('not configured') ||
        lowerMsg.contains('required') ||
        lowerMsg.contains('api key') ||
        lowerMsg.contains('token')) {
      return IntegrationStatusInfo(
        label: 'Not configured',
        statusKind: 'warning',
        message: healthMessage.isNotEmpty
            ? healthMessage
            : '${provider.displayName} needs credentials or configuration before it can be used.',
        nextSteps: _unconfiguredNextSteps(provider),
      );
    }

    if (lowerMsg.contains('unauthorized') ||
        lowerMsg.contains('401') ||
        lowerMsg.contains('403') ||
        lowerMsg.contains('invalid') ||
        lowerMsg.contains('auth')) {
      return IntegrationStatusInfo(
        label: 'Auth failed',
        statusKind: 'warning',
        message: healthMessage.isNotEmpty
            ? healthMessage
            : '${provider.displayName} rejected the saved credentials.',
        nextSteps: const [
          'Double-check your API key, token, or secret in Connection & Credentials below.',
          'Save your changes to re-verify automatically.',
        ],
      );
    }

    if (healthState.isEmpty) {
      return IntegrationStatusInfo(
        label: 'Needs check',
        statusKind: 'neutral',
        message:
            'Run a health check to verify ${provider.displayName} on the HomeOps host.',
        nextSteps: const [
          'Click Check status to inspect the current connection.',
        ],
      );
    }

    return IntegrationStatusInfo(
      label: healthState == 'unhealthy' ? 'Error' : 'Needs attention',
      statusKind: 'warning',
      message: healthMessage.isNotEmpty
          ? healthMessage
          : 'Check ${provider.displayName} settings and host status, then try again.',
      nextSteps: const [
        'Review the message above and verify settings below.',
        'Click Save or Check status to re-verify.',
      ],
    );
  }

  static String _healthyLabel(String category) {
    switch (category) {
      case 'remote_access':
        return 'Connected';
      case 'runtime':
      case 'ingress':
        return 'Running';
      default:
        return 'Ready';
    }
  }

  static List<String> _healthyNextSteps(ProviderMeta p) {
    switch (p.category) {
      case 'dns':
        return const [
          'Use Fetch Zones below if you need to switch your Base Domain.',
        ];
      case 'notifier':
        return const [
          'Use Send Test Alert to confirm notifications arrive on your device.',
        ];
      case 'ai':
        return [
          'Open the AI Diagnostics drawer and select ${p.displayName} to chat with it.',
        ];
      case 'cert':
        return const [
          'Copy the Root CA certificate to trust local HTTPS domains on your devices.',
        ];
      default:
        return const [];
    }
  }

  static List<String> _unconfiguredNextSteps(ProviderMeta p) {
    switch (p.category) {
      case 'dns':
        return const [
          'Enter your DNS API token in Connection & Credentials below (with DNS edit permissions).',
          'Click Save, then click Fetch Zones to pick your Base Domain.',
        ];
      case 'ai':
        if (p.id == 'ollama') {
          return const [
            'Ensure Ollama is running on the host (or enter its endpoint URL below).',
            'Enter the model name (e.g. llama3.2) and click Save.',
          ];
        }
        return [
          'Paste your ${p.displayName} API key in Connection & Credentials below.',
          'Choose a model in Options & Behavior, then click Save.',
        ];
      case 'notifier':
        return const [
          'Enter your webhook URL or notification topic below.',
          'Click Save, then click Send Test Alert to verify delivery.',
        ];
      case 'backup':
        return const [
          'Set your backup repository path/URL and encryption password below.',
          'Click Save to verify repository access.',
        ];
      case 'auth':
        return const [
          'Enter your OIDC Issuer URL, Client ID, and Client Secret below.',
          'Click Save to verify discovery metadata.',
        ];
      case 'remote_access':
        return const [
          'Configure the mesh settings or interface details below.',
          'Click Save, then click Connect.',
        ];
      default:
        return const [
          'Fill in the required fields in Settings below.',
          'Click Save to apply and verify.',
        ];
    }
  }

  static String _osCommandLabel(String hostOs, String action) {
    final os = hostOs.toLowerCase();
    if (os.contains('windows')) return 'Windows $action';
    if (os.contains('darwin') || os.contains('mac')) return 'macOS $action';
    if (os.contains('linux')) return 'Linux $action';
    return action;
  }

  static String _installCommandHint(String providerId, String hostOs) {
    final os = hostOs.toLowerCase();
    final isWin = os.contains('windows');
    final isMac = os.contains('darwin') || os.contains('mac');
    switch (providerId) {
      case 'caddy':
        if (isWin) return 'winget install CaddyServer.Caddy';
        if (isMac) return 'brew install caddy';
        return 'sudo apt install -y caddy';
      case 'cloudflared':
        if (isWin) return 'winget install Cloudflare.cloudflared';
        if (isMac) return 'brew install cloudflared';
        return 'sudo apt install -y cloudflared';
      case 'restic':
        if (isWin) return 'winget install restic.restic';
        if (isMac) return 'brew install restic';
        return 'sudo apt install -y restic';
      case 'wireguard':
        if (isWin) return 'winget install WireGuard.WireGuard';
        if (isMac) return 'brew install wireguard-tools';
        return 'sudo apt install -y wireguard-tools';
      case 'docker_compose':
        if (isWin) return 'winget install Docker.DockerDesktop';
        if (isMac) return 'brew install --cask docker';
        return 'curl -fsSL https://get.docker.com | sh';
      case 'ollama':
        if (isWin) return 'winget install Ollama.Ollama';
        if (isMac) return 'brew install ollama';
        return 'curl -fsSL https://ollama.com/install.sh | sh';
      default:
        return '';
    }
  }

  static String _startCommandHint(String providerId, String hostOs) {
    final os = hostOs.toLowerCase();
    final isWin = os.contains('windows');
    final isMac = os.contains('darwin') || os.contains('mac');
    switch (providerId) {
      case 'ollama':
        return 'ollama serve';
      case 'caddy':
        if (isWin) {
          return r'caddy run --config C:\Users\%USERNAME%\homeops\ingress\Caddyfile';
        }
        if (isMac) return 'brew services start caddy';
        return 'sudo systemctl start caddy';
      case 'cloudflared':
        return 'cloudflared tunnel --no-autoupdate run --token <TUNNEL_TOKEN>';
      case 'docker_compose':
        if (isWin) return 'Start Docker Desktop or Podman';
        if (isMac) return 'open -a Docker';
        return 'sudo systemctl start docker';
      default:
        return '';
    }
  }
}
