import 'package:material_ui/material_ui.dart';
import 'package:flutter/services.dart';

import '../core/api/homeops_client.dart';
import '../core/models/models.dart';
import '../core/utils/external_url.dart';
import '../theme/theme_tokens.dart';
import 'brand_icons.dart';

/// Semantic status pill using theme status colors.
class StatusPill extends StatelessWidget {
  const StatusPill({
    super.key,
    required this.label,
    required this.kind,
    this.icon,
    this.loading = false,
  });

  /// One of: 'healthy', 'warning', 'error', 'info', 'neutral'.
  final String kind;
  final String label;
  final IconData? icon;
  final bool loading;

  factory StatusPill.checking([String label = 'Checking...']) =>
      StatusPill(label: label, kind: 'info', loading: true);

  factory StatusPill.fromStatus(String status) {
    switch (status.toLowerCase()) {
      case 'running':
      case 'healthy':
      case 'pass':
      case 'online':
      case 'compatible':
        return StatusPill(label: status, kind: 'healthy', icon: Icons.circle);
      case 'warn':
      case 'warning':
      case 'degraded':
      case 'preparing':
      case 'pulling':
      case 'starting':
        return StatusPill(label: status, kind: 'warning', icon: Icons.circle);
      case 'fail':
      case 'failed':
      case 'unhealthy':
      case 'error':
        return StatusPill(label: status, kind: 'error', icon: Icons.circle);
      default:
        return StatusPill(label: status, kind: 'neutral');
    }
  }

  @override
  Widget build(BuildContext context) {
    final ext = Theme.of(context).extension<HomeopsPalette>();
    final Color color;
    switch (kind) {
      case 'healthy':
        color = ext?.healthy ?? const Color(0xFF22C55E);
      case 'warning':
        color = ext?.warning ?? const Color(0xFFF59E0B);
      case 'error':
        color = ext?.error ?? Theme.of(context).colorScheme.error;
      case 'info':
        color = Theme.of(context).colorScheme.primary;
      default:
        color = ext?.muted ?? Theme.of(context).colorScheme.onSurfaceVariant;
    }

    return Container(
      padding: const EdgeInsets.symmetric(horizontal: 10, vertical: 4),
      decoration: BoxDecoration(
        color: color.withValues(alpha: 0.12),
        borderRadius: BorderRadius.circular(999),
        border: Border.all(color: color.withValues(alpha: 0.35)),
      ),
      child: Row(
        mainAxisSize: MainAxisSize.min,
        children: [
          if (loading) ...[
            SizedBox(
              width: 10,
              height: 10,
              child: CircularProgressIndicator(strokeWidth: 1.8, color: color),
            ),
            const SizedBox(width: 6),
          ] else if (icon != null) ...[
            Icon(icon, size: 7, color: color),
            const SizedBox(width: 6),
          ],
          Flexible(
            child: Text(
              label,
              overflow: TextOverflow.ellipsis,
              style: TextStyle(
                color: color,
                fontSize: 12,
                fontWeight: FontWeight.w600,
                letterSpacing: 0.2,
              ),
            ),
          ),
        ],
      ),
    );
  }
}

/// Responsive horizontal/vertical outer padding for page bodies.
EdgeInsets responsivePagePadding(BuildContext context) {
  final compact = MediaQuery.sizeOf(context).width < 600;
  return EdgeInsets.symmetric(
    horizontal: compact ? 12 : 18,
    vertical: compact ? 12 : 14,
  );
}

/// Constrains modal content cleanly across both narrow phones and wide desktops.
class ResponsiveDialogBody extends StatelessWidget {
  const ResponsiveDialogBody({
    super.key,
    required this.child,
    this.maxWidth = 480,
  });

  final Widget child;
  final double maxWidth;

  @override
  Widget build(BuildContext context) {
    return ConstrainedBox(
      constraints: BoxConstraints(maxWidth: maxWidth),
      child: SizedBox(
        width: double.maxFinite,
        child: child,
      ),
    );
  }
}

/// Consistent page section header with optional trailing actions.
class SectionHeader extends StatelessWidget {
  const SectionHeader({
    super.key,
    required this.title,
    this.subtitle,
    this.trailing,
  });

  final String title;
  final String? subtitle;
  final Widget? trailing;

