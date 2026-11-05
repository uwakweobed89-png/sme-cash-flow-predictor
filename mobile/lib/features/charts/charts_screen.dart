import 'package:flutter/material.dart';
import 'package:solvix/core/theme/tokens.dart';
import 'package:solvix/features/business/business.dart';
import 'package:solvix/features/charts/accuracy_panel.dart';
import 'package:solvix/features/charts/forecast_band_panel.dart';
import 'package:solvix/features/home/cash_flow_section.dart';
import 'package:solvix/features/home/cash_position_card.dart';
import 'package:solvix/features/home/categories_section.dart';
import 'package:solvix/shared/soft_card.dart';

const AppTokens _tokens = AppTokens.light;

enum _ChartTab {
  band('Forecast & band'),
  position('Cash position'),
  flow('Money in and out'),
  spending('Spending'),
  accuracy('Accuracy');

  const _ChartTab(this.label);

  final String label;
}

/// The charts the server draws from stored data, one tab each. The full
/// forecast screen lives on the Forecast tab.
class ChartsScreen extends StatefulWidget {
  const ChartsScreen({required this.business, super.key});

  final Business business;

  @override
  State<ChartsScreen> createState() => _ChartsScreenState();
}

class _ChartsScreenState extends State<ChartsScreen> {
  _ChartTab _tab = _ChartTab.band;

  @override
  Widget build(BuildContext context) {
    final spacing = _tokens.spacing;
    return ListView(
      padding: EdgeInsets.all(spacing.s2),
      children: [
        Text(
          'Pre-shaped visualizations',
          style: Theme.of(context).textTheme.headlineSmall
              ?.copyWith(fontWeight: FontWeight.w900),
        ),
        SizedBox(height: spacing.hairline),
        Text(
          'Drawn from your stored data. Forecasts are experimental.',
          style: TextStyle(color: _tokens.slate),
        ),
        SizedBox(height: spacing.s2),
        SoftCard(
          padding: EdgeInsets.all(spacing.hairline),
          fill: _tokens.blueTint,
          child: SingleChildScrollView(
            scrollDirection: Axis.horizontal,
            child: Row(
              children: [
                for (final tab in _ChartTab.values)
                  Semantics(
                    button: true,
                    selected: tab == _tab,
                    label: tab.label,
                    excludeSemantics: true,
                    child: InkWell(
                      borderRadius: BorderRadius.circular(spacing.s1),
                      onTap: () => setState(() => _tab = tab),
                      child: ConstrainedBox(
                        constraints: const BoxConstraints(minHeight: 48),
                        child: DecoratedBox(
                          decoration: BoxDecoration(
                            color: tab == _tab
                                ? _tokens.yellowSoft
                                : Colors.transparent,
                            borderRadius: BorderRadius.circular(spacing.s1),
                          ),
                          child: Padding(
                            padding: EdgeInsets.symmetric(
                              horizontal: spacing.s2,
                            ),
                            child: Center(
                              child: Text(
                                tab.label,
                                style: const TextStyle(
                                  fontWeight: FontWeight.w800,
                                  fontSize: 13,
                                ),
                              ),
                            ),
                          ),
                        ),
                      ),
                    ),
                  ),
              ],
            ),
          ),
        ),
        SizedBox(height: spacing.s2),
        switch (_tab) {
          _ChartTab.band => ForecastBandPanel(business: widget.business),
          _ChartTab.position => CashPositionCard(business: widget.business),
          _ChartTab.flow => CashFlowSection(business: widget.business),
          _ChartTab.spending => CategoriesSection(business: widget.business),
          _ChartTab.accuracy => AccuracyPanel(business: widget.business),
        },
      ],
    );
  }
}
