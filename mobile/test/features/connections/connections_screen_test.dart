import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:solvix/core/api/api_client.dart';
import 'package:solvix/core/theme/theme.dart';
import 'package:solvix/core/theme/tokens.dart';
import 'package:solvix/features/auth/auth_providers.dart';
import 'package:solvix/features/business/business.dart';
import 'package:solvix/features/connections/connections_screen.dart';
import 'package:solvix/shared/hard_widgets.dart';

import '../../fake_api_client.dart';
import '../../fake_auth_repository.dart';

const Business shop = Business(
  id: 'b1',
  name: 'Corner shop',
  currency: 'NGN',
  operatingReserveKobo: 0,
  isDemo: false,
);

Json connection(
  String id, {
  String provider = 'mono',
  String ref = 'acct-12345678',
}) => <String, Object?>{
  'id': id,
  'account_id': 'a1',
  'provider': provider,
  'external_ref': ref,
  'status': 'active',
  'created_at': '2026-11-01T10:00:00Z',
};

Future<void> pump(WidgetTester tester, FakeApiClient api) async {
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
        home: const Scaffold(body: ConnectionsScreen(business: shop)),
      ),
    ),
  );
  await tester.pump();
  await tester.pump();
}

void main() {
  testWidgets('lists each connection with a masked reference and status', (
    tester,
  ) async {
    final api = FakeApiClient(
      (call) async => [
        connection('c1'),
        connection('c2', provider: 'fake', ref: 'demo-ref-0001'),
      ],
    );
    await pump(tester, api);

    expect(api.calls.single.path, '/businesses/b1/connections');
    expect(find.text('Mono'), findsOneWidget);
    expect(find.text('Test provider (mock)'), findsOneWidget);
    expect(find.text('Reference ending 5678'), findsOneWidget);
    expect(find.text('acct-12345678'), findsNothing);
    expect(find.text('Connected'), findsNWidgets(2));
    expect(find.text('Sync now'), findsNWidgets(2));
  });

  testWidgets('Sync now posts to that connection and says it started', (
    tester,
  ) async {
    final api = FakeApiClient((call) async {
      if (call.method == 'POST') return <String, Object?>{'job_id': 'j1'};
      return [connection('c1')];
    });
    await pump(tester, api);

    await tester.tap(find.text('Sync now'));
    await tester.pump();
    await tester.pump();

    expect(api.calls.last.method, 'POST');
    expect(api.calls.last.path, '/businesses/b1/connections/c1/sync');
    expect(
      find.text('Sync started. New transactions appear shortly.'),
      findsOneWidget,
    );
  });

  testWidgets('a viewer is told they cannot sync and the button turns off', (
    tester,
  ) async {
    final api = FakeApiClient((call) async {
      if (call.method == 'POST') {
        throw const ApiException(
          status: 403,
          code: 'forbidden',
          message: 'You do not have permission to do this.',
        );
      }
      return [connection('c1')];
    });
    await pump(tester, api);

    await tester.tap(find.text('Sync now'));
    await tester.pump();
    await tester.pump();

    expect(
      find.text('You do not have permission to start a sync.'),
      findsOneWidget,
    );
    final button = tester.widget<HardButton>(
      find.widgetWithText(HardButton, 'Sync now'),
    );
    expect(button.onPressed, isNull);
  });

  testWidgets('no connections shows an empty state', (tester) async {
    await pump(tester, FakeApiClient((call) async => <Object?>[]));

    expect(find.text('No connections yet'), findsOneWidget);
  });

  testWidgets('a failed load shows Retry that loads again', (tester) async {
    var fail = true;
    final api = FakeApiClient((call) async {
      if (fail) throw const NetworkException();
      return [connection('c1')];
    });
    await pump(tester, api);
    expect(find.text('Retry'), findsOneWidget);

    fail = false;
    await tester.tap(find.text('Retry'));
    await tester.pump();
    await tester.pump();

    expect(find.text('Mono'), findsOneWidget);
  });
}
