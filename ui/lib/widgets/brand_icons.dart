import 'package:material_ui/material_ui.dart';

/// Draws recognizable offline vector brand marks for providers and starter apps.
class BrandGlyph extends StatelessWidget {
  const BrandGlyph({
    super.key,
    required this.id,
    required this.color,
    this.size = 24,
    this.fallbackIcon = Icons.extension_outlined,
  });

  final String id;
  final Color color;
  final double size;
  final IconData fallbackIcon;

  @override
  Widget build(BuildContext context) {
    final key = id.toLowerCase();
    switch (key) {
      case 'cloudflare':
        return CustomPaint(size: Size.square(size), painter: _CloudflarePainter(color));
      case 'tailscale':
        return CustomPaint(size: Size.square(size), painter: _TailscalePainter(color));
      case 'route53':
        return CustomPaint(size: Size.square(size), painter: _Route53Painter(color));
      case 'caddy':
        return CustomPaint(size: Size.square(size), painter: _CaddyPainter(color));
      case 'acme_dns01':
        return CustomPaint(size: Size.square(size), painter: _AcmePainter(color));
      case 'local_ca':
        return CustomPaint(size: Size.square(size), painter: _LocalCAPainter(color));
      case 'docker_compose':
        return CustomPaint(size: Size.square(size), painter: _DockerPainter(color));
      case 'vaultwarden':
        return CustomPaint(size: Size.square(size), painter: _VaultwardenPainter(color));
      case 'uptime-kuma':
        return CustomPaint(size: Size.square(size), painter: _UptimeKumaPainter(color));
      case 'filebrowser':
        return CustomPaint(size: Size.square(size), painter: _FileBrowserPainter(color));
      default:
        return Icon(fallbackIcon, size: size, color: color);
    }
  }
}

class _CloudflarePainter extends CustomPainter {
  const _CloudflarePainter(this.color);
  final Color color;

  @override
  void paint(Canvas canvas, Size size) {
    final w = size.width;
    final h = size.height;
    final fill = Paint()
      ..color = color
      ..style = PaintingStyle.fill;

    final cloud = Path()
      ..moveTo(w * 0.22, h * 0.72)
      ..lineTo(w * 0.79, h * 0.72)
      ..cubicTo(w * 0.90, h * 0.72, w * 0.95, h * 0.58, w * 0.87, h * 0.49)
      ..cubicTo(w * 0.84, h * 0.45, w * 0.79, h * 0.44, w * 0.74, h * 0.45)
      ..cubicTo(w * 0.72, h * 0.30, w * 0.59, h * 0.22, w * 0.46, h * 0.25)
      ..cubicTo(w * 0.36, h * 0.27, w * 0.29, h * 0.35, w * 0.27, h * 0.44)
      ..cubicTo(w * 0.16, h * 0.44, w * 0.08, h * 0.52, w * 0.09, h * 0.62)
      ..cubicTo(w * 0.10, h * 0.68, w * 0.15, h * 0.72, w * 0.22, h * 0.72)
      ..close();
    canvas.drawPath(cloud, fill);

    final ray = Paint()
      ..color = color.withValues(alpha: 0.45)
      ..strokeWidth = w * 0.07
      ..strokeCap = StrokeCap.round
      ..style = PaintingStyle.stroke;
    canvas.drawLine(Offset(w * 0.77, h * 0.24), Offset(w * 0.88, h * 0.21), ray);
    canvas.drawLine(Offset(w * 0.82, h * 0.34), Offset(w * 0.94, h * 0.34), ray);
  }

  @override
  bool shouldRepaint(covariant _CloudflarePainter old) => old.color != color;
}

class _TailscalePainter extends CustomPainter {
  const _TailscalePainter(this.color);
  final Color color;

  @override
  void paint(Canvas canvas, Size size) {
    // Classic 3x3 Tailscale dot grid: top row muted, middle/bottom highlighted T-dots.
    final active = Paint()..color = color;
    final muted = Paint()..color = color.withValues(alpha: 0.28);
    final r = size.width * 0.115;
    final positions = [0.22, 0.50, 0.78];

    for (var row = 0; row < 3; row++) {
      for (var col = 0; col < 3; col++) {
        final isLit = row == 1 || (row == 2 && col == 1);
        canvas.drawCircle(
          Offset(size.width * positions[col], size.height * positions[row]),
          r,
          isLit ? active : muted,
        );
      }
    }
  }

  @override
  bool shouldRepaint(covariant _TailscalePainter old) => old.color != color;
}

class _Route53Painter extends CustomPainter {
  const _Route53Painter(this.color);
  final Color color;

