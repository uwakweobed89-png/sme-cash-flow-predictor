import 'package:solvix/features/forecast/forecast_models.dart';

/// The index of the day with the lowest middle estimate, the earliest on a
/// tie. [points] must not be empty.
int dipIndex(List<ForecastPoint> points) {
  var best = 0;
  for (var index = 1; index < points.length; index++) {
    if (points[index].medianKobo < points[best].medianKobo) best = index;
  }
  return best;
}

/// The index of the day with the lowest lower bound, the earliest on a tie.
/// This is the day the alert rule compares with the reserve. [points] must
/// not be empty.
int lowestBandIndex(List<ForecastPoint> points) {
  var best = 0;
  for (var index = 1; index < points.length; index++) {
    if (points[index].lowerKobo < points[best].lowerKobo) best = index;
  }
  return best;
}

/// How much the middle estimate moves on day [index] compared with the day
/// before. The first day is compared with the last actual balance; with no
/// actual balance its change is unknown (null).
int? dayChange(ForecastChart chart, int index) {
  final points = chart.forecast;
  if (index > 0) {
    return points[index].medianKobo - points[index - 1].medianKobo;
  }
  if (chart.actual.isEmpty) return null;
  return points[0].medianKobo - chart.actual.last.balanceKobo;
}
