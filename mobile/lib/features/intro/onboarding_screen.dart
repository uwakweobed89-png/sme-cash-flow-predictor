import 'dart:math' as math;

import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:solvix/core/theme/tokens.dart';
import 'package:solvix/features/intro/onboarding_slides.dart';
import 'package:solvix/features/intro/splash_shapes.dart';
import 'package:solvix/shared/dot_grid.dart';
import 'package:solvix/shared/hard_widgets.dart';

const AppTokens _tokens = AppTokens.light;
const Duration _slideDuration = Duration(milliseconds: 500);
const Curve _slideCurve = Cubic(0.22, 1, 0.36, 1);
const Duration _floatPeriod = Duration(milliseconds: 3200);
const double _stageCorner = 36;
const double _buttonRadius = 16;

/// The least height the picture stage keeps before the slide scrolls.
const double _stageMinHeight = 240;

/// Every slide's text block is at least this tall (two title lines and three
/// subtitle lines), so the stage ends at the same place on every slide.
const double _titleMinHeight = 30 * 1.25 * 2;
const double _subtitleMinHeight = 16 * 1.5 * 3;

/// How far a slide that is not in view sits back, as a share of its size and
/// of its opacity. A slide grows to full size as it slides into view.
const double _sitBackScale = 0.05;
const double _sitBackOpacity = 0.6;

/// The picture on a slide that is not in view rests at this share of its
/// size. When its slide arrives it grows to full size with a small bounce.
const double _restingImageScale = 0.7;
const Duration _imagePopDuration = Duration(milliseconds: 700);

/// Three swipeable slides, ending at sign-in. The picture stage runs edge to
/// edge under the status bar; the buttons sit in a bar at the bottom, in
/// reach of a thumb. [onFinish] runs for Skip and for the last button.
class OnboardingScreen extends StatefulWidget {
  const OnboardingScreen({required this.onFinish, super.key});

  final VoidCallback onFinish;

  @override
  State<OnboardingScreen> createState() => _OnboardingScreenState();
}

class _OnboardingScreenState extends State<OnboardingScreen>
    with SingleTickerProviderStateMixin {
  final PageController _controller = PageController();
  late final AnimationController _float = AnimationController(
    vsync: this,
    duration: _floatPeriod,
  );
  int _index = 0;

  bool get _isLast => _index == onboardingSlides.length - 1;

  @override
  void didChangeDependencies() {
    super.didChangeDependencies();
    if (MediaQuery.disableAnimationsOf(context)) {
      _float.stop();
    } else if (!_float.isAnimating) {
      _float.repeat();
    }
  }

  @override
  void dispose() {
    _controller.dispose();
    _float.dispose();
    super.dispose();
  }

  Duration _duration(BuildContext context) =>
      MediaQuery.disableAnimationsOf(context) ? Duration.zero : _slideDuration;

  void _go(int page) {
    _controller.animateToPage(
      page,
      duration: _duration(context),
      curve: _slideCurve,
    );
  }

  @override
  Widget build(BuildContext context) {
    final spacing = _tokens.spacing;
    return AnnotatedRegion<SystemUiOverlayStyle>(
      value: SystemUiOverlayStyle.dark.copyWith(
        statusBarColor: Colors.transparent,
      ),
      child: Scaffold(
        body: DotGrid(
          child: Center(
            child: ConstrainedBox(
              constraints: const BoxConstraints(maxWidth: 480),
              child: Column(
                children: [
                  Expanded(
                    child: PageView.builder(
                      controller: _controller,
                      itemCount: onboardingSlides.length,
                      onPageChanged: (value) => setState(() => _index = value),
                      itemBuilder: (context, position) => _SlideView(
                        slide: onboardingSlides[position],
                        position: position,
                        active: position == _index,
                        controller: _controller,
                        float: _float,
                      ),
                    ),
                  ),
                  SafeArea(
                    top: false,
                    child: Padding(
                      padding: EdgeInsets.fromLTRB(
                        spacing.s2 + spacing.hairline,
                        spacing.s1,
                        spacing.s2 + spacing.hairline,
                        spacing.s1,
                      ),
                      child: Column(
                        mainAxisSize: MainAxisSize.min,
                        children: [
                          Row(
                            mainAxisAlignment: MainAxisAlignment.spaceBetween,
                            children: [
                              _Dots(
                                count: onboardingSlides.length,
                                index: _index,
                                onSelect: _go,
                              ),
                              Text(
                                '${_index + 1} / ${onboardingSlides.length}',
                                style: TextStyle(
                                  fontFamily: _tokens.type.figureFamily,
                                  fontWeight: FontWeight.w800,
                                  color: _tokens.slate,
                                ),
                              ),
                            ],
                          ),
                          SizedBox(height: spacing.s1 + spacing.hairline),
                          Row(
                            children: [
                              if (_index > 0) ...[
                                HardButton(
                                  label: 'Back',
                                  variant: HardButtonVariant.secondary,
                                  leadingIcon: Icons.arrow_back,
                                  radius: _buttonRadius,
                                  shadowOffset: _tokens.shadows.card,
                                  onPressed: () => _go(_index - 1),
                                ),
                                SizedBox(width: spacing.s1),
                              ],
                              Expanded(
                                child: HardButton(
                                  key: const Key('onboarding-next'),
                                  label: _isLast
                                      ? 'Get started and sign in'
                                      : 'Next step',
                                  variant: _isLast
                                      ? HardButtonVariant.leaf
                                      : HardButtonVariant.sky,
                                  trailingIcon: Icons.arrow_forward,
                                  radius: _buttonRadius,
                                  shadowOffset: _tokens.shadows.card,
                                  onPressed: _isLast
                                      ? widget.onFinish
                                      : () => _go(_index + 1),
                                ),
                              ),
                            ],
                          ),
                          SizedBox(height: spacing.s1),
                          // Skip is a button under Next. On the last slide
                          // the green button already finishes, so Skip makes
                          // way and keeps its space.
                          SizedBox(
                            height: spacing.s6 + spacing.hairline,
                            child: _isLast
                                ? null
                                : Row(
                                    children: [
                                      Expanded(
                                        child: HardButton(
                                          key: const Key('onboarding-skip'),
                                          label: 'Skip',
                                          variant: HardButtonVariant.secondary,
                                          radius: _buttonRadius,
                                          shadowOffset: _tokens.shadows.card,
                                          onPressed: widget.onFinish,
                                        ),
                                      ),
                                    ],
                                  ),
                          ),
                        ],
                      ),
                    ),
                  ),
                ],
              ),
            ),
          ),
        ),
      ),
    );
  }
}

