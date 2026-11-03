import 'package:flutter/material.dart';
import 'package:solvix/core/theme/tokens.dart';

const AppTokens _tokens = AppTokens.light;

/// An on/off switch in the prototype's look: green when on, grey when off,
/// white knob, black outline. Without [onChanged] it is disabled.
class AppSwitch extends StatelessWidget {
  const AppSwitch({
    required this.value,
    required this.label,
    this.onChanged,
    super.key,
  });

  final bool value;

  /// Spoken name of the setting, for example "Danger zone alerts".
  final String label;
  final ValueChanged<bool>? onChanged;

  @override
  Widget build(BuildContext context) {
    return Semantics(
      label: label,
      child: Switch(
        value: value,
        onChanged: onChanged,
        thumbColor: const WidgetStatePropertyAll<Color>(Color(0xFFFFFFFF)),
        trackColor: WidgetStateProperty.resolveWith<Color>((states) {
          if (states.contains(WidgetState.disabled)) return _tokens.tan;
          return states.contains(WidgetState.selected)
              ? _tokens.leafStrong
              : _tokens.hairlineBorder;
        }),
        trackOutlineColor: WidgetStatePropertyAll<Color>(_tokens.ink),
        trackOutlineWidth: WidgetStatePropertyAll<double>(_tokens.outline),
      ),
    );
  }
}
