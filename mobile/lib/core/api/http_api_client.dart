import 'dart:async';
import 'dart:convert';

import 'package:http/http.dart' as http;
import 'package:solvix/core/api/api_client.dart';
import 'package:solvix/core/config.dart';

const String _apiPrefix = '/api/v1';

/// [ApiClient] over `package:http`.
///
/// [onSlow] fires once if a call takes longer than [slowAfter], which drives
/// the "Waking the server" message on a cold start. A call waits up to
/// [timeout] before it fails with [NetworkException].
class HttpApiClient implements ApiClient {
  HttpApiClient({
    required this.config,
    required this.accessToken,
    http.Client? client,
    this.timeout = const Duration(seconds: 75),
    this.slowAfter = const Duration(seconds: 4),
    this.onSlow,
  }) : _client = client ?? http.Client();

  final AppConfig config;
  final Future<String?> Function() accessToken;
  final http.Client _client;
  final Duration timeout;
  final Duration slowAfter;
  final void Function()? onSlow;

  @override
  Future<Object?> get(
    String path, {
    Map<String, String> query = const <String, String>{},
  }) {
    return _send('GET', path, query: query);
  }

  @override
  Future<Object?> post(String path, {Json? body}) {
    return _send('POST', path, body: body);
  }

  @override
  Future<Object?> patch(String path, {required Json body}) {
    return _send('PATCH', path, body: body);
  }

  Future<Object?> _send(
    String method,
    String path, {
    Map<String, String> query = const <String, String>{},
    Json? body,
  }) async {
    final uri = Uri.parse('${config.apiBaseUrl}$_apiPrefix$path')
        .replace(queryParameters: query.isEmpty ? null : query);
    final token = await accessToken();
    final request = http.Request(method, uri)
      ..headers['accept'] = 'application/json';
    if (token != null) {
      request.headers['authorization'] = 'Bearer $token';
    }
    if (body != null) {
      request.headers['content-type'] = 'application/json';
      request.body = jsonEncode(body);
    }

    final slowTimer = onSlow == null ? null : Timer(slowAfter, onSlow!);
    final http.Response response;
    try {
      final streamed = await _client.send(request).timeout(timeout);
      response = await http.Response.fromStream(streamed).timeout(timeout);
    } on TimeoutException {
      throw const NetworkException();
    } on http.ClientException {
      throw const NetworkException();
    } finally {
      slowTimer?.cancel();
    }
    return _unwrap(response);
  }
}

Object? _unwrap(http.Response response) {
  final status = response.statusCode;
  if (status >= 200 && status < 300) {
    if (status == 204 || response.bodyBytes.isEmpty) return null;
    final decoded = _tryDecode(response);
    if (decoded is Map<String, Object?> && decoded.containsKey('data')) {
      return decoded['data'];
    }
    throw ApiException(
      status: status,
      code: 'bad_response',
      message: 'The server sent an answer the app could not read.',
      requestId: _requestIdFrom(response),
    );
  }
  throw _errorFrom(response);
}

ApiException _errorFrom(http.Response response) {
  final retryAfter = _retryAfter(response);
  final decoded = _tryDecode(response);
  if (decoded is Map<String, Object?>) {
    final error = decoded['error'];
    if (error is Map<String, Object?>) {
      final code = error['code'];
      final message = error['message'];
      if (code is String && message is String) {
        final details = error['details'];
        final requestId = error['request_id'];
        return ApiException(
          status: response.statusCode,
          code: code,
          message: message,
          requestId: requestId is String ? requestId : null,
          retryAfter: retryAfter,
          details: details is Map<String, Object?> ? details : null,
        );
      }
    }
  }
  final unavailable = response.statusCode >= 500;
  return ApiException(
    status: response.statusCode,
    code: unavailable ? 'unavailable' : 'bad_response',
    message: unavailable
        ? 'The server is not available right now. Try again in a moment.'
        : 'Something went wrong. Try again.',
    retryAfter: retryAfter,
  );
}

Object? _tryDecode(http.Response response) {
  try {
    return jsonDecode(utf8.decode(response.bodyBytes, allowMalformed: true));
  } on FormatException {
    return null;
  }
}

String? _requestIdFrom(http.Response response) {
  final decoded = _tryDecode(response);
  if (decoded is Map<String, Object?>) {
    final meta = decoded['meta'];
    if (meta is Map<String, Object?>) {
      final id = meta['request_id'];
      if (id is String) return id;
    }
  }
  return null;
}

Duration? _retryAfter(http.Response response) {
  final raw = response.headers['retry-after'];
  if (raw == null) return null;
  final seconds = int.tryParse(raw.trim());
  if (seconds == null || seconds < 0) return null;
  return Duration(seconds: seconds);
}
