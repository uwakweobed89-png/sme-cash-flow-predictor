import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:solvix/core/api/api_client.dart';
import 'package:solvix/core/theme/theme.dart';
import 'package:solvix/core/theme/tokens.dart';
import 'package:solvix/features/auth/auth_providers.dart';
import 'package:solvix/features/business/business.dart';
import 'package:solvix/features/forecast/forecast_screen.dart';

import '../../fake_api_client.dart';
import '../../fake_auth_repository.dart';

const Business shop = Business(
  id: 'b1',
  name: 'Corner shop',
  currency: 'NGN',
  operatingReserveKobo: 220000,
  isDemo: false,
);

Json chartJson({
  String? breach = '2026-11-04',
  int horizon = 30,
  bool none = false,
  int reserve = 220000,
  int stale = 0,
}) => <String, Object?>{
  'state': none ? 'no_forecast' : 'ok',
  'currency': 'NGN',
  'experimental': true,
  'as_of': '2026-11-02',
  'horizon_days': horizon,
  'stale_days': stale,
  'reserve_kobo': reserve,
  'first_breach_day': none ? null : breach,
  'actual': none
      ? <Object?>[]
      : <Object?>[
          <String, Object?>{'day': '2026-11-01', 'balance_kobo': 500000},
          <String, Object?>{'day': '2026-11-02', 'balance_kobo': 480000},
        ],
  'forecast': none
      ? <Object?>[]
      : <Object?>[
          for (final row in [
            ['2026-11-03', 400000, 450000, 500000],
            ['2026-11-04', 200000, 300000, 400000],
            ['2026-11-05', 150000, 320000, 380000],
            ['2026-11-06', 240000, 310000, 360000],
            ['2026-11-07', 350000, 400000, 450000],
          ])
            <String, Object?>{
              'day': row[0],
              'lower_kobo': row[1],
              'median_kobo': row[2],
              'upper_kobo': row[3],
            },
        ],
};

Json positionJson({String? firstDay}) => <String, Object?>{
  'state': 'ok',
  'currency': 'NGN',
  'first_day': firstDay,
  'points': <Object?>[
    <String, Object?>{'day': '2026-11-01', 'balance_kobo': 500000},
    <String, Object?>{'day': '2026-11-02', 'balance_kobo': 480000},
  ],
};

Json flowJson() => <String, Object?>{
  'state': 'ok',
  'currency': 'NGN',
  'period': 'week',
  'periods': <Object?>[
    <String, Object?>{
      'start': '2026-10-26',
      'inflow_kobo': 99,
      'outflow_kobo': 98,
      'net_kobo': 1,
    },
    <String, Object?>{
      'start': '2026-11-02',
      'inflow_kobo': 1250000,
      'outflow_kobo': 400000,
      'net_kobo': 850000,
    },
  ],
};

class Backend {
  Backend({Json? chart}) : chart = chart ?? chartJson();

  Json chart;
  bool failFlow = false;

  /// The earliest transaction date the fake server reports.
  String? firstDay;

  /// Makes any from/to request fail, as an older server would.
  bool failMonth = false;

  /// Makes the request that reads first_day fail.
  bool failFirstDay = false;

  late final FakeApiClient api = FakeApiClient((call) async {
    if (call.path == '/businesses/b1/charts/forecast') return chart;
    if (call.path == '/businesses/b1/charts/cash-position') {
      if (failFirstDay && call.query['days'] == '7') {
        throw const ApiException(status: 500, code: 'x', message: 'boom');
      }
      if (failMonth && call.query.containsKey('from')) {
        throw const ApiException(status: 400, code: 'x', message: 'boom');
      }
      return positionJson(firstDay: firstDay);
    }
    if (call.path == '/businesses/b1/charts/cash-flow') {
      if (failFlow) {
        throw const ApiException(status: 500, code: 'x', message: 'boom');
      }
      return flowJson();
    }
    if (call.path == '/businesses/b1/alerts') {
      return <String, Object?>{'alerts': <Object?>[]};
    }
    throw StateError('unexpected ${call.method} ${call.path}');
  });
}

Future<void> pump(WidgetTester tester, Backend backend, {Size? size}) async {
  // A tall window so every part of the page is on screen and can be tapped.
  tester.view.physicalSize = size ?? const Size(400, 2400);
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
  for (var i = 0; i < 5; i++) {
    await tester.pump();
  }
}

Finder inTile(String key, String text) =>
    find.descendant(of: find.byKey(Key(key)), matching: find.text(text));

