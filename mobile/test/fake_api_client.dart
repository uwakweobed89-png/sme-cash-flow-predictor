import 'package:solvix/core/api/api_client.dart';

/// One call made through a [FakeApiClient].
class RecordedCall {
  const RecordedCall(this.method, this.path, this.query, this.body);

  final String method;
  final String path;
  final Map<String, String> query;
  final Json? body;
}

/// An [ApiClient] for widget and unit tests. Answers come from [handler],
/// which may return a value for `data`, or throw an [ApiException] or
/// [NetworkException].
class FakeApiClient implements ApiClient {
  FakeApiClient(this.handler);

  final Future<Object?> Function(RecordedCall call) handler;
  final List<RecordedCall> calls = <RecordedCall>[];

  Future<Object?> _record(RecordedCall call) {
    calls.add(call);
    return handler(call);
  }

  @override
  Future<Object?> get(
    String path, {
    Map<String, String> query = const <String, String>{},
  }) {
    return _record(RecordedCall('GET', path, query, null));
  }

  @override
  Future<Object?> post(String path, {Json? body}) {
    return _record(RecordedCall('POST', path, const <String, String>{}, body));
  }

  @override
  Future<Object?> patch(String path, {required Json body}) {
    return _record(RecordedCall('PATCH', path, const <String, String>{}, body));
  }
}
