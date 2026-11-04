import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:solvix/core/theme/tokens.dart';
import 'package:solvix/features/alerts/alerts_screen.dart';
import 'package:solvix/features/auth/auth_providers.dart';
import 'package:solvix/features/business/business_gate.dart';
import 'package:solvix/features/business/business_providers.dart';
import 'package:solvix/features/forecast/forecast_screen.dart';
import 'package:solvix/features/home/home_screen.dart';
import 'package:solvix/features/more/more_screen.dart';
import 'package:solvix/features/shell/shell_providers.dart';
import 'package:solvix/features/shell/shell_tab_bar.dart';
import 'package:solvix/features/simulate/simulate_screen.dart';
import 'package:solvix/shared/async_view.dart';

const AppTokens _tokens = AppTokens.light;
const double _showTopAfter = 300;
const Duration _scrollTopDuration = Duration(milliseconds: 300);
const int _tabCount = 5;

/// The signed-in app: five tabs, the tab bar, and a Top button once a page
/// is scrolled. The shell calls GET /me once so a dead session is caught at
/// once.
class AppShell extends ConsumerStatefulWidget {
  const AppShell({super.key});

  @override
  ConsumerState<AppShell> createState() => _AppShellState();
}

class _AppShellState extends ConsumerState<AppShell> {
  /// One controller per tab, so a page that is leaving never shares one
  /// with the page arriving.
  final List<ScrollController> _controllers = List<ScrollController>.generate(
    _tabCount,
    (_) => ScrollController(),
  );
  bool _showTop = false;

  @override
  void initState() {
    super.initState();
    for (final controller in _controllers) {
      controller.addListener(_updateTop);
    }
  }

  @override
  void dispose() {
    for (final controller in _controllers) {
      controller.dispose();
    }
    super.dispose();
  }

  void _updateTop() {
    final controller = _controllers[ref.read(shellTabProvider)];
    final past = controller.hasClients && controller.offset > _showTopAfter;
    if (past != _showTop && mounted) setState(() => _showTop = past);
  }

  void _scrollToTop() {
    final controller = _controllers[ref.read(shellTabProvider)];
    if (!controller.hasClients) return;
    if (MediaQuery.disableAnimationsOf(context)) {
      controller.jumpTo(0);
    } else {
      controller.animateTo(
        0,
        duration: _scrollTopDuration,
        curve: Curves.easeOut,
      );
    }
  }

  @override
  Widget build(BuildContext context) {
    final me = ref.watch(meProvider);
    final tab = ref.watch(shellTabProvider);
    final business = ref.watch(selectedBusinessProvider);
    final alertCount = business == null
        ? 0
        : ref.watch(openAlertCountProvider(business.id));
    final alertsUnknown =
        business != null && ref.watch(alertsCheckFailedProvider(business.id));
    ref.listen<int>(shellTabProvider, (previous, next) {
      setState(() => _showTop = false);
    });
    return Scaffold(
      body: SafeArea(
        child: AsyncView<Object?>(
          value: me,
          onRetry: () => ref.invalidate(meProvider),
          ready: (_) => BusinessGate(
            builder: (context, selected) => Stack(
              children: [
                PrimaryScrollController(
                  controller: _controllers[tab],
                  child: switch (tab) {
                    tabHome => HomeScreen(
                      business: selected,
                      onOpenAlerts: () =>
                          ref.read(shellTabProvider.notifier).select(tabAlerts),
                    ),
                    tabForecast => ForecastScreen(business: selected),
                    tabSimulate => SimulateScreen(business: selected),
                    tabAlerts => AlertsScreen(business: selected),
                    _ => MoreScreen(business: selected),
                  },
                ),
                if (_showTop)
                  Positioned(
                    right: _tokens.spacing.s2,
                    bottom: _tokens.spacing.s2,
                    child: _TopButton(onTap: _scrollToTop),
                  ),
              ],
            ),
          ),
        ),
      ),
      bottomNavigationBar: ShellTabBar(
        selectedIndex: tab,
        alertCount: alertCount,
        alertsUnknown: alertsUnknown,
        onSelected: (index) =>
            ref.read(shellTabProvider.notifier).select(index),
      ),
    );
  }
}

class _TopButton extends StatelessWidget {
  const _TopButton({required this.onTap});

  final VoidCallback onTap;

  @override
  Widget build(BuildContext context) {
    return Semantics(
      button: true,
      label: 'Back to top',
      excludeSemantics: true,
      onTap: onTap,
      child: Material(
        key: const Key('top-button'),
        color: _tokens.card,
        shape: StadiumBorder(
          side: BorderSide(color: _tokens.ink, width: _tokens.outline),
        ),
        elevation: 0,
        child: InkWell(
          customBorder: const StadiumBorder(),
          onTap: onTap,
          child: Padding(
            padding: EdgeInsets.symmetric(
              horizontal: _tokens.spacing.s2,
              vertical: _tokens.spacing.s1 + _tokens.spacing.hairline,
            ),
            child: Row(
              mainAxisSize: MainAxisSize.min,
              children: [
                Icon(Icons.arrow_upward, size: 18, color: _tokens.ink),
                SizedBox(width: _tokens.spacing.hairline),
                const Text(
                  'Top',
                  style: TextStyle(fontWeight: FontWeight.w900),
                ),
              ],
            ),
          ),
        ),
      ),
    );
  }
}
