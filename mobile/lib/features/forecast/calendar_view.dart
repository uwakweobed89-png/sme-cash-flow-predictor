import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:solvix/core/dates.dart';
import 'package:solvix/core/money.dart';
import 'package:solvix/core/theme/tokens.dart';
import 'package:solvix/features/forecast/calendar_history.dart';
import 'package:solvix/features/forecast/day_explorer.dart';
import 'package:solvix/features/forecast/forecast_actions.dart';
import 'package:solvix/shared/hard_widgets.dart';
import 'package:solvix/shared/soft_card.dart';
import 'package:solvix/shared/tone_chip.dart';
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
class CalendarView extends ConsumerStatefulWidget {
  const CalendarView({
    required this.chart,
    required this.businessId,
    super.key,
  });

  final ForecastChart chart;
  final String businessId;

  @override
  ConsumerState<CalendarView> createState() => _CalendarViewState();
}

class _CalendarViewState extends ConsumerState<CalendarView> {
  int _selected = 0;
  _Filter _filter = _Filter.all;

  /// The month on show (first day, UTC); null until the first build picks the
  /// month of the first forecast day.
  DateTime? _month;

  /// A past day picked in the month grid, or null when a forecast day is.
  DateTime? _actualDay;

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
        HardCard(
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: [
              Row(
                children: [
                  DecoratedBox(
                    decoration: BoxDecoration(
                      color: _tokens.yellowSoft,
                      borderRadius: BorderRadius.circular(spacing.s1),
                      border: Border.all(
                        color: _tokens.ink,
                        width: _tokens.outline,
                      ),
                    ),
                    child: SizedBox(
                      width: 48,
                      height: 48,
                      child: Icon(
                        Icons.calendar_today_outlined,
                        color: _tokens.ink,
                      ),
                    ),
                  ),
                  SizedBox(width: spacing.s1),
                  Expanded(
                    child: Column(
                      crossAxisAlignment: CrossAxisAlignment.start,
                      children: [
                        Text(
                          'CASH FLOW CALENDAR',
                          style: TextStyle(
                            fontWeight: FontWeight.w900,
                            fontSize: _tokens.type.bodySmall,
                          ),
                        ),
                        Text(
                          'Day-by-day cash runway from the stored forecast',
                          style: TextStyle(
                            color: _tokens.slate,
                            fontSize: _tokens.type.caption,
                          ),
                        ),
                      ],
                    ),
                  ),
                  SizedBox(width: spacing.s1),
                  FilledButton(
                    key: const Key('calendar-add-entry'),
                    onPressed: () => ScaffoldMessenger.maybeOf(context)
                        ?.showSnackBar(
                          const SnackBar(content: Text(addEntryNotAvailable)),
                        ),
                    style: FilledButton.styleFrom(
                      minimumSize: const Size(0, 48),
                      backgroundColor: _tokens.ink,
                      foregroundColor: _tokens.yellow,
                    ),
                    child: const Text('+ Add Entry'),
                  ),
                ],
              ),
              Divider(height: spacing.s3, color: _tokens.hairlineBorder),
              Row(
                children: [
                  Expanded(
                    child: _Stat(
                      id: 'days',
                      label: 'Horizon',
                      value: _daysText(days.length),
                      fill: _tokens.hairlineBorder,
                    ),
                  ),
                  SizedBox(width: spacing.s1),
                  Expanded(
                    child: _Stat(
                      id: 'below',
                      label: 'Below Floor',
                      value: _daysText(belowCount),
                      fill: belowCount == 0
                          ? _tokens.mintTint
                          : _tokens.pinkTint,
                    ),
                  ),
                  SizedBox(width: spacing.s1),
                  Expanded(
                    child: _Stat(
                      id: 'inflow',
                      label: 'Cash Growth Days',
                      value: _daysText(inflowCount),
                      fill: _tokens.mintTint,
                    ),
                  ),
                ],
              ),
              SizedBox(height: spacing.s1),
              Wrap(
                spacing: spacing.s1,
                runSpacing: spacing.s1,
                crossAxisAlignment: WrapCrossAlignment.center,
                children: [
                  Text(
                    'FILTER:',
                    style: TextStyle(
                      color: _tokens.slateLight,
                      fontSize: _tokens.type.caption,
                      fontWeight: FontWeight.w800,
                    ),
                  ),
                  _FilterChip(
                    label: 'All Days (${days.length})',
                    selected: _filter == _Filter.all,
                    onTap: () => setState(() => _filter = _Filter.all),
                  ),
                  _FilterChip(
                    label: 'Below Reserve ($belowCount)',
                    selected: _filter == _Filter.below,
                    onTap: () => setState(() => _filter = _Filter.below),
                  ),
                  _FilterChip(
                    label: 'Growth Days ($inflowCount)',
                    selected: _filter == _Filter.inflow,
                    onTap: () => setState(() => _filter = _Filter.inflow),
                  ),
                ],
              ),
            ],
          ),
        ),
        SizedBox(height: spacing.s2),
        HardCard(
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: [
              Row(
                children: [
                  Icon(
                    Icons.layers_outlined,
                    size: 18,
                    color: _tokens.sapphire,
                  ),
                  SizedBox(width: spacing.hairline),
                  Expanded(
                    child: Text(
                      'INTERACTIVE DAILY CALENDAR MATRIX',
                      style: TextStyle(
                        fontWeight: FontWeight.w900,
                        fontSize: _tokens.type.caption,
                      ),
                    ),
                  ),
                ],
              ),
              Text(
                'Tap a day to inspect it',
                style: TextStyle(
                  color: _tokens.slate,
                  fontSize: _tokens.type.caption,
                ),
              ),
              SizedBox(height: spacing.s1),
              const _Legend(),
              SizedBox(height: spacing.s1),
              if (_filter == _Filter.all)
                ..._monthBrowser(days, selected)
              else ...[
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
                          onTap: () => setState(() {
                            _selected = day.number - 1;
                            _actualDay = null;
                          }),
                        ),
                    ],
                  ),
                SizedBox(height: spacing.s2),
                ForecastDayCard(chart: widget.chart, index: selected),
              ],
            ],
          ),
        ),
      ],
    );
  }

  /// The month navigation, the weekday-aligned grid of that month (past days
  /// from the real balances, forecast days from the stored forecast) and the
  /// card for the selected day.
  List<Widget> _monthBrowser(List<_Day> days, int selected) {
    final spacing = _tokens.spacing;
    final firstForecast = _dateOnly(days.first.point.day);
    final lastForecast = _dateOnly(days.last.point.day);
    final firstDayAsync = ref.watch(
      calendarFirstDayProvider(widget.businessId),
    );
    final firstDay = firstDayAsync.value;
    final earliest = firstDay == null || !firstDay.isBefore(firstForecast)
        ? firstForecast
        : _dateOnly(firstDay);
    final minMonth = DateTime.utc(earliest.year, earliest.month);
    final maxMonth = DateTime.utc(lastForecast.year, lastForecast.month);
    final month = _clampMonth(
      _month ?? DateTime.utc(firstForecast.year, firstForecast.month),
      minMonth,
      maxMonth,
    );
    final byDate = <DateTime, _Day>{
      for (final day in days) _dateOnly(day.point.day): day,
    };
    final AsyncValue<Map<DateTime, int>> history =
        DateTime.utc(month.year, month.month).isBefore(firstForecast)
        ? ref.watch(
            calendarMonthProvider((
              businessId: widget.businessId,
              year: month.year,
              month: month.month,
              lastPast: firstForecast.subtract(const Duration(days: 1)),
            )),
          )
        : const AsyncData<Map<DateTime, int>>(<DateTime, int>{});
    final past = history.value ?? const <DateTime, int>{};
    final first = DateTime.utc(month.year, month.month);
    final length = DateTime.utc(month.year, month.month + 1, 0).day;
    final leading = first.weekday - 1;
    final cells = <Widget>[
      for (var i = 0; i < leading; i++) const SizedBox.shrink(),
      for (var d = 1; d <= length; d++)
        _cell(DateTime.utc(month.year, month.month, d), byDate, past, selected),
    ];
    return [
      Row(
        children: [
          IconButton(
            key: const Key('cal-prev'),
            tooltip: 'Previous month',
            onPressed: month.isAfter(minMonth)
                ? () => setState(
                    () => _month = DateTime.utc(month.year, month.month - 1),
                  )
                : null,
            icon: const Icon(Icons.chevron_left),
          ),
          Expanded(
            child: TextButton(
              key: const Key('cal-month-picker'),
              onPressed: () => _pickMonth(month, minMonth, maxMonth),
              child: Text(
                '${_months[month.month - 1]} ${month.year} ▾',
                style: TextStyle(
                  color: _tokens.ink,
                  fontWeight: FontWeight.w900,
                  fontSize: _tokens.type.body,
                ),
              ),
            ),
          ),
          IconButton(
            key: const Key('cal-next'),
            tooltip: 'Next month',
            onPressed: month.isBefore(maxMonth)
                ? () => setState(
                    () => _month = DateTime.utc(month.year, month.month + 1),
                  )
                : null,
            icon: const Icon(Icons.chevron_right),
          ),
        ],
      ),
      Row(
        children: [
          for (final name in const ['M', 'T', 'W', 'T', 'F', 'S', 'S'])
            Expanded(
              child: Center(
                child: Text(
                  name,
                  style: TextStyle(
                    color: _tokens.slateLight,
                    fontSize: _tokens.type.caption,
                    fontWeight: FontWeight.w800,
                  ),
                ),
              ),
            ),
        ],
      ),
      SizedBox(height: spacing.hairline),
      GridView.count(
        crossAxisCount: _columns,
        shrinkWrap: true,
        physics: const NeverScrollableScrollPhysics(),
        mainAxisSpacing: 6,
        crossAxisSpacing: 6,
        childAspectRatio: 0.5,
        children: cells,
      ),
      if (firstDayAsync.hasError) ...[
        SizedBox(height: spacing.s1),
        Row(
          children: [
            Expanded(
              child: Text(
                'Could not check how far back your history goes.',
                key: const Key('cal-firstday-error'),
                style: TextStyle(color: _tokens.alertText, fontSize: 12),
              ),
            ),
            TextButton(
              onPressed: () =>
                  ref.invalidate(calendarFirstDayProvider(widget.businessId)),
              child: const Text('Retry'),
            ),
          ],
        ),
      ],
      if (history.isLoading) ...[
        SizedBox(height: spacing.s1),
        Text(
          'Loading past days…',
          key: const Key('cal-history-loading'),
          style: TextStyle(color: _tokens.slate, fontSize: 12),
        ),
      ],
      if (history.hasError) ...[
        SizedBox(height: spacing.s1),
        Text(
          'Past balances could not be loaded. The forecast days still show.',
          key: const Key('cal-history-error'),
          style: TextStyle(color: _tokens.alertText, fontSize: 12),
        ),
      ],
      SizedBox(height: spacing.s2),
      if (_actualDay != null && past.containsKey(_actualDay))
        _ActualDayCard(
          day: _actualDay!,
          balanceKobo: past[_actualDay]!,
          previousKobo: past[_actualDay!.subtract(const Duration(days: 1))],
        )
      else if (_inMonth(days[selected].point.day, month))
        ForecastDayCard(chart: widget.chart, index: selected)
      else
        Text(
          'Tap a day to see its details.',
          key: const Key('cal-pick-hint'),
          style: TextStyle(color: _tokens.slate, fontSize: 12),
        ),
    ];
  }

  bool _inMonth(DateTime day, DateTime month) =>
      day.year == month.year && day.month == month.month;

  Widget _cell(
    DateTime date,
    Map<DateTime, _Day> byDate,
    Map<DateTime, int> past,
    int selected,
  ) {
    final forecast = byDate[date];
    if (forecast != null) {
      return _DayTile(
        day: forecast,
        showMonth: false,
        selected: _actualDay == null && forecast.number - 1 == selected,
        onTap: () => setState(() {
          _selected = forecast.number - 1;
          _actualDay = null;
        }),
      );
    }
    final balance = past[date];
    if (balance == null) return _EmptyTile(date: date);
    final before = past[date.subtract(const Duration(days: 1))];
    return _ActualTile(
      date: date,
      balanceKobo: balance,
      changeKobo: before == null ? null : balance - before,
      selected: _actualDay == date,
      onTap: () => setState(() => _actualDay = date),
    );
  }

  Future<void> _pickMonth(
    DateTime current,
    DateTime minMonth,
    DateTime maxMonth,
  ) async {
    final picked = await showModalBottomSheet<DateTime>(
      context: context,
      useSafeArea: true,
      backgroundColor: _tokens.paper,
      shape: const RoundedRectangleBorder(
        borderRadius: BorderRadius.vertical(top: Radius.circular(28)),
      ),
      builder: (sheetContext) =>
          _MonthPicker(current: current, min: minMonth, max: maxMonth),
    );
    if (picked != null && mounted) {
      setState(() => _month = picked);
    }
  }

  DateTime _clampMonth(DateTime value, DateTime min, DateTime max) {
    if (value.isBefore(min)) return min;
    if (value.isAfter(max)) return max;
    return value;
  }

  DateTime _dateOnly(DateTime value) =>
      DateTime.utc(value.year, value.month, value.day);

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
    super.key,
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

