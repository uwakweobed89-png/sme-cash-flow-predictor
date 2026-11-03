import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:solvix/core/money.dart';
import 'package:solvix/core/theme/tokens.dart';
import 'package:solvix/features/business/business.dart';
import 'package:solvix/features/home/home_formats.dart';
import 'package:solvix/features/home/home_models.dart';
import 'package:solvix/features/home/home_providers.dart';
import 'package:solvix/shared/async_view.dart';
import 'package:solvix/shared/hard_widgets.dart';

const AppTokens _tokens = AppTokens.light;
const int _fullShareBps = 10000;

/// Where money went in the last 30 days, largest category first as the
/// server sends them.
class CategoriesSection extends ConsumerWidget {
  const CategoriesSection({required this.business, super.key});

  final Business business;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final categories = ref.watch(categoriesProvider(business.id));
    return HardCard(
      child: AsyncView<Categories>(
        value: categories,
        onRetry: () => ref.invalidate(categoriesProvider(business.id)),
        isEmpty: (data) => data.isEmpty,
        empty: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          mainAxisSize: MainAxisSize.min,
          children: [
            Text(
              'No spending to show yet',
              style: Theme.of(context).textTheme.titleMedium
                  ?.copyWith(fontWeight: FontWeight.w900),
            ),
            SizedBox(height: _tokens.spacing.hairline),
            Text(
              'Your biggest costs in the last 30 days appear here.',
              style: TextStyle(color: _tokens.slate),
            ),
          ],
        ),
        ready: (data) => _CategoryList(categories: data),
      ),
    );
  }
}

class _CategoryList extends StatelessWidget {
  const _CategoryList({required this.categories});

  final Categories categories;

  @override
  Widget build(BuildContext context) {
    final spacing = _tokens.spacing;
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      mainAxisSize: MainAxisSize.min,
      children: [
        Text(
          'Where money went, last 30 days',
          style: Theme.of(context).textTheme.titleMedium
              ?.copyWith(fontWeight: FontWeight.w900),
        ),
        SizedBox(height: spacing.s1),
        for (final item in categories.items) _CategoryRow(item: item),
      ],
    );
  }
}

class _CategoryRow extends StatelessWidget {
  const _CategoryRow({required this.item});

  final CategoryShare item;

  @override
  Widget build(BuildContext context) {
    final spacing = _tokens.spacing;
    final fill = item.shareBps.clamp(0, _fullShareBps) / _fullShareBps;
    return Padding(
      padding: EdgeInsets.only(top: spacing.s1),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          Row(
            children: [
              Expanded(
                child: Text(
                  categoryLabel(item.category),
                  maxLines: 1,
                  overflow: TextOverflow.ellipsis,
                  style: const TextStyle(fontWeight: FontWeight.w700),
                ),
              ),
              SizedBox(width: spacing.s1),
              Text(
                formatNaira(item.totalKobo),
                style: TextStyle(fontFamily: _tokens.type.figureFamily),
              ),
              SizedBox(width: spacing.s1),
              SizedBox(
                width: 64,
                child: Text(
                  formatShare(item.shareBps),
                  textAlign: TextAlign.end,
                  style: const TextStyle(fontWeight: FontWeight.w800),
                ),
              ),
            ],
          ),
          SizedBox(height: spacing.hairline),
          ExcludeSemantics(
            child: ClipRRect(
              borderRadius: BorderRadius.circular(spacing.hairline),
              child: LinearProgressIndicator(
                value: fill,
                minHeight: spacing.s1,
                color: _tokens.sapphire,
                backgroundColor: _tokens.tan,
              ),
            ),
          ),
        ],
      ),
    );
  }
}