  @override
  Widget build(BuildContext context) {
    final muted = Theme.of(context).extension<HomeopsPalette>()?.muted;
    final titleCol = Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        Text(
          title,
          style: Theme.of(context).textTheme.titleLarge?.copyWith(
                fontWeight: FontWeight.w700,
                letterSpacing: -0.3,
              ),
        ),
        if (subtitle != null) ...[
          const SizedBox(height: 2),
          Text(
            subtitle!,
            style: Theme.of(context).textTheme.bodySmall?.copyWith(color: muted),
          ),
        ],
      ],
    );

    if (trailing == null) return titleCol;

    return LayoutBuilder(
      builder: (context, constraints) {
        if (constraints.maxWidth < 860) {
          return Column(
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: [
              titleCol,
              const SizedBox(height: 12),
              trailing!,
            ],
          );
        }
        return Row(
          crossAxisAlignment: CrossAxisAlignment.center,
          children: [
            Expanded(flex: 2, child: titleCol),
            const SizedBox(width: 16),
            Flexible(
              flex: 3,
              child: Align(
                alignment: Alignment.centerRight,
                child: trailing!,
              ),
            ),
          ],
        );
      },
    );
  }
}

/// Clean empty-state card with icon, message, and optional primary action.
class EmptyStateCard extends StatelessWidget {
  const EmptyStateCard({
    super.key,
    required this.icon,
    required this.title,
    required this.message,
    this.action,
  });

  final IconData icon;
  final String title;
  final String message;
  final Widget? action;

  @override
  Widget build(BuildContext context) {
    final muted = Theme.of(context).extension<HomeopsPalette>()?.muted;
    return Center(
      child: ConstrainedBox(
        constraints: const BoxConstraints(maxWidth: 420),
        child: Card(
          child: Padding(
            padding: const EdgeInsets.all(28),
            child: Column(
              mainAxisSize: MainAxisSize.min,
              children: [
                CircleAvatar(
                  radius: 26,
                  backgroundColor: Theme.of(context).colorScheme.primary.withValues(alpha: 0.12),
                  child: Icon(icon, size: 26, color: Theme.of(context).colorScheme.primary),
                ),
                const SizedBox(height: 14),
                Text(
                  title,
                  style: Theme.of(context).textTheme.titleMedium?.copyWith(fontWeight: FontWeight.w600),
                  textAlign: TextAlign.center,
                ),
                const SizedBox(height: 6),
                Text(
                  message,
                  style: Theme.of(context).textTheme.bodySmall?.copyWith(color: muted),
                  textAlign: TextAlign.center,
                ),
                if (action != null) ...[
                  const SizedBox(height: 18),
                  action!,
                ],
              ],
            ),
          ),
        ),
      ),
    );
  }
}

/// Branded icon badge for self-hosted apps across Catalog, Apps, and Dashboard.
class AppIconBadge extends StatelessWidget {
  const AppIconBadge({
    super.key,
    required this.appId,
    this.category = '',
    this.size = 42,
  });

  final String appId;
  final String category;
  final double size;

  static (IconData, Color) _styleFor(String id, String category, Color fallback) {
    final key = id.toLowerCase();
    if (key.contains('vaultwarden') || key.contains('bitwarden')) {
      return (Icons.enhanced_encryption_rounded, const Color(0xFF3B82F6));
    }
    if (key.contains('uptime') || key.contains('kuma')) {
      return (Icons.monitor_heart_rounded, const Color(0xFF22C55E));
    }
    if (key.contains('filebrowser') || key.contains('nextcloud')) {
      return (Icons.folder_open_rounded, const Color(0xFF0EA5E9));
    }
    if (key.contains('jellyfin') || key.contains('plex')) {
      return (Icons.smart_display_rounded, const Color(0xFFA855F7));
    }
    if (key.contains('pihole') || key.contains('adguard')) {
      return (Icons.gpp_good_rounded, const Color(0xFFEF4444));
    }
    if (key.contains('home-assistant') || key.contains('homeassistant')) {
      return (Icons.home_rounded, const Color(0xFF06B6D4));
    }
    if (key.contains('immich') || key.contains('photoprism')) {
      return (Icons.photo_library_rounded, const Color(0xFFF59E0B));
    }
    if (key.contains('grafana') || key.contains('prometheus')) {
      return (Icons.insights_rounded, const Color(0xFFF97316));
    }
    if (key.contains('gitea') || key.contains('forgejo')) {
      return (Icons.code_rounded, const Color(0xFF10B981));
    }
    if (key.contains('ollama')) {
      return (Icons.auto_awesome_rounded, const Color(0xFFEC4899));
    }
    if (key.contains('paperless')) {
      return (Icons.description_rounded, const Color(0xFF14B8A6));
    }
    if (key.contains('portainer')) {
      return (Icons.view_in_ar_rounded, const Color(0xFF38BDF8));
    }
    if (key.contains('n8n')) {
      return (Icons.hub_rounded, const Color(0xFFFB7185));
    }
    if (key.contains('syncthing')) {
      return (Icons.sync_rounded, const Color(0xFF60A5FA));
    }
    switch (category.toLowerCase()) {
      case 'monitoring':
        return (Icons.monitor_heart_outlined, const Color(0xFF22C55E));
      case 'security':
        return (Icons.shield_outlined, const Color(0xFF3B82F6));
      case 'productivity':
      case 'storage':
        return (Icons.folder_shared_outlined, const Color(0xFF0EA5E9));
      case 'documents':
        return (Icons.description_outlined, const Color(0xFF14B8A6));
      case 'development':
        return (Icons.code_outlined, const Color(0xFF10B981));
      case 'automation':
        return (Icons.bolt_outlined, const Color(0xFFFB7185));
      case 'media':
        return (Icons.play_circle_outline, const Color(0xFFA855F7));
      case 'home_automation':
        return (Icons.home_outlined, const Color(0xFF06B6D4));
      case 'ai':
        return (Icons.auto_awesome_outlined, const Color(0xFFEC4899));
      case 'network':
      case 'networking':
        return (Icons.lan_outlined, const Color(0xFF6366F1));
      default:
        return (Icons.widgets_outlined, fallback);
    }
  }

