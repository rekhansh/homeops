import 'package:material_ui/material_ui.dart';

/// ThemeExtension exposing semantic homelab status, surface, sizing, and font tokens to widgets.
class HomeopsPalette extends ThemeExtension<HomeopsPalette> {
  const HomeopsPalette({
    required this.elevated,
    required this.muted,
    required this.healthy,
    required this.warning,
    required this.error,
    required this.border,
    required this.monoFont,
    this.buttonHeight = 40.0,
  });

  final Color elevated;
  final Color muted;
  final Color healthy;
  final Color warning;
  final Color error;
  final Color border;
  final String monoFont;
  final double buttonHeight;

  @override
  HomeopsPalette copyWith({
    Color? elevated,
    Color? muted,
    Color? healthy,
    Color? warning,
    Color? error,
    Color? border,
    String? monoFont,
    double? buttonHeight,
  }) =>
      HomeopsPalette(
        elevated: elevated ?? this.elevated,
        muted: muted ?? this.muted,
        healthy: healthy ?? this.healthy,
        warning: warning ?? this.warning,
        error: error ?? this.error,
        border: border ?? this.border,
        monoFont: monoFont ?? this.monoFont,
        buttonHeight: buttonHeight ?? this.buttonHeight,
      );

  @override
  HomeopsPalette lerp(ThemeExtension<HomeopsPalette>? other, double t) {
    if (other is! HomeopsPalette) return this;
    return HomeopsPalette(
      elevated: Color.lerp(elevated, other.elevated, t) ?? elevated,
      muted: Color.lerp(muted, other.muted, t) ?? muted,
      healthy: Color.lerp(healthy, other.healthy, t) ?? healthy,
      warning: Color.lerp(warning, other.warning, t) ?? warning,
      error: Color.lerp(error, other.error, t) ?? error,
      border: Color.lerp(border, other.border, t) ?? border,
      monoFont: t < 0.5 ? monoFont : other.monoFont,
      buttonHeight: buttonHeight + (other.buttonHeight - buttonHeight) * t,
    );
  }
}

class HomeopsTokens {
  const HomeopsTokens({
    required this.bgCanvas,
    required this.bgSurface,
    required this.bgElevated,
    required this.textPrimary,
    required this.textMuted,
    required this.accentPrimary,
    required this.statusHealthy,
    required this.statusWarning,
    required this.statusError,
    required this.borderSubtle,
    required this.radiusCard,
    required this.radiusControl,
    required this.density,
    required this.uiFont,
    required this.monoFont,
    this.buttonHeight,
    this.buttonPaddingH = 14.0,
    this.iconSizeControl = 16.0,
  });

  final Color bgCanvas;
  final Color bgSurface;
  final Color bgElevated;
  final Color textPrimary;
  final Color textMuted;
  final Color accentPrimary;
  final Color statusHealthy;
  final Color statusWarning;
  final Color statusError;
  final Color borderSubtle;
  final double radiusCard;
  final double radiusControl;
  final String density;
  final String uiFont;
  final String monoFont;
  final double? buttonHeight;
  final double buttonPaddingH;
  final double iconSizeControl;

  double get effectiveButtonHeight =>
      buttonHeight ?? (density == 'compact' ? 36.0 : 40.0);

  factory HomeopsTokens.fromJson(Map<String, dynamic> json) => HomeopsTokens(
        bgCanvas: parseHexColor(json['bgCanvas'] as String?, const Color(0xFF0B0F17)),
        bgSurface: parseHexColor(json['bgSurface'] as String?, const Color(0xFF131926)),
        bgElevated: parseHexColor(json['bgElevated'] as String?, const Color(0xFF1C2436)),
        textPrimary: parseHexColor(json['textPrimary'] as String?, const Color(0xFFF1F5F9)),
        textMuted: parseHexColor(json['textMuted'] as String?, const Color(0xFF94A3B8)),
        accentPrimary: parseHexColor(json['accentPrimary'] as String?, const Color(0xFF38BDF8)),
        statusHealthy: parseHexColor(json['statusHealthy'] as String?, const Color(0xFF22C55E)),
        statusWarning: parseHexColor(json['statusWarning'] as String?, const Color(0xFFF59E0B)),
        statusError: parseHexColor(json['statusError'] as String?, const Color(0xFFEF4444)),
        borderSubtle: parseHexColor(json['borderSubtle'] as String?, const Color(0xFF263147)),
        radiusCard: (json['radiusCard'] as num?)?.toDouble() ?? 14.0,
        radiusControl: (json['radiusControl'] as num?)?.toDouble() ?? 10.0,
        density: json['density'] as String? ?? 'comfortable',
        uiFont: json['uiFont'] as String? ?? 'Roboto',
        monoFont: json['monoFont'] as String? ?? 'Roboto Mono',
        buttonHeight: (json['buttonHeight'] as num?)?.toDouble(),
        buttonPaddingH: (json['buttonPaddingH'] as num?)?.toDouble() ?? 14.0,
        iconSizeControl: (json['iconSizeControl'] as num?)?.toDouble() ?? 16.0,
      );

