import 'dart:async';

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:solvix/core/theme/tokens.dart';
import 'package:solvix/shared/hard_widgets.dart';

const Duration _slowAfter = Duration(seconds: 4);
const String _wakingMessage =
    'Waking the server. This can take up to a minute.';
const String _errorMessage = 'Something went wrong. Try again.';

/// Shows loading, error with Retry, empty, or ready for an [AsyncValue].
/// Error text is fixed; raw error detail is never shown.
class AsyncView<T> extends StatelessWidget {
  const AsyncView({
    required this.value,
    required this.ready,
    this.isEmpty,
    this.empty,
    this.onRetry,
    super.key,
  });

  final AsyncValue<T> value;
  final Widget Function(T data) ready;
  final bool Function(T data)? isEmpty;
  final Widget? empty;
  final VoidCallback? onRetry;

  @override
  Widget build(BuildContext context) {
    return value.when(
      loading: () => const _LoadingView(),
      error: (error, stack) => _ErrorView(onRetry: onRetry),
      data: (data) {
        final emptyCheck = isEmpty;
        if (emptyCheck != null && empty != null && emptyCheck(data)) {
          return empty!;
        }
        return ready(data);
      },
    );
  }
}

class _LoadingView extends StatefulWidget {
  const _LoadingView();

  @override
  State<_LoadingView> createState() => _LoadingViewState();
}

class _LoadingViewState extends State<_LoadingView> {
  Timer? _timer;
  bool _slow = false;

  @override
  void initState() {
    super.initState();
    _timer = Timer(_slowAfter, () {
      if (mounted) setState(() => _slow = true);
    });
  }

  @override
  void dispose() {
    _timer?.cancel();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    const spacing = AppSpacing();
    return Center(
      child: Padding(
        padding: EdgeInsets.all(spacing.s3),
        child: Column(
          mainAxisSize: MainAxisSize.min,
          children: [
            const CircularProgressIndicator(semanticsLabel: 'Loading'),
            if (_slow) ...[
              SizedBox(height: spacing.s2),
              const Text(_wakingMessage, textAlign: TextAlign.center),
            ],
          ],
        ),
      ),
    );
  }
}

class _ErrorView extends StatelessWidget {
  const _ErrorView({this.onRetry});

  final VoidCallback? onRetry;

  @override
  Widget build(BuildContext context) {
    const spacing = AppSpacing();
    return Center(
      child: Padding(
        padding: EdgeInsets.all(spacing.s3),
        child: Column(
          mainAxisSize: MainAxisSize.min,
          children: [
            ExcludeSemantics(
              child: Icon(
                Icons.error_outline,
                color: AppTokens.light.alertText,
                size: 32,
              ),
            ),
            SizedBox(height: spacing.s1),
            Semantics(
              liveRegion: true,
              child: const Text(_errorMessage, textAlign: TextAlign.center),
            ),
            if (onRetry != null) ...[
              SizedBox(height: spacing.s2),
              HardButton(label: 'Retry', onPressed: onRetry),
            ],
          ],
        ),
      ),
    );
  }
}
