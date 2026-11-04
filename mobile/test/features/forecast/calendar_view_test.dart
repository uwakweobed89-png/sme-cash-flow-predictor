import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:solvix/core/theme/tokens.dart';

import 'forecast_dashboard_test.dart' show Backend, chartJson, inTile, pump;

Future<void> openCalendar(WidgetTester tester) async {
  await tester.tap(find.byKey(const Key('view-calendar')));
  await tester.pump();
  await tester.pump();
}

BoxDecoration tileDecoration(WidgetTester tester, int day) {
  final box = tester.widget<DecoratedBox>(find.byKey(Key('cal-tile-$day')));
  return box.decoration as BoxDecoration;
}

void main() {
  const tokens = AppTokens.light;

  testWidgets('the toggle switches between the chart view and the calendar', (
    tester,
  ) async {
    await pump(tester, Backend());
    expect(find.byKey(const Key('day-card')), findsOneWidget);
    expect(find.text('Cash flow calendar'), findsNothing);

    await openCalendar(tester);
    expect(find.text('Cash flow calendar'), findsOneWidget);
    expect(find.byKey(const Key('forecast-chart')), findsNothing);

    await tester.tap(find.byKey(const Key('view-trajectory')));
    await tester.pump();
    expect(find.byKey(const Key('forecast-chart')), findsOneWidget);
    expect(find.text('Cash flow calendar'), findsNothing);
  });

  testWidgets('the selected view is announced as selected', (tester) async {
    final handle = tester.ensureSemantics();
    await pump(tester, Backend());

    expect(
      tester.getSemantics(find.byKey(const Key('view-trajectory'))),
      matchesSemantics(
        label: 'Trajectory',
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

  testWidgets('stat tiles count days, below the reserve and inflow days', (
    tester,
  ) async {
    await pump(tester, Backend());
    await openCalendar(tester);

    expect(inTile('cal-stat-days', '5 days'), findsOneWidget);
    expect(inTile('cal-stat-below', '2 days'), findsOneWidget);
    expect(inTile('cal-stat-inflow', '2 days'), findsOneWidget);
  });

  testWidgets('each day tile shows its balance and change in short form', (
    tester,
  ) async {
    await pump(tester, Backend());
    await openCalendar(tester);

    expect(inTile('cal-day-1', '₦4.5k'), findsOneWidget);
    expect(inTile('cal-day-1', '-₦300'), findsOneWidget);
    expect(inTile('cal-day-2', '₦3k'), findsOneWidget);
    expect(inTile('cal-day-2', '-₦1.5k'), findsOneWidget);
    expect(inTile('cal-day-3', '+₦200'), findsOneWidget);
    expect(inTile('cal-day-5', '+₦900'), findsOneWidget);
  });

  testWidgets('tiles are coloured by reserve and selection', (tester) async {
    await pump(tester, Backend());
    await openCalendar(tester);

    // Day 1 is selected first.
    expect(tileDecoration(tester, 1).color, tokens.yellowSoft);
    // Days 2 and 3 have a band low under the 2,200 reserve.
    expect(
      (tileDecoration(tester, 2).border! as Border).top.color,
      tokens.alert,
    );
    // Day 4 stays above the reserve and fell: plain.
    expect(tileDecoration(tester, 4).color, tokens.card);
    // Day 5 stays above the reserve and rose: mint.
    expect(tileDecoration(tester, 5).color, tokens.mintTint);
  });

  testWidgets('tapping a tile selects it and shows its day card', (
    tester,
  ) async {
    await pump(tester, Backend());
    await openCalendar(tester);
    expect(find.text('Day 1 · 3 Nov 2026'), findsOneWidget);

    await tester.tap(find.byKey(const Key('cal-day-4')));
    await tester.pump();

    expect(find.text('Day 4 · 6 Nov 2026'), findsOneWidget);
    expect(tileDecoration(tester, 4).color, tokens.yellowSoft);
    expect(tileDecoration(tester, 1).color, isNot(tokens.yellowSoft));
  });

  testWidgets('filters keep only the matching days', (tester) async {
    await pump(tester, Backend());
    await openCalendar(tester);
    expect(find.text('All days (5)'), findsOneWidget);

    await tester.tap(find.text('Below reserve (2)'));
    await tester.pump();
    expect(
      [
        for (var d = 1; d <= 5; d++)
          find.byKey(Key('cal-day-$d')).evaluate().isNotEmpty,
      ],
      [false, true, true, false, false],
    );

    await tester.tap(find.text('Rising days (2)'));
    await tester.pump();
    expect(
      [
        for (var d = 1; d <= 5; d++)
          find.byKey(Key('cal-day-$d')).evaluate().isNotEmpty,
      ],
      [false, false, true, false, true],
    );

    await tester.tap(find.text('All days (5)'));
    await tester.pump();
    expect(find.byKey(const Key('cal-day-1')), findsOneWidget);
    expect(find.byKey(const Key('cal-day-5')), findsOneWidget);
  });

  testWidgets('a day exactly at the reserve is not counted as below it', (
    tester,
  ) async {
    // Reserve 200000: day 2 has a band low of exactly 200000 (not below),
    // day 3 has 150000 (below).
    await pump(tester, Backend(chart: chartJson(reserve: 200000)));
    await openCalendar(tester);

    expect(inTile('cal-stat-below', '1 day'), findsOneWidget);
  });

  testWidgets('a legend explains the tile colours', (tester) async {
    await pump(tester, Backend());
    await openCalendar(tester);

    expect(find.byKey(const Key('calendar-legend')), findsOneWidget);
    for (final label in ['Balance rose', 'Below reserve', 'Selected']) {
      expect(
        find.descendant(
          of: find.byKey(const Key('calendar-legend')),
          matching: find.text(label),
        ),
        findsOneWidget,
        reason: label,
      );
    }
  });

  testWidgets('a flat day is not an inflow day', (tester) async {
    final chart = chartJson();
    chart['forecast'] = <Object?>[
      for (final row in [
        ['2026-11-03', 400000, 480000, 500000],
        ['2026-11-04', 400000, 480000, 500000],
      ])
        <String, Object?>{
          'day': row[0],
          'lower_kobo': row[1],
          'median_kobo': row[2],
          'upper_kobo': row[3],
        },
    ];
    await pump(tester, Backend(chart: chart));
    await openCalendar(tester);

    // The last actual balance is 480000, so both days are unchanged.
    expect(inTile('cal-stat-inflow', '0 days'), findsOneWidget);
  });

  testWidgets('a filter with no matches says so', (tester) async {
    await pump(
      tester,
      Backend(chart: chartJson(breach: null, reserve: 100000)),
    );
    await openCalendar(tester);

    await tester.tap(find.text('Below reserve (0)'));
    await tester.pump();

    expect(find.text('No days match this filter.'), findsOneWidget);
  });

  testWidgets('tiles are announced with date, balance, change and status', (
    tester,
  ) async {
    final handle = tester.ensureSemantics();
    await pump(tester, Backend());
    await openCalendar(tester);

    expect(
      find.bySemanticsLabel(
        '4 Nov 2026, balance ₦3,000.00, change -₦1,500.00, below reserve',
      ),
      findsOneWidget,
    );
    handle.dispose();
  });

  testWidgets('the first of a month and the first tile show the month', (
    tester,
  ) async {
    final chart = chartJson();
    chart['forecast'] = <Object?>[
      for (final row in [
        ['2026-11-29', 400000, 450000, 500000],
        ['2026-11-30', 400000, 450000, 500000],
        ['2026-12-01', 400000, 450000, 500000],
        ['2026-12-02', 400000, 450000, 500000],
      ])
        <String, Object?>{
          'day': row[0],
          'lower_kobo': row[1],
          'median_kobo': row[2],
          'upper_kobo': row[3],
        },
    ];
    await pump(tester, Backend(chart: chart));
    await openCalendar(tester);

    expect(inTile('cal-day-1', 'Nov'), findsOneWidget);
    expect(inTile('cal-day-2', 'Nov'), findsNothing);
    expect(inTile('cal-day-3', 'Dec'), findsOneWidget);
    expect(inTile('cal-day-4', 'Dec'), findsNothing);
  });

  testWidgets('90 tiles fit at 360 dp and need no horizontal scroll', (
    tester,
  ) async {
    final chart = chartJson();
    chart['forecast'] = <Object?>[
      for (var i = 0; i < 90; i++)
        <String, Object?>{
          'day': DateTime.utc(
            2026,
            11,
            3 + i,
          ).toIso8601String().substring(0, 10),
          'lower_kobo': 400000,
          'median_kobo': 450000 + i * 1000,
          'upper_kobo': 500000,
        },
    ];
    await pump(tester, Backend(chart: chart), size: const Size(360, 2400));
    await openCalendar(tester);

    expect(tester.takeException(), isNull);
    expect(find.byKey(const Key('cal-day-90')), findsOneWidget);
  });

  testWidgets('with no forecast the calendar shows the empty state', (
    tester,
  ) async {
    await pump(tester, Backend(chart: chartJson(none: true)));
    await openCalendar(tester);

    expect(find.text('Cash flow calendar'), findsNothing);
    expect(find.text('Create forecast'), findsOneWidget);
  });
}
