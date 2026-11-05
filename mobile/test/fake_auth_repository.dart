import 'dart:async';

import 'package:solvix/features/auth/auth_repository.dart';

/// An [AuthRepository] for tests. Set [signInError] to make sign-in fail,
/// [refreshResult] to control refresh, and [signInGate] to hold sign-in open.
class FakeAuthRepository implements AuthRepository {
  FakeAuthRepository({this.userId, this.email});

  String? userId;
  String? email;
  Object? signInError;
  bool refreshResult = false;
  Completer<void>? signInGate;
  int refreshCalls = 0;
  int signOutCalls = 0;
  final StreamController<String?> _changes =
      StreamController<String?>.broadcast();

  @override
  String? get currentUserId => userId;

  @override
  String? get currentUserEmail => email;

  @override
  Stream<String?> get userIdChanges => _changes.stream;

  @override
  Future<String?> accessToken() async => userId == null ? null : 'test-token';

  @override
  Future<void> signIn({required String email, required String password}) async {
    final gate = signInGate;
    if (gate != null) await gate.future;
    final error = signInError;
    if (error != null) throw error;
    userId = 'user-1';
    _changes.add(userId);
  }

  @override
  Future<bool> refresh() async {
    refreshCalls++;
    return refreshResult;
  }

  @override
  Future<void> signOut() async {
    signOutCalls++;
    userId = null;
    _changes.add(null);
  }
}
