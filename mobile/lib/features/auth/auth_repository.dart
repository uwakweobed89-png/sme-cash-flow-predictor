/// Sign-in failed because the email or password was not accepted.
class InvalidCredentialsException implements Exception {
  const InvalidCredentialsException();

  static const String message = 'Email or password is wrong. Try again.';
}

/// Sign-in failed for any other reason (network, server). Carries no detail.
class SignInFailedException implements Exception {
  const SignInFailedException();

  static const String message =
      'Could not sign in. Check your connection and try again.';
}

/// The identity provider, behind an interface so screens and tests never
/// touch Supabase directly.
abstract interface class AuthRepository {
  /// The signed-in user's id, or null when signed out.
  String? get currentUserId;

  /// The signed-in user's email, or null when signed out or not known.
  String? get currentUserEmail;

  /// Emits the user id on sign-in and null on sign-out.
  Stream<String?> get userIdChanges;

  Future<String?> accessToken();

  /// Throws [InvalidCredentialsException] or [SignInFailedException].
  Future<void> signIn({required String email, required String password});

  /// Tries to get a fresh access token. Returns false when the session
  /// cannot be refreshed.
  Future<bool> refresh();

  Future<void> signOut();
}
