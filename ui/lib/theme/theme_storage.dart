import '../core/storage/kv_storage.dart';

const String _themeWebKey = 'homeops_theme_v1';
const String _themeFileName = 'theme.json';

String? readSavedThemeJson() => readConfigValue(_themeWebKey, _themeFileName);

void writeSavedThemeJson(String rawJson) =>
    writeConfigValue(_themeWebKey, _themeFileName, rawJson);
