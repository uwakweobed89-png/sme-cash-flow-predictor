import 'package:flutter/material.dart';
import 'package:solvix/core/dates.dart';
import 'package:solvix/core/money.dart';
import 'package:solvix/core/theme/tokens.dart';
import 'package:solvix/features/forecast/day_explorer.dart';
import 'package:solvix/features/forecast/forecast_math.dart';
import 'package:solvix/features/forecast/forecast_models.dart';

const AppTokens _tokens = AppTokens.light;
const int _columns = 7;
const List<String> _months = <String>[
  'Jan',
  'Feb',
  'Mar',
  'Apr',
  'May',
  'Jun',
  'Jul',
  'Aug',
  'Sep',
  'Oct',
  'Nov',
  'Dec',
];

enum _Filter { all, below, inflow }

/// What the calendar needs to know about one forecast day.
class _Day {
  const _Day({
    required this.number,
    required this.point,
    required this.change,
    required this.below,
  });

  /// 1-based position in the forecast.
  final int number;
  final ForecastPoint point;
  final int? change;

  /// The band's low is under the reserve (equal is not under).
  final bool below;

  bool get inflow => (change ?? 0) > 0;
}

/// The calendar: three counts, filters, a grid of day tiles and the card for
/// the selected day. Built only from the stored forecast; there are no
/// scheduled items yet, so no scheduled markers.
class CalendarView extends StatefulWidget {
  const CalendarView({required this.chart, super.key});

  final ForecastChart chart;

  @override
  State<CalendarView> createState() => _CalendarViewState();
}

class _CalendarViewState extends State<CalendarView> {
  int _selected = 0;
  _Filter _filter = _Filter.all;

  @override
  void didUpdateWidget(CalendarView oldWidget) {
    super.didUpdateWidget(oldWidget);
    final a = oldWidget.chart.forecast;
    final b = widget.chart.forecast;
    if (a.length != b.length ||
        a.first.day != b.first.day ||
        a.last.medianKobo != b.last.medianKobo) {
      _selected = 0;
    }
  }

  List<_Day> _days() {
    final chart = widget.chart;
    return [
      for (var index = 0; index < chart.forecast.length; index++)
        _Day(
          number: index + 1,
          point: chart.forecast[index],
          change: dayChange(chart, index),
          below: chart.forecast[index].lowerKobo < chart.reserveKobo,
        ),
    ];
  }

  @override
  Widget build(BuildContext context) {
    final spacing = _tokens.spacing;
    final days = _days();
    final belowCount = days.where((day) => day.below).length;
    final inflowCount = days.where((day) => day.inflow).length;
    final shown = switch (_filter) {
      _Filter.all => days,
      _Filter.below => days.where((day) => day.below).toList(),
      _Filter.inflow => days.where((day) => day.inflow).toList(),
    };
    final selected = _selected.clamp(0, days.length - 1);
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        Text(
          'Cash flow calendar',
          style: Theme.of(context).textTheme.titleMedium
              ?.copyWith(fontWeight: FontWeight.w900),
        ),
        Text(
          'Day by day, from the stored forecast',
          style: TextStyle(color: _tokens.slate, fontSize: 14),
        ),
        SizedBox(height: spacing.s2),
        Row(
          children: [
            Expanded(
              child: _Stat(
                id: 'days',
                label: 'Days',
                value: _daysText(days.length),
                fill: _tokens.hairlineBorder,
              ),
            ),
            SizedBox(width: spacing.s1),
            Expanded(
              child: _Stat(
                id: 'below',
                label: 'Below reserve',
                value: _daysText(belowCount),
                fill: belowCount == 0 ? _tokens.mintTint : _tokens.pinkTint,
              ),
            ),
            SizedBox(width: spacing.s1),
            Expanded(
              child: _Stat(
                id: 'inflow',
                label: 'Rising days',
                value: _daysText(inflowCount),
                fill: _tokens.mintTint,
              ),
            ),
          ],
        ),
        SizedBox(height: spacing.s2),
        Wrap(
          spacing: spacing.s1,
          runSpacing: spacing.s1,
          children: [
            _FilterChip(
              label: 'All days (${days.length})',
              selected: _filter == _Filter.all,
              onTap: () => setState(() => _filter = _Filter.all),
            ),
            _FilterChip(
              label: 'Below reserve ($belowCount)',
              selected: _filter == _Filter.below,
              onTap: () => setState(() => _filter = _Filter.below),
            ),
            _FilterChip(
              label: 'Rising days ($inflowCount)',
              selected: _filter == _Filter.inflow,
              onTap: () => setState(() => _filter = _Filter.inflow),
            ),
          ],
        ),
        SizedBox(height: spacing.s1),
        const _Legend(),
        SizedBox(height: spacing.s1),
        if (shown.isEmpty)
          Padding(
            padding: EdgeInsets.symmetric(vertical: spacing.s2),
            child: Text(
              'No days match this filter.',
              style: TextStyle(color: _tokens.slate, fontSize: 16),
            ),
          )
        else
          GridView.count(
            crossAxisCount: _columns,
            shrinkWrap: true,
            physics: const NeverScrollableScrollPhysics(),
            mainAxisSpacing: 6,
            crossAxisSpacing: 6,
            childAspectRatio: 0.5,
            children: [
              for (final day in shown)
                _DayTile(
                  day: day,
                  showMonth: day.number == 1 || day.point.day.day == 1,
                  selected: day.number - 1 == selected,
                  onTap: () => setState(() => _selected = day.number - 1),
                ),
            ],
          ),
        SizedBox(height: spacing.s2),
        Text(
          'Tap a day to see its details.',
          style: TextStyle(color: _tokens.slate, fontSize: 12),
        ),
        SizedBox(height: spacing.s1),
        ForecastDayCard(chart: widget.chart, index: selected),
      ],
    );
  }

  String _daysText(int count) => count == 1 ? '1 day' : '$count days';
}

