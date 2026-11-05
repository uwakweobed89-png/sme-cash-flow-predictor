import 'package:fl_chart/fl_chart.dart';
import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:solvix/core/api/api_client.dart';
import 'package:solvix/core/dates.dart';
import 'package:solvix/core/money.dart';
import 'package:solvix/core/theme/tokens.dart';
import 'package:solvix/features/auth/auth_providers.dart';
import 'package:solvix/features/business/business.dart';
import 'package:solvix/features/forecast/calendar_view.dart';
import 'package:solvix/features/forecast/day_explorer.dart';
import 'package:solvix/features/forecast/experimental_badge.dart';
import 'package:solvix/features/forecast/forecast_actions.dart';
import 'package:solvix/features/forecast/forecast_math.dart';
import 'package:solvix/features/forecast/forecast_models.dart';
import 'package:solvix/features/forecast/forecast_providers.dart';
import 'package:solvix/features/forecast/horizon_selector.dart';
import 'package:solvix/features/forecast/kpi_tiles.dart';
import 'package:solvix/features/forecast/runway_banner.dart';
import 'package:solvix/features/forecast/view_toggle.dart';
import 'package:solvix/features/shell/shell_header.dart';
import 'package:solvix/shared/motion.dart';
import 'package:solvix/shared/async_view.dart';
import 'package:solvix/shared/chart_summary.dart';
import 'package:solvix/shared/hard_widgets.dart';

const AppTokens _tokens = AppTokens.light;
const double _chartHeight = 220;
const double _chartPadding = 0.08;
const int _backtestNeedsWeeks = 8;
const String _viewerMessage =
    'Your role can view forecasts but not create them.';

/// The forecast for the selected business: horizon picker, the band chart,
/// and the action that creates or updates the stored forecast.
class ForecastScreen extends ConsumerWidget {
  const ForecastScreen({required this.business, super.key});

  final Business business;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final spacing = _tokens.spacing;
    final horizon = ref.watch(forecastHorizonProvider);
    final view = ref.watch(forecastViewProvider);
    final key = (businessId: business.id, horizon: horizon);
    final chart = ref.watch(forecastChartProvider(key));
    return RefreshIndicator(
      onRefresh: () async {
        ref.invalidate(forecastChartProvider(key));
        await ref
            .read(forecastChartProvider(key).future)
            .catchError(
              (Object _) => const ForecastChart(
                hasForecast: false,
                staleDays: 0,
                reserveKobo: 0,
                firstBreachDay: null,
                actual: [],
                forecast: [],
              ),
            );
      },
      child: ListView(
        padding: EdgeInsets.all(spacing.s2),
        children: [
          ShellHeader(business: business),
          if (chart.value case final data?) ...[
            RunwayBanner(chart: data, horizon: horizon),
            SizedBox(height: spacing.s2),
          ],
          KpiTiles(business: business, horizon: horizon),
          SizedBox(height: spacing.s2),
          ViewToggle(
            selected: view,
            onSelected: (next) =>
                ref.read(forecastViewProvider.notifier).select(next),
            trailing: [
              const AddEntryButton(),
              BriefButton(business: business),
            ],
          ),
          SizedBox(height: spacing.s2),
          if (view == ForecastView.calendar)
            AsyncView<ForecastChart>(
              value: chart,
              onRetry: () => ref.invalidate(forecastChartProvider(key)),
              ready: (data) => data.hasForecast
                  ? CalendarView(chart: data, businessId: business.id)
                  : HardCard(
                      child: _NoForecast(business: business, horizon: horizon),
                    ),
            )
          else
            HardCard(
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.stretch,
                mainAxisSize: MainAxisSize.min,
                children: [
                  _HorizonHeader(
                    selected: horizon,
                    onSelected: (days) =>
                        ref.read(forecastHorizonProvider.notifier).select(days),
                  ),
                  SizedBox(height: spacing.s2),
                  AsyncView<ForecastChart>(
                    value: chart,
                    onRetry: () => ref.invalidate(forecastChartProvider(key)),
                    ready: (data) => data.hasForecast
                        ? _ForecastBody(
                            business: business,
                            horizon: horizon,
                            chart: data,
                          )
                        : _NoForecast(business: business, horizon: horizon),
                  ),
                ],
              ),
            ),
        ],
      ),
    );
  }
}

/// FORECAST HORIZON with the Experimental label where the prototype has its
/// yellow chip, the planning-window line and the horizon switch (beside the
/// title on a wide screen, below it on a narrow one).
class _HorizonHeader extends StatelessWidget {
  const _HorizonHeader({required this.selected, required this.onSelected});