  @override
  Widget build(BuildContext context) {
    final primary = Theme.of(context).colorScheme.primary;
    final (icon, accent) = _styleFor(appId, category, primary);
    return Container(
      width: size,
      height: size,
      decoration: BoxDecoration(
        gradient: LinearGradient(
          begin: Alignment.topLeft,
          end: Alignment.bottomRight,
          colors: [
            accent.withValues(alpha: 0.22),
            accent.withValues(alpha: 0.08),
          ],
        ),
        borderRadius: BorderRadius.circular(size * 0.26),
        border: Border.all(color: accent.withValues(alpha: 0.32)),
      ),
      child: Center(
        child: BrandGlyph(
          id: appId,
          color: accent,
          size: size * 0.56,
          fallbackIcon: icon,
        ),
      ),
    );
  }
}

/// Branded icon badge for integrations and infrastructure providers.
class ProviderIconBadge extends StatelessWidget {
  const ProviderIconBadge({
    super.key,
    required this.providerId,
    required this.category,
    this.size = 38,
  });

  final String providerId;
  final String category;
  final double size;

  static (IconData, Color) _styleFor(String id, String category, Color fallback) {
    switch (id.toLowerCase()) {
      case 'cloudflare':
        return (Icons.cloud_done_outlined, const Color(0xFFF97316));
      case 'route53':
        return (Icons.dns_outlined, const Color(0xFFF59E0B));
      case 'tailscale':
        return (Icons.hub_outlined, const Color(0xFF38BDF8));
      case 'caddy':
        return (Icons.alt_route_rounded, const Color(0xFF22C55E));
      case 'acme_dns01':
        return (Icons.verified_user_outlined, const Color(0xFF10B981));
      case 'local_ca':
        return (Icons.workspace_premium_outlined, const Color(0xFF6366F1));
      case 'docker_compose':
        return (Icons.view_in_ar_outlined, const Color(0xFF0EA5E9));
      case 'builtin':
        return (Icons.storefront_outlined, const Color(0xFFA855F7));
      case 'local_token':
        return (Icons.key_outlined, const Color(0xFF14B8A6));
      case 'encrypted_file':
        return (Icons.enhanced_encryption_outlined, const Color(0xFF64748B));
    }
    switch (category.toLowerCase()) {
      case 'remote_access':
        return (Icons.vpn_lock_outlined, const Color(0xFF38BDF8));
      case 'dns':
        return (Icons.public, const Color(0xFFF97316));
      case 'ingress':
        return (Icons.alt_route, const Color(0xFF22C55E));
      case 'cert':
        return (Icons.verified_user_outlined, const Color(0xFF10B981));
      default:
        return (Icons.extension_outlined, fallback);
    }
  }

