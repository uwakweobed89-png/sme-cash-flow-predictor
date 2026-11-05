import 'dart:math' as math;

import 'package:flutter/material.dart';
import 'package:solvix/core/theme/tokens.dart';
import 'package:solvix/features/intro/splash_keyframes.dart';

const AppTokens _tokens = AppTokens.light;
const double _cardWidth = 240;
const double _cardHeight = 144;
const double _cardRadius = 16;

/// The card that arrives, swells like a balloon and bursts. It is artwork
/// for the splash only: the figures on it are not real data.
class SplashPopCard extends StatelessWidget {
  const SplashPopCard({required this.clock, super.key});

  /// Share of the 2.5s card clip, 0 to 1.
  final double clock;

  @override
  Widget build(BuildContext context) {
    final opacity = sampleKeys(clock, cardOpacityKeys, cardCurve);
    if (opacity <= 0) return const SizedBox.shrink();
    final rise = sampleKeys(clock, cardRiseKeys, cardCurve);
    final scaleX = sampleKeys(clock, cardScaleXKeys, cardCurve);
    final scaleY = sampleKeys(clock, cardScaleYKeys, cardCurve);
    final rotation = sampleKeys(clock, cardRotationKeys, cardCurve);
    final white = sampleKeys(clock, cardWhiteKeys, cardCurve);
    final glowAlpha = sampleKeys(clock, cardGlowAlphaKeys, cardCurve);
    final glowBlur = sampleKeys(clock, cardGlowBlurKeys, cardCurve);
    final glowBlue = sampleKeys(clock, cardGlowBlueKeys, cardCurve);
    final glowColor = Color.lerp(
      _tokens.yellow,
      _tokens.sapphireFill,
      glowBlue,
    )!;

    return Opacity(
      opacity: opacity.clamp(0.0, 1.0),
      child: Transform(
        alignment: Alignment.center,
        transform: Matrix4.identity()
          ..translateByDouble(0, rise, 0, 1)
          ..scaleByDouble(scaleX, scaleY, 1, 1)
          ..rotateZ(rotation * math.pi / 180),
        child: ExcludeSemantics(
          child: DecoratedBox(
            decoration: BoxDecoration(
              borderRadius: BorderRadius.circular(_cardRadius),
              boxShadow: [
                if (glowAlpha > 0)
                  BoxShadow(
                    color: glowColor.withValues(
                      alpha: glowAlpha.clamp(0.0, 1.0),
                    ),
                    blurRadius: glowBlur,
                  ),
              ],
            ),
            child: Stack(
              children: [
                const _CardFace(),
                if (white > 0)
                  Positioned.fill(
                    child: DecoratedBox(
                      decoration: BoxDecoration(
                        color: Colors.white.withValues(
                          alpha: white.clamp(0.0, 1.0),
                        ),
                        borderRadius: BorderRadius.circular(_cardRadius),
                      ),
                    ),
                  ),
              ],
            ),
          ),
        ),
      ),
    );
  }
}

class _CardFace extends StatelessWidget {
  const _CardFace();

  Text _line(String text, TextStyle style) => Text(
    text,
    style: style,
    maxLines: 1,
    softWrap: false,
    overflow: TextOverflow.ellipsis,
  );

  TextStyle _mono(
    double size, {
    FontWeight weight = FontWeight.w700,
    Color? color,
  }) {
    return TextStyle(
      fontFamily: _tokens.type.figureFamily,
      fontSize: size,
      fontWeight: weight,
      color: color ?? _tokens.slate,
    );
  }

