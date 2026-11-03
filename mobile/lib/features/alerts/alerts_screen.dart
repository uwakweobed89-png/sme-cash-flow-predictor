import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:solvix/core/dates.dart';
import 'package:solvix/core/money.dart';
import 'package:solvix/core/theme/tokens.dart';
import 'package:solvix/features/alerts/alert_ack_action.dart';
import 'package:solvix/features/business/business.dart';
import 'package:solvix/features/home/home_models.dart';
import 'package:solvix/features/home/home_providers.dart';
import 'package:solvix/features/shell/shell_header.dart';
import 'package:solvix/shared/app_sheet.dart';
import 'package:solvix/shared/async_view.dart';
import 'package:solvix/shared/soft_card.dart';
import 'package:solvix/shared/tone_chip.dart';

const AppTokens _tokens = AppTokens.light;
const String _ruleNote =
    'An alert opens when the forecast band falls below your operating '
    'reserve. It is a prompt to look at the numbers, not a promise about '
    'what will happen.';

enum _Filter { all, active }

String _kindTitle(String? kind) =>
    kind == 'low_balance' || kind == null ? 'Balance below reserve' : 'Alert';

/// The business's alerts: the reserve sentinel card, an All | Active
/// control with real counts, and one row per alert (open first). A row opens
/// a sheet with the figures behind the alert.
class AlertsScreen extends ConsumerStatefulWidget {
  const AlertsScreen({required this.business, super.key});

  final Business business;

  @override
  ConsumerState<AlertsScreen> createState() => _AlertsScreenState();
}

class _AlertsScreenState extends ConsumerState<AlertsScreen> {
  _Filter _filter = _Filter.all;

  @override
  Widget build(BuildContext context) {
    final spacing = _tokens.spacing;
    final business = widget.business;
    final alerts = ref.watch(alertsProvider(business.id));
    return RefreshIndicator(
      onRefresh: () async {
        ref.invalidate(alertsProvider(business.id));
        await ref
            .read(alertsProvider(business.id).future)
            .catchError((Object _) => const <AlertSummary>[]);
      },
      child: ListView(
        padding: EdgeInsets.all(spacing.s2),
        children: [
          ShellHeader(business: business),
          _SentinelCard(business: business),
          SizedBox(height: spacing.s2),
          AsyncView<List<AlertSummary>>(
            value: alerts,
            onRetry: () => ref.invalidate(alertsProvider(business.id)),
            ready: (list) => _AlertList(
              business: business,
              alerts: list,
              filter: _filter,
              onFilter: (next) => setState(() => _filter = next),
            ),
          ),
        ],
      ),
    );
  }
}

class _SentinelCard extends StatelessWidget {
  const _SentinelCard({required this.business});

  final Business business;

  @override
  Widget build(BuildContext context) {
    final spacing = _tokens.spacing;
    return SoftCard(
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Row(
            children: [
              ExcludeSemantics(
                child: DecoratedBox(
                  decoration: BoxDecoration(
                    color: _tokens.pinkTint,
                    borderRadius: BorderRadius.circular(_tokens.radiusCard),
                  ),
                  child: SizedBox(
                    width: 44,
                    height: 44,
                    child: Icon(
                      Icons.shield_outlined,
                      color: _tokens.alertText,
                    ),
                  ),
                ),
              ),
              SizedBox(width: spacing.s2),
              Expanded(
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    const Text(
                      'Operating reserve sentinel',
                      style: TextStyle(
                        fontWeight: FontWeight.w900,
                        fontSize: 18,
                      ),
                    ),
                    Text(
                      'Floor set at '
                      '${formatNaira(business.operatingReserveKobo)}',
                      style: TextStyle(color: _tokens.slate, fontSize: 14),
                    ),
                  ],
                ),
              ),
            ],
          ),
          SizedBox(height: spacing.s2),
          DecoratedBox(
            decoration: BoxDecoration(
              color: _tokens.blueTint,
              borderRadius: BorderRadius.circular(
                spacing.s1 + spacing.hairline,
              ),
            ),
            child: Padding(
              padding: EdgeInsets.all(spacing.s1 + spacing.hairline),
              child: Text(
                _ruleNote,
                style: TextStyle(color: _tokens.ink, fontSize: 14, height: 1.4),
              ),
            ),
          ),
        ],
      ),
    );
  }
}

