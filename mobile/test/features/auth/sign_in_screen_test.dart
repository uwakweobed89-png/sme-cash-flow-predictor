import 'dart:async';

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:solvix/app.dart';
import 'package:solvix/core/theme/tokens.dart';
import 'package:solvix/core/api/api_client.dart';
import 'package:solvix/features/auth/auth_providers.dart';
import 'package:solvix/features/auth/auth_repository.dart';
import 'package:solvix/shared/hard_widgets.dart';

import '../../fake_api_client.dart';
import '../../fake_auth_repository.dart';

Future<void> pumpApp(
  WidgetTester tester,
  FakeAuthRepository auth,
  FakeApiClient api,
) async {
  await tester.pumpWidget(
    ProviderScope(
      overrides: [
        authRepositoryProvider.overrideWithValue(auth),
        baseApiClientProvider.overrideWithValue(api),
      ],
      child: const SolvixApp(showIntro: false),
    ),
  );
  await tester.pump();
}

FakeApiClient okApi() =>
    FakeApiClient((_) async => <String, Object?>{'user_id': 'user-1'});

Future<void> fill(WidgetTester tester, String email, String password) async {
  await tester.enterText(find.byKey(const Key('email-field')), email);
  await tester.enterText(find.byKey(const Key('password-field')), password);
}

void main() {
  testWidgets('empty fields show field errors and do not call sign in', (
    tester,
  ) async {
    final auth = FakeAuthRepository();
    await pumpApp(tester, auth, okApi());
    await tester.tap(find.text('Sign in'));
    await tester.pump();
    expect(find.text('Enter your email.'), findsOneWidget);
    expect(find.text('Enter your password.'), findsOneWidget);
    expect(auth.currentUserId, isNull);
  });

  testWidgets('wrong password shows the fixed message only', (tester) async {
    final auth = FakeAuthRepository()
      ..signInError = const InvalidCredentialsException();
    await pumpApp(tester, auth, okApi());
    await fill(tester, 'a@b.co', 'bad');
    await tester.tap(find.text('Sign in'));
    await tester.pump();
    await tester.pump();
    expect(find.text('Email or password is wrong. Try again.'), findsOneWidget);
  });

  testWidgets('the button is disabled while signing in', (tester) async {
    final gate = Completer<void>();
    final auth = FakeAuthRepository()..signInGate = gate;
    await pumpApp(tester, auth, okApi());
    await fill(tester, 'a@b.co', 'pw');
    await tester.tap(find.text('Sign in'));
    await tester.pump();
    final button = tester.widget<HardButton>(
      find.byKey(const Key('sign-in-button')),
    );
    expect(button.onPressed, isNull);
    gate.complete();
    await tester.pumpAndSettle();
  });

  testWidgets('a 401 from /me after sign in returns to sign in with a notice', (
    tester,
  ) async {
    final auth = FakeAuthRepository(userId: 'user-1');
    final api = FakeApiClient(
      (_) async => throw const ApiException(
        status: 401,
        code: 'unauthorized',
        message: 'Sign in required.',
      ),
    );
    await pumpApp(tester, auth, api);
    await tester.pumpAndSettle();
    expect(find.text('Your session ended. Sign in again.'), findsOneWidget);
    expect(find.byKey(const Key('email-field')), findsOneWidget);
  });

  testWidgets('shows a disabled biometric placeholder', (tester) async {
    await pumpApp(tester, FakeAuthRepository(), okApi());
    final button = tester.widget<HardButton>(
      find.byKey(const Key('biometric-button')),
    );
    expect(button.onPressed, isNull);
    expect(find.textContaining('coming soon'), findsOneWidget);
  });

  testWidgets('signed in shows the five tabs', (tester) async {
    await pumpApp(tester, FakeAuthRepository(userId: 'user-1'), okApi());
    await tester.pumpAndSettle();
    for (final label in [
      'Home',
      'Forecast',
      'Alerts',
      'Transactions',
      'Settings',
    ]) {
      expect(find.text(label), findsWidgets);
    }
  });

  testWidgets('the login has no phone-shaped frame around it', (tester) async {
    await pumpApp(tester, FakeAuthRepository(), okApi());
    final screen = tester.getSize(find.byType(Scaffold));
    for (final box in tester.widgetList<DecoratedBox>(
      find.byType(DecoratedBox),
    )) {
      final decoration = box.decoration;
      // A big box with a visible outline and large corners is the old frame.
      if (decoration is! BoxDecoration) continue;
      final radius = decoration.borderRadius;
      if (radius is! BorderRadius || radius.topLeft.x < 36) continue;
      if (radius.topLeft.x >= 900) continue;
      final size = tester.getSize(find.byWidget(box));
      expect(
        size.height < screen.height * 0.4,
        isTrue,
        reason: 'a big rounded frame of $size',
      );
    }
  });

  testWidgets('the header runs edge to edge under the status bar, no outline', (
    tester,
  ) async {
    tester.view.physicalSize = const Size(390, 844);
    tester.view.devicePixelRatio = 1;
    tester.view.padding = const FakeViewPadding(top: 47, bottom: 34);
    tester.view.viewPadding = const FakeViewPadding(top: 47, bottom: 34);
    addTearDown(tester.view.reset);
    await pumpApp(tester, FakeAuthRepository(), okApi());

    final header = tester.getRect(find.byKey(const Key('sign-in-header')));
    expect(header.left, lessThanOrEqualTo(0));
    expect(header.right, greaterThanOrEqualTo(390));
    expect(header.top, lessThanOrEqualTo(0));

    final box = tester.widget<DecoratedBox>(
      find.byKey(const Key('sign-in-header')),
    );
    final decoration = box.decoration as ShapeDecoration;
    expect(decoration.color, AppTokens.light.butter);
    expect((decoration.shape as RoundedRectangleBorder).side, BorderSide.none);
    expect(decoration.shadows, anyOf(isNull, isEmpty));

    // The Solvix name and the greeting sit below the status bar.
    expect(tester.getRect(find.text('Solvix')).top, greaterThanOrEqualTo(47));
    expect(tester.getRect(find.textContaining('Welcome')).top, greaterThan(47));
  });

  testWidgets('the word back in the greeting sits on the yellow marker', (
    tester,
  ) async {
    await pumpApp(tester, FakeAuthRepository(), okApi());
    final greeting = tester.widget<Text>(find.textContaining('Welcome'));
    final spans = (greeting.textSpan! as TextSpan).children!.cast<TextSpan>();
    final marked = spans.where(
      (span) => span.style?.backgroundColor == AppTokens.light.yellow,
    );
    expect(marked.single.text, 'back');
  });

  for (final size in const [Size(360, 640), Size(375, 667), Size(768, 1024)]) {
    for (final keyboard in [0.0, 300.0]) {
      testWidgets(
        'login fits ${size.width.toInt()}x${size.height.toInt()} with '
        '${keyboard == 0 ? 'no keyboard' : 'the keyboard open'}',
        (tester) async {
          tester.view.physicalSize = size;
          tester.view.devicePixelRatio = 1;
          tester.view.viewInsets = FakeViewPadding(bottom: keyboard);
          addTearDown(tester.view.reset);
          await pumpApp(tester, FakeAuthRepository(), okApi());
          expect(tester.takeException(), isNull);
          // Every control can be reached by scrolling.
          for (final key in [
            'email-field',
            'password-field',
            'sign-in-button',
          ]) {
            await tester.ensureVisible(find.byKey(Key(key)));
            await tester.pump();
            expect(tester.takeException(), isNull);
            expect(find.byKey(Key(key)), findsOneWidget);
          }
        },
      );
    }
  }
}
