import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:solvix/core/api/api_client.dart';
import 'package:solvix/core/theme/theme.dart';
import 'package:solvix/core/theme/tokens.dart';
import 'package:solvix/features/alerts/alerts_screen.dart';
import 'package:solvix/features/auth/auth_providers.dart';
import 'package:solvix/features/business/business.dart';

import '../../fake_api_client.dart';
import '../../fake_auth_repository.dart';

const Business shop = Business(
  id: 'b1',
  name: 'Corner shop',
  currency: 'NGN',
  operatingReserveKobo: 100000,
  isDemo: false,
);

Json rich(
  String id,
  String status, {
  String severity = 'warning',
  String? breach = '2026-10-27',
  int? reserve = 100000,
  int? lower = 40000,
  int? median = 90000,
  String? run = 'run-1234-abcd',
  String summary = 'Your balance could fall below your reserve on 27 Oct 2026.',
}) => <String, Object?>{
  'id': id,
  'business_id': 'b1',
  'kind': 'low_balance',
  'severity': severity,
  'status': status,
  'summary': summary,
  'first_breach_day': ?breach,
  'reserve_kobo': ?reserve,
  'lower_kobo': ?lower,
  'median_kobo': ?median,
  'forecast_run_id': ?run,
};

class Backend {
  Backend(this.alerts);

  List<Json> alerts;
  int acks = 0;

  late final FakeApiClient api = FakeApiClient((call) async {
    if (call.method == 'GET' && call.path == '/businesses/b1/alerts') {
      return <String, Object?>{'alerts': alerts};
    }
    if (call.method == 'POST' && call.path == '/businesses/b1/alerts/a1/ack') {
      acks++;
      alerts = [rich('a1', 'acknowledged')];
      return alerts.single;
    }
    throw StateError('unexpected ${call.method} ${call.path}');
  });
}

Future<void> pumpAlerts(WidgetTester tester, Backend backend) async {
  tester.view.physicalSize = const Size(400, 2400);
  tester.view.devicePixelRatio = 1;
  addTearDown(tester.view.reset);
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
  for (var i = 0; i < 4; i++) {
    await tester.pump();
  }
}

Future<void> settle(WidgetTester tester) async {
  for (var i = 0; i < 6; i++) {
    await tester.pump(const Duration(milliseconds: 100));
  }
}

