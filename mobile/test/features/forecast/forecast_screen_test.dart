import 'package:fl_chart/fl_chart.dart';
import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:solvix/core/api/api_client.dart';
import 'package:solvix/core/theme/theme.dart';
import 'package:solvix/core/theme/tokens.dart';
import 'package:solvix/features/auth/auth_providers.dart';
import 'package:solvix/features/business/business.dart';
import 'package:solvix/features/forecast/experimental_badge.dart';
import 'package:solvix/features/forecast/forecast_screen.dart';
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

Json forecastJson({
  int stale = 0,
  String? breach,
  int horizon = 30,
  bool none = false,
}) => <String, Object?>{
  'state': none ? 'no_forecast' : 'ok',
  'currency': 'NGN',
  'experimental': true,
  'as_of': '2026-11-02',
  'horizon_days': horizon,
  'stale_days': stale,
  'reserve_kobo': 100000,
  'first_breach_day': breach,
  'actual': none
      ? <Object?>[]
      : <Object?>[
          <String, Object?>{'day': '2026-11-01', 'balance_kobo': 500000},
          <String, Object?>{'day': '2026-11-02', 'balance_kobo': 480000},
        ],
  'forecast': none
      ? <Object?>[]
      : <Object?>[
          <String, Object?>{
            'day': '2026-11-03',
            'lower_kobo': 300000,
            'median_kobo': 450000,
            'upper_kobo': 600000,
          },
          <String, Object?>{
            'day': '2026-11-04',
            'lower_kobo': 250000,
            'median_kobo': 440000,
            'upper_kobo': 620000,
          },
        ],
};

/// A fake API: the chart answer can change, and POST /forecasts can fail.
class Backend {
  Backend({Json? chart}) : chart = chart ?? forecastJson();

  Json chart;
  Object? postError;
  Object? chartError;

  late final FakeApiClient api = FakeApiClient((call) async {
    if (call.method == 'GET' && call.path == '/businesses/b1/charts/forecast') {
      final error = chartError;
      if (error != null) throw error;
      return chart;
    }
    if (call.method == 'POST' && call.path == '/businesses/b1/forecasts') {
      final error = postError;
      if (error != null) throw error;
      chart = forecastJson(horizon: call.body?['horizon_days'] as int? ?? 30);
      return <String, Object?>{'id': 'r1'};
    }
    throw StateError('unexpected ${call.method} ${call.path}');
  });
}

