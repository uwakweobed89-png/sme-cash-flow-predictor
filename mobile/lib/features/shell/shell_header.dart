import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:solvix/core/theme/tokens.dart';
import 'package:solvix/features/auth/auth_providers.dart';
import 'package:solvix/features/business/business.dart';
import 'package:solvix/features/more/more_sheets.dart';
import 'package:solvix/features/shell/count_badge.dart';
import 'package:solvix/features/shell/shell_providers.dart';
import 'package:solvix/shared/hard_widgets.dart';
import 'package:solvix/shared/tone_chip.dart';

const AppTokens _tokens = AppTokens.light;
const double _buttonSize = 48;

/// The card at the top of each main tab: the business, the alert bell and
/// the way to More. It is the first item of the page, so it scrolls away.
/// The identity line shows the signed-in email; there is no user name,
/// avatar photo or plan because the app has no profile data.
class ShellHeader extends ConsumerWidget {
  const ShellHeader({required this.business, super.key});

  final Business business;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final spacing = _tokens.spacing;
    final open = ref.watch(openAlertCountProvider(business.id));
    final unknown = ref.watch(alertsCheckFailedProvider(business.id));
    final email = ref.read(authRepositoryProvider).currentUserEmail;
    return Padding(
      padding: EdgeInsets.only(bottom: spacing.s2),
      child: HardCard(
        size: HardShadowSize.panel,
        child: Row(
          children: [
            Expanded(
              child: Semantics(
                button: true,
                label: 'Profile',
                child: InkWell(
                  key: const Key('header-profile'),
                  borderRadius: BorderRadius.circular(_tokens.radiusCard),
                  onTap: () => showProfileSheet(context, business),
                  child: Row(
                    children: [
                      _Initial(name: business.name),
                      SizedBox(width: spacing.s1),
                      Expanded(
                        child: Column(
                          crossAxisAlignment: CrossAxisAlignment.start,
                          children: [
                            Text(
                              business.name,
                              maxLines: 2,
                              overflow: TextOverflow.ellipsis,
                              style: const TextStyle(
                                fontWeight: FontWeight.w900,
                                fontSize: 18,
                              ),
                            ),
                            if (business.isDemo) ...[
                              SizedBox(height: spacing.hairline),
                              const ToneChip(
                                label: 'Demo',
                                tone: ChipTone.yellow,
                              ),
                            ],
                            if (email != null && email.isNotEmpty) ...[
                              SizedBox(height: spacing.hairline),
                              Row(
                                children: [
                                  Icon(
                                    Icons.verified_user_outlined,
                                    size: 14,
                                    color: _tokens.emerald,
                                  ),
                                  SizedBox(width: spacing.hairline),
                                  Expanded(
                                    child: Text(
                                      email,
                                      maxLines: 1,
                                      overflow: TextOverflow.ellipsis,
                                      style: TextStyle(
                                        color: _tokens.emerald,
                                        fontSize: _tokens.type.caption,
                                        fontWeight: FontWeight.w700,
                                      ),
                                    ),
                                  ),
                                ],
                              ),
                            ],
                          ],
                        ),
                      ),
                    ],
                  ),
                ),
              ),
            ),
            SizedBox(width: spacing.s1),
            _RoundButton(
              key: const Key('header-bell'),
              icon: Icons.notifications_none,
              label: open > 0
                  ? 'Alerts, $open open'
                  : unknown
                  ? 'Alerts, could not check'
                  : 'Alerts',
              badge: open,
              unknown: unknown,
              onTap: () => _goToTab(context, ref, tabAlerts),
            ),
            _RoundButton(
              key: const Key('header-gear'),
              icon: Icons.settings_outlined,
              label: 'Settings and more',
              onTap: () => _goToTab(context, ref, tabMore),
            ),
          ],
        ),
      ),
    );
  }
}

/// Switches tab, first closing any page opened from More so the tab shows.
void _goToTab(BuildContext context, WidgetRef ref, int tab) {
  Navigator.of(context).popUntil((route) => route.isFirst);
  ref.read(shellTabProvider.notifier).select(tab);
}

class _Initial extends StatelessWidget {
  const _Initial({required this.name});

  final String name;

  @override
  Widget build(BuildContext context) {
    final trimmed = name.trim();
    final letter = trimmed.isEmpty
        ? '?'
        : String.fromCharCodes(trimmed.runes.take(1)).toUpperCase();
    return ExcludeSemantics(
      child: DecoratedBox(
        decoration: BoxDecoration(
          color: _tokens.yellowSoft,
          borderRadius: BorderRadius.circular(_tokens.radiusCard),
          border: Border.all(color: _tokens.ink, width: _tokens.outline),
        ),
        child: SizedBox(
          width: 48,
          height: 48,
          child: Center(
            child: Text(
              letter,
              style: const TextStyle(fontWeight: FontWeight.w900, fontSize: 22),
            ),
          ),
        ),
      ),
    );
  }
}

class _RoundButton extends StatelessWidget {
  const _RoundButton({
    required this.icon,
    required this.label,
    required this.onTap,
    this.badge = 0,
    this.unknown = false,
    super.key,
  });

  final IconData icon;
  final String label;
  final int badge;
  final bool unknown;
  final VoidCallback onTap;

  @override
  Widget build(BuildContext context) {
    return Semantics(
      button: true,
      label: label,
      child: InkWell(
        onTap: onTap,
        customBorder: const CircleBorder(),
        child: ExcludeSemantics(
          child: SizedBox(
            width: _buttonSize,
            height: _buttonSize,
            child: Stack(
              alignment: Alignment.center,
              clipBehavior: Clip.none,
              children: [
                DecoratedBox(
                  decoration: BoxDecoration(
                    color: _tokens.card,
                    shape: BoxShape.circle,
                    border: Border.all(
                      color: _tokens.ink,
                      width: _tokens.outline,
                    ),
                  ),
                  child: SizedBox(
                    width: 40,
                    height: 40,
                    child: Icon(icon, size: 20, color: _tokens.ink),
                  ),
                ),
                if (badge > 0)
                  Positioned(
                    top: 0,
                    right: 0,
                    child: CountBadge(
                      key: const Key('bell-badge'),
                      count: badge,
                    ),
                  ),
                if (badge == 0 && unknown)
                  const Positioned(
                    top: 0,
                    right: 0,
                    child: UnknownBadge(key: Key('bell-unknown')),
                  ),
              ],
            ),
          ),
        ),
      ),
    );
  }
}
