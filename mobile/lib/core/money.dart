/// Formats an amount in kobo as naira text, using integer arithmetic only.
///
/// `-50000` becomes `-₦500.00`. Truncating division keeps the extreme
/// negative values from overflowing.
String formatNaira(int kobo) {
  final negative = kobo < 0;
  final whole = (kobo ~/ 100).abs();
  final fraction = kobo.remainder(100).abs();
  final grouped = _groupThousands(whole.toString());
  final cents = fraction.toString().padLeft(2, '0');
  return '${negative ? '-' : ''}₦$grouped.$cents';
}

String _groupThousands(String digits) {
  final buffer = StringBuffer();
  for (var index = 0; index < digits.length; index++) {
    final remaining = digits.length - index;
    buffer.write(digits[index]);
    if (remaining > 1 && remaining % 3 == 1) {
      buffer.write(',');
    }
  }
  return buffer.toString();
}
