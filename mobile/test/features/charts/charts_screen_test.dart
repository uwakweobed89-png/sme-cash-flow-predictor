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
import 'package:solvix/features/charts/accuracy_models.dart';
import 'package:solvix/features/charts/charts_screen.dart';

import '../../fake_api_client.dart';
import '../../fake_auth_repository.dart';

const Business shop = Business(
  id: 'b1',
  name: 'Corner shop',
  currency: 'NGN',
  operatingReserveKobo: 0,
  isDemo: false,
);

Json forecastOk() => <String, Object?>{
  'state': 'ok',
  'stale_days': 0,
  'reserve_kobo': 50000,
  'first_breach_day': null,
  'actual': <Object?>[
    <String, Object?>{'day': '2026-11-01', 'balance_kobo': 120000},
  ],
  'forecast': <Object?>[
    <String, Object?>{
      'day': '2026-11-02',
      'lower_kobo': 90000,
      'median_kobo': 110000,
      'upper_kobo': 130000,
    },
    <String, Object?>{
      'day': '2026-11-03',
      'lower_kobo': 60000,
      'median_kobo': 80000,
      'upper_kobo': 100000,
    },
  ],
};

Json accuracyOk({bool beats = true}) => <String, Object?>{
  'state': 'ok',
  'currency': 'NGN',
  'experimental': true,
  'origins': 12,
  'models': <Object?>[
    <String, Object?>{
      'model': 'baseline-weekday-median-v2',
      'has_band': true,
      'overall_cum_mae_kobo': 250000,
      'horizons': <Object?>[
        <String, Object?>{
          'horizon': 7,
          'cum_mae_kobo': 100000,
          'coverage_bps': 8000,
        },
        <String, Object?>{
          'horizon': 30,
          'cum_mae_kobo': 400000,
          'coverage_bps': 7000,
        },
      ],
    },
    <String, Object?>{
      'model': 'benchmark-zero-v1',
      'has_band': false,
      'overall_cum_mae_kobo': 900000,
      'horizons': <Object?>[],
    },
  ],
  'baseline_beats_zero': beats,
  'note': 'Experimental scores from past data.',
};

Future<void> pump(
  WidgetTester tester, {
  Object? forecast,
  Object? accuracy,
}) async {
  tester.view.physicalSize = const Size(400, 2400);
  tester.view.devicePixelRatio = 1;
  addTearDown(tester.view.reset);
  final api = FakeApiClient((call) async {
    if (call.path.endsWith('/charts/cash-position')) {
      return <String, Object?>{'state': 'empty', 'points': <Object?>[]};
    }
    if (call.path.endsWith('/charts/cash-flow')) {
      return <String, Object?>{'state': 'empty', 'periods': <Object?>[]};
    }
    if (call.path.endsWith('/charts/categories')) {
      return <String, Object?>{'state': 'empty', 'items': <Object?>[]};
    }
    if (call.path.endsWith('/charts/forecast-accuracy')) {
      final value = accuracy ?? accuracyOk();
      if (value is Exception) throw value;
      return value;
    }
    if (call.path.endsWith('/charts/forecast')) {
      final value = forecast ?? forecastOk();
      if (value is Exception) throw value;
      return value;
    }
    throw StateError('unexpected ${call.path}');
  });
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
        home: const Scaffold(body: ChartsScreen(business: shop)),
      ),
    ),
  );
  await tester.pump();
  await tester.pump();
}

Future<void> openTab(WidgetTester tester, String label) async {
  // The tab strip scrolls sideways, so bring the tab into view first.
  await tester.ensureVisible(find.text(label));
  await tester.pump();
  await tester.tap(find.text(label));
  await tester.pump();
  await tester.pump();
}

