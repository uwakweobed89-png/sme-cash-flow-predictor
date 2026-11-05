import 'package:solvix/core/api/api_client.dart';

/// Wraps an [ApiClient] so a 401 gets one session refresh and one retry.
/// If the refresh fails or the retry is still 401, [onSessionLost] runs and
/// the original error is rethrown.
class SessionGuardedApiClient implements ApiClient {
  SessionGuardedApiClient({
    required this.inner,
    required this.refresh,
    required this.onSessionLost,
  });

  final ApiClient inner;
  final Future<bool> Function() refresh;
  final Future<void> Function() onSessionLost;

  @override
  Future<Object?> get(
    String path, {
    Map<String, String> query = const <String, String>{},
  }) {
    return _guard(() => inner.get(path, query: query));
  }

  @override
  Future<Object?> post(String path, {Json? body}) {
    return _guard(() => inner.post(path, body: body));
  }

  @override
  Future<Object?> patch(String path, {required Json body}) {
    return _guard(() => inner.patch(path, body: body));
  }

  Future<Object?> _guard(Future<Object?> Function() call) async {
    try {
      return await call();
    } on ApiException catch (error) {
      if (!error.isUnauthorized) rethrow;
      if (await refresh()) {
        try {
          return await call();
        } on ApiException catch (retryError) {
          if (!retryError.isUnauthorized) rethrow;
          await onSessionLost();
          rethrow;
        }
      }
      await onSessionLost();
      rethrow;
    }
  }
}
