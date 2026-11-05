import 'package:solvix/features/auth/auth_repository.dart';
import 'package:supabase_flutter/supabase_flutter.dart';

/// [AuthRepository] over Supabase Auth. Error detail from Supabase is
/// dropped on purpose; the app shows fixed messages only.
class SupabaseAuthRepository implements AuthRepository {
  SupabaseAuthRepository(this._auth);

  final GoTrueClient _auth;

  @override
  String? get currentUserId => _auth.currentUser?.id;

  @override
  String? get currentUserEmail => _auth.currentUser?.email;

  @override
  Stream<String?> get userIdChanges =>
      _auth.onAuthStateChange.map((state) => state.session?.user.id);

  @override
  Future<String?> accessToken() async => _auth.currentSession?.accessToken;

  @override
  Future<void> signIn({required String email, required String password}) async {
    try {
      await _auth.signInWithPassword(email: email, password: password);
    } on AuthApiException catch (error) {
      if (error.statusCode == '400' || error.statusCode == '401') {
        throw const InvalidCredentialsException();
      }
      throw const SignInFailedException();
    } on Exception {
      throw const SignInFailedException();
    }
  }

  @override
  Future<bool> refresh() async {
    try {
      final response = await _auth.refreshSession();
      return response.session != null;
    } on Exception {
      return false;
    }
  }

  @override
  Future<void> signOut() => _auth.signOut();
}