/// A past day in the month grid: the real balance and change.
class _ActualTile extends StatelessWidget {
  const _ActualTile({
    required this.date,
    required this.balanceKobo,
    required this.changeKobo,
    required this.selected,
    required this.onTap,
  });

  final DateTime date;
  final int balanceKobo;
  final int? changeKobo;
  final bool selected;
  final VoidCallback onTap;

  @override
  Widget build(BuildContext context) {
    final change = changeKobo;
    final spoken =
        '${formatDay(date)}, actual balance ${formatNaira(balanceKobo)}'
        '${change == null ? '' : ', change ${formatNaira(change)}'}';
    return Semantics(
      key: Key('cal-actual-${date.year}-${date.month}-${date.day}'),
      button: true,
      selected: selected,
      label: spoken,
      child: InkWell(
        onTap: onTap,
        borderRadius: BorderRadius.circular(10),
        child: ExcludeSemantics(
          child: DecoratedBox(
            decoration: BoxDecoration(
              color: selected ? _tokens.yellowSoft : _tokens.card,
              borderRadius: BorderRadius.circular(10),
              border: Border.all(
                color: selected ? _tokens.ink : _tokens.ink,
                width: selected ? _tokens.outline : 1,
              ),
            ),
            child: Padding(
              padding: const EdgeInsets.symmetric(horizontal: 2, vertical: 4),
              child: Column(
                mainAxisAlignment: MainAxisAlignment.center,
                children: [
                  Text(
                    '${date.day}',
                    style: const TextStyle(
                      fontWeight: FontWeight.w900,
                      fontSize: 13,
                    ),
                  ),
                  FittedBox(
                    fit: BoxFit.scaleDown,
                    child: Text(
                      formatNairaCompact(balanceKobo),
                      style: TextStyle(
                        fontFamily: _tokens.type.figureFamily,
                        fontSize: 9,
                        fontWeight: FontWeight.w700,
                      ),
                    ),
                  ),
                  if (change != null)
                    FittedBox(
                      fit: BoxFit.scaleDown,
                      child: Text(
                        formatNairaCompactSigned(change),
                        style: TextStyle(
                          fontFamily: _tokens.type.figureFamily,
                          fontSize: 9,
                          fontWeight: FontWeight.w700,
                          color: change < 0
                              ? _tokens.alertText
                              : _tokens.emerald,
                        ),
                      ),
                    ),
                ],
              ),
            ),
          ),
        ),
      ),
    );
  }
}

