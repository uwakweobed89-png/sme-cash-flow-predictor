/// A JSON object.
typedef Json = Map<String, Object?>;

/// Talks to the Solvix API. Each call returns the `data` value of the
/// response envelope: an object, an array, or null (for 204).
///
/// Paths are relative to `/api/v1`, for example `/me`.
abstract interface class ApiClient {
  Future<Object?> get(String path, {Map<String, String> query});

  Future<Object?> post(String path, {Json? body});

  Future<Object?> patch(String path, {required Json body});
}

/// An error answer from the API, or an answer the app could not read.
///
/// [message] is server text meant for people, or a fixed app message. It
/// never contains a token or a raw response body.
class ApiException implements Exception {
  const ApiException({
    required this.status,
    required this.code,
    required this.message,
    this.requestId,
    this.retryAfter,
    this.details,
  });

  final int status;
  final String code;
  final String message;
  final String? requestId;
  final Duration? retryAfter;
  final Json? details;

  bool get isUnauthorized => status == 401;
  bool get isForbidden => status == 403;
  bool get isNotFound => status == 404;
  bool get isRateLimited => status == 429;

  @override
  String toString() => 'ApiException($status $code)';
}

/// No connection, a dropped connection, or a timeout.
class NetworkException implements Exception {
  const NetworkException();

  static const String message =
      'Could not reach the server. Check your connection and try again.';

  @override
  String toString() => 'NetworkException';
}

/// Typed readers over [ApiClient.get] that check the shape of `data`.
extension ApiClientReaders on ApiClient {
  Future<Json> getObject(
    String path, {
    Map<String, String> query = const <String, String>{},
  }) async {
    final data = await get(path, query: query);
    if (data is Map<String, Object?>) return data;
    throw _unexpectedShape();
  }

  Future<List<Json>> getList(
    String path, {
    Map<String, String> query = const <String, String>{},
  }) async {
    final data = await get(path, query: query);
    if (data is List<Object?> && data.every((item) => item is Json)) {
      return data.cast<Json>();
    }
    throw _unexpectedShape();
  }
}

ApiException _unexpectedShape() => const ApiException(
  status: 200,
  code: 'bad_response',
  message: 'The server sent an answer the app could not read.',
);
