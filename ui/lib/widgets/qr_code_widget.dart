import 'dart:convert';
import 'dart:math' as math;

import 'package:material_ui/material_ui.dart';

/// Pure-Dart ISO/IEC 18004 QR Code encoder (Byte mode, Error Correction Level L, Versions 1-10)
/// and Crisp CustomPainter widget with zero external dependencies.
class QrMatrix {
  QrMatrix._(this.size, this.modules);

  final int size;
  final List<List<bool>> modules;

  bool isDark(int row, int col) => modules[row][col];

  static QrMatrix encode(String text) {
    final bytes = utf8.encode(text);
    final spec = _selectSpec(bytes.length);
    final dataCodewords = _encodeDataCodewords(bytes, spec);
    final finalCodewords = _interleaveAndAddEcc(dataCodewords, spec);

    final size = spec.version * 4 + 17;
    final grid = List.generate(size, (_) => List<bool>.filled(size, false));
    final isFunc = List.generate(size, (_) => List<bool>.filled(size, false));

    _placeFunctionPatterns(grid, isFunc, spec.version, size);
    _placeDataBits(grid, isFunc, finalCodewords, size);

    int bestMask = 0;
    int bestPenalty = 1 << 30;
    for (int mask = 0; mask < 8; mask++) {
      final candidate = _cloneGrid(grid);
      _applyMask(candidate, isFunc, mask, size);
      _drawFormatBits(candidate, mask, size);
      final penalty = _penaltyScore(candidate, size);
      if (penalty < bestPenalty) {
        bestPenalty = penalty;
        bestMask = mask;
      }
    }

    _applyMask(grid, isFunc, bestMask, size);
    _drawFormatBits(grid, bestMask, size);
    return QrMatrix._(size, grid);
  }
}

class _QrVersionSpec {
  const _QrVersionSpec(this.version, this.dataCodewords, this.ecPerBlock, this.blocksG1, this.blocksG2);
  final int version;
  final int dataCodewords;
  final int ecPerBlock;
  final int blocksG1;
  final int blocksG2;

  int get totalBlocks => blocksG1 + blocksG2;
}

const List<_QrVersionSpec> _specsLevelL = [
  _QrVersionSpec(1, 19, 7, 1, 0),
  _QrVersionSpec(2, 34, 10, 1, 0),
  _QrVersionSpec(3, 55, 15, 1, 0),
  _QrVersionSpec(4, 80, 20, 1, 0),
  _QrVersionSpec(5, 108, 26, 1, 0),
  _QrVersionSpec(6, 136, 18, 2, 0),
  _QrVersionSpec(7, 156, 20, 2, 0),
  _QrVersionSpec(8, 194, 24, 2, 0),
  _QrVersionSpec(9, 232, 30, 2, 0),
  _QrVersionSpec(10, 274, 18, 2, 2),
];

_QrVersionSpec _selectSpec(int byteLen) {
  for (final spec in _specsLevelL) {
    final countBits = spec.version <= 9 ? 8 : 16;
    final capacityBytes = (spec.dataCodewords * 8 - 4 - countBits) ~/ 8;
    if (byteLen <= capacityBytes) return spec;
  }
  throw ArgumentError('QR payload too long ($byteLen bytes; max 271 bytes)');
}

List<int> _encodeDataCodewords(List<int> bytes, _QrVersionSpec spec) {
  final bits = <int>[];
  void pushBits(int val, int len) {
    for (int i = len - 1; i >= 0; i--) {
      bits.add((val >> i) & 1);
    }
  }

  pushBits(0x4, 4); // Byte mode
  pushBits(bytes.length, spec.version <= 9 ? 8 : 16);
  for (final b in bytes) {
    pushBits(b, 8);
  }

  final maxBits = spec.dataCodewords * 8;
  final terminator = math.min(4, maxBits - bits.length);
  for (int i = 0; i < terminator; i++) {
    bits.add(0);
  }
  while (bits.length % 8 != 0) {
    bits.add(0);
  }

  final out = <int>[];
  for (int i = 0; i < bits.length; i += 8) {
    int byte = 0;
    for (int j = 0; j < 8; j++) {
      byte = (byte << 1) | bits[i + j];
    }
    out.add(byte);
  }

  var padToggle = true;
  while (out.length < spec.dataCodewords) {
    out.add(padToggle ? 0xEC : 0x11);
    padToggle = !padToggle;
  }
  return out;
}

