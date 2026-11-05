import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:solvix/core/theme/tokens.dart';
import 'package:solvix/features/business/business.dart';
import 'package:solvix/features/forecast/forecast_providers.dart';
import 'package:solvix/features/home/home_action_tiles.dart';
import 'package:solvix/features/home/home_models.dart';
import 'package:solvix/features/home/home_position_card.dart';
import 'package:solvix/features/home/home_providers.dart';
import 'package:solvix/features/home/home_sentinel.dart';
import 'package:solvix/features/home/home_trajectory_card.dart';
import 'package:solvix/features/more/more_screen.dart';
import 'package:solvix/features/shell/shell_header.dart';
import 'package:solvix/features/shell/shell_providers.dart';
import 'package:solvix/features/transactions/transactions_screen.dart';
import 'package:solvix/shared/soft_card.dart';
import 'package:solvix/shared/tone_chip.dart';

const AppTokens _tokens = AppTokens.light;
const double _initialBox = 40;

/// Home: the business, the cash position, quick actions, a forecast preview
/// and the open alerts.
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
    void openTab(int tab) => ref.read(shellTabProvider.notifier).select(tab);
    return RefreshIndicator(
      onRefresh: () async {
        ref.invalidate(alertsProvider(business.id));
        ref.invalidate(cashPositionProvider(business.id));
        ref.invalidate(
          forecastChartProvider((
            businessId: business.id,
            horizon: homePreviewHorizon,
          )),
        );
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
          _BusinessRow(business: business),
          SizedBox(height: spacing.s2),
          HomePositionCard(business: business),
          SizedBox(height: spacing.s2),
          HomeActionTiles(
            actions: [
              HomeAction(
                icon: Icons.play_arrow_rounded,
                title: 'Run forecast',
                subtitle: 'Next $homePreviewHorizon days',
                fill: _tokens.blueTint,
                iconColor: _tokens.sapphire,
                onTap: () => openTab(tabForecast),
              ),
              HomeAction(
                icon: Icons.tune,
                title: 'Simulate',
                subtitle: 'Hypotheticals',
                fill: _tokens.purpleTint,
                iconColor: _tokens.purple,
                onTap: () => openTab(tabSimulate),
              ),
              HomeAction(
                icon: Icons.receipt_long_outlined,
                title: 'Transactions',
                subtitle: 'Every entry',
                fill: _tokens.mintTint,
                iconColor: _tokens.emerald,
                onTap: () => openFramedPage(
                  context,
                  business,
                  (current) => TransactionsScreen(business: current),
                  backLabel: 'Back to Home',
                ),
              ),
            ],
          ),
          SizedBox(height: spacing.s2),
          HomeTrajectoryCard(
            business: business,
            onViewFull: () => openTab(tabForecast),
          ),
          SizedBox(height: spacing.s2),
          HomeSentinel(business: business, onOpenAlerts: onOpenAlerts),
        ],
      ),
    );
  }
}

/// The business this page is about: its initial, its name and its currency.
class _BusinessRow extends StatelessWidget {
  const _BusinessRow({required this.business});

  final Business business;

  @override
  Widget build(BuildContext context) {
    final spacing = _tokens.spacing;
    final trimmed = business.name.trim();
    final letter = trimmed.isEmpty
        ? '?'
        : String.fromCharCodes(trimmed.runes.take(1)).toUpperCase();
    return SoftCard(
      padding: EdgeInsets.symmetric(
        horizontal: spacing.s2,
        vertical: spacing.s1,
      ),
      child: Row(
        children: [
          ExcludeSemantics(
            child: DecoratedBox(
              decoration: BoxDecoration(
                color: _tokens.sapphire,
                borderRadius: BorderRadius.circular(spacing.s1),
              ),
              child: SizedBox(
                width: _initialBox,
                height: _initialBox,
                child: Center(
                  child: Text(
                    letter,
                    style: TextStyle(
                      color: _tokens.card,
                      fontWeight: FontWeight.w900,
                      fontSize: _tokens.type.title,
                    ),
                  ),
                ),
              ),
            ),
          ),
          SizedBox(width: spacing.s1),
          Expanded(
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Text(
                  business.name,
                  maxLines: 1,
                  overflow: TextOverflow.ellipsis,
                  style: TextStyle(
                    fontWeight: FontWeight.w800,
                    fontSize: _tokens.type.body,
                  ),
                ),
                Text(
                  'Currency ${business.currency}',
                  style: TextStyle(
                    color: _tokens.slateLight,
                    fontSize: _tokens.type.caption,
                  ),
                ),
              ],
            ),
          ),
          if (business.isDemo)
            const ToneChip(label: 'Demo', tone: ChipTone.yellow),
        ],
      ),
    );
  }
}
