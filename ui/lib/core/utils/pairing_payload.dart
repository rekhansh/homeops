import 'dart:convert';

/// Parsed connection details extracted from a HomeOps pairing QR code, URI, or raw token.
class PairingPayload {
  const PairingPayload({
    required this.token,
    this.url = '',
    this.nodeName = '',
  });

  final String token;
  final String url;
  final String nodeName;

  bool get hasUrl => url.isNotEmpty;

  static String encodeUri({
    required String baseUrl,
    required String token,
    String nodeName = '',
  }) {
    final cleanUrl = baseUrl.trim().replaceAll(RegExp(r'/+$'), '');
    final params = <String, String>{
      if (cleanUrl.isNotEmpty) 'url': cleanUrl,
      'token': token.trim(),
      if (nodeName.trim().isNotEmpty) 'name': nodeName.trim(),
    };
    return Uri(scheme: 'homeops', host: 'pair', queryParameters: params).toString();
  }

  /// Parses `homeops://pair?...`, JSON `{"url":..., "token":..., "name":...}`, or a raw pairing token.
  static PairingPayload? parse(String raw) {
    final trimmed = raw.trim();
    if (trimmed.isEmpty) return null;

    if (trimmed.startsWith('{') && trimmed.endsWith('}')) {
      try {
        final decoded = jsonDecode(trimmed);
        if (decoded is Map) {
          final tok = (decoded['token'] ?? decoded['pairingToken'] ?? '').toString().trim();
          final url = (decoded['url'] ?? decoded['baseUrl'] ?? '').toString().trim();
          final name = (decoded['name'] ?? decoded['nodeName'] ?? '').toString().trim();
          if (tok.isNotEmpty) {
            return PairingPayload(token: tok, url: url, nodeName: name);
          }
        }
      } catch (_) {}
    }

    if (trimmed.startsWith('homeops://') || trimmed.contains('://pair?')) {
      final uri = Uri.tryParse(trimmed);
      if (uri != null) {
        final tok = (uri.queryParameters['token'] ?? uri.queryParameters['pairingToken'] ?? '').trim();
        final url = (uri.queryParameters['url'] ?? uri.queryParameters['baseUrl'] ?? '').trim();
        final name = (uri.queryParameters['name'] ?? uri.queryParameters['nodeName'] ?? '').trim();
        if (tok.isNotEmpty) {
          return PairingPayload(token: tok, url: url, nodeName: name);
        }
      }
    }

    // Fallback: treat single-line non-empty text as a raw pairing token.
    if (!trimmed.contains('\n') && !trimmed.contains(' ')) {
      return PairingPayload(token: trimmed);
    }
    return null;
  }
}
