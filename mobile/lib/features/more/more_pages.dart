import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:solvix/core/theme/tokens.dart';
import 'package:solvix/features/auth/auth_providers.dart';
import 'package:solvix/features/business/business.dart';
import 'package:solvix/features/team/self_role.dart';
import 'package:solvix/shared/app_switch.dart';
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

const String _notSet = 'Not set';
const double _smallButton = 48;
const double _cameraBadge = 32;

void _notYet(BuildContext context, String what) {
  ScaffoldMessenger.maybeOf(context)
      ?.showSnackBar(SnackBar(content: Text('$what is not in the app yet.')));
}

/// The Executive Profile page, laid out as in the prototype: a back arrow,
/// the title with Edit and download buttons, a profile card with its photo
/// buttons, and the sections below it. The app holds only an email, a
/// business and a role, so those are the only real values. Every other field
/// says "Not set", and the buttons tell you plainly that they are not in the
/// app yet.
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
            FilledButton.icon(
              key: const Key('profile-edit'),
              onPressed: () => _notYet(context, 'Editing the profile'),
              style: FilledButton.styleFrom(
                minimumSize: const Size(0, _smallButton),
                backgroundColor: _tokens.sapphire,
                foregroundColor: _tokens.card,
              ),
              icon: const Icon(Icons.edit_outlined, size: 18),
              label: const Text('Edit'),
            ),
            SizedBox(width: spacing.s1),
            Semantics(
              button: true,
              label: 'Download profile',
              excludeSemantics: true,
              child: Material(
                color: _tokens.card,
                shape: CircleBorder(
                  side: BorderSide(color: _tokens.hairlineBorder),
                ),
                child: InkWell(
                  key: const Key('profile-download'),
                  customBorder: const CircleBorder(),
                  onTap: () => _notYet(context, 'Downloading the profile'),
                  child: SizedBox(
                    width: _backSize,
                    height: _backSize,
                    child: Icon(
                      Icons.file_download_outlined,
                      color: _tokens.ink,
                    ),
                  ),
                ),
              ),
            ),
          ],
        ),
        SizedBox(height: spacing.s2),
        SoftCard(
          padding: EdgeInsets.all(spacing.s3),
          child: Column(
            children: [
              SizedBox(
                width: _avatarSize + _cameraBadge / 2,
                height: _avatarSize,
                child: Stack(
                  clipBehavior: Clip.none,
                  alignment: Alignment.center,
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
                    Positioned(
                      right: 0,
                      bottom: 0,
                      child: Semantics(
                        button: true,
                        label: 'Change photo',
                        excludeSemantics: true,
                        child: InkWell(
                          key: const Key('profile-camera'),
                          customBorder: const CircleBorder(),
                          onTap: () => _notYet(context, 'Changing the photo'),
                          child: DecoratedBox(
                            decoration: BoxDecoration(
                              color: _tokens.sapphire,
                              shape: BoxShape.circle,
                              border: Border.all(color: _tokens.card, width: 2),
                            ),
                            child: SizedBox(
                              width: _cameraBadge,
                              height: _cameraBadge,
                              child: Icon(
                                Icons.photo_camera_outlined,
                                size: 16,
                                color: _tokens.card,
                              ),
                            ),
                          ),
                        ),
                      ),
                    ),
                  ],
                ),
              ),
              SizedBox(height: spacing.s2),
              Row(
                mainAxisAlignment: MainAxisAlignment.center,
                children: [
                  Flexible(
                    child: Text(
                      known ? email : 'Signed in',
                      textAlign: TextAlign.center,
                      style: TextStyle(
                        fontWeight: FontWeight.w900,
                        fontSize: _tokens.type.title,
                      ),
                    ),
                  ),
                  if (known) ...[
                    SizedBox(width: spacing.hairline),
                    Icon(Icons.check_circle, size: 18, color: _tokens.emerald),
                  ],
                ],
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
              SizedBox(height: spacing.s2),
              Wrap(
                alignment: WrapAlignment.center,
                spacing: spacing.s1,
                runSpacing: spacing.s1,
                children: [
                  _PillButton(
                    key: const Key('profile-upload'),
                    icon: Icons.file_upload_outlined,
                    label: 'Upload Photo',
                    onTap: () => _notYet(context, 'Uploading a photo'),
                  ),
                  _PillButton(
                    key: const Key('profile-presets'),
                    icon: Icons.auto_awesome_outlined,
                    label: 'Presets',
                    onTap: () => _notYet(context, 'Photo presets'),
                  ),
                  _PillButton(
                    key: const Key('profile-delete'),
                    icon: Icons.delete_outline,
                    label: 'Remove photo',
                    iconOnly: true,
                    color: _tokens.alertText,
                    onTap: () => _notYet(context, 'Removing the photo'),
                  ),
                ],
              ),
            ],
          ),
        ),
        const SectionLabel('Executive identity'),
        SoftCard(
          padding: EdgeInsets.zero,
          child: Column(
            children: [
              const _Field(label: 'Full legal name', value: _notSet),
              _divider(),
              const _Field(label: 'Corporate title', value: _notSet),
              _divider(),
              _Field(label: 'Work email', value: known ? email : _notSet),
              _divider(),
              const _Field(label: 'Direct phone', value: _notSet),
              _divider(),
              _Field(
                label: 'Signing power & limit',
                value: role == null ? _notSet : 'Role: ${role.roleLabel}',
                icon: role == null ? null : Icons.verified_user_outlined,
                valueColor: role == null ? null : _tokens.emerald,
              ),
            ],
          ),
        ),
        const SectionLabel('Company & entity'),
        SoftCard(
          padding: EdgeInsets.zero,
          child: Column(
            children: [
              _Field(label: 'Legal name', value: business.name),
              _divider(),
              const _Field(label: 'Trade name (DBA)', value: _notSet),
              _divider(),
              const _Field(label: 'Entity structure', value: _notSet),
              _divider(),
              const _Field(label: 'Industry sector', value: _notSet),
              _divider(),
              const _Field(
                label: 'Office address',
                value: _notSet,
                icon: Icons.location_on_outlined,
              ),
            ],
          ),
        ),
        const SectionLabel('Tax & banking'),
        SoftCard(
          padding: EdgeInsets.zero,
          child: Column(
            children: [
              const _Field(
                label: 'Tax ID / EIN',
                value: _notSet,
                disabledActions: true,
              ),
              _divider(),
              const _Field(
                label: 'D-U-N-S number',
                value: _notSet,
                disabledActions: true,
              ),
              _divider(),
              const _Field(label: 'Primary bank', value: _notSet),
            ],
          ),
        ),
        const SectionLabel('Security & access'),
        SoftCard(
          padding: EdgeInsets.zero,
          child: Column(
            children: [
              _Field(
                label: 'Two-factor sign in',
                value: 'Not available yet',
                trailing: AppSwitch(value: false, label: 'Two-factor sign in'),
              ),
              _divider(),
              const _Field(label: 'Last verified session', value: _notSet),
            ],
          ),
        ),
      ],
    );
  }

  Widget _divider() => Divider(height: 1, color: _tokens.hairlineBorder);
}

