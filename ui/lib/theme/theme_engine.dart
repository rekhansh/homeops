import 'dart:convert';

import 'package:material_ui/material_ui.dart';

import 'theme_presets.dart';
import 'theme_storage.dart';
import 'theme_tokens.dart';

class ThemeEngine extends ChangeNotifier {
  ThemeEngine({
    String? Function()? readStorage,
    void Function(String)? writeStorage,
    List<HomeopsThemePack>? extraPresets,
  })  : _readStorage = readStorage ?? readSavedThemeJson,
        _writeStorage = writeStorage ?? writeSavedThemeJson {
    _presets.addAll(ThemePresets.builtIn);
    if (extraPresets != null) {
      for (final p in extraPresets) {
        _upsertPreset(p);
      }
    }
    _active = _presets.first;
    final saved = _readStorage();
    if (saved != null && saved.isNotEmpty) {
      try {
        _active = HomeopsThemePack.fromJson(jsonDecode(saved) as Map<String, dynamic>);
      } catch (_) {}
    }
  }

  final String? Function() _readStorage;
  final void Function(String) _writeStorage;
  final List<HomeopsThemePack> _presets = [];

  static const List<String> availableUIFonts = [
    'Roboto',
    'Roboto Condensed',
    'Roboto Slab',
    'Roboto Mono',
    'System',
  ];

  static const List<String> availableMonoFonts = [
    'Roboto Mono',
    'Consolas',
    'Courier New',
    'monospace',
  ];

  late HomeopsThemePack _active;

  List<HomeopsThemePack> get presets => List.unmodifiable(_presets);
  HomeopsThemePack get active => _active;
  ThemeData get themeData => _active.toThemeData();

  void _upsertPreset(HomeopsThemePack pack) {
    final idx = _presets.indexWhere((p) => p.id == pack.id);
    if (idx >= 0) {
      _presets[idx] = pack;
    } else {
      _presets.add(pack);
    }
  }

  /// Registers a new theme preset at runtime (e.g. plugin or user preset) or updates an existing id.
  void registerPreset(HomeopsThemePack pack, {bool select = false}) {
    _upsertPreset(pack);
    if (select) {
      _active = pack;
      _persist();
    }
    notifyListeners();
  }

  /// Registers multiple JSON-encoded theme presets cleanly.
  void registerPresetsFromJson(String rawListJson) {
    final decoded = jsonDecode(rawListJson);
    if (decoded is List) {
      for (final item in decoded) {
        if (item is Map) {
          _upsertPreset(HomeopsThemePack.fromJson(Map<String, dynamic>.from(item)));
        }
      }
      notifyListeners();
    }
  }

  void _persist() {
    _writeStorage(exportJson());
  }

  void selectPreset(String id) {
    final found = _presets.where((p) => p.id == id);
    if (found.isNotEmpty) {
      _active = found.first;
      _persist();
      notifyListeners();
    }
  }

  void updateAccent(Color color) {
    _active = HomeopsThemePack(
      id: _active.id,
      name: _active.name,
      isDark: _active.isDark,
      tokens: _active.tokens.copyWith(accentPrimary: color),
    );
    _persist();
    notifyListeners();
  }

  void updateDensity(String density) {
    _active = HomeopsThemePack(
      id: _active.id,
      name: _active.name,
      isDark: _active.isDark,
      tokens: _active.tokens.copyWith(density: density),
    );
    _persist();
    notifyListeners();
  }

  void updateRadius(double radiusCard) {
    _active = HomeopsThemePack(
      id: _active.id,
      name: _active.name,
      isDark: _active.isDark,
      tokens: _active.tokens.copyWith(
        radiusCard: radiusCard,
        radiusControl: (radiusCard * 0.7).clamp(4.0, 16.0),
      ),
    );
    _persist();
    notifyListeners();
  }

  void updateFonts({String? uiFont, String? monoFont}) {
    _active = HomeopsThemePack(
      id: _active.id,
      name: _active.name,
      isDark: _active.isDark,
      tokens: _active.tokens.copyWith(uiFont: uiFont, monoFont: monoFont),
    );
    _persist();
    notifyListeners();
  }

  void importJson(String rawJson) {
    final decoded = jsonDecode(rawJson) as Map<String, dynamic>;
    _active = HomeopsThemePack.fromJson(decoded);
    _persist();
    notifyListeners();
  }

  String exportJson() => const JsonEncoder.withIndent('  ').convert(_active.toJson());
}