void main() {
  testWidgets('the sentinel card shows the floor and a rule with no promise', (
    tester,
  ) async {
    await pumpAlerts(tester, Backend([]));

    expect(find.text('Operating reserve sentinel'), findsOneWidget);
    expect(find.text('Floor set at ₦1,000.00'), findsOneWidget);
    expect(
      find.textContaining('falls below your operating reserve'),
      findsOneWidget,
    );
    expect(find.textContaining('never wait'), findsNothing);
  });

  testWidgets('All alerts and Active show real counts and filter the list', (
    tester,
  ) async {
    await pumpAlerts(
      tester,
      Backend([rich('a1', 'open'), rich('a2', 'acknowledged')]),
    );

    expect(find.text('All alerts (2)'), findsOneWidget);
    expect(find.text('Active (1)'), findsOneWidget);
    expect(find.byKey(const Key('alert-row-a2')), findsOneWidget);

    await tester.tap(find.text('Active (1)'));
    await tester.pump();
    expect(find.byKey(const Key('alert-row-a1')), findsOneWidget);
    expect(find.byKey(const Key('alert-row-a2')), findsNothing);

    await tester.tap(find.text('All alerts (2)'));
    await tester.pump();
    expect(find.byKey(const Key('alert-row-a2')), findsOneWidget);
  });

  testWidgets('Active with nothing active says so', (tester) async {
    await pumpAlerts(tester, Backend([rich('a2', 'acknowledged')]));

    await tester.tap(find.text('Active (0)'));
    await tester.pump();

    expect(find.text('No active alerts.'), findsOneWidget);
  });

  testWidgets('a row shows title, severity, first day and the shortfall', (
    tester,
  ) async {
    await pumpAlerts(tester, Backend([rich('a1', 'open')]));

    expect(find.text('Balance below reserve'), findsOneWidget);
    expect(find.text('Warning'), findsOneWidget);
    expect(find.text('First day: 27 Oct 2026'), findsOneWidget);
    expect(find.text('Band low is ₦600.00 under your reserve'), findsOneWidget);
  });

  testWidgets('a row with missing figures still shows, without them', (
    tester,
  ) async {
    await pumpAlerts(
      tester,
      Backend([rich('a1', 'open', breach: null, reserve: null, lower: null)]),
    );

    expect(find.text('Balance below reserve'), findsOneWidget);
    expect(find.textContaining('First day'), findsNothing);
    expect(find.textContaining('under your reserve'), findsNothing);
  });

  testWidgets(
    'no shortfall is shown when the band low is not under the reserve',
    (tester) async {
      await pumpAlerts(
        tester,
        Backend([rich('a1', 'open', reserve: 100000, lower: 100000)]),
      );

      expect(find.textContaining('under your reserve'), findsNothing);
      await tester.tap(find.byKey(const Key('alert-row-a1')));
      await settle(tester);
      expect(find.text('Short of the reserve by'), findsNothing);
    },
  );

  testWidgets('tapping a row opens the detail sheet with its figures', (
    tester,
  ) async {
    await pumpAlerts(tester, Backend([rich('a1', 'open')]));

    await tester.tap(find.byKey(const Key('alert-row-a1')));
    await settle(tester);

    expect(find.text('Alert details'), findsOneWidget);
    expect(
      find.text('Your balance could fall below your reserve on 27 Oct 2026.'),
      findsOneWidget,
    );
    for (final entry in {
      'First day below reserve': '27 Oct 2026',
      'Band low that day': '₦400.00',
      'Middle estimate that day': '₦900.00',
      'Operating reserve': '₦1,000.00',
      'Short of the reserve by': '₦600.00',
      'Forecast run': 'run-1234-abcd',
    }.entries) {
      expect(find.text(entry.key), findsOneWidget, reason: entry.key);
      expect(find.text(entry.value), findsOneWidget, reason: entry.value);
    }
    expect(find.textContaining('experimental'), findsWidgets);
  });

  testWidgets('the sheet leaves out figures the server did not send', (
    tester,
  ) async {
    await pumpAlerts(
      tester,
      Backend([rich('a1', 'open', median: null, run: null)]),
    );

    await tester.tap(find.byKey(const Key('alert-row-a1')));
    await settle(tester);

    expect(find.text('Middle estimate that day'), findsNothing);
    expect(find.text('Forecast run'), findsNothing);
    expect(find.text('Operating reserve'), findsOneWidget);
  });

  testWidgets('acknowledging from the sheet closes it and updates the list', (
    tester,
  ) async {
    final backend = Backend([rich('a1', 'open')]);
    await pumpAlerts(tester, backend);

    await tester.tap(find.byKey(const Key('alert-row-a1')));
    await settle(tester);
    await tester.tap(
      find.descendant(
        of: find.byKey(const Key('alert-sheet')),
        matching: find.text('Acknowledge'),
      ),
    );
    await settle(tester);

    expect(backend.acks, 1);
    expect(find.text('Alert details'), findsNothing);
    expect(find.text('Acknowledged'), findsOneWidget);
  });

  testWidgets('an acknowledged alert has no action in its sheet', (
    tester,
  ) async {
    await pumpAlerts(tester, Backend([rich('a1', 'acknowledged')]));

    await tester.tap(find.byKey(const Key('alert-row-a1')));
    await settle(tester);

    expect(find.text('Alert details'), findsOneWidget);
    expect(find.text('Acknowledge'), findsNothing);
  });

  testWidgets('long text fits 360 dp in the row and in the sheet', (
    tester,
  ) async {
    final backend = Backend([rich('a1', 'open', summary: 'word ' * 120)]);
    await pumpAlerts(tester, backend);
    tester.view.physicalSize = const Size(360, 2400);

    await tester.tap(find.byKey(const Key('alert-row-a1')));
    await settle(tester);

    expect(tester.takeException(), isNull);
  });

  testWidgets('no alerts shows the all clear state', (tester) async {
    await pumpAlerts(tester, Backend([]));

    expect(find.text('All clear'), findsOneWidget);
    expect(find.text('All alerts (0)'), findsOneWidget);
  });
}
