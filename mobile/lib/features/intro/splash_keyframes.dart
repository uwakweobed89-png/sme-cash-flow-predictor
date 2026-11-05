import 'package:flutter/animation.dart';

/// One CSS-style keyframe: a position in percent of the clip, and a value.
typedef Keyframe = (double percent, double value);

/// Samples [keys] at [clock], a share of the clip from 0 to 1. [curve] eases
/// each segment between two keyframes, as CSS `animation-timing-function`
/// does. Before the first key and after the last, the value holds.
double sampleKeys(double clock, List<Keyframe> keys, Curve curve) {
  final percent = clock.clamp(0.0, 1.0) * 100;
  if (percent <= keys.first.$1) return keys.first.$2;
  for (var index = 1; index < keys.length; index++) {
    final (end, endValue) = keys[index];
    if (percent <= end) {
      final (start, startValue) = keys[index - 1];
      if (end == start) return endValue;
      final local = curve.transform((percent - start) / (end - start));
      return startValue + (endValue - startValue) * local;
    }
  }
  return keys.last.$2;
}

// The values below are taken from the approved design's keyframes. Each clip
// has its own length: card, burst and shards 2.5s, logo 2.6s, stickers 2.8s
// and 2.95s.

// Card: rises in, settles, charges up, swells, then bursts (2.5s clip).
const Curve cardCurve = Cubic(0.25, 1, 0.5, 1);
const List<Keyframe> cardOpacityKeys = <Keyframe>[
  (0, 0),
  (18, 1),
  (71, 1),
  (73, 0.9),
  (75, 0),
  (100, 0),
];
const List<Keyframe> cardRiseKeys = <Keyframe>[
  (0, 110),
  (18, -14),
  (30, 4),
  (40, 0),
  (100, 0),
];
const List<Keyframe> cardScaleXKeys = <Keyframe>[
  (0, 0.65),
  (18, 1.08),
  (30, 0.97),
  (40, 1),
  (54, 1),
  (57, 1.04),
  (60, 0.97),
  (64, 1.12),
  (68, 1.24),
  (71, 1.36),
  (73, 1.65),
  (75, 2),
  (100, 2),
];
const List<Keyframe> cardScaleYKeys = <Keyframe>[
  (0, 0.65),
  (18, 0.94),
  (30, 1.03),
  (40, 1),
  (54, 1),
  (57, 0.97),
  (60, 1.05),
  (64, 0.92),
  (68, 1.18),
  (71, 1.3),
  (73, 1.55),
  (75, 2),
  (100, 2),
];
const List<Keyframe> cardRotationKeys = <Keyframe>[
  (0, -10),
  (18, 4),
  (30, -2),
  (40, 0),
  (54, 0),
  (57, 2),
  (60, -2.5),
  (64, 2),
  (68, -1),
  (71, 0.5),
  (73, 0),
  (100, 0),
];

/// How white-hot the card is, standing in for the design's brightness filter.
const List<Keyframe> cardWhiteKeys = <Keyframe>[
  (0, 0),
  (54, 0),
  (57, 0.05),
  (60, 0.1),
  (64, 0.15),
  (68, 0.2),
  (71, 0.6),
  (73, 0.9),
  (100, 0.9),
];
const List<Keyframe> cardGlowAlphaKeys = <Keyframe>[
  (0, 0),
  (54, 0),
  (57, 0.6),
  (60, 0.8),
  (64, 0.8),
  (68, 1),
  (71, 1),
  (73, 0.6),
  (75, 0),
  (100, 0),
];
const List<Keyframe> cardGlowBlurKeys = <Keyframe>[
  (0, 0),
  (54, 0),
  (57, 10),
  (60, 16),
  (64, 22),
  (68, 30),
  (100, 30),
];

/// 0 is a yellow glow, 1 a blue one; the design flashes blue once.
const List<Keyframe> cardGlowBlueKeys = <Keyframe>[
  (0, 0),
  (60, 0),
  (64, 1),
  (68, 0),
  (100, 0),
];