  @override
  void paint(Canvas canvas, Size size) {
    final w = size.width;
    final h = size.height;
    final stroke = Paint()
      ..color = color
      ..strokeWidth = w * 0.085
      ..strokeCap = StrokeCap.round
      ..strokeJoin = StrokeJoin.round
      ..style = PaintingStyle.stroke;
    final fill = Paint()..color = color;

    // Central trunk and diverging DNS route arrows
    canvas.drawLine(Offset(w * 0.5, h * 0.86), Offset(w * 0.5, h * 0.26), stroke);
    canvas.drawLine(Offset(w * 0.22, h * 0.44), Offset(w * 0.5, h * 0.22), stroke);
    canvas.drawLine(Offset(w * 0.78, h * 0.44), Offset(w * 0.5, h * 0.22), stroke);
    canvas.drawCircle(Offset(w * 0.22, h * 0.44), w * 0.09, fill);
    canvas.drawCircle(Offset(w * 0.78, h * 0.44), w * 0.09, fill);
    canvas.drawCircle(Offset(w * 0.5, h * 0.19), w * 0.10, fill);
    canvas.drawLine(Offset(w * 0.34, h * 0.86), Offset(w * 0.66, h * 0.86), stroke);
  }

  @override
  bool shouldRepaint(covariant _Route53Painter old) => old.color != color;
}

class _CaddyPainter extends CustomPainter {
  const _CaddyPainter(this.color);
  final Color color;

  @override
  void paint(Canvas canvas, Size size) {
    final w = size.width;
    final h = size.height;
    final stroke = Paint()
      ..color = color
      ..strokeWidth = w * 0.09
      ..strokeCap = StrokeCap.round
      ..strokeJoin = StrokeJoin.round
      ..style = PaintingStyle.stroke;
    final fill = Paint()
      ..color = color.withValues(alpha: 0.22)
      ..style = PaintingStyle.fill;

    // Padlock / HTTPS gateway arch
    final shackle = Rect.fromLTWH(w * 0.30, h * 0.14, w * 0.40, h * 0.40);
    canvas.drawArc(shackle, 3.14159, 3.14159, false, stroke);
    final body = RRect.fromRectAndRadius(
      Rect.fromLTWH(w * 0.20, h * 0.38, w * 0.60, h * 0.46),
      Radius.circular(w * 0.12),
    );
    canvas.drawRRect(body, fill);
    canvas.drawRRect(body, stroke);
    // Routing arrow inside proxy lock
    canvas.drawLine(Offset(w * 0.34, h * 0.61), Offset(w * 0.64, h * 0.61), stroke);
    canvas.drawLine(Offset(w * 0.54, h * 0.51), Offset(w * 0.65, h * 0.61), stroke);
    canvas.drawLine(Offset(w * 0.54, h * 0.71), Offset(w * 0.65, h * 0.61), stroke);
  }

  @override
  bool shouldRepaint(covariant _CaddyPainter old) => old.color != color;
}

class _AcmePainter extends CustomPainter {
  const _AcmePainter(this.color);
  final Color color;

  @override
  void paint(Canvas canvas, Size size) {
    final w = size.width;
    final h = size.height;
    final stroke = Paint()
      ..color = color
      ..strokeWidth = w * 0.085
      ..strokeCap = StrokeCap.round
      ..style = PaintingStyle.stroke;
    final fill = Paint()..color = color;

    canvas.drawCircle(Offset(w * 0.5, h * 0.5), w * 0.36, stroke);
    final lock = RRect.fromRectAndRadius(
      Rect.fromLTWH(w * 0.33, h * 0.46, w * 0.34, h * 0.26),
      Radius.circular(w * 0.07),
    );
    canvas.drawRRect(lock, fill);
    canvas.drawArc(
      Rect.fromLTWH(w * 0.39, h * 0.28, w * 0.22, h * 0.24),
      3.14159,
      3.14159,
      false,
      stroke,
    );
  }

  @override
  bool shouldRepaint(covariant _AcmePainter old) => old.color != color;
}

class _LocalCAPainter extends CustomPainter {
  const _LocalCAPainter(this.color);
  final Color color;

  @override
  void paint(Canvas canvas, Size size) {
    final w = size.width;
    final h = size.height;
    final stroke = Paint()
      ..color = color
      ..strokeWidth = w * 0.085
      ..strokeJoin = StrokeJoin.round
      ..strokeCap = StrokeCap.round
      ..style = PaintingStyle.stroke;
    final fill = Paint()
      ..color = color.withValues(alpha: 0.18)
      ..style = PaintingStyle.fill;

    final shield = Path()
      ..moveTo(w * 0.5, h * 0.12)
      ..lineTo(w * 0.84, h * 0.26)
      ..lineTo(w * 0.84, h * 0.54)
      ..cubicTo(w * 0.84, h * 0.72, w * 0.68, h * 0.84, w * 0.5, h * 0.90)
      ..cubicTo(w * 0.32, h * 0.84, w * 0.16, h * 0.72, w * 0.16, h * 0.54)
      ..lineTo(w * 0.16, h * 0.26)
      ..close();
    canvas.drawPath(shield, fill);
    canvas.drawPath(shield, stroke);

    final check = Path()
      ..moveTo(w * 0.34, h * 0.51)
      ..lineTo(w * 0.46, h * 0.63)
      ..lineTo(w * 0.68, h * 0.39);
    canvas.drawPath(check, stroke);
  }