List<int> _interleaveAndAddEcc(List<int> data, _QrVersionSpec spec) {
  final shortLen = spec.dataCodewords ~/ spec.totalBlocks;
  final dataBlocks = <List<int>>[];
  final eccBlocks = <List<int>>[];
  final gen = _rsGenerator(spec.ecPerBlock);

  int offset = 0;
  for (int b = 0; b < spec.totalBlocks; b++) {
    final len = shortLen + (b >= spec.blocksG1 ? 1 : 0);
    final block = data.sublist(offset, offset + len);
    offset += len;
    dataBlocks.add(block);
    eccBlocks.add(_rsRemainder(block, gen));
  }

  final out = <int>[];
  final maxDataLen = dataBlocks.map((b) => b.length).reduce(math.max);
  for (int i = 0; i < maxDataLen; i++) {
    for (final block in dataBlocks) {
      if (i < block.length) out.add(block[i]);
    }
  }
  for (int i = 0; i < spec.ecPerBlock; i++) {
    for (final ecc in eccBlocks) {
      out.add(ecc[i]);
    }
  }
  return out;
}

List<int> _rsGenerator(int degree) {
  var result = List<int>.filled(degree, 0);
  result[degree - 1] = 1;
  int root = 1;
  for (int i = 0; i < degree; i++) {
    for (int j = 0; j < degree; j++) {
      result[j] = _gfMul(result[j], root);
      if (j + 1 < degree) {
        result[j] ^= result[j + 1];
      }
    }
    root = _gfMul(root, 0x02);
  }
  return result;
}

List<int> _rsRemainder(List<int> data, List<int> gen) {
  final rem = List<int>.filled(gen.length, 0);
  for (final b in data) {
    final factor = b ^ rem[0];
    for (int i = 0; i < rem.length - 1; i++) {
      rem[i] = rem[i + 1];
    }
    rem[rem.length - 1] = 0;
    for (int i = 0; i < gen.length; i++) {
      rem[i] ^= _gfMul(gen[i], factor);
    }
  }
  return rem;
}

int _gfMul(int x, int y) {
  int z = 0;
  for (int i = 7; i >= 0; i--) {
    z = (z << 1) ^ ((z >> 7) * 0x11D);
    z ^= ((y >> i) & 1) * x;
  }
  return z;
}

