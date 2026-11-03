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

void main() {
  testWidgets('the banner on Home opens the Alerts tab', (tester) async {
    await pumpShell(tester);

    await tester.tap(find.text(bannerText));
    for (var i = 0; i < 4; i++) {
      await tester.pump();
    }

    expect(find.text('Acknowledge'), findsOneWidget);
  });

  testWidgets('the Forecast tab shows the forecast screen', (tester) async {
    await pumpShell(tester);

    await tester.tap(find.text('Forecast').last);
    for (var i = 0; i < 4; i++) {
      await tester.pump();
    }

    expect(find.text('Experimental'), findsOneWidget);
    expect(find.text('No forecast yet'), findsOneWidget);
  });

  testWidgets('the Alerts tab lists the alert', (tester) async {
    await pumpShell(tester);

    await tester.tap(find.text('Alerts').last);
    for (var i = 0; i < 4; i++) {
      await tester.pump();
    }

    expect(find.text('Acknowledge'), findsOneWidget);
  });

  testWidgets('the Transactions tab lists transactions', (tester) async {
    await pumpShell(tester);

    await tester.tap(find.text('Transactions').last);
    for (var i = 0; i < 4; i++) {
      await tester.pump();
    }

    expect(find.text('Shell test purchase'), findsOneWidget);
  });

  testWidgets('the Settings tab shows the reserve and sign out', (
    tester,
  ) async {
    await pumpShell(tester);

    await tester.tap(find.text('Settings').last);
    for (var i = 0; i < 4; i++) {
      await tester.pump();
    }

    expect(find.text('Operating reserve'), findsOneWidget);
    expect(find.text('Sign out'), findsOneWidget);
  });
}
