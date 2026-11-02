import 'package:flutter/painting.dart';

/// One onboarding slide. Copy follows the M6 rule: no "predicts" and no
/// "will run out"; forecasts are described as experimental.
class OnboardingSlide {
  const OnboardingSlide({
    required this.badge,
    required this.badgeColor,
    required this.title,
    required this.subtitle,
    required this.image,
    required this.imageDescription,
  });

  final String badge;
  final Color badgeColor;
  final String title;
  final String subtitle;
  final String image;
  final String imageDescription;
}

const List<OnboardingSlide> onboardingSlides = <OnboardingSlide>[
  OnboardingSlide(
    badge: 'Cash position',
    badgeColor: Color(0xFFFEF08A),
    title: 'See your cash position',
    subtitle:
        'Your balance, money in and money out, all in one place, '
        'updated from your accounts.',
    image: 'assets/images/onboard_cash_position.jpg',
    imageDescription:
        'A person holding a gold coin, with a wallet and bank cards floating '
        'above.',
  ),
  OnboardingSlide(
    badge: 'Experimental forecast',
    badgeColor: Color(0xFF86EFAC),
    title: 'Look ahead with a forecast',
    subtitle:
        'See a range for your balance over the next 30 to 90 days, and get '
        'an alert when it could fall below your reserve.',
    image: 'assets/images/onboard_forecast.jpg',
    imageDescription:
        'A person watering a coin plant that grows on rising bar charts.',
  ),
  OnboardingSlide(
    badge: 'Spending',
    badgeColor: Color(0xFFFCA5A5),
    title: 'Know where money goes',
    subtitle:
        'Spending by category and weekly cash in and out, so you can spot '
        'costs that are creeping up.',
    image: 'assets/images/onboard_spending.jpg',
    imageDescription:
        'A person sorting bills and costs into labelled boxes next to a '
        'dashboard.',
  ),
];
