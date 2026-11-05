import 'package:solvix/core/api/api_client.dart';
import 'package:solvix/core/dates.dart';
import 'package:solvix/features/home/home_models.dart';

ApiException _badResponse() => const ApiException(
  status: 200,
  code: 'bad_response',
  message: 'The server sent an answer the app could not read.',
);

/// One forecast day: the balance band, in kobo.
class ForecastPoint {
  const ForecastPoint({
    required this.day,
    required this.lowerKobo,
    required this.medianKobo,
    required this.upperKobo,
  });

  factory ForecastPoint.fromJson(Json json) {
    final day = json['day'];
    final lower = json['lower_kobo'];
    final median = json['median_kobo'];
    final upper = json['upper_kobo'];
    if (day is! String || lower is! int || median is! int || upper is! int) {
      throw _badResponse();
    }
    try {
      return ForecastPoint(
        day: parseApiDay(day),
        lowerKobo: lower,
        medianKobo: median,
        upperKobo: upper,
      );
    } on FormatException {
      throw _badResponse();
    }
  }

  final DateTime day;
  final int lowerKobo;
  final int medianKobo;
  final int upperKobo;
}

/// `GET /charts/forecast`. [hasForecast] is false for `no_forecast`.
class ForecastChart {
  const ForecastChart({
    required this.hasForecast,
    required this.staleDays,
    required this.reserveKobo,
    required this.firstBreachDay,
    required this.actual,
    required this.forecast,
  });

  factory ForecastChart.fromJson(Json json) {
    final state = json['state'];
    if (state != 'ok' && state != 'no_forecast') throw _badResponse();
    final stale = json['stale_days'];
    final reserve = json['reserve_kobo'];
    final breach = json['first_breach_day'];
    final actual = json['actual'];
    final forecast = json['forecast'];
    if (reserve is! int ||
        stale is! int ||
        (breach != null && breach is! String) ||
        actual is! List<Object?> ||
        forecast is! List<Object?>) {
      throw _badResponse();
    }
    final actualPoints = <DayBalance>[];
    for (final point in actual) {
      if (point is! Map<String, Object?>) throw _badResponse();
      actualPoints.add(DayBalance.fromJson(point));
    }
    final forecastPoints = <ForecastPoint>[];
    for (final point in forecast) {
      if (point is! Map<String, Object?>) throw _badResponse();
      forecastPoints.add(ForecastPoint.fromJson(point));
    }
    if (state == 'ok' && forecastPoints.isEmpty) throw _badResponse();
    DateTime? breachDay;
    if (breach is String) {
      try {
        breachDay = parseApiDay(breach);
      } on FormatException {
        throw _badResponse();
      }
    }
    return ForecastChart(
      hasForecast: state == 'ok',
      staleDays: stale,
      reserveKobo: reserve,
      firstBreachDay: breachDay,
      actual: actualPoints,
      forecast: forecastPoints,
    );
  }

  final bool hasForecast;
  final int staleDays;
  final int reserveKobo;
  final DateTime? firstBreachDay;
  final List<DayBalance> actual;
  final List<ForecastPoint> forecast;
}
