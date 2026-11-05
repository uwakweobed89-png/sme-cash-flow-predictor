import 'dart:math' as math;

import 'package:flutter/material.dart';
import 'package:solvix/core/theme/tokens.dart';

const AppTokens _tokens = AppTokens.light;

enum ShardKind { disc, spark, chip, diamond, shard, orb, star, bolt }

/// One piece of debris from the pop: where it is at the first and far
/// keyframes, and how far it has turned at each.
class ShardSpec {
  const ShardSpec({
    required this.kind,
    required this.near,
    required this.far,
    this.nearRotation = 0,
    this.farRotation = 0,
  });

  final ShardKind kind;
  final Offset near;
  final Offset far;
  final double nearRotation;
  final double farRotation;
}

const List<ShardSpec> splashShards = <ShardSpec>[
  ShardSpec(
    kind: ShardKind.disc,
    near: Offset(-85, -95),
    far: Offset(-140, -150),
    nearRotation: -45,
    farRotation: -90,
  ),
  ShardSpec(
    kind: ShardKind.spark,
    near: Offset(20, -115),
    far: Offset(30, -170),
  ),
  ShardSpec(
    kind: ShardKind.chip,
    near: Offset(100, -85),
    far: Offset(150, -135),
    nearRotation: 50,
    farRotation: 100,
  ),
  ShardSpec(
    kind: ShardKind.diamond,
    near: Offset(125, 5),
    far: Offset(180, 10),
    nearRotation: 30,
    farRotation: 60,
  ),
  ShardSpec(
    kind: ShardKind.shard,
    near: Offset(90, 95),
    far: Offset(145, 150),
    nearRotation: 45,
    farRotation: 90,
  ),
  ShardSpec(kind: ShardKind.orb, near: Offset(-15, 120), far: Offset(-20, 175)),
  ShardSpec(
    kind: ShardKind.star,
    near: Offset(-100, 85),
    far: Offset(-155, 130),
    nearRotation: -60,
    farRotation: -120,
  ),
  ShardSpec(
    kind: ShardKind.bolt,
    near: Offset(-120, -10),
    far: Offset(-175, -15),
    nearRotation: -30,
    farRotation: -60,
  ),
];

/// Draws one shard in the design's colors, each with a black outline.
class ShardShape extends StatelessWidget {
  const ShardShape({required this.kind, super.key});

  final ShardKind kind;

  @override
  Widget build(BuildContext context) {
    switch (kind) {
      case ShardKind.disc:
        return _box(20, _tokens.yellow, circle: true);
      case ShardKind.orb:
        return _box(20, _tokens.sapphireFill, circle: true);
      case ShardKind.diamond:
        return Transform.rotate(
          angle: math.pi / 4,
          child: _box(16, _tokens.mint),
        );
      case ShardKind.shard:
        return Transform.rotate(
          angle: 12 * math.pi / 180,
          child: _box(16, _tokens.sapphireFill),
        );
      case ShardKind.chip:
        return DecoratedBox(
          decoration: BoxDecoration(
            color: _tokens.yellow,
            borderRadius: BorderRadius.circular(4),
            border: Border.all(color: _tokens.ink, width: 2),
          ),
          child: SizedBox.square(
            dimension: 20,
            child: Center(
              child: Container(
                width: 10,
                height: 10,
                color: _tokens.ink.withValues(alpha: 0.7),
              ),
            ),
          ),
        );
      case ShardKind.spark:
        return _path(24, _sparkPath, _tokens.sapphireFill);
      case ShardKind.star:
        return _path(20, _starPath, _tokens.yellow);
      case ShardKind.bolt:
        return _path(24, _boltPath, _tokens.yellow);
    }
  }

  Widget _box(double size, Color color, {bool circle = false}) {
    return Container(
      width: size,
      height: size,
      decoration: BoxDecoration(
        color: color,
        shape: circle ? BoxShape.circle : BoxShape.rectangle,
        borderRadius: circle ? null : BorderRadius.circular(3),
        border: Border.all(color: _tokens.ink, width: 2),
      ),
    );
  }