void _placeFunctionPatterns(List<List<bool>> grid, List<List<bool>> isFunc, int version, int size) {
  void setFn(int r, int c, bool dark) {
    if (r < 0 || r >= size || c < 0 || c >= size) return;
    grid[r][c] = dark;
    isFunc[r][c] = true;
  }

  void drawFinder(int top, int left) {
    for (int dy = -1; dy <= 7; dy++) {
      for (int dx = -1; dx <= 7; dx++) {
        final r = top + dy;
        final c = left + dx;
        if (r < 0 || r >= size || c < 0 || c >= size) continue;
        final dist = math.max((dy - 3).abs(), (dx - 3).abs());
        setFn(r, c, dist != 2 && dist != 4);
      }
    }
  }

  drawFinder(0, 0);
  drawFinder(0, size - 7);
  drawFinder(size - 7, 0);

  // Timing patterns
  for (int i = 8; i < size - 8; i++) {
    setFn(6, i, i.isEven);
    setFn(i, 6, i.isEven);
  }

  // Alignment patterns
  final alignCoords = _alignmentCoords(version, size);
  for (int i = 0; i < alignCoords.length; i++) {
    for (int j = 0; j < alignCoords.length; j++) {
      final isCornerFinder = (i == 0 && j == 0) ||
          (i == 0 && j == alignCoords.length - 1) ||
          (i == alignCoords.length - 1 && j == 0);
      if (isCornerFinder) continue;
      final cy = alignCoords[i];
      final cx = alignCoords[j];
      for (int dy = -2; dy <= 2; dy++) {
        for (int dx = -2; dx <= 2; dx++) {
          setFn(cy + dy, cx + dx, math.max(dy.abs(), dx.abs()) != 1);
        }
      }
    }
  }

  // Format info reserve & dark module
  for (int i = 0; i < 9; i++) {
    if (i != 6) {
      setFn(8, i, false);
      setFn(i, 8, false);
    }
  }
  for (int i = 0; i < 8; i++) {
    setFn(8, size - 1 - i, false);
    setFn(size - 1 - i, 8, false);
  }
  setFn(size - 8, 8, true);

  // Version info (versions 7+)
  if (version >= 7) {
    int rem = version;
    for (int i = 0; i < 12; i++) {
      rem = (rem << 1) ^ ((rem >> 11) * 0x1F25);
    }
    final bits = (version << 12) | rem;
    for (int i = 0; i < 18; i++) {
      final dark = ((bits >> i) & 1) != 0;
      final a = size - 11 + (i % 3);
      final b = i ~/ 3;
      setFn(a, b, dark);
      setFn(b, a, dark);
    }
  }
}

List<int> _alignmentCoords(int version, int size) {
  if (version == 1) return const [];
  final numAlign = version ~/ 7 + 2;
  final step = version == 32 ? 26 : ((version * 4 + numAlign * 2 + 1) ~/ (numAlign * 2 - 2)) * 2;
  final result = List<int>.filled(numAlign, 6);
  for (int i = numAlign - 1, pos = size - 7; i >= 1; i--, pos -= step) {
    result[i] = pos;
  }
  return result;
}

void _placeDataBits(List<List<bool>> grid, List<List<bool>> isFunc, List<int> codewords, int size) {
  int bitIdx = 0;
  final totalBits = codewords.length * 8;
  for (int right = size - 1; right >= 1; right -= 2) {
    if (right == 6) right = 5;
    for (int vert = 0; vert < size; vert++) {
      for (int j = 0; j < 2; j++) {
        final col = right - j;
        final upward = ((right + 1) & 2) == 0;
        final row = upward ? size - 1 - vert : vert;
        if (!isFunc[row][col] && bitIdx < totalBits) {
          final byte = codewords[bitIdx >> 3];
          grid[row][col] = ((byte >> (7 - (bitIdx & 7))) & 1) != 0;
          bitIdx++;
        }
      }
    }
  }
}

void _applyMask(List<List<bool>> grid, List<List<bool>> isFunc, int mask, int size) {
  for (int r = 0; r < size; r++) {
    for (int c = 0; c < size; c++) {
      if (isFunc[r][c]) continue;
      final invert = switch (mask) {
        0 => (r + c) % 2 == 0,
        1 => r % 2 == 0,
        2 => c % 3 == 0,
        3 => (r + c) % 3 == 0,
        4 => ((r ~/ 2) + (c ~/ 3)) % 2 == 0,
        5 => ((r * c) % 2 + (r * c) % 3) == 0,
        6 => (((r * c) % 2) + ((r * c) % 3)) % 2 == 0,
        7 => (((r + c) % 2) + ((r * c) % 3)) % 2 == 0,
        _ => false,
      };
      if (invert) grid[r][c] = !grid[r][c];
    }
  }
}