  HomeopsTokens copyWith({
    Color? accentPrimary,
    double? radiusCard,
    double? radiusControl,
    String? density,
    String? uiFont,
    String? monoFont,
    double? buttonHeight,
    double? buttonPaddingH,
    double? iconSizeControl,
  }) =>
      HomeopsTokens(
        bgCanvas: bgCanvas,
        bgSurface: bgSurface,
        bgElevated: bgElevated,
        textPrimary: textPrimary,
        textMuted: textMuted,
        accentPrimary: accentPrimary ?? this.accentPrimary,
        statusHealthy: statusHealthy,
        statusWarning: statusWarning,
        statusError: statusError,
        borderSubtle: borderSubtle,
        radiusCard: radiusCard ?? this.radiusCard,
        radiusControl: radiusControl ?? this.radiusControl,
        density: density ?? this.density,
        uiFont: uiFont ?? this.uiFont,
        monoFont: monoFont ?? this.monoFont,
        buttonHeight: buttonHeight ?? this.buttonHeight,
        buttonPaddingH: buttonPaddingH ?? this.buttonPaddingH,
        iconSizeControl: iconSizeControl ?? this.iconSizeControl,
      );

  Map<String, dynamic> toJson() => {
        'bgCanvas': colorToHex(bgCanvas),
        'bgSurface': colorToHex(bgSurface),
        'bgElevated': colorToHex(bgElevated),
        'textPrimary': colorToHex(textPrimary),
        'textMuted': colorToHex(textMuted),
        'accentPrimary': colorToHex(accentPrimary),
        'statusHealthy': colorToHex(statusHealthy),
        'statusWarning': colorToHex(statusWarning),
        'statusError': colorToHex(statusError),
        'borderSubtle': colorToHex(borderSubtle),
        'radiusCard': radiusCard,
        'radiusControl': radiusControl,
        'density': density,
        'uiFont': uiFont,
        'monoFont': monoFont,
        if (buttonHeight != null) 'buttonHeight': buttonHeight,
        'buttonPaddingH': buttonPaddingH,
        'iconSizeControl': iconSizeControl,
      };
}

class HomeopsThemePack {
  const HomeopsThemePack({
    required this.id,
    required this.name,
    required this.isDark,
    required this.tokens,
  });

  final String id;
  final String name;
  final bool isDark;
  final HomeopsTokens tokens;

  factory HomeopsThemePack.fromJson(Map<String, dynamic> json) => HomeopsThemePack(
        id: json['id'] as String? ?? 'custom',
        name: json['name'] as String? ?? 'Custom Theme',
        isDark: (json['mode'] as String? ?? 'dark') != 'light',
        tokens: HomeopsTokens.fromJson(
          (json['tokens'] as Map<String, dynamic>?) ?? const {},
        ),
      );

  Map<String, dynamic> toJson() => {
        'id': id,
        'name': name,
        'mode': isDark ? 'dark' : 'light',
        'tokens': tokens.toJson(),
      };

