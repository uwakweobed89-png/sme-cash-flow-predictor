import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:solvix/core/dates.dart';
import 'package:solvix/core/money.dart';
import 'package:solvix/core/theme/tokens.dart';
import 'package:solvix/features/business/business.dart';
import 'package:solvix/features/forecast/forecast_math.dart';
import 'package:solvix/features/forecast/forecast_models.dart';
import 'package:solvix/features/forecast/forecast_providers.dart';
import 'package:solvix/features/home/home_models.dart';
import 'package:solvix/features/home/home_providers.dart';
import 'package:solvix/shared/hard_widgets.dart';

const AppTokens _tokens = AppTokens.light;
const String _unavailable = 'Unavailable';
const String _none = '—';

/// What a tile shows, whatever the state of its data.
class _TileContent {
  const _TileContent(this.value, this.caption, {this.color});

  final String value;
  final String caption;
  final Color? color;
}

/// Four tiles: cash now, the forecast low, and last week's actual money in
/// and out. Each loads on its own, so one failure never blanks the others.
/// The money tiles are actuals, not a forecast split: the forecast does not
/// give money in and out separately.
class KpiTiles extends ConsumerWidget {
  const KpiTiles({required this.business, required this.horizon, super.key});

  final Business business;
  final int horizon;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final spacing = _tokens.spacing;
    final position = ref.watch(cashPositionProvider(business.id));
    final flow = ref.watch(cashFlowProvider(business.id));
    final chart = ref.watch(
      forecastChartProvider((businessId: business.id, horizon: horizon)),
    );
    final cash = _fromAsync<CashPosition>(position, (data) {
      if (data.isEmpty) return const _TileContent(_none, 'No transactions yet');
      return _TileContent(
        formatNaira(data.points.last.balanceKobo),
        'All accounts',
      );
    });
    final low = _fromAsync<ForecastChart>(chart, (data) {
      if (!data.hasForecast) {
        return const _TileContent(_none, 'Not created yet');
      }
      final point = data.forecast[lowestBandIndex(data.forecast)];
      return _TileContent(formatNaira(point.lowerKobo), formatDay(point.day));
    });
    final moneyIn = _fromAsync<CashFlow>(flow, (data) {
      if (data.isEmpty) return const _TileContent(_none, 'No transactions yet');
      return _TileContent(
        formatNairaSigned(data.periods.last.inflowKobo),
        _weekCaption,
        color: _tokens.emerald,
      );
    });
    final moneyOut = _fromAsync<CashFlow>(flow, (data) {
      if (data.isEmpty) return const _TileContent(_none, 'No transactions yet');
      return _TileContent(
        formatNaira(-data.periods.last.outflowKobo),
        _weekCaption,
        color: _tokens.alertText,
      );
    });
    return Column(
      children: [
        IntrinsicHeight(
          child: Row(
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: [
              Expanded(
                child: _KpiTile(
                  key: const Key('kpi-cash'),
                  label: 'Available cash',
                  content: cash,
                ),
              ),
              SizedBox(width: spacing.s2),
              Expanded(
                child: _KpiTile(
                  key: const Key('kpi-low'),
                  label: 'Forecast low',
                  content: low,
                  icon: Icons.south_east,
                ),
              ),
            ],
          ),
        ),
        SizedBox(height: spacing.s2),
        IntrinsicHeight(
          child: Row(
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: [
              Expanded(
                child: _KpiTile(
                  key: const Key('kpi-in'),
                  label: 'Money in',
                  content: moneyIn,
                ),
              ),
              SizedBox(width: spacing.s2),
              Expanded(
                child: _KpiTile(
                  key: const Key('kpi-out'),
                  label: 'Money out',
                  content: moneyOut,
                ),
              ),
            ],
          ),
        ),
      ],
    );
  }
}

const String _weekCaption = 'Actual, this week so far';

_TileContent _fromAsync<T>(
  AsyncValue<T> value,
  _TileContent Function(T data) ready,
) {
  return value.when(
    loading: () => const _TileContent('…', 'Loading'),
    error: (error, stack) => const _TileContent(_unavailable, ''),
    data: ready,
  );
}

class _KpiTile extends StatelessWidget {
  const _KpiTile({
    required this.label,
    required this.content,
    this.icon,
    super.key,
  });

  final String label;
  final _TileContent content;
  final IconData? icon;

  @override
  Widget build(BuildContext context) {
    final spacing = _tokens.spacing;
    return HardCard(
      padding: EdgeInsets.all(spacing.s2),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        mainAxisSize: MainAxisSize.min,
        children: [
          Row(
            children: [
              Expanded(
                child: Text(
                  label,
                  maxLines: 1,
                  overflow: TextOverflow.ellipsis,
                  style: TextStyle(
                    color: _tokens.slate,
                    fontSize: _tokens.type.bodySmall,
                    fontWeight: FontWeight.w700,
                  ),
                ),
              ),
              if (icon != null) Icon(icon, size: 18, color: _tokens.amber),
            ],
          ),
          SizedBox(height: spacing.hairline),
          FittedBox(
            fit: BoxFit.scaleDown,
            alignment: Alignment.centerLeft,
            child: Text(
              content.value,
              maxLines: 1,
              style: TextStyle(
                fontFamily: _tokens.type.figureFamily,
                fontSize: 22,
                fontWeight: FontWeight.w800,
                color: content.color ?? _tokens.ink,
              ),
            ),
          ),
          SizedBox(height: spacing.hairline),
          Text(
            content.caption,
            maxLines: 2,
            overflow: TextOverflow.ellipsis,
            style: TextStyle(color: _tokens.slate, fontSize: 12),
          ),
        ],
      ),
    );
  }
}
