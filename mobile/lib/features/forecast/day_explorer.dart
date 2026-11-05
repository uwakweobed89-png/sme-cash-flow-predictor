import 'package:flutter/material.dart';
import 'package:solvix/core/dates.dart';
import 'package:solvix/core/money.dart';
import 'package:solvix/core/theme/tokens.dart';
import 'package:solvix/features/forecast/forecast_math.dart';
import 'package:solvix/features/forecast/forecast_models.dart';
import 'package:solvix/shared/soft_card.dart';
import 'package:solvix/shared/tone_chip.dart';

const AppTokens _tokens = AppTokens.light;
const String historyNotAvailable = 'Forecast history is not in the app yet.';

/// The summary row, the day card, the Start, Dip and last day markers and
/// the timeline slider, as in the prototype. The selected day is held by the
/// caller so the chart can follow it.
class DayExplorer extends StatelessWidget {
  const DayExplorer({
    required this.chart,
    required this.selected,
    required this.onSelected,
    super.key,
  });

  final ForecastChart chart;
  final int selected;
  final ValueChanged<int> onSelected;

  @override
  Widget build(BuildContext context) {
    final spacing = _tokens.spacing;
    final points = chart.forecast;
    final dip = dipIndex(points);
    final last = points.length - 1;
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        _SummaryRow(
          days: points.length,
          dipDay: dip + 1,
          lowestKobo: points[dip].medianKobo,
        ),
        SizedBox(height: spacing.s1),
        ForecastDayCard(chart: chart, index: selected),
        SizedBox(height: spacing.s1),
        DecoratedBox(
          decoration: BoxDecoration(
            color: _tokens.card,
            borderRadius: BorderRadius.circular(_tokens.radiusCard),
            border: Border.all(color: _tokens.hairlineBorder),
          ),
          child: Padding(
            padding: EdgeInsets.all(spacing.s1),
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.stretch,
              children: [
                Wrap(
                  alignment: WrapAlignment.spaceEvenly,
                  spacing: spacing.s1,
                  runSpacing: spacing.hairline,
                  children: [
                    _Marker(
                      label: 'Start (D1)',
                      icon: Icons.place_outlined,
                      selected: selected == 0,
                      onTap: () => onSelected(0),
                    ),
                    _Marker(
                      label: 'Dip (D${dip + 1})',
                      selected: selected == dip,
                      danger: true,
                      onTap: () => onSelected(dip),
                    ),
                    _Marker(
                      label: 'Day ${last + 1}',
                      icon: Icons.flag_outlined,
                      selected: selected == last,
                      onTap: () => onSelected(last),
                    ),
                  ],
                ),
                if (points.length > 1) ...[
                  _scrubber(context, selected, last, points.length),
                  Row(
                    children: [
                      Flexible(
                        child: Text(
                          'Day 1 (${formatDay(points.first.day)})',
                          maxLines: 1,
                          overflow: TextOverflow.ellipsis,
                          style: TextStyle(
                            color: _tokens.slate,
                            fontSize: _tokens.type.caption,
                          ),
                        ),
                      ),
                      Expanded(
                        child: Text(
                          'Scrub timeline to explore',
                          textAlign: TextAlign.center,
                          maxLines: 1,
                          overflow: TextOverflow.ellipsis,
                          style: TextStyle(
                            color: _tokens.sapphire,
                            fontSize: _tokens.type.caption,
                            fontWeight: FontWeight.w800,
                          ),
                        ),
                      ),
                      Flexible(
                        child: Text(
                          'Day ${points.length} (${formatDay(points.last.day)})',
                          maxLines: 1,
                          overflow: TextOverflow.ellipsis,
                          style: TextStyle(
                            color: _tokens.slate,
                            fontSize: _tokens.type.caption,
                          ),
                        ),
                      ),
                    ],
                  ),
                ],
              ],
            ),
          ),
        ),
      ],
    );
  }

  Widget _scrubber(BuildContext context, int selected, int last, int count) {
    return Semantics(
      label: 'Forecast day',
      value: 'Day ${selected + 1} of $count',
      child: SliderTheme(
        data: SliderTheme.of(context).copyWith(
          activeTrackColor: _tokens.hairlineBorder,
          inactiveTrackColor: _tokens.hairlineBorder,
          thumbColor: _tokens.sapphire,
          overlayColor: _tokens.sapphire.withValues(alpha: 0.15),
        ),
        child: Slider(
          min: 0,
          max: last.toDouble(),
          divisions: last,
          value: selected.toDouble(),
          onChanged: (value) => onSelected(value.round()),
        ),
      ),
    );
  }
}

/// "30 Days: captures Day 12 dip", the lowest middle estimate and a link to
/// the forecast history (not in the app yet).
class _SummaryRow extends StatelessWidget {
  const _SummaryRow({
    required this.days,
    required this.dipDay,
    required this.lowestKobo,
  });

  final int days;
  final int dipDay;
  final int lowestKobo;

