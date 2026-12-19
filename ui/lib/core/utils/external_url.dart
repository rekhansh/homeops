import 'external_url_stub.dart'
    if (dart.library.js_interop) 'external_url_web.dart'
    if (dart.library.io) 'external_url_io.dart' as impl;

/// Optional hook used by widget tests to intercept external browser launches.
Future<bool> Function(String url)? debugExternalUrlLauncherOverride;

/// Validates and opens an HTTP/HTTPS [url] in a browser tab or OS default browser.
Future<bool> launchExternalUrl(String url) async {
  final uri = Uri.tryParse(url.trim());
  if (uri == null ||
      (uri.scheme != 'http' && uri.scheme != 'https') ||
      uri.host.isEmpty) {
    return false;
  }
  if (debugExternalUrlLauncherOverride != null) {
    return debugExternalUrlLauncherOverride!(uri.toString());
  }
  return impl.platformLaunchUrl(uri.toString());
}