  @override
  Widget build(BuildContext context) {
    return Container(
      key: const Key('splash-card'),
      width: _cardWidth,
      height: _cardHeight,
      padding: const EdgeInsets.all(14),
      decoration: BoxDecoration(
        color: Colors.white,
        borderRadius: BorderRadius.circular(_cardRadius),
        border: Border.all(color: _tokens.ink, width: 3),
        boxShadow: _tokens.shadows.hard(_tokens.ink, _tokens.shadows.panel),
      ),
      child: Column(
        mainAxisAlignment: MainAxisAlignment.spaceBetween,
        children: [
          Row(
            crossAxisAlignment: CrossAxisAlignment.start,
            mainAxisAlignment: MainAxisAlignment.spaceBetween,
            children: [
              Flexible(
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    DecoratedBox(
                      decoration: BoxDecoration(
                        color: _tokens.yellow,
                        borderRadius: BorderRadius.circular(4),
                        border: Border.all(color: _tokens.ink, width: 2),
                        boxShadow: _tokens.shadows.hard(_tokens.ink, 1),
                      ),
                      child: Padding(
                        padding: const EdgeInsets.symmetric(
                          horizontal: 6,
                          vertical: 2,
                        ),
                        child: Row(
                          mainAxisSize: MainAxisSize.min,
                          children: [
                            Container(
                              width: 6,
                              height: 6,
                              decoration: BoxDecoration(
                                color: _tokens.ink,
                                shape: BoxShape.circle,
                              ),
                            ),
                            const SizedBox(width: 4),
                            Flexible(
                              child: _line(
                                'SOLVIX RESERVE CARD',
                                _mono(
                                  8,
                                  weight: FontWeight.w800,
                                  color: _tokens.ink,
                                ),
                              ),
                            ),
                          ],
                        ),
                      ),
                    ),
                    const SizedBox(height: 4),
                    _line(
                      '₦48,250.00',
                      _mono(20, weight: FontWeight.w900, color: _tokens.ink),
                    ),
                  ],
                ),
              ),
              const _Chip(),
            ],
          ),
          Column(
            children: [
              Container(
                height: 7,
                decoration: BoxDecoration(
                  color: _tokens.ink,
                  borderRadius: BorderRadius.circular(999),
                  border: Border.all(color: _tokens.ink),
                ),
                clipBehavior: Clip.antiAlias,
                child: Row(
                  children: [
                    Expanded(
                      flex: 2,
                      child: Container(color: _tokens.sapphireFill),
                    ),
                    Expanded(child: Container(color: _tokens.yellow)),
                  ],
                ),
              ),
              const SizedBox(height: 4),
              Row(
                mainAxisAlignment: MainAxisAlignment.spaceBetween,
                children: [
                  Flexible(child: _line('LIQUIDITY FLOW', _mono(7.5))),
                  Flexible(
                    child: _line(
                      'PRESSURE MAX',
                      _mono(
                        7.5,
                        weight: FontWeight.w900,
                        color: _tokens.sapphire,
                      ),
                    ),
                  ),
                ],
              ),
            ],
          ),
          Row(
            crossAxisAlignment: CrossAxisAlignment.end,
            mainAxisAlignment: MainAxisAlignment.spaceBetween,
            children: [
              Flexible(
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    _line('CAPITAL FLOW ALLOCATION', _mono(7.5)),
                    const SizedBox(height: 2),
                    DecoratedBox(
                      decoration: BoxDecoration(
                        color: _tokens.mint,
                        borderRadius: BorderRadius.circular(4),
                        border: Border.all(color: _tokens.ink),
                      ),
                      child: Padding(
                        padding: const EdgeInsets.symmetric(
                          horizontal: 6,
                          vertical: 1,
                        ),
                        child: _line(
                          '▲ Cash Flow Ready',
                          _mono(9, weight: FontWeight.w900, color: _tokens.ink),
                        ),
                      ),
                    ),
                  ],
                ),
              ),
              Row(
                children: [
                  _Circle(color: _tokens.sapphireFill),
                  Transform.translate(
                    offset: const Offset(-6, 0),
                    child: _Circle(color: _tokens.yellow),
                  ),
                ],
              ),
            ],
          ),
        ],
      ),
    );
  }
}

class _Chip extends StatelessWidget {
  const _Chip();

  @override
  Widget build(BuildContext context) {
    return Container(
      width: 32,
      height: 28,
      decoration: BoxDecoration(
        color: _tokens.yellow,
        borderRadius: BorderRadius.circular(6),
        border: Border.all(color: _tokens.ink, width: 2),
        boxShadow: _tokens.shadows.hard(_tokens.ink, 1),
      ),
      child: Center(
        child: Container(
          width: 20,
          height: 16,
          padding: const EdgeInsets.all(2),
          decoration: BoxDecoration(
            color: _tokens.ink.withValues(alpha: 0.1),
            border: Border.all(color: _tokens.ink),
            borderRadius: BorderRadius.circular(2),
          ),
          child: GridView.count(
            crossAxisCount: 2,
            mainAxisSpacing: 2,
            crossAxisSpacing: 2,
            physics: const NeverScrollableScrollPhysics(),
            children: [
              for (var cell = 0; cell < 4; cell++)
                Container(color: _tokens.ink.withValues(alpha: 0.7)),
            ],
          ),
        ),
      ),
    );
  }
}

class _Circle extends StatelessWidget {
  const _Circle({required this.color});

  final Color color;

  @override
  Widget build(BuildContext context) {
    return Container(
      width: 20,
      height: 20,
      decoration: BoxDecoration(
        color: color,
        shape: BoxShape.circle,
        border: Border.all(color: _tokens.ink, width: 2),
      ),
    );
  }
}
