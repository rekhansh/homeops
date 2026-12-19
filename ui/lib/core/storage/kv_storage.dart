import 'kv_storage_stub.dart'
    if (dart.library.js_interop) 'kv_storage_web.dart'
    if (dart.library.io) 'kv_storage_io.dart' as storage;

String? readConfigValue(String webKey, String fileName) =>
    storage.readConfigValue(webKey, fileName);

void writeConfigValue(String webKey, String fileName, String value) =>
    storage.writeConfigValue(webKey, fileName, value);
