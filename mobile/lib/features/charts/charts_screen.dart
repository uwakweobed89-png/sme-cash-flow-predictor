import 'package:flutter/material.dart';
import 'package:solvix/core/theme/tokens.dart';
import 'package:solvix/features/business/business.dart';
import 'package:solvix/features/home/cash_flow_section.dart';
import 'package:solvix/features/home/cash_position_card.dart';
import 'package:solvix/features/home/categories_section.dart';
import 'package:solvix/shared/soft_card.dart';

const AppTokens _tokens = AppTokens.light;

enum _ChartTab {
  position('Cash position'),
  flow('Money in and out'),
  spending('Spending');

  const _ChartTab(this.label);

  final String label;
}

/// The charts the server draws from stored data, one tab each. The forecast
/// chart lives on the Forecast tab.
class ChartsScreen extends StatefulWidget {
  const ChartsScreen({required this.business, super.key});

  final Business business;

  @override
  State<ChartsScreen> createState() => _ChartsScreenState();
}

class _ChartsScreenState extends State<ChartsScreen> {
  _ChartTab _tab = _ChartTab.position;

  @override
  Widget build(BuildContext context) {
    final spacing = _tokens.spacing;
    return ListView(
      padding: EdgeInsets.all(spacing.s2),
      children: [
        Text(
          'Charts',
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
          child: Row(
            children: [
              for (final tab in _ChartTab.values)
                Expanded(
                  child: Semantics(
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
                          child: Center(
                            child: Text(
                              tab.label,
                              textAlign: TextAlign.center,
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
        SizedBox(height: spacing.s2),
        switch (_tab) {
          _ChartTab.position => CashPositionCard(business: widget.business),
          _ChartTab.flow => CashFlowSection(business: widget.business),
          _ChartTab.spending => CategoriesSection(business: widget.business),
        },
      ],
    );
  }
}