class _SlideView extends StatelessWidget {
  const _SlideView({
    required this.slide,
    required this.position,
    required this.active,
    required this.controller,
    required this.float,
  });

  final OnboardingSlide slide;
  final int position;
  final bool active;
  final PageController controller;
  final Animation<double> float;

  /// How far this slide is from being in view: 0 in view, 1 a full page away.
  double _distance() {
    final hasPage = controller.hasClients && controller.position.haveDimensions;
    final page = hasPage
        ? controller.page ?? 0.0
        : controller.initialPage.toDouble();
    return (page - position).abs().clamp(0.0, 1.0);
  }

  @override
  Widget build(BuildContext context) {
    final spacing = _tokens.spacing;
    return LayoutBuilder(
      builder: (context, constraints) {
        // The scale and the fade follow the swipe itself.
        return AnimatedBuilder(
          animation: controller,
          builder: (context, child) {
            final distance = _distance();
            return Opacity(
              opacity: 1 - _sitBackOpacity * distance,
              child: Transform.scale(
                key: Key('onboarding-slide-$position'),
                scale: 1 - _sitBackScale * distance,
                child: child,
              ),
            );
          },
          // The stage takes whatever room the text and buttons leave, so the
          // text always sits right above the buttons. On a very short screen
          // the slide scrolls instead.
          child: SingleChildScrollView(
            child: ConstrainedBox(
              constraints: BoxConstraints(minHeight: constraints.maxHeight),
              child: IntrinsicHeight(
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    Expanded(
                      child: ConstrainedBox(
                        constraints: const BoxConstraints(
                          minHeight: _stageMinHeight,
                        ),
                        child: _Stage(
                          slide: slide,
                          position: position,
                          active: active,
                          float: float,
                        ),
                      ),
                    ),
                    Padding(
                      padding: EdgeInsets.fromLTRB(
                        spacing.s3,
                        spacing.s3,
                        spacing.s3,
                        spacing.s1,
                      ),
                      child: Column(
                        crossAxisAlignment: CrossAxisAlignment.start,
                        children: [
                          ConstrainedBox(
                            constraints: const BoxConstraints(
                              minHeight: _titleMinHeight,
                            ),
                            child: _Title(
                              title: slide.title,
                              highlight: slide.highlight,
                            ),
                          ),
                          SizedBox(height: spacing.s1),
                          ConstrainedBox(
                            constraints: const BoxConstraints(
                              minHeight: _subtitleMinHeight,
                            ),
                            child: Text(
                              slide.subtitle,
                              style: TextStyle(
                                color: _tokens.slate,
                                fontSize: 16,
                                height: 1.5,
                                fontWeight: FontWeight.w500,
                              ),
                            ),
                          ),
                        ],
                      ),
                    ),
                  ],
                ),
              ),
            ),
          ),
        );
      },
    );
  }
}

