import 'package:flutter/material.dart';
import 'package:solvix/core/theme/tokens.dart';

const AppTokens _tokens = AppTokens.light;

/// Marks the forecast as experimental. It takes no parameters on purpose:
/// no caller can hide it or change its wording.
class ExperimentalBadge extends StatelessWidget {
  const ExperimentalBadge({super.key});

  @override
  Widget build(BuildContext context) {
    final spacing = _tokens.spacing;
    return Semantics(
      label:
          'Experimental. An early estimate from past activity, not a promise '
          'about what will happen.',
      excludeSemantics: true,
      child: DecoratedBox(
        decoration: BoxDecoration(
          color: _tokens.yellowSoft,
          borderRadius: BorderRadius.circular(_tokens.radiusCard),
          border: Border.all(color: _tokens.ink, width: _tokens.outline),
        ),
        child: Padding(
          padding: EdgeInsets.symmetric(
            horizontal: spacing.s1,
            vertical: spacing.hairline,
          ),
          child: Text(
            'Experimental',
            style: TextStyle(
              color: _tokens.ink,
              fontSize: _tokens.type.bodySmall,
              fontWeight: FontWeight.w800,
            ),
          ),
        ),
      ),
    );
  }
}
