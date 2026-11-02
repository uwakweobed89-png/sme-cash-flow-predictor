import 'package:flutter_test/flutter_test.dart';
import 'package:solvix/core/config.dart';

void main() {
  test('fromEnvironment with no defines throws and names API_BASE_URL', () {
    expect(
      AppConfig.fromEnvironment,
      throwsA(
        isA<StateError>().having(
          (error) => error.message,
          'message',
          contains('API_BASE_URL'),
        ),
      ),
    );
  });

  test('fromValues throws naming each missing key and never a value', () {
    expect(
      () => AppConfig.fromValues(
        apiBaseUrl: 'https://api.example.test',
        supabaseUrl: '',
        supabaseAnonKey: 'secret-anon-key',
      ),
      throwsA(
        isA<StateError>()
            .having((e) => e.message, 'names key', contains('SUPABASE_URL'))
            .having(
              (e) => e.message,
              'hides values',
              isNot(contains('secret-anon-key')),
            ),
      ),
    );
  });

  test('fromValues accepts a complete set', () {
    final config = AppConfig.fromValues(
      apiBaseUrl: 'https://api.example.test',
      supabaseUrl: 'https://project.example.test',
      supabaseAnonKey: 'anon',
    );
    expect(config.apiBaseUrl, 'https://api.example.test');
  });
}
