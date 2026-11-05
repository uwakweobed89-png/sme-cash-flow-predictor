import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:solvix/core/dates.dart';
import 'package:solvix/core/money.dart';
import 'package:solvix/core/theme/tokens.dart';
import 'package:solvix/features/business/business.dart';
import 'package:solvix/features/forecast/forecast_math.dart';
import 'package:solvix/features/forecast/forecast_models.dart';
import 'package:solvix/features/forecast/forecast_providers.dart';
import 'package:solvix/features/home/home_providers.dart';

const AppTokens _tokens = AppTokens.light;
const double _buttonHeight = 48;
const int _briefHorizon = 30;
const String addEntryNotAvailable = 'Adding entries is not in the app yet.';
const String notAvailable = 'Not available';

void _snack(BuildContext context, String message) {
  ScaffoldMessenger.maybeOf(context)
      ?.showSnackBar(SnackBar(content: Text(message)));
}

/// The round green "+" next to the view toggle. Adding scheduled entries is
/// not in the app yet, so it says so.
class AddEntryButton extends StatelessWidget {
  const AddEntryButton({super.key});

  @override
  Widget build(BuildContext context) {
    return Semantics(
      button: true,
      label: 'Add entry',
      excludeSemantics: true,
      child: Material(
        color: _tokens.leaf,
        shape: CircleBorder(
          side: BorderSide(color: _tokens.ink, width: _tokens.outline),
        ),
        child: InkWell(
          key: const Key('forecast-add'),
          customBorder: const CircleBorder(),
          onTap: () => _snack(context, addEntryNotAvailable),
          child: SizedBox(
            width: _buttonHeight,
            height: _buttonHeight,
            child: Icon(Icons.add, color: _tokens.ink),
          ),
        ),
      ),
    );
  }
}

/// The black "Brief" button: opens the executive cash flow brief.
class BriefButton extends StatelessWidget {
  const BriefButton({required this.business, super.key});

  final Business business;

  @override
  Widget build(BuildContext context) {
    return FilledButton.icon(
      key: const Key('forecast-brief'),
      onPressed: () => showBriefSheet(context, business),
      style: FilledButton.styleFrom(
        minimumSize: const Size(0, _buttonHeight),
        backgroundColor: _tokens.ink,
        foregroundColor: _tokens.yellow,
        shape: RoundedRectangleBorder(
          borderRadius: BorderRadius.circular(_tokens.radiusCard),
        ),
      ),
      icon: const Icon(Icons.description_outlined, size: 18),
      label: const Text('Brief', style: TextStyle(fontWeight: FontWeight.w900)),
    );
  }
}

/// The Executive Cash Flow Brief as a bottom sheet. It shows the figures the
/// app really has (latest cash, the reserve, the stored forecast); anything
/// it cannot work out says "Not available".
Future<void> showBriefSheet(BuildContext context, Business business) {
  return showModalBottomSheet<void>(
    context: context,
    useSafeArea: true,
    isScrollControlled: true,
    backgroundColor: _tokens.paper,
    shape: const RoundedRectangleBorder(
      borderRadius: BorderRadius.vertical(top: Radius.circular(28)),
    ),
    builder: (sheetContext) => _BriefSheet(business: business),
  );
}

class _BriefSheet extends ConsumerWidget {
  const _BriefSheet({required this.business});

