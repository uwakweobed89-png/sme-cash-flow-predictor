import 'package:solvix/core/api/api_client.dart';
import 'package:solvix/core/dates.dart';

ApiException _badResponse() => const ApiException(
  status: 200,
  code: 'bad_response',
  message: 'The server sent an answer the app could not read.',
);

/// The end of day balance on one day.
class DayBalance {
  const DayBalance({required this.day, required this.balanceKobo});

  factory DayBalance.fromJson(Json json) {
    final day = json['day'];
    final balance = json['balance_kobo'];
    if (day is! String || balance is! int) throw _badResponse();
    try {
      return DayBalance(day: parseApiDay(day), balanceKobo: balance);
    } on FormatException {
      throw _badResponse();
    }
  }

  final DateTime day;
  final int balanceKobo;
}

/// `GET /charts/cash-position`. [state] is `ok` or `empty`; any other state
/// is refused so the app never draws a chart it does not understand.
class CashPosition {
  const CashPosition({required this.state, required this.points});

  factory CashPosition.fromJson(Json json) {
    final state = json['state'];
    final points = json['points'];
    if (state is! String || (state != 'ok' && state != 'empty')) {
      throw _badResponse();
    }
    if (points is! List<Object?>) throw _badResponse();
    final parsed = <DayBalance>[];
    for (final point in points) {
      if (point is! Map<String, Object?>) throw _badResponse();
      parsed.add(DayBalance.fromJson(point));
    }
    if (state == 'ok' && parsed.isEmpty) throw _badResponse();
    return CashPosition(state: state, points: parsed);
  }

  final String state;
  final List<DayBalance> points;

  bool get isEmpty => state == 'empty';
}

/// The part of an alert the Home banner needs.
class AlertSummary {
  const AlertSummary({
    required this.id,
    required this.status,
    required this.text,
  });

  factory AlertSummary.fromJson(Json json) {
    final id = json['id'];
    final status = json['status'];
    final summary = json['summary'];
    if (id is! String || status is! String || summary is! String) {
      throw _badResponse();
    }
    return AlertSummary(id: id, status: status, text: summary);
  }

  final String id;
  final String status;

  /// The server's `summary`, shown as sent.
  final String text;

  bool get isOpen => status == 'open';
}
