import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:solvix/core/money.dart';
import 'package:solvix/core/theme/tokens.dart';
import 'package:solvix/features/auth/auth_providers.dart';
import 'package:solvix/features/business/business.dart';
import 'package:solvix/shared/section_label.dart';
import 'package:solvix/shared/soft_card.dart';
import 'package:solvix/shared/tone_chip.dart';

const AppTokens _tokens = AppTokens.light;
const double _tileSize = 56;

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

/// Who is signed in and which business is open. The app has no profile
/// photo, job title, tax or bank details, or two-factor setting, so none is
/// shown, and the page says so.
class ExecutiveProfileScreen extends ConsumerWidget {
  const ExecutiveProfileScreen({required this.business, super.key});

  final Business business;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final spacing = _tokens.spacing;
    final email = ref.read(authRepositoryProvider).currentUserEmail;
    final known = email != null && email.isNotEmpty;
    final letter = known
        ? String.fromCharCodes(email.runes.take(1)).toUpperCase()
        : '?';
    return ListView(
      padding: EdgeInsets.all(spacing.s2),
      children: [
        SoftCard(
          child: Row(
            children: [
              ExcludeSemantics(
                child: DecoratedBox(
                  decoration: BoxDecoration(
                    color: _tokens.yellowSoft,
                    shape: BoxShape.circle,
                    border: Border.all(
                      color: _tokens.ink,
                      width: _tokens.outline,
                    ),
                  ),
                  child: SizedBox(
                    width: _tileSize,
                    height: _tileSize,
                    child: Center(
                      child: Text(
                        letter,
                        style: TextStyle(
                          fontWeight: FontWeight.w900,
                          fontSize: _tokens.type.title,
                        ),
                      ),
                    ),
                  ),
                ),
              ),
              SizedBox(width: spacing.s2),
              Expanded(
                child: Text(
                  known ? email : 'Signed in',
                  maxLines: 2,
                  overflow: TextOverflow.ellipsis,
                  style: TextStyle(
                    fontWeight: FontWeight.w900,
                    fontSize: _tokens.type.body,
                  ),
                ),
              ),
            ],
          ),
        ),
        const SectionLabel('Executive identity'),
        SoftCard(
          padding: EdgeInsets.zero,
          child: _Line(
            label: 'Signed in as',
            value: known ? email : 'Not available',
          ),
        ),
        const SectionLabel('Company & entity'),
        SoftCard(
          padding: EdgeInsets.zero,
          child: Column(
            children: [
              _Line(label: 'Business', value: business.name),
              Divider(height: 1, color: _tokens.hairlineBorder),
              _Line(label: 'Currency', value: business.currency),
              Divider(height: 1, color: _tokens.hairlineBorder),
              _Line(
                label: 'Operating reserve',
                value: formatNaira(business.operatingReserveKobo),
              ),
              if (business.isDemo) ...[
                Divider(height: 1, color: _tokens.hairlineBorder),
                const _Line(label: 'Kind', value: 'Demo business'),
              ],
            ],
          ),
        ),
        SizedBox(height: spacing.s2),
        Padding(
          padding: EdgeInsets.symmetric(horizontal: spacing.s1),
          child: Text(
            'A profile photo, job title, tax and bank details, and '
            'two-factor settings are not in the app yet.',
            style: TextStyle(
              color: _tokens.slateLight,
              fontSize: _tokens.type.caption,
            ),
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
