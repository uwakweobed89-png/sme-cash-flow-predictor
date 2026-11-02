import 'dart:convert';

import 'package:flutter_test/flutter_test.dart';
import 'package:http/http.dart' as http;
import 'package:http/testing.dart';
import 'package:solvix/core/api/api_client.dart';
import 'package:solvix/core/api/http_api_client.dart';
import 'package:solvix/core/config.dart';

const _secretToken = 'SECRET.TOKEN.VALUE';

final _config = AppConfig.fromValues(
  apiBaseUrl: 'https://api.example.test',
  supabaseUrl: 'https://project.example.test',
  supabaseAnonKey: 'anon',
);

HttpApiClient _client(
  MockClientHandler handler, {
  Future<String?> Function()? token,
  Duration timeout = const Duration(seconds: 5),
  Duration slowAfter = const Duration(seconds: 4),
  void Function()? onSlow,
}) {
  return HttpApiClient(
    config: _config,
    accessToken: token ?? () async => _secretToken,
    client: MockClient(handler),
    timeout: timeout,
    slowAfter: slowAfter,
    onSlow: onSlow,
  );
}

http.Response _json(int status, Object body, {Map<String, String>? headers}) {
  return http.Response(
    jsonEncode(body),
    status,
    headers: <String, String>{'content-type': 'application/json', ...?headers},
  );
}

Future<ApiException> _expectApiError(Future<Object?> call) async {
  try {
    await call;
  } on ApiException catch (error) {
    return error;
  }
  fail('expected an ApiException');
}

