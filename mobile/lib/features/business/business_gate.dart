import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:solvix/core/api/api_client.dart';
import 'package:solvix/core/theme/tokens.dart';
import 'package:solvix/features/business/business.dart';
import 'package:solvix/features/business/business_providers.dart';
import 'package:solvix/shared/async_view.dart';
import 'package:solvix/shared/hard_widgets.dart';

const AppTokens _tokens = AppTokens.light;
const int _businessCap = 10;

/// Waits for the business list. With at least one business it builds
/// [builder] for the selected one; with none it offers the demo business.
class BusinessGate extends ConsumerWidget {
  const BusinessGate({required this.builder, super.key});

  final Widget Function(BuildContext context, Business business) builder;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final businesses = ref.watch(businessesProvider);
    return AsyncView<List<Business>>(
      value: businesses,
      onRetry: () => ref.invalidate(businessesProvider),
      ready: (list) {
        final selected = ref.watch(selectedBusinessProvider);
        if (list.isEmpty || selected == null) return const NoBusinessView();
        return builder(context, selected);
      },
    );
  }
}

/// The empty state: no business yet, with one action that builds the demo.
class NoBusinessView extends ConsumerStatefulWidget {
  const NoBusinessView({super.key});

  @override
  ConsumerState<NoBusinessView> createState() => _NoBusinessViewState();
}

class _NoBusinessViewState extends ConsumerState<NoBusinessView> {
  bool _busy = false;
  String? _error;

  Future<void> _createDemo() async {
    if (_busy) return;
    setState(() {
      _busy = true;
      _error = null;
    });
    // The container outlives this widget, so the answer can still be applied
    // after the user has left the screen.
    final container = ProviderScope.containerOf(context);
    try {
      final business = await container
          .read(businessRepositoryProvider)
          .createDemoBusiness();
      container.read(selectedBusinessIdProvider.notifier).select(business.id);
      container.invalidate(businessesProvider);
    } on ApiException catch (error) {
      if (mounted) setState(() => _error = demoBusinessErrorMessage(error));
    } on NetworkException {
      if (mounted) setState(() => _error = NetworkException.message);
    } finally {
      if (mounted) setState(() => _busy = false);
    }
  }

  @override
  Widget build(BuildContext context) {
    final spacing = _tokens.spacing;
    return Center(
      child: SingleChildScrollView(
        padding: EdgeInsets.all(spacing.s3),
        child: ConstrainedBox(
          constraints: const BoxConstraints(maxWidth: 420),
          child: HardCard(
            padding: EdgeInsets.all(spacing.s3),
            child: Column(
              mainAxisSize: MainAxisSize.min,
              crossAxisAlignment: CrossAxisAlignment.stretch,
              children: [
                Text(
                  'No business yet',
                  style: Theme.of(context).textTheme.headlineSmall
                      ?.copyWith(fontWeight: FontWeight.w900),
                ),
                SizedBox(height: spacing.s1),
                Text(
                  'Try the demo business to explore Solvix with sample data. '
                  'The numbers in it are generated, not real.',
                  style: TextStyle(
                    color: _tokens.slate,
                    fontSize: 16,
                    height: 1.5,
                  ),
                ),
                if (_error != null) ...[
                  SizedBox(height: spacing.s2),
                  Semantics(
                    liveRegion: true,
                    child: DecoratedBox(
                      decoration: BoxDecoration(
                        color: _tokens.pinkTint,
                        borderRadius: BorderRadius.circular(_tokens.radiusCard),
                        border: Border.all(
                          color: _tokens.ink,
                          width: _tokens.outline,
                        ),
                      ),
                      child: Padding(
                        padding: EdgeInsets.all(spacing.s1 + spacing.hairline),
                        child: Text(
                          _error!,
                          style: const TextStyle(
                            fontWeight: FontWeight.w700,
                            color: Color(0xFF881337),
                          ),
                        ),
                      ),
                    ),
                  ),
                ],
                SizedBox(height: spacing.s3),
                HardButton(
                  key: const Key('demo-business-button'),
                  label: _busy
                      ? 'Creating the demo business'
                      : 'Try the demo business',
                  variant: HardButtonVariant.highlight,
                  onPressed: _busy ? null : _createDemo,
                ),
              ],
            ),
          ),
        ),
      ),
    );
  }
}

/// Fixed wording only: nothing from the server body is shown.
String demoBusinessErrorMessage(ApiException error) {
  if (error.status == 422) {
    return 'You have reached the limit of $_businessCap businesses.';
  }
  if (error.isRateLimited) {
    final wait = error.retryAfter;
    if (wait == null) return 'Try again in a moment.';
    final seconds = (wait.inMilliseconds / 1000).ceil().clamp(1, 3600);
    return seconds == 1
        ? 'Try again in 1 second.'
        : 'Try again in $seconds seconds.';
  }
  return 'Could not create the demo business. Try again.';
}