  final int selected;
  final ValueChanged<int> onSelected;

  static const double _sideBySideWidth = 420;
  static const double _selectorWidth = 200;

  @override
  Widget build(BuildContext context) {
    final spacing = _tokens.spacing;
    final title = Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        Wrap(
          spacing: spacing.s1,
          runSpacing: spacing.hairline,
          crossAxisAlignment: WrapCrossAlignment.center,
          children: [
            Text(
              'FORECAST HORIZON',
              style: TextStyle(
                fontWeight: FontWeight.w900,
                fontSize: _tokens.type.bodySmall,
              ),
            ),
            const ExperimentalBadge(),
          ],
        ),
        SizedBox(height: spacing.hairline),
        Text(
          'Select your planning window to project runway',
          style: TextStyle(color: _tokens.slate, fontSize: 14),
        ),
      ],
    );
    final selector = HorizonSelector(
      selected: selected,
      onSelected: onSelected,
    );
    return LayoutBuilder(
      builder: (context, constraints) {
        if (constraints.maxWidth >= _sideBySideWidth) {
          return Row(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Expanded(child: title),
              SizedBox(width: spacing.s1),
              SizedBox(width: _selectorWidth, child: selector),
            ],
          );
        }
        return Column(
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: [
            title,
            SizedBox(height: spacing.s1),
            selector,
          ],
        );
      },
    );
  }
}

class _NoForecast extends StatelessWidget {
  const _NoForecast({required this.business, required this.horizon});

  final Business business;
  final int horizon;

  @override
  Widget build(BuildContext context) {
    final spacing = _tokens.spacing;
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      mainAxisSize: MainAxisSize.min,
      children: [
        Text(
          'No forecast yet',
          style: Theme.of(context).textTheme.titleLarge
              ?.copyWith(fontWeight: FontWeight.w900),
        ),
        SizedBox(height: spacing.s1),
        Text(
          'Create one from this business\'s recent activity. It looks '
          '$horizon days ahead.',
          style: TextStyle(color: _tokens.slate, fontSize: 16, height: 1.5),
        ),
        SizedBox(height: spacing.s2),
        _ForecastAction(
          business: business,
          horizon: horizon,
          label: 'Create forecast',
        ),
      ],
    );
  }
}

class _ForecastBody extends StatefulWidget {
  const _ForecastBody({
    required this.business,
    required this.horizon,
    required this.chart,
  });

  final Business business;
  final int horizon;
  final ForecastChart chart;

  @override
  State<_ForecastBody> createState() => _ForecastBodyState();
}

class _ForecastBodyState extends State<_ForecastBody> {
  /// The day the user picked, or null to start on the dip.
  int? _picked;

  @override
  void didUpdateWidget(_ForecastBody oldWidget) {
    super.didUpdateWidget(oldWidget);
    if (!_samePoints(oldWidget.chart, widget.chart)) _picked = null;
  }

  bool _samePoints(ForecastChart a, ForecastChart b) =>
      a.forecast.length == b.forecast.length &&
      a.forecast.first.day == b.forecast.first.day &&
      a.forecast.last.medianKobo == b.forecast.last.medianKobo;

  int get _selected {
    final points = widget.chart.forecast;
    return (_picked ?? dipIndex(points)).clamp(0, points.length - 1);
  }

