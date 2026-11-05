import 'dart:async';

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:solvix/app.dart';
import 'package:solvix/features/auth/auth_providers.dart';

import 'fake_api_client.dart';
import 'fake_auth_repository.dart';

const String bannerText =
    'Your balance could fall below your reserve on 3 Nov 2026.';

Future<Object?> answer(RecordedCall call) async {
  final path = call.path;
  if (path == '/me') return <String, Object?>{'user_id': 'u1'};
  if (path == '/businesses') {
    return <Object?>[
      <String, Object?>{
        'id': 'b1',
        'name': 'Corner shop',
        'currency': 'NGN',
        'operating_reserve_kobo': 0,
      },
    ];
  }
  if (path == '/businesses/b1/alerts') {
    return <String, Object?>{
      'alerts': <Object?>[
        <String, Object?>{
          'id': 'a1',
          'status': 'open',
          'severity': 'critical',
          'summary': bannerText,
        },
      ],
    };
  }
  if (path == '/businesses/b1/connections') return <Object?>[];
  if (path == '/businesses/b1/transactions') {
    return <String, Object?>{
      'items': <Object?>[
        <String, Object?>{
          'id': 't1',
          'posted_on': '2026-11-02',
          'amount': -50000,
          'narration': 'Shell test purchase',
          'category': 'other',
        },
      ],
      'next_cursor': null,
    };
  }
  if (path.endsWith('/charts/forecast')) {
    return <String, Object?>{
      'state': 'no_forecast',
      'stale_days': 0,
      'reserve_kobo': 0,
      'first_breach_day': null,
      'actual': <Object?>[],
      'forecast': <Object?>[],
    };
  }
  if (path.endsWith('/charts/cash-position')) {
    return <String, Object?>{'state': 'empty', 'points': <Object?>[]};
  }
  if (path.endsWith('/charts/cash-flow')) {
    return <String, Object?>{'state': 'empty', 'periods': <Object?>[]};
  }
  if (path.endsWith('/charts/categories')) {
    return <String, Object?>{'state': 'empty', 'items': <Object?>[]};
  }
  throw StateError('unexpected ${call.method} $path');
}

Future<void> pumpShell(WidgetTester tester) async {
  await tester.pumpWidget(
    ProviderScope(
      overrides: [
        authRepositoryProvider.overrideWithValue(
          FakeAuthRepository(userId: 'u1'),
        ),
        baseApiClientProvider.overrideWithValue(FakeApiClient(answer)),
      ],
      child: const SolvixApp(showIntro: false),
    ),
  );
  for (var i = 0; i < 6; i++) {
    await tester.pump();
  }
}

Future<void> openTab(WidgetTester tester, String key) async {
  await tester.tap(find.byKey(Key('tab-$key')));
  for (var i = 0; i < 4; i++) {
    await tester.pump();
  }
}

