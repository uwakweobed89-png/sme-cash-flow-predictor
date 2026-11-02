import 'dart:async';

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:solvix/app.dart';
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
}
