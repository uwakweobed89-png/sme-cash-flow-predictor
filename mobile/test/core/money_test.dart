import 'package:flutter_test/flutter_test.dart';
import 'package:solvix/core/money.dart';

void main() {
  group('formatNaira', () {
    final table = <int, String>{
      0: '₦0.00',
      5: '₦0.05',
      99: '₦0.99',
      100: '₦1.00',
      -1: '-₦0.01',
      -50000: '-₦500.00',
      79950050: '₦799,500.50',
      10000000000000: '₦100,000,000,000.00',
      -10000000000000: '-₦100,000,000,000.00',
      123456789: '₦1,234,567.89',
    };

    table.forEach((kobo, expected) {
      test('$kobo kobo is $expected', () {
        expect(formatNaira(kobo), expected);
      });
    });

    test('the largest safe web integer, negated, formats without error', () {
      expect(() => formatNaira(-9007199254740991), returnsNormally);
      expect(formatNaira(-9007199254740991), startsWith('-₦'));
    });
  });

  group('parseNairaToKobo', () {
    final accepted = <String, int>{
      '0': 0,
      '1000': 100000,
      '1,000': 100000,
      '1,000.5': 100050,
      '₦12.34': 1234,
      ' 12 ': 1200,
      '1,234,567.89': 123456789,
      '100000000000': 10000000000000,
      '100000000000.00': 10000000000000,
    };
    accepted.forEach((text, kobo) {
      test('"$text" is $kobo kobo', () {
        expect(parseNairaToKobo(text), kobo);
      });
    });

    for (final text in <String>[
      '',
      ' ',
      '-5',
      '1.234',
      'abc',
      '.5',
      '5.',
      '1,00',
      '1,2345',
      '1e3',
      '100000000000.01',
      '99999999999999999999',
    ]) {
      test('"$text" is refused', () {
        expect(parseNairaToKobo(text), isNull);
      });
    }
  });

  group('formatNairaSigned', () {
    test(
      'adds a plus to gains, keeps the minus on losses, and none on zero',
      () {
        expect(formatNairaSigned(150000), '+₦1,500.00');
        expect(formatNairaSigned(-150000), '-₦1,500.00');
        expect(formatNairaSigned(0), '₦0.00');
      },
    );
  });
}
