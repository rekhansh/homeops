import 'dart:io';

File? _configFile(String fileName) {
  if (Platform.environment.containsKey('FLUTTER_TEST')) {
    return null;
  }
  final base = Platform.environment['APPDATA'] ??
      Platform.environment['XDG_CONFIG_HOME'] ??
      Platform.environment['HOME'] ??
      Platform.environment['USERPROFILE'];
  if (base == null || base.isEmpty) return null;
  final dirName = Platform.isWindows ? 'HomeOps' : '.homeops';
  return File('$base${Platform.pathSeparator}$dirName${Platform.pathSeparator}$fileName');
}

String? readConfigValue(String webKey, String fileName) {
  try {
    final file = _configFile(fileName);
    if (file == null || !file.existsSync()) return null;
    return file.readAsStringSync();
  } catch (_) {
    return null;
  }
}

void writeConfigValue(String webKey, String fileName, String value) {
  try {
    final file = _configFile(fileName);
    if (file == null) return;
    file.parent.createSync(recursive: true);
    file.writeAsStringSync(value);
    if (!Platform.isWindows && fileName == 'session.json') {
      Process.runSync('chmod', ['600', file.path]);
    }
  } catch (_) {}
}
