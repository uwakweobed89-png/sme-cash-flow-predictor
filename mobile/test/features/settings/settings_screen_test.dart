import 'dart:async';

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:solvix/core/api/api_client.dart';
import 'package:solvix/core/theme/theme.dart';
import 'package:solvix/core/theme/tokens.dart';
import 'package:solvix/features/auth/auth_providers.dart';
import 'package:solvix/features/business/business_providers.dart';
import 'package:solvix/features/settings/settings_screen.dart';
import 'package:solvix/shared/hard_widgets.dart';

import '../../fake_api_client.dart';
import '../../fake_auth_repository.dart';

Json biz(String id, String name, int reserve) => <String, Object?>{
  'id': id,
  'name': name,
  'currency': 'NGN',
  'operating_reserve_kobo': reserve,
};

class Backend {
  Backend()
    : businesses = [biz('b1', 'Corner shop', 100000), biz('b2', 'Bakery', 0)];

  List<Json> businesses;
  Object? patchError;
  Completer<void>? patchGate;
  int patchCalls = 0;

  late final FakeApiClient api = FakeApiClient((call) async {
    if (call.method == 'GET' && call.path == '/businesses') {
      return List<Object?>.of(businesses);
    }
    if (call.method == 'PATCH' && call.path == '/businesses/b1') {
      patchCalls++;
      final gate = patchGate;
      if (gate != null) await gate.future;
      final error = patchError;
      if (error != null) throw error;
      businesses[0] = biz(
        'b1',
        'Corner shop',
        call.body!['operating_reserve_kobo']! as int,
      );
      return businesses[0];
    }
    throw StateError('unexpected ${call.method} ${call.path}');
  });
}

Future<FakeAuthRepository> pumpSettings(
  WidgetTester tester,
  Backend backend,
) async {
  final auth = FakeAuthRepository(userId: 'u1');
  await tester.pumpWidget(
    ProviderScope(
      key: UniqueKey(),
      overrides: [
        authRepositoryProvider.overrideWithValue(auth),
        baseApiClientProvider.overrideWithValue(backend.api),
      ],
      child: MaterialApp(
        theme: buildTheme(AppTokens.light),
        home: Scaffold(
          body: Consumer(
            builder: (context, ref, _) {
              final business = ref.watch(selectedBusinessProvider);
              if (business == null) return const SizedBox();
              return SettingsScreen(business: business);
            },
          ),
        ),
      ),
    ),
  );
  for (var i = 0; i < 4; i++) {
    await tester.pump();
  }
  return auth;
}

Future<void> settle(WidgetTester tester) async {
  for (var i = 0; i < 4; i++) {
    await tester.pump();
  }
}

Future<void> saveReserve(WidgetTester tester, String text) async {
  await tester.enterText(find.byKey(const Key('reserve-field')), text);
  await tester.tap(find.text('Save reserve'));
  await settle(tester);
}

void main() {
  testWidgets('lists the businesses and switches the selected one', (
    tester,
  ) async {
    await pumpSettings(tester, Backend());

    expect(find.text('Corner shop'), findsWidgets);
    expect(find.text('Bakery'), findsOneWidget);
    expect(find.text('Selected'), findsOneWidget);

    await tester.tap(find.text('Bakery'));
    await settle(tester);

    expect(find.text('Selected'), findsOneWidget);
    expect(
      find.descendant(
        of: find.byKey(const Key('business-b2')),
        matching: find.text('Selected'),
      ),
      findsOneWidget,
    );
  });

  testWidgets('shows the current reserve in the field', (tester) async {
    await pumpSettings(tester, Backend());

    final field = tester.widget<TextFormField>(
      find.byKey(const Key('reserve-field')),
    );
    expect(field.controller!.text, '1000.00');
  });

  testWidgets('saving sends whole kobo and says it was saved', (tester) async {
    final backend = Backend();
    await pumpSettings(tester, backend);

    await saveReserve(tester, '2,500.50');

    final patch = backend.api.calls.singleWhere((c) => c.method == 'PATCH');
    expect(patch.body, <String, Object?>{'operating_reserve_kobo': 250050});
    expect(find.text('Reserve saved.'), findsOneWidget);
  });

  testWidgets('an amount that is not naira sends nothing', (tester) async {
    final backend = Backend();
    await pumpSettings(tester, backend);

    await saveReserve(tester, '12.345');

    expect(backend.patchCalls, 0);
    expect(
      find.text('Enter an amount in naira, like 150000 or 150000.50.'),
      findsOneWidget,
    );
  });

  testWidgets('403 disables saving and says why', (tester) async {
    final backend = Backend()
      ..patchError = const ApiException(
        status: 403,
        code: 'forbidden',
        message: 'no',
      );
    await pumpSettings(tester, backend);

    await saveReserve(tester, '500');

    expect(
      find.text('Only owners and admins can change the reserve.'),
      findsOneWidget,
    );
    final save = tester.widget<HardButton>(
      find.widgetWithText(HardButton, 'Save reserve'),
    );
    expect(save.onPressed, isNull);
  });

  testWidgets('422 says the amount is not allowed', (tester) async {
    final backend = Backend()
      ..patchError = const ApiException(
        status: 422,
        code: 'unprocessable',
        message: 'server words',
      );
    await pumpSettings(tester, backend);

    await saveReserve(tester, '500');

    expect(find.text('That amount is not allowed.'), findsOneWidget);
    expect(find.textContaining('server words'), findsNothing);
  });

  testWidgets('a second tap while saving sends nothing more', (tester) async {
    final backend = Backend()..patchGate = Completer<void>();
    await pumpSettings(tester, backend);

    await tester.enterText(find.byKey(const Key('reserve-field')), '500');
    await tester.tap(find.text('Save reserve'));
    await tester.pump();
    final save = tester.widget<HardButton>(
      find.widgetWithText(HardButton, 'Saving'),
    );
    expect(save.onPressed, isNull);
    backend.patchGate!.complete();
    await settle(tester);

    expect(backend.patchCalls, 1);
  });

  testWidgets('Sign out ends the session', (tester) async {
    final auth = await pumpSettings(tester, Backend());

    await tester.tap(find.text('Sign out'));
    await settle(tester);

    expect(auth.signOutCalls, 1);
  });
}
