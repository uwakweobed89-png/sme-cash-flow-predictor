import 'package:flutter/material.dart';
import 'package:solvix/core/theme/tokens.dart';

const AppTokens _tokens = AppTokens.light;
const Color _outlineInk = Color(0xFF090D16);
const double _viewBox = 64;

/// The bare Solvix "S" mark with no tile, for placing on other surfaces.
class SolvixMark extends StatelessWidget {
  const SolvixMark({required this.size, super.key});

  final double size;

  @override
  Widget build(BuildContext context) {
    return SizedBox.square(
      dimension: size,
      child: const CustomPaint(painter: _MonogramPainter()),
    );
  }
}

/// The Solvix "S" mark in a hard-shadowed tile, redrawn as a vector from the
/// prototype's `BrandMonogram` so it never depends on a network image.
class SolvixMonogram extends StatelessWidget {
  const SolvixMonogram({this.size = 40, super.key});

  final double size;

  @override
  Widget build(BuildContext context) {
    return Semantics(
      label: 'Solvix logo',
      image: true,
      child: ExcludeSemantics(
        child: DecoratedBox(
          decoration: BoxDecoration(
            color: _tokens.card,
            borderRadius: BorderRadius.circular(size * 0.25),
            border: Border.all(color: _tokens.ink, width: _tokens.outline),
            boxShadow: _tokens.shadows.hard(_tokens.ink, _tokens.shadows.small),
          ),
          child: SizedBox.square(
            dimension: size,
            child: Padding(
              padding: EdgeInsets.all(size * 0.1),
              child: const CustomPaint(painter: _MonogramPainter()),
            ),
          ),
        ),
      ),
    );
  }
}

class _MonogramPainter extends CustomPainter {
  const _MonogramPainter();

  static Path _upper() => Path()
    ..moveTo(48, 18)
    ..cubicTo(48, 13.5817, 44.4183, 10, 40, 10)
    ..lineTo(24, 10)
    ..cubicTo(17.3726, 10, 12, 15.3726, 12, 22)
    ..cubicTo(12, 28.6274, 17.3726, 34, 24, 34)
    ..lineTo(38, 34)
    ..cubicTo(41.3137, 34, 44, 36.6863, 44, 40);

  static Path _lower() => Path()
    ..moveTo(16, 46)
    ..cubicTo(16, 50.4183, 19.5817, 54, 24, 54)
    ..lineTo(40, 54)
    ..cubicTo(46.6274, 54, 52, 48.6274, 52, 42)
    ..cubicTo(52, 35.3726, 46.6274, 30, 40, 30)
    ..lineTo(26, 30)
    ..cubicTo(22.6863, 30, 20, 27.3137, 20, 24);

  Paint _stroke(double width, {Shader? shader, Color? color}) {
    return Paint()
      ..style = PaintingStyle.stroke
      ..strokeWidth = width
      ..strokeCap = StrokeCap.round
      ..strokeJoin = StrokeJoin.round
      ..color = color ?? _outlineInk
      ..shader = shader;
  }

  Shader _gradient(Offset from, Offset to, Color a, Color b) =>
      LinearGradient(colors: [a, b]).createShader(Rect.fromPoints(from, to));

  @override
  void paint(Canvas canvas, Size size) {
    canvas.scale(size.width / _viewBox, size.height / _viewBox);

    final green = _gradient(
      const Offset(12, 12),
      const Offset(52, 28),
      const Color(0xFF10B981),
      const Color(0xFF059669),
    );
    final blue = _gradient(
      const Offset(12, 36),
      const Offset(52, 52),
      const Color(0xFF0284C7),
      const Color(0xFF0369A1),
    );

    canvas
      ..drawPath(_upper(), _stroke(6))
      ..drawPath(_upper(), _stroke(3.5, shader: green))
      ..drawPath(_lower(), _stroke(6))
      ..drawPath(_lower(), _stroke(3.5, shader: blue));

    final diamond = Path()
      ..moveTo(32, 26)
      ..lineTo(38, 32)
      ..lineTo(32, 38)
      ..lineTo(26, 32)
      ..close();
    canvas
      ..drawPath(
        diamond,
        Paint()
          ..shader = _gradient(
            const Offset(20, 20),
            const Offset(44, 44),
            const Color(0xFFF59E0B),
            const Color(0xFFFBBF24),
          ),
      )
      ..drawPath(
        diamond,
        Paint()
          ..style = PaintingStyle.stroke
          ..strokeWidth = 2.5
          ..strokeJoin = StrokeJoin.round
          ..color = _outlineInk,
      )
      ..drawCircle(const Offset(32, 32), 1.5, Paint()..color = Colors.white);
  }

  @override
  bool shouldRepaint(covariant CustomPainter oldDelegate) => false;
}