  final Business business;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final spacing = _tokens.spacing;
    final position = ref.watch(cashPositionProvider(business.id)).value;
    final chart = ref
        .watch(
          forecastChartProvider((
            businessId: business.id,
            horizon: _briefHorizon,
          )),
        )
        .value;
    final startingCash = position == null || position.isEmpty
        ? null
        : position.points.last.balanceKobo;
    final status = _status(chart);
    return SingleChildScrollView(
      padding: EdgeInsets.all(spacing.s2),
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
                  width: _buttonHeight,
                  height: _buttonHeight,
                  child: Icon(Icons.description_outlined, color: _tokens.ink),
                ),
              ),
              SizedBox(width: spacing.s1),
              Expanded(
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    Text(
                      'EXECUTIVE CASH FLOW BRIEF',
                      style: TextStyle(
                        fontWeight: FontWeight.w900,
                        fontSize: _tokens.type.bodySmall,
                      ),
                    ),
                    Text(
                      '${business.name} • $_briefHorizon-Day Liquidity Report',
                      style: TextStyle(
                        color: _tokens.slate,
                        fontSize: _tokens.type.caption,
                      ),
                    ),
                  ],
                ),
              ),
              IconButton(
                key: const Key('brief-print'),
                tooltip: 'Print',
                onPressed: () =>
                    _snack(context, 'Printing is not in the app yet.'),
                icon: const Icon(Icons.print_outlined),
              ),
              IconButton(
                key: const Key('brief-close'),
                tooltip: 'Close',
                onPressed: () => Navigator.of(context).pop(),
                icon: const Icon(Icons.close),
              ),
            ],
          ),
          SizedBox(height: spacing.s2),
          _Box(
            child: Row(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Expanded(
                  child: Column(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: [
                      _tiny('REPORTING ENTITY'),
                      Text(
                        business.name,
                        style: TextStyle(
                          fontWeight: FontWeight.w900,
                          fontSize: _tokens.type.body,
                        ),
                      ),
                      Text(
                        'Currency ${business.currency}',
                        style: TextStyle(
                          color: _tokens.slate,
                          fontSize: _tokens.type.caption,
                        ),
                      ),
                    ],
                  ),
                ),
                Column(
                  crossAxisAlignment: CrossAxisAlignment.end,
                  children: [
                    _tiny('Generated via Solvix'),
                    Text(
                      formatDay(DateTime.now().toUtc()),
                      style: TextStyle(
                        fontFamily: _tokens.type.figureFamily,
                        fontSize: _tokens.type.caption,
                      ),
                    ),
                  ],
                ),
              ],
            ),
          ),
          SizedBox(height: spacing.s1),
          Container(
            key: const Key('brief-status'),
            decoration: BoxDecoration(
              color: status.fill,
              borderRadius: BorderRadius.circular(_tokens.radiusCard),
              border: Border.all(color: _tokens.ink, width: _tokens.outline),
            ),
            padding: EdgeInsets.all(spacing.s2),
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Row(
                  children: [
                    Icon(status.icon, size: 18),
                    SizedBox(width: spacing.hairline),
                    Expanded(
                      child: Text(
                        status.title,
                        style: const TextStyle(fontWeight: FontWeight.w900),
                      ),
                    ),
                  ],
                ),
                Text(status.body),
              ],
            ),
          ),
          SizedBox(height: spacing.s1),
          Row(
            children: [
              Expanded(
                child: _Figure(
                  label: 'STARTING CASH',
                  value: startingCash == null
                      ? notAvailable
                      : formatNaira(startingCash),
                ),
              ),
              SizedBox(width: spacing.s1),
              Expanded(
                child: _Figure(
                  label: 'SAFETY FLOOR',
                  value: formatNaira(business.operatingReserveKobo),
                ),
              ),
            ],
          ),
          SizedBox(height: spacing.s1),
          Row(
            children: [
              const Expanded(
                child: _Figure(
                  label: 'TOTAL EXPECTED INFLOWS',
                  value: notAvailable,
                ),
              ),
              SizedBox(width: spacing.s1),
              const Expanded(
                child: _Figure(
                  label: 'TOTAL EXPECTED OUTFLOWS',
                  value: notAvailable,
                ),
              ),
            ],
          ),
          SizedBox(height: spacing.s1),
          _Box(
            fill: _tokens.yellowSoft,
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                const Text(
                  'BURN RATE & RUNWAY CALCULUS',
                  style: TextStyle(fontWeight: FontWeight.w900),
                ),
                SizedBox(height: spacing.hairline),
                Text(
                  'The forecast gives balances only, so a burn rate and a '
                  'runway to zero are not available.',
                  style: TextStyle(fontSize: _tokens.type.bodySmall),
                ),
              ],
            ),
          ),
          SizedBox(height: spacing.s1),
          _Box(
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                const Text(
                  'ACCOUNTS RECEIVABLE EXPOSURE',
                  style: TextStyle(fontWeight: FontWeight.w900),
                ),
                SizedBox(height: spacing.hairline),
                Text(
                  'Invoices are not in the app yet.',
                  style: TextStyle(
                    color: _tokens.slate,
                    fontSize: _tokens.type.bodySmall,
                  ),
                ),
              ],
            ),
          ),
          SizedBox(height: spacing.s2),
          Row(
            children: [
              Expanded(
                child: FilledButton.icon(
                  key: const Key('brief-csv'),
                  onPressed: () => _snack(
                    context,
                    'Downloading projections is not in the app yet.',
                  ),
                  style: FilledButton.styleFrom(
                    minimumSize: const Size(0, _buttonHeight),
                    backgroundColor: _tokens.ink,
                    foregroundColor: _tokens.yellow,
                  ),
                  icon: const Icon(Icons.file_download_outlined, size: 18),
                  label: const Text('Download CSV Projections'),
                ),
              ),
              SizedBox(width: spacing.s1),
              OutlinedButton(
                key: const Key('brief-close-button'),
                onPressed: () => Navigator.of(context).pop(),
                style: OutlinedButton.styleFrom(
                  minimumSize: const Size(72, _buttonHeight),
                  foregroundColor: _tokens.ink,
                ),
                child: const Text('Close'),
              ),
            ],
          ),
        ],
      ),
    );
  }

  _Status _status(ForecastChart? chart) {
    final reserve = formatNaira(business.operatingReserveKobo);
    if (chart == null || !chart.hasForecast) {
      return _Status(
        _tokens.tan,
        Icons.hourglass_empty,
        'RUNWAY NOT KNOWN YET',
        'There is no stored forecast yet. Create one on the Forecast tab to '
            'see how the balance compares with your reserve of $reserve.',
      );
    }
    final lowest = chart.forecast[lowestBandIndex(chart.forecast)];
    final breach = chart.firstBreachDay;
    if (breach != null) {
      return _Status(
        _tokens.pinkTint,
        Icons.warning_amber_rounded,
        'DIP AHEAD',
        'The forecast band drops below your reserve of $reserve on '
            '${formatDay(breach)}. Lowest point of the band '
            '${formatNaira(lowest.lowerKobo)}.',
      );
    }
    return _Status(
      _tokens.mintTint,
      Icons.check_circle_outline,
      'RUNWAY PROTECTED',
      'The forecast band stays above your reserve of $reserve for the next '
          '$_briefHorizon days. Lowest point of the band '
          '${formatNaira(lowest.lowerKobo)} on ${formatDay(lowest.day)}.',
    );
  }

  Widget _tiny(String text) => Text(
    text,
    style: TextStyle(
      color: _tokens.slateLight,
      fontSize: _tokens.type.caption,
      fontWeight: FontWeight.w800,
      letterSpacing: 0.6,
    ),
  );
}

