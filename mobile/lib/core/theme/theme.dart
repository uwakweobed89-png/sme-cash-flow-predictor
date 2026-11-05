import 'package:flutter/material.dart';
import 'package:solvix/core/theme/tokens.dart';

/// Builds the light Material theme from [tokens].
ThemeData buildTheme(AppTokens tokens) {
  final colorScheme = ColorScheme.light(
    primary: tokens.emerald,
    onPrimary: tokens.card,
    secondary: tokens.sapphire,
    onSecondary: tokens.card,
    error: tokens.alertText,
    onError: tokens.card,
    surface: tokens.card,
    onSurface: tokens.ink,
    outline: tokens.ink,
  );

  final controlShape = RoundedRectangleBorder(
    borderRadius: BorderRadius.circular(tokens.radiusControl),
  );

  BorderSide outlineFor(Set<WidgetState> states) {
    if (states.contains(WidgetState.focused)) {
      return BorderSide(color: tokens.sapphire, width: tokens.outline + 1);
    }
    final color = states.contains(WidgetState.disabled)
        ? tokens.ink.withValues(alpha: 0.5)
        : tokens.ink;
    return BorderSide(color: color, width: tokens.outline);
  }

  final textTheme = TextTheme(
    displaySmall: TextStyle(
      fontFamily: tokens.type.figureFamily,
      fontSize: tokens.type.balance,
      fontWeight: FontWeight.w700,
      fontVariations: tokens.type.variations(FontWeight.w700),
      height: 1.2,
      color: tokens.ink,
    ),
    headlineSmall: TextStyle(
      fontFamily: tokens.type.displayFamily,
      fontSize: tokens.type.heading,
      fontWeight: FontWeight.w800,
      fontVariations: tokens.type.variations(FontWeight.w800),
      height: 1.2,
      color: tokens.ink,
    ),
    titleMedium: TextStyle(
      fontFamily: tokens.type.displayFamily,
      fontSize: tokens.type.title,
      fontWeight: FontWeight.w700,
      fontVariations: tokens.type.variations(FontWeight.w700),
      height: 1.2,
      color: tokens.ink,
    ),
    bodyLarge: TextStyle(
      fontFamily: tokens.type.displayFamily,
      fontSize: tokens.type.body,
      fontWeight: FontWeight.w500,
      fontVariations: tokens.type.variations(FontWeight.w500),
      height: 1.4,
      color: tokens.ink,
    ),
    bodyMedium: TextStyle(
      fontFamily: tokens.type.displayFamily,
      fontSize: tokens.type.bodySmall,
      fontWeight: FontWeight.w500,
      fontVariations: tokens.type.variations(FontWeight.w500),
      height: 1.4,
      color: tokens.slate,
    ),
    labelSmall: TextStyle(
      fontFamily: tokens.type.figureFamily,
      fontSize: tokens.type.caption,
      fontWeight: FontWeight.w500,
      fontVariations: tokens.type.variations(FontWeight.w500),
      height: 1.4,
      color: tokens.slate,
    ),
  );

  final inputBorder = OutlineInputBorder(
    borderRadius: BorderRadius.circular(tokens.radiusControl),
    borderSide: BorderSide(color: tokens.ink, width: tokens.outline),
  );

  return ThemeData(
    useMaterial3: true,
    colorScheme: colorScheme,
    scaffoldBackgroundColor: tokens.paper,
    textTheme: textTheme,
    filledButtonTheme: FilledButtonThemeData(
      style: ButtonStyle(
        elevation: const WidgetStatePropertyAll<double>(0),
        shape: WidgetStatePropertyAll<OutlinedBorder>(controlShape),
        padding: WidgetStatePropertyAll<EdgeInsetsGeometry>(
          EdgeInsets.symmetric(
            horizontal: tokens.spacing.s3,
            vertical: tokens.spacing.s2,
          ),
        ),
        minimumSize: WidgetStatePropertyAll<Size>(
          Size(tokens.spacing.s6, tokens.spacing.s6),
        ),
        backgroundColor: WidgetStateProperty.resolveWith<Color>((states) {
          if (states.contains(WidgetState.disabled)) return tokens.tan;
          if (states.contains(WidgetState.pressed)) return tokens.yellow;
          if (states.contains(WidgetState.hovered)) return tokens.mint;
          return tokens.emerald;
        }),
        foregroundColor: WidgetStateProperty.resolveWith<Color>((states) {
          if (states.contains(WidgetState.disabled)) {
            return tokens.slate;
          }
          if (states.contains(WidgetState.pressed) ||
              states.contains(WidgetState.hovered)) {
            return tokens.ink;
          }
          return tokens.card;
        }),
        side: WidgetStateProperty.resolveWith<BorderSide>(outlineFor),
        textStyle: WidgetStatePropertyAll<TextStyle>(
          TextStyle(
            fontFamily: tokens.type.displayFamily,
            fontSize: tokens.type.body,
            fontWeight: FontWeight.w800,
            fontVariations: tokens.type.variations(FontWeight.w800),
          ),
        ),
      ),
    ),
    outlinedButtonTheme: OutlinedButtonThemeData(
      style: ButtonStyle(
        elevation: const WidgetStatePropertyAll<double>(0),
        shape: WidgetStatePropertyAll<OutlinedBorder>(controlShape),
        minimumSize: WidgetStatePropertyAll<Size>(
          Size(tokens.spacing.s6, tokens.spacing.s6),
        ),
        backgroundColor: WidgetStateProperty.resolveWith<Color>((states) {
          if (states.contains(WidgetState.disabled)) return tokens.tan;
          if (states.contains(WidgetState.pressed)) return tokens.yellow;
          if (states.contains(WidgetState.hovered)) return tokens.yellowSoft;
          return tokens.card;
        }),
        foregroundColor: WidgetStateProperty.resolveWith<Color>((states) {
          return states.contains(WidgetState.disabled)
              ? tokens.slate
              : tokens.ink;
        }),
        side: WidgetStateProperty.resolveWith<BorderSide>(outlineFor),
      ),
    ),
    inputDecorationTheme: InputDecorationTheme(
      filled: true,
      fillColor: tokens.card,
      contentPadding: EdgeInsets.symmetric(
        horizontal: tokens.spacing.s2,
        vertical: tokens.spacing.s2,
      ),
      border: inputBorder,
      enabledBorder: inputBorder,
      focusedBorder: inputBorder.copyWith(
        borderSide: BorderSide(
          color: tokens.sapphire,
          width: tokens.outline + 1,
        ),
      ),
      errorBorder: inputBorder.copyWith(
        borderSide: BorderSide(color: tokens.alertText, width: tokens.outline),
      ),
      focusedErrorBorder: inputBorder.copyWith(
        borderSide: BorderSide(
          color: tokens.alertText,
          width: tokens.outline + 1,
        ),
      ),
      disabledBorder: inputBorder.copyWith(
        borderSide: BorderSide(
          color: tokens.ink.withValues(alpha: 0.5),
          width: tokens.outline,
        ),
      ),
      labelStyle: TextStyle(color: tokens.slate),
      errorStyle: TextStyle(color: tokens.alertText),
    ),
  );
}
