enum TailscaleConnectionState {
  notInstalled,
  serviceStopped,
  needsSignIn,
  approvalNeeded,
  connected,
  disconnected,
  unknown,
}

class TailscaleStatusInfo {
  const TailscaleStatusInfo({
    required this.state,
    required this.label,
    required this.message,
    required this.statusKind,
    this.nextSteps = const [],
    this.copyableCommand = '',
    this.copyableLabel = '',
  });

  final TailscaleConnectionState state;
  final String label;
  final String message;
  final String statusKind;
  final List<String> nextSteps;
  final String copyableCommand;
  final String copyableLabel;

  bool get showConnect =>
      state == TailscaleConnectionState.needsSignIn ||
      state == TailscaleConnectionState.disconnected ||
      state == TailscaleConnectionState.unknown;

  bool get showDisconnect => state == TailscaleConnectionState.connected;

  bool get showLogout =>
      state == TailscaleConnectionState.connected ||
      state == TailscaleConnectionState.disconnected;

  static TailscaleStatusInfo fromHealth({
    required String healthState,
    required String healthMessage,
    String statusError = '',
    bool online = false,
    bool checking = false,
    String hostOs = '',
    Map<String, dynamic>? health,
  }) {
    final base = _compute(
      healthState: healthState,
      healthMessage: healthMessage,
      statusError: statusError,
      online: online,
      checking: checking,
      hostOs: hostOs,
    );
    if (health == null || checking) return base;
    final apiSteps = (health['nextSteps'] as List<dynamic>?)
        ?.map((e) => e.toString())
        .where((e) => e.isNotEmpty)
        .toList();
    final apiCmd = health['copyableCommand']?.toString() ?? '';
    final apiLabel = health['copyableLabel']?.toString() ?? '';
    return TailscaleStatusInfo(
      state: base.state,
      label: base.label,
      message: base.message,
      statusKind: base.statusKind,
      nextSteps: (apiSteps != null && apiSteps.isNotEmpty)
          ? apiSteps
          : base.nextSteps,
      copyableCommand:
          apiCmd.isNotEmpty ? apiCmd : base.copyableCommand,
      copyableLabel:
          apiLabel.isNotEmpty ? apiLabel : base.copyableLabel,
    );
  }

  static TailscaleStatusInfo _compute({
    required String healthState,
    required String healthMessage,
    String statusError = '',
    bool online = false,
    bool checking = false,
    String hostOs = '',
  }) {
    final message = '$healthMessage $statusError'.toLowerCase();
    late final TailscaleConnectionState state;
    if (message.contains('tailscale cli not found')) {
      state = TailscaleConnectionState.notInstalled;
    } else if (online || healthState == 'healthy') {
      state = TailscaleConnectionState.connected;
    } else if (message.contains('tailscaled') ||
        message.contains('service is stopped') ||
        message.contains('daemon is not running') ||
        message.contains('service is not running')) {
      state = TailscaleConnectionState.serviceStopped;
    } else if (message.contains('needs approval')) {
      state = TailscaleConnectionState.approvalNeeded;
    } else if (message.contains('needs sign-in')) {
      state = TailscaleConnectionState.needsSignIn;
    } else if (healthState == 'degraded') {
      state = TailscaleConnectionState.disconnected;
    } else {
      state = TailscaleConnectionState.unknown;
    }

    final os = hostOs.toLowerCase();
    final isWin = os.contains('windows');
    final isMac = os.contains('darwin') || os.contains('mac');

    switch (state) {
      case TailscaleConnectionState.notInstalled:
        return TailscaleStatusInfo(
          state: TailscaleConnectionState.notInstalled,
          label: 'Not installed',
          message:
              'Tailscale is not installed on the HomeOps host. Installing it only on your phone is not enough.',
          statusKind: 'warning',
          nextSteps: const [
            'Install Tailscale on the HomeOps host (or set a custom binary path in Advanced settings below).',
            'Click Check status once installed.',
          ],
          copyableCommand: isWin
              ? 'winget install Tailscale.Tailscale'
              : (isMac
                  ? 'brew install --cask tailscale'
                  : 'curl -fsSL https://tailscale.com/install.sh | sh'),
          copyableLabel: isWin
              ? 'Windows install command'
              : (isMac ? 'macOS install command' : 'Linux install command'),
        );
      case TailscaleConnectionState.serviceStopped:
        return TailscaleStatusInfo(
          state: TailscaleConnectionState.serviceStopped,
          label: 'Service not running',
          message:
              'Tailscale is installed, but its service is not responding on the HomeOps host. Start it here if HomeOps has permission, or start it on the host.',
          statusKind: 'warning',
          nextSteps: const [
            'Click Start Tailscale to launch the host service automatically.',
            'If HomeOps runs in a container or without service permissions, run the start command on the host and click Check status.',
          ],
          copyableCommand: isWin
              ? 'sc start Tailscale'
              : (isMac ? 'open -a Tailscale' : 'sudo systemctl start tailscaled'),
          copyableLabel: isWin
              ? 'Windows start command'
              : (isMac ? 'macOS start command' : 'Linux start command'),
        );
      case TailscaleConnectionState.needsSignIn:
        return const TailscaleStatusInfo(
          state: TailscaleConnectionState.needsSignIn,
          label: 'Sign-in needed',
          message:
              'Tailscale is installed and running, but this HomeOps host needs to sign in. Choose Connect (up) and finish the sign-in flow.',
          statusKind: 'warning',
          nextSteps: [
            'Click Connect (up) to generate a sign-in link, then open it to authenticate this host.',
            'For headless hosts, you can also paste an Auth Key in Connection & Credentials below and click Save.',
          ],
        );
      case TailscaleConnectionState.approvalNeeded:
        return const TailscaleStatusInfo(
          state: TailscaleConnectionState.approvalNeeded,
          label: 'Approval needed',
          message:
              'This device is signed in but needs approval by a tailnet administrator.',
          statusKind: 'warning',
          nextSteps: [
            'Open Review device approval and approve this HomeOps host in your Tailscale admin console.',
            'HomeOps will automatically detect approval and connect.',
          ],
        );
      case TailscaleConnectionState.connected:
        return const TailscaleStatusInfo(
          state: TailscaleConnectionState.connected,
          label: 'Connected',
          message: 'Tailscale is installed, running, signed in, and connected.',
          statusKind: 'healthy',
          nextSteps: [
            'Your HomeOps host is reachable over your Tailscale mesh.',
            'Use Disconnect (down) to pause the tunnel without signing out, or Log out to expire this host login.',
          ],
        );
      case TailscaleConnectionState.disconnected:
        return const TailscaleStatusInfo(
          state: TailscaleConnectionState.disconnected,
          label: 'Disconnected',
          message:
              'Tailscale is installed and responding, but this host is not connected. Connect (up) reconnects without signing out; Log out expires the sign-in.',
          statusKind: 'warning',
          nextSteps: [
            'Click Connect (up) to bring the Tailscale tunnel back online.',
          ],
        );
      case TailscaleConnectionState.unknown:
        return TailscaleStatusInfo(
          state: TailscaleConnectionState.unknown,
          label: checking ? 'Checking status' : 'Needs attention',
          message: healthMessage.isNotEmpty
              ? healthMessage
              : 'Check whether Tailscale is installed, running, and signed in on the HomeOps host.',
          statusKind: checking ? 'neutral' : 'warning',
          nextSteps: checking
              ? const []
              : const [
                  'Click Check status to refresh Tailscale state, or click Connect (up) to sign in.',
                ],
        );
    }
  }
}
