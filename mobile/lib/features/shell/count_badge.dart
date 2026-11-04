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

/// An amber "!" bubble: the app could not check for alerts, so it cannot say
/// there are none.
class UnknownBadge extends StatelessWidget {
  const UnknownBadge({super.key});

  @override
  Widget build(BuildContext context) {
    return DecoratedBox(
      decoration: BoxDecoration(
        color: _tokens.amber,
        shape: BoxShape.circle,
        border: Border.all(color: _tokens.card, width: 1.5),
      ),
      child: SizedBox(
        width: 16,
        height: 16,
        child: Center(
          child: Text(
            '!',
            style: TextStyle(
              color: _tokens.card,
              fontSize: 11,
              fontWeight: FontWeight.w900,
            ),
          ),
        ),
      ),
    );
  }
}
