import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:solvix/app.dart';
import 'package:solvix/features/auth/auth_providers.dart';
import 'package:solvix/features/intro/onboarding_slides.dart';
import 'package:solvix/features/intro/onboarding_store.dart';
import 'package:solvix/features/intro/splash_screen.dart';

import '../../fake_api_client.dart';
import '../../fake_auth_repository.dart';

class FakeOnboardingStore implements OnboardingStore {
  FakeOnboardingStore({this.seen = false});

  bool seen;
  int markCalls = 0;

  @override
  Future<bool> isSeen() async => seen;

  @override
  Future<void> markSeen() async {
    markCalls++;
    seen = true;
  }
}

Future<void> pumpApp(
  WidgetTester tester, {
  required FakeOnboardingStore store,
  String? userId,
}) async {
  await tester.pumpWidget(
    ProviderScope(
      overrides: [
        authRepositoryProvider.overrideWithValue(
          FakeAuthRepository(userId: userId),
        ),
        baseApiClientProvider.overrideWithValue(
          FakeApiClient((_) async => <String, Object?>{'user_id': 'u'}),
        ),
        onboardingStoreProvider.overrideWithValue(store),
      ],
      child: const SolvixApp(),
    ),
  );
}

void main() {
  testWidgets('splash shows the hint and a tap moves on', (tester) async {
    final store = FakeOnboardingStore();
    await pumpApp(tester, store: store);
    expect(find.byType(SplashScreen), findsOneWidget);
    expect(find.text('TAP ANYWHERE TO CONTINUE'), findsOneWidget);
    await tester.tap(find.byType(SplashScreen));
    await tester.pumpAndSettle();
    expect(find.byType(SplashScreen), findsNothing);
    expect(find.text('See your cash position'), findsOneWidget);
  });

  testWidgets('splash waits for a tap and never advances by itself', (
    tester,
  ) async {
    await pumpApp(tester, store: FakeOnboardingStore());
    await tester.pump(const Duration(seconds: 30));
    expect(find.byType(SplashScreen), findsOneWidget);
    expect(find.text('See your cash position'), findsNothing);
    expect(find.byKey(const Key('email-field')), findsNothing);
  });

  testWidgets('the logo floats in stepped movements after the pop', (
    tester,
  ) async {
    await pumpApp(tester, store: FakeOnboardingStore());
    await tester.pump(const Duration(milliseconds: 2000));
    final tops = <double>{};
    for (var tick = 0; tick < 24; tick++) {
      await tester.pump(const Duration(milliseconds: 100));
      tops.add(tester.getTopLeft(find.byKey(const Key('splash-hero'))).dy);
    }
    expect(tops.length, greaterThan(2));
  });

  testWidgets('the ground shadow shrinks as the logo rises', (tester) async {
    await pumpApp(tester, store: FakeOnboardingStore());
    await tester.pump(const Duration(milliseconds: 2000));
    final widths = <double>{};
    for (var tick = 0; tick < 24; tick++) {
      await tester.pump(const Duration(milliseconds: 100));
      widths.add(
        tester.getSize(find.byKey(const Key('splash-ground-shadow'))).width,
      );
    }
    expect(widths.length, greaterThan(2));
  });

  testWidgets('reduced motion keeps the logo still', (tester) async {
    tester.platformDispatcher.accessibilityFeaturesTestValue =
        const FakeAccessibilityFeatures(disableAnimations: true);
    addTearDown(tester.platformDispatcher.clearAccessibilityFeaturesTestValue);
    await pumpApp(tester, store: FakeOnboardingStore());
    final first = tester.getTopLeft(find.text('CASH FLOW'));
    await tester.pump(const Duration(seconds: 3));
    expect(tester.getTopLeft(find.text('CASH FLOW')), first);
  });

  testWidgets('two quick taps still land on onboarding once', (tester) async {
    final store = FakeOnboardingStore();
    await pumpApp(tester, store: store);
    await tester.tap(find.byType(SplashScreen));
    await tester.tap(find.byType(SplashScreen), warnIfMissed: false);
    await tester.pumpAndSettle();
    expect(find.text('See your cash position'), findsOneWidget);
  });

  testWidgets('onboarding steps through three slides then reaches sign in', (
    tester,
  ) async {
    final store = FakeOnboardingStore();
    await pumpApp(tester, store: store);
    await tester.tap(find.byType(SplashScreen));
    await tester.pumpAndSettle();

    expect(find.text('1 / 3'), findsOneWidget);
    await tester.tap(find.byKey(const Key('onboarding-next')));
    await tester.pumpAndSettle();
    expect(find.text('Look ahead with a forecast'), findsOneWidget);
    expect(find.text('Back'), findsOneWidget);

    await tester.tap(find.text('Back'));
    await tester.pumpAndSettle();
    expect(find.text('See your cash position'), findsOneWidget);

    await tester.tap(find.byKey(const Key('onboarding-next')));
    await tester.pumpAndSettle();
    await tester.tap(find.byKey(const Key('onboarding-next')));
    await tester.pumpAndSettle();
    expect(find.text('Get started'), findsOneWidget);

    await tester.tap(find.byKey(const Key('onboarding-next')));
    await tester.pumpAndSettle();
    expect(find.byKey(const Key('email-field')), findsOneWidget);
    expect(store.markCalls, 1);
  });

  testWidgets('Skip goes to sign in and remembers it', (tester) async {
    final store = FakeOnboardingStore();
    await pumpApp(tester, store: store);
    await tester.tap(find.byType(SplashScreen));
    await tester.pumpAndSettle();
    await tester.tap(find.text('Skip'));
    await tester.pumpAndSettle();
    expect(find.byKey(const Key('email-field')), findsOneWidget);
    expect(store.seen, isTrue);
  });

  testWidgets('onboarding is skipped when it was seen before', (tester) async {
    await pumpApp(tester, store: FakeOnboardingStore(seen: true));
    await tester.tap(find.byType(SplashScreen));
    await tester.pumpAndSettle();
    expect(find.byKey(const Key('email-field')), findsOneWidget);
  });

  testWidgets('signed-in users skip onboarding and see the shell', (
    tester,
  ) async {
    final store = FakeOnboardingStore();
    await pumpApp(tester, store: store, userId: 'u1');
    await tester.tap(find.byType(SplashScreen));
    await tester.pumpAndSettle();
    expect(find.text('Home'), findsWidgets);
    expect(store.markCalls, 0);
  });

  testWidgets('reduced motion shows the finished splash frame at once', (
    tester,
  ) async {
    tester.platformDispatcher.accessibilityFeaturesTestValue =
        const FakeAccessibilityFeatures(disableAnimations: true);
    addTearDown(tester.platformDispatcher.clearAccessibilityFeaturesTestValue);
    await pumpApp(tester, store: FakeOnboardingStore());
    expect(find.text('CASH FLOW'), findsOneWidget);
    final opacity = tester.widgetList<Opacity>(find.byType(Opacity));
    expect(opacity.where((widget) => widget.opacity == 1), isNotEmpty);
  });

  test('onboarding copy never says predicts or will run out', () {
    final copy = onboardingSlides
        .map((slide) => '${slide.title} ${slide.subtitle} ${slide.badge}')
        .join(' ')
        .toLowerCase();
    expect(copy.contains('predict'), isFalse);
    expect(copy.contains('will run out'), isFalse);
    expect(copy.contains('shortfall'), isFalse);
  });

  test('every onboarding image path is a bundled asset', () {
    for (final slide in onboardingSlides) {
      expect(slide.image.startsWith('assets/images/'), isTrue);
    }
  });
}
