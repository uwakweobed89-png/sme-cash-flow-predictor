import 'dart:math' as math;

import 'package:flutter/material.dart';
import 'package:solvix/core/theme/tokens.dart';
import 'package:solvix/shared/dot_grid.dart';
import 'package:solvix/shared/solvix_monogram.dart';

const AppTokens _tokens = AppTokens.light;
const Duration _popDuration = Duration(milliseconds: 1800);
const Duration _floatPeriod = Duration(milliseconds: 3200);
const double _stage = 300;
const double _heroSize = 144;
const double _debrisReach = 112;
const double _heroBobReach = 8;
const double _stickerBobReach = 5;
const double _shardBobReach = 6;

/// Logo pop on paper, then a smooth floating loop. It waits for a tap; it
/// never advances by itself. With reduced motion it shows the finished
/// frame with no animation.
class SplashScreen extends StatefulWidget {
  const SplashScreen({required this.onProceed, super.key});

  final VoidCallback onProceed;

  @override
  State<SplashScreen> createState() => _SplashScreenState();
}

class _SplashScreenState extends State<SplashScreen>
    with TickerProviderStateMixin {
  late final AnimationController _pop = AnimationController(
    vsync: this,
    duration: _popDuration,
  );
  late final AnimationController _float = AnimationController(
    vsync: this,
    duration: _floatPeriod,
  );
  bool _proceeded = false;

  @override
  void didChangeDependencies() {
    super.didChangeDependencies();
    if (MediaQuery.disableAnimationsOf(context)) {
      _pop.value = 1;
      _float.stop();
    } else {
      if (!_pop.isAnimating && _pop.value == 0) _pop.forward();
      if (!_float.isAnimating) _float.repeat();
    }
  }

  @override
  void dispose() {
    _pop.dispose();
    _float.dispose();
    super.dispose();
  }

  void _proceed() {
    if (_proceeded) return;
    _proceeded = true;
    widget.onProceed();
  }

  @override
  Widget build(BuildContext context) {
    return Scaffold(
      body: Semantics(
        button: true,
        label: 'Solvix. Tap anywhere to continue.',
        onTap: _proceed,
        child: GestureDetector(
          behavior: HitTestBehavior.opaque,
          onTap: _proceed,
          child: DotGrid(
            child: SafeArea(
              child: Stack(
                children: [
                  const _Halos(),
                  Center(
                    child: AnimatedBuilder(
                      animation: Listenable.merge([_pop, _float]),
                      builder: (context, _) => _Stage(
                        progress: _pop.value,
                        float: _float.value,
                        floating: _float.isAnimating,
                      ),
                    ),
                  ),
                  Positioned(
                    left: 0,
                    right: 0,
                    bottom: _tokens.spacing.s3,
                    child: Center(
                      child: AnimatedBuilder(
                        animation: _float,
                        builder: (context, _) => _Prompt(
                          pulse: _float.isAnimating
                              ? (math.sin(_float.value * 2 * math.pi) + 1) / 2
                              : 1,
                        ),
                      ),
                    ),
                  ),
                ],
              ),
            ),
          ),
        ),
      ),
    );
  }
}

class _Halos extends StatelessWidget {
  const _Halos();

  Widget _halo(Color color, Alignment alignment) {
    return Align(
      alignment: alignment,
      child: IgnorePointer(
        child: Container(
          width: 280,
          height: 280,
          decoration: BoxDecoration(
            shape: BoxShape.circle,
            gradient: RadialGradient(
              colors: [
                color.withValues(alpha: 0.22),
                color.withValues(alpha: 0),
              ],
            ),
          ),
        ),
      ),
    );
  }

  @override
  Widget build(BuildContext context) {
    return Stack(
      children: [
        _halo(_tokens.yellow, const Alignment(1.1, -0.4)),
        _halo(_tokens.sapphireFill, const Alignment(-1.1, 0.4)),
        _halo(_tokens.mint, const Alignment(-0.2, 0)),
      ],
    );
  }
}

double _interval(double progress, double begin, double end, [Curve? curve]) {
  final raw = ((progress - begin) / (end - begin)).clamp(0.0, 1.0);
  return curve == null ? raw : curve.transform(raw);
}

/// A smooth sine wave in [-reach, reach]. [phase] offsets it in loops.
double _bob(double float, double phase, double reach) =>
    math.sin((float + phase) * 2 * math.pi) * reach;

