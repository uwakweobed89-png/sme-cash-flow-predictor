import 'package:flutter/painting.dart';

/// Spacing on an 8dp grid. [hairline] is the one allowed 4dp step.
class AppSpacing {
  const AppSpacing();

  final double hairline = 4;
  final double s1 = 8;
  final double s2 = 16;
  final double s3 = 24;
  final double s4 = 32;
  final double s6 = 48;

  /// Every grid step, excluding [hairline].
  List<double> get steps => <double>[s1, s2, s3, s4, s6];
}

/// Type scale and font families.
///
/// The font files are not bundled yet, so Flutter falls back to the platform
/// sans and monospace faces until they are added as assets.
class AppType {
  const AppType();

  final String displayFamily = 'PlusJakartaSans';
  final String figureFamily = 'JetBrainsMono';

  final double caption = 12;
  final double bodySmall = 14;
  final double body = 16;
  final double title = 20;
  final double heading = 24;
  final double balance = 32;

  List<double> get sizes => <double>[
    caption,
    bodySmall,
    body,
    title,
    heading,
    balance,
  ];

  /// The bundled fonts are variable fonts, so the weight is set on the
  /// `wght` axis as well as on the style.
  List<FontVariation> variations(FontWeight weight) => <FontVariation>[
    FontVariation('wght', weight.value.toDouble()),
  ];
}

/// Hard offset shadows with no blur, as in the prototype.
class AppShadows {
  const AppShadows();

  final double small = 2;
  final double card = 3;
  final double panel = 6;

  List<BoxShadow> hard(Color ink, double offset) => <BoxShadow>[
    BoxShadow(color: ink, offset: Offset(offset, offset)),
  ];
}

/// Named design tokens. Values come from the approved proposal in
/// mobile/README.md.
class AppTokens {
  const AppTokens({
    required this.paper,
    required this.ink,
    required this.slate,
    required this.emerald,
    required this.sapphire,
    required this.alert,
    required this.alertText,
    required this.card,
    required this.yellow,
    required this.yellowSoft,
    required this.mint,
    required this.sapphireFill,
    required this.pinkTint,
    required this.tan,
    required this.butter,
    required this.sky,
    required this.skyStrong,
    required this.leaf,
    required this.leafStrong,
    required this.purple,
    required this.purpleTint,
    required this.amber,
    required this.amberTint,
    required this.mintTint,
    required this.blueTint,
    required this.hairlineBorder,
    required this.slateLight,
  });

  static const AppTokens light = AppTokens(
    paper: Color(0xFFFBF9F4),
    ink: Color(0xFF000000),
    slate: Color(0xFF475569),
    emerald: Color(0xFF047857),
    sapphire: Color(0xFF2563EB),
    alert: Color(0xFFE11D48),
    alertText: Color(0xFFBE123C),
    card: Color(0xFFFFFFFF),
    yellow: Color(0xFFFFE600),
    yellowSoft: Color(0xFFFEF08A),
    mint: Color(0xFF00F5A0),
    sapphireFill: Color(0xFF3B82F6),
    pinkTint: Color(0xFFFEE2E2),
    tan: Color(0xFFEDE8DF),
    butter: Color(0xFFFEF9C3),
    sky: Color(0xFF93C5FD),
    skyStrong: Color(0xFF60A5FA),
    leaf: Color(0xFF86EFAC),
    leafStrong: Color(0xFF4ADE80),
    purple: Color(0xFF8E00ED),
    purpleTint: Color(0xFFF3E8FF),
    amber: Color(0xFF92400E),
    amberTint: Color(0xFFFEF3C7),
    mintTint: Color(0xFFE5FDEF),
    blueTint: Color(0xFFE0ECFF),
    hairlineBorder: Color(0xFFE2E8F0),
    slateLight: Color(0xFF64748B),
  );

  final Color paper;
  final Color ink;
  final Color slate;
  final Color emerald;
  final Color sapphire;

  /// Bright red for fills and icons. Use [alertText] for text on paper.
  final Color alert;
  final Color alertText;
  final Color card;

  /// Decorative fills, never used for text.
  final Color yellow;
  final Color yellowSoft;
  final Color mint;
  final Color sapphireFill;
  final Color pinkTint;
  final Color tan;

  /// A pale yellow tint for header areas.
  final Color butter;

  /// Light blue and green action fills, with their hover shades.
  final Color sky;
  final Color skyStrong;
  final Color leaf;
  final Color leafStrong;

  /// The accent for AI and simulation surfaces, readable as text on paper
  /// and on cards. [purpleTint] is its pale fill.
  final Color purple;
  final Color purpleTint;

  /// Warning text and its pale fill.
  final Color amber;
  final Color amberTint;

  /// Pale fills for good and informational panels.
  final Color mintTint;
  final Color blueTint;

  /// The thin border of soft surfaces. Not for text.
  final Color hairlineBorder;

  /// A quieter text colour for hints and placeholders.
  final Color slateLight;

  AppSpacing get spacing => const AppSpacing();
  AppType get type => const AppType();
  AppShadows get shadows => const AppShadows();

  /// Outline width for cards, buttons and inputs.
  double get outline => 2;

  double get radiusControl => 8;
  double get radiusCard => 16;
}