  @override
  Widget build(BuildContext context) {
    final spacing = _tokens.spacing;
    return DecoratedBox(
      decoration: BoxDecoration(
        color: _tokens.card,
        borderRadius: BorderRadius.circular(_tokens.radiusCard),
        border: Border.all(color: _tokens.hairlineBorder),
      ),
      child: Padding(
        padding: EdgeInsets.all(spacing.s1 + spacing.hairline),
        child: Row(
          children: [
            Icon(Icons.bar_chart, size: 18, color: _tokens.sapphire),
            SizedBox(width: spacing.s1),
            Expanded(
              child: Text.rich(
                key: const Key('forecast-summary'),
                TextSpan(
                  children: [
                    TextSpan(
                      text: '$days Days: ',
                      style: const TextStyle(fontWeight: FontWeight.w900),
                    ),
                    TextSpan(text: 'captures Day $dipDay dip'),
                  ],
                ),
                style: TextStyle(fontSize: _tokens.type.bodySmall),
              ),
            ),
            SizedBox(width: spacing.s1),
            Column(
              crossAxisAlignment: CrossAxisAlignment.end,
              children: [
                Text(
                  'Min:',
                  style: TextStyle(
                    color: _tokens.slateLight,
                    fontSize: _tokens.type.caption,
                    fontFamily: _tokens.type.figureFamily,
                  ),
                ),
                Text(
                  formatNairaCompact(lowestKobo),
                  style: TextStyle(
                    fontFamily: _tokens.type.figureFamily,
                    fontSize: _tokens.type.caption,
                    fontWeight: FontWeight.w800,
                  ),
                ),
              ],
            ),
            SizedBox(width: spacing.s1),
            Semantics(
              button: true,
              label: 'History',
              excludeSemantics: true,
              child: InkWell(
                key: const Key('forecast-history'),
                borderRadius: BorderRadius.circular(spacing.s1),
                onTap: () => ScaffoldMessenger.maybeOf(context)?.showSnackBar(
                  const SnackBar(content: Text(historyNotAvailable)),
                ),
                child: ConstrainedBox(
                  constraints: const BoxConstraints(minHeight: 48),
                  child: DecoratedBox(
                    decoration: BoxDecoration(
                      color: _tokens.blueTint,
                      borderRadius: BorderRadius.circular(spacing.s1),
                    ),
                    child: Padding(
                      padding: EdgeInsets.symmetric(horizontal: spacing.s1),
                      child: Center(
                        child: Text(
                          'History →',
                          textAlign: TextAlign.center,
                          style: TextStyle(
                            color: _tokens.sapphire,
                            fontWeight: FontWeight.w800,
                            fontSize: _tokens.type.caption,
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
    );
  }
}

/// The card for one forecast day: date, reserve status, the middle estimate,
/// the band and the change from the day before. The forecast gives balances
/// only, so there is no split of money in and out.
class ForecastDayCard extends StatelessWidget {
  const ForecastDayCard({required this.chart, required this.index, super.key});

  final ForecastChart chart;
  final int index;

  @override
  Widget build(BuildContext context) {
    final spacing = _tokens.spacing;
    final point = chart.forecast[index];
    final change = dayChange(chart, index);
    final below = point.lowerKobo < chart.reserveKobo;
    final changeColor = change == null || change >= 0
        ? _tokens.emerald
        : _tokens.alertText;
    return SoftCard(
      key: const Key('day-card'),
      fill: _tokens.card,
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Row(
            children: [
              Flexible(
                child: ToneChip(
                  label: 'Day ${index + 1} · ${formatDay(point.day)}',
                  tone: ChipTone.blue,
                  icon: Icons.calendar_today_outlined,
                ),
              ),
              const Spacer(),
              ToneChip(
                label: below ? 'Below Reserve' : 'Safe Solvency',
                tone: below ? ChipTone.red : ChipTone.green,
                icon: below
                    ? Icons.warning_amber_rounded
                    : Icons.check_circle_outline,
              ),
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
                    formatNaira(point.medianKobo),
                    maxLines: 1,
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
                Row(
                  mainAxisSize: MainAxisSize.min,
                  children: [
                    Icon(
                      change < 0 ? Icons.south_east : Icons.north_east,
                      size: 16,
                      color: changeColor,
                    ),
                    Text(
                      '${formatNairaSigned(change)} today',
                      key: const Key('day-change'),
                      style: TextStyle(
                        fontFamily: _tokens.type.figureFamily,
                        fontSize: _tokens.type.bodySmall,
                        fontWeight: FontWeight.w800,
                        color: changeColor,
                      ),
                    ),
                  ],
                ),
              ],
            ],
          ),
          SizedBox(height: spacing.hairline),
          Text(
            'Confidence Band: ${formatNaira(point.lowerKobo)} – '
            '${formatNaira(point.upperKobo)}',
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

class _Marker extends StatelessWidget {
  const _Marker({
    required this.label,
    required this.selected,
    required this.onTap,
    this.icon,
    this.danger = false,
  });

  final String label;
  final IconData? icon;
  final bool selected;
  final bool danger;
  final VoidCallback onTap;

  @override
  Widget build(BuildContext context) {
    final fill = selected
        ? (danger ? _tokens.alert : _tokens.ink)
        : Colors.transparent;
    final text = selected ? _tokens.card : _tokens.ink;
    return Semantics(
      button: true,
      selected: selected,
      label: label,
      child: InkWell(
        onTap: onTap,
        borderRadius: BorderRadius.circular(_tokens.radiusCard * 2),
        child: ExcludeSemantics(
          child: ConstrainedBox(
            constraints: const BoxConstraints(minHeight: 48),
            child: DecoratedBox(
              decoration: BoxDecoration(
                color: fill,
                borderRadius: BorderRadius.circular(_tokens.radiusCard * 2),
              ),
              child: Padding(
                padding: EdgeInsets.symmetric(horizontal: _tokens.spacing.s2),
                child: Row(
                  mainAxisSize: MainAxisSize.min,
                  mainAxisAlignment: MainAxisAlignment.center,
                  children: [
                    if (icon != null) ...[
                      Icon(
                        icon,
                        size: 16,
                        color: selected ? _tokens.card : _tokens.alert,
                      ),
                      SizedBox(width: _tokens.spacing.hairline),
                    ],
                    Text(
                      label,
                      style: TextStyle(
                        color: text,
                        fontWeight: FontWeight.w800,
                        fontSize: _tokens.type.bodySmall,
                      ),
                    ),
                  ],
                ),
              ),
            ),
          ),
        ),
      ),
    );
  }
}
