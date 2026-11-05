import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:solvix/core/money.dart';
import 'package:solvix/core/theme/tokens.dart';
import 'package:solvix/features/auth/auth_providers.dart';
import 'package:solvix/features/business/business.dart';
import 'package:solvix/features/team/self_role.dart';
import 'package:solvix/shared/section_label.dart';
import 'package:solvix/shared/soft_card.dart';
import 'package:solvix/shared/tone_chip.dart';

const AppTokens _tokens = AppTokens.light;
const double _tileSize = 56;
const double _backSize = 48;
const double _avatarSize = 96;

/// A More page for something the app does not offer yet. It says so plainly
/// and shows no sample data.
class ComingSoonScreen extends StatelessWidget {
  const ComingSoonScreen({
    required this.icon,
    required this.title,
    required this.body,
    super.key,
  });

  final IconData icon;
  final String title;
  final String body;

  @override
  Widget build(BuildContext context) {
    final spacing = _tokens.spacing;
    return ListView(
      padding: EdgeInsets.all(spacing.s2),
      children: [
        SoftCard(
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Row(
                children: [
                  DecoratedBox(
                    decoration: BoxDecoration(
                      color: _tokens.blueTint,
                      borderRadius: BorderRadius.circular(spacing.s2),
                    ),
                    child: SizedBox(
                      width: _tileSize,
                      height: _tileSize,
                      child: Icon(icon, color: _tokens.ink),
                    ),
                  ),
                  SizedBox(width: spacing.s2),
                  Expanded(
                    child: Text(
                      title,
                      style: TextStyle(
                        fontWeight: FontWeight.w900,
                        fontSize: _tokens.type.title,
                      ),
                    ),
                  ),
                ],
              ),
              SizedBox(height: spacing.s2),
              const ToneChip(label: 'Coming soon', tone: ChipTone.grey),
              SizedBox(height: spacing.s1),
              Text(
                body,
                style: TextStyle(
                  color: _tokens.slate,
                  fontSize: _tokens.type.body,
                  height: 1.5,
                ),
              ),
            ],
          ),
        ),
      ],
    );
  }
}

/// The Executive Profile page, laid out as in the prototype: a back arrow,
/// the title, a profile card and the sections below it. The app holds only an
/// email, a business and a role, so only those are shown; anything else says
/// it is not in the app yet.
class ExecutiveProfileScreen extends ConsumerWidget {
  const ExecutiveProfileScreen({required this.business, super.key});

  final Business business;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final spacing = _tokens.spacing;
    final email = ref.read(authRepositoryProvider).currentUserEmail;
    final known = email != null && email.isNotEmpty;
    final role = ref.watch(selfRoleProvider(business.id)).value;
    final letter = known
        ? String.fromCharCodes(email.runes.take(1)).toUpperCase()
        : '?';
    return ListView(
      padding: EdgeInsets.all(spacing.s2),
      children: [
        Row(
          children: [
            Semantics(
              button: true,
              label: 'Back',
              excludeSemantics: true,
              child: Material(
                color: _tokens.card,
                shape: CircleBorder(
                  side: BorderSide(color: _tokens.hairlineBorder),
                ),
                child: InkWell(
                  key: const Key('profile-back'),
                  customBorder: const CircleBorder(),
                  onTap: () => Navigator.of(context).pop(),
                  child: SizedBox(
                    width: _backSize,
                    height: _backSize,
                    child: Icon(Icons.arrow_back, color: _tokens.ink),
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
                    'Executive Profile',
                    style: TextStyle(
                      fontWeight: FontWeight.w900,
                      fontSize: _tokens.type.title,
                    ),
                  ),
                  Text(
                    'Signing powers & legal registration',
                    style: TextStyle(
                      color: _tokens.slateLight,
                      fontSize: _tokens.type.caption,
                    ),
                  ),
                ],
              ),
            ),
          ],
        ),
        SizedBox(height: spacing.s2),
        SoftCard(
          padding: EdgeInsets.all(spacing.s3),
          child: Column(
            children: [
              DecoratedBox(
                decoration: BoxDecoration(
                  color: _tokens.yellowSoft,
                  shape: BoxShape.circle,
                  border: Border.all(color: _tokens.sky, width: 4),
                ),
                child: SizedBox(
                  width: _avatarSize,
                  height: _avatarSize,
                  child: Center(
                    child: ExcludeSemantics(
                      child: Text(
                        letter,
                        style: TextStyle(
                          fontWeight: FontWeight.w900,
                          fontSize: _tokens.type.balance,
                        ),
                      ),
                    ),
                  ),
                ),
              ),
              SizedBox(height: spacing.s2),
              Text(
                known ? email : 'Signed in',
                textAlign: TextAlign.center,
                style: TextStyle(
                  fontWeight: FontWeight.w900,
                  fontSize: _tokens.type.title,
                ),
              ),
              SizedBox(height: spacing.hairline),
              Text(
                business.name,
                textAlign: TextAlign.center,
                style: TextStyle(
                  color: _tokens.sapphire,
                  fontWeight: FontWeight.w700,
                ),
              ),
              if (role != null) ...[
                SizedBox(height: spacing.s1),
                ToneChip(
                  key: const Key('profile-role-chip'),
                  label: 'Role: ${role.roleLabel}',
                  tone: ChipTone.green,
                  icon: Icons.verified_user_outlined,
                ),
              ],
            ],
          ),
        ),
        const SectionLabel('Executive identity'),
        SoftCard(
          padding: EdgeInsets.zero,
          child: Column(
            children: [
              _Line(
                label: 'Signed in as',
                value: known ? email : 'Not available',
              ),
              if (role != null) ...[
                Divider(height: 1, color: _tokens.hairlineBorder),
                _Line(label: 'Role in this business', value: role.roleLabel),
              ],
            ],
          ),
        ),
        const SectionLabel('Company & entity'),
        SoftCard(
          padding: EdgeInsets.zero,
          child: Column(
            children: [
              _Line(label: 'Business name', value: business.name),
              Divider(height: 1, color: _tokens.hairlineBorder),
              _Line(label: 'Currency', value: business.currency),
              Divider(height: 1, color: _tokens.hairlineBorder),
              _Line(
                label: 'Operating reserve floor',
                value: formatNaira(business.operatingReserveKobo),
              ),
              if (business.isDemo) ...[
                Divider(height: 1, color: _tokens.hairlineBorder),
                const _Line(label: 'Kind', value: 'Demo business'),
              ],
            ],
          ),
        ),
        const SectionLabel('Tax & banking'),
        const SoftCard(
          padding: EdgeInsets.zero,
          child: _Line(
            label: 'Tax ID, bank and registration details',
            value: 'Not in the app yet',
          ),
        ),
        const SectionLabel('Security & access'),
        const SoftCard(
          padding: EdgeInsets.zero,
          child: _Line(
            label: 'Two-factor sign in',
            value: 'Not in the app yet',
          ),
        ),
      ],
    );
  }
}

class _Line extends StatelessWidget {
  const _Line({required this.label, required this.value});

  final String label;
  final String value;

  @override
  Widget build(BuildContext context) {
    final spacing = _tokens.spacing;
    return Padding(
      padding: EdgeInsets.all(spacing.s2),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Text(
            label,
            style: TextStyle(
              color: _tokens.slate,
              fontSize: _tokens.type.bodySmall,
            ),
          ),
          Text(
            value,
            style: TextStyle(
              fontWeight: FontWeight.w800,
              fontSize: _tokens.type.body,
            ),
          ),
        ],
      ),
    );
  }
}
