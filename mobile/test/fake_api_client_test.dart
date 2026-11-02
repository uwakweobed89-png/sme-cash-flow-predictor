import 'package:flutter_test/flutter_test.dart';
import 'package:solvix/core/api/api_client.dart';

import 'fake_api_client.dart';

void main() {
  test('records calls and returns the handler answer', () async {
    final fake = FakeApiClient(
      (call) async => <String, Object?>{'echo': call.path},
    );

    final data = await fake.getObject('/me', query: <String, String>{'a': 'b'});
    await fake.post('/x', body: <String, Object?>{'k': 1});

    expect(data, <String, Object?>{'echo': '/me'});
    expect(fake.calls.map((c) => '${c.method} ${c.path}'), <String>[
      'GET /me',
      'POST /x',
    ]);
    expect(fake.calls.first.query, <String, String>{'a': 'b'});
    expect(fake.calls.last.body, <String, Object?>{'k': 1});
  });

  test('a handler can throw an ApiException', () async {
    final fake = FakeApiClient(
      (_) async => throw const ApiException(
        status: 403,
        code: 'forbidden',
        message: 'No.',
      ),
    );

    await expectLater(
      fake.get('/x'),
      throwsA(
        isA<ApiException>().having((e) => e.isForbidden, 'forbidden', true),
      ),
    );
  });
}
