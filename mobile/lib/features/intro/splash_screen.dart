import 'dart:math' as math;

import 'package:flutter/material.dart';
import 'package:solvix/core/theme/tokens.dart';
import 'package:solvix/features/intro/splash_keyframes.dart';
import 'package:solvix/features/intro/splash_pop_card.dart';
import 'package:solvix/features/intro/splash_shapes.dart';
import 'package:solvix/shared/dot_grid.dart';
import 'package:solvix/shared/solvix_monogram.dart';

const AppTokens _tokens = AppTokens.light;

/// Total length of the pop sequence. The card, burst and shards run on a
/// 2.5s clock, the logo on 2.6s and the stickers on 2.8s and 2.95s, as in
/// the approved design.
const double _sequenceSeconds = 3.25;
const Duration _floatPeriod = Duration(milliseconds: 3200);
const double _stage = 300;
const double _heroSize = 144;
const double _heroBobReach = 8;
const double _logoDoneSeconds = 2.6;

/// Card arrives, swells and pops; the logo shoots out; the stickers wobble in.
/// It waits for a tap and never advances by itself. With reduced motion it
/// shows the finished frame with no animation.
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
    duration: Duration(milliseconds: (_sequenceSeconds * 1000).round()),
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
                        seconds: _pop.value * _sequenceSeconds,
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

/// A smooth sine wave in [-reach, reach]. [phase] offsets it in loops.
double _bob(double float, double phase, double reach) =>
    math.sin((float + phase) * 2 * math.pi) * reach;

class _Stage extends StatelessWidget {
  const _Stage({
    required this.seconds,
    required this.float,
    required this.floating,
  });

  final double seconds;
  final double float;
  final bool floating;

  @override
  Widget build(BuildContext context) {
    // Each part of the design runs on its own clock, as a share of its length.
    final burstClock = seconds / 2.5;
    final logoClock = seconds / _logoDoneSeconds;

    final logoOpacity = sampleKeys(logoClock, logoOpacityKeys, logoCurve);
    final logoScaleX = sampleKeys(logoClock, logoScaleXKeys, logoCurve);
    final logoScaleY = sampleKeys(logoClock, logoScaleYKeys, logoCurve);
    final logoRotation = sampleKeys(logoClock, logoRotationKeys, logoCurve);

    // The float eases in after the logo has landed, so the loop starts
    // without a jump.
    final lift = floating
        ? ((seconds - _logoDoneSeconds) / 0.5).clamp(0.0, 1.0)
        : 0.0;
    final liftEased = Curves.easeInOut.transform(lift);
    final heroBob = _bob(float, 0, _heroBobReach) * liftEased;
    final tilt = _bob(float, 0.25, 0.025) * liftEased;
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
          SplashPopCard(clock: burstClock),
          _Shockwave(clock: burstClock),
          _Flash(clock: burstClock),
          for (final spec in splashShards)
            _Shard(spec: spec, clock: burstClock),
          _FloatingCubes(seconds: seconds, float: float, floating: floating),
          Opacity(
            opacity: logoOpacity.clamp(0.0, 1.0),
            child: Transform.translate(
              offset: const Offset(0, _heroSize / 2 + 66),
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
            opacity: logoOpacity.clamp(0.0, 1.0),
            child: Transform.translate(
              offset: Offset(0, heroBob),
              child: Transform(
                alignment: Alignment.center,
                transform: Matrix4.identity()
                  ..rotateZ(tilt + logoRotation * math.pi / 180)
                  ..scaleByDouble(logoScaleX, logoScaleY, 1, 1),
                child: _Hero(
                  stickers: _Stickers(
                    seconds: seconds,
                    float: float,
                    lift: liftEased,
                  ),
                ),
              ),
            ),
          ),
        ],
      ),
    );
  }
}

class _Shockwave extends StatelessWidget {
  const _Shockwave({required this.clock});

  final double clock;

