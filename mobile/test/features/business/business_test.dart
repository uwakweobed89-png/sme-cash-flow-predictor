import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:solvix/core/api/api_client.dart';
import 'package:solvix/features/auth/auth_providers.dart';
import 'package:solvix/features/business/business.dart';
import 'package:solvix/features/business/business_providers.dart';

import '../../fake_api_client.dart';
import '../../fake_auth_repository.dart';

Json businessJson(String id, String name, {bool? demo}) => <String, Object?>{
  'id': id,
  'name': name,
  'currency': 'NGN',
  'created_at': '2026-11-01T10:00:00Z',
  'operating_reserve_kobo': 500000,
  'is_demo': ?demo,
};

ProviderContainer containerFor(FakeApiClient api) {
  final container = ProviderContainer(
    overrides: [
      authRepositoryProvider.overrideWithValue(
        FakeAuthRepository(userId: 'u1'),
      ),
      baseApiClientProvider.overrideWithValue(api),
    ],
  );
  addTearDown(container.dispose);
  return container;
}

void main() {
  group('Business.fromJson', () {
    test('reads the fields the API sends', () {
      final business = Business.fromJson(businessJson('b1', 'Corner Shop'));
      expect(business.id, 'b1');
      expect(business.name, 'Corner Shop');
      expect(business.currency, 'NGN');
      expect(business.operatingReserveKobo, 500000);
    });

    test('is_demo is absent in the list and defaults to false', () {
      expect(Business.fromJson(businessJson('b1', 'A')).isDemo, isFalse);
    });

    test('is_demo true is kept (the demo route sends it)', () {
      expect(
        Business.fromJson(businessJson('b1', 'Demo', demo: true)).isDemo,
        isTrue,
      );
    });

    for (final bad in <String, Json>{
      'a missing id': <String, Object?>{
        'name': 'A',
        'currency': 'NGN',
        'operating_reserve_kobo': 0,
      },
      'a number for the name': <String, Object?>{
        'id': 'b',
        'name': 5,
        'currency': 'NGN',
        'operating_reserve_kobo': 0,
      },
      'a text reserve': <String, Object?>{
        'id': 'b',
        'name': 'A',
        'currency': 'NGN',
        'operating_reserve_kobo': '0',
      },
      'a missing currency': <String, Object?>{
        'id': 'b',
        'name': 'A',
        'operating_reserve_kobo': 0,
      },
    }.entries) {
      test('${bad.key} is refused with the fixed message', () {
        expect(
          () => Business.fromJson(bad.value),
          throwsA(
            isA<ApiException>()
                .having((error) => error.code, 'code', 'bad_response')
                .having(
                  (error) => error.message,
                  'message',
                  'The server sent an answer the app could not read.',
                ),
          ),
        );
      });
    }
  });

  group('businessesProvider and selection', () {
    test('lists the businesses from GET /businesses', () async {
      final api = FakeApiClient(
        (call) async => <Object?>[
          businessJson('b1', 'First'),
          businessJson('b2', 'Second'),
        ],
      );
      final container = containerFor(api);
      final list = await container.read(businessesProvider.future);
      expect(list.map((business) => business.name), ['First', 'Second']);
      expect(api.calls.single.path, '/businesses');
      expect(api.calls.single.method, 'GET');
    });

    test('the first business is selected by default', () async {
      final container = containerFor(
        FakeApiClient(
          (_) async => <Object?>[
            businessJson('b1', 'First'),
            businessJson('b2', 'Second'),
          ],
        ),
      );
      await container.read(businessesProvider.future);
      expect(container.read(selectedBusinessProvider)?.id, 'b1');
    });

    test('choosing another business switches to it', () async {
      final container = containerFor(
        FakeApiClient(
          (_) async => <Object?>[
            businessJson('b1', 'First'),
            businessJson('b2', 'Second'),
          ],
        ),
      );
      await container.read(businessesProvider.future);
      container.read(selectedBusinessIdProvider.notifier).select('b2');
      expect(container.read(selectedBusinessProvider)?.id, 'b2');
    });

    test(
      'a choice that is no longer in the list falls back to the first',
      () async {
        final container = containerFor(
          FakeApiClient((_) async => <Object?>[businessJson('b1', 'First')]),
        );
        await container.read(businessesProvider.future);
        container.read(selectedBusinessIdProvider.notifier).select('gone');
        expect(container.read(selectedBusinessProvider)?.id, 'b1');
      },
    );

    test('no businesses means nothing is selected', () async {
      final container = containerFor(FakeApiClient((_) async => <Object?>[]));
      await container.read(businessesProvider.future);
      expect(container.read(selectedBusinessProvider), isNull);
    });

    test('the choice is held in memory only', () {
      final container = containerFor(FakeApiClient((_) async => <Object?>[]));
      container.read(selectedBusinessIdProvider.notifier).select('b2');
      final fresh = containerFor(FakeApiClient((_) async => <Object?>[]));
      expect(fresh.read(selectedBusinessIdProvider), isNull);
    });
  });

  group('createDemoBusiness', () {
    test(
      'posts an empty body to /demo/business and returns the business',
      () async {
        final api = FakeApiClient(
          (call) async => businessJson('d1', 'Demo shop', demo: true),
        );
        final container = containerFor(api);
        final created = await container
            .read(businessRepositoryProvider)
            .createDemoBusiness();
        expect(created.id, 'd1');
        expect(created.isDemo, isTrue);
        final call = api.calls.single;
        expect(call.method, 'POST');
        expect(call.path, '/demo/business');
        expect(call.body, anyOf(isNull, isEmpty));
      },
    );

    test('a 422 or 429 from the API reaches the caller unchanged', () async {
      final api = FakeApiClient(
        (call) async => throw const ApiException(
          status: 429,
          code: 'rate_limited',
          message: 'Slow down.',
          retryAfter: Duration(seconds: 20),
        ),
      );
      final container = containerFor(api);
      await expectLater(
        container.read(businessRepositoryProvider).createDemoBusiness(),
        throwsA(
          isA<ApiException>().having(
            (error) => error.retryAfter,
            'retryAfter',
            const Duration(seconds: 20),
          ),
        ),
      );
    });

    test('a reply that is not a business is refused', () async {
      final container = containerFor(
        FakeApiClient((_) async => <Object?>[1, 2]),
      );
      await expectLater(
        container.read(businessRepositoryProvider).createDemoBusiness(),
        throwsA(isA<ApiException>()),
      );
    });
  });
}
