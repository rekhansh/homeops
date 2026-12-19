import 'dart:js_interop';

@JS('window.open')
external void _windowOpen(String url, String target, String features);

Future<bool> platformLaunchUrl(String url) async {
  _windowOpen(url, '_blank', 'noopener,noreferrer');
  return true;
}
