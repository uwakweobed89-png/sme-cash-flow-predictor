import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:solvix/core/theme/theme.dart';
import 'package:solvix/core/theme/tokens.dart';
import 'package:solvix/features/auth/auth_providers.dart';
import 'package:solvix/features/auth/sign_in_screen.dart';
import 'package:solvix/shared/async_view.dart';

class SolvixApp extends ConsumerWidget {
  const SolvixApp({super.key});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final session = ref.watch(sessionProvider);
    return MaterialApp(
      title: 'Solvix',
      theme: buildTheme(AppTokens.light),
      home: switch (session) {
        SignedOut(:final notice) => SignInScreen(notice: notice),
        SignedIn() => const AppShell(),
      },
    );
  }
}

class _Destination {
  const _Destination(this.label, this.icon);

  final String label;
  final IconData icon;
}

const List<_Destination> _destinations = <_Destination>[
  _Destination('Home', Icons.home_outlined),
  _Destination('Forecast', Icons.show_chart),
  _Destination('Alerts', Icons.notifications_none),
  _Destination('Transactions', Icons.receipt_long_outlined),
  _Destination('Settings', Icons.settings_outlined),
];

/// Bottom navigation. Each tab is a placeholder until its task lands. The
/// shell calls GET /me once so a dead session is caught at once.
class AppShell extends ConsumerStatefulWidget {
  const AppShell({super.key});

  @override
  ConsumerState<AppShell> createState() => _AppShellState();
}

class _AppShellState extends ConsumerState<AppShell> {
  int _index = 0;

  @override
  Widget build(BuildContext context) {
    final me = ref.watch(meProvider);
    final current = _destinations[_index];
    return Scaffold(
      body: SafeArea(
        child: AsyncView<Object?>(
          value: me,
          onRetry: () => ref.invalidate(meProvider),
          ready: (_) => Center(child: Text(current.label)),
        ),
      ),
      bottomNavigationBar: NavigationBar(
        selectedIndex: _index,
        onDestinationSelected: (value) => setState(() => _index = value),
        destinations: [
          for (final destination in _destinations)
            NavigationDestination(
              icon: Icon(destination.icon),
              label: destination.label,
            ),
        ],
      ),
    );
  }
}
