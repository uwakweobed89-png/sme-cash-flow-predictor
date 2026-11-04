import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:solvix/core/api/api_client.dart';
import 'package:solvix/core/theme/theme.dart';
import 'package:solvix/core/theme/tokens.dart';
import 'package:solvix/features/auth/auth_providers.dart';
import 'package:solvix/features/business/business.dart';
import 'package:solvix/features/shell/shell_header.dart';
import 'package:solvix/features/shell/shell_providers.dart';

import '../../fake_api_client.dart';
import '../../fake_auth_repository.dart';

Business business({String name = 'Corner shop', bool demo = false}) => Business(
  id: 'b1',
  name: name,
  currency: 'NGN',
  operatingReserveKobo: 0,
  isDemo: demo,
);

Json alert(String status) => <String, Object?>{
  'id': 'a-$status',
  'status': status,
  'severity': 'critical',
  'summary': 'x',
};

Future<ProviderContainer> pumpHeader(
  WidgetTester tester,
  Business shop, {
  List<Json> alerts = const <Json>[],
  Object? alertsError,
}) async {
  final api = FakeApiClient((call) async {
    if (alertsError != null) throw alertsError;
    return <String, Object?>{'alerts': alerts};
  });
  late ProviderContainer container;
  await tester.pumpWidget(
    ProviderScope(
      key: UniqueKey(),
      overrides: [
        authRepositoryProvider.overrideWithValue(
          FakeAuthRepository(userId: 'u1', email: 'sarah@example.com'),
        ),
        baseApiClientProvider.overrideWithValue(api),
      ],
      child: MaterialApp(
        theme: buildTheme(AppTokens.light),
        home: Scaffold(
          body: Consumer(
            builder: (context, ref, _) {
              container = ProviderScope.containerOf(context);
              return ShellHeader(business: shop);
            },
          ),
        ),
      ),
    ),
  );
  await tester.pump();
  await tester.pump();
  return container;
}

void main() {
  testWidgets('shows who is signed in under the business name', (tester) async {
    await pumpHeader(tester, business());

    expect(find.text('sarah@example.com'), findsOneWidget);
    expect(find.byIcon(Icons.verified_user_outlined), findsOneWidget);
  });

  testWidgets('shows no identity line when the email is not known', (
    tester,
  ) async {
    await tester.pumpWidget(
      ProviderScope(
        overrides: [
          authRepositoryProvider.overrideWithValue(
            FakeAuthRepository(userId: 'u1'),
          ),
          baseApiClientProvider.overrideWithValue(
            FakeApiClient(
              (call) async => <String, Object?>{'alerts': <Object?>[]},
            ),
          ),
        ],
        child: MaterialApp(
          theme: buildTheme(AppTokens.light),
          home: Scaffold(body: ShellHeader(business: business())),
        ),
      ),
    );
    await tester.pump();

    expect(find.byIcon(Icons.verified_user_outlined), findsNothing);
  });

  testWidgets('shows the business name and its first letter', (tester) async {
    await pumpHeader(tester, business(name: 'amaka stores'));

    expect(find.text('amaka stores'), findsOneWidget);
    expect(find.text('A'), findsOneWidget);
  });

  testWidgets('a name with no letters falls back to a question mark', (
    tester,
  ) async {
    await pumpHeader(tester, business(name: ''));
    expect(find.text('?'), findsOneWidget);
  });

  testWidgets('the Demo chip shows only for the demo business', (tester) async {
    await pumpHeader(tester, business(demo: true));
    expect(find.text('Demo'), findsOneWidget);

    await pumpHeader(tester, business());
    expect(find.text('Demo'), findsNothing);
  });

  testWidgets('a long name stays on at most two lines', (tester) async {
    tester.view.physicalSize = const Size(360, 640);
    tester.view.devicePixelRatio = 1;
    addTearDown(tester.view.reset);
    await pumpHeader(tester, business(name: 'N' * 200));

    expect(tester.takeException(), isNull);
    final text = tester.widget<Text>(find.text('N' * 200));
    expect(text.maxLines, 2);
    expect(text.overflow, TextOverflow.ellipsis);
  });

  testWidgets('the bell badge counts open alerts only', (tester) async {
    await pumpHeader(
      tester,
      business(),
      alerts: [alert('open'), alert('acknowledged'), alert('open')],
    );

    expect(find.byKey(const Key('bell-badge')), findsOneWidget);
    expect(find.text('2'), findsOneWidget);
  });

  testWidgets('no badge with no open alerts or when alerts fail to load', (
    tester,
  ) async {
    await pumpHeader(tester, business(), alerts: [alert('acknowledged')]);
    expect(find.byKey(const Key('bell-badge')), findsNothing);

    await pumpHeader(tester, business(), alertsError: const NetworkException());
    expect(find.byKey(const Key('bell-badge')), findsNothing);
  });

  testWidgets('a failed alerts check shows a warning mark on the bell', (
    tester,
  ) async {
    final handle = tester.ensureSemantics();
    await pumpHeader(tester, business(), alertsError: const NetworkException());

    expect(find.byKey(const Key('bell-unknown')), findsOneWidget);
    expect(find.bySemanticsLabel('Alerts, could not check'), findsOneWidget);

    await pumpHeader(tester, business(), alerts: [alert('open')]);
    expect(find.byKey(const Key('bell-unknown')), findsNothing);
    handle.dispose();
  });

  testWidgets('the bell opens Alerts and the gear opens More', (tester) async {
    final container = await pumpHeader(tester, business());

    await tester.tap(find.byKey(const Key('header-bell')));
    expect(container.read(shellTabProvider), tabAlerts);

    await tester.tap(find.byKey(const Key('header-gear')));
    expect(container.read(shellTabProvider), tabMore);
  });

  testWidgets('the buttons are labelled and at least 48 dp', (tester) async {
    final handle = tester.ensureSemantics();
    await pumpHeader(tester, business(), alerts: [alert('open')]);

    expect(find.bySemanticsLabel('Alerts, 1 open'), findsOneWidget);
    expect(find.bySemanticsLabel('Settings and more'), findsOneWidget);
    for (final key in ['header-bell', 'header-gear']) {
      final size = tester.getSize(find.byKey(Key(key)));
      expect(size.width, greaterThanOrEqualTo(48), reason: key);
      expect(size.height, greaterThanOrEqualTo(48), reason: key);
    }
    handle.dispose();
  });
}
