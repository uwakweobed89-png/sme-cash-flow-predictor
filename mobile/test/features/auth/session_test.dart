import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:solvix/core/api/api_client.dart';
import 'package:solvix/features/auth/auth_providers.dart';
import 'package:solvix/features/auth/auth_repository.dart';

import '../../fake_api_client.dart';
import '../../fake_auth_repository.dart';

ProviderContainer containerWith(FakeAuthRepository auth, FakeApiClient api) {
  final container = ProviderContainer(
    overrides: [
      authRepositoryProvider.overrideWithValue(auth),
      baseApiClientProvider.overrideWithValue(api),
    ],
  );
  addTearDown(container.dispose);
  return container;
}

const ApiException unauthorized = ApiException(
  status: 401,
  code: 'unauthorized',
  message: 'Sign in required.',
);

void main() {
  test('starts signed out with no stored user', () {
    final container = containerWith(
      FakeAuthRepository(),
      FakeApiClient((_) async => null),
    );
    expect(container.read(sessionProvider), isA<SignedOut>());
  });

  test('starts signed in when a user is stored', () {
    final container = containerWith(
      FakeAuthRepository(userId: 'u1'),
      FakeApiClient((_) async => null),
    );
    expect(container.read(sessionProvider), isA<SignedIn>());
  });

  test('wrong password gives the fixed message and stays signed out', () async {
    final auth = FakeAuthRepository()
      ..signInError = const InvalidCredentialsException();
    final container = containerWith(auth, FakeApiClient((_) async => null));
    final error = await container
        .read(sessionProvider.notifier)
        .signIn(email: 'a@b.co', password: 'bad');
    expect(error, 'Email or password is wrong. Try again.');
    expect(container.read(sessionProvider), isA<SignedOut>());
  });

  test('other failures give a fixed message with no detail', () async {
    final auth = FakeAuthRepository()
      ..signInError = const SignInFailedException();
    final container = containerWith(auth, FakeApiClient((_) async => null));
    final error = await container
        .read(sessionProvider.notifier)
        .signIn(email: 'a@b.co', password: 'x');
    expect(error, SignInFailedException.message);
  });

  test('good sign-in moves to signed in', () async {
    final auth = FakeAuthRepository();
    final container = containerWith(auth, FakeApiClient((_) async => null));
    final error = await container
        .read(sessionProvider.notifier)
        .signIn(email: 'a@b.co', password: 'ok');
    expect(error, isNull);
    expect(container.read(sessionProvider), isA<SignedIn>());
  });

  test(
    'a 401 with a failed refresh signs out with a session-ended notice',
    () async {
      final auth = FakeAuthRepository(userId: 'u1')..refreshResult = false;
      final api = FakeApiClient((_) async => throw unauthorized);
      final container = containerWith(auth, api);
      await expectLater(
        container.read(apiClientProvider).get('/me'),
        throwsA(isA<ApiException>()),
      );
      final state = container.read(sessionProvider);
      expect(state, isA<SignedOut>());
      expect((state as SignedOut).notice, 'Your session ended. Sign in again.');
      expect(auth.signOutCalls, 1);
    },
  );

  test('a 401 then a good refresh retries once and succeeds', () async {
    final auth = FakeAuthRepository(userId: 'u1')..refreshResult = true;
    var attempts = 0;
    final api = FakeApiClient((_) async {
      attempts++;
      if (attempts == 1) throw unauthorized;
      return <String, Object?>{'user_id': 'u1'};
    });
    final container = containerWith(auth, api);
    final data = await container.read(apiClientProvider).get('/me');
    expect(data, isNotNull);
    expect(attempts, 2);
    expect(container.read(sessionProvider), isA<SignedIn>());
  });

  test('a 401 that survives a refresh signs out', () async {
    final auth = FakeAuthRepository(userId: 'u1')..refreshResult = true;
    final api = FakeApiClient((_) async => throw unauthorized);
    final container = containerWith(auth, api);
    await expectLater(
      container.read(apiClientProvider).get('/me'),
      throwsA(isA<ApiException>()),
    );
    expect(api.calls.length, 2);
    expect(container.read(sessionProvider), isA<SignedOut>());
  });

  test('non-401 errors pass through without touching the session', () async {
    final auth = FakeAuthRepository(userId: 'u1');
    final api = FakeApiClient(
      (_) async =>
          throw const ApiException(status: 500, code: 'internal', message: 'x'),
    );
    final container = containerWith(auth, api);
    await expectLater(
      container.read(apiClientProvider).get('/me'),
      throwsA(isA<ApiException>()),
    );
    expect(auth.refreshCalls, 0);
    expect(container.read(sessionProvider), isA<SignedIn>());
  });
}
