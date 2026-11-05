import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:solvix/core/money.dart';
import 'package:solvix/core/theme/tokens.dart';
import 'package:solvix/features/auth/auth_providers.dart';
import 'package:solvix/features/business/business.dart';
import 'package:solvix/features/business/business_providers.dart';
import 'package:solvix/features/charts/charts_screen.dart';
import 'package:solvix/features/connections/connections_screen.dart';
import 'package:solvix/features/more/more_pages.dart';
import 'package:solvix/features/settings/settings_screen.dart';
import 'package:solvix/features/team/team_screen.dart';
import 'package:solvix/features/shell/shell_header.dart';
import 'package:solvix/features/transactions/transactions_screen.dart';
import 'package:solvix/shared/section_label.dart';
import 'package:solvix/shared/soft_card.dart';
import 'package:solvix/shared/tone_chip.dart';

const AppTokens _tokens = AppTokens.light;

/// The More tab: where everything that is not a main tab lives.
class MoreScreen extends ConsumerWidget {
  const MoreScreen({required this.business, super.key});

  final Business business;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final spacing = _tokens.spacing;
    return ListView(
      padding: EdgeInsets.all(spacing.s2),
      children: [
        ShellHeader(business: business),
        Padding(
          padding: EdgeInsets.symmetric(horizontal: spacing.s1),
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              const Text(
                'System & Data',
                style: TextStyle(fontWeight: FontWeight.w900, fontSize: 28),
              ),
              SizedBox(height: spacing.hairline),
              Text(
                'Your records and business configuration',
                style: TextStyle(color: _tokens.slate),
              ),
            ],
          ),
        ),
        const SectionLabel('Financial data'),
        SoftCard(
          padding: EdgeInsets.zero,
          child: Column(
            children: [
              _MoreRow(
                icon: Icons.receipt_long_outlined,
                tint: _tokens.blueTint,
                title: 'Transactions',
                subtitle: 'Every transaction, newest first. Read only.',
                onTap: () => _open(
                  context,
                  (current) => TransactionsScreen(business: current),
                ),
              ),
              Divider(height: 1, color: _tokens.hairlineBorder),
              _MoreRow(
                icon: Icons.request_quote_outlined,
                tint: _tokens.mintTint,
                title: 'Invoices & receivables',
                subtitle: 'What customers owe and when it is due',
                comingSoon: true,
                onTap: () => _open(
                  context,
                  (current) => const ComingSoonScreen(
                    icon: Icons.request_quote_outlined,
                    title: 'Invoices & receivables',
                    body:
                        'Invoices are not in the app yet. This page is where '
                        'you will track what customers owe and when it is due.',
                  ),
                ),
              ),
              Divider(height: 1, color: _tokens.hairlineBorder),
              _MoreRow(
                icon: Icons.stacked_line_chart,
                tint: _tokens.purpleTint,
                title: 'Pre-shaped visualizations',
                subtitle: 'Cash position, money in and out, and spending',
                onTap: () => _open(
                  context,
                  (current) => ChartsScreen(business: current),
                ),
              ),
            ],
          ),
        ),
        const SectionLabel('AI & executive briefs'),
        SoftCard(
          padding: EdgeInsets.zero,
          child: _MoreRow(
            icon: Icons.auto_awesome_outlined,
            tint: _tokens.amberTint,
            title: 'Weekly executive digest',
            subtitle: 'A written summary of the week and suggested moves',
            comingSoon: true,
            onTap: () => _open(
              context,
              (current) => const ComingSoonScreen(
                icon: Icons.auto_awesome_outlined,
                title: 'Weekly executive digest',
                body:
                    'The weekly digest is not in the app yet. It is planned '
                    'as a short written summary of the week, built from your '
                    'real numbers.',
              ),
            ),
          ),
        ),
        const SectionLabel('Integrations & open banking'),
        SoftCard(
          padding: EdgeInsets.zero,
          child: _MoreRow(
            icon: Icons.link,
            tint: _tokens.blueTint,
            title: 'Provider connections',
            subtitle: 'Linked bank and accounting feeds, with Sync now',
            onTap: () => _open(
              context,
              (current) => ConnectionsScreen(business: current),
            ),
          ),
        ),
        const SectionLabel('Business & governance'),
        SoftCard(
          padding: EdgeInsets.zero,
          child: Column(
            children: [
              _MoreRow(
                icon: Icons.settings_outlined,
                tint: _tokens.blueTint,
                title: 'Business settings',
                subtitle:
                    'Operating reserve floor (${formatNaira(business.operatingReserveKobo)}) and business switcher',
                onTap: () => _open(
                  context,
                  (current) => SettingsScreen(business: current),
                ),
              ),
              Divider(height: 1, color: _tokens.hairlineBorder),
              _MoreRow(
                icon: Icons.group_outlined,
                tint: _tokens.purpleTint,
                title: 'Team & permissions',
                subtitle: 'Who can see this business, and their roles',
                onTap: () =>
                    _open(context, (current) => TeamScreen(business: current)),
              ),
              Divider(height: 1, color: _tokens.hairlineBorder),
              _MoreRow(
                icon: Icons.shield_outlined,
                tint: _tokens.amberTint,
                title: 'Audit log',
                subtitle: 'Security and financial events',
                comingSoon: true,
                onTap: () => _open(
                  context,
                  (current) => const ComingSoonScreen(
                    icon: Icons.shield_outlined,
                    title: 'Audit log',
                    body:
                        'The audit log is not available yet. The server does '
                        'not offer a way to read it.',
                  ),
                ),
              ),
            ],
          ),
        ),
        const SectionLabel('Account & preferences'),
        SoftCard(
          padding: EdgeInsets.zero,
          child: Column(
            children: [
              _MoreRow(
                icon: Icons.person_outline,
                tint: _tokens.blueTint,
                title: 'Executive profile',
                subtitle: 'Who is signed in and which business is open',
                onTap: () => _open(
                  context,
                  (current) => ExecutiveProfileScreen(business: current),
                ),
              ),
              Divider(height: 1, color: _tokens.hairlineBorder),
              _MoreRow(
                icon: Icons.notifications_none,
                tint: _tokens.amberTint,
                title: 'Push sentinel settings',
                subtitle: 'Alerts on your phone when cash dips',
                comingSoon: true,
                onTap: () => _open(
                  context,
                  (current) => const ComingSoonScreen(
                    icon: Icons.notifications_none,
                    title: 'Push sentinel settings',
                    body:
                        'Push alerts are not available yet. For now, open '
                        'alerts show on Home and in the Alerts tab.',
                  ),
                ),
              ),
              Divider(height: 1, color: _tokens.hairlineBorder),
              _MoreRow(
                icon: Icons.logout,
                tint: _tokens.pinkTint,
                title: 'Sign out',
                subtitle: 'End this session on this device',
                color: _tokens.alertText,
                onTap: () => ref.read(sessionProvider.notifier).signOut(),
              ),
            ],
          ),
        ),
      ],
    );
  }

  void _open(BuildContext context, Widget Function(Business current) build) =>
      openFramedPage(context, business, build);
}

