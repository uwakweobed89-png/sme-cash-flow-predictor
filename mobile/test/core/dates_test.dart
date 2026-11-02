import 'package:flutter_test/flutter_test.dart';
import 'package:solvix/core/dates.dart';

void main() {
  group('parseApiDay', () {
    test('accepts YYYY-MM-DD as a UTC date', () {
      final day = parseApiDay('2026-11-03');
      expect(day, DateTime.utc(2026, 11, 3));
      expect(day.isUtc, isTrue);
    });

    test('accepts RFC 3339 in UTC and keeps the UTC date', () {
      expect(parseApiDay('2026-11-03T23:30:00Z'), DateTime.utc(2026, 11, 3));
    });

    test('converts an offset to UTC before taking the date', () {
      // 00:30 on the 4th in Lagos (+01:00) is 23:30 on the 3rd UTC.
      expect(
        parseApiDay('2026-11-04T00:30:00+01:00'),
        DateTime.utc(2026, 11, 3),
      );
    });

    test('accepts fractional seconds', () {
      expect(
        parseApiDay('2026-11-03T10:00:00.123456Z'),
        DateTime.utc(2026, 11, 3),
      );
    });

    test('rejects a date that does not exist', () {
      expect(() => parseApiDay('2026-02-31'), throwsFormatException);
    });

    test('rejects text and empty input', () {
      expect(() => parseApiDay('yesterday'), throwsFormatException);
      expect(() => parseApiDay(''), throwsFormatException);
    });
  });

  group('formatDay', () {
    test('formats as day, short month, year', () {
      expect(formatDay(DateTime.utc(2026, 11, 3)), '3 Nov 2026');
      expect(formatDay(DateTime.utc(2027, 1, 31)), '31 Jan 2027');
    });

    test('uses the UTC calendar date of the value', () {
      expect(formatDay(DateTime.parse('2026-11-03T23:30:00Z')), '3 Nov 2026');
    });
  });
}