  @override
  bool shouldRepaint(covariant _LocalCAPainter old) => old.color != color;
}

class _DockerPainter extends CustomPainter {
  const _DockerPainter(this.color);
  final Color color;

  @override
  void paint(Canvas canvas, Size size) {
    final w = size.width;
    final h = size.height;
    final fill = Paint()..color = color;
    final r = Radius.circular(w * 0.04);

    // Container blocks stacked like Docker's whale cargo
    final cells = [
      Rect.fromLTWH(w * 0.22, h * 0.38, w * 0.14, h * 0.12),
      Rect.fromLTWH(w * 0.39, h * 0.38, w * 0.14, h * 0.12),
      Rect.fromLTWH(w * 0.56, h * 0.38, w * 0.14, h * 0.12),
      Rect.fromLTWH(w * 0.39, h * 0.23, w * 0.14, h * 0.12),
      Rect.fromLTWH(w * 0.56, h * 0.23, w * 0.14, h * 0.12),
    ];
    for (final c in cells) {
      canvas.drawRRect(RRect.fromRectAndRadius(c, r), fill);
    }

    // Curved container ship hull
    final hull = Path()
      ..moveTo(w * 0.12, h * 0.54)
      ..lineTo(w * 0.80, h * 0.54)
      ..cubicTo(w * 0.90, h * 0.52, w * 0.93, h * 0.42, w * 0.88, h * 0.38)
      ..cubicTo(w * 0.85, h * 0.68, w * 0.66, h * 0.82, w * 0.44, h * 0.82)
      ..cubicTo(w * 0.24, h * 0.82, w * 0.12, h * 0.70, w * 0.12, h * 0.54)
      ..close();
    canvas.drawPath(hull, fill);
  }

  @override
  bool shouldRepaint(covariant _DockerPainter old) => old.color != color;
}

class _VaultwardenPainter extends CustomPainter {
  const _VaultwardenPainter(this.color);
  final Color color;

  @override
  void paint(Canvas canvas, Size size) {
    final w = size.width;
    final h = size.height;
    final stroke = Paint()
      ..color = color
      ..strokeWidth = w * 0.085
      ..strokeJoin = StrokeJoin.round
      ..style = PaintingStyle.stroke;
    final fill = Paint()
      ..color = color.withValues(alpha: 0.2)
      ..style = PaintingStyle.fill;
    final solid = Paint()..color = color;

    final shield = Path()
      ..moveTo(w * 0.5, h * 0.12)
      ..lineTo(w * 0.83, h * 0.24)
      ..lineTo(w * 0.83, h * 0.52)
      ..cubicTo(w * 0.83, h * 0.72, w * 0.66, h * 0.85, w * 0.5, h * 0.90)
      ..cubicTo(w * 0.34, h * 0.85, w * 0.17, h * 0.72, w * 0.17, h * 0.52)
      ..lineTo(w * 0.17, h * 0.24)
      ..close();
    canvas.drawPath(shield, fill);
    canvas.drawPath(shield, stroke);

    canvas.drawCircle(Offset(w * 0.5, h * 0.44), w * 0.095, solid);
    final keyhole = Path()
      ..moveTo(w * 0.45, h * 0.49)
      ..lineTo(w * 0.55, h * 0.49)
      ..lineTo(w * 0.58, h * 0.69)
      ..lineTo(w * 0.42, h * 0.69)
      ..close();
    canvas.drawPath(keyhole, solid);
  }

  @override
  bool shouldRepaint(covariant _VaultwardenPainter old) => old.color != color;
}

class _UptimeKumaPainter extends CustomPainter {
  const _UptimeKumaPainter(this.color);
  final Color color;

  @override
  void paint(Canvas canvas, Size size) {
    final w = size.width;
    final h = size.height;
    final stroke = Paint()
      ..color = color
      ..strokeWidth = w * 0.095
      ..strokeCap = StrokeCap.round
      ..strokeJoin = StrokeJoin.round
      ..style = PaintingStyle.stroke;
    final bg = Paint()
      ..color = color.withValues(alpha: 0.16)
      ..style = PaintingStyle.fill;

    canvas.drawCircle(Offset(w * 0.5, h * 0.5), w * 0.38, bg);
    canvas.drawCircle(Offset(w * 0.5, h * 0.5), w * 0.38, stroke..strokeWidth = w * 0.075);

    final pulse = Path()
      ..moveTo(w * 0.20, h * 0.54)
      ..lineTo(w * 0.34, h * 0.54)
      ..lineTo(w * 0.43, h * 0.30)
      ..lineTo(w * 0.54, h * 0.70)
      ..lineTo(w * 0.63, h * 0.46)
      ..lineTo(w * 0.69, h * 0.54)
      ..lineTo(w * 0.80, h * 0.54);
    canvas.drawPath(pulse, stroke..strokeWidth = w * 0.09);
  }

