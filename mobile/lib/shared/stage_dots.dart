import 'package:flutter/material.dart';
import 'package:solvix/core/theme/tokens.dart';

const AppTokens _tokens = AppTokens.light;
const double _spacing = 16;
const double _radius = 0.9;
const double _opacity = 0.06;

/// A faint dot pattern for tinted header areas, like the page behind them.
class StageDots extends StatelessWidget {
  const StageDots({super.key});

  @override
  Widget build(BuildContext context) {
    return const CustomPaint(painter: _StageDotsPainter());
  }
}

class _StageDotsPainter extends CustomPainter {
  const _StageDotsPainter();

  @override
  void paint(Canvas canvas, Size size) {
    final paint = Paint()..color = _tokens.ink.withValues(alpha: _opacity);
    for (var y = _spacing / 2; y < size.height; y += _spacing) {
      for (var x = _spacing / 2; x < size.width; x += _spacing) {
        canvas.drawCircle(Offset(x, y), _radius, paint);
      }
    }
  }

  @override
  bool shouldRepaint(covariant CustomPainter oldDelegate) => false;
}