/// A day with no balance: before the first transaction, or outside what the
/// app has. Only the date shows.
class _EmptyTile extends StatelessWidget {
  const _EmptyTile({required this.date});

  final DateTime date;

  @override
  Widget build(BuildContext context) {
    return DecoratedBox(
      key: Key('cal-empty-${date.year}-${date.month}-${date.day}'),
      decoration: BoxDecoration(
        color: _tokens.paper,
        borderRadius: BorderRadius.circular(10),
        border: Border.all(color: _tokens.hairlineBorder),
      ),
      child: Center(
        child: Text(
          '${date.day}',
          style: TextStyle(
            color: _tokens.slateLight,
            fontWeight: FontWeight.w700,
            fontSize: 13,
          ),
        ),
      ),
    );
  }
}

/// The card for a picked past day.
class _ActualDayCard extends StatelessWidget {
  const _ActualDayCard({
    required this.day,
    required this.balanceKobo,
    required this.previousKobo,
  });

  final DateTime day;
  final int balanceKobo;
  final int? previousKobo;

  @override
  Widget build(BuildContext context) {
    final spacing = _tokens.spacing;
    final change = previousKobo == null ? null : balanceKobo - previousKobo!;
    final changeColor = change == null || change >= 0
        ? _tokens.emerald
        : _tokens.alertText;
    return SoftCard(
      key: const Key('actual-day-card'),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Row(
            children: [
              Flexible(
                child: ToneChip(
                  label: formatDay(day),
                  tone: ChipTone.blue,
                  icon: Icons.calendar_today_outlined,
                ),
              ),
              const Spacer(),
              const ToneChip(label: 'Actual', tone: ChipTone.grey),
            ],
          ),
          SizedBox(height: spacing.s1),
          Row(
            crossAxisAlignment: CrossAxisAlignment.end,
            children: [
              Expanded(
                child: FittedBox(
                  fit: BoxFit.scaleDown,
                  alignment: Alignment.centerLeft,
                  child: Text(
                    formatNaira(balanceKobo),
                    style: TextStyle(
                      fontFamily: _tokens.type.figureFamily,
                      fontSize: 28,
                      fontWeight: FontWeight.w800,
                    ),
                  ),
                ),
              ),
              if (change != null) ...[
                SizedBox(width: spacing.s1),
                Text(
                  '${formatNairaSigned(change)} that day',
                  style: TextStyle(
                    fontFamily: _tokens.type.figureFamily,
                    fontSize: _tokens.type.bodySmall,
                    fontWeight: FontWeight.w800,
                    color: changeColor,
                  ),
                ),
              ],
            ],
          ),
          SizedBox(height: spacing.hairline),
          Text(
            'The real end of day balance from your transactions.',
            style: TextStyle(
              color: _tokens.slate,
              fontSize: _tokens.type.caption,
            ),
          ),
        ],
      ),
    );
  }
}