void main() {
  group('runway banner', () {
    testWidgets('no breach says the band stays above the reserve', (
      tester,
    ) async {
      await pump(tester, Backend(chart: chartJson(breach: null)));

      expect(find.text('Runway protected'), findsOneWidget);
      expect(
        find.text(
          'The forecast band stays above your reserve of ₦2,200.00 for the '
          'next 30 days.',
        ),
        findsOneWidget,
      );
    });

    testWidgets('a breach names the first day and the reserve', (tester) async {
      await pump(tester, Backend());

      expect(find.text('Dip ahead'), findsOneWidget);
      expect(
        find.text(
          'The forecast band drops below your reserve of ₦2,200.00 on '
          '4 Nov 2026.',
        ),
        findsOneWidget,
      );
    });

    testWidgets('an old forecast is not called protected', (tester) async {
      await pump(tester, Backend(chart: chartJson(breach: null, stale: 3)));

      expect(find.text('Runway protected'), findsNothing);
      expect(find.text('Runway not current'), findsOneWidget);
      expect(
        find.text(
          'The last forecast, from 3 days ago, kept the band above your '
          'reserve of ₦2,200.00. Update the forecast for a current view.',
        ),
        findsOneWidget,
      );
    });

    testWidgets('an old forecast with a dip still names the dip', (
      tester,
    ) async {
      await pump(tester, Backend(chart: chartJson(stale: 2)));

      expect(find.text('Dip ahead'), findsOneWidget);
    });

    testWidgets('with no forecast it asks for one and promises nothing', (
      tester,
    ) async {
      await pump(tester, Backend(chart: chartJson(none: true)));

      expect(find.text('Runway not known yet'), findsOneWidget);
      expect(find.text('Runway protected'), findsNothing);
    });

    testWidgets('the banner is not shown when the forecast fails to load', (
      tester,
    ) async {
      final backend = Backend();
      final failing = FakeApiClient((call) async {
        if (call.path.endsWith('/charts/forecast')) {
          throw const ApiException(status: 500, code: 'x', message: 'boom');
        }
        return backend.api.get(call.path);
      });
      await tester.pumpWidget(
        ProviderScope(
          key: UniqueKey(),
          overrides: [
            authRepositoryProvider.overrideWithValue(
              FakeAuthRepository(userId: 'u1'),
            ),
            baseApiClientProvider.overrideWithValue(failing),
          ],
          child: MaterialApp(
            theme: buildTheme(AppTokens.light),
            home: const Scaffold(body: ForecastScreen(business: shop)),
          ),
        ),
      );
      for (var i = 0; i < 5; i++) {
        await tester.pump();
      }

      expect(find.text('Runway protected'), findsNothing);
      expect(find.text('Dip ahead'), findsNothing);
      expect(find.text('Retry'), findsOneWidget);
    });
  });

  group('KPI tiles', () {
    testWidgets('show cash, the forecast low and last week in and out', (
      tester,
    ) async {
      await pump(tester, Backend());

      expect(inTile('kpi-cash', '₦4,800.00'), findsOneWidget);
      // The lowest band value is on 5 Nov, not on the dip day (4 Nov).
      expect(inTile('kpi-low', '₦1,500.00'), findsOneWidget);
      expect(inTile('kpi-low', 'Date: 5 Nov 2026'), findsOneWidget);
      expect(inTile('kpi-in', '+₦12,500.00'), findsOneWidget);
      expect(inTile('kpi-out', '-₦4,000.00'), findsOneWidget);
    });

    testWidgets('say what the money tiles measure', (tester) async {
      await pump(tester, Backend());

      expect(inTile('kpi-in', 'Actual, this week so far'), findsOneWidget);
      expect(inTile('kpi-out', 'Actual, this week so far'), findsOneWidget);
    });

    testWidgets('one failing tile does not blank the others', (tester) async {
      await pump(tester, Backend()..failFlow = true);

      expect(inTile('kpi-cash', '₦4,800.00'), findsOneWidget);
      expect(inTile('kpi-in', 'Unavailable'), findsOneWidget);
      expect(find.text('boom'), findsNothing);
    });

    testWidgets('with no forecast the low tile has no figure', (tester) async {
      await pump(tester, Backend(chart: chartJson(none: true)));

      expect(inTile('kpi-low', '—'), findsOneWidget);
    });

    testWidgets('fit 360 dp with large amounts', (tester) async {
      await pump(tester, Backend(), size: const Size(360, 900));
      expect(tester.takeException(), isNull);
    });
  });

  group('horizon card', () {
    testWidgets('offers 7D, 14D, 30D and 90D and asks for the one tapped', (
      tester,
    ) async {
      final backend = Backend();
      await pump(tester, backend);

      for (final label in ['7D', '14D', '30D', '90D']) {
        expect(find.text(label), findsOneWidget);
      }
      expect(find.text('60D'), findsNothing);
      await tester.tap(find.text('7D'));
      for (var i = 0; i < 4; i++) {
        await tester.pump();
      }

      expect(
        backend.api.calls
            .where((c) => c.path.endsWith('/charts/forecast'))
            .last
            .query,
        <String, String>{'horizon_days': '7'},
      );
    });

    testWidgets('the selected horizon is announced as selected', (
      tester,
    ) async {
      final handle = tester.ensureSemantics();
      await pump(tester, Backend());

      expect(
        tester.getSemantics(find.byKey(const Key('horizon-30'))),
        matchesSemantics(
          label: '30 days',
          isButton: true,
          isSelected: true,
          hasSelectedState: true,
          hasTapAction: true,
          hasFocusAction: true,
          isFocusable: true,
        ),
      );
      handle.dispose();
    });

    testWidgets('starts on the dip day with its balance, band and change', (
      tester,
    ) async {
      await pump(tester, Backend());

      expect(find.text('Day 2 · 4 Nov 2026'), findsOneWidget);
      expect(inTile('day-card', '₦3,000.00'), findsOneWidget);
      expect(
        inTile('day-card', 'Confidence Band: ₦2,000.00 – ₦4,000.00'),
        findsOneWidget,
      );
      expect(inTile('day-card', '-₦1,500.00 today'), findsOneWidget);
      expect(inTile('day-card', 'Below Reserve'), findsOneWidget);
    });

    testWidgets('a day exactly at the reserve is not below it', (tester) async {
      // The lowest band value is 200000; equal to the reserve is not a breach,
      // the same rule the server's alert uses.
      await pump(
        tester,
        Backend(chart: chartJson(breach: null, reserve: 200000)),
      );

      expect(inTile('day-card', 'Safe Solvency'), findsOneWidget);
    });

    testWidgets('the slider has no arrows, and the end marker is Day N', (
      tester,
    ) async {
      await pump(tester, Backend());

      expect(find.byKey(const Key('day-prev')), findsNothing);
      expect(find.byKey(const Key('day-next')), findsNothing);
      expect(find.text('End (D5)'), findsNothing);
      expect(find.text('Day 5'), findsOneWidget);
      expect(find.text('Day 1 (3 Nov 2026)'), findsOneWidget);
      expect(find.text('Day 5 (7 Nov 2026)'), findsOneWidget);
      expect(find.text('Scrub timeline to explore'), findsOneWidget);
    });

    testWidgets('the markers jump to the first, dip and last day', (
      tester,
    ) async {
      await pump(tester, Backend());

      await tester.tap(find.text('Start (D1)'));
      await tester.pump();
      expect(find.text('Day 1 · 3 Nov 2026'), findsOneWidget);
      expect(inTile('day-card', '-₦300.00 today'), findsOneWidget);
      expect(inTile('day-card', 'Safe Solvency'), findsOneWidget);

      await tester.tap(find.text('Day 5'));
      await tester.pump();
      expect(find.text('Day 5 · 7 Nov 2026'), findsOneWidget);
      expect(inTile('day-card', '₦4,000.00'), findsOneWidget);
      expect(inTile('day-card', '+₦900.00 today'), findsOneWidget);

      await tester.tap(find.text('Dip (D2)'));
      await tester.pump();
      expect(find.text('Day 2 · 4 Nov 2026'), findsOneWidget);
    });

    testWidgets('dragging the scrubber to the end shows the last day', (
      tester,
    ) async {
      await pump(tester, Backend());

      await tester.drag(find.byType(Slider), const Offset(2000, 0));
      await tester.pump();

      expect(find.text('Day 5 · 7 Nov 2026'), findsOneWidget);
    });

    testWidgets('the summary row names the window, the dip and the low', (
      tester,
    ) async {
      await pump(tester, Backend());

      expect(
        tester
            .widget<Text>(find.byKey(const Key('forecast-summary')))
            .textSpan!
            .toPlainText(),
        '5 Days: captures Day 2 dip',
      );
      expect(find.text('Min:'), findsOneWidget);
      expect(find.text('₦3k'), findsOneWidget);
    });

    testWidgets('History says forecast history is not in the app yet', (
      tester,
    ) async {
      await pump(tester, Backend());

      await tester.tap(find.byKey(const Key('forecast-history')));
      await tester.pump();
      expect(
        find.text('Forecast history is not in the app yet.'),
        findsOneWidget,
      );
    });

    testWidgets('with no forecast there is no day card or scrubber', (
      tester,
    ) async {
      await pump(tester, Backend(chart: chartJson(none: true)));

      expect(find.byKey(const Key('day-card')), findsNothing);
      expect(find.byType(Slider), findsNothing);
      expect(find.text('No forecast yet'), findsOneWidget);
    });
  });
}
