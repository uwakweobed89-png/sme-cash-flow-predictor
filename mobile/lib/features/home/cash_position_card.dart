import 'package:fl_chart/fl_chart.dart';
import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:solvix/core/api/api_client.dart';
import 'package:solvix/core/money.dart';
import 'package:solvix/core/theme/tokens.dart';
import 'package:solvix/features/business/business.dart';
import 'package:solvix/features/business/business_gate.dart';
import 'package:solvix/features/business/business_providers.dart';
import 'package:solvix/features/home/home_models.dart';
import 'package:solvix/features/home/home_providers.dart';
import 'package:solvix/shared/motion.dart';
import 'package:solvix/shared/async_view.dart';
import 'package:solvix/shared/chart_summary.dart';
import 'package:solvix/shared/hard_widgets.dart';
import 'package:solvix/shared/soft_card.dart';

const AppTokens _tokens = AppTokens.light;
const double _chartHeight = 160;
const String _chartSubject = 'Cash balance over time';

/// The latest balance and the 90 day line for [business].
class CashPositionCard extends ConsumerWidget {
  const CashPositionCard({required this.business, super.key});

  final Business business;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final position = ref.watch(cashPositionProvider(business.id));
    return SoftCard(
      padding: EdgeInsets.all(_tokens.spacing.s2),
      child: AsyncView<CashPosition>(
        value: position,
        onRetry: () => ref.invalidate(cashPositionProvider(business.id)),
        isEmpty: (data) => data.isEmpty,
        empty: const EmptyCashPosition(),
        ready: (data) => _PositionChart(position: data),
      ),
    );
  }
}

class _PositionChart extends StatelessWidget {
  const _PositionChart({required this.position});

  final CashPosition position;

  @override
  Widget build(BuildContext context) {
    final spacing = _tokens.spacing;
    final points = position.points;
    final latest = points.last;
    final summary = balanceSummary(
      subject: _chartSubject,
      latestKobo: latest.balanceKobo,
      firstDay: points.first.day,
      latestDay: latest.day,
    );
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      mainAxisSize: MainAxisSize.min,
      children: [
        Text(
          'Cash balance',
          style: TextStyle(
            color: _tokens.slate,
            fontSize: _tokens.type.bodySmall,
            fontWeight: FontWeight.w700,
          ),
        ),
        SizedBox(height: spacing.hairline),
        Text(
          formatNaira(latest.balanceKobo),
          style: TextStyle(
            fontFamily: _tokens.type.figureFamily,
            fontSize: _tokens.type.balance,
            fontWeight: FontWeight.w800,
            color: _tokens.ink,
          ),
        ),
        SizedBox(height: spacing.s2),
        Semantics(
          label: summary,
          image: true,
          excludeSemantics: true,
          child: SizedBox(
            key: const Key('cash-position-chart'),
            height: _chartHeight,
            child: LineChart(
              duration: chartAnimationDuration(context),
              LineChartData(
                minY: _minY(points),
                gridData: const FlGridData(show: false),
                titlesData: const FlTitlesData(show: false),
                borderData: FlBorderData(show: false),
                lineTouchData: const LineTouchData(enabled: false),
                lineBarsData: [
                  LineChartBarData(
                    spots: [
                      for (var index = 0; index < points.length; index++)
                        FlSpot(
                          index.toDouble(),
                          plotValue(points[index].balanceKobo),
                        ),
                    ],
                    color: _tokens.ink,
                    barWidth: _tokens.outline,
                    isCurved: false,
                    dotData: const FlDotData(show: false),
                  ),
                ],
              ),
            ),
          ),
        ),
      ],
    );
  }

  /// Keeps the line off the bottom edge and draws a zero line's worth of
  /// room below a negative balance.
  double? _minY(List<DayBalance> points) {
    final lowest = points
        .map((point) => point.balanceKobo)
        .reduce((a, b) => a < b ? a : b);
    return lowest < 0 ? plotValue(lowest) : 0;
  }
}

/// The invitation shown when a business has no transactions yet.
class EmptyCashPosition extends ConsumerStatefulWidget {
  const EmptyCashPosition({super.key});

  @override
  ConsumerState<EmptyCashPosition> createState() => _EmptyCashPositionState();
}

class _EmptyCashPositionState extends ConsumerState<EmptyCashPosition> {
  bool _busy = false;
  String? _error;

  Future<void> _createDemo() async {
    if (_busy) return;
    setState(() {
      _busy = true;
      _error = null;
    });
    // The container outlives this widget, so the answer can still be applied
    // after the user has left the screen.
    final container = ProviderScope.containerOf(context);
    try {
      final created = await container
          .read(businessRepositoryProvider)
          .createDemoBusiness();
      container.read(selectedBusinessIdProvider.notifier).select(created.id);
      container.invalidate(businessesProvider);
    } on ApiException catch (error) {
      if (mounted) setState(() => _error = demoBusinessErrorMessage(error));
    } on NetworkException {
      if (mounted) setState(() => _error = NetworkException.message);
    } finally {
      if (mounted) setState(() => _busy = false);
    }
  }

  @override
  Widget build(BuildContext context) {
    final spacing = _tokens.spacing;
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      mainAxisSize: MainAxisSize.min,
      children: [
        Text(
          'No transactions yet',
          style: Theme.of(context).textTheme.titleLarge
              ?.copyWith(fontWeight: FontWeight.w900),
        ),
        SizedBox(height: spacing.s1),
        Text(
          'Your cash balance appears here once this business has '
          'transactions. To look around first, try the demo business.',
          style: TextStyle(color: _tokens.slate, fontSize: 16, height: 1.5),
        ),
        if (_error != null) ...[
          SizedBox(height: spacing.s1),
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
        ],
        SizedBox(height: spacing.s2),
        HardButton(
          label: _busy ? 'Creating the demo business' : 'Try the demo business',
          variant: HardButtonVariant.highlight,
          onPressed: _busy ? null : _createDemo,
        ),
      ],
    );
  }
}
