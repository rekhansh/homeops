import 'dart:js_interop';

@JS('window.localStorage')
external _WebStorage? get _localStorage;

extension type _WebStorage(JSObject _) implements JSObject {
  external JSString? getItem(JSString key);
  external void setItem(JSString key, JSString value);
}

String? readConfigValue(String webKey, String fileName) {
  try {
    return _localStorage?.getItem(webKey.toJS)?.toDart;
  } catch (_) {
    return null;
  }
}

void writeConfigValue(String webKey, String fileName, String value) {
  try {
    _localStorage?.setItem(webKey.toJS, value.toJS);
  } catch (_) {}
}
