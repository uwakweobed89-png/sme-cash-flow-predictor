import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:solvix/core/theme/tokens.dart';
import 'package:solvix/features/business/business.dart';
import 'package:solvix/features/home/cash_flow_section.dart';
import 'package:solvix/features/home/cash_position_card.dart';
import 'package:solvix/features/home/categories_section.dart';
import 'package:solvix/features/home/home_models.dart';
import 'package:solvix/features/home/home_providers.dart';
import 'package:solvix/features/shell/shell_header.dart';
import 'package:solvix/shared/soft_card.dart';
import 'package:solvix/shared/tone_chip.dart';

const AppTokens _tokens = AppTokens.light;

/// Home: the alert banner (when one is open) above the cash position.
class HomeScreen extends ConsumerWidget {
  const HomeScreen({
    required this.business,
    required this.onOpenAlerts,
    super.key,
  });

  final Business business;
  final VoidCallback onOpenAlerts;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final spacing = _tokens.spacing;
    // The banner is a prompt, not the page: while alerts load, or if they
    // fail to load, the rest of Home still shows.
    final alerts = ref.watch(alertsProvider(business.id)).value;
    final open = alerts?.where((alert) => alert.isOpen).firstOrNull;
    return RefreshIndicator(
      onRefresh: () async {
        ref.invalidate(alertsProvider(business.id));
        ref.invalidate(cashPositionProvider(business.id));
        ref.invalidate(cashFlowProvider(business.id));
        ref.invalidate(categoriesProvider(business.id));
        await ref
            .read(cashPositionProvider(business.id).future)
            .catchError(
              (Object _) => const CashPosition(state: 'empty', points: []),
            );
      },
      child: ListView(
        padding: EdgeInsets.all(spacing.s2),
        children: [
          ShellHeader(business: business),
          if (open != null) ...[
            _AlertBanner(alert: open, onTap: onOpenAlerts),
            SizedBox(height: spacing.s2),
          ],
          CashPositionCard(business: business),
          SizedBox(height: spacing.s2),
          CashFlowSection(business: business),
          SizedBox(height: spacing.s2),
          CategoriesSection(business: business),
        ],
      ),
    );
  }
}

class _AlertBanner extends StatelessWidget {
  const _AlertBanner({required this.alert, required this.onTap});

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
