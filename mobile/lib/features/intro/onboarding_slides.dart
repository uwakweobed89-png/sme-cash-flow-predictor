import 'package:flutter/painting.dart';
import 'package:solvix/features/intro/splash_shapes.dart';

/// One onboarding slide. Copy follows the M6 rule: no "predicts" and no
/// "will run out"; forecasts are described as experimental.
class OnboardingSlide {
  const OnboardingSlide({
    required this.badge,
    required this.badgeColor,
    required this.stageColor,
    required this.title,
    required this.highlight,
    required this.subtitle,
    required this.accents,
    required this.image,
    required this.imageDescription,
  });

  final String badge;
  final Color badgeColor;

  /// The soft tint behind the picture.
  final Color stageColor;
  final String title;

  /// The part of [title] that gets the marker highlight.
  final String highlight;
  final String subtitle;

  /// The two shapes that float around the picture.
  final List<ShardKind> accents;
  final String image;
  final String imageDescription;
}

const List<OnboardingSlide> onboardingSlides = <OnboardingSlide>[
  OnboardingSlide(
    badge: 'Cash position',
    badgeColor: Color(0xFFFEF08A),
    stageColor: Color(0xFFFEF9C3),
    title: 'See your cash position',
    highlight: 'cash position',
    subtitle:
        'Your balance, money in and money out, all in one place, '
        'updated from your accounts.',
    accents: <ShardKind>[ShardKind.spark, ShardKind.disc],
    image: 'assets/images/onboard_cash_position.jpg',
    imageDescription:
        'A person holding a gold coin, with a wallet and bank cards floating '
        'above.',
  ),
  OnboardingSlide(
    badge: 'Experimental forecast',
    badgeColor: Color(0xFF86EFAC),
    stageColor: Color(0xFFDCFCE7),
    title: 'Look ahead with a forecast',
    highlight: 'forecast',
    subtitle:
        'See a range for your balance over the next 30 to 90 days, and get '
        'an alert when it could fall below your reserve.',
    accents: <ShardKind>[ShardKind.star, ShardKind.diamond],
    image: 'assets/images/onboard_forecast.jpg',
    imageDescription:
        'A person watering a coin plant that grows on rising bar charts.',
  ),
  OnboardingSlide(
    badge: 'Spending',
    badgeColor: Color(0xFFBFDBFE),
    stageColor: Color(0xFFE0F2FE),
    title: 'Know where money goes',
    highlight: 'money goes',
    subtitle:
        'Spending by category and weekly cash in and out, so you can spot '
        'costs that are creeping up.',
    accents: <ShardKind>[ShardKind.disc, ShardKind.spark],
    image: 'assets/images/onboard_money_flow.jpg',
    imageDescription:
        'A person walking up steps made of gold coins, carrying a large coin, '
        'beside a dashboard with a chart.',
  ),
];

/// The colours at the left and right edges of a slide's stage. Each edge is
/// the midpoint with the neighbouring slide's tint, so two stages always
/// meet in the same colour while swiping and the tints blend instead of
/// showing a seam. The first slide's left edge and the last slide's right
/// edge keep their own tint.
(Color left, Color right) stageEdges(int position) {
  final own = onboardingSlides[position].stageColor;
  final before = position > 0
      ? Color.lerp(onboardingSlides[position - 1].stageColor, own, 0.5)!
      : own;
  final after = position < onboardingSlides.length - 1
      ? Color.lerp(own, onboardingSlides[position + 1].stageColor, 0.5)!
      : own;
  return (before, after);
}
