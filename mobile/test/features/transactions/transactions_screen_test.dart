import 'dart:async';

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:solvix/core/api/api_client.dart';
import 'package:solvix/core/theme/theme.dart';
import 'package:solvix/core/theme/tokens.dart';
import 'package:solvix/features/auth/auth_providers.dart';
import 'package:solvix/features/business/business.dart';
import 'package:solvix/features/transactions/transactions_screen.dart';
import 'package:solvix/shared/hard_widgets.dart';

import '../../fake_api_client.dart';
import '../../fake_auth_repository.dart';

const Business shop = Business(
  id: 'b1',
  name: 'Corner shop',
  currency: 'NGN',
  operatingReserveKobo: 0,
  isDemo: false,
);

Json tx(
  String id,
  int amount, {
  String narration = 'POS sale',
  String category = 'sales',
  String day = '2026-11-02',
}) => <String, Object?>{
  'id': id,
  'account_id': 'acc1',
  'posted_on': day,
  'amount': amount,
  'narration': narration,
  'category': category,
  'created_at': '2026-11-02T10:00:00Z',
};

Json page(List<Json> items, {String? next}) => <String, Object?>{
  'items': items,
  'next_cursor': next,
};

Future<void> pumpTransactions(WidgetTester tester, FakeApiClient api) async {
  await tester.pumpWidget(
    ProviderScope(
      key: UniqueKey(),
      overrides: [
        authRepositoryProvider.overrideWithValue(
          FakeAuthRepository(userId: 'u1'),
        ),
        baseApiClientProvider.overrideWithValue(api),
      ],
      child: MaterialApp(
        theme: buildTheme(AppTokens.light),
        home: const Scaffold(body: TransactionsScreen(business: shop)),
      ),
    ),
  );
  await tester.pump();
  await tester.pump();
}

Future<void> settle(WidgetTester tester) async {
  await tester.pump();
  await tester.pump();
  await tester.pump();
}

void main() {
  testWidgets('shows the first page with date, narration, category, amount', (
    tester,
  ) async {
    final api = FakeApiClient(
      (call) async => page([
        tx('t1', -50000, narration: 'Airtime top up', category: 'airtime_data'),
        tx('t2', 1250075, day: '2026-11-01'),
      ]),
    );
    await pumpTransactions(tester, api);

    expect(api.calls.single.path, '/businesses/b1/transactions');
    expect(api.calls.single.query, <String, String>{'limit': '25'});
    expect(find.text('Airtime top up'), findsOneWidget);
    expect(find.text('-₦500.00'), findsOneWidget);
    expect(find.text('₦12,500.75'), findsOneWidget);
    expect(find.text('2 Nov 2026'), findsOneWidget);
    expect(find.text('Airtime data'), findsOneWidget);
    expect(find.text('Load more'), findsNothing);
  });

  testWidgets('rows show a direction tile and the page says it is read only', (
    tester,
  ) async {
    final api = FakeApiClient(
      (call) async => page([tx('t1', -50000), tx('t2', 1250075)]),
    );
    await pumpTransactions(tester, api);

    expect(find.byIcon(Icons.arrow_upward), findsOneWidget);
    expect(find.byIcon(Icons.arrow_downward), findsOneWidget);
    expect(find.text('Read only'), findsOneWidget);
    expect(find.text('2 records'), findsOneWidget);
    expect(find.byType(HardCard), findsNothing);
  });

  testWidgets('with more pages the count says how many are loaded', (
    tester,
  ) async {
    final api = FakeApiClient(
      (call) async => page([tx('t1', -50000)], next: 'c1'),
    );
    await pumpTransactions(tester, api);

    expect(find.text('1 loaded'), findsOneWidget);
  });

  testWidgets('Load more fetches the next page by cursor and appends it', (
    tester,
  ) async {
    final api = FakeApiClient((call) async {
      if (call.query['cursor'] == 'abc') {
        return page([tx('t2', 200, narration: 'Second page')]);
      }
      return page([tx('t1', 100, narration: 'First page')], next: 'abc');
    });
    await pumpTransactions(tester, api);

    await tester.tap(find.text('Load more'));
    await settle(tester);

    expect(api.calls.last.query, <String, String>{
      'limit': '25',
      'cursor': 'abc',
    });
    expect(find.text('First page'), findsOneWidget);
    expect(find.text('Second page'), findsOneWidget);
    expect(find.text('Load more'), findsNothing);
  });

  testWidgets('a second tap while a page loads sends nothing more', (
    tester,
  ) async {
    final gate = Completer<void>();
    final api = FakeApiClient((call) async {
      if (call.query.containsKey('cursor')) {
        await gate.future;
        return page([tx('t2', 200)]);
      }
      return page([tx('t1', 100)], next: 'abc');
    });
    await pumpTransactions(tester, api);

    await tester.tap(find.text('Load more'));
    await tester.pump();
    final button = tester.widget<HardButton>(find.byType(HardButton));
    expect(button.onPressed, isNull);
    gate.complete();
    await settle(tester);

    expect(api.calls.where((c) => c.query.containsKey('cursor')), hasLength(1));
  });

  testWidgets('a failed Load more keeps the rows and lets the user retry', (
    tester,
  ) async {
    var fail = true;
    final api = FakeApiClient((call) async {
      if (call.query.containsKey('cursor')) {
        if (fail) throw const NetworkException();
        return page([tx('t2', 200, narration: 'Second page')]);
      }
      return page([tx('t1', 100, narration: 'First page')], next: 'abc');
    });
    await pumpTransactions(tester, api);

    await tester.tap(find.text('Load more'));
    await settle(tester);
    expect(find.text(NetworkException.message), findsOneWidget);
    expect(find.text('First page'), findsOneWidget);

    fail = false;
    await tester.tap(find.text('Load more'));
    await settle(tester);
    expect(find.text('Second page'), findsOneWidget);
    expect(find.text(NetworkException.message), findsNothing);
  });

  testWidgets('no transactions shows an empty state', (tester) async {
    await pumpTransactions(tester, FakeApiClient((call) async => page([])));

    expect(find.text('No transactions yet'), findsOneWidget);
  });

  testWidgets('an error on the first page shows Retry, which loads again', (
    tester,
  ) async {
    var fail = true;
    final api = FakeApiClient((call) async {
      if (fail) {
        throw const ApiException(
          status: 500,
          code: 'internal',
          message: 'boom',
        );
      }
      return page([tx('t1', 100, narration: 'Back again')]);
    });
    await pumpTransactions(tester, api);

    expect(find.text('boom'), findsNothing);
    fail = false;
    await tester.tap(find.text('Retry'));
    await settle(tester);

    expect(find.text('Back again'), findsOneWidget);
  });

  testWidgets('a row with a text amount is an error', (tester) async {
    final bad = tx('t1', 1)..['amount'] = 'lots';
    await pumpTransactions(tester, FakeApiClient((call) async => page([bad])));

    expect(find.text('Retry'), findsOneWidget);
  });

  testWidgets('a long narration is cut off on one or two lines at 360 dp', (
    tester,
  ) async {
    tester.view.physicalSize = const Size(360, 900);
    tester.view.devicePixelRatio = 1;
    addTearDown(tester.view.reset);
    final longText = 'y' * 200;
    await pumpTransactions(
      tester,
      FakeApiClient(
        (call) async => page([tx('t1', -123456789, narration: longText)]),
      ),
    );

    expect(tester.takeException(), isNull);
    final text = tester.widget<Text>(find.text(longText));
    expect(text.overflow, TextOverflow.ellipsis);
    expect(text.maxLines, 2);
  });
}
