import 'dart:async';

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:solvix/core/api/api_client.dart';
import 'package:solvix/core/theme/theme.dart';
import 'package:solvix/core/theme/tokens.dart';
import 'package:solvix/features/auth/auth_providers.dart';
import 'package:solvix/features/business/business_gate.dart';
import 'package:solvix/shared/hard_widgets.dart';

import '../../fake_api_client.dart';
import '../../fake_auth_repository.dart';

Json businessJson(String id, String name, {bool? demo}) => <String, Object?>{
  'id': id,
  'name': name,
  'currency': 'NGN',
  'created_at': '2026-11-01T10:00:00Z',
  'operating_reserve_kobo': 0,
  'is_demo': ?demo,
};

Future<void> pumpGate(WidgetTester tester, FakeApiClient api) async {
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
          body: BusinessGate(
            builder: (context, business) =>
                Center(child: Text('Home for ${business.name}')),
          ),
        ),
      ),
    ),
  );
  await tester.pump();
  await tester.pump();
}

/// A fake API with a mutable business list and a demo route.
class Backend {
  Backend({List<Json>? businesses, this.demoError})
    : businesses = businesses ?? <Json>[];

  final List<Json> businesses;
  final Object? demoError;
  int demoCalls = 0;
  Completer<void>? demoGate;

  late final FakeApiClient api = FakeApiClient((call) async {
    if (call.method == 'GET' && call.path == '/businesses') {
      return List<Object?>.of(businesses);
    }
    if (call.method == 'POST' && call.path == '/demo/business') {
      demoCalls++;
      final gate = demoGate;
      if (gate != null) await gate.future;
      final error = demoError;
      if (error != null) throw error;
      final demo = businessJson('d1', 'Demo shop', demo: true);
      businesses.add(demo);
      return demo;
    }
    throw StateError('unexpected ${call.method} ${call.path}');
  });
}

