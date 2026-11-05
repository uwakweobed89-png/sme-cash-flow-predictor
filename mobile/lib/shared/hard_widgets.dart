import 'package:flutter/material.dart';
import 'package:solvix/core/theme/tokens.dart';

const AppTokens _tokens = AppTokens.light;

/// Which hard shadow a [HardCard] draws.
enum HardShadowSize { small, card, panel }

double _offsetFor(HardShadowSize size) => switch (size) {
  HardShadowSize.small => _tokens.shadows.small,
  HardShadowSize.card => _tokens.shadows.card,
  HardShadowSize.panel => _tokens.shadows.panel,
};

/// An outlined tile with a hard offset shadow, the app's signature surface.
class HardCard extends StatelessWidget {
  const HardCard({
    required this.child,
    this.size = HardShadowSize.card,
    this.padding,
    this.fill,
    super.key,
  });

  final Widget child;
  final HardShadowSize size;
  final EdgeInsetsGeometry? padding;

  /// Overrides the white fill, for example with a pale tint.
  final Color? fill;

  @override
  Widget build(BuildContext context) {
    return DecoratedBox(
      key: const Key('hard-surface'),
      decoration: BoxDecoration(
        color: fill ?? _tokens.card,
        borderRadius: BorderRadius.circular(_tokens.radiusCard),
        border: Border.all(color: _tokens.ink, width: _tokens.outline),
        boxShadow: _tokens.shadows.hard(_tokens.ink, _offsetFor(size)),
      ),
      child: Padding(
        padding: padding ?? EdgeInsets.all(_tokens.spacing.s2),
        child: child,
      ),
    );
  }
}

/// Visual weight of a [HardButton].
enum HardButtonVariant {
  primary,
  secondary,

  /// Soft yellow, the prototype's main call to action on light screens.
  highlight,

  /// Tan, for a quieter second action.
  neutral,

  /// Light blue, the prototype's "next" action.
  sky,

  /// Light green, the prototype's final "go" action.
  leaf,
}

/// A button that presses down onto its shadow, as in the prototype.
///
/// Pass a null [onPressed] to disable it. Hover, focus, pressed and disabled
/// states each look different. With reduced motion on, the pressed look
/// applies instantly.
class HardButton extends StatefulWidget {
  const HardButton({
    required this.label,
    required this.onPressed,
    this.variant = HardButtonVariant.primary,
    this.leadingIcon,
    this.trailingIcon,
    this.radius,
    this.shadowOffset,
    super.key,
  });

  /// Corner radius. Defaults to the control radius.
  final double? radius;

  /// Hard shadow size. Defaults to the small shadow.
  final double? shadowOffset;

  final IconData? leadingIcon;
  final IconData? trailingIcon;
  final String label;
  final VoidCallback? onPressed;
  final HardButtonVariant variant;

  @override
  State<HardButton> createState() => _HardButtonState();
}

class _HardButtonState extends State<HardButton> {
  bool _pressed = false;
  bool _hovered = false;
  bool _focused = false;
  final FocusNode _focusNode = FocusNode(debugLabel: 'HardButton');

  @override
  void dispose() {
    _focusNode.dispose();
    super.dispose();
  }

  bool get _enabled => widget.onPressed != null;

  Color get _fill {
    if (!_enabled) return _tokens.tan;
    if (_pressed) return _tokens.yellow;
    final primary = widget.variant == HardButtonVariant.primary;
    switch (widget.variant) {
      case HardButtonVariant.highlight:
        return _hovered ? _tokens.yellow : _tokens.yellowSoft;
      case HardButtonVariant.neutral:
        return _hovered ? _tokens.yellowSoft : _tokens.tan;
      case HardButtonVariant.sky:
        return _hovered ? _tokens.skyStrong : _tokens.sky;
      case HardButtonVariant.leaf:
        return _hovered ? _tokens.leafStrong : _tokens.leaf;
      case HardButtonVariant.primary:
      case HardButtonVariant.secondary:
        break;
    }
    if (_hovered) return primary ? _tokens.mint : _tokens.yellowSoft;
    return primary ? _tokens.emerald : _tokens.card;
  }

