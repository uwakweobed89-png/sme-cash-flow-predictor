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
  if (path == '/businesses/b1/members') {
    return <Object?>[
      <String, Object?>{'user_id': 'u1', 'role': 'owner'},
    ];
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
    await tester.tap(find.text('Business Settings'));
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
    await tester.tap(find.text('Provider Connections'));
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
    await tester.tap(find.text('Sign Out'));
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

    expect(find.text('Business Settings'), findsOneWidget);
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

    await tester.tap(find.text('Sign Out'));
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
      'Invoices & Receivables',
      'Pre-Shaped Visualizations',
      'AI & EXECUTIVE BRIEFS (LANE 2)',
      'Weekly Executive Digest',
      'INTEGRATIONS & OPEN BANKING',
      'Provider Connections',
      'BUSINESS & GOVERNANCE',
      'Business Settings',
      'Team & Permissions',
      'Audit Log',
      'ACCOUNT & PREFERENCES',
      'Executive Profile',
      'Push Sentinel Settings',
      'Sign Out',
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
    await tester.tap(find.text('Audit Log'));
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

  testWidgets('Executive Profile follows the prototype page layout', (
    tester,
  ) async {
    tester.view.physicalSize = const Size(400, 3200);
    tester.view.devicePixelRatio = 1;
    addTearDown(tester.view.reset);
    await pumpShell(tester);
    await openTab(tester, 'more');
    await tester.tap(find.text('Executive Profile'));
    for (var i = 0; i < 6; i++) {
      await tester.pump(const Duration(milliseconds: 100));
    }

    expect(find.text('Executive Profile'), findsOneWidget);
    expect(find.text('Signing powers & legal registration'), findsOneWidget);
    expect(find.byKey(const Key('profile-back')), findsOneWidget);
    expect(find.text('Back to More'), findsNothing);
    for (final control in [
      'profile-edit',
      'profile-download',
      'profile-camera',
      'profile-upload',
      'profile-presets',
      'profile-delete',
    ]) {
      expect(find.byKey(Key(control)), findsOneWidget, reason: control);
    }
    for (final heading in [
      'EXECUTIVE IDENTITY',
      'COMPANY & ENTITY',
      'TAX & BANKING',
      'SECURITY & ACCESS',
    ]) {
      expect(find.text(heading), findsOneWidget, reason: heading);
    }
    for (final label in [
      'FULL LEGAL NAME',
      'CORPORATE TITLE',
      'WORK EMAIL',
      'DIRECT PHONE',
      'SIGNING POWER & LIMIT',
      'LEGAL NAME',
      'TRADE NAME (DBA)',
      'ENTITY STRUCTURE',
      'INDUSTRY SECTOR',
      'OFFICE ADDRESS',
      'TAX ID / EIN',
      'D-U-N-S NUMBER',
      'PRIMARY BANK',
      'TWO-FACTOR SIGN IN',
      'LAST VERIFIED SESSION',
    ]) {
      expect(find.text(label), findsOneWidget, reason: label);
    }
    expect(find.text('Role: Owner'), findsNWidgets(2));
    expect(find.text('Corner shop'), findsWidgets);

    await tester.tap(find.byKey(const Key('profile-back')));
    for (var i = 0; i < 6; i++) {
      await tester.pump(const Duration(milliseconds: 100));
    }
    expect(find.text('System & Data'), findsOneWidget);
  });

  for (final (key, message) in [
    ('profile-edit', 'Editing the profile is not in the app yet.'),
    ('profile-download', 'Downloading the profile is not in the app yet.'),
    ('profile-camera', 'Changing the photo is not in the app yet.'),
    ('profile-upload', 'Uploading a photo is not in the app yet.'),
    ('profile-presets', 'Photo presets is not in the app yet.'),
    ('profile-delete', 'Removing the photo is not in the app yet.'),
  ]) {
    testWidgets('the $key button says it is not in the app yet', (
      tester,
    ) async {
      tester.view.physicalSize = const Size(400, 3200);
      tester.view.devicePixelRatio = 1;
      addTearDown(tester.view.reset);
      await pumpShell(tester);
      await openTab(tester, 'more');
      await tester.tap(find.text('Executive Profile'));
      for (var i = 0; i < 6; i++) {
        await tester.pump(const Duration(milliseconds: 100));
      }

      await tester.tap(find.byKey(Key(key)));
      await tester.pump();
      expect(find.text(message), findsOneWidget);
    });
  }

  testWidgets('the header card follows the prototype and Sparky is honest', (
    tester,
  ) async {
    tester.view.physicalSize = const Size(400, 2400);
    tester.view.devicePixelRatio = 1;
    addTearDown(tester.view.reset);
    await pumpShell(tester);

    expect(find.text('Solvix'), findsOneWidget);
    expect(find.text('Telemetry'), findsOneWidget);
    expect(find.text('Sparky AI'), findsOneWidget);
    await tester.tap(find.byKey(const Key('header-sparky')));
    await tester.pump();
    expect(
      find.textContaining('Sparky AI is not in the app yet'),
      findsOneWidget,
    );
  });

  Future<void> settle(WidgetTester tester) async {
    for (var i = 0; i < 6; i++) {
      await tester.pump(const Duration(milliseconds: 100));
    }
  }

  Finder inSheet(String text) =>
      find.descendant(of: find.byType(BottomSheet), matching: find.text(text));

  Future<void> tallMore(WidgetTester tester) async {
    tester.view.physicalSize = const Size(400, 2400);
    tester.view.devicePixelRatio = 1;
    addTearDown(tester.view.reset);
    await pumpShell(tester);
    await openTab(tester, 'more');
  }

  testWidgets('tapping the header identity opens the profile sheet', (
    tester,
  ) async {
    await tallMore(tester);
    await tester.tap(find.byKey(const Key('header-profile')));
    await settle(tester);

    expect(find.text('Role & Authority:'), findsOneWidget);
    expect(find.byKey(const Key('profile-sheet-role')), findsOneWidget);
    expect(inSheet('Owner'), findsOneWidget);
    expect(inSheet('Executive Profile'), findsOneWidget);
    expect(inSheet('Notification Sentinel'), findsOneWidget);
    expect(inSheet('Sign Out'), findsOneWidget);

    await tester.tap(inSheet('Executive Profile'));
    await settle(tester);
    expect(find.text('Signing powers & legal registration'), findsOneWidget);
  });

  testWidgets('the profile sheet Sign Out ends the session', (tester) async {
    await tallMore(tester);
    await tester.tap(find.byKey(const Key('header-profile')));
    await settle(tester);
    await tester.tap(inSheet('Sign Out'));
    await settle(tester);

    expect(find.byKey(const Key('email-field')), findsOneWidget);
  });

  testWidgets('Push sentinel opens the three tab dialog and saves honestly', (
    tester,
  ) async {
    await tallMore(tester);
    await tester.tap(find.text('Push Sentinel Settings'));
    await settle(tester);

    expect(find.text('DANGER ZONE PUSH SENTINEL'), findsOneWidget);
    expect(find.text('Settings'), findsOneWidget);
    expect(find.text('Lockscreen Preview'), findsOneWidget);
    expect(find.text('History (0)'), findsOneWidget);
    expect(find.text('Push permission: not available yet'), findsOneWidget);
    expect(find.text('Danger Zone Push Alerts'), findsOneWidget);
    expect(find.text('Notify When App is Minimized'), findsOneWidget);
    expect(find.text('Notification Lead Time Window'), findsOneWidget);
    expect(find.text('30 Days Out'), findsOneWidget);

    await tester.tap(find.text('14 Days'));
    await tester.pump();
    expect(find.text('14 Days Out'), findsOneWidget);

    await tester.tap(find.byKey(const Key('sentinel-save')));
    await settle(tester);
    expect(find.text('DANGER ZONE PUSH SENTINEL'), findsNothing);
    expect(
      find.textContaining('Push alerts are not active yet'),
      findsOneWidget,
    );
  });

  testWidgets('the sentinel preview and history never invent alerts', (
    tester,
  ) async {
    await tallMore(tester);
    await tester.tap(find.text('Push Sentinel Settings'));
    await settle(tester);

    await tester.tap(find.text('Lockscreen Preview'));
    await tester.pump();
    expect(find.textContaining('Nothing is sent'), findsOneWidget);
    expect(find.text('Window: 30 days ahead'), findsOneWidget);

    await tester.tap(find.text('History (0)'));
    await tester.pump();
    expect(find.byKey(const Key('sentinel-history-empty')), findsOneWidget);

    await tester.tap(find.byKey(const Key('sentinel-cancel')));
    await settle(tester);
    expect(find.text('DANGER ZONE PUSH SENTINEL'), findsNothing);
  });

  testWidgets('Weekly Executive Digest opens a sheet with the button off', (
    tester,
  ) async {
    await tallMore(tester);
    await tester.tap(find.text('Weekly Executive Digest'));
    await settle(tester);

    expect(inSheet('Weekly Executive Digest'), findsOneWidget);
    expect(find.byKey(const Key('digest-body')), findsOneWidget);
    expect(find.text('Re-Generate Weekly Digest'), findsOneWidget);
    expect(
      tester
          .widget<FilledButton>(find.byKey(const Key('digest-generate')))
          .onPressed,
      isNull,
    );

    await tester.tap(find.byKey(const Key('digest-close')));
    await settle(tester);
    expect(find.byKey(const Key('digest-body')), findsNothing);
  });
}