  @override
  bool shouldRepaint(covariant _UptimeKumaPainter old) => old.color != color;
}

class _FileBrowserPainter extends CustomPainter {
  const _FileBrowserPainter(this.color);
  final Color color;

  @override
  void paint(Canvas canvas, Size size) {
    final w = size.width;
    final h = size.height;
    final stroke = Paint()
      ..color = color
      ..strokeWidth = w * 0.08
      ..strokeJoin = StrokeJoin.round
      ..strokeCap = StrokeCap.round
      ..style = PaintingStyle.stroke;
    final fill = Paint()
      ..color = color.withValues(alpha: 0.2)
      ..style = PaintingStyle.fill;

    final folder = Path()
      ..moveTo(w * 0.14, h * 0.26)
      ..lineTo(w * 0.42, h * 0.26)
      ..lineTo(w * 0.50, h * 0.35)
      ..lineTo(w * 0.86, h * 0.35)
      ..lineTo(w * 0.86, h * 0.78)
      ..lineTo(w * 0.14, h * 0.78)
      ..close();
    canvas.drawPath(folder, fill);
    canvas.drawPath(folder, stroke);
    canvas.drawLine(Offset(w * 0.30, h * 0.53), Offset(w * 0.70, h * 0.53), stroke);
    canvas.drawLine(Offset(w * 0.30, h * 0.64), Offset(w * 0.56, h * 0.64), stroke);
  }

  @override
  bool shouldRepaint(covariant _FileBrowserPainter old) => old.color != color;
}

/// 2-color Material Design app icon with curved edges for HomeOps.
class HomeopsAppIcon extends StatelessWidget {
  const HomeopsAppIcon({
    super.key,
    this.size = 32,
    this.backgroundColor = const Color(0xFF131926),
    this.foregroundColor = const Color(0xFF38BDF8),
  });

  final double size;
  final Color backgroundColor;
  final Color foregroundColor;

  @override
  Widget build(BuildContext context) {
    return CustomPaint(
      size: Size.square(size),
      painter: _HomeopsAppIconPainter(
        backgroundColor: backgroundColor,
        foregroundColor: foregroundColor,
      ),
    );
  }
}

class _HomeopsAppIconPainter extends CustomPainter {
  const _HomeopsAppIconPainter({
    required this.backgroundColor,
    required this.foregroundColor,
  });

  final Color backgroundColor;
  final Color foregroundColor;

  @override
  void paint(Canvas canvas, Size size) {
    final w = size.width;
    final h = size.height;

    final bgPaint = Paint()
      ..color = backgroundColor
      ..style = PaintingStyle.fill;
    canvas.drawRRect(
      RRect.fromRectAndRadius(
        Rect.fromLTWH(0, 0, w, h),
        Radius.circular(w * 0.22),
      ),
      bgPaint,
    );

    final roofPaint = Paint()
      ..color = foregroundColor
      ..strokeWidth = w * 0.092
      ..strokeCap = StrokeCap.round
      ..strokeJoin = StrokeJoin.round
      ..style = PaintingStyle.stroke;

    final roofPath = Path()
      ..moveTo(w * 0.21, h * 0.46)
      ..lineTo(w * 0.50, h * 0.24)
      ..lineTo(w * 0.79, h * 0.46);
    canvas.drawPath(roofPath, roofPaint);

    final fgFill = Paint()
      ..color = foregroundColor
      ..style = PaintingStyle.fill;

    canvas.drawRRect(
      RRect.fromRectAndRadius(
        Rect.fromLTWH(w * 0.30, h * 0.483, w * 0.40, h * 0.124),
        Radius.circular(w * 0.042),
      ),
      fgFill,
    );
    canvas.drawRRect(
      RRect.fromRectAndRadius(
        Rect.fromLTWH(w * 0.30, h * 0.653, w * 0.40, h * 0.124),
        Radius.circular(w * 0.042),
      ),
      fgFill,
    );

    canvas.drawCircle(Offset(w * 0.365, h * 0.545), w * 0.023, bgPaint);
    canvas.drawCircle(Offset(w * 0.365, h * 0.715), w * 0.023, bgPaint);
  }

  @override
  bool shouldRepaint(covariant _HomeopsAppIconPainter old) =>
      old.backgroundColor != backgroundColor ||
      old.foregroundColor != foregroundColor;
}