/// The picture on a tinted stage that runs edge to edge under the status
/// bar, with soft rounded bottom corners and no outline. The badge and two
/// floating shapes sit on it. It fills the height it is given.
class _Stage extends StatelessWidget {
  const _Stage({
    required this.slide,
    required this.position,
    required this.active,
    required this.float,
  });

  final OnboardingSlide slide;
  final int position;
  final bool active;
  final Animation<double> float;

  @override
  Widget build(BuildContext context) {
    final spacing = _tokens.spacing;
    final top = MediaQuery.paddingOf(context).top;
    const corner = Radius.circular(_stageCorner);
    final edges = stageEdges(position);
    return SizedBox.expand(
      child: Stack(
        clipBehavior: Clip.none,
        children: [
          // Wider than the screen by a little, so the tint always reaches the
          // edges.
          Positioned(
            left: -6,
            right: -6,
            top: -6,
            bottom: 0,
            child: DecoratedBox(
              key: Key('onboarding-stage-$position'),
              decoration: ShapeDecoration(
                gradient: LinearGradient(
                  colors: [
                    edges.$1,
                    slide.stageColor,
                    slide.stageColor,
                    edges.$2,
                  ],
                  stops: const [0, 0.3, 0.7, 1],
                ),
                shape: const RoundedRectangleBorder(
                  borderRadius: BorderRadius.vertical(bottom: corner),
                ),
              ),
              child: const ClipRRect(
                borderRadius: BorderRadius.vertical(bottom: corner),
                child: SizedBox.expand(child: _StageDots()),
              ),
            ),
          ),
          Positioned.fill(
            child: Padding(
              padding: EdgeInsets.fromLTRB(
                spacing.s2,
                top + spacing.s6,
                spacing.s2,
                spacing.s3,
              ),
              child: TweenAnimationBuilder<double>(
                tween: Tween<double>(
                  begin: _restingImageScale,
                  end: active ? 1.0 : _restingImageScale,
                ),
                duration: MediaQuery.disableAnimationsOf(context)
                    ? Duration.zero
                    : _imagePopDuration,
                curve: Curves.easeOutBack,
                builder: (context, scale, child) => Transform.scale(
                  key: Key('onboarding-image-$position'),
                  scale: scale,
                  child: child,
                ),
                child: Image.asset(
                  slide.image,
                  fit: BoxFit.contain,
                  semanticLabel: slide.imageDescription,
                  errorBuilder: (context, error, stack) => Center(
                    child: Text(
                      slide.title,
                      style: const TextStyle(fontWeight: FontWeight.w800),
                    ),
                  ),
                ),
              ),
            ),
          ),
          Positioned(
            top: top + spacing.s2,
            left: spacing.s3,
            child: _Badge(label: slide.badge, color: slide.badgeColor),
          ),
          Positioned(
            top: top + spacing.s6 + spacing.s1,
            right: spacing.s3,
            child: _Floating(
              shapeKey: Key('onboarding-accent-$position-0'),
              kind: slide.accents[0],
              float: float,
              phase: 0,
              scale: 1.5,
            ),
          ),
          Positioned(
            bottom: spacing.s4,
            left: spacing.s3,
            child: _Floating(
              shapeKey: Key('onboarding-accent-$position-1'),
              kind: slide.accents[1],
              float: float,
              phase: 0.5,
              scale: 1.4,
            ),
          ),
        ],
      ),
    );
  }
}

/// A faint dot pattern on the stage, like the page behind it.
class _StageDots extends StatelessWidget {
  const _StageDots();

  @override
  Widget build(BuildContext context) {
    return const CustomPaint(painter: _StageDotsPainter());
  }
}

class _StageDotsPainter extends CustomPainter {
  const _StageDotsPainter();

  @override
  void paint(Canvas canvas, Size size) {
    final paint = Paint()..color = _tokens.ink.withValues(alpha: 0.06);
    for (var y = 8.0; y < size.height; y += 16) {
      for (var x = 8.0; x < size.width; x += 16) {
        canvas.drawCircle(Offset(x, y), 0.9, paint);
      }
    }
  }

  @override
  bool shouldRepaint(covariant CustomPainter oldDelegate) => false;
}

