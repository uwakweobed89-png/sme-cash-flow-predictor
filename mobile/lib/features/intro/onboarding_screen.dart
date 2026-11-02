import 'package:flutter/material.dart';
import 'package:solvix/core/theme/tokens.dart';
import 'package:solvix/features/intro/onboarding_slides.dart';
import 'package:solvix/shared/dot_grid.dart';
import 'package:solvix/shared/hard_widgets.dart';
import 'package:solvix/shared/solvix_monogram.dart';

const AppTokens _tokens = AppTokens.light;
const Duration _slideDuration = Duration(milliseconds: 500);
const Curve _slideCurve = Cubic(0.22, 1, 0.36, 1);
const double _panelRadius = 40;
const double _panelOutline = 3;
const double _imageRadius = 24;
const double _buttonRadius = 16;

/// Three swipeable slides inside the prototype's big rounded panel, ending
/// at sign-in. [onFinish] runs for Skip and for the last button.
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
                child: DecoratedBox(
                  decoration: BoxDecoration(
                    color: _tokens.paper,
                    borderRadius: BorderRadius.circular(_panelRadius),
                    border: Border.all(
                      color: _tokens.ink,
                      width: _panelOutline,
                    ),
                    boxShadow: _tokens.shadows.hard(
                      _tokens.ink,
                      _tokens.shadows.panel,
                    ),
                  ),
                  child: Padding(
                    padding: EdgeInsets.all(spacing.s2),
                    child: Column(
                      children: [
                        _Header(onSkip: widget.onFinish),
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
                              active: position == _index,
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
                      ],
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

class _Header extends StatelessWidget {
  const _Header({required this.onSkip});

  final VoidCallback onSkip;

  @override
  Widget build(BuildContext context) {
    final spacing = _tokens.spacing;
    return Row(
      children: [
        // The chip gives way before the Skip pill does, so a narrow phone or
        // a large text size never overflows the header.
        Flexible(
          child: DecoratedBox(
            decoration: BoxDecoration(
              color: _tokens.card,
              borderRadius: BorderRadius.circular(12),
              border: Border.all(color: _tokens.ink, width: _tokens.outline),
              boxShadow: _tokens.shadows.hard(
                _tokens.ink,
                _tokens.shadows.small,
              ),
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
                  const Flexible(
                    child: Text(
                      'Solvix',
                      maxLines: 1,
                      overflow: TextOverflow.ellipsis,
                      style: TextStyle(
                        fontWeight: FontWeight.w900,
                        fontSize: 14,
                      ),
                    ),
                  ),
                  SizedBox(width: spacing.hairline),
                  Flexible(
                    child: Text(
                      '· Tour',
                      maxLines: 1,
                      softWrap: false,
                      overflow: TextOverflow.clip,
                      style: TextStyle(
                        color: _tokens.slate,
                        fontWeight: FontWeight.w700,
                        fontSize: 12,
                      ),
                    ),
                  ),
                ],
              ),
            ),
          ),
        ),
        SizedBox(width: spacing.s1),
        HardButton(
          label: 'Skip',
          variant: HardButtonVariant.secondary,
          trailingIcon: Icons.arrow_forward,
          radius: 999,
          onPressed: onSkip,
        ),
      ],
    );
  }
}

class _SlideView extends StatelessWidget {
  const _SlideView({required this.slide, required this.active});

  final OnboardingSlide slide;
  final bool active;

  @override
  Widget build(BuildContext context) {
    final spacing = _tokens.spacing;
    final reduceMotion = MediaQuery.disableAnimationsOf(context);
    final duration = reduceMotion ? Duration.zero : _slideDuration;
    // The slide in view is full size; its neighbours sit back, as in the
    // prototype.
    return AnimatedScale(
      scale: active ? 1 : 0.95,
      duration: duration,
      curve: _slideCurve,
      child: AnimatedOpacity(
        opacity: active ? 1 : 0.5,
        duration: duration,
        curve: _slideCurve,
        child: SingleChildScrollView(
          padding: EdgeInsets.symmetric(vertical: spacing.s2),
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              DecoratedBox(
                decoration: BoxDecoration(
                  color: _tokens.card,
                  borderRadius: BorderRadius.circular(_imageRadius),
                  border: Border.all(
                    color: _tokens.ink,
                    width: _tokens.outline,
                  ),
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
                    Positioned(
                      top: spacing.s1 + spacing.hairline,
                      left: spacing.s1 + spacing.hairline,
                      child: _Badge(
                        label: slide.badge,
                        color: slide.badgeColor,
                      ),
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
