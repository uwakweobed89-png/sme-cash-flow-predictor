import 'package:flutter/material.dart';
import 'package:solvix/core/theme/tokens.dart';
import 'package:solvix/features/intro/onboarding_slides.dart';
import 'package:solvix/shared/dot_grid.dart';
import 'package:solvix/shared/hard_widgets.dart';
import 'package:solvix/shared/solvix_monogram.dart';

const AppTokens _tokens = AppTokens.light;
const Duration _slideDuration = Duration(milliseconds: 400);

/// Three swipeable slides ending at sign-in. [onFinish] runs for Skip and
/// for the last button.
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
      curve: Curves.easeOutCubic,
    );
  }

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
                    Row(
                      children: [
                        const SolvixMonogram(size: 36),
                        SizedBox(width: spacing.s1),
                        const Text(
                          'Solvix',
                          style: TextStyle(
                            fontWeight: FontWeight.w900,
                            fontSize: 20,
                          ),
                        ),
                        const Spacer(),
                        HardButton(
                          label: 'Skip',
                          variant: HardButtonVariant.secondary,
                          trailingIcon: Icons.arrow_forward,
                          onPressed: widget.onFinish,
                        ),
                      ],
                    ),
                    Expanded(
                      child: PageView.builder(
                        controller: _controller,
                        itemCount: onboardingSlides.length,
                        onPageChanged: (value) =>
                            setState(() => _index = value),
                        itemBuilder: (context, position) =>
                            _SlideView(slide: onboardingSlides[position]),
                      ),
                    ),
                    Row(
                      mainAxisAlignment: MainAxisAlignment.spaceBetween,
                      children: [
                        _Dots(count: onboardingSlides.length, index: _index),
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
                            onPressed: () => _go(_index - 1),
                          ),
                          SizedBox(width: spacing.s1),
                        ],
                        Expanded(
                          child: HardButton(
                            key: const Key('onboarding-next'),
                            label: _isLast ? 'Get started' : 'Next',
                            variant: _isLast
                                ? HardButtonVariant.primary
                                : HardButtonVariant.highlight,
                            trailingIcon: Icons.arrow_forward,
                            onPressed: _isLast
                                ? widget.onFinish
                                : () => _go(_index + 1),
                          ),
                        ),
                      ],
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

class _SlideView extends StatelessWidget {
  const _SlideView({required this.slide});

  final OnboardingSlide slide;

  @override
  Widget build(BuildContext context) {
    final spacing = _tokens.spacing;
    return SingleChildScrollView(
      padding: EdgeInsets.symmetric(vertical: spacing.s2),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Stack(
            children: [
              HardCard(
                size: HardShadowSize.card,
                padding: EdgeInsets.all(spacing.s1),
                child: AspectRatio(
                  aspectRatio: 4 / 3.5,
                  child: ClipRRect(
                    borderRadius: BorderRadius.circular(_tokens.radiusCard),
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
                top: spacing.s2,
                left: spacing.s2,
                child: _Badge(label: slide.badge, color: slide.badgeColor),
              ),
            ],
          ),
          SizedBox(height: spacing.s3),
          Text(
            slide.title,
            style: Theme.of(context).textTheme.headlineSmall
                ?.copyWith(fontWeight: FontWeight.w900),
          ),
          SizedBox(height: spacing.s1),
          Text(
            slide.subtitle,
            style: TextStyle(color: _tokens.slate, fontSize: 16, height: 1.5),
          ),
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

class _Dots extends StatelessWidget {
  const _Dots({required this.count, required this.index});

  final int count;
  final int index;

  @override
  Widget build(BuildContext context) {
    return Semantics(
      label: 'Slide ${index + 1} of $count',
      child: ExcludeSemantics(
        child: DecoratedBox(
          decoration: BoxDecoration(
            color: _tokens.tan,
            borderRadius: BorderRadius.circular(999),
            border: Border.all(color: _tokens.ink, width: _tokens.outline),
          ),
          child: Padding(
            padding: EdgeInsets.all(_tokens.spacing.s1),
            child: Row(
              mainAxisSize: MainAxisSize.min,
              children: [
                for (var position = 0; position < count; position++)
                  Padding(
                    padding: EdgeInsets.symmetric(
                      horizontal: _tokens.spacing.hairline / 2,
                    ),
                    child: AnimatedContainer(
                      duration: MediaQuery.disableAnimationsOf(context)
                          ? Duration.zero
                          : const Duration(milliseconds: 200),
                      width: position == index ? 32 : 14,
                      height: 14,
                      decoration: BoxDecoration(
                        color: position == index
                            ? _tokens.yellowSoft
                            : _tokens.card,
                        borderRadius: BorderRadius.circular(999),
                        border: Border.all(
                          color: _tokens.ink,
                          width: position == index ? 2 : 1,
                        ),
                      ),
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
