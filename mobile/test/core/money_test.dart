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
}