void main() {
  testWidgets('is titled like the More row and starts on forecast and band', (
    tester,
  ) async {
    await pump(tester);

    expect(find.text('Pre-shaped visualizations'), findsOneWidget);
    expect(
      find.text('Drawn from your stored data. Forecasts are experimental.'),
      findsOneWidget,
    );
    expect(find.text('Forecast & band'), findsWidgets);
    expect(find.byKey(const Key('band-chart')), findsOneWidget);
    expect(find.text('Experimental'), findsOneWidget);
  });

  testWidgets('the band tab names its legend and the reserve', (tester) async {
    await pump(tester);

    for (final label in ['Actual', 'Forecast', 'Likely range', 'Reserve floor']) {
      expect(find.text(label), findsOneWidget, reason: label);
    }
    expect(find.text(formatNaira(50000)), findsOneWidget);
    expect(find.text(formatNaira(80000)), findsOneWidget);
    expect(find.byType(LineChart), findsOneWidget);
  });

  testWidgets('with no forecast the band tab points to the Forecast tab', (
    tester,
  ) async {
    final empty = <String, Object?>{
      'state': 'no_forecast',
      'stale_days': 0,
      'reserve_kobo': 0,
      'first_breach_day': null,
      'actual': <Object?>[],
      'forecast': <Object?>[],
    };
    await pump(tester, forecast: empty);

    expect(
      find.text('No forecast yet. Open the Forecast tab to create one.'),
      findsOneWidget,
    );
    expect(find.byType(LineChart), findsNothing);
  });

  testWidgets('a failed forecast shows Retry', (tester) async {
    await pump(tester, forecast: const NetworkException());

    expect(find.text('Retry'), findsOneWidget);
  });

  testWidgets('each other tab shows its own chart section', (tester) async {
    await pump(tester);

    await openTab(tester, 'Money in and out');
    expect(find.text('No cash flow yet'), findsOneWidget);

    await openTab(tester, 'Spending');
    expect(find.text('No spending to show yet'), findsOneWidget);
    expect(find.text('No cash flow yet'), findsNothing);

    await openTab(tester, 'Cash position');
    expect(find.text('No transactions yet'), findsOneWidget);
  });

  testWidgets('accuracy shows friendly model names, errors and the note', (
    tester,
  ) async {
    await pump(tester);
    await openTab(tester, 'Accuracy');

    expect(find.text('Forecast accuracy'), findsOneWidget);
    expect(find.text('Better than assuming no cash movement'), findsOneWidget);
    expect(find.text('Our forecast'), findsOneWidget);
    expect(find.text('Assume no cash movement'), findsOneWidget);
    expect(
      find.text('Typical running-total miss ${formatNaira(250000)}'),
      findsOneWidget,
    );
    expect(
      find.text('The likely range held the real balance about 75% of the time'),
      findsOneWidget,
    );
    expect(find.text('Experimental scores from past data.'), findsOneWidget);
    expect(find.text('Experimental'), findsOneWidget);
  });

  testWidgets('accuracy does not claim a win the server did not decide', (
    tester,
  ) async {
    await pump(tester, accuracy: accuracyOk(beats: false));
    await openTab(tester, 'Accuracy');

    expect(
      find.text('Not better than assuming no cash movement'),
      findsOneWidget,
    );
    expect(find.text('Better than assuming no cash movement'), findsNothing);
  });

  testWidgets('accuracy says so when there is no history yet', (tester) async {
    await pump(
      tester,
      accuracy: <String, Object?>{
        'state': 'insufficient_history',
        'origins': 0,
        'models': <Object?>[],
        'baseline_beats_zero': false,
        'note': 'n',
      },
    );
    await openTab(tester, 'Accuracy');

    expect(find.byKey(const Key('accuracy-message')), findsOneWidget);
    expect(find.textContaining('not enough history'), findsOneWidget);
  });

  testWidgets('a malformed accuracy answer is an error, not a crash', (
    tester,
  ) async {
    await pump(tester, accuracy: <String, Object?>{'state': 'ok'});
    await openTab(tester, 'Accuracy');

    expect(find.text('Retry'), findsOneWidget);
  });

  test('AccuracyReport refuses an unknown state', () {
    expect(
      () => AccuracyReport.fromJson(<String, Object?>{
        'state': 'great',
        'origins': 1,
        'models': <Object?>[],
        'baseline_beats_zero': true,
        'note': 'n',
      }),
      throwsA(isA<ApiException>()),
    );
  });
}
