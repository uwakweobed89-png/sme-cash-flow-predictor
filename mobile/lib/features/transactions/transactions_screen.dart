import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:solvix/core/api/api_client.dart';
import 'package:solvix/core/dates.dart';
import 'package:solvix/core/money.dart';
import 'package:solvix/core/theme/tokens.dart';
import 'package:solvix/features/auth/auth_providers.dart';
import 'package:solvix/features/business/business.dart';
import 'package:solvix/features/home/home_formats.dart';
import 'package:solvix/features/transactions/transaction_models.dart';
import 'package:solvix/shared/async_view.dart';
import 'package:solvix/shared/hard_widgets.dart';
import 'package:solvix/shared/soft_card.dart';
import 'package:solvix/shared/tone_chip.dart';

const AppTokens _tokens = AppTokens.light;
const String _pageSize = '25';

/// The business's transactions, newest first, 25 at a time. Read only: CSV
/// import is not in the app yet.
class TransactionsScreen extends ConsumerStatefulWidget {
  const TransactionsScreen({required this.business, super.key});

  final Business business;

  @override
  ConsumerState<TransactionsScreen> createState() => _TransactionsScreenState();
}

class _TransactionsScreenState extends ConsumerState<TransactionsScreen> {
  AsyncValue<List<Transaction>> _first = const AsyncValue.loading();
  List<Transaction> _items = const <Transaction>[];
  String? _cursor;
  bool _loadingMore = false;
  String? _moreError;

  @override
  void initState() {
    super.initState();
    _loadFirst();
  }

  Future<TransactionPage> _fetch(String? cursor) async {
    final json = await ref
        .read(apiClientProvider)
        .getObject(
          '/businesses/${widget.business.id}/transactions',
          query: <String, String>{'limit': _pageSize, 'cursor': ?cursor},
        );
    return TransactionPage.fromJson(json);
  }

  Future<void> _loadFirst() async {
    setState(() {
      _first = const AsyncValue.loading();
      _moreError = null;
    });
    try {
      final result = await _fetch(null);
      if (!mounted) return;
      setState(() {
        _items = result.items;
        _cursor = result.nextCursor;
        _first = AsyncValue.data(result.items);
      });
    } on Object catch (error, stack) {
      if (mounted) setState(() => _first = AsyncValue.error(error, stack));
    }
  }

  Future<void> _loadMore() async {
    final cursor = _cursor;
    if (_loadingMore || cursor == null) return;
    setState(() {
      _loadingMore = true;
      _moreError = null;
    });
    try {
      final result = await _fetch(cursor);
      if (!mounted) return;
      setState(() {
        _items = [..._items, ...result.items];
        _cursor = result.nextCursor;
      });
    } on NetworkException {
      if (mounted) setState(() => _moreError = NetworkException.message);
    } on Object {
      if (mounted) {
        setState(() => _moreError = 'Could not load more. Try again.');
      }
    } finally {
      if (mounted) setState(() => _loadingMore = false);
    }
  }