void main() {
  testWidgets('the sentinel on Home opens the Alerts tab', (tester) async {
    tester.view.physicalSize = const Size(400, 2400);
    tester.view.devicePixelRatio = 1;
    addTearDown(tester.view.reset);
    await pumpShell(tester);

    await tester.tap(find.text(bannerText));
    for (var i = 0; i < 4; i++) {
      await tester.pump();
    }

    expect(find.text('Acknowledge'), findsOneWidget);
  });

  testWidgets('the Forecast tab shows the forecast screen', (tester) async {
    tester.view.physicalSize = const Size(400, 2400);
    tester.view.devicePixelRatio = 1;
    addTearDown(tester.view.reset);
    await pumpShell(tester);
    await openTab(tester, 'forecast');

    expect(find.text('Experimental'), findsOneWidget);
    expect(find.text('No forecast yet'), findsOneWidget);
  });

  testWidgets('the Alerts tab lists the alert', (tester) async {
    await pumpShell(tester);
    await openTab(tester, 'alerts');

    expect(find.text('Acknowledge'), findsOneWidget);
  });

  testWidgets('the Alerts tab and the bell both show the open count', (
    tester,
  ) async {
    await pumpShell(tester);

    expect(find.byKey(const Key('tab-badge')), findsOneWidget);
    expect(find.byKey(const Key('bell-badge')), findsOneWidget);
  });

  testWidgets('the header shows the business on the main tabs', (tester) async {
    await pumpShell(tester);
    for (final key in ['home', 'forecast', 'simulate', 'alerts', 'more']) {
      await openTab(tester, key);
      // Home also names the business in its own row under the header.
      expect(
        find.text('Corner shop'),
        key == 'home' ? findsNWidgets(2) : findsOneWidget,
        reason: key,
      );
    }
  });

  testWidgets('the Simulate tab says it is coming, with no scenarios', (
    tester,
  ) async {
    await pumpShell(tester);
    await openTab(tester, 'simulate');

    expect(find.text('Simulate is coming'), findsOneWidget);
    expect(find.textContaining('Scenario'), findsNothing);
  });

  testWidgets('More opens Transactions and Settings', (tester) async {
    tester.view.physicalSize = const Size(400, 2400);
    tester.view.devicePixelRatio = 1;
    addTearDown(tester.view.reset);
    await pumpShell(tester);
    await openTab(tester, 'more');

    await tester.tap(find.text('Transactions'));
    for (var i = 0; i < 6; i++) {
      await tester.pump(const Duration(milliseconds: 100));
    }
    expect(find.text('Shell test purchase'), findsOneWidget);

    await tester.tap(find.text('Back to More'));
    for (var i = 0; i < 6; i++) {
      await tester.pump(const Duration(milliseconds: 100));
    }
    await tester.tap(find.text('Business settings'));
    for (var i = 0; i < 6; i++) {
      await tester.pump(const Duration(milliseconds: 100));
    }
    expect(find.text('Operating reserve'), findsOneWidget);
  });

  testWidgets('More is titled System & Data and grouped like the prototype', (
    tester,
  ) async {
    tester.view.physicalSize = const Size(400, 2400);
    tester.view.devicePixelRatio = 1;
    addTearDown(tester.view.reset);
    await pumpShell(tester);
    await openTab(tester, 'more');

    expect(find.text('System & Data'), findsOneWidget);
    expect(find.text('FINANCIAL DATA'), findsOneWidget);
    expect(find.text('INTEGRATIONS & OPEN BANKING'), findsOneWidget);
    expect(find.text('BUSINESS & GOVERNANCE'), findsOneWidget);
    expect(find.text('ACCOUNT & PREFERENCES'), findsOneWidget);
    expect(
      find.text('Operating reserve floor (₦0.00) and business switcher'),
      findsOneWidget,
    );
  });

  testWidgets('More opens Provider connections with the header kept', (
    tester,
  ) async {
    tester.view.physicalSize = const Size(400, 2400);
    tester.view.devicePixelRatio = 1;
    addTearDown(tester.view.reset);
    await pumpShell(tester);
    await openTab(tester, 'more');
    await tester.tap(find.text('Provider connections'));
    for (var i = 0; i < 6; i++) {
      await tester.pump(const Duration(milliseconds: 100));
    }

    expect(find.text('Back to More'), findsOneWidget);
    expect(find.text('No connections yet'), findsOneWidget);
  });

  testWidgets('a More page keeps the header and has a Back to More pill', (
    tester,
  ) async {
    await pumpShell(tester);
    await openTab(tester, 'more');
    await tester.tap(find.text('Transactions'));
    for (var i = 0; i < 6; i++) {
      await tester.pump(const Duration(milliseconds: 100));
    }

    expect(find.text('Back to More'), findsOneWidget);
    expect(find.text('Corner shop'), findsOneWidget);
    expect(find.text('Shell test purchase'), findsOneWidget);

    await tester.tap(find.text('Back to More'));
    for (var i = 0; i < 6; i++) {
      await tester.pump(const Duration(milliseconds: 100));
    }
    expect(find.text('System & Data'), findsOneWidget);
  });

  testWidgets('More has a Sign out row that ends the session', (tester) async {
    tester.view.physicalSize = const Size(400, 2400);
    tester.view.devicePixelRatio = 1;
    addTearDown(tester.view.reset);
    final auth = FakeAuthRepository(userId: 'u1');
    await tester.pumpWidget(
      ProviderScope(
        overrides: [
          authRepositoryProvider.overrideWithValue(auth),
          baseApiClientProvider.overrideWithValue(FakeApiClient(answer)),
        ],
        child: const SolvixApp(showIntro: false),
      ),
    );
    for (var i = 0; i < 6; i++) {
      await tester.pump();
    }
    await openTab(tester, 'more');

    expect(find.text('ACCOUNT & PREFERENCES'), findsOneWidget);
    await tester.tap(find.text('Sign out'));
    for (var i = 0; i < 4; i++) {
      await tester.pump();
    }

    expect(auth.signOutCalls, 1);
  });

  testWidgets('the gear in the header opens More', (tester) async {
    tester.view.physicalSize = const Size(400, 2400);
    tester.view.devicePixelRatio = 1;
    addTearDown(tester.view.reset);
    await pumpShell(tester);

    await tester.tap(find.byKey(const Key('header-gear')));
    for (var i = 0; i < 4; i++) {
      await tester.pump();
    }

    expect(find.text('Business settings'), findsOneWidget);
    expect(find.text('Transactions'), findsOneWidget);
  });

  testWidgets('the Top button appears after scrolling and returns to top', (
    tester,
  ) async {
    tester.view.physicalSize = const Size(360, 360);
    tester.view.devicePixelRatio = 1;
    addTearDown(tester.view.reset);
    await pumpShell(tester);
    expect(find.byKey(const Key('top-button')), findsNothing);

    await tester.drag(find.byType(ListView).first, const Offset(0, -900));
    await tester.pump();
    await tester.pump();
    expect(find.byKey(const Key('top-button')), findsOneWidget);

    await tester.tap(find.byKey(const Key('top-button')));
    await tester.pumpAndSettle();

    expect(find.byKey(const Key('top-button')), findsNothing);
    expect(find.text('Corner shop'), findsWidgets);
  });

  for (final width in [375.0, 768.0, 1440.0]) {
    testWidgets(
      'every tab lays out without overflow at ${width.toInt()} wide',
      (tester) async {
        tester.view.physicalSize = Size(width, 900);
        tester.view.devicePixelRatio = 1;
        addTearDown(tester.view.reset);
        await pumpShell(tester);
        for (final key in ['home', 'forecast', 'simulate', 'alerts', 'more']) {
          await openTab(tester, key);
          expect(tester.takeException(), isNull, reason: '$key at $width');
        }
      },
    );
  }

  testWidgets('loading shows a labelled spinner for screen readers', (
    tester,
  ) async {
    final handle = tester.ensureSemantics();
    await tester.pumpWidget(
      ProviderScope(
        overrides: [
          authRepositoryProvider.overrideWithValue(
            FakeAuthRepository(userId: 'u1'),
          ),
          baseApiClientProvider.overrideWithValue(
            FakeApiClient((call) => Completer<Object?>().future),
          ),
        ],
        child: const SolvixApp(showIntro: false),
      ),
    );
    await tester.pump();

    expect(find.bySemanticsLabel('Loading'), findsWidgets);
    handle.dispose();
  });

  testWidgets('signing out clears the previous data and tab', (tester) async {
    tester.view.physicalSize = const Size(400, 2400);
    tester.view.devicePixelRatio = 1;
    addTearDown(tester.view.reset);
    var businessName = 'Corner shop';
    final auth = FakeAuthRepository(userId: 'u1');
    await tester.pumpWidget(
      ProviderScope(
        overrides: [
          authRepositoryProvider.overrideWithValue(auth),
          baseApiClientProvider.overrideWithValue(
            FakeApiClient((call) async {
              if (call.path == '/businesses') {
                return <Object?>[
                  <String, Object?>{
                    'id': 'b1',
                    'name': businessName,
                    'currency': 'NGN',
                    'operating_reserve_kobo': 0,
                  },
                ];
              }
              return answer(call);
            }),
          ),
        ],
        child: const SolvixApp(showIntro: false),
      ),
    );
    for (var i = 0; i < 6; i++) {
      await tester.pump();
    }
    await openTab(tester, 'more');
    expect(find.text('Corner shop'), findsWidgets);

    await tester.tap(find.text('Sign out'));
    for (var i = 0; i < 4; i++) {
      await tester.pump();
    }
    businessName = 'Second shop';
    await tester.enterText(
      find.byKey(const Key('email-field')),
      'b@example.com',
    );
    await tester.enterText(find.byKey(const Key('password-field')), 'pw');
    await tester.tap(find.byKey(const Key('sign-in-button')));
    for (var i = 0; i < 8; i++) {
      await tester.pump(const Duration(milliseconds: 50));
    }

    expect(find.text('Second shop'), findsWidgets);
    expect(find.text('Corner shop'), findsNothing);
    expect(find.byKey(const Key('tab-pill-home')), findsOneWidget);
  });

  testWidgets('a page opened from More closes when the session ends', (
    tester,
  ) async {
    await pumpShell(tester);
    await openTab(tester, 'more');
    await tester.tap(find.text('Transactions'));
    for (var i = 0; i < 6; i++) {
      await tester.pump(const Duration(milliseconds: 100));
    }
    expect(find.text('Shell test purchase'), findsOneWidget);

    final container = ProviderScope.containerOf(
      tester.element(find.byType(SolvixApp)),
    );
    await container.read(sessionProvider.notifier).expire();
    for (var i = 0; i < 6; i++) {
      await tester.pump(const Duration(milliseconds: 100));
    }

    expect(find.byKey(const Key('email-field')), findsOneWidget);
    expect(find.text('Shell test purchase'), findsNothing);
  });

  testWidgets('More lists every row of the prototype in its group order', (
    tester,
  ) async {
    tester.view.physicalSize = const Size(400, 2400);
    tester.view.devicePixelRatio = 1;
    addTearDown(tester.view.reset);
    await pumpShell(tester);
    await openTab(tester, 'more');

    const inOrder = [
      'FINANCIAL DATA',
      'Transactions',
      'Invoices & receivables',
      'Pre-shaped visualizations',
      'AI & EXECUTIVE BRIEFS',
      'Weekly executive digest',
      'INTEGRATIONS & OPEN BANKING',
      'Provider connections',
      'BUSINESS & GOVERNANCE',
      'Business settings',
      'Team & permissions',
      'Audit log',
      'ACCOUNT & PREFERENCES',
      'Executive profile',
      'Push sentinel settings',
      'Sign out',
    ];
    var previousY = -1.0;
    for (final label in inOrder) {
      final finder = find.text(label);
      expect(finder, findsOneWidget, reason: label);
      final y = tester.getTopLeft(finder).dy;
      expect(y, greaterThan(previousY), reason: label);
      previousY = y;
    }
  });

  testWidgets('rows with no feature behind them say Coming soon, no data', (
    tester,
  ) async {
    tester.view.physicalSize = const Size(400, 2400);
    tester.view.devicePixelRatio = 1;
    addTearDown(tester.view.reset);
    await pumpShell(tester);
    await openTab(tester, 'more');

    expect(find.text('Coming soon'), findsNWidgets(4));
    await tester.tap(find.text('Audit log'));
    for (var i = 0; i < 6; i++) {
      await tester.pump(const Duration(milliseconds: 100));
    }
    expect(find.text('Coming soon'), findsOneWidget);
    expect(
      find.textContaining('does not offer a way to read it'),
      findsOneWidget,
    );
    expect(find.text('Back to More'), findsOneWidget);
  });

  testWidgets('Executive profile shows the signed-in email and business', (
    tester,
  ) async {
    tester.view.physicalSize = const Size(400, 2400);
    tester.view.devicePixelRatio = 1;
    addTearDown(tester.view.reset);
    await pumpShell(tester);
    await openTab(tester, 'more');
    await tester.tap(find.text('Executive profile'));
    for (var i = 0; i < 6; i++) {
      await tester.pump(const Duration(milliseconds: 100));
    }

    expect(find.text('Signed in as'), findsOneWidget);
    expect(find.text('Business'), findsOneWidget);
    expect(find.text('NGN'), findsOneWidget);
  });
}
