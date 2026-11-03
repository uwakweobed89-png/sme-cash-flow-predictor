import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:solvix/core/theme/theme.dart';
import 'package:solvix/core/theme/tokens.dart';

/// WCAG 2.x contrast ratio between two opaque colors.
double contrastRatio(Color a, Color b) {
  final lighter = a.computeLuminance() > b.computeLuminance() ? a : b;
  final darker = identical(lighter, a) ? b : a;
  return (lighter.computeLuminance() + 0.05) /
      (darker.computeLuminance() + 0.05);
}

void main() {
  const tokens = AppTokens.light;

  group('contrast', () {
    final pairs = <String, (Color, Color)>{
      'ink on paper': (tokens.ink, tokens.paper),
      'ink on card': (tokens.ink, tokens.card),
      'slate on paper': (tokens.slate, tokens.paper),
      'slate on card': (tokens.slate, tokens.card),
      'emerald on paper': (tokens.emerald, tokens.paper),
      'emerald on card': (tokens.emerald, tokens.card),
      'sapphire on paper': (tokens.sapphire, tokens.paper),
      'sapphire on card': (tokens.sapphire, tokens.card),
      'alert text on paper': (tokens.alertText, tokens.paper),
      'alert text on card': (tokens.alertText, tokens.card),
      'card on emerald (button label)': (tokens.card, tokens.emerald),
      'ink on yellow fill': (tokens.ink, tokens.yellow),
      'ink on soft yellow fill': (tokens.ink, tokens.yellowSoft),
      'ink on mint fill': (tokens.ink, tokens.mint),
      'ink on sapphire fill': (tokens.ink, tokens.sapphireFill),
      'ink on pink tint': (tokens.ink, tokens.pinkTint),
      'ink on tan': (tokens.ink, tokens.tan),
      'ink on sky fill': (tokens.ink, tokens.sky),
      'ink on sky hover fill': (tokens.ink, tokens.skyStrong),
      'ink on leaf fill': (tokens.ink, tokens.leaf),
      'ink on leaf hover fill': (tokens.ink, tokens.leafStrong),
      'slate on tan (disabled label)': (tokens.slate, tokens.tan),
      'purple on card': (tokens.purple, tokens.card),
      'purple on paper': (tokens.purple, tokens.paper),
      'purple on purple tint': (tokens.purple, tokens.purpleTint),
      'card on purple (button label)': (tokens.card, tokens.purple),
      'ink on purple tint': (tokens.ink, tokens.purpleTint),
      'amber on card': (tokens.amber, tokens.card),
      'amber on paper': (tokens.amber, tokens.paper),
      'amber on amber tint': (tokens.amber, tokens.amberTint),
      'ink on amber tint': (tokens.ink, tokens.amberTint),
      'emerald on mint tint': (tokens.emerald, tokens.mintTint),
      'ink on mint tint': (tokens.ink, tokens.mintTint),
      'ink on blue tint': (tokens.ink, tokens.blueTint),
      'alert text on pink tint': (tokens.alertText, tokens.pinkTint),
      'slate light on card': (tokens.slateLight, tokens.card),
      'slate light on paper': (tokens.slateLight, tokens.paper),
    };

    pairs.forEach((name, pair) {
      test('$name is at least 4.5:1', () {
        expect(contrastRatio(pair.$1, pair.$2), greaterThanOrEqualTo(4.5));
      });
    });

    test('the helper reports 21:1 for black on white', () {
      expect(
        contrastRatio(const Color(0xFF000000), const Color(0xFFFFFFFF)),
        closeTo(21.0, 0.01),
      );
    });
  });

  group('spacing', () {
    test('every step is a multiple of 8, except the named hairline', () {
      for (final step in tokens.spacing.steps) {
        expect(step % 8, 0, reason: 'spacing step $step');
      }
      expect(tokens.spacing.hairline, 4);
    });
  });

  group('theme', () {
    final theme = buildTheme(tokens);

    test('uses the paper background and ink text', () {
      expect(theme.scaffoldBackgroundColor, tokens.paper);
      expect(theme.colorScheme.onSurface, tokens.ink);
    });

    test('primary button label contrasts with its fill', () {
      expect(
        contrastRatio(theme.colorScheme.onPrimary, theme.colorScheme.primary),
        greaterThanOrEqualTo(4.5),
      );
    });

    test('filled button fill changes between enabled and disabled', () {
      final style = theme.filledButtonTheme.style!;
      final enabled = style.backgroundColor!.resolve(<WidgetState>{});
      final disabled = style.backgroundColor!.resolve(<WidgetState>{
        WidgetState.disabled,
      });
      expect(enabled, isNot(equals(disabled)));
    });

    test('focused input border differs from the resting border', () {
      final decoration = theme.inputDecorationTheme;
      final focused = decoration.focusedBorder! as OutlineInputBorder;
      final resting = decoration.enabledBorder! as OutlineInputBorder;
      expect(focused.borderSide.color, isNot(equals(resting.borderSide.color)));
    });

    test('type scale matches the approved sizes', () {
      expect(tokens.type.sizes, <double>[12, 14, 16, 20, 24, 32]);
    });
  });
}
