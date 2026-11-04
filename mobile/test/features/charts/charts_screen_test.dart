import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:solvix/core/theme/theme.dart';
import 'package:solvix/core/theme/tokens.dart';
import 'package:solvix/features/auth/auth_providers.dart';
import 'package:solvix/features/business/business.dart';
import 'package:solvix/features/charts/charts_screen.dart';

import '../../fake_api_client.dart';
import '../../fake_auth_repository.dart';

const Business shop = Business(
  id: 'b1',
  name: 'Corner shop',
  currency: 'NGN',
  operatingReserveKobo: 0,
  isDemo: false,
);

Future<void> pump(WidgetTester tester) async {
  tester.view.physicalSize = const Size(400, 2400);
  tester.view.devicePixelRatio = 1;
  addTearDown(tester.view.reset);
  final api = FakeApiClient((call) async {
    if (call.path.endsWith('/charts/cash-position')) {
      return <String, Object?>{'state': 'empty', 'points': <Object?>[]};
    }
    if (call.path.endsWith('/charts/cash-flow')) {
      return <String, Object?>{'state': 'empty', 'periods': <Object?>[]};
    }
    if (call.path.endsWith('/charts/categories')) {
      return <String, Object?>{'state': 'empty', 'items': <Object?>[]};
    }
    throw StateError('unexpected ${call.path}');
  });
  await tester.pumpWidget(
    ProviderScope(
      overrides: [
        authRepositoryProvider.overrideWithValue(
          FakeAuthRepository(userId: 'u1'),
        ),
        baseApiClientProvider.overrideWithValue(api),
      ],
      child: MaterialApp(
        theme: buildTheme(AppTokens.light),
        home: const Scaffold(body: ChartsScreen(business: shop)),
      ),
    ),
  );
  await tester.pump();
  await tester.pump();
}

void main() {
  testWidgets('starts on the cash position chart and says where it is from', (
    tester,
  ) async {
    await pump(tester);

    expect(find.text('Charts'), findsOneWidget);
    expect(
      find.text('Drawn from your stored data. Forecasts are experimental.'),
      findsOneWidget,
    );
    expect(find.text('Cash position'), findsWidgets);
  });

  testWidgets('each tab shows its own chart section', (tester) async {
    await pump(tester);

    await tester.tap(find.text('Money in and out'));
    await tester.pump();
    await tester.pump();
    expect(find.text('No cash flow yet'), findsOneWidget);

    await tester.tap(find.text('Spending'));
    await tester.pump();
    await tester.pump();
    expect(find.text('No spending to show yet'), findsOneWidget);
    expect(find.text('No cash flow yet'), findsNothing);
  });
}
