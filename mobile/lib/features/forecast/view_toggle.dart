import 'package:flutter/material.dart';
import 'package:solvix/core/theme/tokens.dart';
import 'package:solvix/features/forecast/forecast_providers.dart';
import 'package:solvix/shared/hard_widgets.dart';

const AppTokens _tokens = AppTokens.light;

/// The Trajectory | Calendar switch in its own hard bar, as in the
/// prototype, with the add and Brief buttons on the right. The selected side
/// is black with yellow text.
class ViewToggle extends StatelessWidget {
  const ViewToggle({
    required this.selected,
    required this.onSelected,
    this.trailing = const <Widget>[],
    super.key,
  });

  final ForecastView selected;
  final ValueChanged<ForecastView> onSelected;
  final List<Widget> trailing;

  @override
  Widget build(BuildContext context) {
    final spacing = _tokens.spacing;
    return HardCard(
      padding: EdgeInsets.all(spacing.s1),
      child: Row(
        children: [
          Expanded(
            child: DecoratedBox(
              decoration: BoxDecoration(
                color: _tokens.tan,
                borderRadius: BorderRadius.circular(_tokens.radiusCard),
                border: Border.all(color: _tokens.hairlineBorder),
              ),
              child: Padding(
                padding: EdgeInsets.all(spacing.hairline),
                child: Row(
                  children: [
                    Expanded(
                      child: _Side(
                        id: 'trajectory',
                        label: 'Trajectory',
                        icon: Icons.show_chart,
                        selected: selected == ForecastView.trajectory,
                        onTap: () => onSelected(ForecastView.trajectory),
                      ),
                    ),
                    Expanded(
                      child: _Side(
                        id: 'calendar',
                        label: 'Calendar',
                        icon: Icons.calendar_today_outlined,
                        selected: selected == ForecastView.calendar,
                        onTap: () => onSelected(ForecastView.calendar),
                      ),
                    ),
                  ],
                ),
              ),
            ),
          ),
          for (final widget in trailing) ...[
            SizedBox(width: spacing.s1),
            widget,
          ],
        ],
      ),
    );
  }
}

class _Side extends StatelessWidget {
  const _Side({
    required this.id,
    required this.label,
    required this.icon,
    required this.selected,
    required this.onTap,
  });

  final String id;
  final String label;
  final IconData icon;
  final bool selected;
  final VoidCallback onTap;

  @override
  Widget build(BuildContext context) {
    final radius = BorderRadius.circular(_tokens.radiusCard - 4);
    final color = selected ? _tokens.yellow : _tokens.ink;
    return Semantics(
      key: Key('view-$id'),
      button: true,
      selected: selected,
      label: label,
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
              height: 44,
              child: Center(
                child: FittedBox(
                  fit: BoxFit.scaleDown,
                  child: Row(
                    mainAxisSize: MainAxisSize.min,
                    children: [
                      Icon(icon, size: 18, color: color),
                      SizedBox(width: _tokens.spacing.hairline * 2),
                      Text(
                        label,
                        style: TextStyle(
                          fontWeight: FontWeight.w900,
                          color: color,
                        ),
                      ),
                    ],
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
