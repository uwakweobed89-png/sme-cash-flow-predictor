import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:solvix/core/money.dart';

import 'forecast_dashboard_test.dart' show Backend, chartJson, inTile, pump;

Future<void> openCalendar(WidgetTester tester) async {
  await tester.tap(find.byKey(const Key('view-calendar')));
  await tester.pump();
  await tester.pump();
}

void main() {
  testWidgets('there is no Forecast title row; the Experimental label sits in '
      'the horizon header', (tester) async {
    await pump(tester, Backend());

    expect(find.text('Forecast'), findsNothing);
    expect(find.text('FORECAST HORIZON'), findsOneWidget);
    expect(find.text('Experimental'), findsOneWidget);
    expect(
      find.text('Select your planning window to project runway'),
      findsOneWidget,
    );
  });

  testWidgets('tiles are named as in the prototype, with honest captions', (
    tester,
  ) async {
    await pump(tester, Backend());

    expect(inTile('kpi-cash', 'Available Cash'), findsOneWidget);
    expect(inTile('kpi-cash', '↗ All accounts, latest'), findsOneWidget);
    expect(inTile('kpi-low', '30D Projected Low'), findsOneWidget);
    expect(inTile('kpi-in', 'Inflows'), findsOneWidget);
    expect(inTile('kpi-out', 'Outflows'), findsOneWidget);
    expect(inTile('kpi-in', 'Actual, this week so far'), findsOneWidget);
  });

  testWidgets('the view bar has the green plus and the Brief button', (
    tester,
  ) async {
    await pump(tester, Backend());

    expect(find.byKey(const Key('forecast-add')), findsOneWidget);
    expect(find.byKey(const Key('forecast-brief')), findsOneWidget);

    await tester.tap(find.byKey(const Key('forecast-add')));
    await tester.pump();
    expect(find.text('Adding entries is not in the app yet.'), findsOneWidget);
  });

  testWidgets('Brief shows real figures and says what is not available', (
    tester,
  ) async {
    await pump(tester, Backend());

    await tester.tap(find.byKey(const Key('forecast-brief')));
    for (var i = 0; i < 6; i++) {
      await tester.pump(const Duration(milliseconds: 100));
    }

    expect(find.text('EXECUTIVE CASH FLOW BRIEF'), findsOneWidget);
    expect(find.text('Corner shop • 30-Day Liquidity Report'), findsOneWidget);
    expect(find.text('REPORTING ENTITY'), findsOneWidget);
    expect(find.text('STARTING CASH'), findsOneWidget);
    expect(find.text(formatNaira(480000)), findsWidgets);
    expect(find.text('SAFETY FLOOR'), findsOneWidget);
    expect(find.text('Not available'), findsNWidgets(2));
    expect(find.text('ACCOUNTS RECEIVABLE EXPOSURE'), findsOneWidget);
    expect(find.text('Invoices are not in the app yet.'), findsOneWidget);
    expect(find.byKey(const Key('brief-status')), findsOneWidget);

    await tester.tap(find.byKey(const Key('brief-close-button')));
    for (var i = 0; i < 6; i++) {
      await tester.pump(const Duration(milliseconds: 100));
    }
    expect(find.text('EXECUTIVE CASH FLOW BRIEF'), findsNothing);
  });

  testWidgets('Brief names a dip, and a missing forecast, without guessing', (
    tester,
  ) async {
    await pump(tester, Backend(chart: chartJson(breach: '2026-11-04')));
    await tester.tap(find.byKey(const Key('forecast-brief')));
    for (var i = 0; i < 6; i++) {
      await tester.pump(const Duration(milliseconds: 100));
    }
    expect(find.text('DIP AHEAD'), findsOneWidget);
  });

  testWidgets('Brief says the runway is not known when there is no forecast', (
    tester,
  ) async {
    await pump(tester, Backend(chart: chartJson(none: true)));
    await tester.tap(find.byKey(const Key('forecast-brief')));
    for (var i = 0; i < 6; i++) {
      await tester.pump(const Duration(milliseconds: 100));
    }
    expect(find.text('RUNWAY NOT KNOWN YET'), findsOneWidget);
  });

  testWidgets('calendar mode swaps the horizon card for the calendar cards', (
    tester,
  ) async {
    await pump(tester, Backend());
    expect(find.text('FORECAST HORIZON'), findsOneWidget);

    await openCalendar(tester);
    expect(find.text('FORECAST HORIZON'), findsNothing);
    expect(find.text('CASH FLOW CALENDAR'), findsOneWidget);
    expect(
      find.text('Day-by-day cash runway from the stored forecast'),
      findsOneWidget,
    );
    expect(find.text('INTERACTIVE DAILY CALENDAR MATRIX'), findsOneWidget);
    expect(find.text('FILTER:'), findsOneWidget);
    expect(find.text('Horizon'), findsOneWidget);
    expect(find.text('Below Floor'), findsOneWidget);
    expect(find.text('Cash Growth Days'), findsOneWidget);
  });

  testWidgets('+ Add Entry in the calendar says it is not in the app yet', (
    tester,
  ) async {
    await pump(tester, Backend());
    await openCalendar(tester);

    await tester.tap(find.byKey(const Key('calendar-add-entry')));
    await tester.pump();
    expect(find.text('Adding entries is not in the app yet.'), findsOneWidget);
  });

  testWidgets('no forecast in calendar mode still offers Create forecast', (
    tester,
  ) async {
    await pump(tester, Backend(chart: chartJson(none: true)));
    await openCalendar(tester);

    expect(find.text('Create forecast'), findsOneWidget);
  });
}