  @override
  Widget build(BuildContext context) {
    final spacing = _tokens.spacing;
    final chart = widget.chart;
    final last = chart.forecast.last;
    final summary =
        'Forecast chart, experimental. On ${formatDay(last.day)} the middle '
        'estimate is ${formatNaira(last.medianKobo)}, within a band from '
        '${formatNaira(last.lowerKobo)} to ${formatNaira(last.upperKobo)}. '
        'Your reserve is ${formatNaira(chart.reserveKobo)}.';
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      mainAxisSize: MainAxisSize.min,
      children: [
        if (chart.staleDays > 0) ...[
          Text(
            chart.staleDays == 1
                ? 'Forecast is 1 day old'
                : 'Forecast is ${chart.staleDays} days old',
            style: const TextStyle(fontWeight: FontWeight.w800),
          ),
          SizedBox(height: spacing.s1),
        ],
        DayExplorer(
          chart: chart,
          selected: _selected,
          onSelected: (index) => setState(() => _picked = index),
        ),
        SizedBox(height: spacing.s2),
        Semantics(
          label: summary,
          image: true,
          excludeSemantics: true,
          child: SizedBox(
            key: const Key('forecast-chart'),
            height: _chartHeight,
            child: LineChart(
              _chartData(chart, _selected),
              duration: chartAnimationDuration(context),
            ),
          ),
        ),
        SizedBox(height: spacing.s1),
        Text(
          'Operating reserve ${formatNaira(chart.reserveKobo)}',
          style: TextStyle(color: _tokens.slate, fontSize: 14),
        ),
        if (chart.staleDays > 0) ...[
          SizedBox(height: spacing.s2),
          _ForecastAction(
            business: widget.business,
            horizon: widget.horizon,
            label: 'Update forecast',
          ),
        ],
      ],
    );
  }

  LineChartData _chartData(ForecastChart chart, int selected) {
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
        verticalLines: [
          VerticalLine(
            x: (actualCount + selected).toDouble(),
            color: _tokens.ink,
            strokeWidth: 1,
            dashArray: const [4, 4],
          ),
        ],
        horizontalLines: [
          HorizontalLine(
            y: plotValue(chart.reserveKobo),
            color: _tokens.alert,
            strokeWidth: 2,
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
          dotData: const FlDotData(show: false),
        ),
        LineChartBarData(
          spots: forecastSpots((point) => point.lowerKobo),
          color: _tokens.sapphire.withValues(alpha: 0.4),
          barWidth: 1,
          dotData: const FlDotData(show: false),
        ),
        LineChartBarData(
          spots: forecastSpots((point) => point.upperKobo),
          color: _tokens.sapphire.withValues(alpha: 0.4),
          barWidth: 1,
          dotData: const FlDotData(show: false),
        ),
      ],
      betweenBarsData: [
        BetweenBarsData(
          fromIndex: 2,
          toIndex: 3,
          color: _tokens.sapphire.withValues(alpha: 0.18),
        ),
      ],
    );
  }
}

/// Creates (or updates) the stored forecast for the horizon, then reloads
/// the chart. Wording for each failure is fixed; server text is not shown.
class _ForecastAction extends ConsumerStatefulWidget {
  const _ForecastAction({
    required this.business,
    required this.horizon,
    required this.label,
  });

  final Business business;
  final int horizon;
  final String label;

  @override
  ConsumerState<_ForecastAction> createState() => _ForecastActionState();
}

class _ForecastActionState extends ConsumerState<_ForecastAction> {
  bool _busy = false;
  bool _forbidden = false;
  String? _error;

  Future<void> _run() async {
    if (_busy) return;
    setState(() {
      _busy = true;
      _error = null;
    });
    // The container outlives this widget, so the answer can still be applied
    // after the user has left the screen.
    final container = ProviderScope.containerOf(context);
    final business = widget.business;
    final horizon = widget.horizon;
    try {
      await container
          .read(apiClientProvider)
          .post(
            '/businesses/${business.id}/forecasts',
            body: <String, Object?>{'horizon_days': horizon},
          );
      container.invalidate(
        forecastChartProvider((businessId: business.id, horizon: horizon)),
      );
    } on ApiException catch (error) {
      if (!mounted) return;
      setState(() {
        _forbidden = error.isForbidden;
        _error = _messageFor(error);
      });
    } on NetworkException {
      if (mounted) setState(() => _error = NetworkException.message);
    } finally {
      if (mounted) setState(() => _busy = false);
    }
  }

  String _messageFor(ApiException error) {
    if (error.isForbidden) return _viewerMessage;
    if (error.status == 422) {
      return 'Not enough recent activity yet: needs $_backtestNeedsWeeks '
          'weeks of data.';
    }
    if (error.status == 409) {
      return 'This business has reached its limit of stored forecasts. '
          'Try again later.';
    }
    if (error.isRateLimited) {
      final wait = error.retryAfter;
      if (wait == null) return 'Try again in a moment.';
      final seconds = (wait.inMilliseconds / 1000).ceil().clamp(1, 86400);
      return seconds == 1
          ? 'Try again in 1 second.'
          : 'Try again in $seconds seconds.';
    }
    return 'Could not create the forecast. Try again.';
  }

  @override
  Widget build(BuildContext context) {
    final spacing = _tokens.spacing;
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      mainAxisSize: MainAxisSize.min,
      children: [
        if (_error != null) ...[
          Semantics(
            liveRegion: true,
            child: Text(
              _error!,
              style: const TextStyle(
                fontWeight: FontWeight.w700,
                color: Color(0xFF881337),
              ),
            ),
          ),
          SizedBox(height: spacing.s1),
        ],
        HardButton(
          label: _busy ? 'Creating the forecast' : widget.label,
          variant: HardButtonVariant.highlight,
          onPressed: (_busy || _forbidden) ? null : _run,
        ),
      ],
    );
  }
}