class _AlertList extends StatelessWidget {
  const _AlertList({
    required this.business,
    required this.alerts,
    required this.filter,
    required this.onFilter,
  });

  final Business business;
  final List<AlertSummary> alerts;
  final _Filter filter;
  final ValueChanged<_Filter> onFilter;

  @override
  Widget build(BuildContext context) {
    final spacing = _tokens.spacing;
    final ordered = [
      ...alerts.where((alert) => alert.isOpen),
      ...alerts.where((alert) => !alert.isOpen),
    ];
    final active = ordered.where((alert) => alert.isOpen).toList();
    final shown = filter == _Filter.all ? ordered : active;
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        _FilterBar(
          filter: filter,
          allCount: ordered.length,
          activeCount: active.length,
          onFilter: onFilter,
        ),
        SizedBox(height: spacing.s2),
        if (ordered.isEmpty)
          const _AllClear()
        else if (shown.isEmpty)
          Padding(
            padding: EdgeInsets.symmetric(vertical: spacing.s2),
            child: Text(
              'No active alerts.',
              style: TextStyle(color: _tokens.slate, fontSize: 16),
            ),
          )
        else
          for (final alert in shown) ...[
            _AlertRow(
              key: ValueKey(alert.id),
              business: business,
              alert: alert,
            ),
            SizedBox(height: spacing.s2),
          ],
      ],
    );
  }
}

class _FilterBar extends StatelessWidget {
  const _FilterBar({
    required this.filter,
    required this.allCount,
    required this.activeCount,
    required this.onFilter,
  });

  final _Filter filter;
  final int allCount;
  final int activeCount;
  final ValueChanged<_Filter> onFilter;

