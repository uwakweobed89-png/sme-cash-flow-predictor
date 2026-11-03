import 'package:flutter_test/flutter_test.dart';
import 'package:solvix/features/forecast/forecast_math.dart';
import 'package:solvix/features/forecast/forecast_models.dart';
import 'package:solvix/features/home/home_models.dart';

ForecastPoint point(int day, int lower, int median, int upper) => ForecastPoint(
  day: DateTime.utc(2026, 11, day),
  lowerKobo: lower,
  medianKobo: median,
  upperKobo: upper,
);

ForecastChart chart({
  required List<ForecastPoint> forecast,
  List<DayBalance> actual = const <DayBalance>[],
}) => ForecastChart(
  hasForecast: true,
  staleDays: 0,
  reserveKobo: 0,
  firstBreachDay: null,
  actual: actual,
  forecast: forecast,
);

void main() {
  final points = [
    point(3, 400, 450, 500),
    point(4, 200, 300, 400),
    point(5, 250, 320, 380),
  ];

  group('dipIndex', () {
    test('is the day with the lowest middle estimate', () {
      expect(dipIndex(points), 1);
    });

    test('takes the earliest day on a tie', () {
      expect(
        dipIndex([
          point(3, 1, 300, 5),
          point(4, 1, 300, 5),
          point(5, 1, 400, 5),
        ]),
        0,
      );
    });
  });

  group('lowestBandIndex', () {
    test('is the day with the lowest lower bound', () {
      expect(lowestBandIndex(points), 1);
    });

    test('can differ from the dip day', () {
      expect(
        lowestBandIndex([point(3, 50, 400, 500), point(4, 200, 300, 400)]),
        0,
      );
    });
  });

  group('dayChange', () {
    final withActual = chart(
      forecast: points,
      actual: [DayBalance(day: DateTime.utc(2026, 11, 2), balanceKobo: 480)],
    );

    test('the first day is measured from the last actual balance', () {
      expect(dayChange(withActual, 0), -30);
    });

    test('later days are measured from the day before', () {
      expect(dayChange(withActual, 1), -150);
      expect(dayChange(withActual, 2), 20);
    });

    test('is unknown for the first day when there is no actual balance', () {
      expect(dayChange(chart(forecast: points), 0), isNull);
      expect(dayChange(chart(forecast: points), 1), -150);
    });
  });
}
