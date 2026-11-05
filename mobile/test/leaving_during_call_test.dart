import 'dart:async';

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:solvix/core/api/api_client.dart';
import 'package:solvix/core/theme/theme.dart';
import 'package:solvix/core/theme/tokens.dart';
import 'package:solvix/features/alerts/alerts_screen.dart';
import 'package:solvix/features/auth/auth_providers.dart';
import 'package:solvix/features/business/business.dart';
import 'package:solvix/features/business/business_gate.dart';
import 'package:solvix/features/forecast/forecast_screen.dart';
import 'package:solvix/features/home/home_screen.dart';
import 'package:solvix/features/settings/settings_screen.dart';

import 'fake_api_client.dart';
import 'fake_auth_repository.dart';

// Leaving a screen (for example by switching tabs) while a save is in
// flight must not throw when the answer arrives.

const Business shop = Business(
  id: 'b1',
  name: 'Corner shop',
  currency: 'NGN',
  operatingReserveKobo: 100000,
  isDemo: false,
);

Json shopJson() => <String, Object?>{
  'id': 'b1',
  'name': 'Corner shop',
  'currency': 'NGN',
  'operating_reserve_kobo': 100000,
};

Json demoJson() => <String, Object?>{
  'id': 'd1',
  'name': 'Demo shop',
  'currency': 'NGN',
  'operating_reserve_kobo': 0,
  'is_demo': true,
};

/// Pumps [screen], taps [action], removes the screen, then lets the held
/// call finish. Any error thrown after the screen is gone fails the test.
Future<void> leaveDuringCall(
  WidgetTester tester, {
  required Future<Object?> Function(RecordedCall call, Completer<void> gate)
  handler,
  required Widget screen,
  required String action,
  String? enterTextInto,
}) async {
  // A tall window, so the header card and the action are both built.
  tester.view.physicalSize = const Size(400, 2400);
  tester.view.devicePixelRatio = 1;
  addTearDown(tester.view.reset);
  final gate = Completer<void>();
  final api = FakeApiClient((call) => handler(call, gate));
  final show = ValueNotifier<bool>(true);
  await tester.pumpWidget(
    ProviderScope(
      overrides: [
        authRepositoryProvider.overrideWithValue(
          FakeAuthRepository(userId: 'u1'),
        ),
        baseApiClientProvider.overrideWithValue(api),
      ],
      child: MaterialApp(
        theme: buildTheme(AppTokens.light),
        home: Scaffold(
          body: ValueListenableBuilder<bool>(
            valueListenable: show,
            builder: (context, visible, _) =>
                visible ? screen : const SizedBox(),
          ),
        ),
      ),
    ),
  );
  for (var i = 0; i < 4; i++) {
    await tester.pump();
  }
  if (enterTextInto != null) {
    await tester.enterText(find.byKey(Key(enterTextInto)), '500');
  }
  await tester.tap(find.text(action));
  await tester.pump();

  show.value = false;
  await tester.pump();
  gate.complete();
  for (var i = 0; i < 4; i++) {
    await tester.pump();
  }
  expect(tester.takeException(), isNull);
}

void main() {
  testWidgets('forecast: leaving while Create forecast runs', (tester) async {
    await leaveDuringCall(
      tester,
      action: 'Create forecast',
      screen: const ForecastScreen(business: shop),
      handler: (call, gate) async {
        if (call.method == 'POST') {
          await gate.future;
          return <String, Object?>{};
        }
        return <String, Object?>{
          'state': 'no_forecast',
          'stale_days': 0,
          'reserve_kobo': 0,
          'first_breach_day': null,
          'actual': <Object?>[],
          'forecast': <Object?>[],
        };
      },
    );
  });

  testWidgets('alerts: leaving while Acknowledge runs', (tester) async {
    await leaveDuringCall(
      tester,
      action: 'Acknowledge',
      screen: const AlertsScreen(business: shop),
      handler: (call, gate) async {
        if (call.method == 'POST') {
          await gate.future;
          return <String, Object?>{};
        }
        return <String, Object?>{
          'alerts': <Object?>[
            <String, Object?>{
              'id': 'a1',
              'status': 'open',
              'severity': 'critical',
              'summary': 'Low cash soon.',
            },
          ],
        };
      },
    );
  });

  testWidgets('settings: leaving while Save reserve runs', (tester) async {
    await leaveDuringCall(
      tester,
      action: 'Save reserve',
      enterTextInto: 'reserve-field',
      screen: const SettingsScreen(business: shop),
      handler: (call, gate) async {
        if (call.method == 'PATCH') {
          await gate.future;
          return shopJson();
        }
        return <Object?>[shopJson()];
      },
    );
  });

  testWidgets('home: leaving while the demo business is created', (
    tester,
  ) async {
    await leaveDuringCall(
      tester,
      action: 'Try the demo business',
      screen: const HomeScreen(business: shop, onOpenAlerts: _noop),
      handler: (call, gate) async {
        if (call.method == 'POST') {
          await gate.future;
          return demoJson();
        }
        if (call.path == '/businesses') return <Object?>[];
        if (call.path.endsWith('/alerts')) {
          return <String, Object?>{'alerts': <Object?>[]};
        }
        if (call.path.endsWith('/cash-position')) {
          return <String, Object?>{'state': 'empty', 'points': <Object?>[]};
        }
        if (call.path.endsWith('/cash-flow')) {
          return <String, Object?>{'state': 'empty', 'periods': <Object?>[]};
        }
        return <String, Object?>{'state': 'empty', 'items': <Object?>[]};
      },
    );
  });

  testWidgets('no business: leaving while the demo business is created', (
    tester,
  ) async {
    await leaveDuringCall(
      tester,
      action: 'Try the demo business',
      screen: BusinessGate(builder: (context, business) => const SizedBox()),
      handler: (call, gate) async {
        if (call.method == 'POST') {
          await gate.future;
          return demoJson();
        }
        return <Object?>[];
      },
    );
  });
}

void _noop() {}