class _Stat extends StatelessWidget {
  const _Stat({
    required this.id,
    required this.label,
    required this.value,
    required this.fill,
  });

  final String id;
  final String label;
  final String value;
  final Color fill;

  @override
  Widget build(BuildContext context) {
    final spacing = _tokens.spacing;
    return DecoratedBox(
      key: Key('cal-stat-$id'),
      decoration: BoxDecoration(
        color: fill,
        borderRadius: BorderRadius.circular(_tokens.radiusCard - 4),
        border: Border.all(color: _tokens.hairlineBorder),
      ),
      child: Padding(
        padding: EdgeInsets.all(spacing.s1),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Text(
              label,
              maxLines: 1,
              overflow: TextOverflow.ellipsis,
              style: TextStyle(
                color: _tokens.slate,
                fontSize: 12,
                fontWeight: FontWeight.w700,
              ),
            ),
            FittedBox(
              fit: BoxFit.scaleDown,
              alignment: Alignment.centerLeft,
              child: Text(
                value,
                maxLines: 1,
                style: TextStyle(
                  fontFamily: _tokens.type.figureFamily,
                  fontWeight: FontWeight.w800,
                ),
              ),
            ),
          ],
        ),
      ),
    );
  }
}

/// What the tile colours mean.
class _Legend extends StatelessWidget {
  const _Legend();

  @override
  Widget build(BuildContext context) {
    final spacing = _tokens.spacing;
    Widget item(Color fill, Color border, String label) => Row(
      mainAxisSize: MainAxisSize.min,
      children: [
        ExcludeSemantics(
          child: DecoratedBox(
            decoration: BoxDecoration(
              color: fill,
              borderRadius: BorderRadius.circular(4),
              border: Border.all(color: border),
            ),
            child: const SizedBox(width: 14, height: 14),
          ),
        ),
        SizedBox(width: spacing.hairline),
        Text(label, style: TextStyle(color: _tokens.slate, fontSize: 12)),
      ],
    );
    return Wrap(
      key: const Key('calendar-legend'),
      spacing: spacing.s2,
      runSpacing: spacing.hairline,
      children: [
        item(_tokens.mintTint, _tokens.emerald, 'Balance rose'),
        item(_tokens.pinkTint, _tokens.alertText, 'Below reserve'),
        item(_tokens.yellowSoft, _tokens.ink, 'Selected'),
      ],
    );
  }
}