  @override
  Widget build(BuildContext context) {
    final primary = Theme.of(context).colorScheme.primary;
    final (icon, accent) = _styleFor(providerId, category, primary);
    return Container(
      width: size,
      height: size,
      decoration: BoxDecoration(
        color: accent.withValues(alpha: 0.14),
        borderRadius: BorderRadius.circular(size * 0.26),
        border: Border.all(color: accent.withValues(alpha: 0.3)),
      ),
      child: Center(
        child: BrandGlyph(
          id: providerId,
          color: accent,
          size: size * 0.58,
          fallbackIcon: icon,
        ),
      ),
    );
  }
}

/// Placeholder grid shown while async node data is initially loading.
class LoadingStateGrid extends StatelessWidget {
  const LoadingStateGrid({
    super.key,
    required this.message,
    this.maxCrossAxisExtent = 420,
    this.mainAxisExtent = 180,
    this.itemCount = 3,
  });

  final String message;
  final double maxCrossAxisExtent;
  final double mainAxisExtent;
  final int itemCount;

  @override
  Widget build(BuildContext context) {
    final palette = Theme.of(context).extension<HomeopsPalette>();
    final placeholder = (palette?.elevated ?? Theme.of(context).colorScheme.surfaceContainerHighest)
        .withValues(alpha: 0.7);

    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        Row(
          children: [
            const SizedBox(
              width: 16,
              height: 16,
              child: CircularProgressIndicator(strokeWidth: 2),
            ),
            const SizedBox(width: 10),
            Text(message, style: TextStyle(fontSize: 13, color: palette?.muted)),
          ],
        ),
        const SizedBox(height: 14),
        Expanded(
          child: GridView.builder(
            gridDelegate: SliverGridDelegateWithMaxCrossAxisExtent(
              maxCrossAxisExtent: maxCrossAxisExtent,
              mainAxisExtent: mainAxisExtent,
              crossAxisSpacing: 16,
              mainAxisSpacing: 16,
            ),
            itemCount: itemCount,
            itemBuilder: (context, _) => Card(
              child: Padding(
                padding: const EdgeInsets.all(18),
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    Row(
                      children: [
                        Container(
                          width: 38,
                          height: 38,
                          decoration: BoxDecoration(
                            color: placeholder,
                            borderRadius: BorderRadius.circular(10),
                          ),
                        ),
                        const SizedBox(width: 12),
                        Expanded(
                          child: Column(
                            crossAxisAlignment: CrossAxisAlignment.start,
                            children: [
                              Container(
                                height: 14,
                                width: 130,
                                decoration: BoxDecoration(
                                  color: placeholder,
                                  borderRadius: BorderRadius.circular(6),
                                ),
                              ),
                              const SizedBox(height: 6),
                              Container(
                                height: 10,
                                width: 85,
                                decoration: BoxDecoration(
                                  color: placeholder,
                                  borderRadius: BorderRadius.circular(6),
                                ),
                              ),
                            ],
                          ),
                        ),
                      ],
                    ),
                    const Spacer(),
                    Container(
                      height: 10,
                      width: double.infinity,
                      decoration: BoxDecoration(
                        color: placeholder,
                        borderRadius: BorderRadius.circular(6),
                      ),
                    ),
                    const SizedBox(height: 8),
                    Container(
                      height: 10,
                      width: 180,
                      decoration: BoxDecoration(
                        color: placeholder,
                        borderRadius: BorderRadius.circular(6),
                      ),
                    ),
                  ],
                ),
              ),
            ),
          ),
        ),
      ],
    );
  }
}

/// Copies text to the system clipboard and announces confirmation in a SnackBar.
void copyToClipboard(
  BuildContext context,
  String text, {
  String message = 'Copied to clipboard',
}) {
  Clipboard.setData(ClipboardData(text: text));
  ScaffoldMessenger.of(context).showSnackBar(
    SnackBar(content: Text(message)),
  );
}

/// Shows a longer-lived floating error SnackBar with a 1-click Copy button.
void showErrorSnackBar(BuildContext context, String prefix, Object error) {
  final full = '$prefix: $error';
  ScaffoldMessenger.of(context).showSnackBar(
    SnackBar(
      duration: const Duration(seconds: 8),
      content: Text(full, maxLines: 4, overflow: TextOverflow.ellipsis),
      action: SnackBarAction(
        label: 'Copy',
        onPressed: () => Clipboard.setData(ClipboardData(text: full)),
      ),
    ),
  );
}

/// Inline selectable error banner with built-in Copy, optional Dismiss, and trailing actions.
class CopyableErrorBanner extends StatelessWidget {
  const CopyableErrorBanner({
    super.key,
    required this.message,
    this.onDismiss,
    this.trailing,
  });

