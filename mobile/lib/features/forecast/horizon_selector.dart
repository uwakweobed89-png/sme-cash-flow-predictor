import 'package:flutter/material.dart';
import 'package:solvix/core/theme/tokens.dart';
import 'package:solvix/features/forecast/forecast_providers.dart';

const AppTokens _tokens = AppTokens.light;

/// The 7D, 14D, 30D and 90D control: the selected one is black with yellow
/// text, as in the prototype. Only the horizons the server offers appear.
class HorizonSelector extends StatelessWidget {
  const HorizonSelector({
    required this.selected,
    required this.onSelected,
    super.key,
  });

  final int selected;
  final ValueChanged<int> onSelected;

  @override
  Widget build(BuildContext context) {
    return DecoratedBox(
      decoration: BoxDecoration(
        color: _tokens.card,
        borderRadius: BorderRadius.circular(_tokens.radiusCard),
        border: Border.all(color: _tokens.ink, width: _tokens.outline),
      ),
      child: Padding(
        padding: EdgeInsets.all(_tokens.spacing.hairline),
        child: Row(
          children: [
            for (final days in forecastHorizons)
              Expanded(
                child: _Segment(
                  days: days,
                  selected: days == selected,
                  onTap: () => onSelected(days),
                ),
              ),
          ],
        ),
      ),
    );
  }
}

class _Segment extends StatelessWidget {
  const _Segment({
    required this.days,
    required this.selected,
    required this.onTap,
  });

  final int days;
  final bool selected;
  final VoidCallback onTap;

  @override
  Widget build(BuildContext context) {
    final radius = BorderRadius.circular(_tokens.radiusCard - 4);
    return Semantics(
      key: Key('horizon-$days'),
      button: true,
      selected: selected,
      label: '$days days',
      child: InkWell(
        onTap: onTap,
        borderRadius: radius,
        child: ExcludeSemantics(
          child: DecoratedBox(
            decoration: BoxDecoration(
              color: selected ? _tokens.ink : Colors.transparent,
              borderRadius: radius,
            ),
            child: SizedBox(
              height: 40,
              child: Center(
                child: Text(
                  '${days}D',
                  style: TextStyle(
                    fontWeight: FontWeight.w900,
                    color: selected ? _tokens.yellow : _tokens.ink,
                  ),
                ),
              ),
            ),
          ),
        ),
      ),
    );
  }
}