  Widget _path(double size, Path Function() build, Color color) {
    return CustomPaint(
      size: Size.square(size),
      painter: _PathPainter(build: build, fill: color),
    );
  }
}

Path _sparkPath() => Path()
  ..moveTo(12, 0)
  ..lineTo(14, 9)
  ..lineTo(23, 12)
  ..lineTo(14, 15)
  ..lineTo(12, 24)
  ..lineTo(10, 15)
  ..lineTo(1, 12)
  ..lineTo(10, 9)
  ..close();

Path _starPath() => Path()
  ..moveTo(12, 2)
  ..lineTo(15, 9)
  ..lineTo(22, 9)
  ..lineTo(16, 14)
  ..lineTo(18, 21)
  ..lineTo(12, 17)
  ..lineTo(6, 21)
  ..lineTo(8, 14)
  ..lineTo(2, 9)
  ..lineTo(9, 9)
  ..close();

Path _boltPath() => Path()
  ..moveTo(13, 2)
  ..lineTo(3, 14)
  ..lineTo(12, 14)
  ..lineTo(11, 22)
  ..lineTo(21, 10)
  ..lineTo(12, 10)
  ..close();

class _PathPainter extends CustomPainter {
  const _PathPainter({required this.build, required this.fill});

  final Path Function() build;
  final Color fill;

  @override
  void paint(Canvas canvas, Size size) {
    final scale = size.width / 24;
    canvas.scale(scale, scale);
    final path = build();
    canvas
      ..drawPath(path, Paint()..color = fill)
      ..drawPath(
        path,
        Paint()
          ..style = PaintingStyle.stroke
          ..strokeWidth = 1.2
          ..strokeJoin = StrokeJoin.round
          ..color = _tokens.ink,
      );
  }

  @override
  bool shouldRepaint(covariant _PathPainter oldDelegate) =>
      oldDelegate.fill != fill;
}

/// The big yellow comic starburst at the centre of the pop.
class StarburstPainter extends CustomPainter {
  const StarburstPainter({required this.color});

  final Color color;

  @override
  void paint(Canvas canvas, Size size) {
    final scale = size.width / 100;
    canvas.scale(scale, scale);
    final star = Path()
      ..moveTo(50, 0)
      ..lineTo(62, 35)
      ..lineTo(98, 35)
      ..lineTo(68, 57)
      ..lineTo(79, 91)
      ..lineTo(50, 70)
      ..lineTo(21, 91)
      ..lineTo(32, 57)
      ..lineTo(2, 35)
      ..lineTo(38, 35)
      ..close();
    canvas
      ..drawPath(star, Paint()..color = color)
      ..drawPath(
        star,
        Paint()
          ..style = PaintingStyle.stroke
          ..strokeWidth = 3
          ..strokeJoin = StrokeJoin.round
          ..color = _tokens.ink,
      );
  }

  @override
  bool shouldRepaint(covariant StarburstPainter oldDelegate) =>
      oldDelegate.color != color;
}

/// A dashed circle outline, for the expanding shockwave ring.
class DashedRingPainter extends CustomPainter {
  const DashedRingPainter({required this.color});

  final Color color;

  static const int _dashes = 28;
  static const double _strokeWidth = 4;

  @override
  void paint(Canvas canvas, Size size) {
    final paint = Paint()
      ..style = PaintingStyle.stroke
      ..strokeWidth = _strokeWidth
      ..color = color.withValues(alpha: 0.8);
    final rect = Rect.fromLTWH(
      _strokeWidth / 2,
      _strokeWidth / 2,
      size.width - _strokeWidth,
      size.height - _strokeWidth,
    );
    const sweep = 2 * math.pi / _dashes;
    for (var index = 0; index < _dashes; index++) {
      canvas.drawArc(rect, index * sweep, sweep * 0.55, false, paint);
    }
  }

  @override
  bool shouldRepaint(covariant DashedRingPainter oldDelegate) =>
      oldDelegate.color != color;
}