Future<void> pumpForecast(WidgetTester tester, Backend backend) async {
  // A tall window so every part of the page is on screen and can be tapped.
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
        home: const Scaffold(body: ForecastScreen(business: shop)),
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

void main() {
  testWidgets('ok draws the band, the median and the reserve line', (
    tester,
  ) async {
    final backend = Backend();
    await pumpForecast(tester, backend);

    expect(find.byType(ExperimentalBadge), findsOneWidget);
    final chartCall = backend.api.calls.firstWhere(
      (call) => call.path == '/businesses/b1/charts/forecast',
    );
    expect(chartCall.query, <String, String>{'horizon_days': '30'});
    final chart = tester.widget<LineChart>(find.byType(LineChart));
    expect(chart.data.betweenBarsData, isNotEmpty);
    final reserve = chart.data.extraLinesData.horizontalLines;
    expect(reserve, hasLength(1));
    expect(reserve.single.y, 1000.0);
    expect(find.textContaining('₦1,000.00'), findsWidgets);
  });

  testWidgets('the experimental badge shows in every state', (tester) async {
    final empty = Backend(chart: forecastJson(none: true));
    await pumpForecast(tester, empty);
    expect(find.byType(ExperimentalBadge), findsOneWidget);

    final failing = Backend()
      ..chartError = const ApiException(
        status: 500,
        code: 'internal',
        message: 'boom',
      );
    await pumpForecast(tester, failing);
    expect(find.byType(ExperimentalBadge), findsOneWidget);
    expect(find.text('Retry'), findsOneWidget);
  });

  testWidgets('a stale forecast says how old it is', (tester) async {
    await pumpForecast(tester, Backend(chart: forecastJson(stale: 3)));
    expect(find.text('Forecast is 3 days old'), findsOneWidget);

    await pumpForecast(tester, Backend(chart: forecastJson(stale: 1)));
    expect(find.text('Forecast is 1 day old'), findsOneWidget);

    await pumpForecast(tester, Backend());
    expect(find.textContaining('days old'), findsNothing);
  });

  testWidgets('a first breach day shows a sentence, null shows none', (
    tester,
  ) async {
    await pumpForecast(
      tester,
      Backend(chart: forecastJson(breach: '2026-11-10')),
    );
    expect(
      find.text(
        'The forecast band drops below your reserve of ₦1,000.00 on '
        '10 Nov 2026.',
      ),
      findsOneWidget,
    );

    await pumpForecast(tester, Backend());
    expect(find.textContaining('drops below'), findsNothing);
    expect(find.text('Runway protected'), findsOneWidget);
  });

  testWidgets('no forecast offers Create forecast, which posts then reloads', (
    tester,
  ) async {
    final backend = Backend(chart: forecastJson(none: true));
    await pumpForecast(tester, backend);

    expect(find.text('No forecast yet'), findsOneWidget);
    await tester.tap(find.text('Create forecast'));
    await settle(tester);

    final posts = backend.api.calls.where((c) => c.method == 'POST').toList();
    expect(posts, hasLength(1));
    expect(posts.single.body, <String, Object?>{'horizon_days': 30});
    expect(backend.api.calls.last.method, 'GET');
    expect(find.byType(LineChart), findsOneWidget);
  });

  testWidgets('422 explains that more activity is needed', (tester) async {
    final backend = Backend(chart: forecastJson(none: true))
      ..postError = const ApiException(
        status: 422,
        code: 'unprocessable',
        message: 'insufficient history',
      );
    await pumpForecast(tester, backend);
    await tester.tap(find.text('Create forecast'));
    await settle(tester);

    expect(
      find.text('Not enough recent activity yet: needs 8 weeks of data.'),
      findsOneWidget,
    );
    expect(find.textContaining('insufficient'), findsNothing);
  });

  testWidgets('403 disables the action and says why', (tester) async {
    final backend = Backend(chart: forecastJson(none: true))
      ..postError = const ApiException(
        status: 403,
        code: 'forbidden',
        message: 'no',
      );
    await pumpForecast(tester, backend);
    await tester.tap(find.text('Create forecast'));
    await settle(tester);

    expect(
      find.text('Your role can view forecasts but not create them.'),
      findsOneWidget,
    );
    final button = tester.widget<HardButton>(find.byType(HardButton));
    expect(button.onPressed, isNull);
  });

  testWidgets('429 says when to try again', (tester) async {
    final backend = Backend(chart: forecastJson(none: true))
      ..postError = const ApiException(
        status: 429,
        code: 'rate_limited',
        message: 'slow',
        retryAfter: Duration(seconds: 12),
      );
    await pumpForecast(tester, backend);
    await tester.tap(find.text('Create forecast'));
    await settle(tester);

    expect(find.text('Try again in 12 seconds.'), findsOneWidget);
  });

  testWidgets('the horizon selector offers 7, 14, 30 and 90 only', (
    tester,
  ) async {
    final backend = Backend();
    await pumpForecast(tester, backend);

    for (final label in ['7D', '14D', '30D', '90D']) {
      expect(find.text(label), findsOneWidget);
    }
    await tester.tap(find.text('7D'));
    await settle(tester);

    expect(backend.api.calls.last.query, <String, String>{'horizon_days': '7'});
  });

  testWidgets('a malformed point is an error', (tester) async {
    final bad = forecastJson();
    (bad['forecast']! as List<Object?>).add(<String, Object?>{
      'day': '2026-11-05',
      'lower_kobo': 1,
    });
    await pumpForecast(tester, Backend(chart: bad));

    expect(find.text('Retry'), findsOneWidget);
    expect(find.byType(LineChart), findsNothing);
  });
}
