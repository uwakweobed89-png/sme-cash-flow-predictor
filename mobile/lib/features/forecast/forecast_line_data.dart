import 'package:fl_chart/fl_chart.dart';
import 'package:solvix/core/theme/tokens.dart';
import 'package:solvix/features/forecast/forecast_models.dart';
import 'package:solvix/shared/chart_summary.dart';

const AppTokens _tokens = AppTokens.light;
const double _chartPadding = 0.1;
const double _reserveStroke = 1.5;
const double _bandAlpha = 0.18;

/// The small forecast drawing used on Home and in the charts page: the real
/// balance as a solid line, the middle estimate dashed, the likely range
/// shaded and the operating reserve as a dashed red line. [chart] must have a
/// forecast (never call this for `no_forecast`).
LineChartData forecastLineData(ForecastChart chart) {
  final actualCount = chart.actual.length;
  List<FlSpot> forecastSpots(int Function(ForecastPoint) pick) => [
    for (var index = 0; index < chart.forecast.length; index++)
      FlSpot(
        (actualCount + index).toDouble(),
        plotValue(pick(chart.forecast[index])),
      ),
  ];
  final values = <int>[
    chart.reserveKobo,
    for (final point in chart.actual) point.balanceKobo,
    for (final point in chart.forecast) ...[point.lowerKobo, point.upperKobo],
  ];
  final lowest = values.reduce((a, b) => a < b ? a : b);
  final highest = values.reduce((a, b) => a > b ? a : b);
  final room = plotValue(highest - lowest) * _chartPadding;
  return LineChartData(
    minY: plotValue(lowest) - room,
    maxY: plotValue(highest) + room,
    gridData: const FlGridData(show: false),
    titlesData: const FlTitlesData(show: false),
    borderData: FlBorderData(show: false),
    lineTouchData: const LineTouchData(enabled: false),
    extraLinesData: ExtraLinesData(
      horizontalLines: [
        HorizontalLine(
          y: plotValue(chart.reserveKobo),
          color: _tokens.alert,
          strokeWidth: _reserveStroke,
          dashArray: const [6, 4],
        ),
      ],
    ),
    lineBarsData: [
      LineChartBarData(
        spots: [
          for (var index = 0; index < actualCount; index++)
            FlSpot(
              index.toDouble(),
              plotValue(chart.actual[index].balanceKobo),
            ),
        ],
        color: _tokens.ink,
        barWidth: _tokens.outline,
        dotData: const FlDotData(show: false),
      ),
      LineChartBarData(
        spots: forecastSpots((point) => point.medianKobo),
        color: _tokens.sapphire,
        barWidth: _tokens.outline,
        dashArray: const [4, 4],
        dotData: const FlDotData(show: false),
      ),
      LineChartBarData(
        spots: forecastSpots((point) => point.lowerKobo),
        color: _tokens.sapphire.withValues(alpha: 0),
        barWidth: 0,
        dotData: const FlDotData(show: false),
      ),
      LineChartBarData(
        spots: forecastSpots((point) => point.upperKobo),
        color: _tokens.sapphire.withValues(alpha: 0),
        barWidth: 0,
        dotData: const FlDotData(show: false),
      ),
    ],
    betweenBarsData: [
      BetweenBarsData(
        fromIndex: 2,
        toIndex: 3,
        color: _tokens.sapphire.withValues(alpha: _bandAlpha),
      ),
    ],
  );
}