  final String message;
  final VoidCallback? onDismiss;
  final Widget? trailing;

  @override
  Widget build(BuildContext context) {
    final palette = Theme.of(context).extension<HomeopsPalette>();
    final errColor = palette?.error ?? Theme.of(context).colorScheme.error;

    return Container(
      width: double.infinity,
      padding: const EdgeInsets.all(12),
      decoration: BoxDecoration(
        color: errColor.withValues(alpha: 0.11),
        borderRadius: BorderRadius.circular(10),
        border: Border.all(color: errColor.withValues(alpha: 0.35)),
      ),
      child: Row(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Padding(
            padding: const EdgeInsets.only(top: 2),
            child: Icon(Icons.error_outline, size: 18, color: errColor),
          ),
          const SizedBox(width: 10),
          Expanded(
            child: SelectableText(
              message,
              style: TextStyle(fontSize: 12.5, color: errColor, height: 1.35),
            ),
          ),
          InlineIconButton(
            tooltip: 'Copy error',
            icon: Icons.copy,
            size: 16,
            color: errColor,
            onPressed: () => copyToClipboard(context, message, message: 'Error copied to clipboard'),
          ),
          if (onDismiss != null)
            InlineIconButton(
              tooltip: 'Clear error',
              icon: Icons.close,
              size: 16,
              color: errColor,
              onPressed: onDismiss!,
            ),
          if (trailing != null) trailing!,
        ],
      ),
    );
  }
}

/// Returns a consistent human-readable label and icon for backend access mode slugs.
(String, IconData) accessModeMeta(String mode) {
  switch (mode) {
    case 'tailscale_private':
      return ('Private Mesh VPN', Icons.vpn_lock_outlined);
    case 'public':
      return ('Public HTTPS', Icons.public);
    case 'wifi_lan':
      return ('Wi-Fi IP & Port', Icons.wifi);
    case 'no_domain':
      return ('Localhost / Direct Port', Icons.lan_outlined);
    case 'lan_only':
    default:
      return ('Local Domain HTTPS', Icons.home_outlined);
  }
}

String formatAccessMode(String mode) => accessModeMeta(mode).$1;

/// Resolved reachable and configured endpoints for an [AppRecord].
class AppEndpoints {
  const AppEndpoints({
    required this.primaryUrl,
    required this.directUrl,
    required this.routeUrl,
    required this.isLocalArpaFallback,
  });

  /// Best immediately reachable URL for Launch / Copy on this node.
  final String primaryUrl;

  /// Direct http://<node-host>:<hostPort> URL when a host port is published.
  final String directUrl;

  /// Configured reverse-proxy / DNS URL stored on [AppRecord.url].
  final String routeUrl;

  /// True when [routeUrl] uses a `.home.arpa` hostname and [directUrl] is preferred for direct launch.
  final bool isLocalArpaFallback;

  bool get hasLaunchableUrl => primaryUrl.isNotEmpty;
}

/// Resolves real URLs for [app] using [nodeBaseUrl] when [app.url] is missing or uses unrouted `.home.arpa`.
AppEndpoints resolveAppEndpoints(AppRecord app, String nodeBaseUrl) {
  String directUrl = '';
  if (app.hostPort > 0) {
    final baseUri = Uri.tryParse(nodeBaseUrl.trim());
    var host = (baseUri != null && baseUri.host.isNotEmpty) ? baseUri.host : 'localhost';
    if (host == '127.0.0.1' || host == '0.0.0.0') {
      host = 'localhost';
    }
    if (host.contains(':') && !host.startsWith('[')) {
      host = '[$host]';
    }
    directUrl = 'http://$host:${app.hostPort}';
  }

  final routeUrl = app.url.trim();
  final parsedRoute = Uri.tryParse(routeUrl);
  final isArpa = parsedRoute != null && parsedRoute.host.toLowerCase().endsWith('.home.arpa');
  final isArpaFallback = isArpa && directUrl.isNotEmpty;

  String primaryUrl;
  if (app.accessMode == 'no_domain') {
    primaryUrl = directUrl.isNotEmpty ? directUrl : routeUrl;
  } else if (app.accessMode == 'wifi_lan') {
    primaryUrl = routeUrl.isNotEmpty ? routeUrl : directUrl;
  } else if (routeUrl.isEmpty || isArpaFallback) {
    primaryUrl = directUrl.isNotEmpty ? directUrl : routeUrl;
  } else {
    primaryUrl = routeUrl;
  }

  return AppEndpoints(
    primaryUrl: primaryUrl,
    directUrl: directUrl,
    routeUrl: routeUrl,
    isLocalArpaFallback: isArpaFallback,
  );
}