/// A year row and twelve month buttons. Months outside what the calendar has
/// are switched off. Pops the first day of the month picked.
class _MonthPicker extends StatefulWidget {
  const _MonthPicker({
    required this.current,
    required this.min,
    required this.max,
  });

  final DateTime current;
  final DateTime min;
  final DateTime max;

  @override
  State<_MonthPicker> createState() => _MonthPickerState();
}

class _MonthPickerState extends State<_MonthPicker> {
  late int _year = widget.current.year;

  bool _allowed(int month) {
    final value = DateTime.utc(_year, month);
    return !value.isBefore(widget.min) && !value.isAfter(widget.max);
  }

  @override
  Widget build(BuildContext context) {
    final spacing = _tokens.spacing;
    return Padding(
      padding: EdgeInsets.all(spacing.s2),
      child: Column(
        mainAxisSize: MainAxisSize.min,
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          Text(
            'Pick a month',
            style: TextStyle(
              fontWeight: FontWeight.w900,
              fontSize: _tokens.type.title,
            ),
          ),
          SizedBox(height: spacing.s1),
          Wrap(
            spacing: spacing.s1,
            runSpacing: spacing.s1,
            children: [
              for (var year = widget.min.year; year <= widget.max.year; year++)
                _FilterChip(
                  key: Key('cal-year-$year'),
                  label: '$year',
                  selected: year == _year,
                  onTap: () => setState(() => _year = year),
                ),
            ],
          ),
          SizedBox(height: spacing.s2),
          Wrap(
            spacing: spacing.s1,
            runSpacing: spacing.s1,
            children: [
              for (var month = 1; month <= 12; month++)
                Opacity(
                  opacity: _allowed(month) ? 1 : 0.35,
                  child: IgnorePointer(
                    ignoring: !_allowed(month),
                    child: _FilterChip(
                      key: Key('cal-month-$month'),
                      label: _months[month - 1],
                      selected:
                          _year == widget.current.year &&
                          month == widget.current.month,
                      onTap: () =>
                          Navigator.of(context).pop(DateTime.utc(_year, month)),
                    ),
                  ),
                ),
            ],
          ),
        ],
      ),
    );
  }
}