  @override
  Widget build(BuildContext context) {
    final spacing = _tokens.spacing;
    return RefreshIndicator(
      onRefresh: _loadFirst,
      child: ListView(
        padding: EdgeInsets.all(spacing.s2),
        children: [
          Row(
            children: [
              Expanded(
                child: Text(
                  'Transactions',
                  style: Theme.of(context).textTheme.headlineSmall
                      ?.copyWith(fontWeight: FontWeight.w900),
                ),
              ),
              if (_items.isNotEmpty)
                ToneChip(
                  label: _cursor == null
                      ? '${_items.length} records'
                      : '${_items.length} loaded',
                  tone: ChipTone.blue,
                ),
            ],
          ),
          SizedBox(height: spacing.hairline),
          Text(
            'Your ledger, built from the statements you import',
            style: TextStyle(color: _tokens.slate),
          ),
          SizedBox(height: spacing.hairline),
          const Align(
            alignment: Alignment.centerLeft,
            child: ToneChip(label: 'Read only', tone: ChipTone.grey),
          ),
          SizedBox(height: spacing.s2),
          AsyncView<List<Transaction>>(
            value: _first,
            onRetry: _loadFirst,
            isEmpty: (list) => list.isEmpty,
            empty: const _NoTransactions(),
            ready: (_) => Column(
              crossAxisAlignment: CrossAxisAlignment.stretch,
              children: [
                Column(
                  children: [
                    for (final item in _items) ...[
                      SoftCard(
                        padding: EdgeInsets.zero,
                        child: _TransactionRow(item: item),
                      ),
                      SizedBox(height: spacing.s1),
                    ],
                  ],
                ),
                if (_moreError != null) ...[
                  SizedBox(height: spacing.s1),
                  Semantics(
                    liveRegion: true,
                    child: Text(
                      _moreError!,
                      style: const TextStyle(
                        fontWeight: FontWeight.w700,
                        color: Color(0xFF881337),
                      ),
                    ),
                  ),
                ],
                if (_cursor != null) ...[
                  SizedBox(height: spacing.s2),
                  HardButton(
                    label: _loadingMore ? 'Loading' : 'Load more',
                    variant: HardButtonVariant.neutral,
                    onPressed: _loadingMore ? null : _loadMore,
                  ),
                ],
              ],
            ),
          ),
        ],
      ),
    );
  }
}

class _NoTransactions extends StatelessWidget {
  const _NoTransactions();

  @override
  Widget build(BuildContext context) {
    return HardCard(
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        mainAxisSize: MainAxisSize.min,
        children: [
          Text(
            'No transactions yet',
            style: Theme.of(context).textTheme.titleLarge
                ?.copyWith(fontWeight: FontWeight.w900),
          ),
          SizedBox(height: _tokens.spacing.hairline),
          Text(
            'Transactions appear here once this business has some.',
            style: TextStyle(color: _tokens.slate, fontSize: 16),
          ),
        ],
      ),
    );
  }
}

class _TransactionRow extends StatelessWidget {
  const _TransactionRow({required this.item});

  final Transaction item;

  @override
  Widget build(BuildContext context) {
    final spacing = _tokens.spacing;
    final moneyOut = item.amountKobo < 0;
    return Padding(
      padding: EdgeInsets.all(spacing.s2),
      child: Row(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          ExcludeSemantics(
            child: DecoratedBox(
              decoration: BoxDecoration(
                color: moneyOut ? _tokens.pinkTint : _tokens.mintTint,
                shape: BoxShape.circle,
              ),
              child: SizedBox(
                width: 40,
                height: 40,
                child: Icon(
                  moneyOut ? Icons.arrow_upward : Icons.arrow_downward,
                  size: 18,
                  color: moneyOut ? _tokens.alertText : _tokens.emerald,
                ),
              ),
            ),
          ),
          SizedBox(width: spacing.s1),
          Expanded(
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Text(
                  item.narration,
                  maxLines: 2,
                  overflow: TextOverflow.ellipsis,
                  style: const TextStyle(fontWeight: FontWeight.w700),
                ),
                SizedBox(height: spacing.hairline),
                Text(
                  formatDay(item.postedOn),
                  style: TextStyle(color: _tokens.slate, fontSize: 14),
                ),
                Text(
                  categoryLabel(item.category),
                  maxLines: 1,
                  overflow: TextOverflow.ellipsis,
                  style: TextStyle(color: _tokens.slate, fontSize: 14),
                ),
              ],
            ),
          ),
          SizedBox(width: spacing.s1),
          Text(
            formatNaira(item.amountKobo),
            style: TextStyle(
              fontFamily: _tokens.type.figureFamily,
              fontWeight: FontWeight.w800,
              color: moneyOut ? _tokens.alertText : _tokens.emerald,
            ),
          ),
        ],
      ),
    );
  }
}
