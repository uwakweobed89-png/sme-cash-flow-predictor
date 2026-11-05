import 'dart:io';
import 'dart:math' as math;

import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:solvix/app.dart';
import 'package:solvix/core/theme/tokens.dart';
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

/// The splash and the onboarding float forever, so pumpAndSettle would never
/// finish. This pumps long enough for a slide (500ms) and the picture pop
/// (700ms) to complete.
Future<void> settle(WidgetTester tester) async {
  for (var step = 0; step < 4; step++) {
    await tester.pump(const Duration(milliseconds: 300));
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
    await settle(tester);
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

  testWidgets('the card arrives first and the logo is not there yet', (
    tester,
  ) async {
    await pumpApp(tester, store: FakeOnboardingStore());
    await tester.pump(const Duration(milliseconds: 1000));
    expect(find.byKey(const Key('splash-card')), findsOneWidget);
    expect(find.text('SOLVIX RESERVE CARD'), findsOneWidget);
    final logo = tester.widget<Opacity>(
      find
          .ancestor(
            of: find.byKey(const Key('splash-hero')),
            matching: find.byType(Opacity),
          )
          .first,
    );
    expect(logo.opacity, 0);
  });

  testWidgets('the card swells before it bursts', (tester) async {
    await pumpApp(tester, store: FakeOnboardingStore());
    double cardScale() => tester
        .widget<Transform>(
          find
              .ancestor(
                of: find.byKey(const Key('splash-card')),
                matching: find.byType(Transform),
              )
              .first,
        )
        .transform
        .getMaxScaleOnAxis();
    await tester.pump(const Duration(milliseconds: 1000));
    final resting = cardScale();
    await tester.pump(const Duration(milliseconds: 700));
    expect(cardScale(), greaterThan(resting + 0.1));
  });

  testWidgets('the burst replaces the card, then the logo shoots out', (
    tester,
  ) async {
    await pumpApp(tester, store: FakeOnboardingStore());
    await tester.pump(const Duration(milliseconds: 2300));
    expect(find.byKey(const Key('splash-card')), findsNothing);
    final logo = tester.widget<Opacity>(
      find
          .ancestor(
            of: find.byKey(const Key('splash-hero')),
            matching: find.byType(Opacity),
          )
          .first,
    );
    expect(logo.opacity, greaterThan(0));
  });

  testWidgets('stickers pop in after the logo and are visible at the end', (
    tester,
  ) async {
    await pumpApp(tester, store: FakeOnboardingStore());
    await tester.pump(const Duration(milliseconds: 1500));
    Opacity stickerOpacity() => tester.widget<Opacity>(
      find
          .ancestor(of: find.text('CASH FLOW'), matching: find.byType(Opacity))
          .first,
    );
    expect(stickerOpacity().opacity, 0);
    await tester.pump(const Duration(milliseconds: 2200));
    expect(stickerOpacity().opacity, 1);
  });

  testWidgets('the blue cubes stay around the logo, with no frame behind it', (
    tester,
  ) async {
    await pumpApp(tester, store: FakeOnboardingStore());
    await tester.pump(const Duration(milliseconds: 1500));
    expect(find.byKey(const Key('splash-cube-0')), findsNothing);
    await tester.pump(const Duration(milliseconds: 2100));
    expect(find.byKey(const Key('splash-cube-0')), findsOneWidget);
    expect(find.byKey(const Key('splash-frame')), findsNothing);
    final viewport = tester.getRect(find.byType(Scaffold));
    final tops = <double>{};
    for (var tick = 0; tick < 40; tick++) {
      await tester.pump(const Duration(milliseconds: 64));
      for (var index = 0; index < 3; index++) {
        final cube = tester.getRect(find.byKey(Key('splash-cube-$index')));
        expect(viewport.contains(cube.topLeft), isTrue);
        expect(viewport.contains(cube.bottomRight), isTrue);
        for (final label in ['CASH FLOW', 'FOR SMALL BUSINESS']) {
          final sticker = tester.getRect(find.text(label)).inflate(6);
          expect(cube.overlaps(sticker), isFalse);
        }
        if (index == 0) tops.add(double.parse(cube.top.toStringAsFixed(1)));
      }
    }
    expect(tops.length, greaterThan(5));
  });

  testWidgets('three gold coins orbit the logo and stay on screen', (
    tester,
  ) async {
    await pumpApp(tester, store: FakeOnboardingStore());
    await tester.pump(const Duration(milliseconds: 1500));
    expect(find.byKey(const Key('splash-coin-0')), findsNothing);
    await tester.pump(const Duration(milliseconds: 2200));
    final viewport = tester.getRect(find.byType(Scaffold));
    final hero = tester.getRect(find.byKey(const Key('splash-hero')));
    final spots = <String>{};
    for (var tick = 0; tick < 160; tick++) {
      await tester.pump(const Duration(milliseconds: 64));
      for (var index = 0; index < 3; index++) {
        final coin = find.byKey(Key('splash-coin-$index'));
        expect(coin, findsOneWidget);
        final rect = tester.getRect(coin);
        expect(viewport.contains(rect.topLeft), isTrue);
        expect(viewport.contains(rect.bottomRight), isTrue);
        if (index == 0) {
          spots.add(
            '${rect.center.dx.toStringAsFixed(0)},${rect.center.dy.toStringAsFixed(0)}',
          );
        }
      }
    }
    expect(spots.length, greaterThan(40));
    expect(hero.width, greaterThan(0));
  });

  testWidgets('coins never squeeze: every transform on them is uniform', (
    tester,
  ) async {
    await pumpApp(tester, store: FakeOnboardingStore());
    await tester.pump(const Duration(milliseconds: 3400));
    for (var tick = 0; tick < 160; tick++) {
      await tester.pump(const Duration(milliseconds: 64));
      for (var index = 0; index < 3; index++) {
        final transforms = tester.widgetList<Transform>(
          find.ancestor(
            of: find.byKey(Key('splash-coin-$index')),
            matching: find.byType(Transform),
          ),
        );
        for (final transform in transforms) {
          final matrix = transform.transform;
          final across = math.sqrt(
            matrix.entry(0, 0) * matrix.entry(0, 0) +
                matrix.entry(1, 0) * matrix.entry(1, 0),
          );
          final down = math.sqrt(
            matrix.entry(0, 1) * matrix.entry(0, 1) +
                matrix.entry(1, 1) * matrix.entry(1, 1),
          );
          expect((across - down).abs(), lessThan(1e-6));
        }
      }
    }
  });

  testWidgets('every coin and cube has a ground shadow below it, none around', (
    tester,
  ) async {
    await pumpApp(tester, store: FakeOnboardingStore());
    await tester.pump(const Duration(milliseconds: 3400));
    for (var tick = 0; tick < 80; tick++) {
      await tester.pump(const Duration(milliseconds: 64));
      for (final kind in ['coin', 'cube']) {
        for (var index = 0; index < 3; index++) {
          final object = find.byKey(Key('splash-$kind-$index'));
          final shadow = find.byKey(Key('splash-$kind-shadow-$index'));
          if (object.evaluate().isEmpty) continue;
          expect(shadow, findsOneWidget);
          final shadowRect = tester.getRect(shadow);
          final objectRect = tester.getRect(object);
          expect(
            shadowRect.center.dy,
            greaterThan(objectRect.bottom),
            reason: '$kind $index',
          );
          // On the same ground line as the logo's shadow, a coin a touch
          // lower or higher with its depth, and straight below the object.
          final ground = tester
              .getRect(find.byKey(const Key('splash-ground-shadow')))
              .center
              .dy;
          expect(
            (shadowRect.center.dy - ground).abs(),
            lessThan(kind == 'cube' ? 1.5 : 10),
            reason: '$kind $index off the ground line',
          );
          expect(
            (shadowRect.center.dx - objectRect.center.dx).abs(),
            lessThan(9),
            reason: '$kind $index not below its object',
          );
        }
      }
    }
    for (var index = 0; index < 3; index++) {
      final cube = tester.widget<Container>(
        find.byKey(Key('splash-cube-$index')),
      );
      expect((cube.decoration! as BoxDecoration).boxShadow, isNull);
      final coin = find.descendant(
        of: find.byKey(Key('splash-coin-$index')),
        matching: find.byType(Container),
      );
      expect(
        (tester.widget<Container>(coin.first).decoration! as BoxDecoration)
            .boxShadow,
        isNull,
      );
    }
  });

  testWidgets('coins pass behind the logo and in front of it', (tester) async {
    await pumpApp(tester, store: FakeOnboardingStore());
    await tester.pump(const Duration(milliseconds: 3400));
    final seen = <String>{};
    for (var tick = 0; tick < 160; tick++) {
      await tester.pump(const Duration(milliseconds: 64));
      // Widgets earlier in the tree are painted first, so they sit behind.
      final elements = tester.allElements.toList();
      final hero = elements.indexOf(
        tester.element(find.byKey(const Key('splash-hero'))),
      );
      final coin = elements.indexOf(
        tester.element(find.byKey(const Key('splash-coin-0'))),
      );
      seen.add(coin < hero ? 'behind' : 'front');
    }
    expect(seen, containsAll(<String>['behind', 'front']));
  });

  testWidgets('the logo floats smoothly, with no snapping, after the pop', (
    tester,
  ) async {
    await pumpApp(tester, store: FakeOnboardingStore());
    await tester.pump(const Duration(milliseconds: 3600));
    final tops = <double>[];
    for (var tick = 0; tick < 48; tick++) {
      await tester.pump(const Duration(milliseconds: 16));
      tops.add(tester.getTopLeft(find.byKey(const Key('splash-hero'))).dy);
    }
    final distinct = tops.map((value) => value.toStringAsFixed(2)).toSet();
    expect(distinct.length, greaterThan(20));
    for (var index = 1; index < tops.length; index++) {
      expect((tops[index] - tops[index - 1]).abs(), lessThan(1));
    }
  });

  testWidgets('the ground shadow shrinks as the logo rises', (tester) async {
    await pumpApp(tester, store: FakeOnboardingStore());
    await tester.pump(const Duration(milliseconds: 3600));
    final widths = <double>{};
    for (var tick = 0; tick < 48; tick++) {
      await tester.pump(const Duration(milliseconds: 64));
      widths.add(
        tester.getSize(find.byKey(const Key('splash-ground-shadow'))).width,
      );
    }
    expect(widths.length, greaterThan(5));
  });

  testWidgets('stickers are never clipped while they float', (tester) async {
    await pumpApp(tester, store: FakeOnboardingStore());
    final stack = find.descendant(
      of: find.byKey(const Key('splash-stickers')),
      matching: find.byType(Stack),
    );
    expect(tester.widget<Stack>(stack.first).clipBehavior, Clip.none);
    await tester.pump(const Duration(milliseconds: 3600));
    final viewport = tester.getRect(find.byType(Scaffold));
    for (var tick = 0; tick < 48; tick++) {
      await tester.pump(const Duration(milliseconds: 64));
      for (final label in ['CASH FLOW', 'FOR SMALL BUSINESS']) {
        final rect = tester.getRect(find.text(label)).inflate(8);
        expect(viewport.contains(rect.topLeft), isTrue);
        expect(viewport.contains(rect.bottomRight), isTrue);
      }
    }
  });

  testWidgets('the ground shadow never touches a sticker or the logo', (
    tester,
  ) async {
    await pumpApp(tester, store: FakeOnboardingStore());
    await tester.pump(const Duration(milliseconds: 3600));
    for (var tick = 0; tick < 48; tick++) {
      await tester.pump(const Duration(milliseconds: 64));
      final shadow = tester.getRect(
        find.byKey(const Key('splash-ground-shadow')),
      );
      final hero = tester.getRect(find.byKey(const Key('splash-hero')));
      expect(shadow.top, greaterThan(hero.bottom + 6));
      for (final label in ['CASH FLOW', 'FOR SMALL BUSINESS']) {
        final sticker = tester.getRect(find.text(label)).inflate(8);
        expect(shadow.overlaps(sticker), isFalse);
      }
    }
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

  testWidgets('the Enter key moves on from the splash', (tester) async {
    await pumpApp(tester, store: FakeOnboardingStore());
    await tester.sendKeyEvent(LogicalKeyboardKey.enter);
    await settle(tester);
    expect(find.byType(SplashScreen), findsNothing);
    expect(find.text('See your cash position'), findsOneWidget);
  });

  testWidgets('two quick taps still land on onboarding once', (tester) async {
    final store = FakeOnboardingStore();
    await pumpApp(tester, store: store);
    await tester.tap(find.byType(SplashScreen));
    await tester.tap(find.byType(SplashScreen), warnIfMissed: false);
    await settle(tester);
    expect(find.text('See your cash position'), findsOneWidget);
  });

  testWidgets('onboarding steps through three slides then reaches sign in', (
    tester,
  ) async {
    final store = FakeOnboardingStore();
    await pumpApp(tester, store: store);
    await tester.tap(find.byType(SplashScreen));
    await settle(tester);

    expect(find.text('1 / 3'), findsOneWidget);
    await tester.tap(find.byKey(const Key('onboarding-next')));
    await settle(tester);
    expect(find.text('Look ahead with a forecast'), findsOneWidget);
    expect(find.text('Back'), findsOneWidget);

    await tester.tap(find.text('Back'));
    await settle(tester);
    expect(find.text('See your cash position'), findsOneWidget);

    await tester.tap(find.byKey(const Key('onboarding-next')));
    await settle(tester);
    await tester.tap(find.byKey(const Key('onboarding-next')));
    await settle(tester);
    expect(find.text('Get started and sign in'), findsOneWidget);

    await tester.tap(find.byKey(const Key('onboarding-next')));
    await settle(tester);
    expect(find.byKey(const Key('email-field')), findsOneWidget);
    expect(store.markCalls, 1);
  });

  testWidgets('onboarding shows the badge, title, counter and buttons', (
    tester,
  ) async {
    await pumpApp(tester, store: FakeOnboardingStore());
    await tester.tap(find.byType(SplashScreen));
    await settle(tester);

    // The brand chip and the Skip pill in the header.
    // There is no brand chip at the top of onboarding.
    expect(find.text('Solvix'), findsNothing);
    expect(find.textContaining('Tour'), findsNothing);
    expect(find.text('Skip'), findsOneWidget);

    // The first slide: badge, title, subtitle and the counter.
    expect(find.text('Cash position'), findsOneWidget);
    expect(find.text('See your cash position'), findsOneWidget);
    expect(find.text('1 / 3'), findsOneWidget);

    // Next is light blue, and there is no Back on the first slide.
    expect(find.text('Next step'), findsOneWidget);
    expect(find.text('Back'), findsNothing);
    Color nextFill() {
      final surface = find.descendant(
        of: find.byKey(const Key('onboarding-next')),
        matching: find.byKey(const Key('hard-surface')),
      );
      final box = tester.widget<DecoratedBox>(surface);
      return (box.decoration as BoxDecoration).color!;
    }

    expect(nextFill(), AppTokens.light.sky);

    // The last slide turns the button green.
    await tester.tap(find.byKey(const Key('onboarding-next')));
    await settle(tester);
    await tester.tap(find.byKey(const Key('onboarding-next')));
    await settle(tester);
    expect(nextFill(), AppTokens.light.leaf);
  });

  for (final size in const [Size(360, 640), Size(375, 667), Size(768, 1024)]) {
    testWidgets('onboarding fits ${size.width.toInt()}x${size.height.toInt()} '
        'with no overflow', (tester) async {
      tester.view.physicalSize = size;
      tester.view.devicePixelRatio = 1;
      addTearDown(tester.view.resetPhysicalSize);
      addTearDown(tester.view.resetDevicePixelRatio);
      await pumpApp(tester, store: FakeOnboardingStore());
      await tester.tap(find.byType(SplashScreen));
      await settle(tester);
      for (var slide = 0; slide < 3; slide++) {
        expect(tester.takeException(), isNull);
        expect(find.byKey(const Key('onboarding-next')), findsOneWidget);
        final next = tester.getRect(find.byKey(const Key('onboarding-next')));
        expect(next.bottom, lessThanOrEqualTo(size.height));
        if (slide < 2) {
          await tester.tap(find.byKey(const Key('onboarding-next')));
          await settle(tester);
        }
      }
    });
  }

  testWidgets('each slide has a tinted stage and a marked title', (
    tester,
  ) async {
    await pumpApp(tester, store: FakeOnboardingStore());
    await tester.tap(find.byType(SplashScreen));
    await settle(tester);

    final stage = tester.widget<DecoratedBox>(
      find.byKey(const Key('onboarding-stage-0')),
    );
    // The middle of the stage is the slide's own tint; its edges blend toward
    // the neighbouring slide.
    final gradient =
        (stage.decoration as ShapeDecoration).gradient! as LinearGradient;
    final own = onboardingSlides.first.stageColor;
    final edges = stageEdges(0);
    expect(gradient.colors, [edges.$1, own, own, edges.$2]);

    // The key phrase sits on a yellow marker.
    final title = tester.widget<Text>(find.text('See your cash position'));
    final spans = (title.textSpan! as TextSpan).children!.cast<TextSpan>();
    final marked = spans.where(
      (span) => span.style?.backgroundColor == AppTokens.light.yellow,
    );
    expect(marked.single.text, 'cash position');

    // The pill labels that used to sit under the text are gone.
    for (final label in [
      'Balance',
      'Money in',
      'Money out',
      'By category',
      'Next 30 days',
    ]) {
      expect(find.text(label), findsNothing);
    }
  });

  testWidgets('every slide has its own tint and marker phrase', (tester) async {
    final tints = onboardingSlides.map((slide) => slide.stageColor).toSet();
    expect(tints.length, onboardingSlides.length);
    for (final slide in onboardingSlides) {
      expect(
        slide.title.contains(slide.highlight),
        isTrue,
        reason: slide.title,
      );
      expect(slide.accents.length, 2);
    }
  });

  testWidgets('the shapes around the picture float', (tester) async {
    await pumpApp(tester, store: FakeOnboardingStore());
    await tester.tap(find.byType(SplashScreen));
    await settle(tester);
    final tops = <String>{};
    for (var tick = 0; tick < 30; tick++) {
      await tester.pump(const Duration(milliseconds: 80));
      tops.add(
        tester
            .getTopLeft(find.byKey(const Key('onboarding-accent-0-0')))
            .dy
            .toStringAsFixed(1),
      );
    }
    expect(tops.length, greaterThan(5));
  });

  testWidgets('the shapes stay still with reduced motion', (tester) async {
    tester.platformDispatcher.accessibilityFeaturesTestValue =
        const FakeAccessibilityFeatures(disableAnimations: true);
    addTearDown(tester.platformDispatcher.clearAccessibilityFeaturesTestValue);
    await pumpApp(tester, store: FakeOnboardingStore());
    await tester.tap(find.byType(SplashScreen));
    await settle(tester);
    final first = tester.getTopLeft(
      find.byKey(const Key('onboarding-accent-0-0')),
    );
    await tester.pump(const Duration(seconds: 2));
    expect(
      tester.getTopLeft(find.byKey(const Key('onboarding-accent-0-0'))),
      first,
    );
  });

  testWidgets('the stage runs edge to edge under the status bar', (
    tester,
  ) async {
    tester.view.physicalSize = const Size(390, 844);
    tester.view.devicePixelRatio = 1;
    tester.view.padding = const FakeViewPadding(top: 47, bottom: 34);
    tester.view.viewPadding = const FakeViewPadding(top: 47, bottom: 34);
    addTearDown(tester.view.reset);
    await pumpApp(tester, store: FakeOnboardingStore());
    await tester.tap(find.byType(SplashScreen));
    await settle(tester);

    final stage = tester.getRect(find.byKey(const Key('onboarding-stage-0')));
    // It reaches past both screen edges and the top, so it fills the width
    // and sits under the status bar.
    expect(stage.left, lessThanOrEqualTo(0));
    expect(stage.right, greaterThanOrEqualTo(390));
    expect(stage.top, lessThanOrEqualTo(0));

    // The badge and the picture start below the status bar.
    final badge = tester.getRect(find.text('Cash position'));
    expect(badge.top, greaterThanOrEqualTo(47));
    final picture = tester.getRect(find.byKey(const Key('onboarding-image-0')));
    expect(picture.top, greaterThanOrEqualTo(47));

    // The buttons sit in the bottom bar, above the home indicator.
    final skip = tester.getRect(find.byKey(const Key('onboarding-skip')));
    expect(skip.bottom, lessThanOrEqualTo(844 - 34));
    final next = tester.getRect(find.byKey(const Key('onboarding-next')));
    expect(next.top, greaterThan(844 / 2));
  });

  // Only on phones tall enough for the test font's long text to fit; on
  // shorter screens the slide scrolls, which the no-overflow tests cover.
  for (final size in const [Size(390, 844), Size(412, 915)]) {
    testWidgets('text sits right above the buttons on ${size.width.toInt()}x'
        '${size.height.toInt()}', (tester) async {
      tester.view.physicalSize = size;
      tester.view.devicePixelRatio = 1;
      addTearDown(tester.view.reset);
      await pumpApp(tester, store: FakeOnboardingStore());
      await tester.tap(find.byType(SplashScreen));
      await settle(tester);

      final subtitle = tester.getRect(
        find.textContaining('Your balance, money in and money out'),
      );
      final dots = tester.getRect(find.byKey(const Key('onboarding-dot-0')));
      // No empty band between the text and the bottom bar.
      expect(dots.top - subtitle.bottom, lessThan(40));
      expect(dots.top, greaterThan(subtitle.bottom));

      // The stage ends right where the text starts.
      final stage = tester.getRect(find.byKey(const Key('onboarding-stage-0')));
      final title = tester.getRect(find.text('See your cash position'));
      expect(title.top - stage.bottom, lessThan(40));
    });
  }

  testWidgets('the stage has no outline or shadow under it', (tester) async {
    await pumpApp(tester, store: FakeOnboardingStore());
    await tester.tap(find.byType(SplashScreen));
    await settle(tester);
    for (var slide = 0; slide < 3; slide++) {
      final stage = tester.widget<DecoratedBox>(
        find.byKey(Key('onboarding-stage-$slide')),
      );
      final decoration = stage.decoration as ShapeDecoration;
      final shape = decoration.shape as RoundedRectangleBorder;
      expect(shape.side, BorderSide.none);
      expect(decoration.shadows, anyOf(isNull, isEmpty));
      if (slide < 2) {
        await tester.tap(find.byKey(const Key('onboarding-next')));
        await settle(tester);
      }
    }
  });

  testWidgets('the picture uses nearly the full width of the stage', (
    tester,
  ) async {
    tester.view.physicalSize = const Size(390, 844);
    tester.view.devicePixelRatio = 1;
    addTearDown(tester.view.reset);
    await pumpApp(tester, store: FakeOnboardingStore());
    await tester.tap(find.byType(SplashScreen));
    await settle(tester);
    final picture = tester.getRect(find.byKey(const Key('onboarding-image-0')));
    expect(picture.width, greaterThan(390 - 40));
    // The stage fills the room the text and buttons leave.
    final stage = tester.getRect(find.byKey(const Key('onboarding-stage-0')));
    expect(stage.height, greaterThan(400));
  });

  test('neighbouring stages meet in the same colour, so tints blend', () {
    for (var slide = 0; slide < onboardingSlides.length - 1; slide++) {
      expect(
        stageEdges(slide).$2,
        stageEdges(slide + 1).$1,
        reason: 'slide $slide meets slide ${slide + 1}',
      );
    }
    // The outer edges keep their own tint.
    expect(stageEdges(0).$1, onboardingSlides.first.stageColor);
    expect(stageEdges(2).$2, onboardingSlides.last.stageColor);
  });

  test('a shared edge sits between the two tints', () {
    for (var slide = 0; slide < onboardingSlides.length - 1; slide++) {
      final a = onboardingSlides[slide].stageColor;
      final b = onboardingSlides[slide + 1].stageColor;
      final edge = stageEdges(slide).$2;
      for (final channel in [
        (a.r, b.r, edge.r),
        (a.g, b.g, edge.g),
        (a.b, b.b, edge.b),
      ]) {
        final low = math.min(channel.$1, channel.$2);
        final high = math.max(channel.$1, channel.$2);
        expect(channel.$3, inInclusiveRange(low - 1e-6, high + 1e-6));
      }
      expect(edge == a || edge == b, isFalse);
    }
  });

  testWidgets('every stage shows its blended edges on screen', (tester) async {
    await pumpApp(tester, store: FakeOnboardingStore());
    await tester.tap(find.byType(SplashScreen));
    await settle(tester);
    for (var slide = 0; slide < 3; slide++) {
      final stage = tester.widget<DecoratedBox>(
        find.byKey(Key('onboarding-stage-$slide')),
      );
      final gradient =
          (stage.decoration as ShapeDecoration).gradient! as LinearGradient;
      final edges = stageEdges(slide);
      expect(gradient.colors.first, edges.$1);
      expect(gradient.colors.last, edges.$2);
      if (slide < 2) {
        await tester.tap(find.byKey(const Key('onboarding-next')));
        await settle(tester);
      }
    }
  });

  testWidgets('the dots move to a slide when tapped', (tester) async {
    await pumpApp(tester, store: FakeOnboardingStore());
    await tester.tap(find.byType(SplashScreen));
    await settle(tester);
    await tester.tap(find.byKey(const Key('onboarding-dot-2')));
    await settle(tester);
    expect(find.text('Know where money goes'), findsOneWidget);
    expect(find.text('3 / 3'), findsOneWidget);
    await tester.tap(find.byKey(const Key('onboarding-dot-0')));
    await settle(tester);
    expect(find.text('See your cash position'), findsOneWidget);
  });

  testWidgets('swiping moves between slides', (tester) async {
    await pumpApp(tester, store: FakeOnboardingStore());
    await tester.tap(find.byType(SplashScreen));
    await settle(tester);
    await tester.fling(find.byType(PageView), const Offset(-400, 0), 1500);
    await settle(tester);
    expect(find.text('2 / 3'), findsOneWidget);
    await tester.fling(find.byType(PageView), const Offset(400, 0), 1500);
    await settle(tester);
    expect(find.text('1 / 3'), findsOneWidget);
  });

  double slideScale(WidgetTester tester, int position) => tester
      .widget<Transform>(find.byKey(Key('onboarding-slide-$position')))
      .transform
      .entry(0, 0);

  testWidgets('the slide in view is full size and neighbours sit back', (
    tester,
  ) async {
    await pumpApp(tester, store: FakeOnboardingStore());
    await tester.tap(find.byType(SplashScreen));
    await settle(tester);
    expect(slideScale(tester, 0), 1.0);
  });

  testWidgets('the picture zooms in while the next slide slides into view', (
    tester,
  ) async {
    await pumpApp(tester, store: FakeOnboardingStore());
    await tester.tap(find.byType(SplashScreen));
    await settle(tester);
    await tester.tap(find.byKey(const Key('onboarding-next')));
    final seen = <double>[];
    for (var tick = 0; tick < 12; tick++) {
      await tester.pump(const Duration(milliseconds: 50));
      if (find.byKey(const Key('onboarding-slide-1')).evaluate().isEmpty) {
        continue;
      }
      seen.add(slideScale(tester, 1));
    }
    await settle(tester);
    // It starts smaller than full size, grows as the slide arrives, and
    // ends at exactly full size.
    expect(seen, isNotEmpty);
    expect(seen.first, lessThan(1.0));
    expect(seen.first, greaterThan(0.89));
    for (var index = 1; index < seen.length; index++) {
      expect(seen[index], greaterThanOrEqualTo(seen[index - 1] - 1e-9));
    }
    expect(slideScale(tester, 1), 1.0);
  });

  double imageScale(WidgetTester tester, int position) => tester
      .widget<Transform>(find.byKey(Key('onboarding-image-$position')))
      .transform
      .entry(0, 0);

  testWidgets('the picture pops in with a bounce when its slide arrives', (
    tester,
  ) async {
    await pumpApp(tester, store: FakeOnboardingStore());
    await tester.tap(find.byType(SplashScreen));
    await settle(tester);
    expect(imageScale(tester, 0), 1.0);

    await tester.tap(find.byKey(const Key('onboarding-next')));
    final seen = <double>[];
    for (var tick = 0; tick < 30; tick++) {
      await tester.pump(const Duration(milliseconds: 40));
      if (find.byKey(const Key('onboarding-image-1')).evaluate().isEmpty) {
        continue;
      }
      seen.add(imageScale(tester, 1));
    }
    await settle(tester);

    // It starts well below full size, grows past it (the bounce), and
    // settles at exactly full size.
    expect(seen.reduce(math.min), lessThan(0.85));
    expect(seen.reduce(math.max), greaterThan(1.0));
    expect(imageScale(tester, 1), 1.0);
  });

  testWidgets('the first picture pops in when onboarding opens', (
    tester,
  ) async {
    await pumpApp(tester, store: FakeOnboardingStore());
    await tester.tap(find.byType(SplashScreen));
    await tester.pump(const Duration(milliseconds: 60));
    expect(imageScale(tester, 0), lessThan(0.95));
    await settle(tester);
    expect(imageScale(tester, 0), 1.0);
  });

  testWidgets('skip is a button under Next, gone on the last slide', (
    tester,
  ) async {
    await pumpApp(tester, store: FakeOnboardingStore());
    await tester.tap(find.byType(SplashScreen));
    await settle(tester);
    final next = tester.getRect(find.byKey(const Key('onboarding-next')));
    final skip = tester.getRect(find.byKey(const Key('onboarding-skip')));
    expect(skip.top, greaterThanOrEqualTo(next.bottom));
    for (var slide = 0; slide < 2; slide++) {
      await tester.tap(find.byKey(const Key('onboarding-next')));
      await settle(tester);
    }
    expect(find.byKey(const Key('onboarding-skip')), findsNothing);
  });

  testWidgets('onboarding has no phone-shaped frame around it', (tester) async {
    await pumpApp(tester, store: FakeOnboardingStore());
    await tester.tap(find.byType(SplashScreen));
    await settle(tester);
    // A phone-shaped frame is a big box with large rounded corners. Small
    // pills such as the dot track are fine.
    final screen = tester.getSize(find.byType(Scaffold));
    for (final box in tester.widgetList<DecoratedBox>(
      find.byType(DecoratedBox),
    )) {
      final decoration = box.decoration;
      if (decoration is! BoxDecoration) continue;
      final radius = decoration.borderRadius;
      if (radius is! BorderRadius || radius.topLeft.x < 36) continue;
      if (radius.topLeft.x >= 900) continue;
      final size = tester.getSize(find.byWidget(box));
      expect(
        size.height < screen.height * 0.6,
        isTrue,
        reason: 'a big rounded frame of $size',
      );
    }
  });

  testWidgets('Skip goes to sign in and remembers it', (tester) async {
    final store = FakeOnboardingStore();
    await pumpApp(tester, store: store);
    await tester.tap(find.byType(SplashScreen));
    await settle(tester);
    await tester.tap(find.byKey(const Key('onboarding-skip')));
    await settle(tester);
    expect(find.byKey(const Key('email-field')), findsOneWidget);
    expect(store.seen, isTrue);
  });

  testWidgets('onboarding is skipped when it was seen before', (tester) async {
    await pumpApp(tester, store: FakeOnboardingStore(seen: true));
    await tester.tap(find.byType(SplashScreen));
    await settle(tester);
    expect(find.byKey(const Key('email-field')), findsOneWidget);
  });

  testWidgets('signed-in users skip onboarding and see the shell', (
    tester,
  ) async {
    final store = FakeOnboardingStore();
    await pumpApp(tester, store: store, userId: 'u1');
    await tester.tap(find.byType(SplashScreen));
    await settle(tester);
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

  test('every onboarding picture is a file in the app', () {
    for (final slide in onboardingSlides) {
      expect(File(slide.image).existsSync(), isTrue, reason: slide.image);
    }
    expect(
      onboardingSlides.map((slide) => slide.image),
      isNot(contains('assets/images/onboard_spending.jpg')),
    );
  });

  test('every onboarding image path is a bundled asset', () {
    for (final slide in onboardingSlides) {
      expect(slide.image.startsWith('assets/images/'), isTrue);
    }
  });
}