class _PillButton extends StatelessWidget {
  const _PillButton({
    required this.icon,
    required this.label,
    required this.onTap,
    this.iconOnly = false,
    this.color,
    super.key,
  });

  final IconData icon;
  final String label;
  final VoidCallback onTap;
  final bool iconOnly;
  final Color? color;

  @override
  Widget build(BuildContext context) {
    final spacing = _tokens.spacing;
    return Semantics(
      button: true,
      label: label,
      excludeSemantics: true,
      onTap: onTap,
      child: InkWell(
        onTap: onTap,
        borderRadius: BorderRadius.circular(_tokens.radiusCard * 2),
        child: ConstrainedBox(
          constraints: const BoxConstraints(
            minHeight: _smallButton,
            minWidth: _smallButton,
          ),
          child: DecoratedBox(
            decoration: BoxDecoration(
              color: _tokens.card,
              borderRadius: BorderRadius.circular(_tokens.radiusCard * 2),
              border: Border.all(color: _tokens.hairlineBorder),
            ),
            child: Padding(
              padding: EdgeInsets.symmetric(horizontal: spacing.s2),
              child: Row(
                mainAxisSize: MainAxisSize.min,
                mainAxisAlignment: MainAxisAlignment.center,
                children: [
                  Icon(icon, size: 18, color: color ?? _tokens.ink),
                  if (!iconOnly) ...[
                    SizedBox(width: spacing.hairline),
                    Text(
                      label,
                      style: TextStyle(
                        fontWeight: FontWeight.w800,
                        fontSize: _tokens.type.bodySmall,
                      ),
                    ),
                  ],
                ],
              ),
            ),
          ),
        ),
      ),
    );
  }
}

/// One labelled value in a profile section. A missing value reads "Not set"
/// in a muted colour. [disabledActions] draws the eye and copy buttons
/// switched off, because there is nothing to reveal or copy.
class _Field extends StatelessWidget {
  const _Field({
    required this.label,
    required this.value,
    this.icon,
    this.valueColor,
    this.trailing,
    this.disabledActions = false,
  });

  final String label;
  final String value;
  final IconData? icon;
  final Color? valueColor;
  final Widget? trailing;
  final bool disabledActions;

  @override
  Widget build(BuildContext context) {
    final spacing = _tokens.spacing;
    final missing = value == _notSet || value == 'Not available yet';
    return Padding(
      padding: EdgeInsets.all(spacing.s2),
      child: Row(
        children: [
          Expanded(
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Text(
                  label.toUpperCase(),
                  style: TextStyle(
                    color: _tokens.slateLight,
                    fontSize: _tokens.type.caption,
                    fontWeight: FontWeight.w800,
                    letterSpacing: 0.6,
                  ),
                ),
                SizedBox(height: spacing.hairline),
                Row(
                  children: [
                    if (icon != null) ...[
                      Icon(icon, size: 16, color: valueColor ?? _tokens.slate),
                      SizedBox(width: spacing.hairline),
                    ],
                    Expanded(
                      child: Text(
                        value,
                        style: TextStyle(
                          fontWeight: missing
                              ? FontWeight.w600
                              : FontWeight.w800,
                          fontSize: _tokens.type.body,
                          color: missing
                              ? _tokens.slateLight
                              : valueColor ?? _tokens.ink,
                        ),
                      ),
                    ),
                  ],
                ),
              ],
            ),
          ),
          if (disabledActions) ...[
            Icon(Icons.visibility_outlined, color: _tokens.hairlineBorder),
            SizedBox(width: spacing.s1),
            Icon(Icons.copy_outlined, color: _tokens.hairlineBorder),
          ],
          ?trailing,
        ],
      ),
    );
  }
}