void main() {
  group('success', () {
    test('unwraps data and sends the bearer token under /api/v1', () async {
      late http.Request seen;
      final client = _client((request) async {
        seen = request;
        return _json(200, <String, Object?>{
          'data': <String, Object?>{'user_id': 'abc'},
          'meta': <String, Object?>{'request_id': 'r1'},
        });
      });

      final data = await client.getObject('/me');

      expect(data, <String, Object?>{'user_id': 'abc'});
      expect(seen.method, 'GET');
      expect(seen.url.toString(), 'https://api.example.test/api/v1/me');
      expect(seen.headers['authorization'], 'Bearer $_secretToken');
    });

    test('returns a list when data is an array', () async {
      final client = _client(
        (_) async => _json(200, <String, Object?>{
          'data': <Object?>[
            <String, Object?>{'id': '1'},
            <String, Object?>{'id': '2'},
          ],
          'meta': <String, Object?>{'request_id': 'r1'},
        }),
      );

      final list = await client.getList('/businesses');

      expect(list, hasLength(2));
      expect(list.first['id'], '1');
    });

    test('sends query parameters', () async {
      late Uri seen;
      final client = _client((request) async {
        seen = request.url;
        return _json(200, <String, Object?>{'data': <String, Object?>{}});
      });

      await client.get('/transactions', query: <String, String>{'limit': '50'});

      expect(seen.queryParameters, <String, String>{'limit': '50'});
    });

    test('post sends a JSON body with a content type', () async {
      late http.Request seen;
      final client = _client((request) async {
        seen = request;
        return _json(201, <String, Object?>{'data': <String, Object?>{}});
      });

      await client.post('/businesses', body: <String, Object?>{'name': 'Shop'});

      expect(seen.method, 'POST');
      expect(seen.headers['content-type'], startsWith('application/json'));
      expect(jsonDecode(seen.body), <String, Object?>{'name': 'Shop'});
    });

    test('a 204 with no body returns null', () async {
      final client = _client((_) async => http.Response('', 204));
      expect(await client.post('/something'), isNull);
    });

    test('no header is sent when there is no token', () async {
      late http.Request seen;
      final client = _client((request) async {
        seen = request;
        return _json(200, <String, Object?>{'data': <String, Object?>{}});
      }, token: () async => null);
      await client.get('/me');
      expect(seen.headers.containsKey('authorization'), isFalse);
    });

    test('getObject rejects an array and getList rejects an object', () async {
      final client = _client(
        (request) async => request.url.path.endsWith('/a')
            ? _json(200, <String, Object?>{'data': <Object?>[]})
            : _json(200, <String, Object?>{'data': <String, Object?>{}}),
      );

      final first = await _expectApiError(client.getObject('/a'));
      final second = await _expectApiError(client.getList('/b'));

      expect(first.code, 'bad_response');
      expect(second.code, 'bad_response');
    });
  });

  group('errors', () {
    test(
      'the error envelope becomes an ApiException with its fields',
      () async {
        final client = _client(
          (_) async => _json(409, <String, Object?>{
            'error': <String, Object?>{
              'code': 'severity_changed',
              'message': 'The alert changed.',
              'details': <String, Object?>{'severity': 'critical'},
              'request_id': 'req-9',
            },
          }),
        );

        final error = await _expectApiError(client.post('/alerts/1/ack'));

        expect(error.status, 409);
        expect(error.code, 'severity_changed');
        expect(error.message, 'The alert changed.');
        expect(error.requestId, 'req-9');
        expect(error.details, <String, Object?>{'severity': 'critical'});
        expect(error.isUnauthorized, isFalse);
      },
    );

    test('status helpers match 401, 403, 404 and 429', () async {
      Future<ApiException> errorFor(int status) {
        final client = _client(
          (_) async => _json(status, <String, Object?>{
            'error': <String, Object?>{
              'code': 'x',
              'message': 'm',
              'request_id': 'r',
            },
          }),
        );
        return _expectApiError(client.get('/x'));
      }

      expect((await errorFor(401)).isUnauthorized, isTrue);
      expect((await errorFor(403)).isForbidden, isTrue);
      expect((await errorFor(404)).isNotFound, isTrue);
      expect((await errorFor(429)).isRateLimited, isTrue);
    });

    test('Retry-After in seconds becomes retryAfter', () async {
      final client = _client(
        (_) async => _json(
          429,
          <String, Object?>{
            'error': <String, Object?>{
              'code': 'rate_limited',
              'message': 'Slow down.',
              'request_id': 'r',
            },
          },
          headers: <String, String>{'retry-after': '7'},
        ),
      );

      final error = await _expectApiError(client.get('/x'));

      expect(error.retryAfter, const Duration(seconds: 7));
    });

    test('a bad Retry-After is ignored', () async {
      final client = _client(
        (_) async => _json(
          429,
          <String, Object?>{
            'error': <String, Object?>{
              'code': 'rate_limited',
              'message': 'Slow down.',
              'request_id': 'r',
            },
          },
          headers: <String, String>{
            'retry-after': 'Wed, 21 Oct 2026 07:28:00 GMT',
          },
        ),
      );

      expect((await _expectApiError(client.get('/x'))).retryAfter, isNull);
    });

    test(
      'a non-JSON 502 becomes unavailable and never echoes the body',
      () async {
        final client = _client(
          (_) async => http.Response(
            '<html>Bad gateway token=$_secretToken</html>',
            502,
          ),
        );

        final error = await _expectApiError(client.get('/x'));

        expect(error.status, 502);
        expect(error.code, 'unavailable');
        expect(error.message, isNot(contains('Bad gateway')));
        expect(error.message, isNot(contains(_secretToken)));
        expect(error.toString(), isNot(contains(_secretToken)));
      },
    );

    test('a JSON 200 without data is a bad_response', () async {
      final client = _client(
        (_) async => _json(200, <String, Object?>{'unexpected': true}),
      );

      expect((await _expectApiError(client.get('/x'))).code, 'bad_response');
    });

    test('no exception text contains the token', () async {
      final client = _client(
        (_) async => _json(401, <String, Object?>{
          'error': <String, Object?>{
            'code': 'unauthorized',
            'message': 'Sign in to continue.',
            'request_id': 'r',
          },
        }),
      );

      final error = await _expectApiError(client.get('/x'));

      expect(error.toString(), isNot(contains(_secretToken)));
      expect(error.message, isNot(contains(_secretToken)));
    });
  });

  group('network', () {
    test('a timeout becomes NetworkException', () async {
      final client = _client((_) async {
        await Future<void>.delayed(const Duration(milliseconds: 200));
        return _json(200, <String, Object?>{'data': <String, Object?>{}});
      }, timeout: const Duration(milliseconds: 20));

      await expectLater(client.get('/x'), throwsA(isA<NetworkException>()));
    });

    test('a connection failure becomes NetworkException with no URL', () async {
      final client = _client(
        (_) async => throw http.ClientException(
          'connection refused',
          Uri.parse('https://api.example.test/api/v1/x?token=$_secretToken'),
        ),
      );

      try {
        await client.get('/x');
        fail('expected NetworkException');
      } on NetworkException catch (error) {
        expect(error.toString(), isNot(contains(_secretToken)));
        expect(error.toString(), isNot(contains('api.example.test')));
      }
    });

    test('onSlow fires once when a call takes longer than slowAfter', () async {
      var slowCalls = 0;
      final client = _client(
        (_) async {
          await Future<void>.delayed(const Duration(milliseconds: 120));
          return _json(200, <String, Object?>{'data': <String, Object?>{}});
        },
        slowAfter: const Duration(milliseconds: 20),
        onSlow: () => slowCalls++,
      );

      await client.get('/x');
      await Future<void>.delayed(const Duration(milliseconds: 60));

      expect(slowCalls, 1);
    });

    test('onSlow does not fire for a fast call', () async {
      var slowCalls = 0;
      final client = _client(
        (_) async => _json(200, <String, Object?>{'data': <String, Object?>{}}),
        slowAfter: const Duration(milliseconds: 50),
        onSlow: () => slowCalls++,
      );

      await client.get('/x');
      await Future<void>.delayed(const Duration(milliseconds: 100));

      expect(slowCalls, 0);
    });
  });
}
