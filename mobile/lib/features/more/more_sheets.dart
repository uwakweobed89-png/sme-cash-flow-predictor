import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:solvix/core/theme/tokens.dart';
import 'package:solvix/features/auth/auth_providers.dart';
import 'package:solvix/features/business/business.dart';
import 'package:solvix/features/more/more_pages.dart';
import 'package:solvix/features/more/more_screen.dart';
import 'package:solvix/features/more/sentinel_dialog.dart';
import 'package:solvix/features/team/self_role.dart';
import 'package:solvix/shared/tone_chip.dart';

const AppTokens _tokens = AppTokens.light;
const double _avatar = 48;
const double _sheetRadius = 28;
const double _minTap = 48;

RoundedRectangleBorder get _sheetShape => const RoundedRectangleBorder(
  borderRadius: BorderRadius.vertical(top: Radius.circular(_sheetRadius)),
);

Widget _handle() => Padding(
  padding: EdgeInsets.only(top: _tokens.spacing.s1),
  child: Center(
    child: Container(
      width: 40,
      height: 4,
      decoration: BoxDecoration(
        color: _tokens.hairlineBorder,
        borderRadius: BorderRadius.circular(2),
      ),
    ),
  ),
);

Widget _closeButton(BuildContext context, {Key? key}) => Semantics(
  button: true,
  label: 'Close',
  excludeSemantics: true,
  child: InkWell(
    key: key,
    customBorder: const CircleBorder(),
    onTap: () => Navigator.of(context).pop(),
    child: const SizedBox(
      width: _minTap,
      height: _minTap,
      child: Icon(Icons.close),
    ),
  ),
);

/// The small profile sheet that opens from the header: who is signed in, the
/// role in this business, and the way to the profile page, the Push Sentinel
/// settings and Sign Out.
Future<void> showProfileSheet(BuildContext context, Business business) {
  return showModalBottomSheet<void>(
    context: context,
    useSafeArea: true,
    backgroundColor: _tokens.paper,
    shape: _sheetShape,
    builder: (sheetContext) => _ProfileSheet(
      business: business,
      onOpenProfile: () {
        Navigator.of(sheetContext).pop();
        if (!context.mounted) return;
        openFramedPage(
          context,
          business,
          (current) => ExecutiveProfileScreen(business: current),
          backLabel: null,
        );
      },
      onOpenSentinel: () {
        Navigator.of(sheetContext).pop();
        if (!context.mounted) return;
        showSentinelDialog(context, business);
      },
    ),
  );
}

class _ProfileSheet extends ConsumerWidget {
  const _ProfileSheet({
    required this.business,
    required this.onOpenProfile,
    required this.onOpenSentinel,
  });