class _Status {
  const _Status(this.fill, this.icon, this.title, this.body);

  final Color fill;
  final IconData icon;
  final String title;
  final String body;
}

class _Box extends StatelessWidget {
  const _Box({required this.child, this.fill});

  final Widget child;
  final Color? fill;

  @override
  Widget build(BuildContext context) {
    return DecoratedBox(
      decoration: BoxDecoration(
        color: fill ?? _tokens.card,
        borderRadius: BorderRadius.circular(_tokens.radiusCard),
        border: Border.all(color: _tokens.ink, width: _tokens.outline),
      ),
      child: Padding(padding: EdgeInsets.all(_tokens.spacing.s2), child: child),
    );
  }
}

class _Figure extends StatelessWidget {
  const _Figure({required this.label, required this.value});

  final String label;
  final String value;

  @override
  Widget build(BuildContext context) {
    final missing = value == notAvailable;
    return _Box(
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Text(
            label,
            style: TextStyle(
              color: _tokens.slateLight,
              fontSize: _tokens.type.caption,
              fontWeight: FontWeight.w800,
            ),
          ),
          FittedBox(
            fit: BoxFit.scaleDown,
            alignment: Alignment.centerLeft,
            child: Text(
              value,
              style: TextStyle(
                fontFamily: _tokens.type.figureFamily,
                fontWeight: FontWeight.w800,
                color: missing ? _tokens.slateLight : _tokens.ink,
              ),
            ),
          ),
        ],
      ),
    );
  }
}