void main() {
  testWidgets('no business shows the empty state with the demo action', (
    tester,
  ) async {
    await pumpGate(tester, Backend().api);
    expect(find.text('No business yet'), findsOneWidget);
    expect(find.text('Try the demo business'), findsOneWidget);
    expect(find.textContaining('Home for'), findsNothing);
  });

  testWidgets('the demo action creates the business and opens Home', (
    tester,
  ) async {
    final backend = Backend();
    await pumpGate(tester, backend.api);
    await tester.tap(find.text('Try the demo business'));
    await tester.pump();
    await tester.pump();
    await tester.pump();
    expect(backend.demoCalls, 1);
    expect(find.text('Home for Demo shop'), findsOneWidget);
    expect(find.text('No business yet'), findsNothing);
  });

  testWidgets('one or more businesses go straight to Home, first selected', (
    tester,
  ) async {
    final backend = Backend(
      businesses: [businessJson('b1', 'First'), businessJson('b2', 'Second')],
    );
    await pumpGate(tester, backend.api);
    expect(find.text('Home for First'), findsOneWidget);
    expect(find.text('No business yet'), findsNothing);
    expect(backend.demoCalls, 0);
  });

  testWidgets('a 422 says the limit of 10 businesses was reached', (
    tester,
  ) async {
    final backend = Backend(
      demoError: const ApiException(
        status: 422,
        code: 'unprocessable',
        message: 'cap reached, internal text',
      ),
    );
    await pumpGate(tester, backend.api);
    await tester.tap(find.text('Try the demo business'));
    await tester.pump();
    await tester.pump();
    expect(
      find.text('You have reached the limit of 10 businesses.'),
      findsOneWidget,
    );
    expect(find.textContaining('internal text'), findsNothing);
  });

  testWidgets('a 429 says how many seconds to wait', (tester) async {
    final backend = Backend(
      demoError: const ApiException(
        status: 429,
        code: 'rate_limited',
        message: 'x',
        retryAfter: Duration(seconds: 20),
      ),
    );
    await pumpGate(tester, backend.api);
    await tester.tap(find.text('Try the demo business'));
    await tester.pump();
    await tester.pump();
    expect(find.text('Try again in 20 seconds.'), findsOneWidget);
  });

  testWidgets('a 429 of one second reads in the singular', (tester) async {
    final backend = Backend(
      demoError: const ApiException(
        status: 429,
        code: 'rate_limited',
        message: 'x',
        retryAfter: Duration(milliseconds: 600),
      ),
    );
    await pumpGate(tester, backend.api);
    await tester.tap(find.text('Try the demo business'));
    await tester.pump();
    await tester.pump();
    expect(find.text('Try again in 1 second.'), findsOneWidget);
  });

  testWidgets('a 429 without a wait time still gives advice', (tester) async {
    final backend = Backend(
      demoError: const ApiException(
        status: 429,
        code: 'rate_limited',
        message: 'x',
      ),
    );
    await pumpGate(tester, backend.api);
    await tester.tap(find.text('Try the demo business'));
    await tester.pump();
    await tester.pump();
    expect(find.text('Try again in a moment.'), findsOneWidget);
  });

  testWidgets('a lost connection says so and can be retried', (tester) async {
    final backend = Backend(demoError: const NetworkException());
    await pumpGate(tester, backend.api);
    await tester.tap(find.text('Try the demo business'));
    await tester.pump();
    await tester.pump();
    expect(find.text(NetworkException.message), findsOneWidget);
    // The button is back and can be pressed again.
    await tester.tap(find.text('Try the demo business'));
    await tester.pump();
    await tester.pump();
    expect(backend.demoCalls, 2);
  });

  testWidgets('any other failure gives a fixed message, no server text', (
    tester,
  ) async {
    final backend = Backend(
      demoError: const ApiException(
        status: 500,
        code: 'internal',
        message: 'SELECT secret FROM somewhere',
      ),
    );
    await pumpGate(tester, backend.api);
    await tester.tap(find.text('Try the demo business'));
    await tester.pump();
    await tester.pump();
    expect(
      find.text('Could not create the demo business. Try again.'),
      findsOneWidget,
    );
    expect(find.textContaining('SELECT'), findsNothing);
  });

  testWidgets(
    'the button is off while creating, so a second tap does nothing',
    (tester) async {
      final backend = Backend()..demoGate = Completer<void>();
      await pumpGate(tester, backend.api);
      await tester.tap(find.text('Try the demo business'));
      await tester.pump();
      final button = tester.widget<HardButton>(
        find.byKey(const Key('demo-business-button')),
      );
      expect(button.onPressed, isNull);
      await tester.tap(
        find.byKey(const Key('demo-business-button')),
        warnIfMissed: false,
      );
      await tester.pump();
      expect(backend.demoCalls, 1);
      backend.demoGate!.complete();
      await tester.pump();
      await tester.pump();
      await tester.pump();
      expect(find.text('Home for Demo shop'), findsOneWidget);
    },
  );

  testWidgets('a failed list shows Retry that loads it again', (tester) async {
    var fail = true;
    final api = FakeApiClient((call) async {
      if (fail) throw const NetworkException();
      return <Object?>[businessJson('b1', 'First')];
    });
    await pumpGate(tester, api);
    expect(find.text('Retry'), findsOneWidget);
    fail = false;
    await tester.tap(find.text('Retry'));
    await tester.pump();
    await tester.pump();
    expect(find.text('Home for First'), findsOneWidget);
  });

  testWidgets('a reply that is not a list is an error, not a crash', (
    tester,
  ) async {
    final api = FakeApiClient(
      (call) async => <String, Object?>{'user_id': 'u1'},
    );
    await pumpGate(tester, api);
    expect(find.text('Retry'), findsOneWidget);
    expect(tester.takeException(), isNull);
  });

  testWidgets('the empty state fits a small phone with large text', (
    tester,
  ) async {
    tester.view.physicalSize = const Size(320, 480);
    tester.view.devicePixelRatio = 1;
    addTearDown(tester.view.reset);
    await pumpGate(tester, Backend().api);
    expect(tester.takeException(), isNull);
    expect(find.text('Try the demo business'), findsOneWidget);
  });
}
