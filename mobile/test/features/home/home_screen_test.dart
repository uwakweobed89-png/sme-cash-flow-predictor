import 'package:fl_chart/fl_chart.dart';
import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:solvix/core/api/api_client.dart';
import 'package:solvix/core/money.dart';
import 'package:solvix/core/theme/theme.dart';
import 'package:solvix/core/theme/tokens.dart';
import 'package:solvix/features/auth/auth_providers.dart';
import 'package:solvix/features/business/business.dart';
import 'package:solvix/features/home/home_screen.dart';
import 'package:solvix/shared/chart_summary.dart';

import '../../fake_api_client.dart';
import '../../fake_auth_repository.dart';

const Business shop = Business(
  id: 'b1',
  name: 'Corner shop',
  currency: 'NGN',
  operatingReserveKobo: 50000,
  isDemo: false,
);

Json okPosition() => <String, Object?>{
  'state': 'ok',
  'currency': 'NGN',
  'points': <Object?>[
    <String, Object?>{'day': '2026-08-05', 'balance_kobo': 100000},
    <String, Object?>{'day': '2026-10-01', 'balance_kobo': 90000},
    <String, Object?>{'day': '2026-11-02', 'balance_kobo': 120050},
  ],
};

Json emptyPosition() => <String, Object?>{
  'state': 'empty',
  'currency': 'NGN',
  'points': <Object?>[],
};

Json forecastJson({
  String state = 'ok',
  int staleDays = 0,
  String? breach,
}) => <String, Object?>{
  'state': state,
  'stale_days': staleDays,
  'reserve_kobo': 50000,
  'first_breach_day': breach,
  'actual': <Object?>[
    <String, Object?>{'day': '2026-11-01', 'balance_kobo': 120000},
    <String, Object?>{'day': '2026-11-02', 'balance_kobo': 120050},
  ],
  'forecast': state == 'ok'
      ? <Object?>[
          <String, Object?>{
            'day': '2026-11-03',
            'lower_kobo': 90000,
            'median_kobo': 110000,
            'upper_kobo': 130000,
          },
          <String, Object?>{
            'day': '2026-11-04',
            'lower_kobo': 60000,
            'median_kobo': 80000,
            'upper_kobo': 100000,
          },
        ]
      : <Object?>[],
};

Json alertJson(String status, {String summary = 'Low cash soon.'}) =>
    <String, Object?>{
      'id': 'a1',
      'business_id': 'b1',
      'kind': 'low_balance',
      'severity': 'critical',
      'status': status,
      'summary': summary,
    };

class Backend {
  Backend({Object? position, List<Json>? alerts, Object? forecast})
    : position = position ?? okPosition(),
      alerts = alerts ?? <Json>[],
      forecast = forecast ?? forecastJson();

  Object? position;
  Object? forecast;
  List<Json> alerts;
  Object? alertsError;
  int positionCalls = 0;

  late final FakeApiClient api = FakeApiClient((call) async {
    if (call.method == 'GET' &&
        call.path == '/businesses/b1/charts/cash-position') {
      positionCalls++;
      final value = position;
      if (value is Exception) throw value;
      return value;
    }
    if (call.method == 'GET' &&
        call.path == '/businesses/b1/charts/forecast') {
      final value = forecast;
      if (value is Exception) throw value;
      return value;
    }
    if (call.method == 'GET' && call.path == '/businesses/b1/alerts') {
      final error = alertsError;
      if (error is Exception) throw error;
      return <String, Object?>{'alerts': alerts};
    }
    if (call.method == 'POST' && call.path == '/demo/business') {
      return <String, Object?>{
        'id': 'd1',
        'name': 'Demo shop',
        'currency': 'NGN',
        'operating_reserve_kobo': 0,
        'is_demo': true,
      };
    }
    if (call.method == 'GET' && call.path == '/businesses') {
      return <Object?>[];
    }
    throw StateError('unexpected ${call.method} ${call.path}');
  });
}