/// Compact 28x28 inline icon button for text/banner rows (distinct from full-height action buttons).
class InlineIconButton extends StatelessWidget {
  const InlineIconButton({
    super.key,
    required this.tooltip,
    required this.icon,
    required this.onPressed,
    this.color,
    this.size = 15,
  });

  final String tooltip;
  final IconData icon;
  final VoidCallback onPressed;
  final Color? color;
  final double size;

  @override
  Widget build(BuildContext context) {
    return IconButton(
      tooltip: tooltip,
      style: IconButton.styleFrom(
        minimumSize: const Size(28, 28),
        fixedSize: const Size(28, 28),
        padding: EdgeInsets.zero,
        tapTargetSize: MaterialTapTargetSize.shrinkWrap,
      ),
      icon: Icon(icon, size: size, color: color),
      onPressed: onPressed,
    );
  }
}

/// Launches [url] in a browser tab / system browser, copying to clipboard as fallback if launch fails.
Future<void> openAppUrl(BuildContext context, String url) async {
  final ok = await launchExternalUrl(url);
  if (!context.mounted) return;
  if (!ok) {
    copyToClipboard(
      context,
      url,
      message: 'Could not open browser automatically — copied $url',
    );
  }
}

/// Prompts the user to confirm switching an app's access mode to public HTTPS.
Future<bool> confirmPublicExposureDialog(
  BuildContext context,
  String appName, {
  String confirmLabel = 'Make Public',
}) async {
  final confirmed = await showDialog<bool>(
    context: context,
    builder: (ctx) => AlertDialog(
      title: Text('Expose $appName publicly?'),
      content: const Text(
        'This app will be reachable from the public internet over HTTPS via your configured DNS provider.',
      ),
      actions: [
        TextButton(onPressed: () => Navigator.pop(ctx, false), child: const Text('Cancel')),
        FilledButton(onPressed: () => Navigator.pop(ctx, true), child: Text(confirmLabel)),
      ],
    ),
  );
  return confirmed == true;
}

/// Compact pill showing an app's current access mode, with optional dropdown indicator.
class AccessModeBadge extends StatelessWidget {
  const AccessModeBadge({
    super.key,
    required this.mode,
    this.showDropdown = false,
  });

  final String mode;
  final bool showDropdown;

  @override
  Widget build(BuildContext context) {
    final palette = Theme.of(context).extension<HomeopsPalette>();
    final primary = Theme.of(context).colorScheme.primary;
    final isPublic = mode == 'public';
    final fg = isPublic
        ? (palette?.warning ?? Theme.of(context).colorScheme.tertiary)
        : primary;
    final (label, icon) = accessModeMeta(mode);

    return Container(
      padding: const EdgeInsets.symmetric(horizontal: 8, vertical: 3),
      decoration: BoxDecoration(
        color: fg.withValues(alpha: isPublic ? 0.14 : 0.1),
        borderRadius: BorderRadius.circular(6),
        border: Border.all(color: fg.withValues(alpha: isPublic ? 0.35 : 0.25)),
      ),
      child: Row(
        mainAxisSize: MainAxisSize.min,
        children: [
          Icon(icon, size: 13, color: fg),
          const SizedBox(width: 5),
          Flexible(
            child: Text(
              label,
              overflow: TextOverflow.ellipsis,
              style: TextStyle(fontSize: 11.5, fontWeight: FontWeight.w600, color: fg),
            ),
          ),
          if (showDropdown) ...[
            const SizedBox(width: 3),
            Icon(Icons.arrow_drop_down, size: 15, color: fg),
          ],
        ],
      ),
    );
  }
}

/// Reusable quick-action bar for workload cards across Dashboard and Apps screens.
class WorkloadActionRow extends StatelessWidget {
  const WorkloadActionRow({
    super.key,
    required this.primaryUrl,
    required this.onInspect,
    required this.onLogs,
    this.isRunning = false,
    this.onTogglePower,
    this.onRestart,
    this.onRemove,
  });

  final String primaryUrl;
  final bool isRunning;
  final VoidCallback onInspect;
  final VoidCallback onLogs;
  final VoidCallback? onTogglePower;
  final VoidCallback? onRestart;
  final VoidCallback? onRemove;

