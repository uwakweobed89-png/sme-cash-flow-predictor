import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:solvix/core/api/api_client.dart';
import 'package:solvix/core/dates.dart';
import 'package:solvix/features/auth/auth_providers.dart';
import 'package:solvix/features/home/home_models.dart';

final DateTime _serverFloor = DateTime.utc(2000);

String _isoDay(DateTime day) =>
    '${day.year.toString().padLeft(4, '0')}-'
    '${day.month.toString().padLeft(2, '0')}-'
    '${day.day.toString().padLeft(2, '0')}';

/// The date of the business's earliest transaction, or null when it has
/// none, so the calendar knows how far back it may go. Read from the
/// cash position route; an older server that does not send it gives null.
final calendarFirstDayProvider = FutureProvider.family<DateTime?, String>((
  ref,
  businessId,
) async {
  final json = await ref
      .watch(apiClientProvider)
      .getObject(
        '/businesses/$businessId/charts/cash-position',
        query: const <String, String>{'days': '7'},
      );
  final first = json['first_day'];
  if (first is! String) return null;
  try {
    return parseApiDay(first);
  } on FormatException {
    return null;
  }
}, retry: (retryCount, error) => null);

/// One month the calendar shows: [lastPast] is the last day with a real
/// balance (the day before the forecast starts).
typedef CalendarMonthKey = ({
  String businessId,
  int year,
  int month,
  DateTime lastPast,
});

/// The end of day balance of every real day in one month, plus the day
/// before it (so the first day can show its change). Days after
/// [CalendarMonthKey.lastPast] are never asked for. A business with no
/// transactions up to then gets an empty map. A failure is an error value,
/// so the calendar can say the past could not be loaded and still show the
/// forecast.
final calendarMonthProvider =
    FutureProvider.family<Map<DateTime, int>, CalendarMonthKey>((
      ref,
      key,
    ) async {
      final monthStart = DateTime.utc(key.year, key.month);
      final monthEnd = DateTime.utc(key.year, key.month + 1, 0);
      // The day before the month gives its first day a change; the server
      // does not read before 2000-01-01.
      final dayBefore = monthStart.subtract(const Duration(days: 1));
      final from = dayBefore.isBefore(_serverFloor) ? _serverFloor : dayBefore;
      final to = monthEnd.isAfter(key.lastPast) ? key.lastPast : monthEnd;
      if (to.isBefore(from)) return const <DateTime, int>{};
      final json = await ref
          .watch(apiClientProvider)
          .getObject(
            '/businesses/${key.businessId}/charts/cash-position',
            query: <String, String>{'from': _isoDay(from), 'to': _isoDay(to)},
          );
      final position = CashPosition.fromJson(json);
      return <DateTime, int>{
        for (final point in position.points) point.day: point.balanceKobo,
      };
    }, retry: (retryCount, error) => null);