/// A small shape that bobs gently on the float loop.
class _Floating extends StatelessWidget {
  const _Floating({
    required this.shapeKey,
    required this.kind,
    required this.float,
    required this.phase,
    required this.scale,
  });

  /// Put on the shape itself, so its position shows the bobbing.
  final Key shapeKey;
  final ShardKind kind;
  final Animation<double> float;
  final double phase;
  final double scale;

  @override
  Widget build(BuildContext context) {
    return AnimatedBuilder(
      animation: float,
      builder: (context, child) {
        final wave = math.sin((float.value + phase) * 2 * math.pi);
        return Transform.translate(
          offset: Offset(0, wave * 6),
          child: Transform.rotate(angle: wave * 0.12, child: child),
        );
      },
      child: Transform.scale(
        scale: scale,
        child: ShardShape(key: shapeKey, kind: kind),
      ),
    );
  }
}

/// The title, with the key phrase on a yellow marker.
class _Title extends StatelessWidget {
  const _Title({required this.title, required this.highlight});

  final String title;
  final String highlight;

  @override
  Widget build(BuildContext context) {
    final base = Theme.of(context).textTheme.headlineMedium
        ?.copyWith(fontSize: 30, fontWeight: FontWeight.w900, height: 1.25);
    final at = title.indexOf(highlight);
    if (highlight.isEmpty || at < 0) return Text(title, style: base);
    return Text.rich(
      TextSpan(
        style: base,
        children: [
          TextSpan(text: title.substring(0, at)),
          TextSpan(
            text: highlight,
            style: TextStyle(backgroundColor: _tokens.yellow),
          ),
          TextSpan(text: title.substring(at + highlight.length)),
        ],
      ),
    );
  }
}

class _Badge extends StatelessWidget {
  const _Badge({required this.label, required this.color});

  final String label;
  final Color color;

  @override
  Widget build(BuildContext context) {
    return DecoratedBox(
      decoration: BoxDecoration(
        color: color,
        borderRadius: BorderRadius.circular(12),
        border: Border.all(color: _tokens.ink, width: _tokens.outline),
        boxShadow: _tokens.shadows.hard(_tokens.ink, _tokens.shadows.small),
      ),
      child: Padding(
        padding: EdgeInsets.symmetric(
          horizontal: _tokens.spacing.s1 + _tokens.spacing.hairline,
          vertical: _tokens.spacing.hairline,
        ),
        child: Text(
          label,
          style: const TextStyle(fontWeight: FontWeight.w900, fontSize: 12),
        ),
      ),
    );
  }
}

/// The recessed pill track with a yellow pill for the slide in view. Each
/// dot goes to its slide when tapped.
class _Dots extends StatelessWidget {
  const _Dots({
    required this.count,
    required this.index,
    required this.onSelect,
  });

  final int count;
  final int index;
  final void Function(int page) onSelect;

  @override
  Widget build(BuildContext context) {
    final duration = MediaQuery.disableAnimationsOf(context)
        ? Duration.zero
        : const Duration(milliseconds: 300);
    return Semantics(
      label: 'Slide ${index + 1} of $count',
      child: DecoratedBox(
        decoration: BoxDecoration(
          color: _tokens.tan,
          borderRadius: BorderRadius.circular(999),
          border: Border.all(color: _tokens.ink, width: _tokens.outline),
        ),
        child: Padding(
          padding: EdgeInsets.all(_tokens.spacing.s1 - 2),
          child: Row(
            mainAxisSize: MainAxisSize.min,
            children: [
              for (var position = 0; position < count; position++)
                GestureDetector(
                  behavior: HitTestBehavior.opaque,
                  onTap: () => onSelect(position),
                  child: Padding(
                    padding: EdgeInsets.symmetric(
                      horizontal: _tokens.spacing.hairline / 2,
                      vertical: _tokens.spacing.hairline,
                    ),
                    child: AnimatedContainer(
                      key: Key('onboarding-dot-$position'),
                      duration: duration,
                      curve: Curves.easeOutBack,
                      width: position == index ? 32 : 14,
                      height: 14,
                      decoration: BoxDecoration(
                        color: position == index
                            ? _tokens.yellowSoft
                            : _tokens.card,
                        borderRadius: BorderRadius.circular(999),
                        border: Border.all(
                          color: _tokens.ink.withValues(
                            alpha: position == index ? 1 : 0.6,
                          ),
                          width: position == index ? 2 : 1,
                        ),
                        boxShadow: position == index
                            ? _tokens.shadows.hard(_tokens.ink, 1.5)
                            : null,
                      ),
                    ),
                  ),
                ),
            ],
          ),
        ),
      ),
    );
  }
}
