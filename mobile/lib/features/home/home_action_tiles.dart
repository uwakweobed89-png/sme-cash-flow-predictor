import 'package:flutter/material.dart';
import 'package:solvix/core/theme/tokens.dart';
import 'package:solvix/shared/soft_card.dart';

const AppTokens _tokens = AppTokens.light;
const double _tileMinHeight = 112;
const double _iconBox = 40;

/// What one quick action tile shows and does.
class HomeAction {
  const HomeAction({
    required this.icon,
    required this.title,
    required this.subtitle,
    required this.fill,
    required this.iconColor,
    required this.onTap,
  });

  final IconData icon;
  final String title;
  final String subtitle;
  final Color fill;
  final Color iconColor;
  final VoidCallback onTap;
}

/// A row of three quick actions under the cash position card.
class HomeActionTiles extends StatelessWidget {
  const HomeActionTiles({required this.actions, super.key});

  final List<HomeAction> actions;

  @override
  Widget build(BuildContext context) {
    final spacing = _tokens.spacing;
    // IntrinsicHeight gives the stretched row a finite height inside a list.
    return IntrinsicHeight(
      child: Row(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          for (var index = 0; index < actions.length; index++) ...[
            if (index > 0) SizedBox(width: spacing.s1),
            Expanded(child: _Tile(action: actions[index])),
          ],
        ],
      ),
    );
  }
}

class _Tile extends StatelessWidget {
  const _Tile({required this.action});

  final HomeAction action;

  @override
  Widget build(BuildContext context) {
    final spacing = _tokens.spacing;
    return Semantics(
      button: true,
      label: '${action.title}. ${action.subtitle}',
      excludeSemantics: true,
      onTap: action.onTap,
      child: InkWell(
        onTap: action.onTap,
        borderRadius: BorderRadius.circular(_tokens.radiusCard + 4),
        child: ConstrainedBox(
          constraints: const BoxConstraints(minHeight: _tileMinHeight),
          child: SoftCard(
            padding: EdgeInsets.symmetric(
              horizontal: spacing.hairline,
              vertical: spacing.s1 + spacing.hairline,
            ),
            child: Column(
              mainAxisAlignment: MainAxisAlignment.center,
              children: [
                DecoratedBox(
                  decoration: BoxDecoration(
                    color: action.fill,
                    borderRadius: BorderRadius.circular(spacing.s1 + 4),
                  ),
                  child: SizedBox(
                    width: _iconBox,
                    height: _iconBox,
                    child: Icon(action.icon, color: action.iconColor),
                  ),
                ),
                SizedBox(height: spacing.s1),
                Text(
                  action.title,
                  textAlign: TextAlign.center,
                  style: TextStyle(
                    color: _tokens.ink,
                    fontWeight: FontWeight.w800,
                    fontSize: _tokens.type.bodySmall,
                  ),
                ),
                Text(
                  action.subtitle,
                  textAlign: TextAlign.center,
                  maxLines: 2,
                  style: TextStyle(
                    color: _tokens.slateLight,
                    fontSize: _tokens.type.caption,
                  ),
                ),
              ],
            ),
          ),
        ),
      ),
    );
  }
}
