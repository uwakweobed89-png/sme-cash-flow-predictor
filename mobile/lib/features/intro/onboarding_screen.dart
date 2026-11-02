import 'package:flutter/material.dart';
import 'package:solvix/core/theme/tokens.dart';
import 'package:solvix/features/intro/onboarding_slides.dart';
import 'package:solvix/shared/dot_grid.dart';
import 'package:solvix/shared/hard_widgets.dart';
import 'package:solvix/shared/solvix_monogram.dart';

const AppTokens _tokens = AppTokens.light;
const Duration _slideDuration = Duration(milliseconds: 500);
const Curve _slideCurve = Cubic(0.22, 1, 0.36, 1);
const double _imageRadius = 24;
const double _buttonRadius = 16;

/// How far a slide that is not in view sits back, as a share of its size and
/// of its opacity. A slide grows to full size as it slides into view.
const double _sitBackScale = 0.1;
const double _sitBackOpacity = 0.6;

/// The picture on a slide that is not in view rests at this share of its
/// size. When its slide arrives it grows to full size with a small bounce.
const double _restingImageScale = 0.7;
const Duration _imagePopDuration = Duration(milliseconds: 700);

/// Three swipeable slides on the paper background, ending at sign-in.
/// [onFinish] runs for the skip link and for the last button.
class OnboardingScreen extends StatefulWidget {
  const OnboardingScreen({required this.onFinish, super.key});

  final VoidCallback onFinish;

  @override
  State<OnboardingScreen> createState() => _OnboardingScreenState();
}

class _OnboardingScreenState extends State<OnboardingScreen> {
  final PageController _controller = PageController();
  int _index = 0;

  bool get _isLast => _index == onboardingSlides.length - 1;

  @override
  void dispose() {
    _controller.dispose();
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

  Widget _divider() => Divider(
    color: _tokens.ink.withValues(alpha: 0.1),
    thickness: 2,
    height: 2,
  );

  @override
  Widget build(BuildContext context) {
    final spacing = _tokens.spacing;
    return Scaffold(
      body: DotGrid(
        child: SafeArea(
          child: Center(
            child: ConstrainedBox(
              constraints: const BoxConstraints(maxWidth: 480),
              child: Padding(
                padding: EdgeInsets.all(spacing.s2),
                child: Column(
                  children: [
                    const Align(
                      alignment: Alignment.centerLeft,
                      child: _BrandChip(),
                    ),
                    SizedBox(height: spacing.s1),
                    _divider(),
                    Expanded(
                      child: PageView.builder(
                        controller: _controller,
                        itemCount: onboardingSlides.length,
                        onPageChanged: (value) =>
                            setState(() => _index = value),
                        itemBuilder: (context, position) => _SlideView(
                          slide: onboardingSlides[position],
                          position: position,
                          active: position == _index,
                          controller: _controller,
                        ),
                      ),
                    ),
                    _divider(),
                    SizedBox(height: spacing.s2),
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
                    SizedBox(height: spacing.s2),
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
                    // Skip is a button under Next. On the last slide the
                    // green button already finishes, so Skip makes way and
                    // keeps its space.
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
          ),
        ),
      ),
    );
  }
}

class _BrandChip extends StatelessWidget {
  const _BrandChip();

  @override
  Widget build(BuildContext context) {
    final spacing = _tokens.spacing;
    return DecoratedBox(
      decoration: BoxDecoration(
        color: _tokens.card,
        borderRadius: BorderRadius.circular(12),
        border: Border.all(color: _tokens.ink, width: _tokens.outline),
        boxShadow: _tokens.shadows.hard(_tokens.ink, _tokens.shadows.small),
      ),
      child: Padding(
        padding: EdgeInsets.symmetric(
          horizontal: spacing.s1,
          vertical: spacing.hairline + 2,
        ),
        child: Row(
          mainAxisSize: MainAxisSize.min,
          children: [
            const SolvixMonogram(size: 28),
            SizedBox(width: spacing.s1),
            const Text(
              'Solvix',
              style: TextStyle(fontWeight: FontWeight.w900, fontSize: 16),
            ),
          ],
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
  });

  final bool active;

  final OnboardingSlide slide;
  final int position;
  final PageController controller;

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
    // The scale and the fade follow the swipe itself, so the picture zooms
    // in as its slide arrives.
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
      child: SingleChildScrollView(
        padding: EdgeInsets.symmetric(vertical: spacing.s2),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            DecoratedBox(
              decoration: BoxDecoration(
                color: _tokens.card,
                borderRadius: BorderRadius.circular(_imageRadius),
                border: Border.all(color: _tokens.ink, width: _tokens.outline),
                boxShadow: _tokens.shadows.hard(
                  _tokens.ink,
                  _tokens.shadows.card + 1,
                ),
              ),
              child: Stack(
                children: [
                  Padding(
                    padding: EdgeInsets.all(spacing.s1 + spacing.hairline),
                    child: AspectRatio(
                      aspectRatio: 4 / 3.5,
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
                              style: const TextStyle(
                                fontWeight: FontWeight.w800,
                              ),
                            ),
                          ),
                        ),
                      ),
                    ),
                  ),
                  Positioned(
                    top: spacing.s1 + spacing.hairline,
                    left: spacing.s1 + spacing.hairline,
                    child: _Badge(label: slide.badge, color: slide.badgeColor),
                  ),
                ],
              ),
            ),
            SizedBox(height: spacing.s3),
            Text(
              slide.title,
              style: Theme.of(context).textTheme.headlineMedium
                  ?.copyWith(fontWeight: FontWeight.w900, height: 1.2),
            ),
            SizedBox(height: spacing.s1),
            Text(
              slide.subtitle,
              style: TextStyle(
                color: _tokens.slate,
                fontSize: 15,
                height: 1.5,
                fontWeight: FontWeight.w500,
              ),
            ),
          ],
        ),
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
