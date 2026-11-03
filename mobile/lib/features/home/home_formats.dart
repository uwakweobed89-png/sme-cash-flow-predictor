/// Formats a share in basis points as a percent, with integer math only.
/// `4250` becomes `42.5%`, `5000` becomes `50%` and `5` becomes `0.05%`.
String formatShare(int basisPoints) {
  final whole = basisPoints ~/ 100;
  final hundredths = basisPoints.remainder(100).abs();
  if (hundredths == 0) return '$whole%';
  final digits = hundredths.toString().padLeft(2, '0');
  final trimmed = digits.endsWith('0') ? digits.substring(0, 1) : digits;
  return '$whole.$trimmed%';
}

/// A category name for people: `airtime_data` reads `Airtime data`, and the
/// rolled up `other` item reads `Other`.
String categoryLabel(String category) {
  if (category.isEmpty) return category;
  final words = category.replaceAll('_', ' ');
  return '${words[0].toUpperCase()}${words.substring(1)}';
}