  final Business business;
  final VoidCallback onOpenProfile;
  final VoidCallback onOpenSentinel;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final spacing = _tokens.spacing;
    final email = ref.read(authRepositoryProvider).currentUserEmail;
    final known = email != null && email.isNotEmpty;
    final role = ref.watch(selfRoleProvider(business.id)).value;
    final letter = known
        ? String.fromCharCodes(email.runes.take(1)).toUpperCase()
        : '?';
    return SingleChildScrollView(
      child: Column(
        mainAxisSize: MainAxisSize.min,
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          _handle(),
          Padding(
            padding: EdgeInsets.fromLTRB(spacing.s2, spacing.s1, spacing.s1, 0),
            child: Row(
              children: [
                DecoratedBox(
                  decoration: BoxDecoration(
                    color: _tokens.yellowSoft,
                    shape: BoxShape.circle,
                    border: Border.all(
                      color: _tokens.ink,
                      width: _tokens.outline,
                    ),
                  ),
                  child: SizedBox(
                    width: _avatar,
                    height: _avatar,
                    child: Center(
                      child: ExcludeSemantics(
                        child: Text(
                          letter,
                          style: const TextStyle(
                            fontWeight: FontWeight.w900,
                            fontSize: 20,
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
                        known ? email : 'Signed in',
                        maxLines: 1,
                        overflow: TextOverflow.ellipsis,
                        style: const TextStyle(fontWeight: FontWeight.w900),
                      ),
                      Text(
                        business.name,
                        maxLines: 1,
                        overflow: TextOverflow.ellipsis,
                        style: TextStyle(
                          color: _tokens.slate,
                          fontSize: _tokens.type.bodySmall,
                        ),
                      ),
                    ],
                  ),
                ),
                _closeButton(context),
              ],
            ),
          ),
          Padding(
            padding: EdgeInsets.all(spacing.s2),
            child: DecoratedBox(
              decoration: BoxDecoration(
                color: _tokens.card,
                borderRadius: BorderRadius.circular(spacing.s1),
                border: Border.all(color: _tokens.hairlineBorder),
              ),
              child: Padding(
                padding: EdgeInsets.all(spacing.s1 + spacing.hairline),
                child: Row(
                  children: [
                    Icon(
                      Icons.verified_user_outlined,
                      size: 18,
                      color: _tokens.emerald,
                    ),
                    SizedBox(width: spacing.s1),
                    Flexible(
                      child: Text(
                        'Role & Authority:',
                        style: TextStyle(color: _tokens.slate),
                      ),
                    ),
                    SizedBox(width: spacing.s1),
                    Expanded(
                      child: Text(
                        key: const Key('profile-sheet-role'),
                        role?.roleLabel ?? 'Not available',
                        textAlign: TextAlign.end,
                        style: const TextStyle(fontWeight: FontWeight.w800),
                      ),
                    ),
                  ],
                ),
              ),
            ),
          ),
          _SheetRow(
            icon: Icons.person_outline,
            iconColor: _tokens.sapphire,
            label: 'Executive Profile',
            onTap: onOpenProfile,
          ),
          _SheetRow(
            icon: Icons.notifications_none,
            iconColor: _tokens.amber,
            label: 'Notification Sentinel',
            onTap: onOpenSentinel,
          ),
          _SheetRow(
            icon: Icons.logout,
            iconColor: _tokens.alertText,
            label: 'Sign Out',
            color: _tokens.alertText,
            onTap: () {
              Navigator.of(context).pop();
              ref.read(sessionProvider.notifier).signOut();
            },
          ),
          SizedBox(height: spacing.s2),
        ],
      ),
    );
  }
}

class _SheetRow extends StatelessWidget {
  const _SheetRow({
    required this.icon,
    required this.iconColor,
    required this.label,
    required this.onTap,
    this.color,
  });

  final IconData icon;
  final Color iconColor;
  final String label;
  final VoidCallback onTap;
  final Color? color;

  @override
  Widget build(BuildContext context) {
    final spacing = _tokens.spacing;
    return InkWell(
      onTap: onTap,
      child: ConstrainedBox(
        constraints: const BoxConstraints(minHeight: _minTap),
        child: Padding(
          padding: EdgeInsets.symmetric(horizontal: spacing.s2),
          child: Row(
            children: [
              Icon(icon, color: iconColor),
              SizedBox(width: spacing.s2),
              Expanded(
                child: Text(
                  label,
                  style: TextStyle(fontWeight: FontWeight.w800, color: color),
                ),
              ),
              Icon(Icons.chevron_right, color: _tokens.slateLight),
            ],
          ),
        ),
      ),
    );
  }
}

/// The Weekly Executive Digest sheet, laid out as in the prototype: a purple
/// document tile, the title, a purple Re-Generate button and Close. The app
/// has no digest yet, so the body says so and the button stays off.
Future<void> showDigestSheet(BuildContext context) {
  return showModalBottomSheet<void>(
    context: context,
    useSafeArea: true,
    isScrollControlled: true,
    backgroundColor: _tokens.paper,
    shape: _sheetShape,
    builder: (sheetContext) => const _DigestSheet(),
  );
}

