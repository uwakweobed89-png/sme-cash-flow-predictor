import 'package:fl_chart/fl_chart.dart';
import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:solvix/core/api/api_client.dart';
import 'package:solvix/core/money.dart';
import 'package:solvix/core/theme/theme.dart';
import 'package:solvix/core/theme/tokens.dart';
import 'package:solvix/features/auth/auth_providers.dart';
import 'package:solvix/features/business/business.dart';
import 'package:solvix/features/home/cash_flow_section.dart';
import 'package:solvix/features/home/cash_position_card.dart';
import 'package:solvix/features/home/categories_section.dart';
import 'package:solvix/features/home/home_screen.dart';
import 'package:solvix/shared/chart_summary.dart';
import 'package:solvix/shared/hard_widgets.dart';
import 'package:solvix/shared/soft_card.dart';
import 'package:solvix/shared/tone_chip.dart';

import '../../fake_api_client.dart';
import '../../fake_auth_repository.dart';

const Business shop = Business(
  id: 'b1',
  name: 'Corner shop',
  currency: 'NGN',
  operatingReserveKobo: 0,
  isDemo: false,
);

Json okPosition() => <String, Object?>{
  'state': 'ok',
  'currency': 'NGN',
  'points': <Object?>[
    <String, Object?>{'day': '2026-08-05', 'balance_kobo': 100000},
    <String, Object?>{'day': '2026-10-01', 'balance_kobo': 90000},
    <String, Object?>{'day': '2026-11-02', 'balance_kobo': 120050},
  ],
};

Json emptyPosition() => <String, Object?>{
  'state': 'empty',
  'currency': 'NGN',
  'points': <Object?>[],
};

Json alertJson(String status, {String summary = 'Low cash soon.'}) =>
    <String, Object?>{
      'id': 'a1',
      'business_id': 'b1',
      'kind': 'low_balance',
      'severity': 'critical',
      'status': status,
      'summary': summary,
    };

class Backend {
  Backend({Object? position, List<Json>? alerts})
    : position = position ?? okPosition(),
      alerts = alerts ?? <Json>[];

  Object? position;
  List<Json> alerts;
  Object? alertsError;
  int positionCalls = 0;

  late final FakeApiClient api = FakeApiClient((call) async {
    if (call.method == 'GET' &&
        call.path == '/businesses/b1/charts/cash-position') {
      positionCalls++;
      final value = position;
      if (value is Exception) throw value;
      return value;
    }
    if (call.method == 'GET' && call.path == '/businesses/b1/alerts') {
      final error = alertsError;
      if (error is Exception) throw error;
      return <String, Object?>{'alerts': alerts};
    }
    if (call.method == 'GET' &&
        call.path == '/businesses/b1/charts/cash-flow') {
      return <String, Object?>{
        'state': 'empty',
        'currency': 'NGN',
        'period': 'week',
        'periods': <Object?>[],
      };
    }
    if (call.method == 'GET' &&
        call.path == '/businesses/b1/charts/categories') {
      return <String, Object?>{
        'state': 'empty',
        'currency': 'NGN',
        'direction': 'out',
        'days': 30,
        'items': <Object?>[],
      };
    }
    if (call.method == 'POST' && call.path == '/demo/business') {
      return <String, Object?>{
        'id': 'd1',
        'name': 'Demo shop',
        'currency': 'NGN',
        'operating_reserve_kobo': 0,
        'is_demo': true,
      };
    }
    if (call.method == 'GET' && call.path == '/businesses') {
      return <Object?>[];
    }
    throw StateError('unexpected ${call.method} ${call.path}');
  });
}

Future<void> pumpHome(
  WidgetTester tester,
  Backend backend, {
  VoidCallback? onOpenAlerts,
}) async {
  await tester.pumpWidget(
    ProviderScope(
      overrides: [
        authRepositoryProvider.overrideWithValue(
          FakeAuthRepository(userId: 'u1'),
        ),
        baseApiClientProvider.overrideWithValue(backend.api),
      ],
      child: MaterialApp(
        theme: buildTheme(AppTokens.light),
        home: Scaffold(
          body: HomeScreen(business: shop, onOpenAlerts: onOpenAlerts ?? () {}),
        ),
      ),
    ),
  );
  await tester.pump();
  await tester.pump();
}