  @override
  Widget build(BuildContext context) {
    return DecoratedBox(
      decoration: BoxDecoration(
        color: _tokens.hairlineBorder,
        borderRadius: BorderRadius.circular(_tokens.radiusCard),
      ),
      child: Padding(
        padding: EdgeInsets.all(_tokens.spacing.hairline),
        child: Row(
          children: [
            Expanded(
              child: _Segment(
                label: 'All alerts ($allCount)',
                selected: filter == _Filter.all,
                onTap: () => onFilter(_Filter.all),
              ),
            ),
            Expanded(
              child: _Segment(
                label: 'Active ($activeCount)',
                selected: filter == _Filter.active,
                onTap: () => onFilter(_Filter.active),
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
    required this.label,
    required this.selected,
    required this.onTap,
  });

  final String label;
  final bool selected;
  final VoidCallback onTap;

  @override
  Widget build(BuildContext context) {
    final radius = BorderRadius.circular(_tokens.radiusCard - 4);
    return Semantics(
      button: true,
      selected: selected,
      label: label,
      child: InkWell(
        onTap: onTap,
        borderRadius: radius,
        child: ExcludeSemantics(
          child: DecoratedBox(
            decoration: BoxDecoration(
              color: selected ? _tokens.card : Colors.transparent,
              borderRadius: radius,
            ),
            child: SizedBox(
              height: 44,
              child: Center(
                child: FittedBox(
                  fit: BoxFit.scaleDown,
                  child: Text(
                    label,
                    style: TextStyle(
                      fontWeight: FontWeight.w800,
                      color: selected ? _tokens.ink : _tokens.slate,
                    ),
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

class _AllClear extends StatelessWidget {
  const _AllClear();

  @override
  Widget build(BuildContext context) {
    final spacing = _tokens.spacing;
    return SoftCard(
      child: Column(
        children: [
          ExcludeSemantics(
            child: DecoratedBox(
              decoration: BoxDecoration(
                color: _tokens.mintTint,
                borderRadius: BorderRadius.circular(_tokens.radiusCard),
              ),
              child: SizedBox(
                width: 56,
                height: 56,
                child: Icon(Icons.check_circle_outline, color: _tokens.emerald),
              ),
            ),
          ),
          SizedBox(height: spacing.s1),
          Text(
            'All clear',
            style: Theme.of(context).textTheme.titleLarge
                ?.copyWith(fontWeight: FontWeight.w900),
          ),
          SizedBox(height: spacing.hairline),
          Text(
            'Nothing needs your attention right now.',
            textAlign: TextAlign.center,
            style: TextStyle(color: _tokens.slate, fontSize: 16),
          ),
        ],
      ),
    );
  }
}

class _AlertRow extends StatelessWidget {
  const _AlertRow({required this.business, required this.alert, super.key});

  final Business business;
  final AlertSummary alert;

  @override
  Widget build(BuildContext context) {
    final spacing = _tokens.spacing;
    final critical = alert.severity == 'critical';
    final breach = alert.firstBreachDay;
    final shortfall = alert.shortfallKobo;
    return SoftCard(
      padding: EdgeInsets.zero,
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          Semantics(
            key: Key('alert-row-${alert.id}'),
            button: true,
            label:
                '${_kindTitle(alert.kind)}, ${alert.severity}'
                '${alert.isAcknowledged ? ', acknowledged' : ''}. '
                'Opens details.',
            child: InkWell(
              onTap: () => _openSheet(context),
              borderRadius: BorderRadius.circular(_tokens.radiusCard + 4),
              child: ExcludeSemantics(
                child: Padding(
                  padding: EdgeInsets.all(spacing.s2),
                  child: Row(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: [
                      DecoratedBox(
                        decoration: BoxDecoration(
                          color: critical
                              ? _tokens.pinkTint
                              : _tokens.amberTint,
                          borderRadius: BorderRadius.circular(
                            _tokens.radiusCard,
                          ),
                        ),
                        child: SizedBox(
                          width: 40,
                          height: 40,
                          child: Icon(
                            critical
                                ? Icons.error_outline
                                : Icons.warning_amber_rounded,
                            color: critical ? _tokens.alertText : _tokens.amber,
                          ),
                        ),
                      ),
                      SizedBox(width: spacing.s2),
                      Expanded(
                        child: Column(
                          crossAxisAlignment: CrossAxisAlignment.start,
                          children: [
                            Wrap(
                              spacing: spacing.s1,
                              runSpacing: spacing.hairline,
                              children: [
                                ToneChip(
                                  label: critical ? 'Critical' : 'Warning',
                                  tone: critical
                                      ? ChipTone.red
                                      : ChipTone.amber,
                                ),
                                if (alert.isAcknowledged)
                                  const ToneChip(
                                    label: 'Acknowledged',
                                    tone: ChipTone.grey,
                                  ),
                              ],
                            ),
                            SizedBox(height: spacing.hairline),
                            Text(
                              _kindTitle(alert.kind),
                              style: const TextStyle(
                                fontWeight: FontWeight.w900,
                                fontSize: 16,
                              ),
                            ),
                            if (breach != null)
                              Text(
                                'First day: ${formatDay(breach)}',
                                style: TextStyle(
                                  color: _tokens.slate,
                                  fontSize: 14,
                                ),
                              ),
                            if (shortfall != null && shortfall > 0)
                              Text(
                                'Band low is ${formatNaira(shortfall)} under '
                                'your reserve',
                                style: TextStyle(
                                  color: _tokens.alertText,
                                  fontSize: 14,
                                  fontWeight: FontWeight.w700,
                                ),
                              ),
                          ],
                        ),
                      ),
                      Icon(Icons.chevron_right, color: _tokens.slateLight),
                    ],
                  ),
                ),
              ),
            ),
          ),
          if (alert.isOpen)
            Padding(
              padding: EdgeInsets.fromLTRB(
                spacing.s2,
                0,
                spacing.s2,
                spacing.s2,
              ),
              child: AlertAckAction(business: business, alert: alert),
            ),
        ],
      ),
    );
  }

  void _openSheet(BuildContext context) {
    showAppSheet<void>(
      context: context,
      title: 'Alert details',
      builder: (_) => _AlertSheet(business: business, alertId: alert.id),
    );
  }
}

/// The sheet reads the live list, so a reload (after a changed severity, for
/// example) shows the alert as it is now rather than as it was when opened.
class _AlertSheet extends ConsumerWidget {
  const _AlertSheet({required this.business, required this.alertId});

  final Business business;
  final String alertId;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final spacing = _tokens.spacing;
    final list = ref.watch(alertsProvider(business.id)).value;
    AlertSummary? alert;
    for (final item in list ?? const <AlertSummary>[]) {
      if (item.id == alertId) alert = item;
    }
    if (alert == null) {
      return Text(
        'This alert is no longer available.',
        key: const Key('alert-sheet'),
        style: TextStyle(color: _tokens.slate, fontSize: 16),
      );
    }
    final critical = alert.severity == 'critical';
    final rows = <(String, String, bool)>[
      if (alert.firstBreachDay != null)
        ('First day below reserve', formatDay(alert.firstBreachDay!), false),
      if (alert.lowerKobo != null)
        ('Band low that day', formatNaira(alert.lowerKobo!), false),
      if (alert.medianKobo != null)
        ('Middle estimate that day', formatNaira(alert.medianKobo!), false),
      if (alert.reserveKobo != null)
        ('Operating reserve', formatNaira(alert.reserveKobo!), false),
      if ((alert.shortfallKobo ?? 0) > 0)
        ('Short of the reserve by', formatNaira(alert.shortfallKobo!), true),
      if (alert.forecastRunId != null)
        ('Forecast run', alert.forecastRunId!, false),
    ];
    return Column(
      key: const Key('alert-sheet'),
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        Wrap(
          spacing: spacing.s1,
          runSpacing: spacing.hairline,
          children: [
            ToneChip(
              label: critical ? 'Critical' : 'Warning',
              tone: critical ? ChipTone.red : ChipTone.amber,
            ),
            if (alert.isAcknowledged)
              const ToneChip(label: 'Acknowledged', tone: ChipTone.grey),
          ],
        ),
        SizedBox(height: spacing.s1),
        Text(alert.text, style: const TextStyle(fontSize: 16, height: 1.5)),
        if (rows.isNotEmpty) ...[
          SizedBox(height: spacing.s2),
          SoftCard(
            fill: _tokens.paper,
            child: Column(
              children: [
                for (final row in rows)
                  Padding(
                    padding: EdgeInsets.symmetric(vertical: spacing.hairline),
                    child: Row(
                      crossAxisAlignment: CrossAxisAlignment.start,
                      children: [
                        Expanded(
                          child: Text(
                            row.$1,
                            style: TextStyle(
                              color: _tokens.slate,
                              fontSize: 14,
                            ),
                          ),
                        ),
                        SizedBox(width: spacing.s1),
                        Flexible(
                          child: Text(
                            row.$2,
                            textAlign: TextAlign.end,
                            style: TextStyle(
                              fontFamily: _tokens.type.figureFamily,
                              fontSize: 14,
                              fontWeight: FontWeight.w800,
                              color: row.$3 ? _tokens.alertText : _tokens.ink,
                            ),
                          ),
                        ),
                      ],
                    ),
                  ),
              ],
            ),
          ),
        ],
        SizedBox(height: spacing.s2),
        Text(
          'Alerts come from the experimental forecast. They are a prompt to '
          'look at the numbers, not a promise about what will happen.',
          style: TextStyle(color: _tokens.slate, fontSize: 12, height: 1.4),
        ),
        if (alert.isOpen) ...[
          SizedBox(height: spacing.s2),
          AlertAckAction(
            business: business,
            alert: alert,
            onAcknowledged: () => Navigator.of(context).pop(),
          ),
        ],
      ],
    );
  }
}
