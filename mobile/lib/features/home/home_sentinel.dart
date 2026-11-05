import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:solvix/core/theme/tokens.dart';
import 'package:solvix/features/business/business.dart';
import 'package:solvix/features/home/home_models.dart';
import 'package:solvix/features/home/home_providers.dart';
import 'package:solvix/shared/soft_card.dart';
import 'package:solvix/shared/tone_chip.dart';

const AppTokens _tokens = AppTokens.light;
const double _linkMinHeight = 48;
const int _shownAlerts = 3;

/// The open alerts of a business, or a plain line when there are none or the
/// check failed. Tapping an alert opens the Alerts tab.
class HomeSentinel extends ConsumerWidget {
  const HomeSentinel({
    required this.business,
    required this.onOpenAlerts,
    super.key,
  });

  final Business business;
  final VoidCallback onOpenAlerts;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final spacing = _tokens.spacing;
    final alerts = ref.watch(alertsProvider(business.id));
    final open =
        alerts.value?.where((alert) => alert.isOpen).toList(growable: false) ??
        const <AlertSummary>[];
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        Row(
          children: [
            Icon(Icons.shield_outlined, size: 18, color: _tokens.ink),
            SizedBox(width: spacing.s1),
            Flexible(
              child: Text(
                'Active warning sentinel',
                style: TextStyle(
                  fontWeight: FontWeight.w800,
                  fontSize: _tokens.type.body,
                ),
              ),
            ),
            SizedBox(width: spacing.s1),
            if (alerts.hasValue)
              ToneChip(
                key: const Key('sentinel-count'),
                label: '${open.length}',
                tone: open.isEmpty ? ChipTone.grey : ChipTone.red,
              ),
            const Spacer(),
            Semantics(
              button: true,
              label: 'All alerts',
              excludeSemantics: true,
              onTap: onOpenAlerts,
              child: InkWell(
                onTap: onOpenAlerts,
                child: ConstrainedBox(
                  constraints: const BoxConstraints(minHeight: _linkMinHeight),
                  child: Center(
                    child: Text(
                      'All alerts',
                      style: TextStyle(
                        color: _tokens.sapphire,
                        fontWeight: FontWeight.w800,
                        fontSize: _tokens.type.bodySmall,
                      ),
                    ),
                  ),
                ),
              ),
            ),
          ],
        ),
        if (alerts.hasError)
          const _Message(
            'Could not check alerts. Pull down to try again.',
            key: Key('sentinel-error'),
          )
        else if (alerts.hasValue && open.isEmpty)
          const _Message(
            'No open alerts. Nothing needs your attention right now.',
            key: Key('sentinel-empty'),
          )
        else
          for (final alert in open.take(_shownAlerts)) ...[
            SizedBox(height: spacing.s1),
            _AlertRow(alert: alert, onTap: onOpenAlerts),
          ],
      ],
    );
  }
}

class _Message extends StatelessWidget {
  const _Message(this.text, {super.key});

  final String text;

  @override
  Widget build(BuildContext context) {
    return Padding(
      padding: EdgeInsets.symmetric(vertical: _tokens.spacing.s1),
      child: Text(
        text,
        style: TextStyle(color: _tokens.slate, fontSize: _tokens.type.body),
      ),
    );
  }
}

class _AlertRow extends StatelessWidget {
  const _AlertRow({required this.alert, required this.onTap});

  final AlertSummary alert;
  final VoidCallback onTap;

  @override
  Widget build(BuildContext context) {
    final spacing = _tokens.spacing;
    final critical = alert.severity == 'critical';
    return Semantics(
      button: true,
      label: 'Alert. ${alert.text} Opens Alerts.',
      excludeSemantics: true,
      child: InkWell(
        onTap: onTap,
        borderRadius: BorderRadius.circular(_tokens.radiusCard + 4),
        child: SoftCard(
          fill: critical ? _tokens.pinkTint : _tokens.amberTint,
          child: Row(
            children: [
              ToneChip(
                label: critical ? 'Critical' : 'Warning',
                tone: critical ? ChipTone.red : ChipTone.amber,
                icon: Icons.warning_amber_rounded,
              ),
              SizedBox(width: spacing.s1),
              Expanded(
                child: Text(
                  alert.text,
                  style: TextStyle(
                    color: critical ? _tokens.alertText : _tokens.ink,
                    fontWeight: FontWeight.w700,
                    fontSize: _tokens.type.body,
                  ),
                ),
              ),
              Icon(Icons.chevron_right, color: _tokens.slate),
            ],
          ),
        ),
      ),
    );
  }
}
