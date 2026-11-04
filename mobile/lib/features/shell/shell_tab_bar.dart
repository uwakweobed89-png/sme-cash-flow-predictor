import 'package:flutter/material.dart';
import 'package:solvix/core/theme/tokens.dart';
import 'package:solvix/features/shell/count_badge.dart';

const AppTokens _tokens = AppTokens.light;

class _TabSpec {
  const _TabSpec(this.key, this.label, this.icon);

  final String key;
  final String label;
  final IconData icon;
}

const List<_TabSpec> _tabs = <_TabSpec>[
  _TabSpec('home', 'Home', Icons.home_outlined),
  _TabSpec('forecast', 'Forecast', Icons.show_chart),
  _TabSpec('simulate', 'Simulate', Icons.tune),
  _TabSpec('alerts', 'Alerts', Icons.shield_outlined),
  _TabSpec('more', 'More', Icons.more_horiz),
];

const int _alertsTab = 3;

/// The bottom bar: five tabs, the selected one a yellow pill with a black
/// outline and a hard shadow, and a red count on Alerts.
class ShellTabBar extends StatelessWidget {
  const ShellTabBar({
    required this.selectedIndex,
    required this.alertCount,
    required this.onSelected,
    this.alertsUnknown = false,
    super.key,
  });

  final int selectedIndex;
  final int alertCount;

  /// The alerts could not be checked; Alerts shows a warning mark.
  final bool alertsUnknown;
  final ValueChanged<int> onSelected;

  @override
  Widget build(BuildContext context) {
    final spacing = _tokens.spacing;
    return DecoratedBox(
      decoration: BoxDecoration(
        color: _tokens.card,
        border: Border(
          top: BorderSide(color: _tokens.ink, width: _tokens.outline),
        ),
      ),
      child: SafeArea(
        top: false,
        child: Padding(
          padding: EdgeInsets.symmetric(
            horizontal: spacing.hairline,
            vertical: spacing.hairline,
          ),
          child: Row(
            children: [
              for (var index = 0; index < _tabs.length; index++)
                Expanded(
                  child: _TabItem(
                    spec: _tabs[index],
                    selected: index == selectedIndex,
                    count: index == _alertsTab ? alertCount : 0,
                    unknown: index == _alertsTab && alertsUnknown,
                    onTap: () => onSelected(index),
                  ),
                ),
            ],
          ),
        ),
      ),
    );
  }
}

class _TabItem extends StatelessWidget {
  const _TabItem({
    required this.spec,
    required this.selected,
    required this.count,
    required this.unknown,
    required this.onTap,
  });

  final _TabSpec spec;
  final bool selected;
  final int count;
  final bool unknown;
  final VoidCallback onTap;

  @override
  Widget build(BuildContext context) {
    final spacing = _tokens.spacing;
    final spoken = count > 0
        ? '${spec.label}, $count open'
        : unknown
        ? '${spec.label}, could not check'
        : spec.label;
    final content = ExcludeSemantics(
      child: Padding(
        padding: EdgeInsets.symmetric(vertical: spacing.hairline),
        child: Column(
          mainAxisSize: MainAxisSize.min,
          children: [
            Stack(
              clipBehavior: Clip.none,
              children: [
                Icon(spec.icon, color: selected ? _tokens.ink : _tokens.slate),
                if (count > 0)
                  Positioned(
                    top: -6,
                    right: -12,
                    child: CountBadge(
                      key: const Key('tab-badge'),
                      count: count,
                    ),
                  )
                else if (unknown)
                  const Positioned(
                    top: -6,
                    right: -12,
                    child: UnknownBadge(key: Key('tab-unknown')),
                  ),
              ],
            ),
            const SizedBox(height: 2),
            Text(
              spec.label,
              maxLines: 1,
              overflow: TextOverflow.ellipsis,
              style: TextStyle(
                fontSize: _tokens.type.caption,
                fontWeight: selected ? FontWeight.w900 : FontWeight.w700,
                color: selected ? _tokens.ink : _tokens.slate,
              ),
            ),
          ],
        ),
      ),
    );
    return Semantics(
      key: Key('tab-${spec.key}'),
      button: true,
      selected: selected,
      label: spoken,
      child: InkWell(
        onTap: onTap,
        borderRadius: BorderRadius.circular(_tokens.radiusCard),
        child: selected
            ? DecoratedBox(
                key: Key('tab-pill-${spec.key}'),
                decoration: BoxDecoration(
                  color: _tokens.yellowSoft,
                  borderRadius: BorderRadius.circular(_tokens.radiusCard),
                  border: Border.all(
                    color: _tokens.ink,
                    width: _tokens.outline,
                  ),
                  boxShadow: _tokens.shadows.hard(
                    _tokens.ink,
                    _tokens.shadows.small,
                  ),
                ),
                child: content,
              )
            : content,
      ),
    );
  }
}
