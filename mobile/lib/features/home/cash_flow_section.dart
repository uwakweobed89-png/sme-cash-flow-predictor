import 'package:fl_chart/fl_chart.dart';
import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:solvix/core/dates.dart';
import 'package:solvix/core/money.dart';
import 'package:solvix/core/theme/tokens.dart';
import 'package:solvix/features/business/business.dart';
import 'package:solvix/features/home/home_models.dart';
import 'package:solvix/features/home/home_providers.dart';
import 'package:solvix/shared/motion.dart';
import 'package:solvix/shared/async_view.dart';
import 'package:solvix/shared/chart_summary.dart';
import 'package:solvix/shared/soft_card.dart';

const AppTokens _tokens = AppTokens.light;
const double _chartHeight = 160;

/// Money in and out for each of the last 12 weeks.
class CashFlowSection extends ConsumerWidget {
  const CashFlowSection({required this.business, super.key});

  final Business business;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final flow = ref.watch(cashFlowProvider(business.id));
    return SoftCard(
      child: AsyncView<CashFlow>(
        value: flow,
        onRetry: () => ref.invalidate(cashFlowProvider(business.id)),
        isEmpty: (data) => data.isEmpty,
        empty: const _SectionEmpty(
          title: 'No cash flow yet',
          body: 'Weekly money in and out appears once there are transactions.',
        ),
        ready: (data) => _FlowChart(flow: data),
      ),
    );
  }
}

class _FlowChart extends StatelessWidget {
  const _FlowChart({required this.flow});

  final CashFlow flow;

  @override
  Widget build(BuildContext context) {
    final spacing = _tokens.spacing;
    final periods = flow.periods;
    final latest = periods.last;
    final summary =
        'Weekly cash flow. Week of ${formatDay(latest.start)}: '
        'money in ${formatNaira(latest.inflowKobo)}, '
        'money out ${formatNaira(latest.outflowKobo)}, '
        'net ${formatNaira(latest.netKobo)}.';
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      mainAxisSize: MainAxisSize.min,
      children: [
        Text(
          'Cash flow by week',
          style: Theme.of(context).textTheme.titleMedium
              ?.copyWith(fontWeight: FontWeight.w900),
        ),
        SizedBox(height: spacing.s1),
        Semantics(
          label: summary,
          image: true,
          excludeSemantics: true,
          child: SizedBox(
            key: const Key('cash-flow-chart'),
            height: _chartHeight,
            child: BarChart(
              duration: chartAnimationDuration(context),
              BarChartData(
                gridData: const FlGridData(show: false),
                titlesData: const FlTitlesData(show: false),
                borderData: FlBorderData(show: false),
                barTouchData: BarTouchData(enabled: false),
                barGroups: [
                  for (var index = 0; index < periods.length; index++)
                    BarChartGroupData(
                      x: index,
                      barsSpace: 2,
                      barRods: [
                        BarChartRodData(
                          toY: plotValue(periods[index].inflowKobo),
                          color: _tokens.emerald,
                          width: 6,
                        ),
                        BarChartRodData(
                          toY: plotValue(periods[index].outflowKobo),
                          color: _tokens.alert,
                          width: 6,
                        ),
                      ],
                    ),
                ],
              ),
            ),
          ),
        ),
        SizedBox(height: spacing.s1),
        Text(
          'Week of ${formatDay(latest.start)}',
          style: TextStyle(color: _tokens.slate, fontSize: 14),
        ),
        _FlowRow(label: 'Money in', kobo: latest.inflowKobo),
        _FlowRow(label: 'Money out', kobo: latest.outflowKobo),
        _FlowRow(label: 'Net', kobo: latest.netKobo, bold: true),
      ],
    );
  }
}

class _FlowRow extends StatelessWidget {
  const _FlowRow({required this.label, required this.kobo, this.bold = false});

  final String label;
  final int kobo;
  final bool bold;

  @override
  Widget build(BuildContext context) {
    final weight = bold ? FontWeight.w800 : FontWeight.w600;
    return Padding(
      padding: EdgeInsets.only(top: _tokens.spacing.hairline),
      child: Row(
        mainAxisAlignment: MainAxisAlignment.spaceBetween,
        children: [
          Text(label, style: TextStyle(fontWeight: weight)),
          Text(
            formatNaira(kobo),
            style: TextStyle(
              fontFamily: _tokens.type.figureFamily,
              fontWeight: weight,
            ),
          ),
        ],
      ),
    );
  }
}

class _SectionEmpty extends StatelessWidget {
  const _SectionEmpty({required this.title, required this.body});

  final String title;
  final String body;

  @override
  Widget build(BuildContext context) {
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      mainAxisSize: MainAxisSize.min,
      children: [
        Text(
          title,
          style: Theme.of(context).textTheme.titleMedium
              ?.copyWith(fontWeight: FontWeight.w900),
        ),
        SizedBox(height: _tokens.spacing.hairline),
        Text(body, style: TextStyle(color: _tokens.slate)),
      ],
    );
  }
}
