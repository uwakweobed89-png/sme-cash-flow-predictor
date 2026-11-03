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

const int _maxWholeNaira = 100000000000;
const int _maxKobo = 10000000000000;
final RegExp _nairaText = RegExp(r'^(\d{1,3}(?:,\d{3})+|\d+)(?:\.(\d{1,2}))?$');

/// Reads naira text such as `1,500.50` into kobo with integer math, or
/// returns null when the text is not an amount the API accepts: no sign, at
/// most two decimals, proper thousands commas, and no more than
/// 100,000,000,000 naira. A leading `₦` is allowed.
int? parseNairaToKobo(String text) {
  var cleaned = text.trim();
  if (cleaned.startsWith('₦')) cleaned = cleaned.substring(1).trim();
  final match = _nairaText.firstMatch(cleaned);
  if (match == null) return null;
  final digits = match.group(1)!.replaceAll(',', '');
  if (digits.length > _maxWholeNaira.toString().length) return null;
  final whole = int.tryParse(digits);
  if (whole == null || whole > _maxWholeNaira) return null;
  final fraction = (match.group(2) ?? '').padRight(2, '0');
  final kobo = whole * 100 + (fraction.isEmpty ? 0 : int.parse(fraction));
  return kobo > _maxKobo ? null : kobo;
}

/// Kobo as plain naira for an input box: `100000` becomes `1000.00`.
String formatNairaPlain(int kobo) {
  final whole = kobo ~/ 100;
  final fraction = kobo.remainder(100).toString().padLeft(2, '0');
  return '$whole.$fraction';
}

/// Like [formatNaira], but a gain starts with a plus: `+₦1,500.00`. Zero has
/// no sign and a loss keeps its minus.
String formatNairaSigned(int kobo) =>
    kobo > 0 ? '+${formatNaira(kobo)}' : formatNaira(kobo);
