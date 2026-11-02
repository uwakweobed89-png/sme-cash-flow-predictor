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

  testWidgets('splash advances by itself after about four seconds', (
    tester,
  ) async {
    await pumpApp(tester, store: FakeOnboardingStore());
    await tester.pump(const Duration(seconds: 4));
    expect(find.byType(SplashScreen), findsOneWidget);
    await tester.pump(const Duration(milliseconds: 400));
    await tester.pumpAndSettle();
    expect(find.byType(SplashScreen), findsNothing);
  });

  testWidgets('a tap and the timer together advance only once', (tester) async {
    final store = FakeOnboardingStore();
    await pumpApp(tester, store: store);
    await tester.tap(find.byType(SplashScreen));
    await tester.pump(const Duration(seconds: 5));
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
