import 'package:solvix/core/api/api_client.dart';
import 'package:solvix/core/dates.dart';

ApiException _badResponse() => const ApiException(
  status: 200,
  code: 'bad_response',
  message: 'The server sent an answer the app could not read.',
);

/// One ledger transaction. [amountKobo] is signed: money out is negative.
class Transaction {
  const Transaction({
    required this.id,
    required this.postedOn,
    required this.amountKobo,
    required this.narration,
    required this.category,
  });

  factory Transaction.fromJson(Json json) {
    final id = json['id'];
    final postedOn = json['posted_on'];
    final amount = json['amount'];
    final narration = json['narration'];
    final category = json['category'];
    if (id is! String ||
        postedOn is! String ||
        amount is! int ||
        narration is! String ||
        category is! String) {
      throw _badResponse();
    }
    try {
      return Transaction(
        id: id,
        postedOn: parseApiDay(postedOn),
        amountKobo: amount,
        narration: narration,
        category: category,
      );
    } on FormatException {
      throw _badResponse();
    }
  }

  final String id;
  final DateTime postedOn;
  final int amountKobo;
  final String narration;
  final String category;
}

/// One page of transactions, newest first. [nextCursor] is null on the last
/// page and is sent back unchanged to get the next one.
class TransactionPage {
  const TransactionPage({required this.items, required this.nextCursor});

  factory TransactionPage.fromJson(Json json) {
    final items = json['items'];
    final cursor = json['next_cursor'];
    if (items is! List<Object?> || (cursor != null && cursor is! String)) {
      throw _badResponse();
    }
    final parsed = <Transaction>[];
    for (final item in items) {
      if (item is! Map<String, Object?>) throw _badResponse();
      parsed.add(Transaction.fromJson(item));
    }
    return TransactionPage(items: parsed, nextCursor: cursor as String?);
  }

  final List<Transaction> items;
  final String? nextCursor;
}