/// Pushes a page that follows the selected business, so switching business
/// inside Settings updates the page you are on. The page sits under the shell
/// header with a white back pill labelled [backLabel].
void openFramedPage(
  BuildContext context,
  Business business,
  Widget Function(Business current) build, {
  String backLabel = 'Back to More',
}) {
  Navigator.of(context).push(
    MaterialPageRoute<void>(
      builder: (context) => Scaffold(
        body: SafeArea(
          child: Consumer(
            builder: (context, ref, _) {
              final current = ref.watch(selectedBusinessProvider) ?? business;
              return Column(
                children: [
                  Padding(
                    padding: EdgeInsets.fromLTRB(
                      _tokens.spacing.s2,
                      _tokens.spacing.s2,
                      _tokens.spacing.s2,
                      0,
                    ),
                    child: ShellHeader(business: current),
                  ),
                  Align(
                    alignment: Alignment.centerLeft,
                    child: Padding(
                      padding: EdgeInsets.only(left: _tokens.spacing.s2),
                      child: _BackPill(label: backLabel),
                    ),
                  ),
                  Expanded(child: build(current)),
                ],
              );
            },
          ),
        ),
      ),
    ),
  );
}

/// The white "Back to More" pill under the header of a More page.
class _BackPill extends StatelessWidget {
  const _BackPill({required this.label});

  final String label;

  @override
  Widget build(BuildContext context) {
    final spacing = _tokens.spacing;
    return Semantics(
      button: true,
      label: label,
      excludeSemantics: true,
      child: Material(
        color: _tokens.card,
        shape: StadiumBorder(side: BorderSide(color: _tokens.hairlineBorder)),
        child: InkWell(
          customBorder: const StadiumBorder(),
          onTap: () => Navigator.of(context).pop(),
          child: ConstrainedBox(
            constraints: const BoxConstraints(minHeight: 48),
            child: Padding(
              padding: EdgeInsets.symmetric(horizontal: spacing.s2),
              child: Row(
                mainAxisSize: MainAxisSize.min,
                children: [
                  Icon(Icons.arrow_back, size: 18, color: _tokens.ink),
                  SizedBox(width: spacing.s1),
                  Text(
                    label,
                    style: const TextStyle(fontWeight: FontWeight.w700),
                  ),
                ],
              ),
            ),
          ),
        ),
      ),
    );
  }
}

class _MoreRow extends StatelessWidget {
  const _MoreRow({
    required this.icon,
    required this.title,
    required this.subtitle,
    required this.onTap,
    required this.tint,
    this.comingSoon = false,
    this.color,
  });

  final IconData icon;
  final Color tint;
  final bool comingSoon;
  final String title;
  final String subtitle;
  final VoidCallback onTap;
  final Color? color;

  @override
  Widget build(BuildContext context) {
    final spacing = _tokens.spacing;
    return InkWell(
      onTap: onTap,
      child: Padding(
        padding: EdgeInsets.all(spacing.s2),
        child: Row(
          children: [
            DecoratedBox(
              decoration: BoxDecoration(
                color: tint,
                borderRadius: BorderRadius.circular(
                  spacing.s1 + spacing.hairline,
                ),
              ),
              child: SizedBox(
                width: 40,
                height: 40,
                child: Icon(icon, size: 20, color: color ?? _tokens.ink),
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
                    crossAxisAlignment: WrapCrossAlignment.center,
                    children: [
                      Text(
                        title,
                        style: TextStyle(
                          fontWeight: FontWeight.w800,
                          color: color,
                        ),
                      ),
                      if (comingSoon)
                        const ToneChip(
                          label: 'Coming soon',
                          tone: ChipTone.grey,
                        ),
                    ],
                  ),
                  Text(
                    subtitle,
                    style: TextStyle(color: _tokens.slate, fontSize: 14),
                  ),
                ],
              ),
            ),
            Icon(Icons.chevron_right, color: _tokens.slateLight),
          ],
        ),
      ),
    );
  }
}