void _drawFormatBits(List<List<bool>> grid, int mask, int size) {
  const ecLevelL = 1; // 01
  final data = (ecLevelL << 3) | mask;
  int rem = data;
  for (int i = 0; i < 10; i++) {
    rem = (rem << 1) ^ ((rem >> 9) * 0x537);
  }
  final bits = ((data << 10) | rem) ^ 0x5412;

  for (int i = 0; i <= 5; i++) {
    grid[8][i] = ((bits >> i) & 1) != 0;
  }
  grid[8][7] = ((bits >> 6) & 1) != 0;
  grid[8][8] = ((bits >> 7) & 1) != 0;
  grid[7][8] = ((bits >> 8) & 1) != 0;
  for (int i = 9; i < 15; i++) {
    grid[14 - i][8] = ((bits >> i) & 1) != 0;
  }

  for (int i = 0; i < 8; i++) {
    grid[size - 1 - i][8] = ((bits >> i) & 1) != 0;
  }
  for (int i = 8; i < 15; i++) {
    grid[8][size - 15 + i] = ((bits >> i) & 1) != 0;
  }
  grid[size - 8][8] = true;
}

List<List<bool>> _cloneGrid(List<List<bool>> grid) =>
    [for (final row in grid) List<bool>.from(row)];

int _penaltyScore(List<List<bool>> grid, int size) {
  int score = 0;
  for (int r = 0; r < size; r++) {
    int runColor = -1;
    int runLen = 0;
    for (int c = 0; c < size; c++) {
      final v = grid[r][c] ? 1 : 0;
      if (v == runColor) {
        runLen++;
        if (runLen == 5) {
          score += 3;
        } else if (runLen > 5) {
          score += 1;
        }
      } else {
        runColor = v;
        runLen = 1;
      }
    }
  }
  for (int c = 0; c < size; c++) {
    int runColor = -1;
    int runLen = 0;
    for (int r = 0; r < size; r++) {
      final v = grid[r][c] ? 1 : 0;
      if (v == runColor) {
        runLen++;
        if (runLen == 5) {
          score += 3;
        } else if (runLen > 5) {
          score += 1;
        }
      } else {
        runColor = v;
        runLen = 1;
      }
    }
  }
  for (int r = 0; r < size - 1; r++) {
    for (int c = 0; c < size - 1; c++) {
      final v = grid[r][c];
      if (v == grid[r][c + 1] && v == grid[r + 1][c] && v == grid[r + 1][c + 1]) {
        score += 3;
      }
    }
  }
  return score;
}

/// Renders a crisp scannable QR code on a quiet-zone light surface.
class QrCodeWidget extends StatelessWidget {
  const QrCodeWidget({
    super.key,
    required this.data,
    this.size = 196,
    this.foregroundColor = const Color(0xFF0B0F17),
    this.backgroundColor = Colors.white,
  });

  final String data;
  final double size;
  final Color foregroundColor;
  final Color backgroundColor;

  @override
  Widget build(BuildContext context) {
    final matrix = QrMatrix.encode(data);
    return Container(
      width: size,
      height: size,
      padding: const EdgeInsets.all(12),
      decoration: BoxDecoration(
        color: backgroundColor,
        borderRadius: BorderRadius.circular(14),
      ),
      child: CustomPaint(
        painter: _QrPainter(matrix: matrix, foregroundColor: foregroundColor),
      ),
    );
  }
}

class _QrPainter extends CustomPainter {
  const _QrPainter({required this.matrix, required this.foregroundColor});

  final QrMatrix matrix;
  final Color foregroundColor;

  @override
  void paint(Canvas canvas, Size size) {
    final paint = Paint()
      ..color = foregroundColor
      ..style = PaintingStyle.fill;
    final cell = size.width / matrix.size;
    for (int r = 0; r < matrix.size; r++) {
      for (int c = 0; c < matrix.size; c++) {
        if (matrix.isDark(r, c)) {
          canvas.drawRect(
            Rect.fromLTWH(c * cell, r * cell, cell + 0.3, cell + 0.3),
            paint,
          );
        }
      }
    }
  }

  @override
  bool shouldRepaint(covariant _QrPainter oldDelegate) =>
      oldDelegate.matrix != matrix || oldDelegate.foregroundColor != foregroundColor;
}
