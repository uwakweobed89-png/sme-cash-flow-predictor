const List<String> _months = <String>[
  'Jan',
  'Feb',
  'Mar',
  'Apr',
  'May',
  'Jun',
  'Jul',
  'Aug',
  'Sep',
  'Oct',
  'Nov',
  'Dec',
];

final RegExp _plainDay = RegExp(r'^(\d{4})-(\d{2})-(\d{2})$');

/// Parses `YYYY-MM-DD` or an RFC 3339 timestamp into a UTC calendar date
/// (midnight UTC). A timestamp with an offset is converted to UTC first.
///
/// Throws [FormatException] for text that is not a real date.
DateTime parseApiDay(String value) {
  final plain = _plainDay.firstMatch(value);
  if (plain != null) {
    final year = int.parse(plain.group(1)!);
    final month = int.parse(plain.group(2)!);
    final day = int.parse(plain.group(3)!);
    final date = DateTime.utc(year, month, day);
    if (date.year != year || date.month != month || date.day != day) {
      throw FormatException('Not a calendar date', value);
    }
    return date;
  }
  final instant = DateTime.parse(value).toUtc();
  return DateTime.utc(instant.year, instant.month, instant.day);
}

/// Formats the UTC calendar date of [day] as `3 Nov 2026`.
String formatDay(DateTime day) {
  final utc = day.toUtc();
  return '${utc.day} ${_months[utc.month - 1]} ${utc.year}';
}