class _FilterChip extends StatelessWidget {
  const _FilterChip({
    required this.label,
    required this.selected,
    required this.onTap,
  });

  final String label;
  final bool selected;
  final VoidCallback onTap;

  @override
  Widget build(BuildContext context) {
    return Semantics(
      button: true,
      selected: selected,
      label: label,
      child: InkWell(
        onTap: onTap,
        borderRadius: BorderRadius.circular(_tokens.radiusCard),
        child: ExcludeSemantics(
          child: DecoratedBox(
            decoration: BoxDecoration(
              color: selected ? _tokens.ink : _tokens.card,
              borderRadius: BorderRadius.circular(_tokens.radiusCard),
              border: Border.all(color: _tokens.ink, width: _tokens.outline),
            ),
            child: Padding(
              padding: EdgeInsets.symmetric(
                horizontal: _tokens.spacing.s2,
                vertical: _tokens.spacing.s1,
              ),
              child: Text(
                label,
                style: TextStyle(
                  fontSize: 14,
                  fontWeight: FontWeight.w800,
                  color: selected ? _tokens.card : _tokens.ink,
                ),
              ),
            ),
          ),
        ),
      ),
    );
  }
}

class _DayTile extends StatelessWidget {
  const _DayTile({
    required this.day,
    required this.showMonth,
    required this.selected,
    required this.onTap,
  });

  final _Day day;
  final bool showMonth;
  final bool selected;
  final VoidCallback onTap;

  @override
  Widget build(BuildContext context) {
    final point = day.point;
    final change = day.change;
    final Color fill;
    final Color border;
    if (selected) {
      fill = _tokens.yellowSoft;
      border = _tokens.ink;
    } else if (day.below) {
      fill = _tokens.pinkTint;
      border = _tokens.alert;
    } else if (day.inflow) {
      fill = _tokens.mintTint;
      border = _tokens.leafStrong;
    } else {
      fill = _tokens.card;
      border = _tokens.hairlineBorder;
    }
    final spoken =
        '${formatDay(point.day)}, balance ${formatNaira(point.medianKobo)}'
        '${change == null ? '' : ', change ${formatNaira(change)}'}'
        ', ${day.below ? 'below' : 'above'} reserve';
    return Semantics(
      key: Key('cal-day-${day.number}'),
      button: true,
      selected: selected,
      label: spoken,
      child: InkWell(
        onTap: onTap,
        borderRadius: BorderRadius.circular(10),
        child: ExcludeSemantics(
          child: DecoratedBox(
            key: Key('cal-tile-${day.number}'),
            decoration: BoxDecoration(
              color: fill,
              borderRadius: BorderRadius.circular(10),
              border: Border.all(
                color: border,
                width: selected ? _tokens.outline : 1.5,
              ),
            ),
            child: Padding(
              padding: const EdgeInsets.symmetric(horizontal: 2, vertical: 4),
              child: Column(
                mainAxisAlignment: MainAxisAlignment.center,
                children: [
                  if (showMonth)
                    Text(
                      _months[point.day.month - 1],
                      style: TextStyle(
                        fontSize: 9,
                        color: _tokens.slate,
                        fontWeight: FontWeight.w700,
                      ),
                    ),
                  Text(
                    '${point.day.day}',
                    style: const TextStyle(
                      fontSize: 13,
                      fontWeight: FontWeight.w900,
                    ),
                  ),
                  _tiny(
                    formatNairaCompact(point.medianKobo),
                    _tokens.ink,
                    FontWeight.w700,
                  ),
                  if (change != null)
                    _tiny(
                      formatNairaCompactSigned(change),
                      change < 0
                          ? _tokens.alertText
                          : (change > 0 ? _tokens.emerald : _tokens.slate),
                      FontWeight.w800,
                    ),
                ],
              ),
            ),
          ),
        ),
      ),
    );
  }

  Widget _tiny(String text, Color color, FontWeight weight) {
    return FittedBox(
      fit: BoxFit.scaleDown,
      child: Text(
        text,
        maxLines: 1,
        style: TextStyle(
          fontFamily: _tokens.type.figureFamily,
          fontSize: 10,
          color: color,
          fontWeight: weight,
        ),
      ),
    );
  }
}