  @override
  Widget build(BuildContext context) {
    return Wrap(
      spacing: 6,
      runSpacing: 6,
      crossAxisAlignment: WrapCrossAlignment.center,
      children: [
        if (primaryUrl.isNotEmpty) ...[
          FilledButton.tonalIcon(
            onPressed: () => openAppUrl(context, primaryUrl),
            icon: const Icon(Icons.open_in_new, size: 16),
            label: const Text('Launch'),
          ),
          IconButton(
            tooltip: 'Copy endpoint',
            icon: const Icon(Icons.copy, size: 17),
            onPressed: () => copyToClipboard(
              context,
              primaryUrl,
              message: 'Copied $primaryUrl',
            ),
          ),
        ],
        IconButton(
          tooltip: 'Live Logs',
          icon: const Icon(Icons.terminal, size: 18),
          onPressed: onLogs,
        ),
        if (onTogglePower != null)
          IconButton(
            tooltip: isRunning ? 'Stop' : 'Start',
            icon: Icon(isRunning ? Icons.stop_circle_outlined : Icons.play_arrow),
            onPressed: onTogglePower,
          ),
        if (onRestart != null)
          IconButton(
            tooltip: 'Restart',
            icon: const Icon(Icons.refresh),
            onPressed: onRestart,
          ),
        if (onRemove != null)
          IconButton(
            tooltip: 'Remove',
            icon: const Icon(Icons.delete_outline),
            onPressed: onRemove,
          ),
        FilledButton.tonal(
          onPressed: onInspect,
          child: const Text('Inspect'),
        ),
      ],
    );
  }
}

/// Reusable button that calls POST /api/v1/network/firewall with loading/error handling.
class ApplyFirewallRuleButton extends StatefulWidget {
  const ApplyFirewallRuleButton({
    super.key,
    required this.client,
    required this.ports,
    this.ruleName = 'HomeOps Wi-Fi',
    this.onApplied,
  });

  final HomeopsClient client;
  final List<int> ports;
  final String ruleName;
  final VoidCallback? onApplied;

  @override
  State<ApplyFirewallRuleButton> createState() => _ApplyFirewallRuleButtonState();
}

class _ApplyFirewallRuleButtonState extends State<ApplyFirewallRuleButton> {
  bool _busy = false;
  bool _exists = false;

  @override
  void initState() {
    super.initState();
    _check();
  }

  Future<void> _check() async {
    try {
      final found = await widget.client.checkFirewallRule(name: widget.ruleName);
      if (mounted) setState(() => _exists = found);
    } catch (_) {}
  }

  Future<void> _toggle() async {
    if (_busy) return;
    setState(() => _busy = true);
    try {
      if (_exists) {
        await widget.client.removeFirewallRule(ports: widget.ports, name: widget.ruleName);
        if (mounted) {
          setState(() => _exists = false);
          ScaffoldMessenger.of(context).showSnackBar(
            const SnackBar(content: Text('Firewall rule removed')),
          );
        }
      } else {
        await widget.client.applyFirewallRule(ports: widget.ports, name: widget.ruleName);
        if (mounted) {
          setState(() => _exists = true);
          ScaffoldMessenger.of(context).showSnackBar(
            const SnackBar(content: Text('Firewall rule applied for Wi-Fi access')),
          );
        }
      }
      widget.onApplied?.call();
    } catch (e) {
      if (mounted) {
        showErrorSnackBar(
          context,
          _exists ? 'Remove firewall rule failed' : 'Apply firewall rule failed',
          e,
        );
      }
    } finally {
      if (mounted) setState(() => _busy = false);
    }
  }

  @override
  Widget build(BuildContext context) {
    if (_exists) {
      return OutlinedButton.icon(
        onPressed: _busy ? null : _toggle,
        icon: _busy
            ? const SizedBox(
                width: 14,
                height: 14,
                child: CircularProgressIndicator(strokeWidth: 2),
              )
            : const Icon(Icons.remove_moderator_outlined, size: 15),
        label: Text(_busy ? 'Removing...' : 'Remove Firewall Rule'),
      );
    }
    return FilledButton.tonalIcon(
      onPressed: _busy ? null : _toggle,
      icon: _busy
          ? const SizedBox(
              width: 14,
              height: 14,
              child: CircularProgressIndicator(strokeWidth: 2),
            )
          : const Icon(Icons.shield_outlined, size: 15),
      label: Text(_busy ? 'Applying...' : 'Add Firewall Rule'),
    );
  }
}