Future<void> pumpHome(
  WidgetTester tester,
  Backend backend, {
  VoidCallback? onOpenAlerts,
}) async {
  tester.view.physicalSize = const Size(400, 2400);
  tester.view.devicePixelRatio = 1;
  addTearDown(tester.view.reset);
  await tester.pumpWidget(
    ProviderScope(
      overrides: [
        authRepositoryProvider.overrideWithValue(
          FakeAuthRepository(userId: 'u1'),
        ),
        baseApiClientProvider.overrideWithValue(backend.api),
      ],
      child: MaterialApp(
        theme: buildTheme(AppTokens.light),
        home: Scaffold(
          body: HomeScreen(business: shop, onOpenAlerts: onOpenAlerts ?? () {}),
        ),
      ),
    ),
  );
  await tester.pump();
  await tester.pump();
}

void main() {
  testWidgets('shows the latest balance, reserve floor and room above it', (
    tester,
  ) async {
    await pumpHome(tester, Backend());

    expect(find.text(formatNaira(120050)), findsOneWidget);
    expect(find.text('CASH POSITION'), findsOneWidget);
    expect(find.text('Safe reserve'), findsOneWidget);
    expect(find.text(formatNaira(50000)), findsOneWidget);
    expect(find.text('+${formatNaira(70050)}'), findsOneWidget);
  });

  testWidgets('a balance under the reserve says Below reserve', (
    tester,
  ) async {
    final backend = Backend(
      position: <String, Object?>{
        'state': 'ok',
        'currency': 'NGN',
        'points': <Object?>[
          <String, Object?>{'day': '2026-11-02', 'balance_kobo': 20000},
        ],
      },
    );
    await pumpHome(tester, backend);

    expect(find.text('Below reserve'), findsOneWidget);
    expect(find.text('Safe reserve'), findsNothing);
    expect(find.text('-${formatNaira(30000)}'), findsOneWidget);
  });

  testWidgets('the business row shows its name and currency', (tester) async {
    await pumpHome(tester, Backend());

    expect(find.text('Corner shop'), findsWidgets);
    expect(find.text('Currency NGN'), findsOneWidget);
    expect(find.text('Demo'), findsNothing);
  });

  testWidgets('has the three quick actions and no invoice upload', (
    tester,
  ) async {
    await pumpHome(tester, Backend());

    expect(find.text('Run forecast'), findsOneWidget);
    expect(find.text('Simulate'), findsOneWidget);
    expect(find.text('Transactions'), findsOneWidget);
    expect(find.text('Upload Inv.'), findsNothing);
  });

  testWidgets('the trajectory preview shows a labelled chart and its low', (
    tester,
  ) async {
    final handle = tester.ensureSemantics();
    await pumpHome(tester, Backend());

    expect(find.text('30-day trajectory preview'), findsOneWidget);
    expect(find.byKey(const Key('home-trajectory-chart')), findsOneWidget);
    expect(find.text('Experimental'), findsOneWidget);
    expect(find.textContaining(formatNaira(80000)), findsWidgets);
    expect(find.text('Above reserve for 30 days'), findsOneWidget);
    handle.dispose();
  });

  testWidgets('a forecast breach is named, not promised', (tester) async {
    final backend = Backend(forecast: forecastJson(breach: '2026-11-04'));
    await pumpHome(tester, backend);

    expect(find.text('Below reserve on 4 Nov 2026'), findsOneWidget);
    expect(find.text('Above reserve for 30 days'), findsNothing);
  });

  testWidgets('an old forecast is not called current', (tester) async {
    final backend = Backend(forecast: forecastJson(staleDays: 3));
    await pumpHome(tester, backend);

    expect(find.text('Forecast is 3 days old'), findsOneWidget);
    expect(find.text('Above reserve for 30 days'), findsNothing);
  });

  testWidgets('no forecast invites the Forecast tab', (tester) async {
    final backend = Backend(forecast: forecastJson(state: 'no_forecast'));
    await pumpHome(tester, backend);

    expect(
      find.text('No forecast yet. Open Forecast to create one.'),
      findsOneWidget,
    );
  });

  testWidgets('a failed forecast shows Retry and keeps the rest', (
    tester,
  ) async {
    final backend = Backend(forecast: const NetworkException());
    await pumpHome(tester, backend);

    expect(find.text('Retry'), findsOneWidget);
    expect(find.text(formatNaira(120050)), findsOneWidget);
  });

  testWidgets('asks for 30 days of forecast and 90 of cash position', (
    tester,
  ) async {
    final backend = Backend();
    await pumpHome(tester, backend);

    final position = backend.api.calls.firstWhere(
      (call) => call.path.endsWith('/charts/cash-position'),
    );
    expect(position.query, <String, String>{'days': '90'});
    final forecast = backend.api.calls.firstWhere(
      (call) => call.path.endsWith('/charts/forecast'),
    );
    expect(forecast.query, <String, String>{'horizon_days': '30'});
  });

  testWidgets('empty state invites the demo business and creates it', (
    tester,
  ) async {
    final backend = Backend(position: emptyPosition());
    await pumpHome(tester, backend);

    expect(find.text('No transactions yet'), findsOneWidget);
    await tester.tap(find.text('Try the demo business'));
    await tester.pump();
    await tester.pump();

    expect(
      backend.api.calls.where(
        (call) => call.method == 'POST' && call.path == '/demo/business',
      ),
      hasLength(1),
    );
  });

  testWidgets('error shows Retry, and Retry loads again', (tester) async {
    final backend = Backend(
      position: const ApiException(
        status: 500,
        code: 'internal',
        message: 'boom',
      ),
    );
    await pumpHome(tester, backend);

    expect(find.text('Retry'), findsOneWidget);
    expect(find.text('boom'), findsNothing);

    backend.position = okPosition();
    await tester.tap(find.text('Retry'));
    await tester.pump();
    await tester.pump();

    expect(backend.positionCalls, 2);
    expect(find.text(formatNaira(120050)), findsOneWidget);
  });

  testWidgets('a malformed point is an error', (tester) async {
    final backend = Backend(
      position: <String, Object?>{
        'state': 'ok',
        'currency': 'NGN',
        'points': <Object?>[
          <String, Object?>{'day': '2026-11-02', 'balance_kobo': 'lots'},
        ],
      },
    );
    await pumpHome(tester, backend);

    expect(find.text('Retry'), findsOneWidget);
  });

  testWidgets('the sentinel counts open alerts and opens Alerts', (
    tester,
  ) async {
    var opened = 0;
    final backend = Backend(
      alerts: [
        alertJson(
          'open',
          summary: 'Your balance could fall below your reserve on 3 Nov 2026.',
        ),
      ],
    );
    await pumpHome(tester, backend, onOpenAlerts: () => opened++);

    expect(find.text('Active warning sentinel'), findsOneWidget);
    expect(
      find.descendant(
        of: find.byKey(const Key('sentinel-count')),
        matching: find.text('1'),
      ),
      findsOneWidget,
    );
    final row = find.text(
      'Your balance could fall below your reserve on 3 Nov 2026.',
    );
    expect(row, findsOneWidget);
    expect(find.text('Critical'), findsOneWidget);
    await tester.tap(row);
    await tester.tap(find.text('All alerts'));
    expect(opened, 2);
  });

  testWidgets('no open alerts says so, and acknowledged ones are not open', (
    tester,
  ) async {
    await pumpHome(tester, Backend(alerts: [alertJson('acknowledged')]));

    expect(find.byKey(const Key('sentinel-empty')), findsOneWidget);
    expect(find.text('Low cash soon.'), findsNothing);
  });

  testWidgets('a failed alerts call says so and keeps the balance', (
    tester,
  ) async {
    final backend = Backend()..alertsError = const NetworkException();
    await pumpHome(tester, backend);

    expect(find.byKey(const Key('sentinel-error')), findsOneWidget);
    expect(find.byKey(const Key('sentinel-count')), findsNothing);
    expect(find.text(formatNaira(120050)), findsOneWidget);
  });

  testWidgets('Home has no weekly flow or category charts', (tester) async {
    await pumpHome(tester, Backend());

    expect(find.byType(BarChart), findsNothing);
  });

  testWidgets('reduced motion turns the chart animation off', (tester) async {
    tester.platformDispatcher.accessibilityFeaturesTestValue =
        const FakeAccessibilityFeatures(disableAnimations: true);
    addTearDown(tester.platformDispatcher.clearAccessibilityFeaturesTestValue);
    await pumpHome(tester, Backend());

    expect(
      tester.widget<LineChart>(find.byType(LineChart)).duration,
      Duration.zero,
    );
  });

  testWidgets('the chart animates by default', (tester) async {
    await pumpHome(tester, Backend());

    expect(
      tester.widget<LineChart>(find.byType(LineChart)).duration,
      isNot(Duration.zero),
    );
  });

  test('plotValue converts kobo to a double only for plotting', () {
    expect(plotValue(120050), 1200.5);
    expect(plotValue(-50), -0.5);
  });
}
