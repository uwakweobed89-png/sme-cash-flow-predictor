import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:solvix/core/theme/theme.dart';
import 'package:solvix/core/theme/tokens.dart';
import 'package:solvix/features/auth/auth_providers.dart';
import 'package:solvix/features/auth/sign_in_screen.dart';
import 'package:solvix/features/business/business_providers.dart';
import 'package:solvix/features/forecast/forecast_providers.dart';
import 'package:solvix/features/home/home_providers.dart';
import 'package:solvix/features/intro/onboarding_screen.dart';
import 'package:solvix/features/intro/onboarding_store.dart';
import 'package:solvix/features/intro/splash_screen.dart';
import 'package:solvix/features/shell/app_shell.dart';
import 'package:solvix/features/shell/shell_providers.dart';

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

  /// Forgets everything that belongs to the last person: their businesses,
  /// the business and tab they had open, and every cached chart and list.
  /// Without this the next person to sign in would see the cached values.
  void _forgetUserData() {
    ref.invalidate(meProvider);
    ref.invalidate(businessesProvider);
    ref.invalidate(selectedBusinessIdProvider);
    ref.invalidate(shellTabProvider);
    ref.invalidate(forecastHorizonProvider);
    ref.invalidate(forecastViewProvider);
    ref.invalidate(forecastChartProvider);
    ref.invalidate(cashPositionProvider);
    ref.invalidate(cashFlowProvider);
    ref.invalidate(categoriesProvider);
    ref.invalidate(alertsProvider);
  }

  @override
  Widget build(BuildContext context) {
    final session = ref.watch(sessionProvider);
    ref.listen(sessionProvider, (previous, next) {
      final previousUser = previous is SignedIn ? previous.userId : null;
      final nextUser = next is SignedIn ? next.userId : null;
      if (previousUser != nextUser) _forgetUserData();
    });
    return MaterialApp(
      // A new key closes any page pushed on top (Transactions, Settings) when
      // the session starts or ends, so none is left over the sign-in screen.
      key: ValueKey<String?>(session is SignedIn ? session.userId : null),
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