void main() {
  testWidgets('ok shows the latest balance and a labelled line chart', (
    tester,
  ) async {
    final handle = tester.ensureSemantics();
    final backend = Backend();
    await pumpHome(tester, backend);

    expect(find.text(formatNaira(120050)), findsOneWidget);
    expect(find.byType(LineChart), findsOneWidget);
    const expected =
        'Cash balance over time. Latest balance ₦1,200.50 on 2 Nov 2026, '
        'from 5 Aug 2026 to 2 Nov 2026.';
    expect(
      find.byWidgetPredicate(
        (widget) => widget is Semantics && widget.properties.label == expected,
      ),
      findsOneWidget,
    );
    handle.dispose();
  });

  testWidgets('asks for 90 days of the selected business and its alerts', (
    tester,
  ) async {
    final backend = Backend();
    await pumpHome(tester, backend);

    final position = backend.api.calls.firstWhere(
      (call) => call.path.endsWith('/charts/cash-position'),
    );
    expect(position.query, <String, String>{'days': '90'});
    expect(
      backend.api.calls.any((call) => call.path == '/businesses/b1/alerts'),
      isTrue,
    );
  });

  testWidgets('empty state invites the demo business and creates it', (
    tester,
  ) async {
    final backend = Backend(position: emptyPosition());
    await pumpHome(tester, backend);

    expect(find.text('No transactions yet'), findsOneWidget);
    expect(find.byType(LineChart), findsNothing);
    await tester.tap(find.text('Try the demo business'));
    await tester.pump();
    await tester.pump();

    expect(
      backend.api.calls.where(
        (call) => call.method == 'POST' && call.path == '/demo/business',
      ),
      hasLength(1),
    );
  });

  testWidgets('error shows Retry, and Retry loads again', (tester) async {
    final backend = Backend(
      position: const ApiException(
        status: 500,
        code: 'internal',
        message: 'boom',
      ),
    );
    await pumpHome(tester, backend);

    expect(find.text('Retry'), findsOneWidget);
    expect(find.text('boom'), findsNothing);

    backend.position = okPosition();
    await tester.tap(find.text('Retry'));
    await tester.pump();
    await tester.pump();

    expect(backend.positionCalls, 2);
    expect(find.text(formatNaira(120050)), findsOneWidget);
  });

  testWidgets('an unknown state or a malformed point is an error', (
    tester,
  ) async {
    final backend = Backend(
      position: <String, Object?>{
        'state': 'ok',
        'currency': 'NGN',
        'points': <Object?>[
          <String, Object?>{'day': '2026-11-02', 'balance_kobo': 'lots'},
        ],
      },
    );
    await pumpHome(tester, backend);

    expect(find.text('Retry'), findsOneWidget);
    expect(find.byType(LineChart), findsNothing);
  });

  testWidgets('an open alert shows its summary verbatim and opens Alerts', (
    tester,
  ) async {
    var opened = 0;
    final backend = Backend(
      alerts: [
        alertJson(
          'open',
          summary: 'Your balance could fall below your reserve on 3 Nov 2026.',
        ),
      ],
    );
    await pumpHome(tester, backend, onOpenAlerts: () => opened++);

    final banner = find.text(
      'Your balance could fall below your reserve on 3 Nov 2026.',
    );
    expect(banner, findsOneWidget);
    await tester.tap(banner);
    expect(opened, 1);
  });

  testWidgets('the alert banner is a soft row with a severity chip', (
    tester,
  ) async {
    final backend = Backend(alerts: [alertJson('open')]);
    await pumpHome(tester, backend);

    expect(find.text('Critical'), findsOneWidget);
    expect(find.byType(ToneChip), findsOneWidget);
  });

  testWidgets('Home sections use the soft surface, not the hard one', (
    tester,
  ) async {
    tester.view.physicalSize = const Size(400, 2400);
    tester.view.devicePixelRatio = 1;
    addTearDown(tester.view.reset);
    final backend = Backend(alerts: [alertJson('open')]);
    await pumpHome(tester, backend);

    for (final section in [
      CashPositionCard,
      CashFlowSection,
      CategoriesSection,
    ]) {
      expect(
        find.descendant(
          of: find.byType(section),
          matching: find.byType(SoftCard),
        ),
        findsOneWidget,
        reason: '$section',
      );
      expect(
        find.descendant(
          of: find.byType(section),
          matching: find.byType(HardCard),
        ),
        findsNothing,
        reason: '$section',
      );
    }
  });

  testWidgets('reduced motion turns the chart animation off', (tester) async {
    tester.platformDispatcher.accessibilityFeaturesTestValue =
        const FakeAccessibilityFeatures(disableAnimations: true);
    addTearDown(tester.platformDispatcher.clearAccessibilityFeaturesTestValue);
    await pumpHome(tester, Backend());

    expect(
      tester.widget<LineChart>(find.byType(LineChart)).duration,
      Duration.zero,
    );
  });

  testWidgets('the chart animates by default', (tester) async {
    await pumpHome(tester, Backend());

    expect(
      tester.widget<LineChart>(find.byType(LineChart)).duration,
      isNot(Duration.zero),
    );
  });

  testWidgets('an acknowledged alert shows no banner', (tester) async {
    final backend = Backend(alerts: [alertJson('acknowledged')]);
    await pumpHome(tester, backend);

    expect(find.text('Low cash soon.'), findsNothing);
  });

  testWidgets('a failed alerts call leaves the balance on screen', (
    tester,
  ) async {
    final backend = Backend()..alertsError = const NetworkException();
    await pumpHome(tester, backend);

    expect(find.text(formatNaira(120050)), findsOneWidget);
  });

  test('plotValue converts kobo to a double only for plotting', () {
    expect(plotValue(120050), 1200.5);
    expect(plotValue(-50), -0.5);
  });
}
