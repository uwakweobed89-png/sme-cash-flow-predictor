import 'package:flutter/material.dart';
import 'package:solvix/core/theme/tokens.dart';

const AppTokens _tokens = AppTokens.light;

/// A small grey heading in capitals above a group, as on the More menu.
class SectionLabel extends StatelessWidget {
  const SectionLabel(this.text, {super.key});

  final String text;

  @override
  Widget build(BuildContext context) {
    final spacing = _tokens.spacing;
    return Padding(
      padding: EdgeInsets.fromLTRB(
        spacing.s1,
        spacing.s2,
        spacing.s1,
        spacing.s1,
      ),
      child: Semantics(
        header: true,
        child: Text(
          text.toUpperCase(),
          style: TextStyle(
            color: _tokens.slate,
            fontSize: _tokens.type.caption,
            fontWeight: FontWeight.w800,
            letterSpacing: 0.8,
          ),
        ),
      ),
    );
  }
}
