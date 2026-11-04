import 'package:flutter/widgets.dart';

const Duration _chartAnimation = Duration(milliseconds: 150);

/// How long a chart animates when its data changes: no animation at all when
/// the person has asked their device to reduce motion.
Duration chartAnimationDuration(BuildContext context) =>
    MediaQuery.disableAnimationsOf(context) ? Duration.zero : _chartAnimation;