// Shockwave rings and starburst (2.5s clip).
const Curve burstCurve = Cubic(0.16, 1, 0.3, 1);
const List<Keyframe> shockOpacityKeys = <Keyframe>[
  (0, 0),
  (70, 0),
  (72, 1),
  (84, 0.9),
  (98, 0),
  (100, 0),
];
const List<Keyframe> shockScaleKeys = <Keyframe>[
  (0, 0.2),
  (70, 0.2),
  (72, 0.5),
  (84, 1.6),
  (98, 2.5),
  (100, 2.5),
];
const List<Keyframe> shockRotationKeys = <Keyframe>[
  (0, 0),
  (72, 0),
  (84, 35),
  (98, 70),
  (100, 70),
];

const Curve flashCurve = Cubic(0.2, 1, 0.4, 1);
const List<Keyframe> flashOpacityKeys = <Keyframe>[
  (0, 0),
  (70, 0),
  (72, 1),
  (80, 0.85),
  (92, 0),
  (100, 0),
];
const List<Keyframe> flashScaleKeys = <Keyframe>[
  (0, 0),
  (70, 0),
  (72, 1.1),
  (80, 1.9),
  (92, 2.6),
  (100, 2.6),
];
const List<Keyframe> flashRotationKeys = <Keyframe>[
  (0, 0),
  (70, 0),
  (72, 15),
  (80, 35),
  (92, 60),
  (100, 60),
];

// Debris shards (2.5s clip). Travel 0 is the burst centre, 1 the first
// position and 2 the far position.
const Curve shardCurve = Cubic(0.16, 1, 0.3, 1);
const List<Keyframe> shardOpacityKeys = <Keyframe>[
  (0, 0),
  (71, 0),
  (75, 1),
  (94, 0),
  (100, 0),
];
const List<Keyframe> shardScaleKeys = <Keyframe>[
  (0, 0),
  (71, 0),
  (75, 1.4),
  (94, 0.7),
  (100, 0.7),
];
const List<Keyframe> shardTravelKeys = <Keyframe>[
  (0, 0),
  (71, 0),
  (75, 1),
  (94, 2),
  (100, 2),
];

// Logo shooting out of the pop (2.6s clip).
const Curve logoCurve = Cubic(0.22, 1, 0.36, 1);
const List<Keyframe> logoOpacityKeys = <Keyframe>[
  (0, 0),
  (71, 0),
  (73, 1),
  (100, 1),
];
const List<Keyframe> logoScaleXKeys = <Keyframe>[
  (0, 0.04),
  (71, 0.04),
  (73, 0.28),
  (79, 1.36),
  (86, 0.9),
  (93, 1.05),
  (100, 1),
];
const List<Keyframe> logoScaleYKeys = <Keyframe>[
  (0, 0.04),
  (71, 0.04),
  (73, 0.28),
  (79, 0.82),
  (86, 1.15),
  (93, 0.96),
  (100, 1),
];
const List<Keyframe> logoRotationKeys = <Keyframe>[
  (0, -35),
  (71, -35),
  (73, -18),
  (79, 8),
  (86, -4),
  (93, 1.5),
  (100, 0),
];

// Stickers popping in (2.8s and 2.95s clips).
const Curve stickerCurve = Cubic(0.34, 1.56, 0.64, 1);
const List<Keyframe> stickerOpacityKeys = <Keyframe>[
  (0, 0),
  (75, 0),
  (88, 1),
  (100, 1),
];
const List<Keyframe> stickerScaleKeys = <Keyframe>[
  (0, 0),
  (75, 0),
  (88, 1.25),
  (100, 1),
];
const List<Keyframe> stickerRiseKeys = <Keyframe>[
  (0, 20),
  (75, 20),
  (88, -5),
  (100, 0),
];
