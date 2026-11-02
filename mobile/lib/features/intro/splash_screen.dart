import 'dart:async';
import 'dart:math' as math;

import 'package:flutter/material.dart';
import 'package:solvix/core/theme/tokens.dart';
import 'package:solvix/shared/dot_grid.dart';
import 'package:solvix/shared/solvix_monogram.dart';

const AppTokens _tokens = AppTokens.light;
const Duration _animation = Duration(milliseconds: 1800);
const Duration _floatPeriod = Duration(milliseconds: 2400);
const Duration _blinkStep = Duration(milliseconds: 600);
const double _bobReach = 8;
const double _bobStep = 2;
const double _stage = 280;
const double _heroSize = 144;
const double _debrisReach = 112;

/// Logo pop on paper, then a stepped, retro-game float loop. It waits for a
/// tap; it never advances by itself. With reduced motion it shows the
/// finished frame with no animation.
class SplashScreen extends StatefulWidget {
  const SplashScreen({required this.onProceed, super.key});

  final VoidCallback onProceed;

  @override
  State<SplashScreen> createState() => _SplashScreenState();
}

class _SplashScreenState extends State<SplashScreen>
    with TickerProviderStateMixin {
  late final AnimationController _controller = AnimationController(
    vsync: this,
    duration: _animation,
  );
  late final AnimationController _float = AnimationController(
    vsync: this,
    duration: _floatPeriod,
  );
  bool _proceeded = false;

  @override
  void initState() {
    super.initState();
  }

  @override
  void didChangeDependencies() {
    super.didChangeDependencies();
    if (MediaQuery.disableAnimationsOf(context)) {
      _controller.value = 1;
      _float.stop();
    } else {
      if (!_controller.isAnimating && _controller.value == 0) {
        _controller.forward();
      }
      if (!_float.isAnimating) _float.repeat();
    }
  }

  @override
  void dispose() {
    _controller.dispose();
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
                      animation: Listenable.merge([_controller, _float]),
                      builder: (context, _) => _Stage(
                        progress: _controller.value,
                        float: _float.value,
                        floating: _float.isAnimating,
                      ),
                    ),
                  ),
                  Positioned(
                    left: 0,
                    right: 0,
                    bottom: _tokens.spacing.s3,
                    child: const Center(child: _BlinkingPrompt()),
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

/// A stepped sine wave, snapped to [_bobStep] so motion reads as 8-bit.
double _bob(double float, double phase, {double reach = _bobReach}) {
  final wave = math.sin((float + phase) * 2 * math.pi);
  return (wave * reach / _bobStep).round() * _bobStep;
}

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
    final airborne = floating && progress >= 0.7;
    final heroBob = airborne ? _bob(float, 0) : 0.0;
    final tilt = airborne
        ? (math.sin(float * 2 * math.pi) * 2).round() * 0.02
        : 0.0;
    final shadowWidth = 96 + heroBob * 2;

    return SizedBox(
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
              bob: airborne ? _bob(float, shard / _shards.length, reach: 5) : 0,
            ),
          Opacity(
            opacity: heroOpacity,
            child: Transform.translate(
              offset: const Offset(0, _heroSize / 2 + 34),
              child: Container(
                key: const Key('splash-ground-shadow'),
                width: shadowWidth,
                height: 10,
                decoration: BoxDecoration(
                  color: _tokens.ink.withValues(alpha: 0.85),
                  borderRadius: BorderRadius.circular(999),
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
                topBob: airborne ? _bob(float, 0.25, reach: 4) : 0,
                bottomBob: airborne ? _bob(float, 0.6, reach: 4) : 0,
              ),
            ),
          ),
        ],
      ),
    );
  }
}

/// "Press start" style prompt: it blinks in steps rather than fading.
class _BlinkingPrompt extends StatefulWidget {
  const _BlinkingPrompt();

  @override
  State<_BlinkingPrompt> createState() => _BlinkingPromptState();
}

class _BlinkingPromptState extends State<_BlinkingPrompt> {
  Timer? _timer;
  bool _on = true;

  @override
  void didChangeDependencies() {
    super.didChangeDependencies();
    _timer?.cancel();
    _on = true;
    if (!MediaQuery.disableAnimationsOf(context)) {
      _timer = Timer.periodic(_blinkStep, (_) {
        if (mounted) setState(() => _on = !_on);
      });
    }
  }

  @override
  void dispose() {
    _timer?.cancel();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    return Opacity(
      opacity: _on ? 1 : 0.2,
      child: Text(
        'TAP ANYWHERE TO CONTINUE',
        style: TextStyle(
          fontFamily: _tokens.type.figureFamily,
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
      width: _heroSize + 90,
      height: _heroSize + 50,
      child: Stack(
        children: [
          Positioned(
            top: topBob,
            right: 0,
            child: _sticker('CASH FLOW', _tokens.yellowSoft),
          ),
          Positioned(
            bottom: -bottomBob,
            left: 0,
            child: _sticker('FOR SMALL BUSINESS', _tokens.mint),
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
