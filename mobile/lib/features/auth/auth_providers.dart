import 'dart:async';

import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:solvix/core/api/api_client.dart';
import 'package:solvix/core/api/session_guarded_api_client.dart';
import 'package:solvix/features/auth/auth_repository.dart';

/// Overridden in main() with the Supabase implementation.
final authRepositoryProvider = Provider<AuthRepository>(
  (ref) => throw UnimplementedError('authRepositoryProvider not overridden'),
);

/// The raw HTTP client. Overridden in main() and in tests.
final baseApiClientProvider = Provider<ApiClient>(
  (ref) => throw UnimplementedError('baseApiClientProvider not overridden'),
);

const String sessionEndedNotice = 'Your session ended. Sign in again.';

sealed class SessionState {
  const SessionState();
}

class SignedOut extends SessionState {
  const SignedOut({this.notice});

  /// A message to show on the sign-in screen, such as an ended session.
  final String? notice;
}

class SignedIn extends SessionState {
  const SignedIn(this.userId);

  final String userId;
}

class SessionNotifier extends Notifier<SessionState> {
  @override
  SessionState build() {
    final userId = ref.read(authRepositoryProvider).currentUserId;
    return userId == null ? const SignedOut() : SignedIn(userId);
  }

  /// Returns null on success, or a fixed message to show the user.
  Future<String?> signIn({
    required String email,
    required String password,
  }) async {
    try {
      await ref
          .read(authRepositoryProvider)
          .signIn(email: email, password: password);
    } on InvalidCredentialsException {
      return InvalidCredentialsException.message;
    } on SignInFailedException {
      return SignInFailedException.message;
    }
    final userId = ref.read(authRepositoryProvider).currentUserId;
    if (userId == null) return SignInFailedException.message;
    state = SignedIn(userId);
    return null;
  }

  Future<void> signOut() async {
    await ref.read(authRepositoryProvider).signOut();
    state = const SignedOut();
  }

  /// The session is gone and could not be refreshed.
  Future<void> expire() async {
    await ref.read(authRepositoryProvider).signOut();
    state = const SignedOut(notice: sessionEndedNotice);
  }
}

final sessionProvider = NotifierProvider<SessionNotifier, SessionState>(
  SessionNotifier.new,
);

/// The client every feature uses. A 401 refreshes once, then signs out.
final apiClientProvider = Provider<ApiClient>((ref) {
  return SessionGuardedApiClient(
    inner: ref.watch(baseApiClientProvider),
    refresh: () => ref.read(authRepositoryProvider).refresh(),
    onSessionLost: () => ref.read(sessionProvider.notifier).expire(),
  );
});

/// Checks the token against the API right after sign-in.
final meProvider = FutureProvider<Json>(
  (ref) => ref.watch(apiClientProvider).getObject('/me'),
  retry: (retryCount, error) => null,
);
