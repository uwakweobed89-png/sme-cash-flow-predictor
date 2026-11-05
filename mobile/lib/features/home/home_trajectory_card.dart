import 'package:fl_chart/fl_chart.dart';
import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:solvix/core/dates.dart';
import 'package:solvix/core/money.dart';
import 'package:solvix/core/theme/tokens.dart';
import 'package:solvix/features/business/business.dart';
import 'package:solvix/features/forecast/experimental_badge.dart';
import 'package:solvix/features/forecast/forecast_line_data.dart';
import 'package:solvix/features/forecast/forecast_math.dart';
import 'package:solvix/features/forecast/forecast_models.dart';
import 'package:solvix/features/forecast/forecast_providers.dart';
import 'package:solvix/shared/async_view.dart';
import 'package:solvix/shared/motion.dart';
import 'package:solvix/shared/soft_card.dart';
import 'package:solvix/shared/tone_chip.dart';

const AppTokens _tokens = AppTokens.light;

/// The preview shows 30 days: the server offers 7, 14, 30 and 90.
const int homePreviewHorizon = 30;
const double _chartHeight = 96;
const double _linkMinHeight = 48;

/// A small forecast chart for Home with a link to the Forecast tab. It shows
/// the stored forecast only; it never starts one.
class HomeTrajectoryCard extends ConsumerWidget {
  const HomeTrajectoryCard({
    required this.business,
    required this.onViewFull,
    super.key,
  });

  final Business business;
  final VoidCallback onViewFull;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final key = (businessId: business.id, horizon: homePreviewHorizon);
    final chart = ref.watch(forecastChartProvider(key));
    final spacing = _tokens.spacing;
    return SoftCard(
      padding: EdgeInsets.all(spacing.s2),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Row(
            children: [
              Icon(Icons.show_chart, color: _tokens.sapphire),
              SizedBox(width: spacing.s1),
              Expanded(
                child: Text(
                  '$homePreviewHorizon-day trajectory preview',
                  style: TextStyle(
                    fontWeight: FontWeight.w800,
                    fontSize: _tokens.type.body,
                  ),
                ),
              ),
              Semantics(
                button: true,
                label: 'View the full forecast',
                excludeSemantics: true,
                onTap: onViewFull,
                child: InkWell(
                  onTap: onViewFull,
                  borderRadius: BorderRadius.circular(spacing.s1),
                  child: ConstrainedBox(
                    constraints: const BoxConstraints(
                      minHeight: _linkMinHeight,
                      minWidth: _linkMinHeight,
                    ),
                    child: Center(
                      child: Text(
                        'View full',
                        style: TextStyle(
                          color: _tokens.sapphire,
                          fontWeight: FontWeight.w800,
                          fontSize: _tokens.type.bodySmall,
                        ),
                      ),
                    ),
                  ),
                ),
              ),
            ],
          ),
          Text(
            'Actuals solid, forecast dashed, likely range shaded',
            style: TextStyle(
              color: _tokens.slate,
              fontSize: _tokens.type.caption,
            ),
          ),
          SizedBox(height: spacing.s1),
          const ExperimentalBadge(),
          SizedBox(height: spacing.s1),
          AsyncView<ForecastChart>(
            value: chart,
            onRetry: () => ref.invalidate(forecastChartProvider(key)),
            ready: (data) => data.hasForecast
                ? _Preview(chart: data)
                : const _NoForecast(),
          ),
        ],
      ),
    );
  }
}

class _NoForecast extends StatelessWidget {
  const _NoForecast();

  @override
  Widget build(BuildContext context) {
    return Text(
      'No forecast yet. Open Forecast to create one.',
      style: TextStyle(color: _tokens.slate, fontSize: _tokens.type.body),
    );
  }
}

class _Preview extends StatelessWidget {
  const _Preview({required this.chart});

  final ForecastChart chart;

  @override
  Widget build(BuildContext context) {
    final spacing = _tokens.spacing;
    final lowest = chart.forecast[dipIndex(chart.forecast)].medianKobo;
    final summary =
        'Forecast for the next $homePreviewHorizon days. Lowest middle '
        'estimate ${formatNaira(lowest)}. Operating reserve '
        '${formatNaira(chart.reserveKobo)}.';
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        Semantics(
          label: summary,
          image: true,
          excludeSemantics: true,
          child: SizedBox(
            key: const Key('home-trajectory-chart'),
            height: _chartHeight,
            child: LineChart(
              forecastLineData(chart),
              duration: chartAnimationDuration(context),
            ),
          ),
        ),
        SizedBox(height: spacing.s1),
        Wrap(
          alignment: WrapAlignment.spaceBetween,
          crossAxisAlignment: WrapCrossAlignment.center,
          spacing: spacing.s1,
          runSpacing: spacing.hairline,
          children: [
            Text.rich(
              TextSpan(
                children: [
                  TextSpan(
                    text: 'LOWEST POINT ',
                    style: TextStyle(
                      color: _tokens.slateLight,
                      fontSize: _tokens.type.caption,
                      fontWeight: FontWeight.w700,
                    ),
                  ),
                  TextSpan(
                    text: formatNaira(lowest),
                    style: TextStyle(
                      fontFamily: _tokens.type.figureFamily,
                      fontWeight: FontWeight.w800,
                      fontSize: _tokens.type.bodySmall,
                    ),
                  ),
                ],
              ),
            ),
            _statusChip(chart),
          ],
        ),
      ],
    );
  }

  Widget _statusChip(ForecastChart chart) {
    final breach = chart.firstBreachDay;
    if (breach != null) {
      return ToneChip(
        label: 'Below reserve on ${formatDay(breach)}',
        tone: ChipTone.red,
        icon: Icons.warning_amber_rounded,
      );
    }
    if (chart.staleDays > 0) {
      return ToneChip(
        label:
            'Forecast is ${chart.staleDays} '
            '${chart.staleDays == 1 ? 'day' : 'days'} old',
        tone: ChipTone.grey,
        icon: Icons.history,
      );
    }
    return const ToneChip(
      label: 'Above reserve for $homePreviewHorizon days',
      tone: ChipTone.green,
      icon: Icons.check_circle_outline,
    );
  }
}
