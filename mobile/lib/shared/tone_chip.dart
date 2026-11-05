import 'package:flutter/material.dart';
import 'package:solvix/core/theme/tokens.dart';

const AppTokens _tokens = AppTokens.light;

/// The colour families of the prototype's small badges.
enum ChipTone { green, amber, red, purple, blue, grey, yellow }

/// A fill and the text colour that reads on it (at least 4.5:1).
class ChipColors {
  const ChipColors({required this.fill, required this.text});

  final Color fill;
  final Color text;
}

/// A small rounded badge such as "WARNING" or "Safe Solvency".
class ToneChip extends StatelessWidget {
  const ToneChip({
    required this.label,
    required this.tone,
    this.icon,
    super.key,
  });

  final String label;
  final ChipTone tone;
  final IconData? icon;

  static ChipColors colorsFor(ChipTone tone) => switch (tone) {
    ChipTone.green => ChipColors(fill: _tokens.mintTint, text: _tokens.emerald),
    ChipTone.amber => ChipColors(fill: _tokens.amberTint, text: _tokens.amber),
    ChipTone.red => ChipColors(fill: _tokens.pinkTint, text: _tokens.alertText),
    ChipTone.purple => ChipColors(
      fill: _tokens.purpleTint,
      text: _tokens.purple,
    ),
    ChipTone.blue => ChipColors(fill: _tokens.blueTint, text: _tokens.ink),
    ChipTone.grey => ChipColors(
      fill: _tokens.hairlineBorder,
      text: _tokens.slate,
    ),
    ChipTone.yellow => ChipColors(fill: _tokens.yellowSoft, text: _tokens.ink),
  };

  @override
  Widget build(BuildContext context) {
    final colors = colorsFor(tone);
    final spacing = _tokens.spacing;
    return DecoratedBox(
      decoration: BoxDecoration(
        color: colors.fill,
        borderRadius: BorderRadius.circular(spacing.s1),
        border: Border.all(color: colors.text.withValues(alpha: 0.35)),
      ),
      child: Padding(
        padding: EdgeInsets.symmetric(
          horizontal: spacing.s1,
          vertical: spacing.hairline / 2,
        ),
        child: Row(
          mainAxisSize: MainAxisSize.min,
          children: [
            if (icon != null) ...[
              Icon(icon, size: 14, color: colors.text),
              SizedBox(width: spacing.hairline),
            ],
            Flexible(
              child: Text(
                label,
                maxLines: 1,
                overflow: TextOverflow.ellipsis,
                style: TextStyle(
                  color: colors.text,
                  fontSize: _tokens.type.caption,
                  fontWeight: FontWeight.w800,
                ),
              ),
            ),
          ],
        ),
      ),
    );
  }
}