class _Stage extends StatelessWidget {
  const _Stage({
    required this.progress,
    required this.float,
    required this.floating,
  });

  final double progress;
  final double float;
  final bool floating;

  @override
  Widget build(BuildContext context) {
    final burst = _interval(progress, 0.1, 0.55, Curves.easeOut);
    final flashOpacity = (1 - burst) * (burst > 0 ? 1 : 0);
    final heroScale =
        0.3 + 0.7 * _interval(progress, 0.1, 0.7, Curves.elasticOut);
    final heroOpacity = _interval(progress, 0.1, 0.25);
    final stickers = _interval(progress, 0.6, 0.9, Curves.easeOutBack);
    // Ease the float in so the loop starts without a jump.
    final lift = floating ? _interval(progress, 0.7, 1, Curves.easeInOut) : 0.0;
    final heroBob = _bob(float, 0, _heroBobReach) * lift;
    final tilt = _bob(float, 0.25, 0.025) * lift;
    // Highest point of the tile means the smallest, faintest shadow.
    final rise = -heroBob / _heroBobReach;
    final shadowWidth = 92 - rise * 14;
    final shadowAlpha = 0.16 - rise * 0.05;

    return SizedBox(
      key: const Key('splash-stage'),
      width: _stage,
      height: _stage,
      child: Stack(
        alignment: Alignment.center,
        clipBehavior: Clip.none,
        children: [
          Opacity(
            opacity: flashOpacity,
            child: Transform.scale(
              scale: 0.4 + burst * 1.2,
              child: CustomPaint(
                size: const Size.square(190),
                painter: const _StarPainter(),
              ),
            ),
          ),
          Opacity(
            opacity: flashOpacity * 0.8,
            child: Container(
              width: 120 + burst * 120,
              height: 120 + burst * 120,
              decoration: BoxDecoration(
                shape: BoxShape.circle,
                border: Border.all(color: _tokens.yellow, width: 4),
              ),
            ),
          ),
          for (var shard = 0; shard < _shards.length; shard++)
            _Shard(
              spec: _shards[shard],
              progress: burst,
              bob: _bob(float, shard / _shards.length, _shardBobReach) * lift,
            ),
          Opacity(
            opacity: heroOpacity,
            child: Transform.translate(
              offset: const Offset(0, _heroSize / 2 + 52),
              child: Container(
                key: const Key('splash-ground-shadow'),
                width: shadowWidth,
                height: 12,
                decoration: BoxDecoration(
                  color: _tokens.ink.withValues(alpha: shadowAlpha),
                  borderRadius: BorderRadius.circular(999),
                  boxShadow: [
                    BoxShadow(
                      color: _tokens.ink.withValues(alpha: shadowAlpha),
                      blurRadius: 8,
                    ),
                  ],
                ),
              ),
            ),
          ),
          Opacity(
            opacity: heroOpacity,
            child: Transform.translate(
              offset: Offset(0, heroBob),
              child: Transform.rotate(
                angle: tilt,
                child: Transform.scale(scale: heroScale, child: const _Hero()),
              ),
            ),
          ),
          Opacity(
            opacity: stickers.clamp(0.0, 1.0),
            child: Transform.translate(
              offset: Offset(0, (1 - stickers) * 12),
              child: _Stickers(
                topBob: _bob(float, 0.2, _stickerBobReach) * lift,
                bottomBob: _bob(float, 0.6, _stickerBobReach) * lift,
              ),
            ),
          ),
        ],
      ),
    );
  }
}

class _Prompt extends StatelessWidget {
  const _Prompt({required this.pulse});

  /// 0 to 1, driven by the float loop. 1 is fully visible.
  final double pulse;

  @override
  Widget build(BuildContext context) {
    return Opacity(
      opacity: 0.55 + 0.45 * pulse,
      child: Text(
        'TAP ANYWHERE TO CONTINUE',
        style: TextStyle(
          fontSize: 12,
          fontWeight: FontWeight.w900,
          letterSpacing: 1.5,
          color: _tokens.slate,
        ),
      ),
    );
  }
}

class _Hero extends StatelessWidget {
  const _Hero();