  Color get _labelColor {
    if (!_enabled) return _tokens.slate;
    final primary = widget.variant == HardButtonVariant.primary;
    if (primary && !_pressed && !_hovered) return _tokens.card;
    return _tokens.ink;
  }

  void _setPressed(bool value) {
    if (!_enabled || _pressed == value) return;
    setState(() => _pressed = value);
  }

  @override
  Widget build(BuildContext context) {
    final offset = widget.shadowOffset ?? _tokens.shadows.small;
    final reduceMotion = MediaQuery.disableAnimationsOf(context);
    final duration = reduceMotion
        ? Duration.zero
        : const Duration(milliseconds: 90);
    final down = _pressed && _enabled;
    final borderColor = _focused
        ? _tokens.sapphire
        : (_enabled ? _tokens.ink : _tokens.ink.withValues(alpha: 0.5));
    final borderWidth = _focused ? _tokens.outline + 1 : _tokens.outline;

    return Semantics(
      container: true,
      button: true,
      enabled: _enabled,
      focusable: _enabled,
      focused: _focused,
      label: widget.label,
      excludeSemantics: true,
      onTap: widget.onPressed,
      onFocus: _enabled ? _focusNode.requestFocus : null,
      child: FocusableActionDetector(
        enabled: _enabled,
        focusNode: _focusNode,
        mouseCursor: _enabled
            ? SystemMouseCursors.click
            : SystemMouseCursors.basic,
        onShowHoverHighlight: (value) => setState(() => _hovered = value),
        onShowFocusHighlight: (value) => setState(() => _focused = value),
        actions: <Type, Action<Intent>>{
          ActivateIntent: CallbackAction<ActivateIntent>(
            onInvoke: (_) {
              widget.onPressed?.call();
              return null;
            },
          ),
        },
        child: GestureDetector(
          behavior: HitTestBehavior.opaque,
          onTapDown: (_) => _setPressed(true),
          onTapUp: (_) => _setPressed(false),
          onTapCancel: () => _setPressed(false),
          onTap: widget.onPressed,
          child: Padding(
            padding: EdgeInsets.only(right: offset, bottom: offset),
            child: AnimatedContainer(
              duration: duration,
              transform: Matrix4.translationValues(
                down ? offset : 0,
                down ? offset : 0,
                0,
              ),
              child: DecoratedBox(
                key: const Key('hard-surface'),
                decoration: BoxDecoration(
                  color: _fill,
                  borderRadius: BorderRadius.circular(
                    widget.radius ?? _tokens.radiusControl,
                  ),
                  border: Border.all(color: borderColor, width: borderWidth),
                  boxShadow: down || !_enabled
                      ? const <BoxShadow>[]
                      : _tokens.shadows.hard(_tokens.ink, offset),
                ),
                child: ConstrainedBox(
                  constraints: BoxConstraints(minHeight: _tokens.spacing.s6),
                  child: Padding(
                    padding: EdgeInsets.symmetric(
                      horizontal: _tokens.spacing.s3,
                      vertical: _tokens.spacing.s1,
                    ),
                    child: Center(
                      widthFactor: 1,
                      child: Row(
                        mainAxisSize: MainAxisSize.min,
                        mainAxisAlignment: MainAxisAlignment.center,
                        children: [
                          if (widget.leadingIcon != null) ...[
                            Icon(
                              widget.leadingIcon,
                              size: 20,
                              color: _labelColor,
                            ),
                            SizedBox(width: _tokens.spacing.s1),
                          ],
                          Flexible(
                            child: Text(
                              widget.label,
                              textAlign: TextAlign.center,
                              style: TextStyle(
                                fontFamily: _tokens.type.displayFamily,
                                fontSize: _tokens.type.body,
                                fontWeight: FontWeight.w800,
                                fontVariations: _tokens.type.variations(
                                  FontWeight.w800,
                                ),
                                color: _labelColor,
                              ),
                            ),
                          ),
                          if (widget.trailingIcon != null) ...[
                            SizedBox(width: _tokens.spacing.s1),
                            Icon(
                              widget.trailingIcon,
                              size: 20,
                              color: _labelColor,
                            ),
                          ],
                        ],
                      ),
                    ),
                  ),
                ),
              ),
            ),
          ),
        ),
      ),
    );
  }
}
