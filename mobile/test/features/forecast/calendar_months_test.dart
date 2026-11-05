import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:solvix/core/money.dart';

import 'forecast_dashboard_test.dart' show Backend, pump;

Future<void> openCalendar(WidgetTester tester) async {
  await tester.tap(find.byKey(const Key('view-calendar')));
  await tester.pump();
  await tester.pump();
}

Future<void> settle(WidgetTester tester) async {
  for (var i = 0; i < 6; i++) {
    await tester.pump(const Duration(milliseconds: 100));
  }
}

void main() {
  testWidgets('the month shown starts on the forecast month', (tester) async {
    await pump(tester, Backend());
    await openCalendar(tester);

    expect(find.text('Nov 2026 ▾'), findsOneWidget);
    // The business has no earlier history, so there is nothing before it.
    expect(
      tester.widget<IconButton>(find.byKey(const Key('cal-prev'))).onPressed,
      isNull,
    );
    expect(
      tester.widget<IconButton>(find.byKey(const Key('cal-next'))).onPressed,
      isNull,
    );
  });

  testWidgets('past days show the real balance, and tapping one says Actual', (
    tester,
  ) async {
    await pump(tester, Backend());
    await openCalendar(tester);

    expect(find.byKey(const Key('cal-actual-2026-11-1')), findsOneWidget);
    expect(find.byKey(const Key('cal-actual-2026-11-2')), findsOneWidget);

    await tester.tap(find.byKey(const Key('cal-actual-2026-11-2')));
    await tester.pump();
    expect(find.byKey(const Key('actual-day-card')), findsOneWidget);
    expect(find.text('Actual'), findsOneWidget);
    expect(find.text(formatNaira(480000)), findsWidgets);
    // The day before was 500000, so the day's change is -20000.
    expect(find.text('-${formatNaira(20000)} that day'), findsOneWidget);

    await tester.tap(find.byKey(const Key('cal-day-1')));
    await tester.pump();
    expect(find.byKey(const Key('actual-day-card')), findsNothing);
    expect(find.byKey(const Key('day-card')), findsOneWidget);
  });

  testWidgets('the month request names the day before and stops at the last '
      'real day', (tester) async {
    final backend = Backend();
    await pump(tester, backend);
    await openCalendar(tester);

    final month = backend.api.calls.where(
      (call) =>
          call.path.endsWith('/charts/cash-position') &&
          call.query.containsKey('from'),
    );
    expect(month, isNotEmpty);
    expect(month.first.query, <String, String>{
      'from': '2026-10-31',
      'to': '2026-11-02',
    });
  });

  testWidgets('a business that is years old can browse back to its first '
      'month', (tester) async {
    final backend = Backend()..firstDay = '2022-03-10';
    await pump(tester, backend);
    await openCalendar(tester);

    expect(
      tester.widget<IconButton>(find.byKey(const Key('cal-prev'))).onPressed,
      isNotNull,
    );

    await tester.tap(find.byKey(const Key('cal-month-picker')));
    await settle(tester);
    for (final year in [2022, 2023, 2024, 2025, 2026]) {
      expect(
        find.byKey(Key('cal-year-$year')),
        findsOneWidget,
        reason: '$year',
      );
    }
    expect(find.byKey(const Key('cal-year-2021')), findsNothing);
    expect(find.byKey(const Key('cal-year-2027')), findsNothing);

    // In 2022 only March onwards exists.
    await tester.tap(find.byKey(const Key('cal-year-2022')));
    await tester.pump();
    await tester.tap(find.byKey(const Key('cal-month-2')));
    await tester.pump();
    expect(find.text('Pick a month'), findsOneWidget);
    await tester.tap(find.byKey(const Key('cal-month-3')));
    await settle(tester);

    expect(find.text('Mar 2022 ▾'), findsOneWidget);
    expect(
      tester.widget<IconButton>(find.byKey(const Key('cal-prev'))).onPressed,
      isNull,
    );
    final months = backend.api.calls
        .where((call) => call.query.containsKey('from'))
        .map((call) => call.query['from'])
        .toList();
    expect(months, contains('2022-02-28'));
  });

  testWidgets('a failed month still shows the forecast and says so', (
    tester,
  ) async {
    final backend = Backend()..failMonth = true;
    await pump(tester, backend);
    await openCalendar(tester);

    expect(find.byKey(const Key('cal-history-error')), findsOneWidget);
    expect(find.byKey(const Key('cal-day-1')), findsOneWidget);
    expect(find.byKey(const Key('cal-actual-2026-11-1')), findsNothing);
  });

  testWidgets('days with no balance show only their date', (tester) async {
    await pump(tester, Backend());
    await openCalendar(tester);

    // Nov 1 and 2 have balances and the forecast starts on the 3rd; earlier
    // days of the month would be empty tiles, and there are none here, so the
    // leading blank cells (Nov 1 2026 is a Sunday) are the only gaps.
    expect(find.byKey(const Key('cal-empty-2026-11-1')), findsNothing);
    expect(find.byKey(const Key('cal-day-5')), findsOneWidget);
  });

  testWidgets('the weekday header and the filters keep working', (
    tester,
  ) async {
    await pump(tester, Backend());
    await openCalendar(tester);

    expect(find.text('M'), findsOneWidget);
    await tester.tap(find.text('Below Reserve (2)'));
    await tester.pump();
    // A filter shows the matching forecast days only, with no month header.
    expect(find.byKey(const Key('cal-month-picker')), findsNothing);
    await tester.tap(find.text('All Days (5)'));
    await tester.pump();
    expect(find.byKey(const Key('cal-month-picker')), findsOneWidget);
  });

  testWidgets('a past month does not show a forecast day card from another '
      'month', (tester) async {
    final backend = Backend()..firstDay = '2022-03-10';
    await pump(tester, backend);
    await openCalendar(tester);
    expect(find.byKey(const Key('day-card')), findsOneWidget);

    await tester.tap(find.byKey(const Key('cal-prev')));
    await tester.pump();
    await tester.pump();

    expect(find.text('Oct 2026 ▾'), findsOneWidget);
    expect(find.byKey(const Key('day-card')), findsNothing);
    expect(find.byKey(const Key('cal-pick-hint')), findsOneWidget);

    await tester.tap(find.byKey(const Key('cal-next')));
    await tester.pump();
    await tester.pump();
    expect(find.byKey(const Key('day-card')), findsOneWidget);
    expect(find.byKey(const Key('cal-pick-hint')), findsNothing);
  });

  testWidgets('a failed first_day lookup says so and can be retried', (
    tester,
  ) async {
    final backend = Backend()..failFirstDay = true;
    await pump(tester, backend);
    await openCalendar(tester);

    expect(find.byKey(const Key('cal-firstday-error')), findsOneWidget);
    expect(find.text('Retry'), findsOneWidget);

    backend
      ..failFirstDay = false
      ..firstDay = '2022-03-10';
    await tester.tap(find.text('Retry'));
    await tester.pump();
    await tester.pump();

    expect(find.byKey(const Key('cal-firstday-error')), findsNothing);
    expect(
      tester.widget<IconButton>(find.byKey(const Key('cal-prev'))).onPressed,
      isNotNull,
    );
  });

  testWidgets('the first month asked for never starts before 2000-01-01', (
    tester,
  ) async {
    final backend = Backend()..firstDay = '2000-01-15';
    await pump(tester, backend);
    await openCalendar(tester);

    await tester.tap(find.byKey(const Key('cal-month-picker')));
    await settle(tester);
    await tester.tap(find.byKey(const Key('cal-year-2000')));
    await tester.pump();
    await tester.tap(find.byKey(const Key('cal-month-1')));
    await settle(tester);

    expect(find.text('Jan 2000 ▾'), findsOneWidget);
    final froms = backend.api.calls
        .where((call) => call.query.containsKey('from'))
        .map((call) => call.query['from'])
        .toList();
    expect(froms, contains('2000-01-01'));
    expect(froms.where((from) => from!.compareTo('2000-01-01') < 0), isEmpty);
  });
}