  @override
  Widget build(BuildContext context) {
    final opacity = sampleKeys(clock, shockOpacityKeys, burstCurve);
    if (opacity <= 0) return const SizedBox.shrink();
    final scale = sampleKeys(clock, shockScaleKeys, burstCurve);
    final rotation = sampleKeys(clock, shockRotationKeys, burstCurve);
    return Opacity(
      opacity: opacity.clamp(0.0, 1.0),
      child: Transform.rotate(
        angle: rotation * math.pi / 180,
        child: Transform.scale(
          scale: scale,
          child: Stack(
            alignment: Alignment.center,
            clipBehavior: Clip.none,
            children: [
              CustomPaint(
                size: const Size.square(208),
                painter: DashedRingPainter(color: _tokens.yellow),
              ),
              Transform.rotate(
                angle: 12 * math.pi / 180,
                child: Container(
                  width: 160,
                  height: 160,
                  decoration: BoxDecoration(
                    borderRadius: BorderRadius.circular(16),
                    border: Border.all(color: _tokens.sapphireFill, width: 3),
                    boxShadow: [
                      BoxShadow(
                        color: _tokens.sapphireFill.withValues(alpha: 0.6),
                        blurRadius: 20,
                      ),
                    ],
                  ),
                ),
              ),
            ],
          ),
        ),
      ),
    );
  }
}

class _Flash extends StatelessWidget {
  const _Flash({required this.clock});

  final double clock;

  @override
  Widget build(BuildContext context) {
    final opacity = sampleKeys(clock, flashOpacityKeys, flashCurve);
    if (opacity <= 0) return const SizedBox.shrink();
    final scale = sampleKeys(clock, flashScaleKeys, flashCurve);
    final rotation = sampleKeys(clock, flashRotationKeys, flashCurve);
    return Opacity(
      opacity: opacity.clamp(0.0, 1.0),
      child: Transform.rotate(
        angle: rotation * math.pi / 180,
        child: Transform.scale(
          scale: scale,
          child: Container(
            width: 192,
            height: 192,
            decoration: BoxDecoration(
              shape: BoxShape.circle,
              boxShadow: [
                BoxShadow(
                  color: _tokens.yellow.withValues(alpha: 0.5),
                  blurRadius: 30,
                ),
              ],
            ),
            child: CustomPaint(
              painter: StarburstPainter(color: _tokens.yellow),
            ),
          ),
        ),
      ),
    );
  }
}

class _Shard extends StatelessWidget {
  const _Shard({required this.spec, required this.clock});

  final ShardSpec spec;
  final double clock;

  @override
  Widget build(BuildContext context) {
    final opacity = sampleKeys(clock, shardOpacityKeys, shardCurve);
    if (opacity <= 0) return const SizedBox.shrink();
    final scale = sampleKeys(clock, shardScaleKeys, shardCurve);
    // Travel 0 is the burst centre, 1 the first position, 2 the far one.
    final travel = sampleKeys(clock, shardTravelKeys, shardCurve);
    final first = travel.clamp(0.0, 1.0);
    final second = (travel - 1).clamp(0.0, 1.0);
    final offset = spec.near * first + (spec.far - spec.near) * second;
    final degrees =
        spec.nearRotation * first +
        (spec.farRotation - spec.nearRotation) * second;
    return Opacity(
      opacity: opacity.clamp(0.0, 1.0),
      child: Transform.translate(
        offset: offset,
        child: Transform.rotate(
          angle: degrees * math.pi / 180,
          child: Transform.scale(
            scale: scale,
            child: ShardShape(kind: spec.kind),
          ),
        ),
      ),
    );
  }
}

/// The blue frame from the burst stays behind the logo, tilting slowly, and
/// three small blue cubes drift around it on the corners the stickers leave
/// free. They appear as the logo lands and move on the same smooth loop.
class _FloatingCubes extends StatelessWidget {
  const _FloatingCubes({
    required this.seconds,
    required this.float,
    required this.floating,
  });

