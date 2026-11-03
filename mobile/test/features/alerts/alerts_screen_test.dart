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
import 'package:solvix/shared/hard_widgets.dart';

import '../../fake_api_client.dart';
import '../../fake_auth_repository.dart';

const Business shop = Business(
  id: 'b1',
  name: 'Corner shop',
  currency: 'NGN',
  operatingReserveKobo: 100000,
  isDemo: false,
);

Json alertJson(
  String id,
  String status, {
  String severity = 'critical',
  String summary = 'Your balance could fall below your reserve on 3 Nov 2026.',
}) => <String, Object?>{
  'id': id,
  'business_id': 'b1',
  'kind': 'low_balance',
  'severity': severity,
  'status': status,
  'summary': summary,
};

class Backend {
  Backend({List<Json>? alerts}) : alerts = alerts ?? <Json>[];

  List<Json> alerts;
  Object? ackError;
  Completer<void>? ackGate;
  int ackCalls = 0;

  late final FakeApiClient api = FakeApiClient((call) async {
    if (call.method == 'GET' && call.path == '/businesses/b1/alerts') {
      return <String, Object?>{'alerts': alerts};
    }
    if (call.method == 'POST' && call.path == '/businesses/b1/alerts/a1/ack') {
      ackCalls++;
      final gate = ackGate;
      if (gate != null) await gate.future;
      final error = ackError;
      if (error != null) throw error;
      alerts = [alertJson('a1', 'acknowledged')];
      return alerts.single;
    }
    throw StateError('unexpected ${call.method} ${call.path}');
  });
}

Future<void> pumpAlerts(WidgetTester tester, Backend backend) async {
  await tester.pumpWidget(
    ProviderScope(
      key: UniqueKey(),
      overrides: [
        authRepositoryProvider.overrideWithValue(
          FakeAuthRepository(userId: 'u1'),
        ),
        baseApiClientProvider.overrideWithValue(backend.api),
      ],
      child: MaterialApp(
        theme: buildTheme(AppTokens.light),
        home: const Scaffold(body: AlertsScreen(business: shop)),
      ),
    ),
  );
  await tester.pump();
  await tester.pump();
}

Future<void> settle(WidgetTester tester) async {
  await tester.pump();
  await tester.pump();
  await tester.pump();
}

ApiException conflict(String code) =>
    ApiException(status: 409, code: code, message: 'server text');

void main() {
  testWidgets('lists an open alert with its summary and an action', (
    tester,
  ) async {
    final backend = Backend(
      alerts: [alertJson('a1', 'open'), alertJson('a2', 'acknowledged')],
    );
    await pumpAlerts(tester, backend);

    expect(backend.api.calls.first.path, '/businesses/b1/alerts');
    expect(find.text('Critical'), findsNWidgets(2));
    expect(find.text('Acknowledge'), findsOneWidget);
    expect(find.text('Acknowledged'), findsOneWidget);
  });

  testWidgets('acknowledging sends the severity the user saw, then reloads', (
    tester,
  ) async {
    final backend = Backend(alerts: [alertJson('a1', 'open')]);
    await pumpAlerts(tester, backend);

    await tester.tap(find.text('Acknowledge'));
    await settle(tester);

    final post = backend.api.calls.singleWhere((c) => c.method == 'POST');
    expect(post.body, <String, Object?>{'expected_severity': 'critical'});
    expect(backend.api.calls.last.method, 'GET');
    expect(find.text('Acknowledge'), findsNothing);
    expect(find.text('Acknowledged'), findsOneWidget);
  });

  testWidgets('a second tap while the call runs sends nothing more', (
    tester,
  ) async {
    final backend = Backend(alerts: [alertJson('a1', 'open')])
      ..ackGate = Completer<void>();
    await pumpAlerts(tester, backend);

    await tester.tap(find.text('Acknowledge'));
    await tester.pump();
    final button = tester.widget<HardButton>(find.byType(HardButton));
    expect(button.onPressed, isNull);
    backend.ackGate!.complete();
    await settle(tester);

    expect(backend.ackCalls, 1);
  });

  testWidgets('a changed severity asks the user to look again', (tester) async {
    final backend = Backend(
      alerts: [alertJson('a1', 'open', severity: 'warning')],
    )..ackError = conflict('severity_changed');
    await pumpAlerts(tester, backend);

    backend.alerts = [alertJson('a1', 'open')];
    await tester.tap(find.text('Acknowledge'));
    await settle(tester);

    expect(
      find.text('This alert changed. Review it and acknowledge again.'),
      findsOneWidget,
    );
    expect(find.text('Critical'), findsOneWidget);
    expect(find.textContaining('server text'), findsNothing);
  });

  testWidgets('an alert that already resolved says so', (tester) async {
    final backend = Backend(alerts: [alertJson('a1', 'open')])
      ..ackError = conflict('conflict');
    await pumpAlerts(tester, backend);
    await tester.tap(find.text('Acknowledge'));
    await settle(tester);

    expect(find.text('This alert has already resolved.'), findsOneWidget);
  });

  testWidgets('403 disables the action and says why', (tester) async {
    final backend = Backend(alerts: [alertJson('a1', 'open')])
      ..ackError = const ApiException(
        status: 403,
        code: 'forbidden',
        message: 'no',
      );
    await pumpAlerts(tester, backend);
    await tester.tap(find.text('Acknowledge'));
    await settle(tester);

    expect(
      find.text('Your role can view alerts but not acknowledge them.'),
      findsOneWidget,
    );
    expect(
      tester.widget<HardButton>(find.byType(HardButton)).onPressed,
      isNull,
    );
  });

  testWidgets('429 says when to try again', (tester) async {
    final backend = Backend(alerts: [alertJson('a1', 'open')])
      ..ackError = const ApiException(
        status: 429,
        code: 'rate_limited',
        message: 'slow',
        retryAfter: Duration(seconds: 5),
      );
    await pumpAlerts(tester, backend);
    await tester.tap(find.text('Acknowledge'));
    await settle(tester);

    expect(find.text('Try again in 5 seconds.'), findsOneWidget);
  });

  testWidgets('no alerts shows a calm empty state', (tester) async {
    await pumpAlerts(tester, Backend());

    expect(find.text('All clear'), findsOneWidget);
    expect(find.text('Acknowledge'), findsNothing);
  });

  testWidgets('an error shows Retry', (tester) async {
    final api = FakeApiClient((call) async {
      throw const ApiException(status: 500, code: 'internal', message: 'boom');
    });
    final backend = Backend();
    await tester.pumpWidget(
      ProviderScope(
        key: UniqueKey(),
        overrides: [
          authRepositoryProvider.overrideWithValue(
            FakeAuthRepository(userId: 'u1'),
          ),
          baseApiClientProvider.overrideWithValue(api),
        ],
        child: MaterialApp(
          theme: buildTheme(AppTokens.light),
          home: const Scaffold(body: AlertsScreen(business: shop)),
        ),
      ),
    );
    await tester.pump();
    await tester.pump();

    expect(find.text('Retry'), findsOneWidget);
    expect(find.text('boom'), findsNothing);
    expect(backend.ackCalls, 0);
  });
}
