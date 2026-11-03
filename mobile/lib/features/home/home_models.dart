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

/// The part of an alert the Home banner and the Alerts screen need.
class AlertSummary {
  const AlertSummary({
    required this.id,
    required this.status,
    required this.severity,
    required this.text,
  });

  factory AlertSummary.fromJson(Json json) {
    final id = json['id'];
    final status = json['status'];
    final severity = json['severity'];
    final summary = json['summary'];
    if (id is! String ||
        status is! String ||
        (severity != 'warning' && severity != 'critical') ||
        summary is! String) {
      throw _badResponse();
    }
    return AlertSummary(
      id: id,
      status: status,
      severity: severity as String,
      text: summary,
    );
  }

  final String id;
  final String status;

  /// `warning` or `critical`: the value sent back when acknowledging.
  final String severity;

  /// The server's `summary`, shown as sent.
  final String text;

  bool get isOpen => status == 'open';
  bool get isAcknowledged => status == 'acknowledged';
}

/// One week or month of cash flow. Amounts are kobo; [outflowKobo] is a
/// positive magnitude and [netKobo] is signed.
class FlowPeriod {
  const FlowPeriod({
    required this.start,
    required this.inflowKobo,
    required this.outflowKobo,
    required this.netKobo,
  });

  factory FlowPeriod.fromJson(Json json) {
    final start = json['start'];
    final inflow = json['inflow_kobo'];
    final outflow = json['outflow_kobo'];
    final net = json['net_kobo'];
    if (start is! String || inflow is! int || outflow is! int || net is! int) {
      throw _badResponse();
    }
    try {
      return FlowPeriod(
        start: parseApiDay(start),
        inflowKobo: inflow,
        outflowKobo: outflow,
        netKobo: net,
      );
    } on FormatException {
      throw _badResponse();
    }
  }

  final DateTime start;
  final int inflowKobo;
  final int outflowKobo;
  final int netKobo;
}

/// `GET /charts/cash-flow`. [state] is `ok` or `empty`.
class CashFlow {
  const CashFlow({required this.state, required this.periods});

  factory CashFlow.fromJson(Json json) {
    final state = json['state'];
    final periods = json['periods'];
    if (state is! String || (state != 'ok' && state != 'empty')) {
      throw _badResponse();
    }
    if (periods is! List<Object?>) throw _badResponse();
    final parsed = <FlowPeriod>[];
    for (final period in periods) {
      if (period is! Map<String, Object?>) throw _badResponse();
      parsed.add(FlowPeriod.fromJson(period));
    }
    if (state == 'ok' && parsed.isEmpty) throw _badResponse();
    return CashFlow(state: state, periods: parsed);
  }

  final String state;
  final List<FlowPeriod> periods;

  bool get isEmpty => state == 'empty';
}

/// One spending category. [totalKobo] is a positive magnitude; [shareBps] is
/// in basis points.
class CategoryShare {
  const CategoryShare({
    required this.category,
    required this.totalKobo,
    required this.shareBps,
  });

  factory CategoryShare.fromJson(Json json) {
    final category = json['category'];
    final total = json['total_kobo'];
    final share = json['share_bps'];
    if (category is! String || total is! int || share is! int) {
      throw _badResponse();
    }
    return CategoryShare(category: category, totalKobo: total, shareBps: share);
  }

  final String category;
  final int totalKobo;
  final int shareBps;
}

/// `GET /charts/categories`. [state] is `ok` or `empty`.
class Categories {
  const Categories({required this.state, required this.items});

  factory Categories.fromJson(Json json) {
    final state = json['state'];
    final items = json['items'];
    if (state is! String || (state != 'ok' && state != 'empty')) {
      throw _badResponse();
    }
    if (items is! List<Object?>) throw _badResponse();
    final parsed = <CategoryShare>[];
    for (final entry in items) {
      if (entry is! Map<String, Object?>) throw _badResponse();
      parsed.add(CategoryShare.fromJson(entry));
    }
    if (state == 'ok' && parsed.isEmpty) throw _badResponse();
    return Categories(state: state, items: parsed);
  }

  final String state;
  final List<CategoryShare> items;

  bool get isEmpty => state == 'empty';
}
