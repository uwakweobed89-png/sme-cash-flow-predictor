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
const double _avatarSize = 48;
const double _dotSize = 14;
const double _sideBySideWidth = 400;
const String _appName = 'Solvix';
const String _telemetry = 'Telemetry';
const String sparkyNotAvailable =
    'Sparky AI is not in the app yet. It is planned for a later update.';

/// The card at the top of each main tab, as in the prototype: the business
/// avatar with a green dot, the business name, the app chip, the signed-in
/// email, a Telemetry line, the Sparky AI pill, the alert bell and the gear.
/// The identity area opens the profile sheet. It is the first item of the
/// page, so it scrolls away. The app has no profile photo or user name, so
/// the avatar is the business initial and the identity line is the email.
class ShellHeader extends ConsumerWidget {
  const ShellHeader({required this.business, super.key});

  final Business business;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final spacing = _tokens.spacing;
    final open = ref.watch(openAlertCountProvider(business.id));
    final unknown = ref.watch(alertsCheckFailedProvider(business.id));
    final email = ref.read(authRepositoryProvider).currentUserEmail;
    final actions = <Widget>[
      _SparkyPill(
        onTap: () => ScaffoldMessenger.maybeOf(context)
            ?.showSnackBar(const SnackBar(content: Text(sparkyNotAvailable))),
      ),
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
    ];
    final identity = Semantics(
      button: true,
      label: 'Profile',
      child: InkWell(
        key: const Key('header-profile'),
        borderRadius: BorderRadius.circular(_tokens.radiusCard),
        onTap: () => showProfileSheet(context, business),
        child: Row(
          children: [
            _Avatar(name: business.name),
            SizedBox(width: spacing.s1),
            Expanded(
              child: _Identity(business: business, email: email),
            ),
          ],
        ),
      ),
    );
    return Padding(
      padding: EdgeInsets.only(bottom: spacing.s2),
      child: HardCard(
        size: HardShadowSize.panel,
        child: LayoutBuilder(
          builder: (context, constraints) {
            if (constraints.maxWidth >= _sideBySideWidth) {
              return Row(
                children: [
                  Expanded(child: identity),
                  SizedBox(width: spacing.s1),
                  ...actions,
                ],
              );
            }
            return Column(
              crossAxisAlignment: CrossAxisAlignment.stretch,
              children: [
                identity,
                SizedBox(height: spacing.s1),
                Row(
                  mainAxisAlignment: MainAxisAlignment.end,
                  children: actions,
                ),
              ],
            );
          },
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

class _Identity extends StatelessWidget {
  const _Identity({required this.business, required this.email});

  final Business business;
  final String? email;

  @override
  Widget build(BuildContext context) {
    final spacing = _tokens.spacing;
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        Text(
          business.name,
          maxLines: 2,
          overflow: TextOverflow.ellipsis,
          style: const TextStyle(fontWeight: FontWeight.w900, fontSize: 16),
        ),
        SizedBox(height: spacing.hairline),
        Wrap(
          spacing: spacing.hairline,
          runSpacing: spacing.hairline,
          children: [
            const ToneChip(label: _appName, tone: ChipTone.green),
            if (business.isDemo)
              const ToneChip(label: 'Demo', tone: ChipTone.yellow),
          ],
        ),
        if (email != null && email!.isNotEmpty) ...[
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
                  email!,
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
        SizedBox(height: spacing.hairline),
        Text(
          _telemetry,
          style: TextStyle(
            color: _tokens.slateLight,
            fontSize: _tokens.type.caption,
          ),
        ),
      ],
    );
  }
}

class _Avatar extends StatelessWidget {
  const _Avatar({required this.name});

  final String name;

  @override
  Widget build(BuildContext context) {
    final trimmed = name.trim();
    final letter = trimmed.isEmpty
        ? '?'
        : String.fromCharCodes(trimmed.runes.take(1)).toUpperCase();
    return ExcludeSemantics(
      child: SizedBox(
        width: _avatarSize + _dotSize / 2,
        height: _avatarSize + _dotSize / 2,
        child: Stack(
          clipBehavior: Clip.none,
          children: [
            DecoratedBox(
              decoration: BoxDecoration(
                color: _tokens.yellowSoft,
                borderRadius: BorderRadius.circular(_tokens.radiusCard),
                border: Border.all(color: _tokens.ink, width: _tokens.outline),
              ),
              child: SizedBox(
                width: _avatarSize,
                height: _avatarSize,
                child: Center(
                  child: Text(
                    letter,
                    style: const TextStyle(
                      fontWeight: FontWeight.w900,
                      fontSize: 22,
                    ),
                  ),
                ),
              ),
            ),
            Positioned(
              right: 0,
              bottom: 0,
              child: DecoratedBox(
                decoration: BoxDecoration(
                  color: _tokens.mint,
                  shape: BoxShape.circle,
                  border: Border.all(color: _tokens.ink, width: 1.5),
                ),
                child: const SizedBox(width: _dotSize, height: _dotSize),
              ),
            ),
          ],
        ),
      ),
    );
  }
}

class _SparkyPill extends StatelessWidget {
  const _SparkyPill({required this.onTap});

  final VoidCallback onTap;

  @override
  Widget build(BuildContext context) {
    final spacing = _tokens.spacing;
    return Semantics(
      button: true,
      label: 'Sparky AI',
      excludeSemantics: true,
      onTap: onTap,
      child: InkWell(
        key: const Key('header-sparky'),
        onTap: onTap,
        borderRadius: BorderRadius.circular(_tokens.radiusCard),
        child: ConstrainedBox(
          constraints: const BoxConstraints(minHeight: _buttonSize),
          child: Center(
            child: DecoratedBox(
              decoration: BoxDecoration(
                color: _tokens.yellowSoft,
                borderRadius: BorderRadius.circular(_tokens.radiusCard),
                border: Border.all(color: _tokens.ink, width: _tokens.outline),
              ),
              child: Padding(
                padding: EdgeInsets.symmetric(
                  horizontal: spacing.s1 + spacing.hairline,
                  vertical: spacing.s1,
                ),
                child: Row(
                  mainAxisSize: MainAxisSize.min,
                  children: [
                    Icon(Icons.bolt, size: 18, color: _tokens.ink),
                    SizedBox(width: spacing.hairline),
                    const Text(
                      'Sparky AI',
                      style: TextStyle(
                        fontWeight: FontWeight.w900,
                        fontSize: 14,
                      ),
                    ),
                    SizedBox(width: spacing.hairline),
                    DecoratedBox(
                      decoration: BoxDecoration(
                        color: _tokens.mint,
                        shape: BoxShape.circle,
                      ),
                      child: const SizedBox(width: 8, height: 8),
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
