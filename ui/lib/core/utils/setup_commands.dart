/// Reusable OS-specific CLI/PowerShell setup commands for hosts entries, firewall rules, and Caddy.
abstract final class PlatformSetupCommands {
  static String defaultHostsPath({required bool isWindows}) =>
      isWindows ? r'C:\Windows\System32\drivers\etc\hosts' : '/etc/hosts';

  static String hostsLine({
    required String ip,
    required String hostname,
    required String appId,
  }) =>
      '$ip $hostname # homeops:$appId';

  static String hostsAddCommand({
    required bool isWindows,
    required String hostsPath,
    required String line,
  }) =>
      isWindows
          ? 'Add-Content -Path "$hostsPath" -Value "`r`n$line"'
          : 'echo "$line" | sudo tee -a "$hostsPath" > /dev/null';

  static String hostsRemoveCommand({
    required bool isWindows,
    required String hostsPath,
    required String hostname,
    required String appId,
  }) =>
      isWindows
          ? '(Get-Content "$hostsPath") | Where-Object { \$_ -notmatch "# homeops:$appId|\\b$hostname\\b" } | Set-Content "$hostsPath"'
          : 'sudo sed -i.bak "/# homeops:$appId/d" "$hostsPath"';

  static String firewallAddCommand({
    required String appId,
    required List<int> ports,
  }) =>
      'New-NetFirewallRule -DisplayName "HomeOps WiFi $appId" -Direction Inbound -Protocol TCP -LocalPort ${ports.join(',')} -Action Allow -Profile Private,Public';

  static String firewallRemoveCommand(String appId) =>
      'Remove-NetFirewallRule -DisplayName "HomeOps WiFi $appId" -ErrorAction SilentlyContinue';

  static String caddyRunCommand({
    required String dataRoot,
    required bool isWindows,
  }) {
    final sep = isWindows ? r'\' : '/';
    return 'caddy run --config "$dataRoot${sep}ingress${sep}Caddyfile"';
  }
}