  @override
  Widget build(BuildContext context) {
    return Semantics(
      label: 'Solvix logo',
      image: true,
      child: ExcludeSemantics(
        child: DecoratedBox(
          key: const Key('splash-hero'),
          decoration: BoxDecoration(
            color: _tokens.yellow,
            borderRadius: BorderRadius.circular(_tokens.radiusCard),
            border: Border.all(color: _tokens.ink, width: 3.5),
            boxShadow: _tokens.shadows.hard(_tokens.ink, _tokens.shadows.panel),
          ),
          child: const SizedBox.square(
            dimension: _heroSize,
            child: Padding(
              padding: EdgeInsets.all(20),
              child: SolvixMark(size: _heroSize - 40),
            ),
          ),
        ),
      ),
    );
  }
}

/// The two stickers sit on the corners of the hero tile. They move with
/// transforms and the stack does not clip, so a sticker is never cut off
/// while it floats.
class _Stickers extends StatelessWidget {
  const _Stickers({required this.topBob, required this.bottomBob});

  final double topBob;
  final double bottomBob;

  Widget _sticker(String label, Color color) {
    return DecoratedBox(
      decoration: BoxDecoration(
        color: color,
        borderRadius: BorderRadius.circular(8),
        border: Border.all(color: _tokens.ink, width: 2),
        boxShadow: _tokens.shadows.hard(_tokens.ink, _tokens.shadows.card),
      ),
      child: Padding(
        padding: const EdgeInsets.symmetric(horizontal: 10, vertical: 4),
        child: Text(
          label,
          style: TextStyle(
            fontFamily: _tokens.type.figureFamily,
            fontSize: 11,
            fontWeight: FontWeight.w800,
            letterSpacing: 1,
          ),
        ),
      ),
    );
  }

  @override
  Widget build(BuildContext context) {
    return SizedBox(
      key: const Key('splash-stickers'),
      width: _heroSize + 90,
      height: _heroSize + 20,
      child: Stack(
        clipBehavior: Clip.none,
        children: [
          Positioned(
            top: 0,
            right: 0,
            child: Transform.translate(
              offset: Offset(0, topBob),
              child: _sticker('CASH FLOW', _tokens.yellowSoft),
            ),
          ),
          Positioned(
            bottom: 0,
            left: 0,
            child: Transform.translate(
              offset: Offset(0, bottomBob),
              child: _sticker('FOR SMALL BUSINESS', _tokens.mint),
            ),
          ),
        ],
      ),
    );
  }
}

class _ShardSpec {
  const _ShardSpec(this.angleDegrees, this.color, this.size, this.round);

  final double angleDegrees;
  final Color color;
  final double size;
  final bool round;
}

final List<_ShardSpec> _shards = <_ShardSpec>[
  _ShardSpec(-135, _tokens.yellow, 20, true),
  _ShardSpec(-90, _tokens.sapphireFill, 22, false),
  _ShardSpec(-45, _tokens.yellow, 20, false),
  _ShardSpec(0, _tokens.mint, 16, false),
  _ShardSpec(45, _tokens.sapphireFill, 16, false),
  _ShardSpec(90, _tokens.sapphireFill, 20, true),
  _ShardSpec(135, _tokens.yellowSoft, 18, true),
  _ShardSpec(180, _tokens.yellow, 22, false),
];

class _Shard extends StatelessWidget {
  const _Shard({required this.spec, required this.progress, required this.bob});

  final _ShardSpec spec;
  final double progress;
  final double bob;

  @override
  Widget build(BuildContext context) {
    final radians = spec.angleDegrees * math.pi / 180;
    final distance = _debrisReach * progress;
    final opacity = (progress * 6).clamp(0.0, 1.0);
    return Transform.translate(
      offset: Offset(
        math.cos(radians) * distance,
        math.sin(radians) * distance + bob,
      ),
      child: Opacity(
        opacity: opacity,
        child: Transform.rotate(
          angle: progress * math.pi,
          child: Container(
            width: spec.size,
            height: spec.size,
            decoration: BoxDecoration(
              color: spec.color,
              shape: spec.round ? BoxShape.circle : BoxShape.rectangle,
              borderRadius: spec.round ? null : BorderRadius.circular(4),
              border: Border.all(color: _tokens.ink, width: 2),
            ),
          ),
        ),
      ),
    );
  }
}

class _StarPainter extends CustomPainter {
  const _StarPainter();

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
      ..drawPath(star, Paint()..color = _tokens.yellow)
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
  bool shouldRepaint(covariant CustomPainter oldDelegate) => false;
}
