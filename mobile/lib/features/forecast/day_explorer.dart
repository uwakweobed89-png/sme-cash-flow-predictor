import 'package:flutter/material.dart';
import 'package:solvix/core/dates.dart';
import 'package:solvix/core/money.dart';
import 'package:solvix/core/theme/tokens.dart';
import 'package:solvix/features/forecast/forecast_math.dart';
import 'package:solvix/features/forecast/forecast_models.dart';
import 'package:solvix/shared/soft_card.dart';
import 'package:solvix/shared/tone_chip.dart';

const AppTokens _tokens = AppTokens.light;

/// The day card, the Today, Dip and End markers and the timeline slider.
/// The selected day is held by the caller so the chart can follow it.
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
        Text(
          'Lowest estimate ${formatNaira(points[dip].medianKobo)} on '
          '${formatDay(points[dip].day)}',
          style: TextStyle(
            color: _tokens.slate,
            fontSize: _tokens.type.bodySmall,
          ),
        ),
        SizedBox(height: spacing.s1),
        ForecastDayCard(chart: chart, index: selected),
        SizedBox(height: spacing.s2),
        Wrap(
          spacing: spacing.s1,
          runSpacing: spacing.s1,
          children: [
            _Marker(
              label: 'Start (D1)',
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
              label: 'End (D${last + 1})',
              selected: selected == last,
              onTap: () => onSelected(last),
            ),
          ],
        ),
        if (points.length > 1) ...[
          SizedBox(height: spacing.s1),
          Row(
            children: [
              IconButton(
                key: const Key('day-prev'),
                tooltip: 'Previous day',
                onPressed: selected > 0 ? () => onSelected(selected - 1) : null,
                icon: const Icon(Icons.chevron_left),
              ),
              Expanded(
                child: _scrubber(context, selected, last, points.length),
              ),
              IconButton(
                key: const Key('day-next'),
                tooltip: 'Next day',
                onPressed: selected < last
                    ? () => onSelected(selected + 1)
                    : null,
                icon: const Icon(Icons.chevron_right),
              ),
            ],
          ),
          Row(
            children: [
              Text(
                'Day 1',
                style: TextStyle(color: _tokens.slate, fontSize: 12),
              ),
              Expanded(
                child: Text(
                  'Drag to explore',
                  textAlign: TextAlign.center,
                  maxLines: 1,
                  overflow: TextOverflow.ellipsis,
                  style: TextStyle(
                    color: _tokens.sapphire,
                    fontSize: 12,
                    fontWeight: FontWeight.w700,
                  ),
                ),
              ),
              Text(
                'Day ${points.length}',
                style: TextStyle(color: _tokens.slate, fontSize: 12),
              ),
            ],
          ),
        ],
      ],
    );
  }

  Widget _scrubber(BuildContext context, int selected, int last, int count) {
    return Semantics(
      label: 'Forecast day',
      value: 'Day ${selected + 1} of $count',
      child: SliderTheme(
        data: SliderTheme.of(context).copyWith(
          activeTrackColor: _tokens.ink,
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

/// The card for one forecast day: date, reserve status, the middle estimate,
/// the band and the change from the day before.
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
    return SoftCard(
      key: const Key('day-card'),
      fill: _tokens.paper,
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Wrap(
            spacing: spacing.s1,
            runSpacing: spacing.hairline,
            children: [
              ToneChip(
                label: 'Day ${index + 1} · ${formatDay(point.day)}',
                tone: ChipTone.blue,
                icon: Icons.calendar_today_outlined,
              ),
              ToneChip(
                label: below ? 'Below reserve' : 'Above reserve',
                tone: below ? ChipTone.red : ChipTone.green,
              ),
            ],
          ),
          SizedBox(height: spacing.s1),
          FittedBox(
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
          Text(
            'Band ${formatNaira(point.lowerKobo)} to '
            '${formatNaira(point.upperKobo)}',
            style: TextStyle(color: _tokens.slate, fontSize: 14),
          ),
          if (change != null) ...[
            SizedBox(height: spacing.hairline),
            Wrap(
              crossAxisAlignment: WrapCrossAlignment.center,
              spacing: spacing.hairline,
              children: [
                Icon(
                  change < 0 ? Icons.south_east : Icons.north_east,
                  size: 16,
                  color: change < 0 ? _tokens.alertText : _tokens.emerald,
                ),
                Text(
                  formatNairaSigned(change),
                  style: TextStyle(
                    fontFamily: _tokens.type.figureFamily,
                    fontWeight: FontWeight.w800,
                    color: change < 0 ? _tokens.alertText : _tokens.emerald,
                  ),
                ),
                Text(
                  'vs the day before',
                  style: TextStyle(color: _tokens.slate, fontSize: 12),
                ),
              ],
            ),
          ],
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
    this.danger = false,
  });

  final String label;
  final bool selected;
  final bool danger;
  final VoidCallback onTap;

  @override
  Widget build(BuildContext context) {
    final fill = selected
        ? (danger ? _tokens.alertText : _tokens.ink)
        : _tokens.card;
    final text = selected ? _tokens.card : _tokens.ink;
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
              color: fill,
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
                style: TextStyle(color: text, fontWeight: FontWeight.w800),
              ),
            ),
          ),
        ),
      ),
    );
  }
}
