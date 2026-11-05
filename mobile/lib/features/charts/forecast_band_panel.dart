import 'package:fl_chart/fl_chart.dart';
import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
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

const AppTokens _tokens = AppTokens.light;
const int _bandHorizon = 30;
const double _chartHeight = 180;
const double _swatch = 12;

/// The stored forecast with its likely range and the reserve line, in the
/// charts page. It shows the latest stored run and never starts one.
class ForecastBandPanel extends ConsumerWidget {
  const ForecastBandPanel({required this.business, super.key});

  final Business business;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final key = (businessId: business.id, horizon: _bandHorizon);
    final chart = ref.watch(forecastChartProvider(key));
    final spacing = _tokens.spacing;
    return SoftCard(
      padding: EdgeInsets.all(spacing.s2),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Text(
            'Forecast and band, next $_bandHorizon days',
            style: TextStyle(
              fontWeight: FontWeight.w800,
              fontSize: _tokens.type.body,
            ),
          ),
          SizedBox(height: spacing.s1),
          const ExperimentalBadge(),
          SizedBox(height: spacing.s2),
          AsyncView<ForecastChart>(
            value: chart,
            onRetry: () => ref.invalidate(forecastChartProvider(key)),
            ready: (data) => data.hasForecast
                ? _Body(chart: data)
                : Text(
                    'No forecast yet. Open the Forecast tab to create one.',
                    style: TextStyle(
                      color: _tokens.slate,
                      fontSize: _tokens.type.body,
                    ),
                  ),
          ),
        ],
      ),
    );
  }
}

class _Body extends StatelessWidget {
  const _Body({required this.chart});

  final ForecastChart chart;

  @override
  Widget build(BuildContext context) {
    final spacing = _tokens.spacing;
    final lowest = chart.forecast[dipIndex(chart.forecast)].medianKobo;
    final summary =
        'Forecast for the next $_bandHorizon days with its likely range. '
        'Lowest middle estimate ${formatNaira(lowest)}. Operating reserve '
        '${formatNaira(chart.reserveKobo)}.';
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        Semantics(
          label: summary,
          image: true,
          excludeSemantics: true,
          child: SizedBox(
            key: const Key('band-chart'),
            height: _chartHeight,
            child: LineChart(
              forecastLineData(chart),
              duration: chartAnimationDuration(context),
            ),
          ),
        ),
        SizedBox(height: spacing.s1),
        Wrap(
          spacing: spacing.s2,
          runSpacing: spacing.hairline,
          children: [
            _Legend(color: _tokens.ink, label: 'Actual'),
            _Legend(color: _tokens.sapphire, label: 'Forecast'),
            _Legend(
              color: _tokens.sapphire.withValues(alpha: 0.3),
              label: 'Likely range',
            ),
            _Legend(color: _tokens.alert, label: 'Reserve floor'),
          ],
        ),
        SizedBox(height: spacing.s2),
        _Figure(
          label: 'Lowest point, middle estimate',
          value: formatNaira(lowest),
        ),
        SizedBox(height: spacing.s1),
        _Figure(
          label: 'Operating reserve',
          value: formatNaira(chart.reserveKobo),
        ),
      ],
    );
  }
}

class _Legend extends StatelessWidget {
  const _Legend({required this.color, required this.label});

  final Color color;
  final String label;

  @override
  Widget build(BuildContext context) {
    return Row(
      mainAxisSize: MainAxisSize.min,
      children: [
        ExcludeSemantics(
          child: DecoratedBox(
            decoration: BoxDecoration(color: color, shape: BoxShape.circle),
            child: const SizedBox(width: _swatch, height: _swatch),
          ),
        ),
        SizedBox(width: _tokens.spacing.hairline),
        Text(
          label,
          style: TextStyle(
            color: _tokens.slate,
            fontSize: _tokens.type.caption,
            fontWeight: FontWeight.w700,
          ),
        ),
      ],
    );
  }
}

class _Figure extends StatelessWidget {
  const _Figure({required this.label, required this.value});

  final String label;
  final String value;

  @override
  Widget build(BuildContext context) {
    return Row(
      mainAxisAlignment: MainAxisAlignment.spaceBetween,
      children: [
        Flexible(
          child: Text(
            label,
            style: TextStyle(
              color: _tokens.slate,
              fontSize: _tokens.type.bodySmall,
            ),
          ),
        ),
        SizedBox(width: _tokens.spacing.s1),
        Text(
          value,
          style: TextStyle(
            fontFamily: _tokens.type.figureFamily,
            fontWeight: FontWeight.w800,
            fontSize: _tokens.type.body,
          ),
        ),
      ],
    );
  }
}