  final double seconds;
  final double float;
  final bool floating;

  static const List<_CubeSpec> _cubes = <_CubeSpec>[
    _CubeSpec(base: Offset(-96, -86), size: 22, tilt: -14, phase: 0.1),
    _CubeSpec(base: Offset(120, 62), size: 16, tilt: 18, phase: 0.45),
    _CubeSpec(base: Offset(-112, 30), size: 11, tilt: 10, phase: 0.75),
  ];

  @override
  Widget build(BuildContext context) {
    final appear = Curves.easeOut.transform(
      ((seconds - 2.2) / 0.8).clamp(0.0, 1.0),
    );
    if (appear <= 0) return const SizedBox.shrink();
    final drift = floating ? 1.0 : 0.0;
    final frameTilt = 12 + _bob(float, 0.1, 5) * drift;
    return Opacity(
      opacity: appear,
      child: Stack(
        alignment: Alignment.center,
        clipBehavior: Clip.none,
        children: [
          Transform.translate(
            offset: Offset(0, _bob(float, 0.5, 5) * drift),
            child: Transform.rotate(
              angle: frameTilt * math.pi / 180,
              child: Container(
                key: const Key('splash-frame'),
                width: 176,
                height: 176,
                decoration: BoxDecoration(
                  borderRadius: BorderRadius.circular(20),
                  border: Border.all(color: _tokens.sapphireFill, width: 3),
                  boxShadow: [
                    BoxShadow(
                      color: _tokens.sapphireFill.withValues(alpha: 0.5),
                      blurRadius: 18,
                    ),
                  ],
                ),
              ),
            ),
          ),
          for (var index = 0; index < _cubes.length; index++)
            _Cube(
              index: index,
              spec: _cubes[index],
              float: float,
              drift: drift,
            ),
        ],
      ),
    );
  }
}

class _CubeSpec {
  const _CubeSpec({
    required this.base,
    required this.size,
    required this.tilt,
    required this.phase,
  });

  final Offset base;
  final double size;
  final double tilt;
  final double phase;
}

class _Cube extends StatelessWidget {
  const _Cube({
    required this.index,
    required this.spec,
    required this.float,
    required this.drift,
  });

  final int index;
  final _CubeSpec spec;
  final double float;
  final double drift;

