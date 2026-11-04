import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:solvix/core/theme/tokens.dart';
import 'package:solvix/features/auth/auth_providers.dart';
import 'package:solvix/features/business/business.dart';
import 'package:solvix/features/business/business_providers.dart';
import 'package:solvix/features/settings/settings_screen.dart';
import 'package:solvix/features/shell/shell_header.dart';
import 'package:solvix/features/transactions/transactions_screen.dart';
import 'package:solvix/shared/section_label.dart';
import 'package:solvix/shared/soft_card.dart';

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
        const SectionLabel('Business and account'),
        SoftCard(
          padding: EdgeInsets.zero,
          child: Column(
            children: [
              _MoreRow(
                icon: Icons.receipt_long_outlined,
                title: 'Transactions',
                subtitle: 'Every transaction, newest first',
                onTap: () => _open(
                  context,
                  'Transactions',
                  (current) => TransactionsScreen(business: current),
                ),
              ),
              Divider(height: 1, color: _tokens.hairlineBorder),
              _MoreRow(
                icon: Icons.settings_outlined,
                title: 'Business settings',
                subtitle: 'Switch business and set the operating reserve',
                onTap: () => _open(
                  context,
                  'Settings',
                  (current) => SettingsScreen(business: current),
                ),
              ),
              Divider(height: 1, color: _tokens.hairlineBorder),
              _MoreRow(
                icon: Icons.logout,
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

  /// Pushes a page that follows the selected business, so switching business
  /// inside Settings updates the page you are on.
  void _open(
    BuildContext context,
    String title,
    Widget Function(Business current) build,
  ) {
    Navigator.of(context).push(
      MaterialPageRoute<void>(
        builder: (context) => Scaffold(
          appBar: AppBar(title: Text(title)),
          body: SafeArea(
            child: Consumer(
              builder: (context, ref, _) =>
                  build(ref.watch(selectedBusinessProvider) ?? business),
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
    this.color,
  });

  final IconData icon;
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
                color: _tokens.blueTint,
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
                  Text(
                    title,
                    style: TextStyle(
                      fontWeight: FontWeight.w800,
                      color: color,
                    ),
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
