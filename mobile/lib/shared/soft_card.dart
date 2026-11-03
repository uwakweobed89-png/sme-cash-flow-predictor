import 'package:flutter/material.dart';
import 'package:solvix/core/theme/tokens.dart';

const AppTokens _tokens = AppTokens.light;

/// The quieter surface of the prototype: a white fill, a thin light border
/// and a soft shadow. Used for lists, the Alerts page and bottom sheets.
/// [HardCard] stays the surface for the dashboard tiles.
class SoftCard extends StatelessWidget {
  const SoftCard({required this.child, this.padding, this.fill, super.key});

  final Widget child;
  final EdgeInsetsGeometry? padding;

  /// Overrides the white fill, for example with a pale tint.
  final Color? fill;

  @override
  Widget build(BuildContext context) {
    return DecoratedBox(
      key: const Key('soft-surface'),
      decoration: BoxDecoration(
        color: fill ?? _tokens.card,
        borderRadius: BorderRadius.circular(_tokens.radiusCard + 4),
        border: Border.all(color: _tokens.hairlineBorder),
        boxShadow: const <BoxShadow>[
          BoxShadow(
            color: Color(0x14000000),
            blurRadius: 12,
            offset: Offset(0, 4),
          ),
        ],
      ),
      child: Padding(
        padding: padding ?? EdgeInsets.all(_tokens.spacing.s2),
        child: child,
      ),
    );
  }
}
