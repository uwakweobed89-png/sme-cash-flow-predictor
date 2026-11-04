import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:solvix/core/api/api_client.dart';
import 'package:solvix/core/theme/theme.dart';
import 'package:solvix/core/theme/tokens.dart';
import 'package:solvix/features/auth/auth_providers.dart';
import 'package:solvix/features/business/business.dart';
import 'package:solvix/features/team/team_screen.dart';

import '../../fake_api_client.dart';
import '../../fake_auth_repository.dart';

const Business shop = Business(
  id: 'b1',
  name: 'Corner shop',
  currency: 'NGN',
  operatingReserveKobo: 0,
  isDemo: false,
);

Json member(String userId, String role) => <String, Object?>{
  'user_id': userId,
  'role': role,
  'created_at': '2026-11-01T10:00:00Z',
};

Future<void> pump(WidgetTester tester, FakeApiClient api) async {
  await tester.pumpWidget(
    ProviderScope(
      overrides: [
        authRepositoryProvider.overrideWithValue(
          FakeAuthRepository(userId: 'u-self-0001'),
        ),
        baseApiClientProvider.overrideWithValue(api),
      ],
      child: MaterialApp(
        theme: buildTheme(AppTokens.light),
        home: const Scaffold(body: TeamScreen(business: shop)),
      ),
    ),
  );
  await tester.pump();
  await tester.pump();
}

void main() {
  testWidgets('lists members with a role chip and marks the signed in user', (
    tester,
  ) async {
    final api = FakeApiClient(
      (call) async => [
        member('u-self-0001', 'owner'),
        member('u-other-0002', 'viewer'),
      ],
    );
    await pump(tester, api);

    expect(api.calls.single.path, '/businesses/b1/members');
    expect(find.text('Owner'), findsOneWidget);
    expect(find.text('Viewer'), findsOneWidget);
    expect(find.text('You'), findsOneWidget);
    expect(find.text('Member ending 0002'), findsOneWidget);
    expect(find.text('u-other-0002'), findsNothing);
  });

  testWidgets('says the app cannot change roles or invite yet', (tester) async {
    await pump(tester, FakeApiClient((call) async => [member('u1', 'owner')]));

    expect(
      find.text('Inviting people and changing roles is not in the app yet.'),
      findsOneWidget,
    );
  });

  testWidgets('a failed load shows Retry that loads again', (tester) async {
    var fail = true;
    final api = FakeApiClient((call) async {
      if (fail) throw const NetworkException();
      return [member('u1', 'admin')];
    });
    await pump(tester, api);
    expect(find.text('Retry'), findsOneWidget);

    fail = false;
    await tester.tap(find.text('Retry'));
    await tester.pump();
    await tester.pump();

    expect(find.text('Admin'), findsOneWidget);
  });

  testWidgets('an unknown role is shown as a plain word, not hidden', (
    tester,
  ) async {
    await pump(
      tester,
      FakeApiClient((call) async => [member('u1', 'auditor')]),
    );

    expect(find.text('auditor'), findsOneWidget);
  });
}
