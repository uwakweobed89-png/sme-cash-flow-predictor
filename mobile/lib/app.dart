import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:solvix/core/theme/theme.dart';
import 'package:solvix/core/theme/tokens.dart';
import 'package:solvix/features/alerts/alerts_screen.dart';
import 'package:solvix/features/auth/auth_providers.dart';
import 'package:solvix/features/auth/sign_in_screen.dart';
import 'package:solvix/features/business/business_gate.dart';
import 'package:solvix/features/forecast/forecast_screen.dart';
import 'package:solvix/features/home/home_screen.dart';
import 'package:solvix/features/transactions/transactions_screen.dart';
import 'package:solvix/features/intro/onboarding_screen.dart';
import 'package:solvix/features/intro/onboarding_store.dart';
import 'package:solvix/features/intro/splash_screen.dart';
import 'package:solvix/shared/async_view.dart';

enum _Stage { splash, onboarding, app }

class SolvixApp extends ConsumerStatefulWidget {
  /// [showIntro] false skips the splash and onboarding, for tests of the
  /// screens that come after them.
  const SolvixApp({this.showIntro = true, super.key});

  final bool showIntro;

  @override
  ConsumerState<SolvixApp> createState() => _SolvixAppState();
}

class _SolvixAppState extends ConsumerState<SolvixApp> {
  late _Stage _stage = widget.showIntro ? _Stage.splash : _Stage.app;

  /// After the splash: signed-in users and people who have seen the slides
  /// go straight on; everyone else sees onboarding once.
  Future<void> _afterSplash() async {
    final signedIn = ref.read(sessionProvider) is SignedIn;
    final seen = signedIn || await ref.read(onboardingStoreProvider).isSeen();
    if (!mounted) return;
    setState(() => _stage = seen ? _Stage.app : _Stage.onboarding);
  }

  Future<void> _finishOnboarding() async {
    await ref.read(onboardingStoreProvider).markSeen();
    if (!mounted) return;
    setState(() => _stage = _Stage.app);
  }

  @override
  Widget build(BuildContext context) {
    final session = ref.watch(sessionProvider);
    return MaterialApp(
      title: 'Solvix',
      theme: buildTheme(AppTokens.light),
      home: switch (_stage) {
        _Stage.splash => SplashScreen(onProceed: _afterSplash),
        _Stage.onboarding => OnboardingScreen(onFinish: _finishOnboarding),
        _Stage.app => switch (session) {
          SignedOut(:final notice) => SignInScreen(notice: notice),
          SignedIn() => const AppShell(),
        },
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

const int _homeIndex = 0;
const int _forecastIndex = 1;
const int _alertsIndex = 2;
const int _transactionsIndex = 3;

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
          ready: (_) => BusinessGate(
            builder: (context, business) => _index == _homeIndex
                ? HomeScreen(
                    business: business,
                    onOpenAlerts: () => setState(() => _index = _alertsIndex),
                  )
                : _index == _forecastIndex
                ? ForecastScreen(business: business)
                : _index == _alertsIndex
                ? AlertsScreen(business: business)
                : _index == _transactionsIndex
                ? TransactionsScreen(business: business)
                : Center(
                    child: Column(
                      mainAxisSize: MainAxisSize.min,
                      children: [
                        Text(current.label),
                        Text(
                          business.name,
                          style: TextStyle(color: AppTokens.light.slate),
                        ),
                      ],
                    ),
                  ),
          ),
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
