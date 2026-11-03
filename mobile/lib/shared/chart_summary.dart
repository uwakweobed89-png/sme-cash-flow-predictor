import 'package:solvix/core/dates.dart';
import 'package:solvix/core/money.dart';

/// Converts kobo to the double a chart plots. This is the only place money
/// becomes a double; every figure shown as text still comes from kobo.
double plotValue(int kobo) => kobo / 100.0;

/// The spoken description of a balance line: the latest balance and the dates
/// the line covers. [points] must not be empty.
String balanceSummary({
  required String subject,
  required int latestKobo,
  required DateTime firstDay,
  required DateTime latestDay,
}) {
  return '$subject. Latest balance ${formatNaira(latestKobo)} on '
      '${formatDay(latestDay)}, from ${formatDay(firstDay)} to '
      '${formatDay(latestDay)}.';
}