  @override
  Widget build(BuildContext context) {
    final sway = _bob(float, spec.phase + 0.25, 6) * drift;
    final rise = _bob(float, spec.phase, 9) * drift;
    final turn = spec.tilt + _bob(float, spec.phase + 0.5, 10) * drift;
    return Transform.translate(
      offset: spec.base + Offset(sway, rise),
      child: Transform.rotate(
        angle: turn * math.pi / 180,
        child: Container(
          key: Key('splash-cube-$index'),
          width: spec.size,
          height: spec.size,
          decoration: BoxDecoration(
            color: _tokens.sapphireFill,
            borderRadius: BorderRadius.circular(spec.size * 0.2),
            border: Border.all(color: _tokens.ink, width: 2),
            boxShadow: _tokens.shadows.hard(_tokens.ink, _tokens.shadows.small),
          ),
        ),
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
  const _Hero({required this.stickers});

  final Widget stickers;

  @override
  Widget build(BuildContext context) {
    return SizedBox.square(
      dimension: _heroSize,
      child: Stack(
        clipBehavior: Clip.none,
        children: [
          Semantics(
            label: 'Solvix logo',
            image: true,
            child: ExcludeSemantics(
              child: DecoratedBox(
                key: const Key('splash-hero'),
                decoration: BoxDecoration(
                  color: _tokens.yellow,
                  borderRadius: BorderRadius.circular(_tokens.radiusCard),
                  border: Border.all(color: _tokens.ink, width: 3.5),
                  boxShadow: _tokens.shadows.hard(
                    _tokens.ink,
                    _tokens.shadows.panel,
                  ),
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
          ),
          Positioned(
            top: 8,
            right: 8,
            child: Row(
              mainAxisSize: MainAxisSize.min,
              children: [
                _Dot(color: _tokens.ink),
                _Dot(color: _tokens.sapphireFill),
                _Dot(color: _tokens.mint),
              ],
            ),
          ),
          Positioned.fill(child: stickers),
        ],
      ),
    );
  }
}

class _Dot extends StatelessWidget {
  const _Dot({required this.color});

  final Color color;

  @override
  Widget build(BuildContext context) {
    return Padding(
      padding: const EdgeInsets.only(left: 4),
      child: Container(
        width: 7,
        height: 7,
        decoration: BoxDecoration(
          color: color,
          shape: BoxShape.circle,
          border: Border.all(color: _tokens.ink),
        ),
      ),
    );
  }
}

/// The two stickers sit on the corners of the logo tile, as in the design.
/// They pop in tilted, then wobble. They move with transforms and the stack
/// does not clip, so a sticker is never cut off while it floats.
class _Stickers extends StatelessWidget {
  const _Stickers({
    required this.seconds,
    required this.float,
    required this.lift,
  });

  final double seconds;
  final double float;
  final double lift;

  Widget _sticker({
    required String label,
    required Color color,
    required double popSeconds,
    required double restDegrees,
    required double wobbleDegrees,
    required double wobblePhase,
  }) {
    final clock = seconds / popSeconds;
    final opacity = sampleKeys(clock, stickerOpacityKeys, stickerCurve);
    final scale = sampleKeys(clock, stickerScaleKeys, stickerCurve);
    final rise = sampleKeys(clock, stickerRiseKeys, stickerCurve);
    final tiltIn = Curves.easeOut.transform(
      ((clock - 0.75) / 0.25).clamp(0.0, 1.0),
    );
    final wave = math.cos((float + wobblePhase) * 2 * math.pi);
    // Rest at the design's tilt, then wobble between it and a second angle.
    final degrees =
        restDegrees * tiltIn + wobbleDegrees * (1 - wave) / 2 * lift;
    final lifted = -4 * (1 - wave) * lift;
    return Opacity(
      opacity: opacity.clamp(0.0, 1.0),
      child: Transform.translate(
        offset: Offset(0, rise + lifted),
        child: Transform.rotate(
          angle: degrees * math.pi / 180,
          child: Transform.scale(
            scale: scale,
            child: DecoratedBox(
              decoration: BoxDecoration(
                color: color,
                borderRadius: BorderRadius.circular(8),
                border: Border.all(color: _tokens.ink, width: 2),
                boxShadow: _tokens.shadows.hard(
                  _tokens.ink,
                  _tokens.shadows.card,
                ),
              ),
              child: Padding(
                padding: const EdgeInsets.symmetric(
                  horizontal: 10,
                  vertical: 4,
                ),
                child: Text(
                  label,
                  style: TextStyle(
                    fontFamily: _tokens.type.figureFamily,
                    fontSize: 10,
                    fontWeight: FontWeight.w800,
                    letterSpacing: 1,
                  ),
                ),
              ),
            ),
          ),
        ),
      ),
    );
  }

  @override
  Widget build(BuildContext context) {
    return SizedBox(
      key: const Key('splash-stickers'),
      child: Stack(
        clipBehavior: Clip.none,
        children: [
          Positioned(
            top: -20,
            right: -28,
            child: _sticker(
              label: 'CASH FLOW',
              color: _tokens.yellowSoft,
              popSeconds: 2.8,
              restDegrees: -12,
              wobbleDegrees: 6,
              wobblePhase: 0,
            ),
          ),
          Positioned(
            bottom: -20,
            left: -28,
            child: _sticker(
              label: 'FOR SMALL BUSINESS',
              color: _tokens.mint,
              popSeconds: 2.95,
              restDegrees: 14,
              wobbleDegrees: 6,
              wobblePhase: 0.5,
            ),
          ),
        ],
      ),
    );
  }
}