/// Standard surface card with consistent padding, optional header, and optional bordered footer.
class SectionCard extends StatelessWidget {
  const SectionCard({
    super.key,
    required this.child,
    this.title,
    this.subtitle,
    this.trailing,
    this.footer,
    this.padding = const EdgeInsets.all(16),
    this.footerTopSpacing = 12,
  });

  final Widget child;
  final String? title;
  final String? subtitle;
  final Widget? trailing;
  final Widget? footer;
  final EdgeInsetsGeometry padding;
  final double footerTopSpacing;

  @override
  Widget build(BuildContext context) {
    final palette = Theme.of(context).extension<HomeopsPalette>();
    return Card(
      clipBehavior: Clip.antiAlias,
      child: Padding(
        padding: padding,
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.stretch,
          mainAxisSize: MainAxisSize.min,
          children: [
            if (title != null || trailing != null) ...[
              Row(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  Expanded(
                    child: Column(
                      crossAxisAlignment: CrossAxisAlignment.start,
                      children: [
                        if (title != null)
                          Text(
                            title!,
                            style: const TextStyle(fontSize: 15, fontWeight: FontWeight.w700),
                          ),
                        if (subtitle != null) ...[
                          const SizedBox(height: 2),
                          Text(
                            subtitle!,
                            style: TextStyle(fontSize: 12.5, color: palette?.muted),
                          ),
                        ],
                      ],
                    ),
                  ),
                  if (trailing != null) ...[
                    const SizedBox(width: 8),
                    trailing!,
                  ],
                ],
              ),
              const SizedBox(height: 12),
            ],
            child,
            if (footer != null) ...[
              SizedBox(height: footerTopSpacing),
              Container(
                padding: const EdgeInsets.only(top: 10),
                decoration: BoxDecoration(
                  border: Border(
                    top: BorderSide(color: palette?.border ?? Theme.of(context).dividerColor),
                  ),
                ),
                child: footer!,
              ),
            ],
          ],
        ),
      ),
    );
  }
}

/// Standard nested elevated container for inline callouts, URL boxes, and setup sub-panels.
class ElevatedPanel extends StatelessWidget {
  const ElevatedPanel({
    super.key,
    required this.child,
    this.padding = const EdgeInsets.all(12),
    this.borderRadius = 10,
    this.borderColor,
  });

  final Widget child;
  final EdgeInsetsGeometry padding;
  final double borderRadius;
  final Color? borderColor;

  @override
  Widget build(BuildContext context) {
    final palette = Theme.of(context).extension<HomeopsPalette>();
    return Container(
      width: double.infinity,
      padding: padding,
      decoration: BoxDecoration(
        color: palette?.elevated ?? Theme.of(context).colorScheme.surfaceContainerHighest,
        borderRadius: BorderRadius.circular(borderRadius),
        border: Border.all(color: borderColor ?? palette?.border ?? Theme.of(context).dividerColor),
      ),
      child: child,
    );
  }
}

/// Compact Grid / List view switcher shared by Integrations, Catalog, and Apps.
class ViewModeToggle extends StatelessWidget {
  const ViewModeToggle({
    super.key,
    required this.isGrid,
    required this.onChanged,
  });

  final bool isGrid;
  final ValueChanged<bool> onChanged;

  @override
  Widget build(BuildContext context) {
    final palette = Theme.of(context).extension<HomeopsPalette>();
    final primary = Theme.of(context).colorScheme.primary;
    return Container(
      decoration: BoxDecoration(
        color: palette?.elevated ?? Theme.of(context).colorScheme.surfaceContainerHighest,
        borderRadius: BorderRadius.circular(10),
        border: Border.all(color: palette?.border ?? Theme.of(context).dividerColor),
      ),
      child: Row(
        mainAxisSize: MainAxisSize.min,
        children: [
          IconButton(
            tooltip: 'Grid view',
            visualDensity: VisualDensity.compact,
            onPressed: isGrid ? null : () => onChanged(true),
            icon: Icon(
              Icons.grid_view_rounded,
              size: 18,
              color: isGrid ? primary : palette?.muted,
            ),
          ),
          IconButton(
            tooltip: 'List view',
            visualDensity: VisualDensity.compact,
            onPressed: !isGrid ? null : () => onChanged(false),
            icon: Icon(
              Icons.view_list_rounded,
              size: 18,
              color: !isGrid ? primary : palette?.muted,
            ),
          ),
        ],
      ),
    );
  }
}
