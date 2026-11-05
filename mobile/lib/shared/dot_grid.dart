import 'package:flutter/material.dart';
import 'package:solvix/core/theme/tokens.dart';

const double _dotSpacing = 16;
const double _dotRadius = 0.75;
const double _dotOpacity = 0.035;

/// The paper background with the prototype's faint dot grid.
class DotGrid extends StatelessWidget {
  const DotGrid({required this.child, super.key});

  final Widget child;

  @override
  Widget build(BuildContext context) {
    return ColoredBox(
      color: AppTokens.light.paper,
      child: CustomPaint(painter: const _DotPainter(), child: child),
    );
  }
}

class _DotPainter extends CustomPainter {
  const _DotPainter();

  @override
  void paint(Canvas canvas, Size size) {
    final paint = Paint()
      ..color = AppTokens.light.ink.withValues(alpha: _dotOpacity);
    for (var y = _dotSpacing / 2; y < size.height; y += _dotSpacing) {
      for (var x = _dotSpacing / 2; x < size.width; x += _dotSpacing) {
        canvas.drawCircle(Offset(x, y), _dotRadius, paint);
      }
    }
  }

  @override
  bool shouldRepaint(covariant CustomPainter oldDelegate) => false;
}