class _DigestSheet extends StatelessWidget {
  const _DigestSheet();

  @override
  Widget build(BuildContext context) {
    final spacing = _tokens.spacing;
    return SingleChildScrollView(
      child: Column(
        mainAxisSize: MainAxisSize.min,
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          _handle(),
          Padding(
            padding: EdgeInsets.fromLTRB(spacing.s2, spacing.s1, spacing.s1, 0),
            child: Row(
              children: [
                DecoratedBox(
                  decoration: BoxDecoration(
                    color: _tokens.purpleTint,
                    borderRadius: BorderRadius.circular(spacing.s1),
                    border: Border.all(
                      color: _tokens.purple.withValues(alpha: 0.4),
                    ),
                  ),
                  child: SizedBox(
                    width: _avatar,
                    height: _avatar,
                    child: Icon(
                      Icons.description_outlined,
                      color: _tokens.purple,
                    ),
                  ),
                ),
                SizedBox(width: spacing.s1),
                Expanded(
                  child: Column(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: [
                      Wrap(
                        spacing: spacing.s1,
                        runSpacing: spacing.hairline,
                        crossAxisAlignment: WrapCrossAlignment.center,
                        children: [
                          Text(
                            'Weekly Executive Digest',
                            style: TextStyle(
                              fontWeight: FontWeight.w900,
                              fontSize: _tokens.type.body,
                            ),
                          ),
                          const ToneChip(
                            label: 'Coming soon',
                            tone: ChipTone.grey,
                          ),
                        ],
                      ),
                      Text(
                        'Automated weekly summary explaining deterministic '
                        'model findings',
                        style: TextStyle(
                          color: _tokens.slate,
                          fontSize: _tokens.type.caption,
                        ),
                      ),
                    ],
                  ),
                ),
                _closeButton(context),
              ],
            ),
          ),
          Padding(
            padding: EdgeInsets.all(spacing.s2),
            child: DecoratedBox(
              decoration: BoxDecoration(
                color: _tokens.card,
                borderRadius: BorderRadius.circular(spacing.s2),
                border: Border.all(color: _tokens.hairlineBorder),
              ),
              child: Padding(
                padding: EdgeInsets.all(spacing.s2),
                child: Text(
                  key: const Key('digest-body'),
                  'The weekly digest is not in the app yet. It is planned as a '
                  'short written summary of the week, built from your real '
                  'numbers.',
                  style: TextStyle(
                    color: _tokens.slate,
                    fontSize: _tokens.type.body,
                    height: 1.5,
                  ),
                ),
              ),
            ),
          ),
          Padding(
            padding: EdgeInsets.fromLTRB(spacing.s2, 0, spacing.s2, spacing.s2),
            child: Row(
              children: [
                Expanded(
                  child: FilledButton.icon(
                    key: const Key('digest-generate'),
                    onPressed: null,
                    style: FilledButton.styleFrom(
                      minimumSize: const Size(0, _minTap),
                      backgroundColor: _tokens.purple,
                      foregroundColor: _tokens.card,
                      disabledBackgroundColor: _tokens.purple.withValues(
                        alpha: 0.35,
                      ),
                      disabledForegroundColor: _tokens.card,
                    ),
                    icon: const Icon(Icons.auto_awesome, size: 18),
                    label: const Text('Re-Generate Weekly Digest'),
                  ),
                ),
                SizedBox(width: spacing.s1),
                TextButton(
                  key: const Key('digest-close'),
                  onPressed: () => Navigator.of(context).pop(),
                  style: TextButton.styleFrom(
                    minimumSize: const Size(64, _minTap),
                    foregroundColor: _tokens.slate,
                  ),
                  child: const Text('Close'),
                ),
              ],
            ),
          ),
        ],
      ),
    );
  }
}
