import 'package:flutter/material.dart';
import 'package:solvix/core/theme/tokens.dart';

const AppTokens _tokens = AppTokens.light;
const int _maxShown = 9;

/// The red count bubble on the bell and the Alerts tab: the number up to 9,
/// then `9+`. Show it only when [count] is above zero.
class CountBadge extends StatelessWidget {
  const CountBadge({required this.count, super.key});

  final int count;

  @override
  Widget build(BuildContext context) {
    return DecoratedBox(
      decoration: BoxDecoration(
        color: _tokens.alertText,
        borderRadius: BorderRadius.circular(10),
        border: Border.all(color: _tokens.card, width: 1.5),
      ),
      child: Padding(
        padding: const EdgeInsets.symmetric(horizontal: 5, vertical: 1),
        child: Text(
          count > _maxShown ? '$_maxShown+' : '$count',
          style: TextStyle(
            color: _tokens.card,
            fontSize: 11,
            fontWeight: FontWeight.w800,
          ),
        ),
      ),
    );
  }
}