  ThemeData toThemeData() {
    final brightness = isDark ? Brightness.dark : Brightness.light;
    final visualDensity =
        tokens.density == 'compact' ? VisualDensity.compact : VisualDensity.standard;
    final onPrimary = isDark ? const Color(0xFF081018) : Colors.white;
    final ctrlShape = RoundedRectangleBorder(
      borderRadius: BorderRadius.circular(tokens.radiusControl),
    );
    final btnHeight = tokens.effectiveButtonHeight;
    final btnPadding = EdgeInsets.symmetric(horizontal: tokens.buttonPaddingH);
    const btnTextStyle = TextStyle(fontSize: 13, fontWeight: FontWeight.w500);

    ButtonStyle uniformButtonStyle({BorderSide? side, Color? bg}) => ButtonStyle(
          shape: WidgetStatePropertyAll(ctrlShape),
          elevation: const WidgetStatePropertyAll(0),
          minimumSize: WidgetStatePropertyAll(Size(0, btnHeight)),
          maximumSize: WidgetStatePropertyAll(Size(double.infinity, btnHeight)),
          padding: WidgetStatePropertyAll(btnPadding),
          tapTargetSize: MaterialTapTargetSize.shrinkWrap,
          visualDensity: VisualDensity.standard,
          iconSize: WidgetStatePropertyAll(tokens.iconSizeControl),
          textStyle: const WidgetStatePropertyAll(btnTextStyle),
          backgroundColor: bg == null ? null : WidgetStatePropertyAll(bg),
          side: side == null ? null : WidgetStatePropertyAll(side),
        );

    final effectiveUIFont = tokens.uiFont == 'System' ? null : tokens.uiFont;
    final uiFallbacks = _fallbacksForFont(tokens.uiFont);

    final baseTheme = ThemeData(useMaterial3: true, brightness: brightness);
    final textTheme = baseTheme.textTheme.apply(
      fontFamily: effectiveUIFont,
      fontFamilyFallback: uiFallbacks,
      bodyColor: tokens.textPrimary,
      displayColor: tokens.textPrimary,
    );
    final primaryTextTheme = baseTheme.primaryTextTheme.apply(
      fontFamily: effectiveUIFont,
      fontFamilyFallback: uiFallbacks,
    );

    return ThemeData(
      useMaterial3: true,
      brightness: brightness,
      visualDensity: visualDensity,
      fontFamily: effectiveUIFont,
      fontFamilyFallback: uiFallbacks,
      textTheme: textTheme,
      primaryTextTheme: primaryTextTheme,
      scaffoldBackgroundColor: tokens.bgCanvas,
      dividerColor: tokens.borderSubtle,
      extensions: [
        HomeopsPalette(
          elevated: tokens.bgElevated,
          muted: tokens.textMuted,
          healthy: tokens.statusHealthy,
          warning: tokens.statusWarning,
          error: tokens.statusError,
          border: tokens.borderSubtle,
          monoFont: tokens.monoFont,
          buttonHeight: btnHeight,
        ),
      ],
      colorScheme: ColorScheme(
        brightness: brightness,
        primary: tokens.accentPrimary,
        onPrimary: onPrimary,
        secondary: tokens.bgElevated,
        onSecondary: tokens.textPrimary,
        error: tokens.statusError,
        onError: Colors.white,
        surface: tokens.bgSurface,
        onSurface: tokens.textPrimary,
        onSurfaceVariant: tokens.textMuted,
        outline: tokens.borderSubtle,
      ),
      appBarTheme: AppBarTheme(
        backgroundColor: tokens.bgSurface,
        foregroundColor: tokens.textPrimary,
        elevation: 0,
        scrolledUnderElevation: 0,
        surfaceTintColor: Colors.transparent,
        shape: Border(bottom: BorderSide(color: tokens.borderSubtle)),
      ),
      tabBarTheme: TabBarThemeData(
        labelColor: tokens.accentPrimary,
        unselectedLabelColor: tokens.textMuted,
        indicatorColor: tokens.accentPrimary,
        dividerColor: tokens.borderSubtle,
      ),
      snackBarTheme: SnackBarThemeData(
        behavior: SnackBarBehavior.floating,
        backgroundColor: tokens.bgElevated,
        contentTextStyle: TextStyle(color: tokens.textPrimary),
        shape: RoundedRectangleBorder(
          borderRadius: BorderRadius.circular(tokens.radiusControl),
          side: BorderSide(color: tokens.borderSubtle),
        ),
      ),
      navigationBarTheme: NavigationBarThemeData(
        backgroundColor: tokens.bgSurface,
        indicatorColor: tokens.accentPrimary.withValues(alpha: 0.16),
      ),
      cardTheme: CardThemeData(
        color: tokens.bgSurface,
        elevation: 0,
        margin: EdgeInsets.zero,
        shape: RoundedRectangleBorder(
          borderRadius: BorderRadius.circular(tokens.radiusCard),
          side: BorderSide(color: tokens.borderSubtle),
        ),
      ),
      dialogTheme: DialogThemeData(
        backgroundColor: tokens.bgSurface,
        shape: RoundedRectangleBorder(
          borderRadius: BorderRadius.circular(tokens.radiusCard),
          side: BorderSide(color: tokens.borderSubtle),
        ),
      ),
      filledButtonTheme: FilledButtonThemeData(
        style: uniformButtonStyle(),
      ),
      outlinedButtonTheme: OutlinedButtonThemeData(
        style: uniformButtonStyle(
          bg: tokens.bgElevated.withValues(alpha: 0.45),
          side: BorderSide(color: tokens.borderSubtle.withValues(alpha: 0.85)),
        ),
      ),
      textButtonTheme: TextButtonThemeData(
        style: uniformButtonStyle(),
      ),
      elevatedButtonTheme: ElevatedButtonThemeData(
        style: uniformButtonStyle(),
      ),
      iconButtonTheme: IconButtonThemeData(
        style: ButtonStyle(
          shape: WidgetStatePropertyAll(ctrlShape),
          minimumSize: WidgetStatePropertyAll(Size(btnHeight, btnHeight)),
          fixedSize: WidgetStatePropertyAll(Size(btnHeight, btnHeight)),
          padding: const WidgetStatePropertyAll(EdgeInsets.zero),
          iconSize: WidgetStatePropertyAll(tokens.iconSizeControl + 2),
          tapTargetSize: MaterialTapTargetSize.shrinkWrap,
          visualDensity: VisualDensity.standard,
        ),
      ),
      segmentedButtonTheme: SegmentedButtonThemeData(
        style: ButtonStyle(
          minimumSize: WidgetStatePropertyAll(Size(0, btnHeight)),
          maximumSize: WidgetStatePropertyAll(Size(double.infinity, btnHeight)),
          tapTargetSize: MaterialTapTargetSize.shrinkWrap,
          visualDensity: VisualDensity.standard,
          shape: WidgetStatePropertyAll(ctrlShape),
          side: WidgetStatePropertyAll(BorderSide(color: tokens.borderSubtle)),
          textStyle: const WidgetStatePropertyAll(TextStyle(fontSize: 12.5, fontWeight: FontWeight.w500)),
        ),
      ),
      popupMenuTheme: PopupMenuThemeData(
        color: tokens.bgSurface,
        shape: RoundedRectangleBorder(
          borderRadius: BorderRadius.circular(tokens.radiusControl),
          side: BorderSide(color: tokens.borderSubtle),
        ),
      ),
      tooltipTheme: TooltipThemeData(
        decoration: BoxDecoration(
          color: tokens.bgElevated,
          borderRadius: BorderRadius.circular(tokens.radiusControl * 0.7),
          border: Border.all(color: tokens.borderSubtle),
        ),
        textStyle: TextStyle(fontSize: 12, color: tokens.textPrimary),
      ),
      chipTheme: ChipThemeData(
        backgroundColor: tokens.bgElevated,
        selectedColor: tokens.accentPrimary.withValues(alpha: 0.18),
        side: BorderSide(color: tokens.borderSubtle),
        shape: RoundedRectangleBorder(borderRadius: BorderRadius.circular(999)),
        padding: const EdgeInsets.symmetric(horizontal: 12, vertical: 8),
        labelPadding: const EdgeInsets.symmetric(horizontal: 4),
      ),
      inputDecorationTheme: InputDecorationTheme(
        filled: true,
        fillColor: tokens.bgElevated,
        isDense: true,
        constraints: BoxConstraints(minHeight: btnHeight),
        contentPadding: const EdgeInsets.symmetric(horizontal: 14, vertical: 9),
        border: OutlineInputBorder(
          borderRadius: BorderRadius.circular(tokens.radiusControl),
          borderSide: BorderSide(color: tokens.borderSubtle),
        ),
        enabledBorder: OutlineInputBorder(
          borderRadius: BorderRadius.circular(tokens.radiusControl),
          borderSide: BorderSide(color: tokens.borderSubtle),
        ),
        focusedBorder: OutlineInputBorder(
          borderRadius: BorderRadius.circular(tokens.radiusControl),
          borderSide: BorderSide(color: tokens.accentPrimary, width: 1.5),
        ),
      ),
    );
  }
}

List<String> _fallbacksForFont(String font) {
  switch (font) {
    case 'Roboto Condensed':
      return const ['Roboto', 'Arial Narrow', 'sans-serif'];
    case 'Roboto Slab':
      return const ['Georgia', 'Times New Roman', 'serif'];
    case 'Roboto Mono':
    case 'Consolas':
    case 'Courier New':
      return const ['Roboto Mono', 'Consolas', 'Courier New', 'monospace'];
    case 'System':
      return const ['Segoe UI', 'sans-serif'];
    default:
      return const ['Roboto', 'Segoe UI', 'sans-serif'];
  }
}

Color parseHexColor(String? hex, Color fallback) {
  if (hex == null || hex.isEmpty) return fallback;
  final clean = hex.replaceFirst('#', '');
  if (clean.length == 6) {
    final val = int.tryParse('FF$clean', radix: 16);
    if (val != null) return Color(val);
  }
  if (clean.length == 8) {
    final val = int.tryParse(clean, radix: 16);
    if (val != null) return Color(val);
  }
  return fallback;
}

String colorToHex(Color c) {
  final argb = c.toARGB32();
  final rgb = (argb & 0x00FFFFFF).toRadixString(16).padLeft(6, '0').toUpperCase();
  return '#$rgb';
}
