import 'package:flutter/material.dart';
import 'package:solvix/core/dates.dart';
import 'package:solvix/core/money.dart';
import 'package:solvix/core/theme/tokens.dart';
import 'package:solvix/features/forecast/forecast_models.dart';
import 'package:solvix/shared/hard_widgets.dart';

const AppTokens _tokens = AppTokens.light;

/// One line about the reserve, from the stored forecast: protected, a dip
/// ahead, or not known yet. It says what the forecast band does, never that
/// something will happen. Hidden while the forecast loads or if it fails
/// (the card below shows the error and a Retry button).
class RunwayBanner extends StatelessWidget {
  const RunwayBanner({required this.chart, required this.horizon, super.key});

  final ForecastChart chart;
  final int horizon;

  @override
  Widget build(BuildContext context) {
    final spacing = _tokens.spacing;
    final reserve = formatNaira(chart.reserveKobo);
    final breach = chart.firstBreachDay;
    final (
      Color fill,
      IconData icon,
      String title,
      String body,
    ) = !chart.hasForecast
        ? (
            _tokens.tan,
            Icons.hourglass_empty,
            'Runway not known yet',
            'Create a forecast below to see how your balance compares with '
                'your reserve.',
          )
        : breach == null && chart.staleDays > 0
        ? (
            _tokens.tan,
            Icons.history,
            'Runway not current',
            'The last forecast, from ${chart.staleDays} '
                '${chart.staleDays == 1 ? 'day' : 'days'} ago, kept the band '
                'above your reserve of $reserve. Update the forecast for a '
                'current view.',
          )
        : breach == null
        ? (
            _tokens.mintTint,
            Icons.check_circle_outline,
            'Runway protected',
            'The forecast band stays above your reserve of $reserve for the '
                'next $horizon days.',
          )
        : (
            _tokens.pinkTint,
            Icons.warning_amber_rounded,
            'Dip ahead',
            'The forecast band drops below your reserve of $reserve on '
                '${formatDay(breach)}.',
          );
    return HardCard(
      fill: fill,
      padding: EdgeInsets.all(spacing.s2),
      child: Row(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          ExcludeSemantics(
            child: DecoratedBox(
              decoration: BoxDecoration(
                color: _tokens.card,
                borderRadius: BorderRadius.circular(_tokens.radiusCard),
                border: Border.all(color: _tokens.ink, width: _tokens.outline),
              ),
              child: SizedBox(
                width: 44,
                height: 44,
                child: Icon(icon, color: _tokens.ink),
              ),
            ),
          ),
          SizedBox(width: spacing.s2),
          Expanded(
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Text(
                  title,
                  style: const TextStyle(
                    fontWeight: FontWeight.w900,
                    fontSize: 18,
                  ),
                ),
                SizedBox(height: spacing.hairline),
                Text(
                  body,
                  style: TextStyle(
                    color: _tokens.ink,
                    fontSize: _tokens.type.bodySmall,
                    height: 1.4,
                  ),
                ),
              ],
            ),
          ),
        ],
      ),
    );
  }
}
